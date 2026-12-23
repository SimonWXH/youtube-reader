package com.simon.youtubereader.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class DiagLogTest {
    @Test
    fun ringBufferWrapsAndClears() {
        val log = DiagLog(capacity = 3)
        log.record("rss", "refresh_done", counts = mapOf("feeds" to 4))
        log.record("yt", "refresh_done", counts = mapOf("videos" to 5))
        log.record("weread", "sync_done", counts = mapOf("books" to 12))
        log.record("readlater", "reload_done", counts = mapOf("items" to 7))

        val entries = log.entries()
        assertEquals(3, entries.size)
        assertEquals("yt", entries[0].module)
        assertEquals("weread", entries[1].module)
        assertEquals("readlater", entries[2].module)

        val text = log.formatText()
        assertTrue(text.contains("[yt] refresh_done"))
        assertTrue(text.contains("books=12"))

        log.clear()
        assertEquals(0, log.size())
        assertEquals("", log.formatText())
    }

    @Test
    fun sanitizesSensitiveKeysAndValues() {
        val log = DiagLog(capacity = 10)
        log.recordSafe(
            module = "auth",
            event = "sync_check",
            errorType = "http_401",
            fields = mapOf(
                "cookie" to "wr_skey=secret123; wr_vid=999",
                "api_key" to "AIzaSyDummySecretKeyValue123456789",
                "ai_key" to "sk-1234567890abcdef123456",
                "token" to "Bearer eyJhbGciOiJIUzI1NiJ9.payload",
                "note" to "private highlight note",
                "highlight" to "private highlight quote",
                "body" to "article body content",
                "items_count" to "3",
                "status" to "ok",
                "leak_bearer" to "Bearer secret-value-xyz",
                "leak_cookie" to "wr_skey=abc123def456",
                "leak_sk" to "sk-abcdef1234567890",
                "leak_opaque" to "abcdefghijklmnopqrstuvwxyz0123456789",
            ),
        )

        val text = log.formatText()
        val forbidden = listOf(
            "secret123",
            "AIzaSyDummySecretKeyValue123456789",
            "sk-1234567890abcdef123456",
            "eyJhbGciOiJIUzI1NiJ9",
            "private highlight note",
            "private highlight quote",
            "article body content",
            "secret-value-xyz",
            "abc123def456",
            "sk-abcdef1234567890",
            "abcdefghijklmnopqrstuvwxyz0123456789",
        )
        for (bad in forbidden) {
            assertFalse("leaked $bad in $text", text.contains(bad))
        }
        assertTrue(text.contains("items_count=3"))
        assertTrue(text.contains("status=ok"))
        assertTrue(text.contains("[redacted]"))
    }
}
