package com.simon.youtubereader.ui.rss

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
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

    @Test
    fun outlineRailFollowsHeadingsAndPreviewsNearestSection() {
        val outline = listOf(
            OutlineTick(label = "Intro", fraction = 0f, block = 0),
            OutlineTick(label = "Middle", fraction = 0.55f, block = 4),
            OutlineTick(label = "End", fraction = 0.95f, block = 9),
        )
        assertEquals(0, ReadingTickMath.activeOutlineIndex(outline, 0f))
        assertEquals(1, ReadingTickMath.activeOutlineIndex(outline, 0.6f))
        assertEquals(2, ReadingTickMath.activeOutlineIndex(outline, 1f))
        assertEquals(1, ReadingTickMath.nearestOutlineIndex(outline, 0.5f))
        assertEquals(2, ReadingTickMath.nearestOutlineIndex(outline, 0.9f))
        assertEquals(-1, ReadingTickMath.nearestOutlineIndex(emptyList(), 0.5f))
    }

    @Test
    fun rightRailTargetPrefersNearbyHighlightThenFraction() {
        val highlights = listOf(HighlightTick(id = "hl:1", block = 3, fraction = 0.4f, quote = "  a long marked sentence  "))
        val hl = ReadingTickMath.rightTarget(highlights, 0.42f)
        assertEquals("hl:hl:1", hl.key)
        assertEquals(3, hl.highlight?.block)
        assertTrue(hl.label.contains("a long marked") && hl.label.endsWith("40%"))
        val frac = ReadingTickMath.rightTarget(highlights, 0.75f)
        assertEquals("f:75", frac.key)
        assertNull(frac.highlight)
        assertEquals("75%", frac.label)
    }

    @Test
    fun tickRailsStartHiddenShowOnScrollAndHideAfterIdle() {
        val visibility = TickRailVisibility()
        assertFalse("rails must stay hidden before any scroll", visibility.visible)
        visibility.onScrollStarted()
        assertTrue(visibility.visible)
        visibility.onIdle()
        assertFalse(visibility.visible)
        visibility.onInteraction()
        assertTrue(visibility.visible)
    }
}
