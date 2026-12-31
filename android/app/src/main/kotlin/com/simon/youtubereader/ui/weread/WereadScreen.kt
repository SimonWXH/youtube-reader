package com.simon.youtubereader.ui.weread

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.MenuBook
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.FormatSize
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.Tune
import androidx.compose.material.icons.filled.Visibility
import androidx.compose.material.icons.filled.VisibilityOff
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.simon.youtubereader.R
import com.simon.youtubereader.ui.WorkspaceBackHandler
import com.simon.youtubereader.data.QuickShelveUndo
import com.simon.youtubereader.data.ReadingAppearanceStore
import com.simon.youtubereader.data.ReadingFontStore
import com.simon.youtubereader.data.WereadErrorKind
import com.simon.youtubereader.data.WereadLocalLogic
import com.simon.youtubereader.data.WereadLocalPrefsStore
import com.simon.youtubereader.data.WereadPopularResult
import com.simon.youtubereader.data.WereadRepository
import com.simon.youtubereader.data.WereadSyncResult
import com.simon.youtubereader.ui.FolioAcceleratedExitEasing
import com.simon.youtubereader.ui.FolioDrawerEasing
import com.simon.youtubereader.ui.FolioEaseOutEasing
import com.simon.youtubereader.ui.FolioFastDurationMs
import com.simon.youtubereader.ui.FolioMicroDurationMs
import com.simon.youtubereader.ui.FolioPageExitDurationMs
import com.simon.youtubereader.ui.FolioPageInDurationMs
import com.simon.youtubereader.ui.FolioReduceMotionDetailFadeMs
import com.simon.youtubereader.ui.LocalMotionScale
import com.simon.youtubereader.ui.LocalReduceMotion
import com.simon.youtubereader.ui.ReadingAppearanceSheet
import com.simon.youtubereader.ui.StatePane
import com.simon.youtubereader.ui.folioFocusRing
import com.simon.youtubereader.ui.folioScaledDurationMs
import com.simon.youtubereader.ui.pressFeedback
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

private const val TAB_TODAY = "today"
private const val TAB_REVIEW = "review"
private const val TAB_SHELF = "shelf"
private const val TAB_STATS = "stats"
private const val AUTO_SYNC_MS = 15L * 60L * 1000L
private const val LOGIN_TAB_PAIR = "pair"
private const val LOGIN_TAB_MANUAL = "manual"

private data class WereadNotice(val message: String, val isError: Boolean)

/**
 * The WeRead destination: four tabs (Today, Review, Shelf with book detail,
 * Stats) on the approved 390x844 M3E layout, with web-cookie login and local
 * caching. The cookie is only held in memory while typing and never placed in
 * saved instance state.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun WereadScreen(
    repository: WereadRepository,
    onOpenSettings: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val localPrefsStore = remember { WereadLocalPrefsStore(context) }
    val appearanceStore = remember { ReadingAppearanceStore(context) }
    val fontStore = remember { ReadingFontStore(context) }

    var uiState by remember { mutableStateOf(localPrefsStore.load()) }
    var readingTheme by remember { mutableStateOf(appearanceStore.loadTheme()) }
    var readingFontSizeSp by remember { mutableStateOf(appearanceStore.loadFontSizeSp()) }
    var selectedFontId by remember { mutableStateOf(fontStore.selectedId()) }
    val importedFonts = remember { fontStore.importedFonts() }
    val selectedFont = remember(selectedFontId, importedFonts) {
        importedFonts.firstOrNull { it.id == selectedFontId }
    }

    var showShelvesSheet by remember { mutableStateOf(false) }
    var showListsSheet by remember { mutableStateOf(false) }
    var listsTargetBookId by remember { mutableStateOf<String?>(null) }
    var showMetricsSheet by remember { mutableStateOf(false) }
    var showAppearanceSheet by remember { mutableStateOf(false) }
    var showQuickShelve by remember { mutableStateOf(false) }
    var quickShelveUndo by remember { mutableStateOf<QuickShelveUndo?>(null) }

    fun updateUiState(next: com.simon.youtubereader.data.WereadUiState) {
        uiState = next
        localPrefsStore.save(next)
    }

    var snapshot by remember { mutableStateOf(repository.loadSnapshot()) }
    var syncing by remember { mutableStateOf(false) }
    var notice by remember { mutableStateOf<WereadNotice?>(null) }
    var showLogin by rememberSaveable { mutableStateOf(false) }
    // Each time the login sheet opens it starts on "Pair from Mac".
    var loginTab by rememberSaveable(showLogin) { mutableStateOf(LOGIN_TAB_PAIR) }
    var cookieInput by remember { mutableStateOf("") }
    var showCookie by remember { mutableStateOf(false) }
    var loginError by remember { mutableStateOf<WereadErrorKind?>(null) }
    var tab by rememberSaveable { mutableStateOf(TAB_TODAY) }
    var detailBookId by rememberSaveable { mutableStateOf<String?>(null) }
    var popularLoadingFor by remember { mutableStateOf<String?>(null) }
    var popularError by remember { mutableStateOf<WereadErrorKind?>(null) }

    val syncDoneLabel = stringResource(R.string.weread_sync_done)
    val errorInvalidLabel = stringResource(R.string.weread_error_cookie_invalid)
    val errorMissingLabel = stringResource(R.string.weread_error_cookie_missing)
    val errorExpiredLabel = stringResource(R.string.weread_error_cookie_expired)
    val errorNetworkLabel = stringResource(R.string.weread_error_network)
    val errorServerLabel = stringResource(R.string.weread_error_server)
    val tabLabels = listOf(
        TAB_TODAY to stringResource(R.string.weread_tab_today),
        TAB_REVIEW to stringResource(R.string.weread_tab_review),
        TAB_SHELF to stringResource(R.string.weread_tab_shelf),
        TAB_STATS to stringResource(R.string.weread_tab_stats),
    )

    fun messageFor(kind: WereadErrorKind): String = when (kind) {
        WereadErrorKind.INVALID_COOKIE -> errorInvalidLabel
        WereadErrorKind.COOKIE_MISSING -> errorMissingLabel
        WereadErrorKind.COOKIE_EXPIRED -> errorExpiredLabel
        WereadErrorKind.NETWORK -> errorNetworkLabel
        WereadErrorKind.SERVER -> errorServerLabel
    }

    fun syncNow(login: Boolean, rawCookie: String? = null, targetBookId: String? = null) {
        if (syncing) return
        if (login && WereadRepository.sanitizeCookie(rawCookie.orEmpty()) == null) {
            loginError = WereadErrorKind.INVALID_COOKIE
            return
        }
        syncing = true
        loginError = null
        notice = null
        scope.launch {
            val result = withContext(Dispatchers.IO) {
                when {
                    login -> repository.syncWithCookie(rawCookie.orEmpty())
                    !targetBookId.isNullOrBlank() -> repository.syncSavedBook(targetBookId)
                    else -> repository.syncSaved()
                }
            }
            syncing = false
            snapshot = repository.loadSnapshot()
            when (result) {
                is WereadSyncResult.Success -> {
                    showLogin = false
                    cookieInput = ""
                    showCookie = false
                    loginError = null
                    notice = WereadNotice(syncDoneLabel, isError = false)
                    popularError = null
                }
                is WereadSyncResult.Failure -> {
                    if (login) {
                        loginError = result.error
                    } else {
                        notice = WereadNotice(messageFor(result.error), isError = true)
                        if (result.error == WereadErrorKind.COOKIE_EXPIRED ||
                            result.error == WereadErrorKind.COOKIE_MISSING ||
                            result.error == WereadErrorKind.INVALID_COOKIE
                        ) {
                            showLogin = true
                            loginError = result.error
                            cookieInput = ""
                            showCookie = false
                        }
                    }
                }
            }
        }
    }

    fun loadPopular(bookId: String) {
        if (popularLoadingFor != null) return
        popularLoadingFor = bookId
        popularError = null
        scope.launch {
            val result = withContext(Dispatchers.IO) { repository.fetchPopular(bookId) }
            popularLoadingFor = null
            when (result) {
                is WereadPopularResult.Success -> {
                    snapshot = result.snapshot
                    popularError = null
                }
                is WereadPopularResult.Failure -> {
                    snapshot = repository.loadSnapshot()
                    popularError = result.error
                    if (result.error == WereadErrorKind.COOKIE_EXPIRED) {
                        showLogin = true
                        loginError = result.error
                        cookieInput = ""
                    }
                }
            }
        }
    }

    fun signOut() {
        snapshot = repository.signOut()
        showLogin = false
        loginError = null
        cookieInput = ""
        showCookie = false
        notice = null
        popularError = null
        detailBookId = null
    }

    LaunchedEffect(Unit) {
        snapshot = repository.loadSnapshot()
        if (snapshot.loggedIn &&
            (snapshot.lastSyncedAt == 0L || System.currentTimeMillis() - snapshot.lastSyncedAt > AUTO_SYNC_MS)
        ) {
            syncNow(login = false)
        }
    }

    WorkspaceBackHandler(enabled = showLogin || (tab == TAB_SHELF && detailBookId != null)) {
        if (showLogin) {
            showLogin = false
            loginError = null
            cookieInput = ""
            showCookie = false
        } else {
            detailBookId = null
        }
    }

    val reduceMotion = LocalReduceMotion.current
    val motionScale = LocalMotionScale.current
    val topBarScroll = com.simon.youtubereader.ui.rememberFolioTopBarScrollState()
    Column(modifier = modifier.fillMaxSize()) {
        com.simon.youtubereader.ui.FolioCollapsibleTopChrome(
            scrollState = topBarScroll,
            topBar = {
                TopAppBar(
                    title = {
                        Text(
                            text = stringResource(R.string.title_weread),
                            style = MaterialTheme.typography.titleLarge,
                            fontWeight = FontWeight.SemiBold,
                        )
                    },
                    actions = {
                        IconButton(
                            onClick = {
                                if (snapshot.loggedIn || repository.hasSavedCookie()) {
                                    syncNow(login = false)
                                } else {
                                    loginError = null
                                    showLogin = true
                                }
                            },
                            enabled = !syncing,
                            modifier = Modifier.folioFocusRing(RoundedCornerShape(percent = 50)),
                        ) {
                            if (syncing) {
                                CircularProgressIndicator(modifier = Modifier.size(20.dp), strokeWidth = 2.dp)
                            } else {
                                Icon(Icons.Filled.Refresh, stringResource(R.string.weread_sync))
                            }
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
                AnimatedVisibility(
                    visible = !showLogin,
                    enter = if (reduceMotion) {
                        fadeIn(tween(durationMillis = FolioReduceMotionDetailFadeMs, easing = LinearEasing))
                    } else {
                        fadeIn(tween(durationMillis = 160, easing = FolioEaseOutEasing)) +
                            expandVertically(
                                animationSpec = tween(durationMillis = 200, easing = FolioEaseOutEasing),
                                expandFrom = Alignment.Top,
                            )
                    },
                    exit = if (reduceMotion) {
                        fadeOut(tween(durationMillis = FolioReduceMotionDetailFadeMs, easing = LinearEasing))
                    } else {
                        fadeOut(tween(durationMillis = 140, easing = FolioEaseOutEasing)) +
                            shrinkVertically(
                                animationSpec = tween(durationMillis = 200, easing = FolioEaseOutEasing),
                                shrinkTowards = Alignment.Top,
                            )
                    },
                ) {
                    Column(modifier = Modifier.fillMaxWidth()) {
                        com.simon.youtubereader.ui.FolioRefreshProgressBar(visible = syncing)
                        WereadSegmentedTabs(
                            tabs = tabLabels,
                            selectedKey = tab,
                            onSelect = { selected ->
                                topBarScroll.reset()
                                tab = selected
                                if (selected != TAB_SHELF) detailBookId = null
                            },
                        )
                    }
                }
            },
        )

        AnimatedContent(
            targetState = showLogin,
            transitionSpec = {
                if (reduceMotion) {
                    fadeIn(tween(durationMillis = FolioReduceMotionDetailFadeMs, easing = LinearEasing)) togetherWith
                        fadeOut(tween(durationMillis = FolioReduceMotionDetailFadeMs, easing = LinearEasing))
                } else {
                    val enterTransform = folioScaledDurationMs(FolioPageInDurationMs, motionScale, reduceMotion = false)
                    val exitTransform = folioScaledDurationMs(FolioPageExitDurationMs, motionScale, reduceMotion = false)
                    val enterFade = folioScaledDurationMs(FolioFastDurationMs, motionScale, reduceMotion = false)
                    val exitFade = folioScaledDurationMs(FolioMicroDurationMs, motionScale, reduceMotion = false)
                    (fadeIn(tween(durationMillis = enterFade, easing = LinearEasing)) +
                        slideInVertically(
                            animationSpec = tween(durationMillis = enterTransform, easing = FolioDrawerEasing),
                            initialOffsetY = { height -> height / 8 },
                        ) +
                        scaleIn(
                            animationSpec = tween(durationMillis = enterTransform, easing = FolioDrawerEasing),
                            initialScale = 0.96f,
                        )) togetherWith
                        (fadeOut(tween(durationMillis = exitFade, easing = FolioAcceleratedExitEasing)) +
                            slideOutVertically(
                                animationSpec = tween(durationMillis = exitTransform, easing = FolioAcceleratedExitEasing),
                                targetOffsetY = { height -> height / 8 },
                            ) +
                            scaleOut(
                                animationSpec = tween(durationMillis = exitTransform, easing = FolioAcceleratedExitEasing),
                                targetScale = 0.96f,
                            ))
                }
            },
            label = "weread-login-transition",
            modifier = Modifier.fillMaxSize(),
        ) { loginVisible ->
            if (loginVisible) {
                Column(modifier = Modifier.fillMaxSize()) {
                    com.simon.youtubereader.ui.FolioRefreshProgressBar(visible = syncing)
                    WereadLoginPanel(
                        repository = repository,
                        loggedIn = snapshot.loggedIn,
                        syncing = syncing,
                        loginTab = loginTab,
                        onLoginTabChange = { loginTab = it },
                        onPairBusyChange = { syncing = it },
                        onPairSynced = { result ->
                            snapshot = result.snapshot
                            notice = WereadNotice(syncDoneLabel, isError = false)
                            popularError = null
                            loginError = null
                            cookieInput = ""
                            showCookie = false
                        },
                        onPairDone = {
                            showLogin = false
                        },
                        cookieInput = cookieInput,
                        onCookieChange = {
                            cookieInput = it
                            if (loginError == WereadErrorKind.INVALID_COOKIE) loginError = null
                        },
                        showCookie = showCookie,
                        onToggleShowCookie = { showCookie = !showCookie },
                        errorMessage = loginError?.let(::messageFor),
                        onCancel = {
                            showLogin = false
                            loginError = null
                            cookieInput = ""
                            showCookie = false
                        },
                        onSubmit = { syncNow(login = true, rawCookie = cookieInput) },
                        onSignOut = { signOut() },
                    )
                }
            } else {
                Column(modifier = Modifier.fillMaxSize()) {
                    notice?.takeIf { it.isError }?.let { current ->
                        WereadNoticeBanner(
                            notice = current,
                            canRelogin = snapshot.loggedIn,
                            onRelogin = {
                                loginError = null
                                cookieInput = ""
                                showLogin = true
                            },
                            onDismiss = { notice = null },
                        )
                    }
                    LaunchedEffect(notice) {
                        val current = notice
                        if (current != null && !current.isError) {
                            kotlinx.coroutines.delay(2200L)
                            if (notice == current) notice = null
                        }
                    }
                    Box(
                        modifier = Modifier
                            .fillMaxSize()
                            .nestedScroll(topBarScroll.nestedScrollConnection),
                    ) {
                        val showEmpty = snapshot.books.isEmpty() && (tab == TAB_TODAY || tab == TAB_SHELF)
                        if (showEmpty) {
                            StatePane(
                                icon = {
                                    Icon(
                                        Icons.AutoMirrored.Outlined.MenuBook,
                                        contentDescription = null,
                                        modifier = Modifier.size(32.dp),
                                    )
                                },
                                title = stringResource(R.string.weread_empty_title),
                                body = stringResource(R.string.weread_empty_body),
                                primaryLabel = if (snapshot.loggedIn) {
                                    stringResource(R.string.weread_sync)
                                } else {
                                    stringResource(R.string.weread_empty_btn)
                                },
                                onPrimary = {
                                    if (snapshot.loggedIn) {
                                        syncNow(login = false)
                                    } else {
                                        loginError = null
                                        showLogin = true
                                    }
                                },
                                modifier = Modifier.fillMaxSize(),
                            )
                        } else {
                            when (tab) {
                                TAB_REVIEW -> WereadReviewTab(snapshot = snapshot)
                                TAB_SHELF -> WereadShelfTab(
                                    snapshot = snapshot,
                                    syncing = syncing,
                                    uiState = uiState,
                                    readingTheme = readingTheme,
                                    readingFontSizeSp = readingFontSizeSp,
                                    selectedFont = selectedFont,
                                    detailBookId = detailBookId,
                                    popularLoadingFor = popularLoadingFor,
                                    popularError = popularError,
                                    onOpenDetail = { id -> detailBookId = id },
                                    onCloseDetail = { detailBookId = null },
                                    onSyncNotes = { bookId -> syncNow(login = false, targetBookId = bookId) },
                                    onLoadPopular = { id -> loadPopular(id) },
                                    onOpenShelvesVisibility = { showShelvesSheet = true },
                                    onOpenListsForBook = { bookId ->
                                        listsTargetBookId = bookId
                                        showListsSheet = true
                                    },
                                    onOpenNewList = {
                                        listsTargetBookId = null
                                        showListsSheet = true
                                    },
                                    onDeleteList = { listId ->
                                        updateUiState(WereadLocalLogic.deleteList(uiState, listId))
                                    },
                                    onOpenQuickShelve = { showQuickShelve = true },
                                    onOpenAppearance = { showAppearanceSheet = true },
                                    onAddLocalNote = { bookId, content ->
                                        scope.launch {
                                            snapshot = withContext(Dispatchers.IO) {
                                                repository.addLocalNote(bookId, content)
                                            }
                                        }
                                    },
                                    onDeleteLocalNote = { id ->
                                        scope.launch {
                                            snapshot = withContext(Dispatchers.IO) {
                                                repository.deleteLocalNote(id)
                                            }
                                        }
                                    },
                                )
                                TAB_STATS -> WereadStatsTab(
                                    snapshot = snapshot,
                                    metricToggles = uiState.metrics,
                                )
                                else -> WereadTodayTab(
                                    snapshot = snapshot,
                                    metricToggles = uiState.metrics,
                                    onOpenBook = { bookId ->
                                        detailBookId = bookId
                                        tab = TAB_SHELF
                                    },
                                )
                            }
                        }
                    }
                }
            }
        }
    }

    if (showShelvesSheet) {
        WereadShelfVisibilitySheet(
            visibleShelves = uiState.visibleShelves,
            onToggle = { status ->
                updateUiState(WereadLocalLogic.toggleShelfVisibility(uiState, status))
            },
            onDismiss = { showShelvesSheet = false },
        )
    }

    if (showListsSheet) {
        WereadListsSheet(
            lists = uiState.customLists,
            targetBookId = listsTargetBookId,
            onToggleBookInList = { listId, bookId ->
                updateUiState(WereadLocalLogic.toggleBookInList(uiState, listId, bookId))
            },
            onCreateList = { name, initialBookId ->
                updateUiState(WereadLocalLogic.createList(uiState, name, initialBookId))
            },
            onDismiss = { showListsSheet = false },
        )
    }

    if (showMetricsSheet) {
        WereadMetricsSheet(
            toggles = uiState.metrics,
            onUpdate = { next -> updateUiState(uiState.copy(metrics = next)) },
            onDismiss = { showMetricsSheet = false },
        )
    }

    if (showAppearanceSheet) {
        ReadingAppearanceSheet(
            theme = readingTheme,
            onThemeChange = {
                readingTheme = it
                appearanceStore.saveTheme(it)
            },
            fontSizeSp = readingFontSizeSp,
            onFontSizeChange = {
                readingFontSizeSp = it
                appearanceStore.saveFontSizeSp(it)
            },
            importedFonts = importedFonts,
            selectedFontId = selectedFontId,
            onSelectFont = { id ->
                selectedFontId = id
                fontStore.setSelected(id)
            },
            onDismiss = { showAppearanceSheet = false },
        )
    }

    if (showQuickShelve) {
        WereadQuickShelveOverlay(
            books = snapshot.books,
            startIndex = 0,
            lastUndo = quickShelveUndo,
            onAssign = { bookId, status ->
                val (next, undo) = WereadLocalLogic.quickShelveAssign(uiState, bookId, status)
                quickShelveUndo = undo
                updateUiState(next)
            },
            onRemoveOverride = { bookId ->
                val (next, undo) = WereadLocalLogic.quickShelveRemoveOverride(uiState, bookId)
                if (undo != null) quickShelveUndo = undo
                updateUiState(next)
            },
            onUndo = {
                val undo = quickShelveUndo ?: return@WereadQuickShelveOverlay
                updateUiState(WereadLocalLogic.quickShelveUndo(uiState, undo))
                quickShelveUndo = null
            },
            onClose = { showQuickShelve = false },
        )
    }
}

@Composable
private fun WereadNoticeBanner(
    notice: WereadNotice,
    canRelogin: Boolean,
    onRelogin: () -> Unit,
    onDismiss: () -> Unit,
) {
    val container = if (notice.isError) {
        MaterialTheme.colorScheme.errorContainer
    } else {
        MaterialTheme.colorScheme.secondaryContainer
    }
    val content = if (notice.isError) {
        MaterialTheme.colorScheme.onErrorContainer
    } else {
        MaterialTheme.colorScheme.onSecondaryContainer
    }
    Surface(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 4.dp),
        shape = RoundedCornerShape(16.dp),
        color = container,
        contentColor = content,
    ) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(start = 12.dp, end = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = notice.message,
                style = MaterialTheme.typography.bodySmall,
                modifier = Modifier.weight(1f).padding(vertical = 8.dp),
                maxLines = 3,
                overflow = TextOverflow.Ellipsis,
            )
            if (canRelogin) {
                TextButton(onClick = onRelogin, modifier = Modifier.height(48.dp)) {
                    Text(
                        stringResource(R.string.weread_login_relogin),
                        style = MaterialTheme.typography.labelMedium,
                    )
                }
            }
            IconButton(onClick = onDismiss) {
                Icon(
                    Icons.Filled.Close,
                    contentDescription = stringResource(R.string.weread_dismiss),
                    modifier = Modifier.size(18.dp),
                )
            }
        }
    }
}

@Composable
private fun WereadLoginPanel(
    repository: WereadRepository,
    loggedIn: Boolean,
    syncing: Boolean,
    loginTab: String,
    onLoginTabChange: (String) -> Unit,
    onPairBusyChange: (Boolean) -> Unit,
    onPairSynced: (WereadSyncResult.Success) -> Unit,
    onPairDone: () -> Unit,
    cookieInput: String,
    onCookieChange: (String) -> Unit,
    showCookie: Boolean,
    onToggleShowCookie: () -> Unit,
    errorMessage: String?,
    onCancel: () -> Unit,
    onSubmit: () -> Unit,
    onSignOut: () -> Unit,
) {
    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Surface(
            modifier = Modifier.fillMaxWidth(),
            shape = RoundedCornerShape(20.dp),
            color = MaterialTheme.colorScheme.surfaceContainerLow,
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        ) {
            Column(
                modifier = Modifier.padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = stringResource(R.string.weread_login_title),
                        style = MaterialTheme.typography.titleMedium,
                        fontWeight = FontWeight.SemiBold,
                        modifier = Modifier.weight(1f),
                    )
                    if (loggedIn) {
                        WereadBadge(
                            text = stringResource(R.string.weread_badge_logged_in),
                            container = MaterialTheme.colorScheme.secondaryContainer,
                            content = MaterialTheme.colorScheme.onSecondaryContainer,
                        )
                    }
                }
                if (loggedIn) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Text(
                            text = stringResource(R.string.weread_login_signed_in),
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        OutlinedButton(onClick = onSignOut, modifier = Modifier.height(48.dp)) {
                            Text(stringResource(R.string.weread_sign_out))
                        }
                    }
                }
                WereadLoginTabs(selectedKey = loginTab, onSelect = onLoginTabChange)
                if (loginTab == LOGIN_TAB_PAIR) {
                    WereadPairingPanel(
                        repository = repository,
                        onBusyChange = onPairBusyChange,
                        onSynced = onPairSynced,
                        onDone = onPairDone,
                        onSwitchToManual = { onLoginTabChange(LOGIN_TAB_MANUAL) },
                        onCancel = onCancel,
                    )
                } else {
                    Text(
                        text = stringResource(R.string.weread_login_help),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Text(
                        text = stringResource(R.string.weread_login_label),
                        style = MaterialTheme.typography.labelMedium,
                        fontWeight = FontWeight.SemiBold,
                    )
                    OutlinedTextField(
                        value = cookieInput,
                        onValueChange = onCookieChange,
                        placeholder = { Text("wr_skey=...; wr_vid=...") },
                        visualTransformation = if (showCookie) {
                            VisualTransformation.None
                        } else {
                            PasswordVisualTransformation()
                        },
                        trailingIcon = {
                            IconButton(onClick = onToggleShowCookie) {
                                Icon(
                                    imageVector = if (showCookie) Icons.Filled.VisibilityOff else Icons.Filled.Visibility,
                                    contentDescription = stringResource(
                                        if (showCookie) R.string.weread_login_hide else R.string.weread_login_show,
                                    ),
                                )
                            }
                        },
                        isError = errorMessage != null,
                        supportingText = errorMessage?.let { { Text(it) } },
                        minLines = 3,
                        maxLines = 5,
                        modifier = Modifier.fillMaxWidth(),
                    )
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.End),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        OutlinedButton(onClick = onCancel, modifier = Modifier.height(48.dp)) {
                            Text(stringResource(R.string.weread_login_cancel))
                        }
                        Button(
                            onClick = onSubmit,
                            enabled = cookieInput.isNotBlank() && !syncing,
                            modifier = Modifier.height(48.dp),
                        ) {
                            if (syncing) {
                                CircularProgressIndicator(
                                    modifier = Modifier.size(16.dp),
                                    strokeWidth = 2.dp,
                                    color = MaterialTheme.colorScheme.onPrimary,
                                )
                                Spacer(Modifier.width(8.dp))
                                Text(stringResource(R.string.weread_badge_syncing))
                            } else {
                                Text(stringResource(R.string.weread_login_submit))
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun WereadLoginTabs(selectedKey: String, onSelect: (String) -> Unit) {
    val tabs = listOf(
        LOGIN_TAB_PAIR to stringResource(R.string.weread_login_tab_pair),
        LOGIN_TAB_MANUAL to stringResource(R.string.weread_login_tab_manual),
    )
    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = CircleShape,
        color = MaterialTheme.colorScheme.surfaceContainer,
    ) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            tabs.forEach { (key, label) ->
                val selected = key == selectedKey
                val interactionSource = remember { MutableInteractionSource() }
                Box(
                    modifier = Modifier
                        .weight(1f)
                        .height(48.dp)
                        .pressFeedback(interactionSource)
                        .clip(CircleShape)
                        .background(
                            if (selected) MaterialTheme.colorScheme.primaryContainer else androidx.compose.ui.graphics.Color.Transparent,
                        )
                        .clickable(
                            interactionSource = interactionSource,
                            indication = null,
                            role = Role.Tab,
                            onClick = { onSelect(key) },
                        ),
                    contentAlignment = Alignment.Center,
                ) {
                    Text(
                        text = label,
                        style = MaterialTheme.typography.labelLarge,
                        color = if (selected) {
                            MaterialTheme.colorScheme.primary
                        } else {
                            MaterialTheme.colorScheme.onSurfaceVariant
                        },
                        fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                        maxLines = 1,
                    )
                }
            }
        }
    }
}
