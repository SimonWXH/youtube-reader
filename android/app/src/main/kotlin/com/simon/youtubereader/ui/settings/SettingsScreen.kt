package com.simon.youtubereader.ui.settings

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material.icons.filled.Visibility
import androidx.compose.material.icons.filled.VisibilityOff
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.dp
import com.simon.youtubereader.R
import com.simon.youtubereader.data.AiClient
import com.simon.youtubereader.data.AiProviderId
import com.simon.youtubereader.data.AiReadingDefaults
import com.simon.youtubereader.data.AiSettings
import com.simon.youtubereader.data.AiSettingsStore
import com.simon.youtubereader.data.ReadingFontStore
import com.simon.youtubereader.data.SyncRepository
import com.simon.youtubereader.data.YouTubeKeyRefresh
import com.simon.youtubereader.data.YouTubeSettingsStore
import com.simon.youtubereader.data.YouTubeWorkScheduler
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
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
    onAiSettingsChanged: (AiSettings) -> Unit = {},
    youTubeRefreshing: Boolean = false,
    onYouTubeApiKeyChanged: (String) -> Unit = {},
) {
    val context = androidx.compose.ui.platform.LocalContext.current
    val streamStore = remember(context) { YouTubeSettingsStore(context.applicationContext) }
    var streamSettings by remember { mutableStateOf(streamStore.load()) }
    var lastRefreshedKey by remember { mutableStateOf(streamSettings.apiKey.trim()) }
    val aiStore = remember(context) { AiSettingsStore(context.applicationContext) }
    var aiSettings by remember { mutableStateOf(aiStore.load()) }
    var showOpenCodeKey by remember { mutableStateOf(false) }
    var showDeepSeekKey by remember { mutableStateOf(false) }
    var promptDraft by remember {
        mutableStateOf(
            aiSettings.translationPrompt.trim().ifEmpty { AiReadingDefaults.DEFAULT_TRANSLATION_PROMPT },
        )
    }
    LaunchedEffect(streamSettings.apiKey) {
        val key = streamSettings.apiKey.trim()
        if (key.isBlank()) {
            lastRefreshedKey = ""
            return@LaunchedEffect
        }
        if (!YouTubeKeyRefresh.shouldRefresh(lastRefreshedKey, key)) return@LaunchedEffect
        delay(450L)
        if (YouTubeKeyRefresh.shouldRefresh(lastRefreshedKey, key)) {
            lastRefreshedKey = key
            onYouTubeApiKeyChanged(key)
        }
    }
    val language = repository.language
    val theme = repository.darkMode
    val scope = rememberCoroutineScope()
    val fontStore = remember(context) { ReadingFontStore(context.applicationContext) }
    var importedFonts by remember { mutableStateOf(fontStore.importedFonts()) }
    var selectedFontId by remember { mutableStateOf(fontStore.selectedId()) }
    var fontImportStatus by remember { mutableStateOf<FontImportSummary?>(null) }
    var rememberedFolderLabel by remember { mutableStateOf(fontStore.rememberedFolderLabel()) }
    fun refreshImportedFonts() {
        importedFonts = fontStore.importedFonts()
        val current = selectedFontId
        if (current.isNotEmpty() && importedFonts.none { it.id == current }) {
            selectedFontId = ""
            fontStore.setSelected("")
        }
    }
    fun scanRememberedFolder() {
        scope.launch {
            val outcome = withContext(Dispatchers.IO) {
                val uri = fontStore.rememberedFolderUri()
                if (uri == null || !fontStore.hasRememberedFolderAccess(context.contentResolver)) {
                    null
                } else {
                    fontStore.importFolder(uri, context.contentResolver)
                }
            }
            if (outcome == null) {
                fontImportStatus = FontImportSummary(0, 0, rescanFailed = true)
            } else {
                refreshImportedFonts()
                fontImportStatus = FontImportSummary(outcome.imported, outcome.skipped)
            }
        }
    }
    val fontFolderLauncher = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocumentTree()) { uri ->
        if (uri != null) {
            scope.launch {
                val snapshot = withContext(Dispatchers.IO) {
                    // A newly chosen folder replaces the remembered grant instead
                    // of accumulating stale folder permissions in the system.
                    fontStore.forgetRememberedFolder(context.contentResolver)
                    val result = fontStore.importFolder(uri, context.contentResolver)
                    val remembered = fontStore.rememberFolder(uri, context.contentResolver)
                    FontFolderScan(
                        result = result,
                        remembered = remembered,
                        label = if (remembered) fontStore.rememberedFolderLabel() else "",
                    )
                }
                refreshImportedFonts()
                rememberedFolderLabel = snapshot.label
                fontImportStatus = FontImportSummary(
                    imported = snapshot.result.imported,
                    skipped = snapshot.result.skipped,
                    rememberFailed = !snapshot.remembered,
                )
            }
        }
    }

    fun updateAi(updated: AiSettings) {
        aiSettings = updated
        aiStore.save(updated)
        onAiSettingsChanged(updated)
    }

    val aiClient = remember { AiClient() }
    var openCodeModelRetry by remember { mutableStateOf(0) }
    var deepSeekModelRetry by remember { mutableStateOf(0) }
    val openCodeModelLoad = aiModelLoad(
        key = aiSettings.openCodeGoApiKey.trim(),
        retry = openCodeModelRetry,
        provider = AiProviderId.OPENCODE_GO,
        client = aiClient,
    )
    val deepSeekModelLoad = aiModelLoad(
        key = aiSettings.deepSeekApiKey.trim(),
        retry = deepSeekModelRetry,
        provider = AiProviderId.DEEPSEEK,
        client = aiClient,
    )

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
                        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                        keyboardActions = KeyboardActions(onDone = {
                            val key = streamSettings.apiKey.trim()
                            if (YouTubeKeyRefresh.shouldRefresh(lastRefreshedKey, key)) {
                                lastRefreshedKey = key
                                onYouTubeApiKeyChanged(key)
                            }
                        }),
                        modifier = Modifier.fillMaxWidth(),
                    )
                    Spacer(Modifier.height(4.dp))
                    Text(
                        when {
                            youTubeRefreshing -> stringResource(R.string.settings_api_key_refreshing)
                            streamSettings.apiKey.isBlank() -> stringResource(R.string.settings_api_key_missing)
                            else -> stringResource(R.string.settings_api_key_set)
                        },
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                HorizontalDivider()
            }
            item {
                SectionTitle(stringResource(R.string.settings_ai_section))
                SettingsChoice(
                    label = stringResource(R.string.settings_ai_provider),
                    options = listOf(
                        AiProviderId.OPENCODE_GO.wireName to stringResource(R.string.settings_ai_opencode_go),
                        AiProviderId.DEEPSEEK.wireName to stringResource(R.string.settings_ai_deepseek),
                    ),
                    selected = aiSettings.provider.wireName,
                    onSelect = { wire ->
                        updateAi(aiSettings.copy(provider = AiProviderId.fromWireName(wire)))
                    },
                )
                HorizontalDivider()
            }
            item {
                AiKeyRow(
                    title = stringResource(R.string.settings_ai_opencode_key),
                    value = aiSettings.openCodeGoApiKey,
                    active = aiSettings.provider == AiProviderId.OPENCODE_GO,
                    revealed = showOpenCodeKey,
                    onToggleReveal = { showOpenCodeKey = !showOpenCodeKey },
                    onValueChange = { updateAi(aiSettings.copy(openCodeGoApiKey = it)) },
                )
                HorizontalDivider()
            }
            item {
                AiModelRow(
                    title = stringResource(R.string.settings_ai_model),
                    keySet = aiSettings.openCodeGoApiKey.isNotBlank(),
                    load = openCodeModelLoad,
                    selectedModel = aiSettings.openCodeGoModel,
                    defaultModel = AiProviderId.OPENCODE_GO.defaultModel,
                    onSelect = { updateAi(aiSettings.copy(openCodeGoModel = it)) },
                    onRetry = { openCodeModelRetry++ },
                )
                HorizontalDivider()
            }
            item {
                AiKeyRow(
                    title = stringResource(R.string.settings_ai_deepseek_key),
                    value = aiSettings.deepSeekApiKey,
                    active = aiSettings.provider == AiProviderId.DEEPSEEK,
                    revealed = showDeepSeekKey,
                    onToggleReveal = { showDeepSeekKey = !showDeepSeekKey },
                    onValueChange = { updateAi(aiSettings.copy(deepSeekApiKey = it)) },
                )
                HorizontalDivider()
            }
            item {
                AiModelRow(
                    title = stringResource(R.string.settings_ai_model),
                    keySet = aiSettings.deepSeekApiKey.isNotBlank(),
                    load = deepSeekModelLoad,
                    selectedModel = aiSettings.deepSeekModel,
                    defaultModel = AiProviderId.DEEPSEEK.defaultModel,
                    onSelect = { updateAi(aiSettings.copy(deepSeekModel = it)) },
                    onRetry = { deepSeekModelRetry++ },
                )
                HorizontalDivider()
            }
            item {
                SectionTitle(stringResource(R.string.settings_ai_translation_section))
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 12.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Text(stringResource(R.string.settings_ai_prompt), style = MaterialTheme.typography.bodyLarge)
                        if (aiSettings.translationPrompt.trim().isNotEmpty()) {
                            TextButton(
                                onClick = {
                                    promptDraft = AiReadingDefaults.DEFAULT_TRANSLATION_PROMPT
                                    updateAi(aiSettings.copy(translationPrompt = ""))
                                },
                                modifier = Modifier.height(48.dp),
                            ) {
                                Text(stringResource(R.string.settings_ai_prompt_reset))
                            }
                        }
                    }
                    OutlinedTextField(
                        value = promptDraft,
                        onValueChange = { next ->
                            promptDraft = next
                            val trimmed = next.trim()
                            val stored = if (trimmed == AiReadingDefaults.DEFAULT_TRANSLATION_PROMPT.trim()) {
                                ""
                            } else {
                                next
                            }
                            updateAi(aiSettings.copy(translationPrompt = stored))
                        },
                        minLines = 3,
                        maxLines = 6,
                        modifier = Modifier.fillMaxWidth(),
                    )
                    Text(
                        text = stringResource(R.string.settings_ai_prompt_helper),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                HorizontalDivider()
            }
            item {
                AiSwitchRow(
                    title = stringResource(R.string.settings_ai_auto_titles),
                    subtitle = stringResource(R.string.settings_ai_auto_titles_helper),
                    checked = aiSettings.autoTranslateTitles,
                    onCheckedChange = { updateAi(aiSettings.copy(autoTranslateTitles = it)) },
                )
                HorizontalDivider()
            }
            item {
                AiSwitchRow(
                    title = stringResource(R.string.settings_ai_auto_body),
                    subtitle = stringResource(R.string.settings_ai_auto_body_helper),
                    checked = aiSettings.autoTranslateBody,
                    onCheckedChange = { updateAi(aiSettings.copy(autoTranslateBody = it)) },
                )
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
                    if (rememberedFolderLabel.isNotEmpty()) {
                        Spacer(Modifier.height(6.dp))
                        Text(
                            stringResource(R.string.settings_font_remembered, rememberedFolderLabel),
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Spacer(Modifier.height(4.dp))
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            OutlinedButton(
                                onClick = { scanRememberedFolder() },
                                modifier = Modifier.height(48.dp),
                            ) {
                                Text(stringResource(R.string.settings_font_rescan))
                            }
                            TextButton(
                                onClick = {
                                    scope.launch {
                                        withContext(Dispatchers.IO) {
                                            fontStore.forgetRememberedFolder(context.contentResolver)
                                        }
                                        rememberedFolderLabel = ""
                                        fontImportStatus = null
                                    }
                                },
                                modifier = Modifier.height(48.dp),
                            ) {
                                Text(stringResource(R.string.settings_font_forget))
                            }
                        }
                    }
                    Spacer(Modifier.height(8.dp))
                    Text(
                        stringResource(R.string.settings_font_helper),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    fontImportStatus?.let { status ->
                        Spacer(Modifier.height(6.dp))
                        val failed = status.rememberFailed || status.rescanFailed
                        val message = when {
                            status.rememberFailed ->
                                stringResource(R.string.settings_font_remember_failed)
                            status.rescanFailed ->
                                stringResource(R.string.settings_font_rescan_failed)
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
                            color = if (failed) {
                                MaterialTheme.colorScheme.error
                            } else {
                                MaterialTheme.colorScheme.onSurfaceVariant
                            },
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
                DiagnosticsSection()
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

private data class FontImportSummary(
    val imported: Int,
    val skipped: Int,
    val rememberFailed: Boolean = false,
    val rescanFailed: Boolean = false,
)

private data class FontFolderScan(
    val result: com.simon.youtubereader.data.FontImportResult,
    val remembered: Boolean,
    val label: String,
)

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

@Composable
private fun AiKeyRow(
    title: String,
    value: String,
    active: Boolean,
    revealed: Boolean,
    onToggleReveal: () -> Unit,
    onValueChange: (String) -> Unit,
) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(title, style = MaterialTheme.typography.bodyLarge)
            if (active) {
                Surface(
                    shape = RoundedCornerShape(8.dp),
                    color = MaterialTheme.colorScheme.secondaryContainer,
                ) {
                    Text(
                        text = stringResource(R.string.settings_ai_key_active),
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSecondaryContainer,
                        modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp),
                    )
                }
            }
        }
        OutlinedTextField(
            value = value,
            onValueChange = onValueChange,
            label = { Text(stringResource(R.string.settings_ai_key_hint)) },
            visualTransformation = if (revealed) VisualTransformation.None else PasswordVisualTransformation(),
            trailingIcon = {
                IconButton(onClick = onToggleReveal) {
                    Icon(
                        imageVector = if (revealed) Icons.Filled.VisibilityOff else Icons.Filled.Visibility,
                        contentDescription = stringResource(
                            if (revealed) R.string.settings_ai_key_hide else R.string.settings_ai_key_reveal,
                        ),
                    )
                }
            },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )
        Text(
            text = if (value.isBlank()) {
                stringResource(R.string.settings_ai_key_missing)
            } else {
                stringResource(R.string.settings_ai_key_helper)
            },
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

private sealed interface AiModelLoad {
    data object Loading : AiModelLoad
    data class Ready(val models: List<String>) : AiModelLoad
    data class Failed(val message: String) : AiModelLoad
}

/**
 * Fetches [provider]'s model list once its API key is set, after a short
 * debounce so typing makes one request; a new key or [retry] starts again.
 */
@Composable
private fun aiModelLoad(
    key: String,
    retry: Int,
    provider: AiProviderId,
    client: AiClient,
): AiModelLoad? {
    var load by remember(provider) { mutableStateOf<AiModelLoad?>(null) }
    LaunchedEffect(key, retry) {
        if (key.isEmpty()) {
            load = null
            return@LaunchedEffect
        }
        load = AiModelLoad.Loading
        delay(450L)
        load = try {
            val models = client.listModels(
                AiSettings(
                    provider = provider,
                    openCodeGoApiKey = if (provider == AiProviderId.OPENCODE_GO) key else "",
                    deepSeekApiKey = if (provider == AiProviderId.DEEPSEEK) key else "",
                ),
                provider,
            )
            AiModelLoad.Ready(models)
        } catch (e: kotlinx.coroutines.CancellationException) {
            throw e
        } catch (e: Exception) {
            AiModelLoad.Failed(e.message?.takeIf { m -> m.isNotBlank() } ?: e.toString())
        }
    }
    return load
}

@Composable
private fun AiModelRow(
    title: String,
    keySet: Boolean,
    load: AiModelLoad?,
    selectedModel: String,
    defaultModel: String,
    onSelect: (String) -> Unit,
    onRetry: () -> Unit,
) {
    val defaultLabel = stringResource(R.string.settings_ai_model_default, defaultModel)
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Text(title, style = MaterialTheme.typography.bodyLarge)
        when {
            !keySet -> Text(
                stringResource(R.string.settings_ai_model_need_key),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            load == null || load is AiModelLoad.Loading -> Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                CircularProgressIndicator(
                    modifier = Modifier.size(16.dp),
                    strokeWidth = 2.dp,
                )
                Text(
                    stringResource(R.string.settings_ai_model_loading),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            load is AiModelLoad.Failed -> {
                Text(
                    stringResource(R.string.settings_ai_model_failed, load.message),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.error,
                )
                TextButton(onClick = onRetry, modifier = Modifier.height(48.dp)) {
                    Text(stringResource(R.string.settings_ai_model_retry))
                }
            }
            load is AiModelLoad.Ready && load.models.isEmpty() -> {
                Text(
                    stringResource(R.string.settings_ai_model_empty),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                TextButton(onClick = onRetry, modifier = Modifier.height(48.dp)) {
                    Text(stringResource(R.string.settings_ai_model_retry))
                }
            }
            load is AiModelLoad.Ready -> {
                var expanded by remember { mutableStateOf(false) }
                val selected = selectedModel.trim()
                val display = selected.ifEmpty { defaultLabel }
                val options = buildList {
                    add("" to defaultLabel)
                    load.models.forEach { add(it to it) }
                    if (selected.isNotEmpty() && selected !in load.models) {
                        // A saved model the provider stopped listing stays visible so it can be changed.
                        add(selected to selected)
                    }
                }
                Box(Modifier.fillMaxWidth()) {
                    OutlinedTextField(
                        value = display,
                        onValueChange = {},
                        readOnly = true,
                        singleLine = true,
                        trailingIcon = {
                            Icon(Icons.Filled.ArrowDropDown, contentDescription = stringResource(R.string.settings_ai_model))
                        },
                        modifier = Modifier.fillMaxWidth(),
                    )
                    // A read-only field keeps its text selectable, so a transparent overlay takes the click.
                    Box(
                        Modifier
                            .matchParentSize()
                            .clickable(role = Role.DropdownList) { expanded = true },
                    )
                    DropdownMenu(expanded = expanded, onDismissRequest = { expanded = false }) {
                        options.forEach { (value, label) ->
                            DropdownMenuItem(
                                text = { Text(label) },
                                onClick = {
                                    expanded = false
                                    onSelect(value)
                                },
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun AiSwitchRow(
    title: String,
    subtitle: String,
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
) {
    ListItem(
        headlineContent = { Text(title) },
        supportingContent = { Text(subtitle) },
        trailingContent = {
            Switch(
                checked = checked,
                onCheckedChange = onCheckedChange,
            )
        },
        modifier = Modifier
            .fillMaxWidth()
            .clickable { onCheckedChange(!checked) },
    )
}
