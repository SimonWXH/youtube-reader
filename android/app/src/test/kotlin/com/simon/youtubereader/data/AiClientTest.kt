package com.simon.youtubereader.data

import kotlinx.coroutines.runBlocking
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.io.IOException

class AiClientTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    private val fakeOpenCodeKey = "sk-test-opencode-key-0000"
    private val fakeDeepSeekKey = "sk-test-deepseek-key-1111"

    @Test
    fun openCodeGoAndDeepSeekRouteToExpectedEndpointsAndHeaders() = runBlocking {
        val requests = mutableListOf<Triple<String, Map<String, String>, JSONObject>>()
        val transport = object : AiTransport {
            override fun postJson(url: String, headers: Map<String, String>, jsonBody: String): AiTransport.HttpResult {
                val payload = JSONObject(jsonBody)
                requests += Triple(url, headers, payload)
                val reply = JSONObject().apply {
                    put("model", payload.getString("model"))
                    put(
                        "choices",
                        JSONArray().put(
                            JSONObject().put(
                                "message",
                                JSONObject().put("role", "assistant").put("content", "ok"),
                            ),
                        ),
                    )
                }
                return AiTransport.HttpResult(200, reply.toString())
            }
        }
        val client = AiClient(transport = transport, sessionIdFactory = { "ses_test123" })

        val ocSettings = AiSettings(
            provider = AiProviderId.OPENCODE_GO,
            openCodeGoApiKey = fakeOpenCodeKey,
        )
        val ocResp = client.chat(ocSettings, listOf(AiMessage("user", "hello")))
        assertEquals(AiProviderId.OPENCODE_GO, ocResp.provider)
        assertEquals("kimi-k3", ocResp.model)
        assertEquals("https://opencode.ai/inference/go/openai/v1/chat/completions", requests[0].first)
        assertEquals("Bearer $fakeOpenCodeKey", requests[0].second["Authorization"])
        assertEquals("ses_test123", requests[0].second["x-opencode-session"])

        val dsSettings = AiSettings(
            provider = AiProviderId.DEEPSEEK,
            deepSeekApiKey = fakeDeepSeekKey,
        )
        val dsResp = client.chat(dsSettings, listOf(AiMessage("user", "hello")))
        assertEquals(AiProviderId.DEEPSEEK, dsResp.provider)
        assertEquals("deepseek-chat", dsResp.model)
        assertEquals("https://api.deepseek.com/chat/completions", requests[1].first)
        assertEquals("Bearer $fakeDeepSeekKey", requests[1].second["Authorization"])
        assertFalse(requests[1].second.containsKey("x-opencode-session"))
    }

    @Test
    fun errorMessagesRedactApiKeyAndMissingKeyThrows() = runBlocking {
        val client = AiClient(
            transport = object : AiTransport {
                override fun postJson(url: String, headers: Map<String, String>, jsonBody: String): AiTransport.HttpResult {
                    return AiTransport.HttpResult(
                        401,
                        """{"error":{"message":"invalid key $fakeDeepSeekKey rejected"}}""",
                    )
                }
            },
        )

        var missingThrown = false
        try {
            client.chat(AiSettings(provider = AiProviderId.DEEPSEEK), listOf(AiMessage("user", "hi")))
        } catch (_: AiMissingKeyException) {
            missingThrown = true
        }
        assertTrue(missingThrown)

        var redactedMsg = ""
        try {
            client.chat(
                AiSettings(provider = AiProviderId.DEEPSEEK, deepSeekApiKey = fakeDeepSeekKey),
                listOf(AiMessage("user", "hi")),
            )
        } catch (e: AiException) {
            redactedMsg = e.message.orEmpty()
        }
        assertTrue(redactedMsg.contains("HTTP 401"))
        assertTrue(redactedMsg.contains("[REDACTED]"))
        assertFalse(redactedMsg.contains(fakeDeepSeekKey))
    }

    @Test
    fun summarizeArticleCachesPermanentlySupportsRegenerateAndPurgesMissing() = runBlocking {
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
                                JSONObject().put("role", "assistant").put("content", "摘要版本 #$calls"),
                            ),
                        ),
                    )
                    return AiTransport.HttpResult(200, reply.toString())
                }
            },
        )
        val cacheFile = File(tempFolder.root, "ai_cache.json")
        val cache = AiCacheStore(cacheFile)
        val settings = AiSettings(provider = AiProviderId.DEEPSEEK, deepSeekApiKey = fakeDeepSeekKey)

        // First open: hits network and caches.
        val first = client.summarizeArticle(settings, cache, "rss", "art-1", "Title", "Body paragraph.")
        assertFalse(first.fromCache)
        assertEquals("摘要版本 #1", first.record.summary)
        assertEquals(1, calls)

        // Reopen (even with a fresh AiCacheStore instance): hits disk cache with 0 calls.
        val reopenedCache = AiCacheStore(cacheFile)
        val second = client.summarizeArticle(settings, reopenedCache, "rss", "art-1", "Title", "Body paragraph.")
        assertTrue(second.fromCache)
        assertEquals("摘要版本 #1", second.record.summary)
        assertEquals(1, calls)

        // Regenerate: forces network call and replaces cache.
        val regen = client.summarizeArticle(
            settings,
            reopenedCache,
            "rss",
            "art-1",
            "Title",
            "Body paragraph.",
            force = true,
        )
        assertFalse(regen.fromCache)
        assertEquals("摘要版本 #2", regen.record.summary)
        assertEquals(2, calls)

        // Add art-2, then purge art-1 -> only art-2 remains.
        client.summarizeArticle(settings, reopenedCache, "rss", "art-2", "Title 2", "Body 2")
        reopenedCache.retainSummaries("rss", setOf("art-2"))
        assertNull(reopenedCache.getSummary("rss", "art-1"))
        assertNotNull(reopenedCache.getSummary("rss", "art-2"))
    }

    @Test
    fun translateTextsCachesParagraphsSupportsCustomPromptAndRetriesMalformedJson() = runBlocking {
        var calls = 0
        val client = AiClient(
            transport = object : AiTransport {
                override fun postJson(url: String, headers: Map<String, String>, jsonBody: String): AiTransport.HttpResult {
                    calls++
                    val payload = JSONObject(jsonBody)
                    val msgs = payload.getJSONArray("messages")
                    val system = msgs.getJSONObject(0).getString("content")
                    val content = when {
                        calls == 1 -> "这里有点前言，然后是：\n```json\n[\"第一段译文\", \"第二段译文\"]\n```"
                        calls == 2 -> "not-a-json-array"
                        calls == 3 -> "[\"第三段译文\"]"
                        system.contains("口语化") -> "[\"口语第三段\"]"
                        else -> throw IOException("unexpected call")
                    }
                    val reply = JSONObject().put(
                        "choices",
                        JSONArray().put(
                            JSONObject().put(
                                "message",
                                JSONObject().put("role", "assistant").put("content", content),
                            ),
                        ),
                    )
                    return AiTransport.HttpResult(200, reply.toString())
                }
            },
        )
        val cache = AiCacheStore(File(tempFolder.root, "ai_cache.json"))
        val defaultSettings = AiSettings(provider = AiProviderId.DEEPSEEK, deepSeekApiKey = fakeDeepSeekKey)

        // Call 1: translates two paragraphs (tolerates prose + fenced JSON).
        val r1 = client.translateTexts(defaultSettings, cache, listOf("Paragraph 1", "Paragraph 2"))
        assertEquals(listOf("第一段译文", "第二段译文"), r1)
        assertEquals(1, calls)

        // Call 2: Paragraph 2 is cached, Paragraph 3 hits retry once after malformed response.
        val r2 = client.translateTexts(defaultSettings, cache, listOf("Paragraph 2", "Paragraph 3"))
        assertEquals(listOf("第二段译文", "第三段译文"), r2)
        assertEquals(3, calls)

        // Call 3: custom prompt uses separate cache namespace.
        val customSettings = defaultSettings.copy(translationPrompt = "请用口语化中文翻译")
        val r3 = client.translateTexts(customSettings, cache, listOf("Paragraph 3"))
        assertEquals(listOf("口语第三段"), r3)
        assertEquals(4, calls)
    }
}
