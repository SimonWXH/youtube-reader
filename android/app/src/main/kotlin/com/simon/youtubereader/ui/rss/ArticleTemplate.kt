package com.simon.youtubereader.ui.rss

import com.simon.youtubereader.data.ArticleHtmlSanitizer

/**
 * Builds the full HTML document the article WebView renders. Numbers follow
 * report section 5: 36 em reading column, 18 sp default body, 1.6 line height,
 * explicit H1-H6 scale, 3 sp blockquote border / 15 sp indent, monospace
 * code at 1 em and 0.9375 em with 3 sp radius, tables with 1 sp cell borders
 * and 8x11 padding (horizontally scrollable), figures and 0.85 em captions,
 * horizontal rules, footnote pills, image aspect-ratio reservation,
 * full-width privacy-enhanced YouTube embeds, and a 192px (one WebView dp
 * per CSS px) height cap so an outsized image cannot push the article into
 * an endless scroll. Images are block-level so the reserved box holds even
 * when loading fails. The base element keeps the article's own address so an
 * embed's Referer stays with the article.
 */
object ArticleTemplate {

    /** Five user-selectable body sizes in sp, default index 2 = 18 sp. */
    val TEXT_SIZES_SP = intArrayOf(14, 16, 18, 20, 22)

    private val YOUTUBE_LINK = Regex(
        """<a\b[^>]*href="([^"]+)"[^>]*>.*?</a>""",
        setOf(RegexOption.IGNORE_CASE, RegexOption.DOT_MATCHES_ALL),
    )

    fun document(htmlBody: String, baseUrl: String, textSizeIndex: Int): String {
        val size = TEXT_SIZES_SP[textSizeIndex.coerceIn(0, TEXT_SIZES_SP.lastIndex)]
        return """
            <!DOCTYPE html>
            <html dir="auto">
            <head>
            <meta charset="utf-8">
            <meta name="viewport" content="width=device-width, initial-scale=1">
            <base href="${escape(baseUrl)}">
            <style>
            ${css(size)}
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

    private fun css(size: Int): String = """
        :root { color-scheme: light dark; }
        html, body { margin: 0; padding: 0; }
        body {
            font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", sans-serif;
            font-size: ${size}sp;
            line-height: 1.6;
            max-width: 36em;
            margin: 20px auto 64px;
            padding: 0 20px;
            word-break: break-word;
        }
        h1 { font-size: 1.5em; line-height: 1.15; font-weight: 700; margin: 1.2em 0 0.4em; }
        h2 { font-size: 1.3em; line-height: 1.2; font-weight: 700; margin: 1.1em 0 0.35em; }
        h3 { font-size: 1.15em; line-height: 1.25; font-weight: 700; margin: 1em 0 0.3em; }
        h4 { font-size: 1.05em; line-height: 1.3; font-weight: 700; margin: 0.9em 0 0.25em; }
        h5 { font-size: 1em; line-height: 1.35; font-weight: 700; margin: 0.85em 0 0.2em; }
        h6 { font-size: 0.9em; line-height: 1.4; font-weight: 700; margin: 0.8em 0 0.2em; text-transform: uppercase; letter-spacing: 0.05em; }
        p { margin: 0 0 1em; }
        a { text-decoration: none; }
        a:hover { text-decoration: underline; }
        blockquote {
            margin-inline: 0;
            padding-inline-start: 15px;
            border-inline-start: 3px solid rgba(0,0,0,0.25);
        }
        code, pre { font-family: ui-monospace, Menlo, Courier, monospace; font-size: 1em; hyphens: none; }
        code { padding: 1px 2px; border-radius: 2px; background: #eee; }
        pre { line-height: 1.4286em; border-radius: 3px; overflow: auto; padding: 10px; background: #eee; }
        pre code { font-size: 0.9375em; letter-spacing: -0.027em; }
        table { border-collapse: collapse; width: 100%; }
        .table-scroll { overflow-x: auto; }
        td, th { border: 1px solid lightgray; border-top: none; border-left: none; padding: 8px 11px; text-align: left; }
        figure { margin: 1em 0; }
        figcaption { margin-top: 0.5em; font-size: 0.85em; line-height: 1.3em; color: rgba(0,0,0,0.5); }
        hr { border: none; border-top: 1px solid lightgray; }
        img { max-width: 100%; height: auto; max-height: 192px; object-fit: contain; display: block; }
        .embed-wrap { position: relative; width: 100%; max-width: 560px; aspect-ratio: 16 / 9; margin: 1em auto; }
        .embed-wrap iframe { position: absolute; inset: 0; width: 100%; height: 100%; border: 0; }
        sup, sub { position: relative; top: -0.2rem; }
        .footnote { padding: 0.05em 0.75em; border-radius: 1em; font-size: 0.8em; line-height: 1em; }
        /* colour tokens */
        @media (prefers-color-scheme: light) {
            body { color: #111; background: #fff; }
            code, pre { background: #eee; color: #111; }
            blockquote { border-inline-start-color: rgba(0,0,0,0.25); }
            td, th { border-color: lightgray; }
            hr { border-top-color: lightgray; }
            figcaption { color: rgba(0,0,0,0.5); }
        }
        @media (prefers-color-scheme: dark) {
            body { color: #dcdcdc; background: #1c1c1e; }
            code, pre { background: #333; color: #dcdcdc; }
            blockquote { border-inline-start-color: rgba(94,158,244,0.5); }
            td, th { border-color: dimgray; }
            hr { border-top-color: dimgray; }
            figcaption { color: rgba(255,255,255,0.5); }
            a { color: rgba(94,158,244,1); }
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
