package com.simon.youtubereader.data

import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import java.io.File

class YouTubeVideoStoreTest {

    private fun item(id: String, publishedAt: String) = VideoItem(
        id = id,
        title = id,
        channelId = "UC-1",
        channelTitle = "One",
        thumbnailUrl = "",
        publishedAt = publishedAt,
        duration = "PT10M",
        description = "",
    )

    @Test
    fun replaceDedupesCapsAndPersists() = runBlocking {
        val dir = kotlin.io.path.createTempDirectory("yt-store-test").toFile()
        val file = File(dir, "videos.json")
        val store = YouTubeVideoStore(file, maxVideos = 2)

        val result = store.replace(
            listOf(
                item("a", "2023-11-14T10:00:00Z"),
                item("a", "2023-11-15T10:00:00Z"),
                item("b", "2023-11-13T10:00:00Z"),
                item("c", "2023-11-12T10:00:00Z"),
            )
        )
        assertEquals(listOf("a", "b"), result.map { it.id })
        assertEquals("2023-11-15T10:00:00Z", result[0].publishedAt)
        assertEquals(result, YouTubeVideoStore(file, maxVideos = 2).load())
        dir.deleteRecursively()
        Unit
    }

    @Test
    fun totalFailureKeepsCacheAndPartialFailureKeepsFailedChannels() {
        val cachedA = item("a", "2023-11-14T10:00:00Z").copy(channelId = "UC-1")
        val cachedB = item("b", "2023-11-14T10:00:00Z").copy(channelId = "UC-2")
        val freshC = item("c", "2023-11-15T10:00:00Z").copy(channelId = "UC-3")

        // All channels failed: no videos fetched -> do not replace the cache.
        assertNull(videosToCacheAfterRefresh(emptyList(), listOf(cachedA, cachedB), setOf("UC-1", "UC-2"), true))
        // Partial failure: fresh videos plus cached videos of failed channels.
        val merged = videosToCacheAfterRefresh(listOf(freshC), listOf(cachedA, cachedB), setOf("UC-2"), true)!!
        assertEquals(listOf("c", "b"), merged.map { it.id })
        // No errors: cache is exactly the fresh list.
        assertEquals(listOf("c"), videosToCacheAfterRefresh(listOf(freshC), listOf(cachedA), emptySet(), false)!!.map { it.id })
    }
}
