package com.simon.youtubereader.data

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.security.MessageDigest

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

/** One cached article whose cover has not been checked yet. */
data class RssCoverCandidate(
    val feedId: String,
    val articleId: String,
    val link: String,
)

/** One article's cover-check result; an empty URL with checked true means no usable cover. */
data class RssCoverUpdate(
    val feedId: String,
    val articleId: String,
    val heroImageUrl: String = "",
    val checked: Boolean = true,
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
    private var feedPrefs: MutableMap<String, Boolean>? = null

    suspend fun loadSnapshot(feeds: List<SyncedFeed>): RssCacheSnapshot = withContext(Dispatchers.IO) {
        mutex.withLock {
            val entries = ensureLoaded()
            ensureLoadedPrefs()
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

    suspend fun avatarUrlFor(feedId: String): String = withContext(Dispatchers.IO) {
        mutex.withLock {
            ensureLoaded()[feedId]?.avatarUrl.orEmpty()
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
                        val previousById = existing.articles.associateBy { it.id }
                        val mergedById = LinkedHashMap<String, ParsedArticle>()
                        for (art in outcome.feed.articles) {
                            // A feed that carries no image for an article it
                            // re-delivers must not wipe the cover fetched from
                            // the article page earlier.
                            val previous = previousById[art.id]
                            mergedById[art.id] = if (art.heroImageUrl.isBlank() && previous != null && previous.heroImageUrl.isNotBlank()) {
                                art.copy(heroImageUrl = previous.heroImageUrl)
                            } else {
                                art
                            }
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
                            avatarUrl = outcome.avatarUrl.ifBlank { existing.avatarUrl },
                            etag = outcome.etag,
                            lastModified = outcome.lastModified,
                            lastFetchedAt = nowMillis,
                            lastError = null,
                            unsupportedFormat = false,
                            articles = capped,
                        )
                    }
                    is FeedFetchOutcome.NotModified -> existing.copy(
                        feedUrl = feed.feedUrl,
                        title = feed.title.ifBlank { existing.title },
                        avatarUrl = outcome.avatarUrl.ifBlank { existing.avatarUrl },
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
            val fullTextOn = fullTextPreference(feed.id)
            for (art in entry.articles) {
                articles += toArticleItem(entry, art, resolvedSource, fullTextOn)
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

    /**
     * Builds the display-ready [ArticleItem] for one cached feed article.
     * When an extraction was stored for it, the extracted HTML is the
     * rendered body and the feed rendering rides along in
     * [ArticleItem.feedRenderedHtml] so the view can toggle back - the
     * cached feed record itself (`contentHtml`, `summary`) is untouched.
     */
    private fun toArticleItem(
        entry: FeedCacheEntry,
        art: ParsedArticle,
        resolvedSource: String,
        feedReaderViewAlwaysEnabled: Boolean,
    ): ArticleItem {
        val feedRendered = ArticleHtmlSanitizer.sanitize(
            art.contentHtml.ifBlank { art.summary },
            art.link.ifBlank { "" },
        )
        // A failure-only record has no body; the feed rendering stays in charge
        // so a failed attempt never hides the article text already on screen.
        val extracted = entry.extracted[art.id]?.takeIf { it.html.isNotBlank() }
        if (extracted == null) {
            return ArticleItem(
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
                renderedHtml = feedRendered,
                renderedSource = "feed",
                baseUrl = art.link,
                templateVersion = ArticleHtmlSanitizer.VERSION.toString(),
                extractorVersion = "",
                feedRenderedHtml = feedRendered,
                feedBaseUrl = art.link,
                extractOnOpen = feedReaderViewAlwaysEnabled,
                feedAvatarUrl = entry.avatarUrl,
            )
        }
        return ArticleItem(
            id = art.id,
            feedId = art.feedId,
            sourceTitle = resolvedSource.ifBlank { extracted.siteName }.ifBlank { art.sourceTitle },
            title = art.title.ifBlank { extracted.title },
            link = art.link,
            author = art.author.ifBlank { extracted.author },
            publishedAt = art.publishedAt.ifBlank { extracted.publishedAt },
            publishedAtMillis = art.publishedAtMillis.takeIf { it > 0L } ?: extracted.publishedAtMillis,
            summary = art.summary,
            heroImageUrl = art.heroImageUrl.ifBlank { extracted.leadImageUrl },
            renderedHtml = extracted.html,
            renderedSource = "extracted",
            baseUrl = extracted.baseUrl,
            templateVersion = ArticleHtmlSanitizer.VERSION.toString(),
            extractorVersion = extracted.extractorVersion,
            feedRenderedHtml = feedRendered,
            feedBaseUrl = art.link,
            extractOnOpen = feedReaderViewAlwaysEnabled,
            feedAvatarUrl = entry.avatarUrl,
        )
    }

    /**
     * Persists one extraction beside - never inside - the feed record.
     * The extracted fragment goes through the render sanitiser before it
     * is stored, so what is persisted is exactly what the template safely
     * renders offline. Returns the updated display item, or null when the
     * article is unknown or the extraction sanitises to nothing.
     */
    suspend fun saveExtraction(
        feedId: String,
        articleId: String,
        extracted: ExtractedArticle,
        nowMillis: Long = System.currentTimeMillis(),
    ): ArticleItem? = withContext(Dispatchers.IO) {
        mutex.withLock {
            val entries = ensureLoaded()
            val entry = entries[feedId] ?: return@withLock null
            val article = entry.articles.firstOrNull { it.id == articleId } ?: return@withLock null
            if (extracted.content.isBlank()) return@withLock null
            val sanitized = ArticleHtmlSanitizer.sanitize(extracted.content, extracted.url)
            if (sanitized.isBlank()) return@withLock null
            val stored = StoredExtraction(
                html = sanitized,
                baseUrl = extracted.url.ifBlank { article.link },
                title = extracted.title,
                author = extracted.author,
                publishedAt = extracted.datePublished,
                publishedAtMillis = RssParser.parseDate(extracted.datePublished).second,
                leadImageUrl = extracted.leadImageUrl,
                siteName = extracted.siteName,
                excerpt = extracted.excerpt,
                dek = extracted.dek,
                wordCount = extracted.wordCount,
                direction = extracted.direction,
                extractorName = extracted.extractorName,
                extractorVersion = extracted.extractorVersion,
                fetchedAt = nowMillis,
                contentHash = sha256Hex(sanitized),
            )
            val updated = entry.copy(extracted = entry.extracted + (articleId to stored))
            entries[feedId] = updated
            persistLocked(entries)
            toArticleItem(updated, article, entry.title, feedReaderViewAlwaysEnabled = fullTextPreference(feedId))
        }
    }

    /**
     * Persists one failed extraction attempt beside - never inside - the feed
     * record: its error kind and earliest retry time. A body already stored
     * for the article keeps its HTML and metadata, so the reader still opens
     * it offline; only the retry state changes. Returns false when the feed or
     * article is unknown, or [errorKind] is blank.
     */
    suspend fun recordExtractionFailure(
        feedId: String,
        articleId: String,
        errorKind: String,
        retryAfterAt: Long = 0L,
        nowMillis: Long = System.currentTimeMillis(),
    ): Boolean = withContext(Dispatchers.IO) {
        mutex.withLock {
            if (errorKind.isBlank()) return@withLock false
            val entries = ensureLoaded()
            val entry = entries[feedId] ?: return@withLock false
            if (entry.articles.none { it.id == articleId }) return@withLock false
            val existing = entry.extracted[articleId] ?: StoredExtraction()
            val updated = existing.copy(
                errorKind = errorKind,
                retryAfterAt = retryAfterAt,
                fetchedAt = nowMillis,
            )
            entries[feedId] = entry.copy(extracted = entry.extracted + (articleId to updated))
            persistLocked(entries)
            true
        }
    }

    /**
     * Returns the newest cover-less cached articles per feed, up to
     * [limitPerFeed], skipping articles already checked. A non-positive limit
     * returns every candidate.
     */
    suspend fun coverCandidates(feeds: List<SyncedFeed>, limitPerFeed: Int): List<RssCoverCandidate> =
        withContext(Dispatchers.IO) {
            if (limitPerFeed <= 0) return@withContext emptyList()
            mutex.withLock {
                val entries = ensureLoaded()
                val out = ArrayList<RssCoverCandidate>()
                for (feed in feeds) {
                    val entry = entries[feed.id] ?: continue
                    val sorted = entry.articles.sortedWith(
                        compareByDescending<ParsedArticle> { it.publishedAtMillis }.thenBy { it.id },
                    )
                    var taken = 0
                    for (art in sorted) {
                        if (taken >= limitPerFeed) break
                        if (art.heroImageUrl.isNotBlank()) continue
                        if (entry.coverChecked.contains(art.id)) continue
                        if (art.link.isBlank()) continue
                        out += RssCoverCandidate(feed.id, art.id, art.link)
                        taken++
                    }
                }
                out
            }
        }

    /**
     * Persists a batch of cover-check results and returns the refreshed
     * snapshot, or null when there was nothing to write. Existing non-empty
     * covers are never replaced, and checked ids are remembered so a page
     * without a usable cover is not requested again.
     */
    suspend fun applyCoverResults(
        feeds: List<SyncedFeed>,
        updates: List<RssCoverUpdate>,
    ): RssCacheSnapshot? = withContext(Dispatchers.IO) {
        if (updates.isEmpty()) return@withContext null
        mutex.withLock {
            val entries = ensureLoaded()
            var changed = false
            for (update in updates) {
                if (!update.checked || update.articleId.isBlank()) continue
                val entry = entries[update.feedId] ?: continue
                var found = false
                val articles = entry.articles.map { art ->
                    if (art.id != update.articleId) {
                        art
                    } else {
                        found = true
                        if (art.heroImageUrl.isBlank() && update.heroImageUrl.isNotBlank()) {
                            art.copy(heroImageUrl = update.heroImageUrl)
                        } else {
                            art
                        }
                    }
                }
                if (!found) continue
                val checked = if (entry.coverChecked.contains(update.articleId)) {
                    entry.coverChecked
                } else {
                    entry.coverChecked + update.articleId
                }
                entries[update.feedId] = entry.copy(articles = articles, coverChecked = checked)
                changed = true
            }
            if (!changed) return@withLock null
            persistLocked(entries)
            snapshotLocked(entries, feeds)
        }
    }

    private fun sha256Hex(text: String): String {
        val digest = MessageDigest.getInstance("SHA-256").digest(text.toByteArray(Charsets.UTF_8))
        return buildString(digest.size * 2) {
            for (b in digest) {
                val value = b.toInt() and 0xff
                append(HEX_CHARS[value ushr 4])
                append(HEX_CHARS[value and 0x0f])
            }
        }
    }

    suspend fun fullTextEnabled(feedId: String): Boolean = withContext(Dispatchers.IO) {
        mutex.withLock {
            ensureLoadedPrefs()
            fullTextPreference(feedId)
        }
    }

    suspend fun setFullTextEnabled(feedId: String, enabled: Boolean): Boolean = withContext(Dispatchers.IO) {
        mutex.withLock {
            val entries = ensureLoaded()
            ensureLoadedPrefs()[feedId] = enabled
            persistLocked(entries)
            true
        }
    }

    private fun fullTextPreference(feedId: String): Boolean =
        feedPrefs?.get(feedId) ?: DEFAULT_FULL_TEXT_ENABLED

    /** The switch lives in the same file as the cache, so reading it loads the file too. */
    private fun ensureLoadedPrefs(): MutableMap<String, Boolean> {
        ensureLoaded()
        if (feedPrefs == null) feedPrefs = LinkedHashMap()
        return feedPrefs!!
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
                        val extractedObj = obj.optJSONObject("extracted")
                        val extractedMap = LinkedHashMap<String, StoredExtraction>()
                        if (extractedObj != null) {
                            for (articleId in extractedObj.keys()) {
                                val e = extractedObj.optJSONObject(articleId) ?: continue
                                extractedMap[articleId] = StoredExtraction(
                                    html = e.optString("html", ""),
                                    baseUrl = e.optString("baseUrl", ""),
                                    title = e.optString("title", ""),
                                    author = e.optString("author", ""),
                                    publishedAt = e.optString("publishedAt", ""),
                                    publishedAtMillis = e.optLong("publishedAtMillis", 0L),
                                    leadImageUrl = e.optString("leadImageUrl", ""),
                                    siteName = e.optString("siteName", ""),
                                    excerpt = e.optString("excerpt", ""),
                                    dek = e.optString("dek", ""),
                                    wordCount = e.optInt("wordCount", 0),
                                    direction = e.optString("direction", ""),
                                    extractorName = e.optString("extractorName", ""),
                                    extractorVersion = e.optString("extractorVersion", ""),
                                    fetchedAt = e.optLong("fetchedAt", 0L),
                                    contentHash = e.optString("contentHash", ""),
                                    errorKind = e.optString("errorKind", ""),
                                    retryAfterAt = e.optLong("retryAfterAt", 0L),
                                )
                            }
                        }
                        val checkedArr = obj.optJSONArray("coverChecked")
                        val coverChecked = HashSet<String>()
                        if (checkedArr != null) {
                            for (i in 0 until checkedArr.length()) {
                                val id = checkedArr.optString(i, "")
                                if (id.isNotEmpty()) coverChecked += id
                            }
                        }
                        map[feedId] = FeedCacheEntry(
                            feedId = feedId,
                            feedUrl = obj.optString("feedUrl", ""),
                            title = obj.optString("title", ""),
                            avatarUrl = obj.optString("avatarUrl", ""),
                            etag = obj.optString("etag", "").ifEmpty { null },
                            lastModified = obj.optString("lastModified", "").ifEmpty { null },
                            lastFetchedAt = obj.optLong("lastFetchedAt", 0L),
                            lastError = obj.optString("lastError", "").ifEmpty { null },
                            unsupportedFormat = obj.optBoolean("unsupportedFormat", false),
                            articles = articles,
                            extracted = extractedMap,
                            coverChecked = coverChecked,
                        )
                    }
                }
                val prefsObj = root.optJSONObject("feedPrefs")
                if (prefsObj != null) {
                    val prefs = LinkedHashMap<String, Boolean>()
                    for (feedId in prefsObj.keys()) {
                        prefs[feedId] = prefsObj.optBoolean(feedId, DEFAULT_FULL_TEXT_ENABLED)
                    }
                    feedPrefs = prefs
                }
            } catch (_: Exception) {
                // Corrupt cache is treated as empty; next refresh repopulates it.
            }
        }
        loaded = map
        if (feedPrefs == null) feedPrefs = LinkedHashMap()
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
            if (entry.avatarUrl.isNotBlank()) obj.put("avatarUrl", entry.avatarUrl)
            if (!entry.etag.isNullOrBlank()) obj.put("etag", entry.etag)
            if (!entry.lastModified.isNullOrBlank()) obj.put("lastModified", entry.lastModified)
            if (!entry.lastError.isNullOrBlank()) obj.put("lastError", entry.lastError)
            if (entry.unsupportedFormat) obj.put("unsupportedFormat", true)
            if (entry.coverChecked.isNotEmpty()) {
                val checkedArr = JSONArray()
                for (id in entry.coverChecked) checkedArr.put(id)
                obj.put("coverChecked", checkedArr)
            }
            if (entry.extracted.isNotEmpty()) {
                val extractedObj = JSONObject()
                for ((articleId, ex) in entry.extracted) {
                    extractedObj.put(
                        articleId,
                        JSONObject()
                            .put("html", ex.html)
                            .put("baseUrl", ex.baseUrl)
                            .put("title", ex.title)
                            .put("author", ex.author)
                            .put("publishedAt", ex.publishedAt)
                            .put("publishedAtMillis", ex.publishedAtMillis)
                            .put("leadImageUrl", ex.leadImageUrl)
                            .put("siteName", ex.siteName)
                            .put("excerpt", ex.excerpt)
                            .put("dek", ex.dek)
                            .put("wordCount", ex.wordCount)
                            .put("direction", ex.direction)
                            .put("extractorName", ex.extractorName)
                            .put("extractorVersion", ex.extractorVersion)
                            .put("fetchedAt", ex.fetchedAt)
                            .put("contentHash", ex.contentHash)
                            .put("errorKind", ex.errorKind)
                            .put("retryAfterAt", ex.retryAfterAt),
                    )
                }
                obj.put("extracted", extractedObj)
            }
            feedsObj.put(feedId, obj)
        }
        val root = JSONObject()
            .put("schemaVersion", 1)
            .put("feeds", feedsObj)
        if (feedPrefs?.isNotEmpty() == true) {
            val prefsObj = JSONObject()
            for ((feedId, enabled) in feedPrefs!!) {
                prefsObj.put(feedId, enabled)
            }
            root.put("feedPrefs", prefsObj)
        }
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
        val avatarUrl: String = "",
        val etag: String? = null,
        val lastModified: String? = null,
        val lastFetchedAt: Long = 0L,
        val lastError: String? = null,
        val unsupportedFormat: Boolean = false,
        val articles: List<ParsedArticle> = emptyList(),
        /** Extractions keyed by article id; kept apart from [articles] on purpose. */
        val extracted: Map<String, StoredExtraction> = emptyMap(),
        /** Article ids whose page was already checked for a cover. */
        val coverChecked: Set<String> = emptySet(),
    )

    /**
     * One article's extraction, kept beside the feed record. A failed attempt
     * keeps its [errorKind] and [retryAfterAt] without discarding a body an
     * earlier attempt stored, so the reader still opens the article offline.
     */
    private data class StoredExtraction(
        val html: String = "",
        val baseUrl: String = "",
        val title: String = "",
        val author: String = "",
        val publishedAt: String = "",
        val publishedAtMillis: Long = 0L,
        val leadImageUrl: String = "",
        val siteName: String = "",
        val excerpt: String = "",
        val dek: String = "",
        val wordCount: Int = 0,
        val direction: String = "",
        val extractorName: String = "",
        val extractorVersion: String = "",
        val fetchedAt: Long = 0L,
        val contentHash: String = "",
        val errorKind: String = "",
        val retryAfterAt: Long = 0L,
    )

    companion object {
        const val DEFAULT_MAX_ARTICLES_PER_FEED = 200
        const val CACHE_FILE_NAME = "rss_cache.json"
        const val DEFAULT_FULL_TEXT_ENABLED = true
        private const val HEX_CHARS = "0123456789abcdef"
    }
}
