package com.simon.youtubereader.ui.videos

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.FormatListBulleted
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.ArrowDownward
import androidx.compose.material.icons.filled.ArrowUpward
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Clear
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.DeleteOutline
import androidx.compose.material.icons.filled.DoneAll
import androidx.compose.material.icons.filled.DragHandle
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.FavoriteBorder
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.InputChip
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedCard
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.SnackbarDuration
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.SnackbarResult
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.material3.rememberTopAppBarState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import com.simon.youtubereader.R
import com.simon.youtubereader.data.ChannelGroupInfo
import com.simon.youtubereader.data.ChannelInfo
import com.simon.youtubereader.data.VideoItem
import com.simon.youtubereader.data.youTubeThumbnailFallbacks
import com.simon.youtubereader.ui.ChannelAvatar
import com.simon.youtubereader.ui.LoadingSkeleton
import com.simon.youtubereader.ui.NetworkThumbnail
import com.simon.youtubereader.ui.OfflineBanner
import com.simon.youtubereader.ui.ReadDot
import com.simon.youtubereader.ui.StatePane
import com.simon.youtubereader.ui.Status
import com.simon.youtubereader.ui.VideoGridLoadingSkeleton
import com.simon.youtubereader.ui.WorkspaceUiState
import com.simon.youtubereader.ui.folioFocusRing
import com.simon.youtubereader.ui.formatDuration
import com.simon.youtubereader.ui.relativeTime
import kotlinx.coroutines.launch
import kotlin.math.roundToInt

private const val TAB_ALL = 0
private const val TAB_UNWATCHED = 1
private const val TAB_FAVORITES = 2

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun VideosScreen(
    state: WorkspaceUiState,
    videoDestination: String,
    onSelectDestination: (String) -> Unit,
    onOpenChannel: (String) -> Unit,
    onOpenVideo: (String) -> Unit,
    onChooseFolder: () -> Unit,
    onRefresh: () -> Unit,
    onQueryChange: (String) -> Unit,
    onUnreadOnlyChange: (Boolean) -> Unit,
    onClearFilters: () -> Unit,
    modifier: Modifier = Modifier,
    onOpenSettings: () -> Unit = {},
    onMarkAllRead: () -> Unit = {},
    channelHistory: (String) -> ChannelHistoryUi = { ChannelHistoryUi() },
    onLoadHistory: (String) -> Unit = {},
    refreshing: Boolean = false,
    onAddChannel: (String) -> Unit = {},
    onAddGroup: (String) -> Unit = {},
    onReorderGroups: (List<String>) -> Unit = {},
    onUnsubscribeChannel: (String) -> Unit = {},
    onRestoreChannel: (String) -> Unit = {},
    openChannelsSheetRequest: Boolean = false,
    onChannelsSheetRequestHandled: () -> Unit = {},
) {
    val topBarScroll = com.simon.youtubereader.ui.rememberFolioTopBarScrollState()
    val scope = rememberCoroutineScope()
    val resources = LocalResources.current
    val snackbarHostState = remember { SnackbarHostState() }
    var sheetOpen by rememberSaveable { mutableStateOf(false) }
    var searchOpen by rememberSaveable { mutableStateOf(false) }
    LaunchedEffect(searchOpen) {
        topBarScroll.searchExpanded = searchOpen
        if (searchOpen) topBarScroll.show()
    }
    val searchFocusRequester = remember { FocusRequester() }
    val keyboardController = LocalSoftwareKeyboardController.current
    val snapshot = state.snapshot
    val readIds = snapshot?.readVideoIds.orEmpty()
    val favoriteIds = snapshot?.favoriteVideoIds.orEmpty()
    val channels = snapshot?.channels.orEmpty()
    val groups = snapshot?.groups.orEmpty()
    val videos = state.videos

    val initialTab = when {
        videoDestination == VIDEO_DEST_FAVORITES -> TAB_FAVORITES
        state.unreadOnly -> TAB_UNWATCHED
        else -> TAB_ALL
    }
    val pagerState = rememberPagerState(initialPage = initialTab, pageCount = { 3 })

    LaunchedEffect(openChannelsSheetRequest) {
        if (openChannelsSheetRequest) {
            sheetOpen = true
            onChannelsSheetRequestHandled()
        }
    }

    LaunchedEffect(videoDestination, state.unreadOnly) {
        val target = when {
            videoDestination == VIDEO_DEST_FAVORITES -> TAB_FAVORITES
            state.unreadOnly -> TAB_UNWATCHED
            else -> TAB_ALL
        }
        if (pagerState.currentPage != target && !pagerState.isScrollInProgress) {
            pagerState.animateScrollToPage(target)
        }
    }

    LaunchedEffect(pagerState.settledPage) {
        when (pagerState.settledPage) {
            TAB_ALL -> {
                if (videoDestination == VIDEO_DEST_FAVORITES) onSelectDestination(VIDEO_DEST_ALL)
                if (state.unreadOnly) onUnreadOnlyChange(false)
            }
            TAB_UNWATCHED -> {
                if (videoDestination == VIDEO_DEST_FAVORITES) onSelectDestination(VIDEO_DEST_ALL)
                if (!state.unreadOnly) onUnreadOnlyChange(true)
            }
            TAB_FAVORITES -> {
                if (videoDestination != VIDEO_DEST_FAVORITES) onSelectDestination(VIDEO_DEST_FAVORITES)
            }
        }
    }

    fun closeSearch() {
        searchOpen = false
        onQueryChange("")
        keyboardController?.hide()
    }

    LaunchedEffect(searchOpen) {
        if (searchOpen) {
            searchFocusRequester.requestFocus()
            keyboardController?.show()
        }
    }

    BackHandler(enabled = searchOpen) {
        closeSearch()
    }

    val selectedChannelId = VideoNavigation.channelIdOf(videoDestination)
    val selectedGroupId = VideoNavigation.groupIdOf(videoDestination)
    val scopeChipLabel = when {
        selectedChannelId != null -> channels.firstOrNull { it.id == selectedChannelId }?.title ?: selectedChannelId
        selectedGroupId != null -> groups.firstOrNull { it.id == selectedGroupId }?.name ?: selectedGroupId
        else -> null
    }

    Box(modifier = modifier.fillMaxSize()) {
        Column(modifier = Modifier.fillMaxSize()) {
            val tabLabels = listOf(
                stringResource(R.string.filter_all),
                stringResource(R.string.filter_unwatched),
                stringResource(R.string.filter_favorites),
            )
            com.simon.youtubereader.ui.FolioCollapsibleTopChrome(
                scrollState = topBarScroll,
                topBar = {
                    TopAppBar(
                        title = {
                            if (searchOpen) {
                                Surface(
                                    shape = CircleShape,
                                    color = MaterialTheme.colorScheme.surfaceContainerLowest,
                                    border = androidx.compose.foundation.BorderStroke(
                                        1.dp,
                                        MaterialTheme.colorScheme.outlineVariant,
                                    ),
                                    shadowElevation = 1.dp,
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .padding(end = 12.dp)
                                        .height(44.dp),
                                ) {
                                    Row(
                                        modifier = Modifier
                                            .fillMaxSize()
                                            .padding(horizontal = 4.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                    ) {
                                        IconButton(
                                            onClick = { closeSearch() },
                                            modifier = Modifier.size(36.dp),
                                        ) {
                                            Icon(
                                                Icons.AutoMirrored.Filled.ArrowBack,
                                                stringResource(R.string.action_back),
                                                modifier = Modifier.size(20.dp),
                                            )
                                        }
                                        BasicTextField(
                                            value = state.query,
                                            onValueChange = onQueryChange,
                                            singleLine = true,
                                            textStyle = MaterialTheme.typography.bodyLarge.copy(
                                                color = MaterialTheme.colorScheme.onSurface,
                                            ),
                                            cursorBrush = SolidColor(MaterialTheme.colorScheme.primary),
                                            modifier = Modifier
                                                .weight(1f)
                                                .focusRequester(searchFocusRequester),
                                            decorationBox = { innerTextField ->
                                                Box(
                                                    modifier = Modifier.fillMaxWidth(),
                                                    contentAlignment = Alignment.CenterStart,
                                                ) {
                                                    if (state.query.isEmpty()) {
                                                        Text(
                                                            stringResource(R.string.search_hint),
                                                            style = MaterialTheme.typography.bodyLarge,
                                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                                        )
                                                    }
                                                    innerTextField()
                                                }
                                            },
                                        )
                                        if (state.query.isNotEmpty()) {
                                            IconButton(
                                                onClick = {
                                                    onQueryChange("")
                                                    searchFocusRequester.requestFocus()
                                                },
                                                modifier = Modifier.size(36.dp),
                                            ) {
                                                Icon(
                                                    Icons.Filled.Clear,
                                                    stringResource(R.string.clear_search),
                                                    modifier = Modifier.size(18.dp),
                                                )
                                            }
                                        }
                                    }
                                }
                            } else {
                                Text(stringResource(R.string.title_videos))
                            }
                        },
                        navigationIcon = {},
                        actions = {
                            if (!searchOpen) {
                                IconButton(onClick = { searchOpen = true }) {
                                    Icon(Icons.Filled.Search, stringResource(R.string.action_search))
                                }
                                IconButton(onClick = onMarkAllRead) {
                                    Icon(Icons.Filled.DoneAll, stringResource(R.string.action_mark_all_read))
                                }
                                IconButton(onClick = { sheetOpen = true }) {
                                    Icon(Icons.AutoMirrored.Filled.FormatListBulleted, stringResource(R.string.sheet_channels_groups))
                                }
                                val refreshLabel = stringResource(R.string.action_refresh)
                                IconButton(onClick = onRefresh, enabled = !refreshing) {
                                    if (refreshing) {
                                        CircularProgressIndicator(
                                            modifier = Modifier
                                                .size(20.dp)
                                                .semantics { contentDescription = refreshLabel },
                                            strokeWidth = 2.dp,
                                        )
                                    } else {
                                        Icon(Icons.Filled.Refresh, refreshLabel)
                                    }
                                }
                                IconButton(onClick = onOpenSettings) {
                                    Icon(Icons.Filled.Settings, stringResource(R.string.nav_settings))
                                }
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
                        // Compact centered tabs matching prototype (~128 / 194 / 260 on 390dp)
                        val tabItemWidth = 66.dp
                        val indicatorWidth = 24.dp
                        val indicatorFraction = (pagerState.currentPage + pagerState.currentPageOffsetFraction)
                            .coerceIn(0f, (tabLabels.size - 1).toFloat())
                        val density = androidx.compose.ui.platform.LocalDensity.current
                        val tabWidthPx = with(density) { tabItemWidth.toPx() }
                        val indicatorCenterOffsetPx = with(density) { ((tabItemWidth - indicatorWidth) / 2).toPx() }
                        Box(
                            modifier = Modifier.fillMaxWidth(),
                            contentAlignment = Alignment.Center,
                        ) {
                            Column(modifier = Modifier.width(tabItemWidth * tabLabels.size)) {
                                Row(modifier = Modifier.fillMaxWidth()) {
                                    tabLabels.forEachIndexed { index, label ->
                                        val selected = pagerState.currentPage == index
                                        Box(
                                            modifier = Modifier
                                                .width(tabItemWidth)
                                                .height(44.dp)
                                                .clickable {
                                                    topBarScroll.reset()
                                                    when (index) {
                                                        TAB_ALL -> {
                                                            if (videoDestination == VIDEO_DEST_FAVORITES) onSelectDestination(VIDEO_DEST_ALL)
                                                            if (state.unreadOnly) onUnreadOnlyChange(false)
                                                        }
                                                        TAB_UNWATCHED -> {
                                                            if (videoDestination == VIDEO_DEST_FAVORITES) onSelectDestination(VIDEO_DEST_ALL)
                                                            if (!state.unreadOnly) onUnreadOnlyChange(true)
                                                        }
                                                        TAB_FAVORITES -> {
                                                            if (videoDestination != VIDEO_DEST_FAVORITES) onSelectDestination(VIDEO_DEST_FAVORITES)
                                                        }
                                                    }
                                                    scope.launch { pagerState.animateScrollToPage(index) }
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
                                        .offset { IntOffset((indicatorFraction * tabWidthPx + indicatorCenterOffsetPx).roundToInt(), 0) }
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

            com.simon.youtubereader.ui.CollapseAnimatedVisibility(visible = scopeChipLabel != null) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    InputChip(
                        selected = true,
                        onClick = { onSelectDestination(VIDEO_DEST_ALL) },
                        label = {
                            Text(
                                scopeChipLabel.orEmpty(),
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        },
                        trailingIcon = {
                            Icon(
                                Icons.Filled.Close,
                                contentDescription = stringResource(R.string.clear_filters),
                                modifier = Modifier.size(16.dp),
                            )
                        },
                    )
                }
            }

            when {
                state.status == Status.Loading -> VideoGridLoadingSkeleton()
                state.status == Status.Offline && videos.isEmpty() -> StatePane(
                    icon = { Icon(Icons.Filled.PlayArrow, null, Modifier.size(32.dp)) },
                    title = stringResource(R.string.offline_title),
                    body = stringResource(
                        if (state.sessionOnlyFolder) R.string.offline_body_session else R.string.offline_body,
                    ),
                    primaryLabel = stringResource(R.string.action_choose_folder),
                    onPrimary = onChooseFolder,
                )
                state.status == Status.Error -> StatePane(
                    icon = { Icon(Icons.Filled.PlayArrow, null, Modifier.size(32.dp)) },
                    title = stringResource(R.string.error_sync_title),
                    body = stringResource(R.string.error_sync_body),
                    reason = state.reason,
                    primaryLabel = stringResource(R.string.action_retry),
                    onPrimary = onRefresh,
                )
                state.status == Status.EmptySetup -> StatePane(
                    icon = { Icon(Icons.Filled.PlayArrow, null, Modifier.size(32.dp)) },
                    title = stringResource(R.string.empty_setup_title),
                    body = stringResource(R.string.empty_setup_body_videos),
                    primaryLabel = stringResource(R.string.action_choose_folder),
                    onPrimary = onChooseFolder,
                )
                else -> {
                    if (state.status == Status.Offline) {
                        OfflineBanner(
                            message = stringResource(R.string.offline_banner_message),
                            retryLabel = stringResource(R.string.offline_banner_retry),
                            onRetry = onRefresh,
                        )
                    }
                    HorizontalPager(
                        state = pagerState,
                        modifier = Modifier.fillMaxSize().testTag("videos-pager"),
                    ) { page ->
                        val pageVideos = remember(videos, readIds, favoriteIds, page) {
                            when (page) {
                                TAB_UNWATCHED -> videos.filter { it.id !in readIds }
                                TAB_FAVORITES -> videos.filter { it.id in favoriteIds }
                                else -> videos
                            }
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
                            val isStaleFavoritesSlice = videoDestination == VIDEO_DEST_FAVORITES && page != TAB_FAVORITES
                            if (page == TAB_FAVORITES && pageVideos.isEmpty() && state.query.isBlank()) {
                                StatePane(
                                    icon = { Icon(Icons.Filled.FavoriteBorder, null, Modifier.size(32.dp)) },
                                    title = stringResource(R.string.empty_favorites_title),
                                    body = stringResource(R.string.empty_favorites_body),
                                    primaryLabel = stringResource(R.string.action_browse_channels),
                                    onPrimary = { sheetOpen = true },
                                )
                            } else if (state.status == Status.FilteredEmpty && pageVideos.isEmpty() && page == pagerState.settledPage && !isStaleFavoritesSlice) {
                                StatePane(
                                    icon = { Icon(Icons.Filled.PlayArrow, null, Modifier.size(32.dp)) },
                                    title = stringResource(R.string.empty_filtered_videos_title),
                                    body = stringResource(R.string.empty_filtered_videos_body),
                                    primaryLabel = stringResource(R.string.clear_filters),
                                    onPrimary = onClearFilters,
                                )
                            } else if (isStaleFavoritesSlice && pageVideos.isEmpty()) {
                                VideoGridLoadingSkeleton()
                            } else if (pageVideos.isEmpty()) {
                                val emptyState = VideoNavigation.emptyState(videoDestination)
                                when {
                                    page == TAB_FAVORITES -> StatePane(
                                        icon = { Icon(Icons.Filled.FavoriteBorder, null, Modifier.size(32.dp)) },
                                        title = stringResource(R.string.empty_favorites_title),
                                        body = stringResource(R.string.empty_favorites_body),
                                        primaryLabel = stringResource(R.string.action_browse_channels),
                                        onPrimary = { sheetOpen = true },
                                    )
                                    page == TAB_UNWATCHED -> StatePane(
                                        icon = { Icon(Icons.Filled.PlayArrow, null, Modifier.size(32.dp)) },
                                        title = stringResource(R.string.empty_filtered_videos_title),
                                        body = stringResource(R.string.empty_filtered_videos_body),
                                        primaryLabel = stringResource(R.string.clear_filters),
                                        onPrimary = { onUnreadOnlyChange(false) },
                                    )
                                    state.videoDestinationEmpty && emptyState == VideoEmptyState.ChannelHistory -> QuietChannelEmpty(
                                        history = channelHistory(selectedChannelId.orEmpty()),
                                        onLoad = { selectedChannelId?.let(onLoadHistory) },
                                    )
                                    state.videoDestinationEmpty -> StatePane(
                                        icon = { Icon(Icons.AutoMirrored.Filled.FormatListBulleted, null, Modifier.size(32.dp)) },
                                        title = stringResource(R.string.empty_channel_videos_title),
                                        body = stringResource(R.string.empty_channel_videos_body),
                                        primaryLabel = stringResource(R.string.filter_all_channels),
                                        onPrimary = { onSelectDestination(VIDEO_DEST_ALL) },
                                    )
                                    else -> StatePane(
                                        icon = { Icon(Icons.Filled.PlayArrow, null, Modifier.size(32.dp)) },
                                        title = stringResource(R.string.empty_videos_title),
                                        body = stringResource(R.string.empty_videos_body),
                                    )
                                }
                            } else {
                                LazyVerticalGrid(
                                    columns = GridCells.Fixed(2),
                                    modifier = Modifier
                                        .testTag("videos-grid")
                                        .fillMaxSize()
                                        .nestedScroll(topBarScroll.nestedScrollConnection),
                                    contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
                                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                                    verticalArrangement = Arrangement.spacedBy(12.dp),
                                ) {
                                    items(count = pageVideos.size, key = { index -> pageVideos[index].id }) { index ->
                                        val video = pageVideos[index]
                                        VideoCard(
                                            video = video,
                                            avatarUrl = channels.firstOrNull { it.id == video.channelId }?.avatarUrl.orEmpty(),
                                            read = readIds.contains(video.id),
                                            favorite = favoriteIds.contains(video.id),
                                            onClick = { onOpenVideo(video.id) },
                                            onOpenChannel = { onOpenChannel(video.channelId) },
                                        )
                                    }
                                    if (selectedChannelId != null) {
                                        item(key = "channel-history", span = { GridItemSpan(maxLineSpan) }) {
                                            ChannelHistoryControl(
                                                history = channelHistory(selectedChannelId),
                                                onLoad = { onLoadHistory(selectedChannelId) },
                                                modifier = Modifier.padding(top = 4.dp, bottom = 8.dp),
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

        com.simon.youtubereader.ui.FolioSnackbarHost(
            hostState = snackbarHostState,
            modifier = Modifier
                .align(Alignment.BottomCenter)
                .padding(bottom = 16.dp),
        )
    }

    if (sheetOpen) {
        ChannelsAndGroupsSheet(
            videoDestination = videoDestination,
            unreadOnly = state.unreadOnly,
            groups = groups,
            channels = channels,
            onDismiss = { sheetOpen = false },
            onSelectDestination = { dest, unread ->
                onSelectDestination(dest)
                onUnreadOnlyChange(unread)
                sheetOpen = false
            },
            onAddChannel = onAddChannel,
            onAddGroup = onAddGroup,
            onReorderGroups = onReorderGroups,
            onUnsubscribeChannel = { channel ->
                onUnsubscribeChannel(channel.id)
                scope.launch {
                    val result = snackbarHostState.showSnackbar(
                        message = resources.getString(R.string.sheet_unsubscribed, channel.title),
                        actionLabel = resources.getString(R.string.action_undo),
                        duration = SnackbarDuration.Short,
                    )
                    if (result == SnackbarResult.ActionPerformed) {
                        onRestoreChannel(channel.id)
                    }
                }
            },
        )
    }
}

@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
private fun ChannelsAndGroupsSheet(
    videoDestination: String,
    unreadOnly: Boolean,
    groups: List<ChannelGroupInfo>,
    channels: List<ChannelInfo>,
    onDismiss: () -> Unit,
    onSelectDestination: (String, Boolean) -> Unit,
    onAddChannel: (String) -> Unit,
    onAddGroup: (String) -> Unit,
    onReorderGroups: (List<String>) -> Unit,
    onUnsubscribeChannel: (ChannelInfo) -> Unit,
) {
    var addMode by remember { mutableStateOf<String?>(null) }
    var inputText by remember { mutableStateOf("") }
    var confirmUnsubscribeId by remember { mutableStateOf<String?>(null) }
    val localGroups = remember(groups) { mutableStateListOf<ChannelGroupInfo>().apply { addAll(groups) } }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = androidx.compose.material3.rememberModalBottomSheetState(skipPartiallyExpanded = true),
    ) {
        LazyColumn(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp),
        ) {
            item {
                FlowRow(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(bottom = 8.dp),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                    itemVerticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        stringResource(R.string.sheet_channels_groups),
                        style = MaterialTheme.typography.titleLarge,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                        TextButton(onClick = {
                            addMode = if (addMode == "group") null else "group"
                            inputText = ""
                        }) {
                            Icon(Icons.Filled.Add, null, Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text(
                                stringResource(R.string.sheet_add_group),
                                maxLines = 1,
                                softWrap = false,
                            )
                        }
                        TextButton(onClick = {
                            addMode = if (addMode == "channel") null else "channel"
                            inputText = ""
                        }) {
                            Icon(Icons.Filled.Add, null, Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text(
                                stringResource(R.string.sheet_add_channel),
                                maxLines = 1,
                                softWrap = false,
                            )
                        }
                    }
                }
            }

            if (addMode != null) {
                item {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(bottom = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        OutlinedTextField(
                            value = inputText,
                            onValueChange = { inputText = it },
                            placeholder = {
                                Text(
                                    stringResource(
                                        if (addMode == "group") R.string.rss_new_group_hint
                                        else R.string.sheet_channel_input_hint,
                                    ),
                                )
                            },
                            singleLine = true,
                            modifier = Modifier.weight(1f),
                        )
                        Button(
                            onClick = {
                                val value = inputText.trim()
                                if (value.isNotEmpty()) {
                                    if (addMode == "group") onAddGroup(value) else onAddChannel(value)
                                    inputText = ""
                                    addMode = null
                                }
                            },
                            enabled = inputText.isNotBlank(),
                        ) {
                            Text(stringResource(R.string.rss_add_feed))
                        }
                    }
                }
            }

            item {
                SheetDestinationRow(
                    label = stringResource(R.string.sheet_all),
                    selected = videoDestination == VIDEO_DEST_ALL && !unreadOnly,
                    onClick = { onSelectDestination(VIDEO_DEST_ALL, false) },
                )
            }
            item {
                SheetDestinationRow(
                    label = stringResource(R.string.sheet_all_unwatched),
                    selected = videoDestination == VIDEO_DEST_ALL && unreadOnly,
                    onClick = { onSelectDestination(VIDEO_DEST_ALL, true) },
                )
            }
            item {
                SheetDestinationRow(
                    label = stringResource(R.string.filter_favorites),
                    selected = videoDestination == VIDEO_DEST_FAVORITES,
                    onClick = { onSelectDestination(VIDEO_DEST_FAVORITES, unreadOnly) },
                )
            }
            if (localGroups.isNotEmpty()) {
                item { SheetSection(stringResource(R.string.sheet_groups)) }
                itemsIndexed(items = localGroups, key = { _, g -> "group:${g.id}" }) { index, group ->
                    val selected = videoDestination == VideoNavigation.groupDestination(group.id)
                    ListItem(
                        selected = selected,
                        onClick = { onSelectDestination(VideoNavigation.groupDestination(group.id), unreadOnly) },
                        leadingContent = {
                            Icon(Icons.Filled.DragHandle, null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
                        },
                        trailingContent = {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                if (index > 0) {
                                    IconButton(
                                        onClick = {
                                            val moved = localGroups.removeAt(index)
                                            localGroups.add(index - 1, moved)
                                            onReorderGroups(localGroups.map { it.id })
                                        },
                                        modifier = Modifier.size(32.dp),
                                    ) {
                                        Icon(
                                            Icons.Filled.ArrowUpward,
                                            contentDescription = stringResource(R.string.sheet_move_up),
                                            modifier = Modifier.size(16.dp),
                                        )
                                    }
                                }
                                if (index < localGroups.lastIndex) {
                                    IconButton(
                                        onClick = {
                                            val moved = localGroups.removeAt(index)
                                            localGroups.add(index + 1, moved)
                                            onReorderGroups(localGroups.map { it.id })
                                        },
                                        modifier = Modifier.size(32.dp),
                                    ) {
                                        Icon(
                                            Icons.Filled.ArrowDownward,
                                            contentDescription = stringResource(R.string.sheet_move_down),
                                            modifier = Modifier.size(16.dp),
                                        )
                                    }
                                }
                                if (selected) {
                                    Icon(Icons.Filled.Check, null, tint = MaterialTheme.colorScheme.primary)
                                }
                            }
                        },
                        modifier = Modifier.fillMaxWidth().heightIn(min = 56.dp),
                    ) {
                        Text(group.name, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    }
                }
            }
            if (channels.isNotEmpty()) {
                item { SheetSection(stringResource(R.string.sheet_channels)) }
                itemsIndexed(items = channels, key = { _, c -> "channel:${c.id}" }) { _, channel ->
                    val selected = videoDestination == VideoNavigation.channelDestination(channel.id)
                    val confirming = confirmUnsubscribeId == channel.id
                    ListItem(
                        selected = selected,
                        onClick = {
                            if (confirming) {
                                confirmUnsubscribeId = null
                            } else {
                                onSelectDestination(VideoNavigation.channelDestination(channel.id), unreadOnly)
                            }
                        },
                        leadingContent = { ChannelAvatar(channel.avatarUrl, channel.title) },
                        trailingContent = {
                            if (confirming) {
                                Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                                    TextButton(onClick = { confirmUnsubscribeId = null }) {
                                        Text(stringResource(R.string.action_cancel))
                                    }
                                    TextButton(
                                        onClick = {
                                            confirmUnsubscribeId = null
                                            onUnsubscribeChannel(channel)
                                        },
                                    ) {
                                        Text(
                                            stringResource(R.string.sheet_unsubscribe),
                                            color = MaterialTheme.colorScheme.error,
                                        )
                                    }
                                }
                            } else {
                                Row(verticalAlignment = Alignment.CenterVertically) {
                                    if (selected) {
                                        Icon(Icons.Filled.Check, null, tint = MaterialTheme.colorScheme.primary)
                                    }
                                    IconButton(
                                        onClick = { confirmUnsubscribeId = channel.id },
                                        modifier = Modifier.size(36.dp),
                                    ) {
                                        Icon(
                                            Icons.Filled.DeleteOutline,
                                            contentDescription = stringResource(R.string.sheet_unsubscribe),
                                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                            modifier = Modifier.size(18.dp),
                                        )
                                    }
                                }
                            }
                        },
                        modifier = Modifier.fillMaxWidth().heightIn(min = 56.dp),
                    ) {
                        Text(channel.title, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    }
                }
            }
            item { Spacer(Modifier.height(16.dp)) }
        }
    }
}

@Composable
private fun SheetSection(text: String) {
    Text(
        text,
        style = MaterialTheme.typography.titleSmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
        modifier = Modifier.padding(top = 12.dp, bottom = 4.dp),
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun SheetDestinationRow(label: String, selected: Boolean, onClick: () -> Unit) {
    ListItem(
        selected = selected,
        onClick = onClick,
        leadingContent = {
            Icon(if (selected) Icons.Filled.Check else Icons.Filled.PlayArrow, null)
        },
        modifier = Modifier.fillMaxWidth().heightIn(min = 56.dp),
    ) {
        Text(label, maxLines = 1, overflow = TextOverflow.Ellipsis)
    }
}

@Composable
private fun VideoCard(
    video: VideoItem,
    avatarUrl: String,
    read: Boolean,
    favorite: Boolean,
    onClick: () -> Unit,
    onOpenChannel: () -> Unit,
    modifier: Modifier = Modifier,
) {
    // Match folio-android-clean.html .video-card: 20dp radius, surfaceLowest, subtle shadow,
    // no whole-card alpha dimming (only title weight/color changes when read).
    val hoverSource = remember { MutableInteractionSource() }
    val isHovered by hoverSource.collectIsHoveredAsState()
    Surface(
        onClick = onClick,
        shape = RoundedCornerShape(20.dp),
        color = MaterialTheme.colorScheme.surfaceContainerLowest,
        shadowElevation = 1.dp,
        border = if (isHovered) BorderStroke(2.dp, MaterialTheme.colorScheme.primary) else null,
        modifier = modifier
            .fillMaxWidth()
            .hoverable(hoverSource)
            .folioFocusRing(RoundedCornerShape(20.dp)),
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            Box {
                NetworkThumbnail(
                    url = video.thumbnailUrl,
                    fallbackUrls = youTubeThumbnailFallbacks(video.id),
                )
                if (favorite) {
                    Surface(
                        modifier = Modifier
                            .align(Alignment.TopEnd)
                            .padding(6.dp)
                            .size(24.dp),
                        color = Color(0xA61F1F24),
                        shape = CircleShape,
                    ) {
                        Box(contentAlignment = Alignment.Center) {
                            Icon(
                                imageVector = Icons.Filled.Favorite,
                                contentDescription = stringResource(R.string.filter_favorites),
                                tint = Color(0xFFFAFAFA),
                                modifier = Modifier.size(13.dp),
                            )
                        }
                    }
                }
                val formattedDuration = formatDuration(video.duration)
                if (formattedDuration.isNotBlank()) {
                    Surface(
                        modifier = Modifier
                            .align(Alignment.BottomEnd)
                            .padding(6.dp),
                        color = Color(0xC71F1F24),
                        shape = RoundedCornerShape(6.dp),
                    ) {
                        Text(
                            formattedDuration,
                            style = MaterialTheme.typography.labelSmall.copy(
                                fontWeight = FontWeight.SemiBold,
                                fontFeatureSettings = "tnum",
                            ),
                            color = Color(0xFFFAFAFA),
                            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                        )
                    }
                }
            }
            Column(
                modifier = Modifier.padding(start = 10.dp, end = 10.dp, top = 10.dp, bottom = 11.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Text(
                    video.title,
                    style = MaterialTheme.typography.titleSmall.copy(
                        fontWeight = if (read) FontWeight.Normal else FontWeight.SemiBold,
                    ),
                    color = if (read) MaterialTheme.colorScheme.onSurfaceVariant else MaterialTheme.colorScheme.onSurface,
                    maxLines = 2,
                    minLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    ChannelAvatar(
                        url = avatarUrl,
                        name = video.channelTitle,
                        size = 18.dp,
                        modifier = Modifier.clickable(onClick = onOpenChannel),
                    )
                    if (!read) {
                        Spacer(Modifier.width(5.dp))
                        ReadDot(read = false)
                    }
                    Spacer(Modifier.width(5.dp))
                    Text(
                        video.channelTitle,
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier
                            .weight(1f)
                            .clickable(onClick = onOpenChannel),
                    )
                    Spacer(Modifier.width(4.dp))
                    Text(
                        relativeTime(video.publishedAt),
                        style = MaterialTheme.typography.labelSmall.copy(fontFeatureSettings = "tnum"),
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                    )
                }
            }
        }
    }
}
