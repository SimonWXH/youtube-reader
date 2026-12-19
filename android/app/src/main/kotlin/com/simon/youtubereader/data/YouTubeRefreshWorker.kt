package com.simon.youtubereader.data

import android.content.Context
import androidx.work.CoroutineWorker
import androidx.work.WorkerParameters
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/** Why a refresh stopped before reading any channel. */
enum class YouTubeRefreshSkipReason {
    NoApiKey,
    QuotaPaused,
    SyncUnavailable,
    NoChannels,
}

/** What one refresh attempt did, for both the periodic worker and on-screen refresh. */
data class YouTubeRefreshOutcome(
    val videos: List<VideoItem> = emptyList(),
    val errors: List<String> = emptyList(),
    val skipReason: YouTubeRefreshSkipReason? = null,
    val quotaPausedUntil: Long = 0L,
) {
    val skipped: Boolean get() = skipReason != null
}

/** The one user-facing result a refresh produces; skips are never silent. */
enum class YouTubeRefreshNotice {
    Done,
    Failed,
    NoApiKey,
    QuotaPaused,
    SyncUnavailable,
    NoChannels,
}

fun youTubeRefreshNotice(outcome: YouTubeRefreshOutcome): YouTubeRefreshNotice = when (outcome.skipReason) {
    YouTubeRefreshSkipReason.NoApiKey -> YouTubeRefreshNotice.NoApiKey
    YouTubeRefreshSkipReason.QuotaPaused -> YouTubeRefreshNotice.QuotaPaused
    YouTubeRefreshSkipReason.SyncUnavailable -> YouTubeRefreshNotice.SyncUnavailable
    YouTubeRefreshSkipReason.NoChannels -> YouTubeRefreshNotice.NoChannels
    null -> if (outcome.errors.isNotEmpty()) YouTubeRefreshNotice.Failed else YouTubeRefreshNotice.Done
}

/**
 * Build the channel value [refreshChannel] needs from a synced subscription.
 * The uploads playlist id is derived, not stored in the sync file.
 */
fun subscribedChannelFor(channel: ChannelInfo, now: Long): YouTubeChannel = YouTubeChannel(
    id = channel.id,
    title = channel.title,
    avatarUrl = channel.avatarUrl,
    uploadsPlaylistId = uploadsPlaylistId(channel.id),
    updatedAt = now,
)

/**
 * Periodic worker: refresh every subscribed channel, announce new videos and
 * remember the state. A quota failure arms a 24-hour pause like core does.
 */
class YouTubeRefreshWorker(
    context: Context,
    params: WorkerParameters,
) : CoroutineWorker(context, params) {

    override suspend fun doWork(): Result {
        val outcome = refreshYouTubeChannels(applicationContext)
        return if (outcome.errors.isNotEmpty()) Result.retry() else Result.success()
    }
}

/**
 * Fetch one recent window for every subscribed channel into the app-private
 * video cache, keeping previously cached rows on failures. Callers read
 * [YouTubeRefreshOutcome.videos] to update the video list without waiting
 * for the next periodic worker.
 */
suspend fun refreshYouTubeChannels(context: Context): YouTubeRefreshOutcome = withContext(Dispatchers.IO) {
    val settingsStore = YouTubeSettingsStore(context)
    val settings = settingsStore.load()
    if (settings.apiKey.isBlank()) {
        return@withContext YouTubeRefreshOutcome(skipReason = YouTubeRefreshSkipReason.NoApiKey)
    }
    val now = System.currentTimeMillis()
    if (isQuotaPaused(now, settings.quotaPausedUntil)) {
        return@withContext YouTubeRefreshOutcome(
            skipReason = YouTubeRefreshSkipReason.QuotaPaused,
            quotaPausedUntil = settings.quotaPausedUntil,
        )
    }

    val snapshot = when (val sync = SyncRepository(context).load()) {
        is SyncLoadResult.Success -> sync.file.snapshot()
        SyncLoadResult.MissingFile ->
            return@withContext YouTubeRefreshOutcome(skipReason = YouTubeRefreshSkipReason.NoChannels)
        else ->
            return@withContext YouTubeRefreshOutcome(skipReason = YouTubeRefreshSkipReason.SyncUnavailable)
    }
    if (snapshot.channels.isEmpty()) {
        return@withContext YouTubeRefreshOutcome(skipReason = YouTubeRefreshSkipReason.NoChannels)
    }
    val existingIds = snapshot.videos.map { it.id }.toSet()
    val readIds = snapshot.readVideoIds
    val favoriteIds = snapshot.favoriteVideoIds
    val client = YouTubeClient(settings.apiKey)
    val videoStore = YouTubeVideoStore(
        java.io.File(context.filesDir, YouTubeVideoStore.CACHE_FILE_NAME),
    )
    val cachedBefore = videoStore.load()

    val allVideos = mutableListOf<YouTubeVideo>()
    val errors = mutableListOf<String>()
    val failedChannelIds = mutableSetOf<String>()
    for (channel in snapshot.channels) {
        val youTubeChannel = subscribedChannelFor(channel, now)
        try {
            val (videos, failures) = refreshChannel(
                client, youTubeChannel,
                existingIds = existingIds,
                notifiedIds = settings.notifiedIds,
                readIds = readIds,
                favoriteIds = favoriteIds,
                now = now,
            )
            if (failures.isNotEmpty()) failedChannelIds += channel.id
            allVideos += videos
            errors += failures.map { it.message }
        } catch (e: YouTubeException) {
            if (e.message?.contains("quota", ignoreCase = true) == true) {
                val pausedUntil = now + 24L * 3600_000
                settingsStore.save(settings.copy(quotaPausedUntil = pausedUntil))
                return@withContext YouTubeRefreshOutcome(
                    videos = cachedBefore,
                    skipReason = YouTubeRefreshSkipReason.QuotaPaused,
                    quotaPausedUntil = pausedUntil,
                )
            }
            failedChannelIds += channel.id
            errors += "${channel.title}: ${e.message}"
        }
    }

    // Persist fetched videos so the video page shows real channel content
    // offline. A transient failure must never blank the cached list.
    val fetched = allVideos.map { v ->
        VideoItem(
            id = v.id,
            title = v.title,
            channelId = v.channelId,
            channelTitle = v.channelTitle,
            thumbnailUrl = v.thumbnailUrl.ifBlank { youTubeThumbnailUrl(v.id) },
            publishedAt = v.publishedAt,
            duration = v.duration,
            description = v.description,
            isBackfilled = v.isBackfilled,
        )
    }
    var stored = cachedBefore
    val nextCache = videosToCacheAfterRefresh(fetched, cachedBefore, failedChannelIds, errors.isNotEmpty())
    if (nextCache != null) {
        stored = videoStore.replace(nextCache)
    }

    val plans = planNotifications(
        allVideos, existingIds, settings.notifiedIds, readIds, settings.notificationChannelIds,
    )
    for (plan in plans) YouTubeNotifier.post(context, plan)

    // Only videos actually announced are recorded, so enabling notifications
    // later still announces older videos and read videos are never counted.
    val announced = announcedVideoIds(
        allVideos, existingIds, settings.notifiedIds, readIds, settings.notificationChannelIds,
    )
    settingsStore.save(
        settings.copy(
            lastRefresh = now,
            notifiedIds = settings.notifiedIds + announced,
        )
    )
    YouTubeRefreshOutcome(videos = stored, errors = errors)
}
