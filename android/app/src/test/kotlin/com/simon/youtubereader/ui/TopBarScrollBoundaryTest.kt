package com.simon.youtubereader.ui

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.input.nestedscroll.NestedScrollSource
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Boundary matrix for the scroll-to-hide top chrome thresholds mirroring
 * `handleFeedScroll` / `setTopbarHidden` / `resetTopbarScroll` in
 * folio-android-clean.html: hide only past 18dp accumulated down AND past 28dp
 * total offset, show past 14dp accumulated up, and reset at <= 8dp.
 */
class TopBarScrollBoundaryTest {
    private fun newState() = FolioTopBarScrollState(
        hideThresholdPx = 18f,
        showThresholdPx = 14f,
        minScrollToHidePx = 28f,
        topResetPx = 8f,
    )

    @Test
    fun exactHideThresholdAndMinimumOffsetDoNotHide() {
        // Reach the 18px accum threshold while still under the 28px offset floor.
        val state = newState()
        state.onScrollDelta(18f)
        assertFalse("accum == 18 must not hide", state.hidden)
        state.onScrollDelta(10f) // offset 28 exactly, accum grows but offset is not > 28
        assertFalse("offset == 28 must not hide", state.hidden)
        state.onScrollDelta(1f) // offset 29, accum 29 > 18
        assertTrue("offset 29 with accum > 18 hides", state.hidden)
    }

    @Test
    fun scrollAccumulatorResetsOnDirectionReversal() {
        val state = newState()
        state.onScrollDelta(15f)
        assertFalse(state.hidden)
        state.onScrollDelta(-10f) // reversal: accum becomes -10, below show threshold
        assertFalse(state.hidden)
        state.onScrollDelta(12f) // reversal again: accum becomes +12, not 15-10+12
        assertFalse("accumulated down scroll must reset when direction flips", state.hidden)
        state.onScrollDelta(7f) // +19 > 18, offset 24 <= 28 still floor-blocked
        assertFalse(state.hidden)
        state.onScrollDelta(10f) // offset 34 > 28 and accum > 18
        assertTrue(state.hidden)
    }

    @Test
    fun exactShowThresholdAndSmallUpwardJitterKeepHeaderHidden() {
        val state = newState()
        state.onScrollDelta(50f)
        assertTrue(state.hidden)
        state.onScrollDelta(-14f) // accum == -14, not < -14
        assertTrue("accum == -14 must keep header hidden", state.hidden)
        state.onScrollDelta(-0.5f) // ignored (< 1px)
        assertTrue(state.hidden)
        state.onScrollDelta(-1f) // total upward 15 > 14
        assertFalse("accum past 14 upward shows header", state.hidden)
    }

    @Test
    fun nearTopResetsToVisibleRegardlessOfDirection() {
        val state = newState()
        state.onScrollDelta(60f)
        assertTrue(state.hidden)
        state.onScrollDelta(-30f) // offset 30, upward > 14 shows
        assertFalse(state.hidden)
        state.onScrollDelta(20f) // offset 50, downward > 18 hides again
        assertTrue(state.hidden)
        state.onScrollDelta(-42f) // offset 8 <= topReset
        assertFalse(state.hidden)
        assertFalse("offset 8 stays visible even with more down jitter pending", state.hidden)
        state.onScrollDelta(0.5f) // ignored micro delta
        assertFalse(state.hidden)
    }

    @Test
    fun searchExpandedAlwaysShowsAndResetsAccumulator() {
        val state = newState()
        state.onScrollDelta(50f)
        assertTrue(state.hidden)
        state.searchExpanded = true
        state.onScrollDelta(100f)
        assertFalse("expanding search must show and keep top chrome visible", state.hidden)
        state.searchExpanded = false
        state.onScrollDelta(10f) // fresh accumulator after search collapse
        assertFalse("stale down scroll must not hide immediately after search closes", state.hidden)
    }

    @Test
    fun nestedScrollConnectionMatchesDirectStateUpdates() {
        val state = newState()
        val connection = state.nestedScrollConnection
        // Content moves up => negative available.y => positive downward delta.
        assertEquals(Offset.Zero, connection.onPreScroll(Offset(0f, -15f), NestedScrollSource.UserInput))
        assertFalse(state.hidden)
        assertEquals(Offset.Zero, connection.onPreScroll(Offset(0f, -20f), NestedScrollSource.UserInput))
        assertTrue("15 + 20 down with offset 35 hides via nested scroll", state.hidden)
        connection.onPreScroll(Offset(0f, 10f), NestedScrollSource.UserInput)
        assertTrue("10 up is under the 14 threshold", state.hidden)
        connection.onPreScroll(Offset(0f, 5f), NestedScrollSource.UserInput)
        assertFalse("15 up crosses the 14 threshold", state.hidden)
        // Tiny deltas are ignored and do not change offset.
        val before = state.scrollOffsetPx
        connection.onPreScroll(Offset(0f, -0.5f), NestedScrollSource.UserInput)
        assertEquals(before, state.scrollOffsetPx, 0f)
    }

    @Test
    fun showAndResetHelpersRestoreVisibility() {
        val state = newState()
        state.onScrollDelta(80f)
        assertTrue(state.hidden)
        state.show()
        assertFalse(state.hidden)
        state.onScrollDelta(80f)
        assertTrue(state.hidden)
        val offset = state.scrollOffsetPx
        state.reset()
        assertFalse(state.hidden)
        assertEquals("reset() keeps the scroll offset", offset, state.scrollOffsetPx, 0f)
        state.onScrollDelta(80f)
        assertTrue(state.hidden)
        state.reset(resetOffset = true)
        assertFalse(state.hidden)
        assertEquals(0f, state.scrollOffsetPx, 0f)
    }
}
