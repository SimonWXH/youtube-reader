package com.simon.youtubereader.ui.weread

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.snap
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
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.offset
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.withStyle
import androidx.compose.material.icons.filled.Shuffle
import androidx.compose.material.icons.filled.Block
import androidx.compose.material.icons.filled.StarBorder
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.automirrored.outlined.MenuBook
import kotlin.math.roundToInt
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
import androidx.compose.ui.unit.sp
import com.simon.youtubereader.R
import com.simon.youtubereader.data.WereadBook
import com.simon.youtubereader.data.WereadNote
import com.simon.youtubereader.data.WereadNoteKind
import com.simon.youtubereader.ui.COVER_MAX_IMAGE_DIMENSION_PX
import com.simon.youtubereader.ui.FolioEaseOutEasing
import com.simon.youtubereader.ui.FolioSpringSoftEasing
import com.simon.youtubereader.ui.FolioMedDurationMs
import com.simon.youtubereader.ui.FolioSpringSpatialEasing
import com.simon.youtubereader.ui.LocalMotionScale
import com.simon.youtubereader.ui.LocalReduceMotion
import com.simon.youtubereader.ui.folioScaledDurationMs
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
            modifier = Modifier.padding(15.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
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
        shape = RoundedCornerShape(24.dp),
        color = MaterialTheme.colorScheme.primaryContainer,
        contentColor = MaterialTheme.colorScheme.onPrimaryContainer,
    ) {
        Column(
            modifier = Modifier.padding(horizontal = 18.dp, vertical = 17.dp),
            verticalArrangement = Arrangement.spacedBy(7.dp),
            content = content,
        )
    }
}

/** Small 11sp section label inside a card, matching the preview's card-label role. */
@Composable
fun WereadCardLabel(text: String, modifier: Modifier = Modifier, color: Color = MaterialTheme.colorScheme.onSurface) {
    Text(
        text = text,
        style = MaterialTheme.typography.labelMedium.copy(
            fontSize = 12.5.sp,
            lineHeight = 16.sp,
        ),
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
    val selectedIndex = tabs.indexOfFirst { it.first == selectedKey }.coerceAtLeast(0)
    Surface(
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp)
            .padding(top = 2.dp, bottom = 12.dp),
        shape = CircleShape,
        color = MaterialTheme.colorScheme.surfaceContainer,
    ) {
        val reduceMotion = LocalReduceMotion.current
        val motionScale = LocalMotionScale.current
        BoxWithConstraints(modifier = Modifier.fillMaxWidth().padding(4.dp)) {
            val cellWidth = maxWidth / tabs.size.coerceAtLeast(1)
            val indicatorOffset by animateDpAsState(
                targetValue = cellWidth * selectedIndex,
                animationSpec = if (reduceMotion) {
                    snap()
                } else {
                    tween(
                        durationMillis = folioScaledDurationMs(FolioMedDurationMs, motionScale, reduceMotion = false),
                        easing = FolioSpringSpatialEasing,
                    )
                },
                label = "weread-tab-indicator",
            )
            Box(
                modifier = Modifier
                    .offset { IntOffset(indicatorOffset.roundToPx(), 0) }
                    .width(cellWidth)
                    .height(34.dp)
                    .clip(CircleShape)
                    .background(MaterialTheme.colorScheme.surfaceContainerLowest),
            )
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                tabs.forEach { (key, label) ->
                    val selected = selectedKey == key
                    val interactionSource = remember { MutableInteractionSource() }
                    Box(
                        modifier = Modifier
                            .weight(1f)
                            .height(34.dp)
                            .pressFeedback(interactionSource)
                            .clip(CircleShape)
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
                            style = MaterialTheme.typography.labelMedium.copy(
                                fontSize = 12.5.sp,
                                lineHeight = 16.sp,
                            ),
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
    val locale = rememberWereadLocale()
    val clipboard = androidx.compose.ui.platform.LocalClipboardManager.current
    var flipped by androidx.compose.runtime.saveable.rememberSaveable { androidx.compose.runtime.mutableStateOf(false) }
    var copied by androidx.compose.runtime.saveable.rememberSaveable(currentOffset) { androidx.compose.runtime.mutableStateOf(false) }
    var starredKeys by androidx.compose.runtime.remember { androidx.compose.runtime.mutableStateOf(setOf<String>()) }

    // Prototype reunion-btn: 28dp outlined pills radius 8 with 5dp gap; icon-only ban action is 28 square.
    @Composable
    fun RecallAction(
        label: String?,
        icon: androidx.compose.ui.graphics.vector.ImageVector,
        contentDescription: String?,
        onClick: () -> Unit,
    ) {
        Surface(
            onClick = onClick,
            shape = RoundedCornerShape(8.dp),
            color = MaterialTheme.colorScheme.surfaceContainerLow,
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
            modifier = Modifier.height(28.dp),
        ) {
            Row(
                modifier = if (label != null) Modifier.padding(horizontal = 8.dp) else Modifier.width(28.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.Center,
            ) {
                Icon(
                    icon,
                    contentDescription = contentDescription,
                    modifier = Modifier.size(12.dp),
                    tint = if (label != null) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurfaceVariant,
                )
                if (label != null) {
                    Spacer(Modifier.width(3.dp))
                    Text(
                        text = label,
                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp, lineHeight = 14.sp),
                        fontWeight = FontWeight.Medium,
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1,
                    )
                }
            }
        }
    }

    WereadCard(modifier) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            WereadCardLabel(stringResource(R.string.weread_recall_title), modifier = Modifier.weight(1f))
            Row(
                horizontalArrangement = Arrangement.spacedBy(5.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                RecallAction(
                    label = stringResource(R.string.weread_recall_next_quote),
                    icon = androidx.compose.material.icons.Icons.Filled.Shuffle,
                    contentDescription = null,
                    onClick = {
                        flipped = false
                        onNextQuote()
                    },
                )
                RecallAction(
                    label = stringResource(R.string.weread_recall_next_book),
                    icon = androidx.compose.material.icons.Icons.AutoMirrored.Outlined.MenuBook,
                    contentDescription = null,
                    onClick = {
                        flipped = false
                        onNextBook()
                    },
                )
                RecallAction(
                    label = null,
                    icon = androidx.compose.material.icons.Icons.Filled.Block,
                    contentDescription = if (zh) "跳过此句" else "Skip quote",
                    onClick = {
                        flipped = false
                        onNextQuote()
                    },
                )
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
                horizontalArrangement = Arrangement.spacedBy(13.dp),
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
                        .clip(RoundedCornerShape(6.dp))
                        .clickable { flipped = !flipped },
                )
                Column(
                    modifier = Modifier.weight(1f),
                    verticalArrangement = Arrangement.spacedBy(7.dp),
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        val day = com.simon.youtubereader.data.WereadTime.dayFromTimestamp(note.createTime)
                        val dayText = if (day > 0) {
                            wereadDayLabel(day, locale)
                        } else ""
                        val kindText = when (note.kind) {
                            WereadNoteKind.HIGHLIGHT -> if (zh) "划线" else "Highlight"
                            WereadNoteKind.THOUGHT -> if (zh) "想法" else "Thought"
                            WereadNoteKind.REVIEW -> if (zh) "书评" else "Review"
                        }
                        Text(
                            text = listOf(kindText, dayText).filter { it.isNotBlank() }.joinToString(" · "),
                            style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.5.sp, lineHeight = 14.sp),
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f),
                        )
                        Row(
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(22.dp)
                                    .clip(RoundedCornerShape(6.dp))
                                    .clickable {
                                        clipboard.setText(androidx.compose.ui.text.AnnotatedString(quote))
                                        copied = true
                                    },
                                contentAlignment = Alignment.Center,
                            ) {
                                Icon(
                                    androidx.compose.material.icons.Icons.Filled.ContentCopy,
                                    contentDescription = if (zh) "复制" else "Copy",
                                    modifier = Modifier.size(12.dp),
                                    tint = if (copied) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                            Box(
                                modifier = Modifier
                                    .size(22.dp)
                                    .clip(RoundedCornerShape(6.dp))
                                    .clickable {
                                        starredKeys = if (isStarred) starredKeys - note.id else starredKeys + note.id
                                    },
                                contentAlignment = Alignment.Center,
                            ) {
                                Icon(
                                    androidx.compose.material.icons.Icons.Filled.StarBorder,
                                    contentDescription = if (isStarred) (if (zh) "已收藏" else "Saved") else (if (zh) "收藏" else "Save"),
                                    modifier = Modifier.size(12.dp),
                                    tint = if (isStarred) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                        }
                    }
                    if (!flipped) {
                        Text(
                            text = "“${quote.ifEmpty { stringResource(R.string.weread_empty_highlight) }}”",
                            style = MaterialTheme.typography.bodyMedium.copy(
                                fontFamily = FontFamily.Serif,
                                fontSize = 13.5.sp,
                                lineHeight = 21.9.sp,
                            ),
                            color = MaterialTheme.colorScheme.onSurface,
                            maxLines = 4,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.clickable { flipped = !flipped },
                        )
                    } else {
                        Text(
                            text = if (note.chapterName.isNotBlank()) note.chapterName else (if (zh) "章节划线" else "Highlight"),
                            style = MaterialTheme.typography.labelMedium,
                            fontWeight = FontWeight.SemiBold,
                            color = MaterialTheme.colorScheme.primary,
                            modifier = Modifier.clickable { flipped = !flipped },
                        )
                        Text(
                            text = note.abstract.trim().ifEmpty { quote },
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 4,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.clickable { flipped = !flipped },
                        )
                    }
                    val source = if (book != null) {
                        val title = wereadBookTitle(book)
                        if (book.author.isNotBlank()) "《$title》 · ${book.author}" else "《$title》"
                    } else ""
                    if (source.isNotEmpty()) {
                        Text(
                            text = source,
                            style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp, lineHeight = 15.sp),
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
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
