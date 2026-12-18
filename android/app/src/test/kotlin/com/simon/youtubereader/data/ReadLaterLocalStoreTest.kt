package com.simon.youtubereader.data

import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File
import java.nio.file.Files

/** Page bodies and local notes stay in the app-private cache, never in the sync file. */
class ReadLaterLocalStoreTest {

    private fun tempDir(): File = Files.createTempDirectory("folio-read-later-test").toFile()

    @Test
    fun extractionAndLocalNotesSurviveAStoreReload() = runBlocking {
        val dir = tempDir()
        try {
            val file = File(dir, ReadLaterLocalStore.CACHE_FILE_NAME)
            val store = ReadLaterLocalStore(file)
            val saved = store.saveExtraction(
                ReadLaterExtraction(
                    itemId = "later:abc",
                    url = "https://example.com/a",
                    title = "Page A",
                    sanitizedHtml = "<p>Readable body</p>",
                    baseUrl = "https://example.com/a",
                    author = "Author",
                    datePublished = "2026-12-08T06:13:39Z",
                    leadImageUrl = "https://example.com/lead.jpg",
                    excerpt = "Short excerpt",
                    wordCount = 350,
                    fetchedAt = 1000,
                ),
            )
            assertTrue(saved.succeeded())
            store.saveLocalNote("hl:1", "  my private note  ")

            val reloaded = ReadLaterLocalStore(file)
            assertEquals(saved, reloaded.getExtraction("later:abc"))
            assertEquals(mapOf("hl:1" to "my private note"), reloaded.localNotesSnapshot())
            assertEquals("later:abc", reloaded.getExtractionByUrl("https://example.com/a")?.itemId)

            reloaded.saveLocalNote("hl:1", "")
            assertTrue(reloaded.localNotesSnapshot().isEmpty())
            assertNull(reloaded.getExtractionByUrl("https://example.com/missing"))
            assertTrue(file.readText().contains("Readable body"))
        } finally {
            dir.deleteRecursively()
        }
    }

    @Test
    fun failedRetryKeepsAnEarlierReadableBody() = runBlocking {
        val dir = tempDir()
        try {
            val store = ReadLaterLocalStore(File(dir, ReadLaterLocalStore.CACHE_FILE_NAME))
            store.saveExtraction(
                ReadLaterExtraction(
                    itemId = "later:keep",
                    url = "https://example.com/keep",
                    title = "Keep",
                    sanitizedHtml = "<p>Earlier body</p>",
                    baseUrl = "https://example.com/keep",
                    wordCount = 120,
                    fetchedAt = 1000,
                ),
            )
            val failed = store.saveExtraction(
                ReadLaterExtraction(
                    itemId = "later:keep",
                    url = "https://example.com/keep",
                    title = "Keep",
                    fetchedAt = 2000,
                    errorKind = RssRepository.EXTRACTION_ERROR_FETCH,
                    retryAfterAt = 5000,
                ),
            )
            assertFalse(failed.succeeded())
            assertEquals("<p>Earlier body</p>", failed.sanitizedHtml)
            assertEquals(RssRepository.EXTRACTION_ERROR_FETCH, failed.errorKind)
            assertEquals(5000L, failed.retryAfterAt)
            assertEquals(2000L, failed.fetchedAt)
        } finally {
            dir.deleteRecursively()
        }
    }

    @Test
    fun repositoryAdaptsSavedPageToTheSharedReader() {
        val item = ReadLaterIdentity.newItem(
            "https://example.com/page",
            "Saved title",
            ReadLaterSource.RAINDROP,
            now = 1000,
        )!!
        val extracted = ReadLaterExtraction(
            itemId = item.id,
            url = item.url,
            title = "Extracted title",
            sanitizedHtml = "<p>Body</p>",
            baseUrl = "https://example.com/page",
            author = "Jane",
            datePublished = "2026-12-08",
            leadImageUrl = "https://example.com/lead.jpg",
            excerpt = "Excerpt",
            wordCount = 220,
            fetchedAt = 2000,
        )
        val article = ReadLaterRepository.toArticleItem(item, extracted)
        assertEquals(item.id, article.id)
        assertEquals("Saved title", article.title)
        assertEquals("example.com", article.sourceTitle)
        assertEquals(item.url, article.link)
        assertEquals("Jane", article.author)
        assertEquals("<p>Body</p>", article.renderedHtml)
        assertEquals("extracted", article.renderedSource)
        assertEquals(extracted.baseUrl, article.baseUrl)
        assertEquals("https://example.com/lead.jpg", article.heroImageUrl)

        val failed = ReadLaterRepository.toArticleItem(
            item,
            ReadLaterExtraction(
                itemId = item.id,
                url = item.url,
                fetchedAt = 3000,
                errorKind = RssRepository.EXTRACTION_ERROR_FETCH,
            ),
        )
        assertEquals("read-later", failed.renderedSource)
        assertEquals("", failed.renderedHtml)
        assertEquals(RssRepository.EXTRACTION_ERROR_FETCH, failed.errorKind)
        assertNotNull(failed.link)
    }
}
