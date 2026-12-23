package com.simon.youtubereader.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class WereadLocalPrefsTest {
    private fun sampleBook(
        id: String,
        progress: Int = 0,
        finished: Boolean = false,
    ) = WereadBook(
        id = "weread:$id",
        bookId = id,
        title = "Book $id",
        readingProgress = progress,
        finished = finished,
    )

    @Test
    fun coreDefaultsShowOnlyThreeShelves() {
        val state = WereadUiState()
        assertEquals(
            setOf(WereadShelfStatus.WANT, WereadShelfStatus.READING, WereadShelfStatus.FINISHED),
            state.visibleShelves,
        )
        assertFalse(WereadShelfStatus.INTERESTED in state.visibleShelves)
        assertFalse(WereadShelfStatus.PAUSED in state.visibleShelves)
        assertFalse(WereadShelfStatus.DNF in state.visibleShelves)
    }

    @Test
    fun effectiveStatusUsesOverrideOrFallsBackToBookProgress() {
        val want = sampleBook("1", progress = 0, finished = false)
        val reading = sampleBook("2", progress = 42, finished = false)
        val finished = sampleBook("3", progress = 100, finished = true)

        val overrides = mapOf("2" to WereadShelfStatus.PAUSED)
        assertEquals(WereadShelfStatus.WANT, WereadLocalLogic.effectiveStatus(want, overrides))
        assertEquals(WereadShelfStatus.PAUSED, WereadLocalLogic.effectiveStatus(reading, overrides))
        assertEquals(WereadShelfStatus.FINISHED, WereadLocalLogic.effectiveStatus(finished, overrides))
    }

    @Test
    fun quickShelveAssignAndUndoRestorePriorState() {
        val initial = WereadUiState()
        val (assigned, undo1) = WereadLocalLogic.quickShelveAssign(initial, "b1", WereadShelfStatus.DNF)
        assertEquals(WereadShelfStatus.DNF, assigned.shelfOverrides["b1"])
        assertNull(undo1.previousOverride)

        val (reassigned, undo2) = WereadLocalLogic.quickShelveAssign(assigned, "b1", WereadShelfStatus.INTERESTED)
        assertEquals(WereadShelfStatus.INTERESTED, reassigned.shelfOverrides["b1"])
        assertEquals(WereadShelfStatus.DNF, undo2.previousOverride)

        val undone2 = WereadLocalLogic.quickShelveUndo(reassigned, undo2)
        assertEquals(WereadShelfStatus.DNF, undone2.shelfOverrides["b1"])

        val undone1 = WereadLocalLogic.quickShelveUndo(undone2, undo1)
        assertNull(undone1.shelfOverrides["b1"])
    }

    @Test
    fun toggleShelfVisibilityKeepsAtLeastOneVisible() {
        var state = WereadUiState(visibleShelves = setOf(WereadShelfStatus.READING))
        state = WereadLocalLogic.toggleShelfVisibility(state, WereadShelfStatus.READING)
        assertEquals(setOf(WereadShelfStatus.READING), state.visibleShelves)

        state = WereadLocalLogic.toggleShelfVisibility(state, WereadShelfStatus.PAUSED)
        assertTrue(WereadShelfStatus.PAUSED in state.visibleShelves)
    }

    @Test
    fun customListsCreateToggleDeleteAndJsonRoundTrip() {
        var state = WereadUiState()
        state = WereadLocalLogic.createList(state, "Favorites", initialBookId = "b1", nowMillis = 100L)
        assertEquals(1, state.customLists.size)
        val listId = state.customLists[0].id
        assertEquals(listOf("b1"), state.customLists[0].bookIds)

        state = WereadLocalLogic.toggleBookInList(state, listId, "b2")
        assertEquals(listOf("b1", "b2"), state.customLists[0].bookIds)

        val json = WereadLocalLogic.toJson(state)
        val restored = WereadLocalLogic.fromJson(json)
        assertEquals(state.customLists, restored.customLists)
        assertEquals(state.visibleShelves, restored.visibleShelves)
        assertEquals(state.metrics, restored.metrics)

        val removed = WereadLocalLogic.toggleBookInList(restored, listId, "b1")
        assertEquals(listOf("b2"), removed.customLists[0].bookIds)

        val deleted = WereadLocalLogic.deleteList(removed, listId)
        assertTrue(deleted.customLists.isEmpty())
    }

    @Test
    fun truthfulMetricsUseOnlyRealWereadStatsFields() {
        val books = listOf(
            sampleBook("1", progress = 100, finished = true),
            sampleBook("2", progress = 50, finished = false),
        )
        val stats = WereadStatsResult(
            summary = WereadStatsSummary(
                totalSeconds = 3600L,
                averageSeconds = 600L,
                readDays = 6,
                booksRead = 2,
                finished = 1,
                notes = 12,
            ),
            bars = emptyList(),
            topBooks = emptyList(),
            categories = emptyList(),
            rangeLabel = "Week",
            rangeKey = WereadStats.RANGE_WEEK,
        )
        val m = WereadLocalLogic.truthfulMetrics(stats, books)
        assertEquals(3600L, m.periodTotalSeconds)
        assertEquals(600L, m.dailyAverageSeconds)
        assertEquals(6, m.readDays)
        assertEquals(50, m.completionRatePercent)
        assertEquals(1, m.finishedCount)
        assertEquals(2, m.totalBooks)
        assertEquals(12, m.notesCount)
    }

    @Test
    fun readingThemePresetsAndFontSizeClamp() {
        assertEquals(ReadingThemePreset.SOFT, ReadingThemePreset.fromWire("unknown"))
        assertEquals(ReadingThemePreset.SLATE, ReadingThemePreset.fromWire("slate"))
        assertEquals(ReadingThemePreset.INK, ReadingThemePreset.fromWire("ink"))
        assertEquals(ReadingThemePreset.NIGHT, ReadingThemePreset.fromWire("night"))
        assertTrue(ReadingThemePreset.NIGHT.isDark)
        assertFalse(ReadingThemePreset.SOFT.isDark)
        assertEquals(12, ReadingThemePreset.clampFontSize(5))
        assertEquals(24, ReadingThemePreset.clampFontSize(40))
        assertEquals(16, ReadingThemePreset.clampFontSize(16))
    }
}
