package com.simon.youtubereader.data

import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.ByteArrayOutputStream
import java.io.Closeable
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.net.SocketException
import java.util.concurrent.CopyOnWriteArrayList
import java.util.zip.GZIPOutputStream

class RssFetcherTest {

    @Test
    fun returns403FailureWithoutRetryAndSendsGoAlignedHeaders() = runBlocking {
        LocalFeedServer { _, _ ->
            ServerAction.Respond(403, "Forbidden", body = "Forbidden".toByteArray())
        }.use { server ->
            val transport = HttpRssTransport(
                connectTimeoutMs = 2_000,
                readTimeoutMs = 2_000,
                retryBaseDelayMs = 0,
            )
            val feed = SyncedFeed("feed:blender", "Blender", "${server.baseUrl}/blender.rss")

            val outcome = RssFetcher(transport, null).fetchFeed(
                feed = feed,
                etag = "\"etag-1\"",
                lastModified = "Sun, 06 Dec 2026 01:00:00 GMT",
            )

            assertEquals(FeedFetchOutcome.Failed("HTTP 403"), outcome)
            assertEquals(1, server.requests.size)
            val headers = server.requests.single().headers
            assertEquals(
                "YouTubeReader/1.0 (+https://github.com/SimonWXH/youtube-reader)",
                headers["user-agent"],
            )
            assertEquals(
                "application/atom+xml, application/rss+xml, application/json, text/xml, application/xml, */*",
                headers["accept"],
            )
            assertEquals("zh-CN,zh;q=0.9,en;q=0.8", headers["accept-language"])
            assertEquals("gzip", headers["accept-encoding"])
            assertEquals("\"etag-1\"", headers["if-none-match"])
            assertEquals("Sun, 06 Dec 2026 01:00:00 GMT", headers["if-modified-since"])
        }
    }

    @Test
    fun retriesAfterConnectionDropsMidResponseOnFreshConnectionAndSucceeds() = runBlocking {
        val xml = rssXml("After Retry")
        val bytes = xml.toByteArray()
        LocalFeedServer { index, _ ->
            if (index == 0) {
                ServerAction.Respond(
                    status = 200,
                    reason = "OK",
                    headers = mapOf(
                        "Content-Type" to "application/rss+xml; charset=utf-8",
                        "ETag" to "\"v2\"",
                    ),
                    body = bytes.copyOfRange(0, bytes.size / 2),
                    declaredContentLength = bytes.size,
                    abortAfterWrite = true,
                )
            } else {
                ServerAction.Respond(
                    status = 200,
                    reason = "OK",
                    headers = mapOf(
                        "Content-Type" to "application/rss+xml; charset=utf-8",
                        "ETag" to "\"v2\"",
                    ),
                    body = bytes,
                )
            }
        }.use { server ->
            val transport = HttpRssTransport(
                connectTimeoutMs = 2_000,
                readTimeoutMs = 2_000,
                retryBaseDelayMs = 0,
            )
            val feed = SyncedFeed("feed:deepseek", "DeepSeek", "${server.baseUrl}/deepseek.rss")

            val outcome = RssFetcher(transport, null).fetchFeed(feed, null, null)

            assertTrue("unexpected outcome: $outcome", outcome is FeedFetchOutcome.Updated)
            val updated = outcome as FeedFetchOutcome.Updated
            assertEquals("After Retry", updated.feed.articles.single().title)
            assertEquals("\"v2\"", updated.etag)
            assertEquals(2, server.requests.size)
            assertTrue(server.requests[1].sourcePort != server.requests[0].sourcePort)
        }
    }

    @Test
    fun decompressesGzipEncodedFeedResponse() = runBlocking {
        val xml = rssXml("Compressed")
        val gzipped = gzip(xml.toByteArray())
        LocalFeedServer { _, request ->
            assertEquals("gzip", request.headers["accept-encoding"])
            ServerAction.Respond(
                status = 200,
                reason = "OK",
                headers = mapOf(
                    "Content-Type" to "application/rss+xml; charset=utf-8",
                    "Content-Encoding" to "gzip",
                ),
                body = gzipped,
            )
        }.use { server ->
            val transport = HttpRssTransport(
                connectTimeoutMs = 2_000,
                readTimeoutMs = 2_000,
                retryBaseDelayMs = 0,
            )
            val feed = SyncedFeed("feed:1", "Feed", "${server.baseUrl}/feed.rss")

            val outcome = RssFetcher(transport, null).fetchFeed(feed, null, null)

            val updated = outcome as FeedFetchOutcome.Updated
            assertEquals("Compressed", updated.feed.articles.single().title)
        }
    }

    @Test
    fun retriesTransient503ResponseThenSucceeds() {
        val xml = rssXml("Recovered")
        LocalFeedServer { index, _ ->
            if (index == 0) {
                ServerAction.Respond(503, "Service Unavailable")
            } else {
                ServerAction.Respond(
                    status = 200,
                    reason = "OK",
                    headers = mapOf("Content-Type" to "application/rss+xml; charset=utf-8"),
                    body = xml.toByteArray(),
                )
            }
        }.use { server ->
            val transport = HttpRssTransport(
                connectTimeoutMs = 2_000,
                readTimeoutMs = 2_000,
                retryBaseDelayMs = 0,
            )

            val result = transport.get("${server.baseUrl}/feed.rss", null, null)

            assertEquals(200, result.code)
            assertEquals(2, server.requests.size)
            assertNotNull(result.body)
        }
    }

    @Test
    fun stopsAfterLimitedRetriesWhenServerKeepsReturning503() {
        LocalFeedServer { _, _ ->
            ServerAction.Respond(503, "Service Unavailable")
        }.use { server ->
            val transport = HttpRssTransport(
                connectTimeoutMs = 2_000,
                readTimeoutMs = 2_000,
                maxRetries = 2,
                retryBaseDelayMs = 0,
            )

            val result = transport.get("${server.baseUrl}/feed.rss", null, null)

            assertEquals(503, result.code)
            assertEquals(3, server.requests.size)
        }
    }

    private fun rssXml(title: String): String = """
        <?xml version="1.0" encoding="UTF-8"?>
        <rss version="2.0">
          <channel>
            <title>Test Feed</title>
            <link>https://example.com/</link>
            <item>
              <guid>item-1</guid>
              <title>$title</title>
              <link>https://example.com/post-1</link>
              <pubDate>Sun, 06 Dec 2026 01:00:00 +0000</pubDate>
            </item>
          </channel>
        </rss>
    """.trimIndent()

    private fun gzip(bytes: ByteArray): ByteArray {
        val out = ByteArrayOutputStream()
        GZIPOutputStream(out).use { it.write(bytes) }
        return out.toByteArray()
    }

    private data class RecordedRequest(
        val path: String,
        val sourcePort: Int,
        val headers: Map<String, String>,
    )

    private sealed interface ServerAction {
        object Drop : ServerAction

        data class Respond(
            val status: Int,
            val reason: String,
            val headers: Map<String, String> = emptyMap(),
            val body: ByteArray = ByteArray(0),
            val declaredContentLength: Int? = null,
            val abortAfterWrite: Boolean = false,
        ) : ServerAction
    }

    private class LocalFeedServer(
        private val handler: (Int, RecordedRequest) -> ServerAction,
    ) : Closeable {
        private val server = ServerSocket(0, 50, InetAddress.getByName("127.0.0.1"))
        val requests = CopyOnWriteArrayList<RecordedRequest>()
        val baseUrl: String get() = "http://127.0.0.1:${server.localPort}"
        @Volatile private var closed = false
        private val thread = Thread({ runLoop() }, "local-feed-server").apply {
            isDaemon = true
            start()
        }

        private fun runLoop() {
            while (!closed) {
                val socket = try {
                    server.accept()
                } catch (_: SocketException) {
                    break
                } catch (_: Exception) {
                    continue
                }
                try {
                    socket.soTimeout = 5_000
                    val request = readRequest(socket)
                    val index = requests.size
                    requests += request
                    when (val action = handler(index, request)) {
                        ServerAction.Drop -> Unit
                        is ServerAction.Respond -> {
                            writeResponse(socket, action)
                            if (action.abortAfterWrite) socket.setSoLinger(true, 0)
                        }
                    }
                } catch (_: Exception) {
                } finally {
                    try {
                        socket.close()
                    } catch (_: Exception) {
                    }
                }
            }
        }

        private fun readRequest(socket: Socket): RecordedRequest {
            val input = socket.getInputStream()
            val buffer = ByteArrayOutputStream()
            var state = 0
            while (state < 4) {
                val b = input.read()
                if (b < 0) break
                buffer.write(b)
                state = when {
                    state == 0 && b == '\r'.code -> 1
                    state == 1 && b == '\n'.code -> 2
                    state == 2 && b == '\r'.code -> 3
                    state == 3 && b == '\n'.code -> 4
                    b == '\r'.code -> 1
                    else -> 0
                }
            }
            val text = buffer.toString("ISO-8859-1")
            val lines = text.split("\r\n")
            val path = lines.firstOrNull().orEmpty().split(" ").getOrNull(1).orEmpty()
            val headers = linkedMapOf<String, String>()
            for (line in lines.drop(1)) {
                val colon = line.indexOf(':')
                if (colon <= 0) continue
                headers[line.substring(0, colon).trim().lowercase()] = line.substring(colon + 1).trim()
            }
            return RecordedRequest(path, socket.port, headers)
        }

        private fun writeResponse(socket: Socket, response: ServerAction.Respond) {
            val headers = linkedMapOf(
                "Content-Length" to (response.declaredContentLength ?: response.body.size).toString(),
                "Connection" to "close",
            )
            headers.putAll(response.headers)
            val head = buildString {
                append("HTTP/1.1 ${response.status} ${response.reason}\r\n")
                for ((name, value) in headers) {
                    append(name).append(": ").append(value).append("\r\n")
                }
                append("\r\n")
            }
            val out = socket.getOutputStream()
            out.write(head.toByteArray(Charsets.ISO_8859_1))
            out.write(response.body)
            out.flush()
        }

        override fun close() {
            closed = true
            try {
                server.close()
            } catch (_: Exception) {
            }
            thread.join(2_000)
        }
    }
}
