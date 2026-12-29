package com.simon.youtubereader.ui.weread

import android.content.Intent
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Share
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.simon.youtubereader.R
import com.simon.youtubereader.data.WereadLocalLogic
import com.simon.youtubereader.data.WereadMetricToggles
import com.simon.youtubereader.data.WereadSnapshot
import com.simon.youtubereader.data.WereadStats
import com.simon.youtubereader.data.WereadTime
import com.simon.youtubereader.ui.FolioKeyframe
import com.simon.youtubereader.ui.FolioSpringSoftEasing
import com.simon.youtubereader.ui.FolioSpringSpatialEasing
import com.simon.youtubereader.ui.LocalMotionScale
import com.simon.youtubereader.ui.LocalReduceMotion
import com.simon.youtubereader.ui.folioScaledDurationMs
import kotlin.math.roundToInt
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

@Composable
fun WereadStatsTab(
    snapshot: WereadSnapshot,
    metricToggles: WereadMetricToggles = WereadMetricToggles(),
    nowMillis: Long = System.currentTimeMillis(),
    modifier: Modifier = Modifier,
) {
    val zh = rememberWereadChinese()
    val context = LocalContext.current
    var range by rememberSaveable { mutableStateOf(WereadStats.RANGE_MONTH) }
    var scatterMode by rememberSaveable { mutableStateOf(false) }
    var selectedBarIndex by rememberSaveable(range) { mutableIntStateOf(-1) }
    val result = remember(snapshot.books, snapshot.notes, snapshot.readingDays, range, nowMillis, zh) {
        WereadStats.compute(
            books = snapshot.books,
            notes = snapshot.notes,
            days = snapshot.readingDays,
            rangeKey = range,
            nowMillis = nowMillis,
            zh = zh,
        )
    }

    val daysByKey = remember(snapshot.readingDays) {
        snapshot.readingDays.associate { it.day to it.seconds }
    }
    val rangeItems = listOf(
        WereadStats.RANGE_WEEK to stringResource(R.string.weread_stats_week),
        WereadStats.RANGE_MONTH to stringResource(R.string.weread_stats_month),
        WereadStats.RANGE_YEAR to stringResource(R.string.weread_stats_year),
        WereadStats.RANGE_ALL to stringResource(R.string.weread_stats_all),
    )

    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item(key = "stats-ranges") {
            LazyRow(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                rangeItems.forEach { (key, label) ->
                    item(key = "range-$key") {
                        WereadFilterChip(
                            selected = range == key,
                            onClick = {
                                range = key
                                selectedBarIndex = -1
                            },
                            label = label,
                        )
                    }
                }
            }
        }

        item(key = "stats-hero") {
            val summary = result.summary
            val reduceMotion = LocalReduceMotion.current
            val rollAlpha = remember { Animatable(1f) }
            val rollOffsetY = remember { Animatable(0f) }
            LaunchedEffect(range, reduceMotion) {
                if (reduceMotion) {
                    rollAlpha.snapTo(1f)
                    rollOffsetY.snapTo(0f)
                } else {
                    // Match folio-android-clean.html numRollUp (240ms spring-spatial).
                    launch {
                        rollAlpha.snapTo(0f)
                        rollAlpha.animateTo(1f, tween(durationMillis = 240, easing = FolioSpringSpatialEasing))
                    }
                    launch {
                        rollOffsetY.snapTo(7f)
                        rollOffsetY.animateTo(0f, tween(durationMillis = 240, easing = FolioSpringSpatialEasing))
                    }
                }
            }
            WereadHeroCard {
                Text(
                    text = stringResource(R.string.weread_stats_reading_time, result.rangeLabel),
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.primary,
                    fontWeight = FontWeight.SemiBold,
                )
                Text(
                    text = wereadDuration(summary.totalSeconds),
                    style = MaterialTheme.typography.headlineSmall.copy(fontFeatureSettings = "tnum"),
                    fontWeight = FontWeight.Bold,
                    modifier = Modifier.graphicsLayer {
                        alpha = rollAlpha.value
                        translationY = rollOffsetY.value.dp.toPx()
                    },
                )
                Text(
                    text = stringResource(
                        R.string.weread_stats_sub,
                        summary.readDays,
                        wereadDuration(summary.averageSeconds),
                        summary.booksRead,
                        summary.finished,
                        summary.notes,
                    ),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onPrimaryContainer.copy(alpha = 0.82f),
                )
            }
        }

        if (metricToggles.weekly || metricToggles.avg || metricToggles.recap || metricToggles.rate) {
            item(key = "stats-metrics-grid") {
                val m = remember(result, snapshot.books) {
                    WereadLocalLogic.truthfulMetrics(result, snapshot.books)
                }
                WereadCard {
                    WereadCardLabel(stringResource(R.string.weread_metrics_sheet_title))
                    val metricCells = buildList<Pair<String, String>> {
                        if (metricToggles.weekly) {
                            add(stringResource(R.string.weread_metric_weekly) to wereadDuration(m.periodTotalSeconds, short = true))
                        }
                        if (metricToggles.avg) {
                            add(stringResource(R.string.weread_metric_avg) to wereadDuration(m.dailyAverageSeconds, short = true))
                        }
                        if (metricToggles.recap) {
                            add(stringResource(R.string.weread_metric_recap) to "${m.readDays}d")
                        }
                        if (metricToggles.rate) {
                            add(stringResource(R.string.weread_metric_rate) to "${m.completionRatePercent}%")
                        }
                    }
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        metricCells.chunked(2).forEach { pair ->
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                pair.forEach { (label, value) ->
                                    WereadMetricMiniCell(
                                        label = label,
                                        value = value,
                                        modifier = Modifier.weight(1f),
                                    )
                                }
                                if (pair.size == 1) {
                                    Spacer(Modifier.weight(1f))
                                }
                            }
                        }
                    }
                }
            }
        }

        item(key = "stats-bars") {
            WereadCard {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    WereadCardLabel(stringResource(R.string.weread_stats_daily))
                    Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                        Surface(
                            shape = CircleShape,
                            color = if (!scatterMode) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surfaceContainerHigh,
                            modifier = Modifier.clip(CircleShape).clickable { scatterMode = false },
                        ) {
                            Text(
                                text = if (zh) "柱状" else "Bars",
                                style = MaterialTheme.typography.labelSmall,
                                color = if (!scatterMode) MaterialTheme.colorScheme.onPrimaryContainer else MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
                            )
                        }
                        Surface(
                            shape = CircleShape,
                            color = if (scatterMode) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surfaceContainerHigh,
                            modifier = Modifier.clip(CircleShape).clickable { scatterMode = true },
                        ) {
                            Text(
                                text = if (zh) "散点" else "Dots",
                                style = MaterialTheme.typography.labelSmall,
                                color = if (scatterMode) MaterialTheme.colorScheme.onPrimaryContainer else MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
                            )
                        }
                    }
                }

                val maxSeconds = result.bars.maxOfOrNull { it.seconds } ?: 0L
                val maxIndex = result.bars.indexOfFirst { it.seconds == maxSeconds && maxSeconds > 0L }
                val reduceMotion = LocalReduceMotion.current
                val motionScale = LocalMotionScale.current
                Row(
                    modifier = Modifier.fillMaxWidth().height(96.dp),
                    horizontalArrangement = Arrangement.spacedBy(2.dp),
                    verticalAlignment = Alignment.Bottom,
                ) {
                    result.bars.forEachIndexed { index, bar ->
                        val ratio = if (maxSeconds > 0L && bar.seconds > 0L) {
                            bar.seconds.toFloat() / maxSeconds.toFloat()
                        } else {
                            0f
                        }
                        val lit = index == selectedBarIndex || (selectedBarIndex < 0 && index == maxIndex && bar.seconds > 0L)
                        // Match folio-android-clean.html barGrowY (380ms spring-soft, staggered 18ms per bar).
                        val growY = remember { Animatable(if (reduceMotion) 1f else 0.06f) }
                        val barAlpha = remember { Animatable(if (reduceMotion) 1f else 0.4f) }
                        LaunchedEffect(range, scatterMode, reduceMotion) {
                            if (reduceMotion) {
                                growY.snapTo(1f)
                                barAlpha.snapTo(1f)
                            } else {
                                growY.snapTo(0.06f)
                                barAlpha.snapTo(0.4f)
                                delay((index * 18L).coerceAtMost(240L))
                                val barDuration = folioScaledDurationMs(
                                    FolioKeyframe.BAR_GROW_Y.baseDurationMs,
                                    motionScale = motionScale,
                                    reduceMotion = false,
                                )
                                launch { growY.animateTo(1f, tween(durationMillis = barDuration, easing = FolioSpringSoftEasing)) }
                                launch { barAlpha.animateTo(1f, tween(durationMillis = barDuration, easing = FolioSpringSoftEasing)) }
                            }
                        }
                        Box(
                            modifier = Modifier
                                .weight(1f)
                                .height(96.dp)
                                .clickable { selectedBarIndex = if (selectedBarIndex == index) -1 else index },
                            contentAlignment = Alignment.BottomCenter,
                        ) {
                            if (scatterMode) {
                                val bottomOffset = (ratio * 76f).dp
                                Box(
                                    modifier = Modifier
                                        .padding(bottom = bottomOffset)
                                        .graphicsLayer {
                                            scaleX = growY.value
                                            scaleY = growY.value
                                            alpha = barAlpha.value
                                        }
                                        .size(if (lit) 9.dp else 6.dp)
                                        .clip(CircleShape)
                                        .background(
                                            if (lit) MaterialTheme.colorScheme.primary
                                            else if (bar.seconds > 0L) MaterialTheme.colorScheme.primary.copy(alpha = 0.45f)
                                            else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f),
                                        ),
                                )
                            } else {
                                val barHeight = if (ratio > 0f) (4f + ratio * 72f).dp else 4.dp
                                Box(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .height(barHeight)
                                        .graphicsLayer {
                                            scaleY = growY.value
                                            alpha = barAlpha.value
                                            transformOrigin = TransformOrigin(0.5f, 1f)
                                        }
                                        .clip(RoundedCornerShape(topStart = 3.dp, topEnd = 3.dp, bottomStart = 1.dp, bottomEnd = 1.dp))
                                        .background(
                                            if (lit) MaterialTheme.colorScheme.primary
                                            else MaterialTheme.colorScheme.primary.copy(alpha = 0.22f),
                                        ),
                                )
                            }
                        }
                    }
                }

                val selectedBar = result.bars.getOrNull(selectedBarIndex)
                if (selectedBar != null) {
                    Surface(
                        modifier = Modifier.fillMaxWidth(),
                        shape = RoundedCornerShape(10.dp),
                        color = MaterialTheme.colorScheme.surfaceContainerHigh,
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth().padding(horizontal = 10.dp, vertical = 6.dp),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                text = selectedBar.label,
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                            Text(
                                text = wereadDuration(selectedBar.seconds),
                                style = MaterialTheme.typography.labelSmall.copy(fontFeatureSettings = "tnum"),
                                fontWeight = FontWeight.SemiBold,
                                color = MaterialTheme.colorScheme.primary,
                            )
                        }
                    }
                }
            }
        }

        item(key = "stats-heatmap") {
            WereadCard {
                WereadCardLabel(if (zh) "年度热力图" else "Annual Heatmap")
                val today = WereadTime.todayDay(nowMillis)
                val todayMillis = WereadTime.millisForDay(today)
                val dayMillis = 86_400_000L
                val weeks = 26
                val gap = 3.dp
                BoxWithConstraints(modifier = Modifier.fillMaxWidth()) {
                    val cellSize = ((maxWidth - gap * (weeks - 1)) / weeks).coerceAtLeast(6.dp)
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(gap),
                    ) {
                        for (w in (weeks - 1) downTo 0) {
                            Column(verticalArrangement = Arrangement.spacedBy(gap)) {
                                for (d in 0 until 7) {
                                    val daysAgo = w * 7 + (6 - d)
                                    val dayKey = WereadTime.todayDay(todayMillis - daysAgo * dayMillis)
                                    val secs = daysByKey[dayKey] ?: 0L
                                    val cellColor = when {
                                        secs >= 3600L -> MaterialTheme.colorScheme.primary
                                        secs >= 1800L -> MaterialTheme.colorScheme.primary.copy(alpha = 0.65f)
                                        secs > 0L -> MaterialTheme.colorScheme.primary.copy(alpha = 0.30f)
                                        else -> MaterialTheme.colorScheme.surfaceContainerHighest
                                    }
                                    Box(
                                        modifier = Modifier
                                            .size(cellSize)
                                            .clip(RoundedCornerShape(2.dp))
                                            .background(cellColor),
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }

        item(key = "stats-top") {
            WereadCard {
                WereadCardLabel(stringResource(R.string.weread_stats_top))
                if (result.topBooks.isEmpty()) {
                    WereadEmptyHint(stringResource(R.string.weread_stats_top_empty))
                } else {
                    result.topBooks.take(3).forEachIndexed { index, book ->
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                text = "${index + 1}. ${book.title}",
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f),
                            )
                            Text(
                                text = wereadDuration(book.seconds, short = true),
                                style = MaterialTheme.typography.bodySmall.copy(fontFeatureSettings = "tnum"),
                                color = MaterialTheme.colorScheme.onSurface,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                            )
                        }
                    }
                }
                if (result.categories.isNotEmpty()) {
                    val reduceMotion = LocalReduceMotion.current
                    val motionScale = LocalMotionScale.current
                    Spacer(Modifier.height(6.dp))
                    WereadCardLabel(if (zh) "偏好分析" else "Reading Preferences")
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        result.categories.take(4).forEachIndexed { index, category ->
                            val percentInt = category.percent.roundToInt().coerceIn(0, 100)
                            val targetFraction = (category.percent.toFloat() / 100f).coerceIn(0f, 1f)
                            val growX = remember(category.title) { Animatable(if (reduceMotion) 1f else 0f) }
                            LaunchedEffect(range, category.title, targetFraction, reduceMotion, motionScale) {
                                if (reduceMotion) {
                                    growX.snapTo(1f)
                                } else {
                                    growX.snapTo(0f)
                                    delay((index * 45L).coerceAtMost(180L))
                                    growX.animateTo(
                                        targetValue = 1f,
                                        animationSpec = tween(
                                            durationMillis = folioScaledDurationMs(
                                                FolioKeyframe.BAR_GROW_X.baseDurationMs,
                                                motionScale = motionScale,
                                                reduceMotion = false,
                                            ),
                                            easing = FolioSpringSoftEasing,
                                        ),
                                    )
                                }
                            }
                            Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                ) {
                                    Text(
                                        text = category.title,
                                        style = MaterialTheme.typography.labelSmall,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f),
                                    )
                                    Text(
                                        text = "$percentInt%",
                                        style = MaterialTheme.typography.labelSmall.copy(fontFeatureSettings = "tnum"),
                                        color = MaterialTheme.colorScheme.primary,
                                        fontWeight = FontWeight.SemiBold,
                                    )
                                }
                                Box(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .height(6.dp)
                                        .clip(CircleShape)
                                        .background(MaterialTheme.colorScheme.surfaceContainerHighest),
                                ) {
                                    Box(
                                        modifier = Modifier
                                            .fillMaxWidth(targetFraction)
                                            .height(6.dp)
                                            .graphicsLayer {
                                                scaleX = growX.value
                                                transformOrigin = TransformOrigin(0f, 0.5f)
                                            }
                                            .clip(CircleShape)
                                            .background(MaterialTheme.colorScheme.primary),
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }

        item(key = "stats-export") {
            val summary = result.summary
            val shareText = if (zh) {
                "微信读书 · ${result.rangeLabel}\n阅读时长：${wereadDuration(summary.totalSeconds)}\n阅读天数：${summary.readDays} 天\n在读/读完：${summary.booksRead}/${summary.finished} 本\n划线笔记：${summary.notes} 条"
            } else {
                "WeRead · ${result.rangeLabel}\nReading time: ${wereadDuration(summary.totalSeconds)}\nDays read: ${summary.readDays}\nBooks read/finished: ${summary.booksRead}/${summary.finished}\nHighlights: ${summary.notes}"
            }
            OutlinedButton(
                onClick = {
                    val intent = Intent(Intent.ACTION_SEND).apply {
                        type = "text/plain"
                        putExtra(Intent.EXTRA_TEXT, shareText)
                    }
                    runCatching {
                        context.startActivity(Intent.createChooser(intent, if (zh) "导出阅读统计" else "Export reading stats"))
                    }
                },
                modifier = Modifier.fillMaxWidth().height(48.dp),
            ) {
                Icon(Icons.Filled.Share, contentDescription = null, modifier = Modifier.size(16.dp))
                Spacer(Modifier.width(8.dp))
                Text(if (zh) "导出阅读统计" else "Export reading stats")
            }
        }

        item(key = "stats-spacer") { Spacer(Modifier.height(12.dp)) }
    }
}
