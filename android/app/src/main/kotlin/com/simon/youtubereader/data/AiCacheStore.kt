package com.simon.youtubereader.data

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.File

data class CachedAiSummary(
    val sourceKind: String,
    val sourceId: String,
    val contentHash: String,
    val summary: String,
    val provider: String = "",
    val model: String = "",
    val createdAt: Long = 0L,
)

data class CachedAiTranslation(
    val key: String,
    val promptHash: String,
    val translated: String,
    val provider: String = "",
    val model: String = "",
    val createdAt: Long = 0L,
)

/**
 * Device-local persistent store for AI article summaries and paragraph/title
 * translations (`ai_cache.json` in app-private filesDir).
 *
 * Summaries are retained permanently until the owning article is purged from the
 * local library or the user triggers Regenerate. Never written to
 * `youtube-reader-sync.json`.
 */
class AiCacheStore(private val cacheFile: File) {
    private val mutex = Mutex()
    private var summaries: MutableMap<String, CachedAiSummary>? = null
    private var translations: MutableMap<String, CachedAiTranslation>? = null

    suspend fun getSummary(sourceKind: String, sourceId: String): CachedAiSummary? = withContext(Dispatchers.IO) {
        if (sourceKind.isBlank() || sourceId.isBlank()) return@withContext null
        mutex.withLock {
            ensureLoaded()
            summaries!![summaryKey(sourceKind, sourceId)]
        }
    }

    suspend fun saveSummary(summary: CachedAiSummary) = withContext(Dispatchers.IO) {
        if (summary.sourceKind.isBlank() || summary.sourceId.isBlank() || summary.summary.isBlank()) return@withContext
        mutex.withLock {
            ensureLoaded()
            summaries!![summaryKey(summary.sourceKind, summary.sourceId)] = summary
            persistLocked()
        }
    }

    suspend fun deleteSummary(sourceKind: String, sourceId: String) = withContext(Dispatchers.IO) {
        mutex.withLock {
            ensureLoaded()
            if (summaries!!.remove(summaryKey(sourceKind, sourceId)) != null) {
                persistLocked()
            }
        }
    }

    /** Purges cached summaries whose source IDs are no longer in [activeIds]. */
    suspend fun retainSummaries(sourceKind: String, activeIds: Set<String>) = withContext(Dispatchers.IO) {
        mutex.withLock {
            ensureLoaded()
            val prefix = "$sourceKind:"
            val changed = summaries!!.entries.removeIf { (k, v) ->
                k.startsWith(prefix) && !activeIds.contains(v.sourceId)
            }
            if (changed) persistLocked()
        }
    }

    suspend fun getTranslations(promptHash: String, texts: List<String>): Map<Int, String> = withContext(Dispatchers.IO) {
        if (texts.isEmpty()) return@withContext emptyMap()
        mutex.withLock {
            ensureLoaded()
            val map = HashMap<Int, String>()
            val table = translations!!
            for (i in texts.indices) {
                val text = texts[i]
                if (text.isBlank()) continue
                val key = AiReadingDefaults.translationKey(promptHash, text)
                val cached = table[key]
                if (cached != null && cached.translated.isNotBlank()) {
                    map[i] = cached.translated
                }
            }
            map
        }
    }

    suspend fun saveTranslations(
        promptHash: String,
        pairs: Map<String, String>,
        provider: String,
        model: String,
        nowMillis: Long = System.currentTimeMillis(),
    ) = withContext(Dispatchers.IO) {
        if (pairs.isEmpty()) return@withContext
        mutex.withLock {
            ensureLoaded()
            val table = translations!!
            var changed = false
            for ((source, translated) in pairs) {
                if (source.isBlank() || translated.isBlank()) continue
                val key = AiReadingDefaults.translationKey(promptHash, source)
                table[key] = CachedAiTranslation(
                    key = key,
                    promptHash = promptHash,
                    translated = translated,
                    provider = provider,
                    model = model,
                    createdAt = nowMillis,
                )
                changed = true
            }
            if (changed) persistLocked()
        }
    }

    private fun summaryKey(kind: String, id: String): String = "$kind:$id"

    private fun ensureLoaded() {
        if (summaries != null && translations != null) return
        val sumMap = LinkedHashMap<String, CachedAiSummary>()
        val trMap = LinkedHashMap<String, CachedAiTranslation>()
        if (cacheFile.exists()) {
            try {
                val root = JSONObject(cacheFile.readText(Charsets.UTF_8))
                val sumObj = root.optJSONObject("summaries")
                if (sumObj != null) {
                    for (k in sumObj.keys()) {
                        val o = sumObj.optJSONObject(k) ?: continue
                        val kind = o.optString("sourceKind", "")
                        val id = o.optString("sourceId", "")
                        val text = o.optString("summary", "")
                        if (kind.isBlank() || id.isBlank() || text.isBlank()) continue
                        sumMap[summaryKey(kind, id)] = CachedAiSummary(
                            sourceKind = kind,
                            sourceId = id,
                            contentHash = o.optString("contentHash", ""),
                            summary = text,
                            provider = o.optString("provider", ""),
                            model = o.optString("model", ""),
                            createdAt = o.optLong("createdAt", 0L),
                        )
                    }
                }
                val trObj = root.optJSONObject("translations")
                if (trObj != null) {
                    for (key in trObj.keys()) {
                        val o = trObj.optJSONObject(key) ?: continue
                        val translated = o.optString("translated", "")
                        if (translated.isBlank()) continue
                        trMap[key] = CachedAiTranslation(
                            key = key,
                            promptHash = o.optString("promptHash", ""),
                            translated = translated,
                            provider = o.optString("provider", ""),
                            model = o.optString("model", ""),
                            createdAt = o.optLong("createdAt", 0L),
                        )
                    }
                }
            } catch (_: Exception) {
                // Treat corrupt cache as empty.
            }
        }
        summaries = sumMap
        translations = trMap
    }

    private fun persistLocked() {
        val sumObj = JSONObject()
        for ((k, v) in summaries.orEmpty()) {
            sumObj.put(
                k,
                JSONObject()
                    .put("sourceKind", v.sourceKind)
                    .put("sourceId", v.sourceId)
                    .put("contentHash", v.contentHash)
                    .put("summary", v.summary)
                    .put("provider", v.provider)
                    .put("model", v.model)
                    .put("createdAt", v.createdAt),
            )
        }
        val trObj = JSONObject()
        for ((k, v) in translations.orEmpty()) {
            trObj.put(
                k,
                JSONObject()
                    .put("promptHash", v.promptHash)
                    .put("translated", v.translated)
                    .put("provider", v.provider)
                    .put("model", v.model)
                    .put("createdAt", v.createdAt),
            )
        }
        val root = JSONObject()
            .put("schemaVersion", 1)
            .put("summaries", sumObj)
            .put("translations", trObj)
        cacheFile.parentFile?.mkdirs()
        val temp = File(cacheFile.parentFile, "${cacheFile.name}.tmp")
        temp.writeText(root.toString(), Charsets.UTF_8)
        if (!temp.renameTo(cacheFile)) {
            cacheFile.writeText(root.toString(), Charsets.UTF_8)
            temp.delete()
        }
    }

    companion object {
        const val CACHE_FILE_NAME = "ai_cache.json"
    }
}
