package com.simon.youtubereader.data

/** A YouTube channel as the Data API describes it. */
data class YouTubeChannel(
    val id: String,
    val title: String,
    val avatarUrl: String = "",
    val uploadsPlaylistId: String = "",
    val updatedAt: Long = 0L,
)

/** A video from an uploads playlist, before duration hydration. */
data class YouTubeVideo(
    val id: String,
    val title: String,
    val description: String = "",
    val publishedAt: String = "",
    val channelId: String = "",
    val channelTitle: String = "",
    val thumbnailUrl: String = "",
    val avatarUrl: String = "",
    val duration: String = "",
    val width: Int = 0,
    val height: Int = 0,
    val isShort: Boolean = false,
    val isBackfilled: Boolean = false,
)

/** One page of an uploads playlist. */
data class PlaylistPage(
    val videos: List<YouTubeVideo>,
    val nextPageToken: String = "",
)

/** Quota cost estimate for a refresh, mirroring core.RefreshQuota. */
object YouTubeQuota {
    fun cost(channelCount: Int, pagesPerChannel: Int, hydrationRequests: Int): Int {
        val c = channelCount.coerceAtLeast(0)
        val p = pagesPerChannel.coerceAtLeast(0)
        val h = hydrationRequests.coerceAtLeast(0)
        return (c + 49) / 50 + c * (1 + p) + h
    }
}
