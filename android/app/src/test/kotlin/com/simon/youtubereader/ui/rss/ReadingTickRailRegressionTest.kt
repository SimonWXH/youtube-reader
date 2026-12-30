package com.simon.youtubereader.ui.rss

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Regression matrix for the dual tick rails matched to the Android prototype:
 * the left rail is a fixed 9-tick progress scale with saved-highlight marks,
 * and hit-testing maps the inset track to 9 evenly spaced stops.
 */
class ReadingTickRailRegressionTest {
    @Test
    fun defaultLeftRailHasNineEvenlySpacedStops() {
        assertEquals(9, ReadingTickMath.DEFAULT_TICK_COUNT)
        for (i in 0 until ReadingTickMath.DEFAULT_TICK_COUNT) {
            val fraction = i / (ReadingTickMath.DEFAULT_TICK_COUNT - 1).toFloat()
            assertEquals("tick $i maps to itself", i, ReadingTickMath.activeTickIndex(fraction, ReadingTickMath.DEFAULT_TICK_COUNT))
        }
        // Midpoints round to the nearest stop.
        assertEquals(0, ReadingTickMath.activeTickIndex(0.06f, 9))
        assertEquals(1, ReadingTickMath.activeTickIndex(0.0626f, 9))
        assertEquals(4, ReadingTickMath.activeTickIndex(0.5f, 9))
        assertEquals(8, ReadingTickMath.activeTickIndex(0.94f, 9))
    }

    @Test
    fun insetTrackHandlesDegenerateAndBoundaryPositions() {
        assertEquals(0f, ReadingTickMath.fractionForY(50f, 12f, 6f), 0f)
        assertEquals(0f, ReadingTickMath.fractionForY(-10f, 100f, 6f), 0f)
        assertEquals(1f, ReadingTickMath.fractionForY(10_000f, 100f, 6f), 0f)
        assertEquals(0, ReadingTickMath.tickIndexForY(5.9f, 100f, 6f, 9))
        assertEquals(1, ReadingTickMath.tickIndexForY(17.75f, 100f, 6f, 9))
        assertEquals(8, ReadingTickMath.tickIndexForY(94.1f, 100f, 6f, 9))
        assertEquals(0, ReadingTickMath.tickIndexForY(50f, 12f, 6f, 9))
        assertEquals(0, ReadingTickMath.tickIndexForY(50f, 100f, 6f, 1))
        assertEquals(0.5f, ReadingTickMath.fractionForY(50f, 100f, 0f), 0f)
        assertEquals(0.06f, ReadingTickMath.RAIL_TRACK_INSET_FRACTION, 0f)
    }

    @Test
    fun highlightToleranceBoundaryChoosesTicksWithinEightPercent() {
        val highlights = listOf(
            HighlightTick(id = "a", block = 1, fraction = 0.25f, quote = "first"),
            HighlightTick(id = "b", block = 8, fraction = 0.75f, quote = "second"),
        )
        assertEquals("a", ReadingTickMath.nearestHighlight(highlights, 0.32f)?.id)
        assertEquals("a", ReadingTickMath.nearestHighlight(highlights, 0.18f)?.id)
        assertNull("outside 0.08 tolerance must not light a highlight tick", ReadingTickMath.nearestHighlight(highlights, 0.34f))
        assertNull(ReadingTickMath.nearestHighlight(highlights, 0.16f))
        // Nearest of two candidates wins.
        val close = listOf(
            HighlightTick(id = "left", block = 1, fraction = 0.20f, quote = "l"),
            HighlightTick(id = "right", block = 2, fraction = 0.26f, quote = "r"),
        )
        assertEquals("right", ReadingTickMath.nearestHighlight(close, 0.25f)?.id)
        assertEquals("left", ReadingTickMath.nearestHighlight(close, 0.21f)?.id)
    }

    @Test
    fun rightRailTargetFallsBackToPercentageWhenHighlightIsOutOfRange() {
        val highlights = listOf(HighlightTick(id = "hl:9", block = 4, fraction = 0.5f, quote = "   "))
        val near = ReadingTickMath.rightTarget(highlights, 0.5f)
        assertEquals("hl:hl:9", near.key)
        assertNotNull(near.highlight)
        assertEquals("50%", near.label)

        val far = ReadingTickMath.rightTarget(highlights, 0.1f)
        assertEquals("f:10", far.key)
        assertEquals("10%", far.label)
        assertNull(far.highlight)
        assertEquals(1f, ReadingTickMath.rightTarget(highlights, 5f).fraction, 0f)
        assertEquals(0f, ReadingTickMath.rightTarget(highlights, -5f).fraction, 0f)
    }

    @Test
    fun tickRailVisibilityLifecycle() {
        val visibility = TickRailVisibility()
        assertFalse(visibility.visible)
        visibility.onScrollStarted()
        assertTrue(visibility.visible)
        visibility.onIdle()
        assertFalse(visibility.visible)
        visibility.onInteraction()
        assertTrue(visibility.visible)
        visibility.onScrollStarted()
        visibility.onIdle()
        assertFalse("idle hides after scroll and interaction", visibility.visible)
    }
}
