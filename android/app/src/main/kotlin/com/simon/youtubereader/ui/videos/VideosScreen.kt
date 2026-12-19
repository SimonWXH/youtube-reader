package com.simon.youtubereader.ui.videos

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.FormatListBulleted
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Clear
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.FavoriteBorder
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedCard
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.material3.VerticalDragHandle
import androidx.compose.material3.rememberTopAppBarState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.simon.youtubereader.R
import com.simon.youtubereader.data.ChannelInfo
import com.simon.youtubereader.data.VideoItem
import com.simon.youtubereader.data.youTubeThumbnailFallbacks
import com.simon.youtubereader.ui.ChannelAvatar
import com.simon.youtubereader.ui.NetworkThumbnail
import com.simon.youtubereader.ui.ReadDot
import com.simon.youtubereader.ui.StatePane
import com.simon.youtubereader.ui.Status
import com.simon.youtubereader.ui.WorkspaceUiState
import com.simon.youtubereader.ui.formatDuration
import com.simon.youtubereader.ui.relativeTime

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
    channelHistory: (String) -> ChannelHistoryUi = { ChannelHistoryUi() },
    onLoadHistory: (String) -> Unit = {},
    refreshing: Boolean = false,
) {
    val scrollBehavior = TopAppBarDefaults.pinnedScrollBehavior(rememberTopAppBarState())
    var sheetOpen by rememberSaveable { mutableStateOf(false) }
    var searchOpen by rememberSaveable { mutableStateOf(false) }
    val searchFocusRequester = remember { FocusRequester() }
    val keyboardController = LocalSoftwareKeyboardController.current
    val snapshot = state.snapshot
    val readIds = snapshot?.readVideoIds.orEmpty()
    val channels = snapshot?.channels.orEmpty()
    val groups = snapshot?.groups.orEmpty()
    val videos = state.videos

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

    Column(modifier = modifier.fillMaxSize()) {
        TopAppBar(
            title = {
                if (searchOpen) {
                    BasicTextField(
                        value = state.query,
                        onValueChange = onQueryChange,
                        singleLine = true,
                        textStyle = MaterialTheme.typography.bodyLarge.copy(
                            color = MaterialTheme.colorScheme.onSurface,
                        ),
                        cursorBrush = SolidColor(MaterialTheme.colorScheme.primary),
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(48.dp)
                            .focusRequester(searchFocusRequester),
                        decorationBox = { innerTextField ->
                            Box(
                                modifier = Modifier.fillMaxSize(),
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
                } else {
                    Text(stringResource(R.string.title_videos))
                }
            },
            navigationIcon = {
                if (searchOpen) {
                    IconButton(onClick = { closeSearch() }) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, stringResource(R.string.action_back))
                    }
                }
            },
            actions = {
                if (searchOpen) {
                    if (state.query.isNotEmpty()) {
                        IconButton(onClick = {
                            onQueryChange("")
                            searchFocusRequester.requestFocus()
                        }) {
                            Icon(Icons.Filled.Clear, stringResource(R.string.clear_search))
                        }
                    }
                } else {
                    IconButton(onClick = { searchOpen = true }) {
                        Icon(Icons.Filled.Search, stringResource(R.string.action_search))
                    }
                    IconButton(onClick = { onSelectDestination(VIDEO_DEST_FAVORITES) }) {
                        Icon(
                            if (videoDestination == VIDEO_DEST_FAVORITES) Icons.Filled.Favorite else Icons.Filled.FavoriteBorder,
                            stringResource(R.string.filter_favorites),
                        )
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
            scrollBehavior = scrollBehavior,
        )

        when (state.status) {
            Status.Loading -> StatePane(
                icon = { androidx.compose.material3.CircularProgressIndicator() },
                title = stringResource(R.string.loading_videos),
                body = "",
            )
            Status.Offline -> StatePane(
                icon = { Icon(Icons.Filled.PlayArrow, null, Modifier.size(32.dp)) },
                title = stringResource(R.string.offline_title),
                body = stringResource(
                    if (state.sessionOnlyFolder) R.string.offline_body_session else R.string.offline_body,
                ),
                primaryLabel = stringResource(R.string.action_choose_folder),
                onPrimary = onChooseFolder,
            )
            Status.Error -> StatePane(
                icon = { Icon(Icons.Filled.PlayArrow, null, Modifier.size(32.dp)) },
                title = stringResource(R.string.error_sync_title),
                body = stringResource(R.string.error_sync_body),
                reason = state.reason,
                primaryLabel = stringResource(R.string.action_retry),
                onPrimary = onRefresh,
            )
            Status.EmptySetup -> StatePane(
                icon = { Icon(Icons.Filled.PlayArrow, null, Modifier.size(32.dp)) },
                title = stringResource(R.string.empty_setup_title),
                body = stringResource(R.string.empty_setup_body_videos),
                primaryLabel = stringResource(R.string.action_choose_folder),
                onPrimary = onChooseFolder,
            )
            Status.Ready -> {
                val selectedChannelId = VideoNavigation.channelIdOf(videoDestination)
                val emptyState = VideoNavigation.emptyState(videoDestination)
                if (videos.isEmpty()) {
                    when {
                        state.videoDestinationEmpty && emptyState == VideoEmptyState.ChannelHistory -> QuietChannelEmpty(
                            history = channelHistory(selectedChannelId.orEmpty()),
                            onLoad = { selectedChannelId?.let(onLoadHistory) },
                        )
                        state.videoDestinationEmpty && emptyState == VideoEmptyState.Favorites -> StatePane(
                            icon = { Icon(Icons.Filled.FavoriteBorder, null, Modifier.size(32.dp)) },
                            title = stringResource(R.string.empty_favorites_title),
                            body = stringResource(R.string.empty_favorites_body),
                            primaryLabel = stringResource(R.string.sheet_channels_groups),
                            onPrimary = { sheetOpen = true },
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
                            .fillMaxSize()
                            .nestedScroll(scrollBehavior.nestedScrollConnection),
                        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                        verticalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        items(count = videos.size, key = { index -> videos[index].id }) { index ->
                            val video = videos[index]
                            VideoCard(
                                video = video,
                                avatarUrl = channels.firstOrNull { it.id == video.channelId }?.avatarUrl.orEmpty(),
                                read = readIds.contains(video.id),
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
            Status.FilteredEmpty -> StatePane(
                icon = { Icon(Icons.Filled.PlayArrow, null, Modifier.size(32.dp)) },
                title = stringResource(R.string.empty_filtered_videos_title),
                body = stringResource(R.string.empty_filtered_videos_body),
                primaryLabel = stringResource(R.string.clear_filters),
                onPrimary = onClearFilters,
            )
        }
    }

    if (sheetOpen) {
        ModalBottomSheet(
            onDismissRequest = { sheetOpen = false },
        ) {
            LazyColumn(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp),
            ) {
                item {
                    VerticalDragHandle()
                    Text(
                        stringResource(R.string.sheet_channels_groups),
                        style = MaterialTheme.typography.titleLarge,
                        modifier = Modifier.padding(bottom = 8.dp),
                    )
                }
                item {
                    SheetDestinationRow(
                        label = stringResource(R.string.sheet_all),
                        selected = videoDestination == VIDEO_DEST_ALL && !state.unreadOnly,
                        onClick = {
                            onSelectDestination(VIDEO_DEST_ALL)
                            onUnreadOnlyChange(false)
                            sheetOpen = false
                        },
                    )
                }
                item {
                    SheetDestinationRow(
                        label = stringResource(R.string.sheet_all_unwatched),
                        selected = videoDestination == VIDEO_DEST_ALL && state.unreadOnly,
                        onClick = {
                            onSelectDestination(VIDEO_DEST_ALL)
                            onUnreadOnlyChange(true)
                            sheetOpen = false
                        },
                    )
                }
                item {
                    SheetDestinationRow(
                        label = stringResource(R.string.filter_favorites),
                        selected = videoDestination == VIDEO_DEST_FAVORITES,
                        onClick = {
                            onSelectDestination(VIDEO_DEST_FAVORITES)
                            sheetOpen = false
                        },
                    )
                }
                if (groups.isNotEmpty()) {
                    item { SheetSection(stringResource(R.string.sheet_groups)) }
                    items(items = groups, key = { "group:${it.id}" }) { group ->
                        SheetDestinationRow(
                            label = group.name,
                            selected = videoDestination == VideoNavigation.groupDestination(group.id),
                            onClick = {
                                onSelectDestination(VideoNavigation.groupDestination(group.id))
                                sheetOpen = false
                            },
                        )
                    }
                }
                if (channels.isNotEmpty()) {
                    item { SheetSection(stringResource(R.string.sheet_channels)) }
                    items(items = channels, key = { "channel:${it.id}" }) { channel ->
                        ChannelSheetRow(
                            channel = channel,
                            selected = videoDestination == VideoNavigation.channelDestination(channel.id),
                            onClick = {
                                onSelectDestination(VideoNavigation.channelDestination(channel.id))
                                sheetOpen = false
                            },
                        )
                    }
                }
                item { Spacer(Modifier.height(16.dp)) }
            }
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

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun ChannelSheetRow(channel: ChannelInfo, selected: Boolean, onClick: () -> Unit) {
    ListItem(
        selected = selected,
        onClick = onClick,
        leadingContent = { ChannelAvatar(channel.avatarUrl, channel.title) },
        trailingContent = {
            if (selected) Icon(Icons.Filled.Check, null, tint = MaterialTheme.colorScheme.primary)
        },
        modifier = Modifier.fillMaxWidth().heightIn(min = 56.dp),
    ) {
        Text(channel.title, maxLines = 1, overflow = TextOverflow.Ellipsis)
    }
}

@Composable
private fun VideoCard(
    video: VideoItem,
    avatarUrl: String,
    read: Boolean,
    onClick: () -> Unit,
    onOpenChannel: () -> Unit,
    modifier: Modifier = Modifier,
) {
    OutlinedCard(
        onClick = onClick,
        shape = RoundedCornerShape(16.dp),
        modifier = modifier.fillMaxWidth(),
    ) {
        Box {
            NetworkThumbnail(
                url = video.thumbnailUrl,
                fallbackUrls = youTubeThumbnailFallbacks(video.id),
            )
            if (video.duration.isNotBlank()) {
                Surface(
                    modifier = Modifier
                        .align(Alignment.BottomEnd)
                        .padding(6.dp),
                    color = MaterialTheme.colorScheme.scrim.copy(alpha = 0.75f),
                    shape = RoundedCornerShape(6.dp),
                ) {
                    Text(
                        formatDuration(video.duration),
                        style = MaterialTheme.typography.labelSmall,
                        color = Color.White,
                        modifier = Modifier.padding(horizontal = 5.dp, vertical = 2.dp),
                    )
                }
            }
        }
        Column(Modifier.padding(horizontal = 10.dp, vertical = 8.dp)) {
            Text(
                video.title,
                style = MaterialTheme.typography.titleSmall,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.heightIn(min = 40.dp),
            )
            Spacer(Modifier.height(4.dp))
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                ChannelAvatar(
                    url = avatarUrl,
                    name = video.channelTitle,
                    size = 20.dp,
                    modifier = Modifier.clickable(onClick = onOpenChannel),
                )
                Spacer(Modifier.width(5.dp))
                ReadDot(read = read)
                Spacer(Modifier.width(4.dp))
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
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                )
            }
        }
    }
}
