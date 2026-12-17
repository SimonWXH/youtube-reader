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
        val channels = (sync as? SyncLoadResult.Success)?.file?.snapshot()?.channels ?: return@withContext Result.success()
        val client = YouTubeClient(settings.apiKey)

        val allVideos = mutableListOf<YouTubeVideo>()
        val errors = mutableListOf<String>()
        for (channel in channels) {
            val youTubeChannel = YouTubeChannel(
                id = channel.id,
                title = channel.title,
                avatarUrl = channel.avatarUrl,
                updatedAt = now,
            )
            try {
                val (videos, failures) = refreshChannel(
                    client, youTubeChannel,
                    existingIds = emptySet(),
                    notifiedIds = settings.notifiedIds,
                    readIds = emptySet(),
                    favoriteIds = emptySet(),
                    now = now,
                )
                allVideos += videos
                errors += failures.map { it.message }
            } catch (e: YouTubeException) {
                if (e.message?.contains("quota", ignoreCase = true) == true) {
                    settingsStore.save(settings.copy(quotaPausedUntil = now + 24L * 3600_000))
                    return@withContext Result.success()
                }
                errors += "${channel.title}: ${e.message}"
            }
        }

        val plans = planNotifications(
            allVideos, emptySet(), settings.notifiedIds, emptySet(), settings.notificationChannelIds,
        )
        for (plan in plans) YouTubeNotifier.post(applicationContext, plan)

        settingsStore.save(
            settings.copy(
                lastRefresh = now,
                notifiedIds = settings.notifiedIds + allVideos.map { it.id },
            )
        )
        if (errors.isNotEmpty()) Result.retry() else Result.success()
    }
}
