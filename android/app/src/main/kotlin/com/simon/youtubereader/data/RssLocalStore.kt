package com.simon.youtubereader.data

import android.content.ContentValues
import android.database.sqlite.SQLiteDatabase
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
 * On Android, rows live in SQLite (`rss_cache.sqlite`) with a one-time lossless
 * migration from legacy `rss_cache.json`. All reads and writes are incremental
 * so the 17 MB cache is never loaded or rewritten as a single JSON blob at
 * startup or on every refresh. Each feed is capped at [maxArticlesPerFeed] items.
 */
class RssLocalStore(
    private val cacheFile: File,
    private val maxArticlesPerFeed: Int = DEFAULT_MAX_ARTICLES_PER_FEED,
) {
    private val mutex = Mutex()
    private val useSqlite = AndroidSqliteStore.isAndroidSqliteAvailable()
    private val sqlite: AndroidSqliteStore? = if (useSqlite) {
        AndroidSqliteStore(AndroidSqliteStore.sqliteFileFor(cacheFile), SCHEMA_STATEMENTS)
    } else {
        null
    }
    private var loaded: MutableMap<String, FeedCacheEntry>? = null
    private var feedPrefs: MutableMap<String, Boolean>? = null

    suspend fun loadSnapshot(feeds: List<SyncedFeed>): RssCacheSnapshot = withContext(Dispatchers.IO) {
        mutex.withLock {
            val db = sqlite
            if (db != null) {
                ensureMigrated(db)
                if (feeds.isNotEmpty()) {
                    pruneDeletedFeeds(db, feeds.mapTo(HashSet()) { it.id })
                }
                return@withLock snapshotFromSqlite(db, feeds)
            }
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
            val db = sqlite
            if (db != null) {
                ensureMigrated(db)
                db.writable().rawQuery(
                    "SELECT etag, last_modified FROM feeds WHERE feed_id = ? LIMIT 1",
                    arrayOf(feedId),
                ).use { c ->
                    return@withLock if (c.moveToFirst()) {
                        c.getString(0)?.ifEmpty { null } to c.getString(1)?.ifEmpty { null }
                    } else {
                        null to null
                    }
                }
            }
            val entry = ensureLoaded()[feedId]
            entry?.etag to entry?.lastModified
        }
    }

    suspend fun avatarUrlFor(feedId: String): String = withContext(Dispatchers.IO) {
        mutex.withLock {
            val db = sqlite
            if (db != null) {
                ensureMigrated(db)
                db.writable().rawQuery(
                    "SELECT avatar_url FROM feeds WHERE feed_id = ? LIMIT 1",
                    arrayOf(feedId),
                ).use { c ->
                    return@withLock if (c.moveToFirst()) c.getString(0).orEmpty() else ""
                }
            }
            ensureLoaded()[feedId]?.avatarUrl.orEmpty()
        }
    }

    suspend fun applyOutcomes(
        feeds: List<SyncedFeed>,
        outcomes: Map<String, FeedFetchOutcome>,
        nowMillis: Long = System.currentTimeMillis(),
    ): RssCacheSnapshot = withContext(Dispatchers.IO) {
        mutex.withLock {
            val db = sqlite
            if (db != null) {
                ensureMigrated(db)
                db.inTransaction { tx ->
                    if (feeds.isNotEmpty()) {
                        pruneDeletedFeedsTx(tx, feeds.mapTo(HashSet()) { it.id })
                    }
                    for (feed in feeds) {
                        val outcome = outcomes[feed.id] ?: continue
                        val existingMeta = queryFeedMeta(tx, feed.id)
                        when (outcome) {
                            is FeedFetchOutcome.Updated -> {
                                val existingCovers = queryFeedHeroImages(tx, feed.id)
                                val existingChecked = queryFeedCoverChecked(tx, feed.id)
                                val resolvedTitle = feed.title.ifBlank { outcome.feed.title }
                                val resolvedAvatar = outcome.avatarUrl.ifBlank { existingMeta?.avatarUrl.orEmpty() }
                                val fullText = existingMeta?.fullTextEnabled ?: DEFAULT_FULL_TEXT_ENABLED
                                upsertFeedMeta(
                                    tx,
                                    feedId = feed.id,
                                    feedUrl = feed.feedUrl,
                                    title = resolvedTitle,
                                    avatarUrl = resolvedAvatar,
                                    etag = outcome.etag,
                                    lastModified = outcome.lastModified,
                                    lastFetchedAt = nowMillis,
                                    lastError = null,
                                    unsupportedFormat = false,
                                    fullTextEnabled = fullText,
                                )
                                for (art in outcome.feed.articles) {
                                    val prevHero = existingCovers[art.id]
                                    val finalHero = if (art.heroImageUrl.isBlank() && !prevHero.isNullOrBlank()) {
                                        prevHero
                                    } else {
                                        art.heroImageUrl
                                    }
                                    upsertArticle(tx, feed.id, art.copy(heroImageUrl = finalHero), coverChecked = art.id in existingChecked)
                                }
                                capFeedArticles(tx, feed.id, maxArticlesPerFeed)
                            }
                            is FeedFetchOutcome.NotModified -> {
                                upsertFeedMeta(
                                    tx,
                                    feedId = feed.id,
                                    feedUrl = feed.feedUrl,
                                    title = feed.title.ifBlank { existingMeta?.title.orEmpty() },
                                    avatarUrl = outcome.avatarUrl.ifBlank { existingMeta?.avatarUrl.orEmpty() },
                                    etag = existingMeta?.etag,
                                    lastModified = existingMeta?.lastModified,
                                    lastFetchedAt = nowMillis,
                                    lastError = null,
                                    unsupportedFormat = false,
                                    fullTextEnabled = existingMeta?.fullTextEnabled ?: DEFAULT_FULL_TEXT_ENABLED,
                                )
                            }
                            is FeedFetchOutcome.Failed -> {
                                upsertFeedMeta(
                                    tx,
                                    feedId = feed.id,
                                    feedUrl = feed.feedUrl,
                                    title = feed.title.ifBlank { existingMeta?.title.orEmpty() },
                                    avatarUrl = existingMeta?.avatarUrl.orEmpty(),
                                    etag = existingMeta?.etag,
                                    lastModified = existingMeta?.lastModified,
                                    lastFetchedAt = nowMillis,
                                    lastError = outcome.message,
                                    unsupportedFormat = outcome.unsupportedFormat,
                                    fullTextEnabled = existingMeta?.fullTextEnabled ?: DEFAULT_FULL_TEXT_ENABLED,
                                )
                            }
                        }
                    }
                }
                return@withLock snapshotFromSqlite(db, feeds)
            }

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

    private fun snapshotFromSqlite(
        db: AndroidSqliteStore,
        feeds: List<SyncedFeed>,
    ): RssCacheSnapshot {
        val rawDb = db.writable()
        val feedTitleById = feeds.associate { it.id to it.title }
        val articles = ArrayList<ArticleItem>()
        val errors = ArrayList<FeedError>()
        var lastRefreshedAt = 0L

        for (feed in feeds) {
            val meta = queryFeedMeta(rawDb, feed.id) ?: continue
            if (meta.lastFetchedAt > lastRefreshedAt) lastRefreshedAt = meta.lastFetchedAt
            val resolvedSource = feedTitleById[feed.id]?.ifBlank { meta.title } ?: meta.title
            val extractedById = queryFeedExtractions(rawDb, feed.id)
            rawDb.rawQuery(
                "SELECT id, feed_id, source_title, title, link, author, published_at, published_at_millis, summary, hero_image_url, content_html " +
                    "FROM articles WHERE feed_id = ? ORDER BY published_at_millis DESC, id ASC",
                arrayOf(feed.id),
            ).use { c ->
                while (c.moveToNext()) {
                    val art = ParsedArticle(
                        id = c.getString(0) ?: "",
                        feedId = c.getString(1) ?: feed.id,
                        sourceTitle = c.getString(2) ?: "",
                        title = c.getString(3) ?: "",
                        link = c.getString(4) ?: "",
                        author = c.getString(5) ?: "",
                        publishedAt = c.getString(6) ?: "",
                        publishedAtMillis = c.getLong(7),
                        summary = c.getString(8) ?: "",
                        heroImageUrl = c.getString(9) ?: "",
                        contentHtml = c.getString(10) ?: "",
                    )
                    articles += buildArticleItem(
                        art = art,
                        extracted = extractedById[art.id],
                        avatarUrl = meta.avatarUrl,
                        resolvedSource = resolvedSource,
                        feedReaderViewAlwaysEnabled = meta.fullTextEnabled,
                    )
                }
            }
            val err = meta.lastError
            if (!err.isNullOrBlank()) {
                errors += FeedError(
                    feedId = feed.id,
                    feedTitle = resolvedSource.ifBlank { feed.feedUrl },
                    message = err,
                    unsupportedFormat = meta.unsupportedFormat,
                )
            }
        }
        return RssCacheSnapshot(articles = articles, feedErrors = errors, lastRefreshedAt = lastRefreshedAt)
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
                articles += buildArticleItem(
                    art = art,
                    extracted = entry.extracted[art.id],
                    avatarUrl = entry.avatarUrl,
                    resolvedSource = resolvedSource,
                    feedReaderViewAlwaysEnabled = fullTextOn,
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

    private fun buildArticleItem(
        art: ParsedArticle,
        extracted: StoredExtraction?,
        avatarUrl: String,
        resolvedSource: String,
        feedReaderViewAlwaysEnabled: Boolean,
    ): ArticleItem {
        val feedRendered = ArticleHtmlSanitizer.sanitize(
            art.contentHtml.ifBlank { art.summary },
            art.link.ifBlank { "" },
        )
        // A failure-only record has no body; the feed rendering stays in charge
        // so a failed attempt never hides the article text already on screen.
        val validExtracted = extracted?.takeIf { it.html.isNotBlank() }
        if (validExtracted == null) {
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
                feedAvatarUrl = avatarUrl,
            )
        }
        return ArticleItem(
            id = art.id,
            feedId = art.feedId,
            sourceTitle = resolvedSource.ifBlank { validExtracted.siteName }.ifBlank { art.sourceTitle },
            title = art.title.ifBlank { validExtracted.title },
            link = art.link,
            author = art.author.ifBlank { validExtracted.author },
            publishedAt = art.publishedAt.ifBlank { validExtracted.publishedAt },
            publishedAtMillis = art.publishedAtMillis.takeIf { it > 0L } ?: validExtracted.publishedAtMillis,
            summary = art.summary,
            heroImageUrl = art.heroImageUrl.ifBlank { validExtracted.leadImageUrl },
            renderedHtml = validExtracted.html,
            renderedSource = "extracted",
            baseUrl = validExtracted.baseUrl,
            templateVersion = ArticleHtmlSanitizer.VERSION.toString(),
            extractorVersion = validExtracted.extractorVersion,
            feedRenderedHtml = feedRendered,
            feedBaseUrl = art.link,
            extractOnOpen = feedReaderViewAlwaysEnabled,
            feedAvatarUrl = avatarUrl,
        )
    }

    suspend fun saveExtraction(
        feedId: String,
        articleId: String,
        extracted: ExtractedArticle,
        nowMillis: Long = System.currentTimeMillis(),
    ): ArticleItem? = withContext(Dispatchers.IO) {
        mutex.withLock {
            if (extracted.content.isBlank()) return@withLock null
            val sanitized = ArticleHtmlSanitizer.sanitize(extracted.content, extracted.url)
            if (sanitized.isBlank()) return@withLock null
            val db = sqlite
            if (db != null) {
                ensureMigrated(db)
                val rawDb = db.writable()
                val meta = queryFeedMeta(rawDb, feedId) ?: return@withLock null
                val article = querySingleArticle(rawDb, feedId, articleId) ?: return@withLock null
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
                db.inTransaction { tx ->
                    upsertExtraction(tx, feedId, articleId, stored)
                }
                return@withLock buildArticleItem(
                    art = article,
                    extracted = stored,
                    avatarUrl = meta.avatarUrl,
                    resolvedSource = meta.title,
                    feedReaderViewAlwaysEnabled = meta.fullTextEnabled,
                )
            }

            val entries = ensureLoaded()
            val entry = entries[feedId] ?: return@withLock null
            val article = entry.articles.firstOrNull { it.id == articleId } ?: return@withLock null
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
            buildArticleItem(
                art = article,
                extracted = stored,
                avatarUrl = entry.avatarUrl,
                resolvedSource = entry.title,
                feedReaderViewAlwaysEnabled = fullTextPreference(feedId),
            )
        }
    }

    suspend fun recordExtractionFailure(
        feedId: String,
        articleId: String,
        errorKind: String,
        retryAfterAt: Long = 0L,
        nowMillis: Long = System.currentTimeMillis(),
    ): Boolean = withContext(Dispatchers.IO) {
        mutex.withLock {
            if (errorKind.isBlank()) return@withLock false
            val db = sqlite
            if (db != null) {
                ensureMigrated(db)
                val rawDb = db.writable()
                if (querySingleArticle(rawDb, feedId, articleId) == null) return@withLock false
                val existing = querySingleExtraction(rawDb, feedId, articleId) ?: StoredExtraction()
                val updated = existing.copy(
                    errorKind = errorKind,
                    retryAfterAt = retryAfterAt,
                    fetchedAt = nowMillis,
                )
                db.inTransaction { tx ->
                    upsertExtraction(tx, feedId, articleId, updated)
                }
                return@withLock true
            }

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

    suspend fun coverCandidates(feeds: List<SyncedFeed>, limitPerFeed: Int): List<RssCoverCandidate> =
        withContext(Dispatchers.IO) {
            if (limitPerFeed <= 0) return@withContext emptyList()
            mutex.withLock {
                val db = sqlite
                if (db != null) {
                    ensureMigrated(db)
                    val out = ArrayList<RssCoverCandidate>()
                    val rawDb = db.writable()
                    for (feed in feeds) {
                        rawDb.rawQuery(
                            "SELECT id, link FROM articles WHERE feed_id = ? AND cover_checked = 0 AND length(hero_image_url) = 0 AND length(link) > 0 " +
                                "ORDER BY published_at_millis DESC, id ASC LIMIT ?",
                            arrayOf(feed.id, limitPerFeed.toString()),
                        ).use { c ->
                            while (c.moveToNext()) {
                                out += RssCoverCandidate(feed.id, c.getString(0) ?: "", c.getString(1) ?: "")
                            }
                        }
                    }
                    return@withLock out
                }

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

    suspend fun applyCoverResults(
        feeds: List<SyncedFeed>,
        updates: List<RssCoverUpdate>,
    ): RssCacheSnapshot? = withContext(Dispatchers.IO) {
        if (updates.isEmpty()) return@withContext null
        mutex.withLock {
            val db = sqlite
            if (db != null) {
                ensureMigrated(db)
                var changed = false
                db.inTransaction { tx ->
                    for (update in updates) {
                        if (!update.checked || update.articleId.isBlank()) continue
                        val existingHero = querySingleHeroImage(tx, update.feedId, update.articleId) ?: continue
                        val cv = ContentValues().apply {
                            put("cover_checked", 1)
                            if (existingHero.isBlank() && update.heroImageUrl.isNotBlank()) {
                                put("hero_image_url", update.heroImageUrl)
                            }
                        }
                        tx.update("articles", cv, "feed_id = ? AND id = ?", arrayOf(update.feedId, update.articleId))
                        changed = true
                    }
                }
                return@withLock if (changed) snapshotFromSqlite(db, feeds) else null
            }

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
            val db = sqlite
            if (db != null) {
                ensureMigrated(db)
                db.writable().rawQuery(
                    "SELECT full_text_enabled FROM feeds WHERE feed_id = ? LIMIT 1",
                    arrayOf(feedId),
                ).use { c ->
                    return@withLock if (c.moveToFirst()) c.getInt(0) != 0 else DEFAULT_FULL_TEXT_ENABLED
                }
            }
            ensureLoadedPrefs()
            fullTextPreference(feedId)
        }
    }

    suspend fun setFullTextEnabled(feedId: String, enabled: Boolean): Boolean = withContext(Dispatchers.IO) {
        mutex.withLock {
            val db = sqlite
            if (db != null) {
                ensureMigrated(db)
                db.inTransaction { tx ->
                    val existing = queryFeedMeta(tx, feedId)
                    upsertFeedMeta(
                        tx,
                        feedId = feedId,
                        feedUrl = existing?.feedUrl.orEmpty(),
                        title = existing?.title.orEmpty(),
                        avatarUrl = existing?.avatarUrl.orEmpty(),
                        etag = existing?.etag,
                        lastModified = existing?.lastModified,
                        lastFetchedAt = existing?.lastFetchedAt ?: 0L,
                        lastError = existing?.lastError,
                        unsupportedFormat = existing?.unsupportedFormat ?: false,
                        fullTextEnabled = enabled,
                    )
                }
                return@withLock true
            }
            val entries = ensureLoaded()
            ensureLoadedPrefs()[feedId] = enabled
            persistLocked(entries)
            true
        }
    }

    private fun ensureMigrated(db: AndroidSqliteStore) {
        if (db.getMeta(AndroidSqliteStore.KEY_MIGRATED_FROM_JSON) == "1") return
        val legacyEntries = LinkedHashMap<String, FeedCacheEntry>()
        val legacyPrefs = LinkedHashMap<String, Boolean>()
        loadLegacyInto(legacyEntries, legacyPrefs)
        db.inTransaction { tx ->
            for ((feedId, entry) in legacyEntries) {
                val fullText = legacyPrefs[feedId] ?: DEFAULT_FULL_TEXT_ENABLED
                upsertFeedMeta(
                    tx,
                    feedId = feedId,
                    feedUrl = entry.feedUrl,
                    title = entry.title,
                    avatarUrl = entry.avatarUrl,
                    etag = entry.etag,
                    lastModified = entry.lastModified,
                    lastFetchedAt = entry.lastFetchedAt,
                    lastError = entry.lastError,
                    unsupportedFormat = entry.unsupportedFormat,
                    fullTextEnabled = fullText,
                )
                for (art in entry.articles) {
                    upsertArticle(tx, feedId, art, coverChecked = art.id in entry.coverChecked)
                }
                for ((articleId, ex) in entry.extracted) {
                    upsertExtraction(tx, feedId, articleId, ex)
                }
            }
            for ((feedId, enabled) in legacyPrefs) {
                if (feedId !in legacyEntries) {
                    upsertFeedMeta(
                        tx,
                        feedId = feedId,
                        feedUrl = "",
                        title = "",
                        avatarUrl = "",
                        etag = null,
                        lastModified = null,
                        lastFetchedAt = 0L,
                        lastError = null,
                        unsupportedFormat = false,
                        fullTextEnabled = enabled,
                    )
                }
            }
            db.putMeta(tx, AndroidSqliteStore.KEY_MIGRATED_FROM_JSON, "1")
        }
    }

    private fun pruneDeletedFeeds(db: AndroidSqliteStore, liveIds: Set<String>) {
        db.inTransaction { tx -> pruneDeletedFeedsTx(tx, liveIds) }
    }

    private fun pruneDeletedFeedsTx(tx: SQLiteDatabase, liveIds: Set<String>) {
        val toDelete = ArrayList<String>()
        tx.rawQuery("SELECT feed_id FROM feeds", null).use { c ->
            while (c.moveToNext()) {
                val id = c.getString(0) ?: continue
                if (id !in liveIds) toDelete += id
            }
        }
        for (id in toDelete) {
            tx.delete("extractions", "feed_id = ?", arrayOf(id))
            tx.delete("articles", "feed_id = ?", arrayOf(id))
            tx.delete("feeds", "feed_id = ?", arrayOf(id))
        }
    }

    private fun queryFeedMeta(db: SQLiteDatabase, feedId: String): FeedMeta? {
        db.rawQuery(
            "SELECT feed_id, feed_url, title, avatar_url, etag, last_modified, last_fetched_at, last_error, unsupported_format, full_text_enabled " +
                "FROM feeds WHERE feed_id = ? LIMIT 1",
            arrayOf(feedId),
        ).use { c ->
            if (!c.moveToFirst()) return null
            return FeedMeta(
                feedId = c.getString(0) ?: feedId,
                feedUrl = c.getString(1) ?: "",
                title = c.getString(2) ?: "",
                avatarUrl = c.getString(3) ?: "",
                etag = c.getString(4)?.ifEmpty { null },
                lastModified = c.getString(5)?.ifEmpty { null },
                lastFetchedAt = c.getLong(6),
                lastError = c.getString(7)?.ifEmpty { null },
                unsupportedFormat = c.getInt(8) != 0,
                fullTextEnabled = c.getInt(9) != 0,
            )
        }
    }

    private fun upsertFeedMeta(
        tx: SQLiteDatabase,
        feedId: String,
        feedUrl: String,
        title: String,
        avatarUrl: String,
        etag: String?,
        lastModified: String?,
        lastFetchedAt: Long,
        lastError: String?,
        unsupportedFormat: Boolean,
        fullTextEnabled: Boolean,
    ) {
        val cv = ContentValues().apply {
            put("feed_id", feedId)
            put("feed_url", feedUrl)
            put("title", title)
            put("avatar_url", avatarUrl)
            put("etag", etag ?: "")
            put("last_modified", lastModified ?: "")
            put("last_fetched_at", lastFetchedAt)
            put("last_error", lastError ?: "")
            put("unsupported_format", if (unsupportedFormat) 1 else 0)
            put("full_text_enabled", if (fullTextEnabled) 1 else 0)
        }
        tx.insertWithOnConflict("feeds", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
    }

    private fun queryFeedHeroImages(tx: SQLiteDatabase, feedId: String): Map<String, String> {
        val out = HashMap<String, String>()
        tx.rawQuery(
            "SELECT id, hero_image_url FROM articles WHERE feed_id = ? AND length(hero_image_url) > 0",
            arrayOf(feedId),
        ).use { c ->
            while (c.moveToNext()) {
                val id = c.getString(0) ?: continue
                out[id] = c.getString(1) ?: ""
            }
        }
        return out
    }

    private fun queryFeedCoverChecked(tx: SQLiteDatabase, feedId: String): Set<String> {
        val out = HashSet<String>()
        tx.rawQuery(
            "SELECT id FROM articles WHERE feed_id = ? AND cover_checked != 0",
            arrayOf(feedId),
        ).use { c ->
            while (c.moveToNext()) {
                val id = c.getString(0) ?: continue
                out += id
            }
        }
        return out
    }

    private fun querySingleHeroImage(tx: SQLiteDatabase, feedId: String, articleId: String): String? {
        tx.rawQuery(
            "SELECT hero_image_url FROM articles WHERE feed_id = ? AND id = ? LIMIT 1",
            arrayOf(feedId, articleId),
        ).use { c ->
            return if (c.moveToFirst()) c.getString(0) ?: "" else null
        }
    }

    private fun querySingleArticle(db: SQLiteDatabase, feedId: String, articleId: String): ParsedArticle? {
        db.rawQuery(
            "SELECT id, feed_id, source_title, title, link, author, published_at, published_at_millis, summary, hero_image_url, content_html " +
                "FROM articles WHERE feed_id = ? AND id = ? LIMIT 1",
            arrayOf(feedId, articleId),
        ).use { c ->
            if (!c.moveToFirst()) return null
            return ParsedArticle(
                id = c.getString(0) ?: "",
                feedId = c.getString(1) ?: feedId,
                sourceTitle = c.getString(2) ?: "",
                title = c.getString(3) ?: "",
                link = c.getString(4) ?: "",
                author = c.getString(5) ?: "",
                publishedAt = c.getString(6) ?: "",
                publishedAtMillis = c.getLong(7),
                summary = c.getString(8) ?: "",
                heroImageUrl = c.getString(9) ?: "",
                contentHtml = c.getString(10) ?: "",
            )
        }
    }

    private fun upsertArticle(tx: SQLiteDatabase, feedId: String, art: ParsedArticle, coverChecked: Boolean?) {
        val checkedVal = coverChecked ?: run {
            tx.rawQuery(
                "SELECT cover_checked FROM articles WHERE feed_id = ? AND id = ? LIMIT 1",
                arrayOf(feedId, art.id),
            ).use { c -> c.moveToFirst() && c.getInt(0) != 0 }
        }
        val cv = ContentValues().apply {
            put("feed_id", feedId)
            put("id", art.id)
            put("source_title", art.sourceTitle)
            put("title", art.title)
            put("link", art.link)
            put("author", art.author)
            put("published_at", art.publishedAt)
            put("published_at_millis", art.publishedAtMillis)
            put("summary", art.summary)
            put("hero_image_url", art.heroImageUrl)
            put("content_html", art.contentHtml)
            put("cover_checked", if (checkedVal) 1 else 0)
        }
        tx.insertWithOnConflict("articles", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
    }

    private fun capFeedArticles(tx: SQLiteDatabase, feedId: String, limit: Int) {
        tx.execSQL(
            "DELETE FROM articles WHERE feed_id = ? AND id NOT IN (" +
                "SELECT id FROM articles WHERE feed_id = ? ORDER BY published_at_millis DESC, id ASC LIMIT ?" +
                ")",
            arrayOf<Any>(feedId, feedId, limit),
        )
        tx.execSQL(
            "DELETE FROM extractions WHERE feed_id = ? AND article_id NOT IN (" +
                "SELECT id FROM articles WHERE feed_id = ?" +
                ")",
            arrayOf<Any>(feedId, feedId),
        )
    }

    private fun queryFeedExtractions(db: SQLiteDatabase, feedId: String): Map<String, StoredExtraction> {
        val out = HashMap<String, StoredExtraction>()
        db.rawQuery(
            "SELECT article_id, html, base_url, title, author, published_at, published_at_millis, lead_image_url, site_name, excerpt, dek, word_count, direction, extractor_name, extractor_version, fetched_at, content_hash, error_kind, retry_after_at " +
                "FROM extractions WHERE feed_id = ?",
            arrayOf(feedId),
        ).use { c ->
            while (c.moveToNext()) {
                val id = c.getString(0) ?: continue
                out[id] = StoredExtraction(
                    html = c.getString(1) ?: "",
                    baseUrl = c.getString(2) ?: "",
                    title = c.getString(3) ?: "",
                    author = c.getString(4) ?: "",
                    publishedAt = c.getString(5) ?: "",
                    publishedAtMillis = c.getLong(6),
                    leadImageUrl = c.getString(7) ?: "",
                    siteName = c.getString(8) ?: "",
                    excerpt = c.getString(9) ?: "",
                    dek = c.getString(10) ?: "",
                    wordCount = c.getInt(11),
                    direction = c.getString(12) ?: "",
                    extractorName = c.getString(13) ?: "",
                    extractorVersion = c.getString(14) ?: "",
                    fetchedAt = c.getLong(15),
                    contentHash = c.getString(16) ?: "",
                    errorKind = c.getString(17) ?: "",
                    retryAfterAt = c.getLong(18),
                )
            }
        }
        return out
    }

    private fun querySingleExtraction(db: SQLiteDatabase, feedId: String, articleId: String): StoredExtraction? {
        db.rawQuery(
            "SELECT html, base_url, title, author, published_at, published_at_millis, lead_image_url, site_name, excerpt, dek, word_count, direction, extractor_name, extractor_version, fetched_at, content_hash, error_kind, retry_after_at " +
                "FROM extractions WHERE feed_id = ? AND article_id = ? LIMIT 1",
            arrayOf(feedId, articleId),
        ).use { c ->
            if (!c.moveToFirst()) return null
            return StoredExtraction(
                html = c.getString(0) ?: "",
                baseUrl = c.getString(1) ?: "",
                title = c.getString(2) ?: "",
                author = c.getString(3) ?: "",
                publishedAt = c.getString(4) ?: "",
                publishedAtMillis = c.getLong(5),
                leadImageUrl = c.getString(6) ?: "",
                siteName = c.getString(7) ?: "",
                excerpt = c.getString(8) ?: "",
                dek = c.getString(9) ?: "",
                wordCount = c.getInt(10),
                direction = c.getString(11) ?: "",
                extractorName = c.getString(12) ?: "",
                extractorVersion = c.getString(13) ?: "",
                fetchedAt = c.getLong(14),
                contentHash = c.getString(15) ?: "",
                errorKind = c.getString(16) ?: "",
                retryAfterAt = c.getLong(17),
            )
        }
    }

    private fun upsertExtraction(tx: SQLiteDatabase, feedId: String, articleId: String, ex: StoredExtraction) {
        val cv = ContentValues().apply {
            put("feed_id", feedId)
            put("article_id", articleId)
            put("html", ex.html)
            put("base_url", ex.baseUrl)
            put("title", ex.title)
            put("author", ex.author)
            put("published_at", ex.publishedAt)
            put("published_at_millis", ex.publishedAtMillis)
            put("lead_image_url", ex.leadImageUrl)
            put("site_name", ex.siteName)
            put("excerpt", ex.excerpt)
            put("dek", ex.dek)
            put("word_count", ex.wordCount)
            put("direction", ex.direction)
            put("extractor_name", ex.extractorName)
            put("extractor_version", ex.extractorVersion)
            put("fetched_at", ex.fetchedAt)
            put("content_hash", ex.contentHash)
            put("error_kind", ex.errorKind)
            put("retry_after_at", ex.retryAfterAt)
        }
        tx.insertWithOnConflict("extractions", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
    }

    private fun fullTextPreference(feedId: String): Boolean =
        feedPrefs?.get(feedId) ?: DEFAULT_FULL_TEXT_ENABLED

    private fun ensureLoadedPrefs(): MutableMap<String, Boolean> {
        ensureLoaded()
        if (feedPrefs == null) feedPrefs = LinkedHashMap()
        return feedPrefs!!
    }

    private fun ensureLoaded(): MutableMap<String, FeedCacheEntry> {
        loaded?.let { return it }
        val map = LinkedHashMap<String, FeedCacheEntry>()
        val prefs = LinkedHashMap<String, Boolean>()
        loadLegacyInto(map, prefs)
        loaded = map
        feedPrefs = prefs
        return map
    }

    private fun loadLegacyInto(
        map: MutableMap<String, FeedCacheEntry>,
        prefs: MutableMap<String, Boolean>,
    ) {
        if (!cacheFile.exists()) return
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
                for (feedId in prefsObj.keys()) {
                    prefs[feedId] = prefsObj.optBoolean(feedId, DEFAULT_FULL_TEXT_ENABLED)
                }
            }
        } catch (_: Exception) {
            // Corrupt cache is treated as empty; next refresh repopulates it.
        }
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

    private data class FeedMeta(
        val feedId: String,
        val feedUrl: String,
        val title: String,
        val avatarUrl: String,
        val etag: String?,
        val lastModified: String?,
        val lastFetchedAt: Long,
        val lastError: String?,
        val unsupportedFormat: Boolean,
        val fullTextEnabled: Boolean,
    )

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
        val extracted: Map<String, StoredExtraction> = emptyMap(),
        val coverChecked: Set<String> = emptySet(),
    )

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
        private val SCHEMA_STATEMENTS = listOf(
            AndroidSqliteStore.META_TABLE_SQL,
            """
            CREATE TABLE IF NOT EXISTS feeds (
                feed_id TEXT PRIMARY KEY NOT NULL,
                feed_url TEXT NOT NULL DEFAULT '',
                title TEXT NOT NULL DEFAULT '',
                avatar_url TEXT NOT NULL DEFAULT '',
                etag TEXT NOT NULL DEFAULT '',
                last_modified TEXT NOT NULL DEFAULT '',
                last_fetched_at INTEGER NOT NULL DEFAULT 0,
                last_error TEXT NOT NULL DEFAULT '',
                unsupported_format INTEGER NOT NULL DEFAULT 0,
                full_text_enabled INTEGER NOT NULL DEFAULT 1
            )
            """.trimIndent(),
            """
            CREATE TABLE IF NOT EXISTS articles (
                feed_id TEXT NOT NULL,
                id TEXT NOT NULL,
                source_title TEXT NOT NULL DEFAULT '',
                title TEXT NOT NULL DEFAULT '',
                link TEXT NOT NULL DEFAULT '',
                author TEXT NOT NULL DEFAULT '',
                published_at TEXT NOT NULL DEFAULT '',
                published_at_millis INTEGER NOT NULL DEFAULT 0,
                summary TEXT NOT NULL DEFAULT '',
                hero_image_url TEXT NOT NULL DEFAULT '',
                content_html TEXT NOT NULL DEFAULT '',
                cover_checked INTEGER NOT NULL DEFAULT 0,
                PRIMARY KEY (feed_id, id)
            )
            """.trimIndent(),
            "CREATE INDEX IF NOT EXISTS idx_rss_articles_feed_pub ON articles(feed_id, published_at_millis DESC, id ASC)",
            """
            CREATE TABLE IF NOT EXISTS extractions (
                feed_id TEXT NOT NULL,
                article_id TEXT NOT NULL,
                html TEXT NOT NULL DEFAULT '',
                base_url TEXT NOT NULL DEFAULT '',
                title TEXT NOT NULL DEFAULT '',
                author TEXT NOT NULL DEFAULT '',
                published_at TEXT NOT NULL DEFAULT '',
                published_at_millis INTEGER NOT NULL DEFAULT 0,
                lead_image_url TEXT NOT NULL DEFAULT '',
                site_name TEXT NOT NULL DEFAULT '',
                excerpt TEXT NOT NULL DEFAULT '',
                dek TEXT NOT NULL DEFAULT '',
                word_count INTEGER NOT NULL DEFAULT 0,
                direction TEXT NOT NULL DEFAULT '',
                extractor_name TEXT NOT NULL DEFAULT '',
                extractor_version TEXT NOT NULL DEFAULT '',
                fetched_at INTEGER NOT NULL DEFAULT 0,
                content_hash TEXT NOT NULL DEFAULT '',
                error_kind TEXT NOT NULL DEFAULT '',
                retry_after_at INTEGER NOT NULL DEFAULT 0,
                PRIMARY KEY (feed_id, article_id)
            )
            """.trimIndent(),
        )
    }
}
