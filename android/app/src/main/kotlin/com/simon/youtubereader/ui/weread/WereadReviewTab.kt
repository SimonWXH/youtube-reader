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
import androidx.compose.foundation.layout.aspectRatio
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
import androidx.compose.ui.unit.sp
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

    val sortedNotes = remember(snapshot.notes) {
        snapshot.notes
            .filter { it.content.trim().isNotEmpty() || it.abstract.trim().isNotEmpty() }
            .sortedWith(compareByDescending<WereadNote> { it.createTime }.thenBy { it.id })
    }

    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        if (sortedNotes.isEmpty()) {
            item(key = "review-empty") {
                WereadCard {
                    WereadEmptyHint(stringResource(R.string.weread_review_on_this_day_empty))
                }
            }
        } else {
            items(sortedNotes.take(40), key = { it.id }) { note ->
                val book = booksById[note.bookId]
                val quoteText = wereadNoteText(note)
                val kindLabel = when (note.kind) {
                    WereadNoteKind.THOUGHT -> if (locale.language == "zh") "想法" else "Thought"
                    else -> if (locale.language == "zh") "划线" else "Highlight"
                }
                val timeLabel = if (note.createTime > 0L) {
                    val millis = if (note.createTime < 1_000_000_000_000L) note.createTime * 1000L else note.createTime
                    java.text.SimpleDateFormat("yyyy/MM/dd HH:mm", locale).format(java.util.Date(millis))
                } else {
                    val day = WereadTime.dayFromTimestamp(note.createTime)
                    if (day > 0) wereadDayLabel(day, locale) else ""
                }
                WereadCard {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                        verticalAlignment = Alignment.Top,
                    ) {
                        WereadCover(
                            title = book?.let { wereadBookTitle(it) }.orEmpty(),
                            coverUrl = book?.coverUrl.orEmpty(),
                            modifier = Modifier
                                .height(73.dp)
                                .aspectRatio(244f / 340f),
                        )
                        Column(
                            modifier = Modifier.weight(1f),
                            verticalArrangement = Arrangement.spacedBy(6.dp),
                        ) {
                            Text(
                                text = listOf(kindLabel, timeLabel).filter { it.isNotBlank() }.joinToString(" · "),
                                style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.5.sp, lineHeight = 14.sp),
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                            Text(
                                text = quoteText,
                                style = MaterialTheme.typography.bodyMedium.copy(
                                    fontFamily = androidx.compose.ui.text.font.FontFamily.Serif,
                                    fontSize = 13.5.sp,
                                    lineHeight = 21.9.sp,
                                ),
                                color = MaterialTheme.colorScheme.onSurface,
                                maxLines = 4,
                                overflow = TextOverflow.Ellipsis,
                            )
                            if (book != null) {
                                val rawTitle = wereadBookTitle(book)
                                val bookDisplay = if (rawTitle.isNotBlank()) "《$rawTitle》" else ""
                                Text(
                                    text = listOf(bookDisplay, book.author)
                                        .filter { it.isNotBlank() }
                                        .joinToString(" · "),
                                    style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp, lineHeight = 15.sp),
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                        }
                    }
                }
            }
        }
        item(key = "review-spacer") { Spacer(Modifier.height(16.dp)) }
    }
}
