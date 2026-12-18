package com.simon.youtubereader.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Raindrop CSV and Netscape bookmark imports follow `core/read_later_import.go`. */
class ReadLaterImportTest {

    @Test
    fun raindropCsvImportsCanonicalDedupedItems() {
        val csv = "\uFEFFid,title,note,excerpt,url,folder,tags,created,cover,highlights,favorite\n" +
            "101,\"A Layman Thinks About AI\",my note,\"An excerpt, with a comma\"," +
            "https://example.com/ai?utm_source=raindrop,Articles,\"AI, deep-dive\",2026-12-08T06:13:39.413Z,,\"first\",true\n" +
            "102,Duplicate copy,same page,,https://example.com/ai/,Articles,,2026-12-09T00:00:00Z,,,false\n" +
            "103,Bad link,,,javascript:alert(1),Articles,,2026-12-09T00:00:00Z,,,false\n" +
            "104,Second page,,,https://example.org/two,Reading,,2026-12-10,cover.jpg,,false\n"

        val result = ReadLaterImport.parse("raindrop.csv", csv)
        assertNotNull(result)
        assertEquals("csv", result!!.format)
        assertEquals(2, result.items.size)
        assertEquals(1, result.skipped)

        val first = result.items[0]
        assertEquals(ReadLaterSource.RAINDROP, first.source)
        assertEquals("https://example.com/ai", first.url)
        assertEquals("A Layman Thinks About AI", first.title)
        assertEquals("later:${RssIdentity.sha256PrefixHex("https://example.com/ai")}", first.id)
        assertTrue(first.starred)
        assertEquals(1796710419413L, first.createdAt)
        assertEquals(first.createdAt, first.starredAt)
        assertEquals(first.createdAt, first.updatedAt)

        val second = result.items[1]
        assertEquals("Second page", second.title)
        assertEquals(1796860800000L, second.createdAt)
        assertEquals(false, second.starred)
    }

    @Test
    fun netscapeBookmarksHtmlImportsRaindropItems() {
        val html = """
            <!DOCTYPE NETSCAPE-Bookmark-file-1>
            <DL><p>
              <DT><A HREF="https://example.com/one?utm_source=x&amp;fbclid=z" ADD_DATE="1700000000" DATA-FAVORITE="true">First &amp; Best</A>
              <DT><A HREF="https://example.com/one" ADD_DATE="1700000001">Duplicate</A>
              <DT><A HREF="mailto:someone@example.com" ADD_DATE="1700000002">Mail</A>
              <DT><A HREF="https://example.org/second" ADD_DATE="1700000003">Second page</A>
            </DL>
        """.trimIndent()

        val result = ReadLaterImport.parse("bookmarks.html", html)
        assertNotNull(result)
        assertEquals("html", result!!.format)
        assertEquals(2, result.items.size)
        assertEquals(1, result.skipped)

        val first = result.items[0]
        assertEquals("First & Best", first.title)
        assertEquals("https://example.com/one", first.url)
        assertTrue(first.starred)
        assertEquals(1_700_000_000_000L, first.createdAt)
        assertEquals(1_700_000_000_000L, first.starredAt)

        val second = result.items[1]
        assertEquals("Second page", second.title)
        assertEquals("https://example.org/second", second.url)
        assertEquals(false, second.starred)
        assertEquals(1_700_000_003_000L, second.createdAt)
    }

    @Test
    fun unknownFormatsAreNotImports() {
        assertNull(ReadLaterImport.parse("notes.txt", "just some text"))
        assertNull(ReadLaterImport.parse("empty.csv", ""))
    }
}
