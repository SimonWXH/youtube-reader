package com.simon.youtubereader.data

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class RssSyncContractTest {

    @Test
    fun phoneFeedIdMatchesTheMacHash() {
        val canonical = RssIdentity.canonicalUrl("https://EXAMPLE.COM/feed.xml/")
        assertEquals("feed:7a775db75c1d6d17", RssIdentity.feedId(canonical))
    }

    private fun oldFile() = """
        {"schemaVersion":1,"deviceID":"mac","updatedAt":1000,
         "groups":{},"channels":{},"readStates":{},"favorites":{},"unknown":{"keep":"me"}}
    """.trimIndent()

    @Test
    fun groupRecordsFollowTheSharedLastWriteWinsContract() {
        val file = SyncFile.parse(oldFile())
        val group = SyncedRssGroup(id = "rss-group-a", name = "Tech", feedIds = listOf("feed:1"), updatedAt = 2_000L)
        assertTrue(file.publishGroupRecord(group))
        assertFalse(file.publishGroupRecord(group.copy(name = "Older", updatedAt = 1_500L)))
        assertTrue(
            file.publishGroupRecord(
                group.copy(name = "Newer", feedIds = listOf("feed:1", "feed:2"), updatedAt = 2_500L),
            ),
        )
        val live = file.snapshot().rssGroups.single()
        assertEquals("Newer", live.name)
        assertEquals(listOf("feed:1", "feed:2"), live.feedIds)

        assertTrue(file.publishGroupRecord(group.copy(name = "Newer", updatedAt = 2_500L, deleted = true, deletedAt = 2_500L)))
        assertTrue(file.snapshot().rssGroups.isEmpty())
    }

    @Test
    fun pendingGroupWritesSurviveTheJournal() {
        val group = SyncedRssGroup(id = "rss-group-b", name = "Science", feedIds = listOf("feed:9"), updatedAt = 4_000L)
        val restored = PendingReads.fromJson(PendingReads().recordGroup(group).toJson())
        assertFalse(restored.isEmpty())
        val file = SyncFile.parse(oldFile())
        restored.applyTo(file, deviceId = "phone")
        assertEquals(listOf("Science"), file.snapshot().rssGroups.map { it.name })
    }

    @Test
    fun legacyFileReadsWithoutFavoritesAndWritesAnExplicitStar() {
        val file = SyncFile.parse(oldFile())
        assertTrue(file.snapshot().starredArticleIds.isEmpty())

        assertTrue(file.markArticleStarred("art-1", true, 2_000L))
        val star = JSONObject(file.toJson())
            .getJSONObject("rss").getJSONObject("favorites").getJSONObject("art-1")
        assertEquals("art-1", star.getString("articleId"))
        assertEquals(2_000L, star.getLong("favoritedAt"))
        assertEquals(2_000L, star.getLong("updatedAt"))
        assertFalse(star.has("deleted"))
        assertEquals(setOf("art-1"), file.snapshot().starredArticleIds)
        assertTrue(file.toJson().contains("\"unknown\""))

        val peer = SyncFile.parse(
            """
            {"schemaVersion":1,"deviceID":"peer","updatedAt":3000,
             "groups":{},"channels":{},"readStates":{},"favorites":{},
             "rss":{"schemaVersion":1,"deviceId":"peer","updatedAt":3000,"feeds":{},
               "readStates":{},"favorites":{"art-1":{"articleId":"art-1","favoritedAt":1000,"updatedAt":1000}}}}
            """.trimIndent()
        )
        file.mergeFrom(peer)
        assertEquals(2_000L, file.favoriteRecord("art-1")?.updatedAt)
        assertEquals(setOf("art-1"), file.snapshot().starredArticleIds)

        assertTrue(file.markArticleStarred("art-1", false, 3_000L))
        val tombstone = file.favoriteRecord("art-1")!!
        assertTrue(tombstone.deleted)
        assertEquals(3_000L, tombstone.deletedAt)
        assertTrue(file.snapshot().starredArticleIds.isEmpty())

        val stale = SyncFile.parse(
            """
            {"schemaVersion":1,"deviceID":"stale","updatedAt":1,
             "groups":{},"channels":{},"readStates":{},"favorites":{},
             "rss":{"schemaVersion":1,"deviceId":"stale","updatedAt":1,"feeds":{},
               "readStates":{},"favorites":{"art-1":{"articleId":"art-1","favoritedAt":1000,"updatedAt":2500}}}}
            """.trimIndent()
        )
        file.mergeFrom(stale)
        assertTrue(file.favoriteRecord("art-1")!!.deleted)
        assertTrue(file.snapshot().starredArticleIds.isEmpty())
    }

    @Test
    fun feedPublicationUnionsAndLetsTheNewerTombstoneWin() {
        val file = SyncFile.parse(oldFile())
        val added = SyncedFeedRecord(
            id = "feed:aaaaaaaaaaaaaaaa",
            title = "Phone Feed",
            feedUrl = "https://feeds.example.com/phone.xml",
            updatedAt = 5_000L,
        )
        assertTrue(file.publishFeedRecord(added))
        assertEquals(listOf(added), file.snapshot().feedRecords)
        assertEquals(added.id, file.snapshot().feeds.single().id)

        val peerLive = SyncFile.parse(
            """
            {"schemaVersion":1,"deviceID":"peer","updatedAt":6000,
             "groups":{},"channels":{},"readStates":{},"favorites":{},
             "rss":{"schemaVersion":1,"deviceId":"peer","updatedAt":6000,
               "feeds":{"feed:bbbbbbbbbbbbbbbb":{"id":"feed:bbbbbbbbbbbbbbbb","title":"Peer Feed","feedUrl":"https://feeds.example.com/peer.xml","updatedAt":4500}},
               "readStates":{}}}
            """.trimIndent()
        )
        file.mergeFrom(peerLive)
        assertEquals(
            listOf("feed:aaaaaaaaaaaaaaaa", "feed:bbbbbbbbbbbbbbbb"),
            file.snapshot().feedRecords.map { it.id },
        )

        val unsubscribe = SyncFile.parse(
            """
            {"schemaVersion":1,"deviceID":"peer","updatedAt":6000,
             "groups":{},"channels":{},"readStates":{},"favorites":{},
             "rss":{"schemaVersion":1,"deviceId":"peer","updatedAt":6000,
               "feeds":{"feed:aaaaaaaaaaaaaaaa":{"id":"feed:aaaaaaaaaaaaaaaa","title":"Phone Feed","feedUrl":"https://feeds.example.com/phone.xml","updatedAt":5000,"deleted":true,"deletedAt":5000}},
               "readStates":{}}}
            """.trimIndent()
        )
        file.mergeFrom(unsubscribe)
        val tombstone = file.snapshot().feedRecords.single { it.id == added.id }
        assertTrue(tombstone.deleted)
        assertEquals(5_000L, tombstone.updatedAt)
        assertEquals(5_000L, tombstone.deletedAt)
        assertEquals(1, file.snapshot().feeds.size)

        val stale = SyncFile.parse(
            """
            {"schemaVersion":1,"deviceID":"stale","updatedAt":1,
             "groups":{},"channels":{},"readStates":{},"favorites":{},
             "rss":{"schemaVersion":1,"deviceId":"stale","updatedAt":1,
               "feeds":{"feed:aaaaaaaaaaaaaaaa":{"id":"feed:aaaaaaaaaaaaaaaa","title":"Phone Feed","feedUrl":"https://feeds.example.com/phone.xml","updatedAt":4999}},
               "readStates":{}}}
            """.trimIndent()
        )
        file.mergeFrom(stale)
        assertFalse(file.publishFeedRecord(added))
        assertTrue(file.snapshot().feedRecords.single { it.id == added.id }.deleted)
        assertEquals(1, file.snapshot().feeds.size)
    }
}
