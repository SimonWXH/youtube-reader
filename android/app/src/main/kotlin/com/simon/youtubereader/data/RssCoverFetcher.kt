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
import java.net.URI
import java.net.URL
import java.util.zip.GZIPInputStream

/**
 * What one article page offers as its cover, in preference order: accepted,
 * non-site-wide meta images first, then the body image if the page has one.
 */
data class RssCoverCandidates(
    val meta: List<String> = emptyList(),
    val body: String = "",
)

sealed interface RssCoverFetchOutcome {
    data class Loaded(val candidates: RssCoverCandidates) : RssCoverFetchOutcome
    data object Failed : RssCoverFetchOutcome
}

interface RssCoverTransport {
    fun get(url: String): RssCoverPage

    data class RssCoverPage(
        val body: ByteArray,
        val contentType: String? = null,
        val finalUrl: String = "",
    )
}

class HttpRssCoverTransport(
    private val timeoutMs: Int = RssCoverFetcher.TIMEOUT_MS,
    private val maxBodyBytes: Int = RssCoverFetcher.MAX_BODY_BYTES,
) : RssCoverTransport {
    override fun get(url: String): RssCoverTransport.RssCoverPage {
        val initial = URL(url)
        val scheme = initial.protocol.lowercase()
        require(scheme == "http" || scheme == "https") { "Unsupported scheme: $scheme" }
        require(!initial.host.isNullOrEmpty()) { "URL has no hostname" }

        val connection = (initial.openConnection() as HttpURLConnection).apply {
            instanceFollowRedirects = true
            requestMethod = "GET"
            connectTimeout = timeoutMs
            readTimeout = timeoutMs
            setRequestProperty("User-Agent", RssCoverFetcher.USER_AGENT)
            setRequestProperty("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.8")
            setRequestProperty("Accept-Language", "en-US,en;q=0.9,zh-CN;q=0.8")
            setRequestProperty("Accept-Encoding", "gzip")
        }
        return try {
            val code = connection.responseCode
            if (code !in 200..299) throw IOException("HTTP $code")
            val contentType = connection.contentType
            val finalUrl = connection.url?.toString().orEmpty()
            if (isRssCoverBinaryContentType(contentType)) {
                return RssCoverTransport.RssCoverPage(ByteArray(0), contentType, finalUrl)
            }
            val encoding = connection.contentEncoding?.trim()?.lowercase()
            val stream: InputStream = if (encoding == "gzip") {
                GZIPInputStream(connection.inputStream)
            } else {
                connection.inputStream
            }
            val body = readLimited(stream, maxBodyBytes)
            RssCoverTransport.RssCoverPage(body, contentType, finalUrl)
        } finally {
            connection.disconnect()
        }
    }

    private fun readLimited(stream: InputStream, maxBytes: Int): ByteArray {
        val out = ByteArrayOutputStream()
        val buffer = ByteArray(8192)
        var total = 0
        stream.use { input ->
            while (total < maxBytes) {
                val read = input.read(buffer, 0, minOf(buffer.size, maxBytes - total))
                if (read <= 0) break
                out.write(buffer, 0, read)
                total += read
            }
        }
        return out.toByteArray()
    }

    private fun isRssCoverBinaryContentType(contentType: String?): Boolean {
        val mime = contentType?.substringBefore(';')?.trim()?.lowercase().orEmpty()
        if (mime.isEmpty()) return false
        return mime.startsWith("image/") || mime.startsWith("audio/") ||
            mime.startsWith("video/") || mime == "application/pdf" ||
            mime == "application/octet-stream"
    }
}

/**
 * Reads one article page, capped at [MAX_BODY_BYTES], and reports its cover
 * candidates: og:image, then twitter:image, then the first usable body image.
 * Site-wide art (a path naming logo, banner, social or placeholder) is skipped;
 * comparing against the homepage image and a feed's shared address happens
 * where a whole feed's batch is known.
 *
 * Every network or parse error is reported as [RssCoverFetchOutcome.Failed]
 * so the caller leaves the article unchecked and a later refresh retries it.
 * Cancellation propagates so leaving the refresh stops the work cleanly.
 */
class RssCoverFetcher(
    private val transport: RssCoverTransport = HttpRssCoverTransport(),
) {
    suspend fun fetch(url: String): RssCoverFetchOutcome {
        val target = url.trim()
        if (target.isEmpty()) return RssCoverFetchOutcome.Failed
        return try {
            val page = withContext(Dispatchers.IO) {
                currentCoroutineContext().ensureActive()
                transport.get(target)
            }
            currentCoroutineContext().ensureActive()
            val html = decodeHtml(page.body, page.contentType)
            val base = page.finalUrl.ifBlank { target }
            RssCoverFetchOutcome.Loaded(parseCandidates(html, base))
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            RssCoverFetchOutcome.Failed
        }
    }

    suspend fun fetchSiteOgImage(siteUrl: String): String {
        val target = siteUrl.trim()
        if (target.isEmpty()) return ""
        return try {
            val page = withContext(Dispatchers.IO) {
                currentCoroutineContext().ensureActive()
                transport.get(target)
            }
            currentCoroutineContext().ensureActive()
            val html = decodeHtml(page.body, page.contentType)
            val base = page.finalUrl.ifBlank { target }
            parseSiteOgImage(html, base)
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            ""
        }
    }

    companion object {
        const val TIMEOUT_MS = 10_000
        const val MAX_BODY_BYTES = 512 * 1024
        const val MAX_PER_FEED = 20
        const val CONCURRENCY = 4
        const val USER_AGENT =
            "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

        private val META_TAG_REGEX = Regex("""<meta\b[^>]*>""", RegexOption.IGNORE_CASE)
        private val IMG_TAG_REGEX = Regex("""<img\b[^>]*>""", RegexOption.IGNORE_CASE)
        private val ATTR_REGEX = Regex("""([A-Za-z_:][-A-Za-z0-9_:.]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))""")
        internal fun parseCandidates(html: String, pageUrl: String): RssCoverCandidates {
            if (html.isBlank()) return RssCoverCandidates()
            val base = pageUrl.trim()
            val (og, twitter) = metaImages(html, base)
            val meta = ArrayList<String>()
            val seen = HashSet<String>()
            for (list in listOf(og, twitter)) {
                for (raw in list) {
                    if (!seen.add(raw)) continue
                    if (!rssCoverAcceptable(raw) || rssCoverIsGeneric(raw)) continue
                    meta += raw
                }
            }
            return RssCoverCandidates(meta = meta, body = bodyImage(html, base))
        }

        internal fun parseSiteOgImage(html: String, pageUrl: String): String {
            if (html.isBlank()) return ""
            val (og, twitter) = metaImages(html, pageUrl.trim())
            for (list in listOf(og, twitter)) {
                for (raw in list) {
                    if (!rssCoverAcceptable(raw)) continue
                    val id = rssCoverIdentity(raw)
                    if (id.isNotEmpty()) return id
                }
            }
            return ""
        }

        private fun metaImages(html: String, baseUrl: String): Pair<List<String>, List<String>> {
            val og = ArrayList<String>()
            val twitter = ArrayList<String>()
            for (match in META_TAG_REGEX.findAll(html)) {
                val attrs = parseAttrs(match.value)
                val key = (attrs["property"] ?: attrs["name"] ?: attrs["itemprop"] ?: "").trim().lowercase()
                if (key.isEmpty()) continue
                val content = attrs["content"]?.trim().orEmpty()
                if (content.isEmpty()) continue
                val resolved = rssCoverResolve(baseUrl, content)
                if (resolved.isEmpty()) continue
                when (key) {
                    "og:image", "og:image:url", "og:image:secure_url" -> og += resolved
                    "twitter:image", "twitter:image:src" -> twitter += resolved
                }
            }
            return og to twitter
        }

        private fun bodyImage(html: String, baseUrl: String): String {
            for (match in IMG_TAG_REGEX.findAll(html)) {
                val attrs = parseAttrs(match.value)
                val cls = attrs["class"].orEmpty().lowercase()
                if (cls.contains("emoji") || cls.contains("wp-smiley")) continue
                val width = parseLeadingInt(attrs["width"])
                if (width > 0 && width < 64) continue
                val height = parseLeadingInt(attrs["height"])
                if (height > 0 && height < 64) continue
                var source = ""
                for (name in listOf("data-lazy-src", "data-src", "data-original", "src")) {
                    val value = attrs[name]?.trim().orEmpty()
                    if (value.isNotEmpty() && !value.startsWith("data:", ignoreCase = true)) {
                        source = value
                        break
                    }
                }
                if (source.isEmpty()) continue
                val resolved = rssCoverResolve(baseUrl, source)
                if (resolved.isEmpty()) continue
                if (!rssCoverAcceptable(resolved) || rssCoverIsGeneric(resolved)) continue
                return resolved
            }
            return ""
        }

        private fun parseAttrs(tag: String): Map<String, String> {
            val out = HashMap<String, String>()
            for (match in ATTR_REGEX.findAll(tag)) {
                val name = match.groupValues[1].lowercase()
                val value = match.groupValues[2].ifEmpty {
                    match.groupValues[3].ifEmpty { match.groupValues[4] }
                }
                if (!out.containsKey(name)) out[name] = rssCoverDecodeEntities(value)
            }
            return out
        }

        private fun parseLeadingInt(raw: String?): Int {
            val trimmed = raw?.trim().orEmpty()
            if (trimmed.isEmpty()) return 0
            var index = 0
            if (trimmed[0] == '-' || trimmed[0] == '+') index = 1
            val start = index
            while (index < trimmed.length && trimmed[index].isDigit()) index++
            if (index == start) return 0
            return trimmed.substring(0, index).toIntOrNull() ?: 0
        }
    }
}

internal fun rssCoverResolve(baseUrl: String, reference: String): String {
    val ref = rssCoverDecodeEntities(reference.trim())
    if (ref.isEmpty() || ref.startsWith("data:", ignoreCase = true) || ref.startsWith("#")) return ""
    if (ref.startsWith("//")) {
        val scheme = baseUrl.substringBefore("://", "").ifEmpty { "https" }
        return "$scheme:$ref"
    }
    return try {
        val refUri = URI(ref)
        if (refUri.isAbsolute) ref else URI(baseUrl.trim()).resolve(refUri).toString()
    } catch (_: Exception) {
        try {
            val encoded = ref.replace(" ", "%20")
            val refUri = URI(encoded)
            if (refUri.isAbsolute) encoded else URI(baseUrl.trim()).resolve(refUri).toString()
        } catch (_: Exception) {
            ""
        }
    }
}

internal fun rssCoverAcceptable(raw: String): Boolean {
    val trimmed = raw.trim()
    if (trimmed.isEmpty()) return false
    val url = try {
        URL(trimmed)
    } catch (_: Exception) {
        return false
    }
    val scheme = url.protocol.lowercase()
    if (scheme != "http" && scheme != "https") return false
    val host = url.host?.lowercase().orEmpty()
    if (host.isEmpty()) return false
    val path = url.path.orEmpty().lowercase()
    if (path.endsWith(".svg") || path.endsWith(".svgz")) return false
    val address = path + "?" + url.query.orEmpty().lowercase()
    for (token in listOf("1x1", "blank", "pixel", "spacer", "transparent")) {
        if (address.contains(token)) return false
    }
    for (segment in listOf("/track", "/pixel", "/beacon", "/analytics", "/counter")) {
        if (path.contains(segment)) return false
    }
    for (blocked in listOf(
        "gravatar.com", "feedburner.com", "doubleclick.net", "google-analytics.com",
        "scorecardresearch.com", "addthis.com", "sharethis.com",
    )) {
        if (host == blocked || host.endsWith(".$blocked")) return false
    }
    return true
}

internal fun rssCoverIsGeneric(raw: String): Boolean {
    val url = try {
        URL(raw.trim())
    } catch (_: Exception) {
        return true
    }
    val path = url.path.orEmpty().lowercase()
    for (token in listOf("logo", "banner", "social", "placeholder")) {
        if (path.contains(token)) return true
    }
    return false
}

internal fun rssCoverIdentity(raw: String): String {
    val url = try {
        URL(raw.trim())
    } catch (_: Exception) {
        return ""
    }
    val host = url.host?.lowercase().orEmpty()
    if (host.isEmpty()) return ""
    val port = if (url.port > 0 && url.port != url.defaultPort) ":${url.port}" else ""
    val path = url.path.orEmpty()
    return host + port + path + "?" + url.query.orEmpty()
}

private val NUMERIC_ENTITY_REGEX = Regex("""&#(x?[0-9a-fA-F]+);""")

private fun rssCoverDecodeEntities(input: String): String {
    var s = input
        .replace("&nbsp;", " ")
        .replace("&amp;", "&")
        .replace("&lt;", "<")
        .replace("&gt;", ">")
        .replace("&quot;", "\"")
        .replace("&#39;", "'")
        .replace("&apos;", "'")
    s = NUMERIC_ENTITY_REGEX.replace(s) { match ->
        val raw = match.groupValues[1]
        val code = if (raw.startsWith("x", ignoreCase = true)) raw.substring(1).toIntOrNull(16) else raw.toIntOrNull(10)
        if (code != null && code in 1..0x10FFFF) String(Character.toChars(code)) else match.value
    }
    return s
}
