package com.simon.youtubereader.ui.rss

import com.simon.youtubereader.data.ArticleBlocks
import com.simon.youtubereader.data.ArticleHtmlSanitizer
import com.simon.youtubereader.data.TranslationDisplayMode

/**
 * Colour comes from CSS custom properties defined for both colour schemes
 * out of the project colour tokens, so no element carries a scheme-specific
 * colour of its own. The base element keeps the article's own address so an
 * embed's Referer stays with the article. Reading text takes its family from
 * the --reading-font variable ArticleFont declares: bundled Geist for Latin,
 * then LXGW WenKai, Sarasa UI SC and the system fallback, or an imported font
 * picked in Settings ahead of them. The light/dark palette follows the app's
 * chosen theme (`html.theme-light` / `html.theme-dark`) rather than the
 * system's `prefers-color-scheme`, so the article never disagrees with the
 * surrounding app.
 */
enum class ReadingWidth(val maxEm: Int, val horizontalPaddingPx: Int) {
    NARROW(maxEm = 28, horizontalPaddingPx = 20),
    MEDIUM(maxEm = 36, horizontalPaddingPx = 0),
    WIDE(maxEm = 48, horizontalPaddingPx = 4),
    ;

    companion object {
        fun fromIndex(index: Int): ReadingWidth = entries[index.coerceIn(0, entries.lastIndex)]
    }
}

/**
 * Builds the full HTML document rendered by the article WebView.
 *
 * Uses WebView-native CSS text justification (`text-align: justify`,
 * `text-justify: auto`, `-webkit-hyphens: auto`, `line-break: strict`)
 * with tuned CJK paragraph spacing, configurable font size (`12..26sp`),
 * configurable reading width (`Narrow` / `Medium` / `Wide`), bundled Geist /
 * imported reading font stack (`--reading-font`), and paragraph-level
 * bilingual / translated-only rendering.
 */
object ArticleTemplate {

    /** Five reference body sizes in sp, default index 2 = 18 sp. */
    val TEXT_SIZES_SP = intArrayOf(14, 16, 18, 20, 22)

    const val MIN_FONT_SIZE_SP = 12
    const val MAX_FONT_SIZE_SP = 26
    const val DEFAULT_FONT_SIZE_SP = 16

    private val YOUTUBE_LINK = Regex(
        """<a\b[^>]*href="([^"]+)"[^>]*>.*?</a>""",
        setOf(RegexOption.IGNORE_CASE, RegexOption.DOT_MATCHES_ALL),
    )

    fun document(
        htmlBody: String,
        baseUrl: String,
        textSizeIndex: Int,
        fontCss: String = ArticleFont.defaultCss(),
    ): String {
        val size = TEXT_SIZES_SP[textSizeIndex.coerceIn(0, TEXT_SIZES_SP.lastIndex)]
        return document(
            htmlBody = htmlBody,
            baseUrl = baseUrl,
            fontSizeSp = size,
            readingWidth = ReadingWidth.MEDIUM,
            fontCss = fontCss,
        )
    }

    fun document(
        htmlBody: String,
        baseUrl: String,
        fontSizeSp: Int = DEFAULT_FONT_SIZE_SP,
        readingWidth: ReadingWidth = ReadingWidth.MEDIUM,
        translationMode: TranslationDisplayMode = TranslationDisplayMode.ORIGINAL,
        translations: Map<String, String> = emptyMap(),
        fontCss: String = ArticleFont.defaultCss(),
        scriptNonce: String = "",
        dark: Boolean = false,
        readingThemeId: String = "",
    ): String {
        val clampedSize = fontSizeSp.coerceIn(MIN_FONT_SIZE_SP, MAX_FONT_SIZE_SP)
        val embedded = embedYouTubeLinks(htmlBody)
        val annotated = WebHighlighter.stampBlockIndices(embedded)
        val renderedBody = ArticleBlocks.render(
            sanitizedHtml = annotated.html,
            mode = translationMode,
            translations = translations,
        )
        val cspMeta = if (scriptNonce.isNotBlank()) {
            """<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src https: http: data:; media-src https: http:; frame-src https://www.youtube-nocookie.com https://player.vimeo.com; style-src 'unsafe-inline'; font-src https://appassets.androidplatform.net data:; script-src 'nonce-$scriptNonce';">"""
        } else {
            ""
        }
        val scriptTag = if (scriptNonce.isNotBlank()) WebHighlighter.script(scriptNonce) else ""
        val effectiveDark = when (readingThemeId) {
            "night" -> true
            "soft", "slate", "ink" -> false
            else -> dark
        }
        val themeClass = buildString {
            append(if (effectiveDark) "theme-dark" else "theme-light")
            if (readingThemeId in setOf("soft", "slate", "ink", "night")) {
                append(" rt-")
                append(readingThemeId)
            }
        }
        return """
            <!DOCTYPE html>
            <html dir="auto" lang="en" class="$themeClass">
            <head>
            <meta charset="utf-8">
            <meta name="viewport" content="width=device-width, initial-scale=1">
            $cspMeta
            <base href="${escape(baseUrl)}">
            <style>
            ${css(clampedSize, readingWidth, fontCss)}
            </style>
            </head>
            <body class="articleBody">
            <article>
            $renderedBody
            </article>
            $scriptTag
            </body>
            </html>
        """.trimIndent()
    }

    private fun css(size: Int, readingWidth: ReadingWidth, fontCss: String): String = """
        $fontCss
        :root { color-scheme: light dark; }
        html, body { margin: 0; padding: 0; }
        html { background: var(--bg); }
        body {
            font-family: var(--reading-font);
            font-size: ${size}px;
            line-height: 1.68;
            max-width: ${readingWidth.maxEm}em;
            margin: 0 auto 56px;
            padding: 0 ${readingWidth.horizontalPaddingPx}px;
            overflow-wrap: break-word;
            word-break: normal;
            color: var(--text);
            background: var(--bg);
        }
        h1 { font-size: 2em; line-height: 1.15; font-weight: 700; margin: 1.2em 0 0.45em; text-align: start; }
        h2 { font-size: 1.1em; line-height: 1.35; font-weight: 600; margin: 1.625em 0 0.625em; text-align: start; }
        h3 { font-size: 1.17em; line-height: 1.25; font-weight: 700; margin: 1.05em 0 0.35em; text-align: start; }
        h4 { font-size: 1em; line-height: 1.3; font-weight: 700; margin: 0.95em 0 0.3em; text-align: start; }
        h5 { font-size: max(0.83em, 11px); line-height: 1.35; font-weight: 700; margin: 0.85em 0 0.25em; text-align: start; }
        h6 { font-size: max(0.67em, 11px); line-height: 1.4; font-weight: 700; margin: 0.8em 0 0.25em; text-transform: uppercase; letter-spacing: 0.05em; text-align: start; }
        p, li, blockquote {
            text-align: justify;
            text-justify: auto;
            -webkit-text-align-last: left;
            text-align-last: left;
            -webkit-hyphens: auto;
            hyphens: auto;
            line-break: strict;
            overflow-wrap: break-word;
        }
        p { margin: 0 0 0.875em; line-height: 1.68; text-wrap: pretty; }
        ul, ol { margin: 0 0 0.875em; padding-inline-start: 1.35em; }
        li { margin: 0 0 0.45em; line-height: 1.68; }
        .ai-translation {
            margin: -0.45em 0 1.2em;
            padding-inline-start: 12px;
            border-inline-start: 2.5px solid var(--accent);
            color: var(--text);
        }
        .ai-translation p {
            margin: 0;
            line-height: 1.7;
        }
        .ai-translation-only {
            line-height: 1.7;
        }
        a { color: var(--accent); text-decoration: none; }
        a:hover { text-decoration: underline; }
        blockquote {
            margin: 1em 0;
            padding-inline-start: 15px;
            border-inline-start: 3px solid var(--accent);
            color: var(--muted);
        }
        code, pre { font-family: ui-monospace, Menlo, Courier, monospace; }
        code { font-size: 1em; hyphens: none; padding: 1px 2px; border-radius: 3px; background: var(--surface-alt); color: var(--text); }
        pre { font-size: 1em; line-height: 1.4286em; border-radius: 3px; overflow: auto; padding: 10px; background: var(--surface-alt); color: var(--text); text-align: left; }
        pre code { font-size: 0.9375em; letter-spacing: -0.027em; padding: 0; background: transparent; }
        table { border-collapse: collapse; width: 100%; }
        .table-scroll { overflow-x: auto; margin: 1em 0; }
        caption { caption-side: top; text-align: left; color: var(--muted); padding-bottom: 8px; }
        td, th { border: 1px solid var(--border); padding: 8px 11px; text-align: left; }
        th { background: var(--surface-alt); font-weight: 700; }
        figure { margin: 1em 0; }
        figcaption { margin-top: 0.5em; font-size: 0.85em; line-height: 1.3em; color: var(--muted); text-align: center; }
        hr { border: none; border-top: 1px solid var(--border); margin: 1em 0; }
        img {
            display: block;
            margin-inline: auto;
            max-width: 100%;
            height: auto;
            max-height: 560px;
            object-fit: contain;
            background: var(--surface-alt);
            color: var(--muted);
        }
        /* A picture whose width/height the sanitiser stamped keeps that ratio
           from the inline style alone; without declared dimensions the box
           reserves 16 / 9 until the natural ratio arrives, and a picture that
           never arrives keeps the reserved box, background and alt text. */
        img:not([width]):not([height]) { aspect-ratio: auto 16 / 9; }
        video { display: block; max-width: 100%; height: auto; aspect-ratio: auto 16 / 9; background: var(--surface-alt); }
        .embed-wrap { position: relative; width: 100%; max-width: 560px; aspect-ratio: 16 / 9 !important; margin: 1em auto; background: var(--surface-alt); }
        .embed-wrap iframe { position: absolute; inset: 0; width: 100%; height: 100%; border: 0; }
        sup, sub { position: relative; top: -0.2rem; }
        .footnote { background: var(--accent-soft); color: var(--accent); padding: 0.05em 0.75em; border-radius: 1em; font-size: 0.8em; line-height: 1em; white-space: nowrap; }
        article mark.folio-hl {
            background: var(--hl-yellow);
            color: #1b1c1e;
            border-radius: 3px;
            padding: 0.04em 0;
            transition: outline 0.25s ease;
        }
        article mark.folio-hl[data-hl-color="yellow"] { background: var(--hl-yellow); }
        article mark.folio-hl[data-hl-color="blue"] { background: var(--hl-blue); }
        article mark.folio-hl[data-hl-color="green"] { background: var(--hl-green); }
        article mark.folio-hl[data-hl-color="pink"] { background: var(--hl-pink); }
        article mark.folio-hl-flash { outline: 2px solid var(--accent); }
        .folio-note-badge {
            display: inline-flex;
            align-items: center;
            justify-content: center;
            margin-inline-start: 4px;
            padding: 0 5px;
            border-radius: 999px;
            font-size: 0.72em;
            line-height: 1.35;
            font-weight: 600;
            background: var(--hl-note-bg);
            color: var(--hl-note-fg);
            vertical-align: middle;
        }
        ::selection { background: var(--accent-soft); }
        /* Colour tokens: the project palette, selected by the app theme class
           on <html> instead of the system-preferred colour scheme. */
        :root {
            color-scheme: light;
            --bg: #f7f7f5;
            --text: #1f2023;
            --muted: #666970;
            --accent: #2f6699;
            --accent-soft: #e7f0f8;
            --surface-alt: #f5f5f3;
            --border: #d9d9d4;
            --hl-yellow: #ffe680;
            --hl-blue: #cde4fb;
            --hl-green: #cdeed7;
            --hl-pink: #f9d5e2;
            --hl-note-bg: #e1ecf7;
            --hl-note-fg: #1d4f80;
        }
        html.theme-dark {
            color-scheme: dark;
            --bg: #191a1c;
            --text: #f2f2f3;
            --muted: #a8acb3;
            --accent: #7fb1e8;
            --accent-soft: #26384c;
            --surface-alt: #2c2e33;
            --border: #3a3d43;
            --hl-yellow: #ffe14d;
            --hl-blue: #7fb1e8;
            --hl-green: #72d592;
            --hl-pink: #f291b5;
            --hl-note-bg: #26384c;
            --hl-note-fg: #9cc6f4;
        }
        html.rt-soft {
            color-scheme: light;
            --bg: #F4EFE4;
            --text: #2B2620;
            --muted: #6E655A;
            --accent: #7D5324;
            --accent-soft: #EAE1CE;
            --surface-alt: #EAE1CE;
            --border: #E1D8C5;
        }
        html.rt-slate {
            color-scheme: light;
            --bg: #EBF0F3;
            --text: #1E2930;
            --muted: #586974;
            --accent: #335C72;
            --accent-soft: #DFE8EE;
            --surface-alt: #DFE8EE;
            --border: #D2DCE2;
        }
        html.rt-ink {
            color-scheme: light;
            --bg: #FFFFFF;
            --text: #16181A;
            --muted: #5F646B;
            --accent: #2F6699;
            --accent-soft: #F5F6F8;
            --surface-alt: #F5F6F8;
            --border: #E4E7EB;
        }
        html.rt-night {
            color-scheme: dark;
            --bg: #141619;
            --text: #DDE1E6;
            --muted: #98A0AB;
            --accent: #8FB5C6;
            --accent-soft: #1C2026;
            --surface-alt: #1C2026;
            --border: #2A2F36;
        }
    """.trimIndent()

    /** Opaque WebView backdrop matching the template palette, so no load frame shows the app surface through. */
    fun backgroundColorArgb(dark: Boolean, readingThemeId: String = ""): Int = when (readingThemeId) {
        "soft" -> 0xFFF4EFE4.toInt()
        "slate" -> 0xFFEBF0F3.toInt()
        "ink" -> 0xFFFFFFFF.toInt()
        "night" -> 0xFF141619.toInt()
        else -> if (dark) 0xFF191A1C.toInt() else 0xFFF7F7F5.toInt()
    }

    /** Turns sanitized YouTube watch/short links into privacy-enhanced embeds. */
    internal fun embedYouTubeLinks(htmlBody: String): String =
        YOUTUBE_LINK.replace(htmlBody) { match ->
            val href = ArticleHtmlSanitizer.decodeEntities(match.groupValues[1])
            val embed = ArticleHtmlSanitizer.privacyEnhancedEmbedUrl(href) ?: return@replace match.value
            """<div class="embed-wrap"><iframe src="${escape(embed)}" loading="lazy" allowfullscreen referrerpolicy="strict-origin-when-cross-origin"></iframe></div>"""
        }

    private fun escape(value: String): String =
        value.replace("&", "&amp;").replace("\"", "&quot;").replace("<", "&lt;").replace(">", "&gt;")
}
