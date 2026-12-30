package com.simon.youtubereader.ui.rss

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateContentSize
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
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
import androidx.compose.foundation.layout.heightIn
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
import androidx.compose.material3.ExperimentalMaterial3ExpressiveApi
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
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
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.simon.youtubereader.R
import com.simon.youtubereader.ui.FolioSpatialDecelEasing
import com.simon.youtubereader.ui.LocalReduceMotion
import kotlinx.coroutines.launch

data class AiSummaryCardState(
    val loading: Boolean = false,
    val summary: String = "",
    val error: String = "",
)

/**
 * Collapsible AI article summary card styled in the reading theme palette
 * with an inline pill badge, streaming text indicator, stop, copy, and regenerate actions.
 */
@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
fun AiSummaryCard(
    state: AiSummaryCardState,
    onRegenerate: () -> Unit,
    modifier: Modifier = Modifier,
    onStop: () -> Unit = {},
    themeTokens: com.simon.youtubereader.ui.FolioReadingThemeTokens? = null,
) {
    var expanded by rememberSaveable { mutableStateOf(true) }
    var copied by rememberSaveable { mutableStateOf(false) }
    val clipboard = LocalClipboardManager.current
    val isZh = LocalConfiguration.current.locales[0].language == "zh"
    val reduceMotion = LocalReduceMotion.current
    val spatialSpec = MaterialTheme.motionScheme.defaultSpatialSpec<androidx.compose.ui.unit.IntSize>()
    val effectsSpec = MaterialTheme.motionScheme.fastEffectsSpec<Float>()
    val enterAlpha = remember { Animatable(if (reduceMotion) 1f else 0f) }
    val enterOffsetY = remember { Animatable(if (reduceMotion) 0f else -6f) }
    val enterScale = remember { Animatable(if (reduceMotion) 1f else 0.96f) }
    LaunchedEffect(reduceMotion) {
        if (reduceMotion) {
            enterAlpha.snapTo(1f)
            enterOffsetY.snapTo(0f)
            enterScale.snapTo(1f)
        } else {
            // Match folio-android-clean.html streamAlpha (220ms linear) + streamSpatial (300ms decel).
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

    val textFade = remember { Animatable(1f) }
    val lineY = remember { Animatable(0f) }
    LaunchedEffect(state.summary.length, reduceMotion) {
        if (!reduceMotion && state.summary.isNotBlank()) {
            // Match tokFadeIn (110ms linear) and streamLineY (260ms decel).
            launch {
                textFade.snapTo(0.86f)
                textFade.animateTo(1f, tween(durationMillis = 110, easing = LinearEasing))
            }
            if (state.loading) {
                launch {
                    lineY.snapTo(6f)
                    lineY.animateTo(0f, tween(durationMillis = 260, easing = FolioSpatialDecelEasing))
                }
            } else {
                lineY.snapTo(0f)
            }
        } else {
            textFade.snapTo(1f)
            lineY.snapTo(0f)
        }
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
        shape = RoundedCornerShape(16.dp),
        color = themeTokens?.aiBackground ?: MaterialTheme.colorScheme.surfaceContainerLow,
        border = BorderStroke(
            width = 1.dp,
            color = if (state.loading) {
                (themeTokens?.aiAccent ?: MaterialTheme.colorScheme.primary).copy(alpha = 0.45f)
            } else {
                themeTokens?.aiBorder ?: MaterialTheme.colorScheme.outlineVariant
            },
        ),
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 14.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                Surface(
                    shape = CircleShape,
                    color = themeTokens?.aiBadgeBackground ?: MaterialTheme.colorScheme.primaryContainer,
                    contentColor = themeTokens?.aiAccent ?: MaterialTheme.colorScheme.onPrimaryContainer,
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 9.dp, vertical = 3.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp),
                    ) {
                        Icon(
                            imageVector = Icons.Filled.AutoAwesome,
                            contentDescription = null,
                            modifier = Modifier.size(13.dp),
                        )
                        Text(
                            text = stringResource(R.string.ai_summary_badge),
                            fontSize = 11.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                        )
                        if (state.loading) {
                            Box(
                                modifier = Modifier
                                    .size(6.dp)
                                    .graphicsLayer { alpha = if (reduceMotion) 1f else dotAlpha }
                                    .clip(CircleShape)
                                    .background(MaterialTheme.colorScheme.primary),
                            )
                        }
                    }
                }
                Spacer(Modifier.weight(1f))
                if (state.loading) {
                    Surface(
                        shape = CircleShape,
                        color = MaterialTheme.colorScheme.surfaceContainerHighest,
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                        modifier = Modifier
                            .heightIn(min = 32.dp)
                            .clip(CircleShape)
                            .clickable(onClick = onStop),
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp),
                        ) {
                            Icon(
                                imageVector = Icons.Filled.Stop,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.error,
                                modifier = Modifier.size(13.dp),
                            )
                            Text(
                                text = if (isZh) "停止" else "Stop",
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurface,
                            )
                        }
                    }
                } else if (state.summary.isNotBlank()) {
                    Surface(
                        shape = CircleShape,
                        color = MaterialTheme.colorScheme.surfaceContainerLowest,
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                        modifier = Modifier
                            .heightIn(min = 32.dp)
                            .clip(CircleShape)
                            .clickable {
                                clipboard.setText(AnnotatedString(state.summary.trim()))
                                copied = true
                            },
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 9.dp, vertical = 5.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp),
                        ) {
                            Icon(
                                imageVector = Icons.Filled.ContentCopy,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.size(13.dp),
                            )
                            Text(
                                text = if (copied) (if (isZh) "已复制" else "Copied") else (if (isZh) "复制" else "Copy"),
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                    Surface(
                        shape = CircleShape,
                        color = MaterialTheme.colorScheme.surfaceContainerLowest,
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                        modifier = Modifier
                            .heightIn(min = 32.dp)
                            .clip(CircleShape)
                            .clickable {
                                copied = false
                                onRegenerate()
                            },
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 9.dp, vertical = 5.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp),
                        ) {
                            Icon(
                                imageVector = Icons.Filled.Refresh,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.size(13.dp),
                            )
                            Text(
                                text = stringResource(R.string.ai_summary_regenerate),
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
                IconButton(
                    onClick = { expanded = !expanded },
                    modifier = Modifier.size(40.dp),
                ) {
                    Icon(
                        imageVector = if (expanded) Icons.Filled.KeyboardArrowUp else Icons.Filled.KeyboardArrowDown,
                        contentDescription = stringResource(
                            if (expanded) R.string.ai_summary_collapse else R.string.ai_summary_expand,
                        ),
                        tint = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }

            AnimatedVisibility(
                visible = expanded,
                enter = fadeIn(effectsSpec) + expandVertically(spatialSpec),
                exit = fadeOut(effectsSpec) + shrinkVertically(spatialSpec),
            ) {
                when {
                    state.summary.isNotBlank() -> Text(
                        text = if (state.loading) "${state.summary.trim()} ▍" else state.summary.trim(),
                        style = MaterialTheme.typography.bodyMedium,
                        lineHeight = 22.sp,
                        color = MaterialTheme.colorScheme.onSurface,
                        modifier = Modifier.graphicsLayer {
                            alpha = textFade.value
                            translationY = lineY.value.dp.toPx()
                        },
                    )
                    state.loading -> Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        for (fraction in listOf(0.95f, 0.88f, 0.92f, 0.65f)) {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth(fraction)
                                    .height(10.dp)
                                    .clip(RoundedCornerShape(5.dp))
                                    .background(MaterialTheme.colorScheme.surfaceContainerHighest),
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
            }
        }
    }
}
