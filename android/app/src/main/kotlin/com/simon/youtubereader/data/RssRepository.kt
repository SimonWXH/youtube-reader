package com.simon.youtubereader.data

import android.content.Context
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withPermit
import java.io.File

class RssRepository internal constructor(
    private val store: RssLocalStore,
    private val fetcher: RssFetcher,
    private val pageFetcher: ArticlePageFetcher = ArticlePageFetcher(),
    private val aiCache: AiCacheStore? = null,
) {
    constructor(context: Context, aiCache: AiCacheStore? = null) : this(
        store = RssLocalStore(File(context.filesDir, RssLocalStore.CACHE_FILE_NAME)),
        fetcher = RssFetcher(),
        aiCache = aiCache,
    )

    suspend fun loadCached(feeds: List<SyncedFeed>): RssCacheSnapshot {
        val snap = store.loadSnapshot(feeds)
        if (feeds.isNotEmpty()) {
            aiCache?.retainSummaries("rss", snap.articles.mapTo(HashSet()) { it.id })
        }
        return snap
    }

    /**
     * Fetches the article's own link, extracts the full text locally and
     * persists it beside the feed record. Returns the updated display
     * item, or null on any failure - the caller keeps showing feed
     * content. A failure records its kind beside the feed record so a
     * later attempt can see it; it never replaces a stored body.
     * Cancellation propagates silently (no error UI). The feed record is
     * never mutated.
     */
    suspend fun extractAndPersist(article: ArticleItem): ArticleItem? {
        val target = article.link.trim()
        if (target.isEmpty() || article.feedId.isBlank()) return null
        val extracted = pageFetcher.fetchAndExtract(target)
        if (extracted == null) return recordFailure(article, EXTRACTION_ERROR_FETCH)
        val saved = store.saveExtraction(article.feedId, article.id, extracted)
        if (saved == null) return recordFailure(article, EXTRACTION_ERROR_NO_TEXT)
        return saved
    }

    private suspend fun recordFailure(article: ArticleItem, errorKind: String): ArticleItem? {
        store.recordExtractionFailure(article.feedId, article.id, errorKind)
        return null
    }

    suspend fun fullTextEnabled(feedId: String): Boolean = store.fullTextEnabled(feedId)

    suspend fun setFullTextEnabled(feedId: String, enabled: Boolean): Boolean =
        store.setFullTextEnabled(feedId, enabled)

    suspend fun refresh(feeds: List<SyncedFeed>): RssCacheSnapshot {
        if (feeds.isEmpty()) return store.loadSnapshot(feeds)
        val semaphore = Semaphore(MAX_CONCURRENT_FEEDS)
        val outcomes = coroutineScope {
            feeds.map { feed ->
                async {
                    semaphore.withPermit {
                        val (etag, lastModified) = store.headersFor(feed.id)
                        val existingAvatar = store.avatarUrlFor(feed.id)
                        feed.id to fetcher.fetchFeed(feed, etag, lastModified, existingAvatar)
                    }
                }
            }.awaitAll().toMap()
        }
        val snap = store.applyOutcomes(feeds, outcomes)
        aiCache?.retainSummaries("rss", snap.articles.mapTo(HashSet()) { it.id })
        return snap
    }

    companion object {
        /** The page could not be fetched or parsed. */
        const val EXTRACTION_ERROR_FETCH = "fetch"

        /** The page was fetched but held no usable article text. */
        const val EXTRACTION_ERROR_NO_TEXT = "not-full-text"

        private const val MAX_CONCURRENT_FEEDS = 4

        /**
         * An app resume fetches feeds at most once per 15 minutes, measured from
         * the last fetch this device persisted for any subscribed feed.
         */
        private const val AUTO_REFRESH_INTERVAL_MS = 15 * 60 * 1000L

        fun isRefreshDue(lastRefreshedAt: Long, now: Long = System.currentTimeMillis()): Boolean =
            now - lastRefreshedAt >= AUTO_REFRESH_INTERVAL_MS

        /**
         * Sorts [articles] unread-first, then newest-published-first (`publishedAtMillis DESC`),
         * breaking ties by `id ASC`, and applies [unreadOnly] and [query] filters.
         */
        fun filterAndSort(
            articles: List<ArticleItem>,
            readIds: Set<String>,
            unreadOnly: Boolean,
            query: String,
        ): List<ArticleItem> {
            val q = query.trim()
            return articles
                .asSequence()
                .filter { article ->
                    val isRead = readIds.contains(article.id)
                    (!unreadOnly || !isRead) && (
                        q.isEmpty() ||
                            article.id.contains(q, ignoreCase = true) ||
                            article.title.contains(q, ignoreCase = true) ||
                            article.sourceTitle.contains(q, ignoreCase = true) ||
                            article.author.contains(q, ignoreCase = true)
                        )
                }
                .sortedWith(
                    compareBy<ArticleItem> { readIds.contains(it.id) }
                        .thenByDescending { it.publishedAtMillis }
                        .thenBy { it.id },
                )
                .toList()
        }
    }
}
