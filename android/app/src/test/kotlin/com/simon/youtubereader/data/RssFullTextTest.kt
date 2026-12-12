package com.simon.youtubereader.data

import kotlinx.coroutines.runBlocking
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

        assertNull("a failed fetch persists nothing", outcome)
        assertEquals(FullTextFetchPhase.FAILED, FullTextFetch.outcomePhase(outcome))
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
}
