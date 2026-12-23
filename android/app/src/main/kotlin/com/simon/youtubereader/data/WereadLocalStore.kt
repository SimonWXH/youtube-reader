package com.simon.youtubereader.data

import android.content.ContentValues
import android.content.Context
import android.database.sqlite.SQLiteDatabase
import java.io.File

/**
 * Local-only WeRead storage: cached books, notes and reading days in
 * `filesDir` (SQLite with one-time lossless migration from legacy
 * `weread_cache.json`), and the WeRead web cookie in `noBackupFilesDir` so it
 * is never included in cloud backup, sync or logs. Nothing here is shared with
 * a peer.
 */
class WereadLocalStore(context: Context) : WereadStore {
    private val appContext = context.applicationContext
    private val dataFile = File(appContext.filesDir, CACHE_FILE_NAME)
    private val cookieFile = File(appContext.noBackupFilesDir, COOKIE_FILE_NAME)
    private val useSqlite = AndroidSqliteStore.isAndroidSqliteAvailable()
    private val sqlite: AndroidSqliteStore? = if (useSqlite) {
        AndroidSqliteStore(AndroidSqliteStore.sqliteFileFor(dataFile), SCHEMA_STATEMENTS)
    } else {
        null
    }

    @Synchronized
    override fun load(): WereadStoredData {
        val db = sqlite ?: return loadLegacyJson()
        ensureMigrated(db)
        return try {
            val raw = db.getMeta(KEY_PAYLOAD_JSON) ?: return WereadStoredData()
            WereadCodec.fromJson(raw)
        } catch (_: Exception) {
            WereadStoredData()
        }
    }

    @Synchronized
    override fun save(data: WereadStoredData) {
        val db = sqlite ?: return saveLegacyJson(data)
        val encoded = WereadCodec.toJson(data)
        db.inTransaction { rawDb ->
            db.putMeta(rawDb, KEY_PAYLOAD_JSON, encoded)
            db.putMeta(rawDb, AndroidSqliteStore.KEY_MIGRATED_FROM_JSON, "1")
        }
    }

    @Synchronized
    override fun readCookie(): String {
        if (!cookieFile.isFile) return ""
        return try {
            cookieFile.readText().trim()
        } catch (_: Exception) {
            ""
        }
    }

    @Synchronized
    override fun saveCookie(cookie: String) {
        writeAtomic(cookieFile, cookie.trim())
    }

    @Synchronized
    override fun clearCookie() {
        val temp = File(cookieFile.parentFile, ".${cookieFile.name}.part")
        temp.delete()
        cookieFile.delete()
    }

    private fun ensureMigrated(db: AndroidSqliteStore) {
        if (db.getMeta(AndroidSqliteStore.KEY_MIGRATED_FROM_JSON) == "1") return
        val legacyText = if (dataFile.isFile) {
            try {
                dataFile.readText(Charsets.UTF_8)
            } catch (_: Exception) {
                ""
            }
        } else {
            ""
        }
        db.inTransaction { rawDb ->
            if (legacyText.isNotBlank()) {
                try {
                    // Validate JSON before storing so a corrupt legacy file never
                    // poisons the SQLite row.
                    val parsed = WereadCodec.fromJson(legacyText)
                    db.putMeta(rawDb, KEY_PAYLOAD_JSON, WereadCodec.toJson(parsed))
                } catch (_: Exception) {
                    // Corrupt legacy cache starts empty.
                }
            }
            db.putMeta(rawDb, AndroidSqliteStore.KEY_MIGRATED_FROM_JSON, "1")
        }
    }

    private fun loadLegacyJson(): WereadStoredData {
        if (!dataFile.isFile) return WereadStoredData()
        return try {
            WereadCodec.fromJson(dataFile.readText())
        } catch (_: Exception) {
            WereadStoredData()
        }
    }

    private fun saveLegacyJson(data: WereadStoredData) {
        writeAtomic(dataFile, WereadCodec.toJson(data))
    }

    private fun writeAtomic(target: File, text: String) {
        target.parentFile?.mkdirs()
        val temp = File(target.parentFile, ".${target.name}.part")
        temp.writeText(text)
        if (temp.renameTo(target)) return
        target.writeText(text)
        temp.delete()
    }

    companion object {
        const val CACHE_FILE_NAME = "weread_cache.json"
        const val COOKIE_FILE_NAME = "weread_cookie"
        private const val KEY_PAYLOAD_JSON = "payload_json"
        private val SCHEMA_STATEMENTS = listOf(AndroidSqliteStore.META_TABLE_SQL)
    }
}
