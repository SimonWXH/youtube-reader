package com.simon.youtubereader.data

import com.simon.youtubereader.ui.rss.ArticleFont
import com.simon.youtubereader.ui.rss.ArticleTemplate
import com.simon.youtubereader.ui.rss.ReadingWidth
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

class ArticleTemplateTest {
    @Test
    fun textSizes() {
        assertEquals(5, ArticleTemplate.TEXT_SIZES_SP.size)
        assertEquals(18, ArticleTemplate.TEXT_SIZES_SP[2])
    }

    @Test
    fun documentKeepsArticleBaseUrl() {
        val doc = ArticleTemplate.document("<p>hi</p>", "https://example.com/a", 2)
        assertTrue(doc.contains("<base href=\"https://example.com/a\">"))
    }

    @Test
    fun youtubeLinksBecomePrivacyEnhancedEmbeds() {
        val forms = listOf(
            "https://www.youtube.com/watch?v=abcdefghijk&t=42s",
            "https://youtu.be/abcdefghijk?si=abc",
            "https://m.youtube.com/watch?v=abcdefghijk",
        )
        for (url in forms) {
            val body = "<a href=\"$url\">Watch</a>"
            val doc = ArticleTemplate.document(body, "https://example.com/a", 2)
            assertTrue(doc.contains("<iframe src=\"https://www.youtube-nocookie.com/embed/abcdefghijk\""))
            assertTrue(doc.contains("<base href=\"https://example.com/a\">"))
        }
    }

    @Test
    fun documentContainsKeyNumbers() {
        val doc = ArticleTemplate.document("<p>hi</p>", "https://example.com/a", 2)
        assertTrue(doc.contains("max-width: 36em"))
        assertTrue(doc.contains("line-height: 1.68"))
        assertTrue(doc.contains("padding-inline-start: 15px"))
        assertTrue(doc.contains("border-inline-start: 3px solid var(--accent)"))
        assertTrue(doc.contains("font-size: 0.9375em"))
        assertTrue(doc.contains("padding: 8px 11px"))
        assertTrue(doc.contains("pre code { font-size: 0.9375em"))
        assertFalse(doc.contains("prefers-color-scheme"))
    }

    @Test
    fun headingScaleMatchesTheSharedArticleRatios() {
        val doc = ArticleTemplate.document("<p>hi</p>", "https://example.com/a", 2)
        assertTrue(doc.contains("h1 { font-size: 2em; line-height: 1.15"))
        assertTrue(doc.contains("h2 { font-size: 1.1em; line-height: 1.35; font-weight: 600"))
        assertTrue(doc.contains("h3 { font-size: 1.17em; line-height: 1.25"))
        assertTrue(doc.contains("h4 { font-size: 1em; line-height: 1.3"))
        assertTrue(doc.contains("h5 { font-size: max(0.83em, 11px)"))
        assertTrue(doc.contains("h6 { font-size: max(0.67em, 11px)"))
    }

    @Test
    fun bothColourSchemesCarryTheProjectTokens() {
        val doc = ArticleTemplate.document("<p>hi</p>", "https://example.com/a", 2)
        assertTrue(doc.contains("--bg: #f7f7f5"))
        assertTrue(doc.contains("--text: #1f2023"))
        assertTrue(doc.contains("--accent: #2f6699"))
        assertTrue(doc.contains("--bg: #191a1c"))
        assertTrue(doc.contains("--text: #f2f2f3"))
        assertTrue(doc.contains("--accent: #7fb1e8"))
        assertTrue(doc.contains("--accent-soft: #26384c"))
        assertTrue(doc.contains("--surface-alt: #2c2e33"))
        assertTrue(doc.contains("--border: #3a3d43"))
        // No scheme-specific colour may bypass the token layer.
        for (literal in listOf("#eee", "#333", "lightgray", "dimgray", "#dcdcdc", "#1c1c1e")) {
            assertTrue("$literal must not bypass the tokens", !doc.contains(literal))
        }
    }

    @Test
    fun appAppearanceSelectsTokensInsteadOfTheSystemScheme() {
        val light = ArticleTemplate.document("<p>hi</p>", "https://example.com/a", 2)
        val dark = ArticleTemplate.document("<p>hi</p>", "https://example.com/a", fontSizeSp = 18, dark = true)
        assertTrue(light.contains("<html dir=\"auto\" lang=\"en\" class=\"theme-light\">"))
        assertTrue(dark.contains("<html dir=\"auto\" lang=\"en\" class=\"theme-dark\">"))
        assertFalse(light.contains("prefers-color-scheme"))
        assertFalse(dark.contains("prefers-color-scheme"))
        assertTrue(light.contains(":root {"))
        assertTrue(light.contains("color-scheme: light;"))
        assertTrue(dark.contains("html.theme-dark {"))
        assertTrue(dark.contains("color-scheme: dark;"))
        assertEquals(0xFFF7F7F5.toInt(), ArticleTemplate.backgroundColorArgb(false))
        assertEquals(0xFF191A1C.toInt(), ArticleTemplate.backgroundColorArgb(true))
    }

    @Test
    fun highlightColoursOnlyTargetArticleMarksWithAnExplicitColour() {
        val doc = ArticleTemplate.document("<p>hi</p>", "https://example.com/a", 2)
        assertTrue(doc.contains("article mark.folio-hl {"))
        assertTrue(doc.contains("article mark.folio-hl[data-hl-color=\"green\"] { background: var(--hl-green); }"))
        assertFalse(Regex("""(?m)^\s*mark\.folio-hl""").containsMatchIn(doc))
    }

    @Test
    fun structuredElementsUseTheTokens() {
        val doc = ArticleTemplate.document("<p>hi</p>", "https://example.com/a", 2)
        assertTrue(doc.contains("a { color: var(--accent)"))
        assertTrue(doc.contains("th { background: var(--surface-alt)"))
        assertTrue(doc.contains("figcaption {"))
        assertTrue(doc.contains("color: var(--muted); text-align: center"))
        assertTrue(doc.contains(".footnote { background: var(--accent-soft)"))
        assertTrue(doc.contains("border-top: 1px solid var(--border)"))
    }

    @Test
    fun imageCssCapsHeightWithoutDistorting() {
        val doc = ArticleTemplate.document("<p>hi</p>", "https://example.com/a", 2)
        assertTrue(doc.contains("max-width: 100%"))
        assertTrue(doc.contains("height: auto"))
        assertTrue(doc.contains("max-height: 560px"))
        assertTrue(doc.contains("object-fit: contain"))
        assertTrue(doc.contains("display: block"))
    }

    @Test
    fun imagesWithoutDeclaredDimensionsReserveAPlaceholderBox() {
        val doc = ArticleTemplate.document("<p>hi</p>", "https://example.com/a", 2)
        assertTrue(doc.contains("img:not([width]):not([height]) { aspect-ratio: auto 16 / 9; }"))
        assertTrue(doc.contains("background: var(--surface-alt)"))
    }

    @Test
    fun readingTextUsesBundledGeistWithChineseFallbacks() {
        val doc = ArticleTemplate.document("<p>hi</p>", "https://example.com/a", 2)
        assertTrue(doc.contains("font-family: 'Geist'; src: url('https://appassets.androidplatform.net/reading-fonts/geist-regular.woff2') format('woff2')"))
        assertTrue(doc.contains("font-family: 'Geist'; src: url('https://appassets.androidplatform.net/reading-fonts/geist-medium.woff2') format('woff2')"))
        assertTrue(doc.contains("font-family: 'Geist'; src: url('https://appassets.androidplatform.net/reading-fonts/geist-semibold.woff2') format('woff2')"))
        assertTrue(doc.contains("font-family: var(--reading-font);"))
        assertTrue(doc.contains("--reading-font: 'Geist', 'LXGW WenKai', 'Sarasa UI SC'"))
    }

    @Test
    fun importedReadingFontLeadsTheStack() {
        val chosen = ImportedFont(
            id = "LXGWWenKai-Regular.ttf",
            name = "LXGW WenKai",
            file = File("src/main/res/font/geist_regular.ttf"),
        )
        val doc = ArticleTemplate.document(
            "<p>hi</p>",
            "https://example.com/a",
            2,
            ArticleFont.css(chosen),
        )
        assertTrue(doc.contains("font-family: 'Reading Font'; src: url('https://appassets.androidplatform.net/reading-fonts/imported/LXGWWenKai-Regular.ttf') format('truetype')"))
        assertTrue(doc.contains("--reading-font: 'Reading Font', 'Geist', 'LXGW WenKai', 'Sarasa UI SC'"))
    }

    @Test
    fun embedsKeepTheSixteenByNineWrapper() {
        val doc = ArticleTemplate.document("<p>hi</p>", "https://example.com/a", 2)
        assertTrue(doc.contains(".embed-wrap {"))
        assertTrue(doc.contains("aspect-ratio: 16 / 9 !important"))
    }

    @Test
    fun supportsCustomFontSizeReadingWidthsAndCssJustification() {
        val narrow = ArticleTemplate.document(
            htmlBody = "<p>Hello world</p>",
            baseUrl = "https://example.com/a",
            fontSizeSp = 24,
            readingWidth = ReadingWidth.NARROW,
            translationMode = TranslationDisplayMode.BILINGUAL,
            translations = mapOf("Hello world" to "你好世界"),
        )
        assertTrue(narrow.contains("font-size: 24px"))
        assertTrue(narrow.contains("max-width: 28em"))
        assertTrue(narrow.contains("text-align: justify"))
        assertTrue(narrow.contains("text-justify: auto"))
        assertTrue(narrow.contains("-webkit-hyphens: auto"))
        assertTrue(narrow.contains("line-break: strict"))
        assertTrue(narrow.contains("text-align-last: left"))
        assertTrue(narrow.contains("""<div class="ai-translation" lang="zh-CN"><p>你好世界</p></div>"""))

        val wide = ArticleTemplate.document(
            htmlBody = "<p>Hello world</p>",
            baseUrl = "https://example.com/a",
            fontSizeSp = 15,
            readingWidth = ReadingWidth.WIDE,
        )
        assertTrue(wide.contains("font-size: 15px"))
        assertTrue(wide.contains("max-width: 48em"))
        assertTrue(wide.contains("padding: 0 4px"))
        assertTrue(narrow.contains("padding: 0 20px"))
    }
}
