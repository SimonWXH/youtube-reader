package com.simon.youtubereader.data

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.File

/**
 * Local-only cache of extracted Read Later page bodies and local highlight notes,
 * stored in app-private storage (`read_later_cache.json`). Full HTML bodies never
 * enter `youtube-reader-sync.json`, matching `core/read_later_store_extract.go`.
 */
class ReadLaterLocalStore(private val cacheFile: File) {
    private val mutex = Mutex()
    private var extractions: MutableMap<String, ReadLaterExtraction>? = null
    private var localNotes: MutableMap<String, String>? = null

    suspend fun getExtraction(itemId: String): ReadLaterExtraction? = withContext(Dispatchers.IO) {
        mutex.withLock {
            ensureLoaded()
            extractions?.get(itemId)
        }
    }

    suspend fun allExtractions(): Map<String, ReadLaterExtraction> = withContext(Dispatchers.IO) {
        mutex.withLock {
            ensureLoaded()
            extractions?.toMap().orEmpty()
        }
    }

    suspend fun getExtractionByUrl(canonicalUrl: String): ReadLaterExtraction? = withContext(Dispatchers.IO) {
        mutex.withLock {
            ensureLoaded()
            extractions?.values?.firstOrNull {
                it.url == canonicalUrl && it.succeeded()
            }
        }
    }

    suspend fun saveExtraction(extraction: ReadLaterExtraction): ReadLaterExtraction = withContext(Dispatchers.IO) {
        mutex.withLock {
            ensureLoaded()
            val map = extractions!!
            val previous = map[extraction.itemId]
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
            map[extraction.itemId] = stored
            persistLocked()
            stored
        }
    }

    suspend fun saveLocalNote(highlightId: String, note: String) = withContext(Dispatchers.IO) {
        mutex.withLock {
            ensureLoaded()
            val clean = note.trim()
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
            ensureLoaded()
            localNotes?.toMap().orEmpty()
        }
    }

    suspend fun retainItems(liveItemIds: Set<String>) = withContext(Dispatchers.IO) {
        mutex.withLock {
            ensureLoaded()
            if (extractions!!.keys.retainAll(liveItemIds)) {
                persistLocked()
            }
        }
    }

    private fun ensureLoaded() {
        if (extractions != null && localNotes != null) return
        val exMap = LinkedHashMap<String, ReadLaterExtraction>()
        val noteMap = LinkedHashMap<String, String>()
        if (cacheFile.isFile) {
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
        extractions = exMap
        localNotes = noteMap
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
    }
}
