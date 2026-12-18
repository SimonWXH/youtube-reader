package com.simon.youtubereader.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Upsert and JSON rules ported from `core/weread_store.go` and `core/weread_model.go`. */
class WereadCodecTest {

    @Test
    fun mergeBooksFillsBlankFieldsAndTakesNewestStamps() {
        val shelf = WereadBook(
            id = "weread:b1",
            bookId = "b1",
            title = "Shelf Title",
            author = "",
            coverUrl = "",
            readingProgress = 42,
            noteCount = 3,
            sort = 700,
            category = "认知",
            readingTime = 100,
            totalReadDay = 2,
            lastReadDate = 20261217,
        )
        val notebooks = WereadBook(
            id = "weread:b1",
            bookId = "b1",
            title = "",
            author = "Author",
            coverUrl = "https://example.invalid/cover.jpg",
            readingProgress = 30,
            noteCount = 1,
            sort = 900,
            category = "",
            readingTime = 3600,
            totalReadDay = 5,
            finished = true,
            lastReadDate = 20261218,
        )

        val merged = WereadCodec.mergeBooks(listOf(shelf), listOf(notebooks))
        assertEquals(1, merged.size)
        val book = merged.single()
        assertEquals("Shelf Title", book.title)
        assertEquals("Author", book.author)
        assertEquals("https://example.invalid/cover.jpg", book.coverUrl)
        assertEquals("认知", book.category)
        assertEquals(42, book.readingProgress)
        assertEquals(3, book.noteCount)
        assertEquals(900L, book.sort)
        assertEquals(3600L, book.readingTime)
        assertEquals(5, book.totalReadDay)
        assertEquals(20261218L, book.lastReadDate)
        assertTrue(book.finished)
    }

    @Test
    fun upsertBooksKeepsStoredTextAndNeverMovesStampsBackwards() {
        val existing = WereadBook(
            id = "weread:b1",
            bookId = "b1",
            title = "Stored",
            author = "Stored Author",
            coverUrl = "https://example.invalid/old.jpg",
            category = "商业",
            readingProgress = 80,
            sort = 500,
            updatedAt = 2000,
            finished = true,
        )
        val incoming = WereadBook(
            id = "weread:b1",
            bookId = "b1",
            title = "",
            author = "",
            coverUrl = "",
            category = "",
            readingProgress = 10,
            sort = 100,
            updatedAt = 1000,
            noteCount = 4,
            finished = false,
        )

        val updated = WereadCodec.upsertBooks(listOf(existing), listOf(incoming)).single()
        assertEquals("Stored", updated.title)
        assertEquals("Stored Author", updated.author)
        assertEquals("https://example.invalid/old.jpg", updated.coverUrl)
        assertEquals("商业", updated.category)
        assertEquals(80, updated.readingProgress)
        assertEquals(500L, updated.sort)
        assertEquals(2000L, updated.updatedAt)
        assertEquals(4, updated.noteCount)
        assertTrue(updated.finished)
    }

    @Test
    fun emptyIncomingDoesNotClearStoredBooks() {
        val existing = listOf(WereadBook(id = "weread:b1", bookId = "b1", title = "One"))
        assertEquals(existing, WereadCodec.upsertBooks(existing, emptyList()))
    }

    @Test
    fun upsertNotesKeepsStoredTextAndTakesNewerStamp() {
        val existing = WereadNote(
            id = "hl:1",
            bookId = "b1",
            kind = WereadNoteKind.HIGHLIGHT,
            content = "Kept text",
            chapterName = "Chapter",
            range = "1-2",
            updatedAt = 50,
        )
        val incoming = WereadNote(
            id = "hl:1",
            bookId = "b1",
            kind = WereadNoteKind.HIGHLIGHT,
            content = "",
            chapterName = "",
            range = "",
            updatedAt = 10,
        )
        val updated = WereadCodec.upsertNotes(listOf(existing), listOf(incoming)).single()
        assertEquals("Kept text", updated.content)
        assertEquals("Chapter", updated.chapterName)
        assertEquals("1-2", updated.range)
        assertEquals(50L, updated.updatedAt)
    }

    @Test
    fun readingDaysReplaceSameBookDayAndSkipInvalidRows() {
        val existing = listOf(WereadReadingDay("b1", 20261218, 100))
        val updated = WereadCodec.upsertReadingDays(
            existing,
            listOf(
                WereadReadingDay("b1", 20261218, 400),
                WereadReadingDay("b1", 20261217, 60),
                WereadReadingDay("", 20261218, 999),
                WereadReadingDay("b2", 0, 999),
            ),
        )
        assertEquals(2, updated.size)
        assertEquals(400L, updated.first { it.bookId == "b1" && it.day == 20261218 }.seconds)
        assertEquals(60L, updated.first { it.bookId == "b1" && it.day == 20261217 }.seconds)
    }

    @Test
    fun jsonRoundTripKeepsEveryFieldAndNeverCarriesCookie() {
        val data = WereadStoredData(
            books = listOf(
                WereadBook(
                    id = "weread:b1",
                    bookId = "b1",
                    title = "Alpha",
                    author = "Author",
                    coverUrl = "https://example.invalid/a.jpg",
                    readingProgress = 42,
                    markedStatus = 1,
                    noteCount = 2,
                    reviewCount = 1,
                    bookmarkCount = 3,
                    sort = 900,
                    updatedAt = 123,
                    category = "认知",
                    readingTime = 3600,
                    totalReadDay = 4,
                    finished = true,
                    lastReadDate = 20261218,
                ),
            ),
            notes = listOf(
                WereadNote(
                    id = "rv:1",
                    bookId = "b1",
                    kind = WereadNoteKind.THOUGHT,
                    content = "I think",
                    abstract = "Quote",
                    chapterUid = "c1",
                    chapterIdx = 1,
                    chapterName = "One",
                    range = "1-2",
                    colorStyle = "1",
                    star = 80,
                    isFinish = true,
                    createTime = 1700000000000,
                    updatedAt = 55,
                ),
            ),
            readingDays = listOf(WereadReadingDay("b1", 20261218, 600)),
            popularByBook = mapOf(
                "b1" to listOf(
                    WereadPopularHighlight(
                        id = "pop:b1:p1",
                        bookId = "b1",
                        chapterUid = "c1",
                        chapterTitle = "One",
                        markText = "Popular",
                        totalCount = 50,
                        range = "1-2",
                        updatedAt = 66,
                    ),
                ),
            ),
            localNotes = listOf(WereadLocalNote("local:1:1", "b1", "Mine", 1700000000000)),
            lastSyncedAt = 999,
        )

        val json = WereadCodec.toJson(data)
        assertFalse(json.contains("wr_skey"))
        val decoded = WereadCodec.fromJson(json)
        assertEquals(data, decoded)
    }

    @Test
    fun malformedJsonFallsBackToEmptyStore() {
        val decoded = WereadCodec.fromJson("{not json")
        assertEquals(WereadStoredData(), decoded)
    }
}
