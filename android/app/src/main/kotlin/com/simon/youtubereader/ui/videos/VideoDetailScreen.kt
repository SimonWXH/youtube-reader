package com.simon.youtubereader.ui.videos

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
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
import androidx.compose.material.icons.automirrored.filled.OpenInNew
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.FavoriteBorder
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
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.LinkAnnotation
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextLinkStyles
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withLink
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.foundation.shape.CircleShape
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

private val DESCRIPTION_URL_REGEX = Regex("""https?://[^\s<>()]+""")
private const val MAX_URL_DISPLAY_LENGTH = 42

internal fun shortenUrlForDisplay(url: String, maxLength: Int = MAX_URL_DISPLAY_LENGTH): String {
    val clean = url.removePrefix("https://").removePrefix("http://")
    return if (clean.length <= maxLength) clean else clean.take(maxLength - 1) + "…"
}

internal fun formatDescriptionWithLinks(
    description: String,
    linkColor: Color,
): AnnotatedString = buildAnnotatedString {
    val linkStyles = TextLinkStyles(
        style = SpanStyle(
            color = linkColor,
            textDecoration = TextDecoration.Underline,
            fontWeight = FontWeight.Medium,
        ),
    )
    var cursor = 0
    for (match in DESCRIPTION_URL_REGEX.findAll(description)) {
        val raw = match.value
        val trimmed = raw.trimEnd('.', ',', ';', ':', ')', ']', '}')
        val trailing = raw.substring(trimmed.length)
        if (match.range.first > cursor) {
            append(description.substring(cursor, match.range.first))
        }
        withLink(LinkAnnotation.Url(url = trimmed, styles = linkStyles)) {
            append(shortenUrlForDisplay(trimmed))
        }
        if (trailing.isNotEmpty()) append(trailing)
        cursor = match.range.last + 1
    }
    if (cursor < description.length) {
        append(description.substring(cursor))
    }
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
                title = {
                    Text(
                        video.channelTitle.ifBlank { stringResource(R.string.video_detail_title) },
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                },
                navigationIcon = {
                    Surface(
                        onClick = onBack,
                        shape = CircleShape,
                        color = MaterialTheme.colorScheme.surfaceContainerHigh,
                        modifier = Modifier.padding(start = 12.dp, end = 4.dp).size(40.dp),
                    ) {
                        Box(contentAlignment = Alignment.Center) {
                            Icon(
                                Icons.AutoMirrored.Filled.ArrowBack,
                                stringResource(R.string.action_back),
                                modifier = Modifier.size(20.dp),
                            )
                        }
                    }
                },
                actions = {
                    IconButton(onClick = onCopyLink) {
                        Icon(Icons.Filled.ContentCopy, stringResource(R.string.action_copy_link))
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
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            Button(
                                onClick = onOpenInYouTube,
                                shape = CircleShape,
                                contentPadding = PaddingValues(horizontal = 18.dp, vertical = 0.dp),
                                modifier = Modifier.weight(1f).height(48.dp),
                            ) {
                                Icon(Icons.AutoMirrored.Filled.OpenInNew, null, Modifier.size(18.dp))
                                Spacer(Modifier.width(8.dp))
                                Text(
                                    stringResource(R.string.action_open_youtube),
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                            FilledTonalButton(
                                onClick = onToggleFavorite,
                                shape = CircleShape,
                                contentPadding = PaddingValues(horizontal = 18.dp, vertical = 0.dp),
                                modifier = Modifier.height(48.dp),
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
                                        if (view.favoriteAction == VideoFavoriteAction.REMOVE) R.string.favorite_saved
                                        else R.string.action_favorite,
                                    ),
                                    maxLines = 1,
                                )
                            }
                        }
                        OutlinedButton(
                            onClick = onMarkRead,
                            enabled = view.canMarkRead,
                            shape = CircleShape,
                            modifier = Modifier.fillMaxWidth().height(48.dp),
                        ) {
                            Text(
                                if (view.canMarkRead) stringResource(R.string.action_mark_watched)
                                else stringResource(R.string.action_watched_done),
                                maxLines = 1,
                            )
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
            Text(
                video.title,
                style = MaterialTheme.typography.headlineSmall.copy(
                    fontWeight = FontWeight.SemiBold,
                    lineHeight = 30.sp,
                ),
                color = MaterialTheme.colorScheme.onSurface,
            )
            Spacer(Modifier.height(14.dp))
            Surface(
                shape = RoundedCornerShape(16.dp),
                color = MaterialTheme.colorScheme.surfaceContainerLowest,
                border = androidx.compose.foundation.BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 14.dp, vertical = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    Box(
                        modifier = Modifier
                            .size(36.dp)
                            .clip(CircleShape)
                            .background(com.simon.youtubereader.ui.channelAvatarColor(video.channelTitle)),
                        contentAlignment = Alignment.Center,
                    ) {
                        Text(
                            text = video.channelTitle.firstOrNull()?.uppercase() ?: "?",
                            style = MaterialTheme.typography.titleMedium.copy(fontSize = 14.sp),
                            fontWeight = FontWeight.SemiBold,
                            color = Color(0xFFFDF8EC),
                        )
                    }
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = video.channelTitle,
                            style = MaterialTheme.typography.titleMedium,
                            fontWeight = FontWeight.SemiBold,
                            color = MaterialTheme.colorScheme.onSurface,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        val zhLocale = androidx.compose.ui.platform.LocalConfiguration.current.locales[0]?.language == "zh"
                        val metaParts = buildList {
                            add(relativeTime(video.publishedAt))
                            val formattedDuration = formatDuration(video.duration)
                            if (formattedDuration.isNotBlank()) add(formattedDuration)
                            if (view.canMarkRead) {
                                add(stringResource(R.string.sheet_all_unwatched))
                            } else {
                                add(if (zhLocale) "已看" else "Watched")
                            }
                        }
                        Text(
                            text = metaParts.joinToString(" · "),
                            style = MaterialTheme.typography.bodySmall.copy(fontFeatureSettings = "tnum"),
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
            }
            if (video.description.isNotBlank()) {
                Spacer(Modifier.height(16.dp))
                val formattedDescription = formatDescriptionWithLinks(
                    description = video.description,
                    linkColor = MaterialTheme.colorScheme.primary,
                )
                Surface(
                    shape = RoundedCornerShape(16.dp),
                    color = MaterialTheme.colorScheme.surfaceContainerLowest,
                    border = androidx.compose.foundation.BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(
                        text = formattedDescription,
                        style = MaterialTheme.typography.bodyMedium.copy(lineHeight = 24.sp),
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.fillMaxWidth().padding(16.dp),
                    )
                }
            }
            Spacer(Modifier.height(24.dp))
        }
    }
}
