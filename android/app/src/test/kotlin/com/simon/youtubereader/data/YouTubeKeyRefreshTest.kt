package com.simon.youtubereader.data

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Entering a new YouTube API key should trigger one immediate refresh, never repeats. */
class YouTubeKeyRefreshTest {
    @Test
    fun blankKeysNeverTriggerRefresh() {
        assertFalse(YouTubeKeyRefresh.shouldRefresh("", ""))
        assertFalse(YouTubeKeyRefresh.shouldRefresh("old-key", "   "))
    }

    @Test
    fun aDifferentNonBlankKeyTriggersRefreshOnce() {
        assertTrue(YouTubeKeyRefresh.shouldRefresh("", "new-key"))
        assertTrue(YouTubeKeyRefresh.shouldRefresh("old-key", " new-key "))
        assertFalse(YouTubeKeyRefresh.shouldRefresh("new-key", "new-key"))
    }
}
