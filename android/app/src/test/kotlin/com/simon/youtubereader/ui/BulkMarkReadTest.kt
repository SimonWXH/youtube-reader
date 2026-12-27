package com.simon.youtubereader.ui

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Shared bulk mark-read request used by the Videos top bar and bottom-bar long press. */
class BulkMarkReadTest {

    @Test
    fun unreadVideosOpenTheVideosConfirmationWithTheCurrentUnreadIds() {
        val unread = unreadIdsForBulkMarkRead(
            ids = listOf("v1", "v2", "v3"),
            readIds = setOf("v2"),
        )

        assertEquals(listOf("v1", "v3"), unread)
        assertEquals(
            PendingBulkMarkRead(MainTab.Videos, listOf("v1", "v3")),
            pendingBulkMarkReadFor(MainTab.Videos, unread),
        )
    }

    @Test
    fun allVideosReadNeedsNoConfirmation() {
        val unread = unreadIdsForBulkMarkRead(
            ids = listOf("v1", "v2"),
            readIds = setOf("v1", "v2"),
        )

        assertTrue(unread.isEmpty())
        assertNull(pendingBulkMarkReadFor(MainTab.Videos, unread))
    }

    @Test
    fun emptyVideoListNeedsNoConfirmation() {
        assertNull(pendingBulkMarkReadFor(MainTab.Videos, emptyList()))
    }

    @Test
    fun repeatedIdsCollapseToASingleRequestEntry() {
        val unread = unreadIdsForBulkMarkRead(
            ids = listOf("v1", "v2", "v1", "v3", "v2"),
            readIds = emptySet(),
        )

        assertEquals(listOf("v1", "v2", "v3"), unread)
        assertEquals(
            PendingBulkMarkRead(MainTab.Videos, listOf("v1", "v2", "v3")),
            pendingBulkMarkReadFor(MainTab.Videos, listOf("v1", "v2", "v1", "v3")),
        )
    }

    @Test
    fun rssRequestKeepsItsOwnTabForTheSharedDialog() {
        assertEquals(
            PendingBulkMarkRead(MainTab.Rss, listOf("a1")),
            pendingBulkMarkReadFor(MainTab.Rss, listOf("a1")),
        )
    }
}
