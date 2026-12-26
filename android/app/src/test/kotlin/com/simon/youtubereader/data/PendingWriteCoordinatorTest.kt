package com.simon.youtubereader.data

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Fixtures use the `youtube-reader-sync.json` shape documented in
 * `docs/android/parity.md` §9. The fakes fail at the same seams a SAF provider
 * fails at: enumeration, read, quarantine rename and the final write.
 */
class PendingWriteCoordinatorTest {

    private val main = SyncFile.SYNC_FILE_NAME
    private val conflict = "$main.sync-conflict-20260101-120000-abc123"
    private val article = "art:feed:a1b2c3d4e5f60718:9f8e7d6c5b4a3210"
    private val device = "android-test01"
    private val now = 1_700_000_000_000L

    private val oneFavorite = """
        {"schemaVersion":1,"deviceID":"mac","updatedAt":1000,
         "groups":{},"channels":{"UC-1":{"id":"UC-1","title":"Channel","updatedAt":900}},
         "readStates":{},
         "favorites":{"vid-1":{"videoID":"vid-1","favoritedAt":900,
           "video":{"id":"vid-1","channelID":"UC-1","channelTitle":"Channel","title":"A long video",
             "thumbnailURL":"https://example.com/v.jpg","publishedAt":"2023-01-01T00:00:00Z",
             "duration":"PT12M","isShort":false},"updatedAt":900}},
         "rss":{"schemaVersion":1,"deviceId":"mac","updatedAt":1000,"feeds":{},"readStates":{}},
         "unknownTopSection":{"keep":"me"}}
    """.trimIndent()

    private class FakeAccess : SyncFileAccess {
        var documents: List<SyncTreeDocument>? = emptyList()
        var enumerateFails = false
        val texts = mutableMapOf<String, String?>()
        var writeSucceeds = true
        var quarantineSucceeds = true
        val quarantined = mutableListOf<Pair<String, String>>()
        val deleted = mutableListOf<String>()
        var written: String? = null
        var writeCount = 0

        override fun documents(): List<SyncTreeDocument>? =
            if (enumerateFails) null else documents

        override fun read(document: SyncTreeDocument): String? = texts[document.name]

        override fun writeMain(main: SyncTreeDocument?, text: String): Boolean {
            if (!writeSucceeds) return false
            writeCount++
            written = text
            // A staged rename replaces the main document, so later cycles see it.
            if (documents?.any { it.name == SyncFile.SYNC_FILE_NAME } != true) {
                documents = (documents ?: emptyList()) +
                    SyncTreeDocument(SyncFile.SYNC_FILE_NAME, "content://tree/main")
            }
            texts[SyncFile.SYNC_FILE_NAME] = text
            return true
        }

        override fun quarantine(document: SyncTreeDocument, name: String): Boolean {
            if (!quarantineSucceeds) return false
            quarantined += document.name to name
            return true
        }

        override fun delete(document: SyncTreeDocument): Boolean {
            deleted += document.name
            documents = documents?.filterNot { it.name == document.name }
            return true
        }
    }

    private class FakeStore : PendingStore {
        var pending = PendingReads()
        override fun load(): PendingReads = pending
        override fun save(pending: PendingReads) { this.pending = pending }
        override fun clear() { pending = PendingReads() }
    }

    private fun coordinator(access: FakeAccess, store: FakeStore) = PendingWriteCoordinator(
        access = access,
        store = store,
        deviceId = device,
        now = { now },
    )

    private fun mainDocument() = SyncTreeDocument(main, "content://tree/main")

    @Test
    fun failedWriteKeepsTheReadAndTheNextWriteReMergesTheFile() {
        val access = FakeAccess().apply {
            documents = listOf(mainDocument())
            texts[main] = oneFavorite
            writeSucceeds = false
        }
        val store = FakeStore()
        val subject = coordinator(access, store)

        val failed = subject.mark(videoId = "vid-1", articleId = null)

        assertTrue(failed.isFailure)
        assertEquals("Could not write the sync file", failed.exceptionOrNull()?.message)
        assertEquals(mapOf("vid-1" to now), store.pending.videos)
        assertNull(access.written)
        assertTrue(SyncFile.parse(access.texts.getValue(main)!!).snapshot().readVideoIds.isEmpty())

        // Another device wrote a read while our write was failing.
        access.texts[main] = oneFavorite.replace(
            "\"readStates\":{}",
            "\"readStates\":{\"vid-peer\":{\"mac\":{\"videoID\":\"vid-peer\",\"deviceID\":\"mac\",\"read\":true,\"updatedAt\":1500}}}",
        )
        access.writeSucceeds = true

        val retried = subject.write()

        assertTrue(retried.isSuccess)
        assertTrue(store.pending.isEmpty())
        val merged = SyncFile.parse(access.written!!).snapshot()
        assertEquals(setOf("vid-1", "vid-peer"), merged.readVideoIds)
        assertEquals(listOf("vid-1"), merged.videos.map { it.id })
        assertTrue(access.written!!.contains("\"unknownTopSection\""))
    }

    @Test
    fun revokedPermissionKeepsVideoAndArticleReadsUntilAccessReturns() {
        val access = FakeAccess().apply { enumerateFails = true }
        val store = FakeStore()
        val subject = coordinator(access, store)

        assertTrue(subject.mark(videoId = "vid-1", articleId = null).isFailure)
        assertTrue(subject.mark(videoId = null, articleId = article).isFailure)
        assertEquals(mapOf("vid-1" to now), store.pending.videos)
        assertEquals(mapOf(article to now), store.pending.articles)

        access.enumerateFails = false
        access.documents = listOf(mainDocument())
        access.texts[main] = oneFavorite

        assertTrue(subject.write().isSuccess)
        assertTrue(store.pending.isEmpty())
        val written = SyncFile.parse(access.written!!).snapshot()
        assertEquals(setOf("vid-1"), written.readVideoIds)
        assertEquals(setOf(article), written.readArticleIds)
    }

    @Test
    fun unreadableMainKeepsTheJournalAndBlocksTheWrite() {
        val access = FakeAccess().apply {
            documents = listOf(mainDocument())
            texts[main] = null
        }
        val store = FakeStore()
        val subject = coordinator(access, store)

        val failed = subject.mark(videoId = "vid-1", articleId = null)

        assertTrue(failed.isFailure)
        assertTrue(failed.exceptionOrNull() is SyncFileUnreadableException)
        assertEquals(mapOf("vid-1" to now), store.pending.videos)
        assertNull(access.written)

        access.texts[main] = oneFavorite
        assertTrue(subject.write().isSuccess)
        assertTrue(store.pending.isEmpty())
    }

    @Test
    fun failedQuarantineKeepsTheJournalAndCleanupWaitsForTheConfirmedWrite() {
        val access = FakeAccess().apply {
            documents = listOf(mainDocument(), SyncTreeDocument(conflict, "content://tree/conflict"))
            texts[main] = "truncated"
            texts[conflict] = oneFavorite
            quarantineSucceeds = false
        }
        val store = FakeStore()
        val subject = coordinator(access, store)

        assertTrue(subject.mark(videoId = "vid-1", articleId = null).isFailure)
        assertEquals(mapOf("vid-1" to now), store.pending.videos)
        assertNull(access.written)
        assertTrue(access.quarantined.isEmpty())
        assertTrue(access.deleted.isEmpty())

        access.quarantineSucceeds = true
        assertTrue(subject.write().isSuccess)
        assertEquals(listOf(main to "$main.sync-conflict-$now"), access.quarantined)
        assertEquals(listOf(conflict), access.deleted)
        assertTrue(SyncFile.parse(access.written!!).snapshot().readVideoIds.contains("vid-1"))
    }

    @Test
    fun retryNeverDowngradesANewerReadFromAnotherDevice() {
        val newer = 1_800_000_000_000L
        val access = FakeAccess().apply {
            documents = listOf(mainDocument())
            texts[main] = oneFavorite.replace(
                "\"readStates\":{}",
                "\"readStates\":{\"vid-1\":{\"$device\":{\"videoID\":\"vid-1\",\"deviceID\":\"$device\",\"read\":true,\"updatedAt\":$newer}}}",
            )
        }
        val store = FakeStore().apply { pending = PendingReads().recordVideo("vid-1", now) }

        assertTrue(coordinator(access, store).write().isSuccess)

        val record = JSONObject(access.written!!)
            .getJSONObject("readStates").getJSONObject("vid-1").getJSONObject(device)
        assertEquals(newer, record.getLong("updatedAt"))
        assertTrue(record.getBoolean("read"))

        // Replaying the same journal again leaves the record unchanged.
        store.pending = PendingReads().recordVideo("vid-1", now)
        assertTrue(coordinator(access, store).write().isSuccess)
        assertEquals(record.toString(), JSONObject(access.written!!)
            .getJSONObject("readStates").getJSONObject("vid-1").getJSONObject(device).toString())
    }

    @Test
    fun missingFileIsCreatedFromTheJournalWhenTheDirectoryIsEmpty() {
        val access = FakeAccess()
        val store = FakeStore()
        val subject = coordinator(access, store)

        assertTrue(subject.mark(videoId = "vid-1", articleId = null).isSuccess)
        assertTrue(subject.mark(videoId = null, articleId = article).isSuccess)
        assertTrue(store.pending.isEmpty())
        assertNotNull(access.written)
        assertEquals(setOf("vid-1"), SyncFile.parse(access.written!!).snapshot().readVideoIds)
        assertEquals(setOf(article), SyncFile.parse(access.written!!).snapshot().readArticleIds)
    }

    @Test
    fun starAndSubscriptionChangesSurviveAFailedWrite() {
        val feed = SyncedFeedRecord(
            id = "feed:aaaaaaaaaaaaaaaa",
            title = "Phone Feed",
            feedUrl = "https://feeds.example.com/phone.xml",
            updatedAt = now,
        )
        val access = FakeAccess().apply {
            documents = listOf(mainDocument())
            texts[main] = oneFavorite
            writeSucceeds = false
        }
        val store = FakeStore()
        val subject = coordinator(access, store)

        assertTrue(subject.star(article, true).isFailure)
        assertTrue(subject.publishFeed(feed).isFailure)
        assertTrue(store.pending.stars.containsKey(article))
        assertEquals(feed, store.pending.feeds[feed.id])
        assertNull(access.written)

        // Another device publishes a different feed while our write is failing.
        access.texts[main] = oneFavorite.replace(
            "\"feeds\":{}",
            "\"feeds\":{\"feed:bbbbbbbbbbbbbbbb\":{\"id\":\"feed:bbbbbbbbbbbbbbbb\",\"title\":\"Peer\",\"feedUrl\":\"https://feeds.example.com/peer.xml\",\"updatedAt\":4000}}",
        )
        access.writeSucceeds = true

        assertTrue(subject.write().isSuccess)
        assertTrue(store.pending.isEmpty())
        val snapshot = SyncFile.parse(access.written!!).snapshot()
        assertEquals(setOf(article), snapshot.starredArticleIds)
        assertEquals(
            setOf(feed.id, "feed:bbbbbbbbbbbbbbbb"),
            snapshot.feedRecords.map { it.id }.toSet(),
        )
        assertTrue(access.written!!.contains("\"unknownTopSection\""))
    }

    @Test
    fun batchArticleReadsWriteTheFileOnce() {
        val access = FakeAccess().apply {
            documents = listOf(mainDocument())
            texts[main] = oneFavorite
        }
        val store = FakeStore()
        val ids = listOf(article, "art:feed:other")

        assertTrue(coordinator(access, store).markArticles(ids).isSuccess)

        assertEquals(1, access.writeCount)
        assertTrue(store.pending.isEmpty())
        assertEquals(ids.toSet(), SyncFile.parse(access.written!!).snapshot().readArticleIds)
    }

    @Test
    fun groupMoveWritesBothGroupRecordsOnce() {
        val access = FakeAccess().apply {
            documents = listOf(mainDocument())
            texts[main] = oneFavorite
        }
        val store = FakeStore()
        val from = SyncedRssGroup(id = "rss-group-a", name = "A", feedIds = listOf("feed:1", "feed:2"), updatedAt = 100L)
        val to = SyncedRssGroup(id = "rss-group-b", name = "B", updatedAt = 100L)

        assertTrue(
            coordinator(access, store).publishGroups(
                listOf(from.copy(feedIds = listOf("feed:2")), to.copy(feedIds = listOf("feed:1"))),
            ).isSuccess,
        )

        assertEquals(1, access.writeCount)
        val groups = SyncFile.parse(access.written!!).snapshot().rssGroups.associateBy { it.id }
        assertEquals(listOf("feed:2"), groups.getValue("rss-group-a").feedIds)
        assertEquals(listOf("feed:1"), groups.getValue("rss-group-b").feedIds)
    }

    @Test
    fun journalSurvivesPreferenceSerializationAndOverlaysALoadedFile() {
        val feed = SyncedFeedRecord(
            id = "feed:aaaaaaaaaaaaaaaa",
            title = "Phone Feed",
            feedUrl = "https://feeds.example.com/phone.xml",
            updatedAt = now,
        )
        val pending = PendingReads()
            .recordVideo("vid-1", now)
            .recordArticle(article, now)
            .recordStar(article, true, now)
            .recordFeed(feed)

        assertEquals(pending, PendingReads.fromJson(pending.toJson()))
        assertTrue(PendingReads.fromJson("not json").isEmpty())
        assertFalse(pending.isEmpty())

        val overlaid = coordinator(FakeAccess(), FakeStore().apply { this.pending = pending })
            .overlay(SyncFile.parse(oneFavorite))
        val snapshot = overlaid.snapshot()
        assertEquals(setOf("vid-1"), snapshot.readVideoIds)
        assertEquals(setOf(article), snapshot.readArticleIds)
        assertEquals(setOf(article), snapshot.starredArticleIds)
        assertEquals(listOf(feed), snapshot.feedRecords)
        assertTrue(overlaid.toJson().contains("\"unknownTopSection\""))
    }

    private fun newVideo() = VideoItem(
        id = "vid-new",
        title = "New video",
        channelId = "UC-1",
        channelTitle = "Channel",
        thumbnailUrl = "https://example.com/n.jpg",
        publishedAt = "2023-01-02T00:00:00Z",
        duration = "PT8M",
        description = "A new video",
    )

    @Test
    fun failedFavoriteWriteIsRetriedWithoutDroppingPeerFavorites() {
        val access = FakeAccess().apply {
            documents = listOf(mainDocument())
            texts[main] = oneFavorite
            writeSucceeds = false
        }
        val store = FakeStore()
        val subject = coordinator(access, store)

        assertTrue(subject.setFavorite(newVideo(), true).isFailure)
        assertEquals(1, store.pending.favorites.size)
        assertNull(access.written)

        access.writeSucceeds = true
        access.texts[main] = oneFavorite.replace(
            "\"favorites\":{",
            "\"favorites\":{\"vid-peer\":{\"videoID\":\"vid-peer\",\"favoritedAt\":950," +
                "\"video\":{\"id\":\"vid-peer\",\"channelID\":\"UC-1\",\"title\":\"Peer video\"},\"updatedAt\":950},",
        )

        assertTrue(subject.write().isSuccess)
        assertTrue(store.pending.isEmpty())
        val snapshot = SyncFile.parse(access.written!!).snapshot()
        assertEquals(setOf("vid-1", "vid-new", "vid-peer"), snapshot.favoriteVideoIds)
        assertTrue(access.written!!.contains("\"unknownTopSection\""))
    }

    @Test
    fun favoriteJournalSurvivesSerializationAndOverlaysALoadedFile() {
        val video = newVideo()
        val pending = PendingReads().recordFavorite(video, favorite = true, at = now)

        assertEquals(pending, PendingReads.fromJson(pending.toJson()))
        assertFalse(pending.isEmpty())

        val overlaid = coordinator(FakeAccess(), FakeStore().apply { this.pending = pending })
            .overlay(SyncFile.parse(oneFavorite))
        assertEquals(
            setOf("vid-1", "vid-new"),
            overlaid.snapshot().favoriteVideoIds,
        )
        assertTrue(overlaid.toJson().contains("\"unknownTopSection\""))
    }

    @Test
    fun markVideosMarksAllIdsInOneWriteCycle() {
        val access = FakeAccess().apply {
            documents = listOf(mainDocument())
            texts[main] = oneFavorite
        }
        val store = FakeStore()
        val subject = coordinator(access, store)

        val result = subject.markVideos(listOf("vid-a", "vid-b", "vid-c"))

        assertTrue(result.isSuccess)
        assertEquals(1, access.writeCount)
        assertTrue(store.pending.isEmpty())
        assertEquals(
            setOf("vid-a", "vid-b", "vid-c"),
            SyncFile.parse(access.written!!).snapshot().readVideoIds,
        )
    }
}
