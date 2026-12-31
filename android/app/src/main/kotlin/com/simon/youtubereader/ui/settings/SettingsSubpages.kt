package com.simon.youtubereader.ui.settings

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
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
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.OpenInNew
import androidx.compose.material.icons.automirrored.outlined.MenuBook
import androidx.compose.material.icons.outlined.Code
import androidx.compose.material.icons.outlined.Key
import androidx.compose.material.icons.outlined.NotInterested
import androidx.compose.material.icons.outlined.Style
import androidx.compose.material.icons.outlined.VisibilityOff
import androidx.compose.material.icons.outlined.Schedule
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
import androidx.compose.material.icons.outlined.Public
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
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.simon.youtubereader.R
import com.simon.youtubereader.data.AiClient
import com.simon.youtubereader.data.WereadLocalStore
import com.simon.youtubereader.data.YouTubeSettings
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
import kotlinx.coroutines.launch
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.platform.LocalContext
import com.simon.youtubereader.BuildConfig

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
    appearance: AppearanceSettings = AppearanceSettings(),
    aiSettings: AiSettings = AiSettings(),
    onNavigate: (SettingsRoute) -> Unit,
    onOpenDock: () -> Unit,
) {
    val zh = language == "zh"
    val apiConfigured = (if (apiKeySet) 1 else 0) + (if (aiSettings.isConfigured()) 1 else 0)
    val themeLabel = when {
        appearance.themeMode == ThemeMode.DARK && appearance.amoledPureBlack -> stringResource(R.string.theme_amoled)
        appearance.themeMode == ThemeMode.DARK -> stringResource(R.string.theme_dark)
        appearance.themeMode == ThemeMode.LIGHT -> stringResource(R.string.theme_light)
        else -> stringResource(R.string.theme_light)
    }
    val appearanceDesc = stringResource(
        R.string.settings_sub_appearance_desc,
        themeLabel,
        stringResource(paletteLabelRes(appearance.palette)),
        stringResource(schemeStyleLabelRes(appearance.schemeStyle)),
    )
    val targetCode = when {
        aiSettings.targetLanguage.contains("Traditional", ignoreCase = true) || aiSettings.targetLanguage.contains("繁體") -> "zh-TW"
        aiSettings.targetLanguage.contains("English", ignoreCase = true) -> "en"
        aiSettings.targetLanguage.contains("Japanese", ignoreCase = true) || aiSettings.targetLanguage.contains("日本語") -> "ja"
        else -> "zh-CN"
    }
    val aiDesc = stringResource(
        R.string.settings_sub_ai_desc,
        stringResource(if (aiSettings.summaryEnabled) R.string.settings_summary_on else R.string.settings_summary_off),
        stringResource(if (aiSettings.translateEnabled) R.string.settings_translate_on else R.string.settings_translate_off),
        targetCode,
    )
    val versionName = versionLabel.substringAfterLast(' ').substringBefore('-').ifBlank { "0.1.0" }
    val aboutDesc = stringResource(R.string.settings_sub_about_desc, versionName)
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(20.dp),
    ) {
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
                    onClick = { onNavigate(SettingsRoute.Sync) },
                )
                SettingsNavRow(
                    title = stringResource(R.string.settings_sub_dock_title),
                    subtitle = stringResource(R.string.settings_sub_dock_desc),
                    iconRes = R.drawable.ic_settings_dock,
                    shape = groupItemShape(1, 3),
                    onClick = onOpenDock,
                )
                SettingsNavRow(
                    title = stringResource(R.string.settings_sub_reading_title),
                    subtitle = stringResource(R.string.settings_sub_reading_desc),
                    iconRes = R.drawable.ic_settings_font,
                    shape = groupItemShape(2, 3),
                    onClick = { onNavigate(SettingsRoute.Reading) },
                )
            }
        }
        item {
            SettingsGroupSection(
                title = stringResource(R.string.settings_cat_ai_api),
                icon = Icons.Outlined.AutoAwesome,
            ) {
                SettingsNavRow(
                    title = stringResource(R.string.settings_sub_api_title),
                    subtitle = stringResource(R.string.settings_sub_api_desc, apiConfigured),
                    icon = Icons.Outlined.Key,
                    shape = groupItemShape(0, 2),
                    onClick = { onNavigate(SettingsRoute.Api) },
                )
                SettingsNavRow(
                    title = stringResource(R.string.settings_sub_ai_title),
                    subtitle = aiDesc,
                    icon = Icons.Outlined.AutoAwesome,
                    shape = groupItemShape(1, 2),
                    onClick = { onNavigate(SettingsRoute.Ai) },
                )
            }
        }
        item {
            SettingsGroupSection(
                title = stringResource(R.string.settings_cat_appearance_language),
                icon = Icons.Outlined.Palette,
            ) {
                SettingsNavRow(
                    title = stringResource(R.string.settings_sub_appearance_title),
                    subtitle = appearanceDesc,
                    icon = Icons.Outlined.Palette,
                    shape = groupItemShape(0, 2),
                    onClick = { onNavigate(SettingsRoute.Appearance) },
                )
                SettingsNavRow(
                    title = stringResource(R.string.settings_language),
                    subtitle = stringResource(R.string.settings_language_desc),
                    icon = Icons.Outlined.Public,
                    shape = groupItemShape(1, 2),
                    trailingText = if (zh) "简体中文" else "English",
                    onClick = { onNavigate(SettingsRoute.Appearance) },
                )
            }
        }
        item {
            SettingsGroupSection(
                title = stringResource(R.string.settings_cat_about),
                icon = Icons.Outlined.Info,
            ) {
                SettingsNavRow(
                    title = stringResource(R.string.settings_sub_about_title),
                    subtitle = aboutDesc,
                    icon = Icons.Outlined.Info,
                    shape = groupItemShape(0, 1),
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
    syncPath: String,
    syncUpdatedAt: Long,
    onPickFolder: () -> Unit,
) {
    val context = LocalContext.current
    val zh = androidx.compose.ui.platform.LocalConfiguration.current.locales[0]?.language == "zh"
    val stored = remember { WereadLocalStore(context.applicationContext) }
    val wereadData = remember { stored.load() }
    val wereadCookie = remember { runCatching { stored.readCookie() }.getOrDefault("") }
    val syncTime = remember(syncUpdatedAt, zh) { formatSyncTime(syncUpdatedAt, zh) }
    val lastSyncValue = stringResource(
        R.string.settings_sync_last_sync_value,
        if (syncTime.isNotBlank()) syncTime else if (zh) "尚未同步" else "Not synced yet",
    )
    val wereadSubtitle = if (wereadCookie.isNotBlank() || wereadData.books.isNotEmpty()) {
        stringResource(
            R.string.settings_sync_weread_connected,
            wereadData.books.size,
            wereadData.notes.size,
        )
    } else {
        stringResource(R.string.settings_sync_weread_disconnected)
    }
    val pathValue = syncPath.ifBlank {
        if (hasPermission) stringResource(R.string.sync_folder_selected) else stringResource(R.string.sync_folder_not_selected)
    }
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        item {
            Column(verticalArrangement = Arrangement.spacedBy(SettingsGroupItemSpacing)) {
                SettingsCardBlock(shape = groupItemShape(0, 3), onClick = onPickFolder) {
                    SyncRow(
                        icon = Icons.Outlined.Folder,
                        title = stringResource(R.string.settings_sync_directory),
                        subtitle = pathValue,
                        monoSubtitle = true,
                    )
                }
                SettingsCardBlock(shape = groupItemShape(1, 3)) {
                    SyncRow(
                        icon = Icons.Outlined.Schedule,
                        title = stringResource(R.string.settings_sync_last_sync),
                        subtitle = lastSyncValue,
                    )
                }
                SettingsCardBlock(shape = groupItemShape(2, 3)) {
                    SyncRow(
                        icon = Icons.AutoMirrored.Outlined.MenuBook,
                        title = stringResource(R.string.settings_sync_weread_pairing),
                        subtitle = wereadSubtitle,
                    )
                }
            }
        }
        item { Spacer(Modifier.height(24.dp)) }
    }
}

@Composable
private fun SyncRow(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    title: String,
    subtitle: String,
    monoSubtitle: Boolean = false,
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = SettingsRowMinHeight)
            .padding(horizontal = SettingsRowHorizontalPadding, vertical = SettingsRowVerticalPadding),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(
            icon,
            contentDescription = null,
            tint = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.size(22.dp),
        )
        Spacer(Modifier.width(14.dp))
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(
                title,
                style = MaterialTheme.typography.bodyLarge.copy(
                    fontSize = 15.sp,
                    lineHeight = 19.5.sp,
                    fontWeight = FontWeight.Medium,
                ),
            )
            Text(
                subtitle,
                style = if (monoSubtitle) {
                    MaterialTheme.typography.bodySmall.copy(fontFamily = FontFamily.Monospace, fontSize = 10.5.sp, lineHeight = 15.sp)
                } else {
                    MaterialTheme.typography.bodySmall.copy(fontSize = 12.sp, lineHeight = 16.5.sp)
                },
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

private fun formatSyncTime(updatedAt: Long, zh: Boolean): String {
    if (updatedAt <= 0L) return ""
    val cal = java.util.Calendar.getInstance().apply { timeInMillis = updatedAt }
    val now = java.util.Calendar.getInstance()
    val sameDay = cal.get(java.util.Calendar.YEAR) == now.get(java.util.Calendar.YEAR) &&
        cal.get(java.util.Calendar.DAY_OF_YEAR) == now.get(java.util.Calendar.DAY_OF_YEAR)
    val hm = String.format(java.util.Locale.US, "%02d:%02d", cal.get(java.util.Calendar.HOUR_OF_DAY), cal.get(java.util.Calendar.MINUTE))
    return if (sameDay) {
        if (zh) "今天 $hm" else "Today $hm"
    } else {
        val md = String.format(java.util.Locale.US, "%02d-%02d", cal.get(java.util.Calendar.MONTH) + 1, cal.get(java.util.Calendar.DAY_OF_MONTH))
        "$md $hm"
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
    data class FontChoice(val id: String, val title: String, val subtitle: String)
    val builtinFonts = listOf(
        FontChoice(
            "default",
            stringResource(R.string.settings_font_default_option),
            stringResource(R.string.settings_font_default_option_sub),
        ),
        FontChoice(
            "builtin:lxgw",
            if (zh) "霞鹜文楷" else "LXGW WenKai",
            stringResource(R.string.settings_font_lxgw_sub),
        ),
        FontChoice(
            "builtin:sarasa",
            if (zh) "更纱黑体" else "Sarasa UI SC",
            stringResource(R.string.settings_font_sarasa_sub),
        ),
        FontChoice(
            "builtin:serif",
            if (zh) "人文衬线" else "Editorial Serif",
            stringResource(R.string.settings_font_serif_sub),
        ),
        FontChoice(
            "builtin:mono",
            if (zh) "等宽排版" else "Monospace",
            stringResource(R.string.settings_font_mono_sub),
        ),
    )
    val effectiveSelection = selectedFontId.ifEmpty { "default" }

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        item {
            Column(verticalArrangement = Arrangement.spacedBy(SettingsGroupItemSpacing)) {
                builtinFonts.forEachIndexed { idx, font ->
                    val selected = effectiveSelection == font.id || (font.id == "default" && selectedFontId.isEmpty())
                    SettingsCardBlock(
                        shape = groupItemShape(idx, builtinFonts.size),
                        onClick = { onSelectFont(if (font.id == "default") "" else font.id) },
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
                                    text = font.title,
                                    style = MaterialTheme.typography.bodyLarge.copy(fontWeight = FontWeight.Medium),
                                )
                                Text(
                                    text = font.subtitle,
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                            if (selected) {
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
        item {
            Text(
                text = stringResource(R.string.settings_reading_font_fallback_note),
                style = MaterialTheme.typography.bodySmall.copy(fontSize = 11.sp, lineHeight = 16.sp),
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(horizontal = 8.dp),
            )
        }
        item { Spacer(Modifier.height(24.dp)) }
    }
}

/** Subpage 4: API Configuration (YouTube + LLM) */
@Composable
internal fun ApiSettingsSubpage(
    apiKey: String,
    quotaUsed: Int,
    youTubeRefreshing: Boolean,
    aiSettings: AiSettings,
    onApiKeyChange: (String) -> Unit,
    onApiKeyDone: () -> Unit,
    onUpdateAi: (AiSettings) -> Unit,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val zh = androidx.compose.ui.platform.LocalConfiguration.current.locales[0]?.language == "zh"
    var revealYtKey by remember { mutableStateOf(false) }
    var revealLlmKey by remember { mutableStateOf(false) }
    var llmTesting by remember { mutableStateOf(false) }
    var llmTestedOk by remember { mutableStateOf<Boolean?>(null) }
    val aiClient = remember { AiClient() }
    val provider = aiSettings.provider
    val llmKey = aiSettings.apiKeyFor(provider)
    val llmBaseUrl = aiSettings.baseUrl.ifBlank { provider.defaultBaseUrl }
    val llmModel = aiSettings.modelFor(provider).ifBlank { provider.defaultModel }

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item {
            ApiFieldCard {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Text(
                        text = stringResource(R.string.settings_youtube),
                        style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.SemiBold, fontSize = 14.sp),
                    )
                    ApiStatusPill(apiStatusLabel(apiKey, youTubeRefreshing, null, zh), ok = apiKey.isNotBlank())
                }
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            text = stringResource(R.string.settings_api_key),
                            style = MaterialTheme.typography.labelMedium.copy(fontSize = 11.5.sp),
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Text(
                            text = stringResource(R.string.settings_api_quota, quotaUsed),
                            style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.5.sp, fontFeatureSettings = "tnum"),
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    ApiInputField(
                        value = apiKey,
                        onValueChange = onApiKeyChange,
                        placeholder = stringResource(R.string.settings_api_key_hint),
                        mono = true,
                        visualTransformation = if (revealYtKey) VisualTransformation.None else PasswordVisualTransformation(),
                        trailing = {
                            ApiEyeButton(
                                revealed = revealYtKey,
                                onToggle = { revealYtKey = !revealYtKey },
                            )
                        },
                    )
                }
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.End,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    MiniPillButton(
                        text = stringResource(R.string.settings_api_clear),
                        enabled = apiKey.isNotBlank(),
                        mutedText = true,
                        onClick = { onApiKeyChange("") },
                    )
                    Spacer(Modifier.width(8.dp))
                    MiniPillButton(
                        text = stringResource(R.string.settings_api_test),
                        enabled = apiKey.isNotBlank() && !youTubeRefreshing,
                        onClick = onApiKeyDone,
                    )
                }
            }
        }
        item {
            ApiFieldCard {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Text(
                        text = stringResource(R.string.settings_llm_title),
                        style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.SemiBold, fontSize = 14.sp),
                    )
                    ApiStatusPill(apiStatusLabel(llmKey, llmTesting, llmTestedOk, zh), ok = llmKey.isNotBlank())
                }
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    FieldLabel(stringResource(R.string.settings_llm_provider))
                    SegmentedRow(
                        options = listOf(
                            AiProviderId.OPENAI to "OpenAI",
                            AiProviderId.GEMINI to "Gemini",
                            AiProviderId.OPENCODE_GO to "OpenCodeGo",
                            AiProviderId.DEEPSEEK to "DeepSeek",
                        ),
                        selected = provider,
                        compact = true,
                        onSelect = { next ->
                            onUpdateAi(
                                aiSettings.copy(
                                    provider = next,
                                    baseUrl = "",
                                ),
                            )
                            llmTestedOk = null
                        },
                    )
                }
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    FieldLabel(stringResource(R.string.settings_llm_base_url))
                    ApiInputField(
                        value = llmBaseUrl,
                        onValueChange = { onUpdateAi(aiSettings.copy(baseUrl = it)) },
                        placeholder = "https://api.openai.com/v1",
                        mono = true,
                    )
                }
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        FieldLabel(stringResource(R.string.settings_llm_api_key))
                        Text(
                            text = stringResource(R.string.settings_llm_encrypted),
                            style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.5.sp),
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    ApiInputField(
                        value = llmKey,
                        onValueChange = { onUpdateAi(aiSettings.withApiKey(provider, it)) },
                        placeholder = stringResource(R.string.settings_llm_key_placeholder),
                        mono = true,
                        visualTransformation = if (revealLlmKey) VisualTransformation.None else PasswordVisualTransformation(),
                        trailing = {
                            ApiEyeButton(
                                revealed = revealLlmKey,
                                onToggle = { revealLlmKey = !revealLlmKey },
                            )
                        },
                    )
                }
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    FieldLabel(stringResource(R.string.settings_llm_model))
                    ApiInputField(
                        value = llmModel,
                        onValueChange = { onUpdateAi(aiSettings.withModel(provider, it)) },
                        placeholder = provider.defaultModel,
                        mono = true,
                    )
                }
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.End,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    MiniPillButton(
                        text = stringResource(R.string.settings_api_clear),
                        enabled = llmKey.isNotBlank() || aiSettings.baseUrl.isNotBlank(),
                        mutedText = true,
                        onClick = {
                            onUpdateAi(aiSettings.clearProvider(provider))
                            llmTestedOk = null
                        },
                    )
                    Spacer(Modifier.width(8.dp))
                    MiniPillButton(
                        text = stringResource(R.string.settings_api_test),
                        enabled = llmKey.isNotBlank() && !llmTesting,
                        onClick = {
                            if (llmKey.isBlank()) {
                                llmTestedOk = false
                            } else {
                                llmTesting = true
                                llmTestedOk = null
                                scope.launch {
                                    llmTestedOk = try {
                                        aiClient.listModels(aiSettings, provider)
                                        true
                                    } catch (e: kotlinx.coroutines.CancellationException) {
                                        throw e
                                    } catch (e: Exception) {
                                        false
                                    }
                                    llmTesting = false
                                }
                            }
                        },
                    )
                    Spacer(Modifier.width(8.dp))
                    MiniPillButton(
                        text = stringResource(R.string.settings_api_save),
                        primary = true,
                        onClick = { onUpdateAi(aiSettings) },
                    )
                }
            }
        }
        item {
            Text(
                text = stringResource(R.string.settings_llm_security_note),
                style = MaterialTheme.typography.bodySmall.copy(fontSize = 11.sp, lineHeight = 16.sp),
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(horizontal = 8.dp),
            )
        }
        item { Spacer(Modifier.height(24.dp)) }
    }
}

private fun AiSettings.withApiKey(provider: AiProviderId, value: String): AiSettings = when (provider) {
    AiProviderId.OPENCODE_GO -> copy(openCodeGoApiKey = value)
    AiProviderId.DEEPSEEK -> copy(deepSeekApiKey = value)
    AiProviderId.OPENAI -> copy(openAiApiKey = value)
    AiProviderId.GEMINI -> copy(geminiApiKey = value)
}

private fun AiSettings.withModel(provider: AiProviderId, value: String): AiSettings = when (provider) {
    AiProviderId.OPENCODE_GO -> copy(openCodeGoModel = value)
    AiProviderId.DEEPSEEK -> copy(deepSeekModel = value)
    AiProviderId.OPENAI -> copy(openAiModel = value)
    AiProviderId.GEMINI -> copy(geminiModel = value)
}

private fun AiSettings.clearProvider(provider: AiProviderId): AiSettings =
    withApiKey(provider, "").withModel(provider, "").copy(baseUrl = "")

@Composable
private fun ApiFieldCard(content: @Composable ColumnScope.() -> Unit) {
    Surface(
        shape = RoundedCornerShape(22.dp),
        color = MaterialTheme.colorScheme.surfaceContainerLowest,
        contentColor = MaterialTheme.colorScheme.onSurface,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(
            modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 14.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
            content = content,
        )
    }
}

@Composable
private fun apiStatusLabel(value: String, testing: Boolean, tested: Boolean?, zh: Boolean): String = when {
    testing -> stringResource(R.string.settings_api_testing)
    tested == true -> stringResource(R.string.settings_api_test_ok)
    tested == false -> if (zh) "请先填写" else "Fill in first"
    value.isNotBlank() -> stringResource(R.string.settings_api_configured)
    else -> stringResource(R.string.settings_api_not_configured)
}

@Composable
private fun ApiStatusPill(text: String, ok: Boolean) {
    Surface(
        shape = CircleShape,
        color = if (ok) MaterialTheme.colorScheme.secondaryContainer else MaterialTheme.colorScheme.surfaceContainer,
    ) {
        Text(
            text = text,
            style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.5.sp, fontWeight = FontWeight.SemiBold),
            color = if (ok) MaterialTheme.colorScheme.onSecondaryContainer else MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp),
        )
    }
}

@Composable
private fun FieldLabel(text: String) {
    Text(
        text = text,
        style = MaterialTheme.typography.labelMedium.copy(fontSize = 11.5.sp, fontWeight = FontWeight.Medium),
        color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
}

@Composable
private fun ApiEyeButton(revealed: Boolean, onToggle: () -> Unit) {
    Box(
        modifier = Modifier
            .size(32.dp)
            .clip(CircleShape)
            .clickable(onClick = onToggle),
        contentAlignment = Alignment.Center,
    ) {
        Icon(
            imageVector = if (revealed) Icons.Filled.VisibilityOff else Icons.Filled.Visibility,
            contentDescription = stringResource(
                if (revealed) R.string.settings_ai_key_hide else R.string.settings_ai_key_reveal,
            ),
            tint = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.size(18.dp),
        )
    }
}

@Composable
private fun ApiInputField(
    value: String,
    onValueChange: (String) -> Unit,
    placeholder: String,
    mono: Boolean,
    modifier: Modifier = Modifier,
    visualTransformation: VisualTransformation = VisualTransformation.None,
    trailing: (@Composable () -> Unit)? = null,
) {
    val shape = RoundedCornerShape(10.dp)
    Row(
        modifier = modifier
            .fillMaxWidth()
            .height(40.dp)
            .clip(shape)
            .background(MaterialTheme.colorScheme.surfaceContainerLow)
            .border(1.dp, MaterialTheme.colorScheme.outlineVariant, shape)
            .padding(start = 12.dp, end = if (trailing != null) 4.dp else 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        BasicTextField(
            value = value,
            onValueChange = onValueChange,
            singleLine = true,
            textStyle = TextStyle(
                fontFamily = if (mono) FontFamily.Monospace else FontFamily.Default,
                fontSize = 12.5.sp,
                color = MaterialTheme.colorScheme.onSurface,
            ),
            visualTransformation = visualTransformation,
            cursorBrush = SolidColor(MaterialTheme.colorScheme.primary),
            modifier = Modifier.weight(1f),
            decorationBox = { inner ->
                Box(contentAlignment = Alignment.CenterStart) {
                    if (value.isEmpty()) {
                        Text(
                            text = placeholder,
                            style = MaterialTheme.typography.bodySmall.copy(
                                fontSize = 12.5.sp,
                                fontFamily = FontFamily.Default,
                            ),
                            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.72f),
                            maxLines = 1,
                        )
                    }
                    inner()
                }
            },
        )
        trailing?.invoke()
    }
}

@Composable
private fun MiniPillButton(
    text: String,
    onClick: () -> Unit,
    enabled: Boolean = true,
    primary: Boolean = false,
    mutedText: Boolean = false,
) {
    Surface(
        onClick = onClick,
        enabled = enabled,
        shape = CircleShape,
        color = if (primary) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.surfaceContainerLow,
        contentColor = if (primary) MaterialTheme.colorScheme.onPrimary else MaterialTheme.colorScheme.onSurface,
        border = if (primary) null else BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = Modifier.height(34.dp),
    ) {
        Box(
            modifier = Modifier.padding(horizontal = 13.dp),
            contentAlignment = Alignment.Center,
        ) {
            Text(
                text = text,
                style = MaterialTheme.typography.labelMedium.copy(fontSize = 12.sp, fontWeight = FontWeight.SemiBold),
                color = when {
                    !enabled -> MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.4f)
                    mutedText -> MaterialTheme.colorScheme.onSurfaceVariant
                    primary -> MaterialTheme.colorScheme.onPrimary
                    else -> MaterialTheme.colorScheme.onSurface
                },
                maxLines = 1,
            )
        }
    }
}

@Composable
private fun <T> SegmentedRow(
    options: List<Pair<T, String>>,
    selected: T,
    onSelect: (T) -> Unit,
    modifier: Modifier = Modifier,
    compact: Boolean = false,
) {
    val shape = RoundedCornerShape(14.dp)
    Row(
        modifier = modifier
            .fillMaxWidth()
            .clip(shape)
            .background(MaterialTheme.colorScheme.surfaceContainerLow)
            .border(1.dp, MaterialTheme.colorScheme.outlineVariant, shape)
            .padding(3.dp),
        horizontalArrangement = Arrangement.spacedBy(3.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        options.forEach { (value, label) ->
            val active = value == selected
            Box(
                modifier = Modifier
                    .weight(1f)
                    .height(30.dp)
                    .clip(RoundedCornerShape(11.dp))
                    .background(if (active) MaterialTheme.colorScheme.primaryContainer else Color.Transparent)
                    .clickable { onSelect(value) },
                contentAlignment = Alignment.Center,
            ) {
                Text(
                    text = label,
                    style = MaterialTheme.typography.labelMedium.copy(
                        fontSize = if (compact) 10.5.sp else 11.5.sp,
                        fontWeight = if (active) FontWeight.SemiBold else FontWeight.Medium,
                    ),
                    color = if (active) MaterialTheme.colorScheme.onPrimaryContainer else MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                )
            }
        }
    }
}

@Composable
private fun PromptTextArea(
    value: String,
    onValueChange: (String) -> Unit,
    placeholder: String,
) {
    val shape = RoundedCornerShape(14.dp)
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 74.dp)
            .clip(shape)
            .background(MaterialTheme.colorScheme.surfaceContainerLow)
            .border(1.dp, MaterialTheme.colorScheme.outlineVariant, shape)
            .padding(horizontal = 12.dp, vertical = 10.dp),
    ) {
        BasicTextField(
            value = value,
            onValueChange = onValueChange,
            textStyle = TextStyle(
                fontSize = 12.5.sp,
                lineHeight = 18.75.sp,
                color = MaterialTheme.colorScheme.onSurface,
            ),
            cursorBrush = SolidColor(MaterialTheme.colorScheme.primary),
            modifier = Modifier.fillMaxWidth(),
            decorationBox = { inner ->
                Box {
                    if (value.isEmpty()) {
                        Text(
                            placeholder,
                            style = MaterialTheme.typography.bodySmall.copy(fontSize = 12.5.sp),
                            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.72f),
                        )
                    }
                    inner()
                }
            },
        )
    }
}

private fun targetCodeFor(language: String): String {
    val normalized = language.lowercase()
    return when {
        normalized.contains("traditional") || normalized.contains("繁體") || normalized == "zh-tw" -> "zh-TW"
        normalized.contains("japanese") || normalized.contains("日本語") || normalized == "ja" -> "ja"
        normalized.contains("english") || normalized == "en" -> "en"
        else -> "zh-CN"
    }
}

private fun languageForTargetCode(code: String): String = when (code) {
    "zh-TW" -> "Traditional Chinese (繁體中文)"
    "en" -> "English"
    "ja" -> "Japanese (日本語)"
    else -> "Simplified Chinese (简体中文)"
}

/** Subpage 5: AI Summary & Translation */
@Composable
internal fun AiSettingsSubpage(
    aiSettings: AiSettings,
    onUpdateAi: (AiSettings) -> Unit,
) {
    val zh = androidx.compose.ui.platform.LocalConfiguration.current.locales[0]?.language == "zh"
    val summaryPrompt = aiSettings.summaryPrompt.ifBlank { AiReadingDefaults.DEFAULT_SUMMARY_PROMPT }
    val translationPrompt = aiSettings.translationPrompt.ifBlank { AiReadingDefaults.DEFAULT_TRANSLATION_PROMPT }
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 4.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item {
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(
                    text = stringResource(R.string.settings_ai_summary_sec),
                    style = MaterialTheme.typography.labelMedium.copy(fontSize = 12.sp, lineHeight = 16.sp, fontWeight = FontWeight.Medium),
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(start = 6.dp, top = 4.dp),
                )
                Column(verticalArrangement = Arrangement.spacedBy(SettingsGroupItemSpacing)) {
                    SettingsCardSwitch(
                        title = stringResource(R.string.settings_ai_summary_enabled_title),
                        subtitle = stringResource(R.string.settings_ai_summary_enabled_sub),
                        icon = Icons.Outlined.AutoAwesome,
                        checked = aiSettings.summaryEnabled,
                        shape = groupItemShape(0, 2),
                        onCheckedChange = { onUpdateAi(aiSettings.copy(summaryEnabled = it)) },
                    )
                    SettingsCardSwitch(
                        title = stringResource(R.string.settings_ai_summary_auto_title),
                        subtitle = stringResource(R.string.settings_ai_summary_auto_sub),
                        icon = null,
                        checked = aiSettings.summaryAutoLong,
                        enabled = aiSettings.summaryEnabled,
                        shape = groupItemShape(1, 2),
                        onCheckedChange = { onUpdateAi(aiSettings.copy(summaryAutoLong = it)) },
                    )
                }
            }
        }
        item {
            ApiFieldCard {
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    FieldLabel(stringResource(R.string.settings_ai_summary_length_title))
                    SegmentedRow(
                        options = listOf(
                            AiSummaryLength.SHORT to stringResource(R.string.settings_ai_summary_length_short),
                            AiSummaryLength.STANDARD to stringResource(R.string.settings_ai_summary_length_standard),
                            AiSummaryLength.DETAILED to stringResource(R.string.settings_ai_summary_length_detailed),
                        ),
                        selected = aiSettings.summaryLength,
                        onSelect = { onUpdateAi(aiSettings.copy(summaryLength = it)) },
                    )
                }
                Spacer(Modifier.height(4.dp))
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        FieldLabel(stringResource(R.string.settings_ai_summary_prompt_title))
                        Text(
                            text = stringResource(R.string.settings_ai_prompt_reset),
                            style = MaterialTheme.typography.labelMedium.copy(fontSize = 11.sp, fontWeight = FontWeight.SemiBold),
                            color = MaterialTheme.colorScheme.primary,
                            modifier = Modifier.clickable {
                                onUpdateAi(aiSettings.copy(summaryPrompt = ""))
                            },
                        )
                    }
                    PromptTextArea(
                        value = summaryPrompt,
                        onValueChange = { onUpdateAi(aiSettings.copy(summaryPrompt = it)) },
                        placeholder = if (zh) "输入总结要求…" else "Summary instructions…",
                    )
                }
            }
        }
        item {
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(
                    text = stringResource(R.string.settings_ai_translation_sec),
                    style = MaterialTheme.typography.labelMedium.copy(fontSize = 12.sp, lineHeight = 16.sp, fontWeight = FontWeight.Medium),
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(start = 6.dp, top = 4.dp),
                )
                Column(verticalArrangement = Arrangement.spacedBy(SettingsGroupItemSpacing)) {
                    SettingsCardSwitch(
                        title = stringResource(R.string.settings_ai_translate_enabled_title),
                        subtitle = stringResource(R.string.settings_ai_translate_enabled_sub),
                        icon = Icons.Outlined.Language,
                        checked = aiSettings.translateEnabled,
                        shape = groupItemShape(0, 3),
                        onCheckedChange = { onUpdateAi(aiSettings.copy(translateEnabled = it)) },
                    )
                    SettingsCardSwitch(
                        title = stringResource(R.string.settings_ai_auto_body),
                        subtitle = stringResource(R.string.settings_ai_auto_body_helper),
                        icon = null,
                        checked = aiSettings.autoTranslateBody,
                        enabled = aiSettings.translateEnabled,
                        shape = groupItemShape(1, 3),
                        onCheckedChange = { onUpdateAi(aiSettings.copy(autoTranslateBody = it)) },
                    )
                    SettingsCardSwitch(
                        title = stringResource(R.string.settings_ai_auto_titles),
                        subtitle = stringResource(R.string.settings_ai_auto_titles_helper),
                        icon = null,
                        checked = aiSettings.autoTranslateTitles,
                        enabled = aiSettings.translateEnabled,
                        shape = groupItemShape(2, 3),
                        onCheckedChange = { onUpdateAi(aiSettings.copy(autoTranslateTitles = it)) },
                    )
                }
            }
        }
        item {
            ApiFieldCard {
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    FieldLabel(stringResource(R.string.settings_ai_target_lang))
                    val currentTarget = targetCodeFor(aiSettings.targetLanguage)
                    SegmentedRow(
                        options = listOf(
                            "zh-CN" to (if (zh) "简体" else "Hans"),
                            "zh-TW" to (if (zh) "繁体" else "Hant"),
                            "en" to "EN",
                            "ja" to "日本語",
                        ),
                        selected = currentTarget,
                        onSelect = { onUpdateAi(aiSettings.copy(targetLanguage = languageForTargetCode(it))) },
                    )
                }
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    FieldLabel(stringResource(R.string.settings_ai_display_mode))
                    SegmentedRow(
                        options = listOf(
                            "bilingual" to (if (zh) "双语对照" else "Bilingual"),
                            "target" to (if (zh) "仅译文" else "Translated only"),
                        ),
                        selected = aiSettings.translateMode,
                        onSelect = { onUpdateAi(aiSettings.copy(translateMode = it)) },
                    )
                }
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        FieldLabel(if (zh) "自定义翻译提示词" else "Custom translation prompt")
                        Text(
                            text = stringResource(R.string.settings_ai_prompt_reset),
                            style = MaterialTheme.typography.labelMedium.copy(fontSize = 11.sp, fontWeight = FontWeight.SemiBold),
                            color = MaterialTheme.colorScheme.primary,
                            modifier = Modifier.clickable {
                                onUpdateAi(aiSettings.copy(translationPrompt = ""))
                            },
                        )
                    }
                    PromptTextArea(
                        value = translationPrompt,
                        onValueChange = { onUpdateAi(aiSettings.copy(translationPrompt = it)) },
                        placeholder = if (zh) "输入翻译风格要求…" else "Translation style…",
                    )
                }
            }
        }
        item {
            Text(
                text = stringResource(R.string.settings_ai_summary_prompt_helper),
                style = MaterialTheme.typography.bodySmall.copy(fontSize = 11.sp, lineHeight = 16.sp),
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(horizontal = 8.dp),
            )
        }
        item { Spacer(Modifier.height(24.dp)) }
    }
}

internal enum class AppearanceSection {
    THEME_COLOR,
    MOTION_FEEDBACK,
}

internal enum class AppearanceSettingItem(val section: AppearanceSection) {
    THEME_MODE(AppearanceSection.THEME_COLOR),
    AMOLED(AppearanceSection.THEME_COLOR),
    PALETTE(AppearanceSection.THEME_COLOR),
    SCHEME_STYLE(AppearanceSection.THEME_COLOR),
    DOCK_FOLLOW_THEME(AppearanceSection.THEME_COLOR),
    REDUCE_MOTION(AppearanceSection.MOTION_FEEDBACK),
}

internal fun appearanceItemsIn(section: AppearanceSection): List<AppearanceSettingItem> =
    AppearanceSettingItem.entries.filter { it.section == section }

internal fun appearancePaletteShowsSubtitle(): Boolean = true

/** Subpage 6: Appearance (matches folio-android-clean.html appearance subpage) */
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
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        item {
            Column(verticalArrangement = Arrangement.spacedBy(SettingsGroupItemSpacing)) {
                themeColorItems.forEachIndexed { index, item ->
                    val shape = groupItemShape(index, themeColorItems.size)
                    when (item) {
                        AppearanceSettingItem.THEME_MODE -> {
                            val selectedThemeKey = when {
                                appearance.themeMode == ThemeMode.DARK && appearance.amoledPureBlack -> "AMOLED"
                                appearance.themeMode == ThemeMode.DARK -> "DARK"
                                appearance.themeMode == ThemeMode.LIGHT -> "LIGHT"
                                else -> "SYSTEM"
                            }
                            val currentThemeLabel = stringResource(themeLabelRes(appearance.themeMode))
                            SettingsDropdownRow(
                                title = stringResource(R.string.settings_theme),
                                subtitle = currentThemeLabel,
                                icon = Icons.Outlined.Smartphone,
                                selectedValue = selectedThemeKey,
                                options = listOf(
                                    ThemeMode.SYSTEM.name to stringResource(R.string.theme_system),
                                    ThemeMode.LIGHT.name to stringResource(R.string.theme_light),
                                    ThemeMode.DARK.name to stringResource(R.string.theme_dark),
                                    "AMOLED" to stringResource(R.string.theme_amoled),
                                ),
                                shape = shape,
                                showValue = true,
                                showChevron = false,
                                onSelect = { name ->
                                    when (name) {
                                        "AMOLED" -> onUpdateAppearance(
                                            appearance.copy(themeMode = ThemeMode.DARK, amoledPureBlack = true),
                                        )
                                        ThemeMode.DARK.name -> onUpdateAppearance(
                                            appearance.copy(themeMode = ThemeMode.DARK, amoledPureBlack = false),
                                        )
                                        ThemeMode.LIGHT.name -> onUpdateAppearance(
                                            appearance.copy(themeMode = ThemeMode.LIGHT, amoledPureBlack = false),
                                        )
                                        ThemeMode.SYSTEM.name -> onUpdateAppearance(
                                            appearance.copy(themeMode = ThemeMode.SYSTEM, amoledPureBlack = false),
                                        )
                                    }
                                },
                            )
                        }
                        AppearanceSettingItem.AMOLED -> SettingsCardSwitch(
                            title = "AMOLED",
                            subtitle = stringResource(R.string.settings_amoled_subtitle),
                            icon = Icons.Outlined.Contrast,
                            checked = appearance.amoledPureBlack,
                            shape = shape,
                            onCheckedChange = { onUpdateAppearance(appearance.copy(amoledPureBlack = it)) },
                        )
                        AppearanceSettingItem.PALETTE -> SettingsDropdownRow(
                            title = stringResource(R.string.settings_palette_title),
                            subtitle = stringResource(paletteLabelRes(appearance.palette)),
                            leadingContent = {
                                Box(
                                    modifier = Modifier
                                        .size(20.dp)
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
                            showValue = false,
                            showChevron = true,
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
                            subtitle = stringResource(schemeStyleLabelRes(appearance.schemeStyle)),
                            icon = Icons.Outlined.Style,
                            selectedValue = appearance.schemeStyle.name,
                            options = ColorSchemeStyle.entries.map { style ->
                                style.name to stringResource(schemeStyleLabelRes(style))
                            },
                            shape = shape,
                            showValue = false,
                            showChevron = true,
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
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(
                    text = stringResource(R.string.settings_motion_feedback_section),
                    style = MaterialTheme.typography.labelLarge.copy(fontWeight = FontWeight.Medium),
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(start = 10.dp, end = 10.dp),
                )
                Column(verticalArrangement = Arrangement.spacedBy(SettingsGroupItemSpacing)) {
                    motionFeedbackItems.forEachIndexed { index, item ->
                        val shape = groupItemShape(index, motionFeedbackItems.size)
                        when (item) {
                            AppearanceSettingItem.REDUCE_MOTION -> SettingsCardSwitch(
                                title = stringResource(R.string.settings_reduce_motion_title),
                                subtitle = if (language == "zh") {
                                    "减少持续运动和大范围空间位移，保留必要的状态反馈。"
                                } else {
                                    "Reduce continuous motion and large spatial movement while keeping essential feedback."
                                },
                                icon = Icons.Outlined.VisibilityOff,
                                checked = appearance.reduceMotion,
                                shape = shape,
                                onCheckedChange = { onUpdateAppearance(appearance.copy(reduceMotion = it)) },
                            )
                            else -> Unit
                        }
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
    val zh = androidx.compose.ui.platform.LocalConfiguration.current.locales[0]?.language == "zh"
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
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
                            style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.SemiBold, fontSize = 17.sp),
                        )
                        val shownVersion = versionLabel.substringAfterLast(' ').trim().ifEmpty { "0.1.0" }
                        Text(
                            text = stringResource(
                                R.string.settings_about_version,
                                shownVersion,
                                com.simon.youtubereader.BuildConfig.VERSION_CODE,
                            ),
                            style = MaterialTheme.typography.bodySmall.copy(fontSize = 12.5.sp),
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Text(
                            text = com.simon.youtubereader.BuildConfig.APPLICATION_ID,
                            style = MaterialTheme.typography.labelSmall.copy(
                                fontFamily = FontFamily.Monospace,
                                fontSize = 10.5.sp,
                            ),
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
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
                    Icon(
                        painter = painterResource(R.drawable.ic_github),
                        contentDescription = null,
                        tint = MaterialTheme.colorScheme.onSurface,
                        modifier = Modifier.size(22.dp),
                    )
                    Spacer(Modifier.width(14.dp))
                    Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                        Text(
                            text = stringResource(R.string.settings_about_repo_title),
                            style = MaterialTheme.typography.bodyLarge,
                        )
                        Text(
                            text = stringResource(R.string.settings_about_repo_value),
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    Icon(
                        imageVector = androidx.compose.material.icons.Icons.AutoMirrored.Filled.OpenInNew,
                        contentDescription = null,
                        tint = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.size(18.dp),
                    )
                }
            }
        }
        item {
            DiagnosticsSection()
        }
        item { Spacer(Modifier.height(12.dp)) }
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
