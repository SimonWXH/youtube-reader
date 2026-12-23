package com.simon.youtubereader.ui.rss

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathFillType
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.simon.youtubereader.ui.AVATAR_MAX_IMAGE_DIMENSION_PX
import com.simon.youtubereader.ui.FeedGeometricInk
import com.simon.youtubereader.ui.FeedGeometricPalette
import com.simon.youtubereader.ui.LocalExtendedColors
import com.simon.youtubereader.ui.THUMBNAIL_MAX_IMAGE_DIMENSION_PX
import com.simon.youtubereader.ui.rememberNetworkBitmap

internal data class GeometricMark(
    val color: Color,
    val variant: Int,
)

/** Computes the deterministic background color and shape variant from [seed]. */
internal fun geometricMarkForSeed(
    seed: String,
    palette: List<Color> = FeedGeometricPalette,
): GeometricMark {
    val hash = fnv1a32(seed)
    val unsigned = hash.toLong() and 0xFFFFFFFFL
    val color = palette[(unsigned % palette.size).toInt()]
    val variant = ((unsigned ushr 8) % 5).toInt()
    return GeometricMark(color = color, variant = variant)
}

private fun fnv1a32(input: String): Int {
    var hash = 0x811c9dc5.toInt()
    for (b in input.toByteArray(Charsets.UTF_8)) {
        hash = hash xor (b.toInt() and 0xFF)
        hash *= 0x01000193
    }
    return hash
}

/**
 * Renders a feed's discovered favicon in a rounded square, falling back to
 * a deterministic 8-color geometric glyph seeded by [seed] (typically `feedId`).
 */
@Composable
fun FeedIcon(
    avatarUrl: String,
    seed: String,
    title: String,
    modifier: Modifier = Modifier,
    size: Dp = 18.dp,
) {
    val bitmap by rememberNetworkBitmap(avatarUrl, maxDimensionPx = AVATAR_MAX_IMAGE_DIMENSION_PX)
    val cornerRadius = size / 4f
    val resolvedSeed = seed.trim().ifEmpty { title }
    val image = bitmap
    if (image != null && !image.isRecycled) {
        Surface(
            modifier = modifier.size(size),
            shape = RoundedCornerShape(cornerRadius),
            color = MaterialTheme.colorScheme.surfaceContainerHigh,
            border = BorderStroke(0.5.dp, MaterialTheme.colorScheme.outlineVariant),
        ) {
            Image(
                bitmap = image.asImageBitmap(),
                contentDescription = null,
                contentScale = ContentScale.Crop,
                modifier = Modifier.fillMaxSize(),
            )
        }
    } else {
        GeometricFeedIcon(
            seed = resolvedSeed,
            size = size,
            cornerRadius = cornerRadius,
            modifier = modifier,
        )
    }
}

@Composable
private fun GeometricFeedIcon(
    seed: String,
    size: Dp,
    cornerRadius: Dp,
    modifier: Modifier = Modifier,
) {
    val extended = LocalExtendedColors.current
    val mark = geometricMarkForSeed(seed, extended.feedPalette)
    val ink = extended.feedInk
    val borderColor = MaterialTheme.colorScheme.outlineVariant
    Surface(
        modifier = modifier.size(size),
        shape = RoundedCornerShape(cornerRadius),
        color = mark.color,
        border = BorderStroke(0.5.dp, borderColor),
    ) {
        Canvas(modifier = Modifier.fillMaxSize().clip(RoundedCornerShape(cornerRadius))) {
            val s = this.size.minDimension
            val ox = s * 0.16f
            val oy = s * 0.16f
            val w = s * 0.68f
            val h = s * 0.68f
            when (mark.variant) {
                0 -> {
                    drawCircle(ink, radius = w * 0.34f, center = Offset(ox + w * 0.58f, oy + h * 0.40f))
                    drawCircle(ink, radius = w * 0.14f, center = Offset(ox + w * 0.20f, oy + h * 0.78f))
                }
                1 -> {
                    val path = Path().apply {
                        moveTo(ox + w * 0.12f, oy + h * 0.94f)
                        lineTo(ox + w * 0.52f, oy + h * 0.18f)
                        lineTo(ox + w * 0.92f, oy + h * 0.94f)
                        close()
                    }
                    drawPath(path, ink)
                    drawCircle(ink, radius = w * 0.14f, center = Offset(ox + w * 0.84f, oy + h * 0.16f))
                }
                2 -> {
                    val path = Path().apply {
                        fillType = PathFillType.EvenOdd
                        addOval(
                            androidx.compose.ui.geometry.Rect(
                                left = ox + w * 0.10f,
                                top = oy + h * 0.10f,
                                right = ox + w * 0.90f,
                                bottom = oy + h * 0.90f,
                            ),
                        )
                        addOval(
                            androidx.compose.ui.geometry.Rect(
                                left = ox + w * 0.33f,
                                top = oy + h * 0.33f,
                                right = ox + w * 0.67f,
                                bottom = oy + h * 0.67f,
                            ),
                        )
                    }
                    drawPath(path, ink)
                }
                3 -> {
                    val path = Path().apply {
                        moveTo(ox + w * 0.56f, oy + h * 0.06f)
                        lineTo(ox + w * 0.96f, oy + h * 0.50f)
                        lineTo(ox + w * 0.56f, oy + h * 0.94f)
                        lineTo(ox + w * 0.16f, oy + h * 0.50f)
                        close()
                    }
                    drawPath(path, ink)
                }
                else -> {
                    drawCircle(ink, radius = w * 0.34f, center = Offset(ox + w * 0.38f, oy + h * 0.46f))
                    drawCircle(ink, radius = w * 0.20f, center = Offset(ox + w * 0.76f, oy + h * 0.70f))
                }
            }
        }
    }
}

/**
 * Trailing 72dp rounded article thumbnail, falling back to the owning feed's
 * icon centered on a neutral container when the article has no image or fails to load.
 */
@Composable
fun ArticleThumbnail(
    heroImageUrl: String,
    feedAvatarUrl: String,
    feedSeed: String,
    feedTitle: String,
    modifier: Modifier = Modifier,
    size: Dp = 72.dp,
) {
    val bitmap by rememberNetworkBitmap(heroImageUrl, maxDimensionPx = THUMBNAIL_MAX_IMAGE_DIMENSION_PX)
    Surface(
        modifier = modifier.size(size),
        shape = RoundedCornerShape(12.dp),
        color = MaterialTheme.colorScheme.surfaceContainerHigh,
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
                FeedIcon(
                    avatarUrl = feedAvatarUrl,
                    seed = feedSeed,
                    title = feedTitle,
                    size = 28.dp,
                )
            }
        }
    }
}
