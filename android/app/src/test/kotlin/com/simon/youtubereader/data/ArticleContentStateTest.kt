package com.simon.youtubereader.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class ArticleContentStateTest {
    @Test
    fun wireValues() {
        assertEquals("feedContent", ArticleContentState.FEED_CONTENT.wireValue)
        assertEquals("extracted", ArticleContentState.EXTRACTED.wireValue)
        assertEquals("error", ArticleContentState.ERROR.wireValue)
    }

    @Test
    fun fromWire() {
        assertEquals(ArticleContentState.FEED_CONTENT, ArticleContentState.fromWire("feedContent"))
        assertEquals(ArticleContentState.EXTRACTED, ArticleContentState.fromWire("extracted"))
        assertEquals(ArticleContentState.ERROR, ArticleContentState.fromWire("error"))
        assertEquals(ArticleContentState.FEED_CONTENT, ArticleContentState.fromWire(null))
    }

    @Test
    fun extractedHoleThrows() {
        var thrown = false
        try {
            ArticleExtraction.fill("<p>x</p>", "https://example.com")
        } catch (e: UnsupportedOperationException) {
            thrown = true
        }
        assertTrue(thrown)
    }
}
