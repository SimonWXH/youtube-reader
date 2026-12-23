package com.simon.youtubereader.data

import android.content.Context
import org.json.JSONArray
import org.json.JSONObject

/**
 * Local-only shelf status overrides layered over the read-only WeRead web API.
 * Never written to the sync file or sent to WeRead remote endpoints.
 */
enum class WereadShelfStatus(val wire: String, val isCoreDefault: Boolean) {
    INTERESTED("interested", false),
    WANT("want", true),
    READING("reading", true),
    PAUSED("paused", false),
    FINISHED("finished", true),
    DNF("dnf", false);

    companion object {
        val coreDefaults: Set<WereadShelfStatus> =
            entries.filter { it.isCoreDefault }.toSet()

        fun fromWire(value: String): WereadShelfStatus? =
            entries.firstOrNull { it.wire == value }
    }
}

/** A user-defined local book list (Custom Lists). Local-only, never synced. */
data class WereadCustomList(
    val id: String,
    val name: String,
    val bookIds: List<String> = emptyList(),
    val createdAt: Long = 0L,
)

/** Visibility toggles for the truthful metrics cards derived from WereadStats. */
data class WereadMetricToggles(
    val weekly: Boolean = true,
    val avg: Boolean = true,
    val recap: Boolean = true,
    val rate: Boolean = true,
)

/** Reading appearance theme presets matching the approved YOR-145 preview. */
enum class ReadingThemePreset(
    val wire: String,
    val backgroundArgb: Long,
    val surfaceArgb: Long,
    val textArgb: Long,
    val mutedTextArgb: Long,
    val isDark: Boolean,
) {
    SOFT("soft", 0xFFFBF8F1L, 0xFFF3EEE3L, 0xFF2B2620L, 0xFF6B6359L, false),
    SLATE("slate", 0xFFEEF2F6L, 0xFFE3E9F0L, 0xFF1E293BL, 0xFF526071L, false),
    INK("ink", 0xFFFFFFFFL, 0xFFF4F4F5L, 0xFF111111L, 0xFF52525BL, false),
    NIGHT("night", 0xFF14161BL, 0xFF1E222AL, 0xFFE8E6E1L, 0xFF9EA3AEL, true);

    companion object {
        const val MIN_FONT_SIZE_SP = 12
        const val MAX_FONT_SIZE_SP = 24
        const val DEFAULT_FONT_SIZE_SP = 15

        fun fromWire(value: String): ReadingThemePreset =
            entries.firstOrNull { it.wire == value } ?: SOFT

        fun clampFontSize(sp: Int): Int = sp.coerceIn(MIN_FONT_SIZE_SP, MAX_FONT_SIZE_SP)
    }
}

/** Snapshot of all local-only WeRead UI organization state. */
data class WereadUiState(
    val shelfOverrides: Map<String, WereadShelfStatus> = emptyMap(),
    val visibleShelves: Set<WereadShelfStatus> = WereadShelfStatus.coreDefaults,
    val customLists: List<WereadCustomList> = emptyList(),
    val metrics: WereadMetricToggles = WereadMetricToggles(),
)

/** Captured prior status for a single Quick Shelve action so Undo restores it exactly. */
data class QuickShelveUndo(
    val bookId: String,
    val previousOverride: WereadShelfStatus?,
    val appliedStatus: WereadShelfStatus,
)

/** Truthful metrics summary derived strictly from real WereadStats fields. */
data class WereadTruthfulMetrics(
    val periodTotalSeconds: Long,
    val dailyAverageSeconds: Long,
    val readDays: Int,
    val completionRatePercent: Int,
    val finishedCount: Int,
    val totalBooks: Int,
    val notesCount: Int,
)

object WereadLocalLogic {
    fun effectiveStatus(
        book: WereadBook,
        overrides: Map<String, WereadShelfStatus>,
    ): WereadShelfStatus {
        overrides[book.bookId]?.let { return it }
        return when {
            book.finished -> WereadShelfStatus.FINISHED
            book.readingProgress > 0 -> WereadShelfStatus.READING
            else -> WereadShelfStatus.WANT
        }
    }

    fun booksByShelf(
        books: List<WereadBook>,
        overrides: Map<String, WereadShelfStatus>,
        visibleShelves: Set<WereadShelfStatus>,
    ): List<Pair<WereadShelfStatus, List<WereadBook>>> =
        WereadShelfStatus.entries
            .filter { it in visibleShelves }
            .map { status ->
                status to books.filter { effectiveStatus(it, overrides) == status }
            }

    fun toggleShelfVisibility(
        state: WereadUiState,
        status: WereadShelfStatus,
    ): WereadUiState {
        val next = state.visibleShelves.toMutableSet()
        if (status in next) {
            // Keep at least one shelf group visible so the shelf never looks broken.
            if (next.size > 1) next.remove(status)
        } else {
            next.add(status)
        }
        return state.copy(visibleShelves = next)
    }

    fun quickShelveAssign(
        state: WereadUiState,
        bookId: String,
        target: WereadShelfStatus,
    ): Pair<WereadUiState, QuickShelveUndo> {
        val prev = state.shelfOverrides[bookId]
        val nextOverrides = state.shelfOverrides.toMutableMap()
        nextOverrides[bookId] = target
        val undo = QuickShelveUndo(
            bookId = bookId,
            previousOverride = prev,
            appliedStatus = target,
        )
        return state.copy(shelfOverrides = nextOverrides) to undo
    }

    fun quickShelveRemoveOverride(
        state: WereadUiState,
        bookId: String,
    ): Pair<WereadUiState, QuickShelveUndo?> {
        val prev = state.shelfOverrides[bookId] ?: return state to null
        val nextOverrides = state.shelfOverrides.toMutableMap()
        nextOverrides.remove(bookId)
        return state.copy(shelfOverrides = nextOverrides) to QuickShelveUndo(
            bookId = bookId,
            previousOverride = prev,
            appliedStatus = prev,
        )
    }

    fun quickShelveUndo(
        state: WereadUiState,
        undo: QuickShelveUndo,
    ): WereadUiState {
        val nextOverrides = state.shelfOverrides.toMutableMap()
        if (undo.previousOverride == null) {
            nextOverrides.remove(undo.bookId)
        } else {
            nextOverrides[undo.bookId] = undo.previousOverride
        }
        return state.copy(shelfOverrides = nextOverrides)
    }

    fun createList(
        state: WereadUiState,
        rawName: String,
        initialBookId: String? = null,
        nowMillis: Long = System.currentTimeMillis(),
    ): WereadUiState {
        val name = rawName.trim()
        if (name.isEmpty()) return state
        val id = "list:${nowMillis}:${state.customLists.size + 1}"
        val books = if (initialBookId.isNullOrBlank()) emptyList() else listOf(initialBookId)
        val newList = WereadCustomList(id = id, name = name, bookIds = books, createdAt = nowMillis)
        return state.copy(customLists = state.customLists + newList)
    }

    fun toggleBookInList(
        state: WereadUiState,
        listId: String,
        bookId: String,
    ): WereadUiState {
        if (bookId.isBlank()) return state
        val nextLists = state.customLists.map { list ->
            if (list.id != listId) {
                list
            } else if (bookId in list.bookIds) {
                list.copy(bookIds = list.bookIds.filterNot { it == bookId })
            } else {
                list.copy(bookIds = list.bookIds + bookId)
            }
        }
        return state.copy(customLists = nextLists)
    }

    fun deleteList(state: WereadUiState, listId: String): WereadUiState =
        state.copy(customLists = state.customLists.filterNot { it.id == listId })

    fun truthfulMetrics(
        result: WereadStatsResult,
        books: List<WereadBook>,
    ): WereadTruthfulMetrics {
        val totalBooks = books.size
        val finishedCount = books.count { it.finished }
        val rate = if (totalBooks > 0) (finishedCount * 100) / totalBooks else 0
        return WereadTruthfulMetrics(
            periodTotalSeconds = result.summary.totalSeconds,
            dailyAverageSeconds = result.summary.averageSeconds,
            readDays = result.summary.readDays,
            completionRatePercent = rate,
            finishedCount = finishedCount,
            totalBooks = totalBooks,
            notesCount = result.summary.notes,
        )
    }

    fun toJson(state: WereadUiState): String {
        val overrides = JSONObject()
        state.shelfOverrides.forEach { (bookId, status) ->
            overrides.put(bookId, status.wire)
        }
        val visible = JSONArray()
        WereadShelfStatus.entries
            .filter { it in state.visibleShelves }
            .forEach { visible.put(it.wire) }
        val lists = JSONArray()
        state.customLists.forEach { list ->
            val ids = JSONArray()
            list.bookIds.forEach { ids.put(it) }
            lists.put(
                JSONObject()
                    .put("id", list.id)
                    .put("name", list.name)
                    .put("bookIds", ids)
                    .put("createdAt", list.createdAt),
            )
        }
        val metrics = JSONObject()
            .put("weekly", state.metrics.weekly)
            .put("avg", state.metrics.avg)
            .put("recap", state.metrics.recap)
            .put("rate", state.metrics.rate)
        return JSONObject()
            .put("shelfOverrides", overrides)
            .put("visibleShelves", visible)
            .put("customLists", lists)
            .put("metrics", metrics)
            .toString()
    }

    fun fromJson(text: String): WereadUiState {
        if (text.isBlank()) return WereadUiState()
        return try {
            val root = JSONObject(text)
            val overrides = LinkedHashMap<String, WereadShelfStatus>()
            root.optJSONObject("shelfOverrides")?.let { obj ->
                for (bookId in obj.keys()) {
                    val status = WereadShelfStatus.fromWire(obj.optString(bookId, ""))
                    if (status != null) overrides[bookId] = status
                }
            }
            val visible = LinkedHashSet<WereadShelfStatus>()
            val visibleArr = root.optJSONArray("visibleShelves")
            if (visibleArr != null) {
                for (i in 0 until visibleArr.length()) {
                    val status = WereadShelfStatus.fromWire(visibleArr.optString(i, ""))
                    if (status != null) visible += status
                }
            }
            val finalVisible = if (visible.isEmpty()) WereadShelfStatus.coreDefaults else visible
            val lists = mutableListOf<WereadCustomList>()
            root.optJSONArray("customLists")?.let { arr ->
                for (i in 0 until arr.length()) {
                    val obj = arr.optJSONObject(i) ?: continue
                    val id = obj.optString("id", "")
                    val name = obj.optString("name", "").trim()
                    if (id.isEmpty() || name.isEmpty()) continue
                    val idsArr = obj.optJSONArray("bookIds")
                    val bookIds = if (idsArr != null) {
                        (0 until idsArr.length()).mapNotNull { j ->
                            idsArr.optString(j, "").takeIf { it.isNotBlank() }
                        }
                    } else {
                        emptyList()
                    }
                    lists += WereadCustomList(
                        id = id,
                        name = name,
                        bookIds = bookIds,
                        createdAt = obj.optLong("createdAt", 0L),
                    )
                }
            }
            val m = root.optJSONObject("metrics")
            val metrics = if (m != null) {
                WereadMetricToggles(
                    weekly = m.optBoolean("weekly", true),
                    avg = m.optBoolean("avg", true),
                    recap = m.optBoolean("recap", true),
                    rate = m.optBoolean("rate", true),
                )
            } else {
                WereadMetricToggles()
            }
            WereadUiState(
                shelfOverrides = overrides,
                visibleShelves = finalVisible,
                customLists = lists,
                metrics = metrics,
            )
        } catch (_: Exception) {
            WereadUiState()
        }
    }
}

/** App-private storage for local WeRead UI organization state (never synced). */
class WereadLocalPrefsStore(context: Context) {
    private val prefs = context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    fun load(): WereadUiState = WereadLocalLogic.fromJson(prefs.getString(KEY_STATE, "").orEmpty())

    fun save(state: WereadUiState) {
        prefs.edit().putString(KEY_STATE, WereadLocalLogic.toJson(state)).apply()
    }

    private companion object {
        const val PREFS_NAME = "weread_local_ui"
        const val KEY_STATE = "ui_state_json"
    }
}

/** Shared app-private storage for reading appearance theme and font size. */
class ReadingAppearanceStore(context: Context) {
    private val prefs = context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    fun loadTheme(): ReadingThemePreset =
        ReadingThemePreset.fromWire(prefs.getString(KEY_THEME, ReadingThemePreset.SOFT.wire).orEmpty())

    fun saveTheme(theme: ReadingThemePreset) {
        prefs.edit().putString(KEY_THEME, theme.wire).apply()
    }

    fun loadFontSizeSp(): Int =
        ReadingThemePreset.clampFontSize(prefs.getInt(KEY_FONT_SIZE, ReadingThemePreset.DEFAULT_FONT_SIZE_SP))

    fun saveFontSizeSp(sp: Int) {
        prefs.edit().putInt(KEY_FONT_SIZE, ReadingThemePreset.clampFontSize(sp)).apply()
    }

    private companion object {
        const val PREFS_NAME = "reader_appearance"
        const val KEY_THEME = "theme_preset"
        const val KEY_FONT_SIZE = "font_size_sp"
    }
}
