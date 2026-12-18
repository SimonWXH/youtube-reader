package com.simon.youtubereader.data

import android.content.Context
import java.io.File

/**
 * Local-only WeRead storage: cached books, notes and reading days in
 * `filesDir`, and the WeRead web cookie in `noBackupFilesDir` so it is never
 * included in cloud backup, sync or logs. Nothing here is shared with a peer.
 */
class WereadLocalStore(context: Context) : WereadStore {
    private val appContext = context.applicationContext
    private val dataFile = File(appContext.filesDir, CACHE_FILE_NAME)
    private val cookieFile = File(appContext.noBackupFilesDir, COOKIE_FILE_NAME)

    @Synchronized
    override fun load(): WereadStoredData {
        if (!dataFile.isFile) return WereadStoredData()
        return try {
            WereadCodec.fromJson(dataFile.readText())
        } catch (_: Exception) {
            WereadStoredData()
        }
    }

    @Synchronized
    override fun save(data: WereadStoredData) {
        writeAtomic(dataFile, WereadCodec.toJson(data))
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
    }
}
