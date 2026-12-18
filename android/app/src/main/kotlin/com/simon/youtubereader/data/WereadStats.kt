package com.simon.youtubereader.data

import java.text.SimpleDateFormat
import java.util.Calendar
import java.util.Date
import java.util.Locale
import java.util.TimeZone

data class WereadBar(val label: String, val seconds: Long)

data class WereadStatsSummary(
    val totalSeconds: Long,
    val averageSeconds: Long,
    val readDays: Int,
    val booksRead: Int,
    val finished: Int,
    val notes: Int,
)

data class WereadTopBook(val title: String, val seconds: Long)

data class WereadCategoryShare(val title: String, val percent: Double)

data class WereadStatsResult(
    val summary: WereadStatsSummary,
    val bars: List<WereadBar>,
    val topBooks: List<WereadTopBook>,
    val categories: List<WereadCategoryShare>,
    val rangeLabel: String,
    val rangeKey: String,
)

/** Today's reading numbers, shared by the Today tab header and its cards. */
data class WereadTodaySummary(
    val todaySeconds: Long,
    val todayHighlights: Int,
    val todayThoughts: Int,
    val streakDays: Int,
    val todayNotes: List<WereadNote>,
    val openedBook: WereadBook?,
)

/**
 * Pure statistics ported from `wereadTodayView` and `wereadStatsData` in
 * `workspace_weread_ui.go`. Keeping it free of Compose and Android lets the
 * JVM tests compare every range with the macOS behavior.
 */
object WereadStats {
    const val RANGE_WEEK = "week"
    const val RANGE_MONTH = "month"
    const val RANGE_YEAR = "year"
    const val RANGE_ALL = "all"

    fun todaySummary(
        books: List<WereadBook>,
        notes: List<WereadNote>,
        days: List<WereadReadingDay>,
        nowMillis: Long = System.currentTimeMillis(),
        timeZone: TimeZone = TimeZone.getDefault(),
    ): WereadTodaySummary {
        val today = WereadTime.todayDay(nowMillis, timeZone)
        var todaySeconds = 0L
        val todayByBook = HashMap<String, Long>()
        val readDaySet = HashSet<Int>()
        for (d in days) {
            if (d.seconds > 0) readDaySet += d.day
            if (d.day == today) {
                todaySeconds += d.seconds
                todayByBook[d.bookId] = (todayByBook[d.bookId] ?: 0L) + d.seconds
            }
        }
        val todayNotes = notes.filter { WereadTime.dayFromTimestamp(it.createTime, timeZone) == today }
        val highlights = todayNotes.count { it.kind == WereadNoteKind.HIGHLIGHT }
        val thoughts = todayNotes.count { it.kind == WereadNoteKind.THOUGHT }
        var streak = 0
        var cursor = today
        while (readDaySet.contains(cursor)) {
            streak++
            cursor = WereadTime.addDays(cursor, -1, timeZone)
        }
        val opened = openedBookToday(books, today, todayByBook)
        return WereadTodaySummary(todaySeconds, highlights, thoughts, streak, todayNotes, opened)
    }

    fun openedBookToday(
        books: List<WereadBook>,
        today: Int,
        todayByBook: Map<String, Long>,
    ): WereadBook? {
        var bestId = ""
        var bestSeconds = 0L
        for ((id, secs) in todayByBook) {
            if (secs > bestSeconds) {
                bestSeconds = secs
                bestId = id
            }
        }
        if (bestId.isEmpty()) {
            books.firstOrNull { it.lastReadDate == today.toLong() }?.let { return it }
        } else {
            books.firstOrNull { it.bookId == bestId }?.let { return it }
        }
        return books.firstOrNull()
    }

    fun compute(
        books: List<WereadBook>,
        notes: List<WereadNote>,
        days: List<WereadReadingDay>,
        rangeKey: String,
        nowMillis: Long = System.currentTimeMillis(),
        zh: Boolean = false,
        timeZone: TimeZone = TimeZone.getDefault(),
    ): WereadStatsResult {
        val range = when (rangeKey) {
            RANGE_WEEK, RANGE_YEAR, RANGE_ALL -> rangeKey
            else -> RANGE_MONTH
        }
        val today = WereadTime.todayDay(nowMillis, timeZone)
        val secondsByDay = HashMap<Int, Long>()
        val secondsByBook = HashMap<String, Long>()
        val secondsByCategory = HashMap<String, Long>()
        for (d in days) {
            if (d.seconds <= 0) continue
            secondsByDay[d.day] = (secondsByDay[d.day] ?: 0L) + d.seconds
            secondsByBook[d.bookId] = (secondsByBook[d.bookId] ?: 0L) + d.seconds
            val category = books.firstOrNull { it.bookId == d.bookId }?.category.orEmpty()
            if (category.isNotEmpty()) {
                secondsByCategory[category] = (secondsByCategory[category] ?: 0L) + d.seconds
            }
        }

        val cal = Calendar.getInstance(timeZone).apply { timeInMillis = nowMillis }
        val year = cal.get(Calendar.YEAR)
        val month = cal.get(Calendar.MONTH) + 1
        var startDay = 0
        var endDay = today
        val bars = ArrayList<WereadBar>()
        val rangeLabel: String
        when (range) {
            RANGE_WEEK -> {
                val monday = WereadTime.startOfWeekMonday(nowMillis, timeZone)
                startDay = monday
                val sunday = WereadTime.addDays(monday, 6, timeZone)
                rangeLabel = if (zh) {
                    "${WereadTime.yearOf(monday)}年${WereadTime.monthOf(monday)}月${WereadTime.dayOf(monday)}日 – ${WereadTime.dayOf(sunday)}日"
                } else {
                    "${monthDayLabel(monday, timeZone, Locale.US)} – ${monthDayLabel(sunday, timeZone, Locale.US)}"
                }
                for (i in 0 until 7) {
                    val day = WereadTime.addDays(monday, i, timeZone)
                    val label = weekdayLabel(day, zh, timeZone, short = true)
                    bars += WereadBar(label, secondsByDay[day] ?: 0L)
                }
            }
            RANGE_YEAR -> {
                startDay = year * 10000 + 101
                rangeLabel = if (zh) "${year}年" else year.toString()
                for (m in 1..12) {
                    var sum = 0L
                    for ((day, secs) in secondsByDay) {
                        if (day / 100 == year * 100 + m) sum += secs
                    }
                    bars += WereadBar(m.toString(), sum)
                }
            }
            RANGE_ALL -> {
                startDay = 0
                rangeLabel = if (zh) "全部" else "All time"
                val years = HashMap<Int, Long>()
                var earliest = 0
                for ((day, secs) in secondsByDay) {
                    val y = day / 10000
                    years[y] = (years[y] ?: 0L) + secs
                    if (earliest == 0 || y < earliest) earliest = y
                }
                if (earliest == 0) earliest = year
                for (y in earliest..year) {
                    bars += WereadBar(y.toString(), years[y] ?: 0L)
                }
                startDay = earliest * 10000 + 101
            }
            else -> {
                startDay = year * 10000 + month * 100 + 1
                val daysInMonth = WereadTime.daysInMonth(year, month)
                rangeLabel = if (zh) "${year}年${month}月" else {
                    SimpleDateFormat("MMMM yyyy", Locale.US).format(Date(nowMillis))
                }
                for (d in 1..daysInMonth) {
                    val day = year * 10000 + month * 100 + d
                    bars += WereadBar(d.toString(), secondsByDay[day] ?: 0L)
                }
            }
        }

        fun inRange(day: Int): Boolean {
            if (day <= 0) return false
            if (startDay != 0 && day < startDay) return false
            return day <= endDay
        }

        var total = 0L
        val readDaySet = HashSet<Int>()
        for ((day, secs) in secondsByDay) {
            if (inRange(day)) {
                total += secs
                readDaySet += day
            }
        }
        val byBook = HashMap<String, Long>()
        val bookSet = HashSet<String>()
        val byCategory = HashMap<String, Long>()
        for (d in days) {
            if (d.seconds <= 0 || !inRange(d.day)) continue
            byBook[d.bookId] = (byBook[d.bookId] ?: 0L) + d.seconds
            bookSet += d.bookId
            val category = books.firstOrNull { it.bookId == d.bookId }?.category.orEmpty()
            if (category.isNotEmpty()) {
                byCategory[category] = (byCategory[category] ?: 0L) + d.seconds
            }
        }
        // Books synced before daily rows existed still contribute their total
        // in the all-time view, as the macOS page does.
        if (range == RANGE_ALL && total == 0L) {
            for (b in books) {
                if (b.readingTime > 0) {
                    total += b.readingTime
                    byBook[b.bookId] = (byBook[b.bookId] ?: 0L) + b.readingTime
                    bookSet += b.bookId
                    if (b.category.isNotEmpty()) {
                        byCategory[b.category] = (byCategory[b.category] ?: 0L) + b.readingTime
                    }
                }
            }
        }
        val finished = books.count { it.finished }
        val notesCount = notes.count { n ->
            range == RANGE_ALL || inRange(WereadTime.dayFromTimestamp(n.createTime, timeZone))
        }
        val daysElapsed = if (startDay > 0) {
            val start = WereadTime.millisForDay(startDay, timeZone)
            val end = WereadTime.millisForDay(today, timeZone)
            val elapsed = ((end - start) / (24L * 3600_000L)).toInt() + 1
            elapsed.coerceAtLeast(1)
        } else {
            readDaySet.size.coerceAtLeast(1)
        }
        val summary = WereadStatsSummary(
            totalSeconds = total,
            averageSeconds = total / daysElapsed,
            readDays = readDaySet.size,
            booksRead = bookSet.size,
            finished = finished,
            notes = notesCount,
        )
        val topBooks = byBook.entries
            .map { (bookId, secs) ->
                WereadTopBook(
                    title = books.firstOrNull { it.bookId == bookId }?.title?.trim().orEmpty().ifEmpty { bookId },
                    seconds = secs,
                )
            }
            .sortedWith(compareByDescending<WereadTopBook> { it.seconds }.thenBy { it.title })
        val categories = if (byCategory.isEmpty()) {
            emptyList()
        } else {
            val catTotal = byCategory.values.sum()
            if (catTotal <= 0L) emptyList() else byCategory.entries
                .map { (title, secs) -> WereadCategoryShare(title, secs.toDouble() * 100.0 / catTotal.toDouble()) }
                .sortedWith(compareByDescending<WereadCategoryShare> { it.percent }.thenBy { it.title })
        }
        return WereadStatsResult(summary, bars, topBooks, categories, rangeLabel, range)
    }

    private fun monthDayLabel(day: Int, timeZone: TimeZone, locale: Locale): String {
        val cal = Calendar.getInstance(timeZone).apply { timeInMillis = WereadTime.millisForDay(day, timeZone) }
        return SimpleDateFormat("MMM d", locale).format(cal.time)
    }

    private fun weekdayLabel(day: Int, zh: Boolean, timeZone: TimeZone, short: Boolean): String {
        val cal = Calendar.getInstance(timeZone).apply { timeInMillis = WereadTime.millisForDay(day, timeZone) }
        if (zh) {
            val names = listOf("星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六")
            return names[cal.get(Calendar.DAY_OF_WEEK) - 1]
        }
        return SimpleDateFormat(if (short) "EEE" else "EEEE", Locale.US).format(cal.time)
    }
}
