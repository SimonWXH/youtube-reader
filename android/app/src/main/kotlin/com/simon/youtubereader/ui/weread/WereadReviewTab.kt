package com.simon.youtubereader.ui.weread

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Clear
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.simon.youtubereader.R
import com.simon.youtubereader.data.WereadNote
import com.simon.youtubereader.data.WereadNoteKind
import com.simon.youtubereader.data.WereadSnapshot
import com.simon.youtubereader.data.WereadTime
import java.util.Calendar
import java.util.Locale

private const val REVIEW_RANDOM = "random"
private const val REVIEW_BY_BOOK = "book"
private const val REVIEW_BY_MONTH = "month"

@Composable
fun WereadReviewTab(
    snapshot: WereadSnapshot,
    nowMillis: Long = System.currentTimeMillis(),
    modifier: Modifier = Modifier,
) {
    val locale = rememberWereadLocale()
    var mode by rememberSaveable { mutableStateOf(REVIEW_RANDOM) }
    var search by rememberSaveable { mutableStateOf("") }
    val today = remember(nowMillis) { WereadTime.todayDay(nowMillis) }
    var selectedDay by rememberSaveable { mutableIntStateOf(today) }
    var recallOffset by rememberSaveable { mutableIntStateOf(0) }
    var selectedBookId by rememberSaveable { mutableStateOf("") }

    val booksById = remember(snapshot.books) { snapshot.books.associateBy { it.bookId } }
    val noteCountsByDay = remember(snapshot.notes) {
        snapshot.notes.mapNotNull { n ->
            val day = WereadTime.dayFromTimestamp(n.createTime)
            if (day > 0) day to n else null
        }.groupBy({ it.first }, { it.second })
    }
    val highlights = remember(snapshot.notes) {
        snapshot.notes.filter { it.kind == WereadNoteKind.HIGHLIGHT && it.content.trim().isNotEmpty() }
    }
    val calendar = remember(nowMillis) {
        val cal = Calendar.getInstance().apply { timeInMillis = nowMillis }
        val year = cal.get(Calendar.YEAR)
        val month = cal.get(Calendar.MONTH) + 1
        val firstDay = year * 10000 + month * 100 + 1
        val offset = WereadTime.mondayIndex(WereadTime.millisForDay(firstDay))
        val days = WereadTime.daysInMonth(year, month)
        val cells = ArrayList<Int>(42)
        repeat(offset) { cells += 0 }
        for (d in 1..days) cells += d
        while (cells.size % 7 != 0) cells += 0
        Triple(year, month, cells)
    }

    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item(key = "review-modes") {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                WereadFilterChip(
                    selected = mode == REVIEW_RANDOM,
                    onClick = { mode = REVIEW_RANDOM },
                    label = stringResource(R.string.weread_review_random),
                    modifier = Modifier.weight(1f),
                )
                WereadFilterChip(
                    selected = mode == REVIEW_BY_BOOK,
                    onClick = { mode = REVIEW_BY_BOOK },
                    label = stringResource(R.string.weread_review_by_book),
                    modifier = Modifier.weight(1f),
                )
                WereadFilterChip(
                    selected = mode == REVIEW_BY_MONTH,
                    onClick = { mode = REVIEW_BY_MONTH },
                    label = stringResource(R.string.weread_review_by_month),
                    modifier = Modifier.weight(1f),
                )
            }
        }

        item(key = "review-search") {
            OutlinedTextField(
                value = search,
                onValueChange = { search = it },
                placeholder = { Text(stringResource(R.string.weread_review_search_hint)) },
                leadingIcon = { Icon(Icons.Filled.Search, contentDescription = null) },
                trailingIcon = if (search.isNotEmpty()) {
                    {
                        IconButton(onClick = { search = "" }) {
                            Icon(Icons.Filled.Clear, stringResource(R.string.clear_search))
                        }
                    }
                } else {
                    null
                },
                shape = CircleShape,
                singleLine = true,
                modifier = Modifier.fillMaxWidth(),
            )
        }

        item(key = "review-calendar") {
            val (year, month, cells) = calendar
            val monthLabel = wereadMonthYearLabel(nowMillis, locale)
            val monthNoteDays = noteCountsByDay.keys.count { day ->
                WereadTime.yearOf(day) == year && WereadTime.monthOf(day) == month
            }
            Surface(
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(20.dp),
                color = MaterialTheme.colorScheme.surfaceContainerLow,
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
            ) {
                Column(
                    modifier = Modifier.padding(horizontal = 10.dp, vertical = 14.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth().padding(horizontal = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        WereadCardLabel(
                            text = stringResource(R.string.weread_review_calendar_title, monthLabel),
                            modifier = Modifier.weight(1f),
                        )
                        Text(
                            text = pluralStringResource(R.plurals.weread_review_calendar_month_count, monthNoteDays, monthNoteDays),
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    val weekdays = if (locale.language == "zh") {
                        listOf("一", "二", "三", "四", "五", "六", "日")
                    } else {
                        listOf("Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun")
                    }
                    Row(modifier = Modifier.fillMaxWidth()) {
                        weekdays.forEach { label ->
                            Box(modifier = Modifier.weight(1f).height(20.dp), contentAlignment = Alignment.Center) {
                                Text(
                                    text = label,
                                    style = MaterialTheme.typography.labelSmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    maxLines = 1,
                                )
                            }
                        }
                    }
                    cells.chunked(7).forEachIndexed { rowIndex, row ->
                        Row(modifier = Modifier.fillMaxWidth()) {
                            row.forEachIndexed { colIndex, day ->
                                if (day == 0) {
                                    Box(modifier = Modifier.weight(1f).height(48.dp))
                                } else {
                                    val fullDay = year * 10000 + month * 100 + day
                                    val count = noteCountsByDay[fullDay]?.size ?: 0
                                    val selected = selectedDay == fullDay
                                    val container = when {
                                        count >= 3 -> MaterialTheme.colorScheme.primaryContainer
                                        count == 2 -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.65f)
                                        count == 1 -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.38f)
                                        else -> MaterialTheme.colorScheme.surfaceContainerHigh
                                    }
                                    val ink = if (count > 0) {
                                        MaterialTheme.colorScheme.onPrimaryContainer
                                    } else {
                                        MaterialTheme.colorScheme.onSurfaceVariant
                                    }
                                    Box(
                                        modifier = Modifier
                                            .weight(1f)
                                            .height(48.dp)
                                            .clip(CircleShape)
                                            .clickable(role = Role.Button) { selectedDay = fullDay },
                                        contentAlignment = Alignment.Center,
                                    ) {
                                        Box(
                                            modifier = Modifier
                                                .fillMaxSize()
                                                .padding(2.dp)
                                                .clip(RoundedCornerShape(10.dp))
                                                .background(container),
                                            contentAlignment = Alignment.Center,
                                        ) {
                                            Text(
                                                text = day.toString(),
                                                style = MaterialTheme.typography.labelSmall.copy(fontFeatureSettings = "tnum"),
                                                color = ink,
                                                fontWeight = if (count > 0) FontWeight.SemiBold else FontWeight.Normal,
                                            )
                                        }
                                        if (selected) {
                                            Box(
                                                modifier = Modifier
                                                    .fillMaxSize()
                                                    .padding(1.dp)
                                                    .clip(RoundedCornerShape(12.dp)),
                                            ) {
                                                Surface(
                                                    modifier = Modifier.fillMaxSize(),
                                                    shape = RoundedCornerShape(12.dp),
                                                    color = Color.Transparent,
                                                    border = BorderStroke(1.5.dp, MaterialTheme.colorScheme.primary),
                                                    content = {},
                                                )
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }

        if (search.trim().isNotEmpty()) {
            item(key = "review-search-results") {
                val query = search.trim().lowercase(Locale.ROOT)
                val matches = snapshot.notes.filter { n ->
                    val book = booksById[n.bookId]
                    val hay = buildString {
                        append(n.content)
                        append(' ')
                        append(n.abstract)
                        append(' ')
                        append(n.chapterName)
                        if (book != null) {
                            append(' ')
                            append(book.title)
                            append(' ')
                            append(book.author)
                        }
                    }.lowercase(Locale.ROOT)
                    hay.contains(query)
                }
                WereadCard {
                    WereadCardLabel(stringResource(R.string.weread_review_search_results))
                    if (matches.isEmpty()) {
                        WereadEmptyHint(stringResource(R.string.weread_review_search_empty))
                    } else {
                        Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                            matches.take(30).forEach { note ->
                                WereadNoteRow(note, booksById[note.bookId], locale)
                            }
                        }
                    }
                }
            }
        } else {
            when (mode) {
                REVIEW_BY_BOOK -> {
                    item(key = "review-book-chips") {
                        if (snapshot.books.isEmpty()) {
                            WereadEmptyHint(stringResource(R.string.weread_review_by_book_empty))
                        } else {
                            val selected = snapshot.books.firstOrNull { it.bookId == selectedBookId }
                                ?: snapshot.books.first()
                            LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                items(snapshot.books, key = { it.id }) { book ->
                                    val active = book.bookId == selected.bookId
                                    FilterChip(
                                        selected = active,
                                        onClick = { selectedBookId = book.bookId },
                                        shape = CircleShape,
                                        label = {
                                            Text(
                                                text = wereadBookTitle(book),
                                                style = MaterialTheme.typography.labelMedium,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis,
                                            )
                                        },
                                        modifier = Modifier.height(48.dp),
                                    )
                                }
                            }
                        }
                    }
                    item(key = "review-book-notes") {
                        val book = snapshot.books.firstOrNull { it.bookId == selectedBookId } ?: snapshot.books.firstOrNull()
                        if (book != null) {
                            val notes = snapshot.notes.filter { it.bookId == book.bookId }
                            WereadCard {
                                WereadCardLabel(wereadBookLabel(wereadBookTitle(book), book.author))
                                if (notes.isEmpty()) {
                                    WereadEmptyHint(stringResource(R.string.weread_review_book_notes_empty))
                                } else {
                                    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                                        notes.forEach { note -> WereadNoteRow(note, book, locale) }
                                    }
                                }
                            }
                        }
                    }
                }
                REVIEW_BY_MONTH -> {
                    item(key = "review-day-notes") {
                        val dayNotes = (noteCountsByDay[selectedDay] ?: emptyList())
                            .sortedWith(compareByDescending<WereadNote> { it.createTime }.thenBy { it.id })
                        WereadCard {
                            WereadCardLabel(
                                stringResource(R.string.weread_review_day_notes, wereadDayLabel(selectedDay, locale)),
                            )
                            if (dayNotes.isEmpty()) {
                                WereadEmptyHint(stringResource(R.string.weread_review_day_notes_empty))
                            } else {
                                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                                    dayNotes.forEach { note ->
                                        WereadNoteRow(note, booksById[note.bookId], locale)
                                    }
                                }
                            }
                        }
                    }
                }
                else -> {
                    item(key = "review-random-recall") {
                        WereadRecallCard(
                            highlights = highlights,
                            bookFor = { note -> booksById[note.bookId] },
                            offset = recallOffset,
                            onNextQuote = { recallOffset++ },
                            onNextBook = { recallOffset = nextBookRecallOffset(highlights, recallOffset) },
                        )
                    }
                }
            }

            item(key = "review-on-this-day") {
                val monthDay = today % 10000
                val year = today / 10000
                val oldNotes = snapshot.notes.filter { n ->
                    val day = WereadTime.dayFromTimestamp(n.createTime)
                    day > 0 && day % 10000 == monthDay && day / 10000 < year
                }
                val oldYear = oldNotes.firstOrNull()?.let { WereadTime.dayFromTimestamp(it.createTime) / 10000 }
                WereadCard {
                    WereadCardLabel(
                        if (oldYear != null) {
                            stringResource(R.string.weread_review_on_this_day) + " · $oldYear"
                        } else {
                            stringResource(R.string.weread_review_on_this_day)
                        },
                    )
                    val first = oldNotes.firstOrNull()
                    if (first == null) {
                        WereadEmptyHint(stringResource(R.string.weread_review_on_this_day_empty))
                    } else {
                        WereadNoteRow(first, booksById[first.bookId], locale)
                    }
                }
            }
        }

        item(key = "review-spacer") { Spacer(Modifier.height(12.dp)) }
    }
}
