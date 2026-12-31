package com.simon.youtubereader.ui

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.keyframes
import androidx.compose.animation.core.snap
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.PressInteraction
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.ripple
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.Alignment
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.graphics.vector.path
import androidx.compose.ui.input.pointer.PointerInputChange
import androidx.compose.ui.input.pointer.changedToUpIgnoreConsumed
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.onLongClick
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.simon.youtubereader.R
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/** Capsule proportions and motion timing aligned with folio-android-clean.html. */
internal val DockCapsuleHeight = 66.dp
internal val DockOuterHorizontalPadding = 16.dp
internal val DockOuterVerticalPadding = 10.dp
internal val DockInnerPadding = 6.dp
internal val DockTabGap = 2.dp
internal val DockIconSize = 22.dp
internal val DockIconLabelGap = 3.dp
internal val DockBounceDurationMs = FolioKeyframe.DOCK_ICON_BOUNCE.baseDurationMs
internal const val DockBounceScaleStart = 0.84f
internal const val DockBounceScalePeak = 1.16f
internal const val DockBounceScaleRest = 1.04f
internal const val DockBounceOffsetYStartDp = 2f
internal const val DockBounceOffsetYPeakDp = -1.5f
internal const val DockBounceOffsetYRestDp = -0.5f

internal fun dockActiveIconColor(
    tab: MainTab,
    dockFollowTheme: Boolean,
    primary: Color,
    brand: WorkspaceBrandColors,
): Color = if (dockFollowTheme) {
    primary
} else {
    when (tab) {
        MainTab.Videos -> brand.videos
        MainTab.Rss -> brand.rss
        MainTab.ReadLater -> brand.readLater
        MainTab.WeRead -> brand.weRead
    }
}

/** Display label for each primary destination, shared by the bottom bar and its customizer. */
@Composable
fun MainTab.label(): String = stringResource(
    when (this) {
        MainTab.Videos -> R.string.nav_videos
        MainTab.Rss -> R.string.nav_rss
        MainTab.ReadLater -> R.string.nav_read_later
        MainTab.WeRead -> R.string.nav_weread
    },
)

/** Folio geometric vector icons matching the clean prototype's navigation bar. */
@Composable
fun MainTab.icon(selected: Boolean): ImageVector = when (this) {
    MainTab.Videos -> if (selected) FolioNavIcons.VideosFilled else FolioNavIcons.VideosOutline
    MainTab.Rss -> if (selected) FolioNavIcons.RssFilled else FolioNavIcons.RssOutline
    MainTab.ReadLater -> if (selected) FolioNavIcons.ReadLaterFilled else FolioNavIcons.ReadLaterOutline
    MainTab.WeRead -> if (selected) FolioNavIcons.WeReadFilled else FolioNavIcons.WeReadOutline
}

private object FolioNavIcons {
    val VideosOutline: ImageVector by lazy {
        ImageVector.Builder("FolioVideosOutline", 24.dp, 24.dp, 24f, 24f).apply {
            path(
                fill = null,
                stroke = SolidColor(Color.Black),
                strokeLineWidth = 1.8f,
                strokeLineCap = StrokeCap.Round,
                strokeLineJoin = StrokeJoin.Round,
            ) {
                moveTo(5f, 4.5f)
                lineTo(19f, 4.5f)
                arcTo(2.5f, 2.5f, 0f, false, true, 21.5f, 7f)
                lineTo(21.5f, 17f)
                arcTo(2.5f, 2.5f, 0f, false, true, 19f, 19.5f)
                lineTo(5f, 19.5f)
                arcTo(2.5f, 2.5f, 0f, false, true, 2.5f, 17f)
                lineTo(2.5f, 7f)
                arcTo(2.5f, 2.5f, 0f, false, true, 5f, 4.5f)
                close()
            }
            path(
                fill = SolidColor(Color.Black),
                stroke = null,
            ) {
                moveTo(10f, 8.75f)
                lineTo(15.75f, 12f)
                lineTo(10f, 15.25f)
                close()
            }
        }.build()
    }

    val VideosFilled: ImageVector by lazy {
        ImageVector.Builder("FolioVideosFilled", 24.dp, 24.dp, 24f, 24f).apply {
            path(fill = SolidColor(Color.Black)) {
                moveTo(5f, 4.5f)
                lineTo(19f, 4.5f)
                arcTo(2.5f, 2.5f, 0f, false, true, 21.5f, 7f)
                lineTo(21.5f, 17f)
                arcTo(2.5f, 2.5f, 0f, false, true, 19f, 19.5f)
                lineTo(5f, 19.5f)
                arcTo(2.5f, 2.5f, 0f, false, true, 2.5f, 17f)
                lineTo(2.5f, 7f)
                arcTo(2.5f, 2.5f, 0f, false, true, 5f, 4.5f)
                close()
                moveTo(10f, 8.75f)
                lineTo(10f, 15.25f)
                lineTo(15.75f, 12f)
                close()
            }
        }.build()
    }

    val RssOutline: ImageVector by lazy {
        ImageVector.Builder("FolioRssOutline", 24.dp, 24.dp, 24f, 24f).apply {
            path(fill = SolidColor(Color.Black)) {
                moveTo(6.2f, 18.2f)
                moveToRelative(-1.9f, 0f)
                arcToRelative(1.9f, 1.9f, 0f, true, true, 3.8f, 0f)
                arcToRelative(1.9f, 1.9f, 0f, true, true, -3.8f, 0f)
            }
            path(
                fill = null,
                stroke = SolidColor(Color.Black),
                strokeLineWidth = 1.9f,
                strokeLineCap = StrokeCap.Round,
            ) {
                moveTo(4.5f, 11.2f)
                arcTo(8.3f, 8.3f, 0f, false, true, 12.8f, 19.5f)
                moveTo(4.5f, 5.2f)
                arcTo(14.3f, 14.3f, 0f, false, true, 18.8f, 19.5f)
            }
        }.build()
    }

    val RssFilled: ImageVector by lazy {
        ImageVector.Builder("FolioRssFilled", 24.dp, 24.dp, 24f, 24f).apply {
            path(fill = SolidColor(Color.Black)) {
                moveTo(6.2f, 18.2f)
                moveToRelative(-2.2f, 0f)
                arcToRelative(2.2f, 2.2f, 0f, true, true, 4.4f, 0f)
                arcToRelative(2.2f, 2.2f, 0f, true, true, -4.4f, 0f)
            }
            path(
                fill = null,
                stroke = SolidColor(Color.Black),
                strokeLineWidth = 2.4f,
                strokeLineCap = StrokeCap.Round,
            ) {
                moveTo(4.5f, 11f)
                arcTo(8.5f, 8.5f, 0f, false, true, 13f, 19.5f)
                moveTo(4.5f, 5f)
                arcTo(14.5f, 14.5f, 0f, false, true, 19f, 19.5f)
            }
        }.build()
    }

    val ReadLaterOutline: ImageVector by lazy {
        ImageVector.Builder("FolioReadLaterOutline", 24.dp, 24.dp, 24f, 24f).apply {
            path(
                fill = null,
                stroke = SolidColor(Color.Black),
                strokeLineWidth = 1.8f,
                strokeLineCap = StrokeCap.Round,
                strokeLineJoin = StrokeJoin.Round,
            ) {
                moveTo(7f, 4f)
                lineTo(17f, 4f)
                arcTo(1.5f, 1.5f, 0f, false, true, 18.5f, 5.5f)
                lineTo(18.5f, 20f)
                lineTo(12f, 15.8f)
                lineTo(5.5f, 20f)
                lineTo(5.5f, 5.5f)
                arcTo(1.5f, 1.5f, 0f, false, true, 7f, 4f)
                close()
            }
        }.build()
    }

    val ReadLaterFilled: ImageVector by lazy {
        ImageVector.Builder("FolioReadLaterFilled", 24.dp, 24.dp, 24f, 24f).apply {
            path(fill = SolidColor(Color.Black)) {
                moveTo(7f, 4f)
                lineTo(17f, 4f)
                arcTo(1.5f, 1.5f, 0f, false, true, 18.5f, 5.5f)
                lineTo(18.5f, 20f)
                lineTo(12f, 15.8f)
                lineTo(5.5f, 20f)
                lineTo(5.5f, 5.5f)
                arcTo(1.5f, 1.5f, 0f, false, true, 7f, 4f)
                close()
            }
        }.build()
    }

    val WeReadOutline: ImageVector by lazy {
        ImageVector.Builder("FolioWeReadOutline", 24.dp, 24.dp, 24f, 24f).apply {
            path(
                fill = null,
                stroke = SolidColor(Color.Black),
                strokeLineWidth = 1.8f,
                strokeLineCap = StrokeCap.Round,
                strokeLineJoin = StrokeJoin.Round,
            ) {
                moveTo(12f, 6.2f)
                curveTo(10.1f, 4.9f, 7.2f, 4.6f, 4f, 5.3f)
                lineTo(4f, 18.3f)
                curveTo(7.2f, 17.6f, 10.1f, 17.9f, 12f, 19.2f)
                curveTo(13.9f, 17.9f, 16.8f, 17.6f, 20f, 18.3f)
                lineTo(20f, 5.3f)
                curveTo(16.8f, 4.6f, 13.9f, 4.9f, 12f, 6.2f)
                close()
                moveTo(12f, 6.2f)
                lineTo(12f, 19.2f)
            }
        }.build()
    }

    val WeReadFilled: ImageVector by lazy {
        ImageVector.Builder("FolioWeReadFilled", 24.dp, 24.dp, 24f, 24f).apply {
            path(fill = SolidColor(Color.Black)) {
                moveTo(11.3f, 6.0f)
                curveTo(9.5f, 4.8f, 6.8f, 4.6f, 3.8f, 5.3f)
                lineTo(3.8f, 18.3f)
                curveTo(6.8f, 17.6f, 9.5f, 17.8f, 11.3f, 19.0f)
                close()
                moveTo(12.7f, 6.0f)
                lineTo(12.7f, 19.0f)
                curveTo(14.5f, 17.8f, 17.2f, 17.6f, 20.2f, 18.3f)
                lineTo(20.2f, 5.3f)
                curveTo(17.2f, 4.6f, 14.5f, 4.8f, 12.7f, 6.0f)
                close()
            }
        }.build()
    }
}


/**
 * Dock tab gesture that fires a single tap on finger-up without waiting for
 * the double-tap timeout, while still recognizing double taps and long presses.
 * A drag beyond touch slop cancels the tap, matching the prototype dock.
 */
@Composable
private fun Modifier.folioDockTabGesture(
    interactionSource: MutableInteractionSource,
    onClick: () -> Unit,
    onDoubleClick: (() -> Unit)?,
    onLongClick: (() -> Unit)?,
): Modifier {
    val currentOnClick by rememberUpdatedState(onClick)
    val currentOnDoubleClick by rememberUpdatedState(onDoubleClick)
    val currentOnLongClick by rememberUpdatedState(onLongClick)
    val scope = rememberCoroutineScope()
    return this
        .semantics(mergeDescendants = true) {
            role = Role.Tab
            onClick {
                currentOnClick()
                true
            }
            if (currentOnLongClick != null) {
                onLongClick {
                    currentOnLongClick?.invoke()
                    true
                }
            }
        }
        .pointerInput(interactionSource) {
            var lastTapUptime = 0L
            var lastTapPosition = Offset.Unspecified
            awaitEachGesture {
                val down = awaitFirstDown(requireUnconsumed = false)
                val press = PressInteraction.Press(down.position)
                interactionSource.tryEmit(press)
                var released = false
                var cancelled = false
                var moved = false
                var longPressed = false
                var upChange: PointerInputChange? = null
                fun finishPress() {
                    if (released) return
                    released = true
                    interactionSource.tryEmit(
                        if (cancelled) PressInteraction.Cancel(press) else PressInteraction.Release(press),
                    )
                }
                val longPressTimeout = viewConfiguration.longPressTimeoutMillis
                val longPressJob = if (currentOnLongClick != null) {
                    scope.launch {
                        delay(longPressTimeout)
                        if (!released && !moved && !cancelled) {
                            longPressed = true
                            currentOnLongClick?.invoke()
                        }
                    }
                } else {
                    null
                }
                try {
                    while (true) {
                        val event = awaitPointerEvent()
                        val change = event.changes.firstOrNull { it.id == down.id }
                        if (change == null) {
                            cancelled = true
                            break
                        }
                        if (change.changedToUpIgnoreConsumed()) {
                            upChange = change
                            break
                        }
                        if (!change.pressed) {
                            cancelled = true
                            break
                        }
                        if ((change.position - down.position).getDistance() > viewConfiguration.touchSlop) {
                            moved = true
                        }
                        change.consume()
                    }
                } finally {
                    longPressJob?.cancel()
                }
                if (cancelled || upChange == null) {
                    cancelled = true
                    finishPress()
                    lastTapUptime = 0L
                    lastTapPosition = Offset.Unspecified
                    return@awaitEachGesture
                }
                val up = upChange
                finishPress()
                if (longPressed || moved) {
                    lastTapUptime = 0L
                    lastTapPosition = Offset.Unspecified
                    return@awaitEachGesture
                }
                val doubleTap = currentOnDoubleClick
                val isDoubleTap = doubleTap != null &&
                    lastTapUptime > 0L &&
                    up.uptimeMillis - lastTapUptime <= viewConfiguration.doubleTapTimeoutMillis &&
                    (up.position - lastTapPosition).getDistance() <= viewConfiguration.touchSlop * 2f
                if (isDoubleTap) {
                    lastTapUptime = 0L
                    lastTapPosition = Offset.Unspecified
                    doubleTap.invoke()
                } else {
                    if (doubleTap != null) {
                        lastTapUptime = up.uptimeMillis
                        lastTapPosition = up.position
                    } else {
                        lastTapUptime = 0L
                        lastTapPosition = Offset.Unspecified
                    }
                    currentOnClick()
                }
            }
        }
}

/**
 * Floating capsule bottom bar with continuous sliding selection pill,
 * `dockIconBounce` feedback on selection, optional theme-accent styling,
 * bottom fade scrim, drag-reorder visual feedback, and double-tap /
 * long-press gesture callbacks.
 */
@Composable
fun FloatingBottomBar(
    tabs: List<MainTab>,
    selected: MainTab?,
    onSelect: (MainTab) -> Unit,
    modifier: Modifier = Modifier,
    dockFollowTheme: Boolean = false,
    draggingTab: MainTab? = null,
    onDoubleTap: ((MainTab) -> Unit)? = null,
    onLongPress: ((MainTab) -> Unit)? = null,
) {
    val reduceMotion = LocalReduceMotion.current
    val scrimColor = MaterialTheme.colorScheme.surface
    Box(
        modifier = modifier
            .fillMaxWidth()
            .background(
                Brush.verticalGradient(
                    0f to Color.Transparent,
                    0.55f to scrimColor.copy(alpha = 0.85f),
                    1f to scrimColor,
                ),
            )
            .windowInsetsPadding(WindowInsets.navigationBars)
            .padding(horizontal = DockOuterHorizontalPadding, vertical = DockOuterVerticalPadding),
        contentAlignment = Alignment.Center,
    ) {
        FloatingPillSurface(
            modifier = Modifier.fillMaxWidth().height(DockCapsuleHeight),
        ) {
            val selectedIndex = tabs.indexOf(selected).coerceAtLeast(0)
            val extendedColors = LocalExtendedColors.current
            val indicatorColor = MaterialTheme.colorScheme.primaryContainer
            BoxWithConstraints(
                modifier = Modifier.fillMaxSize().padding(DockInnerPadding),
            ) {
                val count = tabs.size.coerceAtLeast(1)
                val tabWidth = (maxWidth - DockTabGap * (count - 1)) / count
                val motionScale = LocalMotionScale.current
                val indicatorOffset by animateDpAsState(
                    targetValue = (tabWidth + DockTabGap) * selectedIndex,
                    // The prototype uses one fixed 280ms spring-spatial transition
                    // for every travel distance, and snaps immediately under Reduce Motion.
                    animationSpec = if (reduceMotion) {
                        snap()
                    } else {
                        tween(
                            durationMillis = folioScaledDurationMs(
                                FolioMedDurationMs,
                                motionScale,
                                reduceMotion = false,
                            ),
                            easing = FolioSpringSpatialEasing,
                        )
                    },
                    label = "dock-indicator-offset",
                )
                if (selected != null && tabs.isNotEmpty()) {
                    Box(
                        modifier = Modifier
                            .offset(x = indicatorOffset)
                            .width(tabWidth)
                            .fillMaxHeight()
                            .clip(CircleShape)
                            .background(indicatorColor)
                            .testTag("dock-pill-indicator"),
                    )
                }
                Row(
                    modifier = Modifier.fillMaxSize(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(DockTabGap),
                ) {
                    tabs.forEach { tab ->
                        key(tab) {
                            val isSelected = tab == selected
                            val isDragging = tab == draggingTab
                            val interactionSource = remember { MutableInteractionSource() }
                            val bounceScale = remember { Animatable(if (isSelected) DockBounceScaleRest else 1f) }
                            val bounceOffsetY = remember { Animatable(if (isSelected) DockBounceOffsetYRestDp else 0f) }
                            LaunchedEffect(isSelected, reduceMotion) {
                                if (isSelected && !reduceMotion) {
                                    bounceScale.snapTo(DockBounceScaleStart)
                                    bounceScale.animateTo(
                                        targetValue = DockBounceScaleRest,
                                        animationSpec = keyframes {
                                            durationMillis = DockBounceDurationMs
                                            DockBounceScalePeak at (DockBounceDurationMs * 52 / 100)
                                            DockBounceScaleRest at DockBounceDurationMs
                                        },
                                    )
                                } else {
                                    bounceScale.snapTo(if (isSelected) DockBounceScaleRest else 1f)
                                }
                            }
                            LaunchedEffect(isSelected, reduceMotion) {
                                if (isSelected && !reduceMotion) {
                                    bounceOffsetY.snapTo(DockBounceOffsetYStartDp)
                                    bounceOffsetY.animateTo(
                                        targetValue = DockBounceOffsetYRestDp,
                                        animationSpec = keyframes {
                                            durationMillis = DockBounceDurationMs
                                            DockBounceOffsetYPeakDp at (DockBounceDurationMs * 52 / 100)
                                            DockBounceOffsetYRestDp at DockBounceDurationMs
                                        },
                                    )
                                } else {
                                    bounceOffsetY.snapTo(if (isSelected) DockBounceOffsetYRestDp else 0f)
                                }
                            }
                            val dragScale by animateFloatAsState(
                                targetValue = if (!reduceMotion && isDragging) 1.06f else 1f,
                                animationSpec = if (reduceMotion) {
                                    snap()
                                } else {
                                    MaterialTheme.motionScheme.fastSpatialSpec()
                                },
                                label = "dock-drag-scale",
                            )
                            val dragAlpha by animateFloatAsState(
                                targetValue = if (draggingTab != null && !isDragging) 0.58f else 1f,
                                animationSpec = if (reduceMotion) {
                                    tween(durationMillis = 140, easing = LinearEasing)
                                } else {
                                    MaterialTheme.motionScheme.fastEffectsSpec()
                                },
                                label = "dock-drag-alpha",
                            )
                            val labelColor by animateColorAsState(
                                targetValue = if (isSelected) {
                                    MaterialTheme.colorScheme.onPrimaryContainer
                                } else {
                                    MaterialTheme.colorScheme.onSurfaceVariant
                                },
                                animationSpec = if (reduceMotion) {
                                    tween(durationMillis = 140, easing = LinearEasing)
                                } else {
                                    MaterialTheme.motionScheme.fastEffectsSpec()
                                },
                                label = "tab-label",
                            )
                            val iconColor by animateColorAsState(
                                targetValue = if (isSelected) {
                                    dockActiveIconColor(
                                        tab = tab,
                                        dockFollowTheme = dockFollowTheme,
                                        primary = MaterialTheme.colorScheme.primary,
                                        brand = extendedColors.workspace,
                                    )
                                } else {
                                    MaterialTheme.colorScheme.onSurfaceVariant
                                },
                                animationSpec = if (reduceMotion) {
                                    tween(durationMillis = 140, easing = LinearEasing)
                                } else {
                                    MaterialTheme.motionScheme.fastEffectsSpec()
                                },
                                label = "tab-icon",
                            )
                            Column(
                                modifier = Modifier
                                    .testTag("dock-tab-${tab.id}")
                                    .weight(1f)
                                    .fillMaxHeight()
                                    .graphicsLayer {
                                        scaleX = dragScale
                                        scaleY = dragScale
                                        alpha = dragAlpha
                                    }
                                    .pressFeedback(interactionSource, pressedScale = 0.92f)
                                    .clip(CircleShape)
                                    .folioDockTabGesture(
                                        interactionSource = interactionSource,
                                        onClick = { onSelect(tab) },
                                        onDoubleClick = onDoubleTap?.let { handler -> { handler(tab) } },
                                        onLongClick = onLongPress?.let { handler -> { handler(tab) } },
                                    ),
                                horizontalAlignment = Alignment.CenterHorizontally,
                                verticalArrangement = Arrangement.Center,
                            ) {
                                Icon(
                                    imageVector = tab.icon(isSelected),
                                    contentDescription = null,
                                    tint = iconColor,
                                    modifier = Modifier
                                        .size(DockIconSize)
                                        .graphicsLayer {
                                            scaleX = bounceScale.value
                                            scaleY = bounceScale.value
                                            translationY = bounceOffsetY.value * density
                                        },
                                )
                                Spacer(Modifier.height(DockIconLabelGap))
                                Text(
                                    text = tab.label(),
                                    style = MaterialTheme.typography.labelSmall,
                                    color = labelColor,
                                    fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Medium,
                                    maxLines = 1,
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}
