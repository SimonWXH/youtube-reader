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
import com.simon.youtubereader.R
import com.simon.youtubereader.data.WereadBook
import com.simon.youtubereader.data.WereadMetricToggles
import com.simon.youtubereader.data.WereadNote
import com.simon.youtubereader.data.WereadNoteKind
import com.simon.youtubereader.data.WereadSnapshot
import com.simon.youtubereader.data.WereadStats
import com.simon.youtubereader.data.WereadTime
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

    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item(key = "today-hero") {
            WereadHeroCard {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = stringResource(R.string.weread_today_reading, dateLabel),
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.primary,
                        fontWeight = FontWeight.SemiBold,
                        modifier = Modifier.weight(1f),
                    )
                    Text(
                        text = cacheLabel,
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onPrimaryContainer.copy(alpha = 0.78f),
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                Text(
                    text = wereadDuration(summary.todaySeconds),
                    style = MaterialTheme.typography.headlineSmall.copy(fontFeatureSettings = "tnum"),
                    fontWeight = FontWeight.Bold,
                )
                Text(
                    text = todayParts.joinToString(" · "),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onPrimaryContainer.copy(alpha = 0.82f),
                )
            }
        }

        if (metricToggles.weekly || metricToggles.avg || metricToggles.recap || metricToggles.rate) {
            item(key = "today-last-session") {
                val book = summary.openedBook
                val progressText = book?.let { "${it.readingProgress}%" } ?: "—"
                val highlightTotal = summary.todayHighlights + summary.todayThoughts
                WereadCard {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        WereadCardLabel(stringResource(R.string.weread_last_session_title))
                        WereadBadge(
                            text = stringResource(R.string.weread_metrics_real_badge),
                            container = MaterialTheme.colorScheme.secondaryContainer,
                            content = MaterialTheme.colorScheme.onSecondaryContainer,
                        )
                    }
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        if (metricToggles.weekly) {
                            WereadMetricMiniCell(
                                label = stringResource(R.string.weread_metric_duration_short),
                                value = wereadDuration(summary.todaySeconds, short = true),
                                modifier = Modifier.weight(1f),
                            )
                        }
                        if (metricToggles.recap) {
                            WereadMetricMiniCell(
                                label = stringResource(R.string.weread_metric_streak_short),
                                value = "${summary.streakDays}d",
                                modifier = Modifier.weight(1f),
                            )
                        }
                        if (metricToggles.rate) {
                            WereadMetricMiniCell(
                                label = stringResource(R.string.weread_metric_progress_short),
                                value = progressText,
                                modifier = Modifier.weight(1f),
                            )
                        }
                        if (metricToggles.avg) {
                            WereadMetricMiniCell(
                                label = stringResource(R.string.weread_metric_notes_short),
                                value = highlightTotal.toString(),
                                modifier = Modifier.weight(1f),
                            )
                        }
                    }
                }
            }
        }

        item(key = "today-book") {
            val book = summary.openedBook
            WereadCard(
                modifier = if (book != null) {
                    Modifier.clickable { onOpenBook(book.bookId) }
                } else {
                    Modifier
                },
            ) {
                WereadCardLabel(stringResource(R.string.weread_today_opened))
                if (book == null) {
                    WereadEmptyHint(stringResource(R.string.weread_today_no_book))
                } else {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        WereadCover(
                            title = wereadBookTitle(book),
                            coverUrl = book.coverUrl,
                            modifier = Modifier.width(44.dp).height(60.dp),
                        )
                        Spacer(Modifier.width(12.dp))
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                text = wereadBookLabel(wereadBookTitle(book)),
                                style = MaterialTheme.typography.titleSmall,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                            )
                            Text(
                                text = if (book.author.isNotBlank()) {
                                    stringResource(R.string.weread_book_author_progress, book.author, book.readingProgress)
                                } else {
                                    stringResource(R.string.weread_book_progress, book.readingProgress)
                                },
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            Spacer(Modifier.height(6.dp))
                            WereadProgressBar(progress = book.readingProgress)
                        }
                    }
                }
            }
        }

        item(key = "today-recall") {
            WereadRecallCard(
                highlights = highlights,
                bookFor = { note: WereadNote -> snapshot.book(note.bookId) },
                offset = recallOffset,
                onNextQuote = { recallOffset++ },
                onNextBook = { recallOffset = nextBookRecallOffset(highlights, recallOffset) },
            )
        }

        item(key = "today-traces") {
            WereadCard {
                WereadCardLabel(stringResource(R.string.weread_today_traces))
                if (summary.todayNotes.isEmpty()) {
                    WereadEmptyHint(stringResource(R.string.weread_today_traces_empty))
                } else {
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

        item(key = "today-spacer") { Spacer(Modifier.height(12.dp)) }
    }
}
