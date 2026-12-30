package com.simon.youtubereader.ui.settings

import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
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
import androidx.compose.material.icons.outlined.Key
import androidx.compose.material.icons.outlined.Translate
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Visibility
import androidx.compose.material.icons.filled.VisibilityOff
import androidx.compose.material.icons.outlined.AutoAwesome
import androidx.compose.material.icons.outlined.Contrast
import androidx.compose.material.icons.outlined.Folder
import androidx.compose.material.icons.outlined.FontDownload
import androidx.compose.material.icons.outlined.Info
import androidx.compose.material.icons.outlined.Language
import androidx.compose.material.icons.outlined.Palette
import androidx.compose.material.icons.outlined.PlayCircle
import androidx.compose.material.icons.outlined.Smartphone
import androidx.compose.material.icons.outlined.TouchApp
import androidx.compose.material.icons.outlined.Translate
import androidx.compose.material.icons.outlined.Tune
import androidx.compose.material.icons.outlined.ViewAgenda
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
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
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.simon.youtubereader.R
import com.simon.youtubereader.data.AiClient
import com.simon.youtubereader.data.AiProviderId
import com.simon.youtubereader.data.AiReadingDefaults
import com.simon.youtubereader.data.AiSettings
import com.simon.youtubereader.data.AiSummaryLength
import com.simon.youtubereader.data.AppearanceSettings
import com.simon.youtubereader.data.ColorPalettePreset
import com.simon.youtubereader.data.ColorSchemeStyle
import com.simon.youtubereader.data.ImportedFont
import com.simon.youtubereader.data.ThemeMode
import com.simon.youtubereader.ui.errorShake
import kotlinx.coroutines.delay

internal data class FontImportSummary(
    val imported: Int,
    val skipped: Int,
    val rememberFailed: Boolean = false,
    val rescanFailed: Boolean = false,
)

internal sealed interface AiModelLoad {
    data object Loading : AiModelLoad
    data class Ready(val models: List<String>) : AiModelLoad
    data class Failed(val message: String) : AiModelLoad
}

@Composable
internal fun aiModelLoad(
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

/** Settings Home: 4 grouped sections leading to 7 independent full-screen subpages. */
@Composable
internal fun SettingsHomeContent(
    versionLabel: String,
    hasSyncPermission: Boolean,
    apiKeySet: Boolean,
    language: String,
    themeMode: ThemeMode,
    onNavigate: (SettingsRoute) -> Unit,
    onOpenDock: () -> Unit,
) {
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(20.dp),
    ) {
        // 1. Content & Sync
        item {
            SettingsGroupSection(
                title = stringResource(R.string.settings_cat_content_sync),
                icon = Icons.Outlined.Folder,
            ) {
                SettingsNavRow(
                    title = stringResource(R.string.settings_sub_sync_title),
                    subtitle = stringResource(R.string.settings_sub_sync_desc),
                    icon = Icons.Outlined.Folder,
                    shape = groupItemShape(0, 3),
                    trailingText = stringResource(
                        if (hasSyncPermission) R.string.sync_folder_selected else R.string.sync_folder_not_selected,
                    ),
                    onClick = { onNavigate(SettingsRoute.Sync) },
                )
                SettingsNavRow(
                    title = stringResource(R.string.settings_sub_dock_title),
                    subtitle = stringResource(R.string.settings_sub_dock_desc),
                    icon = Icons.Outlined.ViewAgenda,
                    shape = groupItemShape(1, 3),
                    onClick = onOpenDock,
                )
                SettingsNavRow(
                    title = stringResource(R.string.settings_sub_reading_title),
                    subtitle = stringResource(R.string.settings_sub_reading_desc),
                    icon = Icons.Outlined.FontDownload,
                    shape = groupItemShape(2, 3),
                    onClick = { onNavigate(SettingsRoute.Reading) },
                )
            }
        }

        // 2. AI & API
        item {
            SettingsGroupSection(
                title = stringResource(R.string.settings_cat_ai_api),
                icon = Icons.Outlined.AutoAwesome,
            ) {
                SettingsNavRow(
                    title = stringResource(R.string.settings_sub_api_title),
                    subtitle = stringResource(R.string.settings_sub_api_desc),
                    icon = Icons.Outlined.Key,
                    shape = groupItemShape(0, 2),
                    trailingText = stringResource(
                        if (apiKeySet) R.string.settings_api_key_set else R.string.settings_api_key_missing,
                    ),
                    onClick = { onNavigate(SettingsRoute.Api) },
                )
                SettingsNavRow(
                    title = stringResource(R.string.settings_sub_ai_title),
                    subtitle = stringResource(R.string.settings_sub_ai_desc),
                    icon = Icons.Outlined.AutoAwesome,
                    shape = groupItemShape(1, 2),
                    onClick = { onNavigate(SettingsRoute.Ai) },
                )
            }
        }

        // 3. Appearance & Language
        item {
            SettingsGroupSection(
                title = stringResource(R.string.settings_cat_appearance_language),
                icon = Icons.Outlined.Palette,
            ) {
                SettingsNavRow(
                    title = stringResource(R.string.settings_sub_appearance_title),
                    subtitle = stringResource(R.string.settings_sub_appearance_desc),
                    icon = Icons.Outlined.Palette,
                    shape = groupItemShape(0, 2),
                    trailingText = stringResource(themeLabelRes(themeMode)),
                    onClick = { onNavigate(SettingsRoute.Appearance) },
                )
                SettingsNavRow(
                    title = stringResource(R.string.settings_language),
                    subtitle = if (language == "zh") "简体中文" else "English",
                    icon = Icons.Outlined.Translate,
                    shape = groupItemShape(1, 2),
                    trailingText = if (language == "zh") "简体中文" else "English",
                    onClick = { onNavigate(SettingsRoute.Appearance) },
                )
            }
        }

        // 4. About
        item {
            SettingsGroupSection(
                title = stringResource(R.string.settings_cat_about),
                icon = Icons.Outlined.Info,
            ) {
                SettingsNavRow(
                    title = stringResource(R.string.settings_sub_about_title),
                    subtitle = stringResource(R.string.settings_sub_about_desc),
                    icon = Icons.Outlined.Info,
                    shape = groupItemShape(0, 1),
                    trailingText = versionLabel,
                    onClick = { onNavigate(SettingsRoute.About) },
                )
            }
        }

        item { Spacer(Modifier.height(24.dp)) }
    }
}

/** Subpage 1: Sync & Data */
@Composable
internal fun SyncSettingsSubpage(
    hasPermission: Boolean,
    deviceId: String,
    onPickFolder: () -> Unit,
) {
    var showSyncStatusSheet by remember { mutableStateOf(false) }
    val zh = androidx.compose.ui.platform.LocalConfiguration.current.locales[0]?.language == "zh"
    if (showSyncStatusSheet) {
        com.simon.youtubereader.ui.SyncStatusSheet(
            lastSyncLabel = if (hasPermission) (if (zh) "已就绪" else "Ready") else (if (zh) "未配置" else "Not configured"),
            channelCount = 0,
            syncPathLabel = if (hasPermission) stringResource(R.string.sync_folder_selected)
            else stringResource(R.string.sync_folder_not_selected),
            onRefreshNow = onPickFolder,
            onDismiss = { showSyncStatusSheet = false },
        )
    }
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        item {
            SettingsGroupSection(title = stringResource(R.string.settings_sub_sync_title)) {
                SettingsCardBlock(shape = groupItemShape(0, 2), onClick = onPickFolder) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(min = SettingsRowMinHeight)
                            .padding(horizontal = SettingsRowHorizontalPadding, vertical = SettingsRowVerticalPadding),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(
                            Icons.Outlined.Folder,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.size(22.dp),
                        )
                        Spacer(Modifier.width(14.dp))
                        Column(Modifier.weight(1f)) {
                            Text(stringResource(R.string.settings_sync_directory), style = MaterialTheme.typography.bodyLarge)
                            Text(
                                if (hasPermission) stringResource(R.string.sync_folder_selected)
                                else stringResource(R.string.sync_folder_not_selected),
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                        Spacer(Modifier.width(8.dp))
                        TextButton(onClick = onPickFolder) {
                            Text(stringResource(R.string.settings_change))
                        }
                    }
                }
                SettingsCardBlock(shape = groupItemShape(1, 2), onClick = { showSyncStatusSheet = true }) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(min = SettingsRowMinHeight)
                            .padding(horizontal = SettingsRowHorizontalPadding, vertical = SettingsRowVerticalPadding),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(
                            Icons.Outlined.Info,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.size(22.dp),
                        )
                        Spacer(Modifier.width(14.dp))
                        Column(Modifier.weight(1f)) {
                            Text(stringResource(R.string.settings_sync_last_sync), style = MaterialTheme.typography.bodyLarge)
                            Text(
                                stringResource(R.string.settings_sync_lock_ready),
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
            }
        }
        item {
            SettingsGroupSection(title = stringResource(R.string.settings_device_id)) {
                SettingsCardBlock(shape = groupItemShape(0, 2)) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(min = SettingsRowMinHeight)
                            .padding(horizontal = SettingsRowHorizontalPadding, vertical = SettingsRowVerticalPadding),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(
                            Icons.Outlined.TouchApp,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.size(22.dp),
                        )
                        Spacer(Modifier.width(14.dp))
                        Column(Modifier.weight(1f)) {
                            Text(stringResource(R.string.settings_sync_weread_pairing), style = MaterialTheme.typography.bodyLarge)
                            Text(
                                stringResource(R.string.settings_sync_weread_hint),
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
                SettingsCardBlock(shape = groupItemShape(1, 2), onClick = { showSyncStatusSheet = true }) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(min = SettingsRowMinHeight)
                            .padding(horizontal = SettingsRowHorizontalPadding, vertical = SettingsRowVerticalPadding),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(
                            Icons.Outlined.Smartphone,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.size(22.dp),
                        )
                        Spacer(Modifier.width(14.dp))
                        Column(Modifier.weight(1f)) {
                            Text(stringResource(R.string.settings_device_id), style = MaterialTheme.typography.bodyLarge)
                            Text(
                                deviceId,
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
            }
        }
    }
}

/** Subpage 3: Reading Fonts */
@Composable
internal fun ReadingSettingsSubpage(
    importedFonts: List<ImportedFont>,
    selectedFontId: String,
    rememberedFolderLabel: String,
    fontImportStatus: FontImportSummary?,
    onSelectFont: (String) -> Unit,
    onImportFolder: () -> Unit,
    onRescanFolder: () -> Unit,
    onForgetFolder: () -> Unit,
) {
    val zh = androidx.compose.ui.platform.LocalConfiguration.current.locales[0]?.language == "zh"
    val builtinFonts = listOf(
        Triple(
            "builtin:lxgw",
            if (zh) "霞鹜文楷" else "LXGW WenKai",
            if (zh) "温润手写楷体，适合长文慢读" else "Warm humanist kai typeface for calm long-form reading",
        ),
        Triple(
            "builtin:sarasa",
            if (zh) "更纱黑体" else "Sarasa Gothic",
            if (zh) "清晰均衡的中英混排黑体" else "Crisp balanced CJK + Latin sans-serif",
        ),
        Triple(
            "builtin:serif",
            if (zh) "人文衬线" else "Humanist Serif",
            if (zh) "经典纸书质感衬线字体" else "Classic print-like serif typeface",
        ),
        Triple(
            "builtin:mono",
            if (zh) "等宽排版" else "Monospace",
            if (zh) "适合代码、摘录与技术文档" else "Best suited for code, excerpts, and technical docs",
        ),
    )

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        item {
            Column(verticalArrangement = Arrangement.spacedBy(SettingsGroupItemSpacing)) {
                builtinFonts.forEachIndexed { idx, (id, label, desc) ->
                    val selected = selectedFontId == id || (id == "builtin:lxgw" && selectedFontId.isEmpty())
                    SettingsCardBlock(
                        shape = groupItemShape(idx, builtinFonts.size),
                        onClick = { onSelectFont(id) },
                    ) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .heightIn(min = SettingsRowMinHeight)
                                .padding(horizontal = SettingsRowHorizontalPadding, vertical = SettingsRowVerticalPadding),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                Text(
                                    text = label,
                                    style = MaterialTheme.typography.bodyLarge,
                                    fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                                )
                                Text(
                                    text = desc,
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                            if (selected) {
                                Icon(
                                    imageVector = androidx.compose.material.icons.Icons.Filled.Check,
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
        item {
            Text(
                text = if (zh) {
                    "默认英文使用内置 Geist，中文优先霞鹜文楷 → 更纱黑体 → 系统字体；导入的 .ttf / .otf 字体同样保留该回落链，防止缺字。"
                } else {
                    "Latin uses bundled Geist; CJK falls back through LXGW WenKai → Sarasa Gothic → system font. Imported .ttf / .otf fonts preserve the same fallback chain."
                },
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(horizontal = 4.dp),
            )
        }
        item {
            SettingsGroupSection(
                title = if (zh) "已导入字体" else "Imported fonts",
            ) {
                SettingsCardBlock(shape = groupItemShape(0, 1)) {
                    Column(Modifier.fillMaxWidth().padding(16.dp)) {
                        val groupedFonts = remember(importedFonts) {
                            importedFonts.groupBy { it.name.trim() }
                                .entries
                                .sortedBy { it.key.lowercase() }
                        }
                        groupedFonts.forEach { (familyName, variants) ->
                            val primary = variants.firstOrNull {
                                it.id.contains("regular", ignoreCase = true)
                            } ?: variants.first()
                            val isSelected = variants.any { it.id == selectedFontId }
                            val supportingText = if (variants.size > 1) {
                                pluralStringResource(
                                    R.plurals.settings_font_weights,
                                    variants.size,
                                    variants.size,
                                )
                            } else {
                                null
                            }
                            FontChoiceRow(
                                label = familyName,
                                supporting = supportingText,
                                selected = isSelected,
                                onClick = { onSelectFont(primary.id) },
                            )
                        }
                        Spacer(Modifier.height(8.dp))
                        FilledTonalButton(
                            onClick = onImportFolder,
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
                                    onClick = onRescanFolder,
                                    modifier = Modifier.heightIn(min = 48.dp),
                                ) {
                                    Text(stringResource(R.string.settings_font_rescan))
                                }
                                TextButton(
                                    onClick = onForgetFolder,
                                    modifier = Modifier.heightIn(min = 48.dp),
                                ) {
                                    Text(stringResource(R.string.settings_font_forget))
                                }
                            }
                        }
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
        item { Spacer(Modifier.height(24.dp)) }
    }
}

/** Subpage 4: API Configuration (YouTube + LLM) */
@Composable
internal fun ApiSettingsSubpage(
    apiKey: String,
    refreshMinutes: Int,
    youTubeRefreshing: Boolean,
    onApiKeyChange: (String) -> Unit,
    onApiKeyDone: () -> Unit,
    onRefreshMinutesChange: (Int) -> Unit,
) {
    val zh = androidx.compose.ui.platform.LocalConfiguration.current.locales[0]?.language == "zh"
    var revealYtKey by remember { mutableStateOf(false) }
    var llmProvider by remember { mutableStateOf("OpenCode Go") }
    var llmBaseUrl by remember { mutableStateOf("") }
    var llmApiKey by remember { mutableStateOf("") }
    var llmModel by remember { mutableStateOf("gpt-4o-mini") }
    var revealLlmKey by remember { mutableStateOf(false) }

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(20.dp),
    ) {
        item {
            SettingsGroupSection(
                title = stringResource(R.string.settings_youtube),
                icon = Icons.Outlined.PlayCircle,
            ) {
                SettingsCardBlock(shape = groupItemShape(0, 2)) {
                    Column(
                        modifier = Modifier.fillMaxWidth().padding(16.dp),
                        verticalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Text(
                                text = stringResource(R.string.settings_api_key),
                                style = MaterialTheme.typography.titleSmall,
                            )
                            Surface(
                                shape = CircleShape,
                                color = if (apiKey.isBlank()) MaterialTheme.colorScheme.surfaceContainerHigh
                                else MaterialTheme.colorScheme.secondaryContainer,
                            ) {
                                Text(
                                    text = if (apiKey.isBlank()) {
                                        if (zh) "未配置" else "Not configured"
                                    } else {
                                        if (zh) "已配置" else "Configured"
                                    },
                                    style = MaterialTheme.typography.labelSmall,
                                    color = if (apiKey.isBlank()) MaterialTheme.colorScheme.onSurfaceVariant
                                    else MaterialTheme.colorScheme.onSecondaryContainer,
                                    modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp),
                                )
                            }
                        }
                        OutlinedTextField(
                            value = apiKey,
                            onValueChange = onApiKeyChange,
                            label = { Text(stringResource(R.string.settings_api_key_hint)) },
                            visualTransformation = if (revealYtKey) VisualTransformation.None else PasswordVisualTransformation(),
                            trailingIcon = {
                                IconButton(onClick = { revealYtKey = !revealYtKey }) {
                                    Icon(
                                        imageVector = if (revealYtKey) Icons.Filled.VisibilityOff else Icons.Filled.Visibility,
                                        contentDescription = stringResource(
                                            if (revealYtKey) R.string.settings_ai_key_hide else R.string.settings_ai_key_reveal,
                                        ),
                                    )
                                }
                            },
                            singleLine = true,
                            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                            keyboardActions = KeyboardActions(onDone = { onApiKeyDone() }),
                            modifier = Modifier.fillMaxWidth(),
                        )
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                when {
                                    youTubeRefreshing -> stringResource(R.string.settings_api_key_refreshing)
                                    apiKey.isBlank() -> stringResource(R.string.settings_api_key_missing)
                                    else -> if (zh) "已保存于本机加密存储" else "Saved in local encrypted storage"
                                },
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                            Text(
                                text = if (zh) "配额 -- / 10,000" else "Quota -- / 10,000",
                                style = MaterialTheme.typography.labelSmall.copy(fontFeatureSettings = "tnum"),
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .height(4.dp)
                                .clip(CircleShape)
                                .background(MaterialTheme.colorScheme.surfaceContainerHigh),
                        )
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            OutlinedButton(
                                onClick = { onApiKeyChange("") },
                                enabled = apiKey.isNotBlank(),
                                shape = CircleShape,
                                modifier = Modifier.weight(1f).heightIn(min = 40.dp),
                            ) {
                                Text(if (zh) "清除" else "Clear")
                            }
                            FilledTonalButton(
                                onClick = onApiKeyDone,
                                shape = CircleShape,
                                modifier = Modifier.weight(1f).heightIn(min = 40.dp),
                            ) {
                                Text(if (zh) "测试连接" else "Test")
                            }
                        }
                    }
                }
                SettingsDropdownRow(
                    title = stringResource(R.string.settings_refresh_interval),
                    selectedValue = refreshMinutes.toString(),
                    options = listOf(
                        "60" to stringResource(R.string.refresh_interval_60),
                        "180" to stringResource(R.string.refresh_interval_180),
                        "360" to stringResource(R.string.refresh_interval_360),
                        "720" to stringResource(R.string.refresh_interval_720),
                    ),
                    shape = groupItemShape(1, 2),
                    onSelect = { onRefreshMinutesChange(it.toInt()) },
                )
            }
        }
        item {
            SettingsGroupSection(
                title = if (zh) "LLM 大模型接口" else "LLM API",
                icon = Icons.Outlined.AutoAwesome,
            ) {
                SettingsCardBlock(shape = groupItemShape(0, 1)) {
                    Column(
                        modifier = Modifier.fillMaxWidth().padding(16.dp),
                        verticalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(10.dp))
                                .background(MaterialTheme.colorScheme.surfaceContainerHigh)
                                .padding(3.dp),
                            horizontalArrangement = Arrangement.spacedBy(2.dp),
                        ) {
                            listOf("OpenAI", "Gemini", "OpenCode Go", "DeepSeek").forEach { provider ->
                                val selected = llmProvider == provider
                                Surface(
                                    shape = RoundedCornerShape(8.dp),
                                    color = if (selected) MaterialTheme.colorScheme.surfaceContainerLowest else Color.Transparent,
                                    modifier = Modifier
                                        .weight(1f)
                                        .clip(RoundedCornerShape(8.dp))
                                        .clickable { llmProvider = provider },
                                ) {
                                    Box(
                                        modifier = Modifier.padding(vertical = 7.dp, horizontal = 2.dp),
                                        contentAlignment = Alignment.Center,
                                    ) {
                                        Text(
                                            text = if (provider == "OpenCode Go") "OpenCode" else provider,
                                            style = MaterialTheme.typography.labelSmall,
                                            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                                            color = if (selected) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurfaceVariant,
                                            maxLines = 1,
                                        )
                                    }
                                }
                            }
                        }
                        OutlinedTextField(
                            value = llmBaseUrl,
                            onValueChange = { llmBaseUrl = it },
                            label = { Text("Base URL") },
                            singleLine = true,
                            modifier = Modifier.fillMaxWidth(),
                        )
                        OutlinedTextField(
                            value = llmApiKey,
                            onValueChange = { llmApiKey = it },
                            label = { Text(if (zh) "API Key（仅存本机加密存储）" else "API Key (local only)") },
                            visualTransformation = if (revealLlmKey) VisualTransformation.None else PasswordVisualTransformation(),
                            trailingIcon = {
                                IconButton(onClick = { revealLlmKey = !revealLlmKey }) {
                                    Icon(
                                        imageVector = if (revealLlmKey) Icons.Filled.VisibilityOff else Icons.Filled.Visibility,
                                        contentDescription = null,
                                    )
                                }
                            },
                            singleLine = true,
                            modifier = Modifier.fillMaxWidth(),
                        )
                        OutlinedTextField(
                            value = llmModel,
                            onValueChange = { llmModel = it },
                            label = { Text(if (zh) "默认模型" else "Default model") },
                            singleLine = true,
                            modifier = Modifier.fillMaxWidth(),
                        )
                        Text(
                            text = if (zh) "密钥仅保存于本机，不写入同步文件。" else "API keys stay on this device and are never synced.",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
            }
        }
        item { Spacer(Modifier.height(24.dp)) }
    }
}

/** Subpage 5: AI Summary & Translation */
@Composable
internal fun AiSettingsSubpage(
    aiSettings: AiSettings,
    showOpenCodeKey: Boolean,
    showDeepSeekKey: Boolean,
    promptDraft: String,
    openCodeModelLoad: AiModelLoad?,
    deepSeekModelLoad: AiModelLoad?,
    onToggleOpenCodeKey: () -> Unit,
    onToggleDeepSeekKey: () -> Unit,
    onPromptDraftChange: (String) -> Unit,
    onResetPrompt: () -> Unit,
    onUpdateAi: (AiSettings) -> Unit,
    onRetryOpenCodeModels: () -> Unit,
    onRetryDeepSeekModels: () -> Unit,
) {
    val zh = androidx.compose.ui.platform.LocalConfiguration.current.locales[0]?.language == "zh"
    var summaryEnabled by remember { mutableStateOf(true) }
    var autoSummaryLong by remember { mutableStateOf(true) }
    var translationEnabled by remember { mutableStateOf(true) }
    var displayMode by remember { mutableStateOf("bilingual") }
    var targetLang by remember { mutableStateOf(aiSettings.targetLanguage.ifBlank { "zh-Hans" }) }
    var summaryPromptDraft by remember { mutableStateOf(aiSettings.summaryPrompt) }

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(20.dp),
    ) {
        item {
            SettingsGroupSection(
                title = if (zh) "AI 总结" else "AI Summary",
                icon = Icons.Outlined.AutoAwesome,
            ) {
                SettingsCardSwitch(
                    title = if (zh) "启用 AI 总结" else "Enable AI summary",
                    subtitle = if (zh) "在文章阅读器中提供一键摘要卡片" else "Show the summary card inside article reader",
                    icon = null,
                    checked = summaryEnabled,
                    shape = groupItemShape(0, 4),
                    onCheckedChange = { summaryEnabled = it },
                )
                SettingsCardSwitch(
                    title = if (zh) "打开长文时自动总结" else "Auto-summarize long articles",
                    subtitle = if (zh) "长于阈值的文章自动在后台生成摘要" else "Automatically summarize articles above the length threshold",
                    icon = null,
                    checked = autoSummaryLong,
                    shape = groupItemShape(1, 4),
                    onCheckedChange = { autoSummaryLong = it },
                )
                SettingsCardBlock(shape = groupItemShape(2, 4)) {
                    Column(
                        modifier = Modifier.fillMaxWidth().padding(16.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Text(
                            text = stringResource(R.string.settings_ai_summary_length),
                            style = MaterialTheme.typography.titleSmall,
                        )
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(10.dp))
                                .background(MaterialTheme.colorScheme.surfaceContainerHigh)
                                .padding(3.dp),
                            horizontalArrangement = Arrangement.spacedBy(2.dp),
                        ) {
                            listOf(
                                AiSummaryLength.SHORT to stringResource(R.string.settings_ai_summary_length_short),
                                AiSummaryLength.STANDARD to stringResource(R.string.settings_ai_summary_length_standard),
                                AiSummaryLength.DETAILED to stringResource(R.string.settings_ai_summary_length_detailed),
                            ).forEach { (len, label) ->
                                val selected = aiSettings.summaryLength == len
                                Surface(
                                    shape = RoundedCornerShape(8.dp),
                                    color = if (selected) MaterialTheme.colorScheme.surfaceContainerLowest else Color.Transparent,
                                    modifier = Modifier
                                        .weight(1f)
                                        .clip(RoundedCornerShape(8.dp))
                                        .clickable { onUpdateAi(aiSettings.copy(summaryLength = len)) },
                                ) {
                                    Box(
                                        modifier = Modifier.padding(vertical = 7.dp),
                                        contentAlignment = Alignment.Center,
                                    ) {
                                        Text(
                                            text = label,
                                            style = MaterialTheme.typography.labelMedium,
                                            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                                            color = if (selected) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurfaceVariant,
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
                SettingsCardBlock(shape = groupItemShape(3, 4)) {
                    Column(
                        modifier = Modifier.fillMaxWidth().padding(16.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Text(
                                text = if (zh) "自定义总结提示词" else "Custom summary prompt",
                                style = MaterialTheme.typography.titleSmall,
                            )
                            if (summaryPromptDraft.isNotBlank()) {
                                TextButton(onClick = {
                                    summaryPromptDraft = ""
                                    onUpdateAi(aiSettings.copy(summaryPrompt = ""))
                                }) {
                                    Text(stringResource(R.string.settings_ai_prompt_reset))
                                }
                            }
                        }
                        OutlinedTextField(
                            value = summaryPromptDraft,
                            onValueChange = {
                                summaryPromptDraft = it
                                onUpdateAi(aiSettings.copy(summaryPrompt = it))
                            },
                            minLines = 2,
                            maxLines = 4,
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                }
            }
        }

        item {
            SettingsGroupSection(
                title = if (zh) "翻译设置" else "Translation",
                icon = Icons.Outlined.Translate,
            ) {
                SettingsCardSwitch(
                    title = if (zh) "启用文章翻译" else "Enable article translation",
                    subtitle = if (zh) "在阅读器内支持双语对照与仅译文" else "Support bilingual and translated-only views in the reader",
                    icon = null,
                    checked = translationEnabled,
                    shape = groupItemShape(0, 5),
                    onCheckedChange = { translationEnabled = it },
                )
                SettingsCardSwitch(
                    title = if (zh) "自动翻译外语文章" else "Auto-translate foreign articles",
                    subtitle = stringResource(R.string.settings_ai_auto_body_helper),
                    icon = null,
                    checked = aiSettings.autoTranslateBody,
                    shape = groupItemShape(1, 5),
                    onCheckedChange = { onUpdateAi(aiSettings.copy(autoTranslateBody = it)) },
                )
                SettingsCardSwitch(
                    title = if (zh) "在列表中预览翻译标题" else "Preview translated titles in lists",
                    subtitle = stringResource(R.string.settings_ai_auto_titles_helper),
                    icon = null,
                    checked = aiSettings.autoTranslateTitles,
                    shape = groupItemShape(2, 5),
                    onCheckedChange = { onUpdateAi(aiSettings.copy(autoTranslateTitles = it)) },
                )
                SettingsCardBlock(shape = groupItemShape(3, 5)) {
                    Column(
                        modifier = Modifier.fillMaxWidth().padding(16.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Text(
                            text = if (zh) "目标语言" else "Target language",
                            style = MaterialTheme.typography.titleSmall,
                        )
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(10.dp))
                                .background(MaterialTheme.colorScheme.surfaceContainerHigh)
                                .padding(3.dp),
                            horizontalArrangement = Arrangement.spacedBy(2.dp),
                        ) {
                            listOf(
                                "zh-Hans" to "简",
                                "zh-Hant" to "繁",
                                "en" to "EN",
                                "ja" to "日本語",
                            ).forEach { (code, label) ->
                                val selected = targetLang == code
                                Surface(
                                    shape = RoundedCornerShape(8.dp),
                                    color = if (selected) MaterialTheme.colorScheme.surfaceContainerLowest else Color.Transparent,
                                    modifier = Modifier
                                        .weight(1f)
                                        .clip(RoundedCornerShape(8.dp))
                                        .clickable {
                                            targetLang = code
                                            onUpdateAi(aiSettings.copy(targetLanguage = code))
                                        },
                                ) {
                                    Box(
                                        modifier = Modifier.padding(vertical = 7.dp),
                                        contentAlignment = Alignment.Center,
                                    ) {
                                        Text(
                                            text = label,
                                            style = MaterialTheme.typography.labelMedium,
                                            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                                            color = if (selected) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurfaceVariant,
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
                SettingsCardBlock(shape = groupItemShape(4, 5)) {
                    Column(
                        modifier = Modifier.fillMaxWidth().padding(16.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Text(
                            text = if (zh) "显示模式" else "Display mode",
                            style = MaterialTheme.typography.titleSmall,
                        )
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(10.dp))
                                .background(MaterialTheme.colorScheme.surfaceContainerHigh)
                                .padding(3.dp),
                            horizontalArrangement = Arrangement.spacedBy(2.dp),
                        ) {
                            listOf(
                                "bilingual" to (if (zh) "双语对照" else "Bilingual"),
                                "translated" to (if (zh) "仅译文" else "Translated only"),
                            ).forEach { (mode, label) ->
                                val selected = displayMode == mode
                                Surface(
                                    shape = RoundedCornerShape(8.dp),
                                    color = if (selected) MaterialTheme.colorScheme.surfaceContainerLowest else Color.Transparent,
                                    modifier = Modifier
                                        .weight(1f)
                                        .clip(RoundedCornerShape(8.dp))
                                        .clickable { displayMode = mode },
                                ) {
                                    Box(
                                        modifier = Modifier.padding(vertical = 7.dp),
                                        contentAlignment = Alignment.Center,
                                    ) {
                                        Text(
                                            text = label,
                                            style = MaterialTheme.typography.labelMedium,
                                            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                                            color = if (selected) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurfaceVariant,
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }

        item {
            SettingsGroupSection(
                title = stringResource(R.string.settings_ai_section),
                icon = Icons.Outlined.AutoAwesome,
            ) {
                SettingsDropdownRow(
                    title = stringResource(R.string.settings_ai_provider),
                    selectedValue = aiSettings.provider.wireName,
                    options = listOf(
                        AiProviderId.OPENCODE_GO.wireName to stringResource(R.string.settings_ai_opencode_go),
                        AiProviderId.DEEPSEEK.wireName to stringResource(R.string.settings_ai_deepseek),
                    ),
                    shape = groupItemShape(0, 5),
                    onSelect = { wire ->
                        onUpdateAi(aiSettings.copy(provider = AiProviderId.fromWireName(wire)))
                    },
                )
                SettingsCardBlock(shape = groupItemShape(1, 5)) {
                    AiKeyRow(
                        title = stringResource(R.string.settings_ai_opencode_key),
                        value = aiSettings.openCodeGoApiKey,
                        active = aiSettings.provider == AiProviderId.OPENCODE_GO,
                        revealed = showOpenCodeKey,
                        onToggleReveal = onToggleOpenCodeKey,
                        onValueChange = { onUpdateAi(aiSettings.copy(openCodeGoApiKey = it)) },
                    )
                }
                SettingsCardBlock(shape = groupItemShape(2, 5)) {
                    AiModelRow(
                        title = stringResource(R.string.settings_ai_model),
                        keySet = aiSettings.openCodeGoApiKey.isNotBlank(),
                        load = openCodeModelLoad,
                        selectedModel = aiSettings.openCodeGoModel,
                        defaultModel = AiProviderId.OPENCODE_GO.defaultModel,
                        onSelect = { onUpdateAi(aiSettings.copy(openCodeGoModel = it)) },
                        onRetry = onRetryOpenCodeModels,
                    )
                }
                SettingsCardBlock(shape = groupItemShape(3, 5)) {
                    AiKeyRow(
                        title = stringResource(R.string.settings_ai_deepseek_key),
                        value = aiSettings.deepSeekApiKey,
                        active = aiSettings.provider == AiProviderId.DEEPSEEK,
                        revealed = showDeepSeekKey,
                        onToggleReveal = onToggleDeepSeekKey,
                        onValueChange = { onUpdateAi(aiSettings.copy(deepSeekApiKey = it)) },
                    )
                }
                SettingsCardBlock(shape = groupItemShape(4, 5)) {
                    AiModelRow(
                        title = stringResource(R.string.settings_ai_model),
                        keySet = aiSettings.deepSeekApiKey.isNotBlank(),
                        load = deepSeekModelLoad,
                        selectedModel = aiSettings.deepSeekModel,
                        defaultModel = AiProviderId.DEEPSEEK.defaultModel,
                        onSelect = { onUpdateAi(aiSettings.copy(deepSeekModel = it)) },
                        onRetry = onRetryDeepSeekModels,
                    )
                }
            }
        }

        item {
            SettingsGroupSection(
                title = stringResource(R.string.settings_ai_translation_section),
                icon = Icons.Outlined.Translate,
            ) {
                SettingsCardBlock(shape = groupItemShape(0, 1)) {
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
                                    onClick = onResetPrompt,
                                    modifier = Modifier.heightIn(min = 48.dp),
                                ) {
                                    Text(stringResource(R.string.settings_ai_prompt_reset))
                                }
                            }
                        }
                        OutlinedTextField(
                            value = promptDraft,
                            onValueChange = onPromptDraftChange,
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
            }
        }
        item { Spacer(Modifier.height(24.dp)) }
    }
}

internal enum class AppearanceSection {
    THEME_COLOR,
    MOTION_FEEDBACK,
    DISPLAY_LANGUAGE,
}

internal enum class AppearanceSettingItem(val section: AppearanceSection) {
    THEME_MODE(AppearanceSection.THEME_COLOR),
    AMOLED(AppearanceSection.THEME_COLOR),
    PALETTE(AppearanceSection.THEME_COLOR),
    SCHEME_STYLE(AppearanceSection.THEME_COLOR),
    DOCK_FOLLOW_THEME(AppearanceSection.THEME_COLOR),
    REDUCE_MOTION(AppearanceSection.MOTION_FEEDBACK),
    MOTION_SPEED(AppearanceSection.MOTION_FEEDBACK),
    HAPTICS(AppearanceSection.MOTION_FEEDBACK),
    FONT_SCALE_13(AppearanceSection.DISPLAY_LANGUAGE),
    LANGUAGE(AppearanceSection.DISPLAY_LANGUAGE),
}

internal fun appearanceItemsIn(section: AppearanceSection): List<AppearanceSettingItem> =
    AppearanceSettingItem.entries.filter { it.section == section }

internal fun appearancePaletteShowsSubtitle(): Boolean = false

/** Subpage 6: Appearance & Language (dropdown rows matching folio-android-clean.html) */
@Composable
internal fun AppearanceSettingsSubpage(
    appearance: AppearanceSettings,
    language: String,
    onUpdateAppearance: (AppearanceSettings) -> Unit,
    onLanguageChange: (String) -> Unit,
) {
    val paletteSwatches = remember {
        ColorPalettePreset.entries.associate { it.name to Color(it.seedColorArgb) }
    }
    val themeColorItems = remember { appearanceItemsIn(AppearanceSection.THEME_COLOR) }
    val motionFeedbackItems = remember { appearanceItemsIn(AppearanceSection.MOTION_FEEDBACK) }
    val displayLanguageItems = remember { appearanceItemsIn(AppearanceSection.DISPLAY_LANGUAGE) }
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(20.dp),
    ) {
        item {
            SettingsGroupSection(
                title = stringResource(R.string.settings_theme_color_section),
                icon = Icons.Outlined.Palette,
            ) {
                themeColorItems.forEachIndexed { index, item ->
                    val shape = groupItemShape(index, themeColorItems.size)
                    when (item) {
                        AppearanceSettingItem.THEME_MODE -> SettingsDropdownRow(
                            title = stringResource(R.string.settings_theme),
                            icon = Icons.Outlined.Palette,
                            selectedValue = when {
                                appearance.themeMode == ThemeMode.DARK && appearance.amoledPureBlack -> "AMOLED"
                                else -> appearance.themeMode.name
                            },
                            options = listOf(
                                ThemeMode.LIGHT.name to stringResource(R.string.theme_light),
                                ThemeMode.DARK.name to stringResource(R.string.theme_dark),
                                "AMOLED" to stringResource(R.string.theme_amoled),
                            ),
                            shape = shape,
                            onSelect = { name ->
                                when (name) {
                                    "AMOLED" -> onUpdateAppearance(
                                        appearance.copy(themeMode = ThemeMode.DARK, amoledPureBlack = true),
                                    )
                                    ThemeMode.DARK.name -> onUpdateAppearance(
                                        appearance.copy(themeMode = ThemeMode.DARK, amoledPureBlack = false),
                                    )
                                    ThemeMode.LIGHT.name -> onUpdateAppearance(
                                        appearance.copy(themeMode = ThemeMode.LIGHT),
                                    )
                                    else -> onUpdateAppearance(
                                        appearance.copy(themeMode = ThemeMode.valueOf(name)),
                                    )
                                }
                            },
                        )
                        AppearanceSettingItem.AMOLED -> SettingsCardSwitch(
                            title = stringResource(R.string.settings_amoled_title),
                            subtitle = stringResource(R.string.settings_amoled_subtitle),
                            icon = Icons.Outlined.Contrast,
                            checked = appearance.amoledPureBlack,
                            shape = shape,
                            onCheckedChange = { onUpdateAppearance(appearance.copy(amoledPureBlack = it)) },
                        )
                        AppearanceSettingItem.PALETTE -> SettingsDropdownRow(
                            title = stringResource(R.string.settings_palette_title),
                            leadingContent = {
                                Box(
                                    modifier = Modifier
                                        .size(22.dp)
                                        .clip(CircleShape)
                                        .background(Color(appearance.palette.seedColorArgb)),
                                )
                            },
                            selectedValue = appearance.palette.name,
                            options = ColorPalettePreset.entries.map { preset ->
                                preset.name to stringResource(paletteLabelRes(preset))
                            },
                            optionSwatches = paletteSwatches,
                            shape = shape,
                            onSelect = { name ->
                                onUpdateAppearance(
                                    appearance.copy(
                                        palette = ColorPalettePreset.valueOf(name),
                                        dynamicColor = false,
                                    ),
                                )
                            },
                        )
                        AppearanceSettingItem.SCHEME_STYLE -> SettingsDropdownRow(
                            title = stringResource(R.string.settings_scheme_style_title),
                            icon = Icons.Outlined.Tune,
                            selectedValue = appearance.schemeStyle.name,
                            options = ColorSchemeStyle.entries.map { style ->
                                style.name to stringResource(schemeStyleLabelRes(style))
                            },
                            shape = shape,
                            onSelect = { name ->
                                onUpdateAppearance(appearance.copy(schemeStyle = ColorSchemeStyle.valueOf(name)))
                            },
                        )
                        AppearanceSettingItem.DOCK_FOLLOW_THEME -> SettingsCardSwitch(
                            title = stringResource(R.string.settings_dock_follow_theme_title),
                            subtitle = stringResource(R.string.settings_dock_follow_theme_subtitle),
                            icon = Icons.Outlined.ViewAgenda,
                            checked = appearance.dockFollowTheme,
                            shape = shape,
                            onCheckedChange = { onUpdateAppearance(appearance.copy(dockFollowTheme = it)) },
                        )
                        else -> Unit
                    }
                }
            }
        }

        item {
            SettingsGroupSection(
                title = stringResource(R.string.settings_motion_feedback_section),
                icon = Icons.Outlined.Tune,
            ) {
                motionFeedbackItems.forEachIndexed { index, item ->
                    val shape = groupItemShape(index, motionFeedbackItems.size)
                    when (item) {
                        AppearanceSettingItem.REDUCE_MOTION -> SettingsCardSwitch(
                            title = stringResource(R.string.settings_reduce_motion_title),
                            subtitle = stringResource(R.string.settings_reduce_motion_subtitle),
                            icon = Icons.Outlined.Tune,
                            checked = appearance.reduceMotion,
                            shape = shape,
                            onCheckedChange = { onUpdateAppearance(appearance.copy(reduceMotion = it)) },
                        )
                        AppearanceSettingItem.MOTION_SPEED -> SettingsCardBlock(shape = shape) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .heightIn(min = SettingsRowMinHeight)
                                    .padding(horizontal = SettingsRowHorizontalPadding, vertical = SettingsRowVerticalPadding),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween,
                            ) {
                                Text(
                                    text = if (language == "zh") "动效速度" else "Motion speed",
                                    style = MaterialTheme.typography.bodyLarge,
                                )
                                Row(
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(10.dp))
                                        .background(MaterialTheme.colorScheme.surfaceContainerHigh)
                                        .padding(3.dp),
                                    horizontalArrangement = Arrangement.spacedBy(2.dp),
                                ) {
                                    listOf(false to "1×", true to "0.35×").forEach { (slow, label) ->
                                        val selected = appearance.motionSlow == slow
                                        Surface(
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(7.dp))
                                                .clickable {
                                                    onUpdateAppearance(appearance.copy(motionSlow = slow))
                                                },
                                            shape = RoundedCornerShape(7.dp),
                                            color = if (selected) {
                                                MaterialTheme.colorScheme.surface
                                            } else {
                                                Color.Transparent
                                            },
                                        ) {
                                            Text(
                                                text = label,
                                                style = MaterialTheme.typography.labelMedium,
                                                fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                                                color = if (selected) {
                                                    MaterialTheme.colorScheme.onSurface
                                                } else {
                                                    MaterialTheme.colorScheme.onSurfaceVariant
                                                },
                                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp),
                                            )
                                        }
                                    }
                                }
                            }
                        }
                        AppearanceSettingItem.HAPTICS -> SettingsCardSwitch(
                            title = stringResource(R.string.settings_haptics_title),
                            subtitle = stringResource(R.string.settings_haptics_subtitle),
                            icon = Icons.Outlined.TouchApp,
                            checked = appearance.hapticsEnabled,
                            shape = shape,
                            onCheckedChange = { onUpdateAppearance(appearance.copy(hapticsEnabled = it)) },
                        )
                        else -> Unit
                    }
                }
            }
        }

        item {
            SettingsGroupSection(
                title = stringResource(R.string.settings_display_language_section),
                icon = Icons.Outlined.Language,
            ) {
                displayLanguageItems.forEachIndexed { index, item ->
                    val shape = groupItemShape(index, displayLanguageItems.size)
                    when (item) {
                        AppearanceSettingItem.FONT_SCALE_13 -> SettingsCardSwitch(
                            title = stringResource(R.string.settings_font_scale_13_title),
                            subtitle = stringResource(R.string.settings_font_scale_13_subtitle),
                            icon = Icons.Outlined.FontDownload,
                            checked = appearance.fontScale13,
                            shape = shape,
                            onCheckedChange = { onUpdateAppearance(appearance.copy(fontScale13 = it)) },
                        )
                        AppearanceSettingItem.LANGUAGE -> SettingsDropdownRow(
                            title = stringResource(R.string.settings_language),
                            icon = Icons.Outlined.Language,
                            selectedValue = language,
                            options = listOf(
                                "en" to "English",
                                "zh" to "简体中文",
                            ),
                            shape = shape,
                            onSelect = onLanguageChange,
                        )
                        else -> Unit
                    }
                }
            }
        }
        item { Spacer(Modifier.height(24.dp)) }
    }
}

/** Subpage 7: About & Diagnostics */
@Composable
internal fun AboutSettingsSubpage(
    versionLabel: String,
) {
    val context = androidx.compose.ui.platform.LocalContext.current
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        item {
            SettingsCardBlock(shape = RoundedCornerShape(SettingsGroupOuterRadius)) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 16.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(14.dp),
                ) {
                    Image(
                        painter = painterResource(R.drawable.folio_icon),
                        contentDescription = "folio",
                        contentScale = ContentScale.Crop,
                        modifier = Modifier
                            .size(52.dp)
                            .clip(RoundedCornerShape(14.dp)),
                    )
                    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                        Text(
                            text = "folio",
                            style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.SemiBold),
                        )
                        Text(
                            text = "$versionLabel (${com.simon.youtubereader.BuildConfig.VERSION_CODE})",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Text(
                            text = com.simon.youtubereader.BuildConfig.APPLICATION_ID,
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f),
                        )
                    }
                }
            }
        }
        item {
            SettingsCardBlock(
                shape = RoundedCornerShape(SettingsGroupOuterRadius),
                onClick = {
                    val intent = android.content.Intent(
                        android.content.Intent.ACTION_VIEW,
                        android.net.Uri.parse("https://github.com/SimonWXH/youtube-reader"),
                    )
                    runCatching { context.startActivity(intent) }
                },
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(min = SettingsRowMinHeight)
                        .padding(horizontal = 16.dp, vertical = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                        Text(
                            text = stringResource(R.string.settings_about_repo_title),
                            style = MaterialTheme.typography.bodyLarge,
                        )
                        Text(
                            text = "github.com/SimonWXH/youtube-reader",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    Icon(
                        imageVector = androidx.compose.material.icons.Icons.Outlined.Language,
                        contentDescription = null,
                        tint = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.size(20.dp),
                    )
                }
            }
        }
        item {
            SettingsCardBlock(shape = RoundedCornerShape(SettingsGroupOuterRadius)) {
                DiagnosticsSection()
            }
        }
        item { Spacer(Modifier.height(24.dp)) }
    }
}

private fun themeLabelRes(mode: ThemeMode): Int = when (mode) {
    ThemeMode.SYSTEM -> R.string.theme_system
    ThemeMode.LIGHT -> R.string.theme_light
    ThemeMode.DARK -> R.string.theme_dark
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
                var shakeTrigger by remember { mutableIntStateOf(0) }
                LaunchedEffect(load) {
                    shakeTrigger++
                }
                Column(
                    modifier = Modifier.errorShake(shakeTrigger),
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    Text(
                        stringResource(R.string.settings_ai_model_failed, load.message),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.error,
                    )
                    TextButton(onClick = onRetry, modifier = Modifier.heightIn(min = 48.dp)) {
                        Text(stringResource(R.string.settings_ai_model_retry))
                    }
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
