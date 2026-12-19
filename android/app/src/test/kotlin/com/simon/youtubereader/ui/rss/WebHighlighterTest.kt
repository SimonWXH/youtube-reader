package com.simon.youtubereader.ui.rss

import com.simon.youtubereader.data.ReadLaterHighlight
import com.simon.youtubereader.data.ReadLaterHighlightRange
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * The Android highlighter anchors ranges against the same block order Go
 * `core.ParseHTMLBlocks` produces so macOS highlights land on the same sentences.
 */
class WebHighlighterTest {

    @Test
    fun blockIndicesMatchTheMacBlockTraversal() {
        val html = """
            <h2>Heading</h2>
            <p>One <b>bold</b> text</p>
            <p><img src="https://example.com/a.png"></p>
            <p>   </p>
            <div><p>Nested para</p></div>
            <blockquote>Quote</blockquote>
            <ul><li>First</li><li>Second</li></ul>
            <ul><li>   </li></ul>
            <figure><img src="x.jpg"><figcaption>Cap</figcaption></figure>
            <figure>no image</figure>
        """.trimIndent()
        val annotated = WebHighlighter.stampBlockIndices(html)
        assertEquals(7, annotated.blockCount)
        assertEquals(listOf(ArticleHeadingInfo(block = 0, level = 2, title = "Heading")), annotated.headings)

        val indices = Regex("""data-block-index="(\d+)"""").findAll(annotated.html)
            .map { it.groupValues[1].toInt() }
            .toList()
        assertEquals(listOf(0, 1, 2, 3, 4, 5, 6), indices)
        assertTrue(annotated.html.contains("One <b>bold</b> text"))
        assertFalse(annotated.html.contains("""<figure data-block-index="7"""))
    }

    @Test
    fun encodeHighlightsSkipsDeletedAndCarriesNotesForTheWebView() {
        val ranges = listOf(ReadLaterHighlightRange(block = 0, start = 1, end = 4))
        val live = ReadLaterHighlight(
            id = "hl:live",
            itemId = "later:item",
            ranges = ranges,
            quote = "quote",
            color = "blue",
            note = "local note",
            createdAt = 100,
            updatedAt = 100,
        )
        val deleted = live.copy(id = "hl:dead", deleted = true, deletedAt = 200, updatedAt = 200)
        val json = WebHighlighter.encodeHighlightsJson(listOf(live, deleted))
        val arr = org.json.JSONArray(json)
        assertEquals(1, arr.length())
        val obj = arr.getJSONObject(0)
        assertEquals("hl:live", obj.getString("id"))
        assertEquals("blue", obj.getString("color"))
        assertEquals("local note", obj.getString("note"))
        assertEquals(1, obj.getJSONArray("ranges").length())
    }

    @Test
    fun encodedHighlightsNormalizeColoursAndDropInvalidRanges() {
        val valid = ReadLaterHighlight(
            id = "hl:green",
            itemId = "later:item",
            ranges = listOf(ReadLaterHighlightRange(block = 2, start = 1, end = 4)),
            quote = "quote",
            color = " Green ",
            updatedAt = 100,
        )
        val unknownColor = valid.copy(id = "hl:unknown", color = "purple")
        val brokenRanges = valid.copy(
            id = "hl:broken",
            ranges = listOf(
                ReadLaterHighlightRange(block = -1, start = 0, end = 2),
                ReadLaterHighlightRange(block = 2, start = 5, end = 5),
                ReadLaterHighlightRange(block = 2, start = 2, end = 1),
            ),
        )
        val json = WebHighlighter.encodeHighlightsJson(listOf(valid, unknownColor, brokenRanges))
        val arr = org.json.JSONArray(json)
        assertEquals(2, arr.length())
        assertEquals("green", arr.getJSONObject(0).getString("color"))
        assertEquals("yellow", arr.getJSONObject(1).getString("color"))
        assertEquals(1, arr.getJSONObject(0).getJSONArray("ranges").length())
        assertEquals("yellow", WebHighlighter.normalizeHighlightColor(""))
        assertEquals("yellow", WebHighlighter.normalizeHighlightColor(null))
    }

    @Test
    fun scriptGuardsHighlightColourAndRangeBounds() {
        val script = WebHighlighter.script("nonce-1")
        assertTrue(script.contains("if (['yellow', 'blue', 'green', 'pink'].indexOf(colorName) < 0) colorName = 'yellow';"))
        assertTrue(script.contains("if (isNaN(startRune) || isNaN(endRune) || startRune < 0 || endRune <= startRune) continue;"))
        assertTrue(script.contains("startRune = Math.max(0, Math.min(startRune, data.runeLength));"))
        assertTrue(script.contains("endRune = Math.max(0, Math.min(endRune, data.runeLength));"))
    }

    @Test
    fun selectionPayloadParsesRangesAndRejectsIncompleteJson() {
        val payload = WebHighlighter.parseSelectionJson(
            """{"ranges":[{"block":2,"start":5,"end":11},{"block":3,"start":0,"end":4}],"quote":"two paragraphs"}""",
        )
        assertNotNull(payload)
        assertEquals(
            listOf(ReadLaterHighlightRange(2, 5, 11), ReadLaterHighlightRange(3, 0, 4)),
            payload!!.ranges,
        )
        assertEquals("two paragraphs", payload.quote)
        assertNull(WebHighlighter.parseSelectionJson(""))
        assertNull(WebHighlighter.parseSelectionJson("{}"))
        assertNull(WebHighlighter.parseSelectionJson("""{"ranges":[{"block":0,"start":0,"end":2}],"quote":""}"""))
    }

    @Test
    fun layoutMetricsParseBlockTopsAndHeadings() {
        val metrics = WebHighlighter.parseLayoutMetricsJson(
            """{"contentHeight":2400,"blocks":{"0":120,"1":300,"2":900},"headings":[{"block":0,"top":120,"title":"Intro"},{"block":1,"top":300,"title":""}]}""",
        )
        assertNotNull(metrics)
        assertEquals(2400f, metrics!!.contentHeightCss)
        assertEquals(mapOf(0 to 120f, 1 to 300f, 2 to 900f), metrics.blockTopsCss)
        assertEquals(listOf(WebHighlighter.HeadingPosition(block = 0, title = "Intro", topCss = 120f)), metrics.headings)
        assertNull(WebHighlighter.parseLayoutMetricsJson("not json"))
    }

    @Test
    fun templateOnlyInjectsTheNonceProtectedScriptWhenRequested() {
        val html = "<p>Hello paragraph</p><h2>Section</h2>"
        val plain = ArticleTemplate.document(html, "https://example.com/a", 2)
        assertFalse(plain.contains("Content-Security-Policy"))
        assertFalse(plain.contains("window.__folioHighlighter"))
        assertTrue(plain.contains("data-block-index=\"0\""))

        val withScript = ArticleTemplate.document(html, "https://example.com/a", 18, scriptNonce = "nonce-123")
        assertTrue(withScript.contains("script-src 'nonce-nonce-123'"))
        assertTrue(withScript.contains("<script nonce=\"nonce-123\">"))
        assertTrue(withScript.contains("window.__folioHighlighter"))
        assertTrue(withScript.contains("mark.folio-hl"))
    }
}
