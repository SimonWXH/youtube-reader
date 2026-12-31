package com.simon.youtubereader.ui.rss

import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Handler
import android.os.Looper
import android.webkit.JavascriptInterface
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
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
import androidx.compose.foundation.layout.wrapContentHeight
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Article
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.List
import androidx.compose.material.icons.automirrored.filled.OpenInNew
import androidx.compose.material.icons.outlined.MarkEmailRead
import androidx.compose.material.icons.outlined.MarkEmailUnread
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.AutoAwesome
import androidx.compose.material.icons.filled.BookmarkAdded
import androidx.compose.material.icons.filled.BookmarkBorder
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.CloudDownload
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.EditNote
import androidx.compose.material.icons.filled.FormatSize
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.filled.Remove
import androidx.compose.material.icons.filled.Share
import androidx.compose.material.icons.filled.Star
import androidx.compose.material.icons.filled.StarBorder
import androidx.compose.material.icons.outlined.Translate
import androidx.compose.material3.BottomSheetDefaults
import androidx.compose.material3.ButtonGroup
import androidx.compose.material3.ButtonGroupDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExperimentalMaterial3ExpressiveApi
import androidx.compose.material3.FilledTonalToggleButton
import androidx.compose.material3.HorizontalFloatingToolbar
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Slider
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.rememberModalBottomSheetState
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
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInParent
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.compose.ui.zIndex
import com.simon.youtubereader.R
import com.simon.youtubereader.data.AiCacheStore
import com.simon.youtubereader.data.AiClient
import com.simon.youtubereader.data.AiReadingDefaults
import com.simon.youtubereader.data.AiProviderId
import com.simon.youtubereader.data.AiSettings
import com.simon.youtubereader.data.AiSummaryLength
import com.simon.youtubereader.data.ArticleBlocks
import com.simon.youtubereader.data.ArticleContentState
import com.simon.youtubereader.data.ArticleItem
import com.simon.youtubereader.data.FullTextFetchPhase
import com.simon.youtubereader.data.ReadLaterHighlight
import com.simon.youtubereader.data.ReadLaterHighlightRange
import com.simon.youtubereader.data.ReadingAppearanceStore
import com.simon.youtubereader.data.ReadingFontStore
import com.simon.youtubereader.data.ReadingThemePreset
import com.simon.youtubereader.data.TranslationDisplayMode
import com.simon.youtubereader.ui.FolioReadingThemes
import com.simon.youtubereader.ui.LocalAppDarkTheme
import com.simon.youtubereader.ui.NetworkThumbnail
import com.simon.youtubereader.ui.ReadingAppearanceSheet
import com.simon.youtubereader.ui.readingFontFamily
import com.simon.youtubereader.ui.relativeTime
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch
import org.json.JSONObject
import java.util.UUID
import kotlin.math.roundToInt

/** Space the bottom floating toolbar occupies, shared by the scroll padding and the snackbar. */
private val FloatingToolbarSpace = 96.dp
private const val KEY_TEXT_SIZE = "text_size"
private const val KEY_FONT_SIZE_SP = "font_size_sp"
private const val KEY_READING_WIDTH = "reading_width"

/** Which rendering fills the article body right now. */
internal enum class ArticleBodySource { FEED, EXTRACTED, UNAVAILABLE }

/** The status line shown above the article body. */
internal enum class ArticleReaderStatus { NONE, FETCHING, FAILED, FETCHED }

internal data class ArticleReaderView(
    val status: ArticleReaderStatus,
    val bodySource: ArticleBodySource,
    val showOriginalLink: Boolean,
)

internal object ArticleDetailUi {
    /**
     * An extraction error is a retry hint, not a reason to blank the body:
     * feed text is the fallback, and a stored extraction keeps its place.
     */
    fun view(article: ArticleItem, phase: FullTextFetchPhase): ArticleReaderView {
        val bodySource = when {
            article.renderedSource == "extracted" && article.renderedHtml.isNotBlank() -> ArticleBodySource.EXTRACTED
            article.renderedHtml.isNotBlank() ||
                article.feedRenderedHtml.isNotBlank() ||
                article.summary.isNotBlank() -> ArticleBodySource.FEED
            else -> ArticleBodySource.UNAVAILABLE
        }
        val status = when (phase) {
            FullTextFetchPhase.FETCHING -> ArticleReaderStatus.FETCHING
            FullTextFetchPhase.FAILED -> ArticleReaderStatus.FAILED
            FullTextFetchPhase.SETTLED -> if (bodySource == ArticleBodySource.EXTRACTED) {
                ArticleReaderStatus.FETCHED
            } else {
                ArticleReaderStatus.NONE
            }
        }
        return ArticleReaderView(status, bodySource, article.link.isNotBlank())
    }
}

/**
 * Decides when the article page requests and renders an AI summary. RSS
 * articles only summarize automatically once their plain body reaches
 * [AiReadingDefaults.SUMMARY_MIN_TOKENS]; shorter posts stay quiet unless the
 * reader taps the top-bar AI Summary action. Read Later keeps its existing
 * behavior of summarizing any non-blank body.
 */
internal object ArticleSummaryGate {
    fun autoSummarize(
        body: String,
        isReadLater: Boolean,
        autoLongEnabled: Boolean = true,
    ): Boolean = autoLongEnabled &&
        if (isReadLater) body.isNotBlank() else AiReadingDefaults.shouldAutoSummarize(body)

    fun offersManualAction(
        aiConfigured: Boolean,
        body: String,
        isReadLater: Boolean,
        manualRequested: Boolean,
        autoLongEnabled: Boolean = true,
    ): Boolean = aiConfigured && !isReadLater && body.isNotBlank() &&
        !autoSummarize(body, isReadLater, autoLongEnabled) && !manualRequested

    fun showsPanel(
        aiConfigured: Boolean,
        body: String,
        isReadLater: Boolean,
        manualRequested: Boolean,
        autoLongEnabled: Boolean = true,
    ): Boolean = aiConfigured && body.isNotBlank() &&
        (manualRequested || autoSummarize(body, isReadLater, autoLongEnabled))

    fun shouldRequest(
        aiConfigured: Boolean,
        body: String,
        isReadLater: Boolean,
        manualRequested: Boolean,
        force: Boolean,
        hasSummary: Boolean,
        autoLongEnabled: Boolean = true,
    ): Boolean = showsPanel(aiConfigured, body, isReadLater, manualRequested, autoLongEnabled) &&
        (force || !hasSummary)
}

@Composable
private fun ArticleReaderStatusLine(
    status: ArticleReaderStatus,
    bodyStyle: TextStyle,
    onRetry: () -> Unit,
) {
    if (status == ArticleReaderStatus.NONE) return
    Spacer(Modifier.height(8.dp))
    when (status) {
        ArticleReaderStatus.FETCHING -> Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            CircularProgressIndicator(modifier = Modifier.size(18.dp), strokeWidth = 2.dp)
            Text(
                stringResource(R.string.full_text_fetching),
                style = bodyStyle,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        ArticleReaderStatus.FAILED -> Surface(
            shape = MaterialTheme.shapes.small,
            color = MaterialTheme.colorScheme.errorContainer,
            modifier = Modifier
                .fillMaxWidth()
                .semantics { liveRegion = LiveRegionMode.Polite },
        ) {
            Row(
                modifier = Modifier.padding(12.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Icon(
                    Icons.Filled.CloudDownload,
                    contentDescription = null,
                    modifier = Modifier.size(18.dp),
                    tint = MaterialTheme.colorScheme.onErrorContainer,
                )
                Text(
                    stringResource(R.string.full_text_failed),
                    style = bodyStyle,
                    color = MaterialTheme.colorScheme.onErrorContainer,
                    modifier = Modifier.weight(1f),
                )
                OutlinedButton(
                    onClick = onRetry,
                    modifier = Modifier.height(48.dp),
                ) {
                    Text(stringResource(R.string.action_retry))
                }
            }
        }
        ArticleReaderStatus.FETCHED -> Unit
        ArticleReaderStatus.NONE -> Unit
    }
    Spacer(Modifier.height(8.dp))
}

/**
 * A WebView that measures to its full content height, so the surrounding
 * scrolling column owns the only scroll. Only the template's nonce-protected
 * highlighter and layout-measurement script executes under CSP.
 */
private class ArticleWebView(context: Context) : WebView(context) {
    override fun onMeasure(widthSpec: Int, heightSpec: Int) {
        super.onMeasure(widthSpec, MeasureSpec.makeMeasureSpec(0, MeasureSpec.UNSPECIFIED))
    }
}

private class FolioWebBridge(
    private val onSelection: (String) -> Unit,
    private val onHighlightTap: (String) -> Unit,
    private val onLayout: (String) -> Unit,
) {
    private val mainHandler = Handler(Looper.getMainLooper())

    @JavascriptInterface
    fun onSelectionChanged(json: String?) {
        val text = json.orEmpty()
        mainHandler.post { onSelection(text) }
    }

    @JavascriptInterface
    fun onHighlightTapped(id: String?) {
        val hlId = id.orEmpty()
        if (hlId.isNotEmpty()) {
            mainHandler.post { onHighlightTap(hlId) }
        }
    }

    @JavascriptInterface
    fun onLayoutMetrics(json: String?) {
        val text = json.orEmpty()
        if (text.isNotEmpty()) {
            mainHandler.post { onLayout(text) }
        }
    }
}

@OptIn(
    ExperimentalMaterial3Api::class,
    ExperimentalMaterial3ExpressiveApi::class,
    ExperimentalLayoutApi::class,
)
@Composable
fun ArticleDetailScreen(
    article: ArticleItem,
    isRead: Boolean,
    isStarred: Boolean = false,
    snackbarHostState: SnackbarHostState,
    onBack: () -> Unit,
    onMarkRead: () -> Unit,
    onStar: (Boolean) -> Unit = {},
    onFetchFullText: (ArticleItem) -> Unit = {},
    fullTextPhase: FullTextFetchPhase = FullTextFetchPhase.SETTLED,
    modifier: Modifier = Modifier,
    aiSettings: AiSettings = AiSettings(),
    aiClient: AiClient? = null,
    aiCache: AiCacheStore? = null,
    translatedTitle: String = "",
    onRequestTitleTranslation: (String) -> Unit = {},
    isReadLater: Boolean = false,
    isSavedInReadLater: Boolean = false,
    onSaveToReadLater: () -> Unit = {},
    onDeleteReadLater: () -> Unit = {},
    highlights: List<ReadLaterHighlight> = emptyList(),
    onSaveHighlight: (List<ReadLaterHighlightRange>, String, String, String) -> Unit = { _, _, _, _ -> },
    onUpdateHighlight: (ReadLaterHighlight, String, String) -> Unit = { _, _, _ -> },
    onDeleteHighlight: (ReadLaterHighlight) -> Unit = {},
) {
    val context = LocalContext.current
    val darkTheme = LocalAppDarkTheme.current
    val scope = rememberCoroutineScope()
    val readerPrefs = remember {
        context.getSharedPreferences("reader", android.content.Context.MODE_PRIVATE)
    }
    val readingFontStore = remember { ReadingFontStore(context) }
    val appearanceStore = remember { ReadingAppearanceStore(context) }
    var selectedFontId by remember { mutableStateOf(readingFontStore.selectedId()) }
    val importedFonts = remember { readingFontStore.importedFonts() }
    val readingFont = remember(selectedFontId, importedFonts) {
        importedFonts.firstOrNull { it.id == selectedFontId }
    }
    var readingTheme by remember { mutableStateOf(appearanceStore.loadTheme()) }
    val readerThemeTokens = remember(readingTheme) {
        FolioReadingThemes.firstOrNull { it.id == readingTheme.wire } ?: FolioReadingThemes.first()
    }
    val hostView = androidx.compose.ui.platform.LocalView.current
    androidx.compose.runtime.DisposableEffect(readingTheme, darkTheme, hostView) {
        val window = (hostView.context as? android.app.Activity)?.window
        val controller = window?.let { androidx.core.view.WindowCompat.getInsetsController(it, hostView) }
        val isNightReader = readingTheme == ReadingThemePreset.NIGHT
        controller?.isAppearanceLightStatusBars = !isNightReader
        controller?.isAppearanceLightNavigationBars = !isNightReader
        onDispose {
            controller?.isAppearanceLightStatusBars = !darkTheme
            controller?.isAppearanceLightNavigationBars = !darkTheme
        }
    }
    val readerBgColor = readerThemeTokens.background
    val readerFgColor = readerThemeTokens.foreground
    val readerMutedColor = readerFgColor.copy(alpha = 0.68f)
    val readerChipOnBg = readerThemeTokens.aiChipOnBackground ?: readerThemeTokens.border
    val readerChipOnBorder = readerThemeTokens.aiChipOnBorder ?: readerThemeTokens.border
    val readerChipOnFg = readerThemeTokens.aiChipOnForeground ?: readerFgColor
    val readerAccentColor = readerThemeTokens.aiAccent ?: readerFgColor
    val readingFace = remember(readingFont?.id) { readingFontFamily(readingFont) }
    val scriptNonce = remember(isReadLater) { if (isReadLater) UUID.randomUUID().toString() else "" }
    val scrollState = rememberScrollState()
    val density = LocalDensity.current
    var webViewRef by remember { mutableStateOf<WebView?>(null) }
    var webViewTopPx by remember { mutableFloatStateOf(0f) }
    var layoutMetrics by remember { mutableStateOf<WebHighlighter.LayoutMetrics?>(null) }
    var pendingSelection by remember { mutableStateOf<WebHighlighter.SelectionPayload?>(null) }
    var showNoteForPending by remember { mutableStateOf(false) }
    var editingHighlight by remember { mutableStateOf<ReadLaterHighlight?>(null) }
    var showHighlights by remember { mutableStateOf(false) }
    var showTextSize by remember { mutableStateOf(false) }
    var showMore by remember { mutableStateOf(false) }
    var showChapters by remember { mutableStateOf(false) }
    var railsPinned by remember { mutableStateOf(false) }
    var summaryVisible by rememberSaveable(article.id) { mutableStateOf(aiSettings.summaryEnabled) }
    var preferFeedText by rememberSaveable { mutableStateOf(false) }
    var fontSizeSp by rememberSaveable {
        val stored = if (readerPrefs.contains(KEY_FONT_SIZE_SP)) {
            readerPrefs.getInt(KEY_FONT_SIZE_SP, ArticleTemplate.DEFAULT_FONT_SIZE_SP)
        } else {
            when (readerPrefs.getInt(KEY_TEXT_SIZE, 1)) {
                0 -> 14
                2 -> 22
                else -> ArticleTemplate.DEFAULT_FONT_SIZE_SP
            }
        }
        mutableIntStateOf(stored.coerceIn(ArticleTemplate.MIN_FONT_SIZE_SP, ArticleTemplate.MAX_FONT_SIZE_SP))
    }
    var readingWidthIndex by rememberSaveable {
        mutableIntStateOf(readerPrefs.getInt(KEY_READING_WIDTH, ReadingWidth.MEDIUM.ordinal).coerceIn(0, 2))
    }
    val readingWidth = ReadingWidth.fromIndex(readingWidthIndex)
    val bodyStyle = when {
        fontSizeSp <= 15 -> MaterialTheme.typography.bodySmall
        fontSizeSp >= 21 -> MaterialTheme.typography.bodyLarge
        else -> MaterialTheme.typography.bodyMedium
    }
    val aiConfigured = aiSettings.isConfigured() && aiClient != null
    var translationMode by rememberSaveable(article.id) {
        mutableStateOf(
            if (aiConfigured && aiSettings.translateEnabled && aiSettings.autoTranslateBody) {
                if (aiSettings.translateMode == "target") {
                    TranslationDisplayMode.TRANSLATED_ONLY
                } else {
                    TranslationDisplayMode.BILINGUAL
                }
            } else {
                TranslationDisplayMode.ORIGINAL
            },
        )
    }
    val view = ArticleDetailUi.view(article, fullTextPhase)
    val shareLabel = stringResource(R.string.action_share)
    val idCopiedLabel = stringResource(R.string.id_copied)
    val linkCopiedLabel = stringResource(R.string.link_copied)
    val titleCopiedLabel = stringResource(R.string.title_copied)
    val linkUnavailableLabel = stringResource(R.string.error_open_link)
    val fetchingLabel = stringResource(R.string.full_text_fetching)
    LaunchedEffect(fontSizeSp) {
        readerPrefs.edit().putInt(KEY_FONT_SIZE_SP, fontSizeSp).apply()
    }
    LaunchedEffect(readingWidthIndex) {
        readerPrefs.edit().putInt(KEY_READING_WIDTH, readingWidthIndex).apply()
    }
    val feedTextAvailable = article.feedRenderedHtml.isNotBlank() ||
        (article.renderedSource != "extracted" && article.renderedHtml.isNotBlank())
    val extractedTextAvailable = article.renderedSource == "extracted" && article.renderedHtml.isNotBlank()
    val effectiveSource = if (preferFeedText && feedTextAvailable) ArticleBodySource.FEED else view.bodySource
    val renderedHtml = when (effectiveSource) {
        ArticleBodySource.EXTRACTED -> article.renderedHtml
        ArticleBodySource.FEED -> article.feedRenderedHtml.ifBlank {
            article.renderedHtml.ifBlank { article.summary }
        }
        ArticleBodySource.UNAVAILABLE -> ""
    }
    val baseUrl = when (effectiveSource) {
        ArticleBodySource.EXTRACTED -> article.baseUrl.ifBlank { article.link }
        ArticleBodySource.FEED -> article.feedBaseUrl.ifBlank { article.link }
        ArticleBodySource.UNAVAILABLE -> ""
    }
    val contentState = when (effectiveSource) {
        ArticleBodySource.EXTRACTED -> ArticleContentState.EXTRACTED
        ArticleBodySource.FEED -> ArticleContentState.FEED_CONTENT
        ArticleBodySource.UNAVAILABLE -> ArticleContentState.ERROR
    }
    val annotatedInfo = remember(renderedHtml) { WebHighlighter.stampBlockIndices(renderedHtml) }

    val translatableBlocks = remember(renderedHtml) {
        ArticleBlocks.extractTranslatableTexts(renderedHtml).distinct()
    }
    val summaryPlainBody = remember(renderedHtml) {
        ArticleBlocks.plainTextForSummary(renderedHtml)
    }
    val summaryHash = remember(article.title, summaryPlainBody) {
        AiReadingDefaults.summaryContentHash(article.title, summaryPlainBody)
    }
    val promptHash = remember(aiSettings.translationPrompt) {
        AiReadingDefaults.translationPromptHash(aiSettings.translationPrompt)
    }

    var summaryState by remember(article.id, summaryHash) {
        mutableStateOf(AiSummaryCardState())
    }
    var summaryTrigger by remember(article.id) { mutableIntStateOf(0) }
    var forceRegenerateSummary by remember(article.id) { mutableStateOf(false) }
    var manualSummaryRequested by rememberSaveable(article.id) { mutableStateOf(false) }
    val showManualSummaryAction = ArticleSummaryGate.offersManualAction(
        aiConfigured = aiConfigured,
        body = summaryPlainBody,
        isReadLater = isReadLater,
        manualRequested = manualSummaryRequested,
        autoLongEnabled = aiSettings.summaryAutoLong,
    )

    LaunchedEffect(
        article.id,
        summaryHash,
        aiConfigured,
        aiSettings.provider,
        summaryTrigger,
        manualSummaryRequested,
        summaryVisible,
        isReadLater,
    ) {
        val client = aiClient
        if (!summaryVisible) return@LaunchedEffect
        if (client == null) return@LaunchedEffect
        val force = forceRegenerateSummary
        forceRegenerateSummary = false
        if (!ArticleSummaryGate.shouldRequest(
                aiConfigured = aiConfigured,
                body = summaryPlainBody,
                isReadLater = isReadLater,
                manualRequested = manualSummaryRequested,
                force = force,
                hasSummary = summaryState.summary.isNotBlank(),
                autoLongEnabled = aiSettings.summaryAutoLong,
            )
        ) return@LaunchedEffect
        summaryState = summaryState.copy(loading = true, summary = "", error = "")
        try {
            val outcome = client.summarizeArticle(
                settings = aiSettings,
                cache = aiCache,
                sourceKind = "rss",
                sourceId = article.id,
                title = article.title,
                body = summaryPlainBody,
                force = force,
                onDelta = { delta ->
                    summaryState = summaryState.copy(
                        loading = true,
                        summary = summaryState.summary + delta,
                        error = "",
                    )
                },
            )
            summaryState = AiSummaryCardState(loading = false, summary = outcome.record.summary)
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            summaryState = summaryState.copy(
                loading = false,
                error = e.message?.ifBlank { "Error" } ?: "Error",
            )
        }
    }

    LaunchedEffect(article.id, article.title, aiConfigured, aiSettings.autoTranslateTitles) {
        if (aiConfigured && aiSettings.autoTranslateTitles && article.title.isNotBlank()) {
            onRequestTitleTranslation(article.title)
        }
    }

    var bodyTranslations by remember(article.id, promptHash) {
        mutableStateOf<Map<String, String>>(emptyMap())
    }
    var bodyTranslating by remember(article.id, promptHash) { mutableStateOf(false) }
    var bodyTranslateError by remember(article.id, promptHash) { mutableStateOf("") }
    var translateRetryTick by remember(article.id, promptHash) { mutableIntStateOf(0) }

    LaunchedEffect(
        article.id,
        promptHash,
        translatableBlocks,
        translationMode,
        aiConfigured,
        aiSettings.provider,
        aiSettings.autoTranslateBody,
        translateRetryTick,
    ) {
        val client = aiClient
        if (!aiSettings.isConfigured() || client == null || translatableBlocks.isEmpty()) return@LaunchedEffect
        if (translationMode == TranslationDisplayMode.ORIGINAL) return@LaunchedEffect
        val missing = translatableBlocks.filter { !bodyTranslations.containsKey(it) }
        if (missing.isEmpty()) return@LaunchedEffect
        bodyTranslating = true
        bodyTranslateError = ""
        try {
            val translated = client.translateTexts(aiSettings, aiCache, missing)
            val merged = LinkedHashMap<String, String>(bodyTranslations)
            for (i in missing.indices) {
                val tr = translated.getOrNull(i).orEmpty()
                if (tr.isNotBlank()) merged[missing[i]] = tr
            }
            bodyTranslations = merged
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            bodyTranslateError = e.message?.ifBlank { "Error" } ?: "Error"
        } finally {
            bodyTranslating = false
        }
    }

    fun openUrl(url: String) {
        if (url.isBlank()) return
        val view = Intent(Intent.ACTION_VIEW, Uri.parse(url))
        val opened = try {
            context.startActivity(view)
            true
        } catch (_: ActivityNotFoundException) {
            false
        }
        if (!opened) scope.launch { snackbarHostState.showSnackbar(linkUnavailableLabel) }
    }

    fun openOriginal() = openUrl(article.link)

    fun jumpToBlock(block: Int, highlightId: String?) {
        val topCss = layoutMetrics?.blockTopsCss?.get(block)
        val targetY = if (topCss != null) {
            (webViewTopPx + topCss * density.density - 24f * density.density)
                .roundToInt()
                .coerceIn(0, scrollState.maxValue)
        } else {
            val ratio = block.toFloat() / annotatedInfo.blockCount.coerceAtLeast(1).toFloat()
            (ratio * scrollState.maxValue).roundToInt().coerceIn(0, scrollState.maxValue)
        }
        scope.launch { scrollState.animateScrollTo(targetY) }
        if (highlightId != null) {
            webViewRef?.evaluateJavascript(
                "window.__folioHighlighter && window.__folioHighlighter.flashHighlight(${JSONObject.quote(highlightId)})",
                null,
            )
        }
    }

    Scaffold(
        modifier = modifier.fillMaxSize(),
        containerColor = readerBgColor,
        contentColor = readerFgColor,
        snackbarHost = {
            com.simon.youtubereader.ui.FolioSnackbarHost(
                hostState = snackbarHostState,
                modifier = Modifier
                    .navigationBarsPadding()
                    .padding(bottom = 16.dp),
            )
        },
        topBar = {
            val pct = if (scrollState.maxValue > 0) {
                ((scrollState.value.toFloat() / scrollState.maxValue.toFloat()) * 100f).roundToInt().coerceIn(0, 100)
            } else {
                0
            }
            Column(Modifier.background(readerBgColor)) {
            TopAppBar(
                expandedHeight = 54.dp,
                colors = androidx.compose.material3.TopAppBarDefaults.topAppBarColors(
                    containerColor = readerBgColor,
                    titleContentColor = readerFgColor,
                    navigationIconContentColor = readerFgColor,
                    actionIconContentColor = readerFgColor,
                ),
                title = {
                    Column(verticalArrangement = Arrangement.spacedBy(1.dp)) {
                        Text(
                            text = article.sourceTitle.ifBlank { stringResource(R.string.article_detail_title) },
                            style = MaterialTheme.typography.titleSmall.copy(fontSize = 12.5.sp, fontWeight = FontWeight.SemiBold),
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        val zhLocale = androidx.compose.ui.platform.LocalConfiguration.current.locales[0]?.language == "zh"
                        val estMinutes = remember(summaryPlainBody) {
                            val chars = summaryPlainBody.length
                            (chars / 450).coerceAtLeast(1)
                        }
                        Text(
                            text = if (zhLocale) "$pct% · 约 $estMinutes 分钟" else "$pct% · ~$estMinutes min",
                            style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.5.sp, fontFeatureSettings = "tnum"),
                            color = readerMutedColor,
                            maxLines = 1,
                        )
                    }
                },
                navigationIcon = {
                    IconButton(onClick = onBack, modifier = Modifier.size(40.dp)) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, stringResource(R.string.action_back), modifier = Modifier.size(20.dp))
                    }
                },
                actions = {
                    IconButton(
                        onClick = { if (!isRead) onMarkRead() },
                        modifier = Modifier.size(40.dp),
                    ) {
                        Icon(
                            imageVector = if (isRead) Icons.Outlined.MarkEmailRead else Icons.Outlined.MarkEmailUnread,
                            contentDescription = if (isRead) {
                                stringResource(R.string.action_mark_read)
                            } else {
                                stringResource(R.string.reader_unread_now)
                            },
                            tint = if (isRead) readerFgColor else readerAccentColor,
                            modifier = Modifier.size(19.dp),
                        )
                    }
                    IconButton(onClick = { railsPinned = !railsPinned }, modifier = Modifier.size(40.dp)) {
                        Icon(
                            painter = painterResource(R.drawable.ic_tick_rails),
                            contentDescription = stringResource(R.string.tick_rail_toggle),
                            tint = if (railsPinned) readerAccentColor else readerFgColor,
                            modifier = Modifier.size(18.dp),
                        )
                    }
                    IconButton(onClick = { showTextSize = true }, modifier = Modifier.size(40.dp)) {
                        Text(
                            text = "Aa",
                            style = MaterialTheme.typography.labelLarge.copy(
                                fontFamily = FontFamily.Serif,
                                fontWeight = FontWeight.SemiBold,
                                fontSize = 14.sp,
                            ),
                            color = readerFgColor,
                        )
                    }
                    IconButton(onClick = { onStar(!isStarred) }, modifier = Modifier.size(40.dp)) {
                        Icon(
                            if (isStarred) Icons.Filled.Star else Icons.Filled.StarBorder,
                            contentDescription = stringResource(R.string.action_star),
                            tint = if (isStarred) Color(0xFFE6A100) else readerFgColor,
                            modifier = Modifier.size(19.dp),
                        )
                    }
                },
            )
            Box(Modifier.fillMaxWidth().height(2.dp)) {
                androidx.compose.material3.HorizontalDivider(color = readerThemeTokens.border)
                Box(
                    Modifier
                        .fillMaxWidth(if (scrollState.maxValue > 0) (scrollState.value.toFloat() / scrollState.maxValue.toFloat()).coerceIn(0f, 1f) else 0f)
                        .height(2.dp)
                        .background(MaterialTheme.colorScheme.primary),
                )
            }
            }
        },
    ) { innerPadding ->
        val scrollFraction = if (scrollState.maxValue > 0) {
            (scrollState.value.toFloat() / scrollState.maxValue.toFloat()).coerceIn(0f, 1f)
        } else {
            0f
        }
        val totalScrollRangePx = (scrollState.maxValue + 1).toFloat()
        val outlineTicks = remember(layoutMetrics, annotatedInfo, webViewTopPx, scrollState.maxValue, density) {
            val headings = layoutMetrics?.headings.orEmpty()
            if (headings.isNotEmpty()) {
                headings.map { h ->
                    val yPx = webViewTopPx + h.topCss * density.density
                    OutlineTick(
                        label = h.title,
                        fraction = (yPx / totalScrollRangePx).coerceIn(0f, 1f),
                        block = h.block,
                    )
                }
            } else {
                val totalBlocks = annotatedInfo.blockCount.coerceAtLeast(1)
                annotatedInfo.headings.map { h ->
                    OutlineTick(
                        label = h.title,
                        fraction = (h.block.toFloat() / totalBlocks.toFloat()).coerceIn(0f, 1f),
                        block = h.block,
                    )
                }
            }
        }
        val highlightTicks = remember(highlights, layoutMetrics, annotatedInfo, webViewTopPx, scrollState.maxValue, density) {
            val blockTops = layoutMetrics?.blockTopsCss.orEmpty()
            val totalBlocks = annotatedInfo.blockCount.coerceAtLeast(1)
            highlights.mapNotNull { hl ->
                val block = hl.ranges.firstOrNull()?.block ?: return@mapNotNull null
                val topCss = blockTops[block]
                val frac = if (topCss != null && scrollState.maxValue > 0) {
                    ((webViewTopPx + topCss * density.density) / totalScrollRangePx).coerceIn(0f, 1f)
                } else {
                    (block.toFloat() / totalBlocks.toFloat()).coerceIn(0f, 1f)
                }
                HighlightTick(id = hl.id, block = block, fraction = frac, quote = hl.quote)
            }
        }

        Box(Modifier.fillMaxSize()) {
            pendingSelection?.let { sel ->
                SelectionHighlightPill(
                    rangeCount = sel.ranges.size,
                    onHighlight = {
                        onSaveHighlight(sel.ranges, sel.quote, ReadLaterHighlight.DEFAULT_COLOR, "")
                        pendingSelection = null
                        webViewRef?.evaluateJavascript(
                            "window.__folioHighlighter && window.__folioHighlighter.clearSelection()",
                            null,
                        )
                    },
                    onAddNote = { showNoteForPending = true },
                    onCancel = {
                        pendingSelection = null
                        webViewRef?.evaluateJavascript(
                            "window.__folioHighlighter && window.__folioHighlighter.clearSelection()",
                            null,
                        )
                    },
                    modifier = Modifier
                        .align(Alignment.BottomCenter)
                        .navigationBarsPadding()
                        .padding(bottom = 80.dp)
                        .zIndex(2f),
                )
            }

            // Bottom floating toolbar removed per clean prototype: controls live in top bar and title-below capsules.

            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .verticalScroll(scrollState)
                    .padding(innerPadding)
                    .padding(horizontal = 26.dp),
            ) {
            Spacer(Modifier.height(20.dp))
            Text(
                article.title,
                style = MaterialTheme.typography.headlineSmall.copy(
                    fontSize = 22.sp,
                    lineHeight = 29.sp,
                    fontWeight = FontWeight.SemiBold,
                    letterSpacing = (-0.4).sp,
                    fontFamily = readingFace,
                ),
                color = readerFgColor,
            )
            if (translationMode == TranslationDisplayMode.BILINGUAL && aiConfigured && aiSettings.autoTranslateTitles &&
                translatedTitle.isNotBlank() && translatedTitle != article.title
            ) {
                Spacer(Modifier.height(6.dp))
                Text(
                    text = translatedTitle,
                    style = MaterialTheme.typography.titleMedium.copy(fontSize = 15.sp),
                    color = readerMutedColor,
                )
            }
            Spacer(Modifier.height(10.dp))
            val sourceName = article.sourceTitle.ifBlank { stringResource(R.string.source_label) }
            val zhReader = androidx.compose.ui.platform.LocalConfiguration.current.locales[0]?.language == "zh"
            val publishedText = article.publishedAt.takeIf { it.isNotBlank() }?.let {
                relativeTime(it) + if (zhReader) " 前" else " ago"
            }.orEmpty()
            val highlightCount = highlights.size
            FlowRow(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(2.dp, Alignment.CenterVertically),
                horizontalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                Text(
                    text = sourceName,
                    style = MaterialTheme.typography.labelMedium.copy(fontSize = 12.5.sp, lineHeight = 19.sp, fontWeight = FontWeight.Medium),
                    color = readerMutedColor,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                if (publishedText.isNotBlank()) {
                    Text("·", style = MaterialTheme.typography.labelMedium.copy(fontSize = 12.5.sp), color = readerMutedColor)
                    Text(
                        text = publishedText,
                        style = MaterialTheme.typography.labelMedium.copy(fontSize = 12.5.sp, fontFeatureSettings = "tnum"),
                        color = readerMutedColor,
                        softWrap = false,
                    )
                }
                Text("·", style = MaterialTheme.typography.labelMedium.copy(fontSize = 12.5.sp), color = readerMutedColor)
                Text(
                    text = stringResource(R.string.reader_highlights_count, highlightCount),
                    style = MaterialTheme.typography.labelMedium.copy(fontSize = 12.5.sp, fontFeatureSettings = "tnum"),
                    color = readerMutedColor,
                    softWrap = false,
                )
            }
            Spacer(Modifier.height(12.dp))
            val summaryPanelShown = summaryVisible && ArticleSummaryGate.showsPanel(
                aiConfigured = aiConfigured,
                body = summaryPlainBody,
                isReadLater = isReadLater,
                manualRequested = manualSummaryRequested,
                autoLongEnabled = aiSettings.summaryAutoLong,
            )
            FlowRow(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(7.dp),
                verticalArrangement = Arrangement.spacedBy(7.dp),
            ) {
                val aiActive = summaryPanelShown
                Surface(
                    onClick = {
                        if (summaryPanelShown) {
                            summaryVisible = false
                            manualSummaryRequested = false
                        } else {
                            summaryVisible = true
                            manualSummaryRequested = true
                        }
                    },
                    shape = CircleShape,
                    color = if (aiActive) readerChipOnBg else readerFgColor.copy(alpha = 0.05f),
                    border = BorderStroke(
                        1.dp,
                        if (aiActive) readerChipOnBorder else readerFgColor.copy(alpha = 0.10f),
                    ),
                ) {
                    Row(
                        modifier = Modifier.height(32.dp).padding(horizontal = 11.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(5.dp),
                    ) {
                        Icon(
                            Icons.Filled.AutoAwesome,
                            contentDescription = null,
                            modifier = Modifier.size(14.dp),
                            tint = if (aiActive) readerChipOnFg else readerFgColor.copy(alpha = 0.78f),
                        )
                        Text(
                            text = stringResource(R.string.reader_summary_chip),
                            style = MaterialTheme.typography.labelMedium.copy(fontSize = 12.sp),
                            fontWeight = if (aiActive) FontWeight.SemiBold else FontWeight.Medium,
                            color = if (aiActive) readerChipOnFg else readerFgColor.copy(alpha = 0.78f),
                        )
                    }
                }
                val translationActive = translationMode != TranslationDisplayMode.ORIGINAL
                Surface(
                    onClick = {
                        translationMode = if (translationActive) {
                            TranslationDisplayMode.ORIGINAL
                        } else {
                            if (aiSettings.translateMode == "target") {
                                TranslationDisplayMode.TRANSLATED_ONLY
                            } else {
                                TranslationDisplayMode.BILINGUAL
                            }
                        }
                    },
                    shape = CircleShape,
                    color = if (translationActive) readerChipOnBg else readerFgColor.copy(alpha = 0.05f),
                    border = BorderStroke(
                        1.dp,
                        if (translationActive) readerChipOnBorder else readerFgColor.copy(alpha = 0.10f),
                    ),
                ) {
                    Row(
                        modifier = Modifier.height(32.dp).padding(horizontal = 11.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(5.dp),
                    ) {
                        Icon(
                            Icons.Outlined.Translate,
                            contentDescription = null,
                            modifier = Modifier.size(14.dp),
                            tint = if (translationActive) readerChipOnFg else readerFgColor.copy(alpha = 0.78f),
                        )
                        Text(
                            text = stringResource(R.string.reader_translate_chip),
                            style = MaterialTheme.typography.labelMedium.copy(fontSize = 12.sp),
                            fontWeight = if (translationActive) FontWeight.SemiBold else FontWeight.Medium,
                            color = if (translationActive) readerChipOnFg else readerFgColor.copy(alpha = 0.78f),
                        )
                    }
                }
                if (translationActive) {
                    Surface(
                        onClick = {
                            translationMode = if (translationMode == TranslationDisplayMode.BILINGUAL) {
                                TranslationDisplayMode.TRANSLATED_ONLY
                            } else {
                                TranslationDisplayMode.BILINGUAL
                            }
                        },
                        shape = CircleShape,
                        color = Color.Transparent,
                        border = BorderStroke(1.dp, readerThemeTokens.aiBorder ?: readerThemeTokens.border),
                    ) {
                        Box(
                            modifier = Modifier.height(30.dp).padding(horizontal = 10.dp),
                            contentAlignment = Alignment.Center,
                        ) {
                            Text(
                                text = if (translationMode == TranslationDisplayMode.TRANSLATED_ONLY) {
                                    stringResource(R.string.reader_translate_only)
                                } else {
                                    stringResource(R.string.reader_translate_bilingual)
                                },
                                style = MaterialTheme.typography.labelMedium.copy(fontSize = 11.5.sp, fontWeight = FontWeight.SemiBold),
                                color = readerAccentColor,
                            )
                        }
                    }
                }
            }

            if (summaryPanelShown) {
                Spacer(Modifier.height(16.dp))
                val activeProvider = aiSettings.provider
                val activeModel = aiSettings.modelFor(activeProvider).ifBlank { activeProvider.defaultModel }
                AiSummaryCard(
                    state = summaryState,
                    onRegenerate = {
                        forceRegenerateSummary = true
                        summaryTrigger++
                    },
                    themeTokens = readerThemeTokens,
                    summaryLength = aiSettings.summaryLength,
                    modelLabel = "${activeProvider.displayName} · $activeModel",
                )
            }

            if (aiConfigured && translationMode != TranslationDisplayMode.ORIGINAL) {
                if (bodyTranslating) {
                    Spacer(Modifier.height(10.dp))
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
                        Text(
                            text = stringResource(R.string.ai_translating_body),
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                } else if (bodyTranslateError.isNotBlank()) {
                    Spacer(Modifier.height(10.dp))
                    Surface(
                        shape = RoundedCornerShape(12.dp),
                        color = MaterialTheme.colorScheme.surfaceContainer,
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 12.dp, vertical = 8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            Text(
                                text = "${stringResource(R.string.ai_translation_failed)}: $bodyTranslateError",
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.error,
                                modifier = Modifier.weight(1f),
                            )
                            TextButton(
                                onClick = { translateRetryTick++ },
                                modifier = Modifier.height(48.dp),
                            ) {
                                Text(stringResource(R.string.action_retry))
                            }
                        }
                    }
                }
            }

            if (article.heroImageUrl.isNotBlank()) {
                Spacer(Modifier.height(18.dp))
                Surface(
                    shape = RoundedCornerShape(16.dp),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    NetworkThumbnail(
                        article.heroImageUrl,
                        placeholderIcon = null,
                        aspectRatio = 338f / 756f,
                    )
                }
                Spacer(Modifier.height(18.dp))
            }
            Spacer(Modifier.height(12.dp))
            ArticleReaderStatusLine(view.status, bodyStyle) { onFetchFullText(article) }
            if (contentState == ArticleContentState.ERROR) {
                Text(stringResource(R.string.original_unavailable), style = bodyStyle)
            } else {
                val html = ArticleTemplate.document(
                    htmlBody = renderedHtml,
                    baseUrl = baseUrl,
                    fontSizeSp = fontSizeSp,
                    readingWidth = readingWidth,
                    translationMode = if (aiConfigured) translationMode else TranslationDisplayMode.ORIGINAL,
                    translations = bodyTranslations,
                    fontCss = ArticleFont.css(readingFont),
                    scriptNonce = scriptNonce,
                    dark = darkTheme,
                    readingThemeId = readingTheme.wire,
                )
                val highlightsJson = remember(highlights) { WebHighlighter.encodeHighlightsJson(highlights) }
                LaunchedEffect(highlightsJson, webViewRef) {
                    webViewRef?.evaluateJavascript(
                        "window.__folioHighlighter && window.__folioHighlighter.applyHighlights(${JSONObject.quote(highlightsJson)})",
                        null,
                    )
                }
                AndroidView(
                    factory = { ctx ->
                        ArticleWebView(ctx).apply {
                            settings.javaScriptEnabled = scriptNonce.isNotBlank()
                            settings.domStorageEnabled = false
                            settings.loadWithOverviewMode = true
                            settings.useWideViewPort = true
                            setBackgroundColor(ArticleTemplate.backgroundColorArgb(darkTheme, readingTheme.wire))
                            if (scriptNonce.isNotBlank()) {
                                addJavascriptInterface(
                                    FolioWebBridge(
                                        onSelection = { raw ->
                                            pendingSelection = WebHighlighter.parseSelectionJson(raw)
                                        },
                                        onHighlightTap = { hlId ->
                                            editingHighlight = highlights.firstOrNull { it.id == hlId }
                                        },
                                        onLayout = { raw ->
                                            layoutMetrics = WebHighlighter.parseLayoutMetricsJson(raw)
                                        },
                                    ),
                                    "FolioBridge",
                                )
                            }
                            webViewClient = object : WebViewClient() {
                                override fun shouldInterceptRequest(
                                    view: WebView,
                                    request: WebResourceRequest,
                                ) = ArticleFont.intercept(ctx, request.url?.toString().orEmpty())

                                override fun onPageFinished(view: WebView, url: String?) {
                                    super.onPageFinished(view, url)
                                    val latestJson = view.getTag(R.id.webview_highlights_tag) as? String ?: highlightsJson
                                    view.evaluateJavascript(
                                        "window.__folioHighlighter && window.__folioHighlighter.applyHighlights(${JSONObject.quote(latestJson)})",
                                        null,
                                    )
                                }
                            }
                            webViewRef = this
                        }
                    },
                    update = { wv ->
                        webViewRef = wv
                        wv.setBackgroundColor(ArticleTemplate.backgroundColorArgb(darkTheme, readingTheme.wire))
                        wv.setTag(R.id.webview_highlights_tag, highlightsJson)
                        val key = html
                        if (wv.tag != key) {
                            wv.tag = key
                            wv.loadDataWithBaseURL(baseUrl, html, "text/html", "UTF-8", null)
                        }
                    },
                    modifier = Modifier
                        .fillMaxWidth()
                        .wrapContentHeight()
                        .onGloballyPositioned { coords ->
                            webViewTopPx = coords.positionInParent().y
                        },
                )
            }
            if (view.showOriginalLink) {
                Spacer(Modifier.height(16.dp))
                OutlinedButton(
                    onClick = { openOriginal() },
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(48.dp),
                ) {
                    Icon(
                        Icons.AutoMirrored.Filled.OpenInNew,
                        contentDescription = null,
                        modifier = Modifier.size(18.dp),
                    )
                    Spacer(Modifier.width(8.dp))
                    Text(stringResource(R.string.action_show_original))
                }
            }
            Spacer(Modifier.height(FloatingToolbarSpace + 40.dp))
        }

        if (contentState != ArticleContentState.ERROR && scrollState.maxValue > 0) {
            ReadingTickRails(
                scrollFraction = scrollFraction,
                isScrolling = scrollState.isScrollInProgress,
                outlineTicks = outlineTicks,
                highlightTicks = highlightTicks,
                onJumpToFraction = { frac ->
                    val targetY = (frac * scrollState.maxValue).roundToInt().coerceIn(0, scrollState.maxValue)
                    scope.launch { scrollState.animateScrollTo(targetY) }
                },
                onJumpToBlock = { block, hlId -> jumpToBlock(block, hlId) },
                leftLabel = stringResource(R.string.tick_rail_progress),
                rightLabel = stringResource(R.string.tick_rail_outline),
                modifier = Modifier
                    .padding(top = innerPadding.calculateTopPadding())
                    .zIndex(1f),
                forceVisible = railsPinned,
            )
        }
        }
    }

    if (showHighlights) {
        HighlightsBottomSheet(
            highlights = highlights,
            onDismiss = { showHighlights = false },
            onJumpToHighlight = { hl ->
                showHighlights = false
                val block = hl.ranges.firstOrNull()?.block ?: 0
                jumpToBlock(block, hl.id)
            },
            onEditNote = { hl ->
                showHighlights = false
                editingHighlight = hl
            },
            onDeleteHighlight = { hl -> onDeleteHighlight(hl) },
        )
    }

    if (showNoteForPending && pendingSelection != null) {
        val sel = pendingSelection!!
        HighlightNoteDialog(
            quote = sel.quote,
            initialNote = "",
            initialColor = ReadLaterHighlight.DEFAULT_COLOR,
            isExisting = false,
            onDismiss = { showNoteForPending = false },
            onSave = { note, color ->
                onSaveHighlight(sel.ranges, sel.quote, color, note)
                showNoteForPending = false
                pendingSelection = null
                webViewRef?.evaluateJavascript(
                    "window.__folioHighlighter && window.__folioHighlighter.clearSelection()",
                    null,
                )
            },
        )
    }

    editingHighlight?.let { hl ->
        HighlightNoteDialog(
            quote = hl.quote,
            initialNote = hl.note,
            initialColor = hl.color,
            isExisting = true,
            onDismiss = { editingHighlight = null },
            onSave = { note, color ->
                onUpdateHighlight(hl, note, color)
                editingHighlight = null
            },
            onDelete = {
                onDeleteHighlight(hl)
                editingHighlight = null
            },
        )
    }

    if (showTextSize) {
        val widthLabels = listOf(
            stringResource(R.string.reading_width_narrow),
            stringResource(R.string.reading_width_medium),
            stringResource(R.string.reading_width_wide),
        )
        ReadingAppearanceSheet(
            theme = readingTheme,
            onThemeChange = {
                readingTheme = it
                appearanceStore.saveTheme(it)
            },
            fontSizeSp = fontSizeSp,
            onFontSizeChange = {
                fontSizeSp = it
                appearanceStore.saveFontSizeSp(it)
            },
            importedFonts = importedFonts,
            selectedFontId = selectedFontId,
            onSelectFont = { id ->
                selectedFontId = id
                readingFontStore.setSelected(id)
            },
            minFontSizeSp = ArticleTemplate.MIN_FONT_SIZE_SP,
            maxFontSizeSp = ArticleTemplate.MAX_FONT_SIZE_SP,
            onDismiss = { showTextSize = false },
            summaryEnabled = summaryVisible,
            onSummaryEnabledChange = { enabled ->
                summaryVisible = enabled
                manualSummaryRequested = enabled && !aiSettings.summaryAutoLong
            },
            translateEnabled = translationMode != TranslationDisplayMode.ORIGINAL,
            onTranslateEnabledChange = { enabled ->
                translationMode = if (enabled) {
                    if (aiSettings.translateMode == "target") TranslationDisplayMode.TRANSLATED_ONLY else TranslationDisplayMode.BILINGUAL
                } else {
                    TranslationDisplayMode.ORIGINAL
                }
            },
            translateMode = if (translationMode == TranslationDisplayMode.TRANSLATED_ONLY) "target" else "bilingual",
            onTranslateModeChange = { mode ->
                translationMode = if (mode == "target") TranslationDisplayMode.TRANSLATED_ONLY else TranslationDisplayMode.BILINGUAL
            },
        )
    }

    if (showChapters) {
        ModalBottomSheet(onDismissRequest = { showChapters = false }) {
            Column(Modifier.fillMaxWidth().padding(24.dp)) {
                Text(stringResource(R.string.action_chapters), style = MaterialTheme.typography.titleMedium)
                Spacer(Modifier.height(12.dp))
                val headings = remember(renderedHtml) {
                    WebHighlighter.stampBlockIndices(renderedHtml).headings
                }
                if (headings.isEmpty()) {
                    Text(stringResource(R.string.original_unavailable))
                } else {
                    headings.forEach { h ->
                        TextButton(
                            onClick = {
                                showChapters = false
                                val topCss = layoutMetrics?.blockTopsCss?.get(h.block)
                                val targetY = if (topCss != null) {
                                    (webViewTopPx + topCss * density.density - 24f * density.density)
                                        .roundToInt()
                                        .coerceIn(0, scrollState.maxValue)
                                } else {
                                    0
                                }
                                scope.launch { scrollState.animateScrollTo(targetY) }
                            },
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Text(h.title, modifier = Modifier.fillMaxWidth())
                        }
                    }
                }
                Spacer(Modifier.height(24.dp))
            }
        }
    }

    if (showMore) {
        ModalBottomSheet(
            onDismissRequest = { showMore = false },
            sheetState = rememberModalBottomSheetState(),
        ) {
            Column(Modifier.fillMaxWidth().padding(24.dp)) {
                if (feedTextAvailable && extractedTextAvailable) {
                    androidx.compose.material3.ListItem(
                        onClick = { preferFeedText = !preferFeedText },
                        leadingContent = {
                            Icon(
                                if (preferFeedText) Icons.AutoMirrored.Filled.Article else Icons.Filled.CloudDownload,
                                null,
                                Modifier.size(24.dp),
                            )
                        },
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(56.dp),
                    ) {
                        Text(
                            stringResource(
                                if (preferFeedText) R.string.action_show_full_text else R.string.action_show_feed_text,
                            ),
                        )
                    }
                }
                androidx.compose.material3.ListItem(
                    onClick = {
                        showMore = false
                        showChapters = true
                    },
                    leadingContent = {
                        Icon(Icons.AutoMirrored.Filled.List, null, Modifier.size(24.dp))
                    },
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(56.dp),
                ) {
                    Text(stringResource(R.string.action_chapters))
                }
                androidx.compose.material3.ListItem(
                    onClick = {
                        showMore = false
                        showHighlights = true
                    },
                    leadingContent = {
                        Icon(Icons.Filled.EditNote, null, Modifier.size(24.dp))
                    },
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(56.dp),
                ) {
                    Text(stringResource(R.string.highlight_list_title, highlights.size))
                }
                if (view.showOriginalLink) {
                    androidx.compose.material3.ListItem(
                        onClick = {
                            showMore = false
                            openOriginal()
                        },
                        leadingContent = {
                            Icon(Icons.AutoMirrored.Filled.OpenInNew, null, Modifier.size(24.dp))
                        },
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(56.dp),
                    ) {
                        Text(stringResource(R.string.action_show_original))
                    }
                }
                androidx.compose.material3.ListItem(
                    onClick = {
                        showMore = false
                        val shareText = if (article.link.isNotBlank()) {
                            "${article.title}\n${article.link}"
                        } else {
                            article.id
                        }
                        val send = Intent(Intent.ACTION_SEND).apply {
                            type = "text/plain"
                            putExtra(Intent.EXTRA_TEXT, shareText)
                        }
                        context.startActivity(Intent.createChooser(send, shareLabel))
                    },
                    leadingContent = {
                        Icon(Icons.Filled.Share, null, Modifier.size(24.dp))
                    },
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(56.dp),
                ) {
                    Text(stringResource(R.string.action_share))
                }
                if (!isReadLater && view.showOriginalLink) {
                    androidx.compose.material3.ListItem(
                        onClick = {
                            showMore = false
                            onSaveToReadLater()
                        },
                        leadingContent = {
                            Icon(
                                if (isSavedInReadLater) Icons.Filled.BookmarkAdded else Icons.Filled.BookmarkBorder,
                                null,
                                Modifier.size(24.dp),
                            )
                        },
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(56.dp),
                    ) {
                        Text(
                            stringResource(
                                if (isSavedInReadLater) R.string.read_later_saved_badge else R.string.action_save_to_read_later,
                            ),
                        )
                    }
                }
                if (isReadLater) {
                    androidx.compose.material3.ListItem(
                        onClick = {
                            showMore = false
                            onDeleteReadLater()
                        },
                        leadingContent = {
                            Icon(
                                Icons.Filled.Delete,
                                null,
                                Modifier.size(24.dp),
                                tint = MaterialTheme.colorScheme.error,
                            )
                        },
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(56.dp),
                    ) {
                        Text(
                            stringResource(R.string.read_later_delete),
                            color = MaterialTheme.colorScheme.error,
                        )
                    }
                }
                if (article.link.isNotBlank()) {
                    androidx.compose.material3.ListItem(
                        onClick = {
                            val clipboard = context.getSystemService(android.content.ClipboardManager::class.java)
                            if (clipboard != null) {
                                clipboard.setPrimaryClip(android.content.ClipData.newPlainText("article-title", article.title))
                                showMore = false
                                scope.launch { snackbarHostState.showSnackbar(titleCopiedLabel) }
                            }
                        },
                        leadingContent = {
                            Icon(Icons.Filled.ContentCopy, null, Modifier.size(24.dp))
                        },
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(56.dp),
                    ) {
                        Text(stringResource(R.string.action_copy_title))
                    }
                }
                if (article.link.isNotBlank()) {
                    androidx.compose.material3.ListItem(
                        onClick = {
                            val clipboard = context.getSystemService(android.content.ClipboardManager::class.java)
                            if (clipboard != null) {
                                clipboard.setPrimaryClip(android.content.ClipData.newPlainText("article-link", article.link))
                                showMore = false
                                scope.launch { snackbarHostState.showSnackbar(linkCopiedLabel) }
                            }
                        },
                        leadingContent = {
                            Icon(Icons.Filled.ContentCopy, null, Modifier.size(24.dp))
                        },
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(56.dp),
                    ) {
                        Text(stringResource(R.string.action_copy_link))
                    }
                }
                androidx.compose.material3.ListItem(
                    onClick = {
                        val clipboard = context.getSystemService(android.content.ClipboardManager::class.java)
                        if (clipboard != null) {
                            clipboard.setPrimaryClip(android.content.ClipData.newPlainText("article-id", article.id))
                            showMore = false
                            scope.launch { snackbarHostState.showSnackbar(idCopiedLabel) }
                        }
                    },
                    leadingContent = {
                        Icon(Icons.Filled.ContentCopy, null, Modifier.size(24.dp))
                    },
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(56.dp),
                ) {
                    Text(stringResource(R.string.action_copy_id))
                }
                Spacer(Modifier.height(24.dp))
            }
        }
    }
}
