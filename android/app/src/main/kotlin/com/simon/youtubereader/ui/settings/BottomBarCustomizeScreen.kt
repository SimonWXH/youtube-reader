package com.simon.youtubereader.ui.settings

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.outlined.BookmarkBorder
import androidx.compose.material.icons.outlined.DeleteOutline
import androidx.compose.material.icons.outlined.DoneAll
import androidx.compose.material.icons.outlined.RssFeed
import androidx.compose.material.icons.outlined.TouchApp
import androidx.compose.material.icons.outlined.VideoLibrary
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.material3.ripple
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import com.simon.youtubereader.R
import com.simon.youtubereader.ui.BottomBarConfig
import com.simon.youtubereader.ui.FloatingPillSurface
import com.simon.youtubereader.ui.MainTab
import com.simon.youtubereader.ui.icon
import com.simon.youtubereader.ui.label
import com.simon.youtubereader.ui.rememberAppHaptic
import sh.calvin.reorderable.ReorderableRow

/**
 * Bottom bar customizer: the capsule lists all four tabs in the saved order.
 * Tapping a tab toggles whether it is shown in the bar; the last visible tab
 * cannot be hidden. Long-pressing and dragging a tab reorders the row, with
 * haptics on pickup and drop. Below the layout controls sit the local bottom
 * bar and Read Later gesture switches. Changes apply immediately and persist locally.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun BottomBarCustomizeScreen(
    config: BottomBarConfig,
    onConfigChange: (BottomBarConfig) -> Unit,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val haptics = LocalHapticFeedback.current
    val appHaptic = rememberAppHaptic()

    fun updateGesture(updated: BottomBarConfig) {
        appHaptic(HapticFeedbackType.TextHandleMove)
        onConfigChange(updated)
    }

    Column(
        modifier = modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.surfaceContainerLowest),
    ) {
        TopAppBar(
            title = { Text(stringResource(R.string.bottom_bar_customize)) },
            navigationIcon = {
                IconButton(onClick = onBack) {
                    Icon(Icons.AutoMirrored.Filled.ArrowBack, stringResource(R.string.action_back))
                }
            },
            colors = TopAppBarDefaults.topAppBarColors(
                containerColor = MaterialTheme.colorScheme.surfaceContainerLowest,
            ),
        )
        Column(
            modifier = Modifier
                .fillMaxSize()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp),
        ) {
            Spacer(Modifier.height(16.dp))
            FloatingPillSurface(
                modifier = Modifier.fillMaxWidth().height(88.dp),
            ) {
                ReorderableRow(
                    list = config.order,
                    onSettle = { fromIndex, toIndex ->
                        onConfigChange(config.move(fromIndex, toIndex))
                    },
                    onMove = { haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove) },
                    modifier = Modifier.fillMaxSize().padding(horizontal = 8.dp),
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) { _, tab, isDragging ->
                    key(tab.id) {
                        ReorderableItem(
                            modifier = Modifier.weight(1f).height(72.dp),
                        ) {
                            val handleModifier = Modifier.longPressDraggableHandle(
                                onDragStarted = {
                                    haptics.performHapticFeedback(HapticFeedbackType.LongPress)
                                },
                                onDragStopped = {
                                    haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                                },
                            )
                            CustomizeTabItem(
                                tab = tab,
                                visible = config.isVisible(tab),
                                dragging = isDragging,
                                modifier = handleModifier,
                                onToggle = { onConfigChange(config.toggle(tab)) },
                            )
                        }
                    }
                }
            }
            Spacer(Modifier.height(16.dp))
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(20.dp),
            ) {
                LegendItem(shown = true, label = stringResource(R.string.bottom_bar_shown))
                LegendItem(shown = false, label = stringResource(R.string.bottom_bar_hidden))
            }
            Spacer(Modifier.height(12.dp))
            Text(
                text = stringResource(R.string.bottom_bar_customize_hint),
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            if (config.visibleTabs.size == 1) {
                Spacer(Modifier.height(8.dp))
                Text(
                    text = stringResource(R.string.bottom_bar_keep_one),
                    style = MaterialTheme.typography.labelMedium,
                    color = MaterialTheme.colorScheme.tertiary,
                )
            }
            Spacer(Modifier.height(24.dp))
            SettingsGroupSection(
                title = stringResource(R.string.bottom_bar_gestures_section),
                icon = Icons.Outlined.TouchApp,
            ) {
                SettingsCardSwitch(
                    title = stringResource(R.string.bottom_bar_double_tap_videos_title),
                    subtitle = stringResource(R.string.bottom_bar_double_tap_videos_subtitle),
                    icon = Icons.Outlined.VideoLibrary,
                    checked = config.doubleTapVideosChannels,
                    shape = groupItemShape(0, 4),
                    onCheckedChange = {
                        updateGesture(config.copy(doubleTapVideosChannels = it))
                    },
                )
                SettingsCardSwitch(
                    title = stringResource(R.string.bottom_bar_double_tap_rss_title),
                    subtitle = stringResource(R.string.bottom_bar_double_tap_rss_subtitle),
                    icon = Icons.Outlined.RssFeed,
                    checked = config.doubleTapRssFeeds,
                    shape = groupItemShape(1, 4),
                    onCheckedChange = {
                        updateGesture(config.copy(doubleTapRssFeeds = it))
                    },
                )
                SettingsCardSwitch(
                    title = stringResource(R.string.bottom_bar_long_press_videos_title),
                    subtitle = stringResource(R.string.bottom_bar_long_press_videos_subtitle),
                    icon = Icons.Outlined.DoneAll,
                    checked = config.longPressVideosMarkRead,
                    shape = groupItemShape(2, 4),
                    onCheckedChange = {
                        updateGesture(config.copy(longPressVideosMarkRead = it))
                    },
                )
                SettingsCardSwitch(
                    title = stringResource(R.string.bottom_bar_long_press_rss_title),
                    subtitle = stringResource(R.string.bottom_bar_long_press_rss_subtitle),
                    icon = Icons.Outlined.DoneAll,
                    checked = config.longPressRssMarkRead,
                    shape = groupItemShape(3, 4),
                    onCheckedChange = {
                        updateGesture(config.copy(longPressRssMarkRead = it))
                    },
                )
            }
            Spacer(Modifier.height(20.dp))
            SettingsGroupSection(
                title = stringResource(R.string.bottom_bar_list_gestures_section),
                icon = Icons.Outlined.BookmarkBorder,
            ) {
                SettingsCardSwitch(
                    title = stringResource(R.string.bottom_bar_confirm_swipe_delete_title),
                    subtitle = stringResource(R.string.bottom_bar_confirm_swipe_delete_subtitle),
                    icon = Icons.Outlined.DeleteOutline,
                    checked = config.confirmSwipeDelete,
                    shape = groupItemShape(0, 1),
                    onCheckedChange = {
                        updateGesture(config.copy(confirmSwipeDelete = it))
                    },
                )
            }
            Spacer(Modifier.height(24.dp))
        }
    }
}

/**
 * One tappable, draggable tab pill. The drag handle modifier comes from the
 * reorderable item scope so the pill follows the finger; the toggle only
 * changes visibility through [BottomBarConfig.toggle], which refuses to hide
 * the last visible tab.
 */
@Composable
private fun CustomizeTabItem(
    tab: MainTab,
    visible: Boolean,
    dragging: Boolean,
    onToggle: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val interactionSource = remember { MutableInteractionSource() }
    val scale by animateFloatAsState(
        targetValue = if (dragging) 1.08f else 1f,
        animationSpec = MaterialTheme.motionScheme.fastSpatialSpec(),
        label = "customize-tab-scale",
    )
    val containerColor by animateColorAsState(
        targetValue = if (visible) {
            MaterialTheme.colorScheme.surfaceContainerHighest
        } else {
            Color.Transparent
        },
        animationSpec = MaterialTheme.motionScheme.fastEffectsSpec(),
        label = "customize-tab-container",
    )
    val contentColor by animateColorAsState(
        targetValue = if (visible) {
            MaterialTheme.colorScheme.onSurface
        } else {
            MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.55f)
        },
        animationSpec = MaterialTheme.motionScheme.fastEffectsSpec(),
        label = "customize-tab-content",
    )
    val elevation by animateDpAsState(
        targetValue = if (dragging) 8.dp else if (visible) 1.dp else 0.dp,
        animationSpec = MaterialTheme.motionScheme.fastSpatialSpec(),
        label = "customize-tab-elevation",
    )
    Surface(
        modifier = modifier
            .fillMaxSize()
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
            }
            .toggleable(
                value = visible,
                role = Role.Switch,
                interactionSource = interactionSource,
                indication = ripple(),
                onValueChange = { onToggle() },
            ),
        shape = RoundedCornerShape(36.dp),
        color = containerColor,
        contentColor = contentColor,
        shadowElevation = elevation,
        border = if (visible) BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant) else null,
    ) {
        Column(
            modifier = Modifier.fillMaxSize().padding(horizontal = 2.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.Center,
        ) {
            Icon(
                imageVector = tab.icon(visible),
                contentDescription = null,
                modifier = Modifier.size(22.dp),
            )
            Spacer(Modifier.height(2.dp))
            Text(
                text = tab.label(),
                style = MaterialTheme.typography.labelSmall,
                maxLines = 1,
            )
            Spacer(Modifier.height(4.dp))
            Box(
                modifier = Modifier
                    .width(16.dp)
                    .height(3.dp)
                    .clip(CircleShape)
                    .background(
                        if (visible) {
                            MaterialTheme.colorScheme.primary
                        } else {
                            MaterialTheme.colorScheme.outlineVariant
                        },
                    ),
            )
        }
    }
}

@Composable
private fun LegendItem(shown: Boolean, label: String) {
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        Surface(
            modifier = Modifier.size(width = 26.dp, height = 16.dp),
            shape = CircleShape,
            color = if (shown) MaterialTheme.colorScheme.primaryContainer else Color.Transparent,
            border = BorderStroke(
                1.dp,
                if (shown) MaterialTheme.colorScheme.outlineVariant else MaterialTheme.colorScheme.outline,
            ),
        ) {}
        Text(
            text = label,
            style = MaterialTheme.typography.labelMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}
