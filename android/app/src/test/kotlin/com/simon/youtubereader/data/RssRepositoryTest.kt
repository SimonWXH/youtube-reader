package com.simon.youtubereader.data

import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.io.IOException
import java.nio.charset.Charset

class RssRepositoryTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    private val feed1 = SyncedFeed("feed:1", "Feed One", "https://one.example.com/rss")
    private val feed2 = SyncedFeed("feed:2", "Feed Two", "https://two.example.com/atom")

    private fun rssXml(items: List<Triple<String, String, String>>): String = buildString {
        append("""<?xml version="1.0"?><rss version="2.0"><channel><title>Feed</title>""")
        for ((guid, title, pubDate) in items) {
            append("<item><guid>$guid</guid><title>$title</title><pubDate>$pubDate</pubDate></item>")
        }
        append("</channel></rss>")
    }

    @Test
    fun conditional304AndErrorStatesPreserveCachedArticles() = runBlocking {
        val cacheFile = File(tempFolder.root, "rss_cache.json")
        var step = 0
        val recordedHeaders = mutableListOf<Pair<String?, String?>>()
        val transport = object : RssTransport {
            override fun get(url: String, etag: String?, lastModified: String?): RssTransport.HttpResult {
                recordedHeaders += etag to lastModified
                return when (url) {
                    feed1.feedUrl -> when (step) {
                        0 -> RssTransport.HttpResult(
                            code = 200,
                            body = rssXml(listOf(Triple("g1", "First", "Sun, 06 Dec 2026 01:00:00 +0000")))
                                .toByteArray(),
                            etag = "\"v1\"",
                            lastModified = "Sun, 06 Dec 2026 01:00:00 GMT",
                        )
                        1 -> RssTransport.HttpResult(304, null, "\"v1\"", "Sun, 06 Dec 2026 01:00:00 GMT")
                        else -> throw IOException("No network")
                    }
                    feed2.feedUrl -> when (step) {
                        0 -> RssTransport.HttpResult(404, null, null, null)
                        1 -> RssTransport.HttpResult(200, "<broken".toByteArray(), null, null)
                        else -> RssTransport.HttpResult(500, null, null, null)
                    }
                    else -> error("Unexpected url $url")
                }
            }
        }

        val repo = RssRepository(RssLocalStore(cacheFile), RssFetcher(transport))

        // Step 0: feed1 200 OK, feed2 404
        val r0 = repo.refresh(listOf(feed1, feed2))
        assertEquals(1, r0.articles.size)
        assertEquals(1, r0.feedErrors.size)
        assertEquals("HTTP 404", r0.feedErrors.single().message)

        // Step 1: feed1 304 Not Modified (sent ETag & Last-Modified), feed2 malformed XML
        step = 1
        val r1 = repo.refresh(listOf(feed1, feed2))
        assertTrue(recordedHeaders.any { it.first == "\"v1\"" && it.second == "Sun, 06 Dec 2026 01:00:00 GMT" })
        assertEquals(1, r1.articles.size)
        assertEquals(1, r1.feedErrors.size)
        assertTrue(r1.feedErrors.single().message.contains("Malformed XML"))

        // Step 2: offline + 500 -> cached article still survives across store restart
        step = 2
        repo.refresh(listOf(feed1, feed2))
        val restartedRepo = RssRepository(RssLocalStore(cacheFile), RssFetcher(transport))
        val restarted = restartedRepo.loadCached(listOf(feed1, feed2))
        assertEquals(1, restarted.articles.size)
        assertEquals("First", restarted.articles.single().title)
        assertEquals(2, restarted.feedErrors.size)
    }

    @Test
    fun emptyFeedListKeepsCachedArticlesOnDisk() = runBlocking {
        val cacheFile = File(tempFolder.root, "rss_cache.json")
        val transport = object : RssTransport {
            override fun get(url: String, etag: String?, lastModified: String?) =
                RssTransport.HttpResult(
                    code = 200,
                    body = rssXml(listOf(Triple("g1", "First", "Sun, 06 Dec 2026 01:00:00 +0000")))
                        .toByteArray(),
                    etag = null,
                    lastModified = null,
                )
        }
        val repo = RssRepository(RssLocalStore(cacheFile), RssFetcher(transport))
        assertEquals(1, repo.refresh(listOf(feed1)).articles.size)

        assertTrue(repo.loadCached(emptyList()).articles.isEmpty())

        val restarted = RssRepository(RssLocalStore(cacheFile), RssFetcher(transport))
        val cached = restarted.loadCached(listOf(feed1))
        assertEquals(1, cached.articles.size)
        assertEquals("First", cached.articles.single().title)
    }

    @Test
    fun decodesNonUtf8FeedBodiesFromTheDeclaredCharset() = runBlocking {
        val cacheFile = File(tempFolder.root, "rss_cache.json")
        val xml = """<?xml version="1.0" encoding="gbk"?><rss version="2.0"><channel><title>中文来源</title><item><guid>g1</guid><title>第一篇</title></item></channel></rss>"""
        val transport = object : RssTransport {
            override fun get(url: String, etag: String?, lastModified: String?) =
                RssTransport.HttpResult(200, xml.toByteArray(Charset.forName("GBK")), null, null, "GBK")
        }
        val repo = RssRepository(RssLocalStore(cacheFile), RssFetcher(transport))

        val article = repo.refresh(listOf(feed1)).articles.single()
        assertEquals("第一篇", article.title)
    }

    @Test
    fun flagsJsonFeedsAsUnsupportedInsteadOfMalformed() = runBlocking {
        val cacheFile = File(tempFolder.root, "rss_cache.json")
        val jsonFeed = """{"version":"https://jsonfeed.org/version/1.1","title":"JSON","items":[]}"""
        val transport = object : RssTransport {
            override fun get(url: String, etag: String?, lastModified: String?) =
                RssTransport.HttpResult(200, jsonFeed.toByteArray(), null, null, "utf-8")
        }
        val repo = RssRepository(RssLocalStore(cacheFile), RssFetcher(transport))

        val snapshot = repo.refresh(listOf(feed1))
        assertTrue(snapshot.articles.isEmpty())
        val error = snapshot.feedErrors.single()
        assertTrue(error.unsupportedFormat)
        assertEquals("feed:1", error.feedId)

        val restarted = RssRepository(RssLocalStore(cacheFile), RssFetcher(transport))
            .loadCached(listOf(feed1))
        assertTrue(restarted.feedErrors.single().unsupportedFormat)
    }

    @Test
    fun automaticRefreshIsDueOnlyAfterFifteenMinutes() {
        val lastFetch = 1_700_000_000_000L
        assertFalse(RssRepository.isRefreshDue(lastFetch, lastFetch + 14 * 60 * 1000L))
        assertFalse(RssRepository.isRefreshDue(lastFetch, lastFetch + 15 * 60 * 1000L - 1))
        assertTrue(RssRepository.isRefreshDue(lastFetch, lastFetch + 15 * 60 * 1000L))
        assertTrue(RssRepository.isRefreshDue(0L, lastFetch))
    }

    @Test
    fun snapshotReportsThePersistedLastRefreshTime() = runBlocking {
        val cacheFile = File(tempFolder.root, "rss_cache.json")
        val transport = object : RssTransport {
            override fun get(url: String, etag: String?, lastModified: String?) =
                RssTransport.HttpResult(
                    code = 200,
                    body = rssXml(listOf(Triple("g1", "First", "Sun, 06 Dec 2026 01:00:00 +0000")))
                        .toByteArray(),
                    etag = null,
                    lastModified = null,
                )
        }
        val repo = RssRepository(RssLocalStore(cacheFile), RssFetcher(transport))
        assertEquals(0L, repo.loadCached(listOf(feed1)).lastRefreshedAt)

        val refreshedAt = repo.refresh(listOf(feed1)).lastRefreshedAt
        assertTrue(refreshedAt > 0L)

        val restarted = RssRepository(RssLocalStore(cacheFile), RssFetcher(transport))
        assertEquals(refreshedAt, restarted.loadCached(listOf(feed1)).lastRefreshedAt)
    }

    @Test
    fun enforcesPerFeedCapKeepingNewestArticles() = runBlocking {
        val cacheFile = File(tempFolder.root, "rss_cache.json")
        val items = (1..5).map { idx ->
            Triple("g-$idx", "Article $idx", "0$idx Dec 2026 01:00:00 +0000")
        }
        val transport = object : RssTransport {
            override fun get(url: String, etag: String?, lastModified: String?) =
                RssTransport.HttpResult(200, rssXml(items).toByteArray(), null, null)
        }
        val store = RssLocalStore(cacheFile, maxArticlesPerFeed = 3)
        val repo = RssRepository(store, RssFetcher(transport))

        val snap = repo.refresh(listOf(feed1))
        assertEquals(3, snap.articles.size)
        assertEquals(listOf("Article 5", "Article 4", "Article 3"), snap.articles.map { it.title })
    }

    @Test
    fun allViewKeepsDateOrderWithReadArticlesInPlaceAndUnreadOnlyHidesThem() {
        val sync = SyncFile.parse(
            """
            {"schemaVersion":1,"deviceID":"mac","updatedAt":1000,
             "groups":{},"channels":{},"readStates":{},"favorites":{},
             "rss":{"schemaVersion":1,"deviceId":"mac","updatedAt":1000,
               "feeds":{"feed:1":{"id":"feed:1","title":"Feed One","feedUrl":"https://one.example.com/rss","updatedAt":1000}},
               "readStates":{"art:feed:1:read-newest":{"mac":{"read":true,"updatedAt":900}},
                 "art:feed:1:read-middle":{"mac":{"read":true,"updatedAt":900}}}}}
            """.trimIndent(),
        )
        val articles = listOf(
            ArticleItem("art:feed:1:read-newest", "Feed One", "Read Newest", publishedAtMillis = 3000L),
            ArticleItem("art:feed:1:unread-older", "Feed One", "Unread Older", publishedAtMillis = 1000L),
            ArticleItem("art:feed:1:read-middle", "Feed One", "Read Middle", publishedAtMillis = 2000L),
        )

        // The PDF report says a read article vanished from ALL because it sank below every
        // unread article, so ALL must keep pure newest-first order and leave read rows in place.
        val readIds = sync.snapshot().readArticleIds
        val allSorted = RssRepository.filterAndSort(articles, readIds, unreadOnly = false, query = "")
        assertEquals(
            listOf("art:feed:1:read-newest", "art:feed:1:read-middle", "art:feed:1:unread-older"),
            allSorted.map { it.id },
        )

        val unreadOnly = RssRepository.filterAndSort(articles, readIds, unreadOnly = true, query = "")
        assertEquals(
            listOf("art:feed:1:unread-older"),
            unreadOnly.map { it.id },
        )

        // Marking the remaining unread article read on this device updates the sync file and filter immediately.
        sync.markArticleRead("art:feed:1:unread-older", "android01", 2000L)
        val updatedUnread = RssRepository.filterAndSort(articles, sync.snapshot().readArticleIds, unreadOnly = true, query = "")
        assertEquals(emptyList<String>(), updatedUnread.map { it.id })
        val updatedAll = RssRepository.filterAndSort(articles, sync.snapshot().readArticleIds, unreadOnly = false, query = "")
        assertEquals(
            listOf("art:feed:1:read-newest", "art:feed:1:read-middle", "art:feed:1:unread-older"),
            updatedAll.map { it.id },
        )
    }
}
