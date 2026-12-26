package com.simon.youtubereader.data

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Read Later models match the macOS `core/read_later_model.go` identity, range and JSON rules. */
class ReadLaterModelsTest {

    @Test
    fun canonicalUrlDeduplicatesToTheMacItemId() {
        val first = ReadLaterIdentity.newItem(
            rawUrl = "https://example.com/x?utm_source=test#section",
            title = "Saved page",
            source = ReadLaterSource.MANUAL,
            now = 1000,
        )
        val same = ReadLaterIdentity.newItem(
            rawUrl = "https://EXAMPLE.com/x/",
            title = "Saved page",
            source = ReadLaterSource.RSS,
            now = 2000,
        )
        assertNotNull(first)
        assertNotNull(same)
        assertEquals("later:54cef8f42f3f31ad", first!!.id)
        assertEquals(first.id, same!!.id)
        assertEquals("https://example.com/x", first.url)
    }

    @Test
    fun invalidOrNonHttpLinksAreRejected() {
        assertNull(ReadLaterIdentity.newItem("ftp://example.com/x", "FTP", ReadLaterSource.MANUAL))
        assertNull(ReadLaterIdentity.newItem("not a url", "Bad", ReadLaterSource.MANUAL))
        assertNull(ReadLaterIdentity.newItem("", "Empty", ReadLaterSource.MANUAL))
    }

    @Test
    fun starAndDeleteFollowTheMacStamps() {
        val item = ReadLaterIdentity.newItem("https://example.com/x", "X", ReadLaterSource.RSS, "art:1", now = 1000)!!
        val starred = item.applyStar(true, 1500)
        assertTrue(starred.starred)
        assertEquals(1500L, starred.starredAt)
        assertEquals(1500L, starred.updatedAt)
        val unchanged = item.applyStar(false, 1600)
        assertEquals(item, unchanged)

        val deleted = item.applyDelete(3000)
        assertTrue(deleted.deleted)
        assertEquals(3000L, deleted.deletedAt)
        assertEquals(3000L, deleted.updatedAt)
        // A later delete keeps the earliest tombstone stamp, as Go ApplyDelete does.
        val again = deleted.applyDelete(4000)
        assertEquals(3000L, again.deletedAt)
        assertEquals(4000L, again.updatedAt)
    }

    @Test
    fun rangesNormalizeLikeMac() {
        val normalized = ReadLaterIdentity.normalizeRanges(
            listOf(
                ReadLaterHighlightRange(block = 1, start = 5, end = 9),
                ReadLaterHighlightRange(block = 0, start = 10, end = 14),
                ReadLaterHighlightRange(block = 0, start = 0, end = 4),
                ReadLaterHighlightRange(block = 0, start = 4, end = 6),
                ReadLaterHighlightRange(block = 0, start = -1, end = 3),
                ReadLaterHighlightRange(block = 2, start = 2, end = 2),
            ),
        )
        assertEquals(
            listOf(
                ReadLaterHighlightRange(block = 0, start = 0, end = 6),
                ReadLaterHighlightRange(block = 0, start = 10, end = 14),
                ReadLaterHighlightRange(block = 1, start = 5, end = 9),
            ),
            normalized,
        )
    }

    @Test
    fun highlightIdMatchesMacAndDefaultsColor() {
        val hl = ReadLaterIdentity.newHighlight(
            itemId = "later:54cef8f42f3f31ad",
            ranges = listOf(
                ReadLaterHighlightRange(block = 1, start = 2, end = 4),
                ReadLaterHighlightRange(block = 0, start = 0, end = 5),
            ),
            quote = "  quoted passage  ",
            color = "",
            now = 100,
        )
        assertNotNull(hl)
        assertEquals("hl:62370554e6e228c6", hl!!.id)
        assertEquals("yellow", hl.color)
        assertEquals("quoted passage", hl.quote)
        assertEquals(
            listOf(
                ReadLaterHighlightRange(block = 0, start = 0, end = 5),
                ReadLaterHighlightRange(block = 1, start = 2, end = 4),
            ),
            hl.ranges,
        )
    }

    @Test
    fun syncJsonMatchesMacShapeAndKeepsNotesLocal() {
        val item = ReadLaterIdentity.newItem(
            "https://example.com/x",
            "X",
            ReadLaterSource.RAINDROP,
            "rd-1",
            now = 1000,
        )!!.applyStar(true, 2000)
        val itemJson = JSONObject(item.toJson().toString())
        assertEquals("later:54cef8f42f3f31ad", itemJson.getString("id"))
        assertEquals("raindrop", itemJson.getString("source"))
        assertEquals("rd-1", itemJson.getString("sourceRef"))
        assertEquals(true, itemJson.getBoolean("starred"))
        assertEquals(2000L, itemJson.getLong("starredAt"))
        assertFalse(itemJson.has("deleted"))
        assertFalse(itemJson.has("content"))

        val hl = ReadLaterIdentity.newHighlight(
            itemId = item.id,
            ranges = listOf(ReadLaterHighlightRange(0, 0, 4)),
            quote = "quote",
            color = "green",
            note = "private thought",
            now = 100,
        )!!
        val hlJson = JSONObject(hl.toJson().toString())
        assertFalse("notes must stay out of the shared sync file", hlJson.has("note"))
        assertFalse(hlJson.has("body"))
        assertEquals(1, hlJson.getJSONArray("ranges").length())
        assertEquals("green", hlJson.getString("color"))

        // An older build's note field in the sync file is ignored rather than trusted.
        val foreign = JSONObject(
            """{"id":"hl:1","itemId":"later:x","ranges":[{"block":0,"start":0,"end":2}],"quote":"q","note":"from peer"}""",
        )
        val parsed = ReadLaterHighlight.fromJson("hl:1", foreign)!!
        assertEquals("", parsed.note)
    }

    @Test
    fun readingMinutesFollowTheMacFormula() {
        assertEquals(0, ReadLaterIdentity.readingMinutes(0))
        assertEquals(1, ReadLaterIdentity.readingMinutes(1))
        assertEquals(1, ReadLaterIdentity.readingMinutes(200))
        assertEquals(2, ReadLaterIdentity.readingMinutes(201))
        assertEquals(4, ReadLaterIdentity.readingMinutes(800))
    }

    @Test
    fun wordCountCountsCjkCharactersAndLatinWords() {
        assertEquals(7, ReadLaterIdentity.estimateWordCount("本地优先 sync 很棒"))
        assertEquals(3, ReadLaterIdentity.estimateWordCount("one two three"))
        assertEquals(0, ReadLaterIdentity.estimateWordCount("   "))
    }

    @Test
    fun thumbnailUrlRoundTripsAndDefaultsEmptyForLegacyJson() {
        val article = ArticleItem(
            id = "art:1",
            sourceTitle = "SSPAI",
            title = "Cover post",
            feedId = "feed:1",
            link = "https://sspai.com/post/1",
            author = "Author",
            publishedAt = "2026-12-19T00:00:00Z",
            publishedAtMillis = 1000L,
            summary = "summary",
            heroImageUrl = "https://cdnfile.sspai.com/cover.jpg",
        )
        val item = ReadLaterIdentity.fromRssArticle(article, now = 1000L)!!
        assertEquals("https://cdnfile.sspai.com/cover.jpg", item.thumbnailUrl)
        val roundTripped = ReadLaterItem.fromJson(item.id, JSONObject(item.toJson().toString()))!!
        assertEquals("https://cdnfile.sspai.com/cover.jpg", roundTripped.thumbnailUrl)

        val legacy = JSONObject("""{"id":"later:old","url":"https://example.com/old","title":"Old","source":"manual","createdAt":1,"updatedAt":1}""")
        val parsedLegacy = ReadLaterItem.fromJson("later:old", legacy)!!
        assertEquals("", parsedLegacy.thumbnailUrl)

        val csv = ReadLaterImport.parse(
            "raindrop.csv",
            "id,title,url,cover,created\n1,Test,https://example.com/rd,https://example.com/cover.png,2026-12-19T00:00:00Z\n",
            now = 2000L,
        )!!
        assertEquals("https://example.com/cover.png", csv.items.single().thumbnailUrl)
    }

    @Test
    fun excerptRoundTripsAndCollapsesToTwoLinePreview() {
        val raw = "First line.\n\nSecond   line\twith   extra spacing."
        val item = ReadLaterIdentity.newItem("https://example.com/excerpt", "Excerpt", ReadLaterSource.MANUAL, now = 1000L)!!
            .copy(excerpt = raw)
        val roundTripped = ReadLaterItem.fromJson(item.id, JSONObject(item.toJson().toString()))!!
        assertEquals(raw, roundTripped.excerpt)
        assertEquals("First line. Second line with extra spacing.", roundTripped.twoLineExcerpt())
        assertEquals("First line.…", roundTripped.twoLineExcerpt(maxChars = 11))

        val legacy = JSONObject("""{"id":"later:old2","url":"https://example.com/old2","title":"Old","source":"manual","createdAt":1,"updatedAt":1}""")
        assertEquals("", ReadLaterItem.fromJson("later:old2", legacy)!!.excerpt)
        assertEquals("A B", ReadLaterRepository.buildExcerpt("  A\n\nB  "))
        assertEquals("A B", ReadLaterRepository.toArticleItem(item.copy(excerpt = "A\nB"), null).summary)
    }

    @Test
    fun softDeleteUndoWindowAndUndoDeleteWork() {
        val item = ReadLaterIdentity.newItem("https://example.com/undo", "Undo", ReadLaterSource.MANUAL, now = 1000L)!!
        val deleted = item.applyDelete(2000L)
        assertTrue(deleted.isWithinUndoWindow(2000L))
        assertTrue(deleted.isWithinUndoWindow(2000L + ReadLaterItem.UNDO_WINDOW_MILLIS))
        assertFalse(deleted.isWithinUndoWindow(2000L + ReadLaterItem.UNDO_WINDOW_MILLIS + 1L))
        assertFalse(deleted.isWithinUndoWindow(1999L))

        val restored = deleted.undoDelete(5000L)
        assertFalse(restored.deleted)
        assertEquals(0L, restored.deletedAt)
        assertEquals(5000L, restored.updatedAt)
        assertEquals(item, item.undoDelete(5000L))
    }
}
