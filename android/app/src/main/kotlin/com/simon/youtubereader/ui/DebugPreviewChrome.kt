package com.simon.youtubereader.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.windowInsetsTopHeight
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.FormatListBulleted
import androidx.compose.material.icons.automirrored.outlined.MenuBook
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.AutoAwesome
import androidx.compose.material.icons.filled.DoneAll
import androidx.compose.material.icons.filled.FavoriteBorder
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.RssFeed
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.outlined.BookmarkBorder
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material.icons.outlined.Star
import androidx.compose.material.icons.outlined.Straighten
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.simon.youtubereader.R
import com.simon.youtubereader.data.ChannelInfo
import com.simon.youtubereader.data.SyncSnapshot
import com.simon.youtubereader.data.VideoItem
import com.simon.youtubereader.ui.rss.AiSummaryCard
import com.simon.youtubereader.ui.rss.AiSummaryCardState
import com.simon.youtubereader.ui.videos.ChannelHistoryUi
import com.simon.youtubereader.ui.videos.QuietChannelEmpty
import com.simon.youtubereader.ui.videos.VideoCard

private enum class DebugWorkspace { VIDEOS, RSS, READLATER, WEREAD }

@Composable
internal fun DebugStatePreviewV2(state: String) {
    val zh = androidx.compose.ui.platform.LocalConfiguration.current.locales[0]?.language == "zh"
    when (state) {
        "empty_rl" -> DebugWorkspaceFrame(DebugWorkspace.READLATER, selectedTab = 0) {
            StatePane(
                icon = { Icon(Icons.Outlined.BookmarkBorder, null, Modifier.size(30.dp)) },
                title = stringResource(R.string.empty_read_later_title),
                body = stringResource(R.string.empty_read_later_body),
                primaryLabel = stringResource(R.string.empty_read_later_btn),
                onPrimary = {},
            )
        }
        "empty_rss" -> DebugWorkspaceFrame(DebugWorkspace.RSS, selectedTab = 1) {
            StatePane(
                icon = { Icon(Icons.Filled.DoneAll, null, Modifier.size(30.dp)) },
                title = stringResource(R.string.empty_unread_rss_title),
                body = stringResource(R.string.empty_unread_rss_body),
                primaryLabel = stringResource(R.string.empty_unread_rss_btn),
                onPrimary = {},
            )
        }
        "empty_videos" -> DebugWorkspaceFrame(DebugWorkspace.VIDEOS, selectedTab = 0) {
            StatePane(
                icon = { Icon(Icons.Filled.FavoriteBorder, null, Modifier.size(30.dp)) },
                title = stringResource(R.string.empty_favorites_title),
                body = stringResource(R.string.empty_favorites_body),
                primaryLabel = stringResource(R.string.action_browse_channels),
                onPrimary = {},
            )
        }
        "empty_weread" -> DebugWorkspaceFrame(DebugWorkspace.WEREAD, selectedTab = 3) {
            StatePane(
                icon = { Icon(Icons.AutoMirrored.Outlined.MenuBook, null, Modifier.size(30.dp)) },
                title = stringResource(R.string.weread_empty_title),
                body = stringResource(R.string.weread_empty_body),
                primaryLabel = stringResource(R.string.weread_empty_btn),
                onPrimary = {},
            )
        }
        "error_videos" -> DebugWorkspaceFrame(DebugWorkspace.VIDEOS, selectedTab = 0) {
            StatePane(
                icon = {
                    Icon(
                        Icons.Outlined.ErrorOutline,
                        null,
                        Modifier.size(28.dp),
                        tint = MaterialTheme.colorScheme.error,
                    )
                },
                title = stringResource(R.string.error_sync_title),
                body = stringResource(R.string.error_sync_body),
                reason = "HTTP 403 · quotaExceeded (key: AIza••••••9kQ)",
                primaryLabel = stringResource(R.string.action_retry),
                containerColor = MaterialTheme.colorScheme.errorContainer,
                contentColor = MaterialTheme.colorScheme.error,
                onPrimary = {},
            )
        }
        "loading_rss" -> DebugWorkspaceFrame(DebugWorkspace.RSS, selectedTab = 2) {
            LoadingSkeleton(modifier = Modifier.fillMaxSize())
        }
        "loading_videos" -> DebugWorkspaceFrame(DebugWorkspace.VIDEOS, selectedTab = 0) {
            VideoGridLoadingSkeleton()
        }
        "offline_videos" -> DebugWorkspaceFrame(DebugWorkspace.VIDEOS, selectedTab = 0) {
            Column(Modifier.fillMaxSize()) {
                OfflineBanner(
                    title = stringResource(R.string.offline_title),
                    message = stringResource(R.string.offline_body),
                    retryLabel = stringResource(R.string.offline_banner_retry),
                    onRetry = {},
                    modifier = Modifier.padding(top = 4.dp),
                )
                LazyVerticalGrid(
                    columns = GridCells.Fixed(2),
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    items(debugVideos) { video ->
                        VideoCard(
                            video = video,
                            avatarUrl = "",
                            read = false,
                            favorite = video.id in debugVideosSnapshot.favoriteVideoIds,
                            onClick = {},
                            onOpenChannel = {},
                        )
                    }
                }
            }
        }
        "quiet_rss" -> DebugWorkspaceFrame(DebugWorkspace.RSS, selectedTab = 2) {
            QuietRssCard(onCheckNow = {})
        }
        "quiet_videos" -> DebugWorkspaceFrame(DebugWorkspace.VIDEOS, selectedTab = 0) {
            QuietChannelEmpty(history = ChannelHistoryUi(), onLoad = {})
        }
        "ai_stream" -> DebugAiStreamPreview(zh)
        "sheet_sync" -> DebugWorkspaceFrame(DebugWorkspace.VIDEOS, selectedTab = 0) {
            SyncStatusSheet(
                lastSyncLabel = if (zh) "今天 14:02" else "Today 14:02",
                channelCount = 6,
                syncPathLabel = "iCloud/folio/youtube-reader-sync.json",
                onRefreshNow = {},
                onDismiss = {},
            )
        }
        "sheet_aa" -> DebugWorkspaceFrame(DebugWorkspace.RSS, selectedTab = 1) {
            ReadingAppearanceSheet(
                theme = com.simon.youtubereader.data.ReadingThemePreset.SOFT,
                onThemeChange = {},
                fontSizeSp = 16,
                onFontSizeChange = {},
                importedFonts = emptyList(),
                selectedFontId = "default",
                onSelectFont = {},
                onDismiss = {},
            )
        }
        "toast" -> DebugToastPreview(zh)
    }
}

@Composable
private fun DebugToastPreview(zh: Boolean) {
    val snackbarHostState = remember { androidx.compose.material3.SnackbarHostState() }
    LaunchedEffect(Unit) {
        snackbarHostState.showSnackbar(if (zh) "已全部标记为已看" else "All marked watched")
    }
    androidx.compose.material3.Scaffold(
        snackbarHost = { FolioSnackbarHost(snackbarHostState) },
    ) { padding ->
        Box(modifier = Modifier.fillMaxSize().padding(padding)) {
            DebugWorkspaceFrame(DebugWorkspace.VIDEOS, selectedTab = 0) {}
        }
    }
}

@Composable
private fun DebugWorkspaceFrame(
    workspace: DebugWorkspace,
    selectedTab: Int,
    content: @Composable () -> Unit,
) {
    val zh = androidx.compose.ui.platform.LocalConfiguration.current.locales[0]?.language == "zh"
    val selectedMainTab = when (workspace) {
        DebugWorkspace.VIDEOS -> MainTab.Videos
        DebugWorkspace.RSS -> MainTab.Rss
        DebugWorkspace.READLATER -> MainTab.ReadLater
        DebugWorkspace.WEREAD -> MainTab.WeRead
    }
    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.surfaceContainerLow),
    ) {
        Column(Modifier.fillMaxSize()) {
            Spacer(Modifier.windowInsetsTopHeight(WindowInsets.statusBars))
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(54.dp)
                    .padding(start = 16.dp, end = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = when (workspace) {
                        DebugWorkspace.VIDEOS -> stringResource(R.string.nav_videos)
                        DebugWorkspace.RSS -> stringResource(R.string.title_rss)
                        DebugWorkspace.READLATER -> stringResource(R.string.nav_read_later)
                        DebugWorkspace.WEREAD -> stringResource(R.string.nav_weread)
                    },
                    style = MaterialTheme.typography.titleLarge.copy(
                        fontSize = 21.sp,
                        fontWeight = FontWeight.SemiBold,
                        letterSpacing = (-0.3).sp,
                    ),
                    color = MaterialTheme.colorScheme.onSurface,
                    modifier = Modifier.weight(1f),
                )
                when (workspace) {
                    DebugWorkspace.VIDEOS -> Row {
                        DebugTopIcon(Icons.Filled.Search, stringResource(R.string.action_search))
                        DebugTopIcon(Icons.Filled.DoneAll, stringResource(R.string.action_mark_all_read))
                        DebugTopIcon(Icons.AutoMirrored.Filled.FormatListBulleted, stringResource(R.string.filter_all))
                        DebugTopIcon(Icons.Filled.Refresh, stringResource(R.string.action_refresh))
                        DebugTopIcon(Icons.Filled.Settings, stringResource(R.string.nav_settings))
                    }
                    DebugWorkspace.RSS -> Row {
                        DebugTopIcon(Icons.Filled.Search, stringResource(R.string.action_search))
                        DebugTopIcon(Icons.Filled.DoneAll, stringResource(R.string.action_mark_all_read))
                        DebugTopIcon(Icons.Filled.RssFeed, stringResource(R.string.rss_feed_full_text_default))
                        DebugTopIcon(Icons.Filled.Refresh, stringResource(R.string.action_refresh))
                        DebugTopIcon(Icons.Filled.Settings, stringResource(R.string.nav_settings))
                    }
                    DebugWorkspace.READLATER -> Row {
                        DebugTopIcon(Icons.Filled.Add, stringResource(R.string.read_later_add_link))
                        DebugTopIcon(Icons.Filled.Refresh, stringResource(R.string.action_refresh))
                        DebugTopIcon(Icons.Filled.Settings, stringResource(R.string.nav_settings))
                    }
                    DebugWorkspace.WEREAD -> Row {
                        DebugTopIcon(Icons.Filled.Refresh, stringResource(R.string.action_refresh))
                        DebugTopIcon(Icons.Filled.Settings, stringResource(R.string.nav_settings))
                    }
                }
            }
            when (workspace) {
                DebugWorkspace.VIDEOS -> DebugTabs(
                    labels = listOf(
                        stringResource(R.string.filter_all),
                        stringResource(R.string.filter_unwatched),
                        stringResource(R.string.filter_favorites),
                    ),
                    selected = selectedTab,
                )
                DebugWorkspace.RSS -> DebugTabs(
                    labels = listOf(
                        stringResource(R.string.filter_all),
                        stringResource(R.string.filter_unread),
                        stringResource(R.string.filter_favorites),
                    ),
                    selected = selectedTab,
                )
                DebugWorkspace.READLATER -> DebugReadLaterChips(selected = selectedTab)
                DebugWorkspace.WEREAD -> DebugWereadSegmented(selected = selectedTab)
            }
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .weight(1f),
            ) {
                content()
            }
        }
        FloatingBottomBar(
            tabs = MainTab.entries,
            selected = selectedMainTab,
            onSelect = {},
            modifier = Modifier.align(Alignment.BottomCenter),
        )
    }
}

@Composable
private fun DebugTopIcon(icon: ImageVector, contentDescription: String) {
    IconButton(onClick = {}, modifier = Modifier.size(40.dp)) {
        Icon(
            icon,
            contentDescription = contentDescription,
            tint = MaterialTheme.colorScheme.onSurface,
            modifier = Modifier.size(20.dp),
        )
    }
}

@Composable
private fun DebugTabs(labels: List<String>, selected: Int) {
    Row(
        modifier = Modifier.fillMaxWidth().height(44.dp),
        horizontalArrangement = Arrangement.Center,
        verticalAlignment = Alignment.Top,
    ) {
        labels.forEachIndexed { index, label ->
            Column(
                modifier = Modifier.width(66.dp).height(44.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                Box(modifier = Modifier.height(38.dp), contentAlignment = Alignment.Center) {
                    Text(
                        label,
                        style = MaterialTheme.typography.titleSmall.copy(
                            fontWeight = if (index == selected) FontWeight.SemiBold else FontWeight.Medium,
                        ),
                        color = if (index == selected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                    )
                }
                if (index == selected) {
                    Box(
                        modifier = Modifier
                            .width(24.dp)
                            .height(3.dp)
                            .background(MaterialTheme.colorScheme.primary, RoundedCornerShape(999.dp)),
                    )
                }
            }
        }
    }
}

@Composable
private fun DebugReadLaterChips(selected: Int) {
    val zh = androidx.compose.ui.platform.LocalConfiguration.current.locales[0]?.language == "zh"
    val labels = listOf(
        stringResource(R.string.filter_all),
        stringResource(R.string.read_later_filter_starred),
        "Raindrop",
        "RSS",
        if (zh) "手动" else "Manual",
    )
    Row(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        labels.forEachIndexed { index, label ->
            Surface(
                onClick = {},
                shape = CircleShape,
                color = if (index == selected) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surfaceContainer,
                contentColor = if (index == selected) MaterialTheme.colorScheme.onPrimaryContainer else MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.height(34.dp),
            ) {
                Box(Modifier.padding(horizontal = 14.dp), contentAlignment = Alignment.Center) {
                    Text(label, style = MaterialTheme.typography.labelLarge.copy(fontSize = 13.sp, fontWeight = FontWeight.Medium))
                }
            }
        }
    }
}

@Composable
private fun DebugWereadSegmented(selected: Int) {
    val labels = listOf(
        stringResource(R.string.weread_tab_today),
        stringResource(R.string.weread_tab_review),
        stringResource(R.string.weread_tab_shelf),
        stringResource(R.string.weread_tab_stats),
    )
    Surface(
        shape = RoundedCornerShape(999.dp),
        color = MaterialTheme.colorScheme.surfaceContainer,
        modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp).height(38.dp),
    ) {
        Row(Modifier.fillMaxSize().padding(3.dp)) {
            labels.forEachIndexed { index, label ->
                val active = index == selected
                Surface(
                    onClick = {},
                    shape = RoundedCornerShape(999.dp),
                    color = if (active) MaterialTheme.colorScheme.surfaceContainerLowest else Color.Transparent,
                    contentColor = if (active) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.weight(1f).fillMaxSize(),
                ) {
                    Box(contentAlignment = Alignment.Center) {
                        Text(
                            label,
                            style = MaterialTheme.typography.labelMedium.copy(
                                fontSize = 12.sp,
                                fontWeight = if (active) FontWeight.SemiBold else FontWeight.Normal,
                            ),
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun DebugAiStreamPreview(zh: Boolean) {
    val fullText = if (zh) {
        "核心观点：数字阅读\n\n摘要要点：\n• 把每周的思考整理成一封没有推荐算法的通讯，读者按自己的节奏阅读。\n• 本地优先保存长文与划线，离线也能完整阅读。\n• 克制的排版、间距与动效，让注意力回到文字本身。"
    } else {
        "Core idea: digital reading\n\nKey points:\n• A weekly letter without an algorithm lets readers move at their own pace.\n• Local-first storage keeps long articles and highlights readable offline.\n• Quiet typography, spacing, and motion return attention to the text."
    }
    var shown by remember { mutableIntStateOf(0) }
    LaunchedEffect(Unit) {
        while (shown < fullText.length) {
            kotlinx.coroutines.delay(95L)
            shown = (shown + 4).coerceAtMost(fullText.length)
        }
    }
    val streaming = shown < fullText.length
    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(FolioReadingThemes.first().background),
    ) {
        Spacer(Modifier.windowInsetsTopHeight(WindowInsets.statusBars))
        Row(
            modifier = Modifier.fillMaxWidth().height(54.dp).padding(horizontal = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            IconButton(onClick = {}, modifier = Modifier.size(40.dp)) {
                Icon(Icons.AutoMirrored.Filled.ArrowBack, null, Modifier.size(20.dp), tint = FolioReadingThemes.first().foreground)
            }
            Column(Modifier.weight(1f)) {
                Text(
                    "Craig Mod",
                    style = MaterialTheme.typography.titleSmall.copy(fontSize = 12.5.sp, fontWeight = FontWeight.SemiBold),
                    color = FolioReadingThemes.first().foreground,
                )
                Text(
                    if (zh) "0% · 约 7 分钟" else "0% · ~7 min",
                    style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.5.sp, fontFeatureSettings = "tnum"),
                    color = FolioReadingThemes.first().foreground.copy(alpha = 0.58f),
                )
            }
            IconButton(onClick = {}, modifier = Modifier.size(40.dp)) {
                Icon(Icons.Filled.DoneAll, null, Modifier.size(19.dp), tint = FolioReadingThemes.first().foreground)
            }
            IconButton(onClick = {}, modifier = Modifier.size(40.dp)) {
                Icon(Icons.Outlined.Straighten, null, Modifier.size(18.dp), tint = FolioReadingThemes.first().foreground)
            }
            IconButton(onClick = {}, modifier = Modifier.size(40.dp)) {
                Text("Aa", style = MaterialTheme.typography.labelLarge.copy(fontFamily = FontFamily.Serif, fontWeight = FontWeight.SemiBold, fontSize = 14.sp), color = FolioReadingThemes.first().foreground)
            }
            IconButton(onClick = {}, modifier = Modifier.size(40.dp)) {
                Icon(Icons.Outlined.Star, null, Modifier.size(19.dp), tint = Color(0xFFE6A100))
            }
        }
        Column(
            modifier = Modifier
                .fillMaxSize()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 26.dp, vertical = 20.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Text(
                if (zh) "为什么我依然坚持每周写一封没有推荐算法的短通讯"
                else "Writing a calm weekly dispatch without an algorithm",
                style = MaterialTheme.typography.headlineSmall.copy(
                    fontSize = 22.sp,
                    lineHeight = 29.sp,
                    fontWeight = FontWeight.SemiBold,
                    letterSpacing = (-0.4).sp,
                ),
                color = FolioReadingThemes.first().foreground,
            )
            Text(
                if (zh) "Craig Mod · 1h 前 · 4 条划线" else "Craig Mod · 1h ago · 4 highlights",
                style = MaterialTheme.typography.labelMedium.copy(fontSize = 12.5.sp),
                color = FolioReadingThemes.first().foreground.copy(alpha = 0.58f),
            )
            Row(horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                Surface(shape = CircleShape, color = FolioReadingThemes.first().aiChipOnBackground ?: Color.Transparent) {
                    Row(
                        modifier = Modifier.height(32.dp).padding(horizontal = 11.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(5.dp),
                    ) {
                        Icon(Icons.Filled.AutoAwesome, null, Modifier.size(14.dp), tint = FolioReadingThemes.first().foreground)
                        Text(if (zh) "AI 总结" else "Summary", style = MaterialTheme.typography.labelMedium.copy(fontSize = 12.sp))
                    }
                }
                Surface(shape = CircleShape, color = FolioReadingThemes.first().foreground.copy(alpha = 0.05f)) {
                    Row(
                        modifier = Modifier.height(32.dp).padding(horizontal = 11.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(5.dp),
                    ) {
                        Text(if (zh) "翻译" else "Translate", style = MaterialTheme.typography.labelMedium.copy(fontSize = 12.sp))
                    }
                }
            }
            AiSummaryCard(
                state = AiSummaryCardState(loading = streaming, summary = fullText.take(shown)),
                onRegenerate = { shown = 0 },
                themeTokens = FolioReadingThemes.first(),
                modelLabel = "OpenAI · gpt-4o-mini",
            )
            NetworkThumbnail(
                url = "http://127.0.0.1:8765/assets/thumb-typography.jpg",
                placeholderIcon = null,
                modifier = Modifier.clip(RoundedCornerShape(20.dp)),
            )
        }
    }
}

internal val debugVideosChannels: List<ChannelInfo> = listOf(
    ChannelInfo(id = "ch-craft", title = "木构手记"),
    ChannelInfo(id = "ch-optics", title = "光学与机械"),
    ChannelInfo(id = "ch-rail", title = "轨道观察"),
    ChannelInfo(id = "ch-type", title = "排版实验室"),
    ChannelInfo(id = "ch-brew", title = "日常器物"),
    ChannelInfo(id = "ch-synth", title = "声音工程"),
)

internal val debugVideos: List<VideoItem> = run {
    val now = System.currentTimeMillis()
    fun ago(hours: Long): String {
        val fmt = java.text.SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ss'Z'", java.util.Locale.US).apply {
            timeZone = java.util.TimeZone.getTimeZone("UTC")
        }
        return fmt.format(java.util.Date(now - hours * 3_600_000L))
    }
    listOf(
        VideoItem("v1", "不用一根钉子：日式桧木榫卯的受力与收放结构", "ch-craft", "木构手记", "http://127.0.0.1:8765/assets/thumb-joinery.jpg", ago(2), "PT28M14S", ""),
        VideoItem("v2", "拆解 1968 年黄铜手动镜头与光圈结构", "ch-optics", "光学与机械", "http://127.0.0.1:8765/assets/thumb-optics.jpg", ago(5), "PT19M42S", ""),
        VideoItem("v3", "阿尔卑斯高架铁路：低噪与几何的平衡", "ch-rail", "轨道观察", "http://127.0.0.1:8765/assets/thumb-transit.jpg", ago(26), "PT34M08S", ""),
        VideoItem("v4", "活字铅排留白：纸书如何启发屏幕阅读", "ch-type", "排版实验室", "http://127.0.0.1:8765/assets/thumb-typography.jpg", ago(49), "PT24M55S", ""),
        VideoItem("v5", "陶土滤杯热容量记录：三次手冲变量对比", "ch-brew", "日常器物", "http://127.0.0.1:8765/assets/thumb-coffee.jpg", ago(74), "PT16M20S", ""),
        VideoItem("v6", "三根跳线搭出安静环境音景：模块化减法", "ch-synth", "声音工程", "http://127.0.0.1:8765/assets/thumb-synthesizer.jpg", ago(120), "PT41M12S", ""),
    )
}

internal val debugVideosSnapshot: SyncSnapshot = SyncSnapshot(
    videos = debugVideos,
    articles = emptyList(),
    readVideoIds = emptySet(),
    readArticleIds = emptySet(),
    channels = debugVideosChannels,
    favoriteVideoIds = setOf("v1", "v2"),
)
