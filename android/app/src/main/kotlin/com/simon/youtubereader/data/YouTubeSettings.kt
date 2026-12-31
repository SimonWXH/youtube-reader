package com.simon.youtubereader.data

import android.content.Context

/** Local-only state for the channel stream, mirroring core.Settings' stream fields. */
data class YouTubeSettings(
    val apiKey: String = "",
    val refreshMinutes: Int = 360,
    val quotaPausedUntil: Long = 0L,
    val quotaUsed: Int = 0,
    val lastRefresh: Long = 0L,
    val notifiedIds: Set<String> = emptySet(),
    val notificationChannelIds: Set<String> = emptySet(),
)

/** SharedPreferences-backed store for [YouTubeSettings]. Never synced across devices. */
class YouTubeSettingsStore(context: Context) {
    private val prefs = context.getSharedPreferences("youtube_stream", Context.MODE_PRIVATE)

    fun load(): YouTubeSettings = YouTubeSettings(
        apiKey = prefs.getString(KEY_API_KEY, "").orEmpty(),
        refreshMinutes = prefs.getInt(KEY_REFRESH_MINUTES, 360),
        quotaPausedUntil = prefs.getLong(KEY_QUOTA_PAUSED, 0L),
        quotaUsed = prefs.getInt(KEY_QUOTA_USED, 0),
        lastRefresh = prefs.getLong(KEY_LAST_REFRESH, 0L),
        notifiedIds = prefs.getStringSet(KEY_NOTIFIED, emptySet()).orEmpty(),
        notificationChannelIds = prefs.getStringSet(KEY_NOTIFICATION_IDS, emptySet()).orEmpty(),
    )

    fun save(settings: YouTubeSettings) {
        prefs.edit()
            .putString(KEY_API_KEY, settings.apiKey)
            .putInt(KEY_REFRESH_MINUTES, settings.refreshMinutes)
            .putLong(KEY_QUOTA_PAUSED, settings.quotaPausedUntil)
            .putInt(KEY_QUOTA_USED, settings.quotaUsed)
            .putLong(KEY_LAST_REFRESH, settings.lastRefresh)
            .putStringSet(KEY_NOTIFIED, settings.notifiedIds)
            .putStringSet(KEY_NOTIFICATION_IDS, settings.notificationChannelIds)
            .apply()
    }

    companion object {
        private const val KEY_API_KEY = "api_key"
        private const val KEY_REFRESH_MINUTES = "refresh_minutes"
        private const val KEY_QUOTA_PAUSED = "quota_paused_until"
        private const val KEY_QUOTA_USED = "quota_used"
        private const val KEY_LAST_REFRESH = "last_refresh"
        private const val KEY_NOTIFIED = "notified_ids"
        private const val KEY_NOTIFICATION_IDS = "notification_channel_ids"
    }
}

/** Decides whether an API-key edit warrants an immediate video refresh. */
object YouTubeKeyRefresh {
    fun shouldRefresh(lastRequestedKey: String, currentKey: String): Boolean {
        val key = currentKey.trim()
        return key.isNotBlank() && key != lastRequestedKey.trim()
    }
}

/** A refresh is skipped while the quota pause is still in force. */
fun isQuotaPaused(now: Long, pausedUntil: Long): Boolean = pausedUntil > now

/** One notification to post for a channel with newly arrived videos. */
data class NotificationPlan(
    val channelId: String,
    val channelName: String,
    val count: Int,
    val newestTitle: String,
)

/** Videos that qualify for an announcement: new, unseen, unread, on an enabled channel. */
private fun freshNotifiableVideos(
    videos: List<YouTubeVideo>,
    existingIds: Set<String>,
    notifiedIds: Set<String>,
    readIds: Set<String>,
    enabledChannelIds: Set<String>,
): List<YouTubeVideo> = videos.filter {
    it.id !in existingIds && it.id !in notifiedIds && it.id !in readIds && it.channelId in enabledChannelIds
}

/** Decide which channels should be announced, matching core's notification rule. */
fun planNotifications(
    videos: List<YouTubeVideo>,
    existingIds: Set<String>,
    notifiedIds: Set<String>,
    readIds: Set<String>,
    enabledChannelIds: Set<String>,
): List<NotificationPlan> =
    freshNotifiableVideos(videos, existingIds, notifiedIds, readIds, enabledChannelIds)
        .groupBy { it.channelId }
        .map { (id, group) ->
            NotificationPlan(id, group.first().channelTitle, group.size, group.first().title)
        }

/** The exact videos a refresh announced; only these are recorded to avoid re-announcing. */
fun announcedVideoIds(
    videos: List<YouTubeVideo>,
    existingIds: Set<String>,
    notifiedIds: Set<String>,
    readIds: Set<String>,
    enabledChannelIds: Set<String>,
): Set<String> =
    freshNotifiableVideos(videos, existingIds, notifiedIds, readIds, enabledChannelIds)
        .map { it.id }
        .toSet()
