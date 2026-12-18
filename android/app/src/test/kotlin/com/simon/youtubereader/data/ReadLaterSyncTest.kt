package com.simon.youtubereader.data

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Read Later metadata and highlights travel in `readLater` of
 * `youtube-reader-sync.json` with the same LWW/tombstone rules as macOS
 * `core.MergeReadLaterSync` and `App.SaveSync`.
 */
class ReadLaterSyncTest {

    private val fixture = """
    {
      "schemaVersion": 1,
      "deviceID": "macbook01",
      "updatedAt": 1700000500000,
      "groups": {},
      "channels": {},
      "readStates": {},
      "favorites": {},
      "readLater": {
        "schemaVersion": 1,
        "updatedAt": 1700000400000,
        "items": {
          "later:54cef8f42f3f31ad": {
            "id": "later:54cef8f42f3f31ad",
            "url": "https://example.com/x",
            "title": "Saved on Mac",
            "source": "raindrop",
            "sourceRef": "rd-42",
            "starred": true,
            "starredAt": 1700000300000,
            "createdAt": 1700000000000,
            "updatedAt": 1700000300000
          },
          "later:1111111111111111": {
            "id": "later:1111111111111111",
            "url": "https://example.com/deleted",
            "title": "Deleted page",
            "source": "manual",
            "starred": false,
            "createdAt": 1600000000000,
            "updatedAt": 1700000200000,
            "deleted": true,
            "deletedAt": 1700000200000
          },
          "later:2222222222222222": {
            "id": "later:2222222222222222",
            "url": "https://example.com/rss",
            "title": "From RSS",
            "source": "rss",
            "sourceRef": "art:feed:abc:def",
            "starred": false,
            "createdAt": 1700000100000,
            "updatedAt": 1700000100000
          }
        },
        "highlights": {
          "hl:1111111111111111": {
            "id": "hl:1111111111111111",
            "itemId": "later:54cef8f42f3f31ad",
            "ranges": [{"block": 0, "start": 0, "end": 5}, {"block": 1, "start": 2, "end": 4}],
            "quote": "Hello",
            "color": "yellow",
            "createdAt": 1700000350000,
            "updatedAt": 1700000350000
          },
          "hl:2222222222222222": {
            "id": "hl:2222222222222222",
            "itemId": "later:54cef8f42f3f31ad",
            "ranges": [{"block": 0, "start": 6, "end": 9}],
            "quote": "old",
            "color": "yellow",
            "createdAt": 1700000360000,
            "updatedAt": 1700000365000,
            "deleted": true,
            "deletedAt": 1700000365000
          }
        }
      }
    }
    """.trimIndent()

    @Test
    fun snapshotReadsLiveItemsAndHighlightsWithoutTombstones() {
        val snapshot = SyncFile.parse(fixture).snapshot()
        assertEquals(listOf("later:54cef8f42f3f31ad", "later:2222222222222222"), snapshot.readLaterItems.map { it.id })
        assertTrue(snapshot.readLaterItems.first().starred)
        assertEquals(ReadLaterSource.RAINDROP, snapshot.readLaterItems.first().source)
        assertEquals(ReadLaterSource.RSS, snapshot.readLaterItems.last().source)
        assertEquals(listOf("hl:1111111111111111"), snapshot.readLaterHighlights.map { it.id })
        assertTrue(snapshot.readLaterItemRecords.any { it.id == "later:1111111111111111" && it.deleted })
        assertTrue(snapshot.readLaterHighlightRecords.any { it.id == "hl:2222222222222222" && it.deleted })
    }

    @Test
    fun publishRejectsStaleCopiesAndKeepsTombstones() {
        val file = SyncFile.parse(fixture)
        val item = ReadLaterItem(
            id = "later:54cef8f42f3f31ad",
            url = "https://example.com/x",
            title = "Stale",
            source = ReadLaterSource.RSS,
            starred = false,
            createdAt = 1700000000000,
            updatedAt = 1700000100000,
        )
        assertFalse("older record must not overwrite a newer star", file.publishReadLaterItem(item))
        assertTrue(file.snapshot().readLaterItems.first().starred)

        val tombstone = item.copy(
            title = "Saved on Mac",
            deleted = true,
            deletedAt = 1700000600000,
            updatedAt = 1700000600000,
        )
        assertTrue(file.publishReadLaterItem(tombstone))
        assertTrue(file.snapshot().readLaterItems.none { it.id == tombstone.id })
        assertTrue(file.snapshot().readLaterItemRecords.any { it.id == tombstone.id && it.deleted })

        // A stale live peer copy cannot revive the tombstone.
        val staleLive = tombstone.copy(deleted = false, deletedAt = 0, updatedAt = 1700000100000)
        assertFalse(file.publishReadLaterItem(staleLive))
        assertTrue(file.snapshot().readLaterItems.none { it.id == tombstone.id })
    }

    @Test
    fun mergeFromPeerResolvesByStampWithTombstoneWinningTies() {
        val local = SyncFile.parse(fixture)
        val peer = SyncFile.parse(
            """
            {"schemaVersion":1,"deviceID":"phone","updatedAt":1700000700000,"groups":{},"channels":{},
             "readStates":{},"favorites":{},
             "readLater":{"schemaVersion":1,"updatedAt":1700000700000,
               "items":{
                 "later:54cef8f42f3f31ad":{"id":"later:54cef8f42f3f31ad","url":"https://example.com/x","title":"Older copy","source":"manual","starred":false,"createdAt":1700000000000,"updatedAt":1700000100000},
                 "later:1111111111111111":{"id":"later:1111111111111111","url":"https://example.com/deleted","title":"Delete tie","source":"manual","starred":false,"createdAt":1600000000000,"updatedAt":1700000200000,"deleted":true,"deletedAt":1700000200000},
                 "later:3333333333333333":{"id":"later:3333333333333333","url":"https://example.com/new","title":"New from phone","source":"manual","starred":false,"createdAt":1700000650000,"updatedAt":1700000650000}
               },
               "highlights":{
                 "hl:1111111111111111":{"id":"hl:1111111111111111","itemId":"later:54cef8f42f3f31ad","ranges":[{"block":0,"start":0,"end":5}],"quote":"Older","color":"yellow","createdAt":1700000350000,"updatedAt":1700000350000},
                 "hl:2222222222222222":{"id":"hl:2222222222222222","itemId":"later:54cef8f42f3f31ad","ranges":[{"block":0,"start":6,"end":9}],"quote":"tie","color":"yellow","createdAt":1700000360000,"updatedAt":1700000365000,"deleted":true,"deletedAt":1700000365000}
               }}}
            """.trimIndent(),
        )
        local.mergeFrom(peer)
        val snapshot = local.snapshot()
        assertEquals(
            listOf("later:3333333333333333", "later:54cef8f42f3f31ad", "later:2222222222222222"),
            snapshot.readLaterItems.map { it.id },
        )
        val saved = snapshot.readLaterItems.first { it.id == "later:54cef8f42f3f31ad" }
        assertEquals("Saved on Mac", saved.title)
        assertTrue(saved.starred)
        assertTrue(snapshot.readLaterItems.none { it.id == "later:1111111111111111" })
        assertEquals("Hello", snapshot.readLaterHighlights.first().quote)
        assertTrue(snapshot.readLaterHighlights.none { it.id == "hl:2222222222222222" })
    }

    @Test
    fun pendingJournalReplaysReadLaterChangesAndSurvivesRestart() {
        val item = ReadLaterIdentity.newItem("https://example.com/journal", "Journal", ReadLaterSource.MANUAL, now = 5000)!!
        val highlight = ReadLaterIdentity.newHighlight(
            itemId = item.id,
            ranges = listOf(ReadLaterHighlightRange(0, 0, 3)),
            quote = "abc",
            color = "blue",
            now = 5100,
        )!!
        val journal = PendingReads()
            .recordReadLaterItem(item)
            .recordReadLaterHighlight(highlight)

        val restored = PendingReads.fromJson(journal.toJson())
        assertEquals(journal.readLaterItems, restored.readLaterItems)
        assertEquals(journal.readLaterHighlights, restored.readLaterHighlights)
        assertFalse(restored.isEmpty())

        val synced = SyncFile.parse("""{"schemaVersion":1,"deviceID":"mac","updatedAt":1,"groups":{},"channels":{},"readStates":{},"favorites":{}}""")
        restored.applyTo(synced, "phone01")
        val snapshot = synced.snapshot()
        assertEquals(listOf(item.id), snapshot.readLaterItems.map { it.id })
        assertEquals(listOf(highlight.id), snapshot.readLaterHighlights.map { it.id })
        assertEquals("blue", snapshot.readLaterHighlights.first().color)

        val json = JSONObject(synced.toJson())
        val readLater = json.getJSONObject("readLater")
        assertEquals(1, readLater.getInt("schemaVersion"))
        assertEquals(5100L, readLater.getLong("updatedAt"))
    }

    @Test
    fun legacySyncFileWithoutReadLaterLoadsEmptyAndPublishesSection() {
        val file = SyncFile.parse(
            """{"schemaVersion":1,"deviceID":"mac","updatedAt":7,"groups":{},"channels":{},"readStates":{},"favorites":{}}""",
        )
        assertTrue(file.snapshot().readLaterItems.isEmpty())
        assertTrue(file.snapshot().readLaterHighlights.isEmpty())

        val item = ReadLaterIdentity.newItem("https://example.com/save", "Saved", ReadLaterSource.MANUAL, now = 1000)!!
        assertTrue(file.publishReadLaterItem(item.applyStar(true, 2000)))
        file.prepareForWrite("phone01", 2500)
        val raw = JSONObject(file.toJson())
        assertTrue(raw.has("readLater"))
        assertEquals(1, raw.getJSONObject("readLater").getInt("schemaVersion"))
        assertEquals(2500L, raw.getJSONObject("readLater").getLong("updatedAt"))
        assertNotNull(file.snapshot().readLaterItems.firstOrNull { it.id == item.id && it.starred })
    }
}
