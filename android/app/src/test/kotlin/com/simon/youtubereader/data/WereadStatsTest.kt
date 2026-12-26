package com.simon.youtubereader.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.Calendar
import java.util.TimeZone

/** Statistics behavior compared with `wereadTodayView` and `wereadStatsData` on macOS. */
class WereadStatsTest {

    private val utc: TimeZone = TimeZone.getTimeZone("UTC")

    private fun millis(year: Int, month: Int, day: Int, hour: Int = 12): Long =
        Calendar.getInstance(utc).apply {
            clear()
            set(year, month - 1, day, hour, 0, 0)
        }.timeInMillis

    private val now = millis(2026, 12, 18)
    private val books = listOf(
        WereadBook(id = "weread:b1", bookId = "b1", title = "Alpha", category = "认知", readingTime = 1000),
        WereadBook(id = "weread:b2", bookId = "b2", title = "Beta", category = "商业", finished = true),
    )
    private val days = listOf(
        WereadReadingDay("b1", 20261218, 600),
        WereadReadingDay("b1", 20261217, 1200),
        WereadReadingDay("b2", 20261216, 300),
        WereadReadingDay("b2", 20261202, 1800),
        WereadReadingDay("b1", 20251201, 3600),
    )
    private val notes = listOf(
        WereadNote("hl:1", "b1", WereadNoteKind.HIGHLIGHT, content = "Today", createTime = millis(2026, 12, 18, 9)),
        WereadNote("rv:1", "b1", WereadNoteKind.THOUGHT, content = "Today too", createTime = millis(2026, 12, 18, 10)),
        WereadNote("rv:2", "b2", WereadNoteKind.REVIEW, content = "Old", createTime = millis(2026, 12, 2, 10)),
        WereadNote("hl:2", "b1", WereadNoteKind.HIGHLIGHT, content = "Last year", createTime = millis(2025, 12, 1, 10)),
    )

    @Test
    fun todaySummaryCountsStreakOpenedBookAndTodayNotes() {
        val summary = WereadStats.todaySummary(books, notes, days, now, utc)
        assertEquals(600L, summary.todaySeconds)
        assertEquals(1, summary.todayHighlights)
        assertEquals(1, summary.todayThoughts)
        assertEquals(3, summary.streakDays)
        assertEquals(2, summary.todayNotes.size)
        assertEquals("b1", summary.openedBook?.bookId)
    }

    @Test
    fun todaySummarySplitsStreakWhenYesterdayWasEmpty() {
        val gapDays = listOf(
            WereadReadingDay("b1", 20261218, 600),
            WereadReadingDay("b1", 20261216, 600),
        )
        val summary = WereadStats.todaySummary(books, emptyList(), gapDays, now, utc)
        assertEquals(1, summary.streakDays)
    }

    @Test
    fun monthRangeBuildsDailyBarsAndSummarizesMonth() {
        val result = WereadStats.compute(books, notes, days, WereadStats.RANGE_MONTH, now, false, utc)
        assertEquals(31, result.bars.size)
        assertEquals("December 2026", result.rangeLabel)
        assertEquals(600L, result.bars[17].seconds)
        assertEquals(1800L, result.bars[1].seconds)
        assertEquals(3900L, result.summary.totalSeconds)
        assertEquals(4, result.summary.readDays)
        assertEquals(2, result.summary.booksRead)
        assertEquals(1, result.summary.finished)
        assertEquals(3, result.summary.notes)
        assertEquals(3900L / 18, result.summary.averageSeconds)
        assertEquals("Beta", result.topBooks.first().title)
        assertEquals(2100L, result.topBooks.first().seconds)
        assertEquals("Alpha", result.topBooks[1].title)
        assertEquals(1800L, result.topBooks[1].seconds)
        val categories = result.categories.associate { it.title to it.percent }
        assertEquals(1800.0 / 3900.0 * 100.0, categories.getValue("认知"), 0.01)
        assertEquals(2100.0 / 3900.0 * 100.0, categories.getValue("商业"), 0.01)
    }

    @Test
    fun monthLabelIsChineseWhenRequested() {
        val result = WereadStats.compute(books, notes, days, WereadStats.RANGE_MONTH, now, true, utc)
        assertEquals("2026年12月", result.rangeLabel)
    }

    @Test
    fun weekRangeStartsOnMondayAndShowsSevenBars() {
        val result = WereadStats.compute(books, notes, days, WereadStats.RANGE_WEEK, now, false, utc)
        assertEquals(7, result.bars.size)
        assertEquals("Dec 14 – Dec 20", result.rangeLabel)
        assertEquals(600L, result.bars[4].seconds)
        assertEquals(1200L, result.bars[3].seconds)
        assertEquals(300L, result.bars[2].seconds)
        assertEquals(2100L, result.summary.totalSeconds)
        assertEquals(3, result.summary.readDays)
        assertEquals(0, result.bars[0].seconds)
    }

    @Test
    fun yearRangeBuildsTwelveMonthsAndExcludesLastYear() {
        val result = WereadStats.compute(books, notes, days, WereadStats.RANGE_YEAR, now, false, utc)
        assertEquals(12, result.bars.size)
        assertEquals("2026", result.rangeLabel)
        assertEquals(3900L, result.bars[11].seconds)
        assertEquals(3900L, result.summary.totalSeconds)
        assertEquals(3, result.summary.notes)
    }

    @Test
    fun allRangeSpansYearsAndFallsBackToBookTotals() {
        val result = WereadStats.compute(books, notes, days, WereadStats.RANGE_ALL, now, false, utc)
        assertEquals(2, result.bars.size)
        assertEquals("2025", result.bars[0].label)
        assertEquals(3600L, result.bars[0].seconds)
        assertEquals("2026", result.bars[1].label)
        assertEquals(3900L, result.bars[1].seconds)
        assertEquals(7500L, result.summary.totalSeconds)
        assertEquals(4, result.summary.notes)

        val fallback = WereadStats.compute(
            books = books + WereadBook(id = "weread:b3", bookId = "b3", title = "Gamma", readingTime = 500, category = "认知"),
            notes = emptyList(),
            days = emptyList(),
            rangeKey = WereadStats.RANGE_ALL,
            nowMillis = now,
            zh = false,
            timeZone = utc,
        )
        assertEquals(1500L, fallback.summary.totalSeconds)
        assertEquals(2, fallback.summary.booksRead)
        assertTrue(fallback.topBooks.any { it.title == "Alpha" && it.seconds == 1000L })
        assertTrue(fallback.topBooks.any { it.title == "Gamma" && it.seconds == 500L })
    }

    @Test
    fun heatmapHourlyActivityAndAuthorRankUseRealCachedFieldsOnly() {
        val authoredBooks = listOf(
            WereadBook(id = "weread:b1", bookId = "b1", title = "Alpha", author = "Alice", category = "认知"),
            WereadBook(id = "weread:b2", bookId = "b2", title = "Beta", author = "Bob", category = "商业"),
            WereadBook(id = "weread:b3", bookId = "b3", title = "Gamma", author = "   ", category = "科技"),
        )
        val extraDays = days + WereadReadingDay("b3", 20261215, 900)
        val result = WereadStats.compute(authoredBooks, notes, extraDays, WereadStats.RANGE_MONTH, now, false, utc)

        assertEquals(365, result.heatmap.size)
        val dec17 = result.heatmap.first { it.day == 20261217 }
        val dec02 = result.heatmap.first { it.day == 20261202 }
        val jan01 = result.heatmap.first { it.day == 20260101 }
        assertEquals(1200L, dec17.seconds)
        assertEquals(3, dec17.level)
        assertEquals(1800L, dec02.seconds)
        assertEquals(4, dec02.level)
        assertEquals(0L, jan01.seconds)
        assertEquals(0, jan01.level)

        assertEquals(24, result.hourlyActivity.size)
        assertEquals(1, result.hourlyActivity[9].count)
        assertEquals(2, result.hourlyActivity[10].count)
        assertEquals(0, result.hourlyActivity[3].count)

        assertEquals(2, result.authors.size)
        assertEquals("Bob", result.authors[0].author)
        assertEquals(2100L, result.authors[0].seconds)
        assertEquals(1, result.authors[0].bookCount)
        assertEquals("Alice", result.authors[1].author)
        assertEquals(1800L, result.authors[1].seconds)

        // WereadBook caches no publisher field, so publishers must stay empty.
        assertTrue(result.publishers.isEmpty())
    }
}
