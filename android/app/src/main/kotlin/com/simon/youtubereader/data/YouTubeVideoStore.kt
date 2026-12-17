package com.simon.youtubereader.data

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject
import java.io.File

/**
 * App-private cache of videos fetched from subscribed channels. Fetching runs
 * in the background worker, so the video page reads this cache rather than the
 * network; the list survives restarts and stays available offline. Rows are
 * capped so one long-lived channel cannot grow the file without bound.
 */
class YouTubeVideoStore(
    private val cacheFile: File,
    private val maxVideos: Int = DEFAULT_MAX_VIDEOS,
) {
    private val mutex = Mutex()

    suspend fun load(): List<VideoItem> = withContext(Dispatchers.IO) {
        mutex.withLock { readLocked() }
    }

    /** Replace the cache with one refresh's videos, deduped and capped. */
    suspend fun replace(videos: List<VideoItem>): List<VideoItem> = withContext(Dispatchers.IO) {
        mutex.withLock {
            val byId = LinkedHashMap<String, VideoItem>()
            for (v in videos) {
                if (v.id.isEmpty()) continue
                val old = byId[v.id]
                if (old == null || v.publishedAt > old.publishedAt) byId[v.id] = v
            }
            val kept = byId.values
                .sortedByDescending { it.publishedAt }
                .take(maxVideos)
            writeLocked(kept)
            kept
        }
    }

    private fun readLocked(): List<VideoItem> {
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
                )
            }
            out
        } catch (_: Exception) {
            emptyList()
        }
    }

    private fun writeLocked(videos: List<VideoItem>) {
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
                    .put("description", v.description),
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
    }
}

/**
 * What the cache should hold after a refresh. A total failure keeps the cache
 * untouched so the page is never blanked by a transient network error; a
 * partial failure keeps cached videos of failed channels alongside fresh ones.
 * Returns null when the cache must not be replaced at all.
 */
fun videosToCacheAfterRefresh(
    fetched: List<VideoItem>,
    cached: List<VideoItem>,
    failedChannelIds: Set<String>,
    hasErrors: Boolean,
): List<VideoItem>? = when {
    !hasErrors -> fetched
    fetched.isEmpty() -> null
    else -> fetched + cached.filter { it.channelId in failedChannelIds }
}
