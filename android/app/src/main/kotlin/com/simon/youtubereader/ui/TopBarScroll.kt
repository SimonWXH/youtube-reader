package com.simon.youtubereader.ui

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.windowInsetsTopHeight
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.input.nestedscroll.NestedScrollConnection
import androidx.compose.ui.input.nestedscroll.NestedScrollSource
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp

/**
 * Scroll-to-hide top chrome state mirroring `handleFeedScroll` / `setTopbarHidden`
 * / `resetTopbarScroll` in `folio-android-clean.html`.
 *
 * Thresholds:
 * - Hide when scrolling down (content moving up, negative `available.y`):
 *   accumulated down scroll > 18dp AND total scroll offset > 28dp.
 * - Show when scrolling up (positive `available.y`):
 *   accumulated up scroll > 14dp OR near top (<= 8dp).
 * - Reset to visible whenever search opens, tabs/filters change, or scroll resets.
 * - Under Reduce Motion: fades opacity only with no vertical translation.
 */
@Stable
class FolioTopBarScrollState(
    private val hideThresholdPx: Float,
    private val showThresholdPx: Float,
    private val minScrollToHidePx: Float,
    private val topResetPx: Float,
) {
    var hidden by mutableStateOf(false)
        private set

    var scrollOffsetPx by mutableFloatStateOf(0f)
        private set

    var searchExpanded by mutableStateOf(false)

    private var accumPx = 0f

    val nestedScrollConnection: NestedScrollConnection = object : NestedScrollConnection {
        override fun onPreScroll(available: Offset, source: NestedScrollSource): Offset {
            if (searchExpanded) {
                reset()
                return Offset.Zero
            }
            val dy = -available.y // positive when scrolling down toward later items
            if (kotlin.math.abs(dy) < 1f) return Offset.Zero

            scrollOffsetPx = (scrollOffsetPx + dy).coerceAtLeast(0f)
            if (scrollOffsetPx <= topResetPx) {
                hidden = false
                accumPx = 0f
                return Offset.Zero
            }

            if ((dy > 0f && accumPx < 0f) || (dy < 0f && accumPx > 0f)) {
                accumPx = 0f
            }
            accumPx += dy

            if (accumPx > hideThresholdPx && scrollOffsetPx > minScrollToHidePx) {
                hidden = true
                accumPx = 0f
            } else if (accumPx < -showThresholdPx) {
                hidden = false
                accumPx = 0f
            }
            return Offset.Zero
        }
    }

    /** Programmatically evaluate a scroll delta (useful for unit tests and manual scrolling). */
    fun onScrollDelta(deltaDownPx: Float) {
        if (searchExpanded) {
            reset()
            return
        }
        if (kotlin.math.abs(deltaDownPx) < 1f) return
        scrollOffsetPx = (scrollOffsetPx + deltaDownPx).coerceAtLeast(0f)
        if (scrollOffsetPx <= topResetPx) {
            hidden = false
            accumPx = 0f
            return
        }
        if ((deltaDownPx > 0f && accumPx < 0f) || (deltaDownPx < 0f && accumPx > 0f)) {
            accumPx = 0f
        }
        accumPx += deltaDownPx
        if (accumPx > hideThresholdPx && scrollOffsetPx > minScrollToHidePx) {
            hidden = true
            accumPx = 0f
        } else if (accumPx < -showThresholdPx) {
            hidden = false
            accumPx = 0f
        }
    }

    fun show() {
        hidden = false
        accumPx = 0f
    }

    fun reset(resetOffset: Boolean = false) {
        hidden = false
        accumPx = 0f
        if (resetOffset) scrollOffsetPx = 0f
    }
}

@Composable
fun rememberFolioTopBarScrollState(): FolioTopBarScrollState {
    val density = LocalDensity.current
    return remember(density) {
        with(density) {
            FolioTopBarScrollState(
                hideThresholdPx = 18.dp.toPx(),
                showThresholdPx = 14.dp.toPx(),
                minScrollToHidePx = 28.dp.toPx(),
                topResetPx = 8.dp.toPx(),
            )
        }
    }
}

/**
 * Container placing the app top bar above an optional filter/tab bar and
 * smoothly hiding the top bar on downward scroll while sliding the filter bar up.
 * Respects `LocalReduceMotion` (opacity fade only, no translation).
 */
@Composable
fun FolioCollapsibleTopChrome(
    scrollState: FolioTopBarScrollState,
    topBar: @Composable () -> Unit,
    modifier: Modifier = Modifier,
    filterBar: (@Composable () -> Unit)? = null,
) {
    val reduceMotion = LocalReduceMotion.current
    val visible = !(scrollState.hidden && !scrollState.searchExpanded)

    Column(
        modifier = modifier
            .fillMaxWidth()
            .background(MaterialTheme.colorScheme.surfaceContainerLow)
            .testTag("folio-top-chrome"),
    ) {
        if (!visible) {
            Spacer(
                modifier = Modifier
                    .fillMaxWidth()
                    .windowInsetsTopHeight(WindowInsets.statusBars),
            )
        }
        AnimatedVisibility(
            visible = visible,
            enter = if (reduceMotion) {
                fadeIn(tween(durationMillis = 120))
            } else {
                expandVertically(
                    animationSpec = tween(durationMillis = 200, easing = FolioEaseOutEasing),
                    expandFrom = Alignment.Top,
                ) + fadeIn(tween(durationMillis = 160, easing = FolioEaseOutEasing))
            },
            exit = if (reduceMotion) {
                fadeOut(tween(durationMillis = 120))
            } else {
                shrinkVertically(
                    animationSpec = tween(durationMillis = 200, easing = FolioEaseOutEasing),
                    shrinkTowards = Alignment.Top,
                ) + fadeOut(tween(durationMillis = 140, easing = FolioEaseOutEasing))
            },
        ) {
            Box(modifier = Modifier.fillMaxWidth().testTag("folio-top-bar")) {
                topBar()
            }
        }
        if (filterBar != null) {
            Box(modifier = Modifier.fillMaxWidth()) {
                filterBar()
            }
        }
    }
}
