package com.simon.youtubereader.ui.weread

import android.content.Intent
import android.net.Uri
import android.widget.Toast
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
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
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Bolt
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.FormatSize
import androidx.compose.material.icons.filled.Layers
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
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
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.simon.youtubereader.R
import com.simon.youtubereader.data.ImportedFont
import com.simon.youtubereader.data.ReadingThemePreset
import com.simon.youtubereader.data.WereadBook
import com.simon.youtubereader.data.WereadCustomList
import com.simon.youtubereader.data.WereadErrorKind
import com.simon.youtubereader.data.WereadLocalLogic
import com.simon.youtubereader.data.WereadLocalNote
import com.simon.youtubereader.data.WereadNote
import com.simon.youtubereader.data.WereadNoteKind
import com.simon.youtubereader.data.WereadPopularHighlight
import com.simon.youtubereader.data.WereadShelfStatus
import com.simon.youtubereader.data.WereadSnapshot
import com.simon.youtubereader.data.WereadTime
import com.simon.youtubereader.data.WereadUiState
import com.simon.youtubereader.ui.pressFeedback
import com.simon.youtubereader.ui.readingFontFamily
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
    uiState: WereadUiState = WereadUiState(),
    readingTheme: ReadingThemePreset = ReadingThemePreset.SOFT,
    readingFontSizeSp: Int = ReadingThemePreset.DEFAULT_FONT_SIZE_SP,
    selectedFont: ImportedFont? = null,
    detailBookId: String?,
    popularLoadingFor: String?,
    popularError: WereadErrorKind?,
    onOpenDetail: (String) -> Unit,
    onCloseDetail: () -> Unit,
    onSyncNotes: (String) -> Unit,
    onLoadPopular: (String) -> Unit,
    onOpenShelvesVisibility: () -> Unit = {},
    onOpenListsForBook: (String) -> Unit = {},
    onOpenNewList: () -> Unit = {},
    onDeleteList: (String) -> Unit = {},
    onOpenQuickShelve: () -> Unit = {},
    onOpenAppearance: () -> Unit = {},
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
                status = WereadLocalLogic.effectiveStatus(book, uiState.shelfOverrides),
                readingTheme = readingTheme,
                readingFontSizeSp = readingFontSizeSp,
                selectedFont = selectedFont,
                popularLoading = popularLoadingFor == book.bookId,
                popularError = popularError,
                onBack = onCloseDetail,
                onSyncNotes = { onSyncNotes(book.bookId) },
                onLoadPopular = { onLoadPopular(book.bookId) },
                onOpenLists = { onOpenListsForBook(book.bookId) },
                onOpenAppearance = onOpenAppearance,
                onAddLocalNote = { content -> onAddLocalNote(book.bookId, content) },
                onDeleteLocalNote = onDeleteLocalNote,
                modifier = modifier,
            )
            return
        }
    }
    WereadShelfOverview(
        books = snapshot.books,
        uiState = uiState,
        onOpenDetail = onOpenDetail,
        onOpenShelvesVisibility = onOpenShelvesVisibility,
        onOpenNewList = onOpenNewList,
        onDeleteList = onDeleteList,
        onOpenQuickShelve = onOpenQuickShelve,
        modifier = modifier,
    )
}

@Composable
private fun WereadShelfOverview(
    books: List<WereadBook>,
    uiState: WereadUiState,
    onOpenDetail: (String) -> Unit,
    onOpenShelvesVisibility: () -> Unit,
    onOpenNewList: () -> Unit,
    onDeleteList: (String) -> Unit,
    onOpenQuickShelve: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val zh = rememberWereadChinese()
    var search by rememberSaveable { mutableStateOf("") }
    val filteredBooks = remember(books, search) {
        val q = search.trim().lowercase(Locale.ROOT)
        if (q.isEmpty()) books
        else books.filter {
            it.title.lowercase(Locale.ROOT).contains(q) || it.author.lowercase(Locale.ROOT).contains(q)
        }
    }
    val grouped = remember(filteredBooks, uiState.shelfOverrides, uiState.visibleShelves) {
        WereadLocalLogic.booksByShelf(filteredBooks, uiState.shelfOverrides, uiState.visibleShelves)
    }
    val booksById = remember(books) { books.associateBy { it.bookId } }
    val readingCount = remember(books) { books.count { !it.finished && it.readingProgress > 0 } }
    val finishedCount = remember(books) { books.count { it.finished } }

    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item(key = "shelf-search") {
            OutlinedTextField(
                value = search,
                onValueChange = { search = it },
                placeholder = { Text(if (zh) "搜索书名或作者" else "Search books or authors") },
                singleLine = true,
                shape = CircleShape,
                modifier = Modifier.fillMaxWidth(),
            )
        }

        item(key = "shelf-stats-bar") {
            Surface(
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(14.dp),
                color = MaterialTheme.colorScheme.surfaceContainerLow,
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 10.dp),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = if (zh) "共 ${books.size} 本" else "${books.size} books",
                        style = MaterialTheme.typography.labelMedium.copy(fontFeatureSettings = "tnum"),
                        fontWeight = FontWeight.SemiBold,
                    )
                    Text(
                        text = if (zh) "在读 $readingCount · 读完 $finishedCount" else "Reading $readingCount · Finished $finishedCount",
                        style = MaterialTheme.typography.labelSmall.copy(fontFeatureSettings = "tnum"),
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }

        item(key = "shelf-actions") {
            LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                item(key = "act-shelves") {
                    FilledTonalButton(
                        onClick = onOpenShelvesVisibility,
                        modifier = Modifier.height(40.dp),
                        contentPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp),
                    ) {
                        Icon(Icons.Filled.Layers, contentDescription = null, modifier = Modifier.size(16.dp))
                        Spacer(Modifier.width(6.dp))
                        Text(stringResource(R.string.weread_action_shelves), style = MaterialTheme.typography.labelMedium)
                    }
                }
                item(key = "act-quick") {
                    FilledTonalButton(
                        onClick = onOpenQuickShelve,
                        enabled = books.isNotEmpty(),
                        modifier = Modifier.height(40.dp),
                        contentPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp),
                    ) {
                        Icon(Icons.Filled.Bolt, contentDescription = null, modifier = Modifier.size(16.dp))
                        Spacer(Modifier.width(6.dp))
                        Text(stringResource(R.string.weread_action_quick_shelve), style = MaterialTheme.typography.labelMedium)
                    }
                }
                item(key = "act-new-list") {
                    OutlinedButton(
                        onClick = onOpenNewList,
                        modifier = Modifier.height(40.dp),
                        contentPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp),
                    ) {
                        Icon(Icons.Filled.Add, contentDescription = null, modifier = Modifier.size(16.dp))
                        Spacer(Modifier.width(4.dp))
                        Text(stringResource(R.string.weread_action_new_list), style = MaterialTheme.typography.labelMedium)
                    }
                }
            }
        }

        if (uiState.customLists.isNotEmpty()) {
            item(key = "custom-lists-section") {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Text(
                            text = stringResource(R.string.weread_custom_lists_title),
                            style = MaterialTheme.typography.titleSmall,
                            fontWeight = FontWeight.Bold,
                        )
                        WereadBadge(
                            text = stringResource(R.string.weread_local_only_badge),
                            container = MaterialTheme.colorScheme.tertiaryContainer,
                            content = MaterialTheme.colorScheme.onTertiaryContainer,
                        )
                    }
                    uiState.customLists.chunked(2).forEach { pair ->
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            pair.forEach { list ->
                                WereadCustomListCard(
                                    list = list,
                                    booksById = booksById,
                                    onDelete = { onDeleteList(list.id) },
                                    modifier = Modifier.weight(1f),
                                )
                            }
                            if (pair.size == 1) {
                                Spacer(Modifier.weight(1f))
                            }
                        }
                    }
                }
            }
        }

        items(grouped, key = { it.first.wire }) { (status, statusBooks) ->
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Box(
                            modifier = Modifier
                                .size(10.dp)
                                .clip(CircleShape)
                                .background(wereadShelfStatusColor(status)),
                        )
                        Text(
                            text = wereadShelfStatusLabel(status),
                            style = MaterialTheme.typography.titleSmall,
                            fontWeight = FontWeight.Bold,
                        )
                        Text(
                            text = statusBooks.size.toString(),
                            style = MaterialTheme.typography.labelMedium.copy(fontFeatureSettings = "tnum"),
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
                if (statusBooks.isEmpty()) {
                    val emptyRes = if (search.isNotBlank()) {
                        R.string.weread_shelf_search_empty
                    } else {
                        R.string.weread_shelf_section_empty
                    }
                    WereadEmptyHint(stringResource(emptyRes, wereadShelfStatusLabel(status)))
                } else {
                    statusBooks.chunked(4).forEach { row ->
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            row.forEach { book ->
                                WereadPureCoverTile(
                                    book = book,
                                    onClick = { onOpenDetail(book.bookId) },
                                    modifier = Modifier.weight(1f),
                                )
                            }
                            repeat(4 - row.size) {
                                Spacer(Modifier.weight(1f))
                            }
                        }
                    }
                }
            }
        }

        item(key = "shelf-bottom-spacer") { Spacer(Modifier.height(16.dp)) }
    }
}

@Composable
private fun WereadCustomListCard(
    list: WereadCustomList,
    booksById: Map<String, WereadBook>,
    onDelete: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val covers = list.bookIds.mapNotNull { booksById[it] }.take(3)
    Surface(
        modifier = modifier,
        shape = RoundedCornerShape(16.dp),
        color = MaterialTheme.colorScheme.surfaceContainerLow,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
    ) {
        Column(modifier = Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(86.dp)
                    .clip(RoundedCornerShape(12.dp))
                    .background(MaterialTheme.colorScheme.surfaceContainerHigh),
                contentAlignment = Alignment.Center,
            ) {
                if (covers.isEmpty()) {
                    Icon(
                        Icons.Filled.Layers,
                        contentDescription = null,
                        tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.5f),
                    )
                } else {
                    if (covers.size >= 2) {
                        WereadCover(
                            title = wereadBookTitle(covers[1]),
                            coverUrl = covers[1].coverUrl,
                            modifier = Modifier
                                .width(44.dp)
                                .height(62.dp)
                                .offset(x = (-18).dp)
                                .rotate(-8f),
                        )
                    }
                    if (covers.size >= 3) {
                        WereadCover(
                            title = wereadBookTitle(covers[2]),
                            coverUrl = covers[2].coverUrl,
                            modifier = Modifier
                                .width(44.dp)
                                .height(62.dp)
                                .offset(x = 18.dp)
                                .rotate(8f),
                        )
                    }
                    WereadCover(
                        title = wereadBookTitle(covers[0]),
                        coverUrl = covers[0].coverUrl,
                        modifier = Modifier.width(48.dp).height(68.dp),
                    )
                }
            }
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = list.name,
                        style = MaterialTheme.typography.labelLarge,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Text(
                        text = stringResource(R.string.weread_lists_count, list.bookIds.size),
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                IconButton(onClick = onDelete, modifier = Modifier.size(32.dp)) {
                    Icon(
                        Icons.Filled.Delete,
                        contentDescription = stringResource(R.string.weread_detail_note_delete),
                        modifier = Modifier.size(16.dp),
                        tint = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }
    }
}

@Composable
private fun WereadPureCoverTile(
    book: WereadBook,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val interactionSource = remember { MutableInteractionSource() }
    Surface(
        modifier = modifier
            .pressFeedback(interactionSource)
            .aspectRatio(203f / 271f)
            .clip(RoundedCornerShape(5.dp))
            .clickable(interactionSource = interactionSource, indication = null, onClick = onClick),
        shape = RoundedCornerShape(5.dp),
        color = MaterialTheme.colorScheme.surfaceContainer,
        shadowElevation = 2.dp,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.onSurface.copy(alpha = 0.08f)),
    ) {
        Box(modifier = Modifier.fillMaxSize()) {
            WereadCover(
                title = wereadBookTitle(book),
                coverUrl = book.coverUrl,
                modifier = Modifier.fillMaxSize(),
            )
            if (!book.finished && book.readingProgress > 0) {
                Box(
                    modifier = Modifier
                        .align(Alignment.BottomStart)
                        .fillMaxWidth()
                        .height(3.dp)
                        .background(Color.Black.copy(alpha = 0.25f)),
                ) {
                    Box(
                        modifier = Modifier
                            .fillMaxWidth((book.readingProgress / 100f).coerceIn(0f, 1f))
                            .height(3.dp)
                            .background(MaterialTheme.colorScheme.primary),
                    )
                }
            }
        }
    }
}

@Composable
private fun WereadBookGridCard(
    book: WereadBook,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val interactionSource = remember { MutableInteractionSource() }
    Surface(
        modifier = modifier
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
            Surface(
                modifier = Modifier
                    .fillMaxWidth()
                    .aspectRatio(203f / 271f),
                shape = RoundedCornerShape(5.dp),
                color = MaterialTheme.colorScheme.surfaceContainer,
                shadowElevation = 2.dp,
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.onSurface.copy(alpha = 0.08f)),
            ) {
                WereadCover(
                    title = wereadBookTitle(book),
                    coverUrl = book.coverUrl,
                    modifier = Modifier.fillMaxSize(),
                )
            }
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
    status: WereadShelfStatus,
    readingTheme: ReadingThemePreset,
    readingFontSizeSp: Int,
    selectedFont: ImportedFont?,
    popularLoading: Boolean,
    popularError: WereadErrorKind?,
    onBack: () -> Unit,
    onSyncNotes: () -> Unit,
    onLoadPopular: () -> Unit,
    onOpenLists: () -> Unit,
    onOpenAppearance: () -> Unit,
    onAddLocalNote: (String) -> Unit,
    onDeleteLocalNote: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    val locale = rememberWereadLocale()
    val fontFamily = remember(selectedFont) { readingFontFamily(selectedFont) }
    val readerCardBg = Color(readingTheme.backgroundArgb)
    val readerCardFg = Color(readingTheme.textArgb)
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
                    OutlinedButton(
                        onClick = onOpenLists,
                        modifier = Modifier.height(48.dp),
                    ) {
                        Text(stringResource(R.string.weread_lists_add_title))
                    }
                    OutlinedButton(
                        onClick = onOpenAppearance,
                        modifier = Modifier.height(48.dp),
                    ) {
                        Icon(Icons.Filled.FormatSize, contentDescription = null, modifier = Modifier.size(16.dp))
                        Spacer(Modifier.width(4.dp))
                        Text(stringResource(R.string.reading_typography))
                    }
                    WereadBadge(
                        text = wereadShelfStatusLabel(status),
                        container = wereadShelfStatusColor(status).copy(alpha = 0.16f),
                        content = wereadShelfStatusColor(status),
                    )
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
                WereadCard(
                    containerColor = readerCardBg,
                    contentColor = readerCardFg,
                ) {
                    if (highlights.isEmpty()) {
                        WereadEmptyHint(stringResource(R.string.weread_detail_no_highlights))
                    } else {
                        Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                            highlights.forEach { note ->
                                Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                    Text(
                                        text = wereadNoteText(note),
                                        fontFamily = fontFamily,
                                        fontSize = readingFontSizeSp.sp,
                                        lineHeight = (readingFontSizeSp * 1.55f).sp,
                                        color = readerCardFg,
                                    )
                                    WereadNoteMeta(note, book, locale)
                                }
                            }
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
