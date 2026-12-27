package com.simon.youtubereader.ui.settings

import android.os.Build
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import com.simon.youtubereader.R
import com.simon.youtubereader.data.AiClient
import com.simon.youtubereader.data.AiProviderId
import com.simon.youtubereader.data.AiReadingDefaults
import com.simon.youtubereader.data.AiSettings
import com.simon.youtubereader.data.AiSettingsStore
import com.simon.youtubereader.data.AppearanceSettings
import com.simon.youtubereader.data.ReadingFontStore
import com.simon.youtubereader.data.SyncRepository
import com.simon.youtubereader.data.YouTubeKeyRefresh
import com.simon.youtubereader.data.YouTubeSettingsStore
import com.simon.youtubereader.data.YouTubeWorkScheduler
import com.simon.youtubereader.data.isDynamicColorSupported
import com.simon.youtubereader.ui.FolioAcceleratedExitEasing
import com.simon.youtubereader.ui.FolioPageExitDurationMs
import com.simon.youtubereader.ui.FolioPageInDurationMs
import com.simon.youtubereader.ui.FolioReduceMotionFadeDurationMs
import com.simon.youtubereader.ui.FolioSpatialDecelEasing
import com.simon.youtubereader.ui.LocalReduceMotion
import com.simon.youtubereader.ui.rememberAppHaptic
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * Two-layer Settings screen matching `folio-android-clean.html`:
 * Home (4 grouped sections) -> 7 independent full-screen subpages with
 * 320ms enter / 190ms exit asymmetric transitions.
 */
@Composable
fun SettingsScreen(
    repository: SyncRepository,
    versionLabel: String,
    onPickFolder: () -> Unit,
    onRecreate: () -> Unit,
    onOpenCustomizeBottomBar: () -> Unit,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
    appearance: AppearanceSettings = AppearanceSettings(),
    onAppearanceChanged: (AppearanceSettings) -> Unit = {},
    onAiSettingsChanged: (AiSettings) -> Unit = {},
    youTubeRefreshing: Boolean = false,
    onYouTubeApiKeyChanged: (String) -> Unit = {},
) {
    val context = LocalContext.current
    val haptic = rememberAppHaptic()
    val reduceMotion = LocalReduceMotion.current
    val dynamicSupported = isDynamicColorSupported(Build.VERSION.SDK_INT)

    var route by remember { mutableStateOf(SettingsRoute.Home) }

    val handleBack: () -> Unit = {
        if (route != SettingsRoute.Home) {
            route = SettingsRoute.Home
        } else {
            onBack()
        }
    }

    BackHandler(enabled = route != SettingsRoute.Home) {
        route = SettingsRoute.Home
    }

    val streamStore = remember(context) { YouTubeSettingsStore(context.applicationContext) }
    var streamSettings by remember { mutableStateOf(streamStore.load()) }
    var lastRefreshedKey by remember { mutableStateOf(streamSettings.apiKey.trim()) }
    val aiStore = remember(context) { AiSettingsStore(context.applicationContext) }
    var aiSettings by remember { mutableStateOf(aiStore.load()) }
    var showOpenCodeKey by remember { mutableStateOf(false) }
    var showDeepSeekKey by remember { mutableStateOf(false) }
    var promptDraft by remember {
        mutableStateOf(
            aiSettings.translationPrompt.trim().ifEmpty { AiReadingDefaults.DEFAULT_TRANSLATION_PROMPT },
        )
    }

    LaunchedEffect(streamSettings.apiKey) {
        val key = streamSettings.apiKey.trim()
        if (key.isBlank()) {
            lastRefreshedKey = ""
            return@LaunchedEffect
        }
        if (!YouTubeKeyRefresh.shouldRefresh(lastRefreshedKey, key)) return@LaunchedEffect
        delay(450L)
        if (YouTubeKeyRefresh.shouldRefresh(lastRefreshedKey, key)) {
            lastRefreshedKey = key
            onYouTubeApiKeyChanged(key)
        }
    }

    val language = repository.language
    val scope = rememberCoroutineScope()
    val fontStore = remember(context) { ReadingFontStore(context.applicationContext) }
    var importedFonts by remember { mutableStateOf(fontStore.importedFonts()) }
    var selectedFontId by remember { mutableStateOf(fontStore.selectedId()) }
    var fontImportStatus by remember { mutableStateOf<FontImportSummary?>(null) }
    var rememberedFolderLabel by remember { mutableStateOf(fontStore.rememberedFolderLabel()) }

    fun refreshImportedFonts() {
        importedFonts = fontStore.importedFonts()
        val current = selectedFontId
        if (current.isNotEmpty() && importedFonts.none { it.id == current }) {
            selectedFontId = ""
            fontStore.setSelected("")
        }
    }

    fun scanRememberedFolder() {
        scope.launch {
            val outcome = withContext(Dispatchers.IO) {
                val uri = fontStore.rememberedFolderUri()
                if (uri == null || !fontStore.hasRememberedFolderAccess(context.contentResolver)) {
                    null
                } else {
                    fontStore.importFolder(uri, context.contentResolver)
                }
            }
            if (outcome == null) {
                fontImportStatus = FontImportSummary(0, 0, rescanFailed = true)
            } else {
                refreshImportedFonts()
                fontImportStatus = FontImportSummary(outcome.imported, outcome.skipped)
            }
        }
    }

    val fontFolderLauncher = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocumentTree()) { uri ->
        if (uri != null) {
            scope.launch {
                val snapshot = withContext(Dispatchers.IO) {
                    fontStore.forgetRememberedFolder(context.contentResolver)
                    val result = fontStore.importFolder(uri, context.contentResolver)
                    val remembered = fontStore.rememberFolder(uri, context.contentResolver)
                    FontFolderScan(
                        result = result,
                        remembered = remembered,
                        label = if (remembered) fontStore.rememberedFolderLabel() else "",
                    )
                }
                refreshImportedFonts()
                rememberedFolderLabel = snapshot.label
                fontImportStatus = FontImportSummary(
                    imported = snapshot.result.imported,
                    skipped = snapshot.result.skipped,
                    rememberFailed = !snapshot.remembered,
                )
            }
        }
    }

    fun updateAi(updated: AiSettings) {
        aiSettings = updated
        aiStore.save(updated)
        onAiSettingsChanged(updated)
    }

    fun updateAppearance(updated: AppearanceSettings) {
        haptic(HapticFeedbackType.TextHandleMove)
        onAppearanceChanged(updated)
    }

    val aiClient = remember { AiClient() }
    var openCodeModelRetry by remember { mutableStateOf(0) }
    var deepSeekModelRetry by remember { mutableStateOf(0) }
    val openCodeModelLoad = aiModelLoad(
        key = aiSettings.openCodeGoApiKey.trim(),
        retry = openCodeModelRetry,
        provider = AiProviderId.OPENCODE_GO,
        client = aiClient,
    )
    val deepSeekModelLoad = aiModelLoad(
        key = aiSettings.deepSeekApiKey.trim(),
        retry = deepSeekModelRetry,
        provider = AiProviderId.DEEPSEEK,
        client = aiClient,
    )

    Column(
        modifier = modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.surfaceContainerLowest),
    ) {
        SettingsTopBar(
            title = stringResource(routeTitleRes(route)),
            onBack = handleBack,
        )

        AnimatedContent(
            targetState = route,
            modifier = Modifier.weight(1f),
            transitionSpec = {
                val enteringSub = targetState != SettingsRoute.Home
                if (reduceMotion) {
                    fadeIn(tween(FolioReduceMotionFadeDurationMs)) togetherWith
                        fadeOut(tween(FolioReduceMotionFadeDurationMs))
                } else if (enteringSub) {
                    (slideInHorizontally(
                        animationSpec = tween(FolioPageInDurationMs, easing = FolioSpatialDecelEasing),
                        initialOffsetX = { it / 5 },
                    ) + fadeIn(tween(FolioPageInDurationMs))) togetherWith
                        (slideOutHorizontally(
                            animationSpec = tween(FolioPageExitDurationMs, easing = FolioAcceleratedExitEasing),
                            targetOffsetX = { -it / 10 },
                        ) + fadeOut(tween(FolioPageExitDurationMs)))
                } else {
                    (slideInHorizontally(
                        animationSpec = tween(FolioPageInDurationMs, easing = FolioSpatialDecelEasing),
                        initialOffsetX = { -it / 10 },
                    ) + fadeIn(tween(FolioPageInDurationMs))) togetherWith
                        (slideOutHorizontally(
                            animationSpec = tween(FolioPageExitDurationMs, easing = FolioAcceleratedExitEasing),
                            targetOffsetX = { it / 5 },
                        ) + fadeOut(tween(FolioPageExitDurationMs)))
                }
            },
            label = "settings-subpage-transition",
        ) { current ->
            when (current) {
                SettingsRoute.Home -> SettingsHomeContent(
                    versionLabel = versionLabel,
                    hasSyncPermission = repository.hasPermission,
                    apiKeySet = streamSettings.apiKey.isNotBlank(),
                    language = language,
                    themeMode = appearance.themeMode,
                    onNavigate = { route = it },
                    onOpenDock = onOpenCustomizeBottomBar,
                )

                SettingsRoute.Sync -> SyncSettingsSubpage(
                    hasPermission = repository.hasPermission,
                    deviceId = repository.deviceId,
                    onPickFolder = onPickFolder,
                )

                SettingsRoute.Dock -> {
                    // Handled via onOpenCustomizeBottomBar for full BottomBarCustomizeScreen.
                    SettingsHomeContent(
                        versionLabel = versionLabel,
                        hasSyncPermission = repository.hasPermission,
                        apiKeySet = streamSettings.apiKey.isNotBlank(),
                        language = language,
                        themeMode = appearance.themeMode,
                        onNavigate = { route = it },
                        onOpenDock = onOpenCustomizeBottomBar,
                    )
                }

                SettingsRoute.Reading -> ReadingSettingsSubpage(
                    importedFonts = importedFonts,
                    selectedFontId = selectedFontId,
                    rememberedFolderLabel = rememberedFolderLabel,
                    fontImportStatus = fontImportStatus,
                    onSelectFont = { id ->
                        selectedFontId = id
                        fontStore.setSelected(id)
                    },
                    onImportFolder = { fontFolderLauncher.launch(null) },
                    onRescanFolder = { scanRememberedFolder() },
                    onForgetFolder = {
                        scope.launch {
                            withContext(Dispatchers.IO) {
                                fontStore.forgetRememberedFolder(context.contentResolver)
                            }
                            rememberedFolderLabel = ""
                            fontImportStatus = null
                        }
                    },
                )

                SettingsRoute.Api -> ApiSettingsSubpage(
                    apiKey = streamSettings.apiKey,
                    refreshMinutes = streamSettings.refreshMinutes,
                    youTubeRefreshing = youTubeRefreshing,
                    onApiKeyChange = { value ->
                        val updated = streamSettings.copy(apiKey = value)
                        streamSettings = updated
                        streamStore.save(updated)
                        if (value.isNotBlank()) {
                            YouTubeWorkScheduler.schedule(
                                context.applicationContext,
                                updated.refreshMinutes.toLong(),
                            )
                        }
                    },
                    onApiKeyDone = {
                        val key = streamSettings.apiKey.trim()
                        if (YouTubeKeyRefresh.shouldRefresh(lastRefreshedKey, key)) {
                            lastRefreshedKey = key
                            onYouTubeApiKeyChanged(key)
                        }
                    },
                    onRefreshMinutesChange = { minutes ->
                        val updated = streamSettings.copy(refreshMinutes = minutes)
                        streamSettings = updated
                        streamStore.save(updated)
                        if (updated.apiKey.isNotBlank()) {
                            YouTubeWorkScheduler.schedule(
                                context.applicationContext,
                                updated.refreshMinutes.toLong(),
                            )
                        }
                    },
                )

                SettingsRoute.Ai -> AiSettingsSubpage(
                    aiSettings = aiSettings,
                    showOpenCodeKey = showOpenCodeKey,
                    showDeepSeekKey = showDeepSeekKey,
                    promptDraft = promptDraft,
                    openCodeModelLoad = openCodeModelLoad,
                    deepSeekModelLoad = deepSeekModelLoad,
                    onToggleOpenCodeKey = { showOpenCodeKey = !showOpenCodeKey },
                    onToggleDeepSeekKey = { showDeepSeekKey = !showDeepSeekKey },
                    onPromptDraftChange = { next ->
                        promptDraft = next
                        val trimmed = next.trim()
                        val stored = if (trimmed == AiReadingDefaults.DEFAULT_TRANSLATION_PROMPT.trim()) {
                            ""
                        } else {
                            next
                        }
                        updateAi(aiSettings.copy(translationPrompt = stored))
                    },
                    onResetPrompt = {
                        promptDraft = AiReadingDefaults.DEFAULT_TRANSLATION_PROMPT
                        updateAi(aiSettings.copy(translationPrompt = ""))
                    },
                    onUpdateAi = { updateAi(it) },
                    onRetryOpenCodeModels = { openCodeModelRetry++ },
                    onRetryDeepSeekModels = { deepSeekModelRetry++ },
                )

                SettingsRoute.Appearance -> AppearanceSettingsSubpage(
                    appearance = appearance,
                    dynamicSupported = dynamicSupported,
                    language = language,
                    onUpdateAppearance = { updateAppearance(it) },
                    onLanguageChange = { key ->
                        if (language != key) {
                            repository.language = key
                            onRecreate()
                        }
                    },
                )

                SettingsRoute.About -> AboutSettingsSubpage(
                    versionLabel = versionLabel,
                )
            }
        }
    }
}

private fun routeTitleRes(route: SettingsRoute): Int = when (route) {
    SettingsRoute.Home -> R.string.title_settings
    SettingsRoute.Sync -> R.string.settings_sub_sync_title
    SettingsRoute.Dock -> R.string.settings_sub_dock_title
    SettingsRoute.Reading -> R.string.settings_sub_reading_title
    SettingsRoute.Api -> R.string.settings_sub_api_title
    SettingsRoute.Ai -> R.string.settings_sub_ai_title
    SettingsRoute.Appearance -> R.string.settings_sub_appearance_title
    SettingsRoute.About -> R.string.settings_sub_about_title
}

private data class FontFolderScan(
    val result: com.simon.youtubereader.data.FontImportResult,
    val remembered: Boolean,
    val label: String,
)
