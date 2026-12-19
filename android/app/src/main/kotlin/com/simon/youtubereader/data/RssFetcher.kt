package com.simon.youtubereader.data

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.MalformedURLException
import java.net.URL
import java.util.zip.GZIPInputStream

sealed interface FeedFetchOutcome {
    data class Updated(
        val etag: String?,
        val lastModified: String?,
        val feed: ParsedFeed,
        val avatarUrl: String = "",
    ) : FeedFetchOutcome

    data class NotModified(
        val avatarUrl: String = "",
    ) : FeedFetchOutcome

    data class Failed(
        val message: String,
        val unsupportedFormat: Boolean = false,
    ) : FeedFetchOutcome
}

interface RssTransport {
    fun get(url: String, etag: String?, lastModified: String?): HttpResult

    data class HttpResult(
        val code: Int,
        val body: ByteArray?,
        val etag: String?,
        val lastModified: String?,
        val charset: String? = null,
    )
}

class HttpRssTransport(
    private val connectTimeoutMs: Int = 15_000,
    private val readTimeoutMs: Int = 20_000,
    private val maxBodyBytes: Int = 10 * 1024 * 1024,
    private val maxRetries: Int = MAX_RETRIES,
    private val retryBaseDelayMs: Long = RETRY_BASE_DELAY_MS,
) : RssTransport {

    override fun get(url: String, etag: String?, lastModified: String?): RssTransport.HttpResult {
        var attempt = 0
        while (true) {
            try {
                val result = getFollowingRedirects(
                    url = url,
                    etag = etag,
                    lastModified = lastModified,
                    closeConnection = attempt > 0,
                )
                if (isRetryableStatus(result.code) && attempt < maxRetries) {
                    sleepBeforeRetry(attempt)
                    attempt++
                    continue
                }
                return result
            } catch (e: IOException) {
                if (!isRetryableException(e) || attempt >= maxRetries) throw e
                sleepBeforeRetry(attempt)
                attempt++
            }
        }
    }

    private fun getFollowingRedirects(
        url: String,
        etag: String?,
        lastModified: String?,
        closeConnection: Boolean,
    ): RssTransport.HttpResult {
        var currentUrl = url
        var redirects = 0
        while (true) {
            var connection: HttpURLConnection? = null
            try {
                connection = (URL(currentUrl).openConnection() as HttpURLConnection).apply {
                    instanceFollowRedirects = false
                    requestMethod = "GET"
                    connectTimeout = connectTimeoutMs
                    readTimeout = readTimeoutMs
                    setRequestProperty("User-Agent", USER_AGENT)
                    setRequestProperty("Accept", ACCEPT)
                    setRequestProperty("Accept-Language", ACCEPT_LANGUAGE)
                    setRequestProperty("Accept-Encoding", "gzip")
                    // A retry must not reuse the stale pooled connection that just
                    // failed, so ask for a fresh one on every attempt after the first.
                    if (closeConnection) setRequestProperty("Connection", "close")
                    if (!etag.isNullOrBlank()) setRequestProperty("If-None-Match", etag)
                    if (!lastModified.isNullOrBlank()) setRequestProperty("If-Modified-Since", lastModified)
                }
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
                    val raw = connection.inputStream
                    // HttpURLConnection on Android does not transparently gunzip
                    // once Accept-Encoding is set explicitly, so decode it here.
                    val stream = if (isGzipEncoded(connection.contentEncoding)) {
                        GZIPInputStream(raw)
                    } else {
                        raw
                    }
                    readLimited(stream, maxBodyBytes)
                } else {
                    null
                }
                return RssTransport.HttpResult(
                    code = code,
                    body = body,
                    etag = connection.getHeaderField("ETag")?.trim()?.ifEmpty { null },
                    lastModified = connection.getHeaderField("Last-Modified")?.trim()?.ifEmpty { null },
                    charset = declaredCharset(connection.contentType),
                )
            } finally {
                connection?.disconnect()
            }
        }
    }

    private fun readLimited(stream: InputStream, maxBytes: Int): ByteArray {
        val out = ByteArrayOutputStream()
        val buf = ByteArray(8192)
        var total = 0
        stream.use { input ->
            while (true) {
                val n = input.read(buf)
                if (n <= 0) break
                total += n
                if (total > maxBytes) {
                    throw FeedTooLargeException("Feed exceeds maximum size (${maxBytes / (1024 * 1024)} MB)")
                }
                out.write(buf, 0, n)
            }
        }
        return out.toByteArray()
    }

    private fun isGzipEncoded(contentEncoding: String?): Boolean {
        if (contentEncoding.isNullOrBlank()) return false
        return contentEncoding.split(',').any { token ->
            val value = token.trim().lowercase()
            value == "gzip" || value == "x-gzip"
        }
    }

    private fun isRetryableStatus(code: Int): Boolean =
        code == HttpURLConnection.HTTP_CLIENT_TIMEOUT ||
            code == 425 ||
            code == 429 ||
            code == HttpURLConnection.HTTP_INTERNAL_ERROR ||
            code == HttpURLConnection.HTTP_BAD_GATEWAY ||
            code == HttpURLConnection.HTTP_UNAVAILABLE ||
            code == HttpURLConnection.HTTP_GATEWAY_TIMEOUT

    private fun isRetryableException(e: IOException): Boolean =
        e !is FeedTooLargeException && e !is MalformedURLException

    private fun sleepBeforeRetry(attempt: Int) {
        if (retryBaseDelayMs <= 0) return
        val delayMs = retryBaseDelayMs shl attempt.coerceAtMost(8)
        try {
            Thread.sleep(delayMs)
        } catch (e: InterruptedException) {
            Thread.currentThread().interrupt()
            throw IOException("Interrupted during RSS retry", e)
        }
    }

    /** The `charset` parameter of the response `Content-Type`, if the server declared one. */
    private fun declaredCharset(contentType: String?): String? {
        if (contentType == null) return null
        for (param in contentType.split(';')) {
            val pair = param.trim()
            if (!pair.startsWith("charset=", ignoreCase = true)) continue
            return pair.substringAfter('=').trim().trim('"').ifEmpty { null }
        }
        return null
    }

    private class FeedTooLargeException(message: String) : IOException(message)

    companion object {
        const val USER_AGENT = "YouTubeReader/1.0 (+https://github.com/SimonWXH/youtube-reader)"
        const val ACCEPT = "application/atom+xml, application/rss+xml, application/json, text/xml, application/xml, */*"
        const val ACCEPT_LANGUAGE = "zh-CN,zh;q=0.9,en;q=0.8"
        private const val MAX_REDIRECTS = 5
        private const val MAX_RETRIES = 2
        private const val RETRY_BASE_DELAY_MS = 50L
    }
}

class RssFetcher(
    private val transport: RssTransport = HttpRssTransport(),
    private val faviconFetcher: FaviconFetcher? = if (transport is HttpRssTransport) FaviconFetcher() else null,
) {

    suspend fun fetchFeed(
        feed: SyncedFeed,
        etag: String?,
        lastModified: String?,
        existingAvatarUrl: String = "",
    ): FeedFetchOutcome = withContext(Dispatchers.IO) {
        try {
            val response = transport.get(feed.feedUrl, etag, lastModified)
            when {
                response.code == HttpURLConnection.HTTP_NOT_MODIFIED -> {
                    val avatar = existingAvatarUrl.ifBlank {
                        faviconFetcher?.discoverFaviconUrl(feed.feedUrl, feed.siteUrl).orEmpty()
                    }
                    FeedFetchOutcome.NotModified(avatarUrl = avatar)
                }
                response.code in 200..299 -> {
                    val body = response.body ?: ByteArray(0)
                    val parsed = RssParser.parse(
                        body,
                        response.charset,
                        feed.id,
                        feed.title,
                        feed.feedUrl,
                        feed.siteUrl,
                    )
                    val siteForIcon = feed.siteUrl.ifBlank { parsed.siteUrl }
                    val avatar = existingAvatarUrl.ifBlank {
                        faviconFetcher?.discoverFaviconUrl(feed.feedUrl, siteForIcon).orEmpty()
                    }
                    FeedFetchOutcome.Updated(
                        etag = response.etag,
                        lastModified = response.lastModified,
                        feed = parsed,
                        avatarUrl = avatar,
                    )
                }
                else -> FeedFetchOutcome.Failed(message = "HTTP ${response.code}")
            }
        } catch (e: RssUnsupportedFormatException) {
            FeedFetchOutcome.Failed(message = e.message ?: "Unsupported feed format", unsupportedFormat = true)
        } catch (e: RssParseException) {
            FeedFetchOutcome.Failed(message = e.message ?: "Malformed XML")
        } catch (e: IOException) {
            FeedFetchOutcome.Failed(message = e.message?.takeIf { it.isNotBlank() } ?: "Network error")
        } catch (e: Exception) {
            FeedFetchOutcome.Failed(message = e.message?.takeIf { it.isNotBlank() } ?: "Unexpected error")
        }
    }
}
