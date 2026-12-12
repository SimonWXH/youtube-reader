package com.simon.youtubereader.data

import kotlinx.coroutines.runBlocking
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.io.IOException
import java.security.MessageDigest

/**
 * The per-feed default-full-text switch and the reader's one-shot
 * extraction action, as the task asks: the switch persists and does not
 * touch the feed records, and one attempt lands in exactly one of the
 * three reader states.
 */
class RssFullTextTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    private val feed = SyncedFeed("feed:one", "Feed One", "https://one.example.com/rss")

    private val feedXml = """
        <?xml version="1.0"?><rss version="2.0"><channel><title>Feed One</title>
        <item><guid>g1</guid><title>First</title>
        <link>https://one.example.com/articles/first</link>
        <description>Short feed summary.</description>
        <pubDate>Sun, 06 Dec 2026 01:00:00 +0000</pubDate></item>
        </channel></rss>
    """.trimIndent()

    private val longArticleHtml = """
        <html><head><title>First</title>
        <meta property="og:site_name" content="One Example"></head>
        <body><article><h1>First</h1>
        <p>This is the whole article body, long enough for the extractor to keep it,
        with several sentences of prose so the scored paragraph passes the length check.</p>
        <p>A second paragraph keeps the candidate's score high and gives the sanitised
        fragment more than one block to render in the reader view.</p>
        </article></body></html>
    """.trimIndent()

    private fun cacheFile() = File(tempFolder.root, "rss_cache.json")

    private fun feedRecordJson(feedId: String): JSONObject =
        JSONObject(cacheFile().readText(Charsets.UTF_8))
            .getJSONObject("feeds")
            .getJSONObject(feedId)

    private fun extractionJson(feedId: String, articleId: String): JSONObject =
        feedRecordJson(feedId).getJSONObject("extracted").getJSONObject(articleId)

    private fun sha256Hex(text: String): String =
        MessageDigest.getInstance("SHA-256")
            .digest(text.toByteArray(Charsets.UTF_8))
            .joinToString("") { "%02x".format(it.toInt() and 0xff) }

    private fun feedTransport(): RssTransport = object : RssTransport {
        override fun get(url: String, etag: String?, lastModified: String?) =
            RssTransport.HttpResult(200, feedXml.toByteArray(), null, null)
    }

    private fun pageTransport(respond: () -> ArticlePageTransport.ArticlePage): ArticlePageTransport =
        object : ArticlePageTransport {
            override fun get(url: String) = respond()
        }

    private fun okPage() = ArticlePageTransport.ArticlePage(
        body = longArticleHtml.toByteArray(),
        contentType = "text/html; charset=utf-8",
        finalUrl = "https://one.example.com/articles/first",
    )

    @Test
    fun switchDefaultsOnAndSurvivesARestart() = runBlocking {
        val store = RssLocalStore(cacheFile())
        assertTrue("a feed never configured fetches full text", store.fullTextEnabled(feed.id))

        store.setFullTextEnabled(feed.id, false)
        assertFalse(store.fullTextEnabled(feed.id))

        val restarted = RssLocalStore(cacheFile())
        assertFalse(
            "the reader's choice must outlive the process",
            restarted.fullTextEnabled(feed.id),
        )
        assertTrue(
            "another feed keeps the default",
            restarted.fullTextEnabled("feed:other"),
        )
    }

    @Test
    fun switchingFullTextLeavesCachedArticlesAndTheirFetchStampAlone() = runBlocking {
        val store = RssLocalStore(cacheFile())
        val repo = RssRepository(store, RssFetcher(feedTransport()))
        val refreshedAt = repo.refresh(listOf(feed)).lastRefreshedAt

        store.setFullTextEnabled(feed.id, false)

        val restarted = RssLocalStore(cacheFile())
        val after = RssRepository(restarted, RssFetcher(feedTransport())).loadCached(listOf(feed))
        assertEquals(1, after.articles.size)
        assertEquals("First", after.articles.single().title)
        assertEquals(refreshedAt, after.lastRefreshedAt)
        assertEquals("feed", after.articles.single().renderedSource)
    }

    @Test
    fun aFailedAttemptLeavesFeedContentInPlaceAndReportsTheFailure() = runBlocking {
        val store = RssLocalStore(cacheFile())
        val repo = RssRepository(
            store,
            RssFetcher(feedTransport()),
            ArticlePageFetcher(pageTransport { throw IOException("HTTP 500") }),
        )
        val article = repo.refresh(listOf(feed)).articles.single()
        assertEquals("feed", article.renderedSource)

        val outcome = repo.extractAndPersist(article)

        assertNull("a failed fetch returns no display item", outcome)
        assertEquals(FullTextFetchPhase.FAILED, FullTextFetch.outcomePhase(outcome))
        assertEquals(
            "the attempt records its error kind beside the feed record",
            RssRepository.EXTRACTION_ERROR_FETCH,
            extractionJson(feed.id, article.id).getString("errorKind"),
        )
        val restarted = RssRepository(RssLocalStore(cacheFile()), RssFetcher(feedTransport()))
            .loadCached(listOf(feed))
        assertEquals(
            "the reader falls back to feed content",
            "feed",
            restarted.articles.single().renderedSource,
        )
    }

    @Test
    fun aSuccessfulAttemptStoresTheExtractionAndReportsItSettled() = runBlocking {
        val store = RssLocalStore(cacheFile())
        val repo = RssRepository(store, RssFetcher(feedTransport()), ArticlePageFetcher(pageTransport { okPage() }))
        val article = repo.refresh(listOf(feed)).articles.single()

        val outcome = repo.extractAndPersist(article)

        assertNotNull(outcome)
        assertEquals(FullTextFetchPhase.SETTLED, FullTextFetch.outcomePhase(outcome))
        assertEquals("extracted", outcome!!.renderedSource)
        assertTrue(outcome.renderedHtml.contains("whole article body"))
        assertTrue(
            "the feed rendering stays beside the extraction",
            outcome.feedRenderedHtml.isNotBlank(),
        )

        val restarted = RssRepository(RssLocalStore(cacheFile()), RssFetcher(feedTransport()))
            .loadCached(listOf(feed))
        assertEquals("extracted", restarted.articles.single().renderedSource)
    }

    @Test
    fun savingAnExtractionLeavesTheFeedRecordUnchanged() = runBlocking {
        val store = RssLocalStore(cacheFile())
        val repo = RssRepository(store, RssFetcher(feedTransport()), ArticlePageFetcher(pageTransport { okPage() }))
        val article = repo.refresh(listOf(feed)).articles.single()
        val feedArticlesBefore = feedRecordJson(feed.id).getJSONArray("articles").toString()
        val feedRenderedBefore = article.feedRenderedHtml

        val outcome = repo.extractAndPersist(article)

        assertNotNull(outcome)
        assertEquals(
            "the cached feed record must stay byte-identical",
            feedArticlesBefore,
            feedRecordJson(feed.id).getJSONArray("articles").toString(),
        )
        val after = repo.loadCached(listOf(feed)).articles.single()
        assertEquals(article.title, after.title)
        assertEquals(article.summary, after.summary)
        assertEquals(article.publishedAt, after.publishedAt)
        assertEquals(feedRenderedBefore, after.feedRenderedHtml)
        assertEquals("extracted", after.renderedSource)
    }

    @Test
    fun everyExtractionFieldSurvivesARestart() = runBlocking {
        val store = RssLocalStore(cacheFile())
        val repo = RssRepository(store, RssFetcher(feedTransport()))
        val article = repo.refresh(listOf(feed)).articles.single()
        val page = ExtractedArticle(
            title = "Page title",
            author = "Page author",
            datePublished = "Mon, 07 Dec 2026 02:00:00 +0000",
            siteName = "One Example",
            url = "https://one.example.com/articles/first",
            content = "<p>This is the extracted body, long enough to keep.</p>",
            leadImageUrl = "https://one.example.com/lead.png",
            excerpt = "The excerpt",
            dek = "The standfirst",
            wordCount = 321,
            direction = "rtl",
        )
        assertNotNull(store.saveExtraction(feed.id, article.id, page, nowMillis = 1700))

        // A restart is a new store over the same file, with no fetch and no
        // in-memory state: what is shown now comes only from the cache.
        val restarted = RssLocalStore(cacheFile())
        val offline = RssRepository(restarted, RssFetcher(feedTransport()))
            .loadCached(listOf(feed)).articles.single()
        assertEquals("extracted", offline.renderedSource)
        assertTrue(offline.renderedHtml.contains("extracted body"))
        assertTrue("the feed rendering stays beside it", offline.feedRenderedHtml.isNotBlank())

        val stored = extractionJson(feed.id, article.id)
        assertEquals("The excerpt", stored.getString("excerpt"))
        assertEquals("The standfirst", stored.getString("dek"))
        assertEquals(321, stored.getInt("wordCount"))
        assertEquals("rtl", stored.getString("direction"))
        assertEquals(1700L, stored.getLong("fetchedAt"))
        assertEquals("", stored.getString("errorKind"))
        assertEquals(0L, stored.getLong("retryAfterAt"))
        assertEquals(
            "the content hash fingerprints the stored body",
            sha256Hex(stored.getString("html")),
            stored.getString("contentHash"),
        )
    }

    @Test
    fun aFailedAttemptKeepsTheStoredBodyAndRecordsRetryState() = runBlocking {
        val store = RssLocalStore(cacheFile())
        val repo = RssRepository(store, RssFetcher(feedTransport()))
        val article = repo.refresh(listOf(feed)).articles.single()
        val page = ExtractedArticle(
            url = article.link,
            content = "<p>The body kept through a failure.</p>",
        )
        assertNotNull(store.saveExtraction(feed.id, article.id, page, nowMillis = 1000))
        val bodyBefore = extractionJson(feed.id, article.id).getString("html")
        val hashBefore = extractionJson(feed.id, article.id).getString("contentHash")

        assertTrue(
            store.recordExtractionFailure(feed.id, article.id, "fetch", retryAfterAt = 1234, nowMillis = 2000),
        )

        val stored = extractionJson(feed.id, article.id)
        assertEquals("fetch", stored.getString("errorKind"))
        assertEquals(1234L, stored.getLong("retryAfterAt"))
        assertEquals(2000L, stored.getLong("fetchedAt"))
        assertEquals("a failure never replaces the stored body", bodyBefore, stored.getString("html"))
        assertEquals(hashBefore, stored.getString("contentHash"))

        val offline = RssRepository(RssLocalStore(cacheFile()), RssFetcher(feedTransport()))
            .loadCached(listOf(feed)).articles.single()
        assertEquals("extracted", offline.renderedSource)
        assertTrue(offline.renderedHtml.contains("body kept"))

        assertNotNull(store.saveExtraction(feed.id, article.id, page, nowMillis = 3000))
        val retried = extractionJson(feed.id, article.id)
        assertEquals("a later success clears the failure", "", retried.getString("errorKind"))
        assertEquals(0L, retried.getLong("retryAfterAt"))
    }

    @Test
    fun aFailedAttemptWithoutAStoredBodyKeepsFeedContent() = runBlocking {
        val store = RssLocalStore(cacheFile())
        val repo = RssRepository(store, RssFetcher(feedTransport()))
        val article = repo.refresh(listOf(feed)).articles.single()

        assertTrue(store.recordExtractionFailure(feed.id, article.id, "fetch"))

        val after = RssRepository(RssLocalStore(cacheFile()), RssFetcher(feedTransport()))
            .loadCached(listOf(feed)).articles.single()
        assertEquals("feed", after.renderedSource)
        assertEquals(article.renderedHtml, after.renderedHtml)
        assertEquals("fetch", extractionJson(feed.id, article.id).getString("errorKind"))
    }
}
