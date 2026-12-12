package com.simon.youtubereader.data

/**
 * A small tolerant HTML tree, built for the Mercury-style extractor.
 *
 * There is no HTML parser in the Android/JVM standard library that behaves
 * the same in unit tests and on device, and adding a parser dependency for
 * one feature is not worth it: this parser covers what article pages
 * actually contain - quoted/unquoted attributes, void elements, raw-text
 * script/style bodies, comments, doctypes, and the implied end tags
 * (`p`, `li`, `td`, ...) that real-world markup omits. It is deliberately
 * not a spec-complete HTML5 parser; the scoring and cleaning layers above
 * it tolerate the occasional mis-nesting the way Mercury's cheerio parse
 * would.
 *
 * Children are [HtmlNode] elements or decoded [String] text runs. Comments
 * and declarations never become nodes, which is how Mercury's resource
 * clean step (report section 2.2) drops them before extraction.
 */
internal class HtmlNode(
    var tag: String,
    val attrs: MutableMap<String, String> = LinkedHashMap(),
) {
    var parent: HtmlNode? = null
    val children: MutableList<Any> = ArrayList()

    fun elementChildren(): List<HtmlNode> = children.filterIsInstance<HtmlNode>()

    fun appendChild(child: HtmlNode) {
        child.detach()
        child.parent = this
        children += child
    }

    fun appendText(text: String) {
        if (text.isNotEmpty()) children += text
    }

    fun detach() {
        parent?.children?.remove(this)
        parent = null
    }

    fun replaceWith(replacement: HtmlNode) {
        val host = parent ?: return
        val at = host.children.indexOf(this)
        if (at < 0) return
        replacement.detach()
        replacement.parent = host
        host.children[at] = replacement
        parent = null
    }

    /** All descendant elements in document order, excluding this node. */
    fun descendants(): List<HtmlNode> {
        val out = ArrayList<HtmlNode>()
        fun walk(node: HtmlNode) {
            for (child in node.children) {
                if (child is HtmlNode) {
                    out += child
                    walk(child)
                }
            }
        }
        walk(this)
        return out
    }

    fun findAll(tag: String): List<HtmlNode> = descendants().filter { it.tag == tag }

    fun first(tag: String): HtmlNode? = descendants().firstOrNull { it.tag == tag }

    /** Concatenated descendant text, the way cheerio's `.text()` behaves. */
    fun textContent(): String {
        val out = StringBuilder()
        fun walk(node: HtmlNode) {
            for (child in node.children) {
                when (child) {
                    is HtmlNode -> walk(child)
                    is String -> out.append(child)
                }
            }
        }
        walk(this)
        return out.toString()
    }

    fun previousElementSibling(): HtmlNode? {
        val p = parent ?: return null
        val siblings = p.elementChildren()
        val index = siblings.indexOf(this)
        return if (index > 0) siblings[index - 1] else null
    }

    fun nextElementSibling(): HtmlNode? {
        val p = parent ?: return null
        val siblings = p.elementChildren()
        val index = siblings.indexOf(this)
        return if (index in 0 until siblings.lastIndex) siblings[index + 1] else null
    }

    fun ancestors(): List<HtmlNode> {
        val out = ArrayList<HtmlNode>()
        var cursor = parent
        while (cursor != null) {
            out += cursor
            cursor = cursor.parent
        }
        return out
    }

    fun classTokens(): List<String> =
        attrs["class"].orEmpty().split(Regex("""\s+""")).filter { it.isNotEmpty() }

    fun hasClass(token: String): Boolean = classTokens().contains(token)

    fun serialise(): String {
        val out = StringBuilder()
        serialiseInto(out)
        return out.toString()
    }

    fun serialiseChildrenInto(out: StringBuilder) {
        for (child in children) {
            when (child) {
                is HtmlNode -> child.serialiseInto(out)
                is String -> out.append(ArticleHtmlSanitizer.escapeText(child))
            }
        }
    }

    private fun serialiseInto(out: StringBuilder) {
        out.append('<').append(tag)
        for ((name, value) in attrs) {
            out.append(' ').append(name).append("=\"")
                .append(ArticleHtmlSanitizer.escapeAttr(value)).append('"')
        }
        out.append('>')
        if (tag in VOID_TAGS) return
        serialiseChildrenInto(out)
        out.append("</").append(tag).append('>')
    }

    companion object {
        val VOID_TAGS = setOf(
            "area", "base", "br", "col", "embed", "hr", "img", "input",
            "link", "meta", "param", "source", "track", "wbr",
        )

        /** Tags whose content is raw text up to the matching close tag. */
        private val RAW_TEXT_TAGS = setOf("script", "style", "title", "textarea")

        /** A start tag implicitly closes these open tags. */
        private val BLOCK_STARTERS = setOf(
            "address", "article", "aside", "blockquote", "details", "div", "dl",
            "fieldset", "figcaption", "figure", "footer", "form",
            "h1", "h2", "h3", "h4", "h5", "h6", "header", "hr", "li", "main",
            "nav", "ol", "p", "pre", "section", "table", "ul",
        )

        private val IMPLIED_CLOSE: Map<String, Set<String>> = mapOf(
            "p" to BLOCK_STARTERS,
            "li" to setOf("li"),
            "dt" to setOf("dt", "dd"),
            "dd" to setOf("dt", "dd"),
            "td" to setOf("td", "th", "tr"),
            "th" to setOf("td", "th", "tr"),
            "tr" to setOf("tr"),
            "option" to setOf("option", "optgroup"),
            "head" to setOf("body"),
        )

        fun parse(html: String): HtmlNode {
            val root = HtmlNode("#document")
            val stack = ArrayList<HtmlNode>()
            stack += root

            fun current(): HtmlNode = stack.last()

            fun closeImpliedFor(startTag: String) {
                while (stack.size > 1) {
                    val closers = IMPLIED_CLOSE[current().tag] ?: break
                    if (startTag !in closers) break
                    stack.removeAt(stack.lastIndex)
                }
            }

            fun closeThrough(tag: String) {
                val index = stack.indexOfLast { it.tag == tag }
                if (index <= 0) return
                while (stack.size > index) stack.removeAt(stack.lastIndex)
            }

            var i = 0
            val n = html.length
            while (i < n) {
                val lt = html.indexOf('<', i)
                if (lt < 0) {
                    current().appendText(ArticleHtmlSanitizer.decodeEntities(html.substring(i)))
                    break
                }
                if (lt > i) {
                    current().appendText(ArticleHtmlSanitizer.decodeEntities(html.substring(i, lt)))
                }
                if (lt + 1 >= n) {
                    current().appendText("<")
                    break
                }
                when (val next = html[lt + 1]) {
                    '!' -> {
                        // Comments and declarations carry no content.
                        i = if (html.startsWith("<!--", lt)) {
                            val end = html.indexOf("-->", lt + 4)
                            if (end < 0) n else end + 3
                        } else {
                            val end = findTagEnd(html, lt + 2)
                            if (end < 0) n else end + 1
                        }
                    }
                    '?' -> {
                        val end = html.indexOf('>', lt + 2)
                        i = if (end < 0) n else end + 1
                    }
                    '/' -> {
                        val end = html.indexOf('>', lt + 2)
                        if (end < 0) break
                        val name = tagNameAt(html, lt + 2, end)
                        i = end + 1
                        if (name.isNotEmpty() && name !in VOID_TAGS) closeThrough(name)
                    }
                    else -> {
                        if (!next.isLetter()) {
                            // A literal '<' in text, not markup.
                            current().appendText("<")
                            i = lt + 1
                            continue
                        }
                        val tagEnd = findTagEnd(html, lt + 1)
                        if (tagEnd < 0) break
                        val rawTag = html.substring(lt + 1, tagEnd)
                        val selfClosing = rawTag.trimEnd().endsWith("/")
                        val name = tagNameAt(rawTag, 0, rawTag.length)
                        val attrs = parseAttributes(rawTag, name.length)
                        i = tagEnd + 1
                        if (name.isEmpty()) continue

                        closeImpliedFor(name)
                        val node = HtmlNode(name, attrs)
                        current().appendChild(node)
                        when {
                            selfClosing || name in VOID_TAGS -> Unit
                            name in RAW_TEXT_TAGS -> {
                                val closeStart = indexOfCloseTag(html, name, i)
                                if (closeStart < 0) {
                                    node.appendText(
                                        if (name == "script" || name == "style") html.substring(i)
                                        else ArticleHtmlSanitizer.decodeEntities(html.substring(i)),
                                    )
                                    i = n
                                } else {
                                    val raw = html.substring(i, closeStart)
                                    node.appendText(
                                        if (name == "script" || name == "style") raw
                                        else ArticleHtmlSanitizer.decodeEntities(raw),
                                    )
                                    val gt = html.indexOf('>', closeStart)
                                    i = if (gt < 0) n else gt + 1
                                }
                            }
                            else -> stack += node
                        }
                    }
                }
            }
            return root
        }

        private fun indexOfCloseTag(html: String, tag: String, from: Int): Int {
            val needle = "</$tag"
            var index = html.indexOf(needle, from, ignoreCase = true)
            while (index >= 0) {
                val after = index + needle.length
                if (after >= html.length || !html[after].isLetterOrDigit()) return index
                index = html.indexOf(needle, index + 1, ignoreCase = true)
            }
            return -1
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
            return text.substring(from, i).substringAfter(':').lowercase()
        }

        private fun parseAttributes(rawTag: String, nameEnd: Int): MutableMap<String, String> {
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
                    attrs[name] = ArticleHtmlSanitizer.decodeEntities(value)
                }
            }
            return attrs
        }
    }
}

/** Mercury `normalizeSpaces`: runs of 2+ whitespace collapse to one space. */
internal fun normalizeSpaces(text: String): String =
    Regex("""\s{2,}""").replace(text, " ").trim()

/** Mercury `textLength`: trimmed text with runs of whitespace collapsed. */
internal fun normalizedTextLength(text: String): Int =
    text.trim().replace(Regex("""\s+"""), " ").length
