package com.simon.youtubereader.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * The oracle is the sync contract in `docs/android/parity.md` §9: the main
 * document is `youtube-reader-sync.json`, its conflict copies are
 * `youtube-reader-sync.json.sync-conflict-*`, an unparseable document is
 * treated as absent by macOS `LoadSyncWithConflicts`, and no write may drop a
 * document whose content was not merged.
 */
class SyncCycleTest {

    private val main = SyncFile.SYNC_FILE_NAME
    private val conflict = "$main.sync-conflict-20260101-120000-abc123"

    private val oneFavorite = """
        {"schemaVersion":1,"deviceID":"mac","updatedAt":1000,
         "groups":{},"channels":{},"readStates":{},
         "favorites":{"vid-1":{"videoID":"vid-1","favoritedAt":900,
           "video":{"id":"vid-1","channelID":"UC-1","channelTitle":"Channel","title":"A video"},
           "updatedAt":900}}}
    """.trimIndent()

    @Test
    fun zeroByteSyncFileStillAllowsTheNextSave() {
        val cycle = planSyncCycle(listOf(SyncDocument(main, "")))

        assertNull(cycle.file)
        assertFalse(cycle.unreadableMain)
        assertEquals(listOf(main), cycle.sources)
        assertEquals(main, cycle.quarantine)
        assertTrue(cycle.deletable.isEmpty())
    }

    @Test
    fun unreadableMainDocumentBlocksTheWrite() {
        val cycle = planSyncCycle(listOf(SyncDocument(main, null), SyncDocument(conflict, oneFavorite)))

        assertTrue(cycle.unreadableMain)
        assertNull(cycle.quarantine)
    }

    @Test
    fun unreadableCopyIsSkippedWithoutBlockingTheWriteOrBeingDeleted() {
        val cycle = planSyncCycle(listOf(SyncDocument(main, oneFavorite), SyncDocument(conflict, null)))

        assertFalse(cycle.unreadableMain)
        val merged = cycle.file
        assertNotNull(merged)
        assertEquals(listOf("vid-1"), merged!!.snapshot().videos.map { it.id })
        assertTrue(cycle.deletable.isEmpty())
    }

    @Test
    fun corruptMainMergesTheConflictCopyAndIsSetAside() {
        val cycle = planSyncCycle(listOf(SyncDocument(main, "truncated"), SyncDocument(conflict, oneFavorite)))

        val merged = cycle.file
        assertNotNull(merged)
        assertEquals(listOf("vid-1"), merged!!.snapshot().videos.map { it.id })
        assertEquals(main, cycle.quarantine)
        assertEquals(listOf(conflict), cycle.deletable)
    }

    @Test
    fun unparseableConflictCopyIsNeverDeleted() {
        val cycle = planSyncCycle(listOf(SyncDocument(main, oneFavorite), SyncDocument(conflict, "")))

        assertNotNull(cycle.file)
        assertNull(cycle.quarantine)
        assertTrue(cycle.deletable.isEmpty())
    }

    @Test
    fun stagedCopyIsMergedThenRemoved() {
        val cycle = planSyncCycle(
            listOf(SyncDocument(main, oneFavorite), SyncDocument(SYNC_STAGED_FILE_NAME, oneFavorite)),
        )

        assertNotNull(cycle.file)
        assertEquals(listOf(SYNC_STAGED_FILE_NAME), cycle.deletable)
    }

    @Test
    fun documentsOfOtherAppsAreNotSyncDocuments() {
        val cycle = planSyncCycle(
            listOf(
                SyncDocument("settings.json", "{}"),
                SyncDocument("settings.json.sync-conflict-20260101-120000-abc123.json", "{}"),
            ),
        )

        assertTrue(cycle.sources.isEmpty())
        assertNull(cycle.file)
    }

    @Test
    fun onlyTheMacConflictCopyNameIsAccepted() {
        assertTrue(isConflictCopy(conflict))
        assertFalse(isConflictCopy("youtube-reader-sync.sync-conflict-20260101-120000-abc123.json"))
        assertFalse(isConflictCopy("settings.json.sync-conflict-20260101-120000-abc123.json"))
        assertFalse(isConflictCopy(main))
        assertTrue(isSyncSource(SYNC_STAGED_FILE_NAME))
        assertTrue(isSyncSource(conflict))
        assertFalse(isSyncSource("base~settings.json.txt"))
    }
}
