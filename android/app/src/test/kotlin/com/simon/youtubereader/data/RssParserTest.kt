package com.simon.youtubereader.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class RssParserTest {

    private val feedId = "feed:7a775db75c1d6d17"

    @Test
    fun parsesRss20WithFieldsAndHeroImage() {
        val xml = """
            <?xml version="1.0" encoding="UTF-8"?>
            <rss version="2.0" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:media="http://search.yahoo.com/mrss/">
              <channel>
                <title>Example RSS</title>
                <item>
                  <guid>guid-123</guid>
                  <title>Hello &amp; World</title>
                  <link>https://example.com/hello</link>
                  <dc:creator>Alice</dc:creator>
                  <pubDate>Sun, 06 Dec 2026 01:00:00 +0000</pubDate>
                  <description>&lt;p&gt;Summary &lt;b&gt;text&lt;/b&gt; here.&lt;/p&gt;</description>
                  <media:thumbnail url="https://example.com/hero.jpg" />
                </item>
                <item>
                  <guid>guid-123</guid>
                  <title>Duplicate GUID</title>
                  <link>https://example.com/dup</link>
                </item>
              </channel>
            </rss>
        """.trimIndent()

        val parsed = RssParser.parse(xml, feedId, "Custom Feed")
        assertEquals("Example RSS", parsed.title)
        assertEquals(1, parsed.articles.size)
        val art = parsed.articles.single()
        assertEquals("art:feed:7a775db75c1d6d17:7e49cadf3ac96645", art.id)
        assertEquals("Custom Feed", art.sourceTitle)
        assertEquals("Hello & World", art.title)
        assertEquals("https://example.com/hello", art.link)
        assertEquals("Alice", art.author)
        assertEquals("2026-12-06T01:00:00Z", art.publishedAt)
        assertTrue(art.publishedAtMillis > 0L)
        assertEquals("Summary text here.", art.summary)
        assertEquals("https://example.com/hero.jpg", art.heroImageUrl)
    }

    @Test
    fun parsesAtomFeedWithAlternateLinkAndImgHero() {
        val xml = """
            <?xml version="1.0" encoding="utf-8"?>
            <feed xmlns="http://www.w3.org/2005/Atom">
              <title>Atom Feed</title>
              <entry>
                <id>tag:example.com,2026:post-1</id>
                <title>Atom Entry</title>
                <link rel="self" href="https://example.com/self" />
                <link rel="alternate" href="https://example.com/posts/1" />
                <published>2026-12-05T12:30:00+02:00</published>
                <author><name>Bob</name></author>
                <content type="html">&lt;img src="/images/cover.png" /&gt;&lt;p&gt;Atom body.&lt;/p&gt;</content>
              </entry>
            </feed>
        """.trimIndent()

        val parsed = RssParser.parse(xml, feedId, "")
        assertEquals("Atom Feed", parsed.title)
        assertEquals(1, parsed.articles.size)
        val art = parsed.articles.single()
        assertEquals("Atom Feed", art.sourceTitle)
        assertEquals("Atom Entry", art.title)
        assertEquals("https://example.com/posts/1", art.link)
        assertEquals("Bob", art.author)
        assertEquals("2026-12-05T10:30:00Z", art.publishedAt)
        assertEquals("Atom body.", art.summary)
        assertEquals("https://example.com/images/cover.png", art.heroImageUrl)
    }

    @Test(expected = RssParseException::class)
    fun throwsOnMalformedXml() {
        RssParser.parse("<rss><channel><item><title>unclosed", feedId, "Broken")
    }

    @Test(expected = RssParseException::class)
    fun throwsOnUnsupportedRootElement() {
        RssParser.parse("<html><body>Not a feed</body></html>", feedId, "Html")
    }
}
