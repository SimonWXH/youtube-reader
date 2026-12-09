package com.simon.youtubereader.data

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject
import java.io.File

data class FeedError(
    val feedId: String,
    val feedTitle: String,
    val message: String,
    val unsupportedFormat: Boolean = false,
)

data class RssCacheSnapshot(
    val articles: List<ArticleItem>,
    val feedErrors: List<FeedError>,
    val lastRefreshedAt: Long = 0L,
)

/**
 * Persistent local cache of fetched RSS articles and HTTP conditional-request
 * metadata (`ETag` / `Last-Modified`).
 *
 * Stored in app-private storage (`rss_cache.json`) so the RSS list survives
 * restarts and remains readable offline, while capping each feed at
 * [maxArticlesPerFeed] items so one large feed cannot grow unbounded.
 */
class RssLocalStore(
    private val cacheFile: File,
    private val maxArticlesPerFeed: Int = DEFAULT_MAX_ARTICLES_PER_FEED,
) {
    private val mutex = Mutex()
    private var loaded: MutableMap<String, FeedCacheEntry>? = null

    suspend fun loadSnapshot(feeds: List<SyncedFeed>): RssCacheSnapshot = withContext(Dispatchers.IO) {
        mutex.withLock {
            val entries = ensureLoaded()
            if (feeds.isNotEmpty() && entries.keys.retainAll(feeds.mapTo(HashSet()) { it.id })) {
                persistLocked(entries)
            }
            snapshotLocked(entries, feeds)
        }
    }

    suspend fun headersFor(feedId: String): Pair<String?, String?> = withContext(Dispatchers.IO) {
        mutex.withLock {
            val entry = ensureLoaded()[feedId]
            entry?.etag to entry?.lastModified
        }
    }

    suspend fun applyOutcomes(
        feeds: List<SyncedFeed>,
        outcomes: Map<String, FeedFetchOutcome>,
        nowMillis: Long = System.currentTimeMillis(),
    ): RssCacheSnapshot = withContext(Dispatchers.IO) {
        mutex.withLock {
            val entries = ensureLoaded()
            if (feeds.isNotEmpty()) {
                entries.keys.retainAll(feeds.mapTo(HashSet()) { it.id })
            }

            for (feed in feeds) {
                val outcome = outcomes[feed.id] ?: continue
                val existing = entries[feed.id] ?: FeedCacheEntry(
                    feedId = feed.id,
                    feedUrl = feed.feedUrl,
                    title = feed.title,
                )
                val updated = when (outcome) {
                    is FeedFetchOutcome.Updated -> {
                        val mergedById = LinkedHashMap<String, ParsedArticle>()
                        for (art in outcome.feed.articles) {
                            mergedById[art.id] = art
                        }
                        for (art in existing.articles) {
                            mergedById.putIfAbsent(art.id, art)
                        }
                        val capped = mergedById.values
                            .sortedWith(compareByDescending<ParsedArticle> { it.publishedAtMillis }.thenBy { it.id })
                            .take(maxArticlesPerFeed)
                        existing.copy(
                            feedUrl = feed.feedUrl,
                            title = feed.title.ifBlank { outcome.feed.title },
                            etag = outcome.etag,
                            lastModified = outcome.lastModified,
                            lastFetchedAt = nowMillis,
                            lastError = null,
                            unsupportedFormat = false,
                            articles = capped,
                        )
                    }
                    FeedFetchOutcome.NotModified -> existing.copy(
                        feedUrl = feed.feedUrl,
                        title = feed.title.ifBlank { existing.title },
                        lastFetchedAt = nowMillis,
                        lastError = null,
                        unsupportedFormat = false,
                    )
                    is FeedFetchOutcome.Failed -> existing.copy(
                        feedUrl = feed.feedUrl,
                        title = feed.title.ifBlank { existing.title },
                        lastFetchedAt = nowMillis,
                        lastError = outcome.message,
                        unsupportedFormat = outcome.unsupportedFormat,
                    )
                }
                entries[feed.id] = updated
            }

            persistLocked(entries)
            snapshotLocked(entries, feeds)
        }
    }

    private fun snapshotLocked(
        entries: Map<String, FeedCacheEntry>,
        feeds: List<SyncedFeed>,
    ): RssCacheSnapshot {
        val feedTitleById = feeds.associate { it.id to it.title }
        val articles = ArrayList<ArticleItem>()
        val errors = ArrayList<FeedError>()
        var lastRefreshedAt = 0L

        for (feed in feeds) {
            val entry = entries[feed.id] ?: continue
            if (entry.lastFetchedAt > lastRefreshedAt) lastRefreshedAt = entry.lastFetchedAt
            val resolvedSource = feedTitleById[feed.id]?.ifBlank { entry.title } ?: entry.title
            for (art in entry.articles) {
                articles += ArticleItem(
                    id = art.id,
                    feedId = art.feedId,
                    sourceTitle = resolvedSource.ifBlank { art.sourceTitle },
                    title = art.title,
                    link = art.link,
                    author = art.author,
                    publishedAt = art.publishedAt,
                    publishedAtMillis = art.publishedAtMillis,
                    summary = art.summary,
                    heroImageUrl = art.heroImageUrl,
                    renderedHtml = ArticleHtmlSanitizer.sanitize(
                        art.contentHtml.ifBlank { art.summary },
                        art.link.ifBlank { "" },
                    ),
                    renderedSource = "feed",
                    baseUrl = art.link,
                    templateVersion = ArticleHtmlSanitizer.VERSION.toString(),
                    extractorVersion = "",
                )
            }
            val err = entry.lastError
            if (!err.isNullOrBlank()) {
                errors += FeedError(
                    feedId = feed.id,
                    feedTitle = resolvedSource.ifBlank { feed.feedUrl },
                    message = err,
                    unsupportedFormat = entry.unsupportedFormat,
                )
            }
        }
        return RssCacheSnapshot(articles = articles, feedErrors = errors, lastRefreshedAt = lastRefreshedAt)
    }

    private fun ensureLoaded(): MutableMap<String, FeedCacheEntry> {
        loaded?.let { return it }
        val map = LinkedHashMap<String, FeedCacheEntry>()
        if (cacheFile.exists()) {
            try {
                val root = JSONObject(cacheFile.readText(Charsets.UTF_8))
                val feedsObj = root.optJSONObject("feeds")
                if (feedsObj != null) {
                    for (feedId in feedsObj.keys()) {
                        val obj = feedsObj.optJSONObject(feedId) ?: continue
                        val arr = obj.optJSONArray("articles") ?: JSONArray()
                        val articles = ArrayList<ParsedArticle>(arr.length())
                        for (i in 0 until arr.length()) {
                            val a = arr.optJSONObject(i) ?: continue
                            val id = a.optString("id", "")
                            if (id.isEmpty()) continue
                            articles += ParsedArticle(
                                id = id,
                                feedId = a.optString("feedId", feedId),
                                sourceTitle = a.optString("sourceTitle", ""),
                                title = a.optString("title", ""),
                                link = a.optString("link", ""),
                                author = a.optString("author", ""),
                                publishedAt = a.optString("publishedAt", ""),
                                publishedAtMillis = a.optLong("publishedAtMillis", 0L),
                                summary = a.optString("summary", ""),
                                heroImageUrl = a.optString("heroImageUrl", ""),
                                contentHtml = a.optString("contentHtml", ""),
                            )
                        }
                        map[feedId] = FeedCacheEntry(
                            feedId = feedId,
                            feedUrl = obj.optString("feedUrl", ""),
                            title = obj.optString("title", ""),
                            etag = obj.optString("etag", "").ifEmpty { null },
                            lastModified = obj.optString("lastModified", "").ifEmpty { null },
                            lastFetchedAt = obj.optLong("lastFetchedAt", 0L),
                            lastError = obj.optString("lastError", "").ifEmpty { null },
                            unsupportedFormat = obj.optBoolean("unsupportedFormat", false),
                            articles = articles,
                        )
                    }
                }
            } catch (_: Exception) {
                // Corrupt cache is treated as empty; next refresh repopulates it.
            }
        }
        loaded = map
        return map
    }

    private fun persistLocked(entries: Map<String, FeedCacheEntry>) {
        val feedsObj = JSONObject()
        for ((feedId, entry) in entries) {
            val arr = JSONArray()
            for (art in entry.articles) {
                arr.put(
                    JSONObject()
                        .put("id", art.id)
                        .put("feedId", art.feedId)
                        .put("sourceTitle", art.sourceTitle)
                        .put("title", art.title)
                        .put("link", art.link)
                        .put("author", art.author)
                        .put("publishedAt", art.publishedAt)
                        .put("publishedAtMillis", art.publishedAtMillis)
                        .put("summary", art.summary)
                        .put("heroImageUrl", art.heroImageUrl)
                        .put("contentHtml", art.contentHtml)
                )
            }
            val obj = JSONObject()
                .put("feedUrl", entry.feedUrl)
                .put("title", entry.title)
                .put("lastFetchedAt", entry.lastFetchedAt)
                .put("articles", arr)
            if (!entry.etag.isNullOrBlank()) obj.put("etag", entry.etag)
            if (!entry.lastModified.isNullOrBlank()) obj.put("lastModified", entry.lastModified)
            if (!entry.lastError.isNullOrBlank()) obj.put("lastError", entry.lastError)
            if (entry.unsupportedFormat) obj.put("unsupportedFormat", true)
            feedsObj.put(feedId, obj)
        }
        val root = JSONObject()
            .put("schemaVersion", 1)
            .put("feeds", feedsObj)
        cacheFile.parentFile?.mkdirs()
        val temp = File(cacheFile.parentFile, "${cacheFile.name}.tmp")
        temp.writeText(root.toString(), Charsets.UTF_8)
        if (!temp.renameTo(cacheFile)) {
            cacheFile.writeText(root.toString(), Charsets.UTF_8)
            temp.delete()
        }
    }

    private data class FeedCacheEntry(
        val feedId: String,
        val feedUrl: String,
        val title: String,
        val etag: String? = null,
        val lastModified: String? = null,
        val lastFetchedAt: Long = 0L,
        val lastError: String? = null,
        val unsupportedFormat: Boolean = false,
        val articles: List<ParsedArticle> = emptyList(),
    )

    companion object {
        const val DEFAULT_MAX_ARTICLES_PER_FEED = 200
        const val CACHE_FILE_NAME = "rss_cache.json"
    }
}
