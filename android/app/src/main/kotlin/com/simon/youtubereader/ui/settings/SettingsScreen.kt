package com.simon.youtubereader.ui.settings

import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Visibility
import androidx.compose.material.icons.filled.VisibilityOff
import androidx.compose.material.icons.outlined.AutoAwesome
import androidx.compose.material.icons.outlined.Contrast
import androidx.compose.material.icons.outlined.Folder
import androidx.compose.material.icons.outlined.FontDownload
import androidx.compose.material.icons.outlined.Language
import androidx.compose.material.icons.outlined.Palette
import androidx.compose.material.icons.outlined.PlayCircle
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material.icons.outlined.Smartphone
import androidx.compose.material.icons.outlined.TouchApp
import androidx.compose.material.icons.outlined.Translate
import androidx.compose.material.icons.outlined.Tune
import androidx.compose.material.icons.outlined.ViewAgenda
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LargeTopAppBar
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBarDefaults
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
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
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
import com.simon.youtubereader.data.AppearanceSettings
import com.simon.youtubereader.data.ColorPalettePreset
import com.simon.youtubereader.data.ColorSchemeStyle
import com.simon.youtubereader.data.ReadingFontStore
import com.simon.youtubereader.data.SyncRepository
import com.simon.youtubereader.data.ThemeMode
import com.simon.youtubereader.data.YouTubeKeyRefresh
import com.simon.youtubereader.data.YouTubeSettingsStore
import com.simon.youtubereader.data.YouTubeWorkScheduler
import com.simon.youtubereader.data.isDynamicColorSupported
import com.simon.youtubereader.ui.rememberAppHaptic
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

private val GroupOuterRadius = 20.dp
private val GroupInnerRadius = 4.dp
private val GroupItemSpacing = 2.dp

internal fun groupItemShape(index: Int, count: Int): Shape = when {
    count <= 1 -> RoundedCornerShape(GroupOuterRadius)
    index == 0 -> RoundedCornerShape(
        topStart = GroupOuterRadius,
        topEnd = GroupOuterRadius,
        bottomStart = GroupInnerRadius,
        bottomEnd = GroupInnerRadius,
    )
    index == count - 1 -> RoundedCornerShape(
        topStart = GroupInnerRadius,
        topEnd = GroupInnerRadius,
        bottomStart = GroupOuterRadius,
        bottomEnd = GroupOuterRadius,
    )
    else -> RoundedCornerShape(GroupInnerRadius)
}

@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun SettingsScreen(
    repository: SyncRepository,
    versionLabel: String,
    onPickFolder: () -> Unit,
    onRecreate: () -> Unit,
    onOpenCustomizeBottomBar: () -> Unit,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
    appearance: AppearanceSettings = AppearanceSettings(),
    onAppearanceChanged: (AppearanceSettings) -> Unit = {},
    onAiSettingsChanged: (AiSettings) -> Unit = {},
    youTubeRefreshing: Boolean = false,
    onYouTubeApiKeyChanged: (String) -> Unit = {},
) {
    val context = LocalContext.current
    val haptic = rememberAppHaptic()
    val scrollBehavior = TopAppBarDefaults.exitUntilCollapsedScrollBehavior()
    val dynamicSupported = isDynamicColorSupported(Build.VERSION.SDK_INT)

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

    fun updateAppearance(updated: AppearanceSettings) {
        haptic(HapticFeedbackType.TextHandleMove)
        onAppearanceChanged(updated)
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

    Scaffold(
        modifier = modifier
            .fillMaxSize()
            .nestedScroll(scrollBehavior.nestedScrollConnection),
        containerColor = MaterialTheme.colorScheme.surfaceContainerLowest,
        topBar = {
            LargeTopAppBar(
                title = { Text(stringResource(R.string.title_settings)) },
                navigationIcon = {
                    IconButton(onClick = onBack) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, stringResource(R.string.action_back))
                    }
                },
                colors = TopAppBarDefaults.topAppBarColors(
                    containerColor = MaterialTheme.colorScheme.surfaceContainerLowest,
                    scrolledContainerColor = MaterialTheme.colorScheme.surfaceContainerLow,
                ),
                scrollBehavior = scrollBehavior,
            )
        },
    ) { innerPadding ->
        LazyColumn(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding),
            contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(20.dp),
        ) {
            // 1. Theme & Color
            item {
                SettingsGroupSection(
                    title = stringResource(R.string.settings_theme_color_section),
                    icon = Icons.Outlined.Palette,
                ) {
                    SettingsCardBlock(shape = groupItemShape(0, 5)) {
                        Column(Modifier.fillMaxWidth().padding(16.dp)) {
                            Text(stringResource(R.string.settings_theme), style = MaterialTheme.typography.titleSmall)
                            Spacer(Modifier.height(10.dp))
                            FlowRow(
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                                verticalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                listOf(
                                    ThemeMode.SYSTEM to R.string.theme_system,
                                    ThemeMode.LIGHT to R.string.theme_light,
                                    ThemeMode.DARK to R.string.theme_dark,
                                ).forEach { (mode, labelRes) ->
                                    FilterChip(
                                        selected = appearance.themeMode == mode,
                                        onClick = { updateAppearance(appearance.copy(themeMode = mode)) },
                                        label = { Text(stringResource(labelRes)) },
                                        modifier = Modifier.heightIn(min = 48.dp),
                                    )
                                }
                            }
                        }
                    }
                    SettingsCardSwitch(
                        title = stringResource(R.string.settings_amoled_title),
                        subtitle = stringResource(R.string.settings_amoled_subtitle),
                        icon = Icons.Outlined.Contrast,
                        checked = appearance.amoledPureBlack,
                        shape = groupItemShape(1, 5),
                        onCheckedChange = { updateAppearance(appearance.copy(amoledPureBlack = it)) },
                    )
                    SettingsCardSwitch(
                        title = stringResource(R.string.settings_dynamic_color_title),
                        subtitle = if (dynamicSupported) {
                            stringResource(R.string.settings_dynamic_color_subtitle)
                        } else {
                            stringResource(R.string.settings_dynamic_color_unavailable)
                        },
                        icon = Icons.Outlined.AutoAwesome,
                        checked = appearance.dynamicColor && dynamicSupported,
                        enabled = dynamicSupported,
                        shape = groupItemShape(2, 5),
                        onCheckedChange = { updateAppearance(appearance.copy(dynamicColor = it)) },
                    )
                    SettingsCardBlock(shape = groupItemShape(3, 5)) {
                        Column(Modifier.fillMaxWidth().padding(16.dp)) {
                            Text(stringResource(R.string.settings_palette_title), style = MaterialTheme.typography.titleSmall)
                            Spacer(Modifier.height(12.dp))
                            FlowRow(
                                horizontalArrangement = Arrangement.spacedBy(12.dp),
                                verticalArrangement = Arrangement.spacedBy(12.dp),
                            ) {
                                ColorPalettePreset.entries.forEach { preset ->
                                    val selected = appearance.palette == preset && !(appearance.dynamicColor && dynamicSupported)
                                    val swatchColor = Color(preset.seedColorArgb)
                                    val label = stringResource(paletteLabelRes(preset))
                                    Column(
                                        horizontalAlignment = Alignment.CenterHorizontally,
                                        modifier = Modifier
                                            .width(64.dp)
                                            .clip(RoundedCornerShape(12.dp))
                                            .selectable(
                                                selected = selected,
                                                role = Role.RadioButton,
                                                onClick = {
                                                    updateAppearance(
                                                        appearance.copy(
                                                            palette = preset,
                                                            dynamicColor = false,
                                                        ),
                                                    )
                                                },
                                            )
                                            .padding(vertical = 6.dp),
                                    ) {
                                        Box(
                                            contentAlignment = Alignment.Center,
                                            modifier = Modifier
                                                .size(40.dp)
                                                .clip(CircleShape)
                                                .background(swatchColor)
                                                .then(
                                                    if (selected) {
                                                        Modifier.border(
                                                            width = 2.5.dp,
                                                            color = MaterialTheme.colorScheme.onSurface,
                                                            shape = CircleShape,
                                                        )
                                                    } else {
                                                        Modifier
                                                    },
                                                ),
                                        ) {
                                            if (selected) {
                                                Icon(
                                                    Icons.Filled.Check,
                                                    contentDescription = label,
                                                    tint = if (swatchColor.luminance() > 0.5f) Color.Black else Color.White,
                                                    modifier = Modifier.size(18.dp),
                                                )
                                            }
                                        }
                                        Spacer(Modifier.height(4.dp))
                                        Text(
                                            text = label,
                                            style = MaterialTheme.typography.labelSmall,
                                            color = if (selected) {
                                                MaterialTheme.colorScheme.onSurface
                                            } else {
                                                MaterialTheme.colorScheme.onSurfaceVariant
                                            },
                                            maxLines = 1,
                                        )
                                    }
                                }
                            }
                        }
                    }
                    SettingsCardBlock(shape = groupItemShape(4, 5)) {
                        Column(Modifier.fillMaxWidth().padding(16.dp)) {
                            Text(stringResource(R.string.settings_scheme_style_title), style = MaterialTheme.typography.titleSmall)
                            Spacer(Modifier.height(10.dp))
                            FlowRow(
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                                verticalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                ColorSchemeStyle.entries.forEach { style ->
                                    FilterChip(
                                        selected = appearance.schemeStyle == style,
                                        onClick = { updateAppearance(appearance.copy(schemeStyle = style)) },
                                        label = { Text(stringResource(schemeStyleLabelRes(style))) },
                                        modifier = Modifier.heightIn(min = 48.dp),
                                    )
                                }
                            }
                        }
                    }
                }
            }

            // 2. Motion & Feedback
            item {
                SettingsGroupSection(
                    title = stringResource(R.string.settings_motion_feedback_section),
                    icon = Icons.Outlined.Tune,
                ) {
                    SettingsCardSwitch(
                        title = stringResource(R.string.settings_reduce_motion_title),
                        subtitle = stringResource(R.string.settings_reduce_motion_subtitle),
                        icon = Icons.Outlined.Tune,
                        checked = appearance.reduceMotion,
                        shape = groupItemShape(0, 4),
                        onCheckedChange = { updateAppearance(appearance.copy(reduceMotion = it)) },
                    )
                    SettingsCardSwitch(
                        title = stringResource(R.string.settings_haptics_title),
                        subtitle = stringResource(R.string.settings_haptics_subtitle),
                        icon = Icons.Outlined.TouchApp,
                        checked = appearance.hapticsEnabled,
                        shape = groupItemShape(1, 4),
                        onCheckedChange = { onAppearanceChanged(appearance.copy(hapticsEnabled = it)) },
                    )
                    SettingsCardSwitch(
                        title = stringResource(R.string.settings_dock_follow_theme_title),
                        subtitle = stringResource(R.string.settings_dock_follow_theme_subtitle),
                        icon = Icons.Outlined.Palette,
                        checked = appearance.dockFollowTheme,
                        shape = groupItemShape(2, 4),
                        onCheckedChange = { onAppearanceChanged(appearance.copy(dockFollowTheme = it)) },
                    )
                    SettingsCardSwitch(
                        title = stringResource(R.string.settings_font_scale_13_title),
                        subtitle = stringResource(R.string.settings_font_scale_13_subtitle),
                        icon = Icons.Outlined.FontDownload,
                        checked = appearance.fontScale13,
                        shape = groupItemShape(3, 4),
                        onCheckedChange = { onAppearanceChanged(appearance.copy(fontScale13 = it)) },
                    )
                }
            }

            // 3. Reading & Font
            item {
                SettingsGroupSection(
                    title = stringResource(R.string.settings_reading),
                    icon = Icons.Outlined.FontDownload,
                ) {
                    SettingsCardBlock(shape = groupItemShape(0, 1)) {
                        Column(Modifier.fillMaxWidth().padding(16.dp)) {
                            Text(
                                stringResource(R.string.settings_reading_font),
                                style = MaterialTheme.typography.titleSmall,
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
                                modifier = Modifier.heightIn(min = 48.dp),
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
                                        modifier = Modifier.heightIn(min = 48.dp),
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
                                        modifier = Modifier.heightIn(min = 48.dp),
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
                                    status.rememberFailed -> stringResource(R.string.settings_font_remember_failed)
                                    status.rescanFailed -> stringResource(R.string.settings_font_rescan_failed)
                                    status.imported == 0 && status.skipped == 0 -> stringResource(R.string.settings_font_import_none)
                                    status.imported == 0 -> stringResource(R.string.settings_font_import_skipped, status.skipped)
                                    else -> pluralStringResource(
                                        R.plurals.settings_font_imported,
                                        status.imported,
                                        status.imported,
                                        status.skipped,
                                    )
                                }
                                Text(
                                    message,
                                    style = MaterialTheme.typography.bodySmall,
                                    color = if (failed) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                        }
                    }
                }
            }

            // 4. General
            item {
                SettingsGroupSection(
                    title = stringResource(R.string.settings_general),
                    icon = Icons.Outlined.Settings,
                ) {
                    SettingsCardBlock(shape = groupItemShape(0, 4)) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .heightIn(min = 72.dp)
                                .padding(horizontal = 16.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Icon(
                                Icons.Outlined.Folder,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.primary,
                                modifier = Modifier.size(22.dp),
                            )
                            Spacer(Modifier.width(14.dp))
                            Column(Modifier.weight(1f)) {
                                Text(stringResource(R.string.settings_sync_directory), style = MaterialTheme.typography.bodyLarge)
                                Text(
                                    if (repository.hasPermission) stringResource(R.string.sync_folder_selected)
                                    else stringResource(R.string.sync_folder_not_selected),
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                            Spacer(Modifier.width(8.dp))
                            FilledTonalButton(onClick = onPickFolder) {
                                Text(stringResource(R.string.settings_change))
                            }
                        }
                    }
                    SettingsCardBlock(shape = groupItemShape(1, 4)) {
                        Column(Modifier.fillMaxWidth().padding(16.dp)) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Icon(
                                    Icons.Outlined.Language,
                                    contentDescription = null,
                                    tint = MaterialTheme.colorScheme.primary,
                                    modifier = Modifier.size(20.dp),
                                )
                                Spacer(Modifier.width(10.dp))
                                Text(stringResource(R.string.settings_language), style = MaterialTheme.typography.titleSmall)
                            }
                            Spacer(Modifier.height(10.dp))
                            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                listOf("en" to "English", "zh" to "简体中文").forEach { (key, text) ->
                                    FilterChip(
                                        selected = language == key,
                                        onClick = {
                                            repository.language = key
                                            onRecreate()
                                        },
                                        label = { Text(text) },
                                        modifier = Modifier.heightIn(min = 48.dp),
                                    )
                                }
                            }
                        }
                    }
                    SettingsCardBlock(
                        shape = groupItemShape(2, 4),
                        onClick = onOpenCustomizeBottomBar,
                    ) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .heightIn(min = 64.dp)
                                .padding(horizontal = 16.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Icon(
                                Icons.Outlined.ViewAgenda,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.primary,
                                modifier = Modifier.size(22.dp),
                            )
                            Spacer(Modifier.width(14.dp))
                            Column(Modifier.weight(1f)) {
                                Text(
                                    stringResource(R.string.bottom_bar_customize),
                                    style = MaterialTheme.typography.bodyLarge,
                                )
                                Text(
                                    stringResource(R.string.bottom_bar_customize_subtitle),
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                            Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = null)
                        }
                    }
                    SettingsCardBlock(shape = groupItemShape(3, 4)) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .heightIn(min = 64.dp)
                                .padding(horizontal = 16.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Icon(
                                Icons.Outlined.Smartphone,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.primary,
                                modifier = Modifier.size(22.dp),
                            )
                            Spacer(Modifier.width(14.dp))
                            Column(Modifier.weight(1f)) {
                                Text(stringResource(R.string.settings_device_id), style = MaterialTheme.typography.bodyLarge)
                                Text(
                                    repository.deviceId,
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                        }
                    }
                }
            }

            // 5. YouTube
            item {
                SettingsGroupSection(
                    title = stringResource(R.string.settings_youtube),
                    icon = Icons.Outlined.PlayCircle,
                ) {
                    SettingsCardBlock(shape = groupItemShape(0, 2)) {
                        Column(Modifier.fillMaxWidth().padding(16.dp)) {
                            Text(stringResource(R.string.settings_api_key), style = MaterialTheme.typography.titleSmall)
                            Spacer(Modifier.height(8.dp))
                            OutlinedTextField(
                                value = streamSettings.apiKey,
                                onValueChange = { value ->
                                    val updated = streamSettings.copy(apiKey = value)
                                    streamSettings = updated
                                    streamStore.save(updated)
                                    if (value.isNotBlank()) {
                                        YouTubeWorkScheduler.schedule(
                                            context.applicationContext,
                                            updated.refreshMinutes.toLong(),
                                        )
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
                    }
                    SettingsCardBlock(shape = groupItemShape(1, 2)) {
                        SettingsChoiceContent(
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
                                    YouTubeWorkScheduler.schedule(
                                        context.applicationContext,
                                        updated.refreshMinutes.toLong(),
                                    )
                                }
                            },
                        )
                    }
                }
            }

            // 6. AI Provider
            item {
                SettingsGroupSection(
                    title = stringResource(R.string.settings_ai_section),
                    icon = Icons.Outlined.AutoAwesome,
                ) {
                    SettingsCardBlock(shape = groupItemShape(0, 5)) {
                        SettingsChoiceContent(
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
                    }
                    SettingsCardBlock(shape = groupItemShape(1, 5)) {
                        AiKeyRow(
                            title = stringResource(R.string.settings_ai_opencode_key),
                            value = aiSettings.openCodeGoApiKey,
                            active = aiSettings.provider == AiProviderId.OPENCODE_GO,
                            revealed = showOpenCodeKey,
                            onToggleReveal = { showOpenCodeKey = !showOpenCodeKey },
                            onValueChange = { updateAi(aiSettings.copy(openCodeGoApiKey = it)) },
                        )
                    }
                    SettingsCardBlock(shape = groupItemShape(2, 5)) {
                        AiModelRow(
                            title = stringResource(R.string.settings_ai_model),
                            keySet = aiSettings.openCodeGoApiKey.isNotBlank(),
                            load = openCodeModelLoad,
                            selectedModel = aiSettings.openCodeGoModel,
                            defaultModel = AiProviderId.OPENCODE_GO.defaultModel,
                            onSelect = { updateAi(aiSettings.copy(openCodeGoModel = it)) },
                            onRetry = { openCodeModelRetry++ },
                        )
                    }
                    SettingsCardBlock(shape = groupItemShape(3, 5)) {
                        AiKeyRow(
                            title = stringResource(R.string.settings_ai_deepseek_key),
                            value = aiSettings.deepSeekApiKey,
                            active = aiSettings.provider == AiProviderId.DEEPSEEK,
                            revealed = showDeepSeekKey,
                            onToggleReveal = { showDeepSeekKey = !showDeepSeekKey },
                            onValueChange = { updateAi(aiSettings.copy(deepSeekApiKey = it)) },
                        )
                    }
                    SettingsCardBlock(shape = groupItemShape(4, 5)) {
                        AiModelRow(
                            title = stringResource(R.string.settings_ai_model),
                            keySet = aiSettings.deepSeekApiKey.isNotBlank(),
                            load = deepSeekModelLoad,
                            selectedModel = aiSettings.deepSeekModel,
                            defaultModel = AiProviderId.DEEPSEEK.defaultModel,
                            onSelect = { updateAi(aiSettings.copy(deepSeekModel = it)) },
                            onRetry = { deepSeekModelRetry++ },
                        )
                    }
                }
            }

            // 7. AI Translation
            item {
                SettingsGroupSection(
                    title = stringResource(R.string.settings_ai_translation_section),
                    icon = Icons.Outlined.Translate,
                ) {
                    SettingsCardBlock(shape = groupItemShape(0, 3)) {
                        Column(
                            modifier = Modifier.fillMaxWidth().padding(16.dp),
                            verticalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween,
                            ) {
                                Text(stringResource(R.string.settings_ai_prompt), style = MaterialTheme.typography.titleSmall)
                                if (aiSettings.translationPrompt.trim().isNotEmpty()) {
                                    TextButton(
                                        onClick = {
                                            promptDraft = AiReadingDefaults.DEFAULT_TRANSLATION_PROMPT
                                            updateAi(aiSettings.copy(translationPrompt = ""))
                                        },
                                        modifier = Modifier.heightIn(min = 48.dp),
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
                    }
                    SettingsCardSwitch(
                        title = stringResource(R.string.settings_ai_auto_titles),
                        subtitle = stringResource(R.string.settings_ai_auto_titles_helper),
                        icon = null,
                        checked = aiSettings.autoTranslateTitles,
                        shape = groupItemShape(1, 3),
                        onCheckedChange = { updateAi(aiSettings.copy(autoTranslateTitles = it)) },
                    )
                    SettingsCardSwitch(
                        title = stringResource(R.string.settings_ai_auto_body),
                        subtitle = stringResource(R.string.settings_ai_auto_body_helper),
                        icon = null,
                        checked = aiSettings.autoTranslateBody,
                        shape = groupItemShape(2, 3),
                        onCheckedChange = { updateAi(aiSettings.copy(autoTranslateBody = it)) },
                    )
                }
            }

            // 8. Diagnostics (Batch 1B)
            item {
                SettingsCardBlock(shape = groupItemShape(0, 1)) {
                    DiagnosticsSection()
                }
            }

            // Version footer
            item {
                Text(
                    versionLabel,
                    style = MaterialTheme.typography.labelMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(horizontal = 8.dp, vertical = 12.dp),
                )
                Spacer(Modifier.height(24.dp))
            }
        }
    }
}

private fun paletteLabelRes(preset: ColorPalettePreset): Int = when (preset) {
    ColorPalettePreset.MIDNIGHT -> R.string.palette_midnight
    ColorPalettePreset.NORDIC -> R.string.palette_nordic
    ColorPalettePreset.FOREST -> R.string.palette_forest
    ColorPalettePreset.SUNSET -> R.string.palette_sunset
    ColorPalettePreset.ROSE -> R.string.palette_rose
    ColorPalettePreset.LAVENDER -> R.string.palette_lavender
    ColorPalettePreset.SLATE -> R.string.palette_slate
    ColorPalettePreset.OCEAN -> R.string.palette_ocean
}

private fun schemeStyleLabelRes(style: ColorSchemeStyle): Int = when (style) {
    ColorSchemeStyle.TONAL_SPOT -> R.string.scheme_style_tonal_spot
    ColorSchemeStyle.VIBRANT -> R.string.scheme_style_vibrant
    ColorSchemeStyle.EXPRESSIVE -> R.string.scheme_style_expressive
    ColorSchemeStyle.NEUTRAL -> R.string.scheme_style_neutral
}

@Composable
internal fun SettingsGroupSection(
    title: String,
    icon: ImageVector,
    content: @Composable ColumnScope.() -> Unit,
) {
    Column(modifier = Modifier.fillMaxWidth()) {
        Row(
            modifier = Modifier.padding(start = 8.dp, end = 8.dp, bottom = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Icon(
                imageVector = icon,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.primary,
                modifier = Modifier.size(18.dp),
            )
            Text(
                text = title,
                style = MaterialTheme.typography.labelLarge.copy(fontWeight = FontWeight.SemiBold),
                color = MaterialTheme.colorScheme.primary,
            )
        }
        Column(
            modifier = Modifier.fillMaxWidth(),
            verticalArrangement = Arrangement.spacedBy(GroupItemSpacing),
            content = content,
        )
    }
}

@Composable
private fun SettingsCardBlock(
    shape: Shape,
    onClick: (() -> Unit)? = null,
    content: @Composable () -> Unit,
) {
    Surface(
        modifier = Modifier
            .fillMaxWidth()
            .then(if (onClick != null) Modifier.clip(shape).clickable(onClick = onClick) else Modifier),
        shape = shape,
        color = MaterialTheme.colorScheme.surfaceContainer,
        contentColor = MaterialTheme.colorScheme.onSurface,
    ) {
        content()
    }
}

@Composable
internal fun SettingsCardSwitch(
    title: String,
    subtitle: String,
    icon: ImageVector?,
    checked: Boolean,
    shape: Shape,
    enabled: Boolean = true,
    onCheckedChange: (Boolean) -> Unit,
) {
    SettingsCardBlock(
        shape = shape,
        onClick = if (enabled) ({ onCheckedChange(!checked) }) else null,
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 64.dp)
                .padding(horizontal = 16.dp, vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            if (icon != null) {
                Icon(
                    imageVector = icon,
                    contentDescription = null,
                    tint = if (enabled) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.5f),
                    modifier = Modifier.size(22.dp),
                )
                Spacer(Modifier.width(14.dp))
            }
            Column(Modifier.weight(1f)) {
                Text(
                    title,
                    style = MaterialTheme.typography.bodyLarge,
                    color = if (enabled) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurface.copy(alpha = 0.5f),
                )
                Text(
                    subtitle,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            Spacer(Modifier.width(12.dp))
            Switch(
                checked = checked,
                enabled = enabled,
                onCheckedChange = onCheckedChange,
            )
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

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun SettingsChoiceContent(
    label: String,
    options: List<Pair<String, String>>,
    selected: String,
    onSelect: (String) -> Unit,
) {
    Column(Modifier.fillMaxWidth().padding(16.dp)) {
        Text(label, style = MaterialTheme.typography.titleSmall)
        Spacer(Modifier.height(10.dp))
        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            options.forEach { (key, text) ->
                FilterChip(
                    selected = selected == key,
                    onClick = { onSelect(key) },
                    label = { Text(text) },
                    modifier = Modifier.heightIn(min = 48.dp),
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
        modifier = Modifier.fillMaxWidth().padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(title, style = MaterialTheme.typography.titleSmall)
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
        modifier = Modifier.fillMaxWidth().padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Text(title, style = MaterialTheme.typography.titleSmall)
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
                TextButton(onClick = onRetry, modifier = Modifier.heightIn(min = 48.dp)) {
                    Text(stringResource(R.string.settings_ai_model_retry))
                }
            }
            load is AiModelLoad.Ready && load.models.isEmpty() -> {
                Text(
                    stringResource(R.string.settings_ai_model_empty),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                TextButton(onClick = onRetry, modifier = Modifier.heightIn(min = 48.dp)) {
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
