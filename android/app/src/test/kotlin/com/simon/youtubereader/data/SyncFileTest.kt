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
          "feed:a1b2c3d4e5f60718": {
            "id": "feed:a1b2c3d4e5f60718", "title": "Example Feed", "customTitle": "My Feed",
            "feedUrl": "https://example.com/feed.xml", "updatedAt": 1600000000000
          }
        },
        "readStates": {
          "art:feed:a1b2c3d4e5f60718:9f8e7d6c5b4a3210": {
            "macbook01": {"read": true, "updatedAt": 1699500000000}
          },
          "art:feed:a1b2c3d4e5f60718:7a6b5c4d3e2f1a0b": {
            "macbook01": {"read": false, "updatedAt": 1699500000000}
          }
        },
        "unknownRssSection": {"keep": "me", "nested": [1, 2, 3]}
      },
      "unknownTopSection": {"arbitrary": true, "value": 42}
    }
    """.trimIndent()

    @Test
    fun readHistoryIsOrderedByTheNewestReadAcrossDevices() {
        val file = SyncFile.parse(
            """
            {"schemaVersion":1,"deviceID":"mac","updatedAt":5000,
             "groups":{},"channels":{},"readStates":{},"favorites":{},
             "rss":{"schemaVersion":1,"deviceId":"mac","updatedAt":5000,"feeds":{},"readStates":{
               "art:feed:a1b2c3d4e5f60718:bbbbbbbbbbbbbbbb":{"mac":{"read":true,"updatedAt":1000}},
               "art:feed:a1b2c3d4e5f60718:cccccccccccccccc":{"mac":{"read":true,"updatedAt":500},"android":{"read":true,"updatedAt":4000}},
               "art:feed:a1b2c3d4e5f60718:aaaaaaaaaaaaaaaa":{"mac":{"read":true,"updatedAt":2000}}
             }}}
            """.trimIndent()
        )

        assertEquals(
            listOf(
                "art:feed:a1b2c3d4e5f60718:cccccccccccccccc",
                "art:feed:a1b2c3d4e5f60718:aaaaaaaaaaaaaaaa",
                "art:feed:a1b2c3d4e5f60718:bbbbbbbbbbbbbbbb",
            ),
            file.snapshot().articles.map { it.id },
        )
    }

    @Test
    fun readHistoryTiesBreakOnTheArticleId() {
        fun article(hash: String) =
            "\"art:feed:a1b2c3d4e5f60718:$hash\":{\"mac\":{\"read\":true,\"updatedAt\":7000}}"
        val file = SyncFile.parse(
            """
            {"schemaVersion":1,"deviceID":"mac","updatedAt":7000,
             "groups":{},"channels":{},"readStates":{},"favorites":{},
             "rss":{"schemaVersion":1,"deviceId":"mac","updatedAt":7000,"feeds":{},"readStates":{
               ${article("2222222222222222")},${article("1111111111111111")}
             }}}
            """.trimIndent()
        )

        assertEquals(
            listOf(
                "art:feed:a1b2c3d4e5f60718:1111111111111111",
                "art:feed:a1b2c3d4e5f60718:2222222222222222",
            ),
            file.snapshot().articles.map { it.id },
        )
    }

    @Test
    fun parsesVideosFiltersShortsAndResolvesChannels() {
        val snapshot = SyncFile.parse(fixture).snapshot()
        assertEquals(1, snapshot.videos.size)
        val video = snapshot.videos.single()
        assertEquals("vid-read", video.id)
        assertEquals("A long video", video.title)
        assertEquals("Channel One", video.channelTitle)
        assertEquals("https://i.ytimg.com/vi/vid-read/hqdefault.jpg", video.thumbnailUrl)
    }

    @Test
    fun readsVideoAndArticleReadVectorsByStableId() {
        val snapshot = SyncFile.parse(fixture).snapshot()
        assertEquals(setOf("vid-read"), snapshot.readVideoIds)
        assertEquals(setOf("art:feed:a1b2c3d4e5f60718:9f8e7d6c5b4a3210"), snapshot.readArticleIds)
    }

    @Test
    fun articleListDerivesSourceFromRssFeeds() {
        val articles = SyncFile.parse(fixture).snapshot().articles
        assertEquals(2, articles.size)
        val article = articles.first { it.id == "art:feed:a1b2c3d4e5f60718:9f8e7d6c5b4a3210" }
        assertEquals("My Feed", article.sourceTitle)
    }

    @Test
    fun preservesUnknownSectionsAcrossMarkAndSerialize() {
        val file = SyncFile.parse(fixture)
        file.markArticleRead("art:feed:a1b2c3d4e5f60718:7a6b5c4d3e2f1a0b", "android01", 1700000001000L)
        val reparsed = SyncFile.parse(file.toJson())

        // Unknown fields survive untouched.
        assertTrue(reparsed.toJson().contains("\"unknownTopSection\""))
        assertTrue(reparsed.toJson().contains("\"unknownRssSection\""))
        assertTrue(reparsed.toJson().contains("\"keep\":\"me\""))
        assertTrue(reparsed.toJson().contains("\"feeds\""))
        // The existing read survives and the new read joins it; this writer's id stays local.
        assertEquals(
            setOf("art:feed:a1b2c3d4e5f60718:9f8e7d6c5b4a3210", "art:feed:a1b2c3d4e5f60718:7a6b5c4d3e2f1a0b"),
            reparsed.snapshot().readArticleIds,
        )
        assertEquals("macbook01", org.json.JSONObject(reparsed.toJson()).getString("deviceID"))
    }

    @Test
    fun markArticleWritesOnlyReadAndUpdatedAt() {
        val file = SyncFile.parse(fixture)
        file.markArticleRead("art:feed:a1b2c3d4e5f60718:7a6b5c4d3e2f1a0b", "android01", 1700000001000L)
        val record = org.json.JSONObject(file.toJson())
            .getJSONObject("rss").getJSONObject("readStates")
            .getJSONObject("art:feed:a1b2c3d4e5f60718:7a6b5c4d3e2f1a0b").getJSONObject("android01")
        assertTrue(record.getBoolean("read"))
        assertEquals(1700000001000L, record.getLong("updatedAt"))
        assertEquals(2, record.keys().asSequence().count()) // no articleId/deviceId keys
    }

    @Test
    fun feedRecordsCarryTheSiteUrlUsedToResolveArticleLinks() {
        val file = SyncFile.parse(
            """
            {"schemaVersion":1,"deviceID":"mac","updatedAt":1000,
             "groups":{},"channels":{},"readStates":{},"favorites":{},
             "rss":{"schemaVersion":1,"deviceId":"mac","updatedAt":1000,
               "feeds":{
                 "feed:1":{"id":"feed:1","title":"Blog","feedUrl":"https://example.com/feed.xml","siteUrl":"https://example.com/blog/","updatedAt":1000},
                 "feed:2":{"id":"feed:2","title":"Bare","feedUrl":"https://bare.example.com/rss","updatedAt":1000}},
               "readStates":{}}}
            """.trimIndent(),
        )

        val feeds = file.snapshot().feeds.associateBy { it.id }
        assertEquals("https://example.com/blog/", feeds.getValue("feed:1").siteUrl)
        assertEquals("", feeds.getValue("feed:2").siteUrl)
    }

    @Test
    fun absentRssSectionLoadsEmptyAndCanBeCreated() {
        val oldFile = """
            {"schemaVersion":1,"deviceID":"macbook01","updatedAt":1000,"groups":{},
             "channels":{},"readStates":{},"favorites":{}}
        """.trimIndent()
        val file = SyncFile.parse(oldFile)
        assertTrue(file.snapshot().articles.isEmpty())
        assertTrue(file.snapshot().readArticleIds.isEmpty())

        file.markArticleRead("art:fresh:1", "android01", 2000L)
        file.prepareForWrite("android01", 3000L)
        val reparsed = SyncFile.parse(file.toJson())
        assertEquals(setOf("art:fresh:1"), reparsed.snapshot().readArticleIds)
        assertEquals("android01", org.json.JSONObject(reparsed.toJson()).getString("deviceID"))
        assertEquals("android01", org.json.JSONObject(reparsed.toJson()).getJSONObject("rss").getString("deviceId"))
    }

    @Test
    fun mergeKeepsEveryRecordsFileLikeTheMac() {
        val main = SyncFile.parse(
            """
            {"schemaVersion":1,"deviceID":"android","updatedAt":1000,
             "groups":{},"readStates":{},
             "channels":{"UC-1":{"id":"UC-1","title":"Main title","updatedAt":900}},
             "favorites":{"vid-main":{"videoID":"vid-main","favoritedAt":900,
               "video":{"id":"vid-main","channelID":"UC-1","channelTitle":"","title":"Main video"},
               "updatedAt":900}},
             "rss":{"schemaVersion":1,"deviceId":"android","updatedAt":1000,"feeds":{},"readStates":{}}}
            """.trimIndent()
        )
        val conflict = SyncFile.parse(
            """
            {"schemaVersion":1,"deviceID":"mac","updatedAt":500,
             "groups":{"group-1":{"id":"group-1","name":"Tech","updatedAt":400}},
             "channels":{"UC-1":{"id":"UC-1","title":"Stale title","updatedAt":100},
                         "UC-2":{"id":"UC-2","title":"Second channel","updatedAt":400}},
             "readStates":{},
             "favorites":{"vid-other":{"videoID":"vid-other","favoritedAt":400,
               "video":{"id":"vid-other","channelID":"UC-2","channelTitle":"","title":"Another video"},
               "updatedAt":400}},
             "rss":{"schemaVersion":1,"deviceId":"mac","updatedAt":500,
                    "feeds":{"feed:a1b2c3d4e5f60718":{"id":"feed:a1b2c3d4e5f60718","title":"Example","updatedAt":400}},
                    "readStates":{"art:feed:a1b2c3d4e5f60718:9f8e7d6c5b4a3210":{"mac":{"read":true,"updatedAt":300}}}}}
            """.trimIndent()
        )

        main.mergeFrom(conflict)
        val snapshot = main.snapshot()

        // LWW by updatedAt: the newer channel record stays, the extra channel arrives.
        assertEquals(listOf("vid-main", "vid-other"), snapshot.videos.map { it.id }.sorted())
        assertEquals("Main title", snapshot.videos.first { it.id == "vid-main" }.channelTitle)
        assertEquals("Second channel", snapshot.videos.first { it.id == "vid-other" }.channelTitle)
        // The conflict copy's feed and read record survive, so the feed name resolves.
        assertEquals("Example", snapshot.articles.single().sourceTitle)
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
                    "readStates":{"art:feed:a1b2c3d4e5f60718:7a6b5c4d3e2f1a0b":{"other":{"read":true,"updatedAt":1799000000000}}}}}
            """.trimIndent()
        )
        local.mergeFrom(newer)
        assertTrue("vid-unread" in local.snapshot().readVideoIds)
        assertTrue("art:feed:a1b2c3d4e5f60718:7a6b5c4d3e2f1a0b" in local.snapshot().readArticleIds)

        // A stale file with read:false must not take a read back.
        val stale = SyncFile.parse(
            """
            {"schemaVersion":1,"deviceID":"old","updatedAt":1,
             "readStates":{"vid-read":{"old":{"videoID":"vid-read","deviceID":"old","read":false,"updatedAt":1}}},
             "favorites":{},"channels":{},"groups":{}}
            """.trimIndent()
        )
        local.mergeFrom(stale)
        assertTrue("vid-read" in local.snapshot().readVideoIds)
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

    @Test
    fun snapshotPublishesChannelsGroupsAndFavoritesForNavigation() {
        val snapshot = SyncFile.parse(fixture).snapshot()

        assertEquals(listOf("UC-1"), snapshot.channels.map { it.id })
        assertEquals("Channel One", snapshot.channels.single().title)
        assertEquals("https://example.com/a.png", snapshot.channels.single().avatarUrl)
        assertEquals(listOf("group-1"), snapshot.channels.single().groupIds.toList())
        assertEquals("Tech", snapshot.groups.single().name)
        assertEquals(listOf("UC-1"), snapshot.groups.single().channelIds)
        assertEquals(setOf("vid-read", "short-1"), snapshot.favoriteVideoIds)
    }

    @Test
    fun setFavoriteWritesTheMacRecordAndUnfavoriteRemovesIt() {
        val file = SyncFile.parse(fixture)
        val added = VideoItem(
            id = "vid-new",
            title = "New video",
            channelId = "UC-1",
            channelTitle = "Channel One",
            thumbnailUrl = "https://example.com/new.jpg",
            publishedAt = "2023-11-16T10:00:00Z",
            duration = "PT8M",
            description = "A new video",
        )

        file.setVideoFavorite(added, favorite = true, now = 1_700_000_100_000L)
        val record = org.json.JSONObject(file.toJson()).getJSONObject("favorites").getJSONObject("vid-new")
        assertEquals("vid-new", record.getString("videoID"))
        assertEquals(1_700_000_100_000L, record.getLong("favoritedAt"))
        assertEquals(1_700_000_100_000L, record.getLong("updatedAt"))
        val embedded = record.getJSONObject("video")
        assertEquals("New video", embedded.getString("title"))
        assertEquals("UC-1", embedded.getString("channelID"))
        assertFalse(embedded.getBoolean("isShort"))
        assertTrue("vid-new" in SyncFile.parse(file.toJson()).snapshot().favoriteVideoIds)

        file.setVideoFavorite(added.copy(title = "Renamed"), favorite = true, now = 1_700_000_200_000L)
        val again = org.json.JSONObject(file.toJson()).getJSONObject("favorites").getJSONObject("vid-new")
        assertEquals(1_700_000_100_000L, again.getLong("favoritedAt"))
        assertEquals("Renamed", again.getJSONObject("video").getString("title"))

        file.setVideoFavorite(added, favorite = false, now = 1_700_000_300_000L)
        assertFalse(org.json.JSONObject(file.toJson()).getJSONObject("favorites").has("vid-new"))
        assertFalse("vid-new" in SyncFile.parse(file.toJson()).snapshot().favoriteVideoIds)
        assertTrue(org.json.JSONObject(file.toJson()).has("unknownTopSection"))
    }

    @Test
    fun aNewerFavoriteWinsAMerge() {
        val newer = SyncFile.parse(
            """
            {"schemaVersion":1,"deviceID":"android","updatedAt":2000,"groups":{},"channels":{},
             "readStates":{},"favorites":{"v":{"videoID":"v","favoritedAt":1500,
               "video":{"id":"v","channelID":"UC-1","title":"Newest title"},"updatedAt":1900}}}
            """.trimIndent(),
        )
        val older = SyncFile.parse(
            """
            {"schemaVersion":1,"deviceID":"mac","updatedAt":1000,"groups":{},"channels":{},
             "readStates":{},"favorites":{"v":{"videoID":"v","favoritedAt":900,
               "video":{"id":"v","channelID":"UC-1","title":"Stale title"},"updatedAt":800}}}
            """.trimIndent(),
        )

        newer.mergeFrom(older)

        assertEquals("Newest title", newer.snapshot().videos.single().title)
    }
}
