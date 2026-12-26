package com.simon.youtubereader.data

import org.json.JSONArray
import org.json.JSONObject
import java.net.URI

/** Identifies where a saved Read Later item came from, matching Go `core.ReadLaterSource`. */
enum class ReadLaterSource(val wireValue: String) {
    RAINDROP("raindrop"),
    RSS("rss"),
    MANUAL("manual"),
    ;

    companion object {
        fun fromWire(value: String?): ReadLaterSource? {
            val clean = value?.trim()?.lowercase().orEmpty()
            return entries.firstOrNull { it.wireValue == clean }
        }
    }
}

/**
 * One saved page metadata record in `youtube-reader-sync.json` under `readLater.items`,
 * matching Go `core.ReadLaterItem`. Full page bodies stay local-only in [ReadLaterLocalStore].
 */
data class ReadLaterItem(
    val id: String,
    val url: String,
    val title: String,
    val source: ReadLaterSource,
    val thumbnailUrl: String = "",
    /**
     * Optional two-line preview text. Note: Go `core.ReadLaterItem` does not yet have
     * an `Excerpt` field, so macOS rewrites of `youtube-reader-sync.json` will drop it;
     * until Go adds the field, treat synced `excerpt` values as Android-only hints.
     */
    val excerpt: String = "",
    val sourceRef: String = "",
    val starred: Boolean = false,
    val starredAt: Long = 0L,
    val createdAt: Long = 0L,
    val updatedAt: Long = 0L,
    val deleted: Boolean = false,
    val deletedAt: Long = 0L,
) {
    /** Returns a whitespace-normalized excerpt preview suitable for two-line list rows. */
    fun twoLineExcerpt(maxChars: Int = DEFAULT_EXCERPT_MAX_CHARS): String =
        formatExcerpt(excerpt, maxChars)

    fun applyStar(starred: Boolean, now: Long): ReadLaterItem {
        if (starred == this.starred) return this
        val stamp = maxOf(now, updatedAt)
        return copy(
            starred = starred,
            starredAt = if (starred) stamp else 0L,
            updatedAt = stamp,
        )
    }

    fun applyDelete(now: Long): ReadLaterItem {
        val stamp = maxOf(now, updatedAt)
        val delAt = if (deletedAt != 0L) minOf(deletedAt, stamp) else stamp
        return copy(
            deleted = true,
            deletedAt = delAt,
            updatedAt = stamp,
        )
    }

    fun isWithinUndoWindow(now: Long, windowMillis: Long = UNDO_WINDOW_MILLIS): Boolean =
        deleted && deletedAt > 0L && now >= deletedAt && (now - deletedAt) <= windowMillis

    fun undoDelete(now: Long): ReadLaterItem {
        if (!deleted) return this
        val stamp = maxOf(now, updatedAt + 1L)
        return copy(
            deleted = false,
            deletedAt = 0L,
            updatedAt = stamp,
        )
    }

    fun toJson(): JSONObject = JSONObject().apply {
        put("id", id)
        put("url", url)
        put("title", title)
        if (thumbnailUrl.isNotEmpty()) put("thumbnailUrl", thumbnailUrl)
        if (excerpt.isNotEmpty()) put("excerpt", excerpt)
        put("source", source.wireValue)
        if (sourceRef.isNotEmpty()) put("sourceRef", sourceRef)
        put("starred", starred)
        if (starredAt > 0L) put("starredAt", starredAt)
        put("createdAt", createdAt)
        put("updatedAt", updatedAt)
        if (deleted) put("deleted", true)
        if (deletedAt > 0L) put("deletedAt", deletedAt)
    }

    companion object {
        const val UNDO_WINDOW_MILLIS: Long = 8_000L
        const val DEFAULT_EXCERPT_MAX_CHARS: Int = 120

        fun formatExcerpt(raw: String, maxChars: Int = DEFAULT_EXCERPT_MAX_CHARS): String {
            val collapsed = raw.replace(Regex("\\s+"), " ").trim()
            if (collapsed.isEmpty() || maxChars <= 0) return ""
            if (collapsed.length <= maxChars) return collapsed
            return collapsed.take(maxChars).trimEnd() + "…"
        }

        fun fromJson(keyId: String, obj: JSONObject): ReadLaterItem? {
            val id = obj.optString("id", keyId).ifEmpty { keyId }
            val url = obj.optString("url", "").trim()
            val source = ReadLaterSource.fromWire(obj.optString("source", "")) ?: return null
            if (id.isEmpty() || url.isEmpty()) return null
            return ReadLaterItem(
                id = id,
                url = url,
                title = obj.optString("title", "").trim(),
                thumbnailUrl = obj.optString("thumbnailUrl", "").trim(),
                excerpt = obj.optString("excerpt", "").trim(),
                source = source,
                sourceRef = obj.optString("sourceRef", "").trim(),
                starred = obj.optBoolean("starred", false),
                starredAt = SyncFile.optLong(obj, "starredAt"),
                createdAt = SyncFile.optLong(obj, "createdAt"),
                updatedAt = SyncFile.optLong(obj, "updatedAt"),
                deleted = obj.optBoolean("deleted", false),
                deletedAt = SyncFile.optLong(obj, "deletedAt"),
            )
        }
    }
}

/**
 * One selected passage inside a saved page's extracted body: a Unicode rune
 * (code point) range of one block's display text, matching Go `core.ReadLaterHighlightRange`.
 */
data class ReadLaterHighlightRange(
    val block: Int,
    val start: Int,
    val end: Int,
) {
    fun toJson(): JSONObject = JSONObject()
        .put("block", block)
        .put("start", start)
        .put("end", end)

    companion object {
        fun fromJson(obj: JSONObject): ReadLaterHighlightRange = ReadLaterHighlightRange(
            block = obj.optInt("block", -1),
            start = obj.optInt("start", -1),
            end = obj.optInt("end", -1),
        )
    }
}

/**
 * One saved highlight (and optional note) on a saved page, matching Go `core.ReadLaterHighlight`.
 * Several ranges share one highlight when the reader selected across paragraphs.
 */
data class ReadLaterHighlight(
    val id: String,
    val itemId: String,
    val ranges: List<ReadLaterHighlightRange>,
    val quote: String = "",
    val color: String = DEFAULT_COLOR,
    val note: String = "",
    val createdAt: Long = 0L,
    val updatedAt: Long = 0L,
    val deleted: Boolean = false,
    val deletedAt: Long = 0L,
) {
    fun applyDelete(now: Long): ReadLaterHighlight {
        val stamp = maxOf(now, updatedAt)
        val delAt = if (deletedAt != 0L) minOf(deletedAt, stamp) else stamp
        return copy(
            deleted = true,
            deletedAt = delAt,
            updatedAt = stamp,
        )
    }

    fun withColor(nextColor: String, now: Long): ReadLaterHighlight {
        val clean = nextColor.trim().ifEmpty { DEFAULT_COLOR }
        val stamp = maxOf(now, updatedAt + 1L)
        return copy(color = clean, updatedAt = stamp)
    }

    fun toJson(): JSONObject = JSONObject().apply {
        put("id", id)
        put("itemId", itemId)
        val arr = JSONArray()
        ranges.forEach { arr.put(it.toJson()) }
        put("ranges", arr)
        if (quote.isNotEmpty()) put("quote", quote)
        if (color.isNotEmpty()) put("color", color)
        put("createdAt", createdAt)
        put("updatedAt", updatedAt)
        if (deleted) put("deleted", true)
        if (deletedAt > 0L) put("deletedAt", deletedAt)
    }

    companion object {
        const val DEFAULT_COLOR = "yellow"
        val SUPPORTED_COLORS = listOf("yellow", "blue", "green", "pink")

        fun fromJson(keyId: String, obj: JSONObject): ReadLaterHighlight? {
            val id = obj.optString("id", keyId).ifEmpty { keyId }
            val itemId = obj.optString("itemId", "").trim()
            val arr = obj.optJSONArray("ranges") ?: return null
            val parsedRanges = ArrayList<ReadLaterHighlightRange>(arr.length())
            for (i in 0 until arr.length()) {
                val r = arr.optJSONObject(i) ?: continue
                parsedRanges += ReadLaterHighlightRange.fromJson(r)
            }
            val normalized = ReadLaterIdentity.normalizeRanges(parsedRanges)
            if (id.isEmpty() || itemId.isEmpty() || normalized.isEmpty()) return null
            return ReadLaterHighlight(
                id = id,
                itemId = itemId,
                ranges = normalized,
                quote = obj.optString("quote", "").trim(),
                color = obj.optString("color", DEFAULT_COLOR).trim().ifEmpty { DEFAULT_COLOR },
                // Notes stay local (read_later_cache.json); macOS ReadLaterHighlight has no note field.
                note = "",
                createdAt = SyncFile.optLong(obj, "createdAt"),
                updatedAt = SyncFile.optLong(obj, "updatedAt"),
                deleted = obj.optBoolean("deleted", false),
                deletedAt = SyncFile.optLong(obj, "deletedAt"),
            )
        }
    }
}

/** Local-only extracted body for a Read Later item, never written to the sync file. */
data class ReadLaterExtraction(
    val itemId: String,
    val url: String = "",
    val title: String = "",
    val sanitizedHtml: String = "",
    val baseUrl: String = "",
    val author: String = "",
    val datePublished: String = "",
    val leadImageUrl: String = "",
    /**
     * Optional two-line preview text. Note: Go `core.ReadLaterItem` does not yet have
     * an `Excerpt` field, so macOS rewrites of `youtube-reader-sync.json` will drop it;
     * until Go adds the field, treat synced `excerpt` values as Android-only hints.
     */
    val excerpt: String = "",
    val wordCount: Int = 0,
    val fetchedAt: Long = 0L,
    val errorKind: String = "",
    val retryAfterAt: Long = 0L,
) {
    fun succeeded(): Boolean = errorKind.isBlank() && sanitizedHtml.isNotBlank()
}

/** Deterministic ID, range normalization, and sync tie-breaking rules matching Go `core/read_later_model.go`. */
object ReadLaterIdentity {

    fun itemId(canonicalUrl: String): String =
        "later:${RssIdentity.sha256PrefixHex(canonicalUrl)}"

    fun newItem(
        rawUrl: String,
        title: String,
        source: ReadLaterSource,
        sourceRef: String = "",
        thumbnailUrl: String = "",
        now: Long = System.currentTimeMillis(),
    ): ReadLaterItem? {
        val canonical = RssIdentity.canonicalUrl(rawUrl)
        if (canonical.isEmpty() || !isHttpUrl(canonical)) return null
        val stamp = if (now > 0L) now else System.currentTimeMillis()
        val cleanTitle = title.trim().ifEmpty { hostOf(canonical).ifEmpty { canonical } }
        val cleanThumb = thumbnailUrl.trim().takeIf { isHttpUrl(it) }.orEmpty()
        return ReadLaterItem(
            id = itemId(canonical),
            url = canonical,
            title = cleanTitle,
            thumbnailUrl = cleanThumb,
            source = source,
            sourceRef = sourceRef.trim(),
            createdAt = stamp,
            updatedAt = stamp,
        )
    }

    fun fromRssArticle(article: ArticleItem, now: Long = System.currentTimeMillis()): ReadLaterItem? {
        val link = article.link.trim()
        if (link.isEmpty()) return null
        return newItem(
            rawUrl = link,
            title = article.title,
            source = ReadLaterSource.RSS,
            sourceRef = article.id,
            thumbnailUrl = article.heroImageUrl,
            now = now,
        )
    }

    /** Sorts and merges overlapping or adjacent ranges per block, matching Go `NormalizeReadLaterHighlightRanges`. */
    fun normalizeRanges(ranges: List<ReadLaterHighlightRange>): List<ReadLaterHighlightRange> {
        val clean = ranges
            .filter { it.block >= 0 && it.start >= 0 && it.end > it.start }
            .sortedWith(compareBy<ReadLaterHighlightRange> { it.block }.thenBy { it.start })
        val out = ArrayList<ReadLaterHighlightRange>(clean.size)
        for (r in clean) {
            val last = out.lastOrNull()
            if (last != null && last.block == r.block && r.start <= last.end) {
                if (r.end > last.end) {
                    out[out.lastIndex] = last.copy(end = r.end)
                }
                continue
            }
            out += r
        }
        return out
    }

    fun newHighlight(
        itemId: String,
        ranges: List<ReadLaterHighlightRange>,
        quote: String,
        color: String = ReadLaterHighlight.DEFAULT_COLOR,
        note: String = "",
        now: Long = System.currentTimeMillis(),
    ): ReadLaterHighlight? {
        val cleanItem = itemId.trim()
        val normalized = normalizeRanges(ranges)
        if (cleanItem.isEmpty() || normalized.isEmpty()) return null
        val stamp = if (now > 0L) now else System.currentTimeMillis()
        val cleanColor = color.trim().ifEmpty { ReadLaterHighlight.DEFAULT_COLOR }
        val key = buildString {
            append(cleanItem)
            for (r in normalized) {
                append('|').append(r.block).append(':').append(r.start).append('-').append(r.end)
            }
        }
        return ReadLaterHighlight(
            id = "hl:${RssIdentity.sha256PrefixHex(key)}",
            itemId = cleanItem,
            ranges = normalized,
            quote = quote.trim(),
            color = cleanColor,
            note = note.trim(),
            createdAt = stamp,
            updatedAt = stamp,
        )
    }

    fun itemWins(incoming: ReadLaterItem, existing: ReadLaterItem): Boolean =
        if (incoming.updatedAt != existing.updatedAt) {
            incoming.updatedAt > existing.updatedAt
        } else {
            incoming.deleted && !existing.deleted
        }

    fun highlightWins(incoming: ReadLaterHighlight, existing: ReadLaterHighlight): Boolean =
        if (incoming.updatedAt != existing.updatedAt) {
            incoming.updatedAt > existing.updatedAt
        } else {
            incoming.deleted && !existing.deleted
        }

    fun hostOf(rawUrl: String): String = try {
        val host = URI(rawUrl.trim()).host.orEmpty().lowercase()
        host.removePrefix("www.")
    } catch (_: Exception) {
        ""
    }

    fun isHttpUrl(rawUrl: String): Boolean = try {
        val uri = URI(rawUrl.trim())
        val scheme = uri.scheme?.lowercase()
        (scheme == "http" || scheme == "https") && !uri.host.isNullOrBlank()
    } catch (_: Exception) {
        false
    }

    /** Estimates reading minutes at 200 words (or 400 CJK chars) per minute, matching macOS. */
    fun readingMinutes(wordCount: Int): Int =
        if (wordCount <= 0) 0 else maxOf(1, (wordCount + 199) / 200)

    fun estimateWordCount(plainText: String): Int {
        if (plainText.isBlank()) return 0
        var cjk = 0
        var latinWords = 0
        var inWord = false
        var i = 0
        while (i < plainText.length) {
            val cp = plainText.codePointAt(i)
            i += Character.charCount(cp)
            val isCjk = cp in 0x4E00..0x9FFF || cp in 0x3400..0x4DBF || cp in 0x3040..0x30FF || cp in 0xAC00..0xD7AF
            when {
                isCjk -> {
                    cjk++
                    if (inWord) inWord = false
                }
                Character.isLetterOrDigit(cp) -> {
                    if (!inWord) {
                        latinWords++
                        inWord = true
                    }
                }
                else -> inWord = false
            }
        }
        return cjk + latinWords
    }
}
