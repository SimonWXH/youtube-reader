package com.simon.youtubereader.ui.videos

import com.simon.youtubereader.data.ChannelGroupInfo
import com.simon.youtubereader.data.ChannelInfo
import com.simon.youtubereader.data.VideoItem
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** The fixture mirrors channels/groups/favorites published by the Mac sync file. */
class VideoListUiTest {

    private fun video(id: String, channelId: String, title: String) = VideoItem(
        id = id,
        title = title,
        channelId = channelId,
        channelTitle = if (channelId == "UC-1") "Channel One" else "Channel Two",
        thumbnailUrl = "https://example.com/$id.jpg",
        publishedAt = "2023-11-14T10:00:00Z",
        duration = "PT12M",
        description = "A video",
    )

    private val videos = listOf(
        video("v1", "UC-1", "First"),
        video("v2", "UC-1", "Second"),
        video("v3", "UC-2", "Third"),
    )
    private val groups = listOf(ChannelGroupInfo("group-1", "Tech", listOf("UC-1")))

    @Test
    fun favoritesScopeKeepsOnlyFavoritedVideos() {
        val result = VideoNavigation.scopeVideos(
            videos = videos,
            destination = VIDEO_DEST_FAVORITES,
            favoriteIds = setOf("v1", "v3"),
            groups = groups,
        )

        assertEquals(listOf("v1", "v3"), result.videos.map { it.id })
        assertFalse(result.emptyScope)
    }

    @Test
    fun groupScopeUsesPublishedChannelIdsNotTitles() {
        val result = VideoNavigation.scopeVideos(
            videos = videos,
            destination = VideoNavigation.groupDestination("group-1"),
            favoriteIds = setOf("v1", "v2", "v3"),
            groups = groups,
        )

        assertEquals(listOf("v1", "v2"), result.videos.map { it.id })
        assertFalse(result.emptyScope)
    }

    @Test
    fun channelScopeReturnsToEveryVideoOnAll() {
        val channel = VideoNavigation.scopeVideos(
            videos = videos,
            destination = VideoNavigation.channelDestination("UC-2"),
            favoriteIds = emptySet(),
            groups = groups,
        )
        val all = VideoNavigation.scopeVideos(
            videos = videos,
            destination = VIDEO_DEST_ALL,
            favoriteIds = emptySet(),
            groups = groups,
        )

        assertEquals(listOf("v3"), channel.videos.map { it.id })
        assertEquals(videos, all.videos)
    }

    @Test
    fun anEmptyDestinationIsDistinguishableFromEverythingFilteredOut() {
        val scoped = VideoNavigation.scopeVideos(
            videos = videos,
            destination = VIDEO_DEST_FAVORITES,
            favoriteIds = emptySet(),
            groups = groups,
        )

        assertTrue(scoped.emptyScope)
        assertTrue(scoped.videos.isEmpty())
        assertEquals(
            emptyList<String>(),
            VideoNavigation.filterVideos(scoped.videos, "First", false, emptySet()).map { it.id },
        )
    }

    @Test
    fun filterAppliesUnreadAndQueryToTheScopedList() {
        val filtered = VideoNavigation.filterVideos(
            videos = videos,
            query = "second",
            unreadOnly = true,
            readIds = setOf("v1"),
        )

        assertEquals(listOf("v2"), filtered.map { it.id })
        assertEquals(
            listOf("v1", "v2", "v3"),
            VideoNavigation.filterVideos(videos, "", false, setOf("v1")).map { it.id },
        )
    }

    @Test
    fun staleGroupAndChannelDestinationsFallBackToAnEmptyScope() {
        val staleGroup = VideoNavigation.scopeVideos(
            videos = videos,
            destination = VideoNavigation.groupDestination("deleted"),
            favoriteIds = emptySet(),
            groups = groups,
        )
        val staleChannel = VideoNavigation.scopeVideos(
            videos = videos,
            destination = VideoNavigation.channelDestination("UC-gone"),
            favoriteIds = emptySet(),
            groups = groups,
        )

        assertTrue(staleGroup.emptyScope)
        assertTrue(staleChannel.emptyScope)
    }

    @Test
    fun emptyStateFollowsDestinationKind() {
        assertEquals(
            VideoEmptyState.ChannelHistory,
            VideoNavigation.emptyState(VideoNavigation.channelDestination("UC-2")),
        )
        assertEquals(VideoEmptyState.Favorites, VideoNavigation.emptyState(VIDEO_DEST_FAVORITES))
        assertEquals(VideoEmptyState.View, VideoNavigation.emptyState(VIDEO_DEST_ALL))
        assertEquals(
            VideoEmptyState.View,
            VideoNavigation.emptyState(VideoNavigation.groupDestination("group-1")),
        )
    }

    @Test
    fun destinationPrefixesRoundTripCleanly() {
        val groupDest = VideoNavigation.groupDestination("group-tech")
        val channelDest = VideoNavigation.channelDestination("UC-abc123")
        assertEquals("group-tech", VideoNavigation.groupIdOf(groupDest))
        assertEquals(null, VideoNavigation.channelIdOf(groupDest))
        assertEquals("UC-abc123", VideoNavigation.channelIdOf(channelDest))
        assertEquals(null, VideoNavigation.groupIdOf(channelDest))
        assertEquals(null, VideoNavigation.groupIdOf(VIDEO_DEST_ALL))
        assertEquals(null, VideoNavigation.channelIdOf(VIDEO_DEST_FAVORITES))
    }
}
