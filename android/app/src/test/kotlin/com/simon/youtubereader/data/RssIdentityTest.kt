package com.simon.youtubereader.data

import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * Fixtures generated directly from the macOS Go client (`core/rss_model.go`:
 * `CanonicalURL`, `FeedID`, `ArticleDeduplicationKey`, `ArticleID`).
 */
class RssIdentityTest {

    @Test
    fun canonicalUrlMatchesMacOsGoClient() {
        val cases = listOf(
            "https://Example.COM:443/feed.xml/" to "https://example.com/feed.xml",
            "http://example.com:80/rss/" to "http://example.com/rss",
            "//example.com/atom.xml" to "https://example.com/atom.xml",
            "example.com/blog/feed/" to "https://example.com/blog/feed",
            "https://example.com/post?b=2&utm_source=x&fbclid=1&gclid=2&msclkid=3&UTM_CAMPAIGN=y&a=hello+world#top" to
                "https://example.com/post?a=hello+world&b=2",
            "https://example.com/post?z=1&utm_medium=rss#frag" to "https://example.com/post?z=1",
            "  https://daringfireball.net/feeds/main  " to "https://daringfireball.net/feeds/main",
            "https://example.com/posts/café" to "https://example.com/posts/caf%C3%A9",
            "https://example.com/文章/标题" to "https://example.com/%E6%96%87%E7%AB%A0/%E6%A0%87%E9%A2%98",
            "https://example.com/a b" to "https://example.com/a%20b",
            "https://example.com/q?a=1|2" to "https://example.com/q?a=1%7C2",
            "https://example.com/%7Euser/" to "https://example.com/~user",
            "https://example.com/%7Euser" to "https://example.com/%7Euser",
            "https://example.com/posts/caf%c3%a9" to "https://example.com/posts/caf%c3%a9",
            "https://example.com/path%2Fslash" to "https://example.com/path%2Fslash",
            "https://example.com/path%2fslash/" to "https://example.com/path/slash",
            "https://example.com/x?" to "https://example.com/x?",
            "https://example.com/it's/a(b)" to "https://example.com/it's/a(b)",
            "https://exämple.com/x" to "https://ex%C3%A4mple.com/x",
            "https://example.com/x?b=1;c=2&a=3" to "https://example.com/x?a=3",
            "https://example.com/search?q=a b" to "https://example.com/search?q=a+b",
            "https://example.com/x/%zz" to "https://example.com/x/%zz",
            "https://example.com/x#%zz" to "https://example.com/x#%zz",
            "https://example.com/x/%zz#%zz" to "https://example.com/x/%zz#%zz",
            "" to "",
        )
        for ((input, expected) in cases) {
            assertEquals("canonicalUrl($input)", expected, RssIdentity.canonicalUrl(input))
        }
    }

    @Test
    fun articleIdMatchesMacOsGoClientAcrossAwkwardCases() {
        val feedId = "feed:7a775db75c1d6d17"

        data class Case(
            val name: String,
            val guid: String,
            val link: String,
            val title: String,
            val expectedDedupKey: String,
            val expectedArticleId: String,
        )

        val cases = listOf(
            Case(
                name = "guid-wins",
                guid = "  guid-123  ",
                link = "https://example.com/a?utm_source=rss",
                title = "Title A",
                expectedDedupKey = "guid-123",
                expectedArticleId = "art:feed:7a775db75c1d6d17:7e49cadf3ac96645",
            ),
            Case(
                name = "link-fallback-with-tracking",
                guid = "   ",
                link = "https://Example.COM/post/?utm_source=x&b=2&a=1#frag",
                title = "Title B",
                expectedDedupKey = "https://example.com/post?a=1&b=2",
                expectedArticleId = "art:feed:7a775db75c1d6d17:4151d26c579d672b",
            ),
            Case(
                name = "title-only",
                guid = "",
                link = "",
                title = "  Only Title  ",
                expectedDedupKey = "Only Title",
                expectedArticleId = "art:feed:7a775db75c1d6d17:c45cc9387d674591",
            ),
            Case(
                name = "all-empty",
                guid = "",
                link = "   ",
                title = "",
                expectedDedupKey = "empty",
                expectedArticleId = "art:feed:7a775db75c1d6d17:2e1cfa82b035c26c",
            ),
            Case(
                name = "dup-guid-1",
                guid = "same-guid",
                link = "https://example.com/1",
                title = "First",
                expectedDedupKey = "same-guid",
                expectedArticleId = "art:feed:7a775db75c1d6d17:f04d604e4eaf6997",
            ),
            Case(
                name = "dup-guid-2",
                guid = "same-guid",
                link = "https://example.com/2",
                title = "Second",
                expectedDedupKey = "same-guid",
                expectedArticleId = "art:feed:7a775db75c1d6d17:f04d604e4eaf6997",
            ),
            Case(
                name = "url-as-guid-not-canonicalized",
                guid = "https://Example.COM/post/?utm_source=x",
                link = "https://example.com/post",
                title = "Title",
                expectedDedupKey = "https://Example.COM/post/?utm_source=x",
                expectedArticleId = "art:feed:7a775db75c1d6d17:80a7ed5b7e07db25",
            ),
            Case(
                name = "query-special-chars",
                guid = "",
                link = "https://example.com/search?q=a*b~c&k=v",
                title = "Title",
                expectedDedupKey = "https://example.com/search?k=v&q=a%2Ab~c",
                expectedArticleId = "art:feed:7a775db75c1d6d17:aa2c09e3b69c4973",
            ),
        )

        for (c in cases) {
            val dk = RssIdentity.articleDeduplicationKey(c.guid, c.link, c.title)
            assertEquals("${c.name} dedupKey", c.expectedDedupKey, dk)
            val id = RssIdentity.articleId(feedId, dk)
            assertEquals("${c.name} articleId", c.expectedArticleId, id)
        }
    }
}
