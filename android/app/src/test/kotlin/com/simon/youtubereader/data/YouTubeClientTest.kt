package com.simon.youtubereader.data

import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Test

class YouTubeClientTest {

    @Test
    fun playlistItemsPrefersApiThumbnailsAndFallsBackToHqdefault() = runBlocking {
        val client = YouTubeClient("key", transport = object : YouTubeTransport {
            override fun get(url: String): String = """{"items":[
                {"snippet":{"title":"v1","publishedAt":"2023-11-14T10:00:00Z","thumbnails":{"high":{"url":"https://example.com/high.jpg"}},"resourceId":{"videoId":"v1"}},"contentDetails":{"videoId":"v1"}},
                {"snippet":{"title":"v2","publishedAt":"2023-11-14T10:00:00Z","resourceId":{"videoId":"v2"}},"contentDetails":{"videoId":"v2"}}
            ]}"""
        })
        val page = client.playlistItems("UU123")
        assertEquals("https://example.com/high.jpg", page.videos[0].thumbnailUrl)
        assertEquals("https://i.ytimg.com/vi/v2/hqdefault.jpg", page.videos[1].thumbnailUrl)
    }
}
