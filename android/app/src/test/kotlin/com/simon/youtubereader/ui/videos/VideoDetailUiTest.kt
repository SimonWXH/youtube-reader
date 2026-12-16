package com.simon.youtubereader.ui.videos

import com.simon.youtubereader.data.VideoItem
import org.junit.Assert.assertEquals
import org.junit.Test

class VideoDetailUiTest {

    private fun video(id: String = "vid-1") = VideoItem(
        id = id,
        title = "A long video",
        channelId = "UC-1",
        channelTitle = "Channel One",
        thumbnailUrl = "https://example.com/v.jpg",
        publishedAt = "2023-11-14T10:00:00Z",
        duration = "PT12M",
        description = "Description",
    )

    @Test
    fun openingUsesTheStandardYouTubeWatchLink() {
        assertEquals("https://www.youtube.com/watch?v=vid-1", VideoDetailUi.watchUrl("vid-1"))
        assertEquals("https://www.youtube.com/watch?v=vid-1", VideoDetailUi.view(video(), false, false).watchUrl)
    }

    @Test
    fun anUnfavoritedVideoOffersFavoriteAndAReadVideoCannotBeMarkedAgain() {
        val view = VideoDetailUi.view(video(), isRead = true, isFavorite = false)

        assertEquals(VideoFavoriteAction.ADD, view.favoriteAction)
        assertEquals(false, view.canMarkRead)
    }

    @Test
    fun aFavoritedVideoOffersRemovalAndAnUnreadVideoCanBeMarked() {
        val view = VideoDetailUi.view(video(), isRead = false, isFavorite = true)

        assertEquals(VideoFavoriteAction.REMOVE, view.favoriteAction)
        assertEquals(true, view.canMarkRead)
    }
}
