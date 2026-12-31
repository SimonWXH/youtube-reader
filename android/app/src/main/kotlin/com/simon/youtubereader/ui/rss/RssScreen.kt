package com.simon.youtubereader.ui.rss

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.border
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.unit.sp
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Article
import androidx.compose.material.icons.filled.ArrowDownward
import androidx.compose.material.icons.filled.ArrowUpward
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Clear
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.DoneAll
import androidx.compose.material.icons.filled.DragHandle
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.RssFeed
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.Star
import androidx.compose.material.icons.filled.Tune
import androidx.compose.material.icons.outlined.Warning
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.PrimaryTabRow
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Tab
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.material3.rememberTopAppBarState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import sh.calvin.reorderable.ReorderableColumn
import kotlinx.coroutines.launch
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.LineBreak
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.simon.youtubereader.R
import com.simon.youtubereader.data.AiReadingDefaults
import com.simon.youtubereader.data.ArticleItem
import com.simon.youtubereader.data.FeedError
import com.simon.youtubereader.ui.LoadingSkeleton
import com.simon.youtubereader.ui.LocalExtendedColors
import com.simon.youtubereader.ui.OfflineBanner
import com.simon.youtubereader.ui.QuietRssCard
import com.simon.youtubereader.ui.StatePane
import com.simon.youtubereader.ui.Status
import com.simon.youtubereader.ui.LocalWorkspaceActive
import com.simon.youtubereader.ui.WorkspaceUiState
import com.simon.youtubereader.ui.folioFocusRing
import com.simon.youtubereader.ui.folioStaggeredEnter
import com.simon.youtubereader.ui.pressFeedback
import com.simon.youtubereader.ui.rememberFolioStaggerActive
import com.simon.youtubereader.ui.relativeTime

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun RssScreen(
    state: WorkspaceUiState,
    onOpenArticle: (String) -> Unit,
    onChooseFolder: () -> Unit,
    onRefresh: () -> Unit,
    onQueryChange: (String) -> Unit,
    onUnreadOnlyChange: (Boolean) -> Unit,
    onClearFilters: () -> Unit,
    modifier: Modifier = Modifier,
    onToggleFeedFullText: (String, Boolean) -> Unit = { _, _ -> },
    feedFullTextEnabled: (String) -> Boolean = { true },
    onMarkArticlesRead: (List<String>) -> Unit = {},
    onSubscribeFeed: (String) -> Unit = {},
    onUnsubscribeFeed: (com.simon.youtubereader.data.SyncedFeed) -> Unit = {},
    onCreateGroup: (String) -> Unit = {},
    onDeleteGroup: (com.simon.youtubereader.data.SyncedRssGroup) -> Unit = {},
    onRenameFeed: (com.simon.youtubereader.data.SyncedFeed, String) -> Unit = { _, _ -> },
    onMoveFeedToGroup: (String, String?, String?) -> Unit = { _, _, _ -> },
    onOpenSettings: () -> Unit = {},
    translatedTitles: Map<String, String> = emptyMap(),
    onRequestTitleTranslations: (List<String>) -> Unit = {},
    openFeedsSheetRequest: Boolean = false,
    onFeedsSheetRequestHandled: () -> Unit = {},
) {
    val topBarScroll = com.simon.youtubereader.ui.rememberFolioTopBarScrollState()
    val listState = rememberLazyListState()
    val snapshot = state.snapshot
    val readIds = snapshot?.readArticleIds.orEmpty()
    val unsupportedFormatLabel = stringResource(R.string.rss_unsupported_format)
    val articles = state.articles
    val starredIds = snapshot?.starredArticleIds.orEmpty()
    val now = System.currentTimeMillis()
    var showFeeds by remember { mutableStateOf(false) }
    var newFeedUrl by remember { mutableStateOf("") }
    var newGroupName by remember { mutableStateOf("") }
    var editingFeed by remember { mutableStateOf<com.simon.youtubereader.data.SyncedFeed?>(null) }
    val groups = snapshot?.rssGroups.orEmpty()
    var groupFilter by rememberSaveable { mutableStateOf("") }
    val activeGroupFilter = groupFilter.takeIf { id -> groups.any { it.id == id } }.orEmpty()
    val groupFeedIds = groups.firstOrNull { it.id == activeGroupFilter }?.feedIds?.toSet().orEmpty()
    val groupedArticles = if (activeGroupFilter.isEmpty()) articles else articles.filter { groupFeedIds.contains(it.feedId) }
    val smartIds = SmartFeeds.ids(groupedArticles, readIds, starredIds, now)
    val todayCount = smartIds.today.size
    val allUnreadCount = smartIds.unread.size
    val starredCount = smartIds.starred.size
    var smartFilter by rememberSaveable { mutableStateOf(SmartFeeds.NONE) }
    var searchExpanded by rememberSaveable { mutableStateOf(false) }
    var groupOrder by remember(groups) { mutableStateOf(groups.map { it.id }) }
    val orderedGroups = remember(groups, groupOrder) {
        val byId = groups.associateBy { it.id }
        val sorted = groupOrder.mapNotNull { byId[it] }
        val remaining = groups.filter { it.id !in groupOrder }
        sorted + remaining
    }
    val pagerScope = rememberCoroutineScope()
    val tabFilters = remember { listOf(SmartFeeds.NONE, SmartFeeds.ALL_UNREAD, SmartFeeds.STARRED) }
    val pagerState = rememberPagerState(initialPage = 1, pageCount = { tabFilters.size })
    val activeTabFilter = if (smartFilter == SmartFeeds.NONE && !state.unreadOnly) {
        SmartFeeds.NONE
    } else {
        tabFilters[pagerState.currentPage]
    }
    val visibleArticles = SmartFeeds.filter(groupedArticles, smartFilter, smartIds)
    val bulkIds = smartIds.forFilter(smartFilter)
    val staggerResetKey = activeTabFilter to activeGroupFilter
    val staggerActive = rememberFolioStaggerActive(resetKey = staggerResetKey)

    LaunchedEffect(openFeedsSheetRequest) {
        if (openFeedsSheetRequest) {
            showFeeds = true
            onFeedsSheetRequestHandled()
        }
    }

    LaunchedEffect(pagerState.currentPage) {
        smartFilter = tabFilters[pagerState.currentPage]
        onUnreadOnlyChange(false)
    }

    val workspaceActive = LocalWorkspaceActive.current
    LaunchedEffect(visibleArticles, readIds, workspaceActive) {
        if (!workspaceActive) return@LaunchedEffect
        val unreadCandidates = visibleArticles
            .asSequence()
            .filter { !readIds.contains(it.id) && it.title.isNotBlank() }
            .map { it.title }
            .distinct()
            .take(AiReadingDefaults.AI_AUTO_TITLE_LIMIT)
            .toList()
        val candidates = unreadCandidates.ifEmpty {
            visibleArticles
                .asSequence()
                .filter { it.title.isNotBlank() }
                .map { it.title }
                .distinct()
                .take(AiReadingDefaults.AI_AUTO_TITLE_LIMIT)
                .toList()
        }
        if (candidates.isNotEmpty()) {
            onRequestTitleTranslations(candidates)
        }
    }

    Column(modifier = modifier.fillMaxSize()) {
        val rssTabLabels = listOf(
            stringResource(R.string.filter_all),
            stringResource(R.string.filter_unread),
            stringResource(R.string.filter_favorites),
        )
        androidx.compose.runtime.LaunchedEffect(searchExpanded) {
            topBarScroll.searchExpanded = searchExpanded
            if (searchExpanded) topBarScroll.show()
        }
        com.simon.youtubereader.ui.FolioCollapsibleTopChrome(
            scrollState = topBarScroll,
            topBar = {
                TopAppBar(
                    title = { Text(stringResource(R.string.title_rss)) },
                    actions = {
                        IconButton(
                            onClick = { searchExpanded = !searchExpanded },
                            modifier = Modifier.folioFocusRing(RoundedCornerShape(percent = 50)),
                        ) {
                            Icon(
                                imageVector = if (searchExpanded) Icons.Filled.Clear else Icons.Filled.Search,
                                contentDescription = stringResource(R.string.rss_search_hint),
                            )
                        }
                        IconButton(
                            onClick = { onMarkArticlesRead(bulkIds) },
                            enabled = bulkIds.isNotEmpty(),
                            modifier = Modifier.folioFocusRing(RoundedCornerShape(percent = 50)),
                        ) {
                            Icon(Icons.Filled.DoneAll, stringResource(R.string.action_mark_all_read))
                        }
                        IconButton(
                            onClick = { showFeeds = true },
                            modifier = Modifier.folioFocusRing(RoundedCornerShape(percent = 50)),
                        ) {
                            Icon(
                                Icons.Filled.RssFeed,
                                stringResource(R.string.rss_feed_full_text_default),
                            )
                        }
                        IconButton(
                            onClick = onRefresh,
                            enabled = !state.rssRefreshing,
                            modifier = Modifier.folioFocusRing(RoundedCornerShape(percent = 50)),
                        ) {
                            Icon(Icons.Filled.Refresh, stringResource(R.string.action_refresh))
                        }
                        IconButton(
                            onClick = onOpenSettings,
                            modifier = Modifier.folioFocusRing(RoundedCornerShape(percent = 50)),
                        ) {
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
                    com.simon.youtubereader.ui.FolioRefreshProgressBar(visible = state.rssRefreshing)

                    if (searchExpanded || state.query.isNotEmpty()) {
                        OutlinedTextField(
                            value = state.query,
                            onValueChange = onQueryChange,
                            placeholder = { Text(stringResource(R.string.rss_search_hint)) },
                            leadingIcon = { Icon(Icons.Filled.Search, contentDescription = null) },
                            trailingIcon = if (state.query.isNotEmpty()) {
                                {
                                    IconButton(
                                        onClick = { onQueryChange("") },
                                        modifier = Modifier.folioFocusRing(RoundedCornerShape(percent = 50)),
                                    ) {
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
                                .padding(horizontal = 16.dp, vertical = 4.dp),
                        )
                    }

                    // Compact centered tabs matching prototype (~128 / 194 / 260 on 390dp)
                    val tabItemWidth = 66.dp
                    val indicatorWidth = 24.dp
                    val density = androidx.compose.ui.platform.LocalDensity.current
                    val tabWidthPx = with(density) { tabItemWidth.toPx() }
                    val indicatorCenterOffsetPx = with(density) { ((tabItemWidth - indicatorWidth) / 2).toPx() }
                    val indicatorFraction = (pagerState.currentPage + pagerState.currentPageOffsetFraction)
                        .coerceIn(0f, (rssTabLabels.size - 1).toFloat())
                    Box(
                        modifier = Modifier.fillMaxWidth(),
                        contentAlignment = Alignment.Center,
                    ) {
                        Column(modifier = Modifier.width(tabItemWidth * rssTabLabels.size)) {
                            Row(modifier = Modifier.fillMaxWidth()) {
                                rssTabLabels.forEachIndexed { index, label ->
                                    val selected = pagerState.currentPage == index
                                    Box(
                                        modifier = Modifier
                                            .width(tabItemWidth)
                                            .height(44.dp)
                                            .clickable {
                                                topBarScroll.reset()
                                                pagerScope.launch { pagerState.animateScrollToPage(index) }
                                            },
                                        contentAlignment = Alignment.Center,
                                    ) {
                                        Text(
                                            text = label,
                                            style = MaterialTheme.typography.titleSmall.copy(
                                                fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                                            ),
                                            color = if (selected) {
                                                MaterialTheme.colorScheme.primary
                                            } else {
                                                MaterialTheme.colorScheme.onSurfaceVariant
                                            },
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                    }
                                }
                            }
                            Box(
                                modifier = Modifier
                                    .width(indicatorWidth)
                                    .height(3.dp)
                                    .offset {
                                        androidx.compose.ui.unit.IntOffset(
                                            kotlin.math.round(indicatorFraction * tabWidthPx + indicatorCenterOffsetPx).toInt(),
                                            0,
                                        )
                                    }
                                    .background(
                                        color = MaterialTheme.colorScheme.primary,
                                        shape = RoundedCornerShape(999.dp),
                                    ),
                            )
                        }
                    }
                }
            },
        )

        if (state.status == Status.Offline && articles.isNotEmpty()) {
            OfflineBanner(
                title = stringResource(R.string.offline_title),
                message = stringResource(R.string.offline_body),
                retryLabel = stringResource(R.string.offline_banner_retry),
                onRetry = onRefresh,
            )
        }

        HorizontalPager(
            state = pagerState,
            modifier = Modifier.weight(1f).fillMaxWidth(),
        ) { _ ->
            when {
            state.status == Status.Loading -> LoadingSkeleton()
            state.status == Status.Offline && articles.isEmpty() -> StatePane(
                icon = { Icon(Icons.AutoMirrored.Filled.Article, null, Modifier.size(32.dp)) },
                title = stringResource(R.string.offline_title),
                body = stringResource(
                    if (state.sessionOnlyFolder) R.string.offline_body_session else R.string.offline_body,
                ),
                primaryLabel = stringResource(R.string.action_choose_folder),
                onPrimary = onChooseFolder,
            )
            state.status == Status.Error -> StatePane(
                icon = { Icon(Icons.AutoMirrored.Filled.Article, null, Modifier.size(32.dp)) },
                title = stringResource(R.string.error_sync_title),
                body = stringResource(R.string.error_sync_body),
                reason = state.reason,
                primaryLabel = stringResource(R.string.action_retry),
                onPrimary = onRefresh,
            )
            state.status == Status.EmptySetup -> StatePane(
                icon = { Icon(Icons.AutoMirrored.Filled.Article, null, Modifier.size(32.dp)) },
                title = stringResource(R.string.empty_setup_title),
                body = stringResource(R.string.empty_setup_body_rss),
                primaryLabel = stringResource(R.string.action_choose_folder),
                onPrimary = onChooseFolder,
            )
            state.status == Status.FilteredEmpty -> PullToRefreshBox(
                isRefreshing = state.rssRefreshing,
                onRefresh = onRefresh,
                indicator = {
                    com.simon.youtubereader.ui.FolioPullToRefreshIndicator(
                        isRefreshing = state.rssRefreshing,
                        modifier = Modifier
                            .align(Alignment.TopCenter)
                            .padding(top = 12.dp),
                    )
                },
                modifier = Modifier.fillMaxSize(),
            ) {
                val unreadEmpty = state.query.isBlank() && state.unreadOnly
                StatePane(
                    icon = {
                        Icon(
                            if (unreadEmpty) Icons.Filled.DoneAll else Icons.AutoMirrored.Filled.Article,
                            null,
                            Modifier.size(if (unreadEmpty) 30.dp else 32.dp),
                        )
                    },
                    title = stringResource(
                        if (unreadEmpty) R.string.empty_unread_rss_title else R.string.empty_filtered_rss_title,
                    ),
                    body = stringResource(
                        if (unreadEmpty) R.string.empty_unread_rss_body else R.string.empty_filtered_rss_body,
                    ),
                    primaryLabel = stringResource(
                        if (unreadEmpty) R.string.empty_unread_rss_btn else R.string.clear_filters,
                    ),
                    onPrimary = onClearFilters,
                )
            }
            else -> PullToRefreshBox(
                isRefreshing = state.rssRefreshing,
                onRefresh = onRefresh,
                indicator = {
                    com.simon.youtubereader.ui.FolioPullToRefreshIndicator(
                        isRefreshing = state.rssRefreshing,
                        modifier = Modifier
                            .align(Alignment.TopCenter)
                            .padding(top = 12.dp),
                    )
                },
                modifier = Modifier.fillMaxSize(),
            ) {
                if (articles.isEmpty()) {
                    when {
                        state.rssFeedsCount == 0 -> StatePane(
                            icon = { Icon(Icons.AutoMirrored.Filled.Article, null, Modifier.size(32.dp)) },
                            title = stringResource(R.string.empty_rss_feeds_title),
                            body = stringResource(R.string.empty_rss_feeds_body),
                        )
                        state.rssRefreshing -> LoadingSkeleton()
                        state.rssFeedErrors.isNotEmpty() -> StatePane(
                            icon = {
                                Icon(
                                    Icons.Outlined.Warning,
                                    null,
                                    Modifier.size(32.dp),
                                    tint = MaterialTheme.colorScheme.error,
                                )
                            },
                            title = stringResource(R.string.rss_all_feeds_failed_title),
                            body = stringResource(R.string.rss_all_feeds_failed_body),
                            reason = state.rssFeedErrors.joinToString("\n") {
                                feedErrorLine(it, unsupportedFormatLabel)
                            },
                            primaryLabel = stringResource(R.string.action_retry),
                            onPrimary = onRefresh,
                        )
                        else -> QuietRssCard(onCheckNow = onRefresh)
                    }
                } else if (visibleArticles.isEmpty()) {
                    val unreadOnlyView = smartFilter == SmartFeeds.ALL_UNREAD ||
                        (smartFilter == SmartFeeds.NONE && state.unreadOnly)
                    StatePane(
                        icon = {
                            Icon(
                                if (unreadOnlyView) Icons.Filled.DoneAll else Icons.AutoMirrored.Filled.Article,
                                null,
                                Modifier.size(if (unreadOnlyView) 30.dp else 32.dp),
                            )
                        },
                        title = stringResource(
                            if (unreadOnlyView) R.string.empty_unread_rss_title else R.string.empty_filtered_rss_title,
                        ),
                        body = stringResource(
                            if (unreadOnlyView) R.string.empty_unread_rss_body else R.string.empty_filtered_rss_body,
                        ),
                        primaryLabel = stringResource(R.string.show_all_articles),
                        onPrimary = {
                            smartFilter = SmartFeeds.NONE
                            groupFilter = ""
                            onClearFilters()
                        },
                    )
                } else {
                    LazyColumn(
                        state = listState,
                        modifier = Modifier
                            .fillMaxSize()
                            .nestedScroll(topBarScroll.nestedScrollConnection),
                        contentPadding = PaddingValues(horizontal = 12.dp, vertical = 4.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        if (state.rssFeedErrors.isNotEmpty()) {
                            item(key = "rss-feed-errors") {
                                FeedErrorsBanner(
                                    errors = state.rssFeedErrors,
                                    unsupportedFormatLabel = unsupportedFormatLabel,
                                    onRetry = onRefresh,
                                )
                            }
                        }
                        itemsIndexed(items = visibleArticles, key = { _, article -> article.id }) { index, article ->
                            ArticleRow(
                                article = article,
                                read = readIds.contains(article.id),
                                starred = starredIds.contains(article.id),
                                translatedTitle = translatedTitles[article.title].orEmpty(),
                                onClick = { onOpenArticle(article.id) },
                                modifier = Modifier.folioStaggeredEnter(
                                    index = index,
                                    resetKey = staggerResetKey,
                                    animate = staggerActive && state.query.isBlank(),
                                ),
                            )
                        }
                        item { Spacer(Modifier.height(16.dp)) }
                    }
                }
            }
        }
        }
    }

    if (showFeeds) {
        RssFeedsSheet(
            orderedGroups = orderedGroups,
            feeds = state.snapshot?.feeds.orEmpty(),
            articles = articles,
            readIds = readIds,
            activeGroupFilter = activeGroupFilter,
            newFeedUrl = newFeedUrl,
            onNewFeedUrlChange = { newFeedUrl = it },
            newGroupName = newGroupName,
            onNewGroupNameChange = { newGroupName = it },
            onDismiss = { showFeeds = false },
            onSelectAll = {
                groupFilter = ""
                showFeeds = false
            },
            onSelectGroup = { group ->
                groupFilter = if (groupFilter == group.id) "" else group.id
                showFeeds = false
            },
            onSubscribeFeed = onSubscribeFeed,
            onCreateGroup = onCreateGroup,
            onReorderGroups = { ids -> groupOrder = ids },
            onUnsubscribeFeed = onUnsubscribeFeed,
        )
    }
    editingFeed?.let { feed ->
        var title by remember(feed.id) { mutableStateOf(feed.title) }
        androidx.compose.material3.AlertDialog(
            onDismissRequest = { editingFeed = null },
            title = { Text(stringResource(R.string.rss_rename_feed)) },
            text = {
                OutlinedTextField(
                    value = title,
                    onValueChange = { title = it },
                    singleLine = true,
                )
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        if (title.isNotBlank()) onRenameFeed(feed, title.trim())
                        editingFeed = null
                    },
                ) { Text(stringResource(android.R.string.ok)) }
            },
            dismissButton = {
                TextButton(onClick = { editingFeed = null }) {
                    Text(stringResource(android.R.string.cancel))
                }
            },
        )
    }
}

private fun feedErrorLine(error: FeedError, unsupportedFormatLabel: String): String =
    "${error.feedTitle}: " + if (error.unsupportedFormat) unsupportedFormatLabel else error.message

@Composable
private fun FeedErrorsBanner(
    errors: List<FeedError>,
    unsupportedFormatLabel: String,
    onRetry: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Surface(
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 8.dp)
            .semantics { liveRegion = LiveRegionMode.Polite },
        color = MaterialTheme.colorScheme.errorContainer,
        contentColor = MaterialTheme.colorScheme.onErrorContainer,
        shape = MaterialTheme.shapes.medium,
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 12.dp, vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Icon(
                Icons.Outlined.Warning,
                contentDescription = null,
                modifier = Modifier.size(20.dp),
            )
            Spacer(Modifier.width(8.dp))
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = stringResource(R.string.rss_feed_errors_title),
                    style = MaterialTheme.typography.labelLarge,
                )
                Text(
                    text = errors.joinToString(" · ") { feedErrorLine(it, unsupportedFormatLabel) },
                    style = MaterialTheme.typography.bodySmall,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            TextButton(onClick = onRetry, modifier = Modifier.height(48.dp)) {
                Text(stringResource(R.string.action_retry))
            }
        }
    }
}

@Composable
private fun ArticleRow(
    article: ArticleItem,
    read: Boolean,
    starred: Boolean,
    translatedTitle: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val interactionSource = remember { MutableInteractionSource() }
    val sourceName = article.sourceTitle.ifBlank { stringResource(R.string.source_label) }
    Surface(
        modifier = modifier
            .fillMaxWidth()
            .pressFeedback(interactionSource),
        shape = RoundedCornerShape(16.dp),
        color = MaterialTheme.colorScheme.surfaceContainerLowest,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .clickable(
                    interactionSource = interactionSource,
                    indication = androidx.compose.material3.ripple(),
                    onClick = onClick,
                )
                .padding(horizontal = 14.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                FeedIcon(
                    avatarUrl = article.feedAvatarUrl,
                    seed = article.feedId,
                    title = sourceName,
                    size = 18.dp,
                )
                Text(
                    text = sourceName,
                    style = MaterialTheme.typography.labelMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false),
                )
                if (article.publishedAt.isNotBlank()) {
                    Text(
                        text = "·",
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Text(
                        text = relativeTime(article.publishedAt),
                        style = MaterialTheme.typography.labelMedium.copy(fontFeatureSettings = "tnum"),
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        softWrap = false,
                        maxLines = 1,
                    )
                }
                Spacer(Modifier.weight(1f))
                if (starred) {
                    Icon(
                        imageVector = Icons.Filled.Star,
                        contentDescription = stringResource(R.string.smart_feed_starred),
                        tint = LocalExtendedColors.current.warning,
                        modifier = Modifier.size(16.dp),
                    )
                }
            }

            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(12.dp),
                verticalAlignment = Alignment.Top,
            ) {
                if (!read) {
                    Box(
                        modifier = Modifier
                            .padding(top = 6.dp)
                            .size(8.dp)
                            .clip(CircleShape)
                            .background(MaterialTheme.colorScheme.primary),
                    )
                }
                Column(
                    modifier = Modifier.weight(1f),
                    verticalArrangement = Arrangement.spacedBy(3.dp),
                ) {
                    Text(
                        text = article.title,
                        style = MaterialTheme.typography.titleSmall.copy(
                            fontWeight = if (read) FontWeight.Normal else FontWeight.SemiBold,
                            lineBreak = LineBreak.Paragraph,
                        ),
                        color = if (read) {
                            MaterialTheme.colorScheme.onSurfaceVariant
                        } else {
                            MaterialTheme.colorScheme.onSurface
                        },
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
                    if (translatedTitle.isNotBlank() && translatedTitle != article.title) {
                        Text(
                            text = translatedTitle,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.primary,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                    if (article.summary.isNotBlank()) {
                        Text(
                            text = article.summary,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
                ArticleThumbnail(
                    heroImageUrl = article.heroImageUrl,
                    feedAvatarUrl = article.feedAvatarUrl,
                    feedSeed = article.feedId,
                    feedTitle = sourceName,
                    size = 72.dp,
                )
            }
        }
    }
}


@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun RssFeedsSheet(
    orderedGroups: List<com.simon.youtubereader.data.SyncedRssGroup>,
    feeds: List<com.simon.youtubereader.data.SyncedFeed>,
    articles: List<ArticleItem>,
    readIds: Set<String>,
    activeGroupFilter: String,
    newFeedUrl: String,
    onNewFeedUrlChange: (String) -> Unit,
    newGroupName: String,
    onNewGroupNameChange: (String) -> Unit,
    onDismiss: () -> Unit,
    onSelectAll: () -> Unit,
    onSelectGroup: (com.simon.youtubereader.data.SyncedRssGroup) -> Unit,
    onSubscribeFeed: (String) -> Unit,
    onCreateGroup: (String) -> Unit,
    onReorderGroups: (List<String>) -> Unit,
    onUnsubscribeFeed: (com.simon.youtubereader.data.SyncedFeed) -> Unit,
) {
    val localGroups = remember {
        androidx.compose.runtime.mutableStateListOf<com.simon.youtubereader.data.SyncedRssGroup>()
    }
    androidx.compose.runtime.LaunchedEffect(orderedGroups) {
        localGroups.clear()
        localGroups.addAll(orderedGroups)
    }
    var selectedGroupId by remember(orderedGroups) { mutableStateOf(orderedGroups.firstOrNull()?.id ?: NEW_GROUP_ID) }
    var groupMenuOpen by remember { mutableStateOf(false) }
    var confirmUnsubId by remember { mutableStateOf<String?>(null) }
    val groupForFeed = remember(localGroups) {
        buildMap {
            localGroups.forEach { group -> group.feedIds.forEach { put(it, group.id) } }
        }
    }
    val unreadByFeed = remember(articles, readIds) {
        articles.filter { !readIds.contains(it.id) }.groupingBy { it.feedId }.eachCount()
    }
    val totalUnread = remember(articles, readIds) { articles.count { !readIds.contains(it.id) } }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        containerColor = MaterialTheme.colorScheme.surfaceContainerLowest,
        sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp)
                .padding(bottom = 28.dp),
        ) {
            Text(
                stringResource(R.string.rss_feeds_manage_title),
                style = MaterialTheme.typography.titleLarge.copy(fontWeight = FontWeight.SemiBold),
                modifier = Modifier.padding(start = 4.dp, bottom = 10.dp),
            )
            Surface(
                shape = RoundedCornerShape(22.dp),
                color = MaterialTheme.colorScheme.surfaceContainerLow,
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Column(
                    modifier = Modifier.padding(12.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        Icon(Icons.Filled.Add, null, Modifier.size(15.dp))
                        Text(
                            stringResource(R.string.sheet_add_subscription_title),
                            style = MaterialTheme.typography.labelMedium.copy(fontSize = 12.sp, fontWeight = FontWeight.SemiBold),
                        )
                    }
                    RssSheetTextField(
                        value = newFeedUrl,
                        onValueChange = onNewFeedUrlChange,
                        placeholder = stringResource(R.string.sheet_rss_input_placeholder),
                    )
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Box(modifier = Modifier.weight(1f)) {
                            val selectedLabel = if (selectedGroupId == NEW_GROUP_ID) {
                                stringResource(R.string.sheet_new_group_option)
                            } else {
                                localGroups.firstOrNull { it.id == selectedGroupId }?.name
                                    ?: stringResource(R.string.sheet_new_group_option)
                            }
                            Surface(
                                onClick = { groupMenuOpen = true },
                                shape = RoundedCornerShape(10.dp),
                                color = MaterialTheme.colorScheme.surfaceContainerLowest,
                                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                                modifier = Modifier.fillMaxWidth().height(38.dp),
                            ) {
                                Row(
                                    modifier = Modifier.fillMaxSize().padding(horizontal = 12.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                ) {
                                    Text(
                                        selectedLabel,
                                        style = MaterialTheme.typography.bodySmall.copy(fontSize = 12.5.sp),
                                        color = MaterialTheme.colorScheme.onSurface,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f),
                                    )
                                    Icon(Icons.Filled.ExpandMore, null, Modifier.size(18.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
                                }
                            }
                            DropdownMenu(expanded = groupMenuOpen, onDismissRequest = { groupMenuOpen = false }) {
                                localGroups.forEach { group ->
                                    DropdownMenuItem(
                                        text = { Text(group.name) },
                                        onClick = {
                                            selectedGroupId = group.id
                                            groupMenuOpen = false
                                        },
                                    )
                                }
                                DropdownMenuItem(
                                    text = { Text(stringResource(R.string.sheet_new_group_option)) },
                                    onClick = {
                                        selectedGroupId = NEW_GROUP_ID
                                        groupMenuOpen = false
                                    },
                                )
                            }
                        }
                        androidx.compose.material3.Button(
                            onClick = {
                                val raw = newFeedUrl.trim()
                                if (raw.isNotEmpty()) {
                                    if (selectedGroupId == NEW_GROUP_ID) {
                                        val gName = newGroupName.trim()
                                        if (gName.isNotEmpty()) {
                                            onCreateGroup(gName)
                                            onNewGroupNameChange("")
                                        }
                                    }
                                    onSubscribeFeed(raw)
                                    onNewFeedUrlChange("")
                                }
                            },
                            enabled = newFeedUrl.isNotBlank() && (selectedGroupId != NEW_GROUP_ID || newGroupName.isNotBlank()),
                            shape = CircleShape,
                            contentPadding = PaddingValues(horizontal = 16.dp),
                            modifier = Modifier.height(38.dp),
                        ) {
                            Text(stringResource(R.string.rss_add_feed), style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.SemiBold))
                        }
                    }
                    if (selectedGroupId == NEW_GROUP_ID) {
                        RssSheetTextField(
                            value = newGroupName,
                            onValueChange = onNewGroupNameChange,
                            placeholder = stringResource(R.string.rss_new_group_hint),
                        )
                    }
                }
            }
            Spacer(Modifier.height(14.dp))
            RssSheetRow(
                label = stringResource(R.string.sheet_all),
                count = totalUnread,
                selected = activeGroupFilter.isEmpty(),
                leading = {
                    Icon(
                        Icons.Filled.DoneAll,
                        null,
                        Modifier.size(18.dp),
                        tint = if (activeGroupFilter.isEmpty()) MaterialTheme.colorScheme.onPrimaryContainer else MaterialTheme.colorScheme.onSurface,
                    )
                },
                onClick = onSelectAll,
            )
            RssSheetSectionHeader(title = stringResource(R.string.sheet_groups), hint = stringResource(R.string.sheet_drag_sort))
            if (localGroups.isNotEmpty()) {
                ReorderableColumn(
                    list = localGroups,
                    onSettle = { from, to ->
                        if (from != to) {
                            val moved = localGroups.removeAt(from)
                            localGroups.add(to, moved)
                            onReorderGroups(localGroups.map { it.id })
                        }
                    },
                    modifier = Modifier.fillMaxWidth(),
                    verticalArrangement = Arrangement.spacedBy(2.dp),
                ) { _, group, _ ->
                    androidx.compose.runtime.key(group.id) {
                        ReorderableItem {
                            val handleModifier = Modifier.draggableHandle()
                            val groupUnread = group.feedIds.sumOf { unreadByFeed[it] ?: 0 }
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(2.dp),
                            ) {
                                Box(
                                    modifier = handleModifier.size(28.dp, 40.dp),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Icon(
                                        Icons.Filled.DragHandle,
                                        stringResource(R.string.sheet_drag_sort),
                                        Modifier.size(16.dp),
                                        tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.65f),
                                    )
                                }
                                RssSheetRow(
                                    label = group.name,
                                    count = groupUnread,
                                    selected = activeGroupFilter == group.id,
                                    modifier = Modifier.weight(1f),
                                    onClick = { onSelectGroup(group) },
                                )
                            }
                        }
                    }
                }
            }
            RssSheetSectionHeader(title = stringResource(R.string.rss_feeds_section_title))
            feeds.forEach { feed ->
                val confirming = confirmUnsubId == feed.id
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    RssSheetRow(
                        label = feed.title,
                        count = unreadByFeed[feed.id] ?: 0,
                        selected = false,
                        leading = { FeedIcon(avatarUrl = "", seed = feed.id, title = feed.title, size = 18.dp) },
                        modifier = Modifier.weight(1f),
                        onClick = {},
                    )
                    if (confirming) {
                        Surface(
                            onClick = { confirmUnsubId = null },
                            shape = CircleShape,
                            color = MaterialTheme.colorScheme.surfaceContainerLow,
                            modifier = Modifier.height(32.dp),
                        ) {
                            Text(
                                stringResource(R.string.action_cancel),
                                style = MaterialTheme.typography.labelSmall,
                                modifier = Modifier.padding(horizontal = 9.dp, vertical = 8.dp),
                            )
                        }
                        Surface(
                            onClick = {
                                confirmUnsubId = null
                                onUnsubscribeFeed(feed)
                            },
                            shape = CircleShape,
                            color = MaterialTheme.colorScheme.error,
                            modifier = Modifier.height(32.dp),
                        ) {
                            Text(
                                stringResource(R.string.rss_unsubscribe),
                                style = MaterialTheme.typography.labelSmall.copy(color = MaterialTheme.colorScheme.onError),
                                modifier = Modifier.padding(horizontal = 11.dp, vertical = 8.dp),
                            )
                        }
                    } else {
                        Surface(
                            onClick = { confirmUnsubId = feed.id },
                            shape = CircleShape,
                            color = androidx.compose.ui.graphics.Color.Transparent,
                            modifier = Modifier.height(32.dp),
                        ) {
                            Box(Modifier.padding(horizontal = 8.dp), contentAlignment = Alignment.Center) {
                                Icon(
                                    Icons.Filled.Delete,
                                    stringResource(R.string.rss_unsubscribe),
                                    Modifier.size(16.dp),
                                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

private const val NEW_GROUP_ID = "__new__"

@Composable
private fun RssSheetTextField(value: String, onValueChange: (String) -> Unit, placeholder: String) {
    BasicTextField(
        value = value,
        onValueChange = onValueChange,
        singleLine = true,
        textStyle = MaterialTheme.typography.bodySmall.copy(fontSize = 12.5.sp, color = MaterialTheme.colorScheme.onSurface),
        cursorBrush = SolidColor(MaterialTheme.colorScheme.primary),
        modifier = Modifier.fillMaxWidth(),
        decorationBox = { inner ->
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(38.dp)
                    .background(MaterialTheme.colorScheme.surfaceContainerLowest, RoundedCornerShape(10.dp))
                    .border(1.dp, MaterialTheme.colorScheme.outlineVariant, RoundedCornerShape(10.dp))
                    .padding(horizontal = 12.dp),
                contentAlignment = Alignment.CenterStart,
            ) {
                if (value.isEmpty()) {
                    Text(
                        placeholder,
                        style = MaterialTheme.typography.bodySmall.copy(fontSize = 12.5.sp),
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                inner()
            }
        },
    )
}

@Composable
private fun RssSheetSectionHeader(title: String, hint: String? = null) {
    Row(
        modifier = Modifier.fillMaxWidth().padding(start = 6.dp, end = 6.dp, top = 14.dp, bottom = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text(
            title,
            style = MaterialTheme.typography.labelMedium.copy(fontSize = 12.sp, fontWeight = FontWeight.Medium),
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        if (hint != null) {
            Text(
                hint,
                style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.78f),
            )
        }
    }
}

@Composable
private fun RssSheetRow(
    label: String,
    count: Int?,
    selected: Boolean,
    modifier: Modifier = Modifier,
    leading: (@Composable () -> Unit)? = null,
    onClick: () -> Unit,
) {
    val contentColor = if (selected) MaterialTheme.colorScheme.onPrimaryContainer else MaterialTheme.colorScheme.onSurface
    Surface(
        onClick = onClick,
        shape = RoundedCornerShape(16.dp),
        color = if (selected) MaterialTheme.colorScheme.primaryContainer else androidx.compose.ui.graphics.Color.Transparent,
        contentColor = contentColor,
        modifier = modifier.fillMaxWidth(),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth().height(48.dp).padding(horizontal = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            if (leading != null) leading()
            Text(
                label,
                style = MaterialTheme.typography.bodyMedium.copy(fontSize = 14.sp, fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
            if (count != null) {
                Text(
                    count.toString(),
                    style = MaterialTheme.typography.labelSmall.copy(fontSize = 12.sp, fontFeatureSettings = "tnum"),
                    color = if (selected) MaterialTheme.colorScheme.onPrimaryContainer else MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            if (selected) {
                Icon(androidx.compose.material.icons.Icons.Filled.CheckCircle, null, Modifier.size(18.dp), tint = MaterialTheme.colorScheme.onPrimaryContainer)
            }
        }
    }
}
