package com.simon.youtubereader.ui.weread

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Undo
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.Button
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.simon.youtubereader.R
import com.simon.youtubereader.data.QuickShelveUndo
import com.simon.youtubereader.data.WereadBook
import com.simon.youtubereader.data.WereadCustomList
import com.simon.youtubereader.data.WereadMetricToggles
import com.simon.youtubereader.data.WereadShelfStatus

@Composable
fun wereadShelfStatusLabel(status: WereadShelfStatus): String = when (status) {
    WereadShelfStatus.INTERESTED -> stringResource(R.string.weread_status_interested)
    WereadShelfStatus.WANT -> stringResource(R.string.weread_status_want)
    WereadShelfStatus.READING -> stringResource(R.string.weread_status_reading)
    WereadShelfStatus.PAUSED -> stringResource(R.string.weread_status_paused)
    WereadShelfStatus.FINISHED -> stringResource(R.string.weread_status_finished)
    WereadShelfStatus.DNF -> stringResource(R.string.weread_status_dnf)
}

fun wereadShelfStatusColor(status: WereadShelfStatus): Color = when (status) {
    WereadShelfStatus.INTERESTED -> Color(0xFF7C3AED)
    WereadShelfStatus.WANT -> Color(0xFFD97706)
    WereadShelfStatus.READING -> Color(0xFF2563EB)
    WereadShelfStatus.PAUSED -> Color(0xFF64748B)
    WereadShelfStatus.FINISHED -> Color(0xFF059669)
    WereadShelfStatus.DNF -> Color(0xFFDC2626)
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun WereadShelfVisibilitySheet(
    visibleShelves: Set<WereadShelfStatus>,
    onToggle: (WereadShelfStatus) -> Unit,
    onDismiss: () -> Unit,
) {
    ModalBottomSheet(onDismissRequest = onDismiss) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 20.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text(
                    text = stringResource(R.string.weread_shelves_visibility_title),
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.SemiBold,
                )
                WereadBadge(
                    text = stringResource(R.string.weread_local_only_badge),
                    container = MaterialTheme.colorScheme.tertiaryContainer,
                    content = MaterialTheme.colorScheme.onTertiaryContainer,
                )
            }
            Text(
                text = stringResource(R.string.weread_shelves_visibility_desc),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            WereadShelfStatus.entries.forEach { status ->
                val enabled = status in visibleShelves
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(14.dp),
                    color = MaterialTheme.colorScheme.surfaceContainerLow,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                ) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 12.dp, vertical = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Box(
                            modifier = Modifier
                                .size(12.dp)
                                .clip(CircleShape)
                                .background(wereadShelfStatusColor(status)),
                        )
                        Spacer(Modifier.width(10.dp))
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                text = wereadShelfStatusLabel(status),
                                style = MaterialTheme.typography.bodyMedium,
                                fontWeight = FontWeight.Medium,
                            )
                            Text(
                                text = if (status.isCoreDefault) {
                                    stringResource(R.string.weread_shelf_core_hint)
                                } else {
                                    stringResource(R.string.weread_shelf_optional_hint)
                                },
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                        Switch(
                            checked = enabled,
                            onCheckedChange = { onToggle(status) },
                        )
                    }
                }
            }
            Spacer(Modifier.height(16.dp))
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun WereadListsSheet(
    lists: List<WereadCustomList>,
    targetBookId: String?,
    onToggleBookInList: (listId: String, bookId: String) -> Unit,
    onCreateList: (name: String, initialBookId: String?) -> Unit,
    onDismiss: () -> Unit,
) {
    var draftName by remember { mutableStateOf("") }
    ModalBottomSheet(onDismissRequest = onDismiss) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 20.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text(
                    text = if (targetBookId != null) {
                        stringResource(R.string.weread_lists_add_title)
                    } else {
                        stringResource(R.string.weread_lists_new_title)
                    },
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.SemiBold,
                )
                WereadBadge(
                    text = stringResource(R.string.weread_local_only_badge),
                    container = MaterialTheme.colorScheme.tertiaryContainer,
                    content = MaterialTheme.colorScheme.onTertiaryContainer,
                )
            }
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                OutlinedTextField(
                    value = draftName,
                    onValueChange = { draftName = it },
                    placeholder = { Text(stringResource(R.string.weread_lists_name_hint)) },
                    singleLine = true,
                    modifier = Modifier.weight(1f),
                )
                Button(
                    onClick = {
                        val name = draftName.trim()
                        if (name.isNotEmpty()) {
                            onCreateList(name, targetBookId)
                            draftName = ""
                        }
                    },
                    enabled = draftName.trim().isNotEmpty(),
                    modifier = Modifier.height(52.dp),
                ) {
                    Icon(Icons.Filled.Add, contentDescription = null, modifier = Modifier.size(18.dp))
                }
            }
            if (targetBookId != null) {
                if (lists.isEmpty()) {
                    WereadEmptyHint(stringResource(R.string.weread_lists_empty))
                } else {
                    lists.forEach { list ->
                        val included = targetBookId in list.bookIds
                        Surface(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(14.dp))
                                .clickable { onToggleBookInList(list.id, targetBookId) },
                            shape = RoundedCornerShape(14.dp),
                            color = if (included) MaterialTheme.colorScheme.primaryContainer
                            else MaterialTheme.colorScheme.surfaceContainerLow,
                            border = BorderStroke(
                                1.dp,
                                if (included) MaterialTheme.colorScheme.primary
                                else MaterialTheme.colorScheme.outlineVariant,
                            ),
                        ) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 14.dp, vertical = 12.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(
                                        text = list.name,
                                        style = MaterialTheme.typography.bodyMedium,
                                        fontWeight = if (included) FontWeight.SemiBold else FontWeight.Normal,
                                    )
                                    Text(
                                        text = stringResource(R.string.weread_lists_count, list.bookIds.size),
                                        style = MaterialTheme.typography.labelSmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                                if (included) {
                                    Icon(
                                        Icons.Filled.Check,
                                        contentDescription = null,
                                        tint = MaterialTheme.colorScheme.primary,
                                        modifier = Modifier.size(20.dp),
                                    )
                                }
                            }
                        }
                    }
                }
            }
            Spacer(Modifier.height(16.dp))
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun WereadMetricsSheet(
    toggles: WereadMetricToggles,
    onUpdate: (WereadMetricToggles) -> Unit,
    onDismiss: () -> Unit,
) {
    ModalBottomSheet(onDismissRequest = onDismiss) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 20.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text(
                    text = stringResource(R.string.weread_metrics_sheet_title),
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.SemiBold,
                )
                WereadBadge(
                    text = stringResource(R.string.weread_local_only_badge),
                    container = MaterialTheme.colorScheme.tertiaryContainer,
                    content = MaterialTheme.colorScheme.onTertiaryContainer,
                )
            }
            Text(
                text = stringResource(R.string.weread_metrics_truth_note),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            MetricToggleRow(
                label = stringResource(R.string.weread_metric_weekly),
                checked = toggles.weekly,
                onCheckedChange = { onUpdate(toggles.copy(weekly = it)) },
            )
            MetricToggleRow(
                label = stringResource(R.string.weread_metric_avg),
                checked = toggles.avg,
                onCheckedChange = { onUpdate(toggles.copy(avg = it)) },
            )
            MetricToggleRow(
                label = stringResource(R.string.weread_metric_recap),
                checked = toggles.recap,
                onCheckedChange = { onUpdate(toggles.copy(recap = it)) },
            )
            MetricToggleRow(
                label = stringResource(R.string.weread_metric_rate),
                checked = toggles.rate,
                onCheckedChange = { onUpdate(toggles.copy(rate = it)) },
            )
            Spacer(Modifier.height(16.dp))
        }
    }
}

@Composable
private fun MetricToggleRow(
    label: String,
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
) {
    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(14.dp),
        color = MaterialTheme.colorScheme.surfaceContainerLow,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 14.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = label,
                style = MaterialTheme.typography.bodyMedium,
                modifier = Modifier.weight(1f),
            )
            Switch(checked = checked, onCheckedChange = onCheckedChange)
        }
    }
}

@Composable
fun WereadQuickShelveOverlay(
    books: List<WereadBook>,
    startIndex: Int,
    lastUndo: QuickShelveUndo?,
    onAssign: (bookId: String, status: WereadShelfStatus) -> Unit,
    onRemoveOverride: (bookId: String) -> Unit,
    onUndo: () -> Unit,
    onClose: () -> Unit,
) {
    if (books.isEmpty()) {
        onClose()
        return
    }
    var index by remember(startIndex, books.size) {
        mutableStateOf(startIndex.coerceIn(0, (books.size - 1).coerceAtLeast(0)))
    }
    val book = books[index.coerceIn(0, books.lastIndex)]
    val glow = Brush.radialGradient(
        colors = listOf(
            MaterialTheme.colorScheme.primary.copy(alpha = 0.22f),
            Color.Transparent,
        ),
    )
    Surface(
        modifier = Modifier.fillMaxSize(),
        color = MaterialTheme.colorScheme.background,
    ) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .background(glow)
                .padding(horizontal = 16.dp, vertical = 20.dp),
            verticalArrangement = Arrangement.SpaceBetween,
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Column {
                    Text(
                        text = stringResource(R.string.weread_quick_shelve_title),
                        style = MaterialTheme.typography.titleMedium,
                        fontWeight = FontWeight.Bold,
                    )
                    Text(
                        text = "${index + 1} / ${books.size} · ${stringResource(R.string.weread_local_only_badge)}",
                        style = MaterialTheme.typography.labelSmall.copy(fontFeatureSettings = "tnum"),
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                IconButton(onClick = onClose) {
                    Icon(Icons.Filled.Close, contentDescription = stringResource(R.string.weread_dismiss))
                }
            }

            Column(
                modifier = Modifier.fillMaxWidth(),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                WereadCover(
                    title = wereadBookTitle(book),
                    coverUrl = book.coverUrl,
                    modifier = Modifier
                        .width(180.dp)
                        .aspectRatio(3f / 4f),
                    textStyle = MaterialTheme.typography.titleSmall,
                )
                Text(
                    text = wereadBookTitle(book),
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.SemiBold,
                    textAlign = TextAlign.Center,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                if (book.author.isNotBlank()) {
                    Text(
                        text = book.author,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }

            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                val statuses = WereadShelfStatus.entries
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    statuses.chunked(3).forEach { row ->
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            row.forEach { status ->
                                Surface(
                                    modifier = Modifier
                                        .weight(1f)
                                        .clip(RoundedCornerShape(14.dp))
                                        .clickable {
                                            onAssign(book.bookId, status)
                                            if (index < books.lastIndex) index++ else index = 0
                                        },
                                    shape = RoundedCornerShape(14.dp),
                                    color = MaterialTheme.colorScheme.surfaceContainerLow,
                                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                                ) {
                                    Column(
                                        modifier = Modifier.padding(vertical = 10.dp, horizontal = 4.dp),
                                        horizontalAlignment = Alignment.CenterHorizontally,
                                        verticalArrangement = Arrangement.spacedBy(4.dp),
                                    ) {
                                        Box(
                                            modifier = Modifier
                                                .size(10.dp)
                                                .clip(CircleShape)
                                                .background(wereadShelfStatusColor(status)),
                                        )
                                        Text(
                                            text = wereadShelfStatusLabel(status),
                                            style = MaterialTheme.typography.labelSmall,
                                            fontWeight = FontWeight.SemiBold,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    FilledTonalButton(
                        onClick = onUndo,
                        enabled = lastUndo != null,
                        modifier = Modifier.weight(1f).height(48.dp),
                    ) {
                        Icon(Icons.AutoMirrored.Filled.Undo, contentDescription = null, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(6.dp))
                        Text(stringResource(R.string.weread_quick_shelve_undo))
                    }
                    OutlinedButton(
                        onClick = {
                            onRemoveOverride(book.bookId)
                            if (index < books.lastIndex) index++ else index = 0
                        },
                        modifier = Modifier.weight(1f).height(48.dp),
                    ) {
                        Text(stringResource(R.string.weread_quick_shelve_remove))
                    }
                }
            }
        }
    }
}
