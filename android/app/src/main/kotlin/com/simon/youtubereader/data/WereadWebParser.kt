package com.simon.youtubereader.data

import org.json.JSONArray
import org.json.JSONObject

/** Why a WeRead request failed, in the terms the UI needs to show a recovery path. */
sealed class WereadException(message: String) : Exception(message) {
    data object CookieExpired : WereadException("weread cookie expired")
    data object CookieInvalid : WereadException("weread cookie invalid")
    data class Network(val detail: String? = null) : WereadException("weread network error")
    data class Server(val detail: String? = null) : WereadException("weread server error")
}

/**
 * Parsers for the public WeRead web endpoints, ported from `core/weread_web.go`
 * and `core/weread_parse.go`. Unknown fields are ignored and numeric fields
 * accept the several spellings the web builds return.
 */
object WereadWebParser {
    data class ReadInfoResult(
        val readingTime: Long,
        val totalReadDay: Int,
        val readingProgress: Int,
        val finished: Boolean,
        val lastReadDate: Long,
        val days: List<WereadReadingDay>,
    )

    data class ReviewsPage(
        val notes: List<WereadNote>,
        val hasMore: Boolean,
        val syncKey: Long,
    )

    fun parseNotebooks(raw: String): List<WereadBook> {
        val root = JSONObject(raw)
        val arr = root.optJSONArray("books") ?: return emptyList()
        val out = ArrayList<WereadBook>(arr.length())
        for (i in 0 until arr.length()) {
            val obj = arr.optJSONObject(i) ?: continue
            val bookId = flexString(obj, "bookId")
            if (bookId.isEmpty()) continue
            val book = obj.optJSONObject("book")
            out += WereadBook(
                id = "weread:$bookId",
                bookId = bookId,
                title = book?.optString("title", "") ?: "",
                author = book?.optString("author", "") ?: "",
                coverUrl = book?.optString("cover", "") ?: "",
                readingProgress = flexInt(obj, "readingProgress"),
                markedStatus = flexInt(obj, "markedStatus"),
                noteCount = flexInt(obj, "noteCount"),
                reviewCount = flexInt(obj, "reviewCount"),
                bookmarkCount = flexInt(obj, "bookmarkCount"),
                sort = flexLong(obj, "sort"),
            )
        }
        return out
    }

    fun parseShelf(raw: String): List<WereadBook> {
        val root = JSONObject(raw)
        val arr = root.optJSONArray("books") ?: return emptyList()
        val out = ArrayList<WereadBook>(arr.length())
        for (i in 0 until arr.length()) {
            val obj = arr.optJSONObject(i) ?: continue
            val bookId = flexString(obj, "bookId")
            if (bookId.isEmpty() || bookId.startsWith("MP_WXS_")) continue
            val nested = obj.optJSONObject("book")
            val title = obj.optString("title", "").ifEmpty { nested?.optString("title", "") ?: "" }
            val author = obj.optString("author", "").ifEmpty { nested?.optString("author", "") ?: "" }
            val cover = obj.optString("cover", "").ifEmpty { nested?.optString("cover", "") ?: "" }
            val sort = maxOf(
                flexLong(obj, "sort"),
                flexLong(obj, "readUpdateTime"),
                flexLong(obj, "updateTime"),
            )
            val markedStatus = flexInt(obj, "markedStatus")
            val finished = flexLong(obj, "finishReading") != 0L ||
                flexLong(obj, "finished") != 0L ||
                markedStatus == 1
            out += WereadBook(
                id = "weread:$bookId",
                bookId = bookId,
                title = title,
                author = author,
                coverUrl = cover,
                readingProgress = flexInt(obj, "readingProgress"),
                markedStatus = markedStatus,
                sort = sort,
                category = primaryCategory(obj.optString("category", "")),
                finished = finished,
            )
        }
        return out
    }

    fun parseReadInfo(bookId: String, raw: String): ReadInfoResult {
        val root = JSONObject(raw)
        val readingTime = flexLong(root, "readingTime")
        val totalReadDay = flexInt(root, "totalReadDay")
        val progress = flexInt(root, "readingProgress")
        val finished = flexLong(root, "finishedDate") > 0L || flexInt(root, "markedStatus") == 1
        val days = ArrayList<WereadReadingDay>()
        val seenDayToIndex = HashMap<Int, Int>()
        var lastReadDate = 0L
        val rows = root.optJSONObject("readDetail")?.optJSONArray("data")
        if (rows != null) {
            for (i in 0 until rows.length()) {
                if (days.size >= MAX_DAY_ROWS) break
                val row = rows.optJSONObject(i) ?: continue
                val day = WereadTime.readDayKey(flexLong(row, "readDate"))
                if (day <= 0) continue
                val seconds = flexLong(row, "readTime").coerceAtLeast(0L)
                val existingIndex = seenDayToIndex[day]
                if (existingIndex != null) {
                    val prev = days[existingIndex]
                    days[existingIndex] = prev.copy(seconds = prev.seconds + seconds)
                } else {
                    seenDayToIndex[day] = days.size
                    days += WereadReadingDay(bookId, day, seconds)
                }
                if (day > lastReadDate) lastReadDate = day.toLong()
            }
        }
        return ReadInfoResult(readingTime, totalReadDay, progress, finished, lastReadDate, days)
    }

    fun parseBookmarks(bookId: String, raw: String): List<WereadNote> {
        val root = JSONObject(raw)
        val chapterNames = HashMap<String, String>()
        root.optJSONArray("chapters")?.let { chapters ->
            for (i in 0 until chapters.length()) {
                val c = chapters.optJSONObject(i) ?: continue
                chapterNames[flexString(c, "chapterUid")] = c.optString("title", "")
            }
        }
        val updated = root.optJSONArray("updated") ?: return emptyList()
        val out = ArrayList<WereadNote>(updated.length())
        for (i in 0 until updated.length()) {
            val b = updated.optJSONObject(i) ?: continue
            val bookmarkId = flexString(b, "bookmarkId")
            // Some replies omit type on real highlights; only an explicit type 0 is a bookmark.
            val hasType = b.has("type") && !b.isNull("type")
            if (bookmarkId.isEmpty() || (hasType && flexInt(b, "type") == 0)) continue
            val chapterUid = flexString(b, "chapterUid")
            val noteBookId = flexString(b, "bookId").ifEmpty { bookId }
            out += WereadNote(
                id = "hl:$bookmarkId",
                bookId = noteBookId,
                kind = WereadNoteKind.HIGHLIGHT,
                content = b.optString("markText", ""),
                chapterUid = chapterUid,
                chapterName = chapterNames[chapterUid].orEmpty(),
                range = b.optString("range", ""),
                colorStyle = flexString(b, "colorStyle"),
                createTime = flexLong(b, "createTime"),
            )
        }
        return out
    }

    fun parseReviews(bookId: String, raw: String): ReviewsPage {
        val root = JSONObject(raw)
        val arr = root.optJSONArray("reviews") ?: JSONArray()
        val notes = ArrayList<WereadNote>(arr.length())
        for (i in 0 until arr.length()) {
            val entry = arr.optJSONObject(i) ?: continue
            val r = entry.optJSONObject("review") ?: continue
            val reviewId = r.optString("reviewId", "")
            if (reviewId.isEmpty()) continue
            val abstractText = r.optString("abstract", "")
            val range = r.optString("range", "")
            val chapterName = r.optString("chapterName", "")
            val kind = if (abstractText.isNotEmpty() || range.isNotEmpty() || chapterName.isNotEmpty()) {
                WereadNoteKind.THOUGHT
            } else {
                WereadNoteKind.REVIEW
            }
            val star = if (r.has("star") && !r.isNull("star")) flexInt(r, "star") else -1
            notes += WereadNote(
                id = "rv:$reviewId",
                bookId = bookId,
                kind = kind,
                content = r.optString("content", ""),
                abstract = abstractText,
                chapterUid = flexString(r, "chapterUid"),
                chapterIdx = flexInt(r, "chapterIdx"),
                chapterName = chapterName,
                range = range,
                star = star,
                isFinish = r.optBoolean("isFinish", false),
                createTime = flexLong(r, "createTime"),
            )
        }
        return ReviewsPage(
            notes = notes,
            hasMore = flexInt(root, "hasMore") == 1,
            syncKey = flexLong(root, "synckey"),
        )
    }

    fun parsePopularHighlights(bookId: String, raw: String, limit: Int = 20): List<WereadPopularHighlight> {
        val root = JSONObject(raw)
        val best = root.optJSONObject("bestBookMarks")
        val bestItems = best?.optJSONArray("items")
        val items = if (bestItems != null && bestItems.length() > 0) {
            bestItems
        } else {
            root.optJSONArray("items") ?: JSONArray()
        }
        val bestChapters = best?.optJSONArray("chapters")
        val chapters = if (bestChapters != null && bestChapters.length() > 0) {
            bestChapters
        } else {
            root.optJSONArray("chapters") ?: JSONArray()
        }
        val chapterNames = HashMap<String, String>()
        for (i in 0 until chapters.length()) {
            val c = chapters.optJSONObject(i) ?: continue
            chapterNames[flexString(c, "chapterUid")] = c.optString("title", "")
        }
        val out = ArrayList<WereadPopularHighlight>(items.length())
        for (i in 0 until items.length()) {
            val item = items.optJSONObject(i) ?: continue
            val markText = item.optString("markText", "")
            if (markText.trim().isEmpty()) continue
            val chapterUid = flexString(item, "chapterUid")
            val rawId = flexString(item, "bookmarkId").ifEmpty {
                "$bookId:$i:${item.optString("range", "")}"
            }
            val chapterTitle = item.optString("chapterTitle", "").ifEmpty {
                chapterNames[chapterUid].orEmpty()
            }
            out += WereadPopularHighlight(
                id = "pop:$bookId:$rawId",
                bookId = bookId,
                chapterUid = chapterUid,
                chapterTitle = chapterTitle,
                markText = markText,
                totalCount = flexInt(item, "totalCount"),
                range = item.optString("range", ""),
            )
        }
        val sorted = out.sortedWith(
            compareByDescending<WereadPopularHighlight> { it.totalCount }.thenBy { it.id },
        )
        return if (limit > 0 && sorted.size > limit) sorted.take(limit) else sorted
    }

    fun primaryCategory(value: String): String {
        val trimmed = value.trim()
        if (trimmed.isEmpty()) return ""
        val cut = trimmed.indexOf('-')
        return (if (cut >= 0) trimmed.substring(0, cut) else trimmed).trim()
    }

    fun flexString(obj: JSONObject, key: String): String {
        if (!obj.has(key) || obj.isNull(key)) return ""
        return when (val v = obj.opt(key)) {
            is String -> v
            is Number -> v.toString()
            is Boolean -> v.toString()
            else -> ""
        }
    }

    fun flexLong(obj: JSONObject, key: String): Long {
        if (!obj.has(key) || obj.isNull(key)) return 0L
        return when (val v = obj.opt(key)) {
            is Number -> v.toLong()
            is Boolean -> if (v) 1L else 0L
            is String -> {
                val s = v.trim()
                if (s.isEmpty() || s == "null") 0L
                else s.toLongOrNull() ?: s.toDoubleOrNull()?.toLong() ?: 0L
            }
            else -> 0L
        }
    }

    fun flexInt(obj: JSONObject, key: String): Int = flexLong(obj, key).toInt()

    private const val MAX_DAY_ROWS = 100_000
}
