package com.simon.youtubereader.ui.rss

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateContentSize
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.AutoAwesome
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.KeyboardArrowUp
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Stop
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.simon.youtubereader.R
import com.simon.youtubereader.data.AiSummaryLength
import com.simon.youtubereader.ui.FolioSpatialDecelEasing
import com.simon.youtubereader.ui.LocalReduceMotion
import kotlinx.coroutines.launch

data class AiSummaryCardState(
    val loading: Boolean = false,
    val summary: String = "",
    val error: String = "",
)

private data class SummaryParts(val tldr: String, val points: List<String>)

private fun parseSummaryParts(raw: String): SummaryParts {
    val lines = raw.trim().lines().map { it.trim() }.filter { it.isNotEmpty() }
    val tldr = StringBuilder()
    val points = ArrayList<String>()
    for (line in lines) {
        val bullet = line.startsWith("- ") || line.startsWith("* ") || line.startsWith("• ")
        val numbered = line.length > 2 && line[0].isDigit() && (line[1] == '.' || line[1] == '、')
        if (bullet || numbered) {
            val body = if (bullet) line.drop(2).trim() else line.drop(2).trim()
            if (body.isNotEmpty()) points += body
        } else if (points.isEmpty()) {
            if (tldr.isNotEmpty()) tldr.append(' ')
            tldr.append(line)
        } else {
            points += line
        }
    }
    return SummaryParts(tldr.toString().trim(), points)
}

/**
 * Collapsible AI article summary card matching folio-android-clean.html:
 * sparkles badge, title, length chip, icon-only actions, TL;DR + bullet
 * points with streaming caret, and a prompt/length + provider/model footer.
 */
@Composable
fun AiSummaryCard(
    state: AiSummaryCardState,
    onRegenerate: () -> Unit,
    modifier: Modifier = Modifier,
    onStop: () -> Unit = {},
    themeTokens: com.simon.youtubereader.ui.FolioReadingThemeTokens? = null,
    summaryLength: AiSummaryLength = AiSummaryLength.STANDARD,
    modelLabel: String = "",
) {
    var expanded by rememberSaveable { mutableStateOf(true) }
    var copied by rememberSaveable { mutableStateOf(false) }
    val clipboard = LocalClipboardManager.current
    val isZh = LocalConfiguration.current.locales[0].language == "zh"
    val reduceMotion = LocalReduceMotion.current
    val spatialSpec = MaterialTheme.motionScheme.defaultSpatialSpec<androidx.compose.ui.unit.IntSize>()
    val effectsSpec = MaterialTheme.motionScheme.fastEffectsSpec<Float>()
    val accent = themeTokens?.aiAccent ?: MaterialTheme.colorScheme.primary
    val fg = themeTokens?.foreground ?: MaterialTheme.colorScheme.onSurface
    val muted = fg.copy(alpha = 0.58f)
    val enterAlpha = remember { Animatable(if (reduceMotion) 1f else 0f) }
    val enterOffsetY = remember { Animatable(if (reduceMotion) 0f else -6f) }
    val enterScale = remember { Animatable(if (reduceMotion) 1f else 0.96f) }
    LaunchedEffect(reduceMotion) {
        if (reduceMotion) {
            enterAlpha.snapTo(1f)
            enterOffsetY.snapTo(0f)
            enterScale.snapTo(1f)
        } else {
            launch { enterAlpha.animateTo(1f, tween(durationMillis = 220, easing = LinearEasing)) }
            launch { enterOffsetY.animateTo(0f, tween(durationMillis = 300, easing = FolioSpatialDecelEasing)) }
            launch { enterScale.animateTo(1f, tween(durationMillis = 300, easing = FolioSpatialDecelEasing)) }
        }
    }

    val infinite = rememberInfiniteTransition(label = "ai-stream-pulse")
    val dotAlpha by infinite.animateFloat(
        initialValue = 0.3f,
        targetValue = 1f,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = 475, easing = LinearEasing),
            repeatMode = RepeatMode.Reverse,
        ),
        label = "ai-dot-alpha",
    )

    val parts = remember(state.summary) { parseSummaryParts(state.summary) }
    val lengthLabel = stringResource(
        when (summaryLength) {
            AiSummaryLength.SHORT -> R.string.settings_ai_summary_length_short
            AiSummaryLength.STANDARD -> R.string.settings_ai_summary_length_standard
            AiSummaryLength.DETAILED -> R.string.settings_ai_summary_length_detailed
        },
    )
    val collapsedHint = if (state.loading) {
        if (isZh) "生成中…" else "Streaming…"
    } else {
        if (isZh) "${parts.points.size.coerceAtLeast(if (parts.tldr.isBlank()) 0 else 1)} 条要点" else "${parts.points.size.coerceAtLeast(if (parts.tldr.isBlank()) 0 else 1)} points"
    }

    Surface(
        modifier = modifier
            .fillMaxWidth()
            .graphicsLayer {
                alpha = enterAlpha.value
                translationY = enterOffsetY.value.dp.toPx()
                scaleX = enterScale.value
                scaleY = enterScale.value
                transformOrigin = TransformOrigin(0.5f, 0f)
            }
            .animateContentSize(animationSpec = spatialSpec),
        shape = RoundedCornerShape(if (expanded) 18.dp else 15.dp),
        color = themeTokens?.aiBackground ?: MaterialTheme.colorScheme.surfaceContainerLow,
        border = BorderStroke(
            width = 1.dp,
            color = if (state.loading) accent.copy(alpha = 0.45f) else (themeTokens?.aiBorder ?: MaterialTheme.colorScheme.outlineVariant),
        ),
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 12.dp, vertical = if (expanded) 12.dp else 9.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Box(
                    modifier = Modifier
                        .size(24.dp)
                        .clip(RoundedCornerShape(8.dp))
                        .background(themeTokens?.aiBadgeBackground ?: MaterialTheme.colorScheme.primaryContainer),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(
                        imageVector = Icons.Filled.AutoAwesome,
                        contentDescription = null,
                        tint = accent,
                        modifier = Modifier.size(14.dp),
                    )
                }
                Text(
                    text = stringResource(R.string.ai_summary_badge),
                    fontSize = 13.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = fg,
                    maxLines = 1,
                )
                Surface(
                    shape = CircleShape,
                    color = fg.copy(alpha = 0.07f),
                ) {
                    Text(
                        text = lengthLabel,
                        fontSize = 10.5.sp,
                        fontWeight = FontWeight.Medium,
                        color = fg.copy(alpha = 0.74f),
                        modifier = Modifier.padding(horizontal = 7.dp, vertical = 2.dp),
                        maxLines = 1,
                    )
                }
                if (state.loading) {
                    Box(
                        modifier = Modifier
                            .size(6.dp)
                            .graphicsLayer { alpha = if (reduceMotion) 1f else dotAlpha }
                            .clip(CircleShape)
                            .background(accent),
                    )
                }
                if (!expanded) {
                    Text(
                        text = collapsedHint,
                        fontSize = 11.5.sp,
                        color = fg.copy(alpha = 0.65f),
                        maxLines = 1,
                        modifier = Modifier.weight(1f),
                    )
                } else {
                    Spacer(Modifier.weight(1f))
                }
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(2.dp),
                ) {
                    if (state.loading) {
                        SummaryIconButton(
                            onClick = onStop,
                            tint = accent,
                            background = accent.copy(alpha = 0.14f),
                            contentDescription = if (isZh) "停止生成" else "Stop",
                        ) {
                            Icon(Icons.Filled.Stop, null, tint = accent, modifier = Modifier.size(14.dp))
                        }
                    } else {
                        SummaryIconButton(
                            onClick = {
                                copied = false
                                onRegenerate()
                            },
                            tint = fg.copy(alpha = 0.68f),
                            contentDescription = stringResource(R.string.ai_summary_regenerate),
                        ) {
                            Icon(Icons.Filled.Refresh, null, tint = fg.copy(alpha = 0.68f), modifier = Modifier.size(15.dp))
                        }
                    }
                    SummaryIconButton(
                        onClick = {
                            clipboard.setText(AnnotatedString(state.summary.trim()))
                            copied = true
                        },
                        enabled = state.summary.isNotBlank(),
                        tint = if (copied) accent else fg.copy(alpha = 0.68f),
                        contentDescription = if (isZh) "复制总结" else "Copy summary",
                    ) {
                        Icon(
                            Icons.Filled.ContentCopy,
                            null,
                            tint = if (copied) accent else fg.copy(alpha = 0.68f),
                            modifier = Modifier.size(14.dp),
                        )
                    }
                    SummaryIconButton(
                        onClick = { expanded = !expanded },
                        tint = fg.copy(alpha = 0.68f),
                        contentDescription = stringResource(
                            if (expanded) R.string.ai_summary_collapse else R.string.ai_summary_expand,
                        ),
                    ) {
                        Icon(
                            imageVector = if (expanded) Icons.Filled.KeyboardArrowUp else Icons.Filled.KeyboardArrowDown,
                            contentDescription = null,
                            tint = fg.copy(alpha = 0.68f),
                            modifier = Modifier.size(18.dp),
                        )
                    }
                }
            }

            AnimatedVisibility(
                visible = expanded,
                enter = fadeIn(effectsSpec) + expandVertically(spatialSpec),
                exit = fadeOut(effectsSpec) + shrinkVertically(spatialSpec),
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(top = 10.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    when {
                        state.summary.isNotBlank() -> {
                            if (parts.tldr.isNotBlank()) {
                                Text(
                                    text = parts.tldr + if (state.loading && parts.points.isEmpty()) " ▍" else "",
                                    fontSize = 13.sp,
                                    lineHeight = 20.sp,
                                    fontWeight = FontWeight.Medium,
                                    color = fg,
                                )
                            }
                            if (parts.points.isNotEmpty()) {
                                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                    parts.points.forEachIndexed { index, point ->
                                        Row(
                                            modifier = Modifier.fillMaxWidth(),
                                            horizontalArrangement = Arrangement.spacedBy(7.dp),
                                        ) {
                                            Box(
                                                modifier = Modifier
                                                    .padding(top = 7.dp)
                                                    .size(5.dp)
                                                    .clip(CircleShape)
                                                    .background(accent.copy(alpha = 0.85f)),
                                            )
                                            Text(
                                                text = point + if (state.loading && index == parts.points.lastIndex) " ▍" else "",
                                                fontSize = 12.5.sp,
                                                lineHeight = 19.25.sp,
                                                color = fg.copy(alpha = 0.84f),
                                                modifier = Modifier.weight(1f),
                                            )
                                        }
                                    }
                                }
                            }
                        }
                        state.loading -> {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                            ) {
                                Row(horizontalArrangement = Arrangement.spacedBy(3.dp)) {
                                    repeat(3) { i ->
                                        val a by infinite.animateFloat(
                                            initialValue = 0.25f,
                                            targetValue = 0.95f,
                                            animationSpec = infiniteRepeatable(
                                                animation = tween(480, delayMillis = i * 150, easing = LinearEasing),
                                                repeatMode = RepeatMode.Reverse,
                                            ),
                                            label = "think-dot-$i",
                                        )
                                        Box(
                                            modifier = Modifier
                                                .size(4.dp)
                                                .graphicsLayer { alpha = if (reduceMotion) 0.8f else a }
                                                .clip(CircleShape)
                                                .background(accent),
                                        )
                                    }
                                }
                                Text(
                                    text = if (isZh) "正在梳理文章结构…" else "Reading article structure…",
                                    fontSize = 12.sp,
                                    color = fg.copy(alpha = 0.62f),
                                )
                            }
                        }
                        state.error.isNotBlank() -> Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            Text(
                                text = "${stringResource(R.string.ai_summary_failed)}: ${state.error}",
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.error,
                            )
                            OutlinedButton(
                                onClick = onRegenerate,
                                modifier = Modifier.height(48.dp),
                            ) {
                                Text(stringResource(R.string.action_retry))
                            }
                        }
                    }
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(top = 7.dp)
                            .height(1.dp)
                            .background(accent.copy(alpha = 0.12f)),
                    )
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Text(
                            text = if (state.loading) {
                                if (isZh) "正在流式生成 · 示例摘要" else "Streaming · sample"
                            } else {
                                stringResource(R.string.reader_summary_sample_note)
                            },
                            fontSize = 10.5.sp,
                            color = muted,
                            maxLines = 1,
                            modifier = Modifier.weight(1f),
                        )
                        if (modelLabel.isNotBlank()) {
                            Spacer(Modifier.width(8.dp))
                            Text(
                                text = modelLabel,
                                fontSize = 10.5.sp,
                                fontFamily = FontFamily.Monospace,
                                color = muted,
                                maxLines = 1,
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun SummaryIconButton(
    onClick: () -> Unit,
    contentDescription: String,
    tint: androidx.compose.ui.graphics.Color,
    enabled: Boolean = true,
    background: androidx.compose.ui.graphics.Color = androidx.compose.ui.graphics.Color.Transparent,
    content: @Composable () -> Unit,
) {
    Box(
        modifier = Modifier
            .size(28.dp)
            .clip(CircleShape)
            .background(background)
            .clickable(enabled = enabled, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        content()
    }
}
