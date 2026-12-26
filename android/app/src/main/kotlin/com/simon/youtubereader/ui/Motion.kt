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
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.waitForUpOrCancellation
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedback
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch

/**
 * Material 3 Expressive motion foundations shared by every screen.
 *
 * Specs come from [MaterialTheme.motionScheme] rather than fixed durations, so
 * gestures keep their velocity when interrupted and Compose snaps them when
 * the system's animation scale is zero (Reduce Motion) or when the user enables
 * the in-app Reduce Motion preference.
 */

/** M3 accelerated exit curve matching `--ease-exit` in folio-android-clean.html. */
val FolioAcceleratedExitEasing = CubicBezierEasing(0.3f, 0f, 1f, 1f)

/** Asymmetric exit duration for modal sheets (`--dur-sheet-out`). */
const val FolioSheetExitDurationMs = 160

/** Asymmetric exit duration for pushed pages (`--dur-page-out`). */
const val FolioPageExitDurationMs = 190

/** Quick cross-fade preserved when Reduce Motion is enabled. */
const val FolioReduceMotionFadeDurationMs = 90

/** Press-and-hold duration for irreversible action confirmation. */
const val FolioHoldToConfirmDurationMs = 1500

/** Duration for invalid-form horizontal shake feedback. */
const val FolioErrorShakeDurationMs = 320

/** Duration for list-item delete collapse transition. */
const val FolioCollapseDurationMs = 160

/** Asymmetric exit tween for modal sheets. */
fun <T> folioSheetExitSpec() = tween<T>(
    durationMillis = FolioSheetExitDurationMs,
    easing = FolioAcceleratedExitEasing,
)

/** Asymmetric exit tween for pushed pages. */
fun <T> folioPageExitSpec() = tween<T>(
    durationMillis = FolioPageExitDurationMs,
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
): Modifier {
    val reduceMotion = LocalReduceMotion.current
    if (reduceMotion) return this
    val pressed by interactionSource.collectIsPressedAsState()
    val scale by animateFloatAsState(
        targetValue = if (enabled && pressed) pressedScale else 1f,
        animationSpec = MaterialTheme.motionScheme.fastSpatialSpec(),
        label = "press-scale",
    )
    return graphicsLayer {
        scaleX = scale
        scaleY = scale
    }
}

/**
 * Horizontal shake feedback for invalid form fields. Increment [trigger] to
 * replay the shake; Reduce Motion skips translation.
 */
@Composable
fun Modifier.errorShake(trigger: Int): Modifier {
    val reduceMotion = LocalReduceMotion.current
    val offsetX = remember { Animatable(0f) }
    LaunchedEffect(trigger, reduceMotion) {
        if (trigger > 0 && !reduceMotion) {
            offsetX.snapTo(0f)
            offsetX.animateTo(
                targetValue = 0f,
                animationSpec = keyframes {
                    durationMillis = FolioErrorShakeDurationMs
                    -10f at 48
                    10f at 112
                    -7f at 176
                    7f at 240
                    0f at FolioErrorShakeDurationMs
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
    val enter = fadeIn(
        tween(
            durationMillis = if (reduceMotion) FolioReduceMotionFadeDurationMs else FolioCollapseDurationMs,
            easing = LinearEasing,
        ),
    )
    val exit = if (reduceMotion) {
        fadeOut(tween(FolioReduceMotionFadeDurationMs, easing = LinearEasing))
    } else {
        fadeOut(tween(FolioCollapseDurationMs, easing = LinearEasing)) +
            shrinkVertically(
                animationSpec = tween(FolioCollapseDurationMs, easing = FolioAcceleratedExitEasing),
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
