package com.simon.youtubereader.data

import java.text.SimpleDateFormat
import java.util.Locale
import java.util.TimeZone

/**
 * Parses Raindrop CSV exports and Netscape bookmarks HTML files into [ReadLaterItem]
 * records with [ReadLaterSource.RAINDROP], matching `core/read_later_import.go`.
 */
object ReadLaterImport {

    private val ANCHOR_PATTERN = Regex(
        """<a\b([^>]*)>(.*?)</a>""",
        setOf(RegexOption.IGNORE_CASE, RegexOption.DOT_MATCHES_ALL),
    )
    private val ATTR_PATTERN = Regex(
        """([a-zA-Z0-9_-]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))""",
    )

    data class Result(
        val format: String,
        val items: List<ReadLaterItem>,
        val skipped: Int,
    )

    fun parse(filename: String, rawText: String, now: Long = System.currentTimeMillis()): Result? {
        val text = rawText.removePrefix("\uFEFF").trim()
        if (text.isEmpty()) return null
        val lowerName = filename.lowercase()
        val format = when {
            lowerName.endsWith(".html") || lowerName.endsWith(".htm") -> "html"
            lowerName.endsWith(".csv") || lowerName.endsWith(".tsv") -> "csv"
            text.startsWith("<!doctype", ignoreCase = true) ||
                text.startsWith("<html", ignoreCase = true) ||
                text.contains("<a href=", ignoreCase = true) -> "html"
            looksLikeRaindropCsv(text) -> "csv"
            else -> return null
        }
        return when (format) {
            "html" -> parseHtml(text, now)
            "csv" -> parseCsv(text, now)
            else -> null
        }
    }

    private fun looksLikeRaindropCsv(text: String): Boolean {
        val firstLine = text.lineSequence().firstOrNull()?.lowercase() ?: return false
        if (!firstLine.contains(',')) return false
        val cols = firstLine.split(',').map { it.trim().trim('"') }.toSet()
        return "url" in cols && ("title" in cols || "id" in cols || "created" in cols)
    }

    private fun parseHtml(text: String, now: Long): Result {
        val seen = HashSet<String>()
        val items = mutableListOf<ReadLaterItem>()
        var skipped = 0
        for (match in ANCHOR_PATTERN.findAll(text)) {
            val attrsRaw = match.groupValues[1]
            val innerText = ArticleHtmlSanitizer.decodeEntities(
                match.groupValues[2].replace(Regex("<[^>]+>"), "").trim(),
            )
            val attrs = LinkedHashMap<String, String>()
            for (attr in ATTR_PATTERN.findAll(attrsRaw)) {
                val key = attr.groupValues[1].lowercase()
                val value = attr.groupValues[2].ifEmpty { attr.groupValues[3].ifEmpty { attr.groupValues[4] } }
                attrs[key] = ArticleHtmlSanitizer.decodeEntities(value.trim())
            }
            val href = attrs["href"].orEmpty().trim()
            if (!ReadLaterIdentity.isHttpUrl(href)) {
                if (href.isNotEmpty()) skipped++
                continue
            }
            val canonical = RssIdentity.canonicalUrl(href)
            if (canonical.isEmpty() || !seen.add(canonical)) continue
            val created = attrs["add_date"]?.toLongOrNull()?.takeIf { it > 0L }?.times(1000L) ?: now
            val starred = parseBool(attrs["data-favorite"])
            val base = ReadLaterIdentity.newItem(
                rawUrl = canonical,
                title = innerText,
                source = ReadLaterSource.RAINDROP,
                now = created,
            ) ?: continue
            items += if (starred) base.copy(starred = true, starredAt = created) else base
        }
        return Result(format = "html", items = items, skipped = skipped)
    }

    private fun parseCsv(text: String, now: Long): Result? {
        val rows = parseCsvRows(text)
        if (rows.isEmpty()) return null
        val header = rows.first()
        val col = HashMap<String, Int>()
        header.forEachIndexed { idx, rawName ->
            val key = rawName.removePrefix("\uFEFF").trim().lowercase()
            if (key.isNotEmpty() && key !in col) col[key] = idx
        }
        val urlIdx = col["url"] ?: return null
        val titleIdx = col["title"] ?: -1
        val coverIdx = col["cover"] ?: -1
        val excerptIdx = col["excerpt"] ?: -1
        val createdIdx = col["created"] ?: -1
        val favIdx = col["favorite"] ?: -1

        val seen = HashSet<String>()
        val items = mutableListOf<ReadLaterItem>()
        var skipped = 0
        for (i in 1 until rows.size) {
            val row = rows[i]
            fun field(idx: Int): String = if (idx in row.indices) row[idx].trim() else ""
            val rawUrl = field(urlIdx)
            if (!ReadLaterIdentity.isHttpUrl(rawUrl)) {
                skipped++
                continue
            }
            val canonical = RssIdentity.canonicalUrl(rawUrl)
            if (canonical.isEmpty() || !seen.add(canonical)) continue
            val title = field(titleIdx).ifEmpty { field(excerptIdx) }
            val created = parseTime(field(createdIdx)).takeIf { it > 0L } ?: now
            val starred = parseBool(field(favIdx))
            val base = ReadLaterIdentity.newItem(
                rawUrl = canonical,
                title = title,
                source = ReadLaterSource.RAINDROP,
                thumbnailUrl = field(coverIdx),
                now = created,
            ) ?: continue
            items += if (starred) base.copy(starred = true, starredAt = created) else base
        }
        return Result(format = "csv", items = items, skipped = skipped)
    }

    private fun parseCsvRows(text: String): List<List<String>> {
        val rows = mutableListOf<List<String>>()
        val currentRow = mutableListOf<String>()
        val field = StringBuilder()
        var inQuotes = false
        var i = 0
        while (i < text.length) {
            val ch = text[i]
            if (inQuotes) {
                if (ch == '"') {
                    if (i + 1 < text.length && text[i + 1] == '"') {
                        field.append('"')
                        i += 2
                        continue
                    }
                    inQuotes = false
                } else {
                    field.append(ch)
                }
            } else {
                when (ch) {
                    '"' -> inQuotes = true
                    ',' -> {
                        currentRow += field.toString()
                        field.setLength(0)
                    }
                    '\r' -> Unit
                    '\n' -> {
                        currentRow += field.toString()
                        field.setLength(0)
                        if (currentRow.any { it.isNotBlank() }) rows += currentRow.toList()
                        currentRow.clear()
                    }
                    else -> field.append(ch)
                }
            }
            i++
        }
        if (field.isNotEmpty() || currentRow.isNotEmpty()) {
            currentRow += field.toString()
            if (currentRow.any { it.isNotBlank() }) rows += currentRow.toList()
        }
        return rows
    }

    private fun parseBool(raw: String?): Boolean =
        when (raw?.trim()?.lowercase()) {
            "true", "1", "yes" -> true
            else -> false
        }

    private fun parseTime(raw: String): Long {
        val clean = raw.trim()
        if (clean.isEmpty()) return 0L
        val patterns = listOf(
            "yyyy-MM-dd'T'HH:mm:ss.SSS'Z'",
            "yyyy-MM-dd'T'HH:mm:ss'Z'",
            "yyyy-MM-dd HH:mm:ss",
            "yyyy-MM-dd",
        )
        for (pattern in patterns) {
            try {
                val fmt = SimpleDateFormat(pattern, Locale.US).apply {
                    isLenient = false
                    timeZone = TimeZone.getTimeZone("UTC")
                }
                val parsed = fmt.parse(clean)?.time
                if (parsed != null && parsed > 0L) return parsed
            } catch (_: Exception) {
            }
        }
        return clean.toLongOrNull()?.takeIf { it > 0L }?.times(1000L) ?: 0L
    }
}
