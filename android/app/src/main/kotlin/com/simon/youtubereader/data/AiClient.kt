package com.simon.youtubereader.data

import android.content.Context
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL
import java.security.MessageDigest
import java.security.SecureRandom

/**
 * Dual AI providers supported by the reading assistant, matching `core/ai.go`.
 */
enum class AiProviderId(
    val wireName: String,
    val displayName: String,
    val defaultModel: String,
    val defaultBaseUrl: String,
    val chatPath: String,
) {
    OPENCODE_GO(
        wireName = "opencode-go",
        displayName = "OpenCode Go",
        defaultModel = "kimi-k3",
        defaultBaseUrl = "https://opencode.ai/inference/go",
        chatPath = "/openai/v1/chat/completions",
    ),
    DEEPSEEK(
        wireName = "deepseek",
        displayName = "DeepSeek",
        defaultModel = "deepseek-chat",
        defaultBaseUrl = "https://api.deepseek.com",
        chatPath = "/chat/completions",
    ),
    ;

    companion object {
        fun fromWireName(raw: String?): AiProviderId = when (raw?.trim()) {
            DEEPSEEK.wireName -> DEEPSEEK
            else -> OPENCODE_GO
        }
    }
}

/**
 * Local-only AI provider and translation settings. Stored in app-private
 * SharedPreferences and never written into `youtube-reader-sync.json` or logs.
 */
data class AiSettings(
    val provider: AiProviderId = AiProviderId.OPENCODE_GO,
    val openCodeGoApiKey: String = "",
    val deepSeekApiKey: String = "",
    val translationPrompt: String = "",
    val autoTranslateTitles: Boolean = true,
    val autoTranslateBody: Boolean = true,
) {
    fun apiKeyFor(target: AiProviderId = provider): String = when (target) {
        AiProviderId.OPENCODE_GO -> openCodeGoApiKey.trim()
        AiProviderId.DEEPSEEK -> deepSeekApiKey.trim()
    }

    fun isConfigured(target: AiProviderId = provider): Boolean = apiKeyFor(target).isNotEmpty()
}

/** SharedPreferences-backed store for [AiSettings]. Never synced across devices. */
class AiSettingsStore(context: Context) {
    private val prefs = context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    fun load(): AiSettings = AiSettings(
        provider = AiProviderId.fromWireName(prefs.getString(KEY_PROVIDER, null)),
        openCodeGoApiKey = prefs.getString(KEY_OPENCODE_GO_KEY, "").orEmpty(),
        deepSeekApiKey = prefs.getString(KEY_DEEPSEEK_KEY, "").orEmpty(),
        translationPrompt = prefs.getString(KEY_TRANSLATION_PROMPT, "").orEmpty(),
        autoTranslateTitles = prefs.getBoolean(KEY_AUTO_TRANSLATE_TITLES, true),
        autoTranslateBody = prefs.getBoolean(KEY_AUTO_TRANSLATE_BODY, true),
    )

    fun save(settings: AiSettings) {
        prefs.edit()
            .putString(KEY_PROVIDER, settings.provider.wireName)
            .putString(KEY_OPENCODE_GO_KEY, settings.openCodeGoApiKey.trim())
            .putString(KEY_DEEPSEEK_KEY, settings.deepSeekApiKey.trim())
            .putString(KEY_TRANSLATION_PROMPT, settings.translationPrompt)
            .putBoolean(KEY_AUTO_TRANSLATE_TITLES, settings.autoTranslateTitles)
            .putBoolean(KEY_AUTO_TRANSLATE_BODY, settings.autoTranslateBody)
            .apply()
    }

    companion object {
        private const val PREFS_NAME = "ai_settings"
        private const val KEY_PROVIDER = "provider"
        private const val KEY_OPENCODE_GO_KEY = "opencode_go_api_key"
        private const val KEY_DEEPSEEK_KEY = "deepseek_api_key"
        private const val KEY_TRANSLATION_PROMPT = "translation_prompt"
        private const val KEY_AUTO_TRANSLATE_TITLES = "auto_translate_titles"
        private const val KEY_AUTO_TRANSLATE_BODY = "auto_translate_body"
    }
}

/** Shared prompts, limits, and hashing functions matching `core/ai_reading.go`. */
object AiReadingDefaults {
    const val DEFAULT_TRANSLATION_PROMPT =
        "你是一名专业的科技文章译者，请把输入文本翻译成简体中文。要求：\n" +
            "- 准确、忠实原文，不添加原文没有的信息，不遗漏句子；\n" +
            "- 语气自然流畅，符合中文科技媒体的阅读习惯，避免机翻腔；\n" +
            "- AI、API、GPU、Rust 这类常见技术术语与大写缩写保留英文原样，首次出现时可在中文后括号保留原文；\n" +
            "- 人名、产品名、公司名保留原文；\n" +
            "- 保留原有段落与标点，不翻译网址、邮箱和代码；\n" +
            "- 只输出译文，不要解释。"

    const val DEFAULT_TRANSLATION_LANGUAGE = "Simplified Chinese (简体中文)"

    private const val TRANSLATION_OUTPUT_RULE =
        "\n\n输出格式：输入是一个 JSON 字符串数组；请逐项翻译，按相同顺序返回一个 JSON 字符串数组，元素个数必须与输入完全一致，不要输出数组以外的任何文字、代码块标记或解释。"

    const val SUMMARY_INSTRUCTION =
        "你是一名严谨的编辑，请用简体中文为下面的文章写一段摘要。要求：2 到 4 句话，直接说明文章的核心观点与关键事实；不编造、不夸张；不使用列表、标题或 Markdown；只输出摘要正文。"

    const val AI_SUMMARY_MAX_CHARS = 12_000
    const val AI_TRANSLATE_BATCH_CHARS = 3_600
    const val AI_TRANSLATE_BATCH_COUNT = 16
    const val AI_AUTO_TITLE_LIMIT = 25

    fun resolveTranslationPrompt(customPrompt: String): String {
        val base = customPrompt.trim().ifEmpty { DEFAULT_TRANSLATION_PROMPT }
        return "$base\n\n目标语言：$DEFAULT_TRANSLATION_LANGUAGE。$TRANSLATION_OUTPUT_RULE"
    }

    fun translationPromptHash(customPrompt: String): String =
        sha256Hex(resolveTranslationPrompt(customPrompt))

    fun summaryContentHash(title: String, body: String): String =
        sha256Hex("${title.trim()}\u0000${body.trim()}")

    fun translationKey(promptHash: String, text: String): String =
        sha256Hex("$promptHash\u0000${text.trim()}")

    internal fun sha256Hex(text: String): String {
        val digest = MessageDigest.getInstance("SHA-256").digest(text.toByteArray(Charsets.UTF_8))
        val chars = CharArray(digest.size * 2)
        val hex = "0123456789abcdef"
        for (i in digest.indices) {
            val v = digest[i].toInt() and 0xff
            chars[i * 2] = hex[v ushr 4]
            chars[i * 2 + 1] = hex[v and 0x0f]
        }
        return String(chars)
    }
}

data class AiMessage(
    val role: String,
    val content: String,
)

data class AiChatResponse(
    val provider: AiProviderId,
    val model: String,
    val content: String,
    val finishReason: String = "",
)

data class AiSummaryOutcome(
    val record: CachedAiSummary,
    val fromCache: Boolean,
)

class AiMissingKeyException(val provider: AiProviderId) :
    Exception("AI provider API key is missing: ${provider.displayName}")

class AiException(message: String) : Exception(message)

interface AiTransport {
    fun postJson(url: String, headers: Map<String, String>, jsonBody: String): HttpResult

    data class HttpResult(
        val code: Int,
        val body: String,
    )
}

class HttpAiTransport(
    private val connectTimeoutMs: Int = 15_000,
    private val readTimeoutMs: Int = 60_000,
) : AiTransport {
    override fun postJson(url: String, headers: Map<String, String>, jsonBody: String): AiTransport.HttpResult {
        val connection = (URL(url).openConnection() as HttpURLConnection).apply {
            requestMethod = "POST"
            connectTimeout = connectTimeoutMs
            readTimeout = readTimeoutMs
            doOutput = true
            doInput = true
            setRequestProperty("Content-Type", "application/json")
            setRequestProperty("Accept", "application/json")
            for ((k, v) in headers) {
                setRequestProperty(k, v)
            }
        }
        return try {
            connection.outputStream.bufferedWriter(Charsets.UTF_8).use { writer ->
                writer.write(jsonBody)
            }
            val code = connection.responseCode
            val stream = if (code in 200..299) connection.inputStream else connection.errorStream
            val text = stream?.bufferedReader(Charsets.UTF_8)?.use { it.readText() }.orEmpty()
            AiTransport.HttpResult(code = code, body = text)
        } finally {
            connection.disconnect()
        }
    }
}

/**
 * OpenAI-compatible client supporting OpenCode Go and DeepSeek, matching `core/ai.go`
 * and `core/ai_reading.go`. Holds no keys; every call reads the current [AiSettings].
 */
open class AiClient(
    private val transport: AiTransport = HttpAiTransport(),
    private val openCodeGoBaseUrl: String = AiProviderId.OPENCODE_GO.defaultBaseUrl,
    private val deepSeekBaseUrl: String = AiProviderId.DEEPSEEK.defaultBaseUrl,
    private val sessionIdFactory: () -> String = ::randomSessionId,
) {
    open suspend fun chat(
        settings: AiSettings,
        messages: List<AiMessage>,
        explicitProvider: AiProviderId? = null,
        model: String = "",
        temperature: Double? = null,
        maxTokens: Int = 0,
    ): AiChatResponse = withContext(Dispatchers.IO) {
        val provider = explicitProvider ?: settings.provider
        val key = settings.apiKeyFor(provider)
        if (key.isEmpty()) throw AiMissingKeyException(provider)
        if (messages.isEmpty()) throw AiException("AI request has no messages")

        val resolvedModel = model.trim().ifEmpty { provider.defaultModel }
        val payload = JSONObject().apply {
            put("model", resolvedModel)
            put("stream", false)
            if (temperature != null) put("temperature", temperature)
            if (maxTokens > 0) put("max_tokens", maxTokens)
            val arr = JSONArray()
            for (m in messages) {
                arr.put(
                    JSONObject()
                        .put("role", m.role.trim().ifEmpty { "user" })
                        .put("content", m.content),
                )
            }
            put("messages", arr)
        }

        val base = when (provider) {
            AiProviderId.OPENCODE_GO -> openCodeGoBaseUrl
            AiProviderId.DEEPSEEK -> deepSeekBaseUrl
        }.trimEnd('/')
        val endpoint = "$base${provider.chatPath}"
        val headers = LinkedHashMap<String, String>().apply {
            put("Authorization", "Bearer $key")
            if (provider == AiProviderId.OPENCODE_GO) {
                val sid = sessionIdFactory().trim()
                if (sid.isNotEmpty()) put("x-opencode-session", sid)
            }
        }

        val result = try {
            transport.postJson(endpoint, headers, payload.toString())
        } catch (e: IOException) {
            throw AiException("${provider.displayName} request failed: ${redactKey(e.message.orEmpty(), key)}")
        } catch (e: Exception) {
            throw AiException("${provider.displayName} request failed: ${redactKey(e.message.orEmpty(), key)}")
        }

        val parsed = try {
            JSONObject(result.body)
        } catch (_: Exception) {
            null
        }

        if (result.code !in 200..299) {
            val apiMsg = parsed?.optJSONObject("error")?.optString("message")?.trim().orEmpty()
            val detail = apiMsg.ifEmpty { result.body.trim().take(400) }.ifEmpty { "HTTP ${result.code}" }
            throw AiException("${provider.displayName} returned HTTP ${result.code}: ${redactKey(detail, key)}")
        }
        if (parsed == null) {
            throw AiException("Invalid ${provider.displayName} response")
        }
        val errObj = parsed.optJSONObject("error")
        if (errObj != null && errObj.optString("message").isNotBlank()) {
            throw AiException("${provider.displayName} error: ${redactKey(errObj.optString("message"), key)}")
        }
        val choices = parsed.optJSONArray("choices")
        if (choices == null || choices.length() == 0) {
            throw AiException("${provider.displayName} returned no choices")
        }
        val first = choices.getJSONObject(0)
        val content = first.optJSONObject("message")?.optString("content").orEmpty()
        val answeredModel = parsed.optString("model").ifBlank { resolvedModel }
        AiChatResponse(
            provider = provider,
            model = answeredModel,
            content = content,
            finishReason = first.optString("finish_reason"),
        )
    }

    /**
     * Returns the cached summary for [sourceKind]/[sourceId] when its content hash matches,
     * or asks the active provider for a new one and stores it locally forever until purged.
     */
    open suspend fun summarizeArticle(
        settings: AiSettings,
        cache: AiCacheStore?,
        sourceKind: String,
        sourceId: String,
        title: String,
        body: String,
        force: Boolean = false,
    ): AiSummaryOutcome {
        val hash = AiReadingDefaults.summaryContentHash(title, body)
        if (!force && cache != null) {
            val existing = cache.getSummary(sourceKind, sourceId)
            if (existing != null && existing.contentHash == hash && existing.summary.isNotBlank()) {
                return AiSummaryOutcome(existing, fromCache = true)
            }
        }
        val trimmedBody = body.trim().let {
            if (it.length > AiReadingDefaults.AI_SUMMARY_MAX_CHARS) {
                it.substring(0, AiReadingDefaults.AI_SUMMARY_MAX_CHARS)
            } else {
                it
            }
        }
        val userMessage = "标题：${title.trim()}\n\n正文：\n$trimmedBody"
        val resp = chat(
            settings = settings,
            messages = listOf(
                AiMessage("system", AiReadingDefaults.SUMMARY_INSTRUCTION),
                AiMessage("user", userMessage),
            ),
            temperature = 0.3,
        )
        val summary = resp.content.trim()
        if (summary.isEmpty()) {
            throw AiException("The AI returned an empty summary")
        }
        val record = CachedAiSummary(
            sourceKind = sourceKind,
            sourceId = sourceId,
            contentHash = hash,
            summary = summary,
            provider = resp.provider.wireName,
            model = resp.model,
            createdAt = System.currentTimeMillis(),
        )
        cache?.saveSummary(record)
        return AiSummaryOutcome(record, fromCache = false)
    }

    /**
     * Translates [texts] under [settings.translationPrompt], returning one string per input
     * in order. Cached paragraphs are returned immediately without network calls; missing
     * distinct texts are batched and saved as each batch answers.
     */
    open suspend fun translateTexts(
        settings: AiSettings,
        cache: AiCacheStore?,
        texts: List<String>,
    ): List<String> {
        if (texts.isEmpty()) return emptyList()
        val prompt = AiReadingDefaults.resolveTranslationPrompt(settings.translationPrompt)
        val promptHash = AiReadingDefaults.translationPromptHash(settings.translationPrompt)
        val out = MutableList(texts.size) { "" }

        val missingIndices = ArrayList<Int>()
        if (cache != null) {
            val cached = cache.getTranslations(promptHash, texts)
            for (i in texts.indices) {
                val hit = cached[i]
                if (!hit.isNullOrBlank()) {
                    out[i] = hit
                } else if (texts[i].isNotBlank()) {
                    missingIndices += i
                }
            }
        } else {
            for (i in texts.indices) {
                if (texts[i].isNotBlank()) missingIndices += i
            }
        }
        if (missingIndices.isEmpty()) return out

        val pending = ArrayList<String>()
        val slots = LinkedHashMap<String, MutableList<Int>>()
        for (idx in missingIndices) {
            val text = texts[idx]
            if (text.isBlank()) continue
            val list = slots.getOrPut(text) {
                pending += text
                ArrayList()
            }
            list += idx
        }

        var start = 0
        while (start < pending.size) {
            var end = start
            var chars = 0
            while (end < pending.size && end - start < AiReadingDefaults.AI_TRANSLATE_BATCH_COUNT) {
                val len = pending[end].length
                if (end > start && chars + len > AiReadingDefaults.AI_TRANSLATE_BATCH_CHARS) break
                chars += len
                end++
            }
            val batch = pending.subList(start, end)
            val (results, resp) = translateBatch(settings, prompt, batch)
            if (cache != null) {
                val pairs = LinkedHashMap<String, String>(batch.size)
                for (i in batch.indices) {
                    pairs[batch[i]] = results[i]
                }
                cache.saveTranslations(
                    promptHash = promptHash,
                    pairs = pairs,
                    provider = resp.provider.wireName,
                    model = resp.model,
                )
            }
            for (i in batch.indices) {
                for (slot in slots[batch[i]].orEmpty()) {
                    out[slot] = results[i]
                }
            }
            start = end
        }
        return out
    }

    private suspend fun translateBatch(
        settings: AiSettings,
        prompt: String,
        batch: List<String>,
    ): Pair<List<String>, AiChatResponse> {
        val payload = JSONArray().apply { batch.forEach { put(it) } }.toString()
        val messages = mutableListOf(
            AiMessage("system", prompt),
            AiMessage("user", payload),
        )
        var lastError: Throwable? = null
        repeat(2) {
            val resp = chat(settings, messages, temperature = 0.2)
            val parsed = parseTranslatedArray(resp.content, batch.size)
            if (parsed != null) return parsed to resp
            lastError = AiException("Expected a JSON array of ${batch.size} non-empty translations")
            messages += AiMessage("assistant", resp.content)
            messages += AiMessage(
                "user",
                "上一次的回答无法解析为 ${batch.size} 个字符串的 JSON 数组。请只返回包含 ${batch.size} 个译文字符串的 JSON 数组，顺序与输入一致。",
            )
        }
        throw lastError ?: AiException("Translation failed")
    }

    companion object {
        private val random = SecureRandom()

        fun randomSessionId(): String {
            val bytes = ByteArray(16)
            random.nextBytes(bytes)
            return "ses_" + bytes.joinToString("") { "%02x".format(it) }
        }

        internal fun redactKey(message: String, key: String): String {
            val trimmed = key.trim()
            if (trimmed.isEmpty()) return message
            return message.replace(trimmed, "[REDACTED]")
        }

        /**
         * Parses a JSON array of [want] non-empty strings, tolerating optional Markdown
         * code fences or surrounding prose, matching `parseTranslatedArray` in `core/ai_reading.go`.
         */
        internal fun parseTranslatedArray(content: String, want: Int): List<String>? {
            var trimmed = content.trim()
            if (trimmed.startsWith("```")) {
                val nl = trimmed.indexOf('\n')
                if (nl >= 0) trimmed = trimmed.substring(nl + 1)
                trimmed = trimmed.trim().removeSuffix("```").trim()
            }
            val open = trimmed.indexOf('[')
            if (open < 0) return null
            var close = trimmed.lastIndexOf(']')
            var attempts = 0
            while (close > open && attempts < 8) {
                attempts++
                val slice = trimmed.substring(open, close + 1)
                try {
                    val arr = JSONArray(slice)
                    if (arr.length() == want) {
                        val out = ArrayList<String>(want)
                        var valid = true
                        for (i in 0 until want) {
                            val value = arr.optString(i, "")
                            if (value.isBlank()) {
                                valid = false
                                break
                            }
                            out += value
                        }
                        if (valid) return out
                    }
                } catch (_: Exception) {
                    // Try an earlier closing bracket if trailing text held a bracket.
                }
                close = trimmed.lastIndexOf(']', close - 1)
            }
            return null
        }
    }
}
