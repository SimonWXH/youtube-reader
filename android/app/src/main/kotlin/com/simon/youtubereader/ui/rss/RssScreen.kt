package com.simon.youtubereader.ui.rss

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
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Article
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Tune
import androidx.compose.material.icons.outlined.Warning
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.material3.rememberTopAppBarState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.simon.youtubereader.R
import com.simon.youtubereader.data.ArticleItem
import com.simon.youtubereader.data.FeedError
import com.simon.youtubereader.ui.ReadDot
import com.simon.youtubereader.ui.StatePane
import com.simon.youtubereader.ui.Status
import com.simon.youtubereader.ui.WorkspaceUiState
import com.simon.youtubereader.ui.relativeTime

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun RssScreen(
    state: WorkspaceUiState,
    onOpenArticle: (String) -> Unit,
    onChooseFolder: () -> Unit,
    onRefresh: () -> Unit,
    onQueryChange: (String) -> Unit,
    onUnreadOnlyChange: (Boolean) -> Unit,
    onClearFilters: () -> Unit,
    onToggleFeedFullText: (String, Boolean) -> Unit = { _, _ -> },
    feedFullTextEnabled: (String) -> Boolean = { true },
    modifier: Modifier = Modifier,
) {
    val scrollBehavior = TopAppBarDefaults.pinnedScrollBehavior(rememberTopAppBarState())
    val listState = rememberLazyListState()
    val snapshot = state.snapshot
    val readIds = snapshot?.readArticleIds.orEmpty()
    val unsupportedFormatLabel = stringResource(R.string.rss_unsupported_format)
    val articles = state.articles
    val starredIds = snapshot?.starredArticleIds.orEmpty()
    val now = System.currentTimeMillis()
    val todayCutoff = now - 24L * 60 * 60 * 1000
    val todayCount = articles.count { !readIds.contains(it.id) && it.publishedAtMillis in 1..Long.MAX_VALUE && it.publishedAtMillis >= todayCutoff }
    val allUnreadCount = articles.count { !readIds.contains(it.id) }
    val starredCount = articles.count { starredIds.contains(it.id) }
    var showFeeds by remember { mutableStateOf(false) }

    Column(modifier = modifier.fillMaxSize()) {
        TopAppBar(
            title = { Text(stringResource(R.string.title_rss)) },
            actions = {
                IconButton(onClick = onRefresh, enabled = !state.rssRefreshing) {
                    Icon(Icons.Filled.Refresh, stringResource(R.string.action_refresh))
                }
                IconButton(onClick = { showFeeds = true }) {
                    Icon(
                        Icons.Filled.Tune,
                        stringResource(R.string.rss_feed_full_text_default),
                    )
                }
            },
            scrollBehavior = scrollBehavior,
        )
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp, vertical = 8.dp),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Card(
                modifier = Modifier.weight(1f).height(64.dp),
                colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
            ) {
                Column(
                    modifier = Modifier.fillMaxSize().padding(8.dp),
                    verticalArrangement = Arrangement.Center,
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    Text(text = todayCount.toString(), style = MaterialTheme.typography.titleLarge)
                    Text(text = stringResource(R.string.smart_feed_today), style = MaterialTheme.typography.labelSmall)
                }
            }
            Card(
                modifier = Modifier.weight(1f).height(64.dp),
                colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
            ) {
                Column(
                    modifier = Modifier.fillMaxSize().padding(8.dp),
                    verticalArrangement = Arrangement.Center,
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    Text(text = allUnreadCount.toString(), style = MaterialTheme.typography.titleLarge)
                    Text(text = stringResource(R.string.smart_feed_all_unread), style = MaterialTheme.typography.labelSmall)
                }
            }
            Card(
                modifier = Modifier.weight(1f).height(64.dp),
                colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
            ) {
                Column(
                    modifier = Modifier.fillMaxSize().padding(8.dp),
                    verticalArrangement = Arrangement.Center,
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    Text(text = starredCount.toString(), style = MaterialTheme.typography.titleLarge)
                    Text(text = stringResource(R.string.smart_feed_starred), style = MaterialTheme.typography.labelSmall)
                }
            }
        }
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            FilterChip(
                selected = state.unreadOnly,
                onClick = { onUnreadOnlyChange(true) },
                label = { Text(stringResource(R.string.filter_unread)) },
                modifier = Modifier.height(48.dp),
            )
            FilterChip(
                selected = !state.unreadOnly,
                onClick = { onUnreadOnlyChange(false) },
                label = { Text(stringResource(R.string.filter_all)) },
                modifier = Modifier.height(48.dp),
            )
            OutlinedTextField(
                value = state.query,
                onValueChange = onQueryChange,
                placeholder = { Text(stringResource(R.string.search_hint)) },
                singleLine = true,
                modifier = Modifier
                    .weight(1f)
                    .height(56.dp),
            )
        }

        when (state.status) {
            Status.Loading -> StatePane(
                icon = { CircularProgressIndicator() },
                title = stringResource(R.string.loading_articles),
                body = "",
            )
            Status.Offline -> StatePane(
                icon = { Icon(Icons.AutoMirrored.Filled.Article, null, Modifier.size(32.dp)) },
                title = stringResource(R.string.offline_title),
                body = stringResource(
                    if (state.sessionOnlyFolder) R.string.offline_body_session else R.string.offline_body,
                ),
                primaryLabel = stringResource(R.string.action_choose_folder),
                onPrimary = onChooseFolder,
            )
            Status.Error -> StatePane(
                icon = { Icon(Icons.AutoMirrored.Filled.Article, null, Modifier.size(32.dp)) },
                title = stringResource(R.string.error_sync_title),
                body = stringResource(R.string.error_sync_body),
                reason = state.reason,
                primaryLabel = stringResource(R.string.action_retry),
                onPrimary = onRefresh,
            )
            Status.EmptySetup -> StatePane(
                icon = { Icon(Icons.AutoMirrored.Filled.Article, null, Modifier.size(32.dp)) },
                title = stringResource(R.string.empty_setup_title),
                body = stringResource(R.string.empty_setup_body_rss),
                primaryLabel = stringResource(R.string.action_choose_folder),
                onPrimary = onChooseFolder,
            )
            Status.FilteredEmpty -> PullToRefreshBox(
                isRefreshing = state.rssRefreshing,
                onRefresh = onRefresh,
                modifier = Modifier.fillMaxSize(),
            ) {
                val unreadEmpty = state.query.isBlank() && state.unreadOnly
                StatePane(
                    icon = { Icon(Icons.AutoMirrored.Filled.Article, null, Modifier.size(32.dp)) },
                    title = stringResource(
                        if (unreadEmpty) R.string.empty_unread_rss_title else R.string.empty_filtered_rss_title,
                    ),
                    body = stringResource(
                        if (unreadEmpty) R.string.empty_unread_rss_body else R.string.empty_filtered_rss_body,
                    ),
                    primaryLabel = stringResource(
                        if (unreadEmpty) R.string.show_all_articles else R.string.clear_filters,
                    ),
                    onPrimary = onClearFilters,
                )
            }
            Status.Ready -> PullToRefreshBox(
                isRefreshing = state.rssRefreshing,
                onRefresh = onRefresh,
                modifier = Modifier.fillMaxSize(),
            ) {
                if (articles.isEmpty()) {
                    when {
                        state.rssFeedsCount == 0 -> StatePane(
                            icon = { Icon(Icons.AutoMirrored.Filled.Article, null, Modifier.size(32.dp)) },
                            title = stringResource(R.string.empty_rss_feeds_title),
                            body = stringResource(R.string.empty_rss_feeds_body),
                        )
                        state.rssRefreshing -> StatePane(
                            icon = { CircularProgressIndicator() },
                            title = stringResource(R.string.loading_articles),
                            body = "",
                        )
                        state.rssFeedErrors.isNotEmpty() -> StatePane(
                            icon = {
                                Icon(
                                    Icons.Outlined.Warning,
                                    null,
                                    Modifier.size(32.dp),
                                    tint = MaterialTheme.colorScheme.error,
                                )
                            },
                            title = stringResource(R.string.rss_all_feeds_failed_title),
                            body = stringResource(R.string.rss_all_feeds_failed_body),
                            reason = state.rssFeedErrors.joinToString("\n") {
                                feedErrorLine(it, unsupportedFormatLabel)
                            },
                            primaryLabel = stringResource(R.string.action_retry),
                            onPrimary = onRefresh,
                        )
                        else -> StatePane(
                            icon = { Icon(Icons.AutoMirrored.Filled.Article, null, Modifier.size(32.dp)) },
                            title = stringResource(R.string.empty_rss_title),
                            body = stringResource(R.string.empty_rss_body),
                            primaryLabel = stringResource(R.string.action_refresh),
                            onPrimary = onRefresh,
                        )
                    }
                } else {
                    LazyColumn(
                        state = listState,
                        modifier = Modifier
                            .fillMaxSize()
                            .nestedScroll(scrollBehavior.nestedScrollConnection),
                        verticalArrangement = Arrangement.spacedBy(4.dp),
                    ) {
                        if (state.rssFeedErrors.isNotEmpty()) {
                            item(key = "rss-feed-errors") {
                                FeedErrorsBanner(
                                    errors = state.rssFeedErrors,
                                    unsupportedFormatLabel = unsupportedFormatLabel,
                                    onRetry = onRefresh,
                                )
                            }
                        }
                        items(items = articles, key = { it.id }) { article ->
                            ArticleRow(
                                article = article,
                                read = readIds.contains(article.id),
                                onClick = { onOpenArticle(article.id) },
                            )
                        }
                        item { Spacer(Modifier.height(16.dp)) }
                    }
                }
            }
        }
    }

    if (showFeeds) {
        ModalBottomSheet(onDismissRequest = { showFeeds = false }) {
            Column(Modifier.fillMaxWidth().padding(24.dp)) {
                Text(stringResource(R.string.rss_feed_full_text_default), style = MaterialTheme.typography.titleMedium)
                Spacer(Modifier.height(12.dp))
                val feeds = state.snapshot?.feeds.orEmpty()
                if (feeds.isEmpty()) {
                    Text(
                        stringResource(R.string.empty_rss_feeds_title),
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                feeds.forEach { feed ->
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(feed.title, modifier = Modifier.weight(1f))
                        Switch(
                            checked = feedFullTextEnabled(feed.id),
                            onCheckedChange = { onToggleFeedFullText(feed.id, it) },
                        )
                    }
                }
                Spacer(Modifier.height(24.dp))
            }
        }
    }
}

private fun feedErrorLine(error: FeedError, unsupportedFormatLabel: String): String =
    "${error.feedTitle}: " + if (error.unsupportedFormat) unsupportedFormatLabel else error.message

@Composable
private fun FeedErrorsBanner(
    errors: List<FeedError>,
    unsupportedFormatLabel: String,
    onRetry: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Surface(
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 8.dp)
            .semantics { liveRegion = LiveRegionMode.Polite },
        color = MaterialTheme.colorScheme.errorContainer,
        contentColor = MaterialTheme.colorScheme.onErrorContainer,
        shape = MaterialTheme.shapes.medium,
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 12.dp, vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Icon(
                Icons.Outlined.Warning,
                contentDescription = null,
                modifier = Modifier.size(20.dp),
            )
            Spacer(Modifier.width(8.dp))
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = stringResource(R.string.rss_feed_errors_title),
                    style = MaterialTheme.typography.labelLarge,
                )
                Text(
                    text = errors.joinToString(" · ") { feedErrorLine(it, unsupportedFormatLabel) },
                    style = MaterialTheme.typography.bodySmall,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            TextButton(onClick = onRetry, modifier = Modifier.height(48.dp)) {
                Text(stringResource(R.string.action_retry))
            }
        }
    }
}

@Composable
private fun ArticleRow(article: ArticleItem, read: Boolean, onClick: () -> Unit, modifier: Modifier = Modifier) {
    ListItem(
        onClick = onClick,
        leadingContent = {
            Surface(
                shape = MaterialTheme.shapes.small,
                color = MaterialTheme.colorScheme.tertiaryContainer,
                modifier = Modifier.size(24.dp),
            ) {
                Box(contentAlignment = Alignment.Center) {
                    Text(
                        (article.sourceTitle.take(1).ifBlank { "R" }).uppercase(),
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onTertiaryContainer,
                    )
                }
            }
        },
        trailingContent = { ReadDot(read = read) },
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = 4.dp),
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Text(
                article.title,
                style = MaterialTheme.typography.titleMedium,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    article.sourceTitle.ifBlank { stringResource(R.string.source_label) },
                    style = MaterialTheme.typography.labelMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                if (article.publishedAt.isNotBlank()) {
                    Spacer(Modifier.width(8.dp))
                    Text(
                        relativeTime(article.publishedAt),
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                    )
                }
            }
        }
    }
}
