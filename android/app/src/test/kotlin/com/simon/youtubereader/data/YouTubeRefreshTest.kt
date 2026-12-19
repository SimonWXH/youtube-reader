package com.simon.youtubereader.data

import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** Tests mirror the parity rules in core/refresh.go and core/core.go. */
class YouTubeRefreshTest {

    private fun video(id: String, publishedAt: String, duration: String = "PT10M") = YouTubeVideo(
        id = id,
        title = id,
        publishedAt = publishedAt,
        duration = duration,
    )

    @Test
    fun quotaMatchesCoreFormula() {
        assertEquals(0, YouTubeQuota.cost(0, 0, 0))
        assertEquals(11, YouTubeQuota.cost(3, 2, 1)) // 1 + 3*3 + 1
        assertEquals(0, YouTubeQuota.cost(-3, -2, -1))
    }

    @Test
    fun shortDetectionUsesDurationAndPortrait() {
        assertTrue(YouTubeClient.isShort("PT3M", 1920, 1080))
        assertTrue(!YouTubeClient.isShort("PT3M1S", 1920, 1080))
        assertTrue(YouTubeClient.isShort("PT10M", 1080, 1920))
        assertEquals(180, YouTubeClient.durationSeconds("PT3M"))
        assertEquals(null, YouTubeClient.durationSeconds("garbage"))
    }

    @Test
    fun retentionDropsUnparseableTimestampsAndAcceptsFractionalSeconds() {
        val now = 1_700_000_000_000L
        val recent = video("recent", "2023-11-14T22:00:00.123Z") // within 30h
        val old = video("old", "2023-11-01T10:00:00Z")
        val broken = video("broken", "not-a-date")
        val protectedVideo = video("protected", "2023-11-01T10:00:00Z")
        val backfilled = video("backfilled", "2023-11-01T10:00:00Z").copy(isBackfilled = true)

        val kept = applyRetention(
            listOf(recent, old, broken, protectedVideo, backfilled),
            protected = { it.id == "protected" },
            now = now,
        ).map { it.id }

        assertTrue("recent video kept", "recent" in kept)
        assertTrue("old unprotected dropped", "old" !in kept)
        assertTrue("unparseable dropped", "broken" !in kept)
        assertTrue("protected old kept", "protected" in kept)
        assertTrue("backfilled old kept", "backfilled" in kept)
    }

    @Test
    fun dedupeKeepsNewerPublishedAt() {
        val older = video("v1", "2023-11-10T10:00:00Z").copy(title = "old")
        val newer = video("v1", "2023-11-14T10:00:00Z").copy(title = "new")
        val result = dedupeVideos(listOf(older, newer))
        assertEquals(1, result.size)
        assertEquals("new", result[0].title)
    }

    @Test
    fun backfillKeepsRowsMissingFromHydration() = runBlocking {
        val channel = YouTubeChannel("UC-1", "Test channel", uploadsPlaylistId = "UU-1")
        val client = object : YouTubeClient("key", transport = object : YouTubeTransport {
            override fun get(url: String): String {
                return if ("/playlistItems?" in url || "playlistItems" in url) {
                    """{"items":[{"snippet":{"title":"v1","publishedAt":"2023-11-14T10:00:00Z","resourceId":{"videoId":"v1"}},"contentDetails":{"videoId":"v1"}}],"nextPageToken":"next"}"""
                } else {
                    """{"items":[]}""" // videos absent from videos.list must be kept unhydrated
                }
            }
        }) {}
        val (videos, next) = backfillChannel(client, channel, "")
        assertEquals("next", next)
        assertEquals(1, videos.size)
        assertEquals("v1", videos[0].id)
        assertTrue(videos[0].isBackfilled)
        assertTrue(!videos[0].isShort)
    }

    @Test
    fun refreshRecordsHydrationFailureAndKeepsListing() = runBlocking {
        val channel = YouTubeChannel("UC-1", "Test channel", uploadsPlaylistId = "UU-1")
        val client = object : YouTubeClient("key", transport = object : YouTubeTransport {
            override fun get(url: String): String {
                return if ("/playlistItems?" in url || "playlistItems" in url) {
                    """{"items":[{"snippet":{"title":"v1","publishedAt":"2023-11-14T10:00:00Z","resourceId":{"videoId":"v1"}},"contentDetails":{"videoId":"v1"}}]}"""
                } else {
                    """{"error":{"message":"videos.list unavailable"}}"""
                }
            }
        }) {}
        val (videos, failures) = refreshChannel(
            client, channel, emptySet(), emptySet(), emptySet(), emptySet(),
            now = 1_700_000_000_000L,
        )
        assertEquals(1, videos.size)
        assertEquals("v1", videos[0].id)
        assertEquals(1, failures.size)
        assertTrue(failures[0].message.contains("hydrate"))
    }

    @Test
    fun quotaPauseBlocksRefreshUntilElapsed() {
        val now = 1_700_000_000_000L
        assertTrue(isQuotaPaused(now, now + 1000L))
        assertTrue(!isQuotaPaused(now, now - 1000L))
        assertTrue(!isQuotaPaused(now, 0L))
    }

    @Test
    fun notificationPlanAnnouncesOnlyFreshEnabledVideos() {
        val v1 = video("v1", "2023-11-14T10:00:00Z").copy(channelId = "UC-1", channelTitle = "One")
        val v2 = video("v2", "2023-11-14T09:00:00Z").copy(channelId = "UC-1", channelTitle = "One")
        val v3 = video("v3", "2023-11-14T08:00:00Z").copy(channelId = "UC-2", channelTitle = "Two")

        val plans = planNotifications(
            videos = listOf(v1, v2, v3),
            existingIds = setOf("v3"),
            notifiedIds = setOf("v2"),
            readIds = emptySet(),
            enabledChannelIds = setOf("UC-1"),
        )
        assertEquals(1, plans.size)
        assertEquals("UC-1", plans[0].channelId)
        assertEquals(1, plans[0].count)
        assertEquals("v1", plans[0].newestTitle)
    }

    @Test
    fun announcedIdsExcludeReadAndDisabledChannelVideos() {
        val enabled = video("on", "2023-11-14T10:00:00Z").copy(channelId = "UC-1", channelTitle = "One")
        val disabled = video("off", "2023-11-14T10:00:00Z").copy(channelId = "UC-2", channelTitle = "Two")
        val read = video("read", "2023-11-14T10:00:00Z").copy(channelId = "UC-1", channelTitle = "One")
        val seen = video("seen", "2023-11-14T10:00:00Z").copy(channelId = "UC-1", channelTitle = "One")

        val ids = announcedVideoIds(
            videos = listOf(enabled, disabled, read, seen),
            existingIds = emptySet(),
            notifiedIds = setOf("seen"),
            readIds = setOf("read"),
            enabledChannelIds = setOf("UC-1"),
        )
        assertEquals(setOf("on"), ids)
    }

    @Test
    fun subscribedChannelDerivesUploadsPlaylistSoRefreshFetchesVideos() = runBlocking {
        val channel = subscribedChannelFor(ChannelInfo("UC123", "Test channel"), now = 1L)
        assertEquals("UU123", channel.uploadsPlaylistId)

        val client = object : YouTubeClient("key", transport = object : YouTubeTransport {
            override fun get(url: String): String =
                if ("/playlistItems?" in url) {
                    """{"items":[{"snippet":{"title":"v1","publishedAt":"2023-11-14T10:00:00Z","resourceId":{"videoId":"v1"}},"contentDetails":{"videoId":"v1"}}]}"""
                } else {
                    """{"items":[{"id":"v1","snippet":{"title":"v1","publishedAt":"2023-11-14T10:00:00Z","thumbnails":{"high":{"url":"https://i.ytimg.com/vi/v1/hqdefault.jpg"}}},"contentDetails":{"duration":"PT10M"}}]}"""
                }
        }) {}
        val (videos, failures) = refreshChannel(
            client, channel, emptySet(), emptySet(), emptySet(), emptySet(),
            now = 1_700_000_000_000L,
        )
        assertTrue("no failures expected: ${failures.map { it.message }}", failures.isEmpty())
        assertEquals(listOf("v1"), videos.map { it.id })
        assertEquals("https://i.ytimg.com/vi/v1/hqdefault.jpg", videos[0].thumbnailUrl)
    }

    @Test
    fun everySkippedRefreshHasItsOwnNoticeAndIsNeverSilent() {
        assertEquals(YouTubeRefreshNotice.NoApiKey, youTubeRefreshNotice(YouTubeRefreshOutcome(skipReason = YouTubeRefreshSkipReason.NoApiKey)))
        assertEquals(YouTubeRefreshNotice.QuotaPaused, youTubeRefreshNotice(YouTubeRefreshOutcome(skipReason = YouTubeRefreshSkipReason.QuotaPaused)))
        assertEquals(YouTubeRefreshNotice.SyncUnavailable, youTubeRefreshNotice(YouTubeRefreshOutcome(skipReason = YouTubeRefreshSkipReason.SyncUnavailable)))
        assertEquals(YouTubeRefreshNotice.NoChannels, youTubeRefreshNotice(YouTubeRefreshOutcome(skipReason = YouTubeRefreshSkipReason.NoChannels)))
        assertEquals(YouTubeRefreshNotice.Failed, youTubeRefreshNotice(YouTubeRefreshOutcome(errors = listOf("network"))))
        assertEquals(YouTubeRefreshNotice.Done, youTubeRefreshNotice(YouTubeRefreshOutcome()))
        assertTrue(YouTubeRefreshOutcome(skipReason = YouTubeRefreshSkipReason.NoApiKey).skipped)
    }

    @Test
    fun thumbnailFallbacksWalkDownTheAvailableSizes() {
        assertEquals(
            listOf(
                "https://i.ytimg.com/vi/abc/hqdefault.jpg",
                "https://i.ytimg.com/vi/abc/mqdefault.jpg",
                "https://i.ytimg.com/vi/abc/default.jpg",
            ),
            youTubeThumbnailFallbacks("abc"),
        )
        assertTrue(youTubeThumbnailFallbacks("").isEmpty())
    }

}
