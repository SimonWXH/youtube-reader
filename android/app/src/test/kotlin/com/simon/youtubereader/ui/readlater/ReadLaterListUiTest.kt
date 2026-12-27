package com.simon.youtubereader.ui.readlater

import com.simon.youtubereader.data.ReadLaterHighlight
import com.simon.youtubereader.data.ReadLaterIdentity
import com.simon.youtubereader.data.ReadLaterItem
import com.simon.youtubereader.data.ReadLaterSource
import org.junit.Assert.assertEquals
import org.junit.Test

class ReadLaterListUiTest {

    private fun item(
        url: String,
        title: String,
        source: ReadLaterSource,
        starred: Boolean = false,
        updatedAt: Long,
    ): ReadLaterItem = ReadLaterIdentity.newItem(url, title, source, now = updatedAt)!!
        .let { if (starred) it.applyStar(true, updatedAt + 1L) else it }

    private val items = listOf(
        item(
            "https://simonwillison.net/2026/Dec/12/local-first-sync",
            "How I Use Local-First SQLite Sync",
            ReadLaterSource.RAINDROP,
            starred = true,
            updatedAt = 400,
        ),
        item(
            "https://sspai.com/post/98412",
            "Material 3 Expressive 2026",
            ReadLaterSource.RSS,
            updatedAt = 300,
        ),
        item(
            "https://paulgraham.com/writes.html",
            "Writes and Write-Nots",
            ReadLaterSource.MANUAL,
            starred = true,
            updatedAt = 200,
        ),
    )

    private val highlightsByItem = mapOf(
        items[1].id to listOf(
            ReadLaterHighlight(
                id = "hl:1",
                itemId = items[1].id,
                ranges = listOf(com.simon.youtubereader.data.ReadLaterHighlightRange(0, 0, 3)),
                quote = "Mat",
                createdAt = 1,
                updatedAt = 1,
            ),
        ),
    )

    private fun filter(
        filter: ReadLaterFilter,
        query: String = "",
        translatedTitles: Map<String, String> = emptyMap(),
    ) = ReadLaterListUi.filterItems(items, highlightsByItem, filter, query, translatedTitles).map { it.id }

    @Test
    fun sourceAndStarFiltersPickTheRightSavedPages() {
        assertEquals(items.map { it.id }, filter(ReadLaterFilter.ALL))
        assertEquals(listOf(items[0].id, items[2].id), filter(ReadLaterFilter.STARRED))
        assertEquals(listOf(items[0].id), filter(ReadLaterFilter.RAINDROP))
        assertEquals(listOf(items[1].id), filter(ReadLaterFilter.RSS))
        assertEquals(listOf(items[2].id), filter(ReadLaterFilter.MANUAL))
        assertEquals(listOf(items[1].id), filter(ReadLaterFilter.HIGHLIGHTED))
    }

    @Test
    fun searchMatchesTitleHostUrlAndTranslatedTitle() {
        assertEquals(listOf(items[0].id), filter(ReadLaterFilter.ALL, query = "sqlite"))
        assertEquals(listOf(items[1].id), filter(ReadLaterFilter.ALL, query = "sspai.com"))
        assertEquals(listOf(items[2].id), filter(ReadLaterFilter.ALL, query = "writes.html"))
        assertEquals(
            listOf(items[1].id),
            filter(
                ReadLaterFilter.ALL,
                query = "材质",
                translatedTitles = mapOf(items[1].title to "材质设计 2026"),
            ),
        )
        assertEquals(emptyList<String>(), filter(ReadLaterFilter.ALL, query = "no-such-page"))
    }

    @Test
    fun filterPreservesSourceCountsAndEmptyQueryReturnsAll() {
        assertEquals(3, ReadLaterListUi.filterItems(items, highlightsByItem, ReadLaterFilter.ALL, "   ", emptyMap()).size)
        assertEquals(1, ReadLaterListUi.filterItems(items, highlightsByItem, ReadLaterFilter.RAINDROP, "", emptyMap()).size)
        assertEquals(1, ReadLaterListUi.filterItems(items, highlightsByItem, ReadLaterFilter.RSS, "", emptyMap()).size)
        assertEquals(1, ReadLaterListUi.filterItems(items, highlightsByItem, ReadLaterFilter.MANUAL, "", emptyMap()).size)
    }
}
