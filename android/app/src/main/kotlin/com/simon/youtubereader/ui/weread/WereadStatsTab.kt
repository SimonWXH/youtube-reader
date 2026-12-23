package com.simon.youtubereader.ui.weread

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.simon.youtubereader.R
import com.simon.youtubereader.data.WereadLocalLogic
import com.simon.youtubereader.data.WereadMetricToggles
import com.simon.youtubereader.data.WereadSnapshot
import com.simon.youtubereader.data.WereadStats

@Composable
fun WereadStatsTab(
    snapshot: WereadSnapshot,
    metricToggles: WereadMetricToggles = WereadMetricToggles(),
    nowMillis: Long = System.currentTimeMillis(),
    modifier: Modifier = Modifier,
) {
    val zh = rememberWereadChinese()
    var range by rememberSaveable { mutableStateOf(WereadStats.RANGE_MONTH) }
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

    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item(key = "stats-ranges") {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                listOf(
                    WereadStats.RANGE_WEEK to stringResource(R.string.weread_stats_week),
                    WereadStats.RANGE_MONTH to stringResource(R.string.weread_stats_month),
                    WereadStats.RANGE_YEAR to stringResource(R.string.weread_stats_year),
                    WereadStats.RANGE_ALL to stringResource(R.string.weread_stats_all),
                ).forEach { (key, label) ->
                    WereadFilterChip(
                        selected = range == key,
                        onClick = { range = key },
                        label = label,
                        modifier = Modifier.weight(1f),
                    )
                }
            }
        }

        item(key = "stats-hero") {
            val summary = result.summary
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
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        WereadCardLabel(stringResource(R.string.weread_metrics_sheet_title))
                        WereadBadge(
                            text = stringResource(R.string.weread_metrics_real_badge),
                            container = MaterialTheme.colorScheme.secondaryContainer,
                            content = MaterialTheme.colorScheme.onSecondaryContainer,
                        )
                    }
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        if (metricToggles.weekly) {
                            WereadMetricMiniCell(
                                label = stringResource(R.string.weread_metric_weekly),
                                value = wereadDuration(m.periodTotalSeconds, short = true),
                                modifier = Modifier.weight(1f),
                            )
                        }
                        if (metricToggles.avg) {
                            WereadMetricMiniCell(
                                label = stringResource(R.string.weread_metric_avg),
                                value = wereadDuration(m.dailyAverageSeconds, short = true),
                                modifier = Modifier.weight(1f),
                            )
                        }
                        if (metricToggles.recap) {
                            WereadMetricMiniCell(
                                label = stringResource(R.string.weread_metric_recap),
                                value = "${m.readDays}d",
                                modifier = Modifier.weight(1f),
                            )
                        }
                        if (metricToggles.rate) {
                            WereadMetricMiniCell(
                                label = stringResource(R.string.weread_metric_rate),
                                value = "${m.completionRatePercent}%",
                                modifier = Modifier.weight(1f),
                            )
                        }
                    }
                }
            }
        }

        item(key = "stats-bars") {
            WereadCard {
                WereadCardLabel(stringResource(R.string.weread_stats_daily))
                val maxSeconds = result.bars.maxOfOrNull { it.seconds } ?: 0L
                val maxIndex = result.bars.indexOfFirst { it.seconds == maxSeconds && maxSeconds > 0L }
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
                        val barHeight = if (ratio > 0f) (4f + ratio * 72f).dp else 4.dp
                        val lit = index == maxIndex && bar.seconds > 0L
                        Box(
                            modifier = Modifier
                                .weight(1f)
                                .height(barHeight)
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

        item(key = "stats-top") {
            WereadCard {
                WereadCardLabel(stringResource(R.string.weread_stats_top))
                if (result.topBooks.isEmpty()) {
                    WereadEmptyHint(stringResource(R.string.weread_stats_top_empty))
                } else {
                    result.topBooks.take(3).forEachIndexed { index, book ->
                        Text(
                            text = stringResource(
                                R.string.weread_stats_top_line,
                                index + 1,
                                book.title,
                                wereadDuration(book.seconds, short = true),
                            ),
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
                if (result.categories.isNotEmpty()) {
                    val parts = result.categories.take(2).map { category ->
                        stringResource(
                            R.string.weread_stats_preference_part,
                            category.title,
                            category.percent,
                        )
                    }
                    Spacer(Modifier.height(2.dp))
                    Text(
                        text = stringResource(R.string.weread_stats_preference, parts.joinToString(" · ")),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }

        item(key = "stats-spacer") { Spacer(Modifier.height(12.dp)) }
    }
}
