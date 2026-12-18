package com.simon.youtubereader.ui.rss

import com.simon.youtubereader.data.ArticleHtmlSanitizer

/**
 * Builds the full HTML document the article WebView renders. Numbers follow
 * report section 5: 36 em reading column, 18 sp default body, 1.6 line height,
 * the H1-H6 scale at 2 / 1.5 / 1.17 / 1 / 0.83 / 0.67 em (the article
 * stylesheet's ratios, shared with the macOS reader), 3 px blockquote border
 * / 15 px indent, monospace code at 1 em and 0.9375 em with 3 px radius,
 * tables with 1 px cell borders and 8x11 padding (horizontally scrollable),
 * figures and 0.85 em captions, horizontal rules, footnote pills, image
 * aspect-ratio reservation (the declared width/height ratio when known,
 * a 16 / 9 placeholder box until a picture without dimensions reports its
 * own), full-width privacy-enhanced YouTube embeds in a 16 / 9 wrapper,
 * and heights capped at 560 px (the macOS reader's inline picture maximum)
 * so an outsized image cannot push the article into an endless scroll.
 * Images are block-level so the reserved box holds even when loading fails.
 * Colour comes from CSS custom properties defined for both colour schemes
 * out of the project colour tokens, so no element carries a scheme-specific
 * colour of its own. The base element keeps the article's own address so an
 * embed's Referer stays with the article. Reading text takes its family from
 * the --reading-font variable ArticleFont declares: bundled Geist for Latin,
 * then LXGW WenKai, Sarasa UI SC and the system fallback, or an imported font
 * picked in Settings ahead of them.
 */
object ArticleTemplate {

    /** Five user-selectable body sizes in sp, default index 2 = 18 sp. */
    val TEXT_SIZES_SP = intArrayOf(14, 16, 18, 20, 22)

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
        return """
            <!DOCTYPE html>
            <html dir="auto">
            <head>
            <meta charset="utf-8">
            <meta name="viewport" content="width=device-width, initial-scale=1">
            <base href="${escape(baseUrl)}">
            <style>
            ${css(size, fontCss)}
            </style>
            </head>
            <body class="articleBody">
            <article>
            ${embedYouTubeLinks(htmlBody)}
            </article>
            </body>
            </html>
        """.trimIndent()
    }

    private fun css(size: Int, fontCss: String): String = """
        $fontCss
        :root { color-scheme: light dark; }
        html, body { margin: 0; padding: 0; }
        html { background: var(--bg); }
        body {
            font-family: var(--reading-font);
            font-size: ${size}sp;
            line-height: 1.6;
            max-width: 36em;
            margin: 20px auto 64px;
            padding: 0 20px;
            word-break: break-word;
            color: var(--text);
            background: var(--bg);
        }
        h1 { font-size: 2em; line-height: 1.15; font-weight: 700; margin: 1.2em 0 0.4em; }
        h2 { font-size: 1.5em; line-height: 1.2; font-weight: 700; margin: 1.1em 0 0.35em; }
        h3 { font-size: 1.17em; line-height: 1.25; font-weight: 700; margin: 1em 0 0.3em; }
        h4 { font-size: 1em; line-height: 1.3; font-weight: 700; margin: 0.9em 0 0.25em; }
        h5 { font-size: max(0.83em, 11px); line-height: 1.35; font-weight: 700; margin: 0.85em 0 0.2em; }
        h6 { font-size: max(0.67em, 11px); line-height: 1.4; font-weight: 700; margin: 0.8em 0 0.2em; text-transform: uppercase; letter-spacing: 0.05em; }
        p { margin: 0 0 1em; }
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
        pre { font-size: 1em; line-height: 1.4286em; border-radius: 3px; overflow: auto; padding: 10px; background: var(--surface-alt); color: var(--text); }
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
        ::selection { background: var(--accent-soft); }
        /* Colour tokens: the project palette for both appearances. */
        @media (prefers-color-scheme: light) {
            :root {
                --bg: #f7f7f5;
                --text: #1f2023;
                --muted: #666970;
                --accent: #2f6699;
                --accent-soft: #e7f0f8;
                --surface-alt: #f5f5f3;
                --border: #d9d9d4;
            }
        }
        @media (prefers-color-scheme: dark) {
            :root {
                --bg: #191a1c;
                --text: #f2f2f3;
                --muted: #a8acb3;
                --accent: #7fb1e8;
                --accent-soft: #26384c;
                --surface-alt: #2c2e33;
                --border: #3a3d43;
            }
        }
    """.trimIndent()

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
