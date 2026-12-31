package com.simon.youtubereader.data

import org.json.JSONArray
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
    /** True for rows loaded from channel history rather than the recent refresh window. */
    val isBackfilled: Boolean = false,
)

/** A subscribed channel as published by the Mac, used to filter and label videos. */
data class ChannelInfo(
    val id: String,
    val title: String,
    val avatarUrl: String = "",
    val groupIds: Set<String> = emptySet(),
)

/** A channel group as published by the Mac; group membership is by channel id. */
data class ChannelGroupInfo(
    val id: String,
    val name: String,
    val channelIds: List<String> = emptyList(),
)

/** A subscribed RSS feed read from `rss.feeds` in the sync file. */
data class SyncedFeed(
    val id: String,
    val title: String,
    val feedUrl: String,
    val siteUrl: String = "",
    /** Per-feed reader-view opt-in (report 2.1); absent in files that predate it. */
    val readerViewAlwaysEnabled: Boolean = false,
    /** The feed's own last published change, not the time of a save. */
    val updatedAt: Long = 0L,
)

/**
 * One exact record in the shared `rss.feeds` map. Unlike [SyncedFeed], this
 * includes tombstones, so a subscriber can see an unsubscribe the peer wrote.
 */
data class SyncedFeedRecord(
    val id: String,
    val title: String,
    val feedUrl: String,
    val updatedAt: Long,
    val deleted: Boolean = false,
    val deletedAt: Long = 0L,
) {
    companion object {
        fun fromJson(id: String, obj: JSONObject): SyncedFeedRecord = SyncedFeedRecord(
            id = obj.optString("id", id).ifEmpty { id },
            title = obj.optString("customTitle", "")
                .ifEmpty { obj.optString("title", "") }
                .ifEmpty { obj.optString("feedUrl", "") },
            feedUrl = obj.optString("feedUrl", "").trim(),
            updatedAt = SyncFile.optLong(obj, "updatedAt"),
            deleted = obj.optBoolean("deleted", false),
            deletedAt = SyncFile.optLong(obj, "deletedAt"),
        )
    }
}

/** One RSS group record from `rss.groups`, tombstones included. */
data class SyncedRssGroup(
    val id: String,
    val name: String,
    val feedIds: List<String> = emptyList(),
    val sortOrder: Int = 0,
    val updatedAt: Long = 0L,
    val deleted: Boolean = false,
    val deletedAt: Long = 0L,
) {
    companion object {
        fun fromJson(id: String, obj: JSONObject): SyncedRssGroup {
            val feedIds = obj.optJSONArray("feedIds")?.let { arr ->
                (0 until arr.length()).mapNotNull { index ->
                    arr.optString(index, "").takeIf { it.isNotEmpty() }
                }
            }.orEmpty()
            return SyncedRssGroup(
                id = obj.optString("id", id).ifEmpty { id },
                name = obj.optString("name", ""),
                feedIds = feedIds,
                sortOrder = obj.optInt("sortOrder", 0),
                updatedAt = SyncFile.optLong(obj, "updatedAt"),
                deleted = obj.optBoolean("deleted", false),
                deletedAt = SyncFile.optLong(obj, "deletedAt"),
            )
        }
    }
}

/** One article star in the shared `rss.favorites` map. */
data class RSSFavoriteRecord(
    val articleId: String,
    val favoritedAt: Long,
    val updatedAt: Long,
    val deleted: Boolean = false,
    val deletedAt: Long = 0L,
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
    /** Cached website favicon URL for the owning feed (local cache only, never synced). */
    val feedAvatarUrl: String = "",
)

/** Everything the UI needs, read from one sync file. */
data class SyncSnapshot(
    val videos: List<VideoItem>,
    val articles: List<ArticleItem>,
    val readVideoIds: Set<String>,
    val readArticleIds: Set<String>,
    val feeds: List<SyncedFeed> = emptyList(),
    /** Article ids whose latest shared favorite record is a live star. */
    val starredArticleIds: Set<String> = emptySet(),
    /** Every published subscription record, including unsubscribes. */
    val feedRecords: List<SyncedFeedRecord> = emptyList(),
    val channels: List<ChannelInfo> = emptyList(),
    val groups: List<ChannelGroupInfo> = emptyList(),
    val favoriteVideoIds: Set<String> = emptySet(),
    /** Live RSS groups, ordered as the macOS sidebar shows them. */
    val rssGroups: List<SyncedRssGroup> = emptyList(),
    /** Live Read Later items, newest saved first. */
    val readLaterItems: List<ReadLaterItem> = emptyList(),
    /** Live Read Later highlights across saved pages, oldest first. */
    val readLaterHighlights: List<ReadLaterHighlight> = emptyList(),
    /** All Read Later item records including tombstones. */
    val readLaterItemRecords: List<ReadLaterItem> = emptyList(),
    /** All Read Later highlight records including tombstones. */
    val readLaterHighlightRecords: List<ReadLaterHighlight> = emptyList(),
    val updatedAt: Long = 0L,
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
        val channelsObject = root.optJSONObject(KEY_CHANNELS)
        val groupsObject = root.optJSONObject(KEY_GROUPS)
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
                val resolvedChannel = channelsObject?.optJSONObject(channelId)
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
        val groupRecords = rss?.optJSONObject("groups")?.let { groups ->
            groups.keys().asSequence().mapNotNull { key ->
                groups.optJSONObject(key)?.let { SyncedRssGroup.fromJson(key, it) }
            }.toList()
        }.orEmpty()
        val liveGroups = groupRecords
            .filter { !it.deleted && it.name.isNotBlank() }
            .sortedWith(compareBy({ it.sortOrder }, { it.name.lowercase() }, { it.id }))
        val feedRecords = mutableListOf<SyncedFeedRecord>()
        val syncedFeeds = mutableListOf<SyncedFeed>()
        if (feeds != null) {
            for (feedKey in feeds.keys()) {
                val obj = feeds.optJSONObject(feedKey) ?: continue
                val record = SyncedFeedRecord.fromJson(feedKey, obj)
                feedRecords += record
                if (record.deleted || record.feedUrl.isEmpty()) continue
                val siteUrl = obj.optString("siteUrl", "").trim()
                syncedFeeds += SyncedFeed(
                    id = record.id,
                    title = record.title,
                    feedUrl = record.feedUrl,
                    siteUrl = siteUrl,
                    readerViewAlwaysEnabled = obj.optBoolean("readerViewAlwaysEnabled", false),
                    updatedAt = record.updatedAt,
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

        val readLaterObj = root.optJSONObject(KEY_READ_LATER)
        val readLaterItemRecords = parseReadLaterItems(readLaterObj?.optJSONObject(KEY_RL_ITEMS))
        val readLaterHighlightRecords = parseReadLaterHighlights(readLaterObj?.optJSONObject(KEY_RL_HIGHLIGHTS))
        val liveReadLaterItems = readLaterItemRecords
            .filter { !it.deleted }
            .sortedWith(compareByDescending<ReadLaterItem> { it.updatedAt }.thenBy { it.id })
        val liveReadLaterHighlights = readLaterHighlightRecords
            .filter { !it.deleted }
            .sortedWith(compareBy<ReadLaterHighlight> { it.createdAt }.thenBy { it.id })

        return SyncSnapshot(
            videos = videos.sortedByDescending { it.publishedAt },
            articles = articles
                .sortedWith(compareByDescending<Pair<ArticleItem, Long>> { it.second }.thenBy { it.first.id })
                .map { it.first },
            readVideoIds = readVideoIds,
            readArticleIds = readArticleIds,
            feeds = syncedFeeds.sortedBy { it.title.lowercase() },
            starredArticleIds = starredArticleIds(),
            feedRecords = feedRecords.sortedBy { it.id },
            channels = parseChannels(channelsObject),
            groups = parseGroups(groupsObject),
            favoriteVideoIds = favorites?.keys()?.asSequence()?.toSet().orEmpty(),
            rssGroups = liveGroups,
            readLaterItems = liveReadLaterItems,
            readLaterHighlights = liveReadLaterHighlights,
            readLaterItemRecords = readLaterItemRecords,
            readLaterHighlightRecords = readLaterHighlightRecords,
            updatedAt = updatedAt(),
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
        val otherReadLater = other.root.optJSONObject(KEY_READ_LATER)
        if (otherReadLater != null) {
            val rl = ensureObject(root, KEY_READ_LATER)
            if (rl.optInt("schemaVersion", 0) == 0) rl.put("schemaVersion", 1)
            mergeReadLaterItems(rl, otherReadLater.optJSONObject(KEY_RL_ITEMS))
            mergeReadLaterHighlights(rl, otherReadLater.optJSONObject(KEY_RL_HIGHLIGHTS))
            val otherRlUpdated = optLong(otherReadLater, KEY_UPDATED_AT)
            if (otherRlUpdated > optLong(rl, KEY_UPDATED_AT)) {
                rl.put(KEY_UPDATED_AT, otherRlUpdated)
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

    /** Article ids whose latest favorite record is a live star. */
    fun starredArticleIds(): Set<String> {
        val favorites = root.optJSONObject(KEY_RSS)?.optJSONObject(KEY_RSS_FAVORITES) ?: return emptySet()
        return favorites.keys().asSequence().filter { id ->
            val record = favoriteRecord(id)
            record != null && !record.deleted && record.articleId == id
        }.toSet()
    }

    /** The exact shared favorite record for one article, tombstone included. */
    fun favoriteRecord(articleId: String): RSSFavoriteRecord? {
        val obj = root.optJSONObject(KEY_RSS)?.optJSONObject(KEY_RSS_FAVORITES)?.optJSONObject(articleId)
            ?: return null
        return RSSFavoriteRecord(
            articleId = obj.optString("articleId", articleId),
            favoritedAt = SyncFile.optLong(obj, "favoritedAt"),
            updatedAt = SyncFile.optLong(obj, "updatedAt"),
            deleted = obj.optBoolean("deleted", false),
            deletedAt = SyncFile.optLong(obj, "deletedAt"),
        )
    }

    /**
     * Write one article's star as an explicit `rss.favorites` record. An unstar
     * is a tombstone with its own stamp, so a peer's older live copy cannot
     * bring the star back during the next merge.
     */
    fun markArticleStarred(articleId: String, starred: Boolean, now: Long): Boolean {
        if (articleId.isEmpty()) return false
        val favorites = ensureObject(ensureObject(root, KEY_RSS), KEY_RSS_FAVORITES)
        val existing = favoriteRecord(articleId)
        if (starred && existing != null && existing.deleted && existing.updatedAt >= now) return false
        val record = JSONObject()
            .put("articleId", articleId)
            .put("favoritedAt", if (starred) (existing?.favoritedAt?.takeIf { it > 0L } ?: now) else 0L)
            .put("updatedAt", now)
        if (!starred) record.put("deleted", true).put("deletedAt", now)
        favorites.put(articleId, record)
        return true
    }

    /** Every published feed record, including tombstones. */
    fun feedRecords(): List<SyncedFeedRecord> =
        root.optJSONObject(KEY_RSS)?.optJSONObject(KEY_RSS_FEEDS)?.let { feeds ->
            feeds.keys().asSequence().mapNotNull { key ->
                feeds.optJSONObject(key)?.let { SyncedFeedRecord.fromJson(key, it) }
            }.toList()
        }.orEmpty()

    /**
     * Publish one subscription record into `rss.feeds`. Publishing is a union:
     * a peer's record that is newer, or a same-stamp tombstone, is never
     * replaced. This is the write half of the macOS publish/merge contract.
     */
    fun publishFeedRecord(record: SyncedFeedRecord): Boolean {
        if (record.id.isEmpty() || record.feedUrl.isEmpty()) return false
        val feeds = ensureObject(ensureObject(root, KEY_RSS), KEY_RSS_FEEDS)
        val current = feeds.optJSONObject(record.id)?.let { SyncedFeedRecord.fromJson(record.id, it) }
        if (current != null) {
            val wins = when {
                record.updatedAt != current.updatedAt -> record.updatedAt > current.updatedAt
                else -> record.deleted && !current.deleted
            }
            if (!wins) return false
        }
        feeds.put(
            record.id,
            JSONObject()
                .put("id", record.id)
                .put("title", record.title)
                .put("feedUrl", record.feedUrl)
                .put("updatedAt", record.updatedAt)
                .put("deleted", record.deleted)
                .put("deletedAt", record.deletedAt),
        )
        return true
    }

    /**
     * Record a video favorite in the shape macOS `SetFavorite` writes. An
     * existing favorite keeps its original `favoritedAt` so re-favoriting does
     * not move it; unfavorite removes the key, which is how the Mac does it.
     */
    fun setVideoFavorite(video: VideoItem, favorite: Boolean, now: Long) {
        val favorites = ensureObject(root, KEY_FAVORITES)
        if (!favorite) {
            favorites.remove(video.id)
        } else {
            val previous = favorites.optJSONObject(video.id)
            val favoritedAt = if (previous != null) {
                val stored = optLong(previous, "favoritedAt")
                if (stored > 0L) stored else now
            } else now
            val embedded = JSONObject()
                .put("id", video.id)
                .put("channelID", video.channelId)
                .put("channelTitle", video.channelTitle)
                .put("title", video.title)
                .put("description", video.description)
                .put("thumbnailURL", video.thumbnailUrl)
                .put("publishedAt", video.publishedAt)
                .put("duration", video.duration)
                .put("isShort", false)
            favorites.put(
                video.id,
                JSONObject()
                    .put("videoID", video.id)
                    .put("favoritedAt", favoritedAt)
                    .put("video", embedded)
                    .put("updatedAt", now),
            )
        }
        if (optLong(root, KEY_UPDATED_AT) < now) root.put(KEY_UPDATED_AT, now)
    }

    /**
     * Publish one RSS group record into `rss.groups` under the same
     * last-write-wins rule as [`publishFeedRecord`].
     */
    fun publishGroupRecord(record: SyncedRssGroup): Boolean {
        if (record.id.isEmpty()) return false
        val groups = ensureObject(ensureObject(root, KEY_RSS), "groups")
        val current = groups.optJSONObject(record.id)?.let { SyncedRssGroup.fromJson(record.id, it) }
        if (current != null) {
            val wins = when {
                record.updatedAt != current.updatedAt -> record.updatedAt > current.updatedAt
                else -> record.deleted && !current.deleted
            }
            if (!wins) return false
        }
        val feedIds = JSONArray()
        record.feedIds.forEach { feedIds.put(it) }
        groups.put(
            record.id,
            JSONObject()
                .put("id", record.id)
                .put("name", record.name)
                .put("feedIds", feedIds)
                .put("sortOrder", record.sortOrder)
                .put("updatedAt", record.updatedAt)
                .put("deleted", record.deleted)
                .put("deletedAt", record.deletedAt),
        )
        return true
    }

    /** Publish one Read Later item into `readLater.items` using Go `PublishItem` LWW/tombstone rules. */
    fun publishReadLaterItem(item: ReadLaterItem): Boolean {
        if (item.id.isEmpty() || item.url.isEmpty()) return false
        val rl = ensureObject(root, KEY_READ_LATER)
        if (rl.optInt("schemaVersion", 0) == 0) rl.put("schemaVersion", 1)
        val items = ensureObject(rl, KEY_RL_ITEMS)
        val current = items.optJSONObject(item.id)?.let { ReadLaterItem.fromJson(item.id, it) }
        if (current != null && !ReadLaterIdentity.itemWins(item, current)) return false
        items.put(item.id, item.toJson())
        if (optLong(rl, KEY_UPDATED_AT) < item.updatedAt) rl.put(KEY_UPDATED_AT, item.updatedAt)
        if (optLong(root, KEY_UPDATED_AT) < item.updatedAt) root.put(KEY_UPDATED_AT, item.updatedAt)
        return true
    }

    /** Publish one Read Later highlight into `readLater.highlights` using Go `PublishHighlight` rules. */
    fun publishReadLaterHighlight(highlight: ReadLaterHighlight): Boolean {
        if (highlight.id.isEmpty() || highlight.itemId.isEmpty() || highlight.ranges.isEmpty()) return false
        val rl = ensureObject(root, KEY_READ_LATER)
        if (rl.optInt("schemaVersion", 0) == 0) rl.put("schemaVersion", 1)
        val highlights = ensureObject(rl, KEY_RL_HIGHLIGHTS)
        val current = highlights.optJSONObject(highlight.id)?.let { ReadLaterHighlight.fromJson(highlight.id, it) }
        if (current != null && !ReadLaterIdentity.highlightWins(highlight, current)) return false
        highlights.put(highlight.id, highlight.toJson())
        if (optLong(rl, KEY_UPDATED_AT) < highlight.updatedAt) rl.put(KEY_UPDATED_AT, highlight.updatedAt)
        if (optLong(root, KEY_UPDATED_AT) < highlight.updatedAt) root.put(KEY_UPDATED_AT, highlight.updatedAt)
        return true
    }

    /** Stamp writer identity and timestamps, exactly as the macOS save path does. */
    fun prepareForWrite(deviceId: String, now: Long) {
        root.put(KEY_DEVICE_ID, deviceId)
        if (optLong(root, KEY_UPDATED_AT) < now) root.put(KEY_UPDATED_AT, now)
        val rss = ensureObject(root, KEY_RSS)
        if (rss.optInt("schemaVersion", 0) == 0) rss.put("schemaVersion", 1)
        rss.put("deviceId", deviceId)
        if (optLong(rss, KEY_UPDATED_AT) < now) rss.put(KEY_UPDATED_AT, now)
        root.optJSONObject(KEY_READ_LATER)?.let { rl ->
            if (rl.optInt("schemaVersion", 0) == 0) rl.put("schemaVersion", 1)
            if (optLong(rl, KEY_UPDATED_AT) < now) rl.put(KEY_UPDATED_AT, now)
        }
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
        private const val KEY_RSS_FEEDS = "feeds"
        private const val KEY_RSS_FAVORITES = "favorites"
        private const val KEY_READ_LATER = "readLater"
        private const val KEY_RL_ITEMS = "items"
        private const val KEY_RL_HIGHLIGHTS = "highlights"
        private val RSS_RECORD_MAPS = listOf(KEY_RSS_FEEDS, "groups", KEY_RSS_FAVORITES, "notes")

        fun parse(text: String): SyncFile = SyncFile(JSONObject(text))

        private fun parseReadLaterItems(objectOrNull: JSONObject?): List<ReadLaterItem> {
            if (objectOrNull == null) return emptyList()
            val out = ArrayList<ReadLaterItem>()
            for (key in objectOrNull.keys()) {
                val obj = objectOrNull.optJSONObject(key) ?: continue
                ReadLaterItem.fromJson(key, obj)?.let { out += it }
            }
            return out
        }

        private fun parseReadLaterHighlights(objectOrNull: JSONObject?): List<ReadLaterHighlight> {
            if (objectOrNull == null) return emptyList()
            val out = ArrayList<ReadLaterHighlight>()
            for (key in objectOrNull.keys()) {
                val obj = objectOrNull.optJSONObject(key) ?: continue
                ReadLaterHighlight.fromJson(key, obj)?.let { out += it }
            }
            return out
        }

        private fun mergeReadLaterItems(targetParent: JSONObject, incoming: JSONObject?) {
            if (incoming == null) return
            val target = ensureObject(targetParent, KEY_RL_ITEMS)
            for (id in incoming.keys()) {
                val obj = incoming.optJSONObject(id) ?: continue
                val inc = ReadLaterItem.fromJson(id, obj) ?: continue
                val cur = target.optJSONObject(id)?.let { ReadLaterItem.fromJson(id, it) }
                if (cur == null || ReadLaterIdentity.itemWins(inc, cur)) {
                    target.put(id, obj)
                }
            }
        }

        private fun mergeReadLaterHighlights(targetParent: JSONObject, incoming: JSONObject?) {
            if (incoming == null) return
            val target = ensureObject(targetParent, KEY_RL_HIGHLIGHTS)
            for (id in incoming.keys()) {
                val obj = incoming.optJSONObject(id) ?: continue
                val inc = ReadLaterHighlight.fromJson(id, obj) ?: continue
                val cur = target.optJSONObject(id)?.let { ReadLaterHighlight.fromJson(id, it) }
                if (cur == null || ReadLaterIdentity.highlightWins(inc, cur)) {
                    target.put(id, obj)
                }
            }
        }

        private fun parseChannels(objectOrNull: JSONObject?): List<ChannelInfo> {
            if (objectOrNull == null) return emptyList()
            val channels = mutableListOf<ChannelInfo>()
            for (key in objectOrNull.keys()) {
                val record = objectOrNull.optJSONObject(key) ?: continue
                val groupIds = mutableSetOf<String>()
                val array = record.optJSONArray("groupIDs")
                if (array != null) {
                    for (i in 0 until array.length()) {
                        val groupId = array.optString(i)
                        if (groupId.isNotEmpty()) groupIds += groupId
                    }
                }
                channels += ChannelInfo(
                    id = record.optString("id", key).ifEmpty { key },
                    title = record.optString("title", ""),
                    avatarUrl = record.optString("avatarURL", ""),
                    groupIds = groupIds,
                )
            }
            return channels.sortedBy { it.title.lowercase() }
        }

        private fun parseGroups(objectOrNull: JSONObject?): List<ChannelGroupInfo> {
            if (objectOrNull == null) return emptyList()
            val groups = mutableListOf<ChannelGroupInfo>()
            for (key in objectOrNull.keys()) {
                val record = objectOrNull.optJSONObject(key) ?: continue
                if (optLong(record, "deletedAt") > 0L) continue
                val channelIds = mutableListOf<String>()
                val array = record.optJSONArray("channelIDs")
                if (array != null) {
                    for (i in 0 until array.length()) {
                        val channelId = array.optString(i)
                        if (channelId.isNotEmpty()) channelIds += channelId
                    }
                }
                groups += ChannelGroupInfo(
                    id = record.optString("id", key).ifEmpty { key },
                    name = record.optString("name", "").ifEmpty { key },
                    channelIds = channelIds,
                )
            }
            return groups.sortedBy { it.name.lowercase() }
        }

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

        fun optLong(obj: JSONObject, key: String): Long =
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
                val wins = when {
                    current == null -> true
                    key == KEY_RSS_FEEDS -> feedRecordWins(record, current)
                    key == KEY_RSS_FAVORITES -> favoriteRecordWins(record, current)
                    else -> optLong(record, KEY_UPDATED_AT) >= optLong(current, KEY_UPDATED_AT)
                }
                if (wins) target.put(id, record)
            }
        }

        /** A feed unsubscribe outranks a live copy carrying the same stamp. */
        private fun feedRecordWins(incoming: JSONObject, current: JSONObject): Boolean {
            val incomingAt = optLong(incoming, KEY_UPDATED_AT)
            val currentAt = optLong(current, KEY_UPDATED_AT)
            return when {
                incomingAt != currentAt -> incomingAt > currentAt
                else -> incoming.optBoolean("deleted", false) && !current.optBoolean("deleted", false)
            }
        }

        /** An unstar outranks a live copy carrying the same stamp. */
        private fun favoriteRecordWins(incoming: JSONObject, current: JSONObject): Boolean {
            val incomingAt = optLong(incoming, KEY_UPDATED_AT)
            val currentAt = optLong(current, KEY_UPDATED_AT)
            return when {
                incomingAt != currentAt -> incomingAt > currentAt
                else -> incoming.optBoolean("deleted", false) && !current.optBoolean("deleted", false)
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

/** One article star waiting for a confirmed sync-file write. */
internal data class PendingStar(val starred: Boolean, val at: Long)

/** One favorite change waiting for a confirmed sync-file write. */
internal data class PendingFavorite(
    val video: VideoItem,
    val at: Long,
    val favorite: Boolean,
)

/**
 * Local sync changes that have not been confirmed in `youtube-reader-sync.json`.
 * The journal lives in app preferences, never in the shared file, so every
 * entry keeps its original stamp: replay is monotonic and a failed write
 * leaves the change ready for the next read-modify-write cycle.
 */
internal data class PendingReads(
    val videos: Map<String, Long> = emptyMap(),
    val articles: Map<String, Long> = emptyMap(),
    val stars: Map<String, PendingStar> = emptyMap(),
    val feeds: Map<String, SyncedFeedRecord> = emptyMap(),
    val favorites: Map<String, PendingFavorite> = emptyMap(),
    val groups: Map<String, SyncedRssGroup> = emptyMap(),
    val readLaterItems: Map<String, ReadLaterItem> = emptyMap(),
    val readLaterHighlights: Map<String, ReadLaterHighlight> = emptyMap(),
) {
    fun isEmpty(): Boolean =
        videos.isEmpty() && articles.isEmpty() && stars.isEmpty() && feeds.isEmpty() &&
            favorites.isEmpty() && groups.isEmpty() &&
            readLaterItems.isEmpty() && readLaterHighlights.isEmpty()

    fun recordVideo(videoId: String, at: Long): PendingReads =
        copy(videos = videos + (videoId to maxOf(videos[videoId] ?: 0L, at)))

    fun recordArticle(articleId: String, at: Long): PendingReads =
        copy(articles = articles + (articleId to maxOf(articles[articleId] ?: 0L, at)))

    fun recordStar(articleId: String, starred: Boolean, at: Long): PendingReads =
        copy(stars = stars + (articleId to PendingStar(starred, maxOf(stars[articleId]?.at ?: 0L, at))))

    fun recordFeed(record: SyncedFeedRecord): PendingReads =
        copy(feeds = feeds + (record.id to record))

    fun recordFavorite(video: VideoItem, favorite: Boolean, at: Long): PendingReads =
        copy(
            favorites = favorites + (
                video.id to PendingFavorite(
                    video,
                    maxOf(favorites[video.id]?.at ?: 0L, at),
                    favorite,
                )
            ),
        )

    fun recordGroup(record: SyncedRssGroup): PendingReads =
        copy(groups = groups + (record.id to record))

    fun recordReadLaterItem(item: ReadLaterItem): PendingReads {
        val existing = readLaterItems[item.id]
        return if (existing == null || ReadLaterIdentity.itemWins(item, existing)) {
            copy(readLaterItems = readLaterItems + (item.id to item))
        } else {
            this
        }
    }

    fun recordReadLaterHighlight(highlight: ReadLaterHighlight): PendingReads {
        val existing = readLaterHighlights[highlight.id]
        return if (existing == null || ReadLaterIdentity.highlightWins(highlight, existing)) {
            copy(readLaterHighlights = readLaterHighlights + (highlight.id to highlight))
        } else {
            this
        }
    }

    /** Replay every pending change into a file freshly read from the sync directory. */
    fun applyTo(file: SyncFile, deviceId: String) {
        videos.forEach { (id, at) -> file.markVideoRead(id, deviceId, at) }
        articles.forEach { (id, at) -> file.markArticleRead(id, deviceId, at) }
        stars.forEach { (id, star) -> file.markArticleStarred(id, star.starred, star.at) }
        feeds.values.forEach { file.publishFeedRecord(it) }
        favorites.values.forEach { file.setVideoFavorite(it.video, it.favorite, it.at) }
        groups.values.forEach { file.publishGroupRecord(it) }
        readLaterItems.values.forEach { file.publishReadLaterItem(it) }
        readLaterHighlights.values.forEach { file.publishReadLaterHighlight(it) }
    }

    fun toJson(): String {
        val videoStamps = JSONObject()
        videos.forEach { (id, at) -> videoStamps.put(id, at) }
        val articleStamps = JSONObject()
        articles.forEach { (id, at) -> articleStamps.put(id, at) }
        val starRecords = JSONObject()
        stars.forEach { (id, star) ->
            starRecords.put(id, JSONObject().put("starred", star.starred).put("at", star.at))
        }
        val feedRecords = JSONObject()
        feeds.forEach { (id, record) ->
            feedRecords.put(
                id,
                JSONObject()
                    .put("id", record.id)
                    .put("title", record.title)
                    .put("feedUrl", record.feedUrl)
                    .put("updatedAt", record.updatedAt)
                    .put("deleted", record.deleted)
                    .put("deletedAt", record.deletedAt),
            )
        }
        val favoriteStamps = JSONObject()
        favorites.forEach { (id, op) ->
            favoriteStamps.put(
                id,
                JSONObject()
                    .put("at", op.at)
                    .put("favorite", op.favorite)
                    .put("video", videoJson(op.video)),
            )
        }
        val groupRecords = JSONObject()
        groups.forEach { (id, record) ->
            val feedIds = JSONArray()
            record.feedIds.forEach { feedIds.put(it) }
            groupRecords.put(
                id,
                JSONObject()
                    .put("id", record.id)
                    .put("name", record.name)
                    .put("feedIds", feedIds)
                    .put("sortOrder", record.sortOrder)
                    .put("updatedAt", record.updatedAt)
                    .put("deleted", record.deleted)
                    .put("deletedAt", record.deletedAt),
            )
        }
        val rlItemsObj = JSONObject()
        readLaterItems.forEach { (id, item) -> rlItemsObj.put(id, item.toJson()) }
        val rlHighlightsObj = JSONObject()
        readLaterHighlights.forEach { (id, hl) -> rlHighlightsObj.put(id, hl.toJson()) }
        return JSONObject()
            .put(KEY_VIDEOS, videoStamps)
            .put(KEY_ARTICLES, articleStamps)
            .put(KEY_STARS, starRecords)
            .put(KEY_FEEDS, feedRecords)
            .put(KEY_FAVORITES, favoriteStamps)
            .put(KEY_GROUPS, groupRecords)
            .put(KEY_RL_ITEMS, rlItemsObj)
            .put(KEY_RL_HIGHLIGHTS, rlHighlightsObj)
            .toString()
    }

    companion object {
        private const val KEY_VIDEOS = "videos"
        private const val KEY_ARTICLES = "articles"
        private const val KEY_STARS = "stars"
        private const val KEY_FEEDS = "feeds"
        private const val KEY_FAVORITES = "favorites"
        private const val KEY_GROUPS = "groups"
        private const val KEY_RL_ITEMS = "readLaterItems"
        private const val KEY_RL_HIGHLIGHTS = "readLaterHighlights"

        fun fromJson(text: String?): PendingReads {
            if (text.isNullOrEmpty()) return PendingReads()
            return try {
                val root = JSONObject(text)
                PendingReads(
                    videos = stampsOf(root.optJSONObject(KEY_VIDEOS)),
                    articles = stampsOf(root.optJSONObject(KEY_ARTICLES)),
                    stars = starsOf(root.optJSONObject(KEY_STARS)),
                    feeds = feedsOf(root.optJSONObject(KEY_FEEDS)),
                    favorites = favoritesOf(root.optJSONObject(KEY_FAVORITES)),
                    groups = groupsOf(root.optJSONObject(KEY_GROUPS)),
                    readLaterItems = rlItemsOf(root.optJSONObject(KEY_RL_ITEMS)),
                    readLaterHighlights = rlHighlightsOf(root.optJSONObject(KEY_RL_HIGHLIGHTS)),
                )
            } catch (_: Exception) {
                PendingReads()
            }
        }

        private fun rlItemsOf(objectOrNull: JSONObject?): Map<String, ReadLaterItem> {
            if (objectOrNull == null) return emptyMap()
            val out = mutableMapOf<String, ReadLaterItem>()
            for (id in objectOrNull.keys()) {
                val obj = objectOrNull.optJSONObject(id) ?: continue
                ReadLaterItem.fromJson(id, obj)?.let { out[it.id] = it }
            }
            return out
        }

        private fun rlHighlightsOf(objectOrNull: JSONObject?): Map<String, ReadLaterHighlight> {
            if (objectOrNull == null) return emptyMap()
            val out = mutableMapOf<String, ReadLaterHighlight>()
            for (id in objectOrNull.keys()) {
                val obj = objectOrNull.optJSONObject(id) ?: continue
                ReadLaterHighlight.fromJson(id, obj)?.let { out[it.id] = it }
            }
            return out
        }

        private fun videoJson(video: VideoItem): JSONObject = JSONObject()
            .put("id", video.id)
            .put("channelID", video.channelId)
            .put("channelTitle", video.channelTitle)
            .put("title", video.title)
            .put("description", video.description)
            .put("thumbnailURL", video.thumbnailUrl)
            .put("publishedAt", video.publishedAt)
            .put("duration", video.duration)

        private fun videoOf(objectOrNull: JSONObject?): VideoItem? {
            if (objectOrNull == null) return null
            val id = objectOrNull.optString("id", "")
            if (id.isEmpty()) return null
            return VideoItem(
                id = id,
                title = objectOrNull.optString("title", ""),
                channelId = objectOrNull.optString("channelID", ""),
                channelTitle = objectOrNull.optString("channelTitle", ""),
                thumbnailUrl = objectOrNull.optString("thumbnailURL", ""),
                publishedAt = objectOrNull.optString("publishedAt", ""),
                duration = objectOrNull.optString("duration", ""),
                description = objectOrNull.optString("description", ""),
            )
        }

        private fun favoritesOf(objectOrNull: JSONObject?): Map<String, PendingFavorite> {
            if (objectOrNull == null) return emptyMap()
            val result = mutableMapOf<String, PendingFavorite>()
            for (id in objectOrNull.keys()) {
                val record = objectOrNull.optJSONObject(id) ?: continue
                val video = videoOf(record.optJSONObject("video")) ?: continue
                val at = try {
                    record.optLong("at", 0L)
                } catch (_: RuntimeException) {
                    0L
                }
                if (at > 0L) result[id] = PendingFavorite(video, at, record.optBoolean("favorite", true))
            }
            return result
        }

        private fun stampsOf(objectOrNull: JSONObject?): Map<String, Long> {
            if (objectOrNull == null) return emptyMap()
            val stamps = mutableMapOf<String, Long>()
            for (id in objectOrNull.keys()) {
                val at = longOf(objectOrNull, id)
                if (at > 0L) stamps[id] = at
            }
            return stamps
        }

        private fun starsOf(objectOrNull: JSONObject?): Map<String, PendingStar> {
            if (objectOrNull == null) return emptyMap()
            val stars = mutableMapOf<String, PendingStar>()
            for (id in objectOrNull.keys()) {
                val record = objectOrNull.optJSONObject(id) ?: continue
                val at = longOf(record, "at")
                if (at > 0L) stars[id] = PendingStar(record.optBoolean("starred", false), at)
            }
            return stars
        }

        private fun feedsOf(objectOrNull: JSONObject?): Map<String, SyncedFeedRecord> {
            if (objectOrNull == null) return emptyMap()
            val feeds = mutableMapOf<String, SyncedFeedRecord>()
            for (id in objectOrNull.keys()) {
                val record = objectOrNull.optJSONObject(id) ?: continue
                val feedUrl = record.optString("feedUrl", "").trim()
                val updatedAt = longOf(record, "updatedAt")
                if (feedUrl.isEmpty() || updatedAt <= 0L) continue
                feeds[id] = SyncedFeedRecord(
                    id = record.optString("id", id).ifEmpty { id },
                    title = record.optString("title", ""),
                    feedUrl = feedUrl,
                    updatedAt = updatedAt,
                    deleted = record.optBoolean("deleted", false),
                    deletedAt = longOf(record, "deletedAt"),
                )
            }
            return feeds
        }

        private fun groupsOf(objectOrNull: JSONObject?): Map<String, SyncedRssGroup> {
            if (objectOrNull == null) return emptyMap()
            val groups = mutableMapOf<String, SyncedRssGroup>()
            for (id in objectOrNull.keys()) {
                val record = objectOrNull.optJSONObject(id) ?: continue
                val group = SyncedRssGroup.fromJson(id, record)
                if (group.updatedAt > 0L) groups[group.id] = group
            }
            return groups
        }

        private fun longOf(obj: JSONObject, key: String): Long =
            try {
                obj.optLong(key, 0L)
            } catch (_: RuntimeException) {
                obj.optString(key, "0").toLongOrNull() ?: 0L
            }
    }
}
