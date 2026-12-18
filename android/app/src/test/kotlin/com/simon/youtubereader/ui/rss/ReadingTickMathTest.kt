package com.simon.youtubereader.ui.rss

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** Tick rail hit-testing maps touch positions to outline entries, percentages and highlights. */
class ReadingTickMathTest {

    @Test
    fun tickIndexFollowsScrollFraction() {
        assertEquals(0, ReadingTickMath.activeTickIndex(0f, 9))
        assertEquals(4, ReadingTickMath.activeTickIndex(0.5f, 9))
        assertEquals(8, ReadingTickMath.activeTickIndex(1f, 9))
        assertEquals(8, ReadingTickMath.activeTickIndex(2f, 9))
        assertEquals(0, ReadingTickMath.activeTickIndex(-1f, 9))
        assertEquals(0, ReadingTickMath.activeTickIndex(0.5f, 1))
    }

    @Test
    fun yPositionMapsInsideTheInsetTrack() {
        assertEquals(0f, ReadingTickMath.fractionForY(0f, 100f, 6f))
        assertEquals(0f, ReadingTickMath.fractionForY(6f, 100f, 6f))
        assertEquals(0.5f, ReadingTickMath.fractionForY(50f, 100f, 6f))
        assertEquals(1f, ReadingTickMath.fractionForY(94f, 100f, 6f))
        assertEquals(1f, ReadingTickMath.fractionForY(200f, 100f, 6f))
        assertEquals(0, ReadingTickMath.tickIndexForY(0f, 100f, 6f, 9))
        assertEquals(4, ReadingTickMath.tickIndexForY(50f, 100f, 6f, 9))
        assertEquals(8, ReadingTickMath.tickIndexForY(100f, 100f, 6f, 9))
    }

    @Test
    fun nearestHighlightRespectsTolerance() {
        val ticks = listOf(
            HighlightTick(id = "a", block = 1, fraction = 0.2f, quote = "first"),
            HighlightTick(id = "b", block = 5, fraction = 0.8f, quote = "second"),
        )
        assertEquals("a", ReadingTickMath.nearestHighlight(ticks, 0.23f)?.id)
        assertEquals("b", ReadingTickMath.nearestHighlight(ticks, 0.74f)?.id)
        assertNull(ReadingTickMath.nearestHighlight(ticks, 0.5f))
        assertNull(ReadingTickMath.nearestHighlight(emptyList(), 0.2f))
    }
}
