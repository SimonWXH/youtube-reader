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
import androidx.compose.material.icons.filled.Article
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.material3.rememberTopAppBarState
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.simon.youtubereader.R
import com.simon.youtubereader.data.ArticleItem
import com.simon.youtubereader.ui.ReadDot
import com.simon.youtubereader.ui.StatePane
import com.simon.youtubereader.ui.Status
import com.simon.youtubereader.ui.WorkspaceUiState

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun RssScreen(
    state: WorkspaceUiState,
    onOpenArticle: (String) -> Unit,
    onChooseFolder: () -> Unit,
    onRetry: () -> Unit,
    onQueryChange: (String) -> Unit,
    onUnreadOnlyChange: (Boolean) -> Unit,
    onClearFilters: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val scrollBehavior = TopAppBarDefaults.pinnedScrollBehavior(rememberTopAppBarState())
    val listState = rememberLazyListState()
    val snapshot = state.snapshot
    val readIds = snapshot?.readArticleIds.orEmpty()
    val articles = snapshot?.articles.orEmpty().filter { article ->
        val matches = state.query.isBlank() ||
            article.title.contains(state.query, ignoreCase = true) ||
            article.sourceTitle.contains(state.query, ignoreCase = true) ||
            article.id.contains(state.query, ignoreCase = true)
        (!state.unreadOnly || !readIds.contains(article.id)) && matches
    }

    Column(modifier = modifier.fillMaxSize()) {
        TopAppBar(
            title = { Text(stringResource(R.string.title_rss)) },
            scrollBehavior = scrollBehavior,
        )
        Row(
            modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            FilterChip(
                selected = state.unreadOnly,
                onClick = { onUnreadOnlyChange(!state.unreadOnly) },
                label = { Text(stringResource(R.string.filter_unwatched)) },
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
                modifier = Modifier.weight(1f).height(56.dp),
            )
        }

        when (state.status) {
            Status.Loading -> StatePane(
                icon = { androidx.compose.material3.CircularProgressIndicator() },
                title = stringResource(R.string.loading_articles),
                body = "",
            )
            Status.Offline -> StatePane(
                icon = { Icon(Icons.Filled.Article, null, Modifier.size(32.dp)) },
                title = stringResource(R.string.offline_title),
                body = stringResource(R.string.offline_body),
                primaryLabel = stringResource(R.string.action_choose_folder),
                onPrimary = onChooseFolder,
            )
            Status.Error -> StatePane(
                icon = { Icon(Icons.Filled.Article, null, Modifier.size(32.dp)) },
                title = stringResource(R.string.error_sync_title),
                body = stringResource(R.string.error_sync_body),
                reason = state.reason,
                primaryLabel = stringResource(R.string.action_retry),
                onPrimary = onRetry,
            )
            Status.EmptySetup -> StatePane(
                icon = { Icon(Icons.Filled.Article, null, Modifier.size(32.dp)) },
                title = stringResource(R.string.empty_setup_title),
                body = stringResource(R.string.empty_setup_body),
                primaryLabel = stringResource(R.string.action_choose_folder),
                onPrimary = onChooseFolder,
            )
            Status.FilteredEmpty -> StatePane(
                icon = { Icon(Icons.Filled.Article, null, Modifier.size(32.dp)) },
                title = stringResource(R.string.empty_filtered_rss_title),
                body = stringResource(R.string.empty_filtered_rss_body),
                primaryLabel = stringResource(R.string.clear_filters),
                onPrimary = onClearFilters,
            )
            Status.EmptyContent, Status.Ready -> {
                if (articles.isEmpty()) {
                    StatePane(
                        icon = { Icon(Icons.Filled.Article, null, Modifier.size(32.dp)) },
                        title = stringResource(R.string.empty_rss_title),
                        body = stringResource(R.string.empty_rss_body),
                    )
                } else {
                    LazyColumn(
                        state = listState,
                        modifier = Modifier.fillMaxSize().nestedScroll(scrollBehavior.nestedScrollConnection),
                        verticalArrangement = Arrangement.spacedBy(4.dp),
                    ) {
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
}

@Composable
private fun ArticleRow(article: ArticleItem, read: Boolean, onClick: () -> Unit, modifier: Modifier = Modifier) {
    ListItem(
        onClick = onClick,
        leadingContent = {
            androidx.compose.material3.Surface(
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
            .height(72.dp)
            .padding(horizontal = 4.dp),
    ) {
        Column {
            Text(
                article.title,
                style = MaterialTheme.typography.titleMedium,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                article.sourceTitle.ifBlank { stringResource(R.string.source_label) },
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}
