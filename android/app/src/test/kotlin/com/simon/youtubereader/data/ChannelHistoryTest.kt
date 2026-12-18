package com.simon.youtubereader.data

import org.junit.Assert.assertEquals
import org.junit.Test

/** Channel history backfill: playlist derivation, saved cursor and cache retention. */
class ChannelHistoryTest {

    private fun item(id: String, publishedAt: String, backfilled: Boolean = false) = VideoItem(
        id = id,
        title = id,
        channelId = "UC-1",
        channelTitle = "One",
        thumbnailUrl = "",
        publishedAt = publishedAt,
        duration = "PT10M",
        description = "",
        isBackfilled = backfilled,
    )

    @Test
    fun uploadsPlaylistDerivesFromChannelId() {
        assertEquals("UUabc123", uploadsPlaylistId("UCabc123"))
        assertEquals("", uploadsPlaylistId("abc123"))
        assertEquals("", uploadsPlaylistId("UC"))
    }

    @Test
    fun historyStateRoundTripsAndMalformedFallsBackToStart() {
        val state = ChannelHistoryState(
            started = true,
            complete = false,
            nextPageToken = "CAoQAA",
        )

        assertEquals(state, decodeHistoryState(encodeHistoryState(state)))
        assertEquals(ChannelHistoryState(), decodeHistoryState(null))
        assertEquals(ChannelHistoryState(), decodeHistoryState("not json"))
    }

    @Test
    fun backfilledHistorySurvivesTheRecentWindowCap() {
        val recentOld = item("recent-old", "2026-11-10T10:00:00Z")
        val recentNew = item("recent-new", "2026-11-11T10:00:00Z")
        val history = item("hist", "2024-01-01T10:00:00Z", backfilled = true)

        val merged = mergeHistoryVideos(
            cached = listOf(recentOld, recentNew),
            fetched = listOf(history),
            maxVideos = 2,
        )

        assertEquals(
            listOf("recent-new", "recent-old", "hist"),
            merged.map { it.id },
        )
    }

    @Test
    fun backfilledPagesAreCappedKeepingTheNewestHistory() {
        val recent = item("recent", "2026-11-11T10:00:00Z")
        val history = listOf(
            item("h1", "2024-01-01T10:00:00Z", backfilled = true),
            item("h2", "2024-01-02T10:00:00Z", backfilled = true),
            item("h3", "2024-01-03T10:00:00Z", backfilled = true),
        )

        val capped = mergeHistoryVideos(cached = listOf(recent), fetched = history, maxVideos = 2)

        assertEquals(listOf("recent", "h3", "h2"), capped.map { it.id })
    }

    @Test
    fun refreshKeepsBackfilledRowsWhileReplacingTheRecentWindow() {
        val fresh = item("fresh", "2026-11-15T10:00:00Z")
        val backfilled = item("hist", "2024-01-01T10:00:00Z", backfilled = true)

        val merged = videosToCacheAfterRefresh(
            fetched = listOf(fresh),
            cached = listOf(backfilled),
            failedChannelIds = emptySet(),
            hasErrors = false,
        )!!

        assertEquals(setOf("fresh", "hist"), merged.map { it.id }.toSet())
    }
}
