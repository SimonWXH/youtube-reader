package com.simon.youtubereader.ui

import android.graphics.BitmapFactory
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material3.Button
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.contentColorFor
import androidx.compose.runtime.Composable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.getValue
import androidx.compose.runtime.State
import androidx.compose.runtime.produceState
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import java.net.HttpURLConnection
import java.net.URL
import java.text.ParseException
import java.text.SimpleDateFormat
import java.util.Locale
import java.util.TimeZone

/** A centered state pane following the 320dp/12dp rhythm from the design contract. */
@Composable
fun StatePane(
    icon: @Composable () -> Unit,
    title: String,
    body: String,
    modifier: Modifier = Modifier,
    reason: String? = null,
    primaryLabel: String? = null,
    onPrimary: (() -> Unit)? = null,
) {
    LazyColumn(modifier = modifier.fillMaxSize()) {
        item {
            Box(Modifier.fillParentMaxSize(), contentAlignment = Alignment.Center) {
                Column(
                    modifier = Modifier
                        .widthIn(max = 320.dp)
                        .padding(horizontal = 32.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    Surface(
                        modifier = Modifier.size(56.dp),
                        shape = RoundedCornerShape(20.dp),
                        color = MaterialTheme.colorScheme.secondaryContainer,
                        contentColor = contentColorFor(MaterialTheme.colorScheme.secondaryContainer),
                    ) { Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { icon() } }

                    Text(
                        text = title,
                        style = MaterialTheme.typography.titleMedium,
                        textAlign = TextAlign.Center,
                    )
                    Text(
                        text = body,
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.Center,
                    )
                    if (!reason.isNullOrBlank()) {
                        Surface(
                            modifier = Modifier.fillMaxWidth(),
                            color = MaterialTheme.colorScheme.surfaceContainerLow,
                            shape = RoundedCornerShape(12.dp),
                        ) {
                            Text(
                                text = reason,
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.error,
                                modifier = Modifier.padding(12.dp),
                                maxLines = 3,
                            )
                        }
                    }
                    if (primaryLabel != null && onPrimary != null) {
                        Spacer(Modifier.height(4.dp))
                        Button(onClick = onPrimary, modifier = Modifier.height(48.dp)) { Text(primaryLabel) }
                    }
                }
            }
        }
    }
}

/** A 6dp unread indicator that never shrinks below the 48dp row's rhythm. */
@Composable
fun ReadDot(read: Boolean, modifier: Modifier = Modifier) {
    Surface(
        modifier = modifier.size(10.dp),
        shape = RoundedCornerShape(50),
        color = if (read) MaterialTheme.colorScheme.outlineVariant else MaterialTheme.colorScheme.primary,
    ) {}
}

/** A YouTube ISO-8601 duration as the short clock form the Mac shows: 12:34, or 1:02:03. */
fun formatDuration(iso: String): String {
    val total = durationSeconds(iso) ?: return iso
    val hours = total / 3600
    val minutes = (total % 3600) / 60
    val seconds = total % 60
    val padded = seconds.toString().padStart(2, '0')
    return if (hours > 0) {
        "$hours:${minutes.toString().padStart(2, '0')}:$padded"
    } else {
        "$minutes:$padded"
    }
}

/** Parse `PT1H2M3S` into whole seconds, or null when the value is not a duration. */
internal fun durationSeconds(iso: String): Int? {
    if (iso.isEmpty()) return null
    val body = iso.removePrefix("PT")
    var total = 0.0
    var number = ""
    for (ch in body) {
        when {
            ch in '0'..'9' || ch == '.' -> number += ch
            ch == 'H' || ch == 'M' || ch == 'S' -> {
                if (number.isEmpty()) return null
                val value = number.toDoubleOrNull() ?: return null
                total += when (ch) {
                    'H' -> value * 3600
                    'M' -> value * 60
                    else -> value
                }
                number = ""
            }
            else -> return null
        }
    }
    if (number.isNotEmpty()) return null
    return kotlin.math.floor(total).toInt()
}

/** Compact relative time, e.g. "3d ago". Never truncated in the list. */
fun relativeTime(iso: String, now: Long = System.currentTimeMillis()): String {
    if (iso.isBlank()) return "..."
    val then = try {
        val pattern = if (iso.contains('.')) "yyyy-MM-dd'T'HH:mm:ss.SSS'Z'" else "yyyy-MM-dd'T'HH:mm:ss'Z'"
        val format = SimpleDateFormat(pattern, Locale.US).apply {
            isLenient = false
            timeZone = TimeZone.getTimeZone("UTC")
        }
        format.parse(iso)?.time ?: return "..."
    } catch (_: ParseException) {
        return "..."
    }
    val minutes = ((now - then) / 60_000L).coerceAtLeast(0)
    return when {
        minutes < 1 -> "now"
        minutes < 60 -> "${minutes}m"
        minutes < 1440 -> "${minutes / 60}h"
        minutes < 43_200 -> "${minutes / 1440}d"
        else -> "${minutes / 43_200}mo"
    }
}

/** Decoded thumbnails, so a recycled list row does not re-download and re-decode. */
private object ThumbnailCache {
    private val bitmaps = object : android.util.LruCache<String, android.graphics.Bitmap>(8 * 1024 * 1024) {
        override fun sizeOf(key: String, value: android.graphics.Bitmap): Int = value.byteCount
    }

    fun get(url: String): android.graphics.Bitmap? = bitmaps.get(url)

    fun getFirst(urls: List<String>): android.graphics.Bitmap? = urls.firstNotNullOfOrNull { bitmaps.get(it) }

    fun put(url: String, bitmap: android.graphics.Bitmap) {
        bitmaps.put(url, bitmap)
    }
}

/** Ordered, deduplicated URLs one thumbnail may try: preferred first, then fallbacks. */
internal fun thumbnailCandidateUrls(preferredUrl: String, fallbackUrls: List<String>): List<String> =
    (listOf(preferredUrl) + fallbackUrls)
        .map { it.trim() }
        .filter { it.isNotEmpty() }
        .distinct()

private val IMAGE_REFERERS = mapOf(
    "cdnfile.sspai.com" to "https://sspai.com/",
    "cdn.sspai.com" to "https://sspai.com/",
    "cdn-static.sspai.com" to "https://sspai.com/",
    "img.lancdn.com" to "https://www.landian.news/",
    "static.lancdn.com" to "https://www.landian.news/",
    "cdn.tw93.fun" to "https://weekly.tw93.fun/",
    "cdn.fliggy.com" to "https://weekly.tw93.fun/",
    "mmbiz.qpic.cn" to "https://mp.weixin.qq.com/",
    "mmbiz.qlogo.cn" to "https://mp.weixin.qq.com/",
)

internal fun refererForImageUrl(rawUrl: String): String? = try {
    val host = URL(rawUrl).host?.lowercase().orEmpty()
    IMAGE_REFERERS[host]
} catch (_: Exception) {
    null
}

private fun loadNetworkBitmap(url: String): android.graphics.Bitmap? {
    val connection = try {
        (URL(url).openConnection() as HttpURLConnection).apply {
            connectTimeout = 6000
            readTimeout = 8000
            instanceFollowRedirects = true
            setRequestProperty(
                "User-Agent",
                "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
            )
            setRequestProperty("Accept", "image/webp,image/png,image/jpeg,image/gif,image/*,*/*;q=0.8")
            refererForImageUrl(url)?.let { setRequestProperty("Referer", it) }
        }
    } catch (_: Exception) {
        return null
    }
    return try {
        if (connection.responseCode !in 200..299) return null
        connection.inputStream.use { BitmapFactory.decodeStream(it) }
    } catch (_: Exception) {
        null
    } finally {
        connection.disconnect()
    }
}

/**
 * Decode a remote image once per shown URL, shared by thumbnails and channel
 * avatars. Candidates are tried in order on each pass so a URL that fails for
 * one video falls back to its smaller still or a legacy blank thumbnail URL
 * (empty rows from older caches) still resolves from the video id. A failed
 * attempt is not cached as a permanent verdict: a second pass covers a
 * transient drop, and a recycled row tries again.
 */
@Composable
internal fun rememberNetworkBitmap(url: String): State<android.graphics.Bitmap?> =
    rememberNetworkBitmapFor(thumbnailCandidateUrls(url, emptyList()))

@Composable
private fun rememberNetworkBitmapFor(candidates: List<String>): State<android.graphics.Bitmap?> =
    produceState<android.graphics.Bitmap?>(initialValue = ThumbnailCache.getFirst(candidates), candidates) {
        val cached = ThumbnailCache.getFirst(candidates)
        if (cached != null) {
            value = cached
            return@produceState
        }
        value = null
        if (candidates.isEmpty()) return@produceState
        val loaded = withContext(Dispatchers.IO) {
            var result: android.graphics.Bitmap? = null
            var winner = ""
            for (pass in 0 until 2) {
                for (candidate in candidates) {
                    val bitmap = loadNetworkBitmap(candidate)
                    if (bitmap != null) {
                        result = bitmap
                        winner = candidate
                        break
                    }
                }
                if (result != null || pass == 1) break
                delay(300)
            }
            result to winner
        }
        val bitmap = loaded.first
        if (bitmap != null) {
            ThumbnailCache.put(loaded.second, bitmap)
        }
        value = bitmap
    }

/** A circular channel avatar with an initial fallback when the URL is absent or fails. */
@Composable
fun ChannelAvatar(
    url: String,
    name: String,
    modifier: Modifier = Modifier,
    size: Dp = 40.dp,
) {
    val bitmap by rememberNetworkBitmap(url)
    Surface(
        modifier = modifier.size(size),
        shape = CircleShape,
        color = MaterialTheme.colorScheme.secondaryContainer,
        contentColor = contentColorFor(MaterialTheme.colorScheme.secondaryContainer),
    ) {
        val image = bitmap
        if (image != null) {
            Image(
                bitmap = image.asImageBitmap(),
                contentDescription = null,
                contentScale = ContentScale.Crop,
                modifier = Modifier.fillMaxSize(),
            )
        } else {
            Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                Text(
                    name.trim().take(1).uppercase(),
                    style = if (size < 28.dp) {
                        MaterialTheme.typography.labelSmall
                    } else {
                        MaterialTheme.typography.titleMedium
                    },
                )
            }
        }
    }
}

/** Decode a remote image without adding an image-loading dependency. */
@Composable
fun NetworkThumbnail(
    url: String,
    modifier: Modifier = Modifier,
    placeholderIcon: ImageVector? = Icons.Filled.PlayArrow,
    fallbackUrls: List<String> = emptyList(),
) {
    val loadedBitmap by rememberNetworkBitmapFor(thumbnailCandidateUrls(url, fallbackUrls))
    val bitmap = loadedBitmap
    Surface(
        modifier = modifier.fillMaxWidth().aspectRatio(16f / 9f),
        color = MaterialTheme.colorScheme.surfaceContainerHighest,
    ) {
        if (bitmap != null) {
            Image(
                bitmap = bitmap.asImageBitmap(),
                contentDescription = null,
                contentScale = ContentScale.Crop,
                modifier = Modifier.fillMaxSize(),
            )
        } else if (placeholderIcon != null) {
            Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                Icon(
                    placeholderIcon,
                    contentDescription = null,
                    modifier = Modifier.size(40.dp),
                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
    }
}
