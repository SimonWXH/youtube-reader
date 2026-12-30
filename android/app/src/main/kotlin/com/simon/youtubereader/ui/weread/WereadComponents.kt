package com.simon.youtubereader.ui.weread

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.FilterChip
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.simon.youtubereader.R
import com.simon.youtubereader.data.WereadBook
import com.simon.youtubereader.data.WereadNote
import com.simon.youtubereader.data.WereadNoteKind
import com.simon.youtubereader.ui.COVER_MAX_IMAGE_DIMENSION_PX
import com.simon.youtubereader.ui.FolioEaseOutEasing
import com.simon.youtubereader.ui.FolioSpringSoftEasing
import com.simon.youtubereader.ui.LocalReduceMotion
import com.simon.youtubereader.ui.pressFeedback
import com.simon.youtubereader.ui.rememberNetworkBitmap
import kotlinx.coroutines.launch
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

/** True when the app is showing Simplified Chinese, set by MainActivity's locale context. */
@Composable
fun rememberWereadChinese(): Boolean {
    val configuration = LocalConfiguration.current
    return configuration.locales[0].language == "zh"
}

@Composable
fun rememberWereadLocale(): Locale {
    val configuration = LocalConfiguration.current
    return configuration.locales[0]
}

/** A rounded M3E content card with the hairline outline the approved WeRead preview uses. */
@Composable
fun WereadCard(
    modifier: Modifier = Modifier,
    containerColor: Color = MaterialTheme.colorScheme.surfaceContainerLowest,
    contentColor: Color = MaterialTheme.colorScheme.onSurface,
    content: @Composable ColumnScope.() -> Unit,
) {
    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(20.dp),
        color = containerColor,
        contentColor = contentColor,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
    ) {
        Column(
            modifier = Modifier.padding(horizontal = 14.dp, vertical = 14.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp),
            content = content,
        )
    }
}

@Composable
fun WereadHeroCard(
    modifier: Modifier = Modifier,
    content: @Composable ColumnScope.() -> Unit,
) {
    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(22.dp),
        color = MaterialTheme.colorScheme.primaryContainer,
        contentColor = MaterialTheme.colorScheme.onPrimaryContainer,
    ) {
        Column(
            modifier = Modifier.padding(horizontal = 16.dp, vertical = 16.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp),
            content = content,
        )
    }
}

/** Small 11sp section label inside a card, matching the preview's card-label role. */
@Composable
fun WereadCardLabel(text: String, modifier: Modifier = Modifier, color: Color = MaterialTheme.colorScheme.onSurfaceVariant) {
    Text(
        text = text,
        style = MaterialTheme.typography.labelSmall,
        color = color,
        fontWeight = FontWeight.SemiBold,
        modifier = modifier,
    )
}

@Composable
fun WereadSegmentedTabs(
    tabs: List<Pair<String, String>>,
    selectedKey: String,
    onSelect: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    Surface(
        modifier = modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 4.dp),
        shape = CircleShape,
        color = MaterialTheme.colorScheme.surfaceContainer,
    ) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(4.dp),
            horizontalArrangement = Arrangement.spacedBy(4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            tabs.forEach { (key, label) ->
                val selected = selectedKey == key
                val interactionSource = remember { MutableInteractionSource() }
                Box(
                    modifier = Modifier
                        .weight(1f)
                        .height(48.dp)
                        .pressFeedback(interactionSource)
                        .clip(CircleShape)
                        .background(
                            if (selected) MaterialTheme.colorScheme.surfaceContainerLowest else Color.Transparent,
                        )
                        .clickable(
                            interactionSource = interactionSource,
                            indication = null,
                            role = Role.Tab,
                            onClick = { onSelect(key) },
                        ),
                    contentAlignment = Alignment.Center,
                ) {
                    Text(
                        text = label,
                        style = MaterialTheme.typography.labelLarge,
                        color = if (selected) {
                            MaterialTheme.colorScheme.onSurface
                        } else {
                            MaterialTheme.colorScheme.onSurfaceVariant
                        },
                        fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                        maxLines = 1,
                    )
                }
            }
        }
    }
}

@Composable
fun WereadFilterChip(
    selected: Boolean,
    onClick: () -> Unit,
    label: String,
    modifier: Modifier = Modifier,
) {
    FilterChip(
        selected = selected,
        onClick = onClick,
        shape = CircleShape,
        label = {
            Text(
                text = label,
                style = MaterialTheme.typography.labelMedium.copy(fontFeatureSettings = "tnum"),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        },
        modifier = modifier.height(48.dp),
    )
}

/** A book cover placeholder that fades in the network cover once it decodes. */
@Composable
fun WereadCover(
    title: String,
    coverUrl: String,
    modifier: Modifier = Modifier,
    textStyle: androidx.compose.ui.text.TextStyle = MaterialTheme.typography.labelSmall,
) {
    val reduceMotion = LocalReduceMotion.current
    val bitmap by rememberNetworkBitmap(coverUrl, maxDimensionPx = COVER_MAX_IMAGE_DIMENSION_PX)
    val image = bitmap
    val loaded = image != null && !image.isRecycled
    val imageAlpha by animateFloatAsState(
        targetValue = if (loaded) 1f else 0f,
        animationSpec = tween(
            durationMillis = if (reduceMotion) 80 else 260,
            easing = if (reduceMotion) LinearEasing else FolioEaseOutEasing,
        ),
        label = "weread-cover-alpha",
    )
    Surface(
        modifier = modifier,
        shape = RoundedCornerShape(10.dp),
        color = MaterialTheme.colorScheme.surfaceContainerHigh,
        contentColor = MaterialTheme.colorScheme.onSurfaceVariant,
    ) {
        Box(modifier = Modifier.fillMaxSize()) {
            if (!loaded || imageAlpha < 1f) {
                Box(
                    modifier = Modifier.fillMaxSize().padding(4.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    Text(
                        text = title.take(18),
                        style = textStyle,
                        fontWeight = FontWeight.SemiBold,
                        textAlign = TextAlign.Center,
                        maxLines = 3,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
            if (loaded && image != null && !image.isRecycled) {
                Image(
                    bitmap = image.asImageBitmap(),
                    contentDescription = null,
                    contentScale = ContentScale.Crop,
                    modifier = Modifier
                        .fillMaxSize()
                        .graphicsLayer { alpha = imageAlpha },
                )
            }
        }
    }
}

/** A 5dp rounded progress track used by the Today book card, matching `barGrowX` (420ms ease-out). */
@Composable
fun WereadProgressBar(progress: Int, modifier: Modifier = Modifier) {
    val fraction = (progress / 100f).coerceIn(0f, 1f)
    val reduceMotion = LocalReduceMotion.current
    val growX = remember { Animatable(if (reduceMotion) 1f else 0.08f) }
    val alphaAnim = remember { Animatable(if (reduceMotion) 1f else 0.6f) }
    LaunchedEffect(fraction, reduceMotion) {
        if (reduceMotion) {
            growX.snapTo(1f)
            alphaAnim.snapTo(1f)
        } else {
            launch {
                growX.snapTo(0.08f)
                growX.animateTo(1f, tween(durationMillis = 420, easing = FolioEaseOutEasing))
            }
            launch {
                alphaAnim.snapTo(0.6f)
                alphaAnim.animateTo(1f, tween(durationMillis = 420, easing = FolioEaseOutEasing))
            }
        }
    }
    Box(
        modifier = modifier
            .fillMaxWidth()
            .height(5.dp)
            .clip(CircleShape)
            .background(MaterialTheme.colorScheme.surfaceContainerHighest),
    ) {
        Box(
            modifier = Modifier
                .fillMaxWidth(fraction)
                .fillMaxHeight()
                .graphicsLayer {
                    scaleX = growX.value
                    alpha = alphaAnim.value
                    transformOrigin = TransformOrigin(0f, 0.5f)
                }
                .clip(CircleShape)
                .background(MaterialTheme.colorScheme.primary),
        )
    }
}

/** `"1 小时 2 分钟"` / `"1h 2m"` style reading durations, shared by every tab. */
@Composable
fun wereadDuration(seconds: Long, short: Boolean = false): String {
    val safe = seconds.coerceAtLeast(0L)
    var minutes = safe / 60
    if (minutes == 0L && safe > 0L) minutes = 1
    val hours = minutes / 60
    val mins = minutes % 60
    return when {
        hours > 0L && mins > 0L -> stringResource(
            if (short) R.string.weread_duration_short_hours_minutes else R.string.weread_duration_hours_minutes,
            hours,
            mins,
        )
        hours > 0L -> stringResource(
            if (short) R.string.weread_duration_short_hours else R.string.weread_duration_hours,
            hours,
        )
        else -> stringResource(
            if (short) R.string.weread_duration_short_minutes else R.string.weread_duration_minutes,
            mins,
        )
    }
}

@Composable
fun wereadBookTitle(book: WereadBook): String = book.title.trim().ifEmpty { book.bookId }

@Composable
fun wereadBookLabel(title: String, author: String = "", chapter: String = ""): String {
    val quoted = stringResource(R.string.weread_book_label, title)
    return buildList {
        add(quoted)
        if (author.isNotBlank()) add(author.trim())
        if (chapter.isNotBlank()) add(chapter.trim())
    }.joinToString(" · ")
}

fun wereadNoteText(note: WereadNote): String {
    val content = note.content.trim()
    return content.ifEmpty { note.abstract.trim() }
}

fun wereadDayLabel(day: Int, locale: Locale): String {
    if (day <= 0) return ""
    val year = day / 10000
    val month = (day / 100) % 100
    val date = day % 100
    val cal = java.util.Calendar.getInstance().apply {
        clear()
        set(year, month - 1, date, 0, 0, 0)
    }
    return if (locale.language == "zh") {
        "${year}年${month}月${date}日"
    } else {
        SimpleDateFormat("MMM d, yyyy", Locale.US).format(cal.time)
    }
}

fun wereadCompactDayLabel(day: Int): String {
    if (day <= 0) return ""
    return "%04d/%02d/%02d".format(day / 10000, (day / 100) % 100, day % 100)
}

fun wereadMonthYearLabel(nowMillis: Long, locale: Locale): String {
    return if (locale.language == "zh") {
        val cal = java.util.Calendar.getInstance().apply { timeInMillis = nowMillis }
        "${cal.get(java.util.Calendar.YEAR)}年${cal.get(java.util.Calendar.MONTH) + 1}月"
    } else {
        SimpleDateFormat("MMMM yyyy", Locale.US).format(Date(nowMillis))
    }
}

@Composable
fun WereadNoteMeta(note: WereadNote, book: WereadBook?, locale: Locale, modifier: Modifier = Modifier) {
    val parts = buildList {
        if (book != null) add(wereadBookLabel(wereadBookTitle(book), book.author, note.chapterName))
        else if (note.chapterName.isNotBlank()) add(note.chapterName)
        val day = com.simon.youtubereader.data.WereadTime.dayFromTimestamp(note.createTime)
        if (day > 0) add(wereadDayLabel(day, locale))
        if (note.range.isNotBlank()) add(stringResource(R.string.weread_detail_position, note.range))
    }
    if (parts.isEmpty()) return
    Text(
        text = parts.joinToString(" · "),
        style = MaterialTheme.typography.labelSmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
        maxLines = 2,
        overflow = TextOverflow.Ellipsis,
        modifier = modifier,
    )
}

/** Advances past every highlight from the current book so "next book" really changes books. */
fun nextBookRecallOffset(highlights: List<WereadNote>, offset: Int): Int {
    if (highlights.isEmpty()) return offset
    val size = highlights.size
    val current = ((offset % size) + size) % size
    val bookId = highlights[current].bookId
    var step = 1
    while (step < size && highlights[(current + step) % size].bookId == bookId) step++
    return current + step
}

/** The "old quote again" card shared by Today and Review, with 72×100 cover and flip/skip/copy/favorite actions. */
@Composable
fun WereadRecallCard(
    highlights: List<WereadNote>,
    bookFor: (WereadNote) -> WereadBook?,
    offset: Int,
    onNextQuote: () -> Unit,
    onNextBook: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val currentOffset = offset
    val zh = rememberWereadChinese()
    val clipboard = androidx.compose.ui.platform.LocalClipboardManager.current
    var flipped by androidx.compose.runtime.saveable.rememberSaveable { androidx.compose.runtime.mutableStateOf(false) }
    var copied by androidx.compose.runtime.saveable.rememberSaveable(currentOffset) { androidx.compose.runtime.mutableStateOf(false) }
    var starredKeys by androidx.compose.runtime.remember { androidx.compose.runtime.mutableStateOf(setOf<String>()) }

    WereadCard(modifier) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            WereadCardLabel(stringResource(R.string.weread_recall_title), modifier = Modifier.weight(1f))
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                Surface(
                    onClick = {
                        flipped = false
                        onNextQuote()
                    },
                    shape = CircleShape,
                    color = MaterialTheme.colorScheme.surfaceContainerLowest,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp),
                    ) {
                        Icon(
                            androidx.compose.material.icons.Icons.Filled.Refresh,
                            contentDescription = null,
                            modifier = Modifier.size(12.dp),
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Text(
                            stringResource(R.string.weread_recall_next_quote),
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurface,
                        )
                    }
                }
                Surface(
                    onClick = {
                        flipped = false
                        onNextBook()
                    },
                    shape = CircleShape,
                    color = MaterialTheme.colorScheme.surfaceContainerLowest,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                ) {
                    Text(
                        stringResource(R.string.weread_recall_next_book),
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurface,
                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp),
                    )
                }
            }
        }
        if (highlights.isEmpty()) {
            Text(
                stringResource(R.string.weread_recall_empty),
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        } else {
            val idx = ((currentOffset % highlights.size) + highlights.size) % highlights.size
            val note = highlights[idx]
            val book = bookFor(note)
            val quote = wereadNoteText(note)
            val isStarred = starredKeys.contains(note.id)
            val reduceMotion = LocalReduceMotion.current
            // Match folio-android-clean.html quoteSwap (280ms ease-out) and coverTurn (320ms spring-soft).
            val bodyAlpha = remember { Animatable(1f) }
            val bodyShiftY = remember { Animatable(0f) }
            val coverScale = remember { Animatable(1f) }
            val coverRotate = remember { Animatable(0f) }
            val coverAlpha = remember { Animatable(1f) }
            LaunchedEffect(currentOffset, flipped, reduceMotion) {
                if (reduceMotion) {
                    bodyAlpha.snapTo(1f)
                    bodyShiftY.snapTo(0f)
                    coverScale.snapTo(1f)
                    coverRotate.snapTo(0f)
                    coverAlpha.snapTo(1f)
                } else {
                    launch {
                        bodyAlpha.snapTo(0.2f)
                        bodyAlpha.animateTo(1f, tween(durationMillis = 280, easing = FolioEaseOutEasing))
                    }
                    launch {
                        bodyShiftY.snapTo(8f)
                        bodyShiftY.animateTo(0f, tween(durationMillis = 280, easing = FolioEaseOutEasing))
                    }
                    launch {
                        coverAlpha.snapTo(0.4f)
                        coverAlpha.animateTo(1f, tween(durationMillis = 320, easing = FolioSpringSoftEasing))
                    }
                    launch {
                        coverScale.snapTo(0.93f)
                        coverScale.animateTo(1f, tween(durationMillis = 320, easing = FolioSpringSoftEasing))
                    }
                    launch {
                        coverRotate.snapTo(-1.6f)
                        coverRotate.animateTo(0f, tween(durationMillis = 320, easing = FolioSpringSoftEasing))
                    }
                }
            }

            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .graphicsLayer {
                        alpha = bodyAlpha.value
                        translationY = bodyShiftY.value.dp.toPx()
                    },
                horizontalArrangement = Arrangement.spacedBy(12.dp),
                verticalAlignment = Alignment.Top,
            ) {
                WereadCover(
                    title = book?.let { wereadBookTitle(it) }.orEmpty().ifBlank { "—" },
                    coverUrl = book?.coverUrl.orEmpty(),
                    modifier = Modifier
                        .width(72.dp)
                        .height(100.dp)
                        .graphicsLayer {
                            alpha = coverAlpha.value
                            scaleX = coverScale.value
                            scaleY = coverScale.value
                            rotationZ = coverRotate.value
                        }
                        .clip(RoundedCornerShape(8.dp))
                        .clickable { flipped = !flipped },
                )
                Column(
                    modifier = Modifier
                        .weight(1f)
                        .clickable { flipped = !flipped },
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    if (!flipped) {
                        Text(
                            text = "“${quote.ifEmpty { stringResource(R.string.weread_empty_highlight) }}”",
                            style = MaterialTheme.typography.bodyMedium,
                            maxLines = 4,
                            overflow = TextOverflow.Ellipsis,
                        )
                    } else {
                        Text(
                            text = if (note.chapterName.isNotBlank()) note.chapterName else (if (zh) "章节划线" else "Highlight"),
                            style = MaterialTheme.typography.labelMedium,
                            fontWeight = FontWeight.SemiBold,
                            color = MaterialTheme.colorScheme.primary,
                        )
                        if (note.abstract.isNotBlank()) {
                            Text(
                                text = note.abstract.trim(),
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                maxLines = 3,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                    val meta = if (book != null) {
                        wereadBookLabel(wereadBookTitle(book), book.author)
                    } else {
                        ""
                    }
                    if (meta.isNotEmpty()) {
                        Text(
                            text = meta,
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
            }

            Row(
                modifier = Modifier.fillMaxWidth().padding(top = 4.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                androidx.compose.material3.TextButton(
                    onClick = { flipped = !flipped },
                    modifier = Modifier.height(36.dp),
                ) {
                    Text(if (zh) (if (flipped) "看原句" else "翻转") else (if (flipped) "Quote" else "Flip"), style = MaterialTheme.typography.labelSmall)
                }
                androidx.compose.material3.TextButton(
                    onClick = {
                        clipboard.setText(androidx.compose.ui.text.AnnotatedString(quote))
                        copied = true
                    },
                    modifier = Modifier.height(36.dp),
                ) {
                    Text(if (zh) (if (copied) "已复制" else "复制") else (if (copied) "Copied" else "Copy"), style = MaterialTheme.typography.labelSmall)
                }
                androidx.compose.material3.TextButton(
                    onClick = {
                        starredKeys = if (isStarred) starredKeys - note.id else starredKeys + note.id
                    },
                    modifier = Modifier.height(36.dp),
                ) {
                    Text(
                        if (zh) (if (isStarred) "已收藏" else "收藏") else (if (isStarred) "Saved" else "Save"),
                        style = MaterialTheme.typography.labelSmall,
                        color = if (isStarred) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                Spacer(Modifier.weight(1f))
                androidx.compose.material3.TextButton(
                    onClick = {
                        flipped = false
                        onNextQuote()
                    },
                    modifier = Modifier.height(36.dp),
                ) {
                    Text(if (zh) "跳过" else "Skip", style = MaterialTheme.typography.labelSmall)
                }
            }
        }
    }
}

/** One highlight, thought or review row with its quote and source line. */
@Composable
fun WereadNoteRow(
    note: WereadNote,
    book: WereadBook?,
    locale: Locale,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(2.dp)) {
        val content = note.content.trim()
        if (content.isNotEmpty()) {
            Text(text = content, style = MaterialTheme.typography.bodyMedium)
        }
        val abstractText = note.abstract.trim()
        if (abstractText.isNotEmpty() && abstractText != content) {
            Text(
                text = "“$abstractText”",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 3,
                overflow = TextOverflow.Ellipsis,
            )
        }
        WereadNoteMeta(note, book, locale)
    }
}

/** A small inline badge used for local notes and sync status. */
@Composable
fun WereadBadge(text: String, container: Color, content: Color, modifier: Modifier = Modifier) {
    Surface(
        modifier = modifier,
        shape = CircleShape,
        color = container,
        contentColor = content,
    ) {
        Text(
            text = text,
            style = MaterialTheme.typography.labelSmall,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp),
        )
    }
}

@Composable
fun WereadEmptyHint(text: String, modifier: Modifier = Modifier) {
    Text(
        text = text,
        style = MaterialTheme.typography.bodySmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
        modifier = modifier,
    )
}

@Composable
fun WereadIconContainer(modifier: Modifier = Modifier, size: Dp = 56.dp, content: @Composable () -> Unit) {
    Surface(
        modifier = modifier.size(size),
        shape = RoundedCornerShape(20.dp),
        color = MaterialTheme.colorScheme.secondaryContainer,
        contentColor = MaterialTheme.colorScheme.onSecondaryContainer,
    ) {
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { content() }
    }
}

/** Compact single metric tile used by the truthful Last Session and Stats cards. */
@Composable
fun WereadMetricMiniCell(
    label: String,
    value: String,
    modifier: Modifier = Modifier,
) {
    Surface(
        modifier = modifier,
        shape = RoundedCornerShape(12.dp),
        color = MaterialTheme.colorScheme.surface,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
    ) {
        Column(
            modifier = Modifier.padding(horizontal = 6.dp, vertical = 8.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(2.dp),
        ) {
            Text(
                text = value,
                style = MaterialTheme.typography.titleSmall.copy(fontFeatureSettings = "tnum"),
                fontWeight = FontWeight.Bold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                text = label,
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}
