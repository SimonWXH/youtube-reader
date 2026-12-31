package com.simon.youtubereader.ui.rss

import com.simon.youtubereader.data.AiCacheStore
import com.simon.youtubereader.data.AiClient
import com.simon.youtubereader.data.AiProviderId
import com.simon.youtubereader.data.AiReadingDefaults
import com.simon.youtubereader.data.AiSettings
import com.simon.youtubereader.data.AiTransport
import kotlinx.coroutines.runBlocking
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File

class ArticleSummaryGateTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    private val settings = AiSettings(provider = AiProviderId.DEEPSEEK, deepSeekApiKey = "test-key")

    /** Counts chat requests and answers with a fixed summary. */
    private class CountingClient {
        var calls = 0
        val client = AiClient(
            transport = object : AiTransport {
                override fun postJson(url: String, headers: Map<String, String>, jsonBody: String): AiTransport.HttpResult {
                    calls++
                    val reply = JSONObject().put(
                        "choices",
                        JSONArray().put(
                            JSONObject().put(
                                "message",
                                JSONObject().put("role", "assistant").put("content", "核心摘要"),
                            ),
                        ),
                    )
                    return AiTransport.HttpResult(200, reply.toString())
                }
            },
        )
    }

    private fun cache() = AiCacheStore(File(tempFolder.root, "ai_cache.json"))

    @Test
    fun thresholdIsInclusiveAt800Tokens() {
        // One non-ASCII character is one token; 4 ASCII non-space characters are one token.
        assertEquals(800, AiReadingDefaults.SUMMARY_MIN_TOKENS)
        assertFalse(AiReadingDefaults.shouldAutoSummarize("文".repeat(799)))
        assertTrue(AiReadingDefaults.shouldAutoSummarize("文".repeat(800)))
        assertFalse(AiReadingDefaults.shouldAutoSummarize("a".repeat(3196)))
        assertTrue(AiReadingDefaults.shouldAutoSummarize("a".repeat(3200)))
    }

    @Test
    fun shortRssArticleDoesNotRequestOrShowPanel() {
        val body = "短".repeat(799)
        assertFalse(ArticleSummaryGate.showsPanel(true, body, isReadLater = false, manualRequested = false))
        assertFalse(
            ArticleSummaryGate.shouldRequest(
                aiConfigured = true,
                body = body,
                isReadLater = false,
                manualRequested = false,
                force = false,
                hasSummary = false,
            ),
        )

        val fake = CountingClient()
        val store = cache()
        if (ArticleSummaryGate.shouldRequest(true, body, false, false, force = false, hasSummary = false)) {
            runBlocking { fake.client.summarizeArticle(settings, store, "rss", "art-short", "Title", body) }
        }
        assertEquals(0, fake.calls)
        assertNull(runBlocking { store.getSummary("rss", "art-short") })
    }

    @Test
    fun articleAt800TokensRequestsAndShowsPanelAutomatically() {
        val body = "长".repeat(800)
        assertTrue(ArticleSummaryGate.showsPanel(true, body, isReadLater = false, manualRequested = false))
        assertTrue(
            ArticleSummaryGate.shouldRequest(
                aiConfigured = true,
                body = body,
                isReadLater = false,
                manualRequested = false,
                force = false,
                hasSummary = false,
            ),
        )
        assertFalse(ArticleSummaryGate.offersManualAction(true, body, isReadLater = false, manualRequested = false))

        val fake = CountingClient()
        val outcome = runBlocking {
            fake.client.summarizeArticle(settings, cache(), "rss", "art-long", "Title", body)
        }
        assertEquals(1, fake.calls)
        assertFalse(outcome.fromCache)
        assertEquals("核心摘要", outcome.record.summary)
    }

    @Test
    fun fullTextArrivingPastThresholdTriggersSummaryAfterShortFeed() {
        val feedBody = "短".repeat(200)
        val fullBody = "长".repeat(900)
        val fake = CountingClient()
        val store = cache()

        // Opening the short feed body stays quiet.
        assertFalse(
            ArticleSummaryGate.shouldRequest(true, feedBody, false, false, force = false, hasSummary = false),
        )

        // The extracted full text replaces the body: the hash changes, state resets, and the gate opens.
        assertNotEquals(
            AiReadingDefaults.summaryContentHash("Title", feedBody),
            AiReadingDefaults.summaryContentHash("Title", fullBody),
        )
        assertTrue(ArticleSummaryGate.showsPanel(true, fullBody, isReadLater = false, manualRequested = false))
        assertTrue(
            ArticleSummaryGate.shouldRequest(
                aiConfigured = true,
                body = fullBody,
                isReadLater = false,
                manualRequested = false,
                force = false,
                hasSummary = false,
            ),
        )
        val outcome = runBlocking {
            fake.client.summarizeArticle(settings, store, "rss", "art-cross", "Title", fullBody)
        }
        assertEquals(1, fake.calls)
        assertFalse(outcome.fromCache)
    }

    @Test
    fun manualActionOnShortRssArticleRequestsSummaryAndShowsPanel() {
        val body = "短".repeat(200)
        assertTrue(ArticleSummaryGate.offersManualAction(true, body, isReadLater = false, manualRequested = false))
        assertFalse(ArticleSummaryGate.offersManualAction(false, body, isReadLater = false, manualRequested = false))
        assertFalse(ArticleSummaryGate.offersManualAction(true, "   ", isReadLater = false, manualRequested = false))
        assertFalse(ArticleSummaryGate.offersManualAction(true, body, isReadLater = true, manualRequested = false))

        // Before the tap there is no panel; after the tap the panel shows and the request goes out.
        assertFalse(ArticleSummaryGate.showsPanel(true, body, isReadLater = false, manualRequested = false))
        assertTrue(ArticleSummaryGate.showsPanel(true, body, isReadLater = false, manualRequested = true))
        assertTrue(
            ArticleSummaryGate.shouldRequest(
                aiConfigured = true,
                body = body,
                isReadLater = false,
                manualRequested = true,
                force = false,
                hasSummary = false,
            ),
        )
        assertFalse(ArticleSummaryGate.offersManualAction(true, body, isReadLater = false, manualRequested = true))

        val fake = CountingClient()
        val outcome = runBlocking {
            fake.client.summarizeArticle(settings, cache(), "rss", "art-manual", "Title", body)
        }
        assertEquals(1, fake.calls)
        assertEquals("核心摘要", outcome.record.summary)
    }

    @Test
    fun cachedShortArticleStaysHiddenByDefaultAndManualActionReusesCache() {
        val body = "短".repeat(300)
        val fake = CountingClient()
        val store = cache()
        runBlocking { fake.client.summarizeArticle(settings, store, "rss", "art-cached", "Title", body) }
        assertEquals(1, fake.calls)

        // Default view hides the panel and sends no request, but the cache entry is kept.
        assertFalse(ArticleSummaryGate.showsPanel(true, body, isReadLater = false, manualRequested = false))
        assertFalse(
            ArticleSummaryGate.shouldRequest(true, body, false, false, force = false, hasSummary = false),
        )
        assertNotNull(runBlocking { store.getSummary("rss", "art-cached") })

        // The manual action serves the cached summary without spending another request.
        assertTrue(ArticleSummaryGate.shouldRequest(true, body, false, true, force = false, hasSummary = false))
        val outcome = runBlocking {
            fake.client.summarizeArticle(settings, store, "rss", "art-cached", "Title", body)
        }
        assertTrue(outcome.fromCache)
        assertEquals("核心摘要", outcome.record.summary)
        assertEquals(1, fake.calls)
    }

    @Test
    fun readLaterKeepsSummarizingAnyNonBlankBody() {
        val short = "短".repeat(20)
        assertTrue(ArticleSummaryGate.autoSummarize(short, isReadLater = true))
        assertTrue(ArticleSummaryGate.showsPanel(true, short, isReadLater = true, manualRequested = false))
        assertTrue(ArticleSummaryGate.shouldRequest(true, short, true, false, force = false, hasSummary = false))
        assertFalse(ArticleSummaryGate.offersManualAction(true, short, isReadLater = true, manualRequested = false))
        assertFalse(ArticleSummaryGate.showsPanel(true, "   ", isReadLater = true, manualRequested = false))
    }

    @Test
    fun autoLongSettingGatesAutomaticPanelWhileManualToggleStillWorks() {
        val longBody = "文".repeat(1200)
        assertTrue(ArticleSummaryGate.autoSummarize(longBody, isReadLater = false))
        assertFalse(ArticleSummaryGate.autoSummarize(longBody, isReadLater = false, autoLongEnabled = false))
        assertFalse(
            ArticleSummaryGate.showsPanel(
                true,
                longBody,
                isReadLater = false,
                manualRequested = false,
                autoLongEnabled = false,
            ),
        )
        assertTrue(
            ArticleSummaryGate.showsPanel(
                true,
                longBody,
                isReadLater = false,
                manualRequested = true,
                autoLongEnabled = false,
            ),
        )
        assertFalse(
            ArticleSummaryGate.shouldRequest(
                true,
                longBody,
                false,
                false,
                force = false,
                hasSummary = false,
                autoLongEnabled = false,
            ),
        )
        assertTrue(
            ArticleSummaryGate.shouldRequest(
                true,
                longBody,
                false,
                true,
                force = false,
                hasSummary = false,
                autoLongEnabled = false,
            ),
        )
    }
}
