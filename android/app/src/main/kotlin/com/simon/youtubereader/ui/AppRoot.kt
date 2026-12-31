package com.simon.youtubereader.ui

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.provider.OpenableColumns
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.activity.compose.PredictiveBackHandler
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.ime
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.systemBars
import androidx.compose.foundation.layout.union
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Article
import androidx.compose.material.icons.automirrored.outlined.Article
import androidx.compose.material.icons.filled.DoneAll
import androidx.compose.material.icons.outlined.BookmarkBorder
import androidx.compose.ui.unit.dp
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.layout.Layout
import androidx.compose.runtime.withFrameNanos
import androidx.compose.runtime.key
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
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.Density
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleEventEffect
import com.simon.youtubereader.R
import com.simon.youtubereader.data.AiCacheStore
import com.simon.youtubereader.data.AiClient
import com.simon.youtubereader.data.AiReadingDefaults
import com.simon.youtubereader.data.AiSettings
import com.simon.youtubereader.data.AiSettingsStore
import com.simon.youtubereader.data.AppearanceSettings
import com.simon.youtubereader.data.ArticleItem
import com.simon.youtubereader.data.ChannelHistoryState
import com.simon.youtubereader.data.ChannelHistoryStore
import com.simon.youtubereader.data.FeedError
import com.simon.youtubereader.data.RssCacheSnapshot
import com.simon.youtubereader.data.RssIdentity
import com.simon.youtubereader.data.ReadLaterExtraction
import com.simon.youtubereader.data.ReadLaterHighlight
import com.simon.youtubereader.data.ReadLaterHighlightRange
import com.simon.youtubereader.data.ReadLaterIdentity
import com.simon.youtubereader.data.ReadLaterImport
import com.simon.youtubereader.data.ReadLaterItem
import com.simon.youtubereader.data.ReadLaterRepository
import com.simon.youtubereader.data.ReadLaterSource
import com.simon.youtubereader.data.RssRepository
import com.simon.youtubereader.data.FullTextQueue
import com.simon.youtubereader.data.SyncLoadResult
import com.simon.youtubereader.data.SyncFileUnreadableException
import com.simon.youtubereader.data.SyncRepository
import com.simon.youtubereader.data.SyncSnapshot
import com.simon.youtubereader.data.FullTextFetchPhase
import com.simon.youtubereader.data.VideoItem
import com.simon.youtubereader.data.WereadLocalStore
import com.simon.youtubereader.data.WereadRepository
import com.simon.youtubereader.data.YouTubeChannel
import com.simon.youtubereader.data.YouTubeClient
import com.simon.youtubereader.data.YouTubeException
import com.simon.youtubereader.data.YouTubeRefreshNotice
import com.simon.youtubereader.data.YouTubeSettingsStore
import com.simon.youtubereader.data.YouTubeVideoStore
import com.simon.youtubereader.data.backfillChannel
import com.simon.youtubereader.data.isQuotaPaused
import com.simon.youtubereader.data.mergeHistoryVideos
import com.simon.youtubereader.data.refreshYouTubeChannels
import com.simon.youtubereader.data.uploadsPlaylistId
import com.simon.youtubereader.data.youTubeRefreshNotice
import com.simon.youtubereader.ui.rss.ArticleDetailScreen
import com.simon.youtubereader.ui.rss.RssScreen
import com.simon.youtubereader.ui.readlater.ReadLaterScreen
import com.simon.youtubereader.ui.settings.BottomBarCustomizeScreen
import com.simon.youtubereader.ui.settings.SettingsScreen
import com.simon.youtubereader.ui.weread.WereadScreen
import com.simon.youtubereader.ui.videos.VIDEO_DEST_ALL
import com.simon.youtubereader.ui.videos.ChannelHistoryUi
import com.simon.youtubereader.ui.videos.VideoDetailScreen
import com.simon.youtubereader.ui.videos.VideoDetailUi
import com.simon.youtubereader.ui.videos.VideoNavigation
import com.simon.youtubereader.ui.videos.VideosScreen
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.launch

enum class Destination { Videos, Rss, ReadLater, WeRead }

/**
 * Keeps each workspace composed after warm-up and places only the active one.
 * Rebuilding a workspace inside AnimatedContent on every tab tap cost 40-60 ms
 * of main-thread measure plus a full-screen transition layer; the retained host
 * drops that layer and lets only the active workspace measure. Hidden screens
 * skip title-translation requests until activation, and their lazy items replay
 * the card entrance through the shared layer-only clock on first placement.
 */
@Composable
private fun RetainedWorkspaceHost(
    current: Destination,
    modifier: Modifier = Modifier,
    content: @Composable (Destination) -> Unit,
) {
    val clocks = remember {
        Destination.entries.associateWith { dest ->
            FolioEntranceClock(
                initialElapsedMs = if (dest == current) 0f else FolioEntranceClock.SETTLED_MS,
            )
        }
    }
    var warmed by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) {
        withFrameNanos { }
        warmed = true
    }
    val order = if (warmed) Destination.entries else listOf(current)
    Layout(modifier = modifier.fillMaxSize(), content = {
        order.forEach { dest ->
            key(dest) {
                CompositionLocalProvider(
                    LocalWorkspaceActive provides (dest == current),
                    LocalFolioEntranceClock provides clocks.getValue(dest),
                ) {
                    content(dest)
                }
            }
        }
    }) { measurables, constraints ->
        val placeables = measurables.map { measurable -> measurable.measure(constraints) }
        layout(constraints.maxWidth, constraints.maxHeight) {
            val activeIndex = order.indexOf(current)
            if (activeIndex in placeables.indices) {
                placeables[activeIndex].place(0, 0)
            }
        }
    }
}

private fun MainTab.toDestination(): Destination = when (this) {
    MainTab.Videos -> Destination.Videos
    MainTab.Rss -> Destination.Rss
    MainTab.ReadLater -> Destination.ReadLater
    MainTab.WeRead -> Destination.WeRead
}

private fun Destination.toTab(): MainTab = when (this) {
    Destination.Videos -> MainTab.Videos
    Destination.Rss -> MainTab.Rss
    Destination.ReadLater -> MainTab.ReadLater
    Destination.WeRead -> MainTab.WeRead
}

private data class ChannelBackfillUi(
    val loading: Boolean = false,
    val error: String? = null,
)

/** A bulk mark-read request waiting for the shared confirmation dialog. */
internal data class PendingBulkMarkRead(
    val tab: MainTab,
    val ids: List<String>,
)

/**
 * What a bulk mark-read entry point (the Videos top bar or a bottom-bar long press)
 * opens for the current unread ids, or null when every item is read and the caller
 * only shows the already-read notice.
 */
internal fun pendingBulkMarkReadFor(tab: MainTab, unreadIds: List<String>): PendingBulkMarkRead? =
    unreadIds.distinct().takeIf { it.isNotEmpty() }?.let { PendingBulkMarkRead(tab, it) }

/** The unread subset of a candidate id list: read ids dropped, repeated ids kept once. */
internal fun unreadIdsForBulkMarkRead(ids: List<String>, readIds: Set<String>): List<String> =
    ids.filterNot { it in readIds }.distinct()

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
    appearance: AppearanceSettings = AppearanceSettings(),
    onAppearanceChanged: (AppearanceSettings) -> Unit = {},
) {
    var destination by rememberSaveable { mutableStateOf(Destination.Videos) }
    var showSettings by rememberSaveable { mutableStateOf(false) }
    var showCustomize by rememberSaveable { mutableStateOf(false) }
    var openVideosChannelsSheet by rememberSaveable { mutableStateOf(false) }
    var openRssFeedsSheet by rememberSaveable { mutableStateOf(false) }
    var pendingBulkMarkRead by remember { mutableStateOf<PendingBulkMarkRead?>(null) }
    var detailVideoId by rememberSaveable { mutableStateOf<String?>(null) }
    var detailArticleId by rememberSaveable { mutableStateOf<String?>(null) }
    var detailReadLaterId by rememberSaveable { mutableStateOf<String?>(null) }
    var feedFullTextState by remember { mutableStateOf<Map<String, Boolean>>(emptyMap()) }
    var status by remember { mutableStateOf(Status.Loading) }
    var snapshot by remember { mutableStateOf<SyncSnapshot?>(null) }
    var syncUpdatedAt by remember { mutableStateOf(0L) }
    var reason by remember { mutableStateOf<String?>(null) }
    var sessionOnlyFolder by remember { mutableStateOf(false) }
    var videoQuery by rememberSaveable { mutableStateOf("") }
    var videoUnreadOnly by rememberSaveable { mutableStateOf(false) }
    var videoDestination by rememberSaveable { mutableStateOf(VIDEO_DEST_ALL) }
    var articleQuery by rememberSaveable { mutableStateOf("") }
    var articleUnreadOnly by rememberSaveable { mutableStateOf(false) }
    var readLaterQuery by rememberSaveable { mutableStateOf("") }
    val context = LocalContext.current
    val resources = LocalResources.current
    val aiCacheStore = remember(context) {
        AiCacheStore(java.io.File(context.applicationContext.filesDir, AiCacheStore.CACHE_FILE_NAME))
    }
    val rssRepository = remember(context, aiCacheStore) { RssRepository(context.applicationContext, aiCacheStore) }
    val readLaterRepository = remember(context) { ReadLaterRepository(context.applicationContext) }
    val wereadRepository = remember(context) {
        WereadRepository(WereadLocalStore(context.applicationContext))
    }
    var readLaterExtractions by remember { mutableStateOf<Map<String, ReadLaterExtraction>>(emptyMap()) }
    var readLaterNotes by remember { mutableStateOf<Map<String, String>>(emptyMap()) }
    var readLaterFetchingIds by remember { mutableStateOf<Set<String>>(emptySet()) }
    var readLaterRefreshing by remember { mutableStateOf(false) }
    val aiClient = remember { AiClient() }
    val aiSettingsStore = remember(context) { AiSettingsStore(context.applicationContext) }
    var aiSettings by remember { mutableStateOf(aiSettingsStore.load()) }
    var translatedTitles by remember { mutableStateOf<Map<String, String>>(emptyMap()) }
    val titleTranslationInFlight = remember { mutableSetOf<String>() }
    val titleTranslationFailed = remember { mutableSetOf<String>() }
    val youTubeVideoStore = remember(context) {
        YouTubeVideoStore(java.io.File(context.applicationContext.filesDir, YouTubeVideoStore.CACHE_FILE_NAME))
    }
    val bottomBarStore = remember(context) { BottomBarStore(context.applicationContext) }
    val historyStore = remember(context) { ChannelHistoryStore(context.applicationContext) }
    val streamSettingsStore = remember(context) { YouTubeSettingsStore(context.applicationContext) }
    var bottomBarConfig by remember { mutableStateOf(bottomBarStore.load()) }
    var historyByChannel by remember { mutableStateOf<Map<String, ChannelHistoryState>>(emptyMap()) }
    var backfillUi by remember { mutableStateOf<Map<String, ChannelBackfillUi>>(emptyMap()) }
    var streamVideos by remember { mutableStateOf<List<VideoItem>>(emptyList()) }
    var youTubeRefreshing by remember { mutableStateOf(false) }
    var cachedRss by remember { mutableStateOf(RssCacheSnapshot(emptyList(), emptyList())) }
    var rssRefreshing by remember { mutableStateOf(false) }
    val snackbarHostState = remember { SnackbarHostState() }
    val scope = rememberCoroutineScope()
    val saveErrorLabel = stringResource(R.string.error_save_read)
    val syncUnreadableLabel = stringResource(R.string.error_sync_unreadable)
    val rssCacheErrorLabel = stringResource(R.string.error_rss_cache)
    val fullTextFetchedLabel = stringResource(R.string.full_text_fetched)
    val errorOpenLinkLabel = stringResource(R.string.error_open_link)
    val linkCopiedLabel = stringResource(R.string.link_copied)
    val favoriteSavedLabel = stringResource(R.string.favorite_saved)
    val favoriteRemovedLabel = stringResource(R.string.favorite_removed)
    val historyNeedKeyLabel = stringResource(R.string.history_need_api_key)
    val historyQuotaLabel = stringResource(R.string.history_error_quota)
    val historyNoUploadsLabel = stringResource(R.string.history_error_no_uploads)
    val historyErrorTitleLabel = stringResource(R.string.history_error_title)
    val historyNetworkLabel = stringResource(R.string.history_error_network)
    val historyEmptyPageLabel = stringResource(R.string.history_empty_page)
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
    val detailOpen = detailVideoId != null || detailArticleId != null || detailReadLaterId != null
    val liveReadLaterItems = snapshot?.readLaterItems.orEmpty()
    val liveReadLaterHighlights = snapshot?.readLaterHighlights.orEmpty().map { hl ->
        val localNote = readLaterNotes[hl.id].orEmpty()
        if (localNote.isNotEmpty()) hl.copy(note = localNote) else hl
    }
    val readLaterHighlightsByItem = liveReadLaterHighlights.groupBy { it.itemId }
    val cachedReadLaterIds = readLaterExtractions.filterValues { it.succeeded() }.keys

    fun requestTitleTranslations(candidates: List<String>) {
        val cfg = aiSettings
        if (!cfg.autoTranslateTitles || !cfg.isConfigured() || candidates.isEmpty()) return
        val capped = candidates.asSequence().map { it.trim() }.filter { it.isNotEmpty() }.distinct()
            .take(AiReadingDefaults.AI_AUTO_TITLE_LIMIT).toList()
        if (capped.isEmpty()) return
        val promptHash = AiReadingDefaults.translationPromptHash(cfg.translationPrompt)
        scope.launch {
            val cached = aiCacheStore.getTranslations(promptHash, capped)
            if (cached.isNotEmpty()) {
                val updates = LinkedHashMap<String, String>(translatedTitles)
                for ((idx, tr) in cached) {
                    updates[capped[idx]] = tr
                }
                translatedTitles = updates
            }
            val missing = capped.filter { title ->
                val cacheKey = "$promptHash\u0000$title"
                !translatedTitles.containsKey(title) &&
                    !titleTranslationInFlight.contains(cacheKey) &&
                    !titleTranslationFailed.contains(cacheKey)
            }
            if (missing.isEmpty()) return@launch
            val keys = missing.map { "$promptHash\u0000$it" }
            titleTranslationInFlight.addAll(keys)
            try {
                val out = aiClient.translateTexts(cfg, aiCacheStore, missing)
                if (AiReadingDefaults.translationPromptHash(aiSettings.translationPrompt) == promptHash) {
                    val updates = LinkedHashMap<String, String>(translatedTitles)
                    for (i in missing.indices) {
                        val tr = out.getOrNull(i).orEmpty()
                        if (tr.isNotBlank()) updates[missing[i]] = tr
                    }
                    translatedTitles = updates
                }
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                titleTranslationFailed.addAll(keys)
            } finally {
                titleTranslationInFlight.removeAll(keys.toSet())
            }
        }
    }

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
                syncUpdatedAt = result.file.updatedAt()
                streamVideos = youTubeVideoStore.load()
                historyByChannel = snap.channels.associate { it.id to historyStore.load(it.id) }
                status = Status.Ready
                reason = null
                rssCacheOrNull { rssRepository.loadCached(snap.feeds) }?.let { cachedRss = it }
                readLaterExtractions = readLaterRepository.allExtractions()
                readLaterNotes = readLaterRepository.localNotes()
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

    suspend fun refreshYouTube() {
        if (youTubeRefreshing) return
        youTubeRefreshing = true
        try {
            val outcome = refreshYouTubeChannels(context.applicationContext)
            streamVideos = youTubeVideoStore.load()
            val message = when (youTubeRefreshNotice(outcome)) {
                YouTubeRefreshNotice.Done -> R.string.videos_refresh_done
                YouTubeRefreshNotice.Failed -> R.string.videos_refresh_failed
                YouTubeRefreshNotice.NoApiKey -> R.string.videos_refresh_need_api_key
                YouTubeRefreshNotice.QuotaPaused -> R.string.videos_refresh_quota_paused
                YouTubeRefreshNotice.SyncUnavailable -> R.string.videos_refresh_sync_unavailable
                YouTubeRefreshNotice.NoChannels -> R.string.videos_refresh_no_channels
            }
            snackbarHostState.showSnackbar(resources.getString(message))
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            snackbarHostState.showSnackbar(resources.getString(R.string.videos_refresh_failed))
        } finally {
            youTubeRefreshing = false
        }
    }

    suspend fun fetchReadLaterItem(item: ReadLaterItem, force: Boolean = false) {
        if (item.id in readLaterFetchingIds) return
        readLaterFetchingIds = readLaterFetchingIds + item.id
        try {
            val extracted = readLaterRepository.fetchAndCache(item, forceRefetch = force)
            readLaterExtractions = readLaterExtractions + (item.id to extracted)
        } finally {
            readLaterFetchingIds = readLaterFetchingIds - item.id
        }
    }

    suspend fun fetchMissingReadLaterBodies(items: List<ReadLaterItem>) {
        if (items.isEmpty()) return
        readLaterRefreshing = true
        try {
            for (item in items) {
                if (readLaterExtractions[item.id]?.succeeded() == true) continue
                fetchReadLaterItem(item, force = false)
            }
        } finally {
            readLaterRefreshing = false
        }
    }

    val readLaterImportLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.OpenDocument(),
    ) { uri ->
        if (uri != null) {
            scope.launch {
                val resolver = context.contentResolver
                val displayName = runCatching {
                    resolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { cursor ->
                        if (cursor.moveToFirst()) cursor.getString(0) else null
                    }
                }.getOrNull() ?: uri.lastPathSegment.orEmpty()
                val text = withContext(Dispatchers.IO) {
                    runCatching {
                        resolver.openInputStream(uri)?.bufferedReader(Charsets.UTF_8)?.use { it.readText() }
                    }.getOrNull()
                }
                if (text == null) {
                    snackbarHostState.showSnackbar(resources.getString(R.string.read_later_import_failed))
                    return@launch
                }
                val parsed = ReadLaterImport.parse(displayName, text)
                if (parsed == null) {
                    snackbarHostState.showSnackbar(resources.getString(R.string.read_later_import_failed))
                    return@launch
                }
                if (parsed.items.isEmpty()) {
                    snackbarHostState.showSnackbar(resources.getString(R.string.read_later_import_empty))
                    return@launch
                }
                val known = snapshot?.readLaterItemRecords.orEmpty().associateBy { it.id }
                val result = repository.importReadLaterItems(parsed.items, known)
                if (result.isSuccess) {
                    reload()
                    val count = result.getOrDefault(0)
                    val message = if (count > 0) {
                        resources.getQuantityString(R.plurals.read_later_imported, count, count)
                    } else {
                        resources.getString(R.string.read_later_import_empty)
                    }
                    snackbarHostState.showSnackbar(message)
                } else {
                    snackbarHostState.showSnackbar(saveErrorLabel)
                }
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

    fun workspaceState(target: Destination = destination): WorkspaceUiState {
        val current = snapshot
        val base = WorkspaceUiState(
            status = status,
            snapshot = current,
            query = when (target) {
                Destination.Rss -> articleQuery
                Destination.ReadLater -> readLaterQuery
                else -> videoQuery
            },
            unreadOnly = when (target) {
                Destination.Rss -> articleUnreadOnly
                Destination.Videos -> videoUnreadOnly
                else -> false
            },
            reason = reason,
            sessionOnlyFolder = sessionOnlyFolder,
            rssFeedsCount = current?.feeds?.size ?: 0,
            rssRefreshing = rssRefreshing,
            rssFeedErrors = cachedRss.feedErrors,
        )
        if ((status != Status.Ready && status != Status.Offline) || current == null) return base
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
        val (total, matching) = when (target) {
            Destination.Videos -> scope.videos.size to videos.size
            Destination.Rss -> cachedRss.articles.size to articles.size
            else -> 0 to 0
        }
        return if (status == Status.Ready && total > 0 && matching == 0) state.copy(status = Status.FilteredEmpty) else state
    }

    suspend fun reportRead(
        result: Result<Unit>,
        confirm: Boolean,
        successLabel: Int = R.string.action_read_done,
    ) {
        if (result.isSuccess) {
            reload()
            if (confirm) snackbarHostState.showSnackbar(resources.getString(successLabel))
        } else {
            val label = if (result.exceptionOrNull() is SyncFileUnreadableException) {
                syncUnreadableLabel
            } else {
                saveErrorLabel
            }
            snackbarHostState.showSnackbar(label)
        }
    }

    fun updateBottomBarConfig(updated: BottomBarConfig) {
        bottomBarConfig = updated
        bottomBarStore.save(updated)
    }

    fun markVideoRead(id: String) {
        scope.launch { reportRead(repository.markVideoRead(id), confirm = true) }
    }

    fun markVideosRead(ids: List<String>) {
        if (ids.isEmpty()) return
        scope.launch {
            reportRead(
                repository.markVideosRead(ids),
                confirm = true,
                successLabel = R.string.toast_all_watched,
            )
        }
    }

    fun unreadVideoIdsForBulkRead(): List<String> {
        val current = snapshot ?: return emptyList()
        val source = if (destination == Destination.Videos) {
            workspaceState(Destination.Videos).videos
        } else {
            (current.videos + streamVideos).distinctBy { it.id }
        }
        return unreadIdsForBulkMarkRead(source.map { it.id }, current.readVideoIds)
    }

    fun unreadArticleIdsForBulkRead(): List<String> = unreadIdsForBulkMarkRead(
        cachedRss.articles.map { it.id },
        snapshot?.readArticleIds.orEmpty(),
    )

    fun requestBulkMarkRead(tab: MainTab, unreadIds: List<String>) {
        val pending = pendingBulkMarkReadFor(tab, unreadIds)
        if (pending != null) {
            pendingBulkMarkRead = pending
            return
        }
        val message = if (tab == MainTab.Videos) {
            R.string.videos_all_already_read
        } else {
            R.string.rss_all_already_read
        }
        scope.launch { snackbarHostState.showSnackbar(resources.getString(message)) }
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
        scope.launch {
            reportRead(
                repository.markArticlesRead(ids),
                confirm = true,
                successLabel = R.string.toast_all_read_rss,
            )
        }
    }

    fun closeArticle() {
        val id = detailArticleId
        if (id != null) {
            fullTextQueue.cancel(id)
            fullTextQueueTick++
        }
        detailVideoId = null
        detailArticleId = null
        detailReadLaterId = null
    }

    fun openReadLaterItem(id: String) {
        detailArticleId = null
        detailReadLaterId = id
        val item = snapshot?.readLaterItems?.firstOrNull { it.id == id } ?: return
        if (readLaterExtractions[id]?.succeeded() != true) {
            scope.launch { fetchReadLaterItem(item, force = false) }
        }
    }

    fun setReadLaterStar(item: ReadLaterItem, starred: Boolean) {
        scope.launch {
            val res = repository.setReadLaterStarred(item, starred)
            if (res.isSuccess) reload() else snackbarHostState.showSnackbar(saveErrorLabel)
        }
    }

    fun deleteReadLaterItem(item: ReadLaterItem) {
        scope.launch {
            val hlForItem = liveReadLaterHighlights.filter { it.itemId == item.id }
            val res = repository.deleteReadLaterItem(item, hlForItem.map { it.copy(note = "") })
            if (res.isSuccess) {
                for (hl in hlForItem) readLaterRepository.saveLocalNote(hl.id, "")
                readLaterNotes = readLaterNotes - hlForItem.map { it.id }.toSet()
                if (detailReadLaterId == item.id) closeArticle()
                reload()
                snackbarHostState.showSnackbar(resources.getString(R.string.read_later_delete_done))
            } else {
                snackbarHostState.showSnackbar(saveErrorLabel)
            }
        }
    }

    fun addReadLaterLink(rawUrl: String) {
        scope.launch {
            val id = ReadLaterIdentity.newItem(rawUrl, "", ReadLaterSource.MANUAL)?.id
            val existing = snapshot?.readLaterItemRecords?.firstOrNull { it.id == id }
            val res = repository.addReadLaterLink(rawUrl, existingRecord = existing)
            if (res.isSuccess) {
                reload()
                snackbarHostState.showSnackbar(resources.getString(R.string.read_later_link_added))
            } else {
                snackbarHostState.showSnackbar(resources.getString(R.string.read_later_invalid_url))
            }
        }
    }

    fun closeSettings() {
        showSettings = false
        if (!bottomBarConfig.isVisible(destination.toTab())) {
            destination = bottomBarConfig.visibleTabs.first().toDestination()
        }
    }

    fun channelHistoryUi(channelId: String): ChannelHistoryUi {
        val saved = historyByChannel[channelId] ?: historyStore.load(channelId)
        val ui = backfillUi[channelId] ?: ChannelBackfillUi()
        return ChannelHistoryUi(
            started = saved.started,
            complete = saved.complete,
            loading = ui.loading,
            error = ui.error,
        )
    }

    fun loadChannelHistory(channelId: String) {
        val saved = historyByChannel[channelId] ?: historyStore.load(channelId)
        val ui = backfillUi[channelId] ?: ChannelBackfillUi()
        if (ui.loading || saved.complete) return
        val settings = streamSettingsStore.load()
        if (settings.apiKey.isBlank()) {
            backfillUi = backfillUi + (channelId to ChannelBackfillUi(
                error = historyNeedKeyLabel,
            ))
            return
        }
        val now = System.currentTimeMillis()
        if (isQuotaPaused(now, settings.quotaPausedUntil)) {
            backfillUi = backfillUi + (channelId to ChannelBackfillUi(
                error = historyQuotaLabel,
            ))
            return
        }
        val channelInfo = snapshot?.channels?.firstOrNull { it.id == channelId }
        val uploads = uploadsPlaylistId(channelId)
        if (channelInfo == null || uploads.isBlank()) {
            backfillUi = backfillUi + (channelId to ChannelBackfillUi(
                error = historyNoUploadsLabel,
            ))
            return
        }
        backfillUi = backfillUi + (channelId to ChannelBackfillUi(loading = true))
        scope.launch {
            try {
                val client = YouTubeClient(settings.apiKey)
                val channel = YouTubeChannel(
                    id = channelInfo.id,
                    title = channelInfo.title,
                    avatarUrl = channelInfo.avatarUrl,
                    uploadsPlaylistId = uploads,
                    updatedAt = now,
                )
                val (videos, nextToken) = backfillChannel(client, channel, saved.nextPageToken)
                val fetched = videos.map { v ->
                    VideoItem(
                        id = v.id,
                        title = v.title,
                        channelId = channel.id,
                        channelTitle = channel.title,
                        thumbnailUrl = v.thumbnailUrl,
                        publishedAt = v.publishedAt,
                        duration = v.duration,
                        description = v.description,
                        isBackfilled = true,
                    )
                }
                if (fetched.isNotEmpty()) {
                    val kept = youTubeVideoStore.replace(
                        mergeHistoryVideos(youTubeVideoStore.load(), fetched),
                    )
                    streamVideos = kept
                }
                val nextState = ChannelHistoryState(
                    started = true,
                    complete = nextToken.isBlank(),
                    nextPageToken = nextToken,
                )
                historyStore.save(channelId, nextState)
                historyByChannel = historyByChannel + (channelId to nextState)
                val note = if (videos.isEmpty() && nextToken.isNotBlank()) {
                    historyEmptyPageLabel
                } else {
                    null
                }
                backfillUi = backfillUi + (channelId to ChannelBackfillUi(loading = false, error = note))
            } catch (e: CancellationException) {
                throw e
            } catch (e: YouTubeException) {
                val message = e.message.orEmpty()
                val quota = message.contains("quota", ignoreCase = true)
                if (quota) {
                    streamSettingsStore.save(
                        settings.copy(quotaPausedUntil = System.currentTimeMillis() + 24L * 3600_000L),
                    )
                }
                val note = when {
                    quota -> historyQuotaLabel
                    message.contains("no uploads playlist", ignoreCase = true) ->
                        historyNoUploadsLabel
                    else -> historyErrorTitleLabel
                }
                backfillUi = backfillUi + (channelId to ChannelBackfillUi(loading = false, error = note))
            } catch (_: Exception) {
                backfillUi = backfillUi + (channelId to ChannelBackfillUi(
                    loading = false,
                    error = historyNetworkLabel,
                ))
            }
        }
    }

    BackHandler(enabled = !detailOpen && (showCustomize || showSettings)) {
        if (showCustomize) showCustomize = false else closeSettings()
    }

    val baseDensity = LocalDensity.current
    val effectiveDensity = remember(baseDensity, appearance.fontScale13) {
        if (appearance.fontScale13) {
            Density(density = baseDensity.density, fontScale = baseDensity.fontScale * 1.3f)
        } else {
            baseDensity
        }
    }

    CompositionLocalProvider(LocalDensity provides effectiveDensity) {
    Scaffold(
        modifier = Modifier.fillMaxSize(),
        contentWindowInsets = WindowInsets.systemBars
            .only(WindowInsetsSides.Horizontal + WindowInsetsSides.Bottom)
            .union(WindowInsets.ime),
        snackbarHost = { if (!detailOpen) FolioSnackbarHost(snackbarHostState) },
        bottomBar = {
            if (!detailOpen && !showSettings && !showCustomize) {
                FloatingBottomBar(
                    tabs = bottomBarConfig.visibleTabs,
                    selected = destination.toTab(),
                    onSelect = { destination = it.toDestination() },
                    dockFollowTheme = appearance.dockFollowTheme,
                    onDoubleTap = { tab ->
                        when (bottomBarConfig.doubleTapAction(tab)) {
                            BottomBarDoubleTapAction.OpenVideosChannels -> {
                                destination = Destination.Videos
                                openVideosChannelsSheet = true
                            }
                            BottomBarDoubleTapAction.OpenRssFeeds -> {
                                destination = Destination.Rss
                                openRssFeedsSheet = true
                            }
                            BottomBarDoubleTapAction.OpenCustomize -> {
                                showCustomize = true
                            }
                            BottomBarDoubleTapAction.None -> Unit
                        }
                    },
                    onLongPress = { tab ->
                        when (bottomBarConfig.longPressAction(tab)) {
                            BottomBarLongPressAction.ConfirmMarkVideosRead ->
                                requestBulkMarkRead(MainTab.Videos, unreadVideoIdsForBulkRead())
                            BottomBarLongPressAction.ConfirmMarkRssRead ->
                                requestBulkMarkRead(MainTab.Rss, unreadArticleIdsForBulkRead())
                            BottomBarLongPressAction.None -> Unit
                        }
                    },
                )
            }
        },
    ) { innerPadding ->
        Box(modifier = Modifier.fillMaxSize().padding(innerPadding)) {
            when {
                showCustomize -> BottomBarCustomizeScreen(
                    config = bottomBarConfig,
                    onConfigChange = ::updateBottomBarConfig,
                    onBack = { showCustomize = false },
                )
                showSettings -> SettingsScreen(
                    repository = repository,
                    versionLabel = versionLabel,
                    syncUpdatedAt = syncUpdatedAt,
                    onPickFolder = onPickFolder,
                    onRecreate = onRecreate,
                    onOpenCustomizeBottomBar = { showCustomize = true },
                    onBack = { closeSettings() },
                    appearance = appearance,
                    onAppearanceChanged = onAppearanceChanged,
                    youTubeRefreshing = youTubeRefreshing,
                    onYouTubeApiKeyChanged = { scope.launch { refreshYouTube() } },
                    onAiSettingsChanged = { updated ->
                        val prevHash = AiReadingDefaults.translationPromptHash(aiSettings.translationPrompt)
                        val nextHash = AiReadingDefaults.translationPromptHash(updated.translationPrompt)
                        val providerChanged = updated.provider != aiSettings.provider ||
                            updated.apiKeyFor() != aiSettings.apiKeyFor()
                        aiSettings = updated
                        if (prevHash != nextHash || providerChanged) {
                            translatedTitles = emptyMap()
                            titleTranslationFailed.clear()
                        }
                    },
                )
                else -> RetainedWorkspaceHost(
                    current = destination,
                    modifier = Modifier.fillMaxSize(),
                ) { target ->
                    val state = workspaceState(target)
                    when (target) {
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
                        onRefresh = {
                            scope.launch {
                                reload()
                                refreshYouTube()
                            }
                        },
                        onQueryChange = { videoQuery = it },
                        onUnreadOnlyChange = { videoUnreadOnly = it },
                        onClearFilters = { videoQuery = ""; videoUnreadOnly = false },
                        onOpenSettings = { showSettings = true },
                        onMarkAllRead = {
                            requestBulkMarkRead(MainTab.Videos, unreadVideoIdsForBulkRead())
                        },
                        channelHistory = { channelId -> channelHistoryUi(channelId) },
                        onLoadHistory = { channelId -> loadChannelHistory(channelId) },
                        refreshing = youTubeRefreshing,
                        openChannelsSheetRequest = openVideosChannelsSheet,
                        onChannelsSheetRequestHandled = { openVideosChannelsSheet = false },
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
                        onOpenSettings = { showSettings = true },
                        translatedTitles = if (aiSettings.autoTranslateTitles && aiSettings.isConfigured()) {
                            translatedTitles
                        } else {
                            emptyMap()
                        },
                        onRequestTitleTranslations = { titles -> requestTitleTranslations(titles) },
                        openFeedsSheetRequest = openRssFeedsSheet,
                        onFeedsSheetRequestHandled = { openRssFeedsSheet = false },
                    )
                    Destination.ReadLater -> ReadLaterScreen(
                        state = state,
                        items = liveReadLaterItems,
                        highlightsByItem = readLaterHighlightsByItem,
                        cachedItemIds = cachedReadLaterIds,
                        query = readLaterQuery,
                        onQueryChange = { readLaterQuery = it },
                        onOpenItem = { id -> openReadLaterItem(id) },
                        onToggleStar = { item, starred -> setReadLaterStar(item, starred) },
                        onDeleteItem = { item -> deleteReadLaterItem(item) },
                        onAddLink = { rawUrl -> addReadLaterLink(rawUrl) },
                        onImportFile = { readLaterImportLauncher.launch(arrayOf("*/*")) },
                        onRefresh = {
                            scope.launch {
                                reload()
                                fetchMissingReadLaterBodies(snapshot?.readLaterItems.orEmpty())
                            }
                        },
                        onChooseFolder = onPickFolder,
                        onOpenSettings = { showSettings = true },
                        refreshing = readLaterRefreshing,
                        thumbnailsByItem = readLaterExtractions
                            .mapValues { it.value.leadImageUrl }
                            .filterValues { it.isNotBlank() },
                        translatedTitles = if (aiSettings.autoTranslateTitles && aiSettings.isConfigured()) {
                            translatedTitles
                        } else {
                            emptyMap()
                        },
                        onRequestTitleTranslations = { titles -> requestTitleTranslations(titles) },
                        confirmDeleteEnabled = bottomBarConfig.confirmSwipeDelete,
                        onConfirmDeleteChange = { enabled ->
                            updateBottomBarConfig(bottomBarConfig.copy(confirmSwipeDelete = enabled))
                        },
                    )
                    Destination.WeRead -> WereadScreen(
                        repository = wereadRepository,
                        onOpenSettings = { showSettings = true },
                    )
                    }
                }
            }
        }
    }
    }

    pendingBulkMarkRead?.let { target ->
        BulkMarkReadSheet(
            target = target,
            onDismiss = { pendingBulkMarkRead = null },
            onConfirm = {
                val isVideos = target.tab == MainTab.Videos
                pendingBulkMarkRead = null
                if (isVideos) markVideosRead(target.ids) else markArticlesRead(target.ids)
            },
        )
    }

    val detailReduceMotion = LocalReduceMotion.current
    val detailMotionScale = LocalMotionScale.current
    androidx.compose.animation.AnimatedVisibility(
        visible = detailOpen,
        enter = androidx.compose.animation.fadeIn(
            androidx.compose.animation.core.tween(
                durationMillis = com.simon.youtubereader.ui.folioScaledDurationMs(
                    com.simon.youtubereader.ui.FolioPageInDurationMs,
                    detailMotionScale,
                    detailReduceMotion,
                ),
            ),
        ) + androidx.compose.animation.slideInHorizontally(
            initialOffsetX = { fullWidth -> if (detailReduceMotion) 0 else fullWidth / 4 },
            animationSpec = androidx.compose.animation.core.tween(
                durationMillis = com.simon.youtubereader.ui.folioScaledDurationMs(
                    com.simon.youtubereader.ui.FolioPageInDurationMs,
                    detailMotionScale,
                    detailReduceMotion,
                ),
                easing = com.simon.youtubereader.ui.FolioSpatialDecelEasing,
            ),
        ),
        exit = androidx.compose.animation.fadeOut(
            com.simon.youtubereader.ui.folioPageExitSpec(detailMotionScale, detailReduceMotion),
        ) + androidx.compose.animation.slideOutHorizontally(
            targetOffsetX = { fullWidth -> if (detailReduceMotion) 0 else fullWidth / 4 },
            animationSpec = com.simon.youtubereader.ui.folioPageExitSpec(detailMotionScale, detailReduceMotion),
        ),
    ) {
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
                .lockDuringTransition(backProgress > 0f)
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
                val openReadLaterItem = currentSnapshot.readLaterItems
                    .firstOrNull { it.id == detailReadLaterId }

                LaunchedEffect(currentSnapshot, detailVideoId, detailArticleId, detailReadLaterId) {
                    if (detailVideoId != null && openVideo == null) closeArticle()
                    if (detailArticleId != null && openArticle == null) closeArticle()
                    if (detailReadLaterId != null && openReadLaterItem == null) closeArticle()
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
                        aiSettings = aiSettings,
                        aiClient = aiClient,
                        aiCache = aiCacheStore,
                        translatedTitle = translatedTitles[openArticle.title].orEmpty(),
                        onRequestTitleTranslation = { title -> requestTitleTranslations(listOf(title)) },
                        highlights = liveReadLaterHighlights.filter { it.itemId == openArticle.id },
                        onSaveHighlight = { ranges, quote, color, note ->
                            scope.launch {
                                val res = repository.saveReadLaterHighlight(
                                    itemId = openArticle.id,
                                    ranges = ranges,
                                    quote = quote,
                                    color = color,
                                )
                                val saved = res.getOrNull()
                                if (saved != null) {
                                    if (note.isNotBlank()) readLaterRepository.saveLocalNote(saved.id, note)
                                    reload()
                                    snackbarHostState.showSnackbar(resources.getString(R.string.highlight_saved))
                                } else {
                                    snackbarHostState.showSnackbar(saveErrorLabel)
                                }
                            }
                        },
                        onUpdateHighlight = { hl, note, color ->
                            scope.launch {
                                var ok = true
                                if (color != hl.color) {
                                    val res = repository.updateReadLaterHighlightColor(hl.copy(note = ""), color)
                                    ok = res.isSuccess
                                }
                                readLaterRepository.saveLocalNote(hl.id, note)
                                reload()
                                if (!ok) snackbarHostState.showSnackbar(saveErrorLabel)
                            }
                        },
                        onDeleteHighlight = { hl ->
                            scope.launch {
                                val res = repository.deleteReadLaterHighlight(hl.copy(note = ""))
                                readLaterRepository.saveLocalNote(hl.id, "")
                                if (res.isSuccess) {
                                    reload()
                                    snackbarHostState.showSnackbar(resources.getString(R.string.highlight_removed))
                                } else {
                                    snackbarHostState.showSnackbar(saveErrorLabel)
                                }
                            }
                        },
                        isSavedInReadLater = run {
                            val canonical = RssIdentity.canonicalUrl(openArticle.link)
                            if (canonical.isEmpty()) false else {
                                val rec = currentSnapshot.readLaterItemRecords.firstOrNull {
                                    it.id == ReadLaterIdentity.itemId(canonical)
                                }
                                rec != null && !rec.deleted
                            }
                        },
                        onSaveToReadLater = {
                            scope.launch {
                                val canonical = RssIdentity.canonicalUrl(openArticle.link)
                                val existing = if (canonical.isEmpty()) null else {
                                    currentSnapshot.readLaterItemRecords.firstOrNull {
                                        it.id == ReadLaterIdentity.itemId(canonical)
                                    }
                                }
                                val res = repository.sendArticleToReadLater(openArticle, existing)
                                if (res.isSuccess) {
                                    reload()
                                    snackbarHostState.showSnackbar(
                                        resources.getString(R.string.read_later_link_added),
                                    )
                                } else {
                                    snackbarHostState.showSnackbar(saveErrorLabel)
                                }
                            }
                        },
                    )
                } else if (openReadLaterItem != null) {
                    val extraction = readLaterExtractions[openReadLaterItem.id]
                    val readLaterArticle = ReadLaterRepository.toArticleItem(openReadLaterItem, extraction)
                    val fetching = openReadLaterItem.id in readLaterFetchingIds
                    val hlForItem = liveReadLaterHighlights.filter { it.itemId == openReadLaterItem.id }
                    val readLaterPhase = when {
                        fetching -> FullTextFetchPhase.FETCHING
                        extraction?.errorKind?.isNotBlank() == true -> FullTextFetchPhase.FAILED
                        else -> FullTextFetchPhase.SETTLED
                    }
                    ArticleDetailScreen(
                        article = readLaterArticle,
                        isRead = false,
                        isStarred = openReadLaterItem.starred,
                        snackbarHostState = snackbarHostState,
                        onBack = { closeArticle() },
                        onMarkRead = {},
                        onStar = { starred -> setReadLaterStar(openReadLaterItem, starred) },
                        onFetchFullText = {
                            scope.launch { fetchReadLaterItem(openReadLaterItem, force = true) }
                        },
                        fullTextPhase = readLaterPhase,
                        aiSettings = aiSettings,
                        aiClient = aiClient,
                        aiCache = aiCacheStore,
                        translatedTitle = translatedTitles[openReadLaterItem.title].orEmpty(),
                        onRequestTitleTranslation = { title -> requestTitleTranslations(listOf(title)) },
                        isReadLater = true,
                        onDeleteReadLater = { deleteReadLaterItem(openReadLaterItem) },
                        highlights = hlForItem,
                        onSaveHighlight = { ranges, quote, color, note ->
                            scope.launch {
                                val res = repository.saveReadLaterHighlight(
                                    itemId = openReadLaterItem.id,
                                    ranges = ranges,
                                    quote = quote,
                                    color = color,
                                )
                                val saved = res.getOrNull()
                                if (saved != null) {
                                    if (note.isNotBlank()) readLaterRepository.saveLocalNote(saved.id, note)
                                    reload()
                                    snackbarHostState.showSnackbar(resources.getString(R.string.highlight_saved))
                                } else {
                                    snackbarHostState.showSnackbar(saveErrorLabel)
                                }
                            }
                        },
                        onUpdateHighlight = { hl, note, color ->
                            scope.launch {
                                var ok = true
                                if (color != hl.color) {
                                    val res = repository.updateReadLaterHighlightColor(hl.copy(note = ""), color)
                                    ok = res.isSuccess
                                }
                                readLaterRepository.saveLocalNote(hl.id, note)
                                reload()
                                if (!ok) snackbarHostState.showSnackbar(saveErrorLabel)
                            }
                        },
                        onDeleteHighlight = { hl ->
                            scope.launch {
                                val res = repository.deleteReadLaterHighlight(hl.copy(note = ""))
                                readLaterRepository.saveLocalNote(hl.id, "")
                                if (res.isSuccess) {
                                    reload()
                                    snackbarHostState.showSnackbar(resources.getString(R.string.highlight_removed))
                                } else {
                                    snackbarHostState.showSnackbar(saveErrorLabel)
                                }
                            }
                        },
                    )
                }
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun BulkMarkReadSheet(
    target: PendingBulkMarkRead,
    onDismiss: () -> Unit,
    onConfirm: () -> Unit,
) {
    val isVideos = target.tab == MainTab.Videos
    androidx.compose.material3.ModalBottomSheet(onDismissRequest = onDismiss) {
        androidx.compose.foundation.layout.Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 24.dp)
                .padding(bottom = 28.dp),
            horizontalAlignment = androidx.compose.ui.Alignment.CenterHorizontally,
            verticalArrangement = androidx.compose.foundation.layout.Arrangement.spacedBy(12.dp),
        ) {
            androidx.compose.material3.Surface(
                shape = androidx.compose.foundation.shape.CircleShape,
                color = MaterialTheme.colorScheme.primaryContainer,
                modifier = Modifier.size(52.dp),
            ) {
                Box(contentAlignment = androidx.compose.ui.Alignment.Center) {
                    androidx.compose.material3.Icon(
                        Icons.Filled.DoneAll,
                        contentDescription = null,
                        tint = MaterialTheme.colorScheme.onPrimaryContainer,
                        modifier = Modifier.size(26.dp),
                    )
                }
            }
            Text(
                text = stringResource(
                    if (isVideos) R.string.mark_all_videos_read_confirm_title
                    else R.string.mark_all_articles_read_confirm_title,
                ),
                style = MaterialTheme.typography.titleMedium,
                fontWeight = androidx.compose.ui.text.font.FontWeight.SemiBold,
            )
            Text(
                text = pluralStringResource(
                    if (isVideos) R.plurals.mark_all_videos_read_confirm_body
                    else R.plurals.mark_all_articles_read_confirm_body,
                    target.ids.size,
                    target.ids.size,
                ),
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                textAlign = androidx.compose.ui.text.style.TextAlign.Center,
            )
            Spacer(Modifier.height(4.dp))
            androidx.compose.foundation.layout.Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = androidx.compose.foundation.layout.Arrangement.spacedBy(12.dp),
            ) {
                androidx.compose.material3.OutlinedButton(
                    onClick = onDismiss,
                    shape = androidx.compose.foundation.shape.CircleShape,
                    modifier = Modifier.weight(1f).height(48.dp),
                ) {
                    Text(stringResource(R.string.action_cancel))
                }
                androidx.compose.material3.Button(
                    onClick = onConfirm,
                    shape = androidx.compose.foundation.shape.CircleShape,
                    modifier = Modifier.weight(1f).height(48.dp),
                ) {
                    Text(stringResource(R.string.action_confirm))
                }
            }
        }
    }
}
