package com.simon.youtubereader.ui.settings

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.selection.selectable
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.ListItem
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import com.simon.youtubereader.R
import com.simon.youtubereader.data.ReadingFontStore
import com.simon.youtubereader.data.SyncRepository
import com.simon.youtubereader.data.YouTubeSettingsStore
import com.simon.youtubereader.data.YouTubeWorkScheduler
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SettingsScreen(
    repository: SyncRepository,
    versionLabel: String,
    onPickFolder: () -> Unit,
    onRecreate: () -> Unit,
    onOpenCustomizeBottomBar: () -> Unit,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val context = androidx.compose.ui.platform.LocalContext.current
    val streamStore = remember(context) { YouTubeSettingsStore(context.applicationContext) }
    var streamSettings by remember { mutableStateOf(streamStore.load()) }
    val language = repository.language
    val theme = repository.darkMode
    val scope = rememberCoroutineScope()
    val fontStore = remember(context) { ReadingFontStore(context.applicationContext) }
    var importedFonts by remember { mutableStateOf(fontStore.importedFonts()) }
    var selectedFontId by remember { mutableStateOf(fontStore.selectedId()) }
    var fontImportStatus by remember { mutableStateOf<FontImportSummary?>(null) }
    val fontFolderLauncher = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocumentTree()) { uri ->
        if (uri != null) {
            scope.launch {
                val result = withContext(Dispatchers.IO) {
                    fontStore.importFolder(uri, context.contentResolver)
                }
                importedFonts = fontStore.importedFonts()
                val current = selectedFontId
                if (current.isNotEmpty() && importedFonts.none { it.id == current }) {
                    selectedFontId = ""
                    fontStore.setSelected("")
                }
                fontImportStatus = FontImportSummary(result.imported, result.skipped)
            }
        }
    }

    Column(modifier = modifier.fillMaxSize()) {
        TopAppBar(
            title = { Text(stringResource(R.string.title_settings)) },
            navigationIcon = {
                IconButton(onClick = onBack) {
                    Icon(Icons.AutoMirrored.Filled.ArrowBack, stringResource(R.string.action_back))
                }
            },
        )
        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            verticalArrangement = Arrangement.spacedBy(0.dp),
        ) {
            item {
                SectionTitle(stringResource(R.string.settings_general))
                ListItem(
                    headlineContent = { Text(stringResource(R.string.settings_sync_directory)) },
                    supportingContent = {
                        Text(
                            if (repository.hasPermission) stringResource(R.string.sync_folder_selected)
                            else stringResource(R.string.sync_folder_not_selected),
                        )
                    },
                    trailingContent = {
                        androidx.compose.material3.FilledTonalButton(onClick = onPickFolder) {
                            Text(stringResource(R.string.settings_change))
                        }
                    },
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(72.dp),
                )
                HorizontalDivider()
            }
            item {
                SectionTitle(stringResource(R.string.settings_youtube))
                Column(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 12.dp)) {
                    Text(stringResource(R.string.settings_api_key), style = MaterialTheme.typography.bodyLarge)
                    Spacer(Modifier.height(8.dp))
                    OutlinedTextField(
                        value = streamSettings.apiKey,
                        onValueChange = { value ->
                            val updated = streamSettings.copy(apiKey = value)
                            streamSettings = updated
                            streamStore.save(updated)
                            if (value.isNotBlank()) {
                                YouTubeWorkScheduler.schedule(context.applicationContext, updated.refreshMinutes.toLong())
                            }
                        },
                        label = { Text(stringResource(R.string.settings_api_key_hint)) },
                        visualTransformation = PasswordVisualTransformation(),
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                    )
                    Spacer(Modifier.height(4.dp))
                    Text(
                        if (streamSettings.apiKey.isBlank()) stringResource(R.string.settings_api_key_missing)
                        else stringResource(R.string.settings_api_key_set),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                HorizontalDivider()
            }
            item {
                SettingsChoice(
                    label = stringResource(R.string.settings_refresh_interval),
                    options = listOf(
                        "60" to stringResource(R.string.refresh_interval_60),
                        "180" to stringResource(R.string.refresh_interval_180),
                        "360" to stringResource(R.string.refresh_interval_360),
                        "720" to stringResource(R.string.refresh_interval_720),
                    ),
                    selected = streamSettings.refreshMinutes.toString(),
                    onSelect = { minutes ->
                        val updated = streamSettings.copy(refreshMinutes = minutes.toInt())
                        streamSettings = updated
                        streamStore.save(updated)
                        if (updated.apiKey.isNotBlank()) {
                            YouTubeWorkScheduler.schedule(context.applicationContext, updated.refreshMinutes.toLong())
                        }
                    },
                )
                HorizontalDivider()
            }
            item {
                SettingsChoice(
                    label = stringResource(R.string.settings_language),
                    options = listOf("en" to "English", "zh" to "简体中文"),
                    selected = language,
                    onSelect = {
                        repository.language = it
                        onRecreate()
                    },
                )
                HorizontalDivider()
            }
            item {
                SettingsChoice(
                    label = stringResource(R.string.settings_theme),
                    options = listOf(
                        "system" to stringResource(R.string.theme_system),
                        "light" to stringResource(R.string.theme_light),
                        "dark" to stringResource(R.string.theme_dark),
                    ),
                    selected = theme,
                    onSelect = {
                        repository.darkMode = it
                        onRecreate()
                    },
                )
                HorizontalDivider()
            }
            item {
                SectionTitle(stringResource(R.string.settings_reading))
                Column(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 12.dp)) {
                    Text(
                        stringResource(R.string.settings_reading_font),
                        style = MaterialTheme.typography.bodyLarge,
                    )
                    Spacer(Modifier.height(4.dp))
                    val selectedName = importedFonts.firstOrNull { it.id == selectedFontId }?.name
                        ?: stringResource(R.string.settings_reading_font_default)
                    Text(
                        stringResource(R.string.settings_reading_font_current, selectedName),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Spacer(Modifier.height(8.dp))
                    FontChoiceRow(
                        label = stringResource(R.string.settings_reading_font_default),
                        supporting = stringResource(R.string.settings_reading_font_builtin),
                        selected = selectedFontId.isEmpty(),
                        onClick = {
                            selectedFontId = ""
                            fontStore.setSelected("")
                        },
                    )
                    importedFonts.forEach { font ->
                        FontChoiceRow(
                            label = font.name,
                            supporting = font.id,
                            selected = selectedFontId == font.id,
                            onClick = {
                                selectedFontId = font.id
                                fontStore.setSelected(font.id)
                            },
                        )
                    }
                    Spacer(Modifier.height(8.dp))
                    FilledTonalButton(
                        onClick = { fontFolderLauncher.launch(null) },
                        modifier = Modifier.height(48.dp),
                    ) {
                        Text(stringResource(R.string.settings_font_import))
                    }
                    Spacer(Modifier.height(8.dp))
                    Text(
                        stringResource(R.string.settings_font_helper),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    fontImportStatus?.let { status ->
                        Spacer(Modifier.height(6.dp))
                        val message = when {
                            status.imported == 0 && status.skipped == 0 ->
                                stringResource(R.string.settings_font_import_none)
                            status.imported == 0 ->
                                stringResource(R.string.settings_font_import_skipped, status.skipped)
                            else ->
                                pluralStringResource(
                                    R.plurals.settings_font_imported,
                                    status.imported,
                                    status.imported,
                                    status.skipped,
                                )
                        }
                        Text(
                            message,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
                HorizontalDivider()
            }
            item {
                ListItem(
                    headlineContent = { Text(stringResource(R.string.settings_device_id)) },
                    supportingContent = { Text(repository.deviceId) },
                    modifier = Modifier.fillMaxWidth().height(72.dp),
                )
                HorizontalDivider()
            }
            item {
                SectionTitle(stringResource(R.string.settings_bottom_bar))
                ListItem(
                    headlineContent = { Text(stringResource(R.string.bottom_bar_customize)) },
                    trailingContent = {
                        Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = null)
                    },
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(72.dp)
                        .clickable(onClick = onOpenCustomizeBottomBar),
                )
                HorizontalDivider()
            }
            item {
                Spacer(Modifier.height(24.dp))
                Text(
                    versionLabel,
                    style = MaterialTheme.typography.labelMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(horizontal = 16.dp),
                )
                Spacer(Modifier.height(32.dp))
            }
        }
    }
}

private data class FontImportSummary(val imported: Int, val skipped: Int)

@Composable
private fun FontChoiceRow(
    label: String,
    supporting: String?,
    selected: Boolean,
    onClick: () -> Unit,
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 48.dp)
            .selectable(selected = selected, onClick = onClick, role = Role.RadioButton)
            .padding(vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        RadioButton(selected = selected, onClick = null)
        Spacer(Modifier.height(0.dp))
        Column(Modifier.padding(start = 8.dp)) {
            Text(label, style = MaterialTheme.typography.bodyMedium)
            if (!supporting.isNullOrBlank()) {
                Text(
                    supporting,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
    }
}

@Composable
private fun SectionTitle(text: String) {
    Surface(color = MaterialTheme.colorScheme.surfaceContainerLow, modifier = Modifier.fillMaxWidth()) {
        Text(
            text,
            style = MaterialTheme.typography.labelLarge,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(horizontal = 16.dp, vertical = 12.dp),
        )
    }
}

@Composable
private fun SettingsChoice(
    label: String,
    options: List<Pair<String, String>>,
    selected: String,
    onSelect: (String) -> Unit,
) {
    Column(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 12.dp)) {
        Text(label, style = MaterialTheme.typography.bodyLarge)
        Spacer(Modifier.height(8.dp))
        androidx.compose.foundation.layout.Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            options.forEach { (key, text) ->
                FilterChip(
                    selected = selected == key,
                    onClick = { onSelect(key) },
                    label = { Text(text) },
                    modifier = Modifier.height(48.dp),
                )
            }
        }
    }
}
