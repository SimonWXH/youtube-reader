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
}
