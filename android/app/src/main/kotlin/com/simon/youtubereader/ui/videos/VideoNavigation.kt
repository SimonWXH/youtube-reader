package com.simon.youtubereader.ui.videos

import com.simon.youtubereader.data.ChannelGroupInfo
import com.simon.youtubereader.data.VideoItem

/** Destinations mirror the Mac's `all` / `favorites` / `group:<id>` / `channel:<id>` selection. */
internal const val VIDEO_DEST_ALL = "all"
internal const val VIDEO_DEST_FAVORITES = "favorites"
internal const val VIDEO_DEST_GROUP = "group:"
internal const val VIDEO_DEST_CHANNEL = "channel:"

internal data class VideoScopeResult(
    val videos: List<VideoItem>,
    /** True when the destination itself has no videos, before search and read filters. */
    val emptyScope: Boolean,
)

/** Which empty pane a destination shows when its scope has no videos. */
internal enum class VideoEmptyState { ChannelHistory, Favorites, View }

/**
 * Pure video-list selection, shared by the workspace state and its unit tests.
 * Group membership comes from the sync file's published channelIds, never from
 * channel titles, so a renamed channel keeps its group.
 */
internal object VideoNavigation {
    fun groupDestination(groupId: String): String = VIDEO_DEST_GROUP + groupId

    fun channelDestination(channelId: String): String = VIDEO_DEST_CHANNEL + channelId

    fun groupIdOf(destination: String): String? =
        destination.takeIf { it.startsWith(VIDEO_DEST_GROUP) }?.removePrefix(VIDEO_DEST_GROUP)

    fun channelIdOf(destination: String): String? =
        destination.takeIf { it.startsWith(VIDEO_DEST_CHANNEL) }?.removePrefix(VIDEO_DEST_CHANNEL)

    /**
     * A channel with no recent uploads gets the illustrated history pane and
     * backfill action; favorites get their own prompt; every other view uses
     * the standard empty pane.
     */
    fun emptyState(destination: String): VideoEmptyState = when {
        channelIdOf(destination) != null -> VideoEmptyState.ChannelHistory
        destination == VIDEO_DEST_FAVORITES -> VideoEmptyState.Favorites
        else -> VideoEmptyState.View
    }

    fun scopeVideos(
        videos: List<VideoItem>,
        destination: String,
        favoriteIds: Set<String>,
        groups: List<ChannelGroupInfo>,
    ): VideoScopeResult {
        val groupId = groupIdOf(destination)
        val channelId = channelIdOf(destination)
        val scoped = when {
            destination == VIDEO_DEST_FAVORITES -> videos.filter { it.id in favoriteIds }
            groupId != null -> {
                val allowed = groups.firstOrNull { it.id == groupId }?.channelIds.orEmpty()
                videos.filter { it.channelId in allowed }
            }
            channelId != null -> videos.filter { it.channelId == channelId }
            else -> videos
        }
        return VideoScopeResult(scoped, scoped.isEmpty())
    }

    fun filterVideos(
        videos: List<VideoItem>,
        query: String,
        unreadOnly: Boolean,
        readIds: Set<String>,
    ): List<VideoItem> = videos.filter { video ->
        (!unreadOnly || video.id !in readIds) &&
            (query.isBlank() ||
                video.id.contains(query, ignoreCase = true) ||
                video.title.contains(query, ignoreCase = true) ||
                video.channelTitle.contains(query, ignoreCase = true))
    }
}
