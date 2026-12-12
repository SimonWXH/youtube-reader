package com.simon.youtubereader.data

import org.json.JSONObject

/** A display-ready video, derived from the embedded video of a sync favorite. */
data class VideoItem(
    val id: String,
    val title: String,
    val channelId: String,
    val channelTitle: String,
    val thumbnailUrl: String,
    val publishedAt: String,
    val duration: String,
    val description: String,
)

/** A subscribed RSS feed read from `rss.feeds` in the sync file. */
data class SyncedFeed(
    val id: String,
    val title: String,
    val feedUrl: String,
    val siteUrl: String = "",
    /** Per-feed reader-view opt-in (report 2.1); absent in files that predate it. */
    val readerViewAlwaysEnabled: Boolean = false,
)

/** A display-ready RSS article, either from the local RSS cache or the sync read vector. */
data class ArticleItem(
    val id: String,
    val sourceTitle: String,
    val title: String,
    val feedId: String = "",
    val link: String = "",
    val author: String = "",
    val publishedAt: String = "",
    val publishedAtMillis: Long = 0L,
    val summary: String = "",
    val heroImageUrl: String = "",
    val renderedHtml: String = "",
    val renderedSource: String = "",
    val baseUrl: String = "",
    val templateVersion: String = "",
    val extractorVersion: String = "",
    val errorKind: String = "",
    val retryAfterAt: Long = 0L,
    /** Feed-rendered HTML kept beside possibly-extracted [renderedHtml], so the view can toggle back. */
    val feedRenderedHtml: String = "",
    val feedBaseUrl: String = "",
    /** The owning feed asked for reader view on open (transient, derived from [SyncedFeed]). */
    val extractOnOpen: Boolean = false,
)

/** Everything the UI needs, read from one sync file. */
data class SyncSnapshot(
    val videos: List<VideoItem>,
    val articles: List<ArticleItem>,
    val readVideoIds: Set<String>,
    val readArticleIds: Set<String>,
    val feeds: List<SyncedFeed> = emptyList(),
)

/**
 * A thin, lossless view over `youtube-reader-sync.json`.
 *
 * The backing [JSONObject] is kept intact: unknown fields survive every
 * read/merge/write cycle. [mergeFrom] follows the macOS `MergeSync` contract
 * (last write wins by record `updatedAt` for groups, channels, favorites and the
 * reserved `rss.feeds`/`rss.groups`/`rss.favorites`/`rss.notes` maps, monotonic
 * "read wins" absorption for both read vectors), and only read states are ever
 * written back. A file written here is exactly the shape the macOS client
 * writes and can be read back by it.
 */
class SyncFile internal constructor(private val root: JSONObject) {

    fun updatedAt(): Long = optLong(root, KEY_UPDATED_AT)

    fun snapshot(): SyncSnapshot {
        val channels = root.optJSONObject(KEY_CHANNELS)
        val favorites = root.optJSONObject(KEY_FAVORITES)
        val videos = mutableListOf<VideoItem>()
        if (favorites != null) {
            for (videoId in favorites.keys()) {
                val record = favorites.optJSONObject(videoId) ?: continue
                val video = record.optJSONObject("video") ?: continue
                // Shorts are filtered everywhere in this product.
                if (video.optBoolean("isShort", false)) continue
                val id = video.optString("id", videoId).ifEmpty { videoId }
                val channelId = video.optString("channelID", "")
                val resolvedChannel = channels?.optJSONObject(channelId)
                val channelTitle = video.optString("channelTitle", "")
                    .ifEmpty { resolvedChannel?.optString("title", "") ?: "" }
                videos += VideoItem(
                    id = id,
                    title = video.optString("title", ""),
                    channelId = channelId,
                    channelTitle = channelTitle,
                    thumbnailUrl = video.optString("thumbnailURL", ""),
                    publishedAt = video.optString("publishedAt", ""),
                    duration = video.optString("duration", ""),
                    description = video.optString("description", ""),
                )
            }
        }

        val videoReads = root.optJSONObject(KEY_READ_STATES)
        val rss = root.optJSONObject(KEY_RSS)
        val articleReads = rss?.optJSONObject(KEY_READ_STATES)
        val readVideoIds = readIds(videoReads)
        val readArticleIds = readIds(articleReads)
        val feeds = rss?.optJSONObject("feeds")
        val syncedFeeds = mutableListOf<SyncedFeed>()
        if (feeds != null) {
            for (feedKey in feeds.keys()) {
                val obj = feeds.optJSONObject(feedKey) ?: continue
                if (optLong(obj, "deletedAt") > 0L) continue
                val feedUrl = obj.optString("feedUrl", "").trim()
                if (feedUrl.isEmpty()) continue
                val id = obj.optString("id", feedKey).ifEmpty { feedKey }
                val title = obj.optString("customTitle", "")
                    .ifEmpty { obj.optString("title", "") }
                    .ifEmpty { feedUrl }
                syncedFeeds += SyncedFeed(
                    id = id,
                    title = title,
                    feedUrl = feedUrl,
                    siteUrl = obj.optString("siteUrl", "").trim(),
                    readerViewAlwaysEnabled = obj.optBoolean("readerViewAlwaysEnabled", false),
                )
            }
        }

        // Every article id in the read vector is an article this device knows
        // about; readArticleIds is the subset already read. The list is read
        // history, so the newest read comes first and the id only breaks ties.
        val articleIds = articleReads?.keys()?.asSequence()?.toSet().orEmpty()
        val articles = articleIds.map { id ->
            val feedId = articleFeedId(id)
            val feed = feeds?.optJSONObject(feedId)
            val source = feed?.let {
                it.optString("customTitle", "")
                    .ifEmpty { it.optString("title", "") }
                    .ifEmpty { it.optString("feedUrl", "") }
            }.orEmpty()
            ArticleItem(
                id = id,
                sourceTitle = source,
                title = articleTitle(id, source),
            ) to readTime(articleReads?.optJSONObject(id))
        }

        return SyncSnapshot(
            videos = videos.sortedByDescending { it.publishedAt },
            articles = articles
                .sortedWith(compareByDescending<Pair<ArticleItem, Long>> { it.second }.thenBy { it.first.id })
                .map { it.first },
            readVideoIds = readVideoIds,
            readArticleIds = readArticleIds,
            feeds = syncedFeeds.sortedBy { it.title.lowercase() },
        )
    }

    /**
     * Absorb another sync document exactly as macOS `MergeSync` does, so a
     * write cycle never drops a record another file carried. A read never turns
     * back into unread.
     */
    fun mergeFrom(other: SyncFile) {
        mergeRecords(root, KEY_GROUPS, other.root)
        mergeRecords(root, KEY_CHANNELS, other.root)
        mergeRecords(root, KEY_FAVORITES, other.root)
        absorbReads(root, KEY_READ_STATES, other.root.optJSONObject(KEY_READ_STATES))
        val otherRss = other.root.optJSONObject(KEY_RSS)
        if (otherRss != null) {
            val rss = ensureObject(root, KEY_RSS)
            for (key in RSS_RECORD_MAPS) mergeRecords(rss, key, otherRss)
            absorbReads(rss, KEY_READ_STATES, otherRss.optJSONObject(KEY_READ_STATES))
            val otherRssUpdated = optLong(otherRss, KEY_UPDATED_AT)
            if (otherRssUpdated > optLong(rss, KEY_UPDATED_AT)) {
                rss.put(KEY_UPDATED_AT, otherRssUpdated)
            }
        }
        val otherUpdated = other.updatedAt()
        if (otherUpdated > updatedAt()) root.put(KEY_UPDATED_AT, otherUpdated)
    }

    /** Record this device's read. Out of scope: writing `read: false`. */
    fun markVideoRead(videoId: String, deviceId: String, now: Long) {
        markRead(root, KEY_READ_STATES, videoId, deviceId, now, fullRecords = true)
    }

    fun markArticleRead(articleId: String, deviceId: String, now: Long) {
        val rss = ensureObject(root, KEY_RSS)
        markRead(rss, KEY_READ_STATES, articleId, deviceId, now, fullRecords = false)
    }

    /** Stamp writer identity and timestamps, exactly as the macOS save path does. */
    fun prepareForWrite(deviceId: String, now: Long) {
        root.put(KEY_DEVICE_ID, deviceId)
        if (optLong(root, KEY_UPDATED_AT) < now) root.put(KEY_UPDATED_AT, now)
        val rss = ensureObject(root, KEY_RSS)
        if (rss.optInt("schemaVersion", 0) == 0) rss.put("schemaVersion", 1)
        rss.put("deviceId", deviceId)
        if (optLong(rss, KEY_UPDATED_AT) < now) rss.put(KEY_UPDATED_AT, now)
    }

    fun toJson(): String = root.toString()

    companion object {
        const val SYNC_FILE_NAME = "youtube-reader-sync.json"
        private const val KEY_DEVICE_ID = "deviceID"
        private const val KEY_UPDATED_AT = "updatedAt"
        private const val KEY_READ_STATES = "readStates"
        private const val KEY_RSS = "rss"
        private const val KEY_GROUPS = "groups"
        private const val KEY_CHANNELS = "channels"
        private const val KEY_FAVORITES = "favorites"
        private val RSS_RECORD_MAPS = listOf("feeds", "groups", "favorites", "notes")

        fun parse(text: String): SyncFile = SyncFile(JSONObject(text))

        fun empty(deviceId: String): SyncFile = SyncFile(
            JSONObject()
                .put("schemaVersion", 1)
                .put(KEY_DEVICE_ID, deviceId)
                .put(KEY_UPDATED_AT, 0L)
                .put("groups", JSONObject())
                .put("channels", JSONObject())
                .put(KEY_READ_STATES, JSONObject())
                .put("favorites", JSONObject())
        )

        private fun optLong(obj: JSONObject, key: String): Long =
            try {
                obj.optLong(key, 0L)
            } catch (_: RuntimeException) {
                obj.optString(key, "0").toLongOrNull() ?: 0L
            }

        private fun ensureObject(parent: JSONObject, key: String): JSONObject {
            val existing = parent.optJSONObject(key)
            if (existing != null) return existing
            val created = JSONObject()
            parent.put(key, created)
            return created
        }

        private fun isRead(states: JSONObject?, id: String): Boolean {
            val perDevice = states?.optJSONObject(id) ?: return false
            for (deviceId in perDevice.keys()) {
                if (perDevice.optJSONObject(deviceId)?.optBoolean("read", false) == true) return true
            }
            return false
        }

        private fun readIds(states: JSONObject?): Set<String> {
            if (states == null) return emptySet()
            return states.keys().asSequence().filter { isRead(states, it) }.toSet()
        }

        /** Latest read timestamp across devices; an unread record never counts. */
        private fun readTime(states: JSONObject?): Long {
            if (states == null) return 0L
            var newest = 0L
            for (deviceId in states.keys()) {
                val record = states.optJSONObject(deviceId) ?: continue
                if (!record.optBoolean("read", false)) continue
                val at = optLong(record, KEY_UPDATED_AT)
                if (at > newest) newest = at
            }
            return newest
        }

        /** Keep the record with the higher `updatedAt`, as macOS `MergeSync` does. */
        private fun mergeRecords(targetParent: JSONObject, key: String, source: JSONObject) {
            val incoming = source.optJSONObject(key) ?: return
            val target = ensureObject(targetParent, key)
            for (id in incoming.keys()) {
                val record = incoming.optJSONObject(id) ?: continue
                val current = target.optJSONObject(id)
                if (current == null || optLong(record, KEY_UPDATED_AT) >= optLong(current, KEY_UPDATED_AT)) {
                    target.put(id, record)
                }
            }
        }

        private fun absorbReads(
            targetParent: JSONObject,
            key: String,
            source: JSONObject?,
        ) {
            if (source == null) return
            val target = ensureObject(targetParent, key)
            for (id in source.keys()) {
                val sourceDevices = source.optJSONObject(id) ?: continue
                val targetDevices = ensureObject(target, id)
                for (deviceId in sourceDevices.keys()) {
                    val incoming = sourceDevices.optJSONObject(deviceId) ?: continue
                    if (!incoming.optBoolean("read", false)) continue
                    val incomingAt = optLong(incoming, "updatedAt")
                    val current = targetDevices.optJSONObject(deviceId)
                    if (current == null || !current.optBoolean("read", false) || optLong(current, "updatedAt") < incomingAt) {
                        targetDevices.put(deviceId, incoming)
                    }
                }
            }
        }

        private fun markRead(
            parent: JSONObject,
            key: String,
            id: String,
            deviceId: String,
            now: Long,
            fullRecords: Boolean,
        ) {
            val states = ensureObject(parent, key)
            val perDevice = ensureObject(states, id)
            val current = perDevice.optJSONObject(deviceId)
            if (current != null && current.optBoolean("read", false) && optLong(current, "updatedAt") >= now) return
            val record = JSONObject().put("read", true).put("updatedAt", now)
            if (fullRecords) {
                record.put("videoID", id).put("deviceID", deviceId)
            }
            perDevice.put(deviceId, record)
        }

        /** `art:<feedID>:<hash>`, where a feed id is itself `feed:<16 hex>`. */
        private fun articleFeedId(articleId: String): String =
            articleId.removePrefix("art:").substringBeforeLast(':')

        private fun articleTitle(articleId: String, sourceTitle: String): String {
            val suffix = articleId.substringAfterLast(':', articleId)
            val short = if (suffix.length > 10) suffix.take(10) else suffix
            return if (sourceTitle.isNotBlank()) "$sourceTitle · $short" else "Article $short"
        }
    }
}

/**
 * Reads made on this device that have not been confirmed in the sync file.
 * The journal lives in app preferences, never in `youtube-reader-sync.json`,
 * so the shared file's schema is unchanged. Each entry keeps its original
 * stamp, which makes replay monotonic: it cannot take a read back or lose to
 * a newer record written by another device.
 */
internal data class PendingReads(
    val videos: Map<String, Long> = emptyMap(),
    val articles: Map<String, Long> = emptyMap(),
) {
    fun isEmpty(): Boolean = videos.isEmpty() && articles.isEmpty()

    fun recordVideo(videoId: String, at: Long): PendingReads =
        copy(videos = videos + (videoId to maxOf(videos[videoId] ?: 0L, at)))

    fun recordArticle(articleId: String, at: Long): PendingReads =
        copy(articles = articles + (articleId to maxOf(articles[articleId] ?: 0L, at)))

    /** Replay every pending read into a file freshly read from the sync directory. */
    fun applyTo(file: SyncFile, deviceId: String) {
        videos.forEach { (id, at) -> file.markVideoRead(id, deviceId, at) }
        articles.forEach { (id, at) -> file.markArticleRead(id, deviceId, at) }
    }

    fun toJson(): String {
        val videoStamps = JSONObject()
        videos.forEach { (id, at) -> videoStamps.put(id, at) }
        val articleStamps = JSONObject()
        articles.forEach { (id, at) -> articleStamps.put(id, at) }
        return JSONObject()
            .put(KEY_VIDEOS, videoStamps)
            .put(KEY_ARTICLES, articleStamps)
            .toString()
    }

    companion object {
        private const val KEY_VIDEOS = "videos"
        private const val KEY_ARTICLES = "articles"

        fun fromJson(text: String?): PendingReads {
            if (text.isNullOrEmpty()) return PendingReads()
            return try {
                val root = JSONObject(text)
                PendingReads(
                    stampsOf(root.optJSONObject(KEY_VIDEOS)),
                    stampsOf(root.optJSONObject(KEY_ARTICLES)),
                )
            } catch (_: Exception) {
                PendingReads()
            }
        }

        private fun stampsOf(objectOrNull: JSONObject?): Map<String, Long> {
            if (objectOrNull == null) return emptyMap()
            val stamps = mutableMapOf<String, Long>()
            for (id in objectOrNull.keys()) {
                val at = try {
                    objectOrNull.optLong(id, 0L)
                } catch (_: RuntimeException) {
                    objectOrNull.optString(id, "0").toLongOrNull() ?: 0L
                }
                if (at > 0L) stamps[id] = at
            }
            return stamps
        }
    }
}
