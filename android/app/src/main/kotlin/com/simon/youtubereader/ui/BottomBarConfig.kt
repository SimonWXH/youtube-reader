package com.simon.youtubereader.ui

import android.content.Context
import androidx.core.content.edit

/** The four primary destinations the floating bottom bar can show, in default order. */
enum class MainTab(val id: String) {
    Videos("videos"),
    Rss("rss"),
    ReadLater("read_later"),
    WeRead("weread"),
    ;

    companion object {
        fun fromId(id: String): MainTab? = entries.firstOrNull { it.id == id }
    }
}

/**
 * Local ordering and visibility for the bottom bar. The full order always
 * carries all four tabs so a hidden tab keeps its place when shown again;
 * [hidden] can never contain every tab because at least one must stay visible.
 */
data class BottomBarConfig(
    val order: List<MainTab> = MainTab.entries.toList(),
    val hidden: Set<MainTab> = emptySet(),
    val doubleTapVideosChannels: Boolean = false,
    val doubleTapRssFeeds: Boolean = false,
    val longPressVideosMarkRead: Boolean = false,
    val longPressRssMarkRead: Boolean = false,
    val confirmSwipeDelete: Boolean = true,
) {
    val visibleTabs: List<MainTab>
        get() = order.filter { it !in hidden }

    fun isVisible(tab: MainTab): Boolean = tab !in hidden

    /** Hiding the last visible tab is refused, so the bar is never empty. */
    fun canToggle(tab: MainTab): Boolean = tab in hidden || visibleTabs.size > 1

    fun toggle(tab: MainTab): BottomBarConfig {
        if (!canToggle(tab)) return this
        val nextHidden = if (tab in hidden) hidden - tab else hidden + tab
        return copy(hidden = nextHidden)
    }

    fun move(fromIndex: Int, toIndex: Int): BottomBarConfig {
        if (fromIndex !in order.indices || toIndex !in order.indices || fromIndex == toIndex) return this
        val next = order.toMutableList()
        next.add(toIndex, next.removeAt(fromIndex))
        return copy(order = next)
    }

    /** Drop duplicates/unknown ids from storage and append any missing tab in default order. */
    fun normalized(): BottomBarConfig {
        val seen = mutableSetOf<MainTab>()
        val nextOrder = order.filter { seen.add(it) }.toMutableList()
        for (tab in MainTab.entries) if (tab !in seen) nextOrder += tab
        val frozenOrder = nextOrder.toList()
        val nextHidden = hidden.intersect(nextOrder.toSet())
        if (nextOrder.size == nextHidden.size) {
            return copy(order = frozenOrder, hidden = nextHidden - nextOrder.first())
        }
        return copy(order = frozenOrder, hidden = nextHidden)
    }

    fun encodeOrder(): String = order.joinToString(",") { it.id }

    fun encodeHidden(): Set<String> = hidden.map { it.id }.toSet()

    companion object {
        fun decode(orderValue: String?, hiddenValue: Set<String>?): BottomBarConfig {
            val order = orderValue.orEmpty()
                .split(',')
                .mapNotNull { MainTab.fromId(it.trim()) }
            val hidden = hiddenValue.orEmpty().mapNotNull { MainTab.fromId(it) }.toSet()
            return BottomBarConfig(order = order, hidden = hidden).normalized()
        }
    }
}

/** SharedPreferences-backed local-only store; the bottom bar layout is not synced. */
class BottomBarStore(context: Context) {
    private val prefs = context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    fun load(): BottomBarConfig = BottomBarConfig.decode(
        orderValue = prefs.getString(KEY_ORDER, null),
        hiddenValue = prefs.getStringSet(KEY_HIDDEN, null),
    ).copy(
        doubleTapVideosChannels = prefs.getBoolean(KEY_DOUBLE_TAP_VIDEOS_CHANNELS, false),
        doubleTapRssFeeds = prefs.getBoolean(KEY_DOUBLE_TAP_RSS_FEEDS, false),
        longPressVideosMarkRead = prefs.getBoolean(KEY_LONG_PRESS_VIDEOS_MARK_READ, false),
        longPressRssMarkRead = prefs.getBoolean(KEY_LONG_PRESS_RSS_MARK_READ, false),
        confirmSwipeDelete = prefs.getBoolean(KEY_CONFIRM_SWIPE_DELETE, true),
    )

    fun save(config: BottomBarConfig) {
        prefs.edit {
            putString(KEY_ORDER, config.encodeOrder())
            putStringSet(KEY_HIDDEN, config.encodeHidden())
            putBoolean(KEY_DOUBLE_TAP_VIDEOS_CHANNELS, config.doubleTapVideosChannels)
            putBoolean(KEY_DOUBLE_TAP_RSS_FEEDS, config.doubleTapRssFeeds)
            putBoolean(KEY_LONG_PRESS_VIDEOS_MARK_READ, config.longPressVideosMarkRead)
            putBoolean(KEY_LONG_PRESS_RSS_MARK_READ, config.longPressRssMarkRead)
            putBoolean(KEY_CONFIRM_SWIPE_DELETE, config.confirmSwipeDelete)
        }
    }

    private companion object {
        const val PREFS_NAME = "bottom_bar"
        const val KEY_ORDER = "order"
        const val KEY_HIDDEN = "hidden"
        const val KEY_DOUBLE_TAP_VIDEOS_CHANNELS = "double_tap_videos_channels"
        const val KEY_DOUBLE_TAP_RSS_FEEDS = "double_tap_rss_feeds"
        const val KEY_LONG_PRESS_VIDEOS_MARK_READ = "long_press_videos_mark_read"
        const val KEY_LONG_PRESS_RSS_MARK_READ = "long_press_rss_mark_read"
        const val KEY_CONFIRM_SWIPE_DELETE = "confirm_swipe_delete"
    }
}
