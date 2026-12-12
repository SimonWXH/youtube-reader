package com.simon.youtubereader.data

import java.net.URI

/**
 * Turns feed-supplied HTML into the sanitised fragment the article template
 * renders. The result is what gets persisted per item, so offline reading
 * never touches the network and never executes author markup.
 *
 * Policy is allowlist-first: only [ALLOWED_TAGS] survive, each with its own
 * attribute allowlist, and only http/https (plus mailto/tel/fragment for
 * links) URLs survive resolution against the base URL. YouTube watch/short
 * iframes are rewritten to privacy-enhanced embeds, and only playable
 * YouTube or Vimeo iframes survive. Everything else is either unwrapped
 * (unknown tags keep their text) or dropped with its subtree
 * (script, style, form, unsupported iframe, svg, and friends).
 * Author styling attributes - `style`, `class`, event handlers, `align` -
 * never survive, so no article-authored colour, font, or width can reach the
 * template. The one exception is the `aspect-ratio` style this sanitiser
 * generates itself from an image's declared width/height, which reserves the
 * image box before the picture loads.
 */
object ArticleHtmlSanitizer {

    /** Sanitiser generation stamped into feed records; bump when rules change. */
    const val VERSION = 2

    /** Output ceiling so one pathological feed body cannot grow the cache without bound. */
    const val DEFAULT_MAX_LENGTH = 512 * 1024

    /** Tags whose whole subtree is dropped, never just unwrapped. */
    private val DROP_SUBTREE_TAGS = setOf(
        "script", "style", "form", "object", "embed", "noscript", "template",
        "svg", "math", "title", "head", "textarea", "select", "button",
        "frame", "frameset", "applet", "xmp", "noembed", "noframes",
    )

    /** Void tags among the dropped set: skip the tag itself, push nothing. */
    private val DROP_VOID_TAGS = setOf("embed", "input", "link", "base", "meta", "frame")

    /** Tags kept as-is (with per-tag attributes). Anything else is unwrapped. */
    private val ALLOWED_TAGS = setOf(
        "p", "br", "hr",
        "h1", "h2", "h3", "h4", "h5", "h6",
        "a", "strong", "b", "em", "i", "u", "s", "del", "ins", "mark", "small",
        "sub", "sup", "abbr", "code", "pre",
        "blockquote", "q",
        "ul", "ol", "li", "dl", "dt", "dd",
        "figure", "figcaption", "img", "picture", "source", "video",
        "table", "thead", "tbody", "tfoot", "tr", "th", "td", "caption", "colgroup", "col",
        "div", "span", "section", "article", "header", "footer", "main", "address",
        "time", "details", "summary", "wbr",
    )

    private val VOID_TAGS = setOf("br", "hr", "img", "col", "source", "wbr")

    /** Iframe hosts allowed to stay; every other iframe is dropped with its subtree. */
    private val IFRAME_KEEP_HOSTS = setOf(
        "www.youtube.com", "youtube.com", "m.youtube.com",
        "www.youtube-nocookie.com", "youtube-nocookie.com",
        "player.vimeo.com",
    )

    private val VIDEO_ID = Regex("""^[A-Za-z0-9_-]{11}$""")
    private val YOUTUBE_EMBED_PATH = Regex("""^/embed/([A-Za-z0-9_-]{11})(?:/.*)?$""", RegexOption.IGNORE_CASE)
    private val YOUTUBE_WATCH_PATHS = setOf("watch", "embed", "live", "shorts")
    private val YOUTUBE_WATCH_HOSTS = setOf("www.youtube.com", "youtube.com", "m.youtube.com")
    private val YOUTUBE_SHORT_HOSTS = setOf("youtu.be")

    /** Returns a privacy-enhanced embed URL for a YouTube watch or short link, or null. */
    internal fun privacyEnhancedEmbedUrl(raw: String): String? {
        val uri = try {
            URI(raw.trim())
        } catch (_: Exception) {
            return null
        }
        if (uri.scheme?.lowercase() != "https") return null
        val host = uri.host?.lowercase() ?: return null
        val id = when (host) {
            in YOUTUBE_WATCH_HOSTS -> {
                val path = uri.path.ifEmpty { "/" }
                YOUTUBE_EMBED_PATH.matchEntire(path)?.groupValues?.get(1)
                    ?: if (path.trim('/').lowercase() in YOUTUBE_WATCH_PATHS) {
                        uri.rawQuery.orEmpty().split('&')
                            .mapNotNull { part ->
                                val eq = part.indexOf('=')
                                if (eq >= 0 && part.substring(0, eq).equals("v", ignoreCase = true)) {
                                    part.substring(eq + 1)
                                } else null
                            }
                            .firstOrNull()
                            ?: path.trim('/').substringAfterLast('/')
                    } else null
            }
            in YOUTUBE_SHORT_HOSTS -> uri.path.trim('/').substringBefore('/')
            else -> return null
        } ?: return null
        return if (VIDEO_ID.matches(id)) "https://www.youtube-nocookie.com/embed/$id" else null
    }

    private val SRCSET_DESCRIPTOR = Regex("""^(\d+w|\d+(?:\.\d+)?x)$""")
    private val SCHEME = Regex("""^([a-zA-Z][a-zA-Z0-9+.\-]*):""")
    private val FOOTNOTE_HREF = Regex("""^#(fnref?|footnote)[-:]?\d+""", RegexOption.IGNORE_CASE)
    private val TRACKING_PATH_WORDS = listOf("transparent", "spacer", "blank", "pixel", "tracking")
    private val LANGUAGE_CLASS = Regex("""^(language|lang)-[a-zA-Z0-9_+.\-]+$""")

    fun sanitize(html: String, baseUrl: String, maxLength: Int = DEFAULT_MAX_LENGTH): String {
        if (html.isBlank()) return ""
        if (!hasTagLikeMarkup(html)) return wrapPlainText(html, maxLength)

        val out = StringBuilder(minOf(html.length + 16, maxLength))
        val openTags = ArrayList<String>()
        val dropStack = ArrayList<String>()
        var truncated = false

        fun remaining(): Int = maxLength - out.length
        fun append(text: String) {
            if (truncated) return
            if (text.length > remaining()) {
                out.append(text, 0, remaining().coerceAtLeast(0))
                truncated = true
            } else {
                out.append(text)
            }
        }

        fun closeThrough(index: Int) {
            while (openTags.size > index) {
                append("</${openTags.removeAt(openTags.lastIndex)}>")
            }
        }

        var i = 0
        val n = html.length
        while (i < n && !truncated) {
            val lt = html.indexOf('<', i)
            if (lt < 0) {
                appendText(out, ::append, html.substring(i))
                break
            }
            if (lt > i) appendText(out, ::append, html.substring(i, lt))

            val next = html[lt + 1]
            when {
                next == '!' -> {
                    i = if (html.startsWith("<!--", lt)) {
                        val end = html.indexOf("-->", lt + 4)
                        if (end < 0) n else end + 3
                    } else {
                        val end = html.indexOf('>', lt + 2)
                        if (end < 0) n else end + 1
                    }
                }
                next == '?' -> {
                    val end = html.indexOf('>', lt + 2)
                    i = if (end < 0) n else end + 1
                }
                next == '/' -> {
                    val end = html.indexOf('>', lt + 2)
                    if (end < 0) break
                    val name = tagNameAt(html, lt + 2, end)
                    i = end + 1
                    when {
                        dropStack.isNotEmpty() -> {
                            val at = dropStack.lastIndexOf(name)
                            if (at >= 0) {
                                while (dropStack.size > at) dropStack.removeAt(dropStack.lastIndex)
                            }
                        }
                        name == "iframe" -> {
                            val iframeAt = openTags.lastIndexOf("iframe")
                            if (iframeAt >= 0) {
                                closeThrough(iframeAt)
                                append("</div>")
                            }
                        }
                        name == "table" -> {
                            val at = openTags.lastIndexOf("table")
                            if (at >= 0) {
                                closeThrough(at)
                                append("</div>")
                            }
                        }
                        name in ALLOWED_TAGS && name !in VOID_TAGS -> {
                            val at = openTags.lastIndexOf(name)
                            if (at >= 0) closeThrough(at)
                        }
                    }
                }
                next.isLetter() -> {
                    val tagEnd = findTagEnd(html, lt + 1)
                    if (tagEnd < 0) break
                    val rawTag = html.substring(lt + 1, tagEnd)
                    val selfClosing = rawTag.trimEnd().endsWith("/")
                    val name = tagNameAt(rawTag, 0, rawTag.length)
                    val attrs = parseAttributes(rawTag, name.length)
                    i = tagEnd + 1

                    if (name == "plaintext") break
                    if (dropStack.isNotEmpty()) {
                        if (name in DROP_SUBTREE_TAGS && !selfClosing && name !in DROP_VOID_TAGS) {
                            dropStack += name
                        }
                        continue
                    }
                    when {
                        name == "iframe" -> {
                            val kept = keptIframe(attrs, baseUrl)
                            if (kept != null) {
                                val (iframeTag, wrapperAttrs) = kept
                                append("<div class=\"embed-wrap\"$wrapperAttrs>")
                                append(iframeTag)
                                if (selfClosing) {
                                    append("</iframe></div>")
                                } else {
                                    openTags += "iframe"
                                }
                            } else if (!selfClosing) {
                                dropStack += "iframe"
                            }
                        }
                        name in DROP_VOID_TAGS -> Unit
                        name in DROP_SUBTREE_TAGS -> {
                            if (!selfClosing) dropStack += name
                        }
                        name == "table" -> {
                            append("<div class=\"table-scroll\">")
                            append("<table>")
                            if (selfClosing) append("</table></div>") else openTags += "table"
                        }
                        name in ALLOWED_TAGS -> {
                            val rendered = renderTag(name, attrs, baseUrl)
                            if (rendered != null) {
                                append(rendered)
                                if (!selfClosing && name !in VOID_TAGS) openTags += name
                            }
                        }
                        else -> Unit // unknown tag: unwrap, children still processed
                    }
                }
                else -> {
                    appendText(out, ::append, "<")
                    i = lt + 1
                }
            }
        }

        // Close anything still open so a truncated or mistyped fragment stays balanced.
        while (openTags.isNotEmpty()) {
            val name = openTags.removeAt(openTags.lastIndex)
            out.append("</$name>")
            if (name == "iframe") out.append("</div>")
        }
        return out.toString()
    }

    /** Returns the tags to emit for an allowed element, or null to drop the element. */
    private fun renderTag(name: String, attrs: Map<String, String>, baseUrl: String): String? {
        val kept = StringBuilder()

        fun put(key: String, value: String) {
            kept.append(' ').append(key).append("=\"").append(escapeAttr(value)).append('"')
        }

        fun putInt(key: String, max: Int = Int.MAX_VALUE) {
            val raw = attrs[key]?.trim() ?: return
            val value = raw.toIntOrNull() ?: return
            if (value in 1..max) put(key, value.toString())
        }

        when (name) {
            "a" -> {
                val rawHref = attrs["href"]?.trim()
                val resolved = rawHref?.let { resolveUrl(it, baseUrl, link = true) }
                if (!resolved.isNullOrEmpty()) {
                    put("href", resolved)
                    if (FOOTNOTE_HREF.containsMatchIn(rawHref)) put("class", "footnote")
                }
                attrs["title"]?.takeIf { it.isNotBlank() }?.let { put("title", it) }
            }
            "img" -> {
                if (isTrackingPixel(attrs)) return null
                val src = attrs["src"]?.trim()?.let { resolveUrl(it, baseUrl, link = false) }
                if (src.isNullOrEmpty()) return null
                put("src", src)
                put("loading", "lazy")
                put("decoding", "async")
                resolveSrcset(attrs["srcset"], baseUrl)?.let { put("srcset", it) }
                attrs["sizes"]?.trim()?.takeIf { it.isNotEmpty() && it.length <= 200 }?.let { put("sizes", it) }
                attrs["alt"]?.let { put("alt", it) }
                val width = positiveInt(attrs["width"])
                val height = positiveInt(attrs["height"])
                if (width != null) put("width", width.toString())
                if (height != null) put("height", height.toString())
                if (width != null && height != null) {
                    put("style", "aspect-ratio: $width / $height")
                }
            }
            "source" -> {
                val srcset = resolveSrcset(attrs["srcset"], baseUrl)
                val src = attrs["src"]?.trim()?.let { resolveUrl(it, baseUrl, link = false) }
                if (srcset.isNullOrEmpty() && src.isNullOrEmpty()) return null
                src?.let { put("src", it) }
                srcset?.let { put("srcset", it) }
                val type = attrs["type"]?.trim()?.lowercase()
                if (!type.isNullOrEmpty() && type.startsWith("image/")) put("type", type)
                attrs["media"]?.trim()?.takeIf { it.isNotEmpty() && it.length <= 200 }?.let { put("media", it) }
            }
            "video" -> {
                attrs["src"]?.trim()?.let { resolveUrl(it, baseUrl, link = false) }?.let { put("src", it) }
                attrs["poster"]?.trim()?.let { resolveUrl(it, baseUrl, link = false) }?.let { put("poster", it) }
                putInt("width"); putInt("height")
                kept.append(" controls preload=\"metadata\" playsinline")
            }
            "blockquote", "q" -> {
                attrs["cite"]?.trim()?.let { resolveUrl(it, baseUrl, link = true) }?.let { put("cite", it) }
            }
            "code", "pre" -> {
                val classes = attrs["class"].orEmpty().split(Regex("""\s+"""))
                    .filter { LANGUAGE_CLASS.matches(it) }
                if (classes.isNotEmpty()) put("class", classes.joinToString(" "))
            }
            "td", "th" -> {
                putInt("colspan", 1000); putInt("rowspan", 1000)
            }
            "ol" -> {
                attrs["start"]?.trim()?.toIntOrNull()?.let { put("start", it.toString()) }
            }
            "li" -> {
                attrs["value"]?.trim()?.toIntOrNull()?.let { put("value", it.toString()) }
            }
            "time" -> {
                attrs["datetime"]?.trim()?.takeIf { it.isNotEmpty() }?.let { put("datetime", it) }
            }
            "abbr" -> {
                attrs["title"]?.takeIf { it.isNotBlank() }?.let { put("title", it) }
            }
            "details" -> {
                if (attrs.containsKey("open")) kept.append(" open")
            }
            "col" -> {
                putInt("span", 1000)
            }
            else -> Unit
        }
        return "<$name$kept>"
    }

    private fun keptIframe(attrs: Map<String, String>, baseUrl: String): Pair<String, String>? {
        val src = attrs["src"]?.trim()?.let { resolveUrl(it, baseUrl, link = false) } ?: return null
        val uri = try {
            URI(src)
        } catch (_: Exception) {
            return null
        }
        val host = uri.host?.lowercase() ?: return null
        if (uri.scheme != "https") return null
        val embedSrc = when (host) {
            "player.vimeo.com" -> src.takeIf { it.startsWith("https://player.vimeo.com/video/", ignoreCase = true) }
            else -> privacyEnhancedEmbedUrl(src)
        } ?: return null

        val kept = StringBuilder("<iframe src=\"").append(escapeAttr(embedSrc)).append('"')
        val width = positiveInt(attrs["width"])
        val height = positiveInt(attrs["height"])
        if (width != null) kept.append(" width=\"").append(width).append('"')
        if (height != null) kept.append(" height=\"").append(height).append('"')
        attrs["title"]?.takeIf { it.isNotBlank() }?.let {
            kept.append(" title=\"").append(escapeAttr(it)).append('"')
        }
        kept.append(" loading=\"lazy\" allowfullscreen referrerpolicy=\"strict-origin-when-cross-origin\">")
        val wrapperStyle = if (width != null && height != null) {
            " style=\"aspect-ratio: $width / $height\""
        } else {
            ""
        }
        return kept.toString() to wrapperStyle
    }

    /**
     * Mercury's small-image rule plus the tracking-path check: a declared
     * dimension under 10px (a missing one counts as 20) or a spacer/tracking
     * filename means the image is chrome, not content.
     */
    private fun isTrackingPixel(attrs: Map<String, String>): Boolean {
        val rawClass = attrs["class"].orEmpty().lowercase()
        if (rawClass.split(Regex("""\s+""")).any { it == "emoji" || it == "wp-smiley" }) return true
        val width = positiveInt(attrs["width"])
        val height = positiveInt(attrs["height"])
        if (width != null && width < 10) return true
        if (height != null && height < 10) return true
        val src = attrs["src"].orEmpty().lowercase()
        val path = src.substringBefore('?').substringBefore('#')
        return TRACKING_PATH_WORDS.any { it in path }
    }

    private fun positiveInt(raw: String?): Int? {
        val value = raw?.trim()?.toIntOrNull() ?: return null
        return value.takeIf { it > 0 }
    }

    private fun resolveSrcset(raw: String?, baseUrl: String): String? {
        if (raw.isNullOrBlank()) return null
        val seenUrls = HashSet<String>()
        val rendered = ArrayList<String>()
        for (candidate in raw.split(',')) {
            val parts = candidate.trim().split(Regex("""\s+""")).filter { it.isNotEmpty() }
            if (parts.isEmpty()) continue
            val url = resolveUrl(parts[0], baseUrl, link = false) ?: continue
            if (!seenUrls.add(url)) continue
            val descriptor = parts.getOrNull(1)?.takeIf { SRCSET_DESCRIPTOR.matches(it) }
            rendered += if (descriptor != null) "$url $descriptor" else url
        }
        return rendered.takeIf { it.isNotEmpty() }?.joinToString(", ")
    }

    /**
     * Resolves [ref] against [baseUrl]. Returns null for schemes the reader
     * never loads or opens (javascript:, data:, vbscript:, ...). Fragment-only
     * references stay fragments; protocol-relative references inherit the base
     * scheme (https when the base has none).
     */
    internal fun resolveUrl(ref: String, baseUrl: String, link: Boolean): String? {
        val trimmed = ref.trim()
        if (trimmed.isEmpty()) return null
        if (trimmed.startsWith("#")) return trimmed.takeIf { link }

        val schemeMatch = SCHEME.find(trimmed)
        if (schemeMatch != null) {
            val scheme = schemeMatch.groupValues[1].lowercase()
            return when (scheme) {
                "http", "https" -> trimmed
                "mailto", "tel" -> trimmed.takeIf { link }
                else -> null
            }
        }

        val base = baseUrl.trim()
        val baseScheme = SCHEME.find(base)?.groupValues?.get(1)?.lowercase()
        if (trimmed.startsWith("//")) {
            val scheme = baseScheme?.takeIf { it == "http" || it == "https" } ?: "https"
            return "$scheme:$trimmed"
        }
        if (baseScheme.isNullOrEmpty()) return trimmed
        return resolveAgainst(base, trimmed) ?: trimmed
    }

    private fun resolveAgainst(base: String, ref: String): String? {
        val parsedRef = parseUri(ref) ?: return null
        val parsedBase = parseUri(base) ?: return null
        return try {
            parsedBase.resolve(parsedRef).toString()
        } catch (_: Exception) {
            null
        }
    }

    private fun parseUri(value: String): URI? {
        try {
            return URI(value)
        } catch (_: Exception) {
            val escaped = buildString(value.length) {
                for (ch in value) {
                    if (ch <= ' ' || ch == '"' || ch == '<' || ch == '>' || ch == '\\' ||
                        ch == '^' || ch == '`' || ch == '{' || ch == '}' || ch == '|'
                    ) {
                        append('%').append(String.format("%02X", ch.code))
                    } else {
                        append(ch)
                    }
                }
            }
            return try {
                URI(escaped)
            } catch (_: Exception) {
                null
            }
        }
    }

    private fun hasTagLikeMarkup(html: String): Boolean {
        var i = html.indexOf('<')
        while (i >= 0 && i + 1 < html.length) {
            val next = html[i + 1]
            if (next.isLetter() || next == '/' || next == '!' || next == '?') return true
            i = html.indexOf('<', i + 1)
        }
        return false
    }

    private fun wrapPlainText(text: String, maxLength: Int): String {
        val out = StringBuilder()
        for (paragraph in text.split(Regex("""\n\s*\n"""))) {
            val trimmed = paragraph.trim()
            if (trimmed.isEmpty()) continue
            val piece = "<p>" + trimmed.split('\n').joinToString("<br>") { escapeText(decodeEntities(it)) } + "</p>"
            if (out.length + piece.length > maxLength) {
                out.append(piece, 0, (maxLength - out.length).coerceAtLeast(0))
                break
            }
            out.append(piece)
        }
        return out.toString()
    }

    private inline fun appendText(
        out: StringBuilder,
        append: (String) -> Unit,
        raw: String,
    ) {
        if (raw.isEmpty()) return
        append(escapeText(decodeEntities(raw)))
    }

    private fun findTagEnd(html: String, from: Int): Int {
        var quote: Char? = null
        var i = from
        while (i < html.length) {
            val ch = html[i]
            when {
                quote != null -> if (ch == quote) quote = null
                ch == '"' || ch == '\'' -> quote = ch
                ch == '>' -> return i
            }
            i++
        }
        return -1
    }

    private fun tagNameAt(text: String, from: Int, to: Int): String {
        var i = from
        while (i < to && text[i].isLetterOrDigit()) i++
        // Namespaced names (Atom xhtml: div) keep only the local part.
        val raw = text.substring(from, i)
        return raw.substringAfter(':').lowercase()
    }

    private fun parseAttributes(rawTag: String, nameEnd: Int): Map<String, String> {
        val attrs = LinkedHashMap<String, String>()
        var i = nameEnd
        val n = rawTag.length
        while (i < n) {
            while (i < n && rawTag[i].isWhitespace()) i++
            if (i >= n) break
            if (rawTag[i] == '/') {
                i++
                continue
            }
            val nameStart = i
            while (i < n && !rawTag[i].isWhitespace() && rawTag[i] != '=' && rawTag[i] != '/') i++
            val name = rawTag.substring(nameStart, i).substringAfter(':').lowercase()
            while (i < n && rawTag[i].isWhitespace()) i++
            var value = ""
            if (i < n && rawTag[i] == '=') {
                i++
                while (i < n && rawTag[i].isWhitespace()) i++
                if (i < n && (rawTag[i] == '"' || rawTag[i] == '\'')) {
                    val quote = rawTag[i]
                    i++
                    val valueStart = i
                    while (i < n && rawTag[i] != quote) i++
                    value = rawTag.substring(valueStart, i)
                    if (i < n) i++
                } else {
                    val valueStart = i
                    while (i < n && !rawTag[i].isWhitespace() && rawTag[i] != '/') i++
                    value = rawTag.substring(valueStart, i)
                }
            }
            if (name.isNotEmpty() && name !in attrs) {
                attrs[name] = decodeEntities(value)
            }
        }
        return attrs
    }

    internal fun decodeEntities(input: String): String {
        if ('&' !in input) return input
        val out = StringBuilder(input.length)
        var i = 0
        while (i < input.length) {
            val amp = input.indexOf('&', i)
            if (amp < 0) {
                out.append(input, i, input.length)
                break
            }
            out.append(input, i, amp)
            val semi = input.indexOf(';', amp + 1)
            if (semi < 0 || semi - amp > 12) {
                out.append('&')
                i = amp + 1
                continue
            }
            val entity = input.substring(amp + 1, semi)
            val decoded = when {
                entity.startsWith("#x", ignoreCase = true) ->
                    entity.substring(2).toIntOrNull(16)?.let { validCodePoint(it) }
                entity.startsWith("#") ->
                    entity.substring(1).toIntOrNull(10)?.let { validCodePoint(it) }
                else -> NAMED_ENTITIES[entity]
            }
            if (decoded != null) {
                out.append(decoded)
                i = semi + 1
            } else {
                out.append('&')
                i = amp + 1
            }
        }
        return out.toString()
    }

    private fun validCodePoint(code: Int): String? =
        if (code in 1..0x10FFFF) String(Character.toChars(code)) else null

    internal fun escapeText(text: String): String = buildString(text.length) {
        for (ch in text) {
            when (ch) {
                '&' -> append("&amp;")
                '<' -> append("&lt;")
                '>' -> append("&gt;")
                else -> append(ch)
            }
        }
    }

    internal fun escapeAttr(text: String): String = buildString(text.length) {
        for (ch in text) {
            when (ch) {
                '&' -> append("&amp;")
                '"' -> append("&quot;")
                '<' -> append("&lt;")
                '>' -> append("&gt;")
                else -> append(ch)
            }
        }
    }

    private val NAMED_ENTITIES = mapOf(
        "amp" to "&", "lt" to "<", "gt" to ">", "quot" to "\"", "apos" to "'",
        "nbsp" to " ",
    )
}
