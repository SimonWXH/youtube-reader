package com.simon.youtubereader.ui.videos

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Warning
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import com.simon.youtubereader.R
import com.simon.youtubereader.ui.LocalExtendedColors

/** State of one channel's history loading as the video page renders it. */
data class ChannelHistoryUi(
    val started: Boolean = false,
    val complete: Boolean = false,
    val loading: Boolean = false,
    val error: String? = null,
)

/**
 * Empty state for a channel whose recent refresh window holds no videos: the
 * playful illustration card confirmed for phase one. Once the reader loads the
 * channel's earliest page the copy changes and the action disappears, matching
 * the macOS channel empty pane. [history.error] stays readable above the action.
 */
@Composable
fun QuietChannelEmpty(
    history: ChannelHistoryUi,
    onLoad: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val quiet = LocalExtendedColors.current.quietArt
    val title = stringResource(R.string.empty_channel_history_title)
    val body = stringResource(
        if (history.complete) R.string.empty_channel_history_body_done else R.string.empty_channel_history_body,
    )
    val cardShape = RoundedCornerShape(26.dp)
    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 24.dp, vertical = 22.dp),
        verticalArrangement = Arrangement.Center,
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        item {
            Column(
                modifier = Modifier
                    .widthIn(max = 320.dp)
                    .fillMaxWidth()
                    .clip(cardShape)
                    .background(quiet.card)
                    .border(BorderStroke(1.dp, quiet.border), cardShape)
                    .padding(start = 20.dp, end = 20.dp, top = 20.dp, bottom = 22.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                QuietChannelArt(Modifier.fillMaxWidth().height(122.dp))
                Spacer(Modifier.height(12.dp))
                Text(
                    text = title,
                    style = MaterialTheme.typography.titleMedium,
                    color = MaterialTheme.colorScheme.onSurface,
                    textAlign = TextAlign.Center,
                )
                Spacer(Modifier.height(6.dp))
                Text(
                    text = body,
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    textAlign = TextAlign.Center,
                )
                history.error?.let { note ->
                    Spacer(Modifier.height(12.dp))
                    HistoryErrorNote(note)
                }
                if (!history.complete) {
                    Spacer(Modifier.height(18.dp))
                    FilledTonalButton(
                        onClick = onLoad,
                        enabled = !history.loading,
                        shape = CircleShape,
                        contentPadding = PaddingValues(horizontal = 24.dp, vertical = 12.dp),
                        modifier = Modifier.heightIn(min = 48.dp),
                    ) {
                        if (history.loading) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(18.dp),
                                strokeWidth = 2.dp,
                                color = LocalContentColor.current,
                            )
                            Spacer(Modifier.width(8.dp))
                        }
                        Text(
                            stringResource(
                                when {
                                    history.loading -> R.string.history_loading
                                    history.started -> R.string.action_load_more_history
                                    else -> R.string.action_load_history
                                },
                            ),
                        )
                    }
                }
            }
        }
    }
}

/**
 * History control under the last card of a channel grid whose recent window
 * has videos: a quiet outlined button naming one page of 50 uploads and its
 * two quota units, a disabled loading face, or the muted line that says the
 * earliest video is loaded. A failure stays readable above the button.
 */
@Composable
fun ChannelHistoryControl(
    history: ChannelHistoryUi,
    onLoad: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier.fillMaxWidth(),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        history.error?.let { note -> HistoryErrorNote(note) }
        when {
            history.loading -> OutlinedButton(
                onClick = {},
                enabled = false,
                shape = CircleShape,
                contentPadding = PaddingValues(horizontal = 20.dp, vertical = 10.dp),
                modifier = Modifier.heightIn(min = 48.dp),
            ) {
                CircularProgressIndicator(
                    modifier = Modifier.size(18.dp),
                    strokeWidth = 2.dp,
                    color = LocalContentColor.current,
                )
                Spacer(Modifier.width(8.dp))
                Text(stringResource(R.string.history_loading))
            }
            history.complete -> Text(
                text = stringResource(R.string.history_loaded),
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.7f),
                modifier = Modifier.padding(vertical = 14.dp),
            )
            else -> OutlinedButton(
                onClick = onLoad,
                shape = CircleShape,
                contentPadding = PaddingValues(horizontal = 20.dp, vertical = 10.dp),
                modifier = Modifier.heightIn(min = 48.dp),
            ) {
                Text(stringResource(R.string.action_load_more_history))
            }
        }
        if (!history.complete && !history.loading) {
            Text(
                text = stringResource(R.string.history_hint),
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                textAlign = TextAlign.Center,
            )
        }
    }
}

@Composable
private fun HistoryErrorNote(note: String) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(MaterialTheme.colorScheme.surfaceContainerLow)
            .padding(horizontal = 10.dp, vertical = 8.dp),
        horizontalArrangement = Arrangement.Center,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(
            Icons.Outlined.Warning,
            contentDescription = null,
            tint = MaterialTheme.colorScheme.error,
            modifier = Modifier.size(18.dp),
        )
        Spacer(Modifier.width(6.dp))
        Text(
            text = note,
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.error,
            textAlign = TextAlign.Center,
            maxLines = 3,
        )
    }
}

/**
 * Port of the macOS `drawQuietChannelArt` illustration (320 × 140 design box,
 * scaled to the available size): confetti circles, an antenna with a coral
 * dot, a rounded face with eyes and a smile, raised arms, and a rest bar.
 */
@Composable
private fun QuietChannelArt(modifier: Modifier = Modifier) {
    val pal = LocalExtendedColors.current.quietArt
    Canvas(modifier = modifier) {
        val sx = size.width / 320f
        val sy = size.height / 140f
        val s = (sx + sy) / 2f
        fun x(v: Float): Float = v * sx
        fun y(v: Float): Float = v * sy
        fun circle(cx: Float, cy: Float, radius: Float, color: Color) {
            drawCircle(color = color, radius = radius * s, center = Offset(x(cx), y(cy)))
        }
        fun strokePath(width: Float, color: Color, build: Path.() -> Unit) {
            val path = Path().apply(build)
            drawPath(
                path = path,
                color = color,
                style = Stroke(width = width * s, cap = StrokeCap.Round, join = StrokeJoin.Round),
            )
        }

        // Soft confetti behind the character.
        circle(66f, 62f, 34f, pal.yellow.copy(alpha = 0.55f))
        circle(268f, 42f, 18f, pal.green.copy(alpha = 0.7f))
        circle(288f, 106f, 8f, pal.coral.copy(alpha = 0.85f))
        circle(46f, 108f, 6f, pal.blue.copy(alpha = 0.9f))

        // Antenna above the head, with a coral dot.
        strokePath(3f, pal.ink) {
            moveTo(x(150f), y(42f))
            lineTo(x(160f), y(30f))
            lineTo(x(170f), y(42f))
        }
        circle(160f, 28f, 5f, pal.deep)

        // Face: a rounded rectangle with a surface fill and ink outline.
        val faceTopLeft = Offset(x(124f), y(42f))
        val faceSize = Size(72f * sx, 56f * sy)
        val faceRadius = CornerRadius(14f * s)
        drawRoundRect(color = pal.surface, topLeft = faceTopLeft, size = faceSize, cornerRadius = faceRadius)
        drawRoundRect(
            color = pal.ink,
            topLeft = faceTopLeft,
            size = faceSize,
            cornerRadius = faceRadius,
            style = Stroke(width = 3f * s),
        )
        // Eyes, a small smile, and the frame's restful marks.
        circle(144f, 66f, 4.2f, pal.ink)
        circle(176f, 66f, 4.2f, pal.ink)
        strokePath(3f, pal.ink) {
            moveTo(x(150f), y(78f))
            quadraticTo(x(160f), y(88f), x(170f), y(78f))
        }
        // Short side strokes and the little feet.
        strokePath(3f, pal.ink) {
            moveTo(x(106f), y(74f))
            lineTo(x(120f), y(68f))
        }
        strokePath(3f, pal.ink) {
            moveTo(x(200f), y(68f))
            lineTo(x(214f), y(74f))
        }
        strokePath(2.5f, pal.ink) {
            moveTo(x(114f), y(42f))
            lineTo(x(106f), y(32f))
        }
        strokePath(2.5f, pal.ink) {
            moveTo(x(206f), y(42f))
            lineTo(x(214f), y(32f))
        }
        // A sleepy closed mark under the face, echoing a resting upload window.
        drawRoundRect(
            color = pal.ink.copy(alpha = 0.9f),
            topLeft = Offset(x(150f), y(102f)),
            size = Size(20f * sx, 7f * sy),
            cornerRadius = CornerRadius(3.5f * s),
        )
        // Ground shadow dots.
        circle(122f, 126f, 2.5f, pal.soft.copy(alpha = 0.5f))
        circle(198f, 126f, 2.5f, pal.soft.copy(alpha = 0.5f))
    }
}
