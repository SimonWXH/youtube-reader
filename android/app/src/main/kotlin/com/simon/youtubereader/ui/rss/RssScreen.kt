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
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.automirrored.filled.OpenInNew
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.Tune
import androidx.compose.material.icons.outlined.Warning
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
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
import androidx.compose.runtime.saveable.rememberSaveable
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
    modifier: Modifier = Modifier,
    onToggleFeedFullText: (String, Boolean) -> Unit = { _, _ -> },
    feedFullTextEnabled: (String) -> Boolean = { true },
    onMarkArticlesRead: (List<String>) -> Unit = {},
    onSubscribeFeed: (String) -> Unit = {},
    onUnsubscribeFeed: (com.simon.youtubereader.data.SyncedFeed) -> Unit = {},
    onCreateGroup: (String) -> Unit = {},
    onDeleteGroup: (com.simon.youtubereader.data.SyncedRssGroup) -> Unit = {},
    onRenameFeed: (com.simon.youtubereader.data.SyncedFeed, String) -> Unit = { _, _ -> },
    onMoveFeedToGroup: (String, String?, String?) -> Unit = { _, _, _ -> },
    onOpenSettings: () -> Unit = {},
) {
    val scrollBehavior = TopAppBarDefaults.pinnedScrollBehavior(rememberTopAppBarState())
    val listState = rememberLazyListState()
    val snapshot = state.snapshot
    val readIds = snapshot?.readArticleIds.orEmpty()
    val unsupportedFormatLabel = stringResource(R.string.rss_unsupported_format)
    val articles = state.articles
    val starredIds = snapshot?.starredArticleIds.orEmpty()
    val now = System.currentTimeMillis()
    var showFeeds by remember { mutableStateOf(false) }
    var newFeedUrl by remember { mutableStateOf("") }
    var newGroupName by remember { mutableStateOf("") }
    var editingFeed by remember { mutableStateOf<com.simon.youtubereader.data.SyncedFeed?>(null) }
    val groups = snapshot?.rssGroups.orEmpty()
    var groupFilter by rememberSaveable { mutableStateOf("") }
    val activeGroupFilter = groupFilter.takeIf { id -> groups.any { it.id == id } }.orEmpty()
    val groupFeedIds = groups.firstOrNull { it.id == activeGroupFilter }?.feedIds?.toSet().orEmpty()
    val groupedArticles = if (activeGroupFilter.isEmpty()) articles else articles.filter { groupFeedIds.contains(it.feedId) }
    val smartIds = SmartFeeds.ids(groupedArticles, readIds, starredIds, now)
    val todayCount = smartIds.today.size
    val allUnreadCount = smartIds.unread.size
    val starredCount = smartIds.starred.size
    var smartFilter by rememberSaveable { mutableStateOf(SmartFeeds.NONE) }
    val visibleArticles = SmartFeeds.filter(groupedArticles, smartFilter, smartIds)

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
                IconButton(onClick = onOpenSettings) {
                    Icon(Icons.Filled.Settings, stringResource(R.string.nav_settings))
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
            SmartFeedCard(
                count = todayCount,
                label = stringResource(R.string.smart_feed_today),
                selected = smartFilter == 1,
                onClick = { smartFilter = if (smartFilter == 1) 0 else 1 },
                modifier = Modifier.weight(1f),
            )
            SmartFeedCard(
                count = allUnreadCount,
                label = stringResource(R.string.smart_feed_all_unread),
                selected = smartFilter == 2,
                onClick = { smartFilter = if (smartFilter == 2) 0 else 2 },
                modifier = Modifier.weight(1f),
            )
            SmartFeedCard(
                count = starredCount,
                label = stringResource(R.string.smart_feed_starred),
                selected = smartFilter == 3,
                onClick = { smartFilter = if (smartFilter == 3) 0 else 3 },
                modifier = Modifier.weight(1f),
            )
        }
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            val bulkIds = smartIds.forFilter(smartFilter)
            TextButton(
                onClick = { onMarkArticlesRead(bulkIds) },
                enabled = bulkIds.isNotEmpty(),
                modifier = Modifier.height(48.dp),
            ) {
                Text(stringResource(R.string.action_mark_all_read))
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

        if (groups.isNotEmpty()) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                androidx.compose.foundation.lazy.LazyRow(
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    items(items = listOf(null) + groups, key = { it?.id ?: "all" }) { group ->
                        val id = group?.id.orEmpty()
                        FilterChip(
                            selected = activeGroupFilter == id,
                            onClick = { groupFilter = id },
                            label = { Text(group?.name ?: stringResource(R.string.filter_all)) },
                            modifier = Modifier.height(48.dp),
                        )
                    }
                }
            }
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
                        items(items = visibleArticles, key = { it.id }) { article ->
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
                Text(stringResource(R.string.rss_subscriptions), style = MaterialTheme.typography.titleMedium)
                Spacer(Modifier.height(12.dp))
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    OutlinedTextField(
                        value = newFeedUrl,
                        onValueChange = { newFeedUrl = it },
                        placeholder = { Text(stringResource(R.string.rss_add_feed_hint)) },
                        singleLine = true,
                        modifier = Modifier.weight(1f),
                    )
                    TextButton(
                        onClick = {
                            val url = newFeedUrl.trim()
                            if (url.isNotEmpty()) {
                                onSubscribeFeed(url)
                                newFeedUrl = ""
                            }
                        },
                        enabled = newFeedUrl.isNotBlank(),
                    ) {
                        Text(stringResource(R.string.rss_add_feed))
                    }
                }
                Spacer(Modifier.height(12.dp))
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    OutlinedTextField(
                        value = newGroupName,
                        onValueChange = { newGroupName = it },
                        placeholder = { Text(stringResource(R.string.rss_new_group_hint)) },
                        singleLine = true,
                        modifier = Modifier.weight(1f),
                    )
                    TextButton(
                        onClick = {
                            val name = newGroupName.trim()
                            if (name.isNotEmpty()) {
                                onCreateGroup(name)
                                newGroupName = ""
                            }
                        },
                        enabled = newGroupName.isNotBlank(),
                    ) {
                        Text(stringResource(R.string.rss_add_feed))
                    }
                }
                groups.forEach { group ->
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(group.name, modifier = Modifier.weight(1f))
                        IconButton(onClick = { onDeleteGroup(group) }) {
                            Icon(Icons.Filled.Delete, stringResource(R.string.rss_delete_group))
                        }
                    }
                }
                Spacer(Modifier.height(12.dp))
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
                    val feedUnread = articles.filter { it.feedId == feed.id && !readIds.contains(it.id) }.map { it.id }
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(vertical = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(feed.title, modifier = Modifier.weight(1f), maxLines = 1, overflow = TextOverflow.Ellipsis)
                        val currentGroup = groups.firstOrNull { it.feedIds.contains(feed.id) }
                        var groupMenu by remember(feed.id) { mutableStateOf(false) }
                        Box {
                            IconButton(onClick = { groupMenu = true }) {
                                Icon(
                                    Icons.Filled.Folder,
                                    currentGroup?.name ?: stringResource(R.string.rss_no_group),
                                )
                            }
                            DropdownMenu(expanded = groupMenu, onDismissRequest = { groupMenu = false }) {
                                DropdownMenuItem(
                                    text = { Text(stringResource(R.string.rss_no_group)) },
                                    onClick = {
                                        groupMenu = false
                                        onMoveFeedToGroup(feed.id, currentGroup?.id, null)
                                    },
                                )
                                groups.forEach { group ->
                                    DropdownMenuItem(
                                        text = { Text(group.name) },
                                        onClick = {
                                            groupMenu = false
                                            onMoveFeedToGroup(feed.id, currentGroup?.id, group.id)
                                        },
                                    )
                                }
                            }
                        }
                        IconButton(
                            onClick = { onMarkArticlesRead(feedUnread) },
                            enabled = feedUnread.isNotEmpty(),
                        ) {
                            Icon(Icons.Filled.CheckCircle, stringResource(R.string.action_mark_all_read))
                        }
                        IconButton(
                            onClick = { editingFeed = feed },
                        ) {
                            Icon(Icons.Filled.Edit, stringResource(R.string.rss_rename_feed))
                        }
                        IconButton(
                            onClick = { onUnsubscribeFeed(feed) },
                        ) {
                            Icon(Icons.Filled.Delete, stringResource(R.string.rss_unsubscribe))
                        }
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
    editingFeed?.let { feed ->
        var title by remember(feed.id) { mutableStateOf(feed.title) }
        androidx.compose.material3.AlertDialog(
            onDismissRequest = { editingFeed = null },
            title = { Text(stringResource(R.string.rss_rename_feed)) },
            text = {
                OutlinedTextField(
                    value = title,
                    onValueChange = { title = it },
                    singleLine = true,
                )
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        if (title.isNotBlank()) onRenameFeed(feed, title.trim())
                        editingFeed = null
                    },
                ) { Text(stringResource(android.R.string.ok)) }
            },
            dismissButton = {
                TextButton(onClick = { editingFeed = null }) {
                    Text(stringResource(android.R.string.cancel))
                }
            },
        )
    }
}

@Composable
private fun SmartFeedCard(
    count: Int,
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Card(
        onClick = onClick,
        modifier = modifier.height(64.dp),
        colors = CardDefaults.cardColors(
            containerColor = if (selected) {
                MaterialTheme.colorScheme.secondaryContainer
            } else {
                MaterialTheme.colorScheme.surfaceContainerLow
            },
        ),
    ) {
        Column(
            modifier = Modifier.fillMaxSize().padding(8.dp),
            verticalArrangement = Arrangement.Center,
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Text(text = count.toString(), style = MaterialTheme.typography.titleLarge)
            Text(text = label, style = MaterialTheme.typography.labelSmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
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
