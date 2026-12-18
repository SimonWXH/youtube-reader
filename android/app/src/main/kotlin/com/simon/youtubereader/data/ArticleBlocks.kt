package com.simon.youtubereader.data

/**
 * Display modes for article body translation, matching macOS `aiTranslationMode`.
 */
enum class TranslationDisplayMode {
    ORIGINAL,
    BILINGUAL,
    TRANSLATED_ONLY,
}

/**
 * Parses sanitized article HTML into translatable prose blocks (paragraphs,
 * headings, blockquotes, list items) and injects bilingual or translation-only
 * output without touching code blocks, images, tables, or embeds.
 */
object ArticleBlocks {
    private val LEAF_TRANSLATABLE = setOf("p", "h1", "h2", "h3", "h4", "h5", "h6", "li")
    private val CONTAINER_TAGS = setOf(
        "div", "section", "article", "header", "footer", "main", "ul", "ol", "dl", "details",
    )
    private val BLOCK_CHILDREN = setOf(
        "p", "h1", "h2", "h3", "h4", "h5", "h6", "ul", "ol", "li", "blockquote", "pre", "table", "div",
    )
    private val WHITESPACE = Regex("""\s+""")

    fun extractTranslatableTexts(sanitizedHtml: String): List<String> {
        if (sanitizedHtml.isBlank()) return emptyList()
        val root = HtmlNode.parse(sanitizedHtml)
        val out = ArrayList<String>()
        collect(root, out)
        return out
    }

    fun plainTextForSummary(sanitizedHtml: String): String =
        extractTranslatableTexts(sanitizedHtml).joinToString("\n\n")

    fun render(
        sanitizedHtml: String,
        mode: TranslationDisplayMode,
        translations: Map<String, String>,
    ): String {
        if (sanitizedHtml.isBlank() || mode == TranslationDisplayMode.ORIGINAL || translations.isEmpty()) {
            return sanitizedHtml
        }
        val root = HtmlNode.parse(sanitizedHtml)
        val out = StringBuilder(sanitizedHtml.length + 256)
        for (child in root.children) {
            renderChild(child, mode, translations, out)
        }
        return out.toString()
    }

    private fun collect(node: HtmlNode, out: MutableList<String>) {
        for (child in node.children) {
            if (child !is HtmlNode) continue
            when {
                isOpaqueBlock(child) -> Unit
                isTranslatableBlock(child) -> {
                    val text = normalizedText(child)
                    if (text.isNotEmpty()) out += text
                }
                child.tag in CONTAINER_TAGS || child.tag == "blockquote" -> collect(child, out)
            }
        }
    }

    private fun renderChild(
        child: Any,
        mode: TranslationDisplayMode,
        translations: Map<String, String>,
        out: StringBuilder,
    ) {
        when (child) {
            is String -> out.append(ArticleHtmlSanitizer.escapeText(child))
            is HtmlNode -> {
                when {
                    isOpaqueBlock(child) -> out.append(child.serialise())
                    isTranslatableBlock(child) -> {
                        val key = normalizedText(child)
                        val translated = if (key.isNotEmpty()) translations[key]?.trim().orEmpty() else ""
                        if (translated.isEmpty() || translated == key) {
                            out.append(child.serialise())
                        } else if (mode == TranslationDisplayMode.TRANSLATED_ONLY) {
                            emitTranslatedTag(child.tag, translated, out)
                        } else {
                            out.append(child.serialise())
                            out.append("""<div class="ai-translation" lang="zh-CN"><p>""")
                            out.append(ArticleHtmlSanitizer.escapeText(translated))
                            out.append("</p></div>")
                        }
                    }
                    child.tag in CONTAINER_TAGS || child.tag == "blockquote" -> {
                        out.append('<').append(child.tag)
                        for ((k, v) in child.attrs) {
                            out.append(' ').append(k).append("=\"")
                                .append(ArticleHtmlSanitizer.escapeAttr(v)).append('"')
                        }
                        out.append('>')
                        for (grand in child.children) {
                            renderChild(grand, mode, translations, out)
                        }
                        out.append("</").append(child.tag).append('>')
                    }
                    else -> out.append(child.serialise())
                }
            }
        }
    }

    private fun emitTranslatedTag(tag: String, translated: String, out: StringBuilder) {
        val safeTag = if (tag in LEAF_TRANSLATABLE || tag == "blockquote") tag else "p"
        out.append('<').append(safeTag).append(""" class="ai-translation-only" lang="zh-CN">""")
        out.append(ArticleHtmlSanitizer.escapeText(translated))
        out.append("</").append(safeTag).append('>')
    }

    private fun isOpaqueBlock(node: HtmlNode): Boolean {
        if (node.tag == "pre" || node.tag == "table" || node.tag == "figure") return true
        val cls = node.classTokens()
        return "table-scroll" in cls || "embed-wrap" in cls
    }

    private fun isTranslatableBlock(node: HtmlNode): Boolean {
        if (node.tag in LEAF_TRANSLATABLE) return true
        if (node.tag == "blockquote") {
            return node.elementChildren().none { it.tag in BLOCK_CHILDREN }
        }
        return false
    }

    private fun normalizedText(node: HtmlNode): String =
        WHITESPACE.replace(node.textContent(), " ").trim()
}
