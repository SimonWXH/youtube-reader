package com.simon.youtubereader.data

import android.content.Context
import androidx.work.CoroutineWorker
import androidx.work.WorkerParameters
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/**
 * Periodic worker: refresh every subscribed channel, announce new videos and
 * remember the state. A quota failure arms a 24-hour pause like core does.
 */
class YouTubeRefreshWorker(
    context: Context,
    params: WorkerParameters,
) : CoroutineWorker(context, params) {

    override suspend fun doWork(): Result = withContext(Dispatchers.IO) {
        val settingsStore = YouTubeSettingsStore(applicationContext)
        val settings = settingsStore.load()
        if (settings.apiKey.isBlank()) return@withContext Result.success()
        val now = System.currentTimeMillis()
        if (isQuotaPaused(now, settings.quotaPausedUntil)) return@withContext Result.success()

        val sync = SyncRepository(applicationContext).load()
        val snapshot = (sync as? SyncLoadResult.Success)?.file?.snapshot() ?: return@withContext Result.success()
        val existingIds = snapshot.videos.map { it.id }.toSet()
        val readIds = snapshot.readVideoIds
        val favoriteIds = snapshot.favoriteVideoIds
        val client = YouTubeClient(settings.apiKey)

        val allVideos = mutableListOf<YouTubeVideo>()
        val errors = mutableListOf<String>()
        val failedChannelIds = mutableSetOf<String>()
        for (channel in snapshot.channels) {
            val youTubeChannel = YouTubeChannel(
                id = channel.id,
                title = channel.title,
                avatarUrl = channel.avatarUrl,
                updatedAt = now,
            )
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
                    settingsStore.save(settings.copy(quotaPausedUntil = now + 24L * 3600_000))
                    return@withContext Result.success()
                }
                failedChannelIds += channel.id
                errors += "${channel.title}: ${e.message}"
            }
        }

        // Persist fetched videos so the video page shows real channel content
        // offline. A transient failure must never blank the cached list.
        val videoStore = YouTubeVideoStore(
            java.io.File(applicationContext.filesDir, YouTubeVideoStore.CACHE_FILE_NAME)
        )
        val fetched = allVideos.map { v ->
            VideoItem(
                id = v.id,
                title = v.title,
                channelId = v.channelId,
                channelTitle = v.channelTitle,
                thumbnailUrl = v.thumbnailUrl,
                publishedAt = v.publishedAt,
                duration = v.duration,
                description = v.description,
                isBackfilled = v.isBackfilled,
            )
        }
        videosToCacheAfterRefresh(fetched, videoStore.load(), failedChannelIds, errors.isNotEmpty())
            ?.let { videoStore.replace(it) }

        val plans = planNotifications(
            allVideos, existingIds, settings.notifiedIds, readIds, settings.notificationChannelIds,
        )
        for (plan in plans) YouTubeNotifier.post(applicationContext, plan)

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
        if (errors.isNotEmpty()) Result.retry() else Result.success()
    }
}
