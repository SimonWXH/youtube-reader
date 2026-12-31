package com.simon.youtubereader.ui

import android.content.Context
import android.os.ParcelFileDescriptor
import android.content.res.Configuration
import android.os.SystemClock
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.asAndroidBitmap
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.semantics.SemanticsProperties
import android.graphics.Color
import androidx.compose.ui.test.assertIsFocused
import androidx.compose.ui.test.captureToImage
import androidx.compose.ui.test.click
import androidx.compose.ui.test.doubleClick
import androidx.compose.ui.test.junit4.createEmptyComposeRule
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithTag
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.longClick
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performMouseInput
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.swipeDown
import androidx.compose.ui.test.swipeLeft
import androidx.compose.ui.test.swipeRight
import androidx.compose.ui.test.swipeUp
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import com.simon.youtubereader.R
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import java.util.Locale

/**
 * On-device regression tests for the Android gesture and motion surface:
 * bottom-bar double-tap/long-press and sliding indicator, video pager swipes,
 * scroll-to-hide top chrome, Read Later swipe actions, bottom-bar drag
 * reordering, and reader tick-rail dragging. Each scenario is launched through
 * MainActivity's deterministic `debug_state` gesture fixture.
 */
@RunWith(AndroidJUnit4::class)
class GestureMotionRegressionTest {

    @get:Rule
    val composeRule = createEmptyComposeRule()

    // MIUI blocks activity starts initiated by the app's own instrumentation
    // (MIUILOG Permission Denied Activity), so the debug activity is launched
    // through the shell uid, which is always allowed to start it.
    private fun launchGesture(state: String, reduceMotion: Boolean = false) {
        val command = "am start -W -n com.simon.youtubereader/.MainActivity " +
            "-f 0x10008000 --es debug_state $state --ez debug_reduce_motion $reduceMotion"
        val result = InstrumentationRegistry.getInstrumentation()
            .uiAutomation.executeShellCommand(command)
        ParcelFileDescriptor.AutoCloseInputStream(result).use { stream ->
            while (stream.read() != -1) {
                // Drain `am start -W` output so the launch has fully settled.
            }
        }
        composeRule.waitUntil(timeoutMillis = 15_000) {
            composeRule.onAllNodesWithTag("gesture-status").fetchSemanticsNodes().isNotEmpty()
        }
        composeRule.waitForIdle()
        composeRule.onNodeWithTag("gesture-status").assertExists()
    }

    private fun statusText(): String {
        val node = composeRule.onNodeWithTag("gesture-status").fetchSemanticsNode()
        return node.config[SemanticsProperties.Text].joinToString("") { it.text }
    }

    private fun assertStatusContains(vararg parts: String) {
        val text = statusText()
        for (part in parts) {
            assertTrue("status '$text' should contain '$part'", text.contains(part))
        }
    }

    // The debug fixtures run with the app's default English locale even when
    // the device system locale is Chinese.
    private fun englishContext(): Context {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val config = Configuration(context.resources.configuration).apply {
            setLocale(Locale.ENGLISH)
        }
        return context.createConfigurationContext(config)
    }

    private fun pressKeyEvent(code: String) {
        val automation = InstrumentationRegistry.getInstrumentation().uiAutomation
        val result = automation.executeShellCommand("input keyevent $code")
        ParcelFileDescriptor.AutoCloseInputStream(result).use { stream ->
            while (stream.read() != -1) {
                // Wait for the synthetic key event to be delivered.
            }
        }
    }

    private fun isFocusedContentDescription(label: String): Boolean =
        composeRule.onAllNodesWithContentDescription(label)
            .fetchSemanticsNodes()
            .any { it.config.contains(SemanticsProperties.Focused) && it.config[SemanticsProperties.Focused] }

    private fun pressSystemBack() = pressKeyEvent("KEYCODE_BACK")

    @Test
    fun dockDoubleTapAndLongPressFireGestureCallbacks() {
        launchGesture("gesture_dock")
        assertStatusContains("selected=videos", "double=none", "long=none")

        composeRule.onNodeWithTag("dock-tab-rss").performTouchInput { doubleClick() }
        composeRule.waitForIdle()
        assertStatusContains("double=rss")

        composeRule.onNodeWithTag("dock-tab-videos").performTouchInput { longClick() }
        composeRule.waitForIdle()
        assertStatusContains("long=videos")
    }

    @Test
    fun dockIndicatorSlidesWhenSelectionChanges() {
        launchGesture("gesture_dock")
        val startX = composeRule.onNodeWithTag("dock-pill-indicator")
            .fetchSemanticsNode().boundsInRoot.left

        // A swipe is not a tap, so selection must not change.
        composeRule.onNodeWithTag("dock-tab-read_later").performTouchInput { swipeLeft() }
        composeRule.waitForIdle()
        assertStatusContains("selected=videos")

        // Long press is not selection either.
        composeRule.onNodeWithTag("dock-tab-rss").performTouchInput { longClick() }
        composeRule.waitForIdle()
        assertStatusContains("selected=videos")

        composeRule.onNodeWithTag("dock-tab-rss").performTouchInput { click() }
        composeRule.waitUntil(timeoutMillis = 3_000) {
            statusText().contains("selected=rss")
        }
        composeRule.waitForIdle()
        val movedX = composeRule.onNodeWithTag("dock-pill-indicator")
            .fetchSemanticsNode().boundsInRoot.left
        assertTrue(
            "indicator should slide right from $startX to the rss tab, got $movedX",
            movedX > startX + 20f,
        )

        composeRule.onNodeWithTag("dock-tab-videos").performTouchInput { click() }
        composeRule.waitUntil(timeoutMillis = 3_000) {
            statusText().contains("selected=videos")
        }
        composeRule.waitForIdle()
        val backX = composeRule.onNodeWithTag("dock-pill-indicator")
            .fetchSemanticsNode().boundsInRoot.left
        assertTrue(
            "indicator should slide back to $startX, got $backX",
            kotlin.math.abs(backX - startX) < 2f,
        )
    }

    @Test
    fun videosPagerSwipeLeftAndRightSwitchTabs() {
        launchGesture("gesture_videos")
        assertStatusContains("dest=all", "unread=false")

        composeRule.onNodeWithTag("videos-pager").performTouchInput { swipeLeft() }
        composeRule.waitForIdle()
        assertStatusContains("unread=true")

        composeRule.onNodeWithTag("videos-pager").performTouchInput { swipeRight() }
        composeRule.waitForIdle()
        assertStatusContains("unread=false", "dest=all")

        composeRule.onNodeWithTag("videos-pager").performTouchInput { swipeLeft() }
        composeRule.waitForIdle()
        composeRule.onNodeWithTag("videos-pager").performTouchInput { swipeLeft() }
        composeRule.waitForIdle()
        assertStatusContains("dest=favorites")
    }

    @Test
    fun videosSwipeUpHidesTopChromeAndSwipeDownRestoresIt() {
        launchGesture("gesture_videos")
        val startChromeHeight = composeRule.onNodeWithTag("folio-top-chrome")
            .fetchSemanticsNode().boundsInRoot.height
        val startBarHeight = composeRule.onNodeWithTag("folio-top-bar")
            .fetchSemanticsNode().boundsInRoot.height
        assertTrue("top bar should be visible initially", startBarHeight > 1f)

        composeRule.onNodeWithTag("videos-grid").performTouchInput {
            swipeUp(startY = height * 0.85f, endY = height * 0.15f, durationMillis = 350)
        }
        composeRule.waitForIdle()
        composeRule.onNodeWithTag("folio-top-bar").assertDoesNotExist()
        val hiddenHeight = composeRule.onNodeWithTag("folio-top-chrome")
            .fetchSemanticsNode().boundsInRoot.height
        assertTrue(
            "hidden top chrome ($hiddenHeight) should be shorter than visible ($startChromeHeight)",
            hiddenHeight < startChromeHeight,
        )

        composeRule.onNodeWithTag("videos-grid").performTouchInput {
            swipeDown(startY = height * 0.2f, endY = height * 0.85f, durationMillis = 350)
        }
        composeRule.waitForIdle()
        composeRule.onNodeWithTag("folio-top-bar").assertExists()
        val restoredHeight = composeRule.onNodeWithTag("folio-top-chrome")
            .fetchSemanticsNode().boundsInRoot.height
        assertTrue(
            "restored top chrome ($restoredHeight) should match initial ($startChromeHeight)",
            kotlin.math.abs(restoredHeight - startChromeHeight) < 2f,
        )
    }

    @Test
    fun topChromeHideFreezesAtStartMidAndEndOfMotion() {
        launchGesture("gesture_videos")
        val startHeight = composeRule.onNodeWithTag("folio-top-chrome")
            .fetchSemanticsNode().boundsInRoot.height
        val visibleBarHeight = composeRule.onNodeWithTag("folio-top-bar")
            .fetchSemanticsNode().boundsInRoot.height

        composeRule.mainClock.autoAdvance = false
        try {
            composeRule.onNodeWithTag("videos-grid").performTouchInput {
                swipeUp(startY = height * 0.85f, endY = height * 0.15f, durationMillis = 40)
            }
            // 0%: transition has just been triggered, top bar is still full height.
            val atStart = composeRule.onNodeWithTag("folio-top-bar")
                .fetchSemanticsNode().boundsInRoot.height
            assertTrue(
                "0% height $atStart should match full top bar $visibleBarHeight",
                kotlin.math.abs(atStart - visibleBarHeight) < 2f,
            )

            // 50% of the 200ms shrinkVertically tween: bar exists at a partial height.
            composeRule.mainClock.advanceTimeBy(100)
            val midBar = composeRule.onNodeWithTag("folio-top-bar")
                .fetchSemanticsNode().boundsInRoot.height
            assertTrue(
                "50% height $midBar should be between 0 and $visibleBarHeight",
                midBar > 1f && midBar < visibleBarHeight - 1f,
            )

            // 100%: transition finished and the top bar is removed from the tree.
            composeRule.mainClock.advanceTimeBy(120)
            composeRule.onNodeWithTag("folio-top-bar").assertDoesNotExist()
            val hiddenHeight = composeRule.onNodeWithTag("folio-top-chrome")
                .fetchSemanticsNode().boundsInRoot.height
            assertTrue(
                "hidden height $hiddenHeight should be shorter than start $startHeight",
                hiddenHeight < startHeight,
            )
        } finally {
            composeRule.mainClock.autoAdvance = true
        }
    }

    @Test
    fun topChromeReduceMotionFadeKeepsFullHeightAtMidpoint() {
        launchGesture("gesture_videos", reduceMotion = true)
        val visibleBarHeight = composeRule.onNodeWithTag("folio-top-bar")
            .fetchSemanticsNode().boundsInRoot.height

        composeRule.mainClock.autoAdvance = false
        try {
            composeRule.onNodeWithTag("videos-grid").performTouchInput {
                swipeUp(startY = height * 0.85f, endY = height * 0.15f, durationMillis = 40)
            }
            // Reduce Motion exits with a 120ms fade only, no vertical shrink.
            composeRule.mainClock.advanceTimeBy(60)
            val midBar = composeRule.onNodeWithTag("folio-top-bar")
                .fetchSemanticsNode().boundsInRoot.height
            assertTrue(
                "Reduce Motion midpoint should keep full bar height $visibleBarHeight, got $midBar",
                kotlin.math.abs(midBar - visibleBarHeight) < 2f,
            )
            composeRule.mainClock.advanceTimeBy(80)
            composeRule.onNodeWithTag("folio-top-bar").assertDoesNotExist()
        } finally {
            composeRule.mainClock.autoAdvance = true
        }
    }

    @Test
    fun readLaterSwipeRightTogglesReadAndSwipeLeftDeletes() {
        launchGesture("gesture_readlater")
        assertStatusContains("read=none", "delete=none", "count=3")

        composeRule.onNodeWithTag("readlater-swipe-grl-1").performTouchInput { swipeRight() }
        composeRule.waitForIdle()
        assertStatusContains("read=grl-1")

        composeRule.onNodeWithTag("readlater-swipe-grl-1").performTouchInput { swipeLeft() }
        composeRule.waitUntil(timeoutMillis = 3_000) {
            statusText().contains("delete=grl-1")
        }
        assertStatusContains("delete=grl-1", "count=2")
    }

    @Test
    fun readLaterSwipeLeftWithConfirmationOpensDeleteSheet() {
        launchGesture("gesture_readlater_confirm")
        composeRule.onNodeWithTag("readlater-swipe-grl-1").performTouchInput { swipeLeft() }
        val confirmTitle = englishContext().getString(R.string.read_later_confirm_delete_title)
        composeRule.waitUntil(timeoutMillis = 5_000) {
            composeRule.onAllNodesWithText(confirmTitle).fetchSemanticsNodes().isNotEmpty()
        }
        composeRule.onNodeWithText(confirmTitle).assertExists()
        assertStatusContains("delete=none", "count=3")
    }

    @Test
    fun readLaterPullToRefreshTriggersOnSwipeDown() {
        launchGesture("gesture_readlater")
        assertStatusContains("refreshes=0")
        composeRule.onNodeWithTag("readlater-swipe-grl-1").performTouchInput {
            swipeDown(startY = center.y, endY = center.y + 700f, durationMillis = 400)
        }
        composeRule.waitUntil(timeoutMillis = 5_000) {
            statusText().contains("refreshes=1")
        }
        assertStatusContains("refreshes=1")
    }

    @Test
    fun deleteConfirmSheetSwipeDownDismissesWithoutDeleting() {
        launchGesture("gesture_readlater_confirm")
        composeRule.onNodeWithTag("readlater-swipe-grl-1").performTouchInput { swipeLeft() }
        val confirmTitle = englishContext().getString(R.string.read_later_confirm_delete_title)
        composeRule.waitUntil(timeoutMillis = 5_000) {
            composeRule.onAllNodesWithText(confirmTitle).fetchSemanticsNodes().isNotEmpty()
        }
        composeRule.onNodeWithText(confirmTitle).performTouchInput {
            swipeDown(startY = center.y, endY = center.y + 900f, durationMillis = 300)
        }
        composeRule.waitUntil(timeoutMillis = 5_000) {
            composeRule.onAllNodesWithText(confirmTitle).fetchSemanticsNodes().isEmpty()
        }
        assertStatusContains("delete=none", "count=3")
    }

    @Test
    fun backHandlerClosesVideosSearchOnSystemBack() {
        launchGesture("gesture_videos")
        val localized = englishContext()
        val searchLabel = localized.getString(R.string.action_search)
        val backLabel = localized.getString(R.string.action_back)
        composeRule.onNodeWithContentDescription(searchLabel).performTouchInput { click() }
        composeRule.waitUntil(timeoutMillis = 5_000) {
            composeRule.onAllNodesWithContentDescription(backLabel).fetchSemanticsNodes().isNotEmpty()
        }
        pressSystemBack()
        // Opening search shows the IME; when it is visible the first back hides
        // the keyboard and only the next back reaches the BackHandler.
        val closedByFirstBack = runCatching {
            composeRule.waitUntil(timeoutMillis = 1_500) {
                composeRule.onAllNodesWithContentDescription(backLabel).fetchSemanticsNodes().isEmpty()
            }
        }.isSuccess
        if (!closedByFirstBack) {
            pressSystemBack()
            composeRule.waitUntil(timeoutMillis = 5_000) {
                composeRule.onAllNodesWithContentDescription(backLabel).fetchSemanticsNodes().isEmpty()
            }
        }
        composeRule.onNodeWithContentDescription(searchLabel).assertExists()
    }

    @Test
    fun dockCustomizeDragHandleReordersTabs() {
        launchGesture("gesture_dock_customize")
        assertStatusContains("order=videos,rss,read_later,weread", "changes=0")

        composeRule.onNodeWithTag("dock-order-handle-videos").performTouchInput {
            down(center)
            moveBy(Offset(0f, 30f), delayMillis = 80)
            moveBy(Offset(0f, 120f), delayMillis = 120)
            up()
        }
        composeRule.waitForIdle()
        assertStatusContains("order=rss,videos,read_later,weread", "changes=1")
    }

    @Test
    fun readerTickRailDragJumpsProgressAndOutline() {
        launchGesture("gesture_reader_rails")
        assertStatusContains("fraction=25", "jumps=0")

        composeRule.onNodeWithContentDescription("Gesture progress rail").performTouchInput {
            swipeUp(startY = height - 8f, endY = 8f, durationMillis = 350)
        }
        composeRule.waitForIdle()
        assertStatusContains("jumps=1", "last=fraction:")

        composeRule.onNodeWithContentDescription("Gesture outline rail").performTouchInput {
            swipeDown(startY = 8f, endY = height - 8f, durationMillis = 350)
        }
        composeRule.waitForIdle()
        assertStatusContains("jumps=2", "last=block:2")
    }

    @Test
    fun reduceMotionStillAllowsVideosSwipeHideAndRestore() {
        launchGesture("gesture_videos", reduceMotion = true)
        composeRule.onNodeWithTag("videos-grid").performTouchInput {
            swipeUp(startY = height * 0.85f, endY = height * 0.15f, durationMillis = 350)
        }
        composeRule.waitForIdle()
        composeRule.onNodeWithTag("folio-top-bar").assertDoesNotExist()
        composeRule.onNodeWithTag("videos-grid").performTouchInput {
            swipeDown(startY = height * 0.2f, endY = height * 0.85f, durationMillis = 350)
        }
        composeRule.waitForIdle()
        composeRule.onNodeWithTag("folio-top-bar").assertExists()
    }

    @Test
    fun dockSingleTapSelectsWithoutWaitingForDoubleTapTimeout() {
        launchGesture("gesture_dock")
        val started = SystemClock.uptimeMillis()
        composeRule.onNodeWithTag("dock-tab-rss").performTouchInput { click() }
        composeRule.waitUntil(timeoutMillis = 350) {
            statusText().contains("selected=rss")
        }
        val elapsed = SystemClock.uptimeMillis() - started
        assertTrue("single tap should switch within 350ms, took ${elapsed}ms", elapsed < 350)
    }

    @Test
    fun cardStaggerReportsShiftAndFadeInNormalMotion() {
        launchGesture("gesture_motion")
        composeRule.waitUntil(timeoutMillis = 2_000) {
            statusText().contains("finalAlpha=1.00")
        }
        assertStatusContains("minAlpha=0.00", "maxShift=10.00", "finalAlpha=1.00", "reduce=false")
    }

    @Test
    fun cardEntranceUnderReduceMotionFadesFromThirtyFivePercentWithoutShift() {
        launchGesture("gesture_motion", reduceMotion = true)
        composeRule.waitUntil(timeoutMillis = 2_000) {
            statusText().contains("finalAlpha=1.00")
        }
        assertStatusContains("minAlpha=0.35", "maxShift=0.00", "finalAlpha=1.00", "reduce=true")
    }

    @Test
    fun reduceMotionKeepsPressScaleFeedback() {
        launchGesture("gesture_press", reduceMotion = true)
        assertStatusContains("scale=1.00")
        composeRule.onNodeWithTag("press-probe").performTouchInput { down(center) }
        composeRule.waitUntil(timeoutMillis = 2_000) {
            statusText().contains("scale=0.92")
        }
        composeRule.onNodeWithTag("press-probe").performTouchInput { up() }
        composeRule.waitUntil(timeoutMillis = 2_000) {
            statusText().contains("scale=1.00")
        }
    }

    @Test
    fun videoCardHoverChangesDrawingWithMousePointer() {
        launchGesture("gesture_videos")
        val card = composeRule.onNodeWithTag("video-card-gv-1")
        val before = card.captureToImage().asAndroidBitmap()
        card.performMouseInput { moveTo(center) }
        composeRule.waitForIdle()
        val after = card.captureToImage().asAndroidBitmap()
        assertTrue("mouse hover should update the video card shadow and thumbnail", !before.sameAs(after))
    }

    @Test
    fun topBarIconButtonShowsFocusRingWhenFocused() {
        launchGesture("gesture_videos")
        val searchLabel = englishContext().getString(R.string.action_search)
        val search = composeRule.onNodeWithContentDescription(searchLabel)
        runCatching { search.performSemanticsAction(SemanticsActions.RequestFocus) }
        composeRule.waitForIdle()
        var focused = runCatching {
            composeRule.waitUntil(timeoutMillis = 1_000) { isFocusedContentDescription(searchLabel) }
            search.assertIsFocused()
        }.isSuccess
        if (!focused) {
            repeat(24) {
                if (!focused) {
                    pressKeyEvent("KEYCODE_TAB")
                    composeRule.waitForIdle()
                    focused = runCatching {
                        composeRule.waitUntil(timeoutMillis = 350) {
                            isFocusedContentDescription(searchLabel)
                        }
                        search.assertIsFocused()
                    }.isSuccess
                }
            }
        }
        assertTrue("focus request or Tab traversal should focus the search button", focused)
        val focusedImage = search.captureToImage().asAndroidBitmap()
        var ringPixels = 0
        val band = 5
        for (x in 0 until focusedImage.width) {
            for (y in 0 until focusedImage.height) {
                if (x < band || y < band || x >= focusedImage.width - band || y >= focusedImage.height - band) {
                    val pixel = focusedImage.getPixel(x, y)
                    val max = maxOf(Color.red(pixel), Color.green(pixel), Color.blue(pixel))
                    val min = minOf(Color.red(pixel), Color.green(pixel), Color.blue(pixel))
                    if (max - min > 0.12f) ringPixels++
                }
            }
        }
        assertTrue("focused top-bar button should draw a colored 2dp focus ring on its edge, got $ringPixels edge pixels", ringPixels > 40)
    }
}
