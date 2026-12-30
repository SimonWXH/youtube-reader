package com.simon.youtubereader.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.ChevronRight
import androidx.compose.material.icons.filled.Remove
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Slider
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.simon.youtubereader.R
import com.simon.youtubereader.data.ImportedFont
import com.simon.youtubereader.data.ReadingThemePreset
import kotlin.math.roundToInt

/**
 * Shared M3E card-style reading appearance & font chooser bottom sheet.
 * Serves both WeRead book detail notes and RSS / Read Later article readers.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ReadingAppearanceSheet(
    theme: ReadingThemePreset,
    onThemeChange: (ReadingThemePreset) -> Unit,
    fontSizeSp: Int,
    onFontSizeChange: (Int) -> Unit,
    importedFonts: List<ImportedFont>,
    selectedFontId: String,
    onSelectFont: (String) -> Unit,
    onDismiss: () -> Unit,
    minFontSizeSp: Int = ReadingThemePreset.MIN_FONT_SIZE_SP,
    maxFontSizeSp: Int = ReadingThemePreset.MAX_FONT_SIZE_SP,
    extraContent: @Composable ColumnScope.() -> Unit = {},
) {
    var showFontPicker by remember { mutableStateOf(false) }
    val selectedFont = importedFonts.firstOrNull { it.id == selectedFontId }
    val previewFamily = remember(selectedFont) { readingFontFamily(selectedFont) }
    val selectedFontName = selectedFont?.name ?: stringResource(R.string.reading_font_default_geist)

    val sheetState = androidx.compose.material3.rememberModalBottomSheetState(skipPartiallyExpanded = true)
    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = sheetState) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 20.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Text(
                text = stringResource(R.string.reading_typography),
                style = MaterialTheme.typography.titleMedium,
                fontWeight = FontWeight.SemiBold,
            )

            // Live sample sentence styled with the selected theme, font, and size.
            Surface(
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(16.dp),
                color = Color(theme.backgroundArgb),
                contentColor = Color(theme.textArgb),
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
            ) {
                Text(
                    text = stringResource(R.string.reading_appearance_sample),
                    fontFamily = previewFamily,
                    fontSize = fontSizeSp.sp,
                    lineHeight = (fontSizeSp * 1.55f).sp,
                    modifier = Modifier.padding(horizontal = 16.dp, vertical = 14.dp),
                )
            }

            // 4 theme swatches: Soft / Slate / Ink / Night.
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                ReadingThemePreset.entries.forEach { preset ->
                    val active = preset == theme
                    Surface(
                        modifier = Modifier
                            .weight(1f)
                            .clip(RoundedCornerShape(14.dp))
                            .clickable { onThemeChange(preset) },
                        shape = RoundedCornerShape(14.dp),
                        color = Color(preset.backgroundArgb),
                        contentColor = Color(preset.textArgb),
                        border = BorderStroke(
                            width = if (active) 2.dp else 1.dp,
                            color = if (active) MaterialTheme.colorScheme.primary
                            else MaterialTheme.colorScheme.outlineVariant,
                        ),
                    ) {
                        Column(
                            modifier = Modifier.padding(vertical = 10.dp, horizontal = 6.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.spacedBy(2.dp),
                        ) {
                            Text(
                                text = "Aa",
                                style = MaterialTheme.typography.titleSmall,
                                fontWeight = FontWeight.Bold,
                            )
                            Text(
                                text = stringResource(themeLabelRes(preset)),
                                style = MaterialTheme.typography.labelSmall,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                }
            }

            // Font size slider with - / + buttons and tabular-nums readout.
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text(stringResource(R.string.reading_font_size), style = MaterialTheme.typography.bodyMedium)
                Text(
                    stringResource(R.string.reading_font_size_value, fontSizeSp),
                    style = MaterialTheme.typography.labelLarge.copy(fontFeatureSettings = "tnum"),
                    color = MaterialTheme.colorScheme.primary,
                )
            }
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                IconButton(
                    onClick = { onFontSizeChange((fontSizeSp - 1).coerceAtLeast(minFontSizeSp)) },
                    enabled = fontSizeSp > minFontSizeSp,
                    modifier = Modifier.size(48.dp),
                ) {
                    Icon(Icons.Filled.Remove, stringResource(R.string.reading_font_decrease))
                }
                Slider(
                    value = fontSizeSp.toFloat(),
                    onValueChange = { onFontSizeChange(it.roundToInt().coerceIn(minFontSizeSp, maxFontSizeSp)) },
                    valueRange = minFontSizeSp.toFloat()..maxFontSizeSp.toFloat(),
                    modifier = Modifier.weight(1f),
                )
                IconButton(
                    onClick = { onFontSizeChange((fontSizeSp + 1).coerceAtMost(maxFontSizeSp)) },
                    enabled = fontSizeSp < maxFontSizeSp,
                    modifier = Modifier.size(48.dp),
                ) {
                    Icon(Icons.Filled.Add, stringResource(R.string.reading_font_increase))
                }
            }

            // Inline font family list (no nested sheet needed).
            Text(
                text = if (androidx.compose.ui.platform.LocalConfiguration.current.locales[0]?.language == "zh") "阅读字体" else "Reading font",
                style = MaterialTheme.typography.labelLarge,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                val zh = androidx.compose.ui.platform.LocalConfiguration.current.locales[0]?.language == "zh"
                val presetFonts = listOf(
                    "" to (if (zh) "默认 Geist + 中文回落" else "Default Geist + CJK fallback"),
                    "builtin:lxgw" to (if (zh) "霞鹜文楷" else "LXGW WenKai"),
                    "builtin:sarasa" to (if (zh) "更纱黑体" else "Sarasa Gothic"),
                    "builtin:serif" to (if (zh) "人文衬线" else "Humanist Serif"),
                    "builtin:mono" to (if (zh) "等宽排版" else "Monospace"),
                )
                presetFonts.forEach { (id, label) ->
                    FontOptionRow(
                        name = label,
                        subtitle = if (id.isEmpty()) stringResource(R.string.reading_font_builtin) else "",
                        selected = selectedFontId == id,
                        onClick = { onSelectFont(id) },
                    )
                }
                importedFonts.forEach { font ->
                    FontOptionRow(
                        name = font.name,
                        subtitle = stringResource(R.string.reading_font_imported),
                        selected = selectedFontId == font.id,
                        onClick = { onSelectFont(font.id) },
                    )
                }
            }

            // Inline reading assistance controls.
            extraContent()
            Spacer(Modifier.height(16.dp))
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ChooseFontSheet(
    importedFonts: List<ImportedFont>,
    selectedFontId: String,
    onSelectFont: (String) -> Unit,
    onDismiss: () -> Unit,
) {
    val sheetState = androidx.compose.material3.rememberModalBottomSheetState(skipPartiallyExpanded = true)
    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = sheetState) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 20.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Text(
                text = stringResource(R.string.reading_choose_font),
                style = MaterialTheme.typography.titleMedium,
                fontWeight = FontWeight.SemiBold,
            )
            FontOptionRow(
                name = stringResource(R.string.reading_font_default_geist),
                subtitle = stringResource(R.string.reading_font_builtin),
                selected = selectedFontId.isEmpty(),
                onClick = { onSelectFont("") },
            )
            importedFonts.forEach { font ->
                FontOptionRow(
                    name = font.name,
                    subtitle = stringResource(R.string.reading_font_imported),
                    selected = selectedFontId == font.id,
                    onClick = { onSelectFont(font.id) },
                )
            }
            if (importedFonts.isEmpty()) {
                Text(
                    text = stringResource(R.string.reading_font_import_hint),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(top = 4.dp),
                )
            }
            Spacer(Modifier.height(16.dp))
        }
    }
}

@Composable
private fun FontOptionRow(
    name: String,
    subtitle: String,
    selected: Boolean,
    onClick: () -> Unit,
) {
    Surface(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(14.dp))
            .clickable(onClick = onClick),
        shape = RoundedCornerShape(14.dp),
        color = if (selected) MaterialTheme.colorScheme.primaryContainer
        else MaterialTheme.colorScheme.surfaceContainerLow,
        border = BorderStroke(
            width = 1.dp,
            color = if (selected) MaterialTheme.colorScheme.primary
            else MaterialTheme.colorScheme.outlineVariant,
        ),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = name,
                    style = MaterialTheme.typography.bodyMedium,
                    fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    text = subtitle,
                    style = MaterialTheme.typography.labelSmall,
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

private fun themeLabelRes(preset: ReadingThemePreset): Int = when (preset) {
    ReadingThemePreset.SOFT -> R.string.reading_theme_soft
    ReadingThemePreset.SLATE -> R.string.reading_theme_slate
    ReadingThemePreset.INK -> R.string.reading_theme_ink
    ReadingThemePreset.NIGHT -> R.string.reading_theme_night
}
