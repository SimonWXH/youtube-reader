package com.simon.youtubereader.ui.rss

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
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
import androidx.compose.ui.input.pointer.positionChanged
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.simon.youtubereader.ui.LocalReduceMotion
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

/** A resolved right-rail touch target: a highlight when nearby, otherwise a scroll fraction. */
data class RightRailTarget(
    val key: String,
    val fraction: Float,
    val highlight: HighlightTick?,
    val label: String,
)

internal object ReadingTickMath {
    const val DEFAULT_TICK_COUNT = 9
    const val RAIL_TRACK_INSET_FRACTION = 0.06f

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

    fun activeOutlineIndex(outline: List<OutlineTick>, fraction: Float): Int {
        if (outline.isEmpty()) return -1
        var best = 0
        for (i in outline.indices) {
            if (outline[i].fraction <= fraction + 0.02f) best = i
        }
        return best
    }

    fun nearestOutlineIndex(outline: List<OutlineTick>, fraction: Float): Int {
        if (outline.isEmpty()) return -1
        var best = 0
        var bestDelta = abs(outline[0].fraction - fraction)
        for (i in 1 until outline.size) {
            val delta = abs(outline[i].fraction - fraction)
            if (delta < bestDelta) {
                best = i
                bestDelta = delta
            }
        }
        return best
    }

    fun rightTarget(highlightTicks: List<HighlightTick>, fraction: Float): RightRailTarget {
        val frac = fraction.coerceIn(0f, 1f)
        val nearest = nearestHighlight(highlightTicks, frac)
        if (nearest != null) {
            val pct = (nearest.fraction * 100f).roundToInt()
            val quote = nearest.quote.trim().replace(Regex("\\s+"), " ")
            val short = if (quote.length > 14) quote.take(14) + "…" else quote
            val label = if (short.isBlank()) "$pct%" else "$short · $pct%"
            return RightRailTarget("hl:${nearest.id}", nearest.fraction, nearest, label)
        }
        val pct = (frac * 100f).roundToInt()
        return RightRailTarget("f:$pct", frac, null, "$pct%")
    }
}

internal const val TICK_RAIL_AUTO_HIDE_MS = 1500L
internal const val TICK_RAIL_TIP_HOLD_MS = 1600L

/**
 * Visibility of both tick rails: hidden after the article loads, shown while
 * the reader scrolls or touches a rail, and hidden again after scrolling and
 * the preview bubble go idle.
 */
internal class TickRailVisibility {
    var visible by mutableStateOf(false)
        private set

    fun onScrollStarted() {
        visible = true
    }

    fun onInteraction() {
        visible = true
    }

    fun onIdle() {
        visible = false
    }
}

/**
 * Dual thumb-zone tick rails:
 * - Left rail: fixed 9-tick progress scale with saved highlights.
 * - Right rail: adaptive outline ticks for real H2 headings at document positions.
 * Both stay hidden by default, appear while scrolling, and auto-hide after scrolling stops.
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
    forceVisible: Boolean = false,
) {
    val visibility = remember { TickRailVisibility() }
    val reduceMotion = LocalReduceMotion.current
    var touched by remember { mutableStateOf(false) }
    var touchTick by remember { mutableIntStateOf(0) }
    var tipText by remember { mutableStateOf("") }
    var tipOnRight by remember { mutableStateOf(false) }
    var previewOutlineIndex by remember { mutableIntStateOf(-1) }
    var armedOutlineIndex by remember { mutableIntStateOf(-1) }
    var armedProgressKey by remember { mutableStateOf("") }

    // Prototype briefly reveals both rails on open (2200ms) so users discover them.
    LaunchedEffect(Unit) {
        if (!reduceMotion) {
            visibility.onInteraction()
            delay(2200L)
            if (!isScrolling && !touched) visibility.onIdle()
        }
    }

    LaunchedEffect(isScrolling, touched) {
        if (isScrolling) {
            visibility.onScrollStarted()
        } else if (touched) {
            visibility.onInteraction()
        } else if (visibility.visible) {
            delay(TICK_RAIL_AUTO_HIDE_MS)
            visibility.onIdle()
            tipText = ""
            previewOutlineIndex = -1
            armedOutlineIndex = -1
            armedProgressKey = ""
        }
    }

    LaunchedEffect(touched, touchTick) {
        if (touched) {
            delay(TICK_RAIL_TIP_HOLD_MS)
            touched = false
            tipText = ""
            previewOutlineIndex = -1
            armedOutlineIndex = -1
            armedProgressKey = ""
        }
    }

    fun markTouched(onRight: Boolean) {
        touched = true
        touchTick++
        tipOnRight = onRight
        visibility.onInteraction()
    }

    fun previewOutline(idx: Int) {
        val tick = outlineTicks.getOrNull(idx) ?: return
        previewOutlineIndex = idx
        markTouched(true)
        tipText = tick.label.ifBlank { "${(tick.fraction * 100f).roundToInt()}%" }
    }

    fun jumpOutline(idx: Int) {
        val tick = outlineTicks.getOrNull(idx) ?: return
        if (tick.block >= 0) onJumpToBlock(tick.block, null) else onJumpToFraction(tick.fraction)
    }

    fun previewProgress(target: RightRailTarget) {
        markTouched(false)
        tipText = target.label
    }

    fun commitProgress(target: RightRailTarget) {
        val highlight = target.highlight
        if (highlight != null) onJumpToBlock(highlight.block, highlight.id) else onJumpToFraction(target.fraction)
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

    val effects = MaterialTheme.motionScheme.fastEffectsSpec<Float>()
    val activeOutlineIndex = ReadingTickMath.activeOutlineIndex(outlineTicks, scrollFraction)
    val progressCount = ReadingTickMath.DEFAULT_TICK_COUNT
    val activeProgressIndex = ReadingTickMath.activeTickIndex(scrollFraction, progressCount)

    // Left rail (thumb zone): 9-tick progress scale + saved highlight marks.
    AnimatedVisibility(
        visible = visibility.visible || forceVisible,
        enter = fadeIn(effects) + scaleIn(initialScale = 0.94f),
        exit = fadeOut(effects) + scaleOut(targetScale = 0.94f),
        modifier = modifier
            .align(Alignment.BottomStart)
            .padding(start = 5.dp, bottom = 200.dp),
    ) {
        Box(
            modifier = Modifier
                .width(28.dp)
                .height(210.dp)
                .semantics { contentDescription = leftLabel }
                .pointerInput(highlightTicks) {
                    awaitEachGesture {
                        val down = awaitFirstDown(requireUnconsumed = false)
                        val height = size.height.toFloat()
                        fun targetAt(y: Float): RightRailTarget {
                            val frac = ReadingTickMath.fractionForY(
                                y, height, height * ReadingTickMath.RAIL_TRACK_INSET_FRACTION,
                            )
                            return ReadingTickMath.rightTarget(highlightTicks, frac)
                        }
                        previewProgress(targetAt(down.position.y))
                        var dragged = false
                        var lastY = down.position.y
                        while (true) {
                            val event = awaitPointerEvent()
                            val change = event.changes.firstOrNull { it.id == down.id } ?: break
                            if (change.positionChanged()) {
                                lastY = change.position.y
                                if (!dragged && abs(lastY - down.position.y) > viewConfiguration.touchSlop) {
                                    dragged = true
                                    armedProgressKey = ""
                                }
                                previewProgress(targetAt(lastY))
                                if (dragged) change.consume()
                            }
                            if (!change.pressed) {
                                val target = targetAt(lastY)
                                if (dragged) {
                                    commitProgress(target)
                                } else if (armedProgressKey == target.key) {
                                    commitProgress(target)
                                    armedProgressKey = ""
                                } else {
                                    armedProgressKey = target.key
                                }
                                break
                            }
                        }
                    }
                },
        ) {
            Canvas(modifier = Modifier.fillMaxSize()) {
                val inset = size.height * ReadingTickMath.RAIL_TRACK_INSET_FRACTION
                val trackH = (size.height - 2f * inset).coerceAtLeast(1f)
                val step = if (progressCount > 1) trackH / (progressCount - 1) else 0f
                for (i in 0 until progressCount) {
                    val isCurrent = i == activeProgressIndex
                    val w = if (isCurrent) 14.dp.toPx() else 7.dp.toPx()
                    val h = if (isCurrent) 3.dp.toPx() else 2.dp.toPx()
                    val y = inset + i * step - h / 2f
                    drawRoundRect(
                        color = if (isCurrent) activeTickColor else regularTickColor,
                        topLeft = Offset(0f, y),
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
                        topLeft = Offset(0f, y),
                        size = Size(w, h),
                        cornerRadius = CornerRadius(h / 2f, h / 2f),
                    )
                }
            }
        }
    }

    // Right rail (thumb zone): adaptive H2 outline headings.
    if (outlineTicks.isNotEmpty()) {
        AnimatedVisibility(
            visible = visibility.visible || forceVisible,
            enter = fadeIn(effects) + scaleIn(initialScale = 0.94f),
            exit = fadeOut(effects) + scaleOut(targetScale = 0.94f),
            modifier = modifier
                .align(Alignment.BottomEnd)
                .padding(end = 5.dp, bottom = 200.dp),
        ) {
            Box(
                modifier = Modifier
                    .width(28.dp)
                    .height(210.dp)
                    .semantics { contentDescription = rightLabel }
                    .pointerInput(outlineTicks) {
                        awaitEachGesture {
                            val down = awaitFirstDown(requireUnconsumed = false)
                            val height = size.height.toFloat()
                            fun indexAt(y: Float): Int {
                                val frac = ReadingTickMath.fractionForY(
                                    y, height, height * ReadingTickMath.RAIL_TRACK_INSET_FRACTION,
                                )
                                return ReadingTickMath.nearestOutlineIndex(outlineTicks, frac)
                            }
                            previewOutline(indexAt(down.position.y))
                            var dragged = false
                            var lastY = down.position.y
                            while (true) {
                                val event = awaitPointerEvent()
                                val change = event.changes.firstOrNull { it.id == down.id } ?: break
                                if (change.positionChanged()) {
                                    lastY = change.position.y
                                    if (!dragged && abs(lastY - down.position.y) > viewConfiguration.touchSlop) {
                                        dragged = true
                                        armedOutlineIndex = -1
                                    }
                                    previewOutline(indexAt(lastY))
                                    if (dragged) change.consume()
                                }
                                if (!change.pressed) {
                                    val idx = indexAt(lastY)
                                    if (idx >= 0) {
                                        if (dragged) {
                                            jumpOutline(idx)
                                        } else if (armedOutlineIndex == idx) {
                                            jumpOutline(idx)
                                            armedOutlineIndex = -1
                                        } else {
                                            armedOutlineIndex = idx
                                        }
                                    }
                                    break
                                }
                            }
                        }
                    },
            ) {
                Canvas(modifier = Modifier.fillMaxSize()) {
                    val inset = size.height * ReadingTickMath.RAIL_TRACK_INSET_FRACTION
                    val trackH = (size.height - 2f * inset).coerceAtLeast(1f)
                    outlineTicks.forEachIndexed { i, tick ->
                        val lit = i == activeOutlineIndex || (touched && tipOnRight && i == previewOutlineIndex)
                        val w = if (lit) 16.dp.toPx() else 9.dp.toPx()
                        val h = if (lit) 3.dp.toPx() else 2.dp.toPx()
                        val y = (inset + tick.fraction.coerceIn(0f, 1f) * trackH - h / 2f)
                            .coerceIn(0f, size.height - h)
                        drawRoundRect(
                            color = if (lit) activeTickColor else regularTickColor,
                            topLeft = Offset(size.width - w, y),
                            size = Size(w, h),
                            cornerRadius = CornerRadius(h / 2f, h / 2f),
                        )
                    }
                }
            }
        }
    }

    AnimatedVisibility(
        visible = (visibility.visible || forceVisible) && touched && tipText.isNotBlank(),
        enter = fadeIn(effects),
        exit = fadeOut(effects),
        modifier = Modifier
            .align(if (tipOnRight) Alignment.BottomEnd else Alignment.BottomStart)
            .padding(
                start = if (tipOnRight) 0.dp else 36.dp,
                end = if (tipOnRight) 36.dp else 0.dp,
                bottom = 292.dp,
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
