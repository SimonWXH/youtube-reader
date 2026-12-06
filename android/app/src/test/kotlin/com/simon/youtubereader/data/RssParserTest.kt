package com.simon.youtubereader.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.nio.charset.Charset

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

        val parsed = RssParser.parse(xml.encodeToByteArray(), null, feedId, "Custom Feed", "https://example.com/feed.xml", "")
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

        val parsed = RssParser.parse(xml.encodeToByteArray(), null, feedId, "", "https://example.com/feed.xml", "")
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

    @Test
    fun parsesRss10RdfItemsThatAreSiblingsOfChannel() {
        val xml = """
            <?xml version="1.0" encoding="utf-8"?>
            <rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"
                     xmlns="http://purl.org/rss/1.0/"
                     xmlns:dc="http://purl.org/dc/elements/1.1/">
              <channel rdf:about="https://example.com/">
                <title>RDF Feed</title>
              </channel>
              <item rdf:about="https://example.com/1">
                <title>One</title>
                <link>https://example.com/1</link>
                <dc:date>2026-12-04T08:00:00Z</dc:date>
              </item>
            </rdf:RDF>
        """.trimIndent()

        val parsed = RssParser.parse(xml.encodeToByteArray(), null, feedId, "", "https://example.com/feed.xml", "")
        assertEquals("RDF Feed", parsed.title)
        assertEquals(1, parsed.articles.size)
        val art = parsed.articles.single()
        assertEquals("art:feed:7a775db75c1d6d17:f2f9784142e4d11e", art.id)
        assertEquals("One", art.title)
        assertEquals("https://example.com/1", art.link)
        assertEquals("2026-12-04T08:00:00Z", art.publishedAt)
    }

    @Test
    fun resolvesRelativeItemLinksAndHeroImagesAgainstSiteUrl() {
        val xml = """
            <?xml version="1.0" encoding="UTF-8"?>
            <rss version="2.0">
            <channel>
              <title>Relative Links Blog</title>
              <link>https://example.com/blog/</link>
              <item>
                <title>Post with relative link</title>
                <link>/blog/post/1</link>
                <description><![CDATA[<p>Body text.</p><img src="cover.png" alt="cover">]]></description>
              </item>
              <item>
                <title>Post with dot-relative link</title>
                <link>post/2</link>
              </item>
            </channel>
            </rss>
        """.trimIndent()

        val parsed = RssParser.parse(xml.encodeToByteArray(), null, feedId, "", "https://example.com/feed.xml", "")
        assertEquals(
            listOf("https://example.com/blog/post/1", "https://example.com/blog/post/2"),
            parsed.articles.map { it.link },
        )
        val first = parsed.articles.first()
        assertEquals("art:feed:7a775db75c1d6d17:bef8d1064f359a80", first.id)
        assertEquals("https://example.com/blog/post/cover.png", first.heroImageUrl)

        val mirrored = RssParser.parse(xml.encodeToByteArray(), null, feedId, "", "https://example.com/feed.xml", "https://mirror.example.com/")
        assertEquals(
            listOf("https://mirror.example.com/blog/post/1", "https://mirror.example.com/post/2"),
            mirrored.articles.map { it.link },
        )
    }

    @Test
    fun resolvesRelativeAtomEntryLinkAgainstFeedUrl() {
        val xml = """
            <feed xmlns="http://www.w3.org/2005/Atom">
              <title>Atom</title>
              <entry>
                <id>tag:example.com,2026:2</id>
                <title>Entry</title>
                <link rel="alternate" href="posts/2" />
              </entry>
            </feed>
        """.trimIndent()

        val parsed = RssParser.parse(xml.encodeToByteArray(), null, feedId, "", "https://example.com/atom.xml", "")
        assertEquals("https://example.com/posts/2", parsed.articles.single().link)
    }

    @Test
    fun decodesBodyUsingTheXmlDeclarationCharset() {
        val xml = """
            <?xml version="1.0" encoding="gbk"?>
            <rss version="2.0"><channel><title>中文订阅</title><item><guid>g1</guid><title>标题</title></item></channel></rss>
        """.trimIndent()

        val parsed = RssParser.parse(
            xml.toByteArray(Charset.forName("GBK")),
            null,
            feedId,
            "",
            "https://example.com/feed.xml",
            "",
        )
        assertEquals("中文订阅", parsed.title)
        assertEquals("标题", parsed.articles.single().title)
    }

    @Test
    fun decodesBodyUsingTheContentTypeCharsetWhenUndeclared() {
        val xml = """<rss version="2.0"><channel><title>café</title></channel></rss>"""

        val parsed = RssParser.parse(
            xml.toByteArray(Charset.forName("ISO-8859-1")),
            "ISO-8859-1",
            feedId,
            "",
            "https://example.com/feed.xml",
            "",
        )
        assertEquals("café", parsed.title)
    }

    @Test(expected = RssUnsupportedFormatException::class)
    fun reportsJsonFeedAsUnsupportedFormat() {
        RssParser.parse(
            """{"version":"https://jsonfeed.org/version/1.1","title":"JSON Feed","items":[]}""".toByteArray(),
            null,
            feedId,
            "",
            "https://example.com/feed.json",
            "",
        )
    }

    @Test(expected = RssParseException::class)
    fun throwsOnMalformedXml() {
        RssParser.parse("<rss><channel><item><title>unclosed".toByteArray(), null, feedId, "Broken", "https://example.com/feed.xml", "")
    }

    @Test(expected = RssParseException::class)
    fun throwsOnUnsupportedRootElement() {
        RssParser.parse("<html><body>Not a feed</body></html>".toByteArray(), null, feedId, "Html", "https://example.com/feed.xml", "")
    }
}
