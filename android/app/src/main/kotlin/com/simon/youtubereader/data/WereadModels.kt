package com.simon.youtubereader.data

import org.json.JSONArray
import org.json.JSONObject
import java.util.Calendar
import java.util.TimeZone

/** The three note kinds the WeRead web API separates; bookmarks are counted, never listed. */
enum class WereadNoteKind(val wire: String) {
    HIGHLIGHT("highlight"),
    THOUGHT("thought"),
    REVIEW("review");

    companion object {
        fun fromWire(value: String): WereadNoteKind =
            entries.firstOrNull { it.wire == value } ?: HIGHLIGHT
    }
}

/**
 * One book on the reader's WeRead shelf. Field names mirror `core/weread_model.go`
 * `WereadBook` so the two platforms read and write the same shapes.
 */
data class WereadBook(
    val id: String,
    val bookId: String,
    val title: String,
    val author: String = "",
    val coverUrl: String = "",
    val readingProgress: Int = 0,
    val markedStatus: Int = 0,
    val noteCount: Int = 0,
    val reviewCount: Int = 0,
    val bookmarkCount: Int = 0,
    val sort: Long = 0L,
    val updatedAt: Long = 0L,
    val category: String = "",
    val readingTime: Long = 0L,
    val totalReadDay: Int = 0,
    val finished: Boolean = false,
    val lastReadDate: Long = 0L,
) {
    /** The same total the official skill counts: highlights plus thoughts and reviews plus bookmarks. */
    fun totalNoteCount(): Int = noteCount + reviewCount + bookmarkCount
}

/** One stored highlight, thought or review. */
data class WereadNote(
    val id: String,
    val bookId: String,
    val kind: WereadNoteKind,
    val content: String = "",
    val abstract: String = "",
    val chapterUid: String = "",
    val chapterIdx: Int = 0,
    val chapterName: String = "",
    val range: String = "",
    val colorStyle: String = "",
    val star: Int = 0,
    val isFinish: Boolean = false,
    val createTime: Long = 0L,
    val updatedAt: Long = 0L,
)

/** One YYYYMMDD day of reading for one book, in seconds, as the web read-info endpoint reports it. */
data class WereadReadingDay(
    val bookId: String,
    val day: Int,
    val seconds: Long,
)

/** One book-wide popular highlight, separate from the reader's own highlights. */
data class WereadPopularHighlight(
    val id: String,
    val bookId: String,
    val chapterUid: String = "",
    val chapterTitle: String = "",
    val markText: String,
    val totalCount: Int = 0,
    val range: String = "",
    val updatedAt: Long = 0L,
)

/** A note written on the phone only; it never leaves local storage. */
data class WereadLocalNote(
    val id: String,
    val bookId: String,
    val content: String,
    val createdAt: Long,
)

/** Everything cached locally from the last successful WeRead sync. */
data class WereadStoredData(
    val books: List<WereadBook> = emptyList(),
    val notes: List<WereadNote> = emptyList(),
    val readingDays: List<WereadReadingDay> = emptyList(),
    val popularByBook: Map<String, List<WereadPopularHighlight>> = emptyMap(),
    val localNotes: List<WereadLocalNote> = emptyList(),
    val lastSyncedAt: Long = 0L,
)

/** The read-only view the four tabs render. */
data class WereadSnapshot(
    val books: List<WereadBook>,
    val notes: List<WereadNote>,
    val readingDays: List<WereadReadingDay>,
    val popularByBook: Map<String, List<WereadPopularHighlight>>,
    val localNotes: List<WereadLocalNote>,
    val lastSyncedAt: Long,
    val loggedIn: Boolean,
) {
    fun book(bookId: String): WereadBook? = books.firstOrNull { it.bookId == bookId }

    fun notesFor(bookId: String, kind: WereadNoteKind? = null): List<WereadNote> =
        notes.filter { it.bookId == bookId && (kind == null || it.kind == kind) }

    fun localNotesFor(bookId: String): List<WereadLocalNote> =
        localNotes.filter { it.bookId == bookId }.sortedByDescending { it.createdAt }
}

/**
 * Upsert and serialization rules copied from `core/weread_store.go` and
 * `core/weread_model.go`. Kept free of Android types so the JVM tests can
 * verify that a repeated sync never blanks a stored field or replaces data
 * with a partial pass.
 */
object WereadCodec {
    fun mergeBooks(shelf: List<WereadBook>, notebooks: List<WereadBook>): List<WereadBook> {
        val byBookId = LinkedHashMap<String, Int>()
        val out = mutableListOf<WereadBook>()
        fun add(book: WereadBook) {
            if (book.bookId.isEmpty()) return
            val normalized = if (book.id.isEmpty()) book.copy(id = "weread:${book.bookId}") else book
            val existingIndex = byBookId[normalized.bookId]
            if (existingIndex == null) {
                byBookId[normalized.bookId] = out.size
                out += normalized
                return
            }
            val cur = out[existingIndex]
            out[existingIndex] = cur.copy(
                title = cur.title.ifEmpty { normalized.title },
                author = cur.author.ifEmpty { normalized.author },
                coverUrl = cur.coverUrl.ifEmpty { normalized.coverUrl },
                category = cur.category.ifEmpty { normalized.category },
                readingProgress = maxOf(cur.readingProgress, normalized.readingProgress),
                markedStatus = maxOf(cur.markedStatus, normalized.markedStatus),
                noteCount = maxOf(cur.noteCount, normalized.noteCount),
                reviewCount = maxOf(cur.reviewCount, normalized.reviewCount),
                bookmarkCount = maxOf(cur.bookmarkCount, normalized.bookmarkCount),
                sort = maxOf(cur.sort, normalized.sort),
                readingTime = maxOf(cur.readingTime, normalized.readingTime),
                totalReadDay = maxOf(cur.totalReadDay, normalized.totalReadDay),
                lastReadDate = maxOf(cur.lastReadDate, normalized.lastReadDate),
                finished = cur.finished || normalized.finished,
            )
        }
        shelf.forEach(::add)
        notebooks.forEach(::add)
        return out
    }

    /** Upsert books exactly as `SaveWereadBooks`: blank fields keep the stored value. */
    fun upsertBooks(existing: List<WereadBook>, incoming: List<WereadBook>): List<WereadBook> {
        if (incoming.isEmpty()) return existing
        val byId = LinkedHashMap<String, WereadBook>()
        existing.forEach { byId[it.id] = it }
        for (b in incoming) {
            val cur = byId[b.id]
            if (cur == null) {
                byId[b.id] = b
                continue
            }
            byId[b.id] = cur.copy(
                bookId = b.bookId,
                title = b.title.ifEmpty { cur.title },
                author = b.author.ifEmpty { cur.author },
                coverUrl = b.coverUrl.ifEmpty { cur.coverUrl },
                readingProgress = maxOf(cur.readingProgress, b.readingProgress),
                markedStatus = maxOf(cur.markedStatus, b.markedStatus),
                noteCount = b.noteCount,
                reviewCount = b.reviewCount,
                bookmarkCount = b.bookmarkCount,
                sort = maxOf(cur.sort, b.sort),
                updatedAt = maxOf(cur.updatedAt, b.updatedAt),
                category = b.category.ifEmpty { cur.category },
                readingTime = maxOf(cur.readingTime, b.readingTime),
                totalReadDay = maxOf(cur.totalReadDay, b.totalReadDay),
                finished = cur.finished || b.finished,
                lastReadDate = maxOf(cur.lastReadDate, b.lastReadDate),
            )
        }
        return byId.values.toList()
    }

    /** Upsert notes keyed by their source-prefixed id, keeping stored non-empty text. */
    fun upsertNotes(existing: List<WereadNote>, incoming: List<WereadNote>): List<WereadNote> {
        if (incoming.isEmpty()) return existing
        val byId = LinkedHashMap<String, WereadNote>()
        existing.forEach { byId[it.id] = it }
        for (n in incoming) {
            val cur = byId[n.id]
            if (cur == null) {
                byId[n.id] = n
                continue
            }
            byId[n.id] = cur.copy(
                bookId = n.bookId,
                kind = n.kind,
                content = n.content.ifEmpty { cur.content },
                abstract = n.abstract.ifEmpty { cur.abstract },
                chapterUid = n.chapterUid.ifEmpty { cur.chapterUid },
                chapterIdx = n.chapterIdx,
                chapterName = n.chapterName.ifEmpty { cur.chapterName },
                range = n.range.ifEmpty { cur.range },
                colorStyle = n.colorStyle.ifEmpty { cur.colorStyle },
                star = n.star,
                isFinish = n.isFinish,
                createTime = n.createTime,
                updatedAt = maxOf(cur.updatedAt, n.updatedAt),
            )
        }
        return byId.values.toList()
    }

    /** A later read replaces the same book-day row instead of adding a second one. */
    fun upsertReadingDays(
        existing: List<WereadReadingDay>,
        incoming: List<WereadReadingDay>,
    ): List<WereadReadingDay> {
        if (incoming.isEmpty()) return existing
        val byKey = LinkedHashMap<Pair<String, Int>, WereadReadingDay>()
        existing.forEach { byKey[it.bookId to it.day] = it }
        for (d in incoming) {
            if (d.bookId.isEmpty() || d.day <= 0) continue
            byKey[d.bookId to d.day] = d
        }
        return byKey.values.toList()
    }

    fun dedupNotes(notes: List<WereadNote>): List<WereadNote> {
        val seen = HashSet<String>()
        val out = ArrayList<WereadNote>(notes.size)
        for (n in notes) {
            if (seen.add(n.id)) out += n
        }
        return out
    }

    fun sortedBooks(books: List<WereadBook>): List<WereadBook> =
        books.sortedWith(compareByDescending<WereadBook> { it.sort }.thenBy { it.id })

    fun sortedNotes(notes: List<WereadNote>): List<WereadNote> =
        notes.sortedWith(compareByDescending<WereadNote> { it.createTime }.thenBy { it.id })

    fun sortedReadingDays(days: List<WereadReadingDay>): List<WereadReadingDay> =
        days.sortedWith(compareBy<WereadReadingDay> { it.day }.thenBy { it.bookId })

    fun toJson(data: WereadStoredData): String {
        val books = JSONArray()
        data.books.forEach { books.put(bookToJson(it)) }
        val notes = JSONArray()
        data.notes.forEach { notes.put(noteToJson(it)) }
        val days = JSONArray()
        data.readingDays.forEach { days.put(readingDayToJson(it)) }
        val popular = JSONObject()
        data.popularByBook.forEach { (bookId, items) ->
            val arr = JSONArray()
            items.forEach { arr.put(popularToJson(it)) }
            popular.put(bookId, arr)
        }
        val local = JSONArray()
        data.localNotes.forEach { local.put(localNoteToJson(it)) }
        return JSONObject()
            .put("books", books)
            .put("notes", notes)
            .put("readingDays", days)
            .put("popular", popular)
            .put("localNotes", local)
            .put("lastSyncedAt", data.lastSyncedAt)
            .toString()
    }

    fun fromJson(text: String): WereadStoredData {
        if (text.isBlank()) return WereadStoredData()
        return try {
            val root = JSONObject(text)
            val books = root.optJSONArray("books")?.let { arr ->
                (0 until arr.length()).mapNotNull { arr.optJSONObject(it)?.let(::bookFromJson) }
            }.orEmpty()
            val notes = root.optJSONArray("notes")?.let { arr ->
                (0 until arr.length()).mapNotNull { arr.optJSONObject(it)?.let(::noteFromJson) }
            }.orEmpty()
            val days = root.optJSONArray("readingDays")?.let { arr ->
                (0 until arr.length()).mapNotNull { arr.optJSONObject(it)?.let(::readingDayFromJson) }
            }.orEmpty()
            val popular = LinkedHashMap<String, List<WereadPopularHighlight>>()
            root.optJSONObject("popular")?.let { obj ->
                for (bookId in obj.keys()) {
                    val arr = obj.optJSONArray(bookId) ?: continue
                    popular[bookId] = (0 until arr.length()).mapNotNull { i ->
                        arr.optJSONObject(i)?.let(::popularFromJson)
                    }
                }
            }
            val local = root.optJSONArray("localNotes")?.let { arr ->
                (0 until arr.length()).mapNotNull { arr.optJSONObject(it)?.let(::localNoteFromJson) }
            }.orEmpty()
            WereadStoredData(
                books = books,
                notes = notes,
                readingDays = days,
                popularByBook = popular,
                localNotes = local,
                lastSyncedAt = root.optLong("lastSyncedAt", 0L),
            )
        } catch (_: Exception) {
            WereadStoredData()
        }
    }

    fun bookToJson(b: WereadBook): JSONObject = JSONObject()
        .put("id", b.id)
        .put("bookId", b.bookId)
        .put("title", b.title)
        .put("author", b.author)
        .put("coverUrl", b.coverUrl)
        .put("readingProgress", b.readingProgress)
        .put("markedStatus", b.markedStatus)
        .put("noteCount", b.noteCount)
        .put("reviewCount", b.reviewCount)
        .put("bookmarkCount", b.bookmarkCount)
        .put("sort", b.sort)
        .put("updatedAt", b.updatedAt)
        .put("category", b.category)
        .put("readingTime", b.readingTime)
        .put("totalReadDay", b.totalReadDay)
        .put("finished", b.finished)
        .put("lastReadDate", b.lastReadDate)

    fun bookFromJson(obj: JSONObject): WereadBook? {
        val bookId = obj.optString("bookId", "")
        if (bookId.isEmpty() && obj.optString("id", "").isEmpty()) return null
        return WereadBook(
            id = obj.optString("id", "").ifEmpty { "weread:$bookId" },
            bookId = bookId,
            title = obj.optString("title", ""),
            author = obj.optString("author", ""),
            coverUrl = obj.optString("coverUrl", ""),
            readingProgress = obj.optInt("readingProgress", 0),
            markedStatus = obj.optInt("markedStatus", 0),
            noteCount = obj.optInt("noteCount", 0),
            reviewCount = obj.optInt("reviewCount", 0),
            bookmarkCount = obj.optInt("bookmarkCount", 0),
            sort = obj.optLong("sort", 0L),
            updatedAt = obj.optLong("updatedAt", 0L),
            category = obj.optString("category", ""),
            readingTime = obj.optLong("readingTime", 0L),
            totalReadDay = obj.optInt("totalReadDay", 0),
            finished = obj.optBoolean("finished", false),
            lastReadDate = obj.optLong("lastReadDate", 0L),
        )
    }

    fun noteToJson(n: WereadNote): JSONObject = JSONObject()
        .put("id", n.id)
        .put("bookId", n.bookId)
        .put("kind", n.kind.wire)
        .put("content", n.content)
        .put("abstract", n.abstract)
        .put("chapterUid", n.chapterUid)
        .put("chapterIdx", n.chapterIdx)
        .put("chapterName", n.chapterName)
        .put("range", n.range)
        .put("colorStyle", n.colorStyle)
        .put("star", n.star)
        .put("isFinish", n.isFinish)
        .put("createTime", n.createTime)
        .put("updatedAt", n.updatedAt)

    fun noteFromJson(obj: JSONObject): WereadNote? {
        val id = obj.optString("id", "")
        if (id.isEmpty()) return null
        return WereadNote(
            id = id,
            bookId = obj.optString("bookId", ""),
            kind = WereadNoteKind.fromWire(obj.optString("kind", "")),
            content = obj.optString("content", ""),
            abstract = obj.optString("abstract", ""),
            chapterUid = obj.optString("chapterUid", ""),
            chapterIdx = obj.optInt("chapterIdx", 0),
            chapterName = obj.optString("chapterName", ""),
            range = obj.optString("range", ""),
            colorStyle = obj.optString("colorStyle", ""),
            star = obj.optInt("star", 0),
            isFinish = obj.optBoolean("isFinish", false),
            createTime = obj.optLong("createTime", 0L),
            updatedAt = obj.optLong("updatedAt", 0L),
        )
    }

    fun readingDayToJson(d: WereadReadingDay): JSONObject = JSONObject()
        .put("bookId", d.bookId)
        .put("day", d.day)
        .put("seconds", d.seconds)

    fun readingDayFromJson(obj: JSONObject): WereadReadingDay? {
        val bookId = obj.optString("bookId", "")
        val day = obj.optInt("day", 0)
        if (bookId.isEmpty() || day <= 0) return null
        return WereadReadingDay(bookId, day, obj.optLong("seconds", 0L).coerceAtLeast(0L))
    }

    fun popularToJson(h: WereadPopularHighlight): JSONObject = JSONObject()
        .put("id", h.id)
        .put("bookId", h.bookId)
        .put("chapterUid", h.chapterUid)
        .put("chapterTitle", h.chapterTitle)
        .put("markText", h.markText)
        .put("totalCount", h.totalCount)
        .put("range", h.range)
        .put("updatedAt", h.updatedAt)

    fun popularFromJson(obj: JSONObject): WereadPopularHighlight? {
        val id = obj.optString("id", "")
        val markText = obj.optString("markText", "")
        if (id.isEmpty() || markText.isEmpty()) return null
        return WereadPopularHighlight(
            id = id,
            bookId = obj.optString("bookId", ""),
            chapterUid = obj.optString("chapterUid", ""),
            chapterTitle = obj.optString("chapterTitle", ""),
            markText = markText,
            totalCount = obj.optInt("totalCount", 0),
            range = obj.optString("range", ""),
            updatedAt = obj.optLong("updatedAt", 0L),
        )
    }

    fun localNoteToJson(n: WereadLocalNote): JSONObject = JSONObject()
        .put("id", n.id)
        .put("bookId", n.bookId)
        .put("content", n.content)
        .put("createdAt", n.createdAt)

    fun localNoteFromJson(obj: JSONObject): WereadLocalNote? {
        val id = obj.optString("id", "")
        val bookId = obj.optString("bookId", "")
        val content = obj.optString("content", "")
        if (id.isEmpty() || bookId.isEmpty() || content.isEmpty()) return null
        return WereadLocalNote(id, bookId, content, obj.optLong("createdAt", 0L))
    }
}

/**
 * Calendar helpers copied from `app_weread_cookie.go` and `workspace_weread_ui.go`.
 * Days are YYYYMMDD integers in the phone's local time zone, the same key the
 * read-info endpoint uses.
 */
object WereadTime {
    fun dayFromTimestamp(createTime: Long, timeZone: TimeZone = TimeZone.getDefault()): Int {
        if (createTime <= 0) return 0
        val millis = when {
            createTime > 1_000_000_000_000L -> createTime
            createTime > 1_000_000_000L -> createTime * 1000L
            else -> return 0
        }
        return dayFromMillis(millis, timeZone)
    }

    /** The read-info `readDate` spelling: an 8-digit day, Unix seconds or Unix milliseconds. */
    fun readDayKey(value: Long, timeZone: TimeZone = TimeZone.getDefault()): Int {
        if (value in 19_000_101L..29_991_231L) return value.toInt()
        return dayFromTimestamp(value, timeZone)
    }

    fun todayDay(
        nowMillis: Long = System.currentTimeMillis(),
        timeZone: TimeZone = TimeZone.getDefault(),
    ): Int = dayFromMillis(nowMillis, timeZone)

    fun dayFromMillis(millis: Long, timeZone: TimeZone = TimeZone.getDefault()): Int {
        val cal = Calendar.getInstance(timeZone).apply { timeInMillis = millis }
        return cal.get(Calendar.YEAR) * 10000 +
            (cal.get(Calendar.MONTH) + 1) * 100 +
            cal.get(Calendar.DAY_OF_MONTH)
    }

    fun millisForDay(day: Int, timeZone: TimeZone = TimeZone.getDefault()): Long {
        val cal = Calendar.getInstance(timeZone).apply {
            clear()
            set(yearOf(day), monthOf(day) - 1, dayOf(day), 0, 0, 0)
        }
        return cal.timeInMillis
    }

    fun addDays(day: Int, delta: Int, timeZone: TimeZone = TimeZone.getDefault()): Int {
        val cal = Calendar.getInstance(timeZone).apply {
            clear()
            set(yearOf(day), monthOf(day) - 1, dayOf(day), 0, 0, 0)
            add(Calendar.DAY_OF_MONTH, delta)
        }
        return cal.get(Calendar.YEAR) * 10000 +
            (cal.get(Calendar.MONTH) + 1) * 100 +
            cal.get(Calendar.DAY_OF_MONTH)
    }

    fun daysInMonth(year: Int, month: Int): Int {
        val cal = Calendar.getInstance().apply {
            clear()
            set(year, month - 1, 1, 0, 0, 0)
        }
        return cal.getActualMaximum(Calendar.DAY_OF_MONTH)
    }

    /** Calendar.DAY_OF_WEEK with Monday = 0, Sunday = 6, matching the month grid. */
    fun mondayIndex(nowMillis: Long, timeZone: TimeZone = TimeZone.getDefault()): Int {
        val dow = Calendar.getInstance(timeZone).apply { timeInMillis = nowMillis }
            .get(Calendar.DAY_OF_WEEK)
        return (dow + 5) % 7
    }

    /** Calendar.DAY_OF_WEEK with Sunday = 0, matching Go's time.Weekday. */
    fun sundayIndex(nowMillis: Long, timeZone: TimeZone = TimeZone.getDefault()): Int {
        val dow = Calendar.getInstance(timeZone).apply { timeInMillis = nowMillis }
            .get(Calendar.DAY_OF_WEEK)
        return dow - 1
    }

    fun yearOf(day: Int): Int = day / 10000
    fun monthOf(day: Int): Int = (day / 100) % 100
    fun dayOf(day: Int): Int = day % 100

    fun startOfWeekMonday(nowMillis: Long, timeZone: TimeZone = TimeZone.getDefault()): Int {
        val today = todayDay(nowMillis, timeZone)
        return addDays(today, -mondayIndex(nowMillis, timeZone), timeZone)
    }
}
