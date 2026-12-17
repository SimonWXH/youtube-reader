package com.simon.youtubereader.ui

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.net.Uri
import androidx.activity.compose.PredictiveBackHandler
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.ime
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.systemBars
import androidx.compose.foundation.layout.union
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Article
import androidx.compose.material.icons.automirrored.outlined.Article
import androidx.compose.material.icons.filled.PlayCircle
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.outlined.PlayCircle
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material3.Icon
import androidx.compose.material3.ShortNavigationBar
import androidx.compose.material3.ShortNavigationBarItem
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleEventEffect
import com.simon.youtubereader.R
import com.simon.youtubereader.data.ArticleItem
import com.simon.youtubereader.data.FeedError
import com.simon.youtubereader.data.RssCacheSnapshot
import com.simon.youtubereader.data.RssRepository
import com.simon.youtubereader.data.FullTextQueue
import com.simon.youtubereader.data.SyncLoadResult
import com.simon.youtubereader.data.SyncFileUnreadableException
import com.simon.youtubereader.data.SyncRepository
import com.simon.youtubereader.data.SyncSnapshot
import com.simon.youtubereader.data.FullTextFetchPhase
import com.simon.youtubereader.data.VideoItem
import com.simon.youtubereader.data.YouTubeVideoStore
import com.simon.youtubereader.ui.rss.ArticleDetailScreen
import com.simon.youtubereader.ui.rss.RssScreen
import com.simon.youtubereader.ui.settings.SettingsScreen
import com.simon.youtubereader.ui.videos.VIDEO_DEST_ALL
import com.simon.youtubereader.ui.videos.VideoDetailScreen
import com.simon.youtubereader.ui.videos.VideoDetailUi
import com.simon.youtubereader.ui.videos.VideoNavigation
import com.simon.youtubereader.ui.videos.VideosScreen
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.launch

enum class Destination { Videos, Rss, Settings }

enum class Status { Loading, Ready, EmptySetup, FilteredEmpty, Error, Offline }

data class WorkspaceUiState(
    val status: Status,
    val snapshot: SyncSnapshot? = null,
    val videos: List<VideoItem> = emptyList(),
    val articles: List<ArticleItem> = emptyList(),
    val query: String = "",
    val unreadOnly: Boolean = false,
    val reason: String? = null,
    val sessionOnlyFolder: Boolean = false,
    val rssFeedsCount: Int = 0,
    val rssRefreshing: Boolean = false,
    val rssFeedErrors: List<FeedError> = emptyList(),
    val videoDestinationEmpty: Boolean = false,
)

/** Root shell: three fixed destinations, detail overlays and predictive back. */
@OptIn(androidx.compose.material3.ExperimentalMaterial3ExpressiveApi::class)
@Composable
fun AppRoot(
    repository: SyncRepository,
    versionLabel: String,
    onRecreate: () -> Unit,
    onPickFolder: () -> Unit,
) {
    var destination by rememberSaveable { mutableStateOf(Destination.Videos) }
    var detailVideoId by rememberSaveable { mutableStateOf<String?>(null) }
    var detailArticleId by rememberSaveable { mutableStateOf<String?>(null) }
    var feedFullTextState by remember { mutableStateOf<Map<String, Boolean>>(emptyMap()) }
    var status by remember { mutableStateOf(Status.Loading) }
    var snapshot by remember { mutableStateOf<SyncSnapshot?>(null) }
    var reason by remember { mutableStateOf<String?>(null) }
    var sessionOnlyFolder by remember { mutableStateOf(false) }
    var videoQuery by rememberSaveable { mutableStateOf("") }
    var videoUnreadOnly by rememberSaveable { mutableStateOf(false) }
    var videoDestination by rememberSaveable { mutableStateOf(VIDEO_DEST_ALL) }
    var articleQuery by rememberSaveable { mutableStateOf("") }
    var articleUnreadOnly by rememberSaveable { mutableStateOf(false) }
    val context = LocalContext.current
    val rssRepository = remember(context) { RssRepository(context.applicationContext) }
    val youTubeVideoStore = remember(context) {
        YouTubeVideoStore(java.io.File(context.applicationContext.filesDir, YouTubeVideoStore.CACHE_FILE_NAME))
    }
    var streamVideos by remember { mutableStateOf<List<VideoItem>>(emptyList()) }
    var cachedRss by remember { mutableStateOf(RssCacheSnapshot(emptyList(), emptyList())) }
    var rssRefreshing by remember { mutableStateOf(false) }
    val snackbarHostState = remember { SnackbarHostState() }
    val scope = rememberCoroutineScope()
    val readDoneLabel = stringResource(R.string.action_read_done)
    val saveErrorLabel = stringResource(R.string.error_save_read)
    val syncUnreadableLabel = stringResource(R.string.error_sync_unreadable)
    val rssCacheErrorLabel = stringResource(R.string.error_rss_cache)
    val fullTextFetchedLabel = stringResource(R.string.full_text_fetched)
    val errorOpenLinkLabel = stringResource(R.string.error_open_link)
    val linkCopiedLabel = stringResource(R.string.link_copied)
    val favoriteSavedLabel = stringResource(R.string.favorite_saved)
    val favoriteRemovedLabel = stringResource(R.string.favorite_removed)
    val articleById = remember { mutableMapOf<String, ArticleItem?>() }
    var fullTextQueueTick by remember { mutableIntStateOf(0) }
    val fullTextQueue: FullTextQueue = remember(scope, rssRepository) {
        FullTextQueue(
            fetch = suspend { id: String ->
                val art = articleById[id]
                if (art == null) null else rssRepository.extractAndPersist(art)
            },
            onResult = { _: String, item: ArticleItem?, _: Throwable?, manual: Boolean ->
                if (item != null) {
                    cachedRss = cachedRss.copy(
                        articles = cachedRss.articles.map { if (it.id == item.id) item else it },
                    )
                    if (manual) scope.launch { snackbarHostState.showSnackbar(fullTextFetchedLabel) }
                }
                fullTextQueueTick++
            },
            concurrency = FullTextQueue.MAX_CONCURRENT,
            timeoutMillis = FullTextQueue.TIMEOUT_MS,
            scope = scope,
        )
    }
    val detailOpen = detailVideoId != null || detailArticleId != null

    suspend fun rssCacheOrNull(block: suspend () -> RssCacheSnapshot): RssCacheSnapshot? =
        try {
            block()
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            scope.launch { snackbarHostState.showSnackbar(rssCacheErrorLabel) }
            null
        }

    suspend fun refreshRssFeeds(feeds: List<com.simon.youtubereader.data.SyncedFeed>) {
        if (feeds.isEmpty() || rssRefreshing) return
        rssRefreshing = true
        try {
            rssCacheOrNull { rssRepository.refresh(feeds) }?.let { cachedRss = it }
        } finally {
            rssRefreshing = false
        }
    }

    suspend fun reload(fetchRss: Boolean = false) {
        if (snapshot == null) status = Status.Loading
        when (val result = repository.load()) {
            is SyncLoadResult.Success -> {
                val snap = result.file.snapshot()
                scope.launch {
                    val m = mutableMapOf<String, Boolean>()
                    for (f in snap.feeds) m[f.id] = rssRepository.fullTextEnabled(f.id)
                    feedFullTextState = m
                }
                snapshot = snap
                streamVideos = youTubeVideoStore.load()
                status = Status.Ready
                reason = null
                rssCacheOrNull { rssRepository.loadCached(snap.feeds) }?.let { cachedRss = it }
                if (fetchRss && snap.feeds.isNotEmpty()) {
                    scope.launch { refreshRssFeeds(snap.feeds) }
                }
            }
            SyncLoadResult.NoDirectory -> {
                status = Status.EmptySetup
                reason = null
            }
            is SyncLoadResult.PermissionRevoked -> {
                sessionOnlyFolder = result.sessionOnly
                status = Status.Offline
                reason = null
            }
            SyncLoadResult.MissingFile -> {
                snapshot = SyncSnapshot(emptyList(), emptyList(), emptySet(), emptySet())
                cachedRss = RssCacheSnapshot(emptyList(), emptyList())
                status = Status.Ready
                reason = null
            }
            is SyncLoadResult.Error -> {
                reason = result.message
                status = Status.Error
            }
        }
    }

    LifecycleEventEffect(Lifecycle.Event.ON_RESUME) {
        scope.launch {
            reload()
            val feeds = snapshot?.feeds.orEmpty()
            if (feeds.isNotEmpty() && RssRepository.isRefreshDue(cachedRss.lastRefreshedAt)) {
                refreshRssFeeds(feeds)
            }
        }
    }

    fun workspaceState(): WorkspaceUiState {
        val current = snapshot
        val base = WorkspaceUiState(
            status = status,
            snapshot = current,
            query = if (destination == Destination.Rss) articleQuery else videoQuery,
            unreadOnly = if (destination == Destination.Rss) articleUnreadOnly else videoUnreadOnly,
            reason = reason,
            sessionOnlyFolder = sessionOnlyFolder,
            rssFeedsCount = current?.feeds?.size ?: 0,
            rssRefreshing = rssRefreshing,
            rssFeedErrors = cachedRss.feedErrors,
        )
        if (status != Status.Ready || current == null) return base
        val mergedVideos = (current.videos + streamVideos)
            .distinctBy { it.id }
            .sortedByDescending { it.publishedAt }
        val scope = VideoNavigation.scopeVideos(
            videos = mergedVideos,
            destination = videoDestination,
            favoriteIds = current.favoriteVideoIds,
            groups = current.groups,
        )
        val videos = VideoNavigation.filterVideos(
            videos = scope.videos,
            query = videoQuery,
            unreadOnly = videoUnreadOnly,
            readIds = current.readVideoIds,
        )
        val articles = RssRepository.filterAndSort(
            articles = cachedRss.articles,
            readIds = current.readArticleIds,
            unreadOnly = articleUnreadOnly,
            query = articleQuery,
        )
        val state = base.copy(
            videos = videos,
            articles = articles,
            videoDestinationEmpty = scope.emptyScope,
        )
        val (total, matching) = if (destination == Destination.Videos) {
            scope.videos.size to videos.size
        } else {
            cachedRss.articles.size to articles.size
        }
        return if (total > 0 && matching == 0) state.copy(status = Status.FilteredEmpty) else state
    }

    suspend fun reportRead(result: Result<Unit>, confirm: Boolean) {
        if (result.isSuccess) {
            reload()
            if (confirm) snackbarHostState.showSnackbar(readDoneLabel)
        } else {
            val label = if (result.exceptionOrNull() is SyncFileUnreadableException) {
                syncUnreadableLabel
            } else {
                saveErrorLabel
            }
            snackbarHostState.showSnackbar(label)
        }
    }

    fun markVideoRead(id: String) {
        scope.launch { reportRead(repository.markVideoRead(id), confirm = true) }
    }

    fun openInYouTube(video: VideoItem) {
        val intent = Intent(Intent.ACTION_VIEW, Uri.parse(VideoDetailUi.watchUrl(video.id)))
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        try {
            context.startActivity(intent)
            markVideoRead(video.id)
        } catch (_: Throwable) {
            // No app handles the link, or the launcher refused it with an OEM-specific
            // throwable: report it instead of crashing the app.
            scope.launch { snackbarHostState.showSnackbar(errorOpenLinkLabel) }
        }
    }

    fun copyLink(video: VideoItem) {
        val clipboard = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
        if (clipboard == null) {
            scope.launch { snackbarHostState.showSnackbar(errorOpenLinkLabel) }
            return
        }
        clipboard.setPrimaryClip(
            ClipData.newPlainText("YouTube video link", VideoDetailUi.watchUrl(video.id)),
        )
        scope.launch { snackbarHostState.showSnackbar(linkCopiedLabel) }
    }

    suspend fun reportFavorite(result: Result<Unit>, favorite: Boolean) {
        if (result.isSuccess) {
            reload()
            snackbarHostState.showSnackbar(if (favorite) favoriteSavedLabel else favoriteRemovedLabel)
        } else {
            snackbarHostState.showSnackbar(saveErrorLabel)
        }
    }

    fun toggleVideoFavorite(video: VideoItem) {
        val favorite = snapshot?.favoriteVideoIds?.contains(video.id) != true
        scope.launch { reportFavorite(repository.setVideoFavorite(video, favorite), favorite) }
    }

    fun markArticleRead(id: String, confirm: Boolean = true) {
        scope.launch { reportRead(repository.markArticleRead(id), confirm) }
    }

    fun markArticlesRead(ids: List<String>) {
        if (ids.isEmpty()) return
        scope.launch { reportRead(repository.markArticlesRead(ids), confirm = true) }
    }

    fun closeArticle() {
        val id = detailArticleId
        if (id != null) {
            fullTextQueue.cancel(id)
            fullTextQueueTick++
        }
        detailVideoId = null
        detailArticleId = null
    }

    Scaffold(
        modifier = Modifier.fillMaxSize(),
        contentWindowInsets = WindowInsets.systemBars
            .only(WindowInsetsSides.Horizontal + WindowInsetsSides.Bottom)
            .union(WindowInsets.ime),
        snackbarHost = { if (!detailOpen) SnackbarHost(snackbarHostState) },
        bottomBar = {
            if (!detailOpen) {
                ShortNavigationBar {
                    ShortNavigationBarItem(
                        selected = destination == Destination.Videos,
                        onClick = { destination = Destination.Videos },
                        icon = {
                            Icon(
                                if (destination == Destination.Videos) Icons.Filled.PlayCircle else Icons.Outlined.PlayCircle,
                                contentDescription = null,
                            )
                        },
                        label = { Text(stringResource(R.string.nav_videos)) },
                    )
                    ShortNavigationBarItem(
                        selected = destination == Destination.Rss,
                        onClick = { destination = Destination.Rss },
                        icon = {
                            Icon(
                                if (destination == Destination.Rss) Icons.AutoMirrored.Filled.Article else Icons.AutoMirrored.Outlined.Article,
                                contentDescription = null,
                            )
                        },
                        label = { Text(stringResource(R.string.nav_rss)) },
                    )
                    ShortNavigationBarItem(
                        selected = destination == Destination.Settings,
                        onClick = { destination = Destination.Settings },
                        icon = {
                            Icon(
                                if (destination == Destination.Settings) Icons.Filled.Settings else Icons.Outlined.Settings,
                                contentDescription = null,
                            )
                        },
                        label = { Text(stringResource(R.string.nav_settings)) },
                    )
                }
            }
        },
    ) { innerPadding ->
        val state = workspaceState()
        Box(modifier = Modifier.fillMaxSize().padding(innerPadding)) {
            when (destination) {
                Destination.Videos -> VideosScreen(
                    state = state,
                    videoDestination = videoDestination,
                    onSelectDestination = { videoDestination = it },
                    onOpenChannel = {
                        videoDestination = VideoNavigation.channelDestination(it)
                        videoQuery = ""
                    },
                    onOpenVideo = {
                        detailArticleId?.let { id ->
                            fullTextQueue.cancel(id)
                            fullTextQueueTick++
                        }
                        detailArticleId = null
                        detailVideoId = it
                    },
                    onChooseFolder = onPickFolder,
                    onRefresh = { scope.launch { reload() } },
                    onQueryChange = { videoQuery = it },
                    onUnreadOnlyChange = { videoUnreadOnly = it },
                    onClearFilters = { videoQuery = ""; videoUnreadOnly = false },
                )
                Destination.Rss -> RssScreen(
                    state = state,
                    onToggleFeedFullText = { feedId, enabled ->
                        feedFullTextState = feedFullTextState + (feedId to enabled)
                        scope.launch { rssRepository.setFullTextEnabled(feedId, enabled) }
                    },
                    feedFullTextEnabled = { feedId -> feedFullTextState.getOrElse(feedId) { true } },
                    onOpenArticle = { id ->
                        detailArticleId?.takeIf { it != id }?.let { previousId ->
                            fullTextQueue.cancel(previousId)
                            fullTextQueueTick++
                        }
                        detailArticleId = id
                        articleById[id] = cachedRss.articles.firstOrNull { it.id == id }
                            ?: snapshot?.articles?.firstOrNull { it.id == id }
                        if (snapshot?.readArticleIds?.contains(id) != true) {
                            markArticleRead(id, confirm = false)
                        }
                        val article = articleById[id]
                        if (article != null && feedFullTextState.getOrElse(article.feedId) { true }) {
                            if (article.renderedSource != "extracted") {
                                fullTextQueue.request(article.id, manual = false)
                                fullTextQueueTick++
                            }
                        }
                    },
                    onChooseFolder = onPickFolder,
                    onRefresh = { scope.launch { reload(fetchRss = true) } },
                    onQueryChange = { articleQuery = it },
                    onUnreadOnlyChange = { articleUnreadOnly = it },
                    onClearFilters = { articleQuery = ""; articleUnreadOnly = false },
                    onMarkArticlesRead = { ids -> markArticlesRead(ids) },
                    onSubscribeFeed = { url ->
                        scope.launch {
                            val result = repository.subscribeFeed(url, title = url)
                            if (result.isSuccess) reload() else snackbarHostState.showSnackbar(saveErrorLabel)
                        }
                    },
                    onUnsubscribeFeed = { feed ->
                        scope.launch {
                            val result = repository.unsubscribeFeed(feed)
                            if (result.isSuccess) reload() else snackbarHostState.showSnackbar(saveErrorLabel)
                        }
                    },
                    onCreateGroup = { name ->
                        scope.launch {
                            val result = repository.createGroup(name)
                            if (result.isSuccess) reload() else snackbarHostState.showSnackbar(saveErrorLabel)
                        }
                    },
                    onDeleteGroup = { group ->
                        scope.launch {
                            val result = repository.deleteGroup(group)
                            if (result.isSuccess) reload() else snackbarHostState.showSnackbar(saveErrorLabel)
                        }
                    },
                    onRenameFeed = { feed, title ->
                        scope.launch {
                            val result = repository.subscribeFeed(feed.feedUrl, title)
                            if (result.isSuccess) reload() else snackbarHostState.showSnackbar(saveErrorLabel)
                        }
                    },
                    onMoveFeedToGroup = { feedId, fromGroupId, toGroupId ->
                        scope.launch {
                            val groups = snapshot?.rssGroups.orEmpty()
                            val from = groups.firstOrNull { it.id == fromGroupId }
                            val to = groups.firstOrNull { it.id == toGroupId }
                            val result = repository.moveFeedToGroup(feedId, from, to)
                            if (result.isSuccess) reload() else snackbarHostState.showSnackbar(saveErrorLabel)
                        }
                    },
                )
                Destination.Settings -> SettingsScreen(
                    repository = repository,
                    versionLabel = versionLabel,
                    onPickFolder = onPickFolder,
                    onRecreate = onRecreate,
                )
            }
        }
    }

    if (detailOpen) {
        var backProgress by remember { mutableFloatStateOf(0f) }
        PredictiveBackHandler(enabled = true) { progress ->
            try {
                progress.collect { event -> backProgress = event.progress }
                closeArticle()
            } catch (_: CancellationException) {
                backProgress = 0f
            }
        }
        val scale by animateFloatAsState(
            targetValue = 1f - backProgress * 0.08f,
            animationSpec = spring(),
            label = "predictive-back-scale",
        )
        Box(
            modifier = Modifier
                .fillMaxSize()
                .graphicsLayer {
                    scaleX = scale
                    scaleY = scale
                },
        ) {
            val currentSnapshot = snapshot
            if (currentSnapshot != null) {
                val openVideo = (currentSnapshot.videos + streamVideos)
                    .firstOrNull { it.id == detailVideoId }
                val openArticle = cachedRss.articles.firstOrNull { it.id == detailArticleId }
                    ?: currentSnapshot.articles.firstOrNull { it.id == detailArticleId }

                LaunchedEffect(currentSnapshot, detailVideoId, detailArticleId) {
                    if (detailVideoId != null && openVideo == null) closeArticle()
                    if (detailArticleId != null && openArticle == null) closeArticle()
                }

                if (openVideo != null) {
                    VideoDetailScreen(
                        video = openVideo,
                        isRead = currentSnapshot.readVideoIds.contains(openVideo.id),
                        isFavorite = currentSnapshot.favoriteVideoIds.contains(openVideo.id),
                        snackbarHostState = snackbarHostState,
                        onBack = { detailVideoId = null },
                        onMarkRead = { markVideoRead(openVideo.id) },
                        onOpenInYouTube = { openInYouTube(openVideo) },
                        onCopyLink = { copyLink(openVideo) },
                        onToggleFavorite = { toggleVideoFavorite(openVideo) },
                    )
                } else if (openArticle != null) {
                    ArticleDetailScreen(
                        article = openArticle,
                        isRead = currentSnapshot.readArticleIds.contains(openArticle.id),
                        isStarred = currentSnapshot.starredArticleIds.contains(openArticle.id),
                        snackbarHostState = snackbarHostState,
                        onBack = { closeArticle() },
                        onMarkRead = { markArticleRead(openArticle.id) },
                        onStar = { starred ->
                            scope.launch {
                                repository.setArticleStarred(openArticle.id, starred)
                                reload()
                            }
                        },
                        fullTextPhase = run {
                            @Suppress("UNUSED_EXPRESSION")
                            fullTextQueueTick
                            fullTextQueue.phase(openArticle.id)
                        },
                        onFetchFullText = { art ->
                            articleById[art.id] = art
                            fullTextQueue.request(art.id, manual = true)
                            fullTextQueueTick++
                        },
                    )
                }
            }
        }
    }
}
