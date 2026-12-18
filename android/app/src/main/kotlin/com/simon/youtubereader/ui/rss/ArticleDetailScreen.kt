package com.simon.youtubereader.ui.rss

import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.net.Uri
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.wrapContentHeight
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Article
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.OpenInNew
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.CloudDownload
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.FormatSize
import androidx.compose.material.icons.filled.List
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.filled.Share
import androidx.compose.material.icons.filled.Star
import androidx.compose.material.icons.filled.StarBorder
import androidx.compose.material3.BottomSheetDefaults
import androidx.compose.material3.ButtonGroup
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ButtonGroupDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExperimentalMaterial3ExpressiveApi
import androidx.compose.material3.HorizontalFloatingToolbar
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.viewinterop.AndroidView
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import com.simon.youtubereader.data.ArticleContentState
import com.simon.youtubereader.data.FullTextFetchPhase
import com.simon.youtubereader.ui.rss.ArticleTemplate
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.zIndex
import com.simon.youtubereader.R
import com.simon.youtubereader.data.ArticleItem
import com.simon.youtubereader.data.ReadingFontStore
import com.simon.youtubereader.ui.NetworkThumbnail
import com.simon.youtubereader.ui.readingFontFamily
import com.simon.youtubereader.ui.relativeTime
import kotlinx.coroutines.launch

/** Space the bottom floating toolbar occupies, shared by the scroll padding and the snackbar. */
private val FloatingToolbarSpace = 96.dp
private const val KEY_TEXT_SIZE = "text_size"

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
        ArticleReaderStatus.FETCHED -> Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Icon(
                Icons.Filled.CheckCircle,
                contentDescription = null,
                modifier = Modifier.size(18.dp),
                tint = MaterialTheme.colorScheme.primary,
            )
            Text(
                stringResource(R.string.full_text_fetched),
                style = bodyStyle,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        ArticleReaderStatus.NONE -> Unit
    }
    Spacer(Modifier.height(8.dp))
}

/**
 * A WebView that measures to its full content height, so the surrounding
 * scrolling column owns the only scroll. JavaScript stays off, so the height
 * comes from layout alone; ArticleTemplate's reserved image ratios keep that
 * height steady while pictures load, and a picture that fails keeps its
 * reserved box as the placeholder instead of collapsing.
 */
private class ArticleWebView(context: Context) : WebView(context) {
    override fun onMeasure(widthSpec: Int, heightSpec: Int) {
        super.onMeasure(widthSpec, MeasureSpec.makeMeasureSpec(0, MeasureSpec.UNSPECIFIED))
    }
}

@OptIn(ExperimentalMaterial3Api::class, ExperimentalMaterial3ExpressiveApi::class)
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
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val readerPrefs = remember {
        context.getSharedPreferences("reader", android.content.Context.MODE_PRIVATE)
    }
    val readingFont = remember { ReadingFontStore(context).selectedFont() }
    val readingFace = remember(readingFont?.id) { readingFontFamily(readingFont) }
    var showTextSize by remember { mutableStateOf(false) }
    var showMore by remember { mutableStateOf(false) }
    var showChapters by remember { mutableStateOf(false) }
    var preferFeedText by rememberSaveable { mutableStateOf(false) }
    var textSize by rememberSaveable { mutableIntStateOf(readerPrefs.getInt(KEY_TEXT_SIZE, 1)) }
    val bodyStyle = when (textSize) {
        0 -> MaterialTheme.typography.bodySmall
        2 -> MaterialTheme.typography.bodyLarge
        else -> MaterialTheme.typography.bodyMedium
    }
    val view = ArticleDetailUi.view(article, fullTextPhase)
    val smallLabel = stringResource(R.string.text_size_small)
    val mediumLabel = stringResource(R.string.text_size_medium)
    val largeLabel = stringResource(R.string.text_size_large)
    val shareLabel = stringResource(R.string.action_share)
    val idCopiedLabel = stringResource(R.string.id_copied)
    val linkCopiedLabel = stringResource(R.string.link_copied)
    val titleCopiedLabel = stringResource(R.string.title_copied)
    val linkUnavailableLabel = stringResource(R.string.error_open_link)
    val fetchingLabel = stringResource(R.string.full_text_fetching)
    LaunchedEffect(textSize) {
        readerPrefs.edit().putInt(KEY_TEXT_SIZE, textSize).apply()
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

    Scaffold(
        modifier = modifier.fillMaxSize(),
        snackbarHost = {
            SnackbarHost(
                hostState = snackbarHostState,
                modifier = Modifier
                    .navigationBarsPadding()
                    .padding(bottom = FloatingToolbarSpace),
            )
        },
        topBar = {
            TopAppBar(
                title = { Text(stringResource(R.string.article_detail_title)) },
                navigationIcon = {
                    IconButton(onClick = onBack, modifier = Modifier.padding(12.dp)) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, stringResource(R.string.action_back))
                    }
                },
            )
        },
    ) { innerPadding ->
        Box(Modifier.fillMaxSize()) {
        // Declared before content for focus order, per the FloatingToolbar sample.
        HorizontalFloatingToolbar(
            expanded = true,
            modifier = Modifier
                .align(Alignment.BottomCenter)
                .navigationBarsPadding()
                .padding(bottom = 16.dp)
                .zIndex(1f),
        ) {
            IconButton(onClick = onMarkRead, enabled = !isRead) {
                Icon(Icons.Filled.CheckCircle, stringResource(R.string.action_mark_read))
            }
            IconButton(onClick = { onStar(!isStarred) }) {
                Icon(
                    if (isStarred) Icons.Filled.Star else Icons.Filled.StarBorder,
                    stringResource(R.string.action_star),
                )
            }
            IconButton(
                onClick = { openOriginal() },
                enabled = view.showOriginalLink,
            ) {
                Icon(Icons.AutoMirrored.Filled.OpenInNew, stringResource(R.string.action_show_original))
            }
            IconButton(
                onClick = { onFetchFullText(article) },
                enabled = fullTextPhase != FullTextFetchPhase.FETCHING,
            ) {
                when (view.status) {
                    ArticleReaderStatus.FETCHING -> CircularProgressIndicator(
                        modifier = Modifier
                            .size(20.dp)
                            .semantics { contentDescription = fetchingLabel },
                        strokeWidth = 2.dp,
                    )
                    ArticleReaderStatus.FAILED -> Icon(
                        Icons.Filled.CloudDownload,
                        contentDescription = stringResource(R.string.full_text_failed),
                        tint = MaterialTheme.colorScheme.error,
                    )
                    ArticleReaderStatus.FETCHED, ArticleReaderStatus.NONE -> Icon(
                        Icons.Filled.CloudDownload,
                        contentDescription = stringResource(R.string.action_fetch_full_text),
                    )
                }
            }
            IconButton(onClick = { showTextSize = true }) {
                Icon(Icons.Filled.FormatSize, stringResource(R.string.text_size))
            }
            IconButton(onClick = {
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
            }) {
                Icon(Icons.Filled.Share, stringResource(R.string.action_share))
            }
            IconButton(onClick = { showMore = true }) {
                Icon(Icons.Filled.MoreVert, stringResource(R.string.action_more))
            }
            IconButton(onClick = { showChapters = true }) {
                Icon(Icons.Filled.List, stringResource(R.string.action_chapters))
            }
        }

        Column(
            modifier = Modifier
                .fillMaxSize()
                .verticalScroll(rememberScrollState())
                .padding(innerPadding)
                .padding(horizontal = 24.dp),
        ) {
            Spacer(Modifier.height(16.dp))
            val sourceLine = buildString {
                append(article.sourceTitle.ifBlank { stringResource(R.string.source_label) })
                if (article.publishedAt.isNotBlank()) {
                    append(" · ")
                    append(relativeTime(article.publishedAt))
                }
            }
            Text(
                sourceLine,
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Spacer(Modifier.height(8.dp))
            Text(
                article.title,
                style = MaterialTheme.typography.headlineMedium.copy(fontFamily = readingFace),
                maxLines = 3,
                overflow = TextOverflow.Ellipsis,
            )
            if (article.author.isNotBlank()) {
                Spacer(Modifier.height(6.dp))
                Text(
                    article.author,
                    style = MaterialTheme.typography.labelLarge,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            if (article.heroImageUrl.isNotBlank()) {
                Spacer(Modifier.height(16.dp))
                Surface(
                    shape = MaterialTheme.shapes.medium,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    NetworkThumbnail(article.heroImageUrl, placeholderIcon = null)
                }
            }
            Spacer(Modifier.height(16.dp))
            val templateIndex = when (textSize) { 0 -> 0; 2 -> 4; else -> 2 }
            ArticleReaderStatusLine(view.status, bodyStyle) { onFetchFullText(article) }
            if (contentState == ArticleContentState.ERROR) {
                Text(stringResource(R.string.original_unavailable), style = bodyStyle)
            } else {
                val html = ArticleTemplate.document(
                    renderedHtml,
                    baseUrl,
                    templateIndex,
                    ArticleFont.css(readingFont),
                )
                AndroidView(
                    factory = { ctx ->
                        ArticleWebView(ctx).apply {
                            // Article markup is sanitised and must never run code:
                            // JavaScript stays off, and a failed picture keeps the
                            // reserved box ArticleTemplate gives every image.
                            settings.javaScriptEnabled = false
                            settings.domStorageEnabled = false
                            settings.loadWithOverviewMode = true
                            settings.useWideViewPort = true
                            setBackgroundColor(0)
                            webViewClient = object : WebViewClient() {
                                override fun shouldInterceptRequest(
                                    view: WebView,
                                    request: WebResourceRequest,
                                ) = ArticleFont.intercept(ctx, request.url?.toString().orEmpty())
                            }
                        }
                    },
                    update = { wv ->
                        val key = html
                        if (wv.tag != key) {
                            wv.tag = key
                            wv.loadDataWithBaseURL(baseUrl, html, "text/html", "UTF-8", null)
                        }
                    },
                    modifier = Modifier
                        .fillMaxWidth()
                        .wrapContentHeight(),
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
            Spacer(Modifier.height(FloatingToolbarSpace))
        }
        }
    }

    if (showTextSize) {
        ModalBottomSheet(onDismissRequest = { showTextSize = false }) {
            Column(
                Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 24.dp, vertical = 16.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                BottomSheetDefaults.DragHandle()
                Text(stringResource(R.string.text_size), style = MaterialTheme.typography.titleMedium)
                ButtonGroup(
                    overflowIndicator = { ButtonGroupDefaults.OverflowIndicator(it) },
                ) {
                    toggleableItem(
                        checked = textSize == 0,
                        label = smallLabel,
                        onCheckedChange = { if (it) textSize = 0 },
                    )
                    toggleableItem(
                        checked = textSize == 1,
                        label = mediumLabel,
                        onCheckedChange = { if (it) textSize = 1 },
                    )
                    toggleableItem(
                        checked = textSize == 2,
                        label = largeLabel,
                        onCheckedChange = { if (it) textSize = 2 },
                    )
                }
                Spacer(Modifier.height(24.dp))
            }
        }
    }

    if (showChapters) {
        ModalBottomSheet(onDismissRequest = { showChapters = false }) {
            Column(Modifier.fillMaxWidth().padding(24.dp)) {
                BottomSheetDefaults.DragHandle()
                Spacer(Modifier.height(12.dp))
                Text(stringResource(R.string.action_chapters), style = MaterialTheme.typography.titleMedium)
                Spacer(Modifier.height(12.dp))
                val headings = Regex("<h[1-3][^>]*>(.*?)</h[1-3]>", RegexOption.IGNORE_CASE)
                    .findAll(renderedHtml)
                    .map { it.groupValues[1].replace(Regex("<[^>]+>"), "").trim() }
                    .filter { it.isNotBlank() }
                    .toList()
                if (headings.isEmpty()) {
                    Text(stringResource(R.string.original_unavailable))
                } else {
                    headings.forEach { h ->
                        TextButton(onClick = { showChapters = false }, modifier = Modifier.fillMaxWidth()) {
                            Text(h, modifier = Modifier.fillMaxWidth())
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
                BottomSheetDefaults.DragHandle()
                Spacer(Modifier.height(12.dp))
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
