package com.simon.youtubereader.data

import com.simon.youtubereader.ui.rss.geometricMarkForSeed
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ArticleBlocksTest {

    @Test
    fun extractsProseBlocksAndSkipsCodeImagesAndTables() {
        val html = """
            <h2>Section Heading</h2>
            <p>First <strong>paragraph</strong> text.</p>
            <blockquote>A quoted insight.</blockquote>
            <ul><li>First item</li><li>Second item</li></ul>
            <pre><code>val code = 1</code></pre>
            <img src="https://example.com/a.jpg" alt="pic">
            <div class="table-scroll"><table><tr><th>Col</th></tr></table></div>
        """.trimIndent()

        val texts = ArticleBlocks.extractTranslatableTexts(html)
        assertEquals(
            listOf(
                "Section Heading",
                "First paragraph text.",
                "A quoted insight.",
                "First item",
                "Second item",
            ),
            texts,
        )
        assertFalse(texts.any { it.contains("val code") || it.contains("Col") })
    }

    @Test
    fun rendersBilingualAndTranslatedOnlyModesCleanly() {
        val html = """<h2>Title</h2><p>Original body.</p><pre><code>keepCode()</code></pre>"""
        val translations = mapOf(
            "Title" to "标题",
            "Original body." to "译文正文。",
        )

        val original = ArticleBlocks.render(html, TranslationDisplayMode.ORIGINAL, translations)
        assertEquals(html, original)

        val bilingual = ArticleBlocks.render(html, TranslationDisplayMode.BILINGUAL, translations)
        assertTrue(bilingual.contains("<h2>Title</h2><div class=\"ai-translation\" lang=\"zh-CN\"><p>标题</p></div>"))
        assertTrue(bilingual.contains("<p>Original body.</p><div class=\"ai-translation\" lang=\"zh-CN\"><p>译文正文。</p></div>"))
        assertTrue(bilingual.contains("<pre><code>keepCode()</code></pre>"))

        val translatedOnly = ArticleBlocks.render(html, TranslationDisplayMode.TRANSLATED_ONLY, translations)
        assertTrue(translatedOnly.contains("<h2 class=\"ai-translation-only\" lang=\"zh-CN\">标题</h2>"))
        assertTrue(translatedOnly.contains("<p class=\"ai-translation-only\" lang=\"zh-CN\">译文正文。</p>"))
        assertFalse(translatedOnly.contains("Original body."))
        assertTrue(translatedOnly.contains("<pre><code>keepCode()</code></pre>"))
    }

    @Test
    fun geometricFallbackIsDeterministicPerSeed() {
        val a1 = geometricMarkForSeed("feed:colossal")
        val a2 = geometricMarkForSeed("feed:colossal")
        assertEquals(a1, a2)
        val distinctColors = (1..20).map { geometricMarkForSeed("feed:$it").color }.toSet()
        assertTrue("distinct feeds should spread across palette", distinctColors.size >= 4)
    }
}
