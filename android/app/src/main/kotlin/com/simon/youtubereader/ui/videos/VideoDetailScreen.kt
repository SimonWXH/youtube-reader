package com.simon.youtubereader.ui.videos

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.FavoriteBorder
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material3.Button
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.foundation.shape.RoundedCornerShape
import com.simon.youtubereader.R
import com.simon.youtubereader.data.VideoItem
import com.simon.youtubereader.data.youTubeThumbnailFallbacks
import com.simon.youtubereader.ui.NetworkThumbnail
import com.simon.youtubereader.ui.formatDuration
import com.simon.youtubereader.ui.relativeTime

internal enum class VideoFavoriteAction { ADD, REMOVE }

internal data class VideoDetailView(
    val watchUrl: String,
    val canMarkRead: Boolean,
    val favoriteAction: VideoFavoriteAction,
)

/** The detail actions are pure enough to assert without launching an Android Activity. */
internal object VideoDetailUi {
    /** The desktop client opens the same watch URL in the browser, not an in-app player. */
    fun watchUrl(videoId: String): String = "https://www.youtube.com/watch?v=$videoId"

    fun view(video: VideoItem, isRead: Boolean, isFavorite: Boolean): VideoDetailView = VideoDetailView(
        watchUrl = watchUrl(video.id),
        canMarkRead = !isRead,
        favoriteAction = if (isFavorite) VideoFavoriteAction.REMOVE else VideoFavoriteAction.ADD,
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun VideoDetailScreen(
    video: VideoItem,
    isRead: Boolean,
    isFavorite: Boolean,
    snackbarHostState: SnackbarHostState,
    onBack: () -> Unit,
    onMarkRead: () -> Unit,
    onOpenInYouTube: () -> Unit,
    onCopyLink: () -> Unit,
    onToggleFavorite: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val view = VideoDetailUi.view(video, isRead, isFavorite)
    Scaffold(
        modifier = modifier.fillMaxSize(),
        snackbarHost = {
            SnackbarHost(hostState = snackbarHostState)
        },
        topBar = {
            TopAppBar(
                title = { Text(stringResource(R.string.video_detail_title)) },
                navigationIcon = {
                    IconButton(onClick = onBack, modifier = Modifier.padding(12.dp)) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, stringResource(R.string.action_back))
                    }
                },
            )
        },
        bottomBar = {
            Surface(
                color = MaterialTheme.colorScheme.surfaceContainerLow,
                tonalElevation = 2.dp,
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .navigationBarsPadding(),
                ) {
                    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 16.dp, vertical = 14.dp),
                        verticalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        val buttonPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp)
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            OutlinedButton(
                                onClick = onCopyLink,
                                contentPadding = buttonPadding,
                                modifier = Modifier.weight(1f).height(48.dp),
                            ) {
                                Icon(Icons.Filled.ContentCopy, null, Modifier.size(18.dp))
                                Spacer(Modifier.width(6.dp))
                                Text(
                                    stringResource(R.string.action_copy_link),
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                            OutlinedButton(
                                onClick = onToggleFavorite,
                                contentPadding = buttonPadding,
                                modifier = Modifier.weight(1f).height(48.dp),
                            ) {
                                Icon(
                                    if (view.favoriteAction == VideoFavoriteAction.REMOVE) Icons.Filled.Favorite
                                    else Icons.Filled.FavoriteBorder,
                                    null,
                                    Modifier.size(18.dp),
                                )
                                Spacer(Modifier.width(6.dp))
                                Text(
                                    stringResource(
                                        if (view.favoriteAction == VideoFavoriteAction.REMOVE) R.string.action_unfavorite
                                        else R.string.action_favorite,
                                    ),
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                        }
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            FilledTonalButton(
                                onClick = onOpenInYouTube,
                                contentPadding = buttonPadding,
                                modifier = Modifier.weight(1f).height(48.dp),
                            ) {
                                Icon(Icons.Filled.PlayArrow, null, Modifier.size(18.dp))
                                Spacer(Modifier.width(6.dp))
                                Text(
                                    stringResource(R.string.action_open_youtube),
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                            Button(
                                onClick = onMarkRead,
                                enabled = view.canMarkRead,
                                contentPadding = buttonPadding,
                                modifier = Modifier.weight(1f).height(48.dp),
                            ) {
                                Text(
                                    if (view.canMarkRead) stringResource(R.string.action_mark_read)
                                    else stringResource(R.string.action_read_done),
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                        }
                    }
                }
            }
        },
    ) { innerPadding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .verticalScroll(rememberScrollState())
                .padding(innerPadding)
                .padding(horizontal = 16.dp),
        ) {
            NetworkThumbnail(
                url = video.thumbnailUrl,
                fallbackUrls = youTubeThumbnailFallbacks(video.id),
                modifier = Modifier.clip(RoundedCornerShape(16.dp)),
            )
            Spacer(Modifier.height(16.dp))
            Text(video.title, style = MaterialTheme.typography.headlineSmall)
            Spacer(Modifier.height(12.dp))
            Surface(
                shape = RoundedCornerShape(16.dp),
                color = MaterialTheme.colorScheme.surfaceContainerLow,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Column(modifier = Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 10.dp)) {
                    DetailRow(stringResource(R.string.channel_label), video.channelTitle)
                    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f))
                    DetailRow(stringResource(R.string.published_label), relativeTime(video.publishedAt))
                    if (video.duration.isNotBlank()) {
                        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f))
                        DetailRow(stringResource(R.string.duration_label), formatDuration(video.duration))
                    }
                }
            }
            if (video.description.isNotBlank()) {
                Spacer(Modifier.height(16.dp))
                Text(video.description, style = MaterialTheme.typography.bodyMedium)
            }
            Spacer(Modifier.height(24.dp))
        }
    }
}

@Composable
private fun DetailRow(label: String, value: String) {
    Column(Modifier.fillMaxWidth().padding(vertical = 8.dp)) {
        Text(label, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Spacer(Modifier.height(2.dp))
        Text(value, style = MaterialTheme.typography.bodyMedium)
    }
}
