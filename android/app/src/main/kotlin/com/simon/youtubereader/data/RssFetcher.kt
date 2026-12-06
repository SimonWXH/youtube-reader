package com.simon.youtubereader.data

import com.simon.youtubereader.BuildConfig
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.URL

sealed interface FeedFetchOutcome {
    data class Updated(
        val etag: String?,
        val lastModified: String?,
        val feed: ParsedFeed,
    ) : FeedFetchOutcome

    data object NotModified : FeedFetchOutcome

    data class Failed(
        val message: String,
        val isNetworkError: Boolean,
    ) : FeedFetchOutcome
}

interface RssTransport {
    fun get(url: String, etag: String?, lastModified: String?): HttpResult

    data class HttpResult(
        val code: Int,
        val body: String?,
        val etag: String?,
        val lastModified: String?,
    )
}

class HttpRssTransport(
    private val connectTimeoutMs: Int = 15_000,
    private val readTimeoutMs: Int = 20_000,
    private val maxBodyBytes: Int = 10 * 1024 * 1024,
) : RssTransport {

    private val userAgent = "YouTubeReader-Android/${BuildConfig.VERSION_NAME} (RSS)"

    override fun get(url: String, etag: String?, lastModified: String?): RssTransport.HttpResult {
        var currentUrl = url
        var redirects = 0
        while (true) {
            val connection = (URL(currentUrl).openConnection() as HttpURLConnection).apply {
                instanceFollowRedirects = false
                requestMethod = "GET"
                connectTimeout = connectTimeoutMs
                readTimeout = readTimeoutMs
                setRequestProperty("User-Agent", userAgent)
                setRequestProperty("Accept", "application/rss+xml, application/atom+xml, application/xml, text/xml;q=0.9, */*;q=0.8")
                if (!etag.isNullOrBlank()) setRequestProperty("If-None-Match", etag)
                if (!lastModified.isNullOrBlank()) setRequestProperty("If-Modified-Since", lastModified)
            }
            try {
                val code = connection.responseCode
                if (code in 301..308 && code != 304) {
                    val location = connection.getHeaderField("Location")?.trim()
                    if (location.isNullOrEmpty() || redirects >= MAX_REDIRECTS) {
                        return RssTransport.HttpResult(code, null, null, null)
                    }
                    currentUrl = URL(URL(currentUrl), location).toString()
                    redirects++
                    continue
                }
                if (code == HttpURLConnection.HTTP_NOT_MODIFIED) {
                    return RssTransport.HttpResult(
                        code = code,
                        body = null,
                        etag = connection.getHeaderField("ETag")?.trim()?.ifEmpty { null } ?: etag,
                        lastModified = connection.getHeaderField("Last-Modified")?.trim()?.ifEmpty { null } ?: lastModified,
                    )
                }
                val body = if (code in 200..299) {
                    readLimitedUtf8(connection.inputStream, maxBodyBytes)
                } else {
                    null
                }
                return RssTransport.HttpResult(
                    code = code,
                    body = body,
                    etag = connection.getHeaderField("ETag")?.trim()?.ifEmpty { null },
                    lastModified = connection.getHeaderField("Last-Modified")?.trim()?.ifEmpty { null },
                )
            } finally {
                connection.disconnect()
            }
        }
    }

    private fun readLimitedUtf8(stream: InputStream, maxBytes: Int): String {
        val out = ByteArrayOutputStream()
        val buf = ByteArray(8192)
        var total = 0
        stream.use { input ->
            while (true) {
                val n = input.read(buf)
                if (n <= 0) break
                total += n
                if (total > maxBytes) {
                    throw IOException("Feed exceeds maximum size (${maxBytes / (1024 * 1024)} MB)")
                }
                out.write(buf, 0, n)
            }
        }
        return out.toString(Charsets.UTF_8.name())
    }

    companion object {
        private const val MAX_REDIRECTS = 5
    }
}

class RssFetcher(
    private val transport: RssTransport = HttpRssTransport(),
) {

    suspend fun fetchFeed(
        feed: SyncedFeed,
        etag: String?,
        lastModified: String?,
    ): FeedFetchOutcome = withContext(Dispatchers.IO) {
        try {
            val response = transport.get(feed.feedUrl, etag, lastModified)
            when {
                response.code == HttpURLConnection.HTTP_NOT_MODIFIED -> FeedFetchOutcome.NotModified
                response.code in 200..299 -> {
                    val xml = response.body.orEmpty()
                    val parsed = RssParser.parse(xml, feed.id, feed.title)
                    FeedFetchOutcome.Updated(
                        etag = response.etag,
                        lastModified = response.lastModified,
                        feed = parsed,
                    )
                }
                else -> FeedFetchOutcome.Failed(
                    message = "HTTP ${response.code}",
                    isNetworkError = false,
                )
            }
        } catch (e: RssParseException) {
            FeedFetchOutcome.Failed(
                message = e.message ?: "Malformed XML",
                isNetworkError = false,
            )
        } catch (e: IOException) {
            FeedFetchOutcome.Failed(
                message = e.message?.takeIf { it.isNotBlank() } ?: "Network error",
                isNetworkError = true,
            )
        } catch (e: Exception) {
            FeedFetchOutcome.Failed(
                message = e.message?.takeIf { it.isNotBlank() } ?: "Unexpected error",
                isNetworkError = false,
            )
        }
    }
}
