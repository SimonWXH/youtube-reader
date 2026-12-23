package com.simon.youtubereader.data

import android.content.ContentValues
import android.database.Cursor
import android.database.sqlite.SQLiteDatabase
import java.io.Closeable
import java.io.File

/**
 * Lightweight, dependency-free SQLite wrapper shared by the four local stores.
 *
 * Uses WAL journal mode and NORMAL synchronous mode so background refreshes
 * and foreground reads do not block each other, and keeps all reads/writes
 * incremental rather than rewriting whole JSON files.
 */
class AndroidSqliteStore(
    val dbFile: File,
    private val schemaStatements: List<String>,
) : Closeable {
    @Synchronized
    fun writable(): SQLiteDatabase {
        val key = dbFile.canonicalPath
        synchronized(SHARED_LOCK) {
            val existing = SHARED_DBS[key]
            if (existing != null && existing.isOpen) {
                ensureSchema(existing, key)
                return existing
            }
            dbFile.parentFile?.mkdirs()
            val db = SQLiteDatabase.openOrCreateDatabase(dbFile, null)
            try {
                // Use enableWriteAheadLogging() rather than execSQL("PRAGMA journal_mode=WAL"),
                // because Android's SQLite throws SQLiteException when execSQL receives result rows.
                db.enableWriteAheadLogging()
                db.rawQuery("PRAGMA busy_timeout=5000", null).use { it.moveToFirst() }
                db.execSQL("PRAGMA synchronous=NORMAL")
                ensureSchema(db, key)
            } catch (t: Throwable) {
                db.close()
                throw t
            }
            SHARED_DBS[key] = db
            return db
        }
    }

    private fun ensureSchema(db: SQLiteDatabase, key: String) {
        if (key in INITIALIZED_KEYS) return
        for (sql in schemaStatements) {
            db.execSQL(sql)
        }
        INITIALIZED_KEYS += key
    }

    @Synchronized
    override fun close() {
        val key = dbFile.canonicalPath
        synchronized(SHARED_LOCK) {
            INITIALIZED_KEYS.remove(key)
            SHARED_DBS.remove(key)?.close()
        }
    }

    inline fun <T> inTransaction(block: (SQLiteDatabase) -> T): T {
        val db = writable()
        db.beginTransaction()
        try {
            val result = block(db)
            db.setTransactionSuccessful()
            return result
        } finally {
            db.endTransaction()
        }
    }

    fun getMeta(key: String): String? {
        val db = writable()
        db.rawQuery("SELECT value FROM meta WHERE key = ? LIMIT 1", arrayOf(key)).use { c ->
            return if (c.moveToFirst()) c.getString(0) else null
        }
    }

    fun putMeta(db: SQLiteDatabase, key: String, value: String) {
        val cv = ContentValues().apply {
            put("key", key)
            put("value", value)
        }
        db.insertWithOnConflict("meta", null, cv, SQLiteDatabase.CONFLICT_REPLACE)
    }

    companion object {
        private val SHARED_LOCK = Any()
        private val SHARED_DBS = HashMap<String, SQLiteDatabase>()
        private val INITIALIZED_KEYS = HashSet<String>()

        const val META_TABLE_SQL =
            "CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY NOT NULL, value TEXT NOT NULL)"

        const val KEY_MIGRATED_FROM_JSON = "migrated_from_json"

        private val cachedSqliteAvailable: Boolean by lazy {
            try {
                val method = SQLiteDatabase::class.java.getMethod("releaseMemory")
                method.invoke(null)
                true
            } catch (_: Throwable) {
                false
            }
        }

        fun sqliteFileFor(legacyJsonFile: File): File {
            val baseName = legacyJsonFile.name.removeSuffix(".json")
            return File(legacyJsonFile.parentFile, "$baseName.sqlite")
        }

        /**
         * Returns true when the Android SQLite runtime is available. On local
         * JVM unit tests (without Robolectric), `android.jar` stubs throw
         * `RuntimeException("Method ... not mocked")`.
         */
        fun isAndroidSqliteAvailable(): Boolean = cachedSqliteAvailable
    }
}

internal inline fun <T> Cursor.use(block: (Cursor) -> T): T = try {
    block(this)
} finally {
    close()
}
