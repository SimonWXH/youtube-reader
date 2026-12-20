package com.simon.youtubereader.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.IOException
import java.util.concurrent.CopyOnWriteArrayList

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
        val requests = CopyOnWriteArrayList<Triple<String, Map<String, String>, Map<String, String>>>()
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
        val bookmarkRequest = transport.requests.first { it.first == "/web/book/bookmarklist" }
        assertEquals("b1", bookmarkRequest.second["bookId"])
        assertEquals("https://weread.test/web/reader/b1", bookmarkRequest.third["Referer"])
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
    fun http401IsConfirmedExpiredByNotebookProbe() {
        val store = FakeStore()
        val transport = FakeTransport { _, _, _ -> HttpReply(401, "unauthorized") }
        val repo = WereadRepository(store, transport)
        assertEquals(WereadSyncResult.Failure(WereadErrorKind.COOKIE_EXPIRED), repo.syncWithCookie(fakeCookie))
        assertEquals(0, store.saveCount)
        assertEquals(2, transport.requests.size)
        assertTrue(transport.requests.all { it.first == "/api/user/notebook" })
    }

    @Test
    fun savedSyncExpiredKeepsCookieAndOfflineShelf() {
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
        assertEquals(0, store.clearCount)
        assertEquals(fakeCookie, store.cookie)
        assertEquals(existing, store.data)
        val snapshot = repo.loadSnapshot()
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
    fun expiredPopularCallKeepsCookieAndData() {
        val existing = WereadStoredData(
            books = listOf(WereadBook(id = "weread:b1", bookId = "b1", title = "Alpha")),
        )
        val store = FakeStore(existing, fakeCookie)
        val transport = FakeTransport { _, _, _ -> HttpReply(200, """{"errcode":-2012}""") }
        val repo = WereadRepository(store, transport)
        assertEquals(WereadPopularResult.Failure(WereadErrorKind.COOKIE_EXPIRED), repo.fetchPopular("b1"))
        assertEquals(0, store.clearCount)
        assertEquals(fakeCookie, store.cookie)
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

    @Test
    fun mergeCookieReplacesExistingNamesInPlaceAndDropsAttributes() {
        assertNull(WereadRepository.mergeCookie("a=1; b=2", listOf("a=1; Path=/")))
        assertNull(WereadRepository.mergeCookie("a=1", emptyList()))
        assertEquals(
            "a=1; b=3; c=4",
            WereadRepository.mergeCookie(
                "a=1; b=2",
                listOf("b=3; Path=/; HttpOnly", "c=4; SameSite=Lax", "broken", "=x", "d="),
            ),
        )
    }

    @Test
    fun setCookieRotationRenewsSessionAndPersistsCookieLocally() {
        val store = FakeStore()
        val initial = "session=demo-cookie; reader_id=demo-reader"
        val rotated = "session=rotated-cookie; reader_id=demo-reader; extra=added"
        val transport = FakeTransport { path, _, _ ->
            when (path) {
                "/api/user/notebook" -> HttpReply(
                    200,
                    """{"errcode":0,"books":[{"bookId":"b1","book":{"title":"Alpha"},"noteCount":"1","sort":"7"}]}""",
                    setCookies = listOf(
                        "session=rotated-cookie; Path=/; HttpOnly; Max-Age=3600",
                        "extra=added; SameSite=Lax",
                    ),
                )
                "/web/shelf/sync" -> shelfReply
                "/web/book/readinfo" -> readInfoReply
                "/web/book/bookmarklist" -> bookmarksReply
                "/web/review/list" -> reviewsReply
                else -> HttpReply(404, "{}")
            }
        }
        val repo = WereadRepository(store, transport, baseUrl = "https://weread.test")
        val result = repo.syncWithCookie(initial)
        assertTrue(result is WereadSyncResult.Success)
        assertEquals(rotated, store.cookie)
        assertEquals(1, store.cookieSaveCount)
        assertEquals(initial, transport.requests.first { it.first == "/api/user/notebook" }.third["Cookie"])
        transport.requests.filter { it.first != "/api/user/notebook" }.forEach { (_, _, headers) ->
            assertEquals(rotated, headers["Cookie"])
        }
        assertFalse(WereadCodec.toJson(store.data).contains("rotated-cookie"))
    }

    @Test
    fun popularSuccessPersistsRotatedCookie() {
        val store = FakeStore(initialCookie = fakeCookie)
        val transport = FakeTransport { path, _, _ ->
            if (path == "/web/book/bestbookmarks") {
                HttpReply(
                    200,
                    """{"errcode":0,"bestBookMarks":{"items":[{"bookmarkId":"p1","markText":"Popular","totalCount":5}]}}""",
                    setCookies = listOf("session=popular-rotated; Path=/"),
                )
            } else {
                HttpReply(404, "{}")
            }
        }
        val repo = WereadRepository(store, transport)
        val result = repo.fetchPopular("b1")
        assertTrue(result is WereadPopularResult.Success)
        assertEquals("session=popular-rotated; reader_id=demo-reader", store.cookie)
    }

    @Test
    fun prefersAnnotatedBooksThenFillsRecentSlots() {
        val notebook = HttpReply(
            200,
            """{"errcode":0,"books":[
                {"bookId":"recent1","book":{"title":"R1"},"sort":"500"},
                {"bookId":"recent2","book":{"title":"R2"},"sort":"400"},
                {"bookId":"note-old","book":{"title":"N1"},"noteCount":"2","sort":"100"},
                {"bookId":"review-old","book":{"title":"N2"},"reviewCount":"1","sort":"80"},
                {"bookId":"bookmark-old","book":{"title":"N3"},"bookmarkCount":"1","sort":"60"}
              ]}""",
        )
        val shelf = HttpReply(
            200,
            """{"errcode":0,"books":[
                {"bookId":"recent1","title":"R1","readUpdateTime":500},
                {"bookId":"recent2","title":"R2","readUpdateTime":400},
                {"bookId":"note-old","title":"N1","readUpdateTime":100},
                {"bookId":"review-old","title":"N2","readUpdateTime":80},
                {"bookId":"bookmark-old","title":"N3","readUpdateTime":60}
              ]}""",
        )
        fun newTransport() = FakeTransport { path, query, _ ->
            val bookId = query["bookId"].orEmpty()
            when (path) {
                "/api/user/notebook" -> notebook
                "/web/shelf/sync" -> shelf
                "/web/book/readinfo" -> HttpReply(
                    200,
                    """{"errcode":0,"readingTime":"10","totalReadDay":"1","readingProgress":"5"}""",
                )
                "/web/book/bookmarklist" -> HttpReply(
                    200,
                    """{"errcode":0,"chapters":[{"chapterUid":"c1","title":"Chapter"}],
                        "updated":[{"bookmarkId":"m-$bookId","bookId":"$bookId","chapterUid":"c1",
                                    "markText":"Highlight","type":1}]}""",
                )
                "/web/review/list" -> HttpReply(200, """{"errcode":0,"hasMore":0,"synckey":0,"reviews":[]}""")
                else -> HttpReply(404, "{}")
            }
        }

        val store = FakeStore()
        val transport = newTransport()
        val repo = WereadRepository(store, transport, baseUrl = "https://weread.test", detailLimit = 4)
        val result = repo.syncWithCookie(fakeCookie)
        assertTrue(result is WereadSyncResult.Success)
        val snapshot = (result as WereadSyncResult.Success).snapshot
        val fetched = transport.requests
            .filter { it.first == "/web/book/bookmarklist" }
            .map { it.second["bookId"] }
            .toSet()
        assertEquals(setOf("note-old", "review-old", "bookmark-old", "recent1"), fetched)
        assertEquals(5, snapshot.books.size)
        assertEquals("R2", snapshot.books.first { it.bookId == "recent2" }.title)
        assertEquals(
            setOf("hl:m-note-old", "hl:m-review-old", "hl:m-bookmark-old", "hl:m-recent1"),
            snapshot.notes.map { it.id }.toSet(),
        )

        // More annotated books than the limit still includes every one of them.
        val smallTransport = newTransport()
        val small = WereadRepository(
            FakeStore(),
            smallTransport,
            baseUrl = "https://weread.test",
            detailLimit = 2,
        )
        assertTrue(small.syncWithCookie(fakeCookie) is WereadSyncResult.Success)
        assertEquals(
            setOf("note-old", "review-old", "bookmark-old"),
            smallTransport.requests
                .filter { it.first == "/web/book/bookmarklist" }
                .map { it.second["bookId"] }
                .toSet(),
        )
    }

    @Test
    fun detailFailureSkipsOnlyFailingBookAndSavesOthers() {
        val existing = WereadStoredData(
            books = listOf(WereadBook(id = "weread:b2", bookId = "b2", title = "Old B2", updatedAt = 1)),
            notes = listOf(
                WereadNote(
                    id = "hl:old-b2",
                    bookId = "b2",
                    kind = WereadNoteKind.HIGHLIGHT,
                    content = "Keep",
                    updatedAt = 1,
                ),
            ),
        )
        val store = FakeStore(existing)
        val notebook = HttpReply(
            200,
            """{"errcode":0,"books":[
                {"bookId":"b1","book":{"title":"One"},"noteCount":"1","sort":"20"},
                {"bookId":"b2","book":{"title":"Two"},"noteCount":"1","sort":"10"}
              ]}""",
        )
        val shelf = HttpReply(
            200,
            """{"errcode":0,"books":[
                {"bookId":"b1","title":"One","readUpdateTime":20},
                {"bookId":"b2","title":"Two","readUpdateTime":10}
              ]}""",
        )
        val transport = FakeTransport { path, query, _ ->
            val bookId = query["bookId"].orEmpty()
            when (path) {
                "/api/user/notebook" -> notebook
                "/web/shelf/sync" -> shelf
                "/web/book/readinfo" -> HttpReply(
                    200,
                    """{"errcode":0,"readingTime":"100","totalReadDay":"1","readingProgress":"10"}""",
                )
                "/web/book/bookmarklist" -> if (bookId == "b2") {
                    HttpReply(500, "oops")
                } else {
                    HttpReply(
                        200,
                        """{"errcode":0,"chapters":[{"chapterUid":"c1","title":"Chapter"}],
                            "updated":[{"bookmarkId":"m-$bookId","bookId":"$bookId","chapterUid":"c1",
                                        "markText":"H","type":1}]}""",
                    )
                }
                "/web/review/list" -> HttpReply(200, """{"errcode":0,"hasMore":0,"synckey":0,"reviews":[]}""")
                else -> HttpReply(404, "{}")
            }
        }
        val repo = WereadRepository(store, transport, baseUrl = "https://weread.test")
        val result = repo.syncWithCookie(fakeCookie)
        assertTrue(result is WereadSyncResult.Success)
        val snapshot = (result as WereadSyncResult.Success).snapshot
        assertEquals(2, snapshot.books.size)
        assertEquals("Two", snapshot.books.first { it.bookId == "b2" }.title)
        assertTrue(snapshot.notes.any { it.id == "hl:m-b1" && it.content == "H" })
        assertFalse(snapshot.notes.any { it.id == "hl:m-b2" })
        assertTrue(snapshot.notes.any { it.id == "hl:old-b2" && it.content == "Keep" })
        assertEquals(1, store.saveCount)
    }

    @Test
    fun forbiddenEndpointIsNotExpiredWhenNotebookProbeSucceeds() {
        val existing = WereadStoredData(
            books = listOf(WereadBook(id = "weread:b1", bookId = "b1", title = "Alpha")),
        )
        val store = FakeStore(existing, fakeCookie)
        val transport = FakeTransport { path, _, _ ->
            when (path) {
                "/api/user/notebook" -> notebookReply
                "/web/shelf/sync" -> HttpReply(403, "forbidden")
                else -> HttpReply(404, "{}")
            }
        }
        val repo = WereadRepository(store, transport, baseUrl = "https://weread.test")
        assertEquals(WereadSyncResult.Failure(WereadErrorKind.SERVER), repo.syncSaved())
        assertEquals(2, transport.requests.count { it.first == "/api/user/notebook" })
        assertEquals(fakeCookie, store.cookie)
        assertEquals(0, store.clearCount)
        assertEquals(0, store.saveCount)
        assertEquals(existing, store.data)
    }

    @Test
    fun savedBookSyncRefreshesOnlySelectedBook() {
        val store = FakeStore(initialCookie = fakeCookie)
        val notebook = HttpReply(
            200,
            """{"errcode":0,"books":[
                {"bookId":"b1","book":{"title":"One"},"noteCount":"1","sort":"20"},
                {"bookId":"b2","book":{"title":"Two"},"noteCount":"1","sort":"10"}
              ]}""",
        )
        val shelf = HttpReply(
            200,
            """{"errcode":0,"books":[
                {"bookId":"b1","title":"One","readUpdateTime":20},
                {"bookId":"b2","title":"Two","readUpdateTime":10}
              ]}""",
        )
        val transport = FakeTransport { path, query, _ ->
            val bookId = query["bookId"].orEmpty()
            when (path) {
                "/api/user/notebook" -> notebook
                "/web/shelf/sync" -> shelf
                "/web/book/readinfo" -> HttpReply(
                    200,
                    """{"errcode":0,"readingTime":"120","totalReadDay":"2","readingProgress":"40"}""",
                )
                "/web/book/bookmarklist" -> HttpReply(
                    200,
                    """{"errcode":0,"updated":[{"bookmarkId":"m-$bookId","bookId":"$bookId",
                        "markText":"H","type":1}]}""",
                )
                "/web/review/list" -> HttpReply(200, """{"errcode":0,"hasMore":0,"synckey":0,"reviews":[]}""")
                else -> HttpReply(404, "{}")
            }
        }
        val repo = WereadRepository(store, transport, baseUrl = "https://weread.test")
        val result = repo.syncSavedBook("b2")
        assertTrue(result is WereadSyncResult.Success)
        val snapshot = (result as WereadSyncResult.Success).snapshot
        assertEquals(2, snapshot.books.size)
        assertTrue(snapshot.notes.any { it.id == "hl:m-b2" && it.bookId == "b2" })
        assertFalse(snapshot.notes.any { it.bookId == "b1" })
        assertEquals(
            listOf("b2"),
            transport.requests.filter { it.first == "/web/book/bookmarklist" }.map { it.second["bookId"] },
        )
        assertEquals(
            listOf("b2"),
            transport.requests.filter { it.first == "/web/book/readinfo" }.map { it.second["bookId"] },
        )
        assertEquals(1, store.saveCount)
    }
}
