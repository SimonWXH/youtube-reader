package com.simon.youtubereader.ui.videos

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedCard
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.material3.rememberTopAppBarState
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.simon.youtubereader.R
import com.simon.youtubereader.data.VideoItem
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
    onOpenVideo: (String) -> Unit,
    onChooseFolder: () -> Unit,
    onRefresh: () -> Unit,
    onQueryChange: (String) -> Unit,
    onUnreadOnlyChange: (Boolean) -> Unit,
    onClearFilters: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val scrollBehavior = TopAppBarDefaults.pinnedScrollBehavior(rememberTopAppBarState())
    val listState = rememberLazyListState()
    val snapshot = state.snapshot
    val readIds = snapshot?.readVideoIds.orEmpty()
    val videos = state.videos

    Column(modifier = modifier.fillMaxSize()) {
        TopAppBar(
            title = { Text(stringResource(R.string.title_videos)) },
            actions = {
                IconButton(onClick = onRefresh) {
                    Icon(Icons.Filled.Refresh, stringResource(R.string.action_refresh))
                }
            },
            scrollBehavior = scrollBehavior,
        )
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            FilterChip(
                selected = state.unreadOnly,
                onClick = { onUnreadOnlyChange(!state.unreadOnly) },
                label = { Text(stringResource(R.string.filter_unwatched)) },
                modifier = Modifier.height(48.dp),
            )
            FilterChip(
                selected = !state.unreadOnly,
                onClick = { onUnreadOnlyChange(false) },
                label = { Text(stringResource(R.string.filter_all)) },
                modifier = Modifier.height(48.dp),
            )
            OutlinedTextField(
                value = state.query,
                onValueChange = onQueryChange,
                placeholder = { Text(stringResource(R.string.search_hint)) },
                singleLine = true,
                modifier = Modifier
                    .weight(1f)
                    .height(56.dp),
            )
        }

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
                if (videos.isEmpty()) {
                    StatePane(
                        icon = { Icon(Icons.Filled.PlayArrow, null, Modifier.size(32.dp)) },
                        title = stringResource(R.string.empty_videos_title),
                        body = stringResource(R.string.empty_videos_body),
                    )
                } else {
                    LazyColumn(
                        state = listState,
                        modifier = Modifier
                            .fillMaxSize()
                            .nestedScroll(scrollBehavior.nestedScrollConnection),
                        verticalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        items(items = videos, key = { it.id }) { video ->
                            VideoCard(
                                video = video,
                                read = readIds.contains(video.id),
                                onClick = { onOpenVideo(video.id) },
                            )
                        }
                        item { Spacer(Modifier.height(16.dp)) }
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
}

@Composable
private fun VideoCard(video: VideoItem, read: Boolean, onClick: () -> Unit, modifier: Modifier = Modifier) {
    OutlinedCard(onClick = onClick, modifier = modifier.fillMaxWidth()) {
        Box {
            NetworkThumbnail(video.thumbnailUrl)
            if (video.duration.isNotBlank()) {
                Surface(
                    modifier = Modifier
                        .align(Alignment.BottomEnd)
                        .padding(8.dp),
                    color = MaterialTheme.colorScheme.scrim.copy(alpha = 0.75f),
                    shape = MaterialTheme.shapes.extraSmall,
                ) {
                    Text(
                        formatDuration(video.duration),
                        style = MaterialTheme.typography.labelSmall,
                        color = Color.White,
                        modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
                    )
                }
            }
        }
        Column(Modifier.padding(16.dp)) {
            Text(
                video.title,
                style = MaterialTheme.typography.titleMedium,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            Spacer(Modifier.height(8.dp))
            Row(verticalAlignment = Alignment.CenterVertically) {
                ReadDot(read = read)
                Spacer(Modifier.width(8.dp))
                Text(
                    video.channelTitle,
                    style = MaterialTheme.typography.labelMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                Spacer(Modifier.width(8.dp))
                Text(
                    relativeTime(video.publishedAt),
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
    }
}
