package com.simon.youtubereader.data

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withContext
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.URL
import java.nio.charset.Charset
import java.util.zip.GZIPInputStream

/**
 * Fetches one article page and runs the local Mercury extractor over it.
 *
 * The request mirrors Mercury's fetch contract (report 2.2): a browser
 * user agent, a 10 second timeout, redirects followed, a 5 MB body cap,
 * gzip accepted, and charset taken from the `Content-Type` header then
 * corrected by the page's meta declaration when they disagree. There is
 * no conditional request and no cookie jar - the page is fetched fresh
 * for the reader view only.
 *
 * Failures never surface as content: every error returns null so the
 * caller keeps showing feed content. Cancellation is the one exception
 * that propagates, so leaving the article mid-fetch produces no error UI.
 */
class ArticlePageFetcher(
    private val transport: ArticlePageTransport = HttpArticlePageTransport(),
) {

    suspend fun fetchAndExtract(url: String): ExtractedArticle? {
        val target = url.trim()
        if (target.isEmpty()) return null
        return try {
            val page = withContext(Dispatchers.IO) {
                currentCoroutineContext().ensureActive()
                transport.get(target)
            }
            currentCoroutineContext().ensureActive()
            val html = decodeHtml(page.body, page.contentType)
            MercuryExtractor.extract(html, page.finalUrl.ifBlank { target })
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            null
        }
    }

    companion object {
        /** Mercury `FETCH_TIMEOUT`. */
        const val TIMEOUT_MS = 10_000

        /** Mercury `MAX_CONTENT_LENGTH` (5 MB). */
        const val MAX_CONTENT_BYTES = 5_242_880

        /** Mercury's Chrome 41 user agent (`REQUEST_HEADERS`). */
        const val USER_AGENT =
            "Mozilla/5.0 (Windows NT 6.1) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/41.0.2228.0 Safari/537.36"
    }
}

interface ArticlePageTransport {
    fun get(url: String): ArticlePage

    data class ArticlePage(
        val body: ByteArray,
        val contentType: String?,
        val finalUrl: String = "",
    )
}

class HttpArticlePageTransport(
    private val timeoutMs: Int = ArticlePageFetcher.TIMEOUT_MS,
    private val maxBodyBytes: Int = ArticlePageFetcher.MAX_CONTENT_BYTES,
) : ArticlePageTransport {

    override fun get(url: String): ArticlePageTransport.ArticlePage {
        val initial = URL(url)
        val scheme = initial.protocol.lowercase()
        require(scheme == "http" || scheme == "https") { "Unsupported scheme: $scheme" }
        require(!initial.host.isNullOrEmpty()) { "URL has no hostname" }

        val connection = (initial.openConnection() as HttpURLConnection).apply {
            instanceFollowRedirects = true
            requestMethod = "GET"
            connectTimeout = timeoutMs
            readTimeout = timeoutMs
            setRequestProperty("User-Agent", ArticlePageFetcher.USER_AGENT)
            setRequestProperty("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.8")
            setRequestProperty("Accept-Encoding", "gzip")
        }
        return try {
            val code = connection.responseCode
            if (code !in 200..299) throw IOException("HTTP $code")
            val contentType = connection.contentType
            rejectContentType(contentType)
            val declaredLength = connection.contentLengthLong
            if (declaredLength > maxBodyBytes) {
                throw IOException("Article exceeds maximum size (${maxBodyBytes / (1024 * 1024)} MB)")
            }
            val encoding = connection.contentEncoding?.trim()?.lowercase()
            val stream: InputStream = if (encoding == "gzip") {
                GZIPInputStream(connection.inputStream)
            } else {
                connection.inputStream
            }
            val body = readLimited(stream, maxBodyBytes)
            ArticlePageTransport.ArticlePage(
                body = body,
                contentType = contentType,
                finalUrl = connection.url?.toString().orEmpty(),
            )
        } finally {
            connection.disconnect()
        }
    }

    /** Mercury rejects audio/image bodies outright (`BAD_CONTENT_TYPES`). */
    private fun rejectContentType(contentType: String?) {
        val mime = contentType?.substringBefore(';')?.trim()?.lowercase() ?: return
        if (mime == "audio/mpeg" || mime == "image/gif" || mime == "image/jpeg" || mime == "image/jpg") {
            throw IOException("Content-type for this resource was $contentType and is not allowed.")
        }
    }

    private fun readLimited(stream: InputStream, maxBytes: Int): ByteArray {
        val out = ByteArrayOutputStream()
        val buffer = ByteArray(8192)
        var total = 0
        stream.use { input ->
            while (true) {
                val read = input.read(buffer)
                if (read <= 0) break
                total += read
                if (total > maxBytes) {
                    throw IOException("Article exceeds maximum size (${maxBytes / (1024 * 1024)} MB)")
                }
                out.write(buffer, 0, read)
            }
        }
        return out.toByteArray()
    }
}

/**
 * Decodes a page body the Mercury way: a BOM wins, then the response
 * `Content-Type` charset, then a `<meta charset>` /
 * `<meta http-equiv=content-type>` declaration overrides the header when
 * the two disagree, with UTF-8 as the final fallback.
 */
internal fun decodeHtml(body: ByteArray, contentType: String?): String {
    val headerCharset = charsetFromContentType(contentType)
    val initial = charsetFromBom(body) ?: headerCharset ?: "UTF-8"
    val initialDecoded = decodeBytes(body, initial)
    if (charsetFromBom(body) != null) return initialDecoded

    val metaCharset = metaCharsetOf(body)
    if (metaCharset.isNullOrBlank()) return initialDecoded
    val headerName = try {
        Charset.forName(initial).name()
    } catch (_: Exception) {
        "UTF-8"
    }
    val metaName = try {
        Charset.forName(metaCharset).name()
    } catch (_: Exception) {
        return initialDecoded
    }
    return if (metaName.equals(headerName, ignoreCase = true)) {
        initialDecoded
    } else {
        decodeBytes(body, metaCharset)
    }
}

private fun decodeBytes(body: ByteArray, charsetName: String): String {
    val charset = try {
        Charset.forName(charsetName)
    } catch (_: Exception) {
        Charsets.UTF_8
    }
    return String(body, charset)
}

private fun charsetFromContentType(contentType: String?): String? {
    if (contentType.isNullOrBlank()) return null
    for (param in contentType.split(';')) {
        val pair = param.trim()
        if (!pair.startsWith("charset=", ignoreCase = true)) continue
        val value = pair.substringAfter('=').trim().trim('"', '\'')
        return value.ifEmpty { null }
    }
    return null
}

private fun charsetFromBom(body: ByteArray): String? = when {
    body.size >= 3 && body[0] == 0xEF.toByte() && body[1] == 0xBB.toByte() && body[2] == 0xBF.toByte() -> "UTF-8"
    body.size >= 2 && body[0] == 0xFE.toByte() && body[1] == 0xFF.toByte() -> "UTF-16BE"
    body.size >= 2 && body[0] == 0xFF.toByte() && body[1] == 0xFE.toByte() -> "UTF-16LE"
    else -> null
}

private fun metaCharsetOf(body: ByteArray): String? {
    // Meta declarations live in the head; probing the first 2048 bytes as
    // latin-1 is lossless for the ASCII token search.
    val head = String(body, 0, minOf(body.size, 2048), Charsets.ISO_8859_1)
    val charsetMeta = Regex("""<meta[^>]*\bcharset\s*=\s*["']?\s*([A-Za-z0-9._:\-]+)""", RegexOption.IGNORE_CASE)
        .find(head)
    if (charsetMeta != null) return charsetMeta.groupValues[1]
    val httpEquiv = Regex(
        """<meta[^>]*http-equiv\s*=\s*["']?content-type["']?[^>]*content\s*=\s*["'][^"']*charset=([A-Za-z0-9._:\-]+)""",
        RegexOption.IGNORE_CASE,
    ).find(head)
    return httpEquiv?.groupValues?.get(1)
}
