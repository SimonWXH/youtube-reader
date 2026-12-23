package com.simon.youtubereader.ui

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedContentScope
import androidx.compose.animation.EnterTransition
import androidx.compose.animation.ExitTransition
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedback
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.unit.dp

/**
 * Material 3 Expressive motion foundations shared by every screen.
 *
 * Specs come from [MaterialTheme.motionScheme] rather than fixed durations, so
 * gestures keep their velocity when interrupted and Compose snaps them when
 * the system's animation scale is zero (Reduce Motion) or when the user enables
 * the in-app Reduce Motion preference.
 */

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
 * Container-level transition for switching primary content: the outgoing
 * container settles slightly down while the incoming one grows into place with
 * a critical-damped fade. Each target state needs its own [contentKey] so
 * different entries never collapse into one transition.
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
                EnterTransition.None togetherWith ExitTransition.None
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
