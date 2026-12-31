package com.simon.youtubereader.ui

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedContentScope
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.AnimatedVisibilityScope
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.CubicBezierEasing
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.keyframes
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.waitForUpOrCancellation
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.runtime.withFrameNanos
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.snapshotFlow
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.snap
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.hapticfeedback.HapticFeedback
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalHapticFeedback
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collect
import kotlinx.coroutines.launch

/**
 * Material 3 Expressive motion foundations shared by every screen.
 *
 * Specs come from [MaterialTheme.motionScheme] rather than fixed durations, so
 * gestures keep their velocity when interrupted and Compose snaps them when
 * the system's animation scale is zero (Reduce Motion) or when the user enables
 * the in-app Reduce Motion preference.
 */

/** Motion speed multiplier constants matching `--motion-scale` in folio-android-clean.html. */
const val FolioMotionScaleNormal = 1f
const val FolioMotionScaleSlow = 0.35f

/** Resolves a motion duration in ms with Reduce Motion and speed multiplier applied. */
fun folioScaledDurationMs(
    baseMs: Int,
    motionScale: Float = FolioMotionScaleNormal,
    reduceMotion: Boolean = false,
): Int {
    if (reduceMotion) return FolioReduceMotionFadeDurationMs
    if (motionScale <= 0f) return 0
    return (baseMs / motionScale).toInt().coerceAtLeast(1)
}

/** M3E cubic-bezier easing curves matching `--spring-*` and `--ease-*` in folio-android-clean.html. */
val FolioSpringSpatialEasing = CubicBezierEasing(0.22f, 1.24f, 0.36f, 1f)
val FolioSpringSoftEasing = CubicBezierEasing(0.2f, 1.08f, 0.32f, 1f)
val FolioEaseOutEasing = CubicBezierEasing(0.23f, 1f, 0.32f, 1f)
val FolioSpatialDecelEasing = CubicBezierEasing(0f, 0f, 0.2f, 1f)
val FolioDrawerEasing = CubicBezierEasing(0.32f, 0.72f, 0f, 1f)
val FolioEffectsFastEasing = CubicBezierEasing(0.2f, 0f, 0f, 1f)

/** M3 accelerated exit curve matching `--ease-exit` in folio-android-clean.html. */
val FolioAcceleratedExitEasing = CubicBezierEasing(0.3f, 0f, 1f, 1f)

/** Base motion durations matching `--dur-*` in folio-android-clean.html (ms). */
const val FolioPressDurationMs = 130
const val FolioMicroDurationMs = 160
const val FolioFastDurationMs = 200
const val FolioMedDurationMs = 280
const val FolioSheetInDurationMs = 360

/** Asymmetric exit duration for modal sheets (`--dur-sheet-out`). */
const val FolioSheetExitDurationMs = 160

/** Asymmetric enter duration for pushed pages (`--dur-page-in`). */
const val FolioPageInDurationMs = 320

/** Asymmetric exit duration for pushed pages (`--dur-page-out`). */
const val FolioPageExitDurationMs = 190

/** Quick cross-fade preserved when Reduce Motion is enabled. */
const val FolioReduceMotionFadeDurationMs = 90

/** Card entrance timing matching `.animate-in > *` in folio-android-clean.html. */
const val FolioCardShiftDurationMs = 280
const val FolioCardAlphaDurationMs = 210
const val FolioCardShiftDistanceDp = 10f

/** Reduce Motion card entrance: `detailFade 140ms` from opacity 0.35, no shift or stagger. */
const val FolioReduceMotionDetailFadeMs = 140
const val FolioReduceMotionCardStartAlpha = 0.35f

/** Per-card entrance delays from `.animate-in > *:nth-child(2..10)`. */
val FolioCardStaggerDelaysMs = intArrayOf(0, 28, 52, 74, 94, 112, 128, 142, 154, 166)

/** Resolves the entrance delay for a list index, scaling with the app motion speed. */
fun folioCardStaggerDelayMs(index: Int, motionScale: Float = FolioMotionScaleNormal): Int {
    val base = FolioCardStaggerDelaysMs[index.coerceIn(0, FolioCardStaggerDelaysMs.lastIndex)]
    if (motionScale <= 0f) return 0
    return (base / motionScale).toInt().coerceAtLeast(0)
}

/** Visual state of one staggered card at a point in the shared entrance clock. */
data class FolioStaggerVisual(val alpha: Float, val shiftDp: Float)

/**
 * Samples the card entrance from a single elapsed-time value. The shared clock
 * lets an already-composed workspace replay its entrance without recomposing
 * or remeasuring its cards.
 */
fun folioStaggerVisual(
    index: Int,
    elapsedMs: Float,
    reduceMotion: Boolean,
    motionScale: Float = FolioMotionScaleNormal,
): FolioStaggerVisual {
    if (reduceMotion) {
        val progress = (elapsedMs / FolioReduceMotionDetailFadeMs).coerceIn(0f, 1f)
        return FolioStaggerVisual(
            alpha = FolioReduceMotionCardStartAlpha + (1f - FolioReduceMotionCardStartAlpha) * progress,
            shiftDp = 0f,
        )
    }
    val delayMs = folioCardStaggerDelayMs(index, motionScale).toFloat()
    val activeMs = (elapsedMs - delayMs).coerceAtLeast(0f)
    val alpha = (activeMs / FolioCardAlphaDurationMs).coerceIn(0f, 1f)
    val shiftProgress = (activeMs / FolioCardShiftDurationMs).coerceIn(0f, 1f)
    val shiftDp = (1f - FolioSpatialDecelEasing.transform(shiftProgress)) * FolioCardShiftDistanceDp
    return FolioStaggerVisual(alpha = alpha, shiftDp = shiftDp)
}

/**
 * Drives every card entrance in one workspace from a single frame loop. Cards
 * only read [elapsedMs] inside their graphics-layer block, so replaying an
 * entrance invalidates layers without recomposing or remeasuring the list.
 */
@Stable
class FolioEntranceClock(initialElapsedMs: Float = SETTLED_MS) {
    var elapsedMs by mutableFloatStateOf(initialElapsedMs)
        private set

    private var job: Job? = null

    fun restart(scope: CoroutineScope, totalMs: Int) {
        job?.cancel()
        elapsedMs = 0f
        val total = totalMs.coerceAtLeast(1)
        job = scope.launch {
            val start = withFrameNanos { it }
            var elapsed = 0f
            while (elapsed < total) {
                withFrameNanos { now ->
                    elapsed = ((now - start) / 1_000_000f).coerceAtMost(total.toFloat())
                    elapsedMs = elapsed
                }
            }
            elapsedMs = SETTLED_MS
        }
    }

    companion object {
        const val SETTLED_MS = 10_000f
    }
}

val LocalFolioEntranceClock = staticCompositionLocalOf<FolioEntranceClock?> { null }

/** True for the workspace currently placed by the retained workspace host. */
val LocalWorkspaceActive = staticCompositionLocalOf { true }

/** Back handler that stays inert while its retained workspace is hidden. */
@Composable
fun WorkspaceBackHandler(enabled: Boolean, onBack: () -> Unit) {
    val active = LocalWorkspaceActive.current
    androidx.activity.compose.BackHandler(enabled = enabled && active, onBack = onBack)
}

/** Press-and-hold duration for irreversible action confirmation. */
const val FolioHoldToConfirmDurationMs = 1500

/** Duration for invalid-form horizontal shake feedback. */
const val FolioErrorShakeDurationMs = 320

/** Duration for list-item delete collapse transition. */
const val FolioCollapseDurationMs = 160

/** All 25 `@keyframes` primitives defined in `folio-android-clean.html`. */
enum class FolioKeyframe(val cssName: String, val baseDurationMs: Int) {
    M3_LINEAR_INDETERMINATE("m3LinearIndeterminate", 1150),
    SPIN("spin", 800),
    ICON_POP("iconPop", 240),
    BAR_GROW_X("barGrowX", 420),
    QUOTE_SWAP("quoteSwap", 260),
    COVER_TURN("coverTurn", 280),
    BAR_GROW_Y("barGrowY", 360),
    DETAIL_FADE("detailFade", 220),
    DOCK_ICON_BOUNCE("dockIconBounce", 340),
    DD_SCALE_IN("ddScaleIn", 200),
    DD_FADE_IN("ddFadeIn", 160),
    STREAM_SPATIAL("streamSpatial", 260),
    STREAM_ALPHA("streamAlpha", 180),
    AI_DOT_PULSE("aiDotPulse", 1200),
    TOK_FADE_IN("tokFadeIn", 160),
    CARET_BLINK("caretBlink", 900),
    AI_THINK_DOT("aiThinkDot", 1200),
    STREAM_LINE_Y("streamLineY", 220),
    CHECK_STROKE_DRAW("checkStrokeDraw", 280),
    ERR_SHAKE("errShake", FolioErrorShakeDurationMs),
    NUM_ROLL_UP("numRollUp", 200),
    NUM_ROLL_DOWN("numRollDown", 200),
    RING_CONFIRM("ringConfirm", 360),
    CARD_SHIFT("cardShift", 280),
    CARD_ALPHA("cardAlpha", 200),
}

/** Asymmetric exit tween for modal sheets. */
fun <T> folioSheetExitSpec(
    motionScale: Float = FolioMotionScaleNormal,
    reduceMotion: Boolean = false,
) = tween<T>(
    durationMillis = folioScaledDurationMs(FolioSheetExitDurationMs, motionScale, reduceMotion),
    easing = FolioAcceleratedExitEasing,
)

/** Asymmetric exit tween for pushed pages. */
fun <T> folioPageExitSpec(
    motionScale: Float = FolioMotionScaleNormal,
    reduceMotion: Boolean = false,
) = tween<T>(
    durationMillis = folioScaledDurationMs(FolioPageExitDurationMs, motionScale, reduceMotion),
    easing = FolioAcceleratedExitEasing,
)

/** Consumes pointer input while a transition is in flight so taps cannot double-fire. */
fun Modifier.lockDuringTransition(locked: Boolean): Modifier {
    if (!locked) return this
    return pointerInput(locked) {
        awaitPointerEventScope {
            while (true) {
                val event = awaitPointerEvent(PointerEventPass.Initial)
                event.changes.forEach { it.consume() }
            }
        }
    }
}

/** Elastic press feedback for a surface whose [interactionSource] is shared with its clickable. */
@Composable
fun Modifier.pressFeedback(
    interactionSource: MutableInteractionSource,
    enabled: Boolean = true,
    pressedScale: Float = 0.97f,
    onScale: ((Float) -> Unit)? = null,
): Modifier {
    val reduceMotion = LocalReduceMotion.current
    val pressed by interactionSource.collectIsPressedAsState()
    val scale by animateFloatAsState(
        targetValue = if (enabled && pressed) pressedScale else 1f,
        // Press feedback is a direct manipulation response, so it stays under
        // Reduce Motion and snaps to the pressed scale instead of easing.
        animationSpec = if (reduceMotion) snap() else MaterialTheme.motionScheme.fastSpatialSpec(),
        label = "press-scale",
    )
    val currentOnScale by rememberUpdatedState(onScale)
    if (onScale != null) {
        LaunchedEffect(scale) { currentOnScale?.invoke(scale) }
    }
    return graphicsLayer {
        scaleX = scale
        scaleY = scale
    }
}

/**
 * Card/list entrance matching `.animate-in > *` in the clean prototype:
 * a 10dp rise over 280ms and an alpha fade over 210ms, delayed by
 * [folioCardStaggerDelayMs] for each item in the list. Under Reduce Motion
 * the same item fades from 0.35 to 1 over 140ms with no shift and no stagger.
 * Pass a [resetKey] to replay the entrance when the visible page changes.
 */
@Composable
fun Modifier.folioStaggeredEnter(
    index: Int,
    resetKey: Any? = Unit,
    animate: Boolean = true,
    onProgress: ((alpha: Float, translationY: Float) -> Unit)? = null,
): Modifier {
    val reduceMotion = LocalReduceMotion.current
    val motionScale = LocalMotionScale.current
    // Capture the entry mode per entrance rather than reacting to a later
    // animate=false, which only tells later lazy items to appear already settled.
    val animateOnEnter = remember(resetKey, reduceMotion) { animate }
    val clock = LocalFolioEntranceClock.current
    if (clock != null && onProgress == null) {
        val latestReduceMotion by rememberUpdatedState(reduceMotion)
        val latestMotionScale by rememberUpdatedState(motionScale)
        return graphicsLayer {
            if (!animateOnEnter) {
                alpha = 1f
                translationY = 0f
            } else {
                val sample = folioStaggerVisual(index, clock.elapsedMs, latestReduceMotion, latestMotionScale)
                alpha = sample.alpha
                translationY = sample.shiftDp * density
            }
        }
    }
    val startAlpha = when {
        !animateOnEnter -> 1f
        reduceMotion -> FolioReduceMotionCardStartAlpha
        else -> 0f
    }
    val startShift = if (!animateOnEnter || reduceMotion) 0f else FolioCardShiftDistanceDp
    val alphaAnim = remember(resetKey, reduceMotion) { Animatable(startAlpha) }
    val shiftAnim = remember(resetKey, reduceMotion) { Animatable(startShift) }
    val currentOnProgress by rememberUpdatedState(onProgress)
    if (onProgress != null) {
        LaunchedEffect(alphaAnim, shiftAnim) {
            snapshotFlow { alphaAnim.value to shiftAnim.value }.collect { (alphaValue, shiftValue) ->
                currentOnProgress?.invoke(alphaValue, shiftValue)
            }
        }
    }
    LaunchedEffect(resetKey, reduceMotion) {
        if (!animateOnEnter) {
            alphaAnim.snapTo(1f)
            shiftAnim.snapTo(0f)
            return@LaunchedEffect
        }
        if (reduceMotion) {
            alphaAnim.snapTo(FolioReduceMotionCardStartAlpha)
            shiftAnim.snapTo(0f)
            alphaAnim.animateTo(
                targetValue = 1f,
                animationSpec = tween(
                    durationMillis = FolioReduceMotionDetailFadeMs,
                    easing = LinearEasing,
                ),
            )
        } else {
            val delayMs = folioCardStaggerDelayMs(index, motionScale)
            alphaAnim.snapTo(0f)
            shiftAnim.snapTo(FolioCardShiftDistanceDp)
            launch {
                alphaAnim.animateTo(
                    targetValue = 1f,
                    animationSpec = tween(
                        durationMillis = FolioCardAlphaDurationMs,
                        delayMillis = delayMs,
                        easing = LinearEasing,
                    ),
                )
            }
            launch {
                shiftAnim.animateTo(
                    targetValue = 0f,
                    animationSpec = tween(
                        durationMillis = FolioCardShiftDurationMs,
                        delayMillis = delayMs,
                        easing = FolioSpatialDecelEasing,
                    ),
                )
            }
        }
    }
    return graphicsLayer {
        alpha = alphaAnim.value
        translationY = shiftAnim.value * density
    }
}

/**
 * True only during the initial entrance window of a list/page. Items composed
 * after the window (for example, scrolled in later from a lazy list) pass
 * animate=false so they appear settled like the prototype's DOM nodes.
 */
@Composable
fun rememberFolioStaggerActive(resetKey: Any? = Unit): Boolean {
    val reduceMotion = LocalReduceMotion.current
    val motionScale = LocalMotionScale.current
    val workspaceActive = LocalWorkspaceActive.current
    // A fresh token on every resetKey or visibility change makes the new
    // entrance active during the same frame, before the delay coroutine can
    // run, so cards composed on first placement or replayed on a tab switch
    // still capture animate=true.
    val resetToken = remember(resetKey, workspaceActive) { Any() }
    var settledToken by remember { mutableStateOf<Any?>(null) }
    val clock = LocalFolioEntranceClock.current
    val scope = rememberCoroutineScope()
    val settleMs = if (reduceMotion) {
        FolioReduceMotionDetailFadeMs
    } else {
        folioCardStaggerDelayMs(FolioCardStaggerDelaysMs.lastIndex, motionScale) +
            FolioCardShiftDurationMs
    }
    LaunchedEffect(resetToken, workspaceActive, reduceMotion, motionScale) {
        if (!workspaceActive) return@LaunchedEffect
        if (clock != null) {
            clock.restart(scope, settleMs)
        }
        delay(settleMs.toLong())
        settledToken = resetToken
    }
    return workspaceActive && settledToken !== resetToken
}

/**
 * Horizontal shake feedback for invalid form fields. Increment [trigger] to
 * replay the shake; Reduce Motion skips translation.
 */
@Composable
fun Modifier.errorShake(trigger: Int): Modifier {
    val reduceMotion = LocalReduceMotion.current
    val motionScale = LocalMotionScale.current
    val offsetX = remember { Animatable(0f) }
    LaunchedEffect(trigger, reduceMotion, motionScale) {
        if (trigger > 0 && !reduceMotion) {
            val dur = folioScaledDurationMs(FolioErrorShakeDurationMs, motionScale, reduceMotion)
            offsetX.snapTo(0f)
            offsetX.animateTo(
                targetValue = 0f,
                animationSpec = keyframes {
                    durationMillis = dur
                    -10f at (dur * 0.15f).toInt()
                    10f at (dur * 0.35f).toInt()
                    -7f at (dur * 0.55f).toInt()
                    7f at (dur * 0.75f).toInt()
                    0f at dur
                },
            )
        }
    }
    return graphicsLayer { translationX = offsetX.value }
}

/**
 * Container-level transition for switching primary content: the outgoing
 * container settles slightly down while the incoming one grows into place with
 * a critical-damped fade. Under Reduce Motion, a quick cross-fade is preserved.
 */
@Composable
fun <T> ExpressiveAnimatedContent(
    targetState: T,
    modifier: Modifier = Modifier,
    contentKey: (T) -> Any? = { it },
    label: String = "expressive-content",
    content: @Composable AnimatedContentScope.(T) -> Unit,
) {
    val reduceMotion = LocalReduceMotion.current
    val spatial = MaterialTheme.motionScheme.defaultSpatialSpec<Float>()
    val effects = MaterialTheme.motionScheme.fastEffectsSpec<Float>()
    AnimatedContent(
        targetState = targetState,
        modifier = modifier,
        transitionSpec = {
            if (reduceMotion) {
                fadeIn(tween(FolioReduceMotionFadeDurationMs, easing = LinearEasing)) togetherWith
                    fadeOut(tween(FolioReduceMotionFadeDurationMs, easing = LinearEasing))
            } else {
                (fadeIn(effects) + scaleIn(initialScale = 0.97f, animationSpec = spatial)) togetherWith
                    (fadeOut(effects) + scaleOut(targetScale = 0.99f, animationSpec = spatial))
            }
        },
        contentKey = contentKey,
        label = label,
        content = content,
    )
}

/** Collapse transition for destructive row removal with a fast fade fallback under Reduce Motion. */
@Composable
fun CollapseAnimatedVisibility(
    visible: Boolean,
    modifier: Modifier = Modifier,
    content: @Composable AnimatedVisibilityScope.() -> Unit,
) {
    val reduceMotion = LocalReduceMotion.current
    val motionScale = LocalMotionScale.current
    val dur = folioScaledDurationMs(FolioCollapseDurationMs, motionScale, reduceMotion)
    val enter = fadeIn(tween(durationMillis = dur, easing = LinearEasing))
    val exit = if (reduceMotion) {
        fadeOut(tween(FolioReduceMotionFadeDurationMs, easing = LinearEasing))
    } else {
        fadeOut(tween(dur, easing = LinearEasing)) +
            shrinkVertically(
                animationSpec = tween(dur, easing = FolioAcceleratedExitEasing),
                shrinkTowards = Alignment.Top,
            )
    }
    AnimatedVisibility(
        visible = visible,
        modifier = modifier,
        enter = enter,
        exit = exit,
        content = content,
    )
}

/**
 * Press-and-hold confirmation button (1.5s charge) for irreversible actions.
 * Releasing early cancels and resets the charge fill; holding to completion
 * fires [onConfirmed] with haptic feedback.
 */
@Composable
fun HoldToConfirmButton(
    onConfirmed: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    durationMs: Int = FolioHoldToConfirmDurationMs,
    shape: Shape = CircleShape,
    containerColor: Color = MaterialTheme.colorScheme.errorContainer,
    fillColor: Color = MaterialTheme.colorScheme.error.copy(alpha = 0.28f),
    contentColor: Color = MaterialTheme.colorScheme.onErrorContainer,
    contentPadding: PaddingValues = PaddingValues(horizontal = 20.dp, vertical = 12.dp),
    content: @Composable () -> Unit,
) {
    val haptic = rememberAppHaptic()
    val scope = rememberCoroutineScope()
    val progress = remember { Animatable(0f) }
    var completed by remember { mutableStateOf(false) }

    Surface(
        modifier = modifier
            .clip(shape)
            .pointerInput(enabled, durationMs) {
                if (!enabled) return@pointerInput
                awaitEachGesture {
                    awaitFirstDown(requireUnconsumed = false)
                    completed = false
                    val job = scope.launch {
                        progress.snapTo(0f)
                        progress.animateTo(
                            targetValue = 1f,
                            animationSpec = tween(durationMillis = durationMs, easing = LinearEasing),
                        )
                        completed = true
                        haptic(HapticFeedbackType.LongPress)
                        onConfirmed()
                    }
                    waitForUpOrCancellation()
                    job.cancel()
                    if (!completed) {
                        scope.launch {
                            progress.animateTo(0f, tween(durationMillis = 120, easing = FolioAcceleratedExitEasing))
                        }
                    } else {
                        scope.launch { progress.snapTo(0f) }
                    }
                }
            },
        shape = shape,
        color = containerColor,
        contentColor = contentColor,
    ) {
        Box(contentAlignment = Alignment.Center) {
            if (progress.value > 0f) {
                Box(
                    modifier = Modifier
                        .align(Alignment.CenterStart)
                        .fillMaxWidth(progress.value.coerceIn(0f, 1f))
                        .fillMaxHeight()
                        .background(fillColor),
                )
            }
            Box(
                modifier = Modifier.padding(contentPadding),
                contentAlignment = Alignment.Center,
            ) {
                content()
            }
        }
    }
}

/** Returns a haptic trigger that respects the in-app [LocalHapticsEnabled] preference. */
@Composable
fun rememberAppHaptic(): (HapticFeedbackType) -> Unit {
    val enabled = LocalHapticsEnabled.current
    val haptics: HapticFeedback = LocalHapticFeedback.current
    return { type ->
        if (enabled) haptics.performHapticFeedback(type)
    }
}

/**
 * Floating chrome base for the bottom capsule and later floating toolbars: a
 * pill container lifted above the content with a hairline outline and a soft
 * shadow. Screens position it with their own window insets.
 */
@Composable
fun FloatingPillSurface(
    modifier: Modifier = Modifier,
    shape: Shape = CircleShape,
    content: @Composable () -> Unit,
) {
    Surface(
        modifier = modifier,
        shape = shape,
        color = MaterialTheme.colorScheme.surfaceContainer,
        contentColor = MaterialTheme.colorScheme.onSurface,
        tonalElevation = 3.dp,
        shadowElevation = 6.dp,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
    ) {
        Box { content() }
    }
}

/**
 * Keyboard focus ring matching the clean prototype's 2px teal `focus-visible`
 * outline without tinting the target's background.
 */
@Composable
fun Modifier.folioFocusRing(shape: Shape = RoundedCornerShape(16.dp)): Modifier {
    var focused by remember { mutableStateOf(false) }
    val ringColor = MaterialTheme.colorScheme.primary
    return this
        .onFocusChanged { focused = it.isFocused }
        .then(
            if (focused) Modifier.border(BorderStroke(2.dp, ringColor), shape)
            else Modifier,
        )
}

/**
 * Thin top refresh progress bar matching `.refresh-progress-bar` in the clean
 * prototype. Freezes into a static translucent bar when Reduce Motion is on.
 */
@Composable
fun FolioRefreshProgressBar(
    visible: Boolean,
    modifier: Modifier = Modifier,
) {
    if (!visible) return
    val reduceMotion = LocalReduceMotion.current
    val trackColor = MaterialTheme.colorScheme.primary.copy(alpha = 0.16f)
    val barColor = MaterialTheme.colorScheme.primary
    if (reduceMotion) {
        Box(
            modifier = modifier
                .fillMaxWidth()
                .height(2.5.dp)
                .background(barColor.copy(alpha = 0.55f)),
        )
    } else {
        val transition = rememberInfiniteTransition(label = "refresh-progress")
        val progress by transition.animateFloat(
            initialValue = -0.35f,
            targetValue = 1.0f,
            animationSpec = infiniteRepeatable(
                animation = tween(durationMillis = 1150, easing = LinearEasing),
                repeatMode = RepeatMode.Restart,
            ),
            label = "refresh-progress-x",
        )
        Canvas(
            modifier = modifier
                .fillMaxWidth()
                .height(2.5.dp)
                .background(trackColor),
        ) {
            val segW = size.width * 0.35f
            val startX = (progress * size.width).coerceAtLeast(0f)
            val drawW = (progress * size.width + segW).coerceAtMost(size.width) - startX
            if (drawW > 0f) {
                drawRect(
                    color = barColor,
                    topLeft = Offset(startX, 0f),
                    size = Size(drawW, size.height),
                )
            }
        }
    }
}

/**
 * Custom white circular 40dp pull-to-refresh indicator with teal arc matching
 * `.ptr-indicator`. Rotation stops immediately when Reduce Motion is enabled.
 */
@Composable
fun FolioPullToRefreshIndicator(
    isRefreshing: Boolean,
    modifier: Modifier = Modifier,
) {
    if (!isRefreshing) return
    val reduceMotion = LocalReduceMotion.current
    val arcColor = MaterialTheme.colorScheme.primary
    val angle = if (reduceMotion) {
        0f
    } else {
        val transition = rememberInfiniteTransition(label = "ptr-spin")
        val a by transition.animateFloat(
            initialValue = 0f,
            targetValue = 360f,
            animationSpec = infiniteRepeatable(
                animation = tween(durationMillis = 780, easing = LinearEasing),
                repeatMode = RepeatMode.Restart,
            ),
            label = "ptr-angle",
        )
        a
    }
    Surface(
        modifier = modifier.size(40.dp),
        shape = CircleShape,
        color = Color.White,
        shadowElevation = 4.dp,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f)),
    ) {
        Box(contentAlignment = Alignment.Center) {
            Canvas(
                modifier = Modifier
                    .size(20.dp)
                    .graphicsLayer { rotationZ = angle },
            ) {
                drawArc(
                    color = arcColor,
                    startAngle = -90f,
                    sweepAngle = 250f,
                    useCenter = false,
                    style = Stroke(width = 2.4.dp.toPx(), cap = StrokeCap.Round),
                )
            }
        }
    }
}

/**
 * Dark rounded pill toast matching `and-toast` in the clean prototype:
 * 20dp radius, 18dp horizontal inset, 40dp min height, spring-spatial entry
 * (16dp Y + 0.96→1 scale, 280ms) or 140ms alpha-only fade under Reduce Motion.
 */
@Composable
fun FolioSnackbarHost(
    hostState: SnackbarHostState,
    modifier: Modifier = Modifier,
) {
    val reduceMotion = LocalReduceMotion.current
    SnackbarHost(
        hostState = hostState,
        modifier = modifier.padding(horizontal = 18.dp),
    ) { data ->
        val enterAlpha = remember(data) { Animatable(0f) }
        val enterY = remember(data) { Animatable(if (reduceMotion) 0f else 16f) }
        val enterScale = remember(data) { Animatable(if (reduceMotion) 1f else 0.96f) }
        LaunchedEffect(data, reduceMotion) {
            if (reduceMotion) {
                enterAlpha.animateTo(1f, tween(durationMillis = 140, easing = LinearEasing))
                enterY.snapTo(0f)
                enterScale.snapTo(1f)
            } else {
                launch {
                    enterAlpha.animateTo(1f, tween(durationMillis = 160, easing = LinearEasing))
                }
                launch {
                    enterY.animateTo(0f, tween(durationMillis = 280, easing = FolioSpringSpatialEasing))
                }
                launch {
                    enterScale.animateTo(1f, tween(durationMillis = 280, easing = FolioSpringSpatialEasing))
                }
            }
        }
        Surface(
            modifier = Modifier
                .graphicsLayer {
                    alpha = enterAlpha.value
                    translationY = enterY.value * density
                    scaleX = enterScale.value
                    scaleY = enterScale.value
                }
                .heightIn(min = 40.dp),
            shape = RoundedCornerShape(20.dp),
            color = Color(0xFF1F2225),
            contentColor = Color.White,
            shadowElevation = 6.dp,
        ) {
            androidx.compose.foundation.layout.Row(
                modifier = Modifier.padding(horizontal = 16.dp, vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = data.visuals.message,
                    style = MaterialTheme.typography.bodyMedium.copy(
                        fontSize = 13.5.sp,
                        fontWeight = FontWeight.Medium,
                    ),
                    color = Color.White,
                    modifier = Modifier.weight(1f, fill = false),
                )
                val actionLabel = data.visuals.actionLabel
                if (!actionLabel.isNullOrBlank()) {
                    TextButton(
                        onClick = { data.performAction() },
                        contentPadding = PaddingValues(start = 12.dp, end = 2.dp),
                        modifier = Modifier.heightIn(min = 28.dp),
                    ) {
                        Text(
                            text = actionLabel,
                            color = MaterialTheme.colorScheme.inversePrimary,
                            fontWeight = FontWeight.SemiBold,
                        )
                    }
                }
            }
        }
    }
}
