package com.simon.youtubereader.ui.settings

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.os.Debug
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.dp
import com.simon.youtubereader.R
import com.simon.youtubereader.data.DiagLog
import com.simon.youtubereader.ui.HoldToConfirmButton
import androidx.compose.foundation.layout.PaddingValues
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
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Text(
            text = stringResource(R.string.diag_memory_section),
            style = MaterialTheme.typography.titleSmall,
            color = MaterialTheme.colorScheme.primary,
        )
        Surface(
            color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.5f),
            shape = MaterialTheme.shapes.medium,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Column(
                modifier = Modifier.padding(12.dp),
                verticalArrangement = Arrangement.spacedBy(4.dp),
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
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            OutlinedButton(onClick = { refreshTick++ }) {
                Text(stringResource(R.string.diag_memory_refresh))
            }
        }

        Spacer(Modifier.height(4.dp))
        HorizontalDivider()
        Spacer(Modifier.height(4.dp))

        Text(
            text = stringResource(R.string.diag_log_section),
            style = MaterialTheme.typography.titleSmall,
            color = MaterialTheme.colorScheme.primary,
        )
        Text(
            text = stringResource(R.string.diag_log_hint),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            OutlinedButton(
                enabled = logEntries.isNotEmpty(),
                onClick = {
                    val clipboard = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
                    clipboard?.setPrimaryClip(ClipData.newPlainText("folio-diagnostics", DiagLog.Default.formatText()))
                    statusMessage = copiedText
                },
            ) {
                Text(stringResource(R.string.diag_log_copy))
            }
            HoldToConfirmButton(
                enabled = logEntries.isNotEmpty(),
                onConfirmed = {
                    DiagLog.Default.clear()
                    logEntries = emptyList()
                    statusMessage = clearedText
                },
                contentPadding = PaddingValues(horizontal = 16.dp, vertical = 10.dp),
            ) {
                Text(
                    text = stringResource(R.string.diag_log_hold_clear),
                    style = MaterialTheme.typography.labelLarge,
                )
            }
        }
        statusMessage?.let { msg ->
            Text(
                text = msg,
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        if (logEntries.isEmpty()) {
            Text(
                text = stringResource(R.string.diag_log_empty),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        } else {
            val recent = logEntries.takeLast(12).asReversed().joinToString("\n") { it.formatLine() }
            Surface(
                color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.4f),
                shape = MaterialTheme.shapes.small,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Text(
                    text = recent,
                    style = MaterialTheme.typography.labelSmall.copy(fontFamily = FontFamily.Monospace),
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(10.dp),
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
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Text(
            text = value,
            style = MaterialTheme.typography.bodySmall.copy(fontFamily = FontFamily.Monospace),
            color = MaterialTheme.colorScheme.onSurface,
        )
    }
}
