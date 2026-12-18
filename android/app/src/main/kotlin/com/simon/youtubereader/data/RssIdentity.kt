package com.simon.youtubereader.data

import java.io.ByteArrayOutputStream
import java.net.URLDecoder
import java.security.MessageDigest

/**
 * Deterministic feed and article identity matching the macOS Go client (`core/rss_model.go`).
 *
 * Every article id derived here must match the macOS client byte-for-byte so
 * `rss.readStates` entries in `youtube-reader-sync.json` line up across devices.
 */
object RssIdentity {

    private val trackingKeys = setOf("fbclid", "gclid", "msclkid")

    private enum class EscapeMode { PATH, HOST }

    private val hostSubDelims = setOf(
        '!', '$', '&', '\'', '(', ')', '*', '+', ',', ';', '=', ':', '[', ']', '<', '>', '"',
    )
    private val pathSubDelims = setOf('!', '$', '&', '\'', '(', ')', '*', '+', ',', ';', '=', ':', '@', '[', ']')
    private val reservedChars = setOf('$', '&', '+', ',', '/', ':', ';', '=', '?', '@')

    /**
     * Normalizes [rawUrl] identically to Go `core.CanonicalURL`:
     * trim whitespace, prepend `https:` for `//` or `https://` when scheme is absent,
     * lowercase scheme and host, strip `:80` (http) and `:443` (https), trim trailing `/`
     * on path, strip tracking query params (`utm_*`, `fbclid`, `gclid`, `msclkid`),
     * re-encode remaining query params sorted by key, and drop any `#fragment`.
     *
     * Parsing and escaping follow Go's `net/url` (`url.Parse` + `URL.String`) rather
     * than `java.net.URI`, which rejects URLs Go accepts and keeps already-escaped
     * paths verbatim. Any input Go's parser rejects is returned unchanged, as Go does.
     */
    fun canonicalUrl(rawUrl: String): String {
        var raw = rawUrl.trim()
        if (raw.isEmpty()) return ""
        if (raw.startsWith("//")) {
            raw = "https:$raw"
        } else if (!raw.contains("://")) {
            raw = "https://$raw"
        }

        val hashIdx = raw.indexOf('#')
        val fragment = if (hashIdx >= 0) raw.substring(hashIdx + 1) else ""
        val address = if (hashIdx >= 0) raw.substring(0, hashIdx) else raw
        if (address.any { it.code < 0x20 || it.code == 0x7f }) return raw
        if (fragment.isNotEmpty() && unescape(fragment) == null) return raw

        val schemeEnd = schemeEnd(address) ?: return raw
        val scheme = address.substring(0, schemeEnd).lowercase()
        var rest = address.substring(schemeEnd + 1)

        val forceQuery = rest.endsWith("?") && rest.count { it == '?' } == 1
        if (forceQuery) rest = rest.dropLast(1)
        val queryIdx = rest.indexOf('?')
        val rawQuery = if (queryIdx >= 0) rest.substring(queryIdx + 1) else ""
        val addressAndPath = if (queryIdx >= 0) rest.substring(0, queryIdx) else rest
        val encodedQuery = if (rawQuery.isNotEmpty()) encodeFilteredQuery(rawQuery) else ""
        if (!addressAndPath.startsWith("//")) {
            return buildString {
                append(scheme)
                append(':')
                append(addressAndPath)
                appendQuery(encodedQuery, forceQuery)
            }
        }

        val afterSlashes = addressAndPath.substring(2)
        val slashIdx = afterSlashes.indexOf('/')
        val authority = if (slashIdx >= 0) afterSlashes.substring(0, slashIdx) else afterSlashes
        val rawPath = if (slashIdx >= 0) afterSlashes.substring(slashIdx) else ""

        val atIdx = authority.lastIndexOf('@')
        val userInfo = if (atIdx >= 0) authority.substring(0, atIdx) else ""
        val hostPort = if (atIdx >= 0) authority.substring(atIdx + 1) else authority
        val host = canonicalHost(hostPort, scheme) ?: return raw
        val path = canonicalPath(rawPath) ?: return raw

        return buildString {
            append(scheme)
            append("://")
            if (userInfo.isNotEmpty()) {
                append(userInfo)
                append('@')
            }
            append(host)
            append(path)
            appendQuery(encodedQuery, forceQuery)
        }
    }

    private fun StringBuilder.appendQuery(encodedQuery: String, forceQuery: Boolean) {
        if (encodedQuery.isNotEmpty()) {
            append('?')
            append(encodedQuery)
        } else if (forceQuery) {
            append('?')
        }
    }

    /**
     * Determines the deduplication key for an item, matching Go `core.ArticleDeduplicationKey`:
     * trimmed [guid] -> `canonicalUrl(link)` -> trimmed [title] -> `"empty"`.
     */
    fun articleDeduplicationKey(guid: String, link: String, title: String): String {
        val g = guid.trim()
        if (g.isNotEmpty()) return g
        val l = link.trim()
        if (l.isNotEmpty()) return canonicalUrl(l)
        val t = title.trim()
        if (t.isNotEmpty()) return t
        return "empty"
    }

    /** Produces `"feed:<16 hex chars>"`, matching Go `core.FeedID`. */
    fun feedId(canonicalFeedUrl: String): String =
        "feed:${sha256PrefixHex(canonicalFeedUrl)}"

    /** Produces `"art:<feedId>:<16 hex chars>"`, matching Go `core.ArticleID`. */
    fun articleId(feedId: String, dedupKey: String): String =
        "art:$feedId:${sha256PrefixHex(dedupKey)}"

    internal fun sha256PrefixHex(input: String): String {
        val digest = MessageDigest.getInstance("SHA-256").digest(input.toByteArray(Charsets.UTF_8))
        return buildString(16) {
            for (i in 0 until 8) {
                val b = digest[i].toInt() and 0xff
                append(HEX_CHARS[b ushr 4])
                append(HEX_CHARS[b and 0x0f])
            }
        }
    }

    /** Index of the `:` that ends a valid scheme, mirroring Go `url.getScheme`. */
    private fun schemeEnd(address: String): Int? {
        for (i in address.indices) {
            val c = address[i]
            when {
                c in 'a'..'z' || c in 'A'..'Z' -> Unit
                c in '0'..'9' || c == '+' || c == '-' || c == '.' -> if (i == 0) return null
                c == ':' -> return if (i == 0) null else i
                else -> return null
            }
        }
        return null
    }

    /** Go `url.parseHost` + `CanonicalURL` host normalization; null means Go rejects the URL. */
    private fun canonicalHost(hostPort: String, scheme: String): String? {
        if (hostPort.startsWith("[")) {
            val closeIdx = hostPort.lastIndexOf(']')
            if (closeIdx < 0) return null
            if (!validOptionalPort(hostPort.substring(closeIdx + 1))) return null
        } else {
            if (hostPort.lastIndexOf('[') >= 0) return null
            val firstColon = hostPort.indexOf(':')
            if (firstColon >= 0) {
                val lastColon = hostPort.lastIndexOf(':')
                val colon = if (firstColon == lastColon || (scheme != "http" && scheme != "https")) {
                    lastColon
                } else {
                    return null
                }
                if (!validOptionalPort(hostPort.substring(colon))) return null
            }
        }
        val decoded = unescape(hostPort, host = true) ?: return null
        var host = decoded.lowercase()
        if (scheme == "http" && host.endsWith(":80")) {
            host = host.dropLast(3)
        } else if (scheme == "https" && host.endsWith(":443")) {
            host = host.dropLast(4)
        }
        return escape(host, EscapeMode.HOST)
    }

    /**
     * Go `URL.EscapedPath` after `CanonicalURL` trimmed trailing slashes: an
     * already-valid escaped path is kept verbatim, anything else is re-escaped.
     * Null means Go rejects the URL.
     */
    private fun canonicalPath(rawPath: String): String? {
        val decoded = unescape(rawPath) ?: return null
        val trimmed = decoded.trimEnd('/')
        if (rawPath.isNotEmpty() && trimmed == decoded && validEncodedPath(rawPath)) return rawPath
        return escape(trimmed, EscapeMode.PATH)
    }

    private fun validEncodedPath(value: String): Boolean {
        for (ch in value) {
            if (ch == '%' || ch in pathSubDelims) continue
            if (shouldEscape(ch.code, EscapeMode.PATH)) return false
        }
        return true
    }

    private fun validOptionalPort(port: String): Boolean {
        if (port.isEmpty()) return true
        if (port[0] != ':') return false
        return port.substring(1).all { it in '0'..'9' }
    }

    /**
     * Go `url.unescape`: percent-decodes escape sequences and returns null for any
     * escape Go rejects. Host mode additionally rejects escapes of ASCII bytes.
     */
    private fun unescape(value: String, host: Boolean = false): String? {
        val input = value.toByteArray(Charsets.UTF_8)
        val out = ByteArrayOutputStream(input.size)
        var i = 0
        while (i < input.size) {
            val b = input[i].toInt() and 0xff
            if (b == '%'.code) {
                if (i + 2 >= input.size) return null
                val hi = hexValue(input[i + 1])
                val lo = hexValue(input[i + 2])
                if (hi < 0 || lo < 0) return null
                if (host && hi < 8 && (hi shl 4 or lo) != 0x25) return null
                out.write((hi shl 4) or lo)
                i += 3
            } else {
                if (host && b < 0x80 && shouldEscape(b, EscapeMode.HOST)) return null
                out.write(b)
                i++
            }
        }
        return out.toString(Charsets.UTF_8.name())
    }

    private fun hexValue(byte: Byte): Int {
        val c = byte.toInt() and 0xff
        return when (c) {
            in '0'.code..'9'.code -> c - '0'.code
            in 'a'.code..'f'.code -> c - 'a'.code + 10
            in 'A'.code..'F'.code -> c - 'A'.code + 10
            else -> -1
        }
    }

    /** Go `url.escape` for path and host modes. */
    private fun escape(value: String, mode: EscapeMode): String {
        val bytes = value.toByteArray(Charsets.UTF_8)
        val sb = StringBuilder(bytes.size)
        for (byte in bytes) {
            val c = byte.toInt() and 0xff
            if (shouldEscape(c, mode)) {
                sb.append('%')
                sb.append(HEX_UPPER[c ushr 4])
                sb.append(HEX_UPPER[c and 0x0f])
            } else {
                sb.append(c.toChar())
            }
        }
        return sb.toString()
    }

    /** Go `url.shouldEscape` for path and host modes. */
    private fun shouldEscape(c: Int, mode: EscapeMode): Boolean {
        val ch = c.toChar()
        if (ch in 'a'..'z' || ch in 'A'..'Z' || ch in '0'..'9') return false
        if (mode == EscapeMode.HOST && ch in hostSubDelims) return false
        if (ch == '-' || ch == '_' || ch == '.' || ch == '~') return false
        if (ch in reservedChars) return mode != EscapeMode.PATH || ch == '?'
        return true
    }

    /**
     * Parses [rawQuery] the way Go's `url.ParseQuery` does, drops tracking parameters,
     * and re-encodes sorted by key using Go's `url.QueryEscape` rules.
     */
    private fun encodeFilteredQuery(rawQuery: String): String {
        val map = sortedMapOf<String, MutableList<String>>()
        for (pair in rawQuery.split('&')) {
            if (pair.isEmpty() || pair.contains(';')) continue
            val eqIdx = pair.indexOf('=')
            val rawKey = if (eqIdx >= 0) pair.substring(0, eqIdx) else pair
            val rawVal = if (eqIdx >= 0) pair.substring(eqIdx + 1) else ""
            val key = try {
                URLDecoder.decode(rawKey, "UTF-8")
            } catch (_: Exception) {
                continue
            }
            val lower = key.lowercase()
            if (lower.startsWith("utm_") || lower in trackingKeys) continue
            val value = try {
                URLDecoder.decode(rawVal, "UTF-8")
            } catch (_: Exception) {
                continue
            }
            map.getOrPut(key) { mutableListOf() }.add(value)
        }
        if (map.isEmpty()) return ""
        val sb = StringBuilder()
        for ((key, values) in map) {
            val escapedKey = goQueryEscape(key)
            for (value in values) {
                if (sb.isNotEmpty()) sb.append('&')
                sb.append(escapedKey)
                sb.append('=')
                sb.append(goQueryEscape(value))
            }
        }
        return sb.toString()
    }

    /** Matches Go's `url.QueryEscape`: unreserved `A-Za-z0-9-_.~`, space as `+`, else `%XX`. */
    private fun goQueryEscape(s: String): String {
        val bytes = s.toByteArray(Charsets.UTF_8)
        val sb = StringBuilder(bytes.size)
        for (byte in bytes) {
            val c = byte.toInt() and 0xff
            when {
                c in 'a'.code..'z'.code ||
                    c in 'A'.code..'Z'.code ||
                    c in '0'.code..'9'.code ||
                    c == '-'.code || c == '_'.code || c == '.'.code || c == '~'.code -> sb.append(c.toChar())
                c == ' '.code -> sb.append('+')
                else -> {
                    sb.append('%')
                    sb.append(HEX_UPPER[c ushr 4])
                    sb.append(HEX_UPPER[c and 0x0f])
                }
            }
        }
        return sb.toString()
    }

    private const val HEX_CHARS = "0123456789abcdef"
    private const val HEX_UPPER = "0123456789ABCDEF"
}
