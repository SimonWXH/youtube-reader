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

        // Hill/sun + video play frame + coral curve matching design prototype.
        circle(98f, 44f, 18f, pal.yellow.copy(alpha = 0.85f))

        val backHill = Path().apply {
            moveTo(x(26f), y(114f))
            quadraticTo(x(84f), y(62f), x(156f), y(98f))
            quadraticTo(x(222f), y(70f), x(294f), y(114f))
            close()
        }
        drawPath(path = backHill, color = pal.green.copy(alpha = 0.55f))

        val frontHill = Path().apply {
            moveTo(x(18f), y(118f))
            quadraticTo(x(102f), y(86f), x(174f), y(108f))
            quadraticTo(x(236f), y(88f), x(302f), y(118f))
            close()
        }
        drawPath(path = frontHill, color = pal.blue.copy(alpha = 0.35f))

        val frameTopLeft = Offset(x(118f), y(34f))
        val frameSize = Size(84f * sx, 56f * sy)
        val frameRadius = CornerRadius(12f * s)
        drawRoundRect(color = pal.surface, topLeft = frameTopLeft, size = frameSize, cornerRadius = frameRadius)
        drawRoundRect(
            color = pal.ink,
            topLeft = frameTopLeft,
            size = frameSize,
            cornerRadius = frameRadius,
            style = Stroke(width = 2.5f * s),
        )
        val playTriangle = Path().apply {
            moveTo(x(153f), y(50f))
            lineTo(x(171f), y(62f))
            lineTo(x(153f), y(74f))
            close()
        }
        drawPath(path = playTriangle, color = pal.coral)

        strokePath(2.2f, pal.coral.copy(alpha = 0.7f)) {
            moveTo(x(208f), y(44f))
            quadraticTo(x(242f), y(24f), x(268f), y(42f))
        }
        circle(272f, 44f, 4.5f, pal.coral)
        circle(56f, 92f, 5f, pal.green.copy(alpha = 0.85f))
        circle(244f, 76f, 3.5f, pal.yellow.copy(alpha = 0.9f))

        strokePath(2f, pal.border) {
            moveTo(x(28f), y(118f))
            lineTo(x(292f), y(118f))
        }
    }
}
