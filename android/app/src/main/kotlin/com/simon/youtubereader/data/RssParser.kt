package com.simon.youtubereader.data

import org.w3c.dom.Element
import org.w3c.dom.Node
import org.xml.sax.InputSource
import java.io.StringReader
import java.net.URI
import java.nio.charset.Charset
import java.text.ParseException
import java.text.SimpleDateFormat
import java.util.Locale
import java.util.TimeZone
import javax.xml.parsers.DocumentBuilderFactory

open class RssParseException(message: String, cause: Throwable? = null) : Exception(message, cause)

class RssUnsupportedFormatException(message: String) : RssParseException(message)

data class ParsedArticle(
    val id: String,
    val feedId: String,
    val sourceTitle: String,
    val title: String,
    val link: String,
    val author: String,
    val publishedAt: String,
    val publishedAtMillis: Long,
    val summary: String,
    val heroImageUrl: String,
    val contentHtml: String = "",
)

data class ParsedFeed(
    val title: String,
    val articles: List<ParsedArticle>,
    val siteUrl: String = "",
)

/**
 * Parses RSS 2.0, Atom, and RSS 1.0/RDF XML feeds into [ParsedFeed].
 *
 * Uses standard DOM XML parsing so behavior is identical in local JVM unit
 * tests and on Android devices.
 */
object RssParser {

    private const val ATOM_NS = "http://www.w3.org/2005/Atom"
    private const val MEDIA_NS = "http://search.yahoo.com/mrss/"
    private const val CONTENT_NS = "http://purl.org/rss/1.0/modules/content/"
    private const val DC_NS = "http://purl.org/dc/elements/1.1/"

    private val uriIllegalChars = setOf(' ', '"', '<', '>', '[', ']', '\\', '^', '`', '{', '}', '|')
    private const val URI_HEX_UPPER = "0123456789ABCDEF"

    private val imgSrcRegex = Regex("""<img\b[^>]*\bsrc\s*=\s*["']([^"']+)["']""", RegexOption.IGNORE_CASE)
    private val scriptStyleRegex = Regex("""<(script|style)\b[^>]*>.*?</\1>""", setOf(RegexOption.IGNORE_CASE, RegexOption.DOT_MATCHES_ALL))
    private val htmlTagRegex = Regex("""<[^>]+>""")
    private val whitespaceRegex = Regex("""\s+""")
    private val numericEntityRegex = Regex("""&#(x?[0-9a-fA-F]+);""")
    private val xmlEncodingRegex = Regex("""encoding\s*=\s*["']([A-Za-z0-9._:-]+)["']""", RegexOption.IGNORE_CASE)

    fun parse(
        body: ByteArray,
        charset: String?,
        feedId: String,
        fallbackSourceTitle: String,
        feedUrl: String,
        siteUrl: String,
    ): ParsedFeed {
        val trimmed = decode(body, charset).trimStart('\uFEFF', ' ', '\t', '\r', '\n')
        if (trimmed.isEmpty()) throw RssParseException("Empty feed response")
        if (trimmed.startsWith("{")) throw RssUnsupportedFormatException("JSON Feed is not supported yet")

        val doc = try {
            val factory = DocumentBuilderFactory.newInstance().apply {
                isNamespaceAware = true
                isExpandEntityReferences = false
                trySetFeature("http://apache.org/xml/features/disallow-doctype-decl", true)
                trySetFeature("http://xml.org/sax/features/external-general-entities", false)
                trySetFeature("http://xml.org/sax/features/external-parameter-entities", false)
            }
            factory.newDocumentBuilder().parse(InputSource(StringReader(trimmed)))
        } catch (e: Exception) {
            throw RssParseException("Malformed XML: ${e.message ?: "parse error"}", e)
        }

        val root = doc.documentElement ?: throw RssParseException("Missing XML root element")
        val rootName = (root.localName ?: root.tagName).lowercase()

        return when {
            rootName == "rss" || rootName == "rdf" -> parseRss(root, feedId, fallbackSourceTitle, feedUrl, siteUrl)
            rootName == "feed" -> parseAtom(root, feedId, fallbackSourceTitle, feedUrl, siteUrl)
            else -> throw RssParseException("Unsupported feed format: <$rootName>")
        }
    }

    private fun parseRss(
        root: Element,
        feedId: String,
        fallbackSourceTitle: String,
        feedUrl: String,
        siteUrl: String,
    ): ParsedFeed {
        val channel = childElements(root, "channel").firstOrNull()
        val container = channel ?: root
        val feedTitle = firstChildText(container, "title").ifBlank { fallbackSourceTitle }
        val sourceTitle = fallbackSourceTitle.ifBlank { feedTitle }
        val feedBase = feedBase(feedUrl, siteUrl, firstChildText(container, "link"))

        val items = childElements(root, "item") +
            if (channel != null) childElements(channel, "item") else emptyList()

        val seenIds = HashSet<String>(items.size)
        val articles = ArrayList<ParsedArticle>(items.size)
        for (item in items) {
            val guid = firstChildText(item, "guid")
            val link = resolveRelativeUrl(feedBase, firstChildText(item, "link"))
            val title = cleanPlainText(firstChildText(item, "title"))
            val dedupKey = RssIdentity.articleDeduplicationKey(guid, link, title)
            val id = RssIdentity.articleId(feedId, dedupKey)
            if (!seenIds.add(id)) continue

            val rawDate = firstChildText(item, "pubDate")
                .ifBlank { firstChildText(item, "date", DC_NS) }
                .ifBlank { firstChildText(item, "published") }
            val (publishedIso, publishedMillis) = parseDate(rawDate)

            val author = cleanPlainText(
                firstChildText(item, "creator", DC_NS)
                    .ifBlank { firstChildText(item, "author") }
            )

            val contentEncoded = firstChildText(item, "encoded", CONTENT_NS)
            val description = firstChildText(item, "description")
            val rawHtml = contentEncoded.ifBlank { description }
            val summary = htmlToSummary(description.ifBlank { contentEncoded })
            val heroImage = extractRssHeroImage(item, rawHtml, link.ifBlank { feedBase })

            articles += ParsedArticle(
                id = id,
                feedId = feedId,
                sourceTitle = sourceTitle,
                title = title.ifBlank { link.ifBlank { id } },
                link = link,
                author = author,
                publishedAt = publishedIso,
                publishedAtMillis = publishedMillis,
                summary = summary,
                heroImageUrl = heroImage,
                contentHtml = rawHtml,
            )
        }
        return ParsedFeed(title = feedTitle, articles = articles, siteUrl = feedBase)
    }

    private fun parseAtom(
        root: Element,
        feedId: String,
        fallbackSourceTitle: String,
        feedUrl: String,
        siteUrl: String,
    ): ParsedFeed {
        val feedTitle = cleanPlainText(firstChildText(root, "title")).ifBlank { fallbackSourceTitle }
        val sourceTitle = fallbackSourceTitle.ifBlank { feedTitle }
        val feedBase = feedBase(feedUrl, siteUrl, extractAtomLink(root))
        val entries = childElements(root, "entry")

        val seenIds = HashSet<String>(entries.size)
        val articles = ArrayList<ParsedArticle>(entries.size)
        for (entry in entries) {
            val atomId = firstChildText(entry, "id")
            val link = resolveRelativeUrl(feedBase, extractAtomLink(entry))
            val title = cleanPlainText(firstChildText(entry, "title"))
            val dedupKey = RssIdentity.articleDeduplicationKey(atomId, link, title)
            val id = RssIdentity.articleId(feedId, dedupKey)
            if (!seenIds.add(id)) continue

            val rawDate = firstChildText(entry, "published")
                .ifBlank { firstChildText(entry, "updated") }
            val (publishedIso, publishedMillis) = parseDate(rawDate)

            val authorEl = childElements(entry, "author").firstOrNull()
            val author = if (authorEl != null) {
                cleanPlainText(firstChildText(authorEl, "name"))
            } else {
                ""
            }

            val summaryRaw = firstChildText(entry, "summary")
            val contentRaw = firstChildText(entry, "content")
            val rawHtml = contentRaw.ifBlank { summaryRaw }
            val summary = htmlToSummary(summaryRaw.ifBlank { contentRaw })
            val heroImage = extractAtomHeroImage(entry, rawHtml, link.ifBlank { feedBase })

            articles += ParsedArticle(
                id = id,
                feedId = feedId,
                sourceTitle = sourceTitle,
                title = title.ifBlank { link.ifBlank { id } },
                link = link,
                author = author,
                publishedAt = publishedIso,
                publishedAtMillis = publishedMillis,
                summary = summary,
                heroImageUrl = heroImage,
                contentHtml = rawHtml,
            )
        }
        return ParsedFeed(title = feedTitle, articles = articles, siteUrl = feedBase)
    }

    private fun extractAtomLink(entry: Element): String {
        val links = childElements(entry, "link")
        val alternate = links.firstOrNull {
            val rel = it.getAttribute("rel").trim().lowercase()
            rel.isEmpty() || rel == "alternate"
        }
        val chosen = alternate ?: links.firstOrNull { it.getAttribute("rel").trim().lowercase() != "enclosure" }
        return chosen?.getAttribute("href")?.trim().orEmpty()
    }

    private fun extractRssHeroImage(item: Element, rawHtml: String, baseUrl: String): String {
        extractMediaImage(item, baseUrl)?.let { return it }
        for (enclosure in childElements(item, "enclosure")) {
            val type = enclosure.getAttribute("type").lowercase()
            val url = enclosure.getAttribute("url").trim()
            if (url.isNotEmpty() && (type.startsWith("image/") || looksLikeImageUrl(url))) {
                return resolveRelativeUrl(baseUrl, url)
            }
        }
        return extractFirstImgFromHtml(rawHtml, baseUrl)
    }

    private fun extractAtomHeroImage(entry: Element, rawHtml: String, baseUrl: String): String {
        extractMediaImage(entry, baseUrl)?.let { return it }
        for (link in childElements(entry, "link")) {
            if (link.getAttribute("rel").trim().lowercase() == "enclosure") {
                val type = link.getAttribute("type").lowercase()
                val href = link.getAttribute("href").trim()
                if (href.isNotEmpty() && (type.startsWith("image/") || looksLikeImageUrl(href))) {
                    return resolveRelativeUrl(baseUrl, href)
                }
            }
        }
        return extractFirstImgFromHtml(rawHtml, baseUrl)
    }

    private fun extractMediaImage(parent: Element, baseUrl: String): String? {
        for (media in childElements(parent, "content", MEDIA_NS) + childElements(parent, "thumbnail", MEDIA_NS)) {
            val url = media.getAttribute("url").trim()
            if (url.isEmpty()) continue
            val medium = media.getAttribute("medium").lowercase()
            val type = media.getAttribute("type").lowercase()
            val local = (media.localName ?: media.tagName).lowercase()
            if (local == "thumbnail" || medium == "image" || type.startsWith("image/") || looksLikeImageUrl(url)) {
                return resolveRelativeUrl(baseUrl, url)
            }
        }
        return null
    }

    private fun extractFirstImgFromHtml(rawHtml: String, baseUrl: String): String {
        if (rawHtml.isBlank()) return ""
        val match = imgSrcRegex.find(rawHtml) ?: return ""
        val src = decodeEntities(match.groupValues[1].trim())
        if (src.isEmpty() || src.startsWith("data:", ignoreCase = true)) return ""
        return resolveRelativeUrl(baseUrl, src)
    }

    private fun looksLikeImageUrl(url: String): Boolean {
        val path = url.substringBefore('?').substringBefore('#').lowercase()
        return path.endsWith(".jpg") || path.endsWith(".jpeg") ||
            path.endsWith(".png") || path.endsWith(".webp") || path.endsWith(".gif")
    }

    /**
     * Decodes a feed body the way gofeed's charset reader does: a BOM wins, then
     * the XML declaration's `encoding`, then the response `Content-Type` charset,
     * and UTF-8 when nothing is declared.
     */
    private fun decode(body: ByteArray, charset: String?): String {
        val name = bomCharset(body) ?: declaredXmlCharset(body) ?: charset?.takeIf { it.isNotBlank() } ?: "UTF-8"
        val selected = try {
            Charset.forName(name)
        } catch (_: Exception) {
            Charsets.UTF_8
        }
        return String(body, selected)
    }

    private fun bomCharset(body: ByteArray): String? = when {
        body.size >= 3 && body[0] == 0xEF.toByte() && body[1] == 0xBB.toByte() && body[2] == 0xBF.toByte() -> "UTF-8"
        body.size >= 2 && body[0] == 0xFE.toByte() && body[1] == 0xFF.toByte() -> "UTF-16BE"
        body.size >= 2 && body[0] == 0xFF.toByte() && body[1] == 0xFE.toByte() -> "UTF-16LE"
        else -> null
    }

    private fun declaredXmlCharset(body: ByteArray): String? {
        val head = String(body, 0, minOf(body.size, 512), Charsets.ISO_8859_1)
        val declarationEnd = head.indexOf("?>")
        if (declarationEnd < 0) return null
        return xmlEncodingRegex.find(head.substring(0, declarationEnd))?.groupValues?.get(1)
    }

    private fun feedBase(feedUrl: String, siteUrl: String, parsedSiteLink: String): String {
        val site = siteUrl.ifBlank { parsedSiteLink }
        return resolveRelativeUrl(feedUrl, site).ifBlank { feedUrl }
    }

    /**
     * Go `core.resolveAssetURL`: trim, keep absolute and empty references, and
     * otherwise resolve against [baseUrl] when it carries a scheme.
     */
    private fun resolveRelativeUrl(baseUrl: String, ref: String): String {
        val trimmed = ref.trim()
        if (trimmed.isEmpty() || baseUrl.isEmpty()) return trimmed
        val parsedRef = try {
            URI(trimmed)
        } catch (_: Exception) {
            try {
                URI(escapeUriIllegal(trimmed))
            } catch (_: Exception) {
                return trimmed
            }
        }
        if (parsedRef.isAbsolute) return trimmed
        val parsedBase = try {
            URI(baseUrl.trim())
        } catch (_: Exception) {
            return trimmed
        }
        if (parsedBase.scheme.isNullOrEmpty()) return trimmed
        return try {
            parsedBase.resolve(parsedRef).toString().replace("%5B", "[").replace("%5D", "]")
        } catch (_: Exception) {
            trimmed
        }
    }

    /** Percent-encodes the ASCII bytes `java.net.URI` rejects but Go's parser accepts. */
    private fun escapeUriIllegal(value: String): String = buildString(value.length) {
        for (ch in value) {
            if (ch in uriIllegalChars) {
                val code = ch.code
                append('%')
                append(URI_HEX_UPPER[code shr 4])
                append(URI_HEX_UPPER[code and 0x0f])
            } else {
                append(ch)
            }
        }
    }

    private fun childElements(parent: Element, localName: String, namespace: String? = null): List<Element> {
        val result = mutableListOf<Element>()
        val children = parent.childNodes
        for (i in 0 until children.length) {
            val node = children.item(i)
            if (node.nodeType != Node.ELEMENT_NODE) continue
            val el = node as Element
            val name = el.localName ?: el.tagName.substringAfter(':')
            if (!name.equals(localName, ignoreCase = true)) continue
            if (namespace != null && el.namespaceURI != null && el.namespaceURI != namespace) continue
            result += el
        }
        return result
    }

    private fun firstChildText(parent: Element, localName: String, namespace: String? = null): String {
        val el = childElements(parent, localName, namespace).firstOrNull() ?: return ""
        return el.textContent?.trim().orEmpty()
    }

    private fun DocumentBuilderFactory.trySetFeature(name: String, value: Boolean) {
        try {
            setFeature(name, value)
        } catch (_: Exception) {
            // Some XML parser implementations do not support all optional security features.
        }
    }

    internal fun htmlToSummary(raw: String, maxLength: Int = 500): String {
        if (raw.isBlank()) return ""
        val withoutScripts = scriptStyleRegex.replace(raw, " ")
        val withoutTags = htmlTagRegex.replace(withoutScripts, " ")
        val decoded = decodeEntities(withoutTags)
        val collapsed = whitespaceRegex.replace(decoded, " ").trim()
        return if (collapsed.length <= maxLength) collapsed else collapsed.take(maxLength).trimEnd() + "…"
    }

    private fun cleanPlainText(raw: String): String {
        if (raw.isBlank()) return ""
        val decoded = decodeEntities(raw)
        return whitespaceRegex.replace(decoded, " ").trim()
    }

    private fun decodeEntities(input: String): String {
        var s = input
            .replace("&nbsp;", " ")
            .replace("&amp;", "&")
            .replace("&lt;", "<")
            .replace("&gt;", ">")
            .replace("&quot;", "\"")
            .replace("&#39;", "'")
            .replace("&apos;", "'")
        s = numericEntityRegex.replace(s) { match ->
            val raw = match.groupValues[1]
            val code = if (raw.startsWith("x", ignoreCase = true)) {
                raw.substring(1).toIntOrNull(16)
            } else {
                raw.toIntOrNull(10)
            }
            if (code != null && code in 1..0x10FFFF) {
                String(Character.toChars(code))
            } else {
                match.value
            }
        }
        return s
    }

    internal fun parseDate(raw: String): Pair<String, Long> {
        val trimmed = raw.trim()
        if (trimmed.isEmpty()) return "" to 0L
        val millis = parseDateMillis(trimmed) ?: return "" to 0L
        val iso = SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ss'Z'", Locale.US).apply {
            timeZone = TimeZone.getTimeZone("UTC")
        }.format(java.util.Date(millis))
        return iso to millis
    }

    private fun parseDateMillis(raw: String): Long? {
        val patterns = listOf(
            "yyyy-MM-dd'T'HH:mm:ss.SSSXXX",
            "yyyy-MM-dd'T'HH:mm:ssXXX",
            "yyyy-MM-dd'T'HH:mm:ss.SSS'Z'",
            "yyyy-MM-dd'T'HH:mm:ss'Z'",
            "yyyy-MM-dd'T'HH:mm:ss",
            "yyyy-MM-dd",
            "EEE, dd MMM yyyy HH:mm:ss Z",
            "EEE, dd MMM yyyy HH:mm:ss z",
            "EEE, d MMM yyyy HH:mm:ss Z",
            "EEE, d MMM yyyy HH:mm:ss z",
            "dd MMM yyyy HH:mm:ss Z",
            "dd MMM yyyy HH:mm:ss z",
            "EEE, dd MMM yy HH:mm:ss Z",
        )
        for (pattern in patterns) {
            try {
                val fmt = SimpleDateFormat(pattern, Locale.US).apply {
                    isLenient = false
                    if (pattern.endsWith("'Z'") || pattern == "yyyy-MM-dd" || pattern == "yyyy-MM-dd'T'HH:mm:ss") {
                        timeZone = TimeZone.getTimeZone("UTC")
                    }
                }
                val parsed = fmt.parse(raw)
                if (parsed != null) return parsed.time
            } catch (_: ParseException) {
                // Try next format.
            }
        }
        return null
    }
}
