package com.simon.youtubereader.ui.settings

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.os.Debug
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material3.Icon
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
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.simon.youtubereader.R
import com.simon.youtubereader.data.DiagLog
import java.util.Locale
import kotlinx.coroutines.delay

private data class AndroidMemorySnapshot(
    val totalPssMb: Float,
    val javaPssMb: Float,
    val nativePssMb: Float,
    val otherPssMb: Float,
    val runtimeUsedMb: Float,
    val runtimeMaxMb: Float,
)

private fun sampleAndroidMemory(): AndroidMemorySnapshot {
    val info = Debug.MemoryInfo()
    Debug.getMemoryInfo(info)
    val rt = Runtime.getRuntime()
    val usedBytes = (rt.totalMemory() - rt.freeMemory()).coerceAtLeast(0L)
    val maxBytes = rt.maxMemory().coerceAtLeast(0L)
    return AndroidMemorySnapshot(
        totalPssMb = info.totalPss / 1024f,
        javaPssMb = info.dalvikPss / 1024f,
        nativePssMb = info.nativePss / 1024f,
        otherPssMb = info.otherPss / 1024f,
        runtimeUsedMb = usedBytes / (1024f * 1024f),
        runtimeMaxMb = maxBytes / (1024f * 1024f),
    )
}

private fun formatMb(value: Float): String = String.format(Locale.US, "%.1f MB", value)

@Composable
fun DiagnosticsSection(
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    var mem by remember { mutableStateOf(sampleAndroidMemory()) }
    var refreshTick by remember { mutableIntStateOf(0) }
    var logEntries by remember { mutableStateOf(DiagLog.Default.entries()) }
    var statusMessage by remember { mutableStateOf<String?>(null) }

    LaunchedEffect(refreshTick) {
        while (true) {
            mem = sampleAndroidMemory()
            logEntries = DiagLog.Default.entries()
            delay(2_000L)
        }
    }

    val copiedText = stringResource(R.string.diag_log_copied)
    val clearedText = stringResource(R.string.diag_log_cleared)

    Column(
        modifier = modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = 6.dp, end = 2.dp, top = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(
                text = stringResource(R.string.diag_memory_section),
                style = MaterialTheme.typography.labelLarge.copy(fontSize = 12.sp, fontWeight = FontWeight.Medium),
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Box(
                modifier = Modifier
                    .clip(CircleShape)
                    .clickable { refreshTick++ }
                    .padding(horizontal = 8.dp, vertical = 4.dp),
            ) {
                Text(
                    text = stringResource(R.string.diag_memory_refresh),
                    style = MaterialTheme.typography.labelMedium.copy(fontSize = 12.sp, fontWeight = FontWeight.SemiBold),
                    color = MaterialTheme.colorScheme.primary,
                )
            }
        }
        Surface(
            color = MaterialTheme.colorScheme.surfaceContainerLowest,
            shape = RoundedCornerShape(20.dp),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Column(
                modifier = Modifier.padding(horizontal = 16.dp, vertical = 14.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                MemoryRow(stringResource(R.string.diag_memory_total_pss), formatMb(mem.totalPssMb))
                MemoryRow(stringResource(R.string.diag_memory_java_pss), formatMb(mem.javaPssMb))
                MemoryRow(stringResource(R.string.diag_memory_native_pss), formatMb(mem.nativePssMb))
                MemoryRow(stringResource(R.string.diag_memory_other_pss), formatMb(mem.otherPssMb))
                MemoryRow(
                    stringResource(R.string.diag_memory_jvm_heap),
                    "${formatMb(mem.runtimeUsedMb)} / ${formatMb(mem.runtimeMaxMb)}",
                )
            }
        }

        Spacer(Modifier.height(6.dp))
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = 6.dp, end = 2.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(
                text = stringResource(R.string.diag_log_section),
                style = MaterialTheme.typography.labelLarge.copy(fontSize = 12.sp, fontWeight = FontWeight.Medium),
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                Row(
                    modifier = Modifier
                        .clip(CircleShape)
                        .clickable(enabled = logEntries.isNotEmpty()) {
                            val clipboard = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
                            clipboard?.setPrimaryClip(
                                ClipData.newPlainText("folio-diagnostics", DiagLog.Default.formatText()),
                            )
                            statusMessage = copiedText
                        }
                        .padding(horizontal = 8.dp, vertical = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    val enabledColor = if (logEntries.isNotEmpty()) {
                        MaterialTheme.colorScheme.primary
                    } else {
                        MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.4f)
                    }
                    Icon(
                        imageVector = Icons.Outlined.ContentCopy,
                        contentDescription = null,
                        tint = enabledColor,
                        modifier = Modifier.size(14.dp),
                    )
                    Text(
                        text = stringResource(R.string.diag_log_copy),
                        style = MaterialTheme.typography.labelMedium.copy(fontSize = 12.sp, fontWeight = FontWeight.SemiBold),
                        color = enabledColor,
                    )
                }
                Surface(
                    onClick = {
                        DiagLog.Default.clear()
                        logEntries = emptyList()
                        statusMessage = clearedText
                    },
                    enabled = logEntries.isNotEmpty(),
                    shape = CircleShape,
                    color = MaterialTheme.colorScheme.surfaceContainerLowest,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                    modifier = Modifier.height(30.dp),
                ) {
                    Box(
                        modifier = Modifier.padding(horizontal = 10.dp),
                        contentAlignment = Alignment.Center,
                    ) {
                        Text(
                            text = stringResource(R.string.diag_log_clear),
                            style = MaterialTheme.typography.labelMedium.copy(fontSize = 12.sp, fontWeight = FontWeight.SemiBold),
                            color = if (logEntries.isNotEmpty()) {
                                MaterialTheme.colorScheme.onSurfaceVariant
                            } else {
                                MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.4f)
                            },
                        )
                    }
                }
            }
        }
        Text(
            text = stringResource(R.string.diag_log_hint),
            style = MaterialTheme.typography.bodySmall.copy(fontSize = 11.sp, lineHeight = 16.sp),
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(horizontal = 4.dp),
        )
        statusMessage?.let { msg ->
            Text(
                text = msg,
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(horizontal = 4.dp),
            )
        }
        val logText = if (logEntries.isEmpty()) {
            stringResource(R.string.diag_log_empty)
        } else {
            logEntries.asReversed().joinToString("\n") { it.formatLine() }
        }
        Surface(
            color = MaterialTheme.colorScheme.surfaceContainer,
            shape = RoundedCornerShape(16.dp),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Box(
                modifier = Modifier
                    .heightIn(max = 180.dp)
                    .verticalScroll(rememberScrollState()),
            ) {
                Text(
                    text = logText,
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontFamily = FontFamily.Monospace,
                        fontSize = 10.5.sp,
                        lineHeight = 16.sp,
                    ),
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(12.dp),
                )
            }
        }
    }
}

@Composable
private fun MemoryRow(label: String, value: String) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.bodySmall.copy(fontSize = 12.5.sp),
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Text(
            text = value,
            style = MaterialTheme.typography.bodySmall.copy(
                fontFamily = FontFamily.Monospace,
                fontSize = 12.5.sp,
                fontFeatureSettings = "tnum",
            ),
            color = MaterialTheme.colorScheme.onSurface,
        )
    }
}
