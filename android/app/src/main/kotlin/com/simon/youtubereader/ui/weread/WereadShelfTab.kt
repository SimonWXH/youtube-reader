package com.simon.youtubereader.ui.weread

import android.content.Intent
import android.net.Uri
import android.widget.Toast
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items as gridItems
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.simon.youtubereader.R
import com.simon.youtubereader.data.WereadBook
import com.simon.youtubereader.data.WereadErrorKind
import com.simon.youtubereader.data.WereadLocalNote
import com.simon.youtubereader.data.WereadNote
import com.simon.youtubereader.data.WereadNoteKind
import com.simon.youtubereader.data.WereadPopularHighlight
import com.simon.youtubereader.data.WereadSnapshot
import com.simon.youtubereader.data.WereadTime
import com.simon.youtubereader.ui.pressFeedback
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

private const val SHELF_ALL = "all"
private const val SHELF_READING = "reading"
private const val SHELF_FINISHED = "finished"

private const val DETAIL_HIGHLIGHTS = "highlights"
private const val DETAIL_NOTES = "notes"
private const val DETAIL_POPULAR = "popular"
private const val DETAIL_REVIEWS = "reviews"

@Composable
fun WereadShelfTab(
    snapshot: WereadSnapshot,
    syncing: Boolean,
    detailBookId: String?,
    popularLoadingFor: String?,
    popularError: WereadErrorKind?,
    onOpenDetail: (String) -> Unit,
    onCloseDetail: () -> Unit,
    onSyncNotes: (String) -> Unit,
    onLoadPopular: (String) -> Unit,
    onAddLocalNote: (String, String) -> Unit,
    onDeleteLocalNote: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    if (detailBookId != null) {
        val book = snapshot.books.firstOrNull { it.bookId == detailBookId } ?: snapshot.books.firstOrNull()
        if (book != null) {
            WereadBookDetail(
                snapshot = snapshot,
                book = book,
                syncing = syncing,
                popularLoading = popularLoadingFor == book.bookId,
                popularError = popularError,
                onBack = onCloseDetail,
                onSyncNotes = { onSyncNotes(book.bookId) },
                onLoadPopular = { onLoadPopular(book.bookId) },
                onAddLocalNote = { content -> onAddLocalNote(book.bookId, content) },
                onDeleteLocalNote = onDeleteLocalNote,
                modifier = modifier,
            )
            return
        }
    }
    WereadShelfGrid(
        books = snapshot.books,
        onOpenDetail = onOpenDetail,
        modifier = modifier,
    )
}

@Composable
private fun WereadShelfGrid(
    books: List<WereadBook>,
    onOpenDetail: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    var filter by rememberSaveable { mutableStateOf(SHELF_ALL) }
    val readingCount = books.count { !it.finished }
    val finishedCount = books.count { it.finished }
    val visible = when (filter) {
        SHELF_READING -> books.filter { !it.finished }
        SHELF_FINISHED -> books.filter { it.finished }
        else -> books
    }
    Column(modifier = modifier.fillMaxSize()) {
        LazyRow(
            modifier = Modifier.fillMaxWidth(),
            contentPadding = PaddingValues(horizontal = 16.dp, vertical = 4.dp),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            item(key = "shelf-all") {
                FilterChip(
                    selected = filter == SHELF_ALL,
                    onClick = { filter = SHELF_ALL },
                    shape = CircleShape,
                    label = {
                        Text(
                            stringResource(R.string.weread_shelf_all, books.size),
                            style = MaterialTheme.typography.labelMedium.copy(fontFeatureSettings = "tnum"),
                        )
                    },
                    modifier = Modifier.height(48.dp),
                )
            }
            item(key = "shelf-reading") {
                FilterChip(
                    selected = filter == SHELF_READING,
                    onClick = { filter = SHELF_READING },
                    shape = CircleShape,
                    label = {
                        Text(
                            stringResource(R.string.weread_shelf_reading, readingCount),
                            style = MaterialTheme.typography.labelMedium.copy(fontFeatureSettings = "tnum"),
                        )
                    },
                    modifier = Modifier.height(48.dp),
                )
            }
            item(key = "shelf-finished") {
                FilterChip(
                    selected = filter == SHELF_FINISHED,
                    onClick = { filter = SHELF_FINISHED },
                    shape = CircleShape,
                    label = {
                        Text(
                            stringResource(R.string.weread_shelf_finished, finishedCount),
                            style = MaterialTheme.typography.labelMedium.copy(fontFeatureSettings = "tnum"),
                        )
                    },
                    modifier = Modifier.height(48.dp),
                )
            }
        }
        if (visible.isEmpty()) {
            Box(
                modifier = Modifier.fillMaxSize().padding(32.dp),
                contentAlignment = Alignment.Center,
            ) {
                WereadEmptyHint(stringResource(R.string.weread_shelf_empty))
            }
        } else {
            LazyVerticalGrid(
                columns = GridCells.Fixed(3),
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
                horizontalArrangement = Arrangement.spacedBy(12.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                gridItems(visible, key = { it.id }) { book ->
                    WereadBookGridCard(book = book, onClick = { onOpenDetail(book.bookId) })
                }
                item(span = { androidx.compose.foundation.lazy.grid.GridItemSpan(3) }) {
                    Spacer(Modifier.height(12.dp))
                }
            }
        }
    }
}

@Composable
private fun WereadBookGridCard(book: WereadBook, onClick: () -> Unit) {
    val interactionSource = remember { MutableInteractionSource() }
    Surface(
        modifier = Modifier
            .fillMaxWidth()
            .pressFeedback(interactionSource)
            .clip(RoundedCornerShape(16.dp))
            .clickable(interactionSource = interactionSource, indication = null, onClick = onClick),
        shape = RoundedCornerShape(16.dp),
        color = MaterialTheme.colorScheme.surfaceContainerLow,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
    ) {
        Column(
            modifier = Modifier.padding(8.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            WereadCover(
                title = wereadBookTitle(book),
                coverUrl = book.coverUrl,
                modifier = Modifier.fillMaxWidth().aspectRatio(3f / 4f),
            )
            Text(
                text = wereadBookTitle(book),
                style = MaterialTheme.typography.labelMedium,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            val highlightCount = if (book.noteCount == 0) book.bookmarkCount else book.noteCount
            Text(
                text = if (book.finished) {
                    stringResource(R.string.weread_shelf_meta_finished, highlightCount)
                } else {
                    stringResource(R.string.weread_shelf_meta_progress, book.readingProgress, highlightCount)
                },
                style = MaterialTheme.typography.labelSmall.copy(fontFeatureSettings = "tnum"),
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun WereadBookDetail(
    snapshot: WereadSnapshot,
    book: WereadBook,
    syncing: Boolean,
    popularLoading: Boolean,
    popularError: WereadErrorKind?,
    onBack: () -> Unit,
    onSyncNotes: () -> Unit,
    onLoadPopular: () -> Unit,
    onAddLocalNote: (String) -> Unit,
    onDeleteLocalNote: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    val locale = rememberWereadLocale()
    var detailTab by rememberSaveable(book.bookId) { mutableStateOf(DETAIL_HIGHLIGHTS) }
    var showNoteDialog by remember { mutableStateOf(false) }
    var noteDraft by remember { mutableStateOf("") }
    val highlights = snapshot.notesFor(book.bookId, WereadNoteKind.HIGHLIGHT)
    val thoughts = snapshot.notesFor(book.bookId, WereadNoteKind.THOUGHT)
    val reviews = snapshot.notesFor(book.bookId, WereadNoteKind.REVIEW)
    val localNotes = snapshot.localNotesFor(book.bookId)
    val popular = snapshot.popularByBook[book.bookId].orEmpty()
    val detailTabs = listOf(
        DETAIL_HIGHLIGHTS to stringResource(R.string.weread_detail_tab_highlights),
        DETAIL_NOTES to stringResource(R.string.weread_detail_tab_notes),
        DETAIL_POPULAR to stringResource(R.string.weread_detail_tab_popular),
        DETAIL_REVIEWS to stringResource(R.string.weread_detail_tab_reviews),
    )

    LaunchedEffect(book.bookId, detailTab, popularError, popularLoading, popular.size) {
        if (detailTab == DETAIL_POPULAR && popular.isEmpty() && !popularLoading && popularError == null) {
            onLoadPopular()
        }
    }

    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item(key = "detail-crumb") {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = stringResource(R.string.weread_detail_breadcrumb, wereadBookTitle(book)),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                TextButton(onClick = onBack, modifier = Modifier.height(48.dp)) {
                    Text(stringResource(R.string.weread_detail_back))
                }
            }
        }

        item(key = "detail-header") {
            WereadCard {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    WereadCover(
                        title = wereadBookTitle(book),
                        coverUrl = book.coverUrl,
                        modifier = Modifier.width(56.dp).height(76.dp),
                        textStyle = MaterialTheme.typography.labelMedium,
                    )
                    Spacer(Modifier.width(12.dp))
                    Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
                        Text(
                            text = wereadBookTitle(book),
                            style = MaterialTheme.typography.titleMedium,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                        )
                        if (book.author.isNotBlank()) {
                            Text(
                                text = book.author,
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        Text(
                            text = stringResource(
                                R.string.weread_detail_meta,
                                wereadDuration(book.readingTime),
                                book.readingProgress,
                            ),
                            style = MaterialTheme.typography.labelSmall.copy(fontFeatureSettings = "tnum"),
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        val notesCount = maxOf(book.reviewCount, thoughts.size + reviews.size + localNotes.size)
                        Text(
                            text = stringResource(
                                R.string.weread_detail_counts,
                                highlights.size,
                                notesCount,
                            ),
                            style = MaterialTheme.typography.labelSmall.copy(fontFeatureSettings = "tnum"),
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
                FlowRow(
                    modifier = Modifier.fillMaxWidth().padding(top = 4.dp),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    FilledTonalButton(
                        onClick = onSyncNotes,
                        enabled = !syncing,
                        modifier = Modifier.height(48.dp),
                    ) {
                        Text(
                            if (syncing) stringResource(R.string.weread_syncing)
                            else stringResource(R.string.weread_detail_sync_notes),
                        )
                    }
                    OutlinedButton(
                        onClick = {
                            val intent = Intent(
                                Intent.ACTION_VIEW,
                                Uri.parse("https://weread.qq.com/web/reader/${book.bookId}"),
                            ).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                            runCatching { context.startActivity(intent) }.onFailure {
                                Toast.makeText(context, R.string.error_open_link, Toast.LENGTH_SHORT).show()
                            }
                        },
                        modifier = Modifier.height(48.dp),
                    ) {
                        Text(stringResource(R.string.weread_detail_open))
                    }
                    OutlinedButton(
                        onClick = {
                            noteDraft = ""
                            showNoteDialog = true
                        },
                        modifier = Modifier.height(48.dp),
                    ) {
                        Text(stringResource(R.string.weread_detail_new_note))
                    }
                }
            }
        }

        item(key = "detail-tabs") {
            LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                items(detailTabs, key = { it.first }) { (key, label) ->
                    FilterChip(
                        selected = detailTab == key,
                        onClick = { detailTab = key },
                        shape = CircleShape,
                        label = {
                            Text(
                                label,
                                style = MaterialTheme.typography.labelMedium,
                                maxLines = 1,
                            )
                        },
                        modifier = Modifier.height(48.dp),
                    )
                }
            }
        }

        when (detailTab) {
            DETAIL_NOTES -> item(key = "detail-notes") {
                WereadCard {
                    if (localNotes.isEmpty() && thoughts.isEmpty()) {
                        WereadEmptyHint(stringResource(R.string.weread_detail_no_thoughts))
                    } else {
                        Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                            localNotes.forEach { note ->
                                WereadLocalNoteRow(
                                    note = note,
                                    onDelete = { onDeleteLocalNote(note.id) },
                                )
                            }
                            thoughts.forEach { note ->
                                WereadNoteRow(note, book, locale)
                            }
                        }
                    }
                }
            }
            DETAIL_POPULAR -> item(key = "detail-popular") {
                WereadCard {
                    when {
                        popularLoading -> WereadEmptyHint(stringResource(R.string.weread_detail_popular_loading))
                        popularError != null -> {
                            val message = when (popularError) {
                                WereadErrorKind.INVALID_COOKIE -> R.string.weread_error_cookie_invalid
                                WereadErrorKind.COOKIE_MISSING -> R.string.weread_error_cookie_missing
                                WereadErrorKind.COOKIE_EXPIRED -> R.string.weread_error_cookie_expired
                                WereadErrorKind.NETWORK -> R.string.weread_error_network
                                WereadErrorKind.SERVER -> R.string.weread_error_server
                            }
                            WereadEmptyHint(stringResource(message))
                            TextButton(onClick = onLoadPopular, modifier = Modifier.height(48.dp)) {
                                Text(stringResource(R.string.action_retry))
                            }
                        }
                        popular.isEmpty() -> WereadEmptyHint(stringResource(R.string.weread_detail_no_popular))
                        else -> Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                            popular.forEach { item -> WereadPopularRow(item) }
                        }
                    }
                }
            }
            DETAIL_REVIEWS -> item(key = "detail-reviews") {
                WereadCard {
                    if (reviews.isEmpty()) {
                        WereadEmptyHint(stringResource(R.string.weread_detail_no_reviews))
                    } else {
                        Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                            reviews.forEach { note -> WereadNoteRow(note, book, locale) }
                        }
                    }
                }
            }
            else -> item(key = "detail-highlights") {
                WereadCard {
                    if (highlights.isEmpty()) {
                        WereadEmptyHint(stringResource(R.string.weread_detail_no_highlights))
                    } else {
                        Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                            highlights.forEach { note -> WereadNoteRow(note, book, locale) }
                        }
                    }
                }
            }
        }

        item(key = "detail-spacer") { Spacer(Modifier.height(12.dp)) }
    }

    if (showNoteDialog) {
        AlertDialog(
            onDismissRequest = { showNoteDialog = false },
            title = { Text(stringResource(R.string.weread_detail_note_dialog_title)) },
            text = {
                OutlinedTextField(
                    value = noteDraft,
                    onValueChange = { noteDraft = it },
                    placeholder = { Text(stringResource(R.string.weread_detail_note_hint)) },
                    minLines = 3,
                    maxLines = 6,
                    modifier = Modifier.fillMaxWidth(),
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        val text = noteDraft.trim()
                        if (text.isNotEmpty()) {
                            onAddLocalNote(text)
                            detailTab = DETAIL_NOTES
                        }
                        showNoteDialog = false
                    },
                    enabled = noteDraft.trim().isNotEmpty(),
                    modifier = Modifier.height(48.dp),
                ) {
                    Text(stringResource(R.string.weread_detail_note_save))
                }
            },
            dismissButton = {
                TextButton(
                    onClick = { showNoteDialog = false },
                    modifier = Modifier.height(48.dp),
                ) {
                    Text(stringResource(R.string.weread_login_cancel))
                }
            },
        )
    }
}

@Composable
private fun WereadLocalNoteRow(note: WereadLocalNote, onDelete: () -> Unit) {
    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
        Text(text = note.content, style = MaterialTheme.typography.bodyMedium)
        Row(verticalAlignment = Alignment.CenterVertically) {
            val day = WereadTime.dayFromTimestamp(note.createdAt)
            val stamp = if (day > 0) {
                SimpleDateFormat("MM-dd HH:mm", Locale.US).format(Date(note.createdAt))
            } else {
                ""
            }
            WereadBadge(
                text = stringResource(R.string.weread_detail_note_local),
                container = MaterialTheme.colorScheme.secondaryContainer,
                content = MaterialTheme.colorScheme.onSecondaryContainer,
            )
            if (stamp.isNotEmpty()) {
                Spacer(Modifier.width(8.dp))
                Text(
                    text = stamp,
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            Spacer(Modifier.weight(1f))
            TextButton(onClick = onDelete, modifier = Modifier.height(48.dp)) {
                Text(
                    stringResource(R.string.weread_detail_note_delete),
                    color = MaterialTheme.colorScheme.error,
                )
            }
        }
    }
}

@Composable
private fun WereadPopularRow(item: WereadPopularHighlight) {
    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
        Text(
            text = "“${item.markText}”",
            style = MaterialTheme.typography.bodyMedium,
        )
        val countLabel = stringResource(R.string.weread_detail_popular_count, item.totalCount)
        val parts = listOfNotNull(countLabel, item.chapterTitle.takeIf { it.isNotBlank() })
        Text(
            text = parts.joinToString(" · "),
            style = MaterialTheme.typography.labelSmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}
