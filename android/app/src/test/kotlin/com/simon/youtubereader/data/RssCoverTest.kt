package com.simon.youtubereader.data

import com.sun.net.httpserver.HttpServer
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.io.IOException
import java.net.InetSocketAddress
import java.util.Collections
import java.util.concurrent.atomic.AtomicInteger

class RssCoverTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    private fun cacheFile() = File(tempFolder.root, "rss_cache.json")

    private fun rssXml(links: List<Pair<String, String>>): String = buildString {
        append("""<?xml version="1.0"?><rss version="2.0"><channel><title>Cover Feed</title><link>https://site.example/</link>""")
        for ((id, link) in links) {
            append("<item><guid>$id</guid><title>Post $id</title><link>$link</link>")
            append("<pubDate>Sat, 19 Dec 2026 01:00:00 +0000</pubDate>")
            append("<description>Summary only, no image.</description></item>")
        }
        append("</channel></rss>")
    }

    private fun feedTransport(xml: String): RssTransport = object : RssTransport {
        override fun get(url: String, etag: String?, lastModified: String?) =
            RssTransport.HttpResult(200, xml.toByteArray(), null, null, "utf-8")
    }

    private class FakeCoverTransport(
        private val respond: (String) -> RssCoverTransport.RssCoverPage,
    ) : RssCoverTransport {
        val requested: MutableList<String> = Collections.synchronizedList(mutableListOf())
        private val active = AtomicInteger(0)
        val peak = AtomicInteger(0)
        var delayMs: Long = 0

        override fun get(url: String): RssCoverTransport.RssCoverPage {
            requested += url
            val now = active.incrementAndGet()
            peak.accumulateAndGet(now) { a, b -> maxOf(a, b) }
            if (delayMs > 0) Thread.sleep(delayMs)
            try {
                return respond(url)
            } finally {
                active.decrementAndGet()
            }
        }
    }

    private fun page(html: String, url: String = "") =
        RssCoverTransport.RssCoverPage(html.toByteArray(), "text/html; charset=utf-8", url)

    @Test
    fun fetchPrefersOGThenTwitterThenBodyAndSkipsGenericAndPlaceholder() = runBlocking {
        val pages = mapOf(
            "https://site.example/og" to """<html><head><meta property="og:image" content="https://site.example/uploads/og.jpg?w=1080"></head><body></body></html>""",
            "https://site.example/tw" to """<html><head><meta name="twitter:image" content="/uploads/tw.png"></head><body></body></html>""",
            "https://site.example/body" to """<html><body><article><img data-src="/uploads/body.jpg" src="data:image/gif;base64,R0lGOD"></article></body></html>""",
            "https://site.example/social" to """<html><head><meta property="og:image" content="https://site.example/assets/social.png"></head><body><article><img src="/uploads/real.jpg"></article></body></html>""",
            "https://site.example/placeholder" to """<html><head><meta property="og:image" content="https://site.example/img/1x1.png"></head><body><article><img src="/uploads/real.jpg"></article></body></html>""",
        )
        val fetcher = RssCoverFetcher(FakeCoverTransport { url -> page(pages[url].orEmpty(), url) })

        val og = fetcher.fetch("https://site.example/og") as RssCoverFetchOutcome.Loaded
        assertEquals(listOf("https://site.example/uploads/og.jpg?w=1080"), og.candidates.meta)

        val tw = fetcher.fetch("https://site.example/tw") as RssCoverFetchOutcome.Loaded
        assertEquals(listOf("https://site.example/uploads/tw.png"), tw.candidates.meta)

        val body = fetcher.fetch("https://site.example/body") as RssCoverFetchOutcome.Loaded
        assertEquals("https://site.example/uploads/body.jpg", body.candidates.body)

        val social = fetcher.fetch("https://site.example/social") as RssCoverFetchOutcome.Loaded
        assertTrue(social.candidates.meta.isEmpty())
        assertEquals("https://site.example/uploads/real.jpg", social.candidates.body)

        val placeholder = fetcher.fetch("https://site.example/placeholder") as RssCoverFetchOutcome.Loaded
        assertTrue(placeholder.candidates.meta.isEmpty())
        assertEquals("https://site.example/uploads/real.jpg", placeholder.candidates.body)
    }

    @Test
    fun refreshStoresCoversAndDoesNotRequestCheckedArticlesAgain() = runBlocking {
        val feed = SyncedFeed("feed:one", "One", "https://site.example/rss", siteUrl = "https://site.example/")
        val xml = rssXml(
            listOf(
                "a1" to "https://site.example/og",
                "a2" to "https://site.example/tw",
                "a3" to "https://site.example/body",
                "a4" to "https://site.example/no-image",
            ),
        )
        val cover = FakeCoverTransport { url ->
            when (url) {
                "https://site.example/og" -> page(
                    """<html><head><meta property="og:image" content="https://site.example/uploads/og.jpg"></head><body></body></html>""",
                )
                "https://site.example/tw" -> page(
                    """<html><head><meta name="twitter:image" content="/uploads/tw.png"></head><body></body></html>""",
                )
                "https://site.example/body" -> page(
                    """<html><body><article><img src="/uploads/body.jpg"></article></body></html>""",
                )
                "https://site.example/no-image" -> page("<html><body><p>no picture here</p></body></html>")
                else -> page("<html><body>site</body></html>")
            }
        }
        val repo = RssRepository(
            RssLocalStore(cacheFile()),
            RssFetcher(feedTransport(xml)),
            coverFetcher = RssCoverFetcher(cover),
        )

        val snap = repo.refresh(listOf(feed))
        val heroByLink = snap.articles.associate { it.link to it.heroImageUrl }
        assertEquals("https://site.example/uploads/og.jpg", heroByLink["https://site.example/og"])
        assertEquals("https://site.example/uploads/tw.png", heroByLink["https://site.example/tw"])
        assertEquals("https://site.example/uploads/body.jpg", heroByLink["https://site.example/body"])
        assertEquals("", heroByLink["https://site.example/no-image"])
        val articleRequests = cover.requested.filter { it != "https://site.example/" }
        assertEquals(4, articleRequests.size)

        // Every checked article is recorded in the cache JSON.
        val raw = cacheFile().readText(Charsets.UTF_8)
        assertTrue(raw.contains("coverChecked"))
        assertTrue(raw.contains("a1"))

        // A restart and another refresh do not request any article page again.
        val restarted = RssRepository(
            RssLocalStore(cacheFile()),
            RssFetcher(feedTransport(xml)),
            coverFetcher = RssCoverFetcher(cover),
        )
        val loaded = restarted.loadCached(listOf(feed))
        assertEquals("https://site.example/uploads/og.jpg", loaded.articles.first { it.link.endsWith("/og") }.heroImageUrl)
        restarted.refresh(listOf(feed))
        assertEquals(4, cover.requested.count { it != "https://site.example/" })
    }

    @Test
    fun failedPageStaysUncheckedAndRetriesOnNextRefresh() = runBlocking {
        val feed = SyncedFeed("feed:retry", "Retry", "https://site.example/rss", siteUrl = "https://site.example/")
        val xml = rssXml(listOf("a1" to "https://site.example/retry"))
        var attempts = 0
        val cover = FakeCoverTransport { url ->
            if (url == "https://site.example/retry") {
                attempts++
                if (attempts == 1) throw IOException("HTTP 500")
                page("""<html><head><meta property="og:image" content="https://site.example/uploads/retry.jpg"></head><body></body></html>""")
            } else {
                page("<html><body>site</body></html>")
            }
        }
        val store = RssLocalStore(cacheFile())
        val repo = RssRepository(
            store,
            RssFetcher(feedTransport(xml)),
            coverFetcher = RssCoverFetcher(cover),
        )

        assertEquals("", repo.refresh(listOf(feed)).articles.single().heroImageUrl)
        assertEquals(1, attempts)
        assertFalse(cacheFile().readText(Charsets.UTF_8).contains("coverChecked"))

        val second = repo.refresh(listOf(feed)).articles.single()
        assertEquals("https://site.example/uploads/retry.jpg", second.heroImageUrl)
        assertEquals(2, attempts)

        repo.refresh(listOf(feed))
        assertEquals(2, attempts)
    }

    @Test
    fun skipsHomepageAndSharedCoverImagesAndUsesBodyImage() = runBlocking {
        val feed = SyncedFeed("feed:generic", "Generic", "https://site.example/rss", siteUrl = "https://site.example/")
        val xml = rssXml(
            listOf(
                "a1" to "https://site.example/p1",
                "a2" to "https://site.example/p2",
                "a3" to "https://site.example/p3",
            ),
        )
        val cover = FakeCoverTransport { url ->
            when {
                url == "https://site.example/" -> page(
                    """<html><head><meta property="og:image" content="https://site.example/static/home.jpg"></head><body></body></html>""",
                )
                url.startsWith("https://site.example/p") -> {
                    val n = url.substringAfterLast("/p")
                    page(
                        """<html><head><meta property="og:image" content="https://site.example/shared/cover.jpg"></head><body><article><img src="/uploads/own-$n.jpg"></article></body></html>""",
                    )
                }
                else -> page("<html><body>site</body></html>")
            }
        }
        val repo = RssRepository(
            RssLocalStore(cacheFile()),
            RssFetcher(feedTransport(xml)),
            coverFetcher = RssCoverFetcher(cover),
        )

        val snap = repo.refresh(listOf(feed))
        for (article in snap.articles) {
            assertTrue(article.heroImageUrl.startsWith("https://site.example/uploads/own-"))
        }
    }

    @Test
    fun skipsHomepageCoverForOneArticle() = runBlocking {
        val feed = SyncedFeed("feed:home", "Home", "https://site.example/rss", siteUrl = "https://site.example/")
        val xml = rssXml(listOf("a1" to "https://site.example/only"))
        val cover = FakeCoverTransport { url ->
            when (url) {
                "https://site.example/" -> page(
                    """<html><head><meta property="og:image" content="https://site.example/static/hero.jpg"></head><body></body></html>""",
                )
                "https://site.example/only" -> page(
                    """<html><head><meta property="og:image" content="https://site.example/static/hero.jpg"></head><body><article><img src="/uploads/own.jpg"></article></body></html>""",
                )
                else -> page("<html><body>site</body></html>")
            }
        }
        val repo = RssRepository(
            RssLocalStore(cacheFile()),
            RssFetcher(feedTransport(xml)),
            coverFetcher = RssCoverFetcher(cover),
        )
        assertEquals("https://site.example/uploads/own.jpg", repo.refresh(listOf(feed)).articles.single().heroImageUrl)
    }

    @Test
    fun refreshCapsTwentyPagesPerFeedAndReadsFourAtOnce() = runBlocking {
        val feed = SyncedFeed("feed:cap", "Cap", "https://site.example/rss", siteUrl = "https://site.example/")
        val links = (1..25).map { "" to "https://site.example/post-$it" }
        // Use unique ids so the store keeps all 25.
        val xml = rssXml(links.mapIndexed { index, (_, link) -> "g${index + 1}" to link })
        val cover = FakeCoverTransport { url ->
            if (url == "https://site.example/") {
                page("<html><body>home</body></html>")
            } else {
                val name = url.substringAfterLast("/")
                page("""<html><head><meta property="og:image" content="https://site.example/covers/$name.jpg"></head><body></body></html>""")
            }
        }
        cover.delayMs = 20
        val repo = RssRepository(
            RssLocalStore(cacheFile()),
            RssFetcher(feedTransport(xml)),
            coverFetcher = RssCoverFetcher(cover),
        )

        val first = repo.refresh(listOf(feed))
        assertEquals(20, first.articles.count { it.heroImageUrl.isNotEmpty() })
        assertEquals(5, first.articles.count { it.heroImageUrl.isEmpty() })
        assertEquals(20, cover.requested.count { it != "https://site.example/" })
        assertTrue("peak concurrency = ${cover.peak.get()}", cover.peak.get() in 2..4)

        val second = repo.refresh(listOf(feed))
        assertEquals(25, second.articles.count { it.heroImageUrl.isNotEmpty() })
        assertEquals(25, cover.requested.count { it != "https://site.example/" })

        repo.refresh(listOf(feed))
        assertEquals(25, cover.requested.count { it != "https://site.example/" })
    }

    @Test
    fun backfillCoversFillsOldCacheOnceAndRetriesFailures() = runBlocking {
        val feed = SyncedFeed("feed:old", "Old", "https://site.example/rss", siteUrl = "https://site.example/")
        val xml = rssXml(
            listOf(
                "a1" to "https://site.example/old-1",
                "a2" to "https://site.example/old-2",
            ),
        )
        // A cache written by an older build: covers empty, no coverChecked field.
        val oldStore = RssLocalStore(cacheFile())
        RssRepository(oldStore, RssFetcher(feedTransport(xml))).refresh(listOf(feed))
        val oldRaw = cacheFile().readText(Charsets.UTF_8)
        assertFalse(oldRaw.contains("coverChecked"))

        var attempts = 0
        val cover = FakeCoverTransport { url ->
            when (url) {
                "https://site.example/old-1" -> page(
                    """<html><head><meta property="og:image" content="https://site.example/uploads/old-1.jpg"></head><body></body></html>""",
                )
                "https://site.example/old-2" -> {
                    attempts++
                    if (attempts == 1) throw IOException("HTTP 503")
                    page("""<html><head><meta property="og:image" content="https://site.example/uploads/old-2.jpg"></head><body></body></html>""")
                }
                else -> page("<html><body>site</body></html>")
            }
        }
        val store = RssLocalStore(cacheFile())
        val repo = RssRepository(
            store,
            RssFetcher(feedTransport(xml)),
            coverFetcher = RssCoverFetcher(cover),
        )

        assertEquals(1, repo.backfillCovers(listOf(feed)))
        val afterFirst = store.loadSnapshot(listOf(feed)).articles.associateBy { it.link }
        assertEquals("https://site.example/uploads/old-1.jpg", afterFirst["https://site.example/old-1"]?.heroImageUrl)
        assertEquals("", afterFirst["https://site.example/old-2"]?.heroImageUrl)

        val restarted = RssRepository(
            RssLocalStore(cacheFile()),
            RssFetcher(feedTransport(xml)),
            coverFetcher = RssCoverFetcher(cover),
        )
        assertEquals(1, restarted.backfillCovers(listOf(feed)))
        val afterSecond = restarted.loadCached(listOf(feed)).articles.associateBy { it.link }
        assertEquals("https://site.example/uploads/old-2.jpg", afterSecond["https://site.example/old-2"]?.heroImageUrl)

        assertEquals(0, restarted.backfillCovers(listOf(feed)))
    }

    @Test
    fun httpCoverTransportCapsThePageAt512KB() = runBlocking {
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        val padding = "x".repeat(600 * 1024)
        server.createContext("/large") { exchange ->
            val body = ("<html><head><!--$padding--><meta property=\"og:image\" content=\"https://example.com/late.jpg\"></head></html>")
                .toByteArray(Charsets.UTF_8)
            exchange.responseHeaders.add("Content-Type", "text/html; charset=utf-8")
            exchange.sendResponseHeaders(200, body.size.toLong())
            runCatching { exchange.responseBody.use { it.write(body) } }
        }
        server.start()
        try {
            val fetcher = RssCoverFetcher(HttpRssCoverTransport())
            val outcome = fetcher.fetch("http://127.0.0.1:${server.address.port}/large")
            assertTrue(outcome is RssCoverFetchOutcome.Loaded)
            assertTrue((outcome as RssCoverFetchOutcome.Loaded).candidates.meta.isEmpty())
        } finally {
            server.stop(0)
        }
    }
}
