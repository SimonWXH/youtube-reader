package com.simon.youtubereader.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Parser behavior ported from `core/weread_web.go` and `core/weread_parse.go`. */
class WereadWebParserTest {

    @Test
    fun notebooksAcceptStringAndNumericFields() {
        val raw = """
            {"errcode":0,"books":[
              {"bookId":"b1","book":{"title":"Alpha","author":"A","cover":"https://example.invalid/a.jpg"},
               "readingProgress":"42","markedStatus":"1","noteCount":"3","reviewCount":"2","bookmarkCount":"5","sort":"700"},
              {"bookId":123,"book":{"title":"Numeric"},"sort":900},
              {"bookId":"","book":{"title":"Skipped"}}
            ]}
        """.trimIndent()
        val books = WereadWebParser.parseNotebooks(raw)
        assertEquals(2, books.size)
        val first = books[0]
        assertEquals("weread:b1", first.id)
        assertEquals("Alpha", first.title)
        assertEquals("https://example.invalid/a.jpg", first.coverUrl)
        assertEquals(42, first.readingProgress)
        assertEquals(3, first.noteCount)
        assertEquals(2, first.reviewCount)
        assertEquals(5, first.bookmarkCount)
        assertEquals(700L, first.sort)
        assertEquals("weread:123", books[1].id)
        assertEquals("Numeric", books[1].title)
    }

    @Test
    fun shelfSkipsOfficialAccountsAndKeepsPrimaryCategory() {
        val raw = """
            {"errcode":0,"books":[
              {"bookId":"b1","title":"Alpha","author":"A","cover":"https://example.invalid/a.jpg",
               "category":"个人成长-认知思维","readingProgress":30,"readUpdateTime":1200,
               "finishReading":1},
              {"bookId":"MP_WXS_123","title":"Official"},
              {"bookId":"b2","book":{"title":"Beta","author":"B"},"category":"商业-管理",
               "readingProgress":90,"markedStatus":1,"updateTime":1800,"sort":50}
            ]}
        """.trimIndent()
        val books = WereadWebParser.parseShelf(raw)
        assertEquals(2, books.size)
        assertEquals("个人成长", books[0].category)
        assertEquals("个人成长", WereadWebParser.primaryCategory(" 个人成长 - 认知思维 "))
        assertEquals(1200L, books[0].sort)
        assertTrue(books[0].finished)
        val second = books[1]
        assertEquals("Beta", second.title)
        assertEquals("B", second.author)
        assertEquals("商业", second.category)
        assertEquals(1800L, second.sort)
        assertTrue(second.finished)
        assertEquals(90, second.readingProgress)
    }

    @Test
    fun readInfoAggregatesSameDayRowsAndParsesFinished() {
        val raw = """
            {"errcode":0,"readingTime":"3600","totalReadDay":"3","readingProgress":"42",
             "finishedDate":1700000000000,
             "readDetail":{"data":[
               {"readDate":20261218,"readTime":"600"},
               {"readDate":20261218,"readTime":300},
               {"readDate":"20261217","readTime":"1200"},
               {"readDate":0,"readTime":"999"}
             ]}}
        """.trimIndent()
        val info = WereadWebParser.parseReadInfo("b1", raw)
        assertEquals(3600L, info.readingTime)
        assertEquals(3, info.totalReadDay)
        assertEquals(42, info.readingProgress)
        assertTrue(info.finished)
        assertEquals(20261218L, info.lastReadDate)
        assertEquals(2, info.days.size)
        assertEquals(900L, info.days.first { it.day == 20261218 }.seconds)
        assertEquals(1200L, info.days.first { it.day == 20261217 }.seconds)
        assertTrue(info.days.all { it.bookId == "b1" })
    }

    @Test
    fun bookmarksResolveChapterNamesAndSkipRemovedMarks() {
        val raw = """
            {"chapters":[{"chapterUid":"c1","title":"Chapter One"}],
             "updated":[
               {"bookmarkId":"m1","bookId":"b1","chapterUid":"c1","markText":"Insight","type":1,
                "range":"100-120","colorStyle":"1","createTime":"1700000000"},
               {"bookmarkId":"m2","markText":"Removed","type":0},
               {"chapterUid":"c1","markText":"No id","type":1}
             ]}
        """.trimIndent()
        val notes = WereadWebParser.parseBookmarks("b1", raw)
        assertEquals(1, notes.size)
        val note = notes.single()
        assertEquals("hl:m1", note.id)
        assertEquals("b1", note.bookId)
        assertEquals(WereadNoteKind.HIGHLIGHT, note.kind)
        assertEquals("Insight", note.content)
        assertEquals("Chapter One", note.chapterName)
        assertEquals("100-120", note.range)
        assertEquals(1700000000L, note.createTime)
    }

    @Test
    fun bookmarksKeepHighlightsWithoutTypeAndSkipExplicitBookmarks() {
        val raw = """
            {"chapters":[{"chapterUid":"c1","title":"Chapter One"}],
             "updated":[
               {"bookmarkId":"m1","bookId":"b1","chapterUid":"c1","markText":"No type"},
               {"bookmarkId":"m2","bookId":"b1","chapterUid":"c1","markText":"String type","type":"1"},
               {"bookmarkId":"m3","bookId":"b1","chapterUid":"c1","markText":"Bookmark","type":0}
             ]}
        """.trimIndent()
        val notes = WereadWebParser.parseBookmarks("b1", raw)
        assertEquals(2, notes.size)
        assertEquals(setOf("hl:m1", "hl:m2"), notes.map { it.id }.toSet())
        assertTrue(notes.all { it.kind == WereadNoteKind.HIGHLIGHT })
    }

    @Test
    fun bookmarksParseRealNumericTypeHighlightsAndSkipTypeZeroBookmarks() {
        val raw = """
            {"synckey":123,"chapters":[{"bookId":"b1","chapterIdx":1,"chapterUid":"c1","title":"Chapter One"}],
             "removed":[],
             "updated":[
               {"bookId":"b1","bookVersion":"1","bookmarkId":"h1","chapterIdx":1,"chapterName":"Chapter One",
                "chapterUid":"c1","colorStyle":"1","contextAbstract":"context","createTime":1700000000,
                "markText":"Highlight","range":"1-2","style":"1","type":1},
               {"bookId":"b1","bookmarkId":"b0","chapterUid":"c1","markText":"Bookmark","type":0}
             ]}
        """.trimIndent()
        val notes = WereadWebParser.parseBookmarks("b1", raw)
        assertEquals(1, notes.size)
        val note = notes.single()
        assertEquals("hl:h1", note.id)
        assertEquals(WereadNoteKind.HIGHLIGHT, note.kind)
        assertEquals("Highlight", note.content)
        assertEquals("Chapter One", note.chapterName)
        assertEquals("1-2", note.range)
    }

    @Test
    fun reviewsSplitThoughtsFromReviewsAndKeepStarAbsentAsMinusOne() {
        val raw = """
            {"synckey":"88","hasMore":1,"reviews":[
              {"review":{"reviewId":"r1","content":"I think","abstract":"Quote",
               "chapterUid":"c1","chapterIdx":"3","chapterName":"One","range":"1-2",
               "createTime":"1700000001","star":"80","isFinish":true}},
              {"review":{"reviewId":"r2","content":"Great book","createTime":1700000002}}
            ]}
        """.trimIndent()
        val page = WereadWebParser.parseReviews("b1", raw)
        assertEquals(2, page.notes.size)
        assertTrue(page.hasMore)
        assertEquals(88L, page.syncKey)
        val thought = page.notes[0]
        assertEquals("rv:r1", thought.id)
        assertEquals(WereadNoteKind.THOUGHT, thought.kind)
        assertEquals("Quote", thought.abstract)
        assertEquals("One", thought.chapterName)
        assertEquals(80, thought.star)
        assertTrue(thought.isFinish)
        val review = page.notes[1]
        assertEquals(WereadNoteKind.REVIEW, review.kind)
        assertEquals("Great book", review.content)
        assertEquals(-1, review.star)
    }

    @Test
    fun popularHighlightsSortByCountAndApplyLimit() {
        val raw = """
            {"errcode":0,"bestBookMarks":{
              "chapters":[{"chapterUid":"c1","title":"Chapter One"}],
              "items":[
                {"bookmarkId":"p1","markText":"Lower","totalCount":"10","chapterUid":"c1"},
                {"bookmarkId":"p2","markText":"Higher","totalCount":"50","chapterTitle":"Explicit"},
                {"bookmarkId":"p3","markText":"","totalCount":"99"},
                {"bookmarkId":"p4","markText":"Middle","totalCount":30}
              ]}}
        """.trimIndent()
        val all = WereadWebParser.parsePopularHighlights("b1", raw)
        assertEquals(3, all.size)
        assertEquals("Higher", all[0].markText)
        assertEquals("Explicit", all[0].chapterTitle)
        assertEquals(50, all[0].totalCount)
        assertEquals("Middle", all[1].markText)
        assertEquals("Lower", all[2].markText)
        assertEquals("Chapter One", all[2].chapterTitle)
        assertEquals("pop:b1:p2", all[0].id)

        val limited = WereadWebParser.parsePopularHighlights("b1", raw, limit = 2)
        assertEquals(2, limited.size)
        assertFalse(limited.any { it.markText == "Lower" })
    }
}
