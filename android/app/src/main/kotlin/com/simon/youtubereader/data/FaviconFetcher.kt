package com.simon.youtubereader.data

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.URI
import java.net.URL

interface FaviconTransport {
    fun get(url: String, accept: String, maxBytes: Int): FetchResult

    data class FetchResult(
        val code: Int,
        val finalUrl: String,
        val contentType: String?,
        val body: ByteArray,
    )
}

class HttpFaviconTransport(
    private val connectTimeoutMs: Int = 6_000,
    private val readTimeoutMs: Int = 8_000,
) : FaviconTransport {
    override fun get(url: String, accept: String, maxBytes: Int): FaviconTransport.FetchResult {
        var current = url
        var redirects = 0
        while (true) {
            val connection = (URL(current).openConnection() as HttpURLConnection).apply {
                instanceFollowRedirects = false
                requestMethod = "GET"
                connectTimeout = connectTimeoutMs
                readTimeout = readTimeoutMs
                setRequestProperty("User-Agent", USER_AGENT)
                setRequestProperty("Accept", accept)
            }
            try {
                val code = connection.responseCode
                if (code in 301..308 && code != 304) {
                    val location = connection.getHeaderField("Location")?.trim()
                    if (location.isNullOrEmpty() || redirects >= MAX_REDIRECTS) {
                        return FaviconTransport.FetchResult(code, current, connection.contentType, ByteArray(0))
                    }
                    current = URL(URL(current), location).toString()
                    redirects++
                    continue
                }
                val bytes = if (code in 200..299) {
                    readUpTo(connection.inputStream, maxBytes)
                } else {
                    ByteArray(0)
                }
                return FaviconTransport.FetchResult(
                    code = code,
                    finalUrl = connection.url?.toString() ?: current,
                    contentType = connection.contentType,
                    body = bytes,
                )
            } finally {
                connection.disconnect()
            }
        }
    }

    private fun readUpTo(stream: InputStream, maxBytes: Int): ByteArray {
        val buf = ByteArray(4096)
        val out = java.io.ByteArrayOutputStream()
        var total = 0
        stream.use { input ->
            while (total < maxBytes) {
                val n = input.read(buf, 0, minOf(buf.size, maxBytes - total))
                if (n <= 0) break
                out.write(buf, 0, n)
                total += n
            }
        }
        return out.toByteArray()
    }

    companion object {
        private const val MAX_REDIRECTS = 4
        private const val USER_AGENT =
            "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
    }
}

/**
 * Discovers a site's best favicon URL, matching `core/rss_favicon.go`.
 *
 * Inspects HTML `<link rel="apple-touch-icon|icon">` declarations first and
 * falls back to `/favicon.ico` verified by image magic bytes or Content-Type.
 * Failures return `""` and never fail a feed refresh.
 */
class FaviconFetcher(
    private val transport: FaviconTransport = HttpFaviconTransport(),
) {
    suspend fun discoverFaviconUrl(feedUrl: String, siteUrl: String, feedImageUrl: String = ""): String =
        withContext(Dispatchers.IO) {
            val direct = discoverDirectFaviconUrl(feedUrl, siteUrl)
            if (direct.isNotEmpty()) return@withContext direct
            val cleanFeedImage = feedImageUrl.trim()
            if (isHttpUrl(cleanFeedImage)) return@withContext cleanFeedImage
            discoverFallbackFaviconUrl(siteUrl.ifBlank { feedUrl })
        }

    internal fun discoverDirectFaviconUrl(feedUrl: String, siteUrl: String): String {
        val pageUrl = originPage(feedUrl, siteUrl)
        if (pageUrl.isEmpty()) return ""
        var baseUrl = pageUrl
        var htmlCandidates = emptyList<String>()
        var ogFallback = ""
        try {
            val res = transport.get(
                url = pageUrl,
                accept = "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5",
                maxBytes = PAGE_MAX_BYTES,
            )
            if (res.finalUrl.isNotBlank()) baseUrl = res.finalUrl
            val ctype = res.contentType?.lowercase().orEmpty()
            if (res.code in 200..299 && (ctype.isEmpty() || ctype.contains("html"))) {
                val html = res.body.toString(Charsets.UTF_8)
                htmlCandidates = faviconCandidatesFromHtml(html, baseUrl)
                ogFallback = metaImageFromHtml(html, baseUrl)
            }
        } catch (_: Exception) {
            // Fall through to root path probes.
        }

        val seen = HashSet<String>()
        for (candidate in htmlCandidates) {
            if (seen.add(candidate) && isUsableImage(candidate)) return candidate
        }

        val root = rootUrl(baseUrl) ?: rootUrl(pageUrl)
        if (root != null) {
            for (path in ROOT_ICON_CANDIDATES) {
                val candidate = "$root$path"
                if (seen.add(candidate) && isUsableImage(candidate)) return candidate
            }
        }
        if (ogFallback.isNotEmpty() && seen.add(ogFallback) && isUsableImage(ogFallback)) {
            return ogFallback
        }
        return ""
    }

    internal fun discoverFallbackFaviconUrl(pageUrl: String): String {
        val host = fallbackHost(pageUrl)
        if (host.isEmpty()) return ""
        val encodedPath = java.net.URLEncoder.encode(host, "UTF-8").replace("+", "%20")
        val candidates = listOf(
            "https://icons.duckduckgo.com/ip3/$encodedPath.ico",
            "https://www.google.com/s2/favicons?domain=$encodedPath&sz=128",
        )
        for (candidate in candidates) {
            if (isUsableImage(candidate)) return candidate
        }
        return ""
    }

    private fun isUsableImage(url: String): Boolean = try {
        val res = transport.get(
            url = url,
            accept = "image/webp,image/png,image/jpeg,image/svg+xml,image/*,*/*;q=0.5",
            maxBytes = 512,
        )
        res.code in 200..299 && looksLikeImage(res.body, res.contentType)
    } catch (_: Exception) {
        false
    }

    companion object {
        private const val PAGE_MAX_BYTES = 512 * 1024
        private val ROOT_ICON_CANDIDATES = listOf(
            "/apple-touch-icon.png",
            "/apple-touch-icon-precomposed.png",
            "/favicon.png",
            "/favicon.svg",
            "/favicon.ico",
        )

        internal fun fallbackHost(rawUrl: String): String {
            return try {
                val uri = URI(rawUrl.trim())
                val scheme = uri.scheme?.lowercase() ?: return ""
                if (scheme != "http" && scheme != "https") return ""
                val host = uri.host?.lowercase()?.trim().orEmpty()
                if (host.isEmpty() || host == "localhost" || host.endsWith(".local") || !host.contains('.')) {
                    return ""
                }
                if (host.contains(':') || Regex("""^\d+\.\d+\.\d+\.\d+$""").matches(host)) {
                    return ""
                }
                host
            } catch (_: Exception) {
                ""
            }
        }

        internal fun originPage(feedUrl: String, siteUrl: String): String {
            val site = siteUrl.trim()
            if (isHttpUrl(site)) return site
            val root = rootUrl(feedUrl) ?: return ""
            return "$root/"
        }

        internal fun rootUrl(raw: String): String? {
            return try {
                val uri = URI(raw.trim())
                val scheme = uri.scheme?.lowercase() ?: return null
                val host = uri.host ?: return null
                if ((scheme != "http" && scheme != "https") || host.isEmpty()) return null
                val port = if (uri.port > 0) ":${uri.port}" else ""
                "$scheme://$host$port"
            } catch (_: Exception) {
                null
            }
        }

        internal fun faviconFromHtml(html: String, baseUrl: String): String =
            faviconCandidatesFromHtml(html, baseUrl).firstOrNull().orEmpty()

        internal fun faviconCandidatesFromHtml(html: String, baseUrl: String): List<String> {
            if (html.isBlank()) return emptyList()
            val doc = HtmlNode.parse(html)
            val scored = mutableListOf<Triple<String, Int, Int>>()
            var order = 0
            for (link in doc.findAll("link")) {
                val rel = link.attrs["rel"].orEmpty()
                val href = link.attrs["href"]?.trim().orEmpty()
                if (rel.isEmpty() || href.isEmpty()) continue
                var score = relScore(rel)
                if (score == 0) continue
                link.attrs["sizes"]?.let { score += sizesBonus(it) }
                val resolved = resolveUrl(baseUrl, href)
                if (!isHttpUrl(resolved)) continue
                score += formatBonus(resolved, link.attrs["type"].orEmpty())
                scored += Triple(resolved, score, order++)
            }
            return scored
                .sortedWith(compareByDescending<Triple<String, Int, Int>> { it.second }.thenBy { it.third })
                .map { it.first }
                .distinct()
        }

        internal fun metaImageFromHtml(html: String, baseUrl: String): String {
            if (html.isBlank()) return ""
            val doc = HtmlNode.parse(html)
            val metas = doc.findAll("meta")
            val targets = listOf(
                "property" to "og:image",
                "property" to "og:image:url",
                "name" to "twitter:image",
                "name" to "twitter:image:src",
            )
            for ((attr, key) in targets) {
                val hit = metas.firstOrNull { it.attrs[attr]?.equals(key, ignoreCase = true) == true }
                    ?.attrs?.get("content")?.trim().orEmpty()
                if (hit.isEmpty()) continue
                val resolved = resolveUrl(baseUrl, hit)
                if (isHttpUrl(resolved)) return resolved
            }
            return ""
        }

        private fun formatBonus(resolvedUrl: String, mimeType: String): Int {
            val mt = mimeType.lowercase()
            if (mt.contains("svg") || mt.contains("png") || mt.contains("webp")) return 2
            val path = try {
                URI(resolvedUrl).path.orEmpty().lowercase()
            } catch (_: Exception) {
                resolvedUrl.lowercase()
            }
            return when {
                path.endsWith(".png") || path.endsWith(".svg") || path.endsWith(".webp") ||
                    path.endsWith(".jpg") || path.endsWith(".jpeg") || path.endsWith(".gif") -> 2
                else -> 0
            }
        }

        private fun relScore(rel: String): Int {
            val tokens = rel.lowercase().split(Regex("""\s+""")).filter { it.isNotEmpty() }
            for (t in tokens) {
                if (t == "apple-touch-icon" || t == "apple-touch-icon-precomposed") return 100
            }
            for (t in tokens) {
                if (t == "icon") return 50
            }
            for (t in tokens) {
                if (t == "mask-icon") return 30
            }
            return 0
        }

        private fun sizesBonus(sizes: String): Int {
            val s = sizes.lowercase().trim()
            if (s.contains("any")) return 20
            var best = 0
            for (field in s.split(Regex("""\s+"""))) {
                val parts = field.split('x', limit = 2)
                if (parts.size != 2) continue
                val w = parts[0].toIntOrNull() ?: continue
                val h = parts[1].toIntOrNull() ?: continue
                if (w > 0 && h > 0 && w * h > best) best = w * h
            }
            return when {
                best >= 512 * 512 -> 16
                best >= 180 * 180 -> 12
                best >= 64 * 64 -> 8
                best >= 32 * 32 -> 4
                else -> 0
            }
        }

        internal fun looksLikeImage(head: ByteArray, contentType: String?): Boolean {
            if (head.isEmpty()) return false
            var offset = 0
            while (offset < head.size && head[offset].toInt().toChar().isWhitespace()) offset++
            if (offset + 3 <= head.size &&
                head[offset] == 0xEF.toByte() &&
                head[offset + 1] == 0xBB.toByte() &&
                head[offset + 2] == 0xBF.toByte()
            ) {
                offset += 3
            }
            val len = head.size - offset
            fun hasBytes(vararg seq: Int): Boolean {
                if (len < seq.size) return false
                for (i in seq.indices) {
                    if ((head[offset + i].toInt() and 0xFF) != seq[i]) return false
                }
                return true
            }
            if (hasBytes(0x00, 0x00, 0x01, 0x00) || // ICO
                hasBytes(0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A) || // PNG
                hasBytes(0x47, 0x49, 0x46, 0x38, 0x37, 0x61) || // GIF87a
                hasBytes(0x47, 0x49, 0x46, 0x38, 0x39, 0x61) || // GIF89a
                hasBytes(0xFF, 0xD8, 0xFF) // JPEG
            ) {
                return true
            }
            if (hasBytes(0x52, 0x49, 0x46, 0x46)) { // RIFF...WEBP
                val text = String(head, offset, minOf(len, 16), Charsets.ISO_8859_1)
                if (text.contains("WEBP")) return true
            }
            val snippet = String(head, offset, minOf(len, 512), Charsets.UTF_8).lowercase()
            if (snippet.contains("<svg")) return true
            val mediaType = contentType?.substringBefore(';')?.trim()?.lowercase().orEmpty()
            return mediaType.startsWith("image/")
        }

        internal fun resolveUrl(baseUrl: String, ref: String): String {
            return try {
                val parsed = URI(ref)
                if (parsed.isAbsolute) ref else URI(baseUrl).resolve(parsed).toString()
            } catch (_: Exception) {
                ""
            }
        }

        internal fun isHttpUrl(raw: String): Boolean {
            if (raw.isBlank()) return false
            return try {
                val u = URI(raw.trim())
                val scheme = u.scheme?.lowercase()
                (scheme == "http" || scheme == "https") && !u.host.isNullOrBlank()
            } catch (_: Exception) {
                false
            }
        }
    }
}
