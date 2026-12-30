package com.simon.youtubereader.ui

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Verifies scroll-to-hide top chrome thresholds matching `handleFeedScroll`
 * and `setTopbarHidden` in `folio-android-clean.html`.
 */
class TopBarScrollTest {

    private fun newState() = FolioTopBarScrollState(
        hideThresholdPx = 18f,
        showThresholdPx = 14f,
        minScrollToHidePx = 28f,
        topResetPx = 8f,
    )

    @Test
    fun hidesAfterThresholdAndShowsOnUpwardScroll() {
        val state = newState()
        assertFalse(state.hidden)

        // Scrolling down past 28px total and >18px accumulated hides top bar.
        state.onScrollDelta(15f)
        assertFalse(state.hidden)
        state.onScrollDelta(20f)
        assertTrue(state.hidden)

        // Small upward jitter below 14px does not show yet.
        state.onScrollDelta(-10f)
        assertTrue(state.hidden)

        // Crossing 14px accumulated upward scroll reveals top bar.
        state.onScrollDelta(-6f)
        assertFalse(state.hidden)
    }

    @Test
    fun staysVisibleNearTopOrWhenSearchExpanded() {
        val state = newState()
        state.onScrollDelta(40f)
        assertTrue(state.hidden)

        // Returning to near top (<= 8px) restores visibility.
        state.onScrollDelta(-35f)
        assertFalse(state.hidden)

        // Search expanded always prevents hiding.
        state.searchExpanded = true
        state.onScrollDelta(100f)
        assertFalse(state.hidden)
    }

    @Test
    fun resetRestoresVisibility() {
        val state = newState()
        state.onScrollDelta(50f)
        assertTrue(state.hidden)
        state.reset(resetOffset = true)
        assertFalse(state.hidden)
    }
}
