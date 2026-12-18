package com.simon.youtubereader.ui.rss

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.ExperimentalMaterial3ExpressiveApi
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import kotlin.math.abs
import kotlin.math.roundToInt

/** One outline mark on the left rail, mapped to a block or progress fraction. */
data class OutlineTick(
    val label: String,
    val fraction: Float,
    val block: Int = -1,
)

/** One highlight mark on the right rail, mapped to its document position. */
data class HighlightTick(
    val id: String,
    val block: Int,
    val fraction: Float,
    val quote: String,
)

internal object ReadingTickMath {
    const val DEFAULT_TICK_COUNT = 9

    fun activeTickIndex(fraction: Float, count: Int): Int {
        if (count <= 1) return 0
        return (fraction.coerceIn(0f, 1f) * (count - 1)).roundToInt().coerceIn(0, count - 1)
    }

    fun fractionForY(y: Float, height: Float, insetPx: Float): Float {
        if (height <= 2f * insetPx) return 0f
        val usable = height - 2f * insetPx
        return ((y - insetPx) / usable).coerceIn(0f, 1f)
    }

    fun tickIndexForY(y: Float, height: Float, insetPx: Float, count: Int): Int {
        if (count <= 1) return 0
        val frac = fractionForY(y, height, insetPx)
        return (frac * (count - 1)).roundToInt().coerceIn(0, count - 1)
    }

    fun nearestHighlight(
        highlights: List<HighlightTick>,
        fraction: Float,
        tolerance: Float = 0.08f,
    ): HighlightTick? {
        if (highlights.isEmpty()) return null
        val best = highlights.minByOrNull { abs(it.fraction - fraction) } ?: return null
        return if (abs(best.fraction - fraction) <= tolerance) best else null
    }
}

/**
 * Dual centered tick progress rails with three-state interaction:
 * 1) Hidden with [AnimatedVisibility] while actively scrolling.
 * 2) Settled in an unobtrusive light gray once scrolling stops.
 * 3) Transitions to normal default/accent color when touched or tapped, without
 *    claiming system edge-back gesture exclusion.
 */
@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
fun BoxScope.ReadingTickRails(
    scrollFraction: Float,
    isScrolling: Boolean,
    outlineTicks: List<OutlineTick>,
    highlightTicks: List<HighlightTick>,
    onJumpToFraction: (Float) -> Unit,
    onJumpToBlock: (Int, String?) -> Unit,
    leftLabel: String,
    rightLabel: String,
    modifier: Modifier = Modifier,
) {
    var scrollStoppedVisible by remember { mutableStateOf(true) }
    var touched by remember { mutableStateOf(false) }
    var touchReleaseTick by remember { mutableIntStateOf(0) }
    var tipText by remember { mutableStateOf("") }
    var tipOnRight by remember { mutableStateOf(true) }

    LaunchedEffect(isScrolling) {
        if (isScrolling) {
            scrollStoppedVisible = false
            touched = false
        } else {
            delay(320L)
            scrollStoppedVisible = true
        }
    }

    LaunchedEffect(touched, touchReleaseTick) {
        if (touched) {
            delay(1600L)
            touched = false
            tipText = ""
        }
    }

    val dark = isSystemInDarkTheme()
    val highlightMarkBase = if (dark) Color(0xFFFFE14D) else Color(0xFFF2B705)

    val regularTickColor by animateColorAsState(
        targetValue = if (touched) {
            MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.85f)
        } else {
            MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.24f)
        },
        animationSpec = MaterialTheme.motionScheme.fastEffectsSpec(),
        label = "tick-regular-color",
    )
    val activeTickColor by animateColorAsState(
        targetValue = if (touched) {
            MaterialTheme.colorScheme.primary
        } else {
            MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.45f)
        },
        animationSpec = MaterialTheme.motionScheme.fastEffectsSpec(),
        label = "tick-active-color",
    )
    val highlightTickColor by animateColorAsState(
        targetValue = if (touched) {
            highlightMarkBase
        } else {
            highlightMarkBase.copy(alpha = 0.58f)
        },
        animationSpec = MaterialTheme.motionScheme.fastEffectsSpec(),
        label = "tick-highlight-color",
    )

    val visible = !isScrolling && scrollStoppedVisible
    val effects = MaterialTheme.motionScheme.fastEffectsSpec<Float>()

    val leftCount = if (outlineTicks.isNotEmpty()) {
        outlineTicks.size.coerceIn(3, 15)
    } else {
        ReadingTickMath.DEFAULT_TICK_COUNT
    }
    val activeOutlineIndex = if (outlineTicks.isNotEmpty()) {
        var best = 0
        for (i in outlineTicks.indices) {
            if (outlineTicks[i].fraction <= scrollFraction + 0.02f) best = i
        }
        ((best.toFloat() / (outlineTicks.size - 1).coerceAtLeast(1)) * (leftCount - 1))
            .roundToInt().coerceIn(0, leftCount - 1)
    } else {
        ReadingTickMath.activeTickIndex(scrollFraction, leftCount)
    }
    val rightCount = ReadingTickMath.DEFAULT_TICK_COUNT
    val activeRightIndex = ReadingTickMath.activeTickIndex(scrollFraction, rightCount)

    fun handleLeftInteraction(y: Float, height: Float) {
        touched = true
        touchReleaseTick++
        tipOnRight = false
        val inset = height * 0.06f
        if (outlineTicks.isNotEmpty()) {
            val tickIdx = ReadingTickMath.tickIndexForY(y, height, inset, leftCount)
            val outlineIdx = if (leftCount <= 1) 0 else {
                ((tickIdx.toFloat() / (leftCount - 1)) * (outlineTicks.size - 1))
                    .roundToInt().coerceIn(0, outlineTicks.lastIndex)
            }
            val entry = outlineTicks[outlineIdx]
            tipText = entry.label
            if (entry.block >= 0) {
                onJumpToBlock(entry.block, null)
            } else {
                onJumpToFraction(entry.fraction)
            }
        } else {
            val frac = ReadingTickMath.fractionForY(y, height, inset)
            tipText = "${(frac * 100f).roundToInt()}%"
            onJumpToFraction(frac)
        }
    }

    fun handleRightInteraction(y: Float, height: Float) {
        touched = true
        touchReleaseTick++
        tipOnRight = true
        val inset = height * 0.06f
        val frac = ReadingTickMath.fractionForY(y, height, inset)
        val nearestHl = ReadingTickMath.nearestHighlight(highlightTicks, frac)
        if (nearestHl != null) {
            val pct = (nearestHl.fraction * 100f).roundToInt()
            tipText = "${nearestHl.quote.take(14)}${if (nearestHl.quote.length > 14) "…" else ""} · $pct%"
            onJumpToBlock(nearestHl.block, nearestHl.id)
        } else {
            tipText = "${(frac * 100f).roundToInt()}%"
            onJumpToFraction(frac)
        }
    }

    AnimatedVisibility(
        visible = visible,
        enter = fadeIn(effects) + scaleIn(initialScale = 0.94f),
        exit = fadeOut(effects) + scaleOut(targetScale = 0.94f),
        modifier = modifier
            .align(Alignment.CenterStart)
            .padding(start = 6.dp),
    ) {
        Box(
            modifier = Modifier
                .width(24.dp)
                .height(196.dp)
                .semantics { contentDescription = leftLabel }
                .pointerInput(outlineTicks, leftCount) {
                    detectTapGestures(
                        onPress = { offset ->
                            handleLeftInteraction(offset.y, size.height.toFloat())
                            tryAwaitRelease()
                            touchReleaseTick++
                        },
                    )
                }
                .pointerInput(outlineTicks, leftCount) {
                    detectVerticalDragGestures(
                        onDragStart = { offset -> handleLeftInteraction(offset.y, size.height.toFloat()) },
                        onVerticalDrag = { change, _ ->
                            handleLeftInteraction(change.position.y, size.height.toFloat())
                        },
                        onDragEnd = { touchReleaseTick++ },
                    )
                },
        ) {
            Canvas(modifier = Modifier.fillMaxSize()) {
                val inset = size.height * 0.06f
                val trackH = (size.height - 2f * inset).coerceAtLeast(1f)
                val step = if (leftCount > 1) trackH / (leftCount - 1) else 0f
                for (i in 0 until leftCount) {
                    val isCurrent = i == activeOutlineIndex
                    val w = if (isCurrent) 15.dp.toPx() else 8.dp.toPx()
                    val h = if (isCurrent) 3.dp.toPx() else 2.dp.toPx()
                    val y = inset + i * step - h / 2f
                    drawRoundRect(
                        color = if (isCurrent) activeTickColor else regularTickColor,
                        topLeft = Offset(0f, y),
                        size = Size(w, h),
                        cornerRadius = CornerRadius(h / 2f, h / 2f),
                    )
                }
            }
        }
    }

    AnimatedVisibility(
        visible = visible,
        enter = fadeIn(effects) + scaleIn(initialScale = 0.94f),
        exit = fadeOut(effects) + scaleOut(targetScale = 0.94f),
        modifier = modifier
            .align(Alignment.CenterEnd)
            .padding(end = 6.dp),
    ) {
        Box(
            modifier = Modifier
                .width(24.dp)
                .height(196.dp)
                .semantics { contentDescription = rightLabel }
                .pointerInput(highlightTicks) {
                    detectTapGestures(
                        onPress = { offset ->
                            handleRightInteraction(offset.y, size.height.toFloat())
                            tryAwaitRelease()
                            touchReleaseTick++
                        },
                    )
                }
                .pointerInput(highlightTicks) {
                    detectVerticalDragGestures(
                        onDragStart = { offset -> handleRightInteraction(offset.y, size.height.toFloat()) },
                        onVerticalDrag = { change, _ ->
                            handleRightInteraction(change.position.y, size.height.toFloat())
                        },
                        onDragEnd = { touchReleaseTick++ },
                    )
                },
        ) {
            Canvas(modifier = Modifier.fillMaxSize()) {
                val inset = size.height * 0.06f
                val trackH = (size.height - 2f * inset).coerceAtLeast(1f)
                val step = if (rightCount > 1) trackH / (rightCount - 1) else 0f
                for (i in 0 until rightCount) {
                    val isCurrent = i == activeRightIndex
                    val w = if (isCurrent) 15.dp.toPx() else 8.dp.toPx()
                    val h = if (isCurrent) 3.dp.toPx() else 2.dp.toPx()
                    val y = inset + i * step - h / 2f
                    drawRoundRect(
                        color = if (isCurrent) activeTickColor else regularTickColor,
                        topLeft = Offset(size.width - w, y),
                        size = Size(w, h),
                        cornerRadius = CornerRadius(h / 2f, h / 2f),
                    )
                }
                for (hl in highlightTicks) {
                    val w = 13.dp.toPx()
                    val h = 3.dp.toPx()
                    val y = (inset + hl.fraction.coerceIn(0f, 1f) * trackH - h / 2f)
                        .coerceIn(0f, size.height - h)
                    drawRoundRect(
                        color = highlightTickColor,
                        topLeft = Offset(size.width - w, y),
                        size = Size(w, h),
                        cornerRadius = CornerRadius(h / 2f, h / 2f),
                    )
                }
            }
        }
    }

    AnimatedVisibility(
        visible = visible && touched && tipText.isNotBlank(),
        enter = fadeIn(effects),
        exit = fadeOut(effects),
        modifier = Modifier
            .align(if (tipOnRight) Alignment.CenterEnd else Alignment.CenterStart)
            .padding(
                start = if (tipOnRight) 0.dp else 34.dp,
                end = if (tipOnRight) 34.dp else 0.dp,
            ),
    ) {
        Surface(
            shape = CircleShape,
            color = MaterialTheme.colorScheme.surfaceContainerHigh,
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.4f)),
            shadowElevation = 4.dp,
        ) {
            Row(
                modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                Text(
                    text = tipText,
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontWeight = FontWeight.SemiBold,
                        fontFeatureSettings = "tnum",
                    ),
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}
