package com.simon.youtubereader.data

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL

/** A deterministic public thumbnail URL for a video, used when the API omits one. */
fun youTubeThumbnailUrl(videoId: String, quality: String = "hqdefault.jpg"): String =
    "https://i.ytimg.com/vi/$videoId/$quality"

/**
 * Fallback thumbnail files in descending quality. YouTube sometimes 404s the
 * large still for new, live or region-restricted videos while the smaller
 * files remain available, so the loader walks this list before giving up.
 */
fun youTubeThumbnailFallbacks(videoId: String): List<String> {
    if (videoId.isBlank()) return emptyList()
    return listOf("hqdefault.jpg", "mqdefault.jpg", "default.jpg").map { youTubeThumbnailUrl(videoId, it) }
}

/**
 * Minimal YouTube Data API v3 client mirroring core/youtube.go.
 * Only the endpoints needed for refresh/backfill are implemented.
 */
open class YouTubeClient(
    private val apiKey: String,
    private val baseUrl: String = "https://www.googleapis.com/youtube/v3",
    private val transport: YouTubeTransport = HttpYouTubeTransport(),
) {
    open suspend fun channelInfo(ids: List<String>): List<YouTubeChannel> = withContext(Dispatchers.IO) {
        if (ids.isEmpty()) return@withContext emptyList()
        val out = mutableListOf<YouTubeChannel>()
        ids.chunked(50).forEach { chunk ->
            val q = buildQuery("part" to "snippet,contentDetails", "id" to chunk.joinToString(","), "maxResults" to "50", "key" to apiKey)
            val body = transport.get("$baseUrl/channels?$q")
            val json = JSONObject(body)
            val apiErr = json.optJSONObject("error")
            if (apiErr != null) throw YouTubeException(apiErr.optString("message", "unknown error"))
            val items = json.optJSONArray("items") ?: org.json.JSONArray()
            for (i in 0 until items.length()) {
                val item = items.getJSONObject(i)
                val snippet = item.optJSONObject("snippet") ?: JSONObject()
                val content = item.optJSONObject("contentDetails") ?: JSONObject()
                val related = content.optJSONObject("relatedPlaylists") ?: JSONObject()
                val thumbs = snippet.optJSONObject("thumbnails") ?: JSONObject()
                val def = thumbs.optJSONObject("default") ?: JSONObject()
                out += YouTubeChannel(
                    id = item.optString("id"),
                    title = snippet.optString("title"),
                    avatarUrl = def.optString("url"),
                    uploadsPlaylistId = related.optString("uploads"),
                    updatedAt = System.currentTimeMillis(),
                )
            }
        }
        out
    }

    open suspend fun playlistItems(uploads: String, pageToken: String = "", maxResults: Int = 50): PlaylistPage =
        withContext(Dispatchers.IO) {
            val params = mutableMapOf("part" to "snippet,contentDetails", "playlistId" to uploads, "maxResults" to maxResults.toString(), "key" to apiKey)
            if (pageToken.isNotBlank()) params["pageToken"] = pageToken
            val q = buildQuery(*params.entries.map { it.key to it.value }.toTypedArray())
            val body = transport.get("$baseUrl/playlistItems?$q")
            val json = JSONObject(body)
            val apiErr = json.optJSONObject("error")
            if (apiErr != null) throw YouTubeException(apiErr.optString("message", "unknown error"))
            val items = json.optJSONArray("items") ?: org.json.JSONArray()
            val videos = mutableListOf<YouTubeVideo>()
            for (i in 0 until items.length()) {
                val item = items.getJSONObject(i)
                val snippet = item.optJSONObject("snippet") ?: JSONObject()
                val content = item.optJSONObject("contentDetails") ?: JSONObject()
                val rid = snippet.optJSONObject("resourceId") ?: JSONObject()
                val videoId = content.optString("videoId").ifEmpty { rid.optString("videoId") }
                if (videoId.isEmpty()) continue
                val thumbs = snippet.optJSONObject("thumbnails") ?: JSONObject()
                val thumb = listOf("high", "medium", "default")
                    .mapNotNull { thumbs.optJSONObject(it)?.optString("url") }
                    .firstOrNull { it.isNotBlank() }
                    ?: youTubeThumbnailUrl(videoId)
                videos += YouTubeVideo(
                    id = videoId,
                    title = snippet.optString("title"),
                    description = snippet.optString("description"),
                    publishedAt = snippet.optString("publishedAt"),
                    thumbnailUrl = thumb,
                )
            }
            PlaylistPage(videos = videos, nextPageToken = json.optString("nextPageToken"))
        }

    open suspend fun hydrate(videos: List<YouTubeVideo>): List<YouTubeVideo> = withContext(Dispatchers.IO) {
        if (videos.isEmpty()) return@withContext emptyList()
        val out = mutableListOf<YouTubeVideo>()
        videos.chunked(50).forEach { chunk ->
            val ids = chunk.map { it.id }.joinToString(",")
            val q = buildQuery("part" to "snippet,contentDetails", "id" to ids, "maxResults" to "50", "key" to apiKey)
            val body = transport.get("$baseUrl/videos?$q")
            val json = JSONObject(body)
            val apiErr = json.optJSONObject("error")
            if (apiErr != null) throw YouTubeException(apiErr.optString("message", "unknown error"))
            val items = json.optJSONArray("items") ?: org.json.JSONArray()
            val byId = mutableMapOf<String, JSONObject>()
            for (i in 0 until items.length()) {
                val it = items.getJSONObject(i)
                byId[it.optString("id")] = it
            }
            for (v in chunk) {
                val item = byId[v.id]
                if (item == null) continue
                val snippet = item.optJSONObject("snippet") ?: JSONObject()
                val content = item.optJSONObject("contentDetails") ?: JSONObject()
                val thumbs = snippet.optJSONObject("thumbnails") ?: JSONObject()
                val high = thumbs.optJSONObject("high") ?: JSONObject()
                val medium = thumbs.optJSONObject("medium") ?: JSONObject()
                val thumb = high.optString("url").ifEmpty { medium.optString("url") }.ifEmpty { v.thumbnailUrl }
                val duration = content.optString("duration")
                out += v.copy(
                    title = snippet.optString("title").ifEmpty { v.title },
                    description = snippet.optString("description").ifEmpty { v.description },
                    publishedAt = snippet.optString("publishedAt").ifEmpty { v.publishedAt },
                    channelId = snippet.optString("channelId").ifEmpty { v.channelId },
                    channelTitle = snippet.optString("channelTitle").ifEmpty { v.channelTitle },
                    thumbnailUrl = thumb,
                    duration = duration,
                    isShort = isShort(duration, 0, 0),
                )
            }
        }
        out
    }

    private fun buildQuery(vararg pairs: Pair<String, String>): String {
        return pairs.joinToString("&") { (k, v) ->
            "${java.net.URLEncoder.encode(k, "UTF-8")}=${java.net.URLEncoder.encode(v, "UTF-8")}"
        }
    }

    companion object {
        fun isShort(duration: String, width: Int, height: Int): Boolean {
            if (height > width && height > 0) return true
            val sec = durationSeconds(duration) ?: return false
            return sec <= 180
        }

        fun durationSeconds(s: String): Int? {
            if (s.isEmpty()) return null
            val body = s.removePrefix("PT")
            var total = 0.0
            var num = ""
            for (ch in body) {
                when {
                    ch in '0'..'9' || ch == '.' -> num += ch
                    ch == 'H' || ch == 'M' || ch == 'S' -> {
                        if (num.isEmpty()) return null
                        val n = num.toDoubleOrNull() ?: return null
                        total += when (ch) {
                            'H' -> n * 3600
                            'M' -> n * 60
                            else -> n
                        }
                        num = ""
                    }
                    else -> return null
                }
            }
            if (num.isNotEmpty()) return null
            return kotlin.math.floor(total).toInt()
        }
    }
}

class YouTubeException(message: String) : Exception(message)

interface YouTubeTransport {
    fun get(url: String): String
}

class HttpYouTubeTransport(
    private val connectTimeoutMs: Int = 15_000,
    private val readTimeoutMs: Int = 20_000,
) : YouTubeTransport {
    override fun get(url: String): String {
        val connection = (URL(url).openConnection() as HttpURLConnection).apply {
            requestMethod = "GET"
            connectTimeout = connectTimeoutMs
            readTimeout = readTimeoutMs
            setRequestProperty("User-Agent", "YouTubeReader-Android")
        }
        return try {
            val code = connection.responseCode
            val stream = if (code in 200..299) connection.inputStream else connection.errorStream
            val text = stream?.bufferedReader()?.use { it.readText() } ?: ""
            if (code !in 200..299) throw YouTubeException("HTTP $code: $text")
            text
        } finally {
            connection.disconnect()
        }
    }
}
