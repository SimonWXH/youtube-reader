package com.simon.youtubereader.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import com.simon.youtubereader.data.ChannelInfo
import com.simon.youtubereader.data.ReadLaterItem
import com.simon.youtubereader.data.ReadLaterSource
import com.simon.youtubereader.data.SyncSnapshot
import com.simon.youtubereader.data.VideoItem
import com.simon.youtubereader.ui.readlater.ReadLaterScreen
import com.simon.youtubereader.ui.rss.HighlightTick
import com.simon.youtubereader.ui.rss.OutlineTick
import com.simon.youtubereader.ui.rss.ReadingTickRails
import com.simon.youtubereader.ui.settings.BottomBarCustomizeScreen
import com.simon.youtubereader.ui.videos.VIDEO_DEST_ALL
import com.simon.youtubereader.ui.videos.VIDEO_DEST_FAVORITES
import com.simon.youtubereader.ui.videos.VideosScreen
import java.util.Locale
import kotlin.math.roundToInt

/**
 * Deterministic gesture and motion fixtures selected through `MainActivity`'s
 * debug `debug_state` intent extra, so instrumented Compose tests can drive
 * real screens with fixed data and readable result state.
 */
@Composable
fun GestureDebugPreview(state: String) {
    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background),
    ) {
        when (state) {
            "gesture_dock" -> GestureDockPreview()
            "gesture_videos" -> GestureVideosPreview()
            "gesture_readlater" -> GestureReadLaterPreview(confirmDelete = false)
            "gesture_readlater_confirm" -> GestureReadLaterPreview(confirmDelete = true)
            "gesture_dock_customize" -> GestureDockCustomizePreview()
            "gesture_reader_rails" -> GestureReaderRailsPreview()
            "gesture_motion" -> GestureMotionPreview()
            "gesture_press" -> GesturePressPreview()
        }
    }
}

@Composable
private fun GestureStatus(text: String) {
    Text(
        text = text,
        modifier = Modifier
            .padding(top = 6.dp)
            .background(MaterialTheme.colorScheme.surfaceContainerHigh)
            .padding(horizontal = 6.dp, vertical = 2.dp)
            .testTag("gesture-status"),
        style = MaterialTheme.typography.labelSmall,
        color = MaterialTheme.colorScheme.onSurface,
    )
}

@Composable
private fun GestureDockPreview() {
    var selected by remember { mutableStateOf(MainTab.Videos) }
    var single by remember { mutableStateOf("none") }
    var double by remember { mutableStateOf("none") }
    var long by remember { mutableStateOf("none") }
    Box(modifier = Modifier.fillMaxSize()) {
        FloatingBottomBar(
            tabs = MainTab.entries,
            selected = selected,
            onSelect = {
                single = it.id
                selected = it
            },
            onDoubleTap = { double = it.id },
            onLongPress = { long = it.id },
            modifier = Modifier.align(Alignment.BottomCenter),
        )
        Box(modifier = Modifier.align(Alignment.TopCenter)) {
            GestureStatus("selected=${selected.id} single=$single double=$double long=$long")
        }
    }
}

private val gestureChannels = listOf(
    ChannelInfo(id = "gc-1", title = "Gesture Channel One"),
    ChannelInfo(id = "gc-2", title = "Gesture Channel Two"),
)

private val gestureVideos: List<VideoItem> = List(14) { index ->
    VideoItem(
        id = "gv-${index + 1}",
        title = "Gesture Video ${index + 1}",
        channelId = if (index % 2 == 0) "gc-1" else "gc-2",
        channelTitle = if (index % 2 == 0) "Gesture Channel One" else "Gesture Channel Two",
        thumbnailUrl = "",
        publishedAt = "2026-12-${(index % 9 + 1).toString().padStart(2, '0')}T10:00:00Z",
        duration = "PT6M${index.coerceAtMost(9)}S",
        description = "Deterministic gesture fixture",
    )
}

private val gestureSnapshot = SyncSnapshot(
    videos = gestureVideos,
    articles = emptyList(),
    readVideoIds = setOf("gv-2", "gv-5"),
    readArticleIds = emptySet(),
    channels = gestureChannels,
    favoriteVideoIds = setOf("gv-1", "gv-3"),
)

@Composable
private fun GestureVideosPreview() {
    var destination by remember { mutableStateOf(VIDEO_DEST_ALL) }
    var unreadOnly by remember { mutableStateOf(false) }
    var opened by remember { mutableStateOf("none") }
    var channelsSheet by remember { mutableStateOf(false) }
    val state = WorkspaceUiState(
        status = Status.Ready,
        snapshot = gestureSnapshot,
        videos = gestureVideos,
        query = "",
        unreadOnly = unreadOnly,
    )
    Box(modifier = Modifier.fillMaxSize()) {
        VideosScreen(
            state = state,
            videoDestination = destination,
            onSelectDestination = { destination = it },
            onOpenChannel = {},
            onOpenVideo = { opened = it },
            onChooseFolder = {},
            onRefresh = {},
            onQueryChange = {},
            onUnreadOnlyChange = { unreadOnly = it },
            onClearFilters = {},
            onOpenSettings = {},
            onMarkAllRead = {},
            channelHistory = { com.simon.youtubereader.ui.videos.ChannelHistoryUi() },
            onLoadHistory = {},
            refreshing = false,
            openChannelsSheetRequest = channelsSheet,
            onChannelsSheetRequestHandled = { channelsSheet = false },
        )
        Box(modifier = Modifier.align(Alignment.TopCenter)) {
            val dest = if (destination == VIDEO_DEST_FAVORITES) "favorites" else "all"
            GestureStatus("dest=$dest unread=$unreadOnly opened=$opened")
        }
    }
}

private val gestureReadLaterItems = listOf(
    ReadLaterItem(
        id = "grl-1",
        url = "https://example.com/gesture-one",
        title = "Gesture Read Later One",
        source = ReadLaterSource.MANUAL,
        excerpt = "First deterministic Read Later fixture",
        createdAt = 1000,
        updatedAt = 1000,
    ),
    ReadLaterItem(
        id = "grl-2",
        url = "https://example.com/gesture-two",
        title = "Gesture Read Later Two",
        source = ReadLaterSource.RSS,
        excerpt = "Second deterministic Read Later fixture",
        createdAt = 900,
        updatedAt = 900,
    ),
    ReadLaterItem(
        id = "grl-3",
        url = "https://example.com/gesture-three",
        title = "Gesture Read Later Three",
        source = ReadLaterSource.RAINDROP,
        excerpt = "Third deterministic Read Later fixture",
        createdAt = 800,
        updatedAt = 800,
    ),
)

@Composable
private fun GestureReadLaterPreview(confirmDelete: Boolean) {
    var items by remember { mutableStateOf(gestureReadLaterItems) }
    var lastRead by remember { mutableStateOf("none") }
    var lastDelete by remember { mutableStateOf("none") }
    var refreshCount by remember { mutableStateOf(0) }
    val state = WorkspaceUiState(
        status = Status.Ready,
        snapshot = gestureSnapshot.copy(readLaterItems = items),
    )
    Box(modifier = Modifier.fillMaxSize()) {
        ReadLaterScreen(
            state = state,
            items = items,
            highlightsByItem = emptyMap(),
            cachedItemIds = emptySet(),
            query = "",
            onQueryChange = {},
            onOpenItem = {},
            onToggleStar = { _, _ -> },
            onDeleteItem = { item ->
                lastDelete = item.id
                items = items.filterNot { it.id == item.id }
            },
            onAddLink = {},
            onImportFile = {},
            onRefresh = { refreshCount++ },
            onChooseFolder = {},
            onOpenSettings = {},
            refreshing = false,
            onRequestTitleTranslations = {},
            onRestoreItem = {},
            onToggleRead = { lastRead = it.id },
            confirmDeleteEnabled = confirmDelete,
            onConfirmDeleteChange = {},
        )
        Box(modifier = Modifier.align(Alignment.TopCenter)) {
            GestureStatus("read=$lastRead delete=$lastDelete count=${items.size} refreshes=$refreshCount")
        }
    }
}

@Composable
private fun GestureDockCustomizePreview() {
    var config by remember { mutableStateOf(BottomBarConfig()) }
    var savedCount by remember { mutableStateOf(0) }
    Box(modifier = Modifier.fillMaxSize()) {
        BottomBarCustomizeScreen(
            config = config,
            onConfigChange = {
                config = it
                savedCount++
            },
            onBack = {},
        )
        Box(modifier = Modifier.align(Alignment.TopCenter)) {
            GestureStatus(
                "order=${config.order.joinToString(",") { it.id }} changes=$savedCount",
            )
        }
    }
}

@Composable
private fun GestureReaderRailsPreview() {
    var fraction by remember { mutableStateOf(0.25f) }
    var jumps by remember { mutableStateOf(0) }
    var lastJump by remember { mutableStateOf("none") }
    val outlineTicks = remember {
        listOf(
            OutlineTick(label = "Intro", fraction = 0f, block = 0),
            OutlineTick(label = "Middle", fraction = 0.5f, block = 1),
            OutlineTick(label = "End", fraction = 0.9f, block = 2),
        )
    }
    val highlightTicks = remember { emptyList<HighlightTick>() }
    Box(modifier = Modifier.fillMaxSize()) {
        Box(modifier = Modifier.fillMaxSize()) {
            ReadingTickRails(
                scrollFraction = fraction,
                isScrolling = true,
                outlineTicks = outlineTicks,
                highlightTicks = highlightTicks,
                onJumpToFraction = { target ->
                    fraction = target
                    jumps++
                    lastJump = "fraction:${(target * 100f).roundToInt()}"
                },
                onJumpToBlock = { block, _ ->
                    fraction = block / 2f
                    jumps++
                    lastJump = "block:$block"
                },
                leftLabel = "Gesture progress rail",
                rightLabel = "Gesture outline rail",
            )
        }
        Box(modifier = Modifier.align(Alignment.TopCenter)) {
            GestureStatus(
                "fraction=${(fraction * 100f).roundToInt()} jumps=$jumps last=$lastJump",
            )
        }
    }
}

@Composable
private fun GestureMotionPreview() {
    val reduceMotion = LocalReduceMotion.current
    var minAlpha by remember { mutableStateOf(1f) }
    var maxShift by remember { mutableStateOf(0f) }
    var finalAlpha by remember { mutableStateOf(1f) }
    val observer: (Float, Float) -> Unit = remember {
        { alpha, shift ->
            if (alpha < minAlpha) minAlpha = alpha
            if (shift > maxShift) maxShift = shift
            finalAlpha = alpha
        }
    }
    Box(modifier = Modifier.fillMaxSize()) {
        Box(
            modifier = Modifier
                .padding(top = 110.dp)
                .align(Alignment.TopCenter)
                .size(120.dp)
                .background(MaterialTheme.colorScheme.primaryContainer)
                .folioStaggeredEnter(
                    index = 4,
                    resetKey = "gesture-motion",
                    animate = true,
                    onProgress = observer,
                ),
        )
        Box(modifier = Modifier.align(Alignment.TopCenter)) {
            GestureStatus(
                String.format(
                    Locale.US,
                    "minAlpha=%.2f maxShift=%.2f finalAlpha=%.2f reduce=%s",
                    minAlpha,
                    maxShift,
                    finalAlpha,
                    reduceMotion,
                ),
            )
        }
    }
}

@Composable
private fun GesturePressPreview() {
    val interaction = remember { MutableInteractionSource() }
    var latestScale by remember { mutableStateOf(1f) }
    Box(modifier = Modifier.fillMaxSize()) {
        Box(
            modifier = Modifier
                .padding(top = 110.dp)
                .align(Alignment.TopCenter)
                .size(120.dp)
                .pressFeedback(
                    interactionSource = interaction,
                    pressedScale = 0.92f,
                    onScale = { latestScale = it },
                )
                .background(MaterialTheme.colorScheme.primaryContainer)
                .clickable(
                    interactionSource = interaction,
                    indication = null,
                    onClick = {},
                )
                .testTag("press-probe"),
        )
        Box(modifier = Modifier.align(Alignment.TopCenter)) {
            GestureStatus(String.format(Locale.US, "scale=%.2f", latestScale))
        }
    }
}
