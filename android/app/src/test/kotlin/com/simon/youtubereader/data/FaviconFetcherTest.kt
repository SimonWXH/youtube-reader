package com.simon.youtubereader.data

import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.io.IOException

class FaviconFetcherTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    @Test
    fun prefersAppleTouchIconAndResolvesRelativeUrl() = runBlocking {
        val html = """
            <html><head>
              <link rel="icon" sizes="16x16" href="/small.png">
              <link rel="apple-touch-icon" sizes="180x180" href="/icons/apple.png">
            </head></html>
        """.trimIndent()
        val pngHead = byteArrayOf(0x89.toByte(), 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00)
        val transport = object : FaviconTransport {
            override fun get(url: String, accept: String, maxBytes: Int) = if (url.endsWith(".png")) {
                FaviconTransport.FetchResult(200, url, "image/png", pngHead)
            } else {
                FaviconTransport.FetchResult(
                    code = 200,
                    finalUrl = "https://blog.example.com/posts/",
                    contentType = "text/html; charset=utf-8",
                    body = html.toByteArray(),
                )
            }
        }
        val fetcher = FaviconFetcher(transport)
        val got = fetcher.discoverFaviconUrl("https://blog.example.com/feed.xml", "https://blog.example.com/")
        assertEquals("https://blog.example.com/icons/apple.png", got)
    }

    @Test
    fun fallsBackToFaviconIcoAndRejectsXmlResponses() = runBlocking {
        val pngHead = byteArrayOf(0x89.toByte(), 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00)
        val validTransport = object : FaviconTransport {
            override fun get(url: String, accept: String, maxBytes: Int): FaviconTransport.FetchResult {
                return if (url.endsWith("/favicon.ico")) {
                    FaviconTransport.FetchResult(200, url, "image/png", pngHead)
                } else {
                    FaviconTransport.FetchResult(200, url, "text/html", "<html></html>".toByteArray())
                }
            }
        }
        assertEquals(
            "https://site.example.com/favicon.ico",
            FaviconFetcher(validTransport).discoverFaviconUrl("https://site.example.com/rss", ""),
        )

        val xmlTransport = object : FaviconTransport {
            override fun get(url: String, accept: String, maxBytes: Int): FaviconTransport.FetchResult {
                if (url.endsWith("/favicon.ico")) {
                    return FaviconTransport.FetchResult(200, url, "application/xml", "<rss></rss>".toByteArray())
                }
                throw IOException("timeout")
            }
        }
        assertEquals(
            "",
            FaviconFetcher(xmlTransport).discoverFaviconUrl("https://site.example.com/rss", ""),
        )
    }

    @Test
    fun rssLocalStorePersistsDiscoveredAvatarUrlAcrossRestart() = runBlocking {
        val cacheFile = File(tempFolder.root, "rss_cache.json")
        val feed = SyncedFeed("feed:1", "Colossal", "https://colossal.example.com/feed")
        val rssTransport = object : RssTransport {
            override fun get(url: String, etag: String?, lastModified: String?) = RssTransport.HttpResult(
                code = 200,
                body = """<?xml version="1.0"?><rss version="2.0"><channel><title>Colossal</title><link>https://colossal.example.com/</link><item><guid>1</guid><title>Post</title></item></channel></rss>"""
                    .toByteArray(),
                etag = null,
                lastModified = null,
            )
        }
        val pngHead = byteArrayOf(0x89.toByte(), 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00)
        val faviconTransport = object : FaviconTransport {
            override fun get(url: String, accept: String, maxBytes: Int) = if (url.endsWith("/favicon.png")) {
                FaviconTransport.FetchResult(200, url, "image/png", pngHead)
            } else {
                FaviconTransport.FetchResult(
                    code = 200,
                    finalUrl = "https://colossal.example.com/",
                    contentType = "text/html",
                    body = """<head><link rel="icon" href="/favicon.png"></head>""".toByteArray(),
                )
            }
        }
        val repo = RssRepository(
            RssLocalStore(cacheFile),
            RssFetcher(rssTransport, FaviconFetcher(faviconTransport)),
        )
        val first = repo.refresh(listOf(feed))
        assertEquals("https://colossal.example.com/favicon.png", first.articles.single().feedAvatarUrl)

        val reloaded = RssRepository(RssLocalStore(cacheFile), RssFetcher(rssTransport)).loadCached(listOf(feed))
        assertEquals("https://colossal.example.com/favicon.png", reloaded.articles.single().feedAvatarUrl)
        assertTrue(reloaded.articles.single().title == "Post")
    }

    @Test
    fun prefersPngOverIcoAndFallsBackToOgImageAndThirdPartyService() = runBlocking {
        val pngHead = byteArrayOf(0x89.toByte(), 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00)
        val tieTransport = object : FaviconTransport {
            override fun get(url: String, accept: String, maxBytes: Int) = if (url.endsWith("/favicon.png")) {
                FaviconTransport.FetchResult(200, url, "image/png", pngHead)
            } else {
                FaviconTransport.FetchResult(
                    code = 200,
                    finalUrl = url,
                    contentType = "text/html",
                    body = """<head><link rel="icon" href="/favicon.ico"><link rel="icon" type="image/png" href="/favicon.png"></head>""".toByteArray(),
                )
            }
        }
        assertEquals(
            "https://tie.example.com/favicon.png",
            FaviconFetcher(tieTransport).discoverDirectFaviconUrl("https://tie.example.com/feed", ""),
        )

        val deadDeclTransport = object : FaviconTransport {
            override fun get(url: String, accept: String, maxBytes: Int) = when {
                url.endsWith("/live.png") -> FaviconTransport.FetchResult(200, url, "image/png", pngHead)
                url.endsWith("/") -> FaviconTransport.FetchResult(
                    200,
                    url,
                    "text/html",
                    """<head><link rel="apple-touch-icon" href="/missing.png"><link rel="icon" href="/live.png"></head>""".toByteArray(),
                )
                else -> FaviconTransport.FetchResult(404, url, "text/html", ByteArray(0))
            }
        }
        assertEquals(
            "https://dead.example.com/live.png",
            FaviconFetcher(deadDeclTransport).discoverDirectFaviconUrl("https://dead.example.com/feed", ""),
        )

        val ogTransport = object : FaviconTransport {
            override fun get(url: String, accept: String, maxBytes: Int) = when {
                url.endsWith("/cover.png") -> FaviconTransport.FetchResult(200, url, "image/png", pngHead)
                url.endsWith("/") -> FaviconTransport.FetchResult(
                    200,
                    url,
                    "text/html",
                    """<head><meta property="og:image" content="/cover.png"></head>""".toByteArray(),
                )
                else -> FaviconTransport.FetchResult(404, url, "text/html", ByteArray(0))
            }
        }
        assertEquals(
            "https://og.example.com/cover.png",
            FaviconFetcher(ogTransport).discoverDirectFaviconUrl("https://og.example.com/feed", ""),
        )

        val fallbackTransport = object : FaviconTransport {
            override fun get(url: String, accept: String, maxBytes: Int) = when (url) {
                "https://icons.duckduckgo.com/ip3/blocked.example.com.ico" ->
                    FaviconTransport.FetchResult(200, url, "image/png", pngHead)
                else -> FaviconTransport.FetchResult(403, url, "text/html", ByteArray(0))
            }
        }
        assertEquals(
            "https://icons.duckduckgo.com/ip3/blocked.example.com.ico",
            FaviconFetcher(fallbackTransport).discoverFaviconUrl("https://blocked.example.com/feed", ""),
        )
        assertEquals(
            "",
            FaviconFetcher(fallbackTransport).discoverFallbackFaviconUrl("http://127.0.0.1:8080/"),
        )
    }
}
