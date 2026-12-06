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
            "" to "",
        )
        for ((input, expected) in cases) {
            assertEquals("canonicalUrl($input)", expected, RssIdentity.canonicalUrl(input))
        }
    }

    @Test
    fun feedIdMatchesMacOsGoClient() {
        assertEquals("feed:7a775db75c1d6d17", RssIdentity.feedId("https://example.com/feed.xml"))
        assertEquals("feed:027efd3619b74e8e", RssIdentity.feedId("http://example.com/rss"))
        assertEquals("feed:6eaf402c6927f9fb", RssIdentity.feedId("https://daringfireball.net/feeds/main"))
        assertEquals("feed:e3b0c44298fc1c14", RssIdentity.feedId(""))
    }

    @Test
    fun articleIdMatchesMacOsGoClientAcrossAwkwardCases() {
        val feedId = RssIdentity.feedId(RssIdentity.canonicalUrl("https://example.com/feed.xml"))
        assertEquals("feed:7a775db75c1d6d17", feedId)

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
