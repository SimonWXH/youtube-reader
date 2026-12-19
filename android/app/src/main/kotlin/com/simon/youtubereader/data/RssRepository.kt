package com.simon.youtubereader.data

import android.content.Context
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withPermit
import java.io.File
import java.net.URI
import java.util.concurrent.atomic.AtomicBoolean

class RssRepository internal constructor(
    private val store: RssLocalStore,
    private val fetcher: RssFetcher,
    private val pageFetcher: ArticlePageFetcher = ArticlePageFetcher(),
    private val aiCache: AiCacheStore? = null,
    private val coverFetcher: RssCoverFetcher? = null,
    private val backfillCoversInBackground: Boolean = false,
) {
    constructor(context: Context, aiCache: AiCacheStore? = null) : this(
        store = RssLocalStore(File(context.filesDir, RssLocalStore.CACHE_FILE_NAME)),
        fetcher = RssFetcher(),
        aiCache = aiCache,
        coverFetcher = RssCoverFetcher(),
        backfillCoversInBackground = true,
    )

    private val coverBackfillScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val coverBackfillScheduled = AtomicBoolean(false)

    suspend fun loadCached(feeds: List<SyncedFeed>): RssCacheSnapshot {
        val snap = store.loadSnapshot(feeds)
        if (feeds.isNotEmpty()) {
            if (backfillCoversInBackground) scheduleCoverBackfill(feeds)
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
        val withCovers = fillCovers(feeds) ?: snap
        if (backfillCoversInBackground) scheduleCoverBackfill(feeds)
        aiCache?.retainSummaries("rss", withCovers.articles.mapTo(HashSet()) { it.id })
        return withCovers
    }

    /**
     * One refresh's cover pass: up to [RssCoverFetcher.MAX_PER_FEED] newest
     * cover-less articles per feed, reading article pages at most
     * [RssCoverFetcher.CONCURRENCY] at a time. Articles whose feed already
     * carried an image or whose page was checked are skipped.
     */
    private suspend fun fillCovers(feeds: List<SyncedFeed>): RssCacheSnapshot? {
        if (coverFetcher == null) return null
        val candidates = store.coverCandidates(feeds, RssCoverFetcher.MAX_PER_FEED)
        if (candidates.isEmpty()) return null
        val updates = fetchCoverBatch(candidates, feeds.associateBy { it.id }, HashMap())
        if (updates.isEmpty()) return null
        return store.applyCoverResults(feeds, updates)
    }

    /**
     * The old-library pass: checks every unchecked cover-less cached article
     * once, in batches of [maxPerFeed] per feed. A page that fails stays
     * unchecked for the next refresh.
     */
    internal suspend fun backfillCovers(
        feeds: List<SyncedFeed>,
        maxPerFeed: Int = RssCoverFetcher.MAX_PER_FEED,
    ): Int {
        if (coverFetcher == null) return 0
        val candidates = store.coverCandidates(feeds, Int.MAX_VALUE)
        if (candidates.isEmpty()) return 0
        val feedById = feeds.associateBy { it.id }
        val siteOgCache = HashMap<String, String>()
        var total = 0
        for (feed in feeds) {
            currentCoroutineContext().ensureActive()
            val feedCandidates = candidates.filter { it.feedId == feed.id }
            if (feedCandidates.isEmpty()) continue
            for (chunk in feedCandidates.chunked(maxPerFeed)) {
                currentCoroutineContext().ensureActive()
                val updates = fetchCoverBatch(chunk, feedById, siteOgCache)
                // Every page in a batch failing means this site or the
                // network is down; stop this feed's backlog and leave the
                // articles unchecked for a later refresh.
                if (updates.isEmpty()) break
                store.applyCoverResults(feeds, updates)
                total += updates.size
            }
        }
        return total
    }

    private suspend fun fetchCoverBatch(
        candidates: List<RssCoverCandidate>,
        feedById: Map<String, SyncedFeed>,
        siteOgCache: MutableMap<String, String>,
    ): List<RssCoverUpdate> {
        val cover = coverFetcher ?: return emptyList()
        if (candidates.isEmpty()) return emptyList()
        return coroutineScope {
            val semaphore = Semaphore(RssCoverFetcher.CONCURRENCY)
            val missingFeeds = candidates.map { it.feedId }.distinct().filter { !siteOgCache.containsKey(it) }
            val siteJobs = missingFeeds.associateWith { feedId ->
                val url = coverHomepageUrl(feedById[feedId])
                async {
                    if (url.isEmpty()) "" else semaphore.withPermit { cover.fetchSiteOgImage(url) }
                }
            }
            for ((feedId, job) in siteJobs) {
                siteOgCache[feedId] = job.await()
            }
            val results = candidates.map { candidate ->
                async { semaphore.withPermit { cover.fetch(candidate.link) } }
            }.awaitAll()

            val counts = HashMap<String, Int>()
            val totals = HashMap<String, Int>()
            for (i in candidates.indices) {
                val outcome = results[i]
                if (outcome !is RssCoverFetchOutcome.Loaded) continue
                val first = outcome.candidates.meta.firstOrNull() ?: continue
                val id = rssCoverIdentity(first)
                if (id.isEmpty()) continue
                val feedId = candidates[i].feedId
                totals[feedId] = (totals[feedId] ?: 0) + 1
                val key = majorityKey(feedId, id)
                counts[key] = (counts[key] ?: 0) + 1
            }
            val majority = HashSet<String>()
            for ((key, count) in counts) {
                val feedId = key.substringBefore('\u0000')
                if (count >= 2 && count * 2 > (totals[feedId] ?: 0)) majority += key
            }
            fun usable(raw: String, feedId: String): String {
                if (raw.isEmpty() || !rssCoverAcceptable(raw) || rssCoverIsGeneric(raw)) return ""
                val id = rssCoverIdentity(raw)
                if (id.isEmpty()) return ""
                val site = siteOgCache[feedId].orEmpty()
                if (site.isNotEmpty() && id == site) return ""
                if (majority.contains(majorityKey(feedId, id))) return ""
                return raw
            }

            val updates = ArrayList<RssCoverUpdate>(candidates.size)
            for (i in candidates.indices) {
                val outcome = results[i] as? RssCoverFetchOutcome.Loaded ?: continue
                val feedId = candidates[i].feedId
                var chosen = ""
                for (meta in outcome.candidates.meta) {
                    val candidate = usable(meta, feedId)
                    if (candidate.isNotEmpty()) {
                        chosen = candidate
                        break
                    }
                }
                if (chosen.isEmpty()) chosen = usable(outcome.candidates.body, feedId)
                updates += RssCoverUpdate(
                    feedId = candidates[i].feedId,
                    articleId = candidates[i].articleId,
                    heroImageUrl = chosen,
                    checked = true,
                )
            }
            updates
        }
    }

    private fun scheduleCoverBackfill(feeds: List<SyncedFeed>) {
        if (coverFetcher == null || feeds.isEmpty()) return
        if (!coverBackfillScheduled.compareAndSet(false, true)) return
        val snapshotFeeds = feeds.toList()
        coverBackfillScope.launch {
            try {
                backfillCovers(snapshotFeeds)
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
            }
        }
    }

    private fun majorityKey(feedId: String, identity: String): String = feedId + "\u0000" + identity

    private fun coverHomepageUrl(feed: SyncedFeed?): String {
        if (feed == null) return ""
        val site = feed.siteUrl.trim()
        if (site.isNotEmpty()) return site
        return try {
            val uri = URI(feed.feedUrl.trim())
            val scheme = uri.scheme.orEmpty()
            val host = uri.host.orEmpty()
            if ((scheme != "http" && scheme != "https") || host.isEmpty()) return ""
            val port = if (uri.port > 0) ":${uri.port}" else ""
            "$scheme://$host$port/"
        } catch (_: Exception) {
            ""
        }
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
         * Sorts [articles] newest-published-first (`publishedAtMillis DESC`), breaking ties by
         * `id ASC`, and applies [unreadOnly] and [query] filters. Reading an article never moves
         * it down the list; only [unreadOnly] hides read articles.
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
                    compareByDescending<ArticleItem> { it.publishedAtMillis }
                        .thenBy { it.id },
                )
                .toList()
        }
    }
}
