package com.simon.youtubereader.data

import java.text.SimpleDateFormat
import java.util.Locale
import java.util.TimeZone

/** Result of one refresh attempt. */
data class RefreshResult(
    val videos: List<YouTubeVideo> = emptyList(),
    val channels: List<YouTubeChannel> = emptyList(),
    val failures: List<RefreshFailure> = emptyList(),
    val description: String = "",
    val changed: Boolean = false,
)

data class RefreshFailure(val at: String, val message: String)

/** Retention policy mirroring core.DefaultRetention (30h, 400 videos). */
data class RetentionPolicy(val hours: Int = 30, val maxVideos: Int = 400)

/** Parse a YouTube RFC3339 timestamp, accepting optional fractional seconds. */
private fun parsePublishedAt(value: String): Long? {
    val normalized = value.replace(Regex("""(\.\d+)(Z|[+-]\d{2}:\d{2})$"""), "$2")
    return try {
        SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ssXXX", Locale.US)
            .apply { timeZone = TimeZone.getTimeZone("UTC") }
            .parse(normalized)?.time
    } catch (_: Exception) {
        null
    }
}

/** Dedupe by id, keeping newer publishedAt. */
fun dedupeVideos(videos: List<YouTubeVideo>): List<YouTubeVideo> {
    val byId = linkedMapOf<String, YouTubeVideo>()
    for (v in videos) {
        val old = byId[v.id]
        if (old == null || v.publishedAt > old.publishedAt) byId[v.id] = v
    }
    return byId.values.sortedByDescending { it.publishedAt }
}

/** Apply retention: keep protected (unread or favorite), within window, or backfilled. */
fun applyRetention(
    videos: List<YouTubeVideo>,
    protected: (YouTubeVideo) -> Boolean,
    now: Long,
    policy: RetentionPolicy = RetentionPolicy(),
): List<YouTubeVideo> {
    val cutoff = now - policy.hours * 3600_000L
    val kept = mutableListOf<YouTubeVideo>()
    for (v in videos) {
        val t = parsePublishedAt(v.publishedAt)
        if (v.isBackfilled || protected(v) || (t != null && t >= cutoff)) kept += v
    }
    kept.sortByDescending { it.publishedAt }
    if (kept.size <= policy.maxVideos) return kept
    val result = mutableListOf<YouTubeVideo>()
    var room = policy.maxVideos
    for (v in kept) {
        if (v.isBackfilled) { result += v; continue }
        if (room > 0) { room--; result += v }
    }
    return result
}

/** Check if a video is a short (duration <= 180s or portrait). */
fun isShortVideo(v: YouTubeVideo): Boolean = YouTubeClient.isShort(v.duration, v.width, v.height)

/** Hydrate durations for videos missing duration. */
suspend fun hydrateDurations(client: YouTubeClient, videos: List<YouTubeVideo>): List<YouTubeVideo> {
    val missing = videos.filter { it.duration.isEmpty() }
    if (missing.isEmpty()) return videos
    val hydrated = client.hydrate(missing)
    val byId = hydrated.associateBy { it.id }
    return videos.map { v -> byId[v.id]?.copy(channelId = v.channelId, channelTitle = v.channelTitle, avatarUrl = v.avatarUrl, isBackfilled = v.isBackfilled || (byId[v.id]?.isBackfilled ?: false)) ?: v }
}

/** Perform one refresh. */
suspend fun refreshChannel(
    client: YouTubeClient,
    channel: YouTubeChannel,
    existingIds: Set<String>,
    notifiedIds: Set<String>,
    readIds: Set<String>,
    favoriteIds: Set<String>,
    now: Long,
): Pair<List<YouTubeVideo>, List<RefreshFailure>> {
    val failures = mutableListOf<RefreshFailure>()
    val uploads = channel.uploadsPlaylistId
    if (uploads.isEmpty()) {
        failures += RefreshFailure(now.toString(), "no uploads playlist for ${channel.title}")
        return emptyList<YouTubeVideo>() to failures
    }
    val videos = try {
        var page = client.playlistItems(uploads, "", 50)
        val all = mutableListOf<YouTubeVideo>()
        var token = page.nextPageToken
        val cutoff = now - 30L * 24 * 3600_000L
        for (v in page.videos) {
            val t = parsePublishedAt(v.publishedAt)
            if (t != null && t < cutoff) continue
            all += v.copy(channelId = channel.id, channelTitle = channel.title, avatarUrl = channel.avatarUrl)
        }
        // read up to 3 pages
        var pages = 1
        while (token.isNotEmpty() && pages < 3) {
            page = client.playlistItems(uploads, token, 50)
            token = page.nextPageToken
            for (v in page.videos) {
                val t = parsePublishedAt(v.publishedAt)
                if (t != null && t < cutoff) { token = ""; break }
                all += v.copy(channelId = channel.id, channelTitle = channel.title, avatarUrl = channel.avatarUrl)
            }
            pages++
        }
        all
    } catch (e: YouTubeException) {
        if (e.message?.contains("quota", ignoreCase = true) == true) throw e
        failures += RefreshFailure(now.toString(), "${channel.title}: ${e.message}")
        return emptyList<YouTubeVideo>() to failures
    }
    val all = dedupeVideos(videos)
    val hydrated = try {
        hydrateDurations(client, all)
    } catch (e: YouTubeException) {
        if (e.message?.contains("quota", ignoreCase = true) == true) throw e
        failures += RefreshFailure(now.toString(), "hydrate: ${e.message}")
        all
    }
    val filtered = hydrated.filter { !YouTubeClient.isShort(it.duration, it.width, it.height) }
    return filtered to failures
}

/** Backfill one page of channel history. */
suspend fun backfillChannel(
    client: YouTubeClient,
    channel: YouTubeChannel,
    pageToken: String,
): Pair<List<YouTubeVideo>, String> {
    val uploads = channel.uploadsPlaylistId
    if (uploads.isEmpty()) throw YouTubeException("no uploads playlist")
    val page = client.playlistItems(uploads, pageToken, BACKFILL_PAGE_SIZE)
    val marked = page.videos.map {
        it.copy(channelId = channel.id, channelTitle = channel.title, avatarUrl = channel.avatarUrl, isBackfilled = true)
    }
    val hydrated = hydrateDurations(client, dedupeVideos(marked))
    val longVideos = hydrated.filter { !YouTubeClient.isShort(it.duration, it.width, it.height) }
    return longVideos to page.nextPageToken
}
