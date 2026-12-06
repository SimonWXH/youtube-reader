package com.simon.youtubereader.data

import java.net.URI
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

    /**
     * Normalizes [rawUrl] identically to Go `core.CanonicalURL`:
     * trim whitespace, prepend `https:` for `//` or `https://` when scheme is absent,
     * lowercase scheme and host, strip `:80` (http) and `:443` (https), trim trailing `/`
     * on path, strip tracking query params (`utm_*`, `fbclid`, `gclid`, `msclkid`),
     * re-encode remaining query params sorted by key, and drop any `#fragment`.
     */
    fun canonicalUrl(rawUrl: String): String {
        var raw = rawUrl.trim()
        if (raw.isEmpty()) return ""
        if (raw.startsWith("//")) {
            raw = "https:$raw"
        } else if (!raw.contains("://")) {
            raw = "https://$raw"
        }

        val parsed = try {
            URI(raw)
        } catch (_: Exception) {
            return raw
        }
        val scheme = parsed.scheme?.lowercase() ?: return raw
        val rawAuthority = parsed.rawAuthority ?: ""
        var hostPart = rawAuthority
        if (scheme == "http" && hostPart.lowercase().endsWith(":80")) {
            hostPart = hostPart.dropLast(3)
        } else if (scheme == "https" && hostPart.lowercase().endsWith(":443")) {
            hostPart = hostPart.dropLast(4)
        }
        // Lowercase host (preserving any userinfo if present, though feeds rarely have it).
        val atIdx = hostPart.lastIndexOf('@')
        val normalizedAuthority = if (atIdx >= 0) {
            hostPart.substring(0, atIdx + 1) + hostPart.substring(atIdx + 1).lowercase()
        } else {
            hostPart.lowercase()
        }

        val path = (parsed.rawPath ?: "").trimEnd('/')
        val rawQuery = parsed.rawQuery
        val encodedQuery = if (!rawQuery.isNullOrEmpty()) {
            encodeFilteredQuery(rawQuery)
        } else {
            ""
        }

        return buildString {
            append(scheme)
            append("://")
            append(normalizedAuthority)
            append(path)
            if (encodedQuery.isNotEmpty()) {
                append('?')
                append(encodedQuery)
            }
        }
    }

    /** Produces `"feed:<16 hex chars>"` from [canonicalFeedUrl], matching Go `core.FeedID`. */
    fun feedId(canonicalFeedUrl: String): String = "feed:${sha256PrefixHex(canonicalFeedUrl)}"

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

    /** Produces `"art:<feedId>:<16 hex chars>"`, matching Go `core.ArticleID`. */
    fun articleId(feedId: String, dedupKey: String): String =
        "art:$feedId:${sha256PrefixHex(dedupKey)}"

    private fun sha256PrefixHex(input: String): String {
        val digest = MessageDigest.getInstance("SHA-256").digest(input.toByteArray(Charsets.UTF_8))
        return buildString(16) {
            for (i in 0 until 8) {
                val b = digest[i].toInt() and 0xff
                append(HEX_CHARS[b ushr 4])
                append(HEX_CHARS[b and 0x0f])
            }
        }
    }

    /**
     * Parses [rawQuery] the way Go's `url.ParseQuery` does, drops tracking parameters,
     * and re-encodes sorted by key using Go's `url.QueryEscape` rules.
     */
    private fun encodeFilteredQuery(rawQuery: String): String {
        val map = sortedMapOf<String, MutableList<String>>()
        for (pair in rawQuery.split('&')) {
            if (pair.isEmpty()) continue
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
