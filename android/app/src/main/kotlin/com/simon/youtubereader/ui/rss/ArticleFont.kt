package com.simon.youtubereader.ui.rss

import android.content.Context
import android.net.Uri
import android.webkit.WebResourceResponse
import com.simon.youtubereader.data.ImportedFont
import com.simon.youtubereader.data.ReadingFontStore
import java.io.ByteArrayInputStream
import java.net.URLEncoder

/**
 * Builds the article WebView's font CSS and answers its local font requests.
 *
 * The bundled Geist weights live in assets as WOFF2, and an imported font is a
 * TTF/OTF copied into app storage. Both are served through a synthetic origin
 * intercepted in shouldInterceptRequest, so the article's real base URL (and
 * its relative links, images and Referer) stays untouched and no network
 * request leaves the device for a font.
 */
object ArticleFont {
    const val PREFIX = "https://appassets.androidplatform.net/reading-fonts/"
    const val DEFAULT_STACK =
        "'Geist', 'LXGW WenKai', 'Sarasa UI SC', -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', 'Noto Sans CJK SC', sans-serif"

    private const val GEIST_REGULAR = PREFIX + "geist-regular.woff2"
    private const val GEIST_MEDIUM = PREFIX + "geist-medium.woff2"
    private const val GEIST_SEMIBOLD = PREFIX + "geist-semibold.woff2"
    private const val IMPORTED_SEGMENT = "imported/"

    private val geistFaces = """
        @font-face { font-family: 'Geist'; src: url('$GEIST_REGULAR') format('woff2'); font-weight: 400; font-style: normal; font-display: swap; }
        @font-face { font-family: 'Geist'; src: url('$GEIST_MEDIUM') format('woff2'); font-weight: 500; font-style: normal; font-display: swap; }
        @font-face { font-family: 'Geist'; src: url('$GEIST_SEMIBOLD') format('woff2'); font-weight: 600; font-style: normal; font-display: swap; }
    """.trimIndent()

    /** The CSS declaring Geist and, when chosen, the imported reading font. */
    fun css(selected: ImportedFont?): String {
        if (selected == null) {
            return "$geistFaces\n:root { --reading-font: $DEFAULT_STACK; }"
        }
        val format = if (selected.id.lowercase().endsWith(".otf")) "opentype" else "truetype"
        val encoded = URLEncoder.encode(selected.id, "UTF-8").replace("+", "%20")
        return """
            $geistFaces
            @font-face { font-family: 'Reading Font'; src: url('$PREFIX$IMPORTED_SEGMENT$encoded') format('$format'); font-weight: 400; font-style: normal; font-display: swap; }
            :root { --reading-font: 'Reading Font', $DEFAULT_STACK; }
        """.trimIndent()
    }

    fun defaultCss(): String = css(null)

    /** Answers a font request from assets or app storage, or null to let it pass. */
    fun intercept(context: Context, url: String): WebResourceResponse? {
        if (!url.startsWith(PREFIX)) return null
        val path = url.substring(PREFIX.length)
        val appContext = context.applicationContext
        return when {
            path == "geist-regular.woff2" -> assetFont(appContext, "fonts/Geist-Regular.woff2")
            path == "geist-medium.woff2" -> assetFont(appContext, "fonts/Geist-Medium.woff2")
            path == "geist-semibold.woff2" -> assetFont(appContext, "fonts/Geist-SemiBold.woff2")
            path.startsWith(IMPORTED_SEGMENT) -> {
                val id = Uri.decode(path.removePrefix(IMPORTED_SEGMENT))
                val file = ReadingFontStore(appContext).fontFile(id) ?: return null
                val mime = if (id.lowercase().endsWith(".otf")) "font/otf" else "font/ttf"
                fontResponse(mime, file.inputStream())
            }
            else -> null
        }
    }

    private fun assetFont(context: Context, path: String): WebResourceResponse? =
        try {
            fontResponse("font/woff2", context.assets.open(path))
        } catch (_: Exception) {
            fontResponse("text/plain", ByteArrayInputStream(ByteArray(0)))
        }

    // The page keeps its real article base URL, so its font URLs are
    // cross-origin to the document; WebView refuses cross-origin @font-face
    // sources without an allow-origin header.
    private fun fontResponse(mime: String, data: java.io.InputStream): WebResourceResponse =
        WebResourceResponse(mime, null, data).apply {
            responseHeaders = mapOf(
                "Access-Control-Allow-Origin" to "*",
                "Cache-Control" to "no-store",
            )
        }
}
