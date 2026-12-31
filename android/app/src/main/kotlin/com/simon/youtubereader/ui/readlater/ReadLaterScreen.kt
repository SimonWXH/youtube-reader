package com.simon.youtubereader.ui.readlater

import android.content.Intent
import android.net.Uri
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.CubicBezierEasing
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.interaction.MutableInteractionSource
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
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.OpenInNew
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.BookmarkBorder
import androidx.compose.material.icons.filled.CheckCircleOutline
import androidx.compose.material.icons.filled.Clear
import androidx.compose.material.icons.filled.CloudDone
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.EditNote
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.Star
import androidx.compose.material.icons.filled.StarBorder
import androidx.compose.material.icons.filled.UploadFile
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.SnackbarDuration
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.SnackbarResult
import androidx.compose.material3.Surface
import androidx.compose.material3.SwipeToDismissBox
import androidx.compose.material3.SwipeToDismissBoxValue
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.material3.rememberSwipeToDismissBoxState
import androidx.compose.material3.rememberTopAppBarState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.LineBreak
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.simon.youtubereader.R
import com.simon.youtubereader.data.AiReadingDefaults
import com.simon.youtubereader.data.ReadLaterHighlight
import com.simon.youtubereader.data.ReadLaterIdentity
import com.simon.youtubereader.data.ReadLaterItem
import com.simon.youtubereader.data.ReadLaterSource
import com.simon.youtubereader.ui.LoadingSkeleton
import com.simon.youtubereader.ui.LocalExtendedColors
import com.simon.youtubereader.ui.OfflineBanner
import com.simon.youtubereader.ui.StatePane
import com.simon.youtubereader.ui.Status
import com.simon.youtubereader.ui.WorkspaceUiState
import com.simon.youtubereader.ui.pressFeedback
import com.simon.youtubereader.ui.relativeTime
import com.simon.youtubereader.ui.rss.ArticleThumbnail
import com.simon.youtubereader.ui.rss.FeedIcon
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.TimeZone

internal enum class ReadLaterFilter {
    ALL,
    STARRED,
    RAINDROP,
    RSS,
    MANUAL,
    HIGHLIGHTED,
}

internal object ReadLaterListUi {
    fun filterItems(
        items: List<ReadLaterItem>,
        highlightsByItem: Map<String, List<ReadLaterHighlight>>,
        filter: ReadLaterFilter,
        query: String,
        translatedTitles: Map<String, String>,
    ): List<ReadLaterItem> {
        val q = query.trim().lowercase()
        return items.filter { item ->
            val matchesFilter = when (filter) {
                ReadLaterFilter.ALL -> true
                ReadLaterFilter.STARRED -> item.starred
                ReadLaterFilter.RAINDROP -> item.source == ReadLaterSource.RAINDROP
                ReadLaterFilter.RSS -> item.source == ReadLaterSource.RSS
                ReadLaterFilter.MANUAL -> item.source == ReadLaterSource.MANUAL
                ReadLaterFilter.HIGHLIGHTED -> !highlightsByItem[item.id].isNullOrEmpty()
            }
            if (!matchesFilter) return@filter false
            if (q.isEmpty()) return@filter true
            val host = ReadLaterIdentity.hostOf(item.url)
            val tr = translatedTitles[item.title].orEmpty()
            item.title.lowercase().contains(q) ||
                item.url.lowercase().contains(q) ||
                host.contains(q) ||
                tr.lowercase().contains(q)
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ReadLaterScreen(
    state: WorkspaceUiState,
    items: List<ReadLaterItem>,
    highlightsByItem: Map<String, List<ReadLaterHighlight>>,
    cachedItemIds: Set<String>,
    query: String,
    onQueryChange: (String) -> Unit,
    onOpenItem: (String) -> Unit,
    onToggleStar: (ReadLaterItem, Boolean) -> Unit,
    onDeleteItem: (ReadLaterItem) -> Unit,
    onAddLink: (String) -> Unit,
    onImportFile: () -> Unit,
    onRefresh: () -> Unit,
    onChooseFolder: () -> Unit,
    onOpenSettings: () -> Unit,
    modifier: Modifier = Modifier,
    refreshing: Boolean = false,
    thumbnailsByItem: Map<String, String> = emptyMap(),
    translatedTitles: Map<String, String> = emptyMap(),
    onRequestTitleTranslations: (List<String>) -> Unit = {},
    onRestoreItem: (ReadLaterItem) -> Unit = {},
    onToggleRead: (ReadLaterItem) -> Unit = {},
    confirmDeleteEnabled: Boolean = true,
    onConfirmDeleteChange: (Boolean) -> Unit = {},
) {
    val context = LocalContext.current
    val resources = LocalResources.current
    val scope = rememberCoroutineScope()
    val snackbarHostState = remember { SnackbarHostState() }
    val topBarScroll = com.simon.youtubereader.ui.rememberFolioTopBarScrollState()
    val listState = rememberLazyListState()
    var filter by rememberSaveable { mutableStateOf(ReadLaterFilter.ALL) }
    var searchExpanded by rememberSaveable { mutableStateOf(false) }
    var showAddSheet by remember { mutableStateOf(false) }
    var linkInput by remember { mutableStateOf("") }
    var linkError by remember { mutableStateOf("") }
    var pendingDeleteConfirm by remember { mutableStateOf<ReadLaterItem?>(null) }
    var localConfirmDelete by rememberSaveable { mutableStateOf(confirmDeleteEnabled) }
    var collapsingIds by remember { mutableStateOf(setOf<String>()) }

    LaunchedEffect(confirmDeleteEnabled) {
        localConfirmDelete = confirmDeleteEnabled
    }

    fun performDelete(item: ReadLaterItem) {
        collapsingIds = collapsingIds + item.id
        scope.launch {
            delay(220L)
            onDeleteItem(item)
            collapsingIds = collapsingIds - item.id
            val result = snackbarHostState.showSnackbar(
                message = resources.getString(
                    R.string.read_later_deleted_item,
                    item.title.ifBlank { ReadLaterIdentity.hostOf(item.url) },
                ),
                actionLabel = resources.getString(R.string.action_undo),
                duration = SnackbarDuration.Short,
            )
            if (result == SnackbarResult.ActionPerformed) {
                onRestoreItem(item)
            }
        }
    }

    val starredCount = remember(items) { items.count { it.starred } }
    val raindropCount = remember(items) { items.count { it.source == ReadLaterSource.RAINDROP } }
    val rssCount = remember(items) { items.count { it.source == ReadLaterSource.RSS } }
    val manualCount = remember(items) { items.count { it.source == ReadLaterSource.MANUAL } }
    val highlightedCount = remember(items, highlightsByItem) {
        items.count { !highlightsByItem[it.id].isNullOrEmpty() }
    }

    val visibleItems = remember(items, highlightsByItem, filter, query, translatedTitles) {
        ReadLaterListUi.filterItems(items, highlightsByItem, filter, query, translatedTitles)
    }

    LaunchedEffect(visibleItems) {
        val candidates = visibleItems.asSequence()
            .map { it.title }
            .filter { it.isNotBlank() }
            .distinct()
            .take(AiReadingDefaults.AI_AUTO_TITLE_LIMIT)
            .toList()
        if (candidates.isNotEmpty()) {
            onRequestTitleTranslations(candidates)
        }
    }

    Column(modifier = modifier.fillMaxSize()) {
        val chipColors = androidx.compose.material3.FilterChipDefaults.filterChipColors(
            containerColor = MaterialTheme.colorScheme.surfaceContainerHigh,
            labelColor = MaterialTheme.colorScheme.onSurfaceVariant,
            selectedContainerColor = MaterialTheme.colorScheme.surfaceContainerHighest,
            selectedLabelColor = MaterialTheme.colorScheme.onSurface,
        )
        com.simon.youtubereader.ui.FolioCollapsibleTopChrome(
            scrollState = topBarScroll,
            topBar = {
                TopAppBar(
                    title = { Text(stringResource(R.string.title_read_later)) },
                    actions = {
                        IconButton(onClick = {
                            linkInput = ""
                            linkError = ""
                            showAddSheet = true
                        }) {
                            Icon(Icons.Filled.Add, stringResource(R.string.read_later_add_link))
                        }
                        IconButton(onClick = onRefresh, enabled = !refreshing) {
                            Icon(Icons.Filled.Refresh, stringResource(R.string.action_refresh))
                        }
                        IconButton(onClick = onOpenSettings) {
                            Icon(Icons.Filled.Settings, stringResource(R.string.nav_settings))
                        }
                    },
                )
            },
            filterBar = {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(MaterialTheme.colorScheme.surfaceContainerLow),
                ) {
                    com.simon.youtubereader.ui.FolioRefreshProgressBar(visible = refreshing)
                    LazyRow(
                        modifier = Modifier.fillMaxWidth(),
                        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 6.dp),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        item(key = "rl-filter-all") {
                            FilterChip(
                                selected = filter == ReadLaterFilter.ALL,
                                onClick = {
                                    topBarScroll.reset()
                                    filter = ReadLaterFilter.ALL
                                },
                                shape = CircleShape,
                                border = null,
                                colors = chipColors,
                                label = {
                                    Text(
                                        stringResource(R.string.filter_all),
                                        style = MaterialTheme.typography.labelLarge,
                                    )
                                },
                                modifier = Modifier.height(34.dp),
                            )
                        }
                        item(key = "rl-filter-starred") {
                            FilterChip(
                                selected = filter == ReadLaterFilter.STARRED,
                                onClick = {
                                    topBarScroll.reset()
                                    filter = if (filter == ReadLaterFilter.STARRED) ReadLaterFilter.ALL else ReadLaterFilter.STARRED
                                },
                                shape = CircleShape,
                                border = null,
                                colors = chipColors,
                                label = {
                                    Text(
                                        stringResource(R.string.read_later_filter_starred),
                                        style = MaterialTheme.typography.labelLarge,
                                    )
                                },
                                modifier = Modifier.height(34.dp),
                            )
                        }
                        item(key = "rl-filter-raindrop") {
                            FilterChip(
                                selected = filter == ReadLaterFilter.RAINDROP,
                                onClick = {
                                    topBarScroll.reset()
                                    filter = if (filter == ReadLaterFilter.RAINDROP) ReadLaterFilter.ALL else ReadLaterFilter.RAINDROP
                                },
                                shape = CircleShape,
                                border = null,
                                colors = chipColors,
                                label = {
                                    Text(
                                        stringResource(R.string.read_later_source_raindrop),
                                        style = MaterialTheme.typography.labelLarge,
                                    )
                                },
                                modifier = Modifier.height(34.dp),
                            )
                        }
                        item(key = "rl-filter-rss") {
                            FilterChip(
                                selected = filter == ReadLaterFilter.RSS,
                                onClick = {
                                    topBarScroll.reset()
                                    filter = if (filter == ReadLaterFilter.RSS) ReadLaterFilter.ALL else ReadLaterFilter.RSS
                                },
                                shape = CircleShape,
                                border = null,
                                colors = chipColors,
                                label = {
                                    Text(
                                        stringResource(R.string.read_later_source_rss),
                                        style = MaterialTheme.typography.labelLarge,
                                    )
                                },
                                modifier = Modifier.height(34.dp),
                            )
                        }
                        item(key = "rl-filter-manual") {
                            FilterChip(
                                selected = filter == ReadLaterFilter.MANUAL,
                                onClick = {
                                    topBarScroll.reset()
                                    filter = if (filter == ReadLaterFilter.MANUAL) ReadLaterFilter.ALL else ReadLaterFilter.MANUAL
                                },
                                shape = CircleShape,
                                border = null,
                                colors = chipColors,
                                label = {
                                    Text(
                                        stringResource(R.string.read_later_source_manual),
                                        style = MaterialTheme.typography.labelLarge,
                                    )
                                },
                                modifier = Modifier.height(34.dp),
                            )
                        }
                        if (highlightedCount > 0) {
                            item(key = "rl-filter-hl") {
                                FilterChip(
                                    selected = filter == ReadLaterFilter.HIGHLIGHTED,
                                    onClick = {
                                        topBarScroll.reset()
                                        filter = if (filter == ReadLaterFilter.HIGHLIGHTED) ReadLaterFilter.ALL else ReadLaterFilter.HIGHLIGHTED
                                    },
                                    shape = CircleShape,
                                    border = null,
                                    colors = chipColors,
                                    label = {
                                        Text(
                                            "${stringResource(R.string.read_later_highlights)} $highlightedCount",
                                            style = MaterialTheme.typography.labelLarge.copy(fontFeatureSettings = "tnum"),
                                        )
                                    },
                                    modifier = Modifier.height(34.dp),
                                )
                            }
                        }
                    }
                }
            },
        )

        if (searchExpanded || query.isNotEmpty()) {
            OutlinedTextField(
                value = query,
                onValueChange = onQueryChange,
                placeholder = { Text(stringResource(R.string.read_later_search_hint)) },
                leadingIcon = { Icon(Icons.Filled.Search, contentDescription = null) },
                trailingIcon = if (query.isNotEmpty()) {
                    {
                        IconButton(onClick = { onQueryChange("") }) {
                            Icon(Icons.Filled.Clear, stringResource(R.string.clear_search))
                        }
                    }
                } else {
                    null
                },
                shape = CircleShape,
                singleLine = true,
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 6.dp),
            )
        }

        when {
            state.status == Status.Loading -> LoadingSkeleton()
            state.status == Status.Offline && items.isEmpty() -> StatePane(
                icon = { Icon(Icons.Filled.BookmarkBorder, null, Modifier.size(32.dp)) },
                title = stringResource(R.string.offline_title),
                body = stringResource(
                    if (state.sessionOnlyFolder) R.string.offline_body_session else R.string.offline_body,
                ),
                primaryLabel = stringResource(R.string.action_choose_folder),
                onPrimary = onChooseFolder,
            )
            state.status == Status.Error -> StatePane(
                icon = { Icon(Icons.Filled.BookmarkBorder, null, Modifier.size(32.dp)) },
                title = stringResource(R.string.error_sync_title),
                body = stringResource(R.string.error_sync_body),
                reason = state.reason,
                primaryLabel = stringResource(R.string.action_retry),
                onPrimary = onRefresh,
            )
            state.status == Status.EmptySetup -> StatePane(
                icon = { Icon(Icons.Filled.BookmarkBorder, null, Modifier.size(32.dp)) },
                title = stringResource(R.string.empty_setup_title),
                body = stringResource(R.string.empty_setup_body_read_later),
                primaryLabel = stringResource(R.string.action_choose_folder),
                onPrimary = onChooseFolder,
            )
            else -> {
                if (state.status == Status.Offline) {
                    OfflineBanner(
                        title = stringResource(R.string.offline_title),
                        message = stringResource(R.string.offline_body),
                        retryLabel = stringResource(R.string.offline_banner_retry),
                        onRetry = onRefresh,
                    )
                }
                PullToRefreshBox(
                isRefreshing = refreshing,
                onRefresh = onRefresh,
                indicator = {
                    com.simon.youtubereader.ui.FolioPullToRefreshIndicator(
                        isRefreshing = refreshing,
                        modifier = Modifier
                            .align(Alignment.TopCenter)
                            .padding(top = 12.dp),
                    )
                },
                modifier = Modifier.fillMaxSize(),
            ) {
                if (items.isEmpty()) {
                    StatePane(
                        icon = { Icon(Icons.Filled.BookmarkBorder, null, Modifier.size(32.dp)) },
                        title = stringResource(R.string.empty_read_later_title),
                        body = stringResource(R.string.empty_read_later_body),
                        primaryLabel = stringResource(R.string.empty_read_later_btn),
                        onPrimary = {
                            linkInput = ""
                            linkError = ""
                            showAddSheet = true
                        },
                    )
                } else if (visibleItems.isEmpty()) {
                    StatePane(
                        icon = { Icon(Icons.Filled.BookmarkBorder, null, Modifier.size(32.dp)) },
                        title = stringResource(R.string.empty_filtered_read_later_title),
                        body = stringResource(R.string.empty_filtered_read_later_body),
                        primaryLabel = stringResource(R.string.clear_filters),
                        onPrimary = {
                            filter = ReadLaterFilter.ALL
                            onQueryChange("")
                        },
                    )
                } else {
                    Box(modifier = Modifier.fillMaxSize()) {
                        LazyColumn(
                            state = listState,
                            modifier = Modifier
                                .fillMaxSize()
                                .nestedScroll(topBarScroll.nestedScrollConnection),
                            contentPadding = PaddingValues(horizontal = 12.dp, vertical = 4.dp),
                            verticalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            items(items = visibleItems, key = { it.id }) { item ->
                                val itemHighlights = highlightsByItem[item.id].orEmpty()
                                val isCollapsing = collapsingIds.contains(item.id)
                                val indexInList = visibleItems.indexOf(item).coerceAtMost(9)
                                val cardAlpha = remember(item.id) { Animatable(0f) }
                                val cardShift = remember(item.id) { Animatable(10f) }
                                LaunchedEffect(item.id) {
                                    val delayMs = indexInList * 28
                                    launch {
                                        cardAlpha.animateTo(
                                            targetValue = 1f,
                                            animationSpec = tween(
                                                durationMillis = 200,
                                                delayMillis = delayMs,
                                                easing = LinearEasing,
                                            ),
                                        )
                                    }
                                    launch {
                                        cardShift.animateTo(
                                            targetValue = 0f,
                                            animationSpec = tween(
                                                durationMillis = 280,
                                                delayMillis = delayMs,
                                                easing = CubicBezierEasing(0.0f, 0.0f, 0.2f, 1.0f),
                                            ),
                                        )
                                    }
                                }
                                androidx.compose.animation.AnimatedVisibility(
                                    visible = !isCollapsing,
                                    exit = shrinkVertically() + fadeOut(),
                                    modifier = Modifier.graphicsLayer {
                                        alpha = cardAlpha.value
                                        translationY = cardShift.value * density
                                    },
                                ) {
                                    val dismissState = rememberSwipeToDismissBoxState(
                                        confirmValueChange = { value ->
                                            when (value) {
                                                SwipeToDismissBoxValue.StartToEnd -> {
                                                    onToggleRead(item)
                                                    false
                                                }
                                                SwipeToDismissBoxValue.EndToStart -> {
                                                    if (localConfirmDelete) {
                                                        pendingDeleteConfirm = item
                                                    } else {
                                                        performDelete(item)
                                                    }
                                                    false
                                                }
                                                SwipeToDismissBoxValue.Settled -> true
                                            }
                                        },
                                    )
                                    SwipeToDismissBox(
                                        state = dismissState,
                                        modifier = Modifier.testTag("readlater-swipe-${item.id}"),
                                        backgroundContent = {
                                            val direction = dismissState.dismissDirection
                                            val bgColor = when (direction) {
                                                SwipeToDismissBoxValue.StartToEnd -> MaterialTheme.colorScheme.primaryContainer
                                                SwipeToDismissBoxValue.EndToStart -> MaterialTheme.colorScheme.errorContainer
                                                SwipeToDismissBoxValue.Settled -> Color.Transparent
                                            }
                                            Box(
                                                modifier = Modifier
                                                    .fillMaxSize()
                                                    .background(bgColor, RoundedCornerShape(18.dp))
                                                    .padding(horizontal = 20.dp),
                                                contentAlignment = if (direction == SwipeToDismissBoxValue.StartToEnd) {
                                                    Alignment.CenterStart
                                                } else {
                                                    Alignment.CenterEnd
                                                },
                                            ) {
                                                when (direction) {
                                                    SwipeToDismissBoxValue.StartToEnd -> Row(
                                                        verticalAlignment = Alignment.CenterVertically,
                                                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                                                    ) {
                                                        Icon(
                                                            Icons.Filled.CheckCircleOutline,
                                                            contentDescription = stringResource(R.string.read_later_swipe_read),
                                                            tint = MaterialTheme.colorScheme.onPrimaryContainer,
                                                        )
                                                        Text(
                                                            stringResource(R.string.read_later_swipe_read),
                                                            style = MaterialTheme.typography.labelLarge,
                                                            color = MaterialTheme.colorScheme.onPrimaryContainer,
                                                        )
                                                    }
                                                    SwipeToDismissBoxValue.EndToStart -> Surface(
                                                        shape = CircleShape,
                                                        color = MaterialTheme.colorScheme.error,
                                                        contentColor = MaterialTheme.colorScheme.onError,
                                                    ) {
                                                        Row(
                                                            modifier = Modifier.height(32.dp).padding(horizontal = 12.dp),
                                                            verticalAlignment = Alignment.CenterVertically,
                                                            horizontalArrangement = Arrangement.spacedBy(5.dp),
                                                        ) {
                                                            Icon(
                                                                Icons.Filled.Delete,
                                                                contentDescription = null,
                                                                modifier = Modifier.size(15.dp),
                                                            )
                                                            Text(
                                                                text = stringResource(R.string.read_later_delete),
                                                                style = MaterialTheme.typography.labelMedium,
                                                                fontWeight = FontWeight.SemiBold,
                                                            )
                                                        }
                                                    }
                                                    SwipeToDismissBoxValue.Settled -> Unit
                                                }
                                            }
                                        },
                                    ) {
                                        ReadLaterItemCard(
                                            item = item,
                                            thumbnailUrl = item.thumbnailUrl.ifBlank { thumbnailsByItem[item.id].orEmpty() },
                                            highlightCount = itemHighlights.size,
                                            noteCount = itemHighlights.count { it.note.isNotBlank() },
                                            cachedOffline = cachedItemIds.contains(item.id),
                                            translatedTitle = translatedTitles[item.title].orEmpty(),
                                            onClick = { onOpenItem(item.id) },
                                            onToggleStar = { onToggleStar(item, !item.starred) },
                                            onOpenInBrowser = {
                                                runCatching {
                                                    context.startActivity(
                                                        Intent(Intent.ACTION_VIEW, Uri.parse(item.url))
                                                            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
                                                    )
                                                }
                                            },
                                            onDelete = {
                                                if (localConfirmDelete) {
                                                    pendingDeleteConfirm = item
                                                } else {
                                                    performDelete(item)
                                                }
                                            },
                                        )
                                    }
                                }
                            }
                            item { Spacer(Modifier.height(16.dp)) }
                        }
                        com.simon.youtubereader.ui.FolioSnackbarHost(
                            hostState = snackbarHostState,
                            modifier = Modifier
                                .align(Alignment.BottomCenter)
                                .padding(bottom = 16.dp),
                        )
                    }
                }
            }
            }
        }
    }

    pendingDeleteConfirm?.let { target ->
        ModalBottomSheet(onDismissRequest = { pendingDeleteConfirm = null }) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 24.dp)
                    .padding(bottom = 28.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Surface(
                    shape = CircleShape,
                    color = MaterialTheme.colorScheme.errorContainer,
                    modifier = Modifier.size(52.dp),
                ) {
                    Box(contentAlignment = Alignment.Center) {
                        Icon(
                            Icons.Filled.Delete,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.error,
                            modifier = Modifier.size(26.dp),
                        )
                    }
                }
                Text(
                    text = stringResource(R.string.read_later_confirm_delete_title),
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.SemiBold,
                )
                Text(
                    text = "「${target.title.ifBlank { ReadLaterIdentity.hostOf(target.url) }}」",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    textAlign = androidx.compose.ui.text.style.TextAlign.Center,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 8.dp),
                )
                Text(
                    text = stringResource(R.string.read_later_confirm_delete_undo),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Spacer(Modifier.height(4.dp))
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    OutlinedButton(
                        onClick = { pendingDeleteConfirm = null },
                        shape = CircleShape,
                        modifier = Modifier.weight(1f).height(48.dp),
                    ) {
                        Text(stringResource(R.string.action_cancel))
                    }
                    Button(
                        onClick = {
                            pendingDeleteConfirm = null
                            performDelete(target)
                        },
                        shape = CircleShape,
                        colors = androidx.compose.material3.ButtonDefaults.buttonColors(
                            containerColor = MaterialTheme.colorScheme.error,
                            contentColor = MaterialTheme.colorScheme.onError,
                        ),
                        modifier = Modifier.weight(1f).height(48.dp),
                    ) {
                        Text(stringResource(R.string.read_later_delete))
                    }
                }
            }
        }
    }

    if (showAddSheet) {
        val invalidUrlLabel = stringResource(R.string.read_later_invalid_url)
        ModalBottomSheet(onDismissRequest = { showAddSheet = false }) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 24.dp, vertical = 12.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Text(
                    stringResource(R.string.read_later_add_link_title),
                    style = MaterialTheme.typography.titleMedium,
                )
                OutlinedTextField(
                    value = linkInput,
                    onValueChange = {
                        linkInput = it
                        linkError = ""
                    },
                    placeholder = { Text("https://example.com/article") },
                    isError = linkError.isNotEmpty(),
                    supportingText = {
                        Text(
                            if (linkError.isNotEmpty()) linkError
                            else stringResource(R.string.read_later_add_link_helper),
                        )
                    },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    OutlinedButton(
                        onClick = {
                            showAddSheet = false
                            onImportFile()
                        },
                        modifier = Modifier
                            .weight(1f)
                            .height(48.dp),
                    ) {
                        Icon(Icons.Filled.UploadFile, null, Modifier.size(18.dp))
                        Spacer(Modifier.width(6.dp))
                        Text(
                            stringResource(R.string.read_later_import_button),
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                    Button(
                        onClick = {
                            val built = ReadLaterIdentity.newItem(
                                rawUrl = linkInput,
                                title = "",
                                source = ReadLaterSource.MANUAL,
                            )
                            if (built == null) {
                                linkError = invalidUrlLabel
                            } else {
                                showAddSheet = false
                                onAddLink(linkInput.trim())
                            }
                        },
                        enabled = linkInput.isNotBlank(),
                        modifier = Modifier
                            .weight(1f)
                            .height(48.dp),
                    ) {
                        Text(stringResource(R.string.rss_add_feed))
                    }
                }
                Spacer(Modifier.height(16.dp))
            }
        }
    }
}

@Composable
private fun sourceBadgeColors(source: ReadLaterSource): Pair<Color, Color> {
    val dark = isSystemInDarkTheme()
    return when (source) {
        ReadLaterSource.RAINDROP -> if (dark) {
            Color(0xFF1E3A5F) to Color(0xFF9CC6F4)
        } else {
            Color(0xFFDCEBFF) to Color(0xFF1D4F80)
        }
        ReadLaterSource.RSS -> if (dark) {
            Color(0xFF1F3A2A) to Color(0xFF8ADBA8)
        } else {
            Color(0xFFDDF3E4) to Color(0xFF1F6B3A)
        }
        ReadLaterSource.MANUAL -> MaterialTheme.colorScheme.surfaceContainerHighest to
            MaterialTheme.colorScheme.onSurfaceVariant
    }
}

@Composable
private fun ReadLaterItemCard(
    item: ReadLaterItem,
    thumbnailUrl: String,
    highlightCount: Int,
    noteCount: Int,
    cachedOffline: Boolean,
    translatedTitle: String,
    onClick: () -> Unit,
    onToggleStar: () -> Unit,
    onOpenInBrowser: () -> Unit,
    onDelete: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val interactionSource = remember { MutableInteractionSource() }
    var menuOpen by remember { mutableStateOf(false) }
    val host = ReadLaterIdentity.hostOf(item.url).ifEmpty { item.url }
    val faviconUrl = if (ReadLaterIdentity.hostOf(item.url).isNotEmpty()) {
        "https://${ReadLaterIdentity.hostOf(item.url)}/favicon.ico"
    } else {
        ""
    }
    val sourceLabel = when (item.source) {
        ReadLaterSource.RAINDROP -> stringResource(R.string.read_later_source_raindrop)
        ReadLaterSource.RSS -> stringResource(R.string.read_later_source_rss)
        ReadLaterSource.MANUAL -> stringResource(R.string.read_later_source_manual)
    }
    val createdIso = remember(item.createdAt) {
        if (item.createdAt <= 0L) "" else SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ss'Z'", Locale.US).apply {
            timeZone = TimeZone.getTimeZone("UTC")
        }.format(Date(item.createdAt))
    }

    Surface(
        modifier = modifier
            .fillMaxWidth()
            .pressFeedback(interactionSource),
        shape = RoundedCornerShape(18.dp),
        color = MaterialTheme.colorScheme.surfaceContainerLowest,
        shadowElevation = 1.dp,
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .clickable(
                    interactionSource = interactionSource,
                    indication = androidx.compose.material3.ripple(),
                    onClick = onClick,
                )
                .padding(start = 14.dp, end = 6.dp, top = 13.dp, bottom = 13.dp),
            verticalArrangement = Arrangement.spacedBy(7.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                Row(
                    modifier = Modifier.weight(1f),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    FeedIcon(
                        avatarUrl = faviconUrl,
                        seed = host,
                        title = host,
                        size = 18.dp,
                    )
                    Text(
                        text = host,
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false),
                    )
                    if (createdIso.isNotBlank()) {
                        Text(
                            text = "·",
                            style = MaterialTheme.typography.labelMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Text(
                            text = relativeTime(createdIso),
                            style = MaterialTheme.typography.labelMedium.copy(fontFeatureSettings = "tnum"),
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            softWrap = false,
                        )
                    }
                }
                if (item.starred) {
                    Icon(
                        imageVector = Icons.Filled.Star,
                        contentDescription = stringResource(R.string.action_star),
                        tint = LocalExtendedColors.current.warning,
                        modifier = Modifier.size(16.dp),
                    )
                }
            }

            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(end = 8.dp),
                horizontalArrangement = Arrangement.spacedBy(12.dp),
                verticalAlignment = Alignment.Top,
            ) {
                Column(
                    modifier = Modifier.weight(1f),
                    verticalArrangement = Arrangement.spacedBy(3.dp),
                ) {
                    Text(
                        text = item.title.ifBlank { host },
                        style = MaterialTheme.typography.titleSmall.copy(
                            fontWeight = FontWeight.SemiBold,
                            lineBreak = LineBreak.Paragraph,
                        ),
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
                    if (translatedTitle.isNotBlank() && translatedTitle != item.title) {
                        Text(
                            text = translatedTitle,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.primary,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                    val excerptText = remember(item.excerpt) { item.twoLineExcerpt() }
                    Text(
                        text = excerptText.ifBlank { item.url.removePrefix("https://").removePrefix("http://") },
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                ArticleThumbnail(
                    heroImageUrl = thumbnailUrl,
                    feedAvatarUrl = faviconUrl,
                    feedSeed = host,
                    feedTitle = host,
                )
            }

            Row(
                modifier = Modifier.fillMaxWidth().padding(end = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                MicroBadge(
                    text = when (item.source.name.lowercase()) {
                        "raindrop" -> "raindrop"
                        "manual" -> "manual"
                        else -> sourceLabel
                    },
                )
                if (cachedOffline) {
                    MicroBadge(text = stringResource(R.string.read_later_cached_offline))
                }
                if (highlightCount > 0) {
                    MicroBadge(
                        text = if (noteCount > 0) {
                            pluralStringResource(R.plurals.read_later_notes_count, noteCount, noteCount)
                        } else {
                            stringResource(R.string.read_later_highlights_count, highlightCount)
                        },
                        numeric = true,
                    )
                }
            }
        }
    }
}

@Composable
private fun MicroBadge(text: String, numeric: Boolean = false) {
    Surface(
        shape = RoundedCornerShape(6.dp),
        color = MaterialTheme.colorScheme.surfaceContainer,
    ) {
        Text(
            text = text,
            style = MaterialTheme.typography.labelSmall.copy(
                fontSize = 10.5.sp,
                fontWeight = FontWeight.Medium,
                fontFeatureSettings = if (numeric) "tnum" else null,
            ),
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(horizontal = 7.dp, vertical = 2.dp),
            maxLines = 1,
        )
    }
}
