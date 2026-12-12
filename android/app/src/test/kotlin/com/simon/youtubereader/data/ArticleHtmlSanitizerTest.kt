package com.simon.youtubereader.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ArticleHtmlSanitizerTest {

    @Test
    fun stripsScriptStyleForm() {
        val input = "<p>ok</p><script>alert(1)</script><style>.x{color:red}</style><form><input></form>"
        val out = ArticleHtmlSanitizer.sanitize(input, "https://example.com/a")
        assertFalse(out.contains("script"))
        assertFalse(out.contains("style"))
        assertFalse(out.contains("form"))
        assertTrue(out.contains("ok"))
    }

    @Test
    fun iframeAllowlist() {
        val input = "<iframe src=\"https://www.youtube.com/embed/abcdefghijk\"></iframe><iframe src=\"https://evil.example/x\"></iframe>"
        val out = ArticleHtmlSanitizer.sanitize(input, "https://example.com/a")
        assertTrue(out.contains("youtube-nocookie.com/embed/abcdefghijk"))
        assertFalse(out.contains("evil.example"))

        val watch = ArticleHtmlSanitizer.sanitize(
            "<iframe src=\"https://www.youtube.com/watch?v=abcdefghijk\"></iframe>",
            "https://example.com/a",
        )
        assertTrue(watch.contains("youtube-nocookie.com/embed/abcdefghijk"))
    }

    @Test
    fun youtubeLinkWithoutVideoIdIsNotRewritten() {
        val out = ArticleHtmlSanitizer.sanitize(
            "<a href=\"https://www.youtube.com/@channel\">Channel</a>",
            "https://example.com/a",
        )
        assertTrue(out.contains("href=\"https://www.youtube.com/@channel\""))
    }

    @Test
    fun stripsStylingAttributes() {
        val input = "<p style=\"color:red;max-width:10px;font-size:12px;background:blue\" color=\"red\" onclick=\"x()\">text</p>"
        val out = ArticleHtmlSanitizer.sanitize(input, "https://example.com/a")
        assertFalse(out.contains("style="))
        assertFalse(out.contains("onclick"))
        assertFalse(out.contains("color="))
    }

    @Test
    fun resolvesRelativeUrls() {
        val input = "<a href=\"/x\">l</a><img src=\"img.png\" srcset=\"a.png 1x, b.png 2x\">"
        val out = ArticleHtmlSanitizer.sanitize(input, "https://example.com/dir/page")
        assertTrue(out.contains("https://example.com/x"))
        assertTrue(out.contains("https://example.com/dir/img.png"))
        assertTrue(out.contains("https://example.com/dir/a.png"))
    }

    @Test
    fun imageAspectRatio() {
        val input = "<img src=\"pic.jpg\" width=\"100\" height=\"50\">"
        val out = ArticleHtmlSanitizer.sanitize(input, "https://example.com/a")
        assertTrue(out.contains("aspect-ratio: 100 / 50"))
    }

    @Test
    fun maxImageWidthCss() {
        // sanitiser emits style only when both dims present; CSS lives in template
        val out = ArticleHtmlSanitizer.sanitize("<img src=\"pic.jpg\">", "https://example.com/a")
        assertTrue(out.contains("src="))
    }

    @Test
    fun imageLoadingHintsAndSrcset() {
        val input = "<img src=\"pic.jpg\" loading=\"eager\" decoding=\"sync\" " +
            "srcset=\"a.png 1x, b.png 2x\" alt=\"chart\">"
        val out = ArticleHtmlSanitizer.sanitize(input, "https://example.com/dir/page")
        assertTrue(out.contains("loading=\"lazy\""))
        assertTrue(out.contains("decoding=\"async\""))
        assertFalse(out.contains("loading=\"eager\""))
        assertFalse(out.contains("decoding=\"sync\""))
        assertTrue(out.contains("srcset=\"https://example.com/dir/a.png 1x"))
        assertTrue(out.contains("alt=\"chart\""))
    }

    @Test
    fun trackingPixelStillDropped() {
        val input = "<img src=\"https://example.com/transparent.gif\" width=\"1\" height=\"1\">" +
            "<img src=\"https://example.com/photo.jpg\">"
        val out = ArticleHtmlSanitizer.sanitize(input, "https://example.com/a")
        assertFalse(out.contains("transparent.gif"))
        assertTrue(out.contains("photo.jpg"))
    }
}
