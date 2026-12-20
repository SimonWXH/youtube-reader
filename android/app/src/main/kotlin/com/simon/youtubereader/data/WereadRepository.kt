package com.simon.youtubereader.data

import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL
import java.net.URLEncoder
import java.util.concurrent.Callable
import java.util.concurrent.ExecutionException
import java.util.concurrent.Executors

/** Persisted local WeRead state. The cookie is stored separately so it never lands in the cache JSON. */
interface WereadStore {
    fun load(): WereadStoredData
    fun save(data: WereadStoredData)
    fun readCookie(): String
    fun saveCookie(cookie: String)
    fun clearCookie()
}

data class HttpReply(
    val statusCode: Int,
    val body: String,
    val setCookies: List<String> = emptyList(),
)

fun interface WereadTransport {
    fun get(url: String, headers: Map<String, String>): HttpReply
}

/** Real HTTP transport. It never logs the URL headers, which include the personal cookie. */
class UrlConnectionTransport : WereadTransport {
    override fun get(url: String, headers: Map<String, String>): HttpReply {
        val connection = try {
            (URL(url).openConnection() as HttpURLConnection).apply {
                requestMethod = "GET"
                connectTimeout = 30_000
                readTimeout = 30_000
                instanceFollowRedirects = true
            }
        } catch (_: Exception) {
            throw WereadException.Network()
        }
        try {
            headers.forEach { (name, value) -> connection.setRequestProperty(name, value) }
            val status = connection.responseCode
            val setCookies = connection.headerFields.entries
                .filter { it.key?.equals("Set-Cookie", ignoreCase = true) == true }
                .flatMap { it.value.orEmpty() }
            val stream = if (status in 200..299) connection.inputStream else connection.errorStream
            val body = stream?.use { input ->
                val out = ByteArrayOutputStream()
                val buffer = ByteArray(64 * 1024)
                var total = 0
                while (true) {
                    val read = input.read(buffer)
                    if (read <= 0) break
                    total += read
                    if (total > MAX_REPLY_BYTES) throw WereadException.Server("reply too large")
                    out.write(buffer, 0, read)
                }
                out.toString(Charsets.UTF_8.name())
            }.orEmpty()
            return HttpReply(status, body, setCookies)
        } catch (e: WereadException) {
            throw e
        } catch (_: IOException) {
            throw WereadException.Network()
        } finally {
            connection.disconnect()
        }
    }

    private companion object {
        const val MAX_REPLY_BYTES = 8 * 1024 * 1024
    }
}

enum class WereadErrorKind {
    INVALID_COOKIE,
    COOKIE_MISSING,
    COOKIE_EXPIRED,
    NETWORK,
    SERVER,
}

sealed class WereadSyncResult {
    data class Success(val snapshot: WereadSnapshot) : WereadSyncResult()
    data class Failure(val error: WereadErrorKind) : WereadSyncResult()
}

sealed class WereadPopularResult {
    data class Success(val items: List<WereadPopularHighlight>, val snapshot: WereadSnapshot) : WereadPopularResult()
    data class Failure(val error: WereadErrorKind) : WereadPopularResult()
}

/**
 * The WeRead web-cookie data source, ported from `core/weread_web.go` and
 * `app_weread_cookie.go`.
 *
 * Personal data rules: the cookie only travels in the `Cookie` request header
 * and is stored in a local, non-backed-up file through [WereadStore]; it is
 * never written to cache JSON, logs, errors or fixtures. A failed pass leaves
 * the offline shelf intact, and only an explicit sign-out clears the stored
 * cookie. Set-Cookie rotations are persisted locally after a successful pass.
 * One book's detail failure skips that book while the rest of the pass still
 * saves.
 */
class WereadRepository(
    private val store: WereadStore,
    private val transport: WereadTransport = UrlConnectionTransport(),
    private val baseUrl: String = DEFAULT_BASE_URL,
    private val now: () -> Long = { System.currentTimeMillis() },
    private val detailLimit: Int = DEFAULT_DETAIL_LIMIT,
    private val workerThreads: Int = 4,
) {
    fun loadSnapshot(): WereadSnapshot = snapshotOf(store.load(), store.readCookie().trim().isNotEmpty())

    fun hasSavedCookie(): Boolean = store.readCookie().trim().isNotEmpty()

    /** Verify a pasted web cookie by running a full sync; the cookie is saved only after success. */
    fun syncWithCookie(rawCookie: String): WereadSyncResult {
        val cookie = sanitizeCookie(rawCookie) ?: return WereadSyncResult.Failure(WereadErrorKind.INVALID_COOKIE)
        return syncCookie(cookie, targetBookId = null)
    }

    /** Sync with the locally saved cookie; a confirmed expiry keeps the stored cookie for a fresh login. */
    fun syncSaved(): WereadSyncResult {
        val cookie = store.readCookie().trim()
        if (cookie.isEmpty()) return WereadSyncResult.Failure(WereadErrorKind.COOKIE_MISSING)
        return syncCookie(cookie, targetBookId = null)
    }

    /** Refresh only the selected book's notes and reading stats while updating shelf metadata. */
    fun syncSavedBook(bookId: String): WereadSyncResult {
        val target = bookId.trim()
        if (target.isEmpty()) return syncSaved()
        val cookie = store.readCookie().trim()
        if (cookie.isEmpty()) return WereadSyncResult.Failure(WereadErrorKind.COOKIE_MISSING)
        return syncCookie(cookie, targetBookId = target)
    }

    private fun syncCookie(cookie: String, targetBookId: String?): WereadSyncResult {
        return try {
            val fetched = fetchAll(cookie, targetBookId)
            val stamp = now()
            val books = fetched.books.map { if (it.updatedAt == 0L) it.copy(updatedAt = stamp) else it }
            val notes = fetched.notes.map { if (it.updatedAt == 0L) it.copy(updatedAt = stamp) else it }
            val existing = store.load()
            val saved = existing.copy(
                books = WereadCodec.upsertBooks(existing.books, books),
                notes = WereadCodec.upsertNotes(existing.notes, notes),
                readingDays = WereadCodec.upsertReadingDays(existing.readingDays, fetched.readingDays),
                lastSyncedAt = stamp,
            )
            store.save(saved)
            store.saveCookie(fetched.cookie.ifEmpty { cookie })
            WereadSyncResult.Success(snapshotOf(saved, loggedIn = true))
        } catch (e: WereadException) {
            WereadSyncResult.Failure(kindOf(e))
        }
    }

    fun signOut(): WereadSnapshot {
        store.clearCookie()
        return loadSnapshot()
    }

    /** Fetch and cache one book's popular highlights; the cookie is required and never stored in the items. */
    fun fetchPopular(bookId: String): WereadPopularResult {
        val cookie = store.readCookie().trim()
        if (cookie.isEmpty()) return WereadPopularResult.Failure(WereadErrorKind.COOKIE_MISSING)
        if (bookId.isBlank()) return WereadPopularResult.Failure(WereadErrorKind.SERVER)
        return try {
            val client = WereadWebClient(baseUrl, cookie, transport)
            val raw = client.get("/web/book/bestbookmarks", mapOf("bookId" to bookId, "count" to POPULAR_LIMIT.toString()))
            val stamp = now()
            val items = WereadWebParser.parsePopularHighlights(bookId, raw, POPULAR_LIMIT)
                .map { if (it.updatedAt == 0L) it.copy(updatedAt = stamp) else it }
            val existing = store.load()
            val saved = existing.copy(popularByBook = existing.popularByBook + (bookId to items))
            store.save(saved)
            val rotated = client.currentCookie()
            if (rotated.isNotEmpty() && rotated != cookie) store.saveCookie(rotated)
            WereadPopularResult.Success(items, snapshotOf(saved, loggedIn = true))
        } catch (e: WereadException) {
            WereadPopularResult.Failure(kindOf(e))
        } catch (_: Exception) {
            WereadPopularResult.Failure(WereadErrorKind.SERVER)
        }
    }

    fun addLocalNote(bookId: String, content: String): WereadSnapshot {
        val text = content.trim()
        val existing = store.load()
        if (bookId.isBlank() || text.isEmpty()) return snapshotOf(existing, store.readCookie().trim().isNotEmpty())
        val stamp = now()
        val note = WereadLocalNote(id = "local:$stamp:${existing.localNotes.size + 1}", bookId = bookId, content = text, createdAt = stamp)
        val saved = existing.copy(localNotes = existing.localNotes + note)
        store.save(saved)
        return snapshotOf(saved, store.readCookie().trim().isNotEmpty())
    }

    fun deleteLocalNote(id: String): WereadSnapshot {
        val existing = store.load()
        val saved = existing.copy(localNotes = existing.localNotes.filterNot { it.id == id })
        store.save(saved)
        return snapshotOf(saved, store.readCookie().trim().isNotEmpty())
    }

    private data class Fetched(
        val books: List<WereadBook>,
        val notes: List<WereadNote>,
        val readingDays: List<WereadReadingDay>,
        val cookie: String,
    )

    private data class BookDetail(
        val readingTime: Long = 0L,
        val totalReadDay: Int = 0,
        val progress: Int = 0,
        val finished: Boolean = false,
        val lastReadDate: Long = 0L,
        val days: List<WereadReadingDay> = emptyList(),
        val notes: List<WereadNote> = emptyList(),
        val haveDetails: Boolean = false,
    )

    private fun fetchAll(cookie: String, targetBookId: String? = null): Fetched {
        val client = WereadWebClient(baseUrl, cookie, transport)
        val notebooks: List<WereadBook>
        val shelf: List<WereadBook>
        try {
            notebooks = WereadWebParser.parseNotebooks(client.get("/api/user/notebook"))
            shelf = WereadWebParser.parseShelf(client.get("/web/shelf/sync"))
        } catch (e: WereadException) {
            throw e
        } catch (_: Exception) {
            throw WereadException.Server("malformed notebook reply")
        }
        val books = WereadCodec.mergeBooks(shelf, notebooks).toMutableList()
        if (books.isEmpty() && targetBookId.isNullOrEmpty()) {
            return Fetched(emptyList(), emptyList(), emptyList(), client.currentCookie())
        }

        val ordered = books.indices.sortedWith(
            compareByDescending<Int> { books[it].sort }.thenBy { books[it].bookId },
        )
        val selected = if (!targetBookId.isNullOrEmpty()) {
            val target = targetBookId
            var idx = books.indexOfFirst { it.bookId == target }
            if (idx < 0) {
                books += WereadBook(id = "weread:$target", bookId = target, title = "")
                idx = books.lastIndex
            }
            listOf(idx)
        } else {
            // Books the notebook list reports as having notes are always fetched
            // first; only the remaining slots go to the most recently read books.
            val annotated = ordered.filter {
                val b = books[it]
                b.noteCount > 0 || b.reviewCount > 0 || b.bookmarkCount > 0
            }
            if (detailLimit <= 0) {
                ordered
            } else {
                val remaining = detailLimit - annotated.size
                if (remaining > 0) {
                    val taken = annotated.toHashSet()
                    annotated + ordered.filterNot { it in taken }.take(remaining)
                } else {
                    annotated
                }
            }
        }
        val notes = ArrayList<WereadNote>()
        val days = ArrayList<WereadReadingDay>()
        val pool = Executors.newFixedThreadPool(workerThreads.coerceAtLeast(1).coerceAtMost(maxOf(1, selected.size)))
        try {
            val futures = selected.map { idx ->
                val bookId = books[idx].bookId
                pool.submit(Callable { fetchBookDetail(client, bookId) })
            }
            val details = arrayOfNulls<BookDetail>(selected.size)
            var firstFailure: WereadException? = null
            var expired: WereadException.CookieExpired? = null
            for (pos in selected.indices) {
                try {
                    details[pos] = futures[pos].get()
                } catch (e: ExecutionException) {
                    val cause = e.cause
                    if (cause is WereadException.CookieExpired) {
                        expired = cause
                        break
                    }
                    val failure = when (cause) {
                        is WereadException.Network -> cause
                        is WereadException.Server -> cause
                        is WereadException -> cause
                        else -> WereadException.Server("detail failed")
                    }
                    if (firstFailure == null) firstFailure = failure
                } catch (e: InterruptedException) {
                    Thread.currentThread().interrupt()
                    throw WereadException.Network()
                }
            }
            if (expired != null) throw expired
            for (pos in selected.indices) {
                val detail = details[pos] ?: continue
                if (!detail.haveDetails) continue
                val idx = selected[pos]
                val b = books[idx]
                books[idx] = b.copy(
                    readingTime = maxOf(b.readingTime, detail.readingTime),
                    totalReadDay = maxOf(b.totalReadDay, detail.totalReadDay),
                    readingProgress = maxOf(b.readingProgress, detail.progress),
                    lastReadDate = maxOf(b.lastReadDate, detail.lastReadDate),
                    finished = b.finished || detail.finished,
                )
                notes += detail.notes
                days += detail.days
            }
            if (selected.isNotEmpty() && details.none { it != null } && firstFailure != null) {
                throw firstFailure
            }
        } finally {
            pool.shutdownNow()
        }
        return Fetched(books, WereadCodec.dedupNotes(notes), days, client.currentCookie())
    }

    private fun fetchBookDetail(client: WereadWebClient, bookId: String): BookDetail {
        var detail = BookDetail()
        try {
            val rawInfo = client.get(
                "/web/book/readinfo",
                mapOf(
                    "bookId" to bookId,
                    "readingDetail" to "1",
                    "readingBookIndex" to "1",
                    "finishedDate" to "1",
                ),
            )
            val info = try {
                WereadWebParser.parseReadInfo(bookId, rawInfo)
            } catch (_: Exception) {
                throw WereadException.Server("malformed readinfo")
            }
            detail = detail.copy(
                readingTime = info.readingTime,
                totalReadDay = info.totalReadDay,
                progress = info.readingProgress,
                finished = info.finished,
                lastReadDate = info.lastReadDate,
                days = info.days,
            )
        } catch (e: WereadException) {
            if (e is WereadException.CookieExpired) throw e
            // A book without a read-info record still keeps its notes.
        }

        // The bookmarklist endpoint answers 200 with an empty object unless
        // Referer points at the reader page for this book.
        val rawBookmarks = client.get(
            "/web/book/bookmarklist",
            mapOf("bookId" to bookId),
            refererPath = "/web/reader/$bookId",
        )
        val highlights = try {
            WereadWebParser.parseBookmarks(bookId, rawBookmarks)
        } catch (_: Exception) {
            throw WereadException.Server("malformed bookmarks")
        }
        val notes = ArrayList<WereadNote>(highlights)
        var syncKey = 0L
        for (page in 0 until MAX_PAGES) {
            val query = LinkedHashMap<String, String>()
            query["bookId"] = bookId
            query["listType"] = "11"
            query["mine"] = "1"
            query["count"] = "100"
            query["listMode"] = "2"
            query["maxIdx"] = "0"
            query["synckey"] = syncKey.toString()
            val rawReviews = client.get("/web/review/list", query)
            val reviews = try {
                WereadWebParser.parseReviews(bookId, rawReviews)
            } catch (_: Exception) {
                throw WereadException.Server("malformed reviews")
            }
            notes += reviews.notes
            if (!reviews.hasMore) break
            if (page > 0 && reviews.syncKey == syncKey) {
                throw WereadException.Server("review cursor stuck")
            }
            syncKey = reviews.syncKey
            if (page == MAX_PAGES - 1) throw WereadException.Server("too many review pages")
        }
        detail = detail.copy(
            notes = WereadCodec.dedupNotes(notes),
            haveDetails = true,
        )
        return detail
    }

    private fun snapshotOf(data: WereadStoredData, loggedIn: Boolean): WereadSnapshot = WereadSnapshot(
        books = WereadCodec.sortedBooks(data.books),
        notes = WereadCodec.sortedNotes(data.notes),
        readingDays = WereadCodec.sortedReadingDays(data.readingDays),
        popularByBook = data.popularByBook,
        localNotes = data.localNotes,
        lastSyncedAt = data.lastSyncedAt,
        loggedIn = loggedIn,
    )

    private fun kindOf(e: WereadException): WereadErrorKind = when (e) {
        WereadException.CookieExpired -> WereadErrorKind.COOKIE_EXPIRED
        WereadException.CookieInvalid -> WereadErrorKind.INVALID_COOKIE
        is WereadException.Network -> WereadErrorKind.NETWORK
        is WereadException.Server -> WereadErrorKind.SERVER
    }

    private data class RawReply(val statusCode: Int, val body: String)

    /** One request to the public web API with the cookie only in the request header. */
    private class WereadWebClient(
        baseUrl: String,
        initialCookie: String,
        private val transport: WereadTransport,
    ) {
        private val root = baseUrl.trimEnd('/')
        private var cookie = initialCookie

        @Synchronized
        fun currentCookie(): String = cookie

        @Synchronized
        private fun applySetCookies(headers: List<String>) {
            if (headers.isEmpty()) return
            val next = WereadRepository.mergeCookie(cookie, headers) ?: return
            cookie = next
        }

        private fun rawGet(
            path: String,
            query: Map<String, String>,
            refererPath: String? = null,
        ): RawReply {
            val target = buildString {
                append(root)
                append(path)
                if (query.isNotEmpty()) {
                    append('?')
                    append(
                        query.entries.joinToString("&") { (key, value) ->
                            "${URLEncoder.encode(key, "UTF-8")}=${URLEncoder.encode(value, "UTF-8")}"
                        },
                    )
                }
            }
            val headers = mapOf(
                "Cookie" to currentCookie(),
                "User-Agent" to USER_AGENT,
                "Accept" to "application/json, text/plain, */*",
                "Accept-Language" to "zh-CN,zh;q=0.9,en;q=0.8",
                "Referer" to if (refererPath != null) "$root$refererPath" else "$root/",
            )
            val reply = try {
                transport.get(target, headers)
            } catch (e: WereadException) {
                throw e
            } catch (_: Exception) {
                throw WereadException.Network()
            }
            applySetCookies(reply.setCookies)
            return RawReply(reply.statusCode, reply.body)
        }

        /** Confirm a 401/403 with one lightweight notebook request; never touches stored cookies. */
        private fun probeCookieExpired(): Boolean {
            if (currentCookie().trim().isEmpty()) return true
            val probe = try {
                rawGet("/api/user/notebook", emptyMap())
            } catch (_: WereadException) {
                return false
            } catch (_: Exception) {
                return false
            }
            if (probe.statusCode == 401 || probe.statusCode == 403) return true
            try {
                val envelope = JSONObject(probe.body)
                val codeValue = if (envelope.has("errcode")) {
                    WereadWebParser.flexLong(envelope, "errcode")
                } else {
                    WereadWebParser.flexLong(envelope, "errCode")
                }
                if (codeValue != 0L) return codeValue == -2012L || codeValue == -2010L
            } catch (_: Exception) {
                // A non-JSON probe cannot confirm expiry.
            }
            return false
        }

        fun get(
            path: String,
            query: Map<String, String> = emptyMap(),
            refererPath: String? = null,
        ): String {
            val reply = rawGet(path, query, refererPath)
            try {
                val envelope = JSONObject(reply.body)
                val codeValue = if (envelope.has("errcode")) {
                    WereadWebParser.flexLong(envelope, "errcode")
                } else {
                    WereadWebParser.flexLong(envelope, "errCode")
                }
                if (codeValue != 0L) {
                    if (codeValue == -2012L || codeValue == -2010L) throw WereadException.CookieExpired
                    val message = envelope.optString("errmsg", "")
                        .ifEmpty { envelope.optString("errMsg", "") }
                    throw WereadException.Server(clip(message).ifEmpty { "errcode=$codeValue" })
                }
            } catch (e: WereadException) {
                throw e
            } catch (_: Exception) {
                // A non-JSON reply is judged by its HTTP status below.
            }
            if (reply.statusCode == 401 || reply.statusCode == 403) {
                if (probeCookieExpired()) throw WereadException.CookieExpired
                throw WereadException.Server("HTTP ${reply.statusCode}")
            }
            if (reply.statusCode !in 200..299) throw WereadException.Server("HTTP ${reply.statusCode}")
            return reply.body
        }
    }

    companion object {
        const val DEFAULT_BASE_URL = "https://weread.qq.com"
        const val DEFAULT_DETAIL_LIMIT = 60
        const val POPULAR_LIMIT = 20
        private const val MAX_PAGES = 100
        private const val MAX_COOKIE_LENGTH = 32_768
        const val USER_AGENT =
            "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/135.0.0.0 Safari/537.36"

        /**
         * Fold Set-Cookie headers into a Cookie header value: attributes are
         * dropped, existing names replace in place, and new names append.
         * Returns null when nothing changed or every header is malformed.
         */
        fun mergeCookie(current: String, setCookies: List<String>): String? {
            if (setCookies.isEmpty()) return null
            val order = ArrayList<String>()
            val values = HashMap<String, String>()
            for (part in current.split(';')) {
                val trimmed = part.trim()
                val eq = trimmed.indexOf('=')
                if (eq <= 0) continue
                val name = trimmed.substring(0, eq).trim()
                val value = trimmed.substring(eq + 1).trim()
                if (!validCookiePair(name, value)) continue
                if (!values.containsKey(name)) order += name
                values[name] = value
            }
            var changed = false
            for (header in setCookies) {
                val pair = header.substringBefore(';').trim()
                val eq = pair.indexOf('=')
                if (eq <= 0) continue
                val name = pair.substring(0, eq).trim()
                val value = pair.substring(eq + 1).trim()
                if (!validCookiePair(name, value)) continue
                val old = values[name]
                if (old != null) {
                    if (old == value) continue
                    values[name] = value
                    changed = true
                } else {
                    order += name
                    values[name] = value
                    changed = true
                }
            }
            if (!changed) return null
            return order.joinToString("; ") { "$it=${values[it]}" }
        }

        private fun validCookiePair(name: String, value: String): Boolean {
            if (name.isEmpty() || value.isEmpty()) return false
            if (name.any { it == ' ' || it == '\t' || it == '\r' || it == '\n' || it == ';' || it == '=' }) return false
            if (value.any { it == '\r' || it == '\n' || it == ';' }) return false
            return true
        }

        /**
         * Clean a pasted browser Cookie header. Returns null when it cannot be a
         * cookie (empty, multiline, missing `=`, or oversized).
         */
        fun sanitizeCookie(raw: String): String? {
            var cookie = raw.trim()
            if (cookie.isEmpty() || cookie.length > MAX_COOKIE_LENGTH) return null
            if (cookie.any { it == '\r' || it == '\n' || it == '\u0000' }) return null
            if (cookie.length > 7 && cookie.substring(0, 7).equals("cookie:", ignoreCase = true)) {
                cookie = cookie.substring(7).trim()
            }
            if (cookie.isEmpty() || !cookie.contains('=')) return null
            return cookie
        }

        private fun clip(message: String): String {
            val trimmed = message.trim()
            return if (trimmed.length <= 120) trimmed else trimmed.take(120) + "…"
        }
    }
}
