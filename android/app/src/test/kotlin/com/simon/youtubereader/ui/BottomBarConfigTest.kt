package com.simon.youtubereader.ui

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Bottom bar customization from the approved phase-one layout: order, show/hide, minimum one. */
class BottomBarConfigTest {

    @Test
    fun defaultsKeepAllFourTabsInDesignOrder() {
        val config = BottomBarConfig()

        assertEquals(
            listOf(MainTab.Videos, MainTab.Rss, MainTab.ReadLater, MainTab.WeRead),
            config.order,
        )
        assertEquals(config.order, config.visibleTabs)
    }

    @Test
    fun hidingATabKeepsAtLeastOneVisible() {
        var config = BottomBarConfig()

        config = config.toggle(MainTab.Rss)
        config = config.toggle(MainTab.ReadLater)
        config = config.toggle(MainTab.WeRead)

        assertEquals(listOf(MainTab.Videos), config.visibleTabs)
        assertFalse(config.canToggle(MainTab.Videos))
        assertEquals(config, config.toggle(MainTab.Videos))

        val shownAgain = config.toggle(MainTab.Rss)
        assertTrue(shownAgain.isVisible(MainTab.Rss))
        assertEquals(
            listOf(MainTab.Videos, MainTab.Rss),
            shownAgain.visibleTabs,
        )
    }

    @Test
    fun moveReordersVisibleAndHiddenAlike() {
        val config = BottomBarConfig()
            .toggle(MainTab.WeRead)
            .move(0, 3)

        assertEquals(
            listOf(MainTab.Rss, MainTab.ReadLater, MainTab.WeRead, MainTab.Videos),
            config.order,
        )
        assertEquals(
            listOf(MainTab.Rss, MainTab.ReadLater, MainTab.Videos),
            config.visibleTabs,
        )
        assertEquals(config, config.move(0, 99))
    }

    @Test
    fun decodeDropsUnknownAndDuplicatesAndRestoresAtLeastOneVisible() {
        val decoded = BottomBarConfig.decode(
            orderValue = "rss,bogus,rss",
            hiddenValue = setOf("videos", "rss", "read_later", "weread"),
        )

        assertEquals(
            listOf(MainTab.Rss, MainTab.Videos, MainTab.ReadLater, MainTab.WeRead),
            decoded.order,
        )
        assertEquals(listOf(MainTab.Rss), decoded.visibleTabs)
    }

    @Test
    fun persistedOrderAndHiddenTabsRoundTrip() {
        val config = BottomBarConfig()
            .move(3, 0)
            .toggle(MainTab.Videos)
            .toggle(MainTab.ReadLater)

        val restored = BottomBarConfig.decode(config.encodeOrder(), config.encodeHidden())

        assertEquals(config, restored)
        assertEquals(
            listOf(MainTab.WeRead, MainTab.Rss),
            restored.visibleTabs,
        )
    }

    @Test
    fun gestureDefaultsMatchProductSpec() {
        val config = BottomBarConfig()

        assertFalse(config.doubleTapVideosChannels)
        assertFalse(config.doubleTapRssFeeds)
        assertFalse(config.longPressVideosMarkRead)
        assertFalse(config.longPressRssMarkRead)
        assertTrue(config.confirmSwipeDelete)
    }

    @Test
    fun decodeRestoresAllGestureSwitches() {
        val restored = BottomBarConfig.decode(
            orderValue = "videos,rss,read_later,weread",
            hiddenValue = emptySet(),
            doubleTapVideosChannels = true,
            doubleTapRssFeeds = true,
            longPressVideosMarkRead = true,
            longPressRssMarkRead = true,
            confirmSwipeDelete = false,
        )

        assertTrue(restored.doubleTapVideosChannels)
        assertTrue(restored.doubleTapRssFeeds)
        assertTrue(restored.longPressVideosMarkRead)
        assertTrue(restored.longPressRssMarkRead)
        assertFalse(restored.confirmSwipeDelete)
    }

    @Test
    fun doubleTapRoutesVideosAndRssBetweenManagementAndCustomize() {
        val disabled = BottomBarConfig(
            doubleTapVideosChannels = false,
            doubleTapRssFeeds = false,
        )
        assertEquals(BottomBarDoubleTapAction.OpenCustomize, disabled.doubleTapAction(MainTab.Videos))
        assertEquals(BottomBarDoubleTapAction.OpenCustomize, disabled.doubleTapAction(MainTab.Rss))
        assertEquals(BottomBarDoubleTapAction.None, disabled.doubleTapAction(MainTab.ReadLater))
        assertEquals(BottomBarDoubleTapAction.None, disabled.doubleTapAction(MainTab.WeRead))

        val enabled = BottomBarConfig(
            doubleTapVideosChannels = true,
            doubleTapRssFeeds = true,
        )
        assertEquals(BottomBarDoubleTapAction.OpenVideosChannels, enabled.doubleTapAction(MainTab.Videos))
        assertEquals(BottomBarDoubleTapAction.OpenRssFeeds, enabled.doubleTapAction(MainTab.Rss))
        assertEquals(BottomBarDoubleTapAction.None, enabled.doubleTapAction(MainTab.ReadLater))
        assertEquals(BottomBarDoubleTapAction.None, enabled.doubleTapAction(MainTab.WeRead))
    }

    @Test
    fun longPressRoutesOnlyWhenCorrespondingMarkReadSwitchIsOn() {
        val disabled = BottomBarConfig(
            longPressVideosMarkRead = false,
            longPressRssMarkRead = false,
        )
        assertEquals(BottomBarLongPressAction.None, disabled.longPressAction(MainTab.Videos))
        assertEquals(BottomBarLongPressAction.None, disabled.longPressAction(MainTab.Rss))
        assertEquals(BottomBarLongPressAction.None, disabled.longPressAction(MainTab.ReadLater))
        assertEquals(BottomBarLongPressAction.None, disabled.longPressAction(MainTab.WeRead))

        val enabled = BottomBarConfig(
            longPressVideosMarkRead = true,
            longPressRssMarkRead = true,
        )
        assertEquals(BottomBarLongPressAction.ConfirmMarkVideosRead, enabled.longPressAction(MainTab.Videos))
        assertEquals(BottomBarLongPressAction.ConfirmMarkRssRead, enabled.longPressAction(MainTab.Rss))
        assertEquals(BottomBarLongPressAction.None, enabled.longPressAction(MainTab.ReadLater))
        assertEquals(BottomBarLongPressAction.None, enabled.longPressAction(MainTab.WeRead))
    }

    @Test
    fun dockBounceDurationMatchesMotionKeyframeContract() {
        assertEquals(FolioKeyframe.DOCK_ICON_BOUNCE.baseDurationMs, DockBounceDurationMs)
        assertEquals(340, DockBounceDurationMs)
    }

    @Test
    fun dockCapsuleProportionsAndActiveIconColorMatchPrototype() {
        assertEquals(66f, DockCapsuleHeight.value)
        assertEquals(6f, DockInnerPadding.value)
        assertEquals(2f, DockTabGap.value)
        assertEquals(3f, DockIconLabelGap.value)
        assertEquals(0.84f, DockBounceScaleStart)
        assertEquals(1.16f, DockBounceScalePeak)
        assertEquals(1.04f, DockBounceScaleRest)
        assertEquals(2f, DockBounceOffsetYStartDp)
        assertEquals(-1.5f, DockBounceOffsetYPeakDp)
        assertEquals(-0.5f, DockBounceOffsetYRestDp)

        val primary = androidx.compose.ui.graphics.Color(0xFF123456)
        assertEquals(primary, dockActiveIconColor(MainTab.Videos, true, primary, LightWorkspaceBrandColors))
        assertEquals(LightWorkspaceBrandColors.videos, dockActiveIconColor(MainTab.Videos, false, primary, LightWorkspaceBrandColors))
        assertEquals(LightWorkspaceBrandColors.rss, dockActiveIconColor(MainTab.Rss, false, primary, LightWorkspaceBrandColors))
        assertEquals(LightWorkspaceBrandColors.readLater, dockActiveIconColor(MainTab.ReadLater, false, primary, LightWorkspaceBrandColors))
        assertEquals(LightWorkspaceBrandColors.weRead, dockActiveIconColor(MainTab.WeRead, false, primary, LightWorkspaceBrandColors))
    }
}
