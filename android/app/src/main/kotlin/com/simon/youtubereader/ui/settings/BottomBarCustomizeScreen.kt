package com.simon.youtubereader.ui.settings

import androidx.compose.animation.core.animateDpAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.DragIndicator
import androidx.compose.material.icons.outlined.BookmarkBorder
import androidx.compose.material.icons.outlined.DeleteOutline
import androidx.compose.material.icons.outlined.DoneAll
import androidx.compose.material.icons.outlined.RssFeed
import androidx.compose.material.icons.outlined.TouchApp
import androidx.compose.material.icons.outlined.VideoLibrary
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.simon.youtubereader.R
import com.simon.youtubereader.ui.BottomBarConfig
import com.simon.youtubereader.ui.MainTab
import com.simon.youtubereader.ui.icon
import com.simon.youtubereader.ui.label
import com.simon.youtubereader.ui.rememberAppHaptic
import sh.calvin.reorderable.ReorderableColumn

/**
 * Navigation Bar settings page matching `folio-android-clean.html`:
 * vertical reorderable switch rows for visibility and ordering of the four
 * tabs (keeping at least one visible), followed by bottom-bar and Read Later
 * gesture switches. Changes apply immediately and persist locally.
 */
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
        SettingsTopBar(
            title = stringResource(R.string.bottom_bar_customize),
            onBack = onBack,
        )
        Column(
            modifier = Modifier
                .fillMaxSize()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp),
        ) {
            Spacer(Modifier.height(8.dp))
            SettingsGroupSection(
                title = stringResource(R.string.bottom_bar_tabs_section),
            ) {
                ReorderableColumn(
                    list = config.order,
                    onSettle = { fromIndex, toIndex ->
                        onConfigChange(config.move(fromIndex, toIndex))
                    },
                    onMove = { haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove) },
                    modifier = Modifier.fillMaxWidth(),
                    verticalArrangement = Arrangement.spacedBy(SettingsGroupItemSpacing),
                ) { index, tab, isDragging ->
                    key(tab.id) {
                        ReorderableItem {
                            val handleModifier = Modifier.draggableHandle(
                                onDragStarted = {
                                    haptics.performHapticFeedback(HapticFeedbackType.LongPress)
                                },
                                onDragStopped = {
                                    haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                                },
                            )
                            val rowDragModifier = Modifier.longPressDraggableHandle(
                                onDragStarted = {
                                    haptics.performHapticFeedback(HapticFeedbackType.LongPress)
                                },
                                onDragStopped = {
                                    haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                                },
                            )
                            val visible = config.isVisible(tab)
                            val canToggleOff = !(visible && config.visibleTabs.size == 1)
                            NavigationTabSwitchRow(
                                tab = tab,
                                index = index,
                                count = config.order.size,
                                visible = visible,
                                switchEnabled = canToggleOff,
                                dragging = isDragging,
                                handleModifier = handleModifier,
                                rowModifier = rowDragModifier,
                                onToggle = { onConfigChange(config.toggle(tab)) },
                            )
                        }
                    }
                }
            }
            Spacer(Modifier.height(10.dp))
            Text(
                text = stringResource(R.string.bottom_bar_customize_hint),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(horizontal = 4.dp),
            )
            if (config.visibleTabs.size == 1) {
                Spacer(Modifier.height(6.dp))
                Text(
                    text = stringResource(R.string.bottom_bar_keep_one),
                    style = MaterialTheme.typography.labelMedium,
                    color = MaterialTheme.colorScheme.tertiary,
                    modifier = Modifier.padding(horizontal = 4.dp),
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

@Composable
private fun NavigationTabSwitchRow(
    tab: MainTab,
    index: Int,
    count: Int,
    visible: Boolean,
    switchEnabled: Boolean,
    dragging: Boolean,
    handleModifier: Modifier,
    rowModifier: Modifier,
    onToggle: () -> Unit,
) {
    val elevation by animateDpAsState(
        targetValue = if (dragging) 6.dp else 0.dp,
        animationSpec = MaterialTheme.motionScheme.fastSpatialSpec(),
        label = "nav-row-elevation",
    )
    Surface(
        modifier = rowModifier.fillMaxWidth(),
        shape = groupItemShape(index, count),
        color = if (dragging) {
            MaterialTheme.colorScheme.surfaceContainerHigh
        } else {
            MaterialTheme.colorScheme.surfaceContainerLowest
        },
        contentColor = MaterialTheme.colorScheme.onSurface,
        border = androidx.compose.foundation.BorderStroke(
            1.dp,
            MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.65f),
        ),
        shadowElevation = elevation,
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = SettingsRowMinHeight)
                .padding(horizontal = SettingsRowHorizontalPadding, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Icon(
                imageVector = Icons.Filled.DragIndicator,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = handleModifier.testTag("dock-order-handle-${tab.id}").size(20.dp),
            )
            Spacer(Modifier.width(12.dp))
            Icon(
                imageVector = tab.icon(visible),
                contentDescription = null,
                tint = if (visible) {
                    MaterialTheme.colorScheme.onSurface
                } else {
                    MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.55f)
                },
                modifier = Modifier.size(22.dp),
            )
            Spacer(Modifier.width(14.dp))
            Text(
                text = tab.label(),
                style = MaterialTheme.typography.bodyLarge.copy(fontWeight = FontWeight.Medium),
                color = if (visible) {
                    MaterialTheme.colorScheme.onSurface
                } else {
                    MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.6f)
                },
                modifier = Modifier.weight(1f),
            )
            Spacer(Modifier.width(12.dp))
            Switch(
                checked = visible,
                enabled = switchEnabled,
                onCheckedChange = { onToggle() },
                colors = SwitchDefaults.colors(
                    uncheckedTrackColor = MaterialTheme.colorScheme.surfaceContainerHighest,
                    uncheckedBorderColor = MaterialTheme.colorScheme.outlineVariant,
                ),
            )
        }
    }
}
