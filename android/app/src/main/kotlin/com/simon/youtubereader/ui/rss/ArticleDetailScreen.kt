package com.simon.youtubereader.ui.rss

import android.content.ActivityNotFoundException
import android.content.Intent
import android.net.Uri
import android.os.Handler
import android.os.Looper
import android.webkit.JavascriptInterface
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.OpenInNew
import androidx.compose.material.icons.filled.BrokenImage
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.CloudDownload
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.FormatSize
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.filled.Share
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
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.viewinterop.AndroidView
import android.webkit.WebView
import com.simon.youtubereader.data.ArticleContentState
import com.simon.youtubereader.data.FullTextFetchPhase
import com.simon.youtubereader.ui.rss.ArticleTemplate
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.zIndex
import com.simon.youtubereader.R
import com.simon.youtubereader.data.ArticleItem
import com.simon.youtubereader.ui.NetworkThumbnail
import com.simon.youtubereader.ui.relativeTime
import kotlinx.coroutines.launch

/** Space the bottom floating toolbar occupies, shared by the scroll padding and the snackbar. */
private val FloatingToolbarSpace = 96.dp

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

/** Bridge name shared with the failure listener injected into the article document. */
private const val IMAGE_ERROR_BRIDGE = "ArticleImageError"

private data class FailedImage(val src: String, val alt: String)

/** WebView calls back off the main thread; Compose snapshot state must be edited on it. */
private class ImageErrorBridge(private val report: (String, String) -> Unit) {
    @JavascriptInterface
    fun imageError(src: String, alt: String) {
        Handler(Looper.getMainLooper()).post { report(src, alt) }
    }
}

/**
 * WebView exposes no image-error event to native code, so the sanitised document
 * reports failed images itself. The load scan also catches failures that happened
 * before the capture-phase listener was installed.
 */
private val IMAGE_ERROR_SCRIPT = """
    <script>
    (function () {
      function report(img) {
        if (!img || img.getAttribute('data-ytr-reported')) return;
        img.setAttribute('data-ytr-reported', '1');
        var src = img.currentSrc || img.src || '';
        var alt = img.getAttribute('alt') || '';
        try { window.$IMAGE_ERROR_BRIDGE.imageError(src, alt); } catch (e) {}
      }
      document.addEventListener('error', function (e) {
        var t = e.target;
        if (t && t.tagName && t.tagName.toLowerCase() === 'img') report(t);
      }, true);
      function scan() {
        var imgs = document.getElementsByTagName('img');
        for (var i = 0; i < imgs.length; i++) {
          var img = imgs[i];
          if (img.complete && img.naturalWidth === 0) report(img);
        }
      }
      if (document.readyState === 'complete') scan();
      else window.addEventListener('load', scan);
    })();
    </script>
""".trimIndent()

@OptIn(ExperimentalMaterial3Api::class, ExperimentalMaterial3ExpressiveApi::class)
@Composable
fun ArticleDetailScreen(
    article: ArticleItem,
    isRead: Boolean,
    snackbarHostState: SnackbarHostState,
    onBack: () -> Unit,
    onMarkRead: () -> Unit,
    onFetchFullText: (ArticleItem) -> Unit = {},
    fullTextPhase: FullTextFetchPhase = FullTextFetchPhase.SETTLED,
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var showTextSize by remember { mutableStateOf(false) }
    var showMore by remember { mutableStateOf(false) }
    var textSize by remember { mutableIntStateOf(1) }
    val failedImages = remember { mutableStateListOf<FailedImage>() }
    LaunchedEffect(article.id) { failedImages.clear() }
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
    val linkUnavailableLabel = stringResource(R.string.error_open_link)
    val fetchingLabel = stringResource(R.string.full_text_fetching)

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
            IconButton(onClick = {}, enabled = false) {
                Icon(Icons.Filled.StarBorder, stringResource(R.string.action_star))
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
                style = MaterialTheme.typography.headlineMedium,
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
            val renderedHtml = when (view.bodySource) {
                ArticleBodySource.EXTRACTED -> article.renderedHtml
                ArticleBodySource.FEED -> article.feedRenderedHtml.ifBlank {
                    article.renderedHtml.ifBlank { article.summary }
                }
                ArticleBodySource.UNAVAILABLE -> ""
            }
            val baseUrl = when (view.bodySource) {
                ArticleBodySource.EXTRACTED -> article.baseUrl.ifBlank { article.link }
                ArticleBodySource.FEED -> article.feedBaseUrl.ifBlank { article.link }
                ArticleBodySource.UNAVAILABLE -> ""
            }
            val contentState = when (view.bodySource) {
                ArticleBodySource.EXTRACTED -> ArticleContentState.EXTRACTED
                ArticleBodySource.FEED -> ArticleContentState.FEED_CONTENT
                ArticleBodySource.UNAVAILABLE -> ArticleContentState.ERROR
            }
            ArticleReaderStatusLine(view.status, bodyStyle) { onFetchFullText(article) }
            if (contentState == ArticleContentState.ERROR) {
                Text(stringResource(R.string.original_unavailable), style = bodyStyle)
            } else {
                val html = ArticleTemplate.document(renderedHtml, baseUrl, templateIndex)
                    .replace("</body>", "$IMAGE_ERROR_SCRIPT\n</body>")
                AndroidView(
                    factory = { ctx ->
                        WebView(ctx).apply {
                            // Feed markup is sanitised and script-free; JS only runs the failure listener.
                            settings.javaScriptEnabled = true
                            settings.domStorageEnabled = false
                            settings.loadWithOverviewMode = true
                            settings.useWideViewPort = true
                            addJavascriptInterface(
                                ImageErrorBridge { src, alt ->
                                    if (failedImages.none { it.src == src }) {
                                        failedImages.add(FailedImage(src, alt))
                                    }
                                },
                                IMAGE_ERROR_BRIDGE,
                            )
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
                        .height(600.dp),
                )
                for (failed in failedImages) {
                    Spacer(Modifier.height(12.dp))
                    Surface(
                        shape = RoundedCornerShape(8.dp),
                        color = MaterialTheme.colorScheme.surfaceContainer,
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Column(
                            modifier = Modifier.padding(16.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            Icon(
                                Icons.Filled.BrokenImage,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                            Text(
                                stringResource(
                                    R.string.image_load_failed,
                                    failed.alt.ifBlank { failed.src },
                                ),
                                style = MaterialTheme.typography.bodyMedium,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                textAlign = TextAlign.Center,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                            )
                            OutlinedButton(
                                onClick = { openUrl(failed.src) },
                                modifier = Modifier.fillMaxWidth().height(48.dp),
                            ) {
                                Text(stringResource(R.string.action_open_original_image))
                            }
                        }
                    }
                }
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

    if (showMore) {
        ModalBottomSheet(
            onDismissRequest = { showMore = false },
            sheetState = rememberModalBottomSheetState(),
        ) {
            Column(Modifier.fillMaxWidth().padding(24.dp)) {
                BottomSheetDefaults.DragHandle()
                Spacer(Modifier.height(12.dp))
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
