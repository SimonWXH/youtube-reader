package com.simon.youtubereader.ui.weread

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.simon.youtubereader.R
import com.simon.youtubereader.data.WereadBook
import com.simon.youtubereader.data.WereadMetricToggles
import com.simon.youtubereader.data.WereadNote
import com.simon.youtubereader.data.WereadNoteKind
import com.simon.youtubereader.data.WereadSnapshot
import com.simon.youtubereader.data.WereadStats
import com.simon.youtubereader.data.WereadTime
import com.simon.youtubereader.ui.folioStaggeredEnter
import com.simon.youtubereader.ui.rememberFolioStaggerActive
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

@Composable
fun WereadTodayTab(
    snapshot: WereadSnapshot,
    metricToggles: WereadMetricToggles = WereadMetricToggles(),
    nowMillis: Long = System.currentTimeMillis(),
    onOpenBook: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    val locale = rememberWereadLocale()
    val summary = remember(snapshot.books, snapshot.notes, snapshot.readingDays, nowMillis) {
        WereadStats.todaySummary(snapshot.books, snapshot.notes, snapshot.readingDays, nowMillis)
    }
    val highlights = remember(snapshot.notes) {
        snapshot.notes.filter { it.kind == WereadNoteKind.HIGHLIGHT && it.content.trim().isNotEmpty() }
    }
    var recallOffset by rememberSaveable { mutableIntStateOf(0) }
    val dateLabel = if (locale.language == "zh") {
        SimpleDateFormat("M月d日 EEE", Locale.CHINA).format(Date(nowMillis))
    } else {
        SimpleDateFormat("EEE, MMM d", Locale.US).format(Date(nowMillis))
    }
    val cacheLabel = if (snapshot.lastSyncedAt > 0L) {
        val stamp = SimpleDateFormat("MM-dd HH:mm", Locale.US).format(Date(snapshot.lastSyncedAt))
        stringResource(R.string.weread_cached_notes_synced, snapshot.notes.size, stamp)
    } else {
        stringResource(R.string.weread_cached_notes, snapshot.notes.size)
    }
    val todayParts = listOfNotNull(
        pluralStringResource(R.plurals.weread_today_highlights, summary.todayHighlights, summary.todayHighlights),
        pluralStringResource(R.plurals.weread_today_thoughts, summary.todayThoughts, summary.todayThoughts),
        summary.streakDays.takeIf { it > 0 }?.let { stringResource(R.string.weread_today_streak, it) },
    )
    val staggerResetKey = "weread-today"
    val staggerActive = rememberFolioStaggerActive(resetKey = staggerResetKey)

    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item(key = "today-hero") {
            WereadHeroCard(
                modifier = Modifier.folioStaggeredEnter(
                    index = 0,
                    resetKey = staggerResetKey,
                    animate = staggerActive,
                ),
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = stringResource(R.string.weread_today_reading, dateLabel),
                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp, lineHeight = 14.sp),
                        color = MaterialTheme.colorScheme.onPrimaryContainer.copy(alpha = 0.78f),
                        fontWeight = FontWeight.Medium,
                        modifier = Modifier.weight(1f),
                    )
                    Text(
                        text = cacheLabel,
                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp, lineHeight = 14.sp),
                        color = MaterialTheme.colorScheme.onPrimaryContainer.copy(alpha = 0.78f),
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                Text(
                    text = wereadDuration(summary.todaySeconds),
                    style = MaterialTheme.typography.headlineSmall.copy(
                        fontSize = 28.sp,
                        lineHeight = 30.8.sp,
                        letterSpacing = (-0.7).sp,
                        fontFeatureSettings = "tnum",
                    ),
                    fontWeight = FontWeight.SemiBold,
                )
                Text(
                    text = todayParts.joinToString(" · "),
                    style = MaterialTheme.typography.bodySmall.copy(fontSize = 12.sp, lineHeight = 16.5.sp),
                    color = MaterialTheme.colorScheme.onPrimaryContainer.copy(alpha = 0.82f),
                )
            }
        }

        item(key = "today-recall") {
            WereadRecallCard(
                highlights = highlights,
                bookFor = { note: WereadNote -> snapshot.book(note.bookId) },
                offset = recallOffset,
                onNextQuote = { recallOffset++ },
                onNextBook = { recallOffset = nextBookRecallOffset(highlights, recallOffset) },
                modifier = Modifier.folioStaggeredEnter(
                    index = 1,
                    resetKey = staggerResetKey,
                    animate = staggerActive,
                ),
            )
        }

        item(key = "today-book") {
            val book = summary.openedBook
            WereadCard(
                modifier = Modifier
                    .folioStaggeredEnter(
                        index = 2,
                        resetKey = staggerResetKey,
                        animate = staggerActive,
                    )
                    .then(
                        if (book != null) {
                            Modifier.clickable { onOpenBook(book.bookId) }
                        } else {
                            Modifier
                        },
                    ),
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    WereadCardLabel(stringResource(R.string.weread_today_opened))
                    if (book != null) {
                        Text(
                            text = "${book.readingProgress}%",
                            style = MaterialTheme.typography.labelSmall.copy(fontFeatureSettings = "tnum", fontSize = 11.sp),
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
                if (book == null) {
                    WereadEmptyHint(stringResource(R.string.weread_today_no_book))
                } else {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        WereadCover(
                            title = wereadBookTitle(book),
                            coverUrl = book.coverUrl,
                            modifier = Modifier.width(40.dp).height(55.dp),
                        )
                        Spacer(Modifier.width(12.dp))
                        Column(
                            modifier = Modifier.weight(1f),
                            verticalArrangement = Arrangement.spacedBy(5.dp),
                        ) {
                            Text(
                                text = wereadBookLabel(wereadBookTitle(book)),
                                style = MaterialTheme.typography.titleSmall,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            val todayMins = (summary.todaySeconds / 60L).coerceAtLeast(0L)
                            val subParts = listOfNotNull(
                                book.author.takeIf { it.isNotBlank() },
                                if (todayMins > 0L) {
                                    if (locale.language == "zh") "已读 $todayMins 分钟" else "$todayMins min today"
                                } else null,
                            )
                            if (subParts.isNotEmpty()) {
                                Text(
                                    text = subParts.joinToString(" · "),
                                    style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.5.sp),
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                            WereadProgressBar(progress = book.readingProgress)
                        }
                    }
                }
            }
        }

        if (summary.todayNotes.isNotEmpty()) {
            item(key = "today-traces") {
                WereadCard(
                    modifier = Modifier.folioStaggeredEnter(
                        index = 3,
                        resetKey = staggerResetKey,
                        animate = staggerActive,
                    ),
                ) {
                    WereadCardLabel(stringResource(R.string.weread_today_traces))
                    val booksById = remember(snapshot.books) { snapshot.books.associateBy { it.bookId } }
                    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        summary.todayNotes.forEach { note ->
                            val text = wereadNoteText(note)
                            if (text.isNotEmpty()) {
                                Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                    Text(text = text, style = MaterialTheme.typography.bodyMedium)
                                    WereadNoteMeta(note, booksById[note.bookId], locale)
                                }
                            }
                        }
                    }
                }
            }
        }

        item(key = "today-spacer") { Spacer(Modifier.height(24.dp)) }
    }
}
