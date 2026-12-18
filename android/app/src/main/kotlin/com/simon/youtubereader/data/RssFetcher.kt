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
                    readLimited(connection.inputStream, maxBodyBytes)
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
                connection.disconnect()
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
                    throw IOException("Feed exceeds maximum size (${maxBytes / (1024 * 1024)} MB)")
                }
                out.write(buf, 0, n)
            }
        }
        return out.toByteArray()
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

    companion object {
        private const val MAX_REDIRECTS = 5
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
