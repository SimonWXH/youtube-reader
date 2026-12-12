package com.simon.youtubereader.data

import org.json.JSONObject
import java.net.URI
import java.util.IdentityHashMap
import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt

/**
 * The result of locally extracting one article page: the Mercury result
 * shape (report sections 1 and 3.3) with the fields the render base knows
 * how to persist. [content] is sanitised fragment HTML with absolute URLs;
 * the feed record it came from is never part of this value and never
 * mutated (report section 6).
 */
data class ExtractedArticle(
    val title: String = "",
    val author: String = "",
    val datePublished: String = "",
    val siteName: String = "",
    val url: String = "",
    val content: String = "",
    val leadImageUrl: String = "",
    val excerpt: String = "",
    val dek: String = "",
    val wordCount: Int = 0,
    val direction: String = "ltr",
    val extractorName: String = MercuryExtractor.EXTRACTOR_NAME,
    val extractorVersion: String = MercuryExtractor.VERSION.toString(),
)

/**
 * Local, generic reimplementation of the Postlight Mercury Parser scoring
 * and cleaning pipeline (report section 3), with no site-specific
 * extractors and no network access. Numeric thresholds, tag weights and
 * the cleaning order reproduce `src/resource/utils/dom/...`,
 * `src/extractors/generic/content/scoring/...` and `src/cleaners/content.js`
 * as quoted in the report; where Mercury's code carries a known bug
 * (score-length always called with the `p` default, `addScore` ignoring
 * its `weightNodes` argument) the report's description of the intended
 * behaviour wins and the deviation is noted inline.
 *
 * One deliberate deviation from Mercury: lazy-image conversion skips
 * images inside `<picture>` (report 4.1 - the NetNewsWire attribute
 * inserter does the same, because the web view may not load a rewritten
 * `src` over a `<source>`).
 */
object MercuryExtractor {

    const val EXTRACTOR_NAME = "mercury-local"
    const val VERSION = 1

    /** Mercury `node-is-sufficient`: trimmed text must reach 100 chars. */
    internal const val SUFFICIENT_TEXT_LENGTH = 100

    fun extract(html: String, url: String): ExtractedArticle {
        if (html.isBlank()) return ExtractedArticle(url = url.trim())

        // Metadata comes from the resource-cleaned document, before scoring
        // mutates the tree. Each graded attempt re-parses, as Mercury does.
        val metaDoc = HtmlNode.parse(html)
        prepareResource(metaDoc)
        val baseHref = findBaseHref(metaDoc)
        val base = baseHref.ifBlank { url.trim() }
        val title = extractTitle(metaDoc)
        val author = extractAuthor(metaDoc)
        val datePublished = extractDatePublished(metaDoc, url)
        val siteName = metaContent(metaDoc, listOf("og:site_name")).ifBlank { hostOf(url) }

        // Graded fallback (generic/content/extractor.js): on each retry one
        // more option is disabled, in declaration order.
        val optionOrder = listOf("stripUnlikelyCandidates", "weightNodes", "cleanConditionally")
        val disabled = HashSet<String>()
        var contentHtml = ""
        var contentNode: HtmlNode? = null
        while (true) {
            val doc = HtmlNode.parse(html)
            prepareResource(doc)
            val (candidate, scores) = extractBestNode(
                doc,
                stripUnlikely = "stripUnlikelyCandidates" !in disabled,
                weightNodes = "weightNodes" !in disabled,
            )
            val cleaned = cleanContent(
                candidate = candidate,
                cleanConditionally = "cleanConditionally" !in disabled,
                title = title,
                url = url,
                base = base,
                scores = scores,
            )
            contentNode = cleaned
            contentHtml = serialiseNode(cleaned)
            if (cleaned.textContent().trim().length >= SUFFICIENT_TEXT_LENGTH) break
            val next = optionOrder.firstOrNull { it !in disabled } ?: break
            disabled += next
        }

        val contentText = contentNode?.textContent().orEmpty()
        val leadImageUrl = extractLeadImageUrl(metaDoc, contentHtml, base)
        val excerpt = extractExcerpt(metaDoc, contentText)
        val dek = extractDek(metaDoc, excerpt)
        return ExtractedArticle(
            title = title,
            author = author,
            datePublished = datePublished,
            siteName = siteName,
            url = url.trim(),
            content = contentHtml,
            leadImageUrl = leadImageUrl,
            excerpt = excerpt,
            dek = dek,
            wordCount = contentText.split(Regex("""\s+""")).count { it.isNotEmpty() },
            direction = extractDirection(metaDoc, contentText),
        )
    }

    // ------------------------------------------------------------------
    // Resource preparation (Mercury src/resource): drop script/style/form
    // and comments (comments never enter the tree), normalise lazy images.
    // ------------------------------------------------------------------

    private fun prepareResource(doc: HtmlNode) {
        for (tag in listOf("script", "style", "form")) {
            doc.findAll(tag).forEach { it.detach() }
        }
        convertLazyLoadedImages(doc)
    }

    internal fun convertLazyLoadedImages(doc: HtmlNode) {
        for (img in doc.findAll("img")) {
            // Report 4.1: the NetNewsWire inserter skips <picture> images;
            // rewriting their src would fight the <source> the web view
            // actually loads.
            if (img.ancestors().any { it.tag == "picture" }) continue
            val snapshot = img.attrs.entries.toList()
            for ((attr, value) in snapshot) {
                val isLink = IS_LINK_REGEX.containsMatchIn(value)
                when {
                    attr != "srcset" && isLink && IS_SRCSET_REGEX.containsMatchIn(value) ->
                        img.attrs["srcset"] = value
                    attr != "src" && attr != "srcset" && isLink && IS_IMAGE_REGEX.containsMatchIn(value) ->
                        img.attrs["src"] = extractSrcFromJson(value) ?: value
                    else -> Unit
                }
            }
        }
    }

    private fun extractSrcFromJson(value: String): String? {
        if (!value.trimStart().startsWith("{")) return null
        return try {
            val parsed = JSONObject(value)
            if (parsed.has("src") && parsed.opt("src") is String) parsed.optString("src") else null
        } catch (_: Exception) {
            null
        }
    }

    // ------------------------------------------------------------------
    // Candidate selection (report 3.1)
    // ------------------------------------------------------------------

    private fun extractBestNode(
        doc: HtmlNode,
        stripUnlikely: Boolean,
        weightNodes: Boolean,
    ): Pair<HtmlNode, MutableMap<HtmlNode, Double>> {
        if (stripUnlikely) stripUnlikelyCandidates(doc)
        convertToParagraphs(doc)
        val scores = IdentityHashMap<HtmlNode, Double>()
        MercuryScoring.scoreContent(doc, weightNodes, scores)
        return MercuryScoring.findTopCandidate(doc, scores) to scores
    }

    internal fun stripUnlikelyCandidates(doc: HtmlNode) {
        for (node in doc.descendants()) {
            if (node.tag == "a") continue
            val classes = node.attrs["class"]
            val id = node.attrs["id"]
            if (id.isNullOrEmpty() && classes.isNullOrEmpty()) continue
            val classAndId = "${classes.orEmpty()} ${id.orEmpty()}"
            if (CANDIDATES_WHITELIST_REGEX.containsMatchIn(classAndId)) continue
            if (CANDIDATES_BLACKLIST_REGEX.containsMatchIn(classAndId)) node.detach()
        }
    }

    internal fun convertToParagraphs(doc: HtmlNode) {
        brsToPs(doc)
        for (div in doc.findAll("div")) {
            val convertible = div.elementChildren().none { it.tag in DIV_TO_P_BLOCK_TAGS }
            if (convertible) div.tag = "p"
        }
        for (span in doc.findAll("span")) {
            val insideParagraphContext = span.ancestors().any { it.tag in setOf("p", "div", "li", "figcaption") }
            if (!insideParagraphContext) span.tag = "p"
        }
    }

    private fun brsToPs(doc: HtmlNode) {
        var collapsing = false
        for (br in doc.findAll("br")) {
            val parent = br.parent ?: continue
            val next = br.nextElementSibling()
            if (next?.tag == "br") {
                collapsing = true
                br.detach()
            } else if (collapsing) {
                collapsing = false
                paragraphizeBr(br, parent)
            }
        }
    }

    /** Mercury `paragraphize(br=true)`: following inline siblings become a paragraph. */
    private fun paragraphizeBr(br: HtmlNode, parent: HtmlNode) {
        val p = HtmlNode("p")
        val brIndex = parent.children.indexOf(br)
        if (brIndex < 0) return
        var index = brIndex + 1
        while (index < parent.children.size) {
            val sibling = parent.children[index]
            if (sibling is HtmlNode && sibling.tag in BLOCK_LEVEL_TAGS) break
            parent.children.removeAt(index)
            when (sibling) {
                is HtmlNode -> {
                    sibling.parent = p
                    p.children += sibling
                }
                is String -> p.children += sibling
            }
        }
        p.parent = parent
        val at = parent.children.indexOf(br)
        parent.children[at] = p
    }

    // ------------------------------------------------------------------
    // Cleaning (report 3.2, cleaners/content.js order)
    // ------------------------------------------------------------------

    internal fun cleanContent(
        candidate: HtmlNode,
        cleanConditionally: Boolean,
        title: String,
        url: String,
        base: String,
        scores: Map<HtmlNode, Double> = emptyMap(),
    ): HtmlNode {
        // 1. Rewrite top-level html/body to div.
        if (candidate.tag == "html" || candidate.tag == "body") candidate.tag = "div"

        // 2. Drop small/spacer images (clean-images.js).
        MenuClean.cleanImages(candidate)

        // 3. Make links absolute; <base href> already won via [base].
        makeLinksAbsolute(candidate, base)
        convertYouTubeLinksToEmbeds(candidate)

        // 4. Mark keep-list embeds (youtube/vimeo/reddit/same-host iframes).
        markToKeep(candidate, url)

        // 5. Strip junk tags unless marked keep.
        stripJunkTags(candidate)

        // 6. Normalise H1s: fewer than 3 are removed, 3+ become H2.
        val hOnes = selfAndDescendants(candidate).filter { it.tag == "h1" }
        if (hOnes.size < 3) {
            hOnes.forEach { it.detach() }
        } else {
            hOnes.forEach { it.tag = "h2" }
        }

        // 7. Clean headers (before first paragraph / equal to title / negative weight).
        cleanHeaders(candidate, title)

        // 8. Conditional cleanup only. Mercury explicitly abandoned removing
        //    all lists/tables here (cleaners/content.js) - cleanTags decides
        //    per node, and that rule is load-bearing (report 9).
        if (cleanConditionally) MenuClean.cleanTags(candidate, scores)

        // 9. Remove empty paragraphs (no image/iframe, blank text).
        for (p in selfAndDescendants(candidate).filter { it.tag == "p" }) {
            val hasMedia = p.descendants().any { it.tag == "img" || it.tag == "iframe" }
            if (!hasMedia && p.textContent().trim().isEmpty()) p.detach()
        }

        // 10. Attribute whitelist.
        cleanAttributes(candidate)
        return candidate
    }

    /** Replacement iframe built from a YouTube watch or short link, or null. */
    private fun embedFor(href: String): HtmlNode? {
        val src = ArticleHtmlSanitizer.privacyEnhancedEmbedUrl(href) ?: return null
        return HtmlNode("iframe").apply {
            attrs["src"] = src
            attrs["width"] = "560"
            attrs["height"] = "315"
            attrs["title"] = "YouTube video"
            attrs["loading"] = "lazy"
            attrs["allowfullscreen"] = ""
        }
    }

    /** Turns standalone YouTube links into privacy-enhanced embeds before junk cleaning. */
    internal fun convertYouTubeLinksToEmbeds(candidate: HtmlNode) {
        for (node in selfAndDescendants(candidate).filter { it.tag == "a" }) {
            val href = node.attrs["href"]?.trim().orEmpty()
            val embed = embedFor(href) ?: continue
            embed.attrs["class"] = KEEP_CLASS
            node.replaceWith(embed)
        }
    }

    internal fun makeLinksAbsolute(candidate: HtmlNode, base: String) {
        for (node in selfAndDescendants(candidate)) {
            for (attr in listOf("href", "src")) {
                val value = node.attrs[attr]
                if (!value.isNullOrEmpty()) node.attrs[attr] = absolutize(value, base)
            }
            node.attrs["srcset"]?.let { node.attrs["srcset"] = absolutizeSrcset(it, base) }
        }
    }

    /**
     * Resolves [ref] against [base]. Fragments stay fragments, absolute
     * URLs are untouched, protocol-relative URLs inherit the base scheme
     * (https when the base has none).
     */
    internal fun absolutize(ref: String, base: String): String {
        val trimmed = ref.trim()
        if (trimmed.isEmpty() || trimmed.startsWith("#")) return ref
        if (SCHEME_REGEX.containsMatchIn(trimmed)) return trimmed
        if (trimmed.startsWith("//")) {
            val scheme = SCHEME_REGEX.find(base.trim())?.groupValues?.get(1)?.lowercase()
            val inherited = if (scheme == "http" || scheme == "https") scheme else "https"
            return "$inherited:$trimmed"
        }
        return resolveAgainst(base.trim(), trimmed) ?: trimmed
    }

    internal fun absolutizeSrcset(srcset: String, base: String): String {
        val seen = LinkedHashSet<String>()
        for (candidate in srcset.split(',')) {
            val parts = candidate.trim().split(Regex("""\s+""")).filter { it.isNotEmpty() }
            if (parts.isEmpty()) continue
            val resolved = absolutize(parts[0], base)
            val descriptor = parts.getOrNull(1)?.takeIf { SRCSET_DESCRIPTOR_REGEX.matches(it) }
            seen += if (descriptor != null) "$resolved $descriptor" else resolved
        }
        return seen.joinToString(", ")
    }

    private fun resolveAgainst(base: String, ref: String): String? {
        val parsedRef = parseUri(ref) ?: return null
        val parsedBase = parseUri(base) ?: return null
        if (parsedBase.scheme.isNullOrEmpty()) return null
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
                        ch == '^' || ch == '`' || ch == '{' || ch == '}' || ch == '|' || ch == '[' || ch == ']'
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

    internal fun markToKeep(candidate: HtmlNode, url: String) {
        val prefixes = KEEP_IFRAME_PREFIXES.toMutableList()
        val parsed = parseUri(url.trim())
        val host = parsed?.host
        val scheme = parsed?.scheme
        if (host != null && !scheme.isNullOrEmpty()) {
            prefixes += "$scheme://$host"
        }
        for (node in selfAndDescendants(candidate).filter { it.tag == "iframe" }) {
            val src = node.attrs["src"].orEmpty().trim()
            if (src.isEmpty()) continue
            if (prefixes.any { src.startsWith(it) }) {
                val tokens = node.classTokens().toMutableList()
                if (KEEP_CLASS !in tokens) tokens += KEEP_CLASS
                node.attrs["class"] = tokens.joinToString(" ")
            }
        }
    }

    private fun stripJunkTags(candidate: HtmlNode) {
        for (node in selfAndDescendants(candidate)) {
            if (node.tag in STRIP_OUTPUT_TAGS && !node.hasClass(KEEP_CLASS)) node.detach()
        }
    }

    private fun cleanHeaders(candidate: HtmlNode, title: String) {
        var seenParagraph = false
        for (node in selfAndDescendants(candidate)) {
            when (node.tag) {
                "p" -> seenParagraph = true
                in HEADER_TAGS -> {
                    val isTitleMatch = title.isNotEmpty() && normalizeSpaces(node.textContent()) == title
                    if (!seenParagraph || isTitleMatch || MercuryScoring.getWeight(node) < 0) {
                        node.detach()
                    }
                }
                else -> Unit
            }
        }
    }

    internal fun cleanAttributes(candidate: HtmlNode) {
        for (node in selfAndDescendants(candidate)) {
            val kept = node.attrs.filterKeys { it.lowercase() in WHITELIST_ATTRS }
            node.attrs.clear()
            node.attrs.putAll(kept)
            node.attrs["class"]?.let { classes ->
                val tokens = classes.split(Regex("""\s+""")).filter { it.isNotEmpty() && it != KEEP_CLASS }
                if (tokens.isEmpty()) node.attrs.remove("class") else node.attrs["class"] = tokens.joinToString(" ")
            }
        }
    }

    internal fun selfAndDescendants(node: HtmlNode): List<HtmlNode> =
        listOf(node) + node.descendants()

    internal fun serialiseNode(node: HtmlNode): String =
        if (node.tag == "#document") {
            StringBuilder().also { node.serialiseChildrenInto(it) }.toString()
        } else {
            node.serialise()
        }

    // ------------------------------------------------------------------
    // Metadata (report 3.3)
    // ------------------------------------------------------------------

    private fun extractTitle(doc: HtmlNode): String {
        metaContent(doc, STRONG_TITLE_META_TAGS).takeIf { it.isNotBlank() }?.let { return cleanTitle(it, doc) }
        firstSelectorText(doc, STRONG_TITLE_SELECTORS).takeIf { it.isNotBlank() }?.let { return cleanTitle(it, doc) }
        metaContent(doc, WEAK_TITLE_META_TAGS).takeIf { it.isNotBlank() }?.let { return cleanTitle(it, doc) }
        firstSelectorText(doc, WEAK_TITLE_SELECTORS).takeIf { it.isNotBlank() }?.let { return cleanTitle(it, doc) }
        return ""
    }

    private fun cleanTitle(title: String, doc: HtmlNode): String {
        var cleaned = normalizeSpaces(title)
        if (cleaned.length > 150) {
            val hOnes = doc.findAll("h1")
            if (hOnes.size == 1) cleaned = normalizeSpaces(hOnes.first().textContent())
        }
        return cleaned
    }

    private fun extractAuthor(doc: HtmlNode): String {
        metaContent(doc, AUTHOR_META_TAGS).takeIf { it.length in 1 until AUTHOR_MAX_LENGTH }
            ?.let { return cleanAuthor(it) }
        firstSelectorText(doc, AUTHOR_SELECTORS).takeIf { it.length in 1 until AUTHOR_MAX_LENGTH }
            ?.let { return cleanAuthor(it) }
        for (selector in listOf("#byline", ".byline")) {
            val nodes = findBySelector(doc, selector)
            if (nodes.size == 1) {
                val text = nodes.first().textContent()
                if (Regex("""^[\n\s]*By""").containsMatchIn(text)) return cleanAuthor(text)
            }
        }
        return ""
    }

    private fun cleanAuthor(author: String): String =
        normalizeSpaces(Regex("""^\s*(posted\s+|written\s+)?by\s*:?\s*""", RegexOption.IGNORE_CASE).replace(author, ""))

    private fun extractDatePublished(doc: HtmlNode, url: String): String {
        metaContent(doc, DATE_META_TAGS).takeIf { it.isNotBlank() }
            ?.let { parseDateValue(it)?.let { iso -> return iso } }
        firstSelectorText(doc, DATE_SELECTORS).takeIf { it.isNotBlank() }
            ?.let { parseDateValue(it)?.let { iso -> return iso } }
        for (regex in DATE_URL_REGEXES) {
            val match = regex.find(url) ?: continue
            parseDateValue(match.groupValues[1])?.let { return it }
        }
        return ""
    }

    /**
     * Parses a candidate date string to ISO-8601 UTC, Mercury-style:
     * 13-digit millisecond and 10-digit second epochs convert directly;
     * anything else goes through the shared feed date parser, and invalid
     * dates return null.
     */
    internal fun parseDateValue(raw: String): String? {
        val trimmed = raw.trim()
        if (trimmed.isEmpty()) return null
        when {
            Regex("""^\d{13}$""").matches(trimmed) -> {
                val millis = trimmed.toLongOrNull() ?: return null
                return isoOf(millis)
            }
            Regex("""^\d{10}$""").matches(trimmed) -> {
                val seconds = trimmed.toLongOrNull() ?: return null
                return isoOf(seconds * 1000)
            }
            else -> Unit
        }
        // URL forms: 2024/03/09 and 2024/Mar/09.
        val slashConverted = Regex("""^(\d{4})/([A-Za-z]{3})/(\d{1,2})$""").matchEntire(trimmed)?.let { m ->
            val month = MONTH_ABBREVIATIONS[m.groupValues[2].lowercase()] ?: return@let null
            val mm = month.toString().padStart(2, '0')
            "${m.groupValues[1]}-$mm-${m.groupValues[3].padStart(2, '0')}"
        } ?: trimmed.replace('/', '-')
        val (iso, millis) = RssParser.parseDate(slashConverted)
        return if (iso.isNotBlank() && millis > 0L) iso else null
    }

    private fun isoOf(millis: Long): String? = try {
        val fmt = java.text.SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ss.SSS'Z'", java.util.Locale.US).apply {
            timeZone = java.util.TimeZone.getTimeZone("UTC")
        }
        RssParser.parseDate(fmt.format(java.util.Date(millis))).first.ifBlank { null }
    } catch (_: Exception) {
        null
    }

    private fun extractExcerpt(doc: HtmlNode, contentText: String): String {
        val meta = metaContent(doc, listOf("og:description", "twitter:description"))
        val source = meta.ifBlank { contentText.take(1000) }
        val cleaned = normalizeSpaces(source)
        if (cleaned.length <= EXCERPT_MAX_LENGTH) return cleaned
        return cleaned.take(EXCERPT_MAX_LENGTH - 1).trimEnd() + "…"
    }

    private fun extractDek(doc: HtmlNode, excerpt: String): String {
        val text = normalizeSpaces(firstSelectorText(doc, listOf(".entry-summary")))
        if (text.length !in 5..1000) return ""
        fun firstWords(s: String): String = s.split(Regex("""\s+""")).filter { it.isNotEmpty() }.take(10).joinToString(" ")
        if (excerpt.isNotEmpty() && firstWords(excerpt) == firstWords(text)) return ""
        if (Regex("""https?://""", RegexOption.IGNORE_CASE).containsMatchIn(text)) return ""
        return text
    }

    private fun extractDirection(doc: HtmlNode, contentText: String): String {
        val htmlDir = doc.first("html")?.attrs?.get("dir")?.trim()?.lowercase()
        if (htmlDir == "ltr" || htmlDir == "rtl") return htmlDir
        var rtl = 0
        var latin = 0
        for (ch in contentText) {
            when {
                ch in '\u0590'..'\u05FF' || ch in '\u0600'..'\u06FF' -> rtl++
                ch in 'a'..'z' || ch in 'A'..'Z' -> latin++
                else -> Unit
            }
        }
        return if (rtl > latin && rtl > 0) "rtl" else "ltr"
    }

    // ------------------------------------------------------------------
    // Lead image (report 3.3 + 4.1 srcset selection)
    // ------------------------------------------------------------------

    internal fun extractLeadImageUrl(doc: HtmlNode, contentHtml: String, base: String): String {
        val meta = metaContent(doc, LEAD_IMAGE_META_TAGS)
        if (meta.isNotBlank()) {
            cleanLeadImageUrl(absolutize(meta, base))?.let { return it }
        }
        val contentDoc = HtmlNode.parse(contentHtml)
        val imgs = contentDoc.findAll("img")
        val scoresBySrc = LinkedHashMap<String, Double>()
        val imgBySrc = HashMap<String, HtmlNode>()
        imgs.forEachIndexed { index, img ->
            val src = img.attrs["src"]?.trim().orEmpty()
            if (src.isEmpty()) return@forEachIndexed
            var score = scoreImageUrl(src)
            score += if (!img.attrs["alt"].isNullOrEmpty()) 5.0 else 0.0
            score += scoreByParents(img)
            score += scoreBySibling(img)
            score += scoreByDimensions(img, src)
            score += imgs.size / 2.0 - index
            scoresBySrc[src] = score
            imgBySrc[src] = img
        }
        val best = scoresBySrc.entries.maxByOrNull { it.value }
        if (best != null && best.value > 0 && cleanLeadImageUrl(best.key) != null) {
            val srcset = imgBySrc[best.key]?.attrs?.get("srcset")
            val picked = srcset?.let { pickSrcsetCandidate(it) }
            return cleanLeadImageUrl(picked ?: best.key) ?: best.key
        }
        for (link in doc.findAll("link")) {
            if (link.attrs["rel"]?.trim()?.lowercase() == "image_src") {
                val href = link.attrs["href"]?.trim().orEmpty()
                if (href.isNotEmpty()) {
                    cleanLeadImageUrl(absolutize(href, base))?.let { return it }
                }
            }
        }
        return ""
    }

    internal fun cleanLeadImageUrl(url: String): String? {
        val trimmed = url.trim()
        if (trimmed.isEmpty()) return null
        val uri = try {
            URI(trimmed)
        } catch (_: Exception) {
            return null
        }
        val scheme = uri.scheme?.lowercase()
        if (scheme != "http" && scheme != "https") return null
        if (uri.host.isNullOrEmpty()) return null
        return trimmed
    }

    internal fun scoreImageUrl(url: String): Double {
        var score = 0.0
        if (POSITIVE_LEAD_HINTS_REGEX.containsMatchIn(url)) score += 20
        if (NEGATIVE_LEAD_HINTS_REGEX.containsMatchIn(url)) score -= 20
        if (GIF_REGEX.containsMatchIn(url)) score -= 10
        if (JPG_REGEX.containsMatchIn(url)) score += 10
        return score
    }

    private fun scoreByParents(img: HtmlNode): Double {
        var score = 0.0
        if (img.ancestors().any { it.tag == "figure" }) score += 25
        val parent = img.parent
        val grandparent = parent?.parent
        for (node in listOfNotNull(parent, grandparent)) {
            val sig = "${node.attrs["class"] ?: ""} ${node.attrs["id"] ?: ""}"
            if (PHOTO_HINTS_REGEX.containsMatchIn(sig)) score += 15
        }
        return score
    }

    private fun scoreBySibling(img: HtmlNode): Double {
        var score = 0.0
        val sibling = img.nextElementSibling() ?: return 0.0
        if (sibling.tag == "figcaption") score += 25
        val sig = "${sibling.attrs["class"] ?: ""} ${sibling.attrs["id"] ?: ""}"
        if (PHOTO_HINTS_REGEX.containsMatchIn(sig)) score += 15
        return score
    }

    private fun scoreByDimensions(img: HtmlNode, src: String): Double {
        var score = 0.0
        val width = parseLeadingInt(img.attrs["width"])?.toDouble()
        val height = parseLeadingInt(img.attrs["height"])?.toDouble()
        if (width != null && width <= 50) score -= 50
        if (height != null && height <= 50) score -= 50
        if (width != null && height != null && !src.contains("sprite", ignoreCase = true)) {
            val area = width * height
            score += if (area < 5000) -100.0 else (area / 1000).roundToInt().toDouble()
        }
        return score
    }

    /**
     * NetNewsWire's srcset pick (report 4.1): the narrowest `w >= 1200`,
     * else the largest width; density-only sets pick the largest density,
     * with bare candidates counting as `1x`.
     */
    internal fun pickSrcsetCandidate(srcset: String): String? {
        data class Candidate(val url: String, val width: Int?, val density: Double)
        val candidates = ArrayList<Candidate>()
        for (part in srcset.split(',')) {
            val tokens = part.trim().split(Regex("""\s+""")).filter { it.isNotEmpty() }
            if (tokens.isEmpty()) continue
            val descriptor = tokens.getOrNull(1)
            val width = descriptor?.let { Regex("""^(\d+)w$""").matchEntire(it)?.groupValues?.get(1)?.toIntOrNull() }
            val density = descriptor?.let {
                Regex("""^([\d.]+)x$""").matchEntire(it)?.groupValues?.get(1)?.toDoubleOrNull()
            } ?: 1.0
            candidates += Candidate(tokens[0], width, density)
        }
        if (candidates.isEmpty()) return null
        val withWidth = candidates.filter { it.width != null }
        if (withWidth.isNotEmpty()) {
            val atLeastTarget = withWidth.filter { it.width!! >= LEAD_IMAGE_TARGET_WIDTH }
            val chosen = if (atLeastTarget.isNotEmpty()) {
                atLeastTarget.minByOrNull { it.width!! }!!
            } else {
                withWidth.maxByOrNull { it.width!! }!!
            }
            return chosen.url
        }
        return candidates.maxByOrNull { it.density }?.url
    }

    /** JS `parseInt` semantics: leading signed integer, else null. */
    internal fun parseLeadingInt(raw: String?): Int? {
        if (raw.isNullOrEmpty()) return null
        var index = 0
        while (index < raw.length && raw[index].isWhitespace()) index++
        var sign = 1
        if (index < raw.length && (raw[index] == '-' || raw[index] == '+')) {
            if (raw[index] == '-') sign = -1
            index++
        }
        val digits = StringBuilder()
        while (index < raw.length && raw[index].isDigit()) {
            digits.append(raw[index])
            index++
        }
        if (digits.isEmpty()) return null
        return sign * (digits.toString().toIntOrNull() ?: return null)
    }

    // ------------------------------------------------------------------
    // Shared helpers
    // ------------------------------------------------------------------

    internal fun findBaseHref(doc: HtmlNode): String =
        doc.findAll("base").mapNotNull { it.attrs["href"]?.trim() }.firstOrNull { it.isNotEmpty() } ?: ""

    internal fun metaContent(doc: HtmlNode, names: List<String>): String {
        val wanted = names.map { it.lowercase() }.toSet()
        for (want in wanted) {
            for (meta in doc.findAll("meta")) {
                val key = (meta.attrs["name"] ?: meta.attrs["property"])?.trim()?.lowercase()
                if (key == want.lowercase()) {
                    val content = meta.attrs["content"]?.trim().orEmpty()
                    if (content.isNotEmpty()) return content
                }
            }
        }
        return ""
    }

    internal fun hostOf(url: String): String =
        try {
            URI(url.trim()).host ?: ""
        } catch (_: Exception) {
            ""
        }

    internal fun firstSelectorText(doc: HtmlNode, selectors: List<String>): String {
        for (selector in selectors) {
            for (node in findBySelector(doc, selector)) {
                val text = normalizeSpaces(node.textContent())
                if (text.isNotEmpty()) return text
                val datetime = node.attrs["datetime"]?.trim().orEmpty()
                if (datetime.isNotEmpty()) return datetime
            }
        }
        return ""
    }

    internal fun findBySelector(doc: HtmlNode, selector: String): List<HtmlNode> {
        val parts = selector.trim().split(Regex("""\s+""")).filter { it.isNotEmpty() }
        if (parts.isEmpty()) return emptyList()
        return doc.descendants().filter { matchesSelectorParts(it, parts) }
    }

    internal fun matchesSelectorParts(node: HtmlNode, parts: List<String>): Boolean {
        if (!matchesSimplePart(node, parts.last())) return false
        var partIndex = parts.lastIndex - 1
        var ancestor = node.parent
        while (partIndex >= 0 && ancestor != null && ancestor.tag != "#document") {
            if (matchesSimplePart(ancestor, parts[partIndex])) partIndex--
            ancestor = ancestor.parent
        }
        return partIndex < 0
    }

    internal fun matchesSimplePart(node: HtmlNode, part: String): Boolean {
        val tagEnd = part.indexOfFirst { it == '#' || it == '.' || it == '[' }
        val tagPart = if (tagEnd < 0) part else part.substring(0, tagEnd)
        if (tagPart.isNotEmpty() && tagPart != "*" && !tagPart.equals(node.tag, ignoreCase = true)) return false
        var rest = if (tagEnd < 0) "" else part.substring(tagEnd)
        while (rest.isNotEmpty()) {
            when (rest[0]) {
                '#', '.' -> {
                    var end = 1
                    while (end < rest.length && (rest[end].isLetterOrDigit() || rest[end] == '_' || rest[end] == '-')) end++
                    val token = rest.substring(1, end)
                    val ok = if (rest[0] == '#') node.attrs["id"] == token else node.hasClass(token)
                    if (!ok) return false
                    rest = rest.substring(end)
                }
                '[' -> {
                    val close = rest.indexOf(']')
                    if (close < 0) return false
                    val inside = rest.substring(1, close).trim()
                    if (!matchAttrPart(node, inside)) return false
                    rest = rest.substring(close + 1)
                }
                else -> return false
            }
        }
        return true
    }

    private fun matchAttrPart(node: HtmlNode, inside: String): Boolean {
        val containsAt = inside.indexOf("*=")
        val equalsAt = inside.indexOf('=')
        return when {
            containsAt > 0 -> {
                val attr = inside.substring(0, containsAt).trim().lowercase()
                val value = inside.substring(containsAt + 2).trim().trim('"', '\'')
                node.attrs[attr]?.contains(value, ignoreCase = true) == true
            }
            equalsAt > 0 -> {
                val attr = inside.substring(0, equalsAt).trim().lowercase()
                val value = inside.substring(equalsAt + 1).trim().trim('"', '\'')
                node.attrs[attr]?.equals(value, ignoreCase = true) == true
            }
            else -> node.attrs.containsKey(inside.trim().lowercase())
        }
    }

    // ------------------------------------------------------------------
    // Constants (Mercury scoring/constants.js, utils/dom/constants.js)
    // ------------------------------------------------------------------

    internal const val KEEP_CLASS = "mercury-parser-keep"
    internal const val AUTHOR_MAX_LENGTH = 300
    internal const val EXCERPT_MAX_LENGTH = 200
    internal const val LEAD_IMAGE_TARGET_WIDTH = 1200

    private val STRIP_OUTPUT_TAGS = setOf(
        "title", "script", "noscript", "link", "style", "hr", "embed", "iframe", "object",
    )

    private val WHITELIST_ATTRS = setOf(
        "src", "srcset", "sizes", "type", "href", "class", "id", "alt", "xlink:href", "width", "height",
        "title", "loading", "allowfullscreen",
    )

    private val KEEP_IFRAME_PREFIXES = listOf(
        "https://www.youtube.com",
        "https://www.youtube-nocookie.com",
        "http://www.youtube.com",
        "https://m.youtube.com",
        "https://youtu.be",
        "https://player.vimeo",
        "http://player.vimeo",
        "https://www.redditmedia.com",
    )

    private const val SPACER_REGEX = "transparent|spacer|blank"

    private val HEADER_TAGS = setOf("h2", "h3", "h4", "h5", "h6")

    private val BLOCK_LEVEL_TAGS = setOf(
        "article", "aside", "blockquote", "body", "br", "button", "canvas", "caption",
        "col", "colgroup", "dd", "div", "dl", "dt", "embed", "fieldset", "figcaption",
        "figure", "footer", "form", "h1", "h2", "h3", "h4", "h5", "h6", "header",
        "hgroup", "hr", "li", "map", "object", "ol", "output", "p", "pre", "progress",
        "section", "table", "tbody", "textarea", "tfoot", "th", "thead", "tr", "ul", "video",
    )

    private val DIV_TO_P_BLOCK_TAGS = setOf("a", "blockquote", "dl", "div", "img", "p", "pre", "table")

    private val IS_LINK_REGEX = Regex("""https?://""", RegexOption.IGNORE_CASE)
    private val IS_IMAGE_REGEX = Regex(""".(png|gif|jpe?g)""", RegexOption.IGNORE_CASE)
    private val IS_SRCSET_REGEX = Regex(""".(png|gif|jpe?g)(\?\S+)?(\s*[\d.]+[wx])""", RegexOption.IGNORE_CASE)
    private val SCHEME_REGEX = Regex("""^([a-zA-Z][a-zA-Z0-9+.\-]*):""")
    private val SRCSET_DESCRIPTOR_REGEX = Regex("""^(\d+w|\d+(?:\.\d+)?x)$""")

    internal val SPACER_REGEX_OBJ: Regex = Regex(SPACER_REGEX, RegexOption.IGNORE_CASE)

    private val STRONG_TITLE_META_TAGS = listOf("tweetmeme-title", "dc.title", "rbtitle", "headline", "title")
    private val WEAK_TITLE_META_TAGS = listOf("og:title")
    private val STRONG_TITLE_SELECTORS = listOf(
        ".hentry .entry-title", "h1#articleHeader", "h1.articleHeader", "h1.article",
        ".instapaper_title", "#meebo-title",
    )
    private val WEAK_TITLE_SELECTORS = listOf(
        "article h1", "#entry-title", ".entry-title", "#entryTitle", "#entrytitle",
        ".entryTitle", ".entrytitle", "#articleTitle", ".articleTitle",
        "h1.title", "h2.article", "h1", "html head title", "title",
    )

    private val AUTHOR_META_TAGS = listOf(
        "byl", "clmst", "dc.author", "dcsext.author", "dc.creator", "rbauthors", "authors",
    )
    private val AUTHOR_SELECTORS = listOf(
        ".entry .entry-author", ".author.vcard .fn", ".author .vcard .fn",
        ".byline.vcard .fn", ".byline .vcard .fn", ".byline .by .author", ".byline .by",
        ".byline .author", ".post-author.vcard", ".post-author .vcard", "a[rel=author]",
        "#by_author", ".by_author", "#entryAuthor", ".entryAuthor",
        ".byline a[href*=author]", "#author .authorname", ".author .authorname",
        "#author", ".author", ".articleauthor", ".ArticleAuthor", ".byline",
    )

    private val DATE_META_TAGS = listOf(
        "article:published_time", "displaydate", "dc.date", "dc.date.issued", "rbpubdate",
        "publish_date", "pub_date", "pagedate", "pubdate", "revision_date", "doc_date",
        "date_created", "content_create_date", "lastmodified", "created", "date",
    )
    private val DATE_SELECTORS = listOf(
        ".hentry .dtstamp.published", ".hentry .published", ".hentry .dtstamp.updated",
        ".hentry .updated", ".single .published", ".meta .published", ".meta .postDate",
        ".entry-date", ".byline .date", ".postmetadata .date", ".article_datetime",
        ".date-header", ".story-date", ".dateStamp", "#story .datetime", ".dateline", ".pubdate",
    )
    private val DATE_URL_REGEXES = listOf(
        Regex("""/(20\d{2}/\d{2}/\d{2})/""", RegexOption.IGNORE_CASE),
        Regex("""(20\d{2}-[01]\d-[0-3]\d)""", RegexOption.IGNORE_CASE),
        Regex("""/(20\d{2}/(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)/[0-3]\d)/""", RegexOption.IGNORE_CASE),
    )
    private val MONTH_ABBREVIATIONS = mapOf(
        "jan" to 1, "feb" to 2, "mar" to 3, "apr" to 4, "may" to 5, "jun" to 6,
        "jul" to 7, "aug" to 8, "sep" to 9, "oct" to 10, "nov" to 11, "dec" to 12,
    )

    private val LEAD_IMAGE_META_TAGS = listOf("og:image", "twitter:image", "image_src")
    private val POSITIVE_LEAD_HINTS_REGEX = Regex(
        listOf("upload", "wp-content", "large", "photo", "wp-image").joinToString("|"),
        RegexOption.IGNORE_CASE,
    )
    private val NEGATIVE_LEAD_HINTS_REGEX = Regex(
        listOf(
            "spacer", "sprite", "blank", "throbber", "gradient", "tile", "bg", "background",
            "icon", "social", "header", "hdr", "advert", "spinner", "loader", "loading",
            "default", "rating", "share", "facebook", "twitter", "theme", "promo", "ads",
            "wp-includes",
        ).joinToString("|"),
        RegexOption.IGNORE_CASE,
    )
    private val GIF_REGEX = Regex("""\.gif(\?.*)?$""", RegexOption.IGNORE_CASE)
    private val JPG_REGEX = Regex("""\.jpe?g(\?.*)?$""", RegexOption.IGNORE_CASE)

    internal val PHOTO_HINTS_REGEX: Regex = Regex("figure|photo|image|caption", RegexOption.IGNORE_CASE)

    private val CANDIDATES_BLACKLIST_REGEX = Regex(
        listOf(
            "ad-break", "adbox", "advert", "addthis", "agegate", "aux", "blogger-labels",
            "combx", "comment", "conversation", "disqus", "entry-unrelated", "extra", "foot",
            "header", "hidden", "loader", "login", "menu", "meta", "nav", "outbrain", "pager",
            "pagination", "predicta", "presence_control_external", "popup", "printfriendly",
            "related", "remove", "remark", "rss", "share", "shoutbox", "sidebar", "sociable",
            "sponsor", "taboola", "tools",
        ).joinToString("|"),
        RegexOption.IGNORE_CASE,
    )
    private val CANDIDATES_WHITELIST_REGEX = Regex(
        listOf(
            "and", "article", "body", "blogindex", "column", "content", "entry-content-asset",
            "format", "hfeed", "hentry", "hatom", "main", "page", "posts", "shadow",
        ).joinToString("|"),
        RegexOption.IGNORE_CASE,
    )
}

/**
 * Image and conditional-tag cleaning (Mercury `clean-images.js` /
 * `clean-tags.js`), kept separate because the graded fallback's
 * `cleanConditionally` option gates only the second half.
 */
internal object MenuClean {

    fun cleanImages(candidate: HtmlNode) {
        for (img in MercuryExtractor.selfAndDescendants(candidate).filter { it.tag == "img" }) {
            val height = MercuryExtractor.parseLeadingInt(img.attrs["height"])
            val width = MercuryExtractor.parseLeadingInt(img.attrs["width"])
            val effectiveHeight = if (height == null || height == 0) 20 else height
            val effectiveWidth = if (width == null || width == 0) 20 else width
            if (effectiveHeight < 10 || effectiveWidth < 10) {
                img.detach()
                continue
            }
            // Mercury never specifies a height on images in the output, so
            // they scale against width without screwing up aspect ratio.
            if (height != null && height != 0) img.attrs.remove("height")
            val src = img.attrs["src"].orEmpty()
            if (MercuryExtractor.SPACER_REGEX_OBJ.containsMatchIn(src)) img.detach()
        }
    }

    fun cleanTags(article: HtmlNode, scores: Map<HtmlNode, Double> = emptyMap()) {
        val localScores = IdentityHashMap<HtmlNode, Double>()
        localScores.putAll(scores)
        for (node in MercuryExtractor.selfAndDescendants(article)) {
            if (node.tag !in CLEAN_CONDITIONALLY_TAGS) continue
            if (!isAttachedTo(node, article)) continue
            if (node.hasClass(MercuryExtractor.KEEP_CLASS)) continue
            if (node.descendants().any { it.hasClass(MercuryExtractor.KEEP_CLASS) }) continue
            val weight = MercuryScoring.getScore(localScores, node)
                ?: (MercuryScoring.scoreNode(node) + MercuryScoring.getWeight(node)).also { localScores[node] = it }
            if (weight < 0) {
                node.detach()
            } else {
                removeUnlessContent(node, weight)
            }
        }
    }

    private fun isAttachedTo(node: HtmlNode, root: HtmlNode): Boolean {
        var cursor: HtmlNode? = node
        while (cursor != null) {
            if (cursor === root) return true
            cursor = cursor.parent
        }
        return false
    }

    private fun removeUnlessContent(node: HtmlNode, weight: Double) {
        if (node.hasClass("entry-content-asset")) return
        val content = normalizeSpaces(node.textContent())
        if (MercuryScoring.scoreCommas(content) >= 10) return

        val descendants = node.descendants()
        val pCount = descendants.count { it.tag == "p" }
        val inputCount = descendants.count { it.tag == "input" }
        if (inputCount > pCount / 3.0) {
            node.detach()
            return
        }
        val contentLength = content.length
        val imgCount = descendants.count { it.tag == "img" }
        if (contentLength < 25 && imgCount == 0) {
            node.detach()
            return
        }
        val density = MercuryScoring.linkDensity(node)
        if (weight < 25 && density > 0.2 && contentLength > 75) {
            node.detach()
            return
        }
        if (weight >= 25 && density > 0.5) {
            val isList = node.tag == "ol" || node.tag == "ul"
            if (isList) {
                val previous = node.previousElementSibling()
                if (previous != null && normalizeSpaces(previous.textContent()).lastOrNull() == ':') {
                    return
                }
            }
            node.detach()
            return
        }
        val scriptCount = descendants.count { it.tag == "script" }
        if (scriptCount > 0 && contentLength < 150) node.detach()
    }

    private val CLEAN_CONDITIONALLY_TAGS = setOf("ul", "ol", "table", "div", "button", "form")
}

/**
 * Mercury paragraph/node scoring (report 3.1). Scores live in an identity
 * map keyed by node, mirroring Mercury's `score` attribute without
 * serialising it into the output.
 */
internal object MercuryScoring {

    fun scoreCommas(text: String): Int = text.count { it == ',' }

    /**
     * Mercury `score-length.js`. The report describes the tag-aware form,
     * so `p`/`pre` use the `-2` curve and everything else `-1.25`, capped
     * at 3 (Mercury's own call site passes the `p` default for every tag).
     */
    fun scoreLength(textLength: Int, tagName: String = "p"): Double {
        val chunks = textLength / 50.0
        if (chunks <= 0) return 0.0
        val bonus = if (tagName.equals("p", ignoreCase = true) || tagName.equals("pre", ignoreCase = true)) {
            chunks - 2
        } else {
            chunks - 1.25
        }
        return min(max(bonus, 0.0), 3.0)
    }

    /**
     * Mercury `score-paragraph.js`: under 25 trimmed characters scores 0;
     * otherwise 1 plus one per comma plus the length bonus, minus 1 when
     * the paragraph ends with a colon.
     */
    fun scoreParagraph(node: HtmlNode): Double {
        val text = node.textContent().trim()
        if (text.length < 25) return 0.0
        var score = 1.0 + scoreCommas(text) + scoreLength(text.length, node.tag)
        if (text.lastOrNull() == ':') score -= 1
        return score
    }

    /** Mercury `score-node.js` tag weights. */
    fun scoreNode(node: HtmlNode): Double = when (node.tag) {
        "p", "li", "span", "pre" -> scoreParagraph(node)
        "div" -> 5.0
        "td", "blockquote", "ol", "ul", "dl" -> 3.0
        "address", "form" -> -3.0
        "th" -> -5.0
        else -> 0.0
    }

    /** Mercury `get-weight.js`: id/class hints, photo hint, asset hint. */
    fun getWeight(node: HtmlNode): Double {
        var score = 0.0
        val id = node.attrs["id"]
        if (!id.isNullOrEmpty()) {
            if (POSITIVE_SCORE_REGEX.containsMatchIn(id)) score += 25
            if (NEGATIVE_SCORE_REGEX.containsMatchIn(id)) score -= 25
        }
        val classes = node.attrs["class"]
        if (!classes.isNullOrEmpty()) {
            if (score == 0.0) {
                if (POSITIVE_SCORE_REGEX.containsMatchIn(classes)) score += 25
                if (NEGATIVE_SCORE_REGEX.containsMatchIn(classes)) score -= 25
            }
            if (PHOTO_HINTS_REGEX.containsMatchIn(classes)) score += 10
            if (READABILITY_ASSET_REGEX.containsMatchIn(classes)) score += 25
        }
        return score
    }

    fun getScore(scores: Map<HtmlNode, Double>, node: HtmlNode): Double? =
        scores[node]?.takeIf { it != 0.0 }

    fun scoreContent(doc: HtmlNode, weightNodes: Boolean, scores: MutableMap<HtmlNode, Double>) {
        for ((parentSelector, childSelector) in HNEWS_SELECTORS) {
            for (child in MercuryExtractor.findBySelector(doc, childSelector)) {
                val parent = child.ancestors().firstOrNull {
                    MercuryExtractor.matchesSimplePart(it, parentSelector) &&
                        MercuryExtractor.matchesSelectorParts(it, parentSelector.split(" "))
                } ?: continue
                addScore(parent, 80.0, scores)
            }
        }
        scorePs(doc, weightNodes, scores)
        scorePs(doc, weightNodes, scores)
    }

    private fun scorePs(doc: HtmlNode, weightNodes: Boolean, scores: MutableMap<HtmlNode, Double>) {
        val paragraphs = doc.descendants().filter { (it.tag == "p" || it.tag == "pre") && it !in scores }
        for (node in paragraphs) {
            val nodeScore = getOrInitScore(node, weightNodes, scores)
            scores[node] = nodeScore
            val rawScore = scoreNode(node)
            node.parent?.let { addScoreToParent(it, rawScore, scores) }
            node.parent?.parent?.let { addScoreToParent(it, rawScore / 2, scores) }
        }
    }

    private fun addScoreToParent(node: HtmlNode, amount: Double, scores: MutableMap<HtmlNode, Double>) {
        if (node.tag == "span") node.tag = "div"
        addScore(node, amount, scores)
    }

    private fun addScore(node: HtmlNode, amount: Double, scores: MutableMap<HtmlNode, Double>) {
        if (node.tag == "span") node.tag = "div"
        // Mirror Mercury: addScore initialises with weighting on.
        val current = getOrInitScore(node, true, scores)
        scores[node] = current + amount
    }

    private fun getOrInitScore(node: HtmlNode, weightNodes: Boolean, scores: MutableMap<HtmlNode, Double>): Double {
        getScore(scores, node)?.let { return it }
        var score = scoreNode(node)
        if (weightNodes) score += getWeight(node)
        scores[node] = score
        return score
    }

    fun findTopCandidate(doc: HtmlNode, scores: Map<HtmlNode, Double>): HtmlNode {
        var candidate: HtmlNode? = null
        var topScore = 0.0
        for (node in doc.descendants()) {
            if (node.tag in NON_TOP_CANDIDATE_TAGS) continue
            val score = getScore(scores, node) ?: continue
            if (score > topScore) {
                topScore = score
                candidate = node
            }
        }
        if (candidate == null) {
            return doc.first("body") ?: doc.descendants().firstOrNull() ?: doc
        }
        return mergeSiblings(candidate, topScore, scores)
    }

    fun mergeSiblings(candidate: HtmlNode, topScore: Double, scores: Map<HtmlNode, Double>): HtmlNode {
        val parent = candidate.parent ?: return candidate
        val siblingScoreThreshold = max(10.0, topScore * 0.25)
        val wrapping = HtmlNode("div")
        var appendedCount = 0
        var onlyCandidate = true
        for (sibling in parent.elementChildren().toList()) {
            if (sibling.tag in NON_TOP_CANDIDATE_TAGS) continue
            val siblingScore = getScore(scores, sibling) ?: continue
            if (sibling === candidate) {
                wrapping.appendChild(sibling)
                appendedCount++
            } else {
                var contentBonus = 0.0
                val density = linkDensity(sibling)
                if (density < 0.05) contentBonus += 20
                if (density >= 0.5) contentBonus -= 20
                if (sibling.attrs["class"] == candidate.attrs["class"]) contentBonus += topScore * 0.2
                val newScore = siblingScore + contentBonus
                val append = when {
                    newScore >= siblingScoreThreshold -> true
                    sibling.tag == "p" -> {
                        val length = normalizedTextLength(sibling.textContent())
                        (length > 80 && density < 0.25) ||
                            (length <= 80 && density == 0.0 && hasSentenceEnd(sibling.textContent()))
                    }
                    else -> false
                }
                if (append) {
                    wrapping.appendChild(sibling)
                    appendedCount++
                    onlyCandidate = false
                }
            }
        }
        if (appendedCount == 1 && onlyCandidate) return candidate
        return if (appendedCount == 0) candidate else wrapping
    }

    fun hasSentenceEnd(text: String): Boolean = Regex(""".( |$)""").containsMatchIn(text)

    fun linkDensity(node: HtmlNode): Double {
        val total = normalizedTextLength(node.textContent())
        val linkText = node.descendants().filter { it.tag == "a" }.joinToString("") { it.textContent() }
        val linkLength = normalizedTextLength(linkText)
        return when {
            total > 0 -> linkLength.toDouble() / total
            linkLength > 0 -> 1.0
            else -> 0.0
        }
    }

    private val PHOTO_HINTS_REGEX = MercuryExtractor.PHOTO_HINTS_REGEX
    private val READABILITY_ASSET_REGEX = Regex("entry-content-asset", RegexOption.IGNORE_CASE)
    private val POSITIVE_SCORE_REGEX = Regex(
        listOf(
            "article", "articlecontent", "instapaper_body", "blog", "body", "content",
            "entry-content-asset", "entry", "hentry", "main", "Normal", "page", "pagination",
            "permalink", "post", "story", "text", "[-_]copy", "\\Bcopy",
        ).joinToString("|"),
        RegexOption.IGNORE_CASE,
    )
    private val NEGATIVE_SCORE_REGEX = Regex(
        listOf(
            "adbox", "advert", "author", "bio", "bookmark", "bottom", "byline", "clear", "com-",
            "combx", "comment", "comment\\B", "contact", "copy", "credit", "crumb", "date", "deck",
            "excerpt", "featured", "foot", "footer", "footnote", "graf", "head", "info", "infotext",
            "instapaper_ignore", "jump", "linebreak", "link", "masthead", "media", "meta", "modal",
            "outbrain", "promo", "pr_", "related", "respond", "roundcontent", "scroll", "secondary",
            "share", "shopping", "shoutbox", "side", "sidebar", "sponsor", "stamp", "sub", "summary",
            "tags", "tools", "widget",
        ).joinToString("|"),
        RegexOption.IGNORE_CASE,
    )

    private val NON_TOP_CANDIDATE_TAGS = setOf(
        "br", "b", "i", "label", "hr", "area", "base", "basefont", "input", "img", "link", "meta",
    )

    private val HNEWS_SELECTORS = listOf(
        ".hentry" to ".entry-content",
        "entry" to ".entry-content",
        ".entry" to ".entry_content",
        ".post" to ".postbody",
        ".post" to ".post_body",
        ".post" to ".post-body",
    )
}
