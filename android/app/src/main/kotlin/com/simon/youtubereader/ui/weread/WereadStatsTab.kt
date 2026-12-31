package com.simon.youtubereader.ui.weread

import android.content.Intent
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.animateDpAsState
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
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowLeft
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.MenuBook
import androidx.compose.material.icons.outlined.Image
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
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
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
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
import com.simon.youtubereader.ui.NetworkThumbnail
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
    val reduceMotion = LocalReduceMotion.current
    val motionScale = LocalMotionScale.current

    var range by rememberSaveable { mutableStateOf(WereadStats.RANGE_MONTH) }
    var periodOffset by rememberSaveable(range) { mutableIntStateOf(0) }
    var scatterMode by rememberSaveable { mutableStateOf(false) }
    var selectedBarIndex by rememberSaveable(range, periodOffset) { mutableIntStateOf(-1) }

    val effectiveNowMillis = remember(nowMillis, range, periodOffset) {
        val dayMs = 86_400_000L
        when (range) {
            WereadStats.RANGE_WEEK -> nowMillis + periodOffset * 7L * dayMs
            WereadStats.RANGE_MONTH -> nowMillis + periodOffset * 30L * dayMs
            WereadStats.RANGE_YEAR -> nowMillis + periodOffset * 365L * dayMs
            else -> nowMillis
        }
    }

    val result = remember(snapshot.books, snapshot.notes, snapshot.readingDays, range, effectiveNowMillis, zh) {
        WereadStats.compute(
            books = snapshot.books,
            notes = snapshot.notes,
            days = snapshot.readingDays,
            rangeKey = range,
            nowMillis = effectiveNowMillis,
            zh = zh,
        )
    }

    val daysByKey = remember(snapshot.readingDays) {
        snapshot.readingDays.associate { it.day to it.seconds }
    }
    val booksByTitle = remember(snapshot.books) {
        snapshot.books.associateBy { it.title }
    }
    val rangeItems = listOf(
        WereadStats.RANGE_WEEK to stringResource(R.string.weread_stats_week),
        WereadStats.RANGE_MONTH to stringResource(R.string.weread_stats_month),
        WereadStats.RANGE_YEAR to stringResource(R.string.weread_stats_year),
        WereadStats.RANGE_ALL to stringResource(R.string.weread_stats_all),
    )
    val selectedRangeIndex = rangeItems.indexOfFirst { it.first == range }.coerceAtLeast(0)

    val summary = result.summary
    val shareText = if (zh) {
        "微信读书 · ${result.rangeLabel}\n阅读时长：${wereadDuration(summary.totalSeconds)}\n阅读天数：${summary.readDays} 天\n在读/读完：${summary.booksRead}/${summary.finished} 本\n划线笔记：${summary.notes} 条"
    } else {
        "WeRead · ${result.rangeLabel}\nReading time: ${wereadDuration(summary.totalSeconds)}\nDays read: ${summary.readDays}\nBooks read/finished: ${summary.booksRead}/${summary.finished}\nHighlights: ${summary.notes}"
    }

    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        // 1. Compact left-aligned segmented period selector with sliding indicator (stats-seg)
        item(key = "stats-seg") {
            Box(modifier = Modifier.fillMaxWidth()) {
                Surface(
                    modifier = Modifier.width(196.dp).height(34.dp),
                    shape = RoundedCornerShape(10.dp),
                    color = MaterialTheme.colorScheme.surfaceContainerHigh,
                ) {
                    BoxWithConstraints(
                        modifier = Modifier.fillMaxSize().padding(3.dp),
                    ) {
                        val segWidth = maxWidth / rangeItems.size
                        val indicatorOffset by animateDpAsState(
                            targetValue = segWidth * selectedRangeIndex,
                            animationSpec = tween(
                                durationMillis = folioScaledDurationMs(
                                    FolioKeyframe.CARD_SHIFT.baseDurationMs,
                                    motionScale = motionScale,
                                    reduceMotion = reduceMotion,
                                ),
                                easing = FolioSpringSpatialEasing,
                            ),
                            label = "stats-seg-indicator",
                        )
                        Surface(
                            modifier = Modifier
                                .offset(x = indicatorOffset)
                                .width(segWidth)
                                .fillMaxHeight(),
                            shape = RoundedCornerShape(7.dp),
                            color = MaterialTheme.colorScheme.surface,
                            shadowElevation = 1.dp,
                        ) {}
                        Row(modifier = Modifier.fillMaxSize()) {
                            rangeItems.forEach { (key, label) ->
                                val active = range == key
                                Box(
                                    modifier = Modifier
                                        .weight(1f)
                                        .fillMaxHeight()
                                        .clip(RoundedCornerShape(7.dp))
                                        .clickable {
                                            range = key
                                            periodOffset = 0
                                            selectedBarIndex = -1
                                        },
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text(
                                        text = label,
                                        style = MaterialTheme.typography.labelMedium,
                                        fontWeight = if (active) FontWeight.SemiBold else FontWeight.Normal,
                                        color = if (active) {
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
            }
        }

        // 2. Period navigation row + hairline Export button (stats-period-row)
        item(key = "stats-period-row") {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                if (range == WereadStats.RANGE_ALL) {
                    Text(
                        text = if (zh) "全部累计" else "All time",
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                } else {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        Surface(
                            shape = RoundedCornerShape(7.dp),
                            color = MaterialTheme.colorScheme.surfaceContainerLowest,
                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                            modifier = Modifier
                                .size(26.dp)
                                .clip(RoundedCornerShape(8.dp))
                                .clickable { periodOffset -= 1 },
                        ) {
                            Box(contentAlignment = Alignment.Center) {
                                Icon(
                                    Icons.AutoMirrored.Filled.KeyboardArrowLeft,
                                    contentDescription = if (zh) "上一期" else "Previous",
                                    modifier = Modifier.size(15.dp),
                                )
                            }
                        }
                        Text(
                            text = result.rangeLabel,
                            style = MaterialTheme.typography.labelLarge.copy(fontSize = 13.sp, lineHeight = 18.sp, fontFeatureSettings = "tnum"),
                            fontWeight = FontWeight.SemiBold,
                            color = MaterialTheme.colorScheme.onSurface,
                            modifier = Modifier.padding(horizontal = 4.dp),
                        )
                        Surface(
                            shape = RoundedCornerShape(7.dp),
                            color = MaterialTheme.colorScheme.surfaceContainerLowest,
                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                            modifier = Modifier
                                .size(26.dp)
                                .clip(RoundedCornerShape(8.dp))
                                .clickable(enabled = periodOffset < 0) {
                                    if (periodOffset < 0) periodOffset += 1
                                },
                        ) {
                            Box(contentAlignment = Alignment.Center) {
                                Icon(
                                    Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                    contentDescription = if (zh) "下一期" else "Next",
                                    tint = if (periodOffset < 0) {
                                        MaterialTheme.colorScheme.onSurface
                                    } else {
                                        MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.35f)
                                    },
                                    modifier = Modifier.size(15.dp),
                                )
                            }
                        }
                    }
                }
                if (range != WereadStats.RANGE_WEEK) {
                    Surface(
                        shape = RoundedCornerShape(8.dp),
                        color = MaterialTheme.colorScheme.surfaceContainerLowest,
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                        modifier = Modifier
                            .height(30.dp)
                            .clip(RoundedCornerShape(8.dp))
                            .clickable {
                                val intent = Intent(Intent.ACTION_SEND).apply {
                                    type = "text/plain"
                                    putExtra(Intent.EXTRA_TEXT, shareText)
                                }
                                runCatching {
                                    context.startActivity(
                                        Intent.createChooser(intent, if (zh) "导出阅读统计" else "Export reading stats"),
                                    )
                                }
                            },
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(5.dp),
                        ) {
                            Icon(
                                Icons.Outlined.Image,
                                contentDescription = null,
                                modifier = Modifier.size(13.dp),
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                            Text(
                                text = if (zh) "导出图片" else "Export",
                                style = MaterialTheme.typography.labelMedium.copy(fontSize = 11.5.sp, lineHeight = 15.sp),
                                color = MaterialTheme.colorScheme.onSurface,
                            )
                        }
                    }
                }
            }
        }

        // 3. Borderless overview typography + hairline 3-col KPI grid (stats-overview)
        item(key = "stats-overview") {
            val rollAlpha = remember { Animatable(1f) }
            val rollOffsetY = remember { Animatable(0f) }
            LaunchedEffect(range, periodOffset, reduceMotion, motionScale) {
                if (reduceMotion) {
                    rollAlpha.snapTo(1f)
                    rollOffsetY.snapTo(0f)
                } else {
                    val dur = folioScaledDurationMs(
                        FolioKeyframe.NUM_ROLL_UP.baseDurationMs,
                        motionScale = motionScale,
                        reduceMotion = false,
                    )
                    launch {
                        rollAlpha.snapTo(0f)
                        rollAlpha.animateTo(1f, tween(durationMillis = dur, easing = FolioSpringSpatialEasing))
                    }
                    launch {
                        rollOffsetY.snapTo(7f)
                        rollOffsetY.animateTo(0f, tween(durationMillis = dur, easing = FolioSpringSpatialEasing))
                    }
                }
            }
            val m = remember(result, snapshot.books) {
                WereadLocalLogic.truthfulMetrics(result, snapshot.books)
            }
            Column(
                modifier = Modifier.fillMaxWidth().padding(vertical = 4.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                Text(
                    text = if (zh) "阅读时长" else "Reading time",
                    style = MaterialTheme.typography.labelMedium.copy(fontSize = 12.sp, lineHeight = 16.sp),
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Text(
                    text = buildAnnotatedString {
                        val raw = wereadDuration(summary.totalSeconds)
                        val regex = Regex("\\d+")
                        var cursor = 0
                        regex.findAll(raw).forEach { match ->
                            if (match.range.first > cursor) {
                                withStyle(SpanStyle(fontSize = 13.sp, fontFamily = FontFamily.SansSerif)) {
                                    append(raw.substring(cursor, match.range.first))
                                }
                            }
                            withStyle(
                                SpanStyle(
                                    fontSize = 36.sp,
                                    fontFamily = FontFamily.Serif,
                                    fontWeight = FontWeight.Medium,
                                    color = MaterialTheme.colorScheme.onSurface,
                                ),
                            ) { append(match.value) }
                            cursor = match.range.last + 1
                        }
                        if (cursor < raw.length) {
                            withStyle(SpanStyle(fontSize = 13.sp, fontFamily = FontFamily.SansSerif)) {
                                append(raw.substring(cursor))
                            }
                        }
                    },
                    style = MaterialTheme.typography.headlineLarge.copy(
                        fontSize = 36.sp,
                        lineHeight = 36.sp,
                        letterSpacing = (-0.5).sp,
                        fontFeatureSettings = "tnum",
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    ),
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.graphicsLayer {
                        alpha = rollAlpha.value
                        translationY = rollOffsetY.value.dp.toPx()
                    },
                )
                Text(
                    text = run {
                        val avg = wereadDuration(m.dailyAverageSeconds, short = true)
                        when (range) {
                            WereadStats.RANGE_WEEK -> if (zh) "日均阅读 $avg" else "Avg $avg per day"
                            WereadStats.RANGE_MONTH -> if (zh) "日均阅读 $avg" else "Avg $avg per day"
                            WereadStats.RANGE_YEAR -> if (zh) "日均阅读 $avg" else "Avg $avg per day"
                            else -> if (zh) "日均阅读 $avg · 与微信读书相伴 ${summary.readDays} 天" else "Avg $avg per day · ${summary.readDays} days with WeRead"
                        }
                    },
                    style = MaterialTheme.typography.bodySmall.copy(fontSize = 11.5.sp, lineHeight = 16.5.sp),
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                val kpiRows = when (range) {
                    WereadStats.RANGE_WEEK -> listOf(
                        listOf(
                            (if (zh) "阅读天数" else "Days read") to (if (zh) "${summary.readDays} 天" else "${summary.readDays}d"),
                            (if (zh) "日均时长" else "Daily avg") to wereadDuration(m.dailyAverageSeconds, short = true),
                        ),
                    )
                    WereadStats.RANGE_ALL -> listOf(
                        listOf(
                            (if (zh) "阅读天数" else "Days read") to (if (zh) "${summary.readDays} 天" else "${summary.readDays}d"),
                            (if (zh) "读过" else "Books") to (if (zh) "${summary.booksRead} 本" else "${summary.booksRead}"),
                            (if (zh) "读完" else "Finished") to (if (zh) "${summary.finished} 本" else "${summary.finished}"),
                        ),
                        listOf(
                            (if (zh) "笔记" else "Notes") to (if (zh) "${summary.notes} 条" else "${summary.notes}"),
                        ),
                    )
                    else -> listOf(
                        listOf(
                            (if (zh) "阅读天数" else "Days read") to (if (zh) "${summary.readDays} 天" else "${summary.readDays}d"),
                            (if (zh) "日均时长" else "Daily avg") to wereadDuration(m.dailyAverageSeconds, short = true),
                            (if (zh) "读过" else "Books") to (if (zh) "${summary.booksRead} 本" else "${summary.booksRead}"),
                        ),
                        listOf(
                            (if (zh) "读完" else "Finished") to (if (zh) "${summary.finished} 本" else "${summary.finished}"),
                            (if (zh) "笔记" else "Notes") to (if (zh) "${summary.notes} 条" else "${summary.notes}"),
                        ),
                    )
                }
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    kpiRows.forEachIndexed { rowIdx, rowItems ->
                        Row(
                            modifier = Modifier.fillMaxWidth().height(androidx.compose.foundation.layout.IntrinsicSize.Min),
                        ) {
                            for (colIdx in 0 until 3) {
                                val cell = rowItems.getOrNull(colIdx)
                                if (cell == null) {
                                    Spacer(Modifier.weight(1f))
                                    continue
                                }
                                val (lbl, value) = cell
                                if (colIdx > 0) {
                                    Box(
                                        modifier = Modifier
                                            .width(1.dp)
                                            .fillMaxHeight()
                                            .padding(vertical = 4.dp)
                                            .background(MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.6f)),
                                    )
                                }
                                Column(
                                    modifier = Modifier
                                        .weight(1f)
                                        .padding(start = if (colIdx > 0) 12.dp else 0.dp),
                                    verticalArrangement = Arrangement.spacedBy(2.dp),
                                ) {
                                    Text(
                                        text = buildAnnotatedString {
                                            var cursor = 0
                                            Regex("\\d+").findAll(value).forEach { match ->
                                                if (match.range.first > cursor) {
                                                    withStyle(SpanStyle(fontSize = 11.sp, fontFamily = FontFamily.SansSerif)) {
                                                        append(value.substring(cursor, match.range.first))
                                                    }
                                                }
                                                withStyle(SpanStyle(fontSize = 20.sp, fontFamily = FontFamily.Serif, color = MaterialTheme.colorScheme.onSurface)) {
                                                    append(match.value)
                                                }
                                                cursor = match.range.last + 1
                                            }
                                            if (cursor < value.length) {
                                                withStyle(SpanStyle(fontSize = 11.sp, fontFamily = FontFamily.SansSerif)) {
                                                    append(value.substring(cursor))
                                                }
                                            }
                                        },
                                        style = MaterialTheme.typography.titleMedium.copy(
                                            fontSize = 20.sp,
                                            lineHeight = 23.sp,
                                            fontFeatureSettings = "tnum",
                                        ),
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        maxLines = 1,
                                    )
                                    Text(
                                        text = lbl,
                                        style = MaterialTheme.typography.labelSmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        maxLines = 1,
                                    )
                                }
                            }
                        }
                        if (rowIdx == 0) {
                            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f))
                        }
                    }
                }
            }
        }

        // 3b. Rhythm box card (rhythm-box) matching prototype 3 rows
        item(key = "stats-rhythm") {
            val peakBar = result.bars.maxByOrNull { it.seconds }
            val activeDays = result.bars.count { it.seconds > 0L }
            val totalDays = result.bars.size.coerceAtLeast(1)
            Surface(
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(16.dp),
                color = MaterialTheme.colorScheme.surfaceContainer,
            ) {
                Column(
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 15.dp, vertical = 14.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    RhythmRow(
                        title = if (zh) "最长连续阅读" else "Longest streak",
                        subtitle = if (zh) "所选时段内，连续有阅读时长的天数" else "Consecutive reading days in period",
                        value = if (zh) "${summary.readDays} 天" else "${summary.readDays}d",
                    )
                    val peakDateLabel = peakBar?.let { bar ->
                        val dayInt = bar.label.toIntOrNull()
                        val monthMatch = if (range == WereadStats.RANGE_MONTH && dayInt != null) {
                            Regex("""(\d{4})年(\d{1,2})月""").find(result.rangeLabel)
                                ?: Regex("""(\d{4})-(\d{1,2})""").find(result.rangeKey)
                        } else null
                        if (monthMatch != null && dayInt != null) {
                            val monthNum = monthMatch.groupValues[2].toIntOrNull()
                            if (monthNum != null && zh) "${monthNum}月${dayInt}日"
                            else if (monthNum != null) "${monthNum}/${dayInt}"
                            else bar.label
                        } else {
                            bar.label
                        }
                    } ?: "—"
                    RhythmRow(
                        title = if (zh) "阅读最多的一天" else "Most active day",
                        subtitle = if (peakBar != null && peakBar.seconds > 0L) wereadDuration(peakBar.seconds) else "—",
                        value = peakDateLabel,
                    )
                    RhythmRow(
                        title = if (zh) "有阅读记录的天数" else "Days recorded",
                        subtitle = if (zh) "按每日记录统计，截至今天" else "Counted from daily records",
                        value = if (zh) "$activeDays / $totalDays 天" else "$activeDays / $totalDays d",
                    )
                }
            }
        }

        // 4. Daily reading chart with Y-axis, gridlines, bars/dots & X-axis (wr-chart-frame)
        item(key = "stats-bars") {
            WereadCard {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    StatsCardTitle(stringResource(R.string.weread_stats_daily))
                    Row(
                        modifier = Modifier
                            .clip(RoundedCornerShape(8.dp))
                            .background(MaterialTheme.colorScheme.surfaceContainerHigh)
                            .padding(2.dp),
                        horizontalArrangement = Arrangement.spacedBy(2.dp),
                    ) {
                        listOf(false, true).forEach { isDot ->
                            val active = scatterMode == isDot
                            val iconColor = if (active) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurfaceVariant
                            Surface(
                                shape = RoundedCornerShape(6.dp),
                                color = if (active) MaterialTheme.colorScheme.surface else MaterialTheme.colorScheme.surfaceContainerHigh,
                                shadowElevation = if (active) 1.dp else 0.dp,
                                modifier = Modifier
                                    .size(width = 28.dp, height = 24.dp)
                                    .clip(RoundedCornerShape(6.dp))
                                    .clickable { scatterMode = isDot },
                            ) {
                                Box(contentAlignment = Alignment.Center) {
                                    androidx.compose.foundation.Canvas(modifier = Modifier.size(14.dp)) {
                                        if (isDot) {
                                            drawCircle(color = iconColor, radius = 1.6.dp.toPx(), center = androidx.compose.ui.geometry.Offset(size.width * 0.22f, size.height * 0.68f))
                                            drawCircle(color = iconColor, radius = 1.6.dp.toPx(), center = androidx.compose.ui.geometry.Offset(size.width * 0.50f, size.height * 0.30f))
                                            drawCircle(color = iconColor, radius = 1.6.dp.toPx(), center = androidx.compose.ui.geometry.Offset(size.width * 0.78f, size.height * 0.52f))
                                        } else {
                                            drawRoundRect(
                                                color = iconColor,
                                                topLeft = androidx.compose.ui.geometry.Offset(size.width * 0.14f, size.height * 0.52f),
                                                size = androidx.compose.ui.geometry.Size(size.width * 0.18f, size.height * 0.38f),
                                                cornerRadius = androidx.compose.ui.geometry.CornerRadius(1.dp.toPx()),
                                            )
                                            drawRoundRect(
                                                color = iconColor,
                                                topLeft = androidx.compose.ui.geometry.Offset(size.width * 0.41f, size.height * 0.18f),
                                                size = androidx.compose.ui.geometry.Size(size.width * 0.18f, size.height * 0.72f),
                                                cornerRadius = androidx.compose.ui.geometry.CornerRadius(1.dp.toPx()),
                                            )
                                            drawRoundRect(
                                                color = iconColor,
                                                topLeft = androidx.compose.ui.geometry.Offset(size.width * 0.68f, size.height * 0.36f),
                                                size = androidx.compose.ui.geometry.Size(size.width * 0.18f, size.height * 0.54f),
                                                cornerRadius = androidx.compose.ui.geometry.CornerRadius(1.dp.toPx()),
                                            )
                                        }
                                    }
                                }
                            }
                        }
                    }
                }

                val maxSeconds = result.bars.maxOfOrNull { it.seconds } ?: 0L
                val chartMaxSeconds = maxSeconds.coerceAtLeast(3600L)
                val maxIndex = result.bars.indexOfFirst { it.seconds == maxSeconds && maxSeconds > 0L }
                val chartHeight = 108.dp

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    // Y-axis ticks
                    Column(
                        modifier = Modifier.height(chartHeight),
                        verticalArrangement = Arrangement.SpaceBetween,
                        horizontalAlignment = Alignment.End,
                    ) {
                        Text(
                            text = wereadShortAxis(chartMaxSeconds),
                            style = MaterialTheme.typography.labelSmall.copy(fontSize = 9.sp, fontFeatureSettings = "tnum"),
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Text(
                            text = wereadShortAxis(chartMaxSeconds / 2),
                            style = MaterialTheme.typography.labelSmall.copy(fontSize = 9.sp, fontFeatureSettings = "tnum"),
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Text(
                            text = "0",
                            style = MaterialTheme.typography.labelSmall.copy(fontSize = 9.sp, fontFeatureSettings = "tnum"),
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    Column(modifier = Modifier.weight(1f)) {
                        Box(modifier = Modifier.fillMaxWidth().height(chartHeight)) {
                            // Subtle horizontal gridlines
                            Column(
                                modifier = Modifier.fillMaxSize(),
                                verticalArrangement = Arrangement.SpaceBetween,
                            ) {
                                repeat(3) {
                                    HorizontalDivider(
                                        color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f),
                                        thickness = 0.5.dp,
                                    )
                                }
                            }
                            Row(
                                modifier = Modifier.fillMaxSize(),
                                horizontalArrangement = Arrangement.spacedBy(2.dp),
                                verticalAlignment = Alignment.Bottom,
                            ) {
                                result.bars.forEachIndexed { index, bar ->
                                    val ratio = if (bar.seconds > 0L) {
                                        (bar.seconds.toFloat() / chartMaxSeconds.toFloat()).coerceIn(0f, 1f)
                                    } else {
                                        0f
                                    }
                                    val lit = index == selectedBarIndex ||
                                        (selectedBarIndex < 0 && index == maxIndex && bar.seconds > 0L)
                                    val growY = remember { Animatable(if (reduceMotion) 1f else 0.06f) }
                                    val barAlpha = remember { Animatable(if (reduceMotion) 1f else 0.4f) }
                                    LaunchedEffect(range, periodOffset, scatterMode, reduceMotion, motionScale) {
                                        if (reduceMotion) {
                                            growY.snapTo(1f)
                                            barAlpha.snapTo(1f)
                                        } else {
                                            growY.snapTo(0.06f)
                                            barAlpha.snapTo(0.4f)
                                            delay((index * 16L).coerceAtMost(220L))
                                            val dur = folioScaledDurationMs(
                                                FolioKeyframe.BAR_GROW_Y.baseDurationMs,
                                                motionScale = motionScale,
                                                reduceMotion = false,
                                            )
                                            launch { growY.animateTo(1f, tween(dur, easing = FolioSpringSoftEasing)) }
                                            launch { barAlpha.animateTo(1f, tween(dur, easing = FolioSpringSoftEasing)) }
                                        }
                                    }
                                    Box(
                                        modifier = Modifier
                                            .weight(1f)
                                            .fillMaxHeight()
                                            .clickable { selectedBarIndex = if (selectedBarIndex == index) -1 else index },
                                        contentAlignment = Alignment.BottomCenter,
                                    ) {
                                        if (scatterMode) {
                                            val bottomOffset = (ratio * 90f).dp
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
                                                        else if (bar.seconds > 0L) MaterialTheme.colorScheme.primary.copy(alpha = 0.48f)
                                                        else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f),
                                                    ),
                                            )
                                        } else {
                                            val barHeight = if (ratio > 0f) (4f + ratio * 94f).dp else 3.dp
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
                                                        else MaterialTheme.colorScheme.primary.copy(alpha = 0.25f),
                                                    ),
                                            )
                                        }
                                    }
                                }
                            }
                        }
                        // X-axis labels
                        if (result.bars.isNotEmpty()) {
                            Spacer(Modifier.height(4.dp))
                            val first = result.bars.first().label
                            val mid = result.bars[result.bars.size / 2].label
                            val last = result.bars.last().label
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.SpaceBetween,
                            ) {
                                Text(first, style = MaterialTheme.typography.labelSmall.copy(fontSize = 9.sp, fontFeatureSettings = "tnum"), color = MaterialTheme.colorScheme.onSurfaceVariant)
                                Text(mid, style = MaterialTheme.typography.labelSmall.copy(fontSize = 9.sp, fontFeatureSettings = "tnum"), color = MaterialTheme.colorScheme.onSurfaceVariant)
                                Text(last, style = MaterialTheme.typography.labelSmall.copy(fontSize = 9.sp, fontFeatureSettings = "tnum"), color = MaterialTheme.colorScheme.onSurfaceVariant)
                            }
                        }
                    }
                }

                val selectedBar = result.bars.getOrNull(selectedBarIndex) ?: result.bars.getOrNull(maxIndex)
                if (selectedBar != null && selectedBar.seconds > 0L) {
                    Surface(
                        modifier = Modifier.fillMaxWidth(),
                        shape = RoundedCornerShape(10.dp),
                        color = MaterialTheme.colorScheme.surfaceContainerHigh,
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

        // 5. Annual heatmap with month headers, weekday labels & legend (hm-months / hm-weekdays / hm-legend)
        if (range == WereadStats.RANGE_YEAR || range == WereadStats.RANGE_ALL) item(key = "stats-heatmap") {
            WereadCard {
                StatsCardTitle(if (range == WereadStats.RANGE_ALL) (if (zh) "每年阅读时长" else "Reading time by year") else if (zh) "年度热力图" else "Annual Heatmap")
                val today = WereadTime.todayDay(effectiveNowMillis)
                val todayMillis = WereadTime.millisForDay(today)
                val dayMillis = 86_400_000L
                val weeks = if (range == WereadStats.RANGE_YEAR || range == WereadStats.RANGE_ALL) 52 else 26
                val gap = if (weeks == 52) 1.5.dp else 3.dp
                val monthLabels = if (weeks == 52) {
                    if (zh) listOf("1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月")
                    else listOf("Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec")
                } else if (zh) {
                    listOf("7月", "8月", "9月", "10月", "11月", "12月")
                } else {
                    listOf("Jul", "Aug", "Sep", "Oct", "Nov", "Dec")
                }
                Row(
                    modifier = Modifier.fillMaxWidth().padding(start = 18.dp),
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    monthLabels.forEach { m ->
                        Text(
                            text = m,
                            style = MaterialTheme.typography.labelSmall.copy(fontSize = 9.sp),
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column(
                        modifier = Modifier.width(14.dp).height(86.dp),
                        verticalArrangement = Arrangement.SpaceBetween,
                        horizontalAlignment = Alignment.CenterHorizontally,
                    ) {
                        Text(if (zh) "一" else "M", style = MaterialTheme.typography.labelSmall.copy(fontSize = 8.5.sp), color = MaterialTheme.colorScheme.onSurfaceVariant)
                        Text(if (zh) "三" else "W", style = MaterialTheme.typography.labelSmall.copy(fontSize = 8.5.sp), color = MaterialTheme.colorScheme.onSurfaceVariant)
                        Text(if (zh) "五" else "F", style = MaterialTheme.typography.labelSmall.copy(fontSize = 8.5.sp), color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    BoxWithConstraints(modifier = Modifier.weight(1f)) {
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
                                            secs >= 1800L -> MaterialTheme.colorScheme.primary.copy(alpha = 0.66f)
                                            secs >= 600L -> MaterialTheme.colorScheme.primary.copy(alpha = 0.42f)
                                            secs > 0L -> MaterialTheme.colorScheme.primary.copy(alpha = 0.22f)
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
                Row(
                    modifier = Modifier.fillMaxWidth().padding(top = 2.dp),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = if (weeks == 52) {
                            if (zh) "全年每日阅读分布" else "Full-year activity"
                        } else {
                            if (zh) "近 26 周阅读分布" else "Last 26 weeks"
                        },
                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp),
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(3.dp),
                    ) {
                        Text(if (zh) "少" else "Less", style = MaterialTheme.typography.labelSmall.copy(fontSize = 9.5.sp), color = MaterialTheme.colorScheme.onSurfaceVariant)
                        listOf(0f, 0.22f, 0.42f, 0.66f, 1f).forEach { alpha ->
                            Box(
                                modifier = Modifier
                                    .size(9.dp)
                                    .clip(RoundedCornerShape(2.dp))
                                    .background(
                                        if (alpha == 0f) MaterialTheme.colorScheme.surfaceContainerHighest
                                        else MaterialTheme.colorScheme.primary.copy(alpha = alpha),
                                    ),
                            )
                        }
                        Text(if (zh) "多" else "More", style = MaterialTheme.typography.labelSmall.copy(fontSize = 9.5.sp), color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
            }
        }

        // 6. Top 3 books card with rank, cover thumbnail, title & trailing duration bar (top-book-row)
        item(key = "stats-top") {
            val topCount = when (range) {
                WereadStats.RANGE_WEEK -> 2
                WereadStats.RANGE_MONTH -> 3
                else -> 10
            }
            WereadCard {
                StatsCardTitle(if (zh) "阅读时长 Top $topCount" else "Top $topCount by reading time")
                if (result.topBooks.isEmpty()) {
                    WereadEmptyHint(stringResource(R.string.weread_stats_top_empty))
                } else {
                    val maxBookSecs = result.topBooks.maxOfOrNull { it.seconds }?.coerceAtLeast(1L) ?: 1L
                    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        result.topBooks.take(topCount).forEachIndexed { index, book ->
                            val matched = booksByTitle[book.title]
                            val ratio = (book.seconds.toFloat() / maxBookSecs.toFloat()).coerceIn(0.08f, 1f)
                            val growX = remember(book.title) { Animatable(if (reduceMotion) 1f else 0f) }
                            LaunchedEffect(range, periodOffset, book.title, reduceMotion, motionScale) {
                                if (reduceMotion) {
                                    growX.snapTo(1f)
                                } else {
                                    growX.snapTo(0f)
                                    delay((index * 45L).coerceAtMost(135L))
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
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(10.dp),
                            ) {
                                Text(
                                    text = "${index + 1}",
                                    style = MaterialTheme.typography.labelLarge.copy(fontFeatureSettings = "tnum"),
                                    fontWeight = FontWeight.Bold,
                                    color = if (index == 0) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                                    modifier = Modifier.width(14.dp),
                                )
                                Box(
                                    modifier = Modifier
                                        .size(width = 30.dp, height = 40.dp)
                                        .clip(RoundedCornerShape(4.dp))
                                        .background(MaterialTheme.colorScheme.surfaceContainerHighest),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    if (!matched?.coverUrl.isNullOrBlank()) {
                                        NetworkThumbnail(
                                            url = matched!!.coverUrl,
                                            modifier = Modifier.fillMaxSize(),
                                        )
                                    } else {
                                        Icon(
                                            Icons.Filled.MenuBook,
                                            contentDescription = null,
                                            modifier = Modifier.size(16.dp),
                                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                        )
                                    }
                                }
                                Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                    Text(
                                        text = book.title,
                                        style = MaterialTheme.typography.bodySmall,
                                        fontWeight = FontWeight.Medium,
                                        color = MaterialTheme.colorScheme.onSurface,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                    if (!matched?.author.isNullOrBlank()) {
                                        Text(
                                            text = matched!!.author,
                                            style = MaterialTheme.typography.labelSmall,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                    }
                                }
                                Column(
                                    horizontalAlignment = Alignment.End,
                                    verticalArrangement = Arrangement.spacedBy(4.dp),
                                    modifier = Modifier.width(72.dp),
                                ) {
                                    Text(
                                        text = wereadDuration(book.seconds, short = true),
                                        style = MaterialTheme.typography.labelSmall.copy(fontFeatureSettings = "tnum"),
                                        fontWeight = FontWeight.SemiBold,
                                        color = MaterialTheme.colorScheme.onSurface,
                                        maxLines = 1,
                                    )
                                    Box(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .height(4.dp)
                                            .clip(CircleShape)
                                            .background(MaterialTheme.colorScheme.surfaceContainerHighest),
                                    ) {
                                        Box(
                                            modifier = Modifier
                                                .fillMaxWidth(ratio)
                                                .height(4.dp)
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
        }

        // 7. Separate reading preferences card (prefs / cat-row)
        if (result.categories.isNotEmpty()) {
            item(key = "stats-prefs") {
                WereadCard {
                    StatsCardTitle(if (zh) "偏好分析 · 分类偏好" else "Preferences · Categories")
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        result.categories.take(4).forEachIndexed { index, category ->
                            val percentInt = category.percent.roundToInt().coerceIn(0, 100)
                            val targetFraction = (category.percent.toFloat() / 100f).coerceIn(0f, 1f)
                            val growX = remember(category.title) { Animatable(if (reduceMotion) 1f else 0f) }
                            LaunchedEffect(range, periodOffset, category.title, targetFraction, reduceMotion, motionScale) {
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
                            Column(verticalArrangement = Arrangement.spacedBy(3.dp)) {
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                ) {
                                    Text(
                                        text = category.title,
                                        style = MaterialTheme.typography.labelMedium,
                                        color = MaterialTheme.colorScheme.onSurface,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f),
                                    )
                                    Text(
                                        text = "$percentInt%",
                                        style = MaterialTheme.typography.labelMedium.copy(fontFeatureSettings = "tnum"),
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
    }
}

@Composable
private fun StatsCardTitle(text: String) {
    Text(
        text = text,
        style = MaterialTheme.typography.titleMedium.copy(
            fontFamily = FontFamily.Serif,
            fontSize = 15.sp,
            lineHeight = 20.sp,
        ),
        fontWeight = FontWeight.SemiBold,
        color = MaterialTheme.colorScheme.onSurface,
    )
}

@Composable
private fun RhythmRow(title: String, subtitle: String, value: String) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(
                text = title,
                style = MaterialTheme.typography.bodyMedium.copy(fontSize = 12.5.sp, lineHeight = 17.sp),
                fontWeight = FontWeight.Medium,
                color = MaterialTheme.colorScheme.onSurface,
                maxLines = 1,
            )
            Text(
                text = subtitle,
                style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp, lineHeight = 15.sp),
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        Text(
            text = value,
            style = MaterialTheme.typography.titleMedium.copy(fontSize = 19.sp, lineHeight = 24.sp, fontFamily = FontFamily.Serif, fontFeatureSettings = "tnum"),
            fontWeight = FontWeight.Normal,
            color = MaterialTheme.colorScheme.onSurface,
            maxLines = 1,
            modifier = Modifier.padding(start = 12.dp),
        )
    }
}

private fun wereadShortAxis(seconds: Long): String {
    val hours = seconds / 3600L
    val mins = (seconds % 3600L) / 60L
    return when {
        hours > 0L && mins > 0L -> "${hours}h${mins}m"
        hours > 0L -> "${hours}h"
        else -> "${mins}m"
    }
}
