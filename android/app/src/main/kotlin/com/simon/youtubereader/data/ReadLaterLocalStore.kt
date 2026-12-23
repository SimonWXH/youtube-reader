package com.simon.youtubereader.data

import android.content.ContentValues
import android.database.Cursor
import android.database.sqlite.SQLiteDatabase
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.File

/**
 * Local-only cache of extracted Read Later page bodies and local highlight notes.
 * On Android, rows live in SQLite (`read_later_cache.sqlite`) with a one-time
 * lossless migration from legacy `read_later_cache.json`. Full HTML bodies never
 * enter `youtube-reader-sync.json`, matching `core/read_later_store_extract.go`.
 */
class ReadLaterLocalStore(private val cacheFile: File) {
    private val mutex = Mutex()
    private val useSqlite = AndroidSqliteStore.isAndroidSqliteAvailable()
    private val sqlite: AndroidSqliteStore? = if (useSqlite) {
        AndroidSqliteStore(AndroidSqliteStore.sqliteFileFor(cacheFile), SCHEMA_STATEMENTS)
    } else {
        null
    }
    private var extractions: MutableMap<String, ReadLaterExtraction>? = null
    private var localNotes: MutableMap<String, String>? = null

    suspend fun getExtraction(itemId: String): ReadLaterExtraction? = withContext(Dispatchers.IO) {
        mutex.withLock {
            val db = sqlite
            if (db != null) {
                ensureMigrated(db)
                return@withLock queryExtractionById(db.writable(), itemId)
            }
            ensureLoaded()
            extractions?.get(itemId)
        }
    }

    suspend fun allExtractions(): Map<String, ReadLaterExtraction> = withContext(Dispatchers.IO) {
        mutex.withLock {
            val db = sqlite
            if (db != null) {
                ensureMigrated(db)
                val out = LinkedHashMap<String, ReadLaterExtraction>()
                db.writable().rawQuery(
                    "SELECT item_id, url, title, sanitized_html, base_url, author, date_published, lead_image_url, excerpt, word_count, fetched_at, error_kind, retry_after_at FROM extractions",
                    null,
                ).use { c ->
                    while (c.moveToNext()) {
                        val ex = readExtraction(c)
                        out[ex.itemId] = ex
                    }
                }
                return@withLock out
            }
            ensureLoaded()
            extractions?.toMap().orEmpty()
        }
    }

    suspend fun getExtractionByUrl(canonicalUrl: String): ReadLaterExtraction? = withContext(Dispatchers.IO) {
        mutex.withLock {
            val db = sqlite
            if (db != null) {
                ensureMigrated(db)
                db.writable().rawQuery(
                    "SELECT item_id, url, title, sanitized_html, base_url, author, date_published, lead_image_url, excerpt, word_count, fetched_at, error_kind, retry_after_at " +
                        "FROM extractions WHERE url = ? AND error_kind = '' AND length(trim(sanitized_html)) > 0 LIMIT 1",
                    arrayOf(canonicalUrl),
                ).use { c ->
                    return@withLock if (c.moveToFirst()) readExtraction(c) else null
                }
            }
            ensureLoaded()
            extractions?.values?.firstOrNull {
                it.url == canonicalUrl && it.succeeded()
            }
        }
    }

    suspend fun saveExtraction(extraction: ReadLaterExtraction): ReadLaterExtraction = withContext(Dispatchers.IO) {
        mutex.withLock {
            val db = sqlite
            if (db != null) {
                ensureMigrated(db)
                val rawDb = db.writable()
                val previous = queryExtractionById(rawDb, extraction.itemId)
                // Preserve a previously fetched readable body if a retry failed.
                val stored = if (!extraction.succeeded() && previous != null && previous.succeeded()) {
                    previous.copy(
                        errorKind = extraction.errorKind,
                        retryAfterAt = extraction.retryAfterAt,
                        fetchedAt = extraction.fetchedAt,
                    )
                } else {
                    extraction
                }
                db.inTransaction { tx ->
                    upsertExtraction(tx, stored)
                }
                return@withLock stored
            }
            ensureLoaded()
            val map = extractions!!
            val previous = map[extraction.itemId]
            val stored = if (!extraction.succeeded() && previous != null && previous.succeeded()) {
                previous.copy(
                    errorKind = extraction.errorKind,
                    retryAfterAt = extraction.retryAfterAt,
                    fetchedAt = extraction.fetchedAt,
                )
            } else {
                extraction
            }
            map[extraction.itemId] = stored
            persistLocked()
            stored
        }
    }

    suspend fun saveLocalNote(highlightId: String, note: String) = withContext(Dispatchers.IO) {
        mutex.withLock {
            val clean = note.trim()
            val db = sqlite
            if (db != null) {
                ensureMigrated(db)
                db.inTransaction { tx ->
                    if (clean.isEmpty()) {
                        tx.delete("local_notes", "highlight_id = ?", arrayOf(highlightId))
                    } else {
                        val cv = ContentValues().apply {
                            put("highlight_id", highlightId)
                            put("note", clean)
                        }
                        tx.insertWithOnConflict("local_notes", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
                    }
                }
                return@withLock
            }
            ensureLoaded()
            if (clean.isEmpty()) {
                localNotes!!.remove(highlightId)
            } else {
                localNotes!![highlightId] = clean
            }
            persistLocked()
        }
    }

    suspend fun localNotesSnapshot(): Map<String, String> = withContext(Dispatchers.IO) {
        mutex.withLock {
            val db = sqlite
            if (db != null) {
                ensureMigrated(db)
                val out = LinkedHashMap<String, String>()
                db.writable().rawQuery("SELECT highlight_id, note FROM local_notes", null).use { c ->
                    while (c.moveToNext()) {
                        val id = c.getString(0) ?: continue
                        val text = (c.getString(1) ?: "").trim()
                        if (text.isNotEmpty()) out[id] = text
                    }
                }
                return@withLock out
            }
            ensureLoaded()
            localNotes?.toMap().orEmpty()
        }
    }

    suspend fun retainItems(liveItemIds: Set<String>) = withContext(Dispatchers.IO) {
        mutex.withLock {
            val db = sqlite
            if (db != null) {
                ensureMigrated(db)
                db.inTransaction { tx ->
                    if (liveItemIds.isEmpty()) {
                        tx.delete("extractions", null, null)
                    } else {
                        val toDelete = ArrayList<String>()
                        tx.rawQuery("SELECT item_id FROM extractions", null).use { c ->
                            while (c.moveToNext()) {
                                val id = c.getString(0) ?: continue
                                if (id !in liveItemIds) toDelete += id
                            }
                        }
                        for (id in toDelete) {
                            tx.delete("extractions", "item_id = ?", arrayOf(id))
                        }
                    }
                }
                return@withLock
            }
            ensureLoaded()
            if (extractions!!.keys.retainAll(liveItemIds)) {
                persistLocked()
            }
        }
    }

    private fun ensureMigrated(db: AndroidSqliteStore) {
        if (db.getMeta(AndroidSqliteStore.KEY_MIGRATED_FROM_JSON) == "1") return
        val exMap = LinkedHashMap<String, ReadLaterExtraction>()
        val noteMap = LinkedHashMap<String, String>()
        loadLegacyInto(exMap, noteMap)
        db.inTransaction { tx ->
            for (ex in exMap.values) {
                upsertExtraction(tx, ex)
            }
            for ((hlId, note) in noteMap) {
                val cv = ContentValues().apply {
                    put("highlight_id", hlId)
                    put("note", note)
                }
                tx.insertWithOnConflict("local_notes", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
            }
            db.putMeta(tx, AndroidSqliteStore.KEY_MIGRATED_FROM_JSON, "1")
        }
    }

    private fun queryExtractionById(rawDb: SQLiteDatabase, itemId: String): ReadLaterExtraction? {
        rawDb.rawQuery(
            "SELECT item_id, url, title, sanitized_html, base_url, author, date_published, lead_image_url, excerpt, word_count, fetched_at, error_kind, retry_after_at " +
                "FROM extractions WHERE item_id = ? LIMIT 1",
            arrayOf(itemId),
        ).use { c ->
            return if (c.moveToFirst()) readExtraction(c) else null
        }
    }

    private fun readExtraction(c: Cursor): ReadLaterExtraction = ReadLaterExtraction(
        itemId = c.getString(0) ?: "",
        url = c.getString(1) ?: "",
        title = c.getString(2) ?: "",
        sanitizedHtml = c.getString(3) ?: "",
        baseUrl = c.getString(4) ?: "",
        author = c.getString(5) ?: "",
        datePublished = c.getString(6) ?: "",
        leadImageUrl = c.getString(7) ?: "",
        excerpt = c.getString(8) ?: "",
        wordCount = c.getInt(9),
        fetchedAt = c.getLong(10),
        errorKind = c.getString(11) ?: "",
        retryAfterAt = c.getLong(12),
    )

    private fun upsertExtraction(tx: SQLiteDatabase, ex: ReadLaterExtraction) {
        val cv = ContentValues().apply {
            put("item_id", ex.itemId)
            put("url", ex.url)
            put("title", ex.title)
            put("sanitized_html", ex.sanitizedHtml)
            put("base_url", ex.baseUrl)
            put("author", ex.author)
            put("date_published", ex.datePublished)
            put("lead_image_url", ex.leadImageUrl)
            put("excerpt", ex.excerpt)
            put("word_count", ex.wordCount)
            put("fetched_at", ex.fetchedAt)
            put("error_kind", ex.errorKind)
            put("retry_after_at", ex.retryAfterAt)
        }
        tx.insertWithOnConflict("extractions", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
    }

    private fun ensureLoaded() {
        if (extractions != null && localNotes != null) return
        val exMap = LinkedHashMap<String, ReadLaterExtraction>()
        val noteMap = LinkedHashMap<String, String>()
        loadLegacyInto(exMap, noteMap)
        extractions = exMap
        localNotes = noteMap
    }

    private fun loadLegacyInto(
        exMap: MutableMap<String, ReadLaterExtraction>,
        noteMap: MutableMap<String, String>,
    ) {
        if (!cacheFile.isFile) return
        try {
            val root = JSONObject(cacheFile.readText(Charsets.UTF_8))
            val exObj = root.optJSONObject("extractions")
            if (exObj != null) {
                for (id in exObj.keys()) {
                    val obj = exObj.optJSONObject(id) ?: continue
                    exMap[id] = ReadLaterExtraction(
                        itemId = obj.optString("itemId", id).ifEmpty { id },
                        url = obj.optString("url", ""),
                        title = obj.optString("title", ""),
                        sanitizedHtml = obj.optString("sanitizedHtml", ""),
                        baseUrl = obj.optString("baseUrl", ""),
                        author = obj.optString("author", ""),
                        datePublished = obj.optString("datePublished", ""),
                        leadImageUrl = obj.optString("leadImageUrl", ""),
                        excerpt = obj.optString("excerpt", ""),
                        wordCount = obj.optInt("wordCount", 0),
                        fetchedAt = obj.optLong("fetchedAt", 0L),
                        errorKind = obj.optString("errorKind", ""),
                        retryAfterAt = obj.optLong("retryAfterAt", 0L),
                    )
                }
            }
            val notesObj = root.optJSONObject("localNotes")
            if (notesObj != null) {
                for (hlId in notesObj.keys()) {
                    val text = notesObj.optString(hlId, "").trim()
                    if (text.isNotEmpty()) noteMap[hlId] = text
                }
            }
        } catch (_: Exception) {
            // Corrupt local cache starts empty.
        }
    }

    private fun persistLocked() {
        val exObj = JSONObject()
        for ((id, ex) in extractions.orEmpty()) {
            exObj.put(
                id,
                JSONObject()
                    .put("itemId", ex.itemId)
                    .put("url", ex.url)
                    .put("title", ex.title)
                    .put("sanitizedHtml", ex.sanitizedHtml)
                    .put("baseUrl", ex.baseUrl)
                    .put("author", ex.author)
                    .put("datePublished", ex.datePublished)
                    .put("leadImageUrl", ex.leadImageUrl)
                    .put("excerpt", ex.excerpt)
                    .put("wordCount", ex.wordCount)
                    .put("fetchedAt", ex.fetchedAt)
                    .put("errorKind", ex.errorKind)
                    .put("retryAfterAt", ex.retryAfterAt),
            )
        }
        val notesObj = JSONObject()
        for ((hlId, note) in localNotes.orEmpty()) {
            if (note.isNotBlank()) notesObj.put(hlId, note)
        }
        val root = JSONObject()
            .put("schemaVersion", 1)
            .put("extractions", exObj)
            .put("localNotes", notesObj)
        cacheFile.parentFile?.mkdirs()
        val temp = File(cacheFile.parentFile, "${cacheFile.name}.tmp")
        temp.writeText(root.toString(), Charsets.UTF_8)
        if (!temp.renameTo(cacheFile)) {
            cacheFile.writeText(root.toString(), Charsets.UTF_8)
            temp.delete()
        }
    }

    companion object {
        const val CACHE_FILE_NAME = "read_later_cache.json"
        private val SCHEMA_STATEMENTS = listOf(
            AndroidSqliteStore.META_TABLE_SQL,
            """
            CREATE TABLE IF NOT EXISTS extractions (
                item_id TEXT PRIMARY KEY NOT NULL,
                url TEXT NOT NULL,
                title TEXT NOT NULL,
                sanitized_html TEXT NOT NULL,
                base_url TEXT NOT NULL,
                author TEXT NOT NULL,
                date_published TEXT NOT NULL,
                lead_image_url TEXT NOT NULL,
                excerpt TEXT NOT NULL,
                word_count INTEGER NOT NULL DEFAULT 0,
                fetched_at INTEGER NOT NULL DEFAULT 0,
                error_kind TEXT NOT NULL DEFAULT '',
                retry_after_at INTEGER NOT NULL DEFAULT 0
            )
            """.trimIndent(),
            "CREATE INDEX IF NOT EXISTS idx_rl_extractions_url ON extractions(url)",
            """
            CREATE TABLE IF NOT EXISTS local_notes (
                highlight_id TEXT PRIMARY KEY NOT NULL,
                note TEXT NOT NULL
            )
            """.trimIndent(),
        )
    }
}
