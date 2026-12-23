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

/**
 * App-private cache of videos fetched from subscribed channels. On Android,
 * rows live in SQLite (`youtube_videos.sqlite`) with a one-time lossless
 * migration from legacy `youtube_videos.json`. Fetching runs in the background
 * worker, so the video page reads this cache rather than the network; the list
 * survives restarts and stays available offline. Rows are capped so one
 * long-lived channel cannot grow the store without bound.
 */
class YouTubeVideoStore(
    private val cacheFile: File,
    private val maxVideos: Int = DEFAULT_MAX_VIDEOS,
) {
    private val mutex = Mutex()
    private val useSqlite = AndroidSqliteStore.isAndroidSqliteAvailable()
    private val sqlite: AndroidSqliteStore? = if (useSqlite) {
        AndroidSqliteStore(AndroidSqliteStore.sqliteFileFor(cacheFile), SCHEMA_STATEMENTS)
    } else {
        null
    }

    suspend fun load(): List<VideoItem> = withContext(Dispatchers.IO) {
        mutex.withLock {
            val db = sqlite ?: return@withLock readLegacyJson()
            ensureMigrated(db)
            readFromSqlite(db)
        }
    }

    /** Replace the cache with the given videos, deduped and capped by [selectCachedVideos]. */
    suspend fun replace(videos: List<VideoItem>): List<VideoItem> = withContext(Dispatchers.IO) {
        mutex.withLock {
            val kept = selectCachedVideos(videos, maxVideos)
            val db = sqlite
            if (db != null) {
                writeToSqlite(db, kept)
            } else {
                writeLegacyJson(kept)
            }
            kept
        }
    }

    private fun ensureMigrated(db: AndroidSqliteStore) {
        if (db.getMeta(AndroidSqliteStore.KEY_MIGRATED_FROM_JSON) == "1") return
        val legacy = readLegacyJson()
        db.inTransaction { rawDb ->
            if (legacy.isNotEmpty()) {
                for (v in selectCachedVideos(legacy, maxVideos)) {
                    upsertVideo(rawDb, v)
                }
            }
            db.putMeta(rawDb, AndroidSqliteStore.KEY_MIGRATED_FROM_JSON, "1")
        }
    }

    private fun readFromSqlite(db: AndroidSqliteStore): List<VideoItem> {
        val rawDb = db.writable()
        val out = ArrayList<VideoItem>()
        rawDb.rawQuery(
            "SELECT id, title, channel_id, channel_title, thumbnail_url, published_at, duration, description, is_backfilled " +
                "FROM videos ORDER BY published_at DESC",
            null,
        ).use { c ->
            while (c.moveToNext()) {
                out += VideoItem(
                    id = c.getString(0) ?: "",
                    title = c.getString(1) ?: "",
                    channelId = c.getString(2) ?: "",
                    channelTitle = c.getString(3) ?: "",
                    thumbnailUrl = c.getString(4) ?: "",
                    publishedAt = c.getString(5) ?: "",
                    duration = c.getString(6) ?: "",
                    description = c.getString(7) ?: "",
                    isBackfilled = c.getInt(8) != 0,
                )
            }
        }
        return out
    }

    private fun writeToSqlite(db: AndroidSqliteStore, videos: List<VideoItem>) {
        db.inTransaction { rawDb ->
            rawDb.delete("videos", null, null)
            for (v in videos) {
                upsertVideo(rawDb, v)
            }
            db.putMeta(rawDb, AndroidSqliteStore.KEY_MIGRATED_FROM_JSON, "1")
        }
    }

    private fun upsertVideo(rawDb: SQLiteDatabase, v: VideoItem) {
        val cv = ContentValues().apply {
            put("id", v.id)
            put("title", v.title)
            put("channel_id", v.channelId)
            put("channel_title", v.channelTitle)
            put("thumbnail_url", v.thumbnailUrl)
            put("published_at", v.publishedAt)
            put("duration", v.duration)
            put("description", v.description)
            put("is_backfilled", if (v.isBackfilled) 1 else 0)
        }
        rawDb.insertWithOnConflict("videos", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
    }

    private fun readLegacyJson(): List<VideoItem> {
        if (!cacheFile.exists()) return emptyList()
        return try {
            val root = JSONObject(cacheFile.readText(Charsets.UTF_8))
            val arr = root.optJSONArray("videos") ?: JSONArray()
            val out = ArrayList<VideoItem>(arr.length())
            for (i in 0 until arr.length()) {
                val o = arr.getJSONObject(i)
                out += VideoItem(
                    id = o.optString("id"),
                    title = o.optString("title"),
                    channelId = o.optString("channelId"),
                    channelTitle = o.optString("channelTitle"),
                    thumbnailUrl = o.optString("thumbnailUrl"),
                    publishedAt = o.optString("publishedAt"),
                    duration = o.optString("duration"),
                    description = o.optString("description"),
                    isBackfilled = o.optBoolean("isBackfilled", false),
                )
            }
            out
        } catch (_: Exception) {
            emptyList()
        }
    }

    private fun writeLegacyJson(videos: List<VideoItem>) {
        val arr = JSONArray()
        for (v in videos) {
            arr.put(
                JSONObject()
                    .put("id", v.id)
                    .put("title", v.title)
                    .put("channelId", v.channelId)
                    .put("channelTitle", v.channelTitle)
                    .put("thumbnailUrl", v.thumbnailUrl)
                    .put("publishedAt", v.publishedAt)
                    .put("duration", v.duration)
                    .put("description", v.description)
                    .put("isBackfilled", v.isBackfilled),
            )
        }
        val text = JSONObject().put("schemaVersion", 1).put("videos", arr).toString()
        cacheFile.parentFile?.mkdirs()
        val temp = File(cacheFile.parentFile, "${cacheFile.name}.tmp")
        temp.writeText(text, Charsets.UTF_8)
        if (!temp.renameTo(cacheFile)) {
            cacheFile.writeText(text, Charsets.UTF_8)
            temp.delete()
        }
    }

    companion object {
        const val CACHE_FILE_NAME = "youtube_videos.json"
        const val DEFAULT_MAX_VIDEOS = 400
        private val SCHEMA_STATEMENTS = listOf(
            AndroidSqliteStore.META_TABLE_SQL,
            """
            CREATE TABLE IF NOT EXISTS videos (
                id TEXT PRIMARY KEY NOT NULL,
                title TEXT NOT NULL,
                channel_id TEXT NOT NULL,
                channel_title TEXT NOT NULL,
                thumbnail_url TEXT NOT NULL,
                published_at TEXT NOT NULL,
                duration TEXT NOT NULL,
                description TEXT NOT NULL,
                is_backfilled INTEGER NOT NULL DEFAULT 0
            )
            """.trimIndent(),
            "CREATE INDEX IF NOT EXISTS idx_videos_published_at ON videos(published_at DESC)",
        )
    }
}

/** Dedupe by id (newer publishedAt wins, backfilled wins a tie), sort newest first. */
fun dedupeCachedVideos(videos: List<VideoItem>): List<VideoItem> {
    val byId = LinkedHashMap<String, VideoItem>()
    for (v in videos) {
        if (v.id.isEmpty()) continue
        val old = byId[v.id]
        if (old == null || v.publishedAt > old.publishedAt ||
            (v.publishedAt == old.publishedAt && v.isBackfilled && !old.isBackfilled)
        ) {
            byId[v.id] = v
        }
    }
    return byId.values.sortedByDescending { it.publishedAt }
}

/**
 * Keep up to [maxVideos] recent videos plus up to [maxVideos] backfilled
 * history rows, so loading an older page survives the next refresh window
 * replacing the cache without a long history ever crowding out the recent
 * window. The file stays bounded at twice the cap.
 */
fun selectCachedVideos(videos: List<VideoItem>, maxVideos: Int = YouTubeVideoStore.DEFAULT_MAX_VIDEOS): List<VideoItem> {
    val deduped = dedupeCachedVideos(videos)
    val recent = deduped.filterNot { it.isBackfilled }.take(maxVideos)
    val backfilled = deduped.filter { it.isBackfilled }.take(maxVideos)
    return (recent + backfilled).sortedByDescending { it.publishedAt }
}

/**
 * Merge one loaded history page into the cached videos, then apply the same
 * cap as [YouTubeVideoStore].
 */
fun mergeHistoryVideos(
    cached: List<VideoItem>,
    fetched: List<VideoItem>,
    maxVideos: Int = YouTubeVideoStore.DEFAULT_MAX_VIDEOS,
): List<VideoItem> = selectCachedVideos(cached + fetched, maxVideos)

/**
 * What the cache should hold after a refresh. A total failure keeps the cache
 * untouched so the page is never blanked by a transient network error; a
 * partial failure keeps cached videos of failed channels alongside fresh ones.
 * Backfilled history is kept on every successful refresh because a refresh
 * only reads the recent window and would otherwise drop older pages.
 * Returns null when the cache must not be replaced at all.
 */
fun videosToCacheAfterRefresh(
    fetched: List<VideoItem>,
    cached: List<VideoItem>,
    failedChannelIds: Set<String>,
    hasErrors: Boolean,
): List<VideoItem>? = when {
    !hasErrors -> fetched + cached.filter { it.isBackfilled }
    fetched.isEmpty() -> null
    else -> fetched + cached.filter { it.channelId in failedChannelIds || it.isBackfilled }
}
