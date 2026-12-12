package com.simon.youtubereader.data

import com.simon.youtubereader.ui.rss.ArticleTemplate
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class ArticleTemplateTest {
    @Test
    fun textSizes() {
        assertEquals(5, ArticleTemplate.TEXT_SIZES_SP.size)
        assertEquals(18, ArticleTemplate.TEXT_SIZES_SP[2])
    }

    @Test
    fun documentContainsKeyNumbers() {
        val doc = ArticleTemplate.document("<p>hi</p>", "https://example.com/a", 2)
        assertTrue(doc.contains("max-width: 36em"))
        assertTrue(doc.contains("line-height: 1.6"))
        assertTrue(doc.contains("padding-inline-start: 15px"))
        assertTrue(doc.contains("border-inline-start: 3px"))
        assertTrue(doc.contains("font-size: 0.9375em"))
        assertTrue(doc.contains("padding: 8px 11px"))
        assertTrue(doc.contains("prefers-color-scheme: dark"))
    }

    @Test
    fun imageCssCapsHeightWithoutDistorting() {
        val doc = ArticleTemplate.document("<p>hi</p>", "https://example.com/a", 2)
        assertTrue(doc.contains("max-width: 100%"))
        assertTrue(doc.contains("height: auto"))
        assertTrue(doc.contains("max-height: 192px"))
        assertTrue(doc.contains("object-fit: contain"))
    }
}
