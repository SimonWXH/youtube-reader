package com.simon.youtubereader.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.IOException

/** Cookie handling, offline safety and endpoint behavior over a fake transport. */
class WereadRepositoryTest {

    private val fakeCookie = "session=demo-cookie; reader_id=demo-reader"

    private class FakeStore(initial: WereadStoredData = WereadStoredData(), initialCookie: String = "") : WereadStore {
        var data: WereadStoredData = initial
        var cookie: String = initialCookie
        var saveCount = 0
        var cookieSaveCount = 0
        var clearCount = 0

        override fun load(): WereadStoredData = data
        override fun save(data: WereadStoredData) {
            saveCount++
            this.data = data
        }
        override fun readCookie(): String = cookie
        override fun saveCookie(cookie: String) {
            cookieSaveCount++
            this.cookie = cookie
        }
        override fun clearCookie() {
            clearCount++
            cookie = ""
        }
    }

    private class FakeTransport(
        private val handler: (path: String, query: Map<String, String>, headers: Map<String, String>) -> HttpReply,
    ) : WereadTransport {
        val requests = mutableListOf<Triple<String, Map<String, String>, Map<String, String>>>()
        override fun get(url: String, headers: Map<String, String>): HttpReply {
            val path = url.substringAfter("://").substringAfter('/', missingDelimiterValue = "").substringBefore('?')
            val query = url.substringAfter('?', "").split('&').filter { it.contains('=') }.associate {
                it.substringBefore('=') to it.substringAfter('=')
            }
            requests += Triple("/$path", query, headers)
            return handler("/$path", query, headers)
        }
    }

    private val notebookReply = HttpReply(
        200,
        """{"errcode":0,"books":[
            {"bookId":"b1","book":{"title":"Alpha","author":"A","cover":"https://example.invalid/a.jpg"},
             "readingProgress":"42","noteCount":"2","bookCount":"2","sort":"7"}
          ]}""",
    )
    private val shelfReply = HttpReply(
        200,
        """{"errcode":0,"books":[
            {"bookId":"b1","title":"Alpha","author":"A","cover":"https://example.invalid/a.jpg",
             "category":"个人成长-认知","readingProgress":30}
          ]}""",
    )
    private val readInfoReply = HttpReply(
        200,
        """{"errcode":0,"readingTime":"3600","totalReadDay":"3","readingProgress":"42",
            "finishedDate":1700000000000,
            "readDetail":{"data":[
              {"readDate":20261218,"readTime":"600"},
              {"readDate":20261217,"readTime":1200}
            ]}}""",
    )
    private val bookmarksReply = HttpReply(
        200,
        """{"errcode":0,"chapters":[{"chapterUid":"c1","title":"Chapter One"}],
            "updated":[{"bookmarkId":"m1","bookId":"b1","chapterUid":"c1","markText":"Insight",
                        "range":"1-2","type":1,"createTime":1700000000}]}""",
    )
    private val reviewsReply = HttpReply(
        200,
        """{"errcode":0,"hasMore":0,"synckey":0,"reviews":[
            {"review":{"reviewId":"r1","content":"I think","abstract":"Insight",
                       "chapterName":"Chapter One","range":"1-2","star":80,"createTime":1700000001}},
            {"review":{"reviewId":"r2","content":"Great book","createTime":1700000002}}
          ]}""",
    )

    private fun successfulTransport(overrides: Map<String, HttpReply> = emptyMap()): FakeTransport =
        FakeTransport { path, _, _ ->
            overrides[path] ?: when (path) {
                "/api/user/notebook" -> notebookReply
                "/web/shelf/sync" -> shelfReply
                "/web/book/readinfo" -> readInfoReply
                "/web/book/bookmarklist" -> bookmarksReply
                "/web/review/list" -> reviewsReply
                else -> HttpReply(404, "{}")
            }
        }

    @Test
    fun syncWithCookieFetchesEveryEndpointAndKeepsCookieOutOfCache() {
        val store = FakeStore()
        val transport = successfulTransport()
        var clock = 1_000L
        val repo = WereadRepository(store, transport, baseUrl = "https://weread.test", now = { clock++ })

        val result = repo.syncWithCookie(fakeCookie)
        assertTrue(result is WereadSyncResult.Success)
        val snapshot = (result as WereadSyncResult.Success).snapshot
        assertEquals(1, snapshot.books.size)
        val book = snapshot.books.single()
        assertEquals("Alpha", book.title)
        assertEquals("个人成长", book.category)
        assertEquals(42, book.readingProgress)
        assertEquals(3600L, book.readingTime)
        assertEquals(3, book.totalReadDay)
        assertTrue(book.finished)
        assertEquals(3, snapshot.notes.count { it.bookId == "b1" })
        assertTrue(snapshot.notes.any { it.id == "hl:m1" && it.kind == WereadNoteKind.HIGHLIGHT })
        assertTrue(snapshot.notes.any { it.id == "rv:r1" && it.kind == WereadNoteKind.THOUGHT && it.star == 80 })
        assertTrue(snapshot.notes.any { it.id == "rv:r2" && it.kind == WereadNoteKind.REVIEW })
        assertEquals(2, snapshot.readingDays.size)
        assertTrue(snapshot.loggedIn)
        assertEquals(fakeCookie, store.cookie)
        assertEquals(1, store.cookieSaveCount)
        assertEquals(1, store.saveCount)

        val cacheJson = WereadCodec.toJson(store.data)
        assertFalse(cacheJson.contains("wr_skey"))
        assertFalse(cacheJson.contains("demo-cookie"))
        assertTrue(transport.requests.isNotEmpty())
        assertEquals(setOf("/api/user/notebook", "/web/shelf/sync", "/web/book/readinfo", "/web/book/bookmarklist", "/web/review/list"), transport.requests.map { it.first }.toSet())
        transport.requests.forEach { (_, _, headers) ->
            assertEquals(fakeCookie, headers["Cookie"])
        }
    }

    @Test
    fun invalidCookieFailsBeforeAnyRequest() {
        val store = FakeStore()
        val transport = successfulTransport()
        val repo = WereadRepository(store, transport)
        assertNull(WereadRepository.sanitizeCookie(""))
        assertNull(WereadRepository.sanitizeCookie("no equals here"))
        assertNull(WereadRepository.sanitizeCookie("session=demo\r\nInjected: bad"))
        assertEquals("session=demo", WereadRepository.sanitizeCookie("Cookie: session=demo"))
        assertEquals("session=demo", WereadRepository.sanitizeCookie("  session=demo  "))

        val result = repo.syncWithCookie("not a cookie")
        assertEquals(WereadSyncResult.Failure(WereadErrorKind.INVALID_COOKIE), result)
        assertTrue(transport.requests.isEmpty())
        assertEquals(0, store.saveCount)
        assertFalse(store.cookie.isNotEmpty())
    }

    @Test
    fun expiredCookieOnLoginSavesNothing() {
        val existing = WereadStoredData(
            books = listOf(WereadBook(id = "weread:b9", bookId = "b9", title = "Offline")),
            lastSyncedAt = 77,
        )
        val store = FakeStore(existing)
        val transport = FakeTransport { path, _, _ ->
            if (path == "/api/user/notebook") HttpReply(200, """{"errcode":-2012,"errmsg":"expired"}""")
            else HttpReply(200, "{}")
        }
        val repo = WereadRepository(store, transport)
        val result = repo.syncWithCookie(fakeCookie)
        assertEquals(WereadSyncResult.Failure(WereadErrorKind.COOKIE_EXPIRED), result)
        assertEquals(0, store.saveCount)
        assertEquals(0, store.cookieSaveCount)
        assertEquals("", store.cookie)
        assertEquals(existing, store.data)
    }

    @Test
    fun http401IsTreatedAsExpiredCookie() {
        val store = FakeStore()
        val transport = FakeTransport { _, _, _ -> HttpReply(401, "unauthorized") }
        val repo = WereadRepository(store, transport)
        assertEquals(WereadSyncResult.Failure(WereadErrorKind.COOKIE_EXPIRED), repo.syncWithCookie(fakeCookie))
        assertEquals(0, store.saveCount)
    }

    @Test
    fun savedSyncExpiredClearsCookieButKeepsOfflineShelf() {
        val existing = WereadStoredData(
            books = listOf(WereadBook(id = "weread:b9", bookId = "b9", title = "Offline")),
            lastSyncedAt = 77,
        )
        val store = FakeStore(existing, fakeCookie)
        val transport = FakeTransport { path, _, _ ->
            if (path == "/web/shelf/sync") HttpReply(200, """{"errcode":-2010,"errmsg":"login required"}""")
            else notebookReply
        }
        val repo = WereadRepository(store, transport)
        val result = repo.syncSaved()
        assertEquals(WereadSyncResult.Failure(WereadErrorKind.COOKIE_EXPIRED), result)
        assertEquals(1, store.clearCount)
        assertEquals("", store.cookie)
        assertEquals(existing, store.data)
        val snapshot = repo.loadSnapshot()
        assertFalse(snapshot.loggedIn)
        assertEquals("Offline", snapshot.books.single().title)
    }

    @Test
    fun savedSyncWithoutCookieReportsMissing() {
        val store = FakeStore()
        val repo = WereadRepository(store, successfulTransport())
        assertEquals(WereadSyncResult.Failure(WereadErrorKind.COOKIE_MISSING), repo.syncSaved())
    }

    @Test
    fun failedDetailFetchLeavesCacheAndCookieUntouched() {
        val existing = WereadStoredData(
            books = listOf(WereadBook(id = "weread:b9", bookId = "b9", title = "Offline")),
            lastSyncedAt = 77,
        )
        val store = FakeStore(existing)
        val transport = successfulTransport(mapOf("/web/book/bookmarklist" to HttpReply(500, "oops")))
        val repo = WereadRepository(store, transport)
        val result = repo.syncWithCookie(fakeCookie)
        assertEquals(WereadSyncResult.Failure(WereadErrorKind.SERVER), result)
        assertEquals(0, store.saveCount)
        assertEquals(0, store.cookieSaveCount)
        assertEquals(existing, store.data)
    }

    @Test
    fun networkFailureOnDetailIsReportedAsNetworkAndSavesNothing() {
        val store = FakeStore()
        val transport = FakeTransport { path, _, _ ->
            if (path == "/web/book/bookmarklist") throw IOException("offline")
            when (path) {
                "/api/user/notebook" -> notebookReply
                "/web/shelf/sync" -> shelfReply
                "/web/book/readinfo" -> readInfoReply
                "/web/review/list" -> reviewsReply
                else -> HttpReply(404, "{}")
            }
        }
        val repo = WereadRepository(store, transport)
        assertEquals(WereadSyncResult.Failure(WereadErrorKind.NETWORK), repo.syncWithCookie(fakeCookie))
        assertEquals(0, store.saveCount)
        assertEquals("", store.cookie)
    }

    @Test
    fun popularHighlightsNeedCookieAndAreCachedPerBook() {
        val store = FakeStore()
        val transport = FakeTransport { path, _, _ ->
            if (path == "/web/book/bestbookmarks") {
                HttpReply(
                    200,
                    """{"errcode":0,"bestBookMarks":{"chapters":[{"chapterUid":"c1","title":"Chapter One"}],
                       "items":[{"bookmarkId":"p1","markText":"Popular","totalCount":"50","chapterUid":"c1"},
                                {"bookmarkId":"p2","markText":"Second","totalCount":10}]}}""",
                )
            } else {
                HttpReply(404, "{}")
            }
        }
        val repo = WereadRepository(store, transport)
        assertEquals(WereadPopularResult.Failure(WereadErrorKind.COOKIE_MISSING), repo.fetchPopular("b1"))

        store.cookie = fakeCookie
        val result = repo.fetchPopular("b1")
        assertTrue(result is WereadPopularResult.Success)
        val success = result as WereadPopularResult.Success
        assertEquals(listOf("Popular", "Second"), success.items.map { it.markText })
        assertEquals("Chapter One", success.items[0].chapterTitle)
        assertEquals(2, success.snapshot.popularByBook.getValue("b1").size)
        assertFalse(WereadCodec.toJson(store.data).contains("demo-cookie"))
        val query = transport.requests.last().second
        assertEquals("b1", query["bookId"])
        assertEquals(WereadRepository.POPULAR_LIMIT.toString(), query["count"])
    }

    @Test
    fun expiredPopularCallClearsCookieAndKeepsData() {
        val existing = WereadStoredData(
            books = listOf(WereadBook(id = "weread:b1", bookId = "b1", title = "Alpha")),
        )
        val store = FakeStore(existing, fakeCookie)
        val transport = FakeTransport { _, _, _ -> HttpReply(200, """{"errcode":-2012}""") }
        val repo = WereadRepository(store, transport)
        assertEquals(WereadPopularResult.Failure(WereadErrorKind.COOKIE_EXPIRED), repo.fetchPopular("b1"))
        assertEquals("", store.cookie)
        assertEquals(existing, store.data)
    }

    @Test
    fun localNotesAddAndDeleteWithoutCookie() {
        val store = FakeStore()
        val repo = WereadRepository(store, successfulTransport(), now = { 1700000000000 })
        val afterAdd = repo.addLocalNote("b1", "  My note  ")
        val note = afterAdd.localNotes.single()
        assertEquals("b1", note.bookId)
        assertEquals("My note", note.content)
        assertEquals(1700000000000, note.createdAt)
        assertFalse(afterAdd.loggedIn)

        val blank = repo.addLocalNote("b1", "   ")
        assertEquals(1, blank.localNotes.size)

        val afterDelete = repo.deleteLocalNote(note.id)
        assertTrue(afterDelete.localNotes.isEmpty())
    }

    @Test
    fun signOutClearsCookieButKeepsCachedShelf() {
        val existing = WereadStoredData(
            books = listOf(WereadBook(id = "weread:b1", bookId = "b1", title = "Alpha")),
            lastSyncedAt = 55,
        )
        val store = FakeStore(existing, fakeCookie)
        val repo = WereadRepository(store, successfulTransport())
        val snapshot = repo.signOut()
        assertEquals("", store.cookie)
        assertFalse(snapshot.loggedIn)
        assertEquals("Alpha", snapshot.books.single().title)
    }
}
