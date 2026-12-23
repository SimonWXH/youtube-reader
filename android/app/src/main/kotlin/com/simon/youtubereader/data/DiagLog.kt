package com.simon.youtubereader.data

import java.text.SimpleDateFormat
import java.util.ArrayDeque
import java.util.Date
import java.util.Locale

data class DiagEntry(
    val timestampMs: Long,
    val module: String,
    val event: String,
    val errorType: String = "",
    val fields: Map<String, String> = emptyMap(),
) {
    fun formatLine(): String {
        val time = synchronized(TIME_FORMAT) { TIME_FORMAT.format(Date(timestampMs)) }
        val sb = StringBuilder()
        sb.append(time)
        sb.append(" [")
        sb.append(module)
        sb.append("] ")
        sb.append(event)
        if (errorType.isNotEmpty()) {
            sb.append(" err=")
            sb.append(errorType)
        }
        if (fields.isNotEmpty()) {
            for (k in fields.keys.sorted()) {
                sb.append(' ')
                sb.append(k)
                sb.append('=')
                sb.append(fields[k])
            }
        }
        return sb.toString()
    }

    companion object {
        private val TIME_FORMAT = SimpleDateFormat("HH:mm:ss", Locale.US)
    }
}

/**
 * Bounded, thread-safe, strictly sanitized diagnostic ring buffer.
 * Memory-only; never written to sync files.
 */
class DiagLog(
    private val capacity: Int = DEFAULT_CAPACITY,
) {
    private val lock = Any()
    private val buffer = ArrayDeque<DiagEntry>(capacity.coerceAtLeast(1))
    private val maxEntries = capacity.coerceAtLeast(1)

    fun record(
        module: String,
        event: String,
        errorType: String = "",
        counts: Map<String, Int> = emptyMap(),
    ) {
        val clean = LinkedHashMap<String, String>()
        for ((k, v) in counts) {
            if (isForbiddenKey(k)) continue
            val ck = sanitizeToken(k, 32)
            if (ck.isNotEmpty()) {
                clean[ck] = v.toString()
            }
        }
        append(module, event, errorType, clean)
    }

    fun recordSafe(
        module: String,
        event: String,
        errorType: String = "",
        fields: Map<String, String> = emptyMap(),
    ) {
        val clean = LinkedHashMap<String, String>()
        for ((k, v) in fields) {
            if (isForbiddenKey(k)) continue
            val ck = sanitizeToken(k, 32)
            if (ck.isNotEmpty()) {
                clean[ck] = sanitizeToken(v, 48)
            }
        }
        append(module, event, errorType, clean)
    }

    private fun append(
        module: String,
        event: String,
        errorType: String,
        fields: Map<String, String>,
    ) {
        val entry = DiagEntry(
            timestampMs = System.currentTimeMillis(),
            module = sanitizeToken(module, 24).ifEmpty { "app" },
            event = sanitizeToken(event, 48).ifEmpty { "event" },
            errorType = sanitizeToken(errorType, 48),
            fields = fields,
        )
        synchronized(lock) {
            while (buffer.size >= maxEntries) {
                buffer.removeFirst()
            }
            buffer.addLast(entry)
        }
    }

    fun entries(): List<DiagEntry> = synchronized(lock) {
        buffer.toList()
    }

    fun formatText(): String {
        val snapshot = entries()
        if (snapshot.isEmpty()) return ""
        return snapshot.joinToString("\n") { it.formatLine() }
    }

    fun size(): Int = synchronized(lock) { buffer.size }

    fun clear() = synchronized(lock) { buffer.clear() }

    companion object {
        const val DEFAULT_CAPACITY = 200

        val Default = DiagLog(DEFAULT_CAPACITY)

        private val FORBIDDEN_KEY_SUBSTRINGS = listOf(
            "cookie",
            "token",
            "apikey",
            "api_key",
            "aikey",
            "ai_key",
            "secret",
            "password",
            "passwd",
            "authorization",
            "bearer",
            "session",
            "credential",
            "highlight",
            "note",
            "quote",
            "content",
            "body",
            "article",
            "excerpt",
            "summary",
            "prompt",
            "key",
            "email",
        )

        private val SENSITIVE_VALUE_PATTERNS = listOf(
            Regex("""(?i)\b(bearer|basic)\s+\S+"""),
            Regex("""(?i)\b(wr_skey|wr_vid|wr_rt|set-cookie|cookie)\s*[:=]\s*[^;\s]+"""),
            Regex("""\bsk-[A-Za-z0-9_-]{8,}\b"""),
            Regex("""\bAIza[A-Za-z0-9_-]{16,}\b"""),
            Regex("""\bgh[pousr]_[A-Za-z0-9]{16,}\b"""),
        )

        fun isForbiddenKey(rawKey: String): Boolean {
            val lower = rawKey.trim().lowercase(Locale.US)
            if (lower.isEmpty()) return true
            return FORBIDDEN_KEY_SUBSTRINGS.any { lower.contains(it) }
        }

        fun sanitizeToken(raw: String, maxLen: Int): String {
            var s = raw.trim().replace('\n', ' ').replace('\r', ' ').replace('\t', ' ')
            if (s.isEmpty()) return ""
            if (SENSITIVE_VALUE_PATTERNS.any { it.containsMatchIn(s) }) {
                return "[redacted]"
            }
            if (s.length >= 32 && !s.contains(' ')) {
                return "[redacted]"
            }
            return if (maxLen > 0 && s.length > maxLen) {
                s.substring(0, maxLen) + "..."
            } else {
                s
            }
        }
    }
}
