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
    private var database: SQLiteDatabase? = null

    @Synchronized
    fun writable(): SQLiteDatabase {
        val existing = database
        if (existing != null && existing.isOpen) return existing
        dbFile.parentFile?.mkdirs()
        val db = SQLiteDatabase.openOrCreateDatabase(dbFile, null)
        try {
            db.execSQL("PRAGMA journal_mode=WAL")
            db.execSQL("PRAGMA synchronous=NORMAL")
            for (sql in schemaStatements) {
                db.execSQL(sql)
            }
        } catch (t: Throwable) {
            db.close()
            throw t
        }
        database = db
        return db
    }

    @Synchronized
    override fun close() {
        database?.close()
        database = null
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
        const val META_TABLE_SQL =
            "CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY NOT NULL, value TEXT NOT NULL)"

        const val KEY_MIGRATED_FROM_JSON = "migrated_from_json"

        fun sqliteFileFor(legacyJsonFile: File): File {
            val baseName = legacyJsonFile.name.removeSuffix(".json")
            return File(legacyJsonFile.parentFile, "$baseName.sqlite")
        }

        /**
         * Returns true when the Android SQLite runtime is available. On local
         * JVM unit tests (without Robolectric), `android.jar` stubs throw
         * `RuntimeException("Method ... not mocked")`.
         */
        fun isAndroidSqliteAvailable(): Boolean = try {
            val method = SQLiteDatabase::class.java.getMethod("releaseMemory")
            method.invoke(null)
            true
        } catch (_: Throwable) {
            false
        }
    }
}

internal inline fun <T> Cursor.use(block: (Cursor) -> T): T = try {
    block(this)
} finally {
    close()
}
