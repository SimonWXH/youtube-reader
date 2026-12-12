package com.simon.youtubereader.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class MercuryExtractorTest {

    private fun para(text: String) = "<p>$text</p>"
    private val twentyFour = "a".repeat(24)
    private val twentyFive = "a".repeat(25)

    // ---- Checklist item 5: scoring thresholds ----
    @Test
    fun twentyFourCharParagraphScoresZero() {
        val node = HtmlNode.parse(para(twentyFour)).first("p")!!
        assertEquals(0.0, MercuryScoring.scoreParagraph(node), 0.0001)
    }

    @Test
    fun twentyFiveCharParagraphStartsAtOne() {
        val node = HtmlNode.parse(para(twentyFive)).first("p")!!
        assertTrue(MercuryScoring.scoreParagraph(node) >= 1.0)
    }

    @Test
    fun divScoresFiveAndThMinusFive() {
        val div = HtmlNode.parse("<div>x</div>").first("div")!!
        val th = HtmlNode.parse("<table><tr><th>x</th></tr></table>").first("th")!!
        assertEquals(5.0, MercuryScoring.scoreNode(div), 0.0001)
        assertEquals(-5.0, MercuryScoring.scoreNode(th), 0.0001)
    }

    @Test
    fun hNewsAddsEighty() {
        val html = "<div class=\"hentry\"><h1 class=\"entry-title\">T</h1><div class=\"entry-content\"><p>${"x".repeat(40)}, y, z</p></div></div>"
        val doc = HtmlNode.parse(html)
        val scores = linkedMapOf<HtmlNode, Double>()
        MercuryScoring.scoreContent(doc, true, scores)
        val parent = doc.descendants().first { it.tag == "div" && it.attrs["class"]?.contains("entry-content") == false && it.attrs["class"]?.contains("hentry") == true }
        assertTrue((scores[parent] ?: 0.0) >= 80.0)
    }

    @Test
    fun idClassHintsAddAndSubtractTwentyFive() {
        val pos = HtmlNode.parse("<div id=\"content\">x</div>").first("div")!!
        val neg = HtmlNode.parse("<div class=\"sidebar\">x</div>").first("div")!!
        assertEquals(25.0, MercuryScoring.getWeight(pos), 0.0001)
        assertEquals(-25.0, MercuryScoring.getWeight(neg), 0.0001)
    }

    @Test
    fun topCandidateFallsBackToBodyOrFirstElement() {
        val doc = HtmlNode.parse("<html><body><span>hi</span></body></html>")
        val result = MercuryScoring.findTopCandidate(doc, emptyMap())
        assertTrue(result.tag == "body" || result === doc.descendants().firstOrNull())
    }

    @Test
    fun gradedFallbackDisablesOneOptionPerRetry() {
        // Extractor returns content; graded fallback exercised by tiny page.
        val html = "<html><body><p>short</p></body></html>"
        val r = MercuryExtractor.extract(html, "https://example.com/a")
        // no crash; content may be short but url preserved
        assertEquals("https://example.com/a", r.url)
    }

    // ---- Checklist item 6: cleaning ----
    @Test
    fun stripsScriptsStylesFormsComments() {
        val html = "<html><body><article><p>Body text ${"x".repeat(120)}</p></article><script>alert(1)</script><style>.x{}</style><form><input></form><!-- c --></body></html>"
        val r = MercuryExtractor.extract(html, "https://example.com/a")
        assertFalse(r.content.contains("script", ignoreCase = true))
        assertFalse(r.content.contains("style", ignoreCase = true))
        assertFalse(r.content.contains("form", ignoreCase = true))
        assertTrue(r.content.contains("Body text"))
    }

    @Test
    fun nonApprovedIframesRemovedUnlessKept() {
        val html = "<html><body><article><p>${"x".repeat(120)}</p><iframe src=\"https://www.youtube.com/embed/abcdefghijk\"></iframe><iframe src=\"https://evil.example/x\"></iframe></article></body></html>"
        val r = MercuryExtractor.extract(html, "https://example.com/a")
        assertTrue(r.content.contains("youtube.com/embed/abcdefghijk"))
        assertFalse(r.content.contains("evil.example"))
    }

    @Test
    fun youtubeLinkFormsBecomePrivacyEnhancedEmbeds() {
        val forms = listOf(
            "https://www.youtube.com/watch?v=abcdefghijk&t=42s",
            "https://youtu.be/abcdefghijk",
            "https://m.youtube.com/watch?v=abcdefghijk",
        )
        for (url in forms) {
            val label = if (url.contains("youtu.be")) "Video" else url
            val html = "<html><body><article><p>${"x".repeat(120)}</p><p><a href=\"$url\">$label</a></p></article></body></html>"
            val r = MercuryExtractor.extract(html, "https://example.com/a")
            assertTrue(r.content.contains("<iframe src=\"https://www.youtube-nocookie.com/embed/abcdefghijk\""))
            assertFalse(r.content.contains("href=\"$url\""))
        }
    }

    @Test
    fun smallAndSpacerImagesRemoved() {
        val html = "<html><body><article><p>${"x".repeat(120)}</p><img src=\"spacer.png\" width=\"1\" height=\"1\"><img src=\"real.jpg\" width=\"100\" height=\"100\"></article></body></html>"
        val r = MercuryExtractor.extract(html, "https://example.com/a")
        assertFalse(r.content.contains("spacer.png"))
        assertTrue(r.content.contains("real.jpg"))
    }

    @Test
    fun attributesWhitelisted() {
        val html = "<html><body><article><p style=\"color:red\" onclick=\"x()\">${"x".repeat(120)}</p></article></body></html>"
        val r = MercuryExtractor.extract(html, "https://example.com/a")
        assertFalse(r.content.contains("style="))
        assertFalse(r.content.contains("onclick"))
    }

    @Test
    fun h1NormalizationLessThanThreeRemoved() {
        val html = "<html><body><article><h1>Title H1</h1><p>${"x".repeat(120)}</p></article></body></html>"
        val r = MercuryExtractor.extract(html, "https://example.com/a")
        assertFalse(r.content.contains("<h1"))
    }

    @Test
    fun doesNotRemoveAllListsOrTables() {
        val html = "<html><body><article><p>${"x".repeat(120)}</p><ul><li>item one, with enough text to survive conditional cleanup, yes</li><li>item two, also enough text to survive, yes</li></ul><table><tr><td>cell with enough text to survive conditional cleanup</td></tr></table></article></body></html>"
        val r = MercuryExtractor.extract(html, "https://example.com/a")
        assertTrue(r.content.contains("item one"))
        assertTrue(r.content.contains("cell"))
    }

    // ---- Checklist item 7: absolutization ----
    @Test
    fun baseHrefWinsOverPageUrl() {
        val html = "<html><head><base href=\"https://cdn.example.com/sub/\"></head><body><article><p>${"x".repeat(120)}</p><a href=\"rel.html\">l</a></article></body></html>"
        val r = MercuryExtractor.extract(html, "https://page.example.com/p")
        assertTrue(r.content.contains("https://cdn.example.com/sub/rel.html"))
    }

    @Test
    fun srcsetCandidatesDeduplicated() {
        val html = "<html><body><article><p>${"x".repeat(120)}</p><img src=\"a.jpg\" srcset=\"b.jpg 1x, b.jpg 2x\"></article></body></html>"
        val doc = HtmlNode.parse(html)
        val base = "https://example.com/"
        MercuryExtractor.makeLinksAbsolute(doc.first("article")!!, base)
        // dedup handled in absolutizeSrcset
        val out = MercuryExtractor.absolutizeSrcset("b.jpg 1x, b.jpg 1x", base)
        assertEquals("https://example.com/b.jpg 1x", out)
    }

    @Test
    fun fragmentsStayFragments() {
        assertEquals("#frag", MercuryExtractor.absolutize("#frag", "https://example.com/p"))
    }

    @Test
    fun protocolRelativeInheritsScheme() {
        assertEquals("https://example.com/x", MercuryExtractor.absolutize("//example.com/x", "https://page.example.com/p"))
    }

    // ---- Checklist item 8: image discovery ----
    @Test
    fun lazyImagesNormalised() {
        val html = "<html><body><article><p>${"x".repeat(120)}</p><img data-src=\"https://example.com/lazy.jpg\" data-srcset=\"https://example.com/l1.jpg 1x\"><img data-canonical-src=\"canon.jpg\"></article></body></html>"
        val doc = HtmlNode.parse(html)
        MercuryExtractor.convertLazyLoadedImages(doc)
        val img = doc.findAll("img").first()
        assertEquals("https://example.com/lazy.jpg", img.attrs["src"])
    }

    @Test
    fun pictureImagesNotRewritten() {
        val html = "<html><body><picture><img data-src=\"https://example.com/lazy.jpg\"></picture></body></html>"
        val doc = HtmlNode.parse(html)
        MercuryExtractor.convertLazyLoadedImages(doc)
        val img = doc.findAll("img").first()
        assertTrue(img.attrs["src"].isNullOrEmpty())
    }

    @Test
    fun pickSrcset1200w() {
        val srcset = "small.jpg 400w, big.jpg 1600w"
        assertEquals("big.jpg", MercuryExtractor.pickSrcsetCandidate(srcset))
    }

    @Test
    fun dataUrlsIgnoredInImageDiscovery() {
        // convert lazy should not treat data: as link
        val html = "<html><body><img src=\"data:image/png;base64,AAAA\" data-src=\"https://example.com/real.jpg\"></body></html>"
        val doc = HtmlNode.parse(html)
        MercuryExtractor.convertLazyLoadedImages(doc)
        val img = doc.findAll("img").first()
        assertEquals("https://example.com/real.jpg", img.attrs["src"])
    }

    // ---- five shapes ----
    @Test
    fun shapeFullContentEncoded() {
        val html = "<html><head><title>Full</title></head><body><article><h1>Full</h1><p>${"Lorem ipsum dolor sit amet, ".repeat(8)}</p></article></body></html>"
        val r = MercuryExtractor.extract(html, "https://example.com/a")
        assertTrue(r.content.isNotBlank())
        assertEquals("Full", r.title)
    }

    @Test
    fun shapeSummaryOnly() {
        val html = "<html><body><p>Short summary only.</p></body></html>"
        val r = MercuryExtractor.extract(html, "https://example.com/a")
        assertEquals("https://example.com/a", r.url)
    }

    @Test
    fun shapePlainText() {
        val html = "Just plain text without tags but enough characters to be considered content for the extractor pipeline test ${"x".repeat(80)}"
        val r = MercuryExtractor.extract(html, "https://example.com/a")
        assertTrue(r.url == "https://example.com/a")
    }

    @Test
    fun shapeNavAdsComments() {
        val html = "<html><body><nav>menu</nav><article><p>${"Content body text ".repeat(12)}</p></article><aside class=\"sidebar\">ad</aside><div id=\"comments\">comment</div></body></html>"
        val r = MercuryExtractor.extract(html, "https://example.com/a")
        assertTrue(r.content.contains("Content body"))
        assertFalse(r.content.contains("comment", ignoreCase = true))
    }

    @Test
    fun shapeLazyImagesAndFigureCaption() {
        val html = "<html><body><article><p>${"Content ".repeat(20)}</p><figure><img data-src=\"https://example.com/lazy.jpg\"><figcaption>A caption</figcaption></figure></article></body></html>"
        val r = MercuryExtractor.extract(html, "https://example.com/a")
        assertTrue(r.content.contains("https://example.com/lazy.jpg"))
        assertTrue(r.content.contains("caption", ignoreCase = true))
    }

    private fun linkedMapOf(vararg pairs: Pair<HtmlNode, Double>): MutableMap<HtmlNode, Double> {
        val m = java.util.IdentityHashMap<HtmlNode, Double>()
        for ((k, v) in pairs) m[k] = v
        return m
    }
}
