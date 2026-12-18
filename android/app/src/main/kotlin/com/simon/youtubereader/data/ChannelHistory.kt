package com.simon.youtubereader.data

import android.content.Context
import androidx.core.content.edit
import org.json.JSONObject

/** Uploads read per history page; the hint names this count and its 2 quota units. */
const val BACKFILL_PAGE_SIZE = 50

/**
 * Saved backfill position for one channel. [nextPageToken] starts empty so the
 * first page reads the start of the uploads playlist; [complete] means the
 * earliest video has been reached. [started] distinguishes "never loaded" from
 * "loaded and reached the end".
 */
data class ChannelHistoryState(
    val started: Boolean = false,
    val complete: Boolean = false,
    val nextPageToken: String = "",
)

/**
 * YouTube's uploads playlist id is the channel id with its "UC" prefix
 * replaced by "UU". Deriving it avoids a channelInfo call, keeping one history
 * page at two quota units: playlistItems.list and videos.list.
 */
fun uploadsPlaylistId(channelId: String): String =
    if (channelId.startsWith("UC") && channelId.length > 2) "UU" + channelId.drop(2) else ""

internal fun encodeHistoryState(state: ChannelHistoryState): String =
    JSONObject()
        .put("started", state.started)
        .put("complete", state.complete)
        .put("nextPageToken", state.nextPageToken)
        .toString()

internal fun decodeHistoryState(raw: String?): ChannelHistoryState {
    if (raw.isNullOrBlank()) return ChannelHistoryState()
    return try {
        val json = JSONObject(raw)
        ChannelHistoryState(
            started = json.optBoolean("started", false),
            complete = json.optBoolean("complete", false),
            nextPageToken = json.optString("nextPageToken", ""),
        )
    } catch (_: Exception) {
        ChannelHistoryState()
    }
}

/** Local-only per-channel history cursor; backfilled videos live in [YouTubeVideoStore]. */
class ChannelHistoryStore(context: Context) {
    private val prefs = context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    fun load(channelId: String): ChannelHistoryState =
        decodeHistoryState(prefs.getString(key(channelId), null))

    fun save(channelId: String, state: ChannelHistoryState) {
        prefs.edit { putString(key(channelId), encodeHistoryState(state)) }
    }

    private fun key(channelId: String): String = "channel_$channelId"

    private companion object {
        const val PREFS_NAME = "channel_history"
    }
}
