package com.simon.youtubereader.ui

import android.graphics.Bitmap
import android.graphics.BitmapFactory
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.MenuBook
import androidx.compose.material.icons.filled.DoneAll
import androidx.compose.material.icons.filled.FavoriteBorder
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.outlined.BookmarkBorder
import androidx.compose.material.icons.outlined.CloudOff
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material3.Button
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.contentColorFor
import androidx.compose.runtime.Composable
import androidx.compose.runtime.State
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import java.io.ByteArrayOutputStream
import java.io.InputStream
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

internal data class OfflineBannerColors(
    val container: androidx.compose.ui.graphics.Color,
    val content: androidx.compose.ui.graphics.Color,
    val border: androidx.compose.ui.graphics.Color,
)

internal fun offlineBannerPalette(isDark: Boolean): OfflineBannerColors = if (isDark) {
    OfflineBannerColors(
        container = androidx.compose.ui.graphics.Color(0xFF3B2B14),
        content = androidx.compose.ui.graphics.Color(0xFFF3D29B),
        border = androidx.compose.ui.graphics.Color(0xFF5A4220),
    )
} else {
    OfflineBannerColors(
        container = androidx.compose.ui.graphics.Color(0xFFFFF3DC),
        content = androidx.compose.ui.graphics.Color(0xFF5C3E0E),
        border = androidx.compose.ui.graphics.Color(0xFFEAD4A8),
    )
}

/**
 * Inline amber retry banner shown when offline or sync access is unavailable
 * while keeping previously cached content visible underneath.
 */
@Composable
fun OfflineBanner(
    message: String,
    retryLabel: String,
    onRetry: () -> Unit,
    modifier: Modifier = Modifier,
    title: String? = null,
) {
    val palette = offlineBannerPalette(LocalAppDarkTheme.current)
    Surface(
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 6.dp),
        shape = RoundedCornerShape(14.dp),
        color = palette.container,
        contentColor = palette.content,
        border = androidx.compose.foundation.BorderStroke(0.5.dp, palette.border),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 14.dp, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Icon(
                imageVector = Icons.Outlined.CloudOff,
                contentDescription = null,
                modifier = Modifier.size(18.dp),
            )
            Column(
                modifier = Modifier.weight(1f),
                verticalArrangement = Arrangement.spacedBy(2.dp),
            ) {
                if (!title.isNullOrBlank()) {
                    Text(
                        text = title,
                        style = MaterialTheme.typography.labelLarge,
                        color = palette.content,
                        maxLines = 1,
                    )
                }
                Text(
                    text = message,
                    style = MaterialTheme.typography.bodySmall,
                    color = palette.content.copy(alpha = if (title.isNullOrBlank()) 1f else 0.9f),
                    maxLines = 2,
                )
            }
            TextButton(onClick = onRetry) {
                Text(
                    text = retryLabel,
                    style = MaterialTheme.typography.labelLarge,
                    color = palette.content,
                )
            }
        }
    }
}

/** Static card skeleton list matching RSS list cards (no shimmer animation). */
@Composable
fun LoadingSkeleton(
    modifier: Modifier = Modifier,
    rowCount: Int = 5,
) {
    val blockColor = MaterialTheme.colorScheme.surfaceContainerHighest.copy(alpha = 0.75f)
    Column(
        modifier = modifier
            .fillMaxSize()
            .padding(horizontal = 16.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        repeat(rowCount) {
            Surface(
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(18.dp),
                color = MaterialTheme.colorScheme.surfaceContainerLowest,
                border = androidx.compose.foundation.BorderStroke(
                    1.dp,
                    MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.55f),
                ),
            ) {
                Column(
                    modifier = Modifier.padding(14.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        Box(
                            modifier = Modifier
                                .size(14.dp)
                                .background(blockColor, CircleShape),
                        )
                        Box(
                            modifier = Modifier
                                .width(84.dp)
                                .height(10.dp)
                                .background(blockColor, RoundedCornerShape(4.dp)),
                        )
                    }
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                        verticalAlignment = Alignment.Top,
                    ) {
                        Column(
                            modifier = Modifier.weight(1f),
                            verticalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth(0.92f)
                                    .height(14.dp)
                                    .background(blockColor, RoundedCornerShape(4.dp)),
                            )
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth(0.62f)
                                    .height(12.dp)
                                    .background(blockColor, RoundedCornerShape(4.dp)),
                            )
                        }
                        Box(
                            modifier = Modifier
                                .size(64.dp)
                                .background(blockColor, RoundedCornerShape(12.dp)),
                        )
                    }
                }
            }
        }
    }
}

/**
 * Static 2-column × 3-row video card skeleton matching the Videos grid geometry
 * (no pulse animation per design spec).
 */
@Composable
fun VideoGridLoadingSkeleton(modifier: Modifier = Modifier) {
    val blockColor = MaterialTheme.colorScheme.surfaceContainerHigh
    val cardColor = MaterialTheme.colorScheme.surfaceContainerLowest
    Column(
        modifier = modifier
            .fillMaxSize()
            .padding(horizontal = 16.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        repeat(3) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                repeat(2) {
                    Surface(
                        modifier = Modifier.weight(1f),
                        shape = RoundedCornerShape(16.dp),
                        color = cardColor,
                        border = androidx.compose.foundation.BorderStroke(
                            1.dp,
                            MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.55f),
                        ),
                    ) {
                        Column {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .height(104.dp)
                                    .background(blockColor),
                            )
                            Column(
                                modifier = Modifier.padding(10.dp),
                                verticalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                Box(
                                    modifier = Modifier
                                        .fillMaxWidth(0.92f)
                                        .height(12.dp)
                                        .background(blockColor, RoundedCornerShape(4.dp)),
                                )
                                Box(
                                    modifier = Modifier
                                        .fillMaxWidth(0.65f)
                                        .height(12.dp)
                                        .background(blockColor, RoundedCornerShape(4.dp)),
                                )
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                                ) {
                                    Box(
                                        modifier = Modifier
                                            .size(16.dp)
                                            .background(blockColor, androidx.compose.foundation.shape.CircleShape),
                                    )
                                    Box(
                                        modifier = Modifier
                                            .fillMaxWidth(0.55f)
                                            .height(10.dp)
                                            .background(blockColor, RoundedCornerShape(4.dp)),
                                    )
                                }
                            }
                        }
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
    if (iso.equals("P0D", ignoreCase = true)) return ""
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

/** Android's hardware-accelerated RecordingCanvas throws above 100 MiB per bitmap. */
internal const val ANDROID_CANVAS_MAX_BITMAP_BYTES: Long = 100L * 1024L * 1024L

/** Per-bitmap decoded memory cap (ARGB_8888 ≈ 4 B/px), kept well below the Canvas limit. */
internal const val MAX_DECODED_BITMAP_BYTES: Long = 16L * 1024L * 1024L

/** Ceiling for compressed image bytes buffered before decoding bounds. */
internal const val MAX_DOWNLOADED_IMAGE_BYTES: Int = 20 * 1024 * 1024

internal const val DEFAULT_MAX_IMAGE_DIMENSION_PX: Int = 1280
internal const val AVATAR_MAX_IMAGE_DIMENSION_PX: Int = 256
internal const val THUMBNAIL_MAX_IMAGE_DIMENSION_PX: Int = 512
internal const val COVER_MAX_IMAGE_DIMENSION_PX: Int = 720

private const val MAX_BITMAP_SAMPLE_SIZE: Int = 1 shl 20

/**
 * Compute a power-of-two `inSampleSize` so the decoded ARGB_8888 bitmap stays
 * within [maxDimensionPx] on both axes and within [maxBytes] total memory.
 */
internal fun computeBitmapSampleSize(
    width: Int,
    height: Int,
    maxDimensionPx: Int = DEFAULT_MAX_IMAGE_DIMENSION_PX,
    maxBytes: Long = MAX_DECODED_BITMAP_BYTES,
): Int {
    if (width <= 0 || height <= 0) return 1
    val safeMaxDim = maxDimensionPx.coerceAtLeast(1)
    val safeMaxBytes = maxBytes.coerceAtLeast(4L)
    var sampleSize = 1
    while (sampleSize < MAX_BITMAP_SAMPLE_SIZE) {
        val sampledWidth = ((width.toLong() + sampleSize - 1L) / sampleSize).coerceAtLeast(1L)
        val sampledHeight = ((height.toLong() + sampleSize - 1L) / sampleSize).coerceAtLeast(1L)
        val estimatedBytes = sampledWidth * sampledHeight * 4L
        if (sampledWidth <= safeMaxDim && sampledHeight <= safeMaxDim && estimatedBytes <= safeMaxBytes) {
            break
        }
        sampleSize *= 2
    }
    return sampleSize
}

internal fun isBitmapSafeForCanvas(byteCount: Long, allocationByteCount: Long = byteCount): Boolean =
    byteCount > 0L &&
        byteCount <= ANDROID_CANVAS_MAX_BITMAP_BYTES &&
        allocationByteCount <= ANDROID_CANVAS_MAX_BITMAP_BYTES

internal fun readBoundedBytes(input: InputStream, maxBytes: Int = MAX_DOWNLOADED_IMAGE_BYTES): ByteArray? {
    if (maxBytes <= 0) return null
    val buffer = ByteArray(8 * 1024)
    val out = ByteArrayOutputStream()
    var total = 0
    while (true) {
        val read = input.read(buffer)
        if (read < 0) break
        total += read
        if (total > maxBytes) return null
        out.write(buffer, 0, read)
    }
    return out.toByteArray()
}

private fun decodeBoundedBitmap(bytes: ByteArray, maxDimensionPx: Int): Bitmap? {
    val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
    BitmapFactory.decodeByteArray(bytes, 0, bytes.size, bounds)
    if (bounds.outWidth <= 0 || bounds.outHeight <= 0) return null
    val sampleSize = computeBitmapSampleSize(bounds.outWidth, bounds.outHeight, maxDimensionPx)
    val options = BitmapFactory.Options().apply {
        inSampleSize = sampleSize
        inPreferredConfig = Bitmap.Config.ARGB_8888
    }
    val bitmap = BitmapFactory.decodeByteArray(bytes, 0, bytes.size, options) ?: return null
    if (!isBitmapSafeForCanvas(bitmap.byteCount.toLong(), bitmap.allocationByteCount.toLong())) {
        bitmap.recycle()
        return null
    }
    return bitmap
}

/** Decoded thumbnails, so a recycled list row does not re-download and re-decode. */
private object ThumbnailCache {
    private const val MAX_CACHE_BYTES = 8 * 1024 * 1024

    private val bitmaps = object : android.util.LruCache<String, Bitmap>(MAX_CACHE_BYTES) {
        override fun sizeOf(key: String, value: Bitmap): Int = value.byteCount
    }

    private fun key(url: String, maxDimensionPx: Int): String = "$maxDimensionPx|$url"

    fun getFirst(urls: List<String>, maxDimensionPx: Int): Bitmap? =
        urls.firstNotNullOfOrNull { url ->
            bitmaps.get(key(url, maxDimensionPx))?.takeUnless { it.isRecycled }
        }

    fun put(url: String, maxDimensionPx: Int, bitmap: Bitmap) {
        if (bitmap.isRecycled) return
        if (!isBitmapSafeForCanvas(bitmap.byteCount.toLong(), bitmap.allocationByteCount.toLong())) return
        if (bitmap.byteCount > MAX_CACHE_BYTES) return
        bitmaps.put(key(url, maxDimensionPx), bitmap)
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

private fun loadNetworkBitmap(url: String, maxDimensionPx: Int): Bitmap? {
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
        val contentLength = connection.contentLengthLong
        if (contentLength > MAX_DOWNLOADED_IMAGE_BYTES.toLong()) return null
        val bytes = connection.inputStream.use { readBoundedBytes(it, MAX_DOWNLOADED_IMAGE_BYTES) }
            ?: return null
        decodeBoundedBitmap(bytes, maxDimensionPx)
    } catch (_: OutOfMemoryError) {
        null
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
internal fun rememberNetworkBitmap(
    url: String,
    maxDimensionPx: Int = DEFAULT_MAX_IMAGE_DIMENSION_PX,
): State<Bitmap?> =
    rememberNetworkBitmapFor(thumbnailCandidateUrls(url, emptyList()), maxDimensionPx)

@Composable
private fun rememberNetworkBitmapFor(
    candidates: List<String>,
    maxDimensionPx: Int = DEFAULT_MAX_IMAGE_DIMENSION_PX,
): State<Bitmap?> =
    produceState<Bitmap?>(
        initialValue = ThumbnailCache.getFirst(candidates, maxDimensionPx),
        candidates,
        maxDimensionPx,
    ) {
        val cached = ThumbnailCache.getFirst(candidates, maxDimensionPx)
        if (cached != null) {
            value = cached
            return@produceState
        }
        value = null
        if (candidates.isEmpty()) return@produceState
        val loaded = withContext(Dispatchers.IO) {
            var result: Bitmap? = null
            var winner = ""
            for (pass in 0 until 2) {
                for (candidate in candidates) {
                    val bitmap = loadNetworkBitmap(candidate, maxDimensionPx)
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
            ThumbnailCache.put(loaded.second, maxDimensionPx, bitmap)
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
    val bitmap by rememberNetworkBitmap(url, maxDimensionPx = AVATAR_MAX_IMAGE_DIMENSION_PX)
    Surface(
        modifier = modifier.size(size),
        shape = CircleShape,
        color = MaterialTheme.colorScheme.secondaryContainer,
        contentColor = contentColorFor(MaterialTheme.colorScheme.secondaryContainer),
    ) {
        val image = bitmap
        if (image != null && !image.isRecycled) {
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
    val loadedBitmap by rememberNetworkBitmapFor(
        thumbnailCandidateUrls(url, fallbackUrls),
        maxDimensionPx = DEFAULT_MAX_IMAGE_DIMENSION_PX,
    )
    val bitmap = loadedBitmap
    Surface(
        modifier = modifier.fillMaxWidth().aspectRatio(16f / 9f),
        color = MaterialTheme.colorScheme.surfaceContainerHighest,
    ) {
        if (bitmap != null && !bitmap.isRecycled) {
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

/**
 * Sync status bottom sheet (`and-sheet-sync`) matching `folio-android-clean.html`:
 * last sync time, local-authoritative note, channel count, sync folder path, and
 * primary Refresh Now button.
 */
@OptIn(androidx.compose.material3.ExperimentalMaterial3Api::class)
@Composable
fun SyncStatusSheet(
    lastSyncLabel: String,
    channelCount: Int,
    syncPathLabel: String,
    onRefreshNow: () -> Unit,
    onDismiss: () -> Unit,
) {
    val zh = androidx.compose.ui.platform.LocalConfiguration.current.locales[0]?.language == "zh"
    androidx.compose.material3.ModalBottomSheet(onDismissRequest = onDismiss) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 24.dp)
                .padding(bottom = 28.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            Text(
                text = if (zh) "同步状态" else "Sync status",
                style = MaterialTheme.typography.titleLarge,
            )
            Surface(
                shape = RoundedCornerShape(16.dp),
                color = MaterialTheme.colorScheme.surfaceContainerLow,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Column(
                    modifier = Modifier.padding(16.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Text(
                        text = if (zh) "上次同步：$lastSyncLabel" else "Last sync: $lastSyncLabel",
                        style = MaterialTheme.typography.bodyMedium,
                    )
                    Text(
                        text = if (zh) "本地库权威模式 · 单文件写入锁就绪" else "Local-authoritative · write lock ready",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
            Surface(
                shape = RoundedCornerShape(16.dp),
                color = MaterialTheme.colorScheme.surfaceContainerLow,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Column(
                    modifier = Modifier.padding(16.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Text(
                        text = if (zh) "订阅频道数：$channelCount" else "Subscribed channels: $channelCount",
                        style = MaterialTheme.typography.bodyMedium,
                    )
                    Text(
                        text = syncPathLabel,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
            Button(
                onClick = {
                    onDismiss()
                    onRefreshNow()
                },
                shape = CircleShape,
                modifier = Modifier.fillMaxWidth().height(48.dp),
            ) {
                Text(if (zh) "立即刷新" else "Refresh now")
            }
        }
    }
}

/**
 * Quiet RSS empty card (`and-state-quiet-rss`) matching the clean prototype:
 * warm beige card, quiet hills/article mark, calm copy, and primary check button.
 */
@Composable
fun QuietRssCard(
    onCheckNow: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val zh = androidx.compose.ui.platform.LocalConfiguration.current.locales[0]?.language == "zh"
    val quiet = LocalExtendedColors.current.quietArt
    val cardShape = RoundedCornerShape(26.dp)
    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = 24.dp, vertical = 22.dp),
        verticalArrangement = Arrangement.Center,
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        item {
            Column(
                modifier = Modifier
                    .widthIn(max = 320.dp)
                    .fillMaxWidth()
                    .background(quiet.card, cardShape)
                    .padding(horizontal = 20.dp, vertical = 22.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                androidx.compose.foundation.Canvas(
                    modifier = Modifier.fillMaxWidth().height(110.dp).clipToBounds(),
                ) {
                    val w = size.width
                    val h = size.height
                    // Soft background hills matching prototype quiet illustration
                    drawCircle(
                        color = quiet.green.copy(alpha = 0.7f),
                        radius = h * 0.42f,
                        center = androidx.compose.ui.geometry.Offset(w * 0.24f, h * 0.96f),
                    )
                    drawCircle(
                        color = quiet.blue.copy(alpha = 0.6f),
                        radius = h * 0.36f,
                        center = androidx.compose.ui.geometry.Offset(w * 0.76f, h * 0.98f),
                    )
                    drawCircle(
                        color = quiet.yellow.copy(alpha = 0.9f),
                        radius = h * 0.16f,
                        center = androidx.compose.ui.geometry.Offset(w * 0.25f, h * 0.28f),
                    )
                    drawCircle(
                        color = quiet.coral,
                        radius = 4.dp.toPx(),
                        center = androidx.compose.ui.geometry.Offset(w * 0.74f, h * 0.24f),
                    )
                    drawRoundRect(
                        color = quiet.surface,
                        topLeft = androidx.compose.ui.geometry.Offset(w * 0.35f, h * 0.18f),
                        size = androidx.compose.ui.geometry.Size(w * 0.30f, h * 0.58f),
                        cornerRadius = androidx.compose.ui.geometry.CornerRadius(10.dp.toPx()),
                    )
                    drawLine(
                        color = quiet.ink.copy(alpha = 0.65f),
                        start = androidx.compose.ui.geometry.Offset(w * 0.41f, h * 0.38f),
                        end = androidx.compose.ui.geometry.Offset(w * 0.59f, h * 0.38f),
                        strokeWidth = 2.dp.toPx(),
                    )
                    drawLine(
                        color = quiet.soft.copy(alpha = 0.65f),
                        start = androidx.compose.ui.geometry.Offset(w * 0.41f, h * 0.50f),
                        end = androidx.compose.ui.geometry.Offset(w * 0.55f, h * 0.50f),
                        strokeWidth = 2.dp.toPx(),
                    )
                    drawLine(
                        color = quiet.coral.copy(alpha = 0.55f),
                        start = androidx.compose.ui.geometry.Offset(w * 0.68f, h * 0.36f),
                        end = androidx.compose.ui.geometry.Offset(w * 0.78f, h * 0.36f),
                        strokeWidth = 2.dp.toPx(),
                    )
                    drawLine(
                        color = quiet.border,
                        start = androidx.compose.ui.geometry.Offset(w * 0.10f, h * 0.90f),
                        end = androidx.compose.ui.geometry.Offset(w * 0.90f, h * 0.90f),
                        strokeWidth = 2.dp.toPx(),
                    )
                }
                Text(
                    text = if (zh) "订阅源很安静" else "Feeds are quiet",
                    style = MaterialTheme.typography.titleMedium,
                    textAlign = TextAlign.Center,
                )
                Text(
                    text = if (zh) "今天还没有新的长文更新，留出一点时间阅读已收藏的内容吧。"
                    else "No new long-form articles yet today. Take a moment to read something you starred.",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    textAlign = TextAlign.Center,
                )
                Spacer(Modifier.height(6.dp))
                Button(
                    onClick = onCheckNow,
                    shape = CircleShape,
                ) {
                    Text(if (zh) "立即检查更新" else "Check for updates")
                }
            }
        }
    }
}

/**
 * Debug-only preview entry (gated by `BuildConfig.DEBUG` in `MainActivity`)
 * for non-destructive on-device verification of empty, loading, error, and
 * offline states without modifying or clearing real user data.
 */
@Composable
fun DebugStatePreview(state: String) {
    if (state.startsWith("gesture_")) {
        GestureDebugPreview(state)
        return
    }
    val zh = androidx.compose.ui.platform.LocalConfiguration.current.locales[0]?.language == "zh"
    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background),
    ) {
        when (state) {
            "empty_rl" -> StatePane(
                icon = {
                    Icon(
                        imageVector = androidx.compose.material.icons.Icons.Outlined.BookmarkBorder,
                        contentDescription = null,
                        modifier = Modifier.size(30.dp),
                    )
                },
                title = if (zh) "稍后读队列为空" else "Read Later queue is empty",
                body = if (zh) "从浏览器分享链接，或从 RSS 一键保存值得慢读的文章。"
                else "Share links from your browser or save articles from RSS for calm reading.",
                primaryLabel = if (zh) "添加示例链接" else "Add sample link",
                onPrimary = {},
            )
            "empty_rss" -> StatePane(
                icon = {
                    Icon(
                        imageVector = androidx.compose.material.icons.Icons.Filled.DoneAll,
                        contentDescription = null,
                        modifier = Modifier.size(30.dp),
                    )
                },
                title = if (zh) "当前没有未读文章" else "No unread articles",
                body = if (zh) "所有订阅文章已读完，可以切换到「全部」或稍后再刷新。"
                else "You're all caught up. Switch to All or refresh later.",
                primaryLabel = if (zh) "查看全部文章" else "Show all articles",
                onPrimary = {},
            )
            "empty_videos" -> StatePane(
                icon = {
                    Icon(
                        imageVector = androidx.compose.material.icons.Icons.Filled.FavoriteBorder,
                        contentDescription = null,
                        modifier = Modifier.size(30.dp),
                    )
                },
                title = if (zh) "暂无收藏视频" else "No favorite videos yet",
                body = if (zh) "在视频详情中点击收藏，即可保留在这里安静观看。"
                else "Tap Favorite in video details to keep it here for quiet viewing.",
                primaryLabel = if (zh) "浏览频道" else "Browse channels",
                onPrimary = {},
            )
            "empty_weread" -> StatePane(
                icon = {
                    Icon(
                        imageVector = androidx.compose.material.icons.Icons.AutoMirrored.Outlined.MenuBook,
                        contentDescription = null,
                        modifier = Modifier.size(30.dp),
                    )
                },
                title = if (zh) "尚未同步微信读书" else "WeRead not synced yet",
                body = if (zh) "在桌面端完成扫码配对后，笔记、书架与统计会自动同步到本机。"
                else "Pair from desktop to sync notes, shelf, and stats to this device.",
                primaryLabel = if (zh) "查看同步设置" else "Open sync settings",
                onPrimary = {},
            )
            "error_videos" -> StatePane(
                icon = {
                    Box(
                        modifier = Modifier
                            .fillMaxSize()
                            .background(MaterialTheme.colorScheme.errorContainer, RoundedCornerShape(20.dp)),
                        contentAlignment = Alignment.Center,
                    ) {
                        Icon(
                            imageVector = androidx.compose.material.icons.Icons.Outlined.ErrorOutline,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.error,
                            modifier = Modifier.size(28.dp),
                        )
                    }
                },
                title = if (zh) "无法加载同步文件" else "Unable to load sync file",
                body = if (zh) "请检查所选同步文件夹或 API 密钥后重试。"
                else "Check your selected sync folder or API key and retry.",
                reason = "HTTP 403 · quotaExceeded\n(key: AIza••••••9kQ)",
                primaryLabel = if (zh) "重试" else "Retry",
                onPrimary = {},
            )
            "loading_rss" -> Column(
                modifier = Modifier.fillMaxSize().padding(top = 48.dp),
            ) {
                LoadingSkeleton()
            }
            "offline_videos" -> Column(
                modifier = Modifier.fillMaxSize().padding(top = 48.dp),
            ) {
                OfflineBanner(
                    title = if (zh) "当前处于离线状态" else "You are offline",
                    message = if (zh) "仍可浏览已缓存内容，恢复网络后可再次刷新。"
                    else "Cached content remains available. Refresh when back online.",
                    retryLabel = if (zh) "重试" else "Retry",
                    onRetry = {},
                )
                VideoGridLoadingSkeleton()
            }
            "quiet_rss" -> QuietRssCard(onCheckNow = {})
            "quiet_videos" -> com.simon.youtubereader.ui.videos.QuietChannelEmpty(
                history = com.simon.youtubereader.ui.videos.ChannelHistoryUi(),
                onLoad = {},
            )
            "ai_stream" -> {
                val fullText = if (zh) {
                    "这篇文章讨论了如何构建更克制、更注重长期阅读体验的本地优先订阅工具。\n\n• 核心观点：减少信息流焦虑，把注意力还给长文与书籍。\n• 架构选择：本地数据库作为唯一权威来源，离线也能完整阅读。\n• 交互原则：用安静的间距、清晰的排版与适度的动效支撑日常使用。"
                } else {
                    "This article explores how to build calmer, local-first reading tools focused on long-form attention.\n\n• Core idea: reduce feed anxiety and return focus to articles and books.\n• Architecture: keep local storage authoritative for seamless offline reading.\n• Interaction: rely on quiet spacing, clear typography, and restrained motion."
                }
                var shown by androidx.compose.runtime.remember { androidx.compose.runtime.mutableIntStateOf(0) }
                androidx.compose.runtime.LaunchedEffect(Unit) {
                    while (shown < fullText.length) {
                        kotlinx.coroutines.delay(95L)
                        shown = (shown + 4).coerceAtMost(fullText.length)
                    }
                }
                val streaming = shown < fullText.length
                Column(
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(horizontal = 16.dp, vertical = 64.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    com.simon.youtubereader.ui.rss.AiSummaryCard(
                        state = com.simon.youtubereader.ui.rss.AiSummaryCardState(
                            loading = streaming,
                            summary = fullText.take(shown),
                        ),
                        onRegenerate = { shown = 0 },
                        themeTokens = FolioReadingThemes.first(),
                    )
                }
            }
        }
    }
}
