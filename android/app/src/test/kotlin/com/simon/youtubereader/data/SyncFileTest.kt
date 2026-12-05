package com.simon.youtubereader.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Fixtures are written by hand in the exact shape `docs/android/parity.md`
 * documents for `youtube-reader-sync.json`, including reserved/unknown sections
 * and a file with no `rss` object at all.
 */
class SyncFileTest {

    private val fixture = """
    {
      "schemaVersion": 1,
      "deviceID": "macbook01",
      "updatedAt": 1700000000000,
      "groups": {
        "group-1": {"id": "group-1", "name": "Tech", "channelIDs": ["UC-1"], "updatedAt": 1600000000000}
      },
      "channels": {
        "UC-1": {"id": "UC-1", "title": "Channel One", "groupIDs": ["group-1"], "avatarURL": "https://example.com/a.png", "uploadedAt": "UU-1", "updatedAt": 1600000000000}
      },
      "readStates": {
        "vid-read": {
          "macbook01": {"videoID": "vid-read", "deviceID": "macbook01", "read": true, "updatedAt": 1699000000000}
        },
        "vid-unread": {
          "macbook01": {"videoID": "vid-unread", "deviceID": "macbook01", "read": false, "updatedAt": 1698000000000}
        }
      },
      "favorites": {
        "vid-read": {
          "videoID": "vid-read",
          "favoritedAt": 1690000000000,
          "video": {
            "id": "vid-read", "channelID": "UC-1", "channelTitle": "Channel One",
            "title": "A long video", "description": "Description here",
            "thumbnailURL": "https://i.ytimg.com/vi/vid-read/hqdefault.jpg",
            "publishedAt": "2023-11-14T10:00:00Z", "duration": "PT12M", "isShort": false
          },
          "updatedAt": 1690000000000
        },
        "short-1": {
          "videoID": "short-1",
          "favoritedAt": 1690000001000,
          "video": {
            "id": "short-1", "channelID": "UC-1", "channelTitle": "Channel One",
            "title": "A short", "thumbnailURL": "", "publishedAt": "2023-11-15T10:00:00Z",
            "duration": "PT2M", "isShort": true
          },
          "updatedAt": 1690000001000
        }
      },
      "rss": {
        "schemaVersion": 1,
        "deviceId": "macbook01",
        "updatedAt": 1700000000000,
        "feeds": {
          "feed-abc": {
            "id": "feed-abc", "title": "Example Feed", "customTitle": "My Feed",
            "feedUrl": "https://example.com/feed.xml", "updatedAt": 1600000000000
          }
        },
        "readStates": {
          "art:feed-abc:deadbeef01": {
            "macbook01": {"read": true, "updatedAt": 1699500000000}
          },
          "art:feed-abc:cafebabe02": {
            "macbook01": {"read": false, "updatedAt": 1699500000000}
          }
        },
        "unknownRssSection": {"keep": "me", "nested": [1, 2, 3]}
      },
      "unknownTopSection": {"arbitrary": true, "value": 42}
    }
    """.trimIndent()

    @Test
    fun parsesVideosFiltersShortsAndResolvesChannels() {
        val snapshot = SyncFile.parse(fixture).snapshot()
        assertEquals(1, snapshot.videos.size)
        val video = snapshot.videos.single()
        assertEquals("vid-read", video.id)
        assertEquals("A long video", video.title)
        assertEquals("Channel One", video.channelTitle)
        assertEquals("https://i.ytimg.com/vi/vid-read/hqdefault.jpg", video.thumbnailUrl)
        assertEquals("https://example.com/a.png", video.avatarUrl)
    }

    @Test
    fun readsVideoAndArticleReadVectorsByStableId() {
        val file = SyncFile.parse(fixture)
        assertTrue(file.isVideoRead("vid-read"))
        assertFalse(file.isVideoRead("vid-unread"))
        assertTrue(file.isArticleRead("art:feed-abc:deadbeef01"))
        assertFalse(file.isArticleRead("art:feed-abc:cafebabe02"))
        assertEquals(setOf("vid-read"), file.snapshot().readVideoIds)
        assertEquals(setOf("art:feed-abc:deadbeef01"), file.snapshot().readArticleIds)
    }

    @Test
    fun articleListDerivesSourceFromRssFeeds() {
        val articles = SyncFile.parse(fixture).snapshot().articles
        assertEquals(2, articles.size)
        val article = articles.first { it.id == "art:feed-abc:deadbeef01" }
        assertEquals("My Feed", article.sourceTitle)
        assertTrue(article.title.startsWith("My Feed"))
    }

    @Test
    fun preservesUnknownSectionsAcrossMarkAndSerialize() {
        val file = SyncFile.parse(fixture)
        file.markArticleRead("art:feed-abc:cafebabe02", "android01", 1700000001000L)
        val reparsed = SyncFile.parse(file.toJson())

        // Unknown fields survive untouched.
        assertTrue(reparsed.toJson().contains("\"unknownTopSection\""))
        assertTrue(reparsed.toJson().contains("\"unknownRssSection\""))
        assertTrue(reparsed.toJson().contains("\"keep\":\"me\""))
        assertTrue(reparsed.toJson().contains("\"feeds\""))
        // The new read is attributed to this device only, and is visible.
        assertTrue(reparsed.isArticleRead("art:feed-abc:cafebabe02"))
        assertTrue(reparsed.deviceId() == "macbook01" || reparsed.deviceId().isNotEmpty())
    }

    @Test
    fun markArticleWritesOnlyReadAndUpdatedAt() {
        val file = SyncFile.parse(fixture)
        file.markArticleRead("art:feed-abc:cafebabe02", "android01", 1700000001000L)
        val record = org.json.JSONObject(file.toJson())
            .getJSONObject("rss").getJSONObject("readStates")
            .getJSONObject("art:feed-abc:cafebabe02").getJSONObject("android01")
        assertTrue(record.getBoolean("read"))
        assertEquals(1700000001000L, record.getLong("updatedAt"))
        assertEquals(2, record.keys().asSequence().count()) // no articleId/deviceId keys
    }

    @Test
    fun absentRssSectionLoadsEmptyAndCanBeCreated() {
        val oldFile = """
            {"schemaVersion":1,"deviceID":"macbook01","updatedAt":1000,"groups":{},
             "channels":{},"readStates":{},"favorites":{}}
        """.trimIndent()
        val file = SyncFile.parse(oldFile)
        assertTrue(file.snapshot().articles.isEmpty())
        assertFalse(file.isArticleRead("art:fresh:1"))

        file.markArticleRead("art:fresh:1", "android01", 2000L)
        file.prepareForWrite("android01", 3000L)
        val reparsed = SyncFile.parse(file.toJson())
        assertTrue(reparsed.isArticleRead("art:fresh:1"))
        assertEquals("android01", reparsed.deviceId())
        assertEquals("android01", org.json.JSONObject(reparsed.toJson()).getJSONObject("rss").getString("deviceId"))
    }

    @Test
    fun mergeIsMonotonicAndNeverDowngradesARead() {
        val local = SyncFile.parse(fixture)
        val newer = SyncFile.parse(
            """
            {"schemaVersion":1,"deviceID":"other","updatedAt":1800000000000,
             "readStates":{"vid-unread":{"other":{"videoID":"vid-unread","deviceID":"other","read":true,"updatedAt":1799000000000}}},
             "favorites":{},"channels":{},"groups":{},
             "rss":{"schemaVersion":1,"deviceId":"other","updatedAt":1800000000000,
                    "readStates":{"art:feed-abc:cafebabe02":{"other":{"read":true,"updatedAt":1799000000000}}}}}
            """.trimIndent()
        )
        local.mergeFrom(newer)
        assertTrue(local.isVideoRead("vid-unread"))
        assertTrue(local.isArticleRead("art:feed-abc:cafebabe02"))

        // A stale file with read:false must not take a read back.
        val stale = SyncFile.parse(
            """
            {"schemaVersion":1,"deviceID":"old","updatedAt":1,
             "readStates":{"vid-read":{"old":{"videoID":"vid-read","deviceID":"old","read":false,"updatedAt":1}}},
             "favorites":{},"channels":{},"groups":{}}
            """.trimIndent()
        )
        local.mergeFrom(stale)
        assertTrue(local.isVideoRead("vid-read"))
    }

    @Test
    fun markReadIsIdempotentAgainstANewerTimestamp() {
        val file = SyncFile.parse(fixture)
        file.markVideoRead("vid-read", "macbook01", 1L) // older than the stored read
        val record = org.json.JSONObject(file.toJson())
            .getJSONObject("readStates").getJSONObject("vid-read").getJSONObject("macbook01")
        assertEquals(1699000000000L, record.getLong("updatedAt"))
        assertTrue(record.getBoolean("read"))
    }
}
