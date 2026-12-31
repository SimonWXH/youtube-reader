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

    @Test
    fun simplifiedChineseTextsSkipTranslationWhileTraditionalAndEnglishStillTranslate() = runBlocking {
        val requests = mutableListOf<JSONObject>()
        val client = AiClient(
            transport = object : AiTransport {
                override fun postJson(url: String, headers: Map<String, String>, jsonBody: String): AiTransport.HttpResult {
                    val payload = JSONObject(jsonBody)
                    requests += payload
                    val input = JSONArray(payload.getJSONArray("messages").getJSONObject(1).getString("content"))
                    val out = JSONArray()
                    for (i in 0 until input.length()) out.put("译：" + input.getString(i))
                    val choice = JSONObject().put(
                        "message",
                        JSONObject().put("role", "assistant").put("content", out.toString()),
                    )
                    val reply = JSONObject()
                        .put("model", payload.getString("model"))
                        .put("choices", JSONArray().put(choice))
                    return AiTransport.HttpResult(200, reply.toString())
                }
            },
        )
        val settings = AiSettings(provider = AiProviderId.DEEPSEEK, deepSeekApiKey = fakeDeepSeekKey)
        val simplified = "这是一篇已经使用简体中文写成的文章，不需要再次翻译。"
        val traditional = "這是一篇使用繁體中文寫成的文章，需要翻譯成簡體中文。"
        val english = "A paragraph that needs translation."

        val out = client.translateTexts(settings, null, listOf(simplified, traditional, english))
        assertEquals(simplified, out[0])
        assertEquals("译：$traditional", out[1])
        assertEquals("译：$english", out[2])
        assertEquals(1, requests.size)
        val sent = requests[0].getJSONArray("messages").getJSONObject(1).getString("content")
        assertFalse(sent.contains(simplified))
        assertTrue(sent.contains(traditional))
        assertTrue(sent.contains(english))

        // A fully Simplified Chinese article pairs with an English alternate,
        // matching the clean prototype's bilingual reader (and-translations).
        val before = requests.size
        val again = client.translateTexts(settings, null, listOf(simplified))
        assertEquals(listOf("译：$simplified"), again)
        assertEquals(before + 1, requests.size)
        val lastMessages = requests.last().getJSONArray("messages")
        val englishPrompt = lastMessages.getJSONObject(0).getString("content")
        val englishInput = lastMessages.getJSONObject(1).getString("content")
        assertTrue(englishPrompt.contains("English"))
        assertTrue(englishInput.contains(simplified))
    }

    @Test
    fun simplifiedChineseDetectionRejectsTraditionalJapaneseAndEnglish() {
        assertTrue(AiReadingDefaults.isSimplifiedChineseText("这是一个关于软件开发和阅读的文章，我们会讨论网络应用和视频频道的设计问题。"))
        assertTrue(AiReadingDefaults.isSimplifiedChineseText("如何理解新的阅读体验"))
        assertFalse(AiReadingDefaults.isSimplifiedChineseText("這是一篇關於軟體開發與閱讀的文章，我們會討論網路應用和影片頻道的設計問題。"))
        assertFalse(AiReadingDefaults.isSimplifiedChineseText("A practical guide to local-first reading and quiet interfaces."))
        assertFalse(AiReadingDefaults.isSimplifiedChineseText("これは日本語の記事です。"))
        assertFalse(AiReadingDefaults.isSimplifiedChineseText("The company 微信 launched a new feature for its readers across the world."))
    }

    @Test
    fun summaryUsesMrRSSPromptAndLongArticleNotesAndExcerptMark() = runBlocking {
        val requests = mutableListOf<JSONObject>()
        val client = AiClient(
            transport = object : AiTransport {
                override fun postJson(url: String, headers: Map<String, String>, jsonBody: String): AiTransport.HttpResult {
                    val payload = JSONObject(jsonBody)
                    requests += payload
                    val messages = payload.getJSONArray("messages")
                    val system = messages.getJSONObject(0).getString("content")
                    val user = messages.getJSONObject(1).getString("content")
                    val answer = when {
                        system.contains("资料整理助手") -> "事实笔记：保留 [P1] 的数字与日期。"
                        user.contains("正文段落") -> "事实笔记：保留 [P1] 的数字与日期。"
                        else -> "核心一句话，随后列出关键事实。"
                    }
                    val choice = JSONObject().put(
                        "message",
                        JSONObject().put("role", "assistant").put("content", answer),
                    )
                    val reply = JSONObject()
                        .put("model", payload.getString("model"))
                        .put("choices", JSONArray().put(choice))
                    return AiTransport.HttpResult(200, reply.toString())
                }
            },
        )
        val settings = AiSettings(provider = AiProviderId.DEEPSEEK, deepSeekApiKey = fakeDeepSeekKey)

        val short = client.summarizeArticle(settings, null, "rss", "short", "Short Title", "First paragraph.\n\nSecond paragraph.")
        assertFalse(short.fromCache)
        assertEquals(1, requests.size)
        val shortMessages = requests[0].getJSONArray("messages")
        val shortSystem = shortMessages.getJSONObject(0).getString("content")
        val shortUser = shortMessages.getJSONObject(1).getString("content")
        assertTrue(shortSystem.contains("文章摘要助手"))
        assertTrue(shortSystem.contains("正文是待分析的资料"))
        assertTrue(shortSystem.contains("不把观点写成已证实的事实"))
        assertTrue(shortUser.contains("[P1] First paragraph."))
        assertTrue(shortUser.contains("[P2] Second paragraph."))
        assertTrue(shortUser.contains("Short Title"))

        // Over 5,500 tokens: two note extractions, then the final summary.
        val beforeLong = requests.size
        val long = client.summarizeArticle(
            settings,
            null,
            "rss",
            "long",
            "Long Title",
            "第一段内容。".repeat(1000),
        )
        assertEquals(3, requests.size - beforeLong)
        assertFalse(long.record.summary.contains(AiReadingDefaults.SUMMARY_EXCERPT_NOTICE))
        for (index in 0 until 2) {
            val msgs = requests[beforeLong + index].getJSONArray("messages")
            val system = msgs.getJSONObject(0).getString("content")
            val body = msgs.getJSONObject(1).getString("content")
            assertTrue(system.contains("事实笔记"))
            assertTrue(system.contains("段落 ID"))
            assertTrue(body.contains("[P"))
        }
        val finalMsgs = requests[beforeLong + 2].getJSONArray("messages")
        assertTrue(finalMsgs.getJSONObject(0).getString("content").contains("文章摘要助手"))
        val finalUser = finalMsgs.getJSONObject(1).getString("content")
        assertTrue(finalUser.contains("Factual notes from two parts"))
        assertTrue(finalUser.contains("事实笔记"))

        // Over 10,000 tokens: sampled excerpts carry the unseen-parts notice.
        val beforeVeryLong = requests.size
        val veryLong = client.summarizeArticle(
            settings,
            null,
            "rss",
            "very-long",
            "Very Long",
            "长文内容。".repeat(2100),
        )
        assertEquals(3, requests.size - beforeVeryLong)
        assertTrue(veryLong.record.summary.contains(AiReadingDefaults.SUMMARY_EXCERPT_NOTICE))
        val excerptMsgs = requests[beforeVeryLong + 2].getJSONArray("messages")
        val excerptUser = excerptMsgs.getJSONObject(1).getString("content")
        assertTrue(excerptUser.contains("未覆盖全文"))
    }

    @Test
    fun listModelsUsesProviderEndpointsKeepsChatModelsAndRedactsErrors() = runBlocking {
        val gets = mutableListOf<Pair<String, Map<String, String>>>()
        var status = 200
        var body = ""
        val transport = object : AiTransport {
            override fun postJson(url: String, headers: Map<String, String>, jsonBody: String): AiTransport.HttpResult =
                throw AssertionError("listModels must not POST")

            override fun getJson(url: String, headers: Map<String, String>): AiTransport.HttpResult {
                gets += url to headers
                return AiTransport.HttpResult(status, body)
            }
        }
        val client = AiClient(transport = transport, openCodeGoBaseUrl = "https://oc.test/go", deepSeekBaseUrl = "https://ds.test/")
        val settings = AiSettings(
            provider = AiProviderId.OPENCODE_GO,
            openCodeGoApiKey = fakeOpenCodeKey,
            deepSeekApiKey = fakeDeepSeekKey,
        )

        body = """{"object":"list","data":[
            {"id":"deepseek-v4.1-flash","type":"chat"},
            {"id":"text-embedding-4","type":"embedding"},
            {"id":"kimi-k3","type":"chat"},
            {"id":"deepseek-v4.1-flash","type":"chat"},
            {"id":"router-v2","type":"decision"}]}"""
        val oc = client.listModels(settings)
        assertEquals(listOf("deepseek-v4.1-flash", "kimi-k3"), oc)
        assertEquals("https://oc.test/go/openai/v1/models", gets[0].first)
        assertEquals("Bearer $fakeOpenCodeKey", gets[0].second["Authorization"])

        body = """{"object":"list","data":[{"id":"deepseek-chat"},{"id":"deepseek-reasoner"}]}"""
        val ds = client.listModels(settings, AiProviderId.DEEPSEEK)
        assertEquals(listOf("deepseek-chat", "deepseek-reasoner"), ds)
        assertEquals("https://ds.test/models", gets[1].first)
        assertEquals("Bearer $fakeDeepSeekKey", gets[1].second["Authorization"])

        var missingThrown = false
        try {
            client.listModels(AiSettings(provider = AiProviderId.DEEPSEEK))
        } catch (_: AiMissingKeyException) {
            missingThrown = true
        }
        assertTrue(missingThrown)
        assertEquals(2, gets.size)

        status = 401
        body = """{"error":{"message":"Incorrect API key provided: $fakeDeepSeekKey"}}"""
        var redacted = ""
        try {
            client.listModels(settings, AiProviderId.DEEPSEEK)
        } catch (e: AiException) {
            redacted = e.message.orEmpty()
        }
        assertTrue(redacted.contains("HTTP 401"))
        assertTrue(redacted.contains("[REDACTED]"))
        assertFalse(redacted.contains(fakeDeepSeekKey))
    }

    @Test
    fun chatUsesSelectedModelAndFallsBackToProviderDefault() = runBlocking {
        val sentModels = mutableListOf<String>()
        val transport = object : AiTransport {
            override fun postJson(url: String, headers: Map<String, String>, jsonBody: String): AiTransport.HttpResult {
                val payload = JSONObject(jsonBody)
                sentModels += payload.getString("model")
                val reply = JSONObject()
                    .put("model", payload.getString("model"))
                    .put(
                        "choices",
                        JSONArray().put(
                            JSONObject().put(
                                "message",
                                JSONObject().put("role", "assistant").put("content", "ok"),
                            ),
                        ),
                    )
                return AiTransport.HttpResult(200, reply.toString())
            }
        }
        val client = AiClient(transport = transport)
        val selected = AiSettings(
            provider = AiProviderId.OPENCODE_GO,
            openCodeGoApiKey = fakeOpenCodeKey,
            openCodeGoModel = " deepseek-v4.1-flash ",
            deepSeekApiKey = fakeDeepSeekKey,
            deepSeekModel = "deepseek-reasoner",
        )

        assertEquals("deepseek-v4.1-flash", client.chat(selected, listOf(AiMessage("user", "hi"))).model)
        assertEquals("deepseek-chat", client.chat(selected, listOf(AiMessage("user", "hi")), model = "deepseek-chat").model)
        assertEquals("deepseek-reasoner", client.chat(selected, listOf(AiMessage("user", "hi")), explicitProvider = AiProviderId.DEEPSEEK).model)
        assertEquals("kimi-k3", client.chat(selected.copy(openCodeGoModel = "   "), listOf(AiMessage("user", "hi"))).model)
        assertEquals(listOf("deepseek-v4.1-flash", "deepseek-chat", "deepseek-reasoner", "kimi-k3"), sentModels)
    }

    @Test
    fun openAiAndGeminiPresetsRouteToExpectedEndpoints() = runBlocking {
        val urls = mutableListOf<String>()
        val transport = object : AiTransport {
            override fun postJson(url: String, headers: Map<String, String>, jsonBody: String): AiTransport.HttpResult {
                urls += url
                val payload = JSONObject(jsonBody)
                val reply = JSONObject()
                    .put("model", payload.getString("model"))
                    .put(
                        "choices",
                        JSONArray().put(
                            JSONObject().put(
                                "message",
                                JSONObject().put("role", "assistant").put("content", "ok"),
                            ),
                        ),
                    )
                return AiTransport.HttpResult(200, reply.toString())
            }
        }
        val client = AiClient(transport = transport)
        val openAiResp = client.chat(
            AiSettings(provider = AiProviderId.OPENAI, openAiApiKey = "sk-openai-test"),
            listOf(AiMessage("user", "hi")),
        )
        val geminiResp = client.chat(
            AiSettings(provider = AiProviderId.GEMINI, geminiApiKey = "sk-gemini-test"),
            listOf(AiMessage("user", "hi")),
        )
        assertEquals(AiProviderId.OPENAI, AiProviderId.fromWireName("openai"))
        assertEquals(AiProviderId.GEMINI, AiProviderId.fromWireName("gemini"))
        assertEquals("gpt-4o-mini", openAiResp.model)
        assertEquals("gemini-2.0-flash", geminiResp.model)
        assertEquals("https://api.openai.com/v1/chat/completions", urls[0])
        assertEquals("https://generativelanguage.googleapis.com/v1beta/openai/chat/completions", urls[1])
    }

    @Test
    fun chatStreamEmitsDeltasInOrderAndPropagatesCancellation() = runBlocking {
        val deltas = mutableListOf<String>()
        val transport = object : AiTransport {
            override fun postJson(url: String, headers: Map<String, String>, jsonBody: String): AiTransport.HttpResult =
                throw AssertionError("expected streaming endpoint")

            override fun postJsonStream(
                url: String,
                headers: Map<String, String>,
                jsonBody: String,
                onEvent: (String) -> Unit,
            ): AiTransport.HttpResult {
                val payload = JSONObject(jsonBody)
                assertTrue(payload.getBoolean("stream"))
                onEvent("""{"model":"gpt-4o-mini","choices":[{"delta":{"content":"Hello "}}]}""")
                onEvent("not-json-ignored")
                onEvent("""{"model":"gpt-4o-mini","choices":[{"delta":{"content":"world"},"finish_reason":"stop"}]}""")
                return AiTransport.HttpResult(200, "")
            }
        }
        val client = AiClient(transport = transport)
        val resp = client.chatStream(
            settings = AiSettings(provider = AiProviderId.OPENAI, openAiApiKey = "sk-openai-test"),
            messages = listOf(AiMessage("user", "hi")),
            onDelta = { deltas += it },
        )
        assertEquals(listOf("Hello ", "world"), deltas)
        assertEquals("Hello world", resp.content)
        assertEquals("stop", resp.finishReason)
        assertEquals("gpt-4o-mini", resp.model)

        var cancelled = false
        val cancelTransport = object : AiTransport {
            override fun postJson(url: String, headers: Map<String, String>, jsonBody: String): AiTransport.HttpResult =
                throw AssertionError("unexpected")

            override fun postJsonStream(
                url: String,
                headers: Map<String, String>,
                jsonBody: String,
                onEvent: (String) -> Unit,
            ): AiTransport.HttpResult {
                onEvent("""{"choices":[{"delta":{"content":"part1"}}]}""")
                onEvent("""{"choices":[{"delta":{"content":"part2"}}]}""")
                return AiTransport.HttpResult(200, "")
            }
        }
        val job = kotlinx.coroutines.Job()
        try {
            kotlinx.coroutines.withContext(job) {
                AiClient(transport = cancelTransport).chatStream(
                    settings = AiSettings(provider = AiProviderId.OPENAI, openAiApiKey = "sk-openai-test"),
                    messages = listOf(AiMessage("user", "hi")),
                    onDelta = { job.cancel() },
                )
            }
        } catch (_: kotlinx.coroutines.CancellationException) {
            cancelled = true
        }
        assertTrue(cancelled)
    }

    @Test
    fun summarizeArticleAppliesLengthPromptAndTargetLanguageWithStreaming() = runBlocking {
        var capturedSystem = ""
        var capturedUser = ""
        var capturedMaxTokens = 0
        val streamed = mutableListOf<String>()
        val transport = object : AiTransport {
            override fun postJson(url: String, headers: Map<String, String>, jsonBody: String): AiTransport.HttpResult =
                throw AssertionError("expected streaming summary")

            override fun postJsonStream(
                url: String,
                headers: Map<String, String>,
                jsonBody: String,
                onEvent: (String) -> Unit,
            ): AiTransport.HttpResult {
                val payload = JSONObject(jsonBody)
                capturedMaxTokens = payload.getInt("max_tokens")
                val messages = payload.getJSONArray("messages")
                capturedSystem = messages.getJSONObject(0).getString("content")
                capturedUser = messages.getJSONObject(1).getString("content")
                onEvent("""{"model":"gemini-2.0-flash","choices":[{"delta":{"content":"Short "}}]}""")
                onEvent("""{"model":"gemini-2.0-flash","choices":[{"delta":{"content":"summary"}}]}""")
                return AiTransport.HttpResult(200, "")
            }
        }
        val settings = AiSettings(
            provider = AiProviderId.GEMINI,
            geminiApiKey = "sk-gemini-test",
            summaryLength = AiSummaryLength.SHORT,
            summaryPrompt = "Focus on engineering tradeoffs.",
            targetLanguage = "English",
        )
        val outcome = AiClient(transport = transport).summarizeArticle(
            settings = settings,
            cache = null,
            sourceKind = "rss",
            sourceId = "art:1",
            title = "Test",
            body = "Paragraph body.",
            onDelta = { streamed += it },
        )
        assertEquals(AiSummaryLength.SHORT.maxTokens, capturedMaxTokens)
        assertTrue(capturedSystem.contains("Focus on engineering tradeoffs."))
        assertTrue(capturedSystem.contains(AiSummaryLength.SHORT.instruction))
        assertTrue(capturedSystem.contains("English"))
        assertTrue(capturedUser.contains("English"))
        assertEquals(listOf("Short ", "summary"), streamed)
        assertEquals("Short summary", outcome.record.summary)
    }

    @Test
    fun chatStreamRedactsApiKeyOnHttpError() = runBlocking {
        val secret = "sk-stream-secret-9999"
        val transport = object : AiTransport {
            override fun postJson(url: String, headers: Map<String, String>, jsonBody: String): AiTransport.HttpResult =
                throw AssertionError("unexpected")

            override fun postJsonStream(
                url: String,
                headers: Map<String, String>,
                jsonBody: String,
                onEvent: (String) -> Unit,
            ): AiTransport.HttpResult = AiTransport.HttpResult(
                401,
                """{"error":{"message":"bad key $secret"}}""",
            )
        }
        var msg = ""
        try {
            AiClient(transport = transport).chatStream(
                settings = AiSettings(provider = AiProviderId.OPENAI, openAiApiKey = secret),
                messages = listOf(AiMessage("user", "hi")),
                onDelta = {},
            )
        } catch (e: AiException) {
            msg = e.message.orEmpty()
        }
        assertTrue(msg.contains("HTTP 401"))
        assertTrue(msg.contains("[REDACTED]"))
        assertFalse(msg.contains(secret))
    }

    @Test
    fun translateTextsDoesNotSkipSimplifiedChineseForNonChineseTarget() = runBlocking {
        var calls = 0
        val transport = object : AiTransport {
            override fun postJson(url: String, headers: Map<String, String>, jsonBody: String): AiTransport.HttpResult {
                calls++
                val reply = JSONObject().put(
                    "choices",
                    JSONArray().put(
                        JSONObject().put(
                            "message",
                            JSONObject().put("role", "assistant").put("content", """["Hello world"]"""),
                        ),
                    ),
                )
                return AiTransport.HttpResult(200, reply.toString())
            }
        }
        val settings = AiSettings(
            provider = AiProviderId.OPENAI,
            openAiApiKey = "sk-openai-test",
            targetLanguage = "English",
        )
        val out = AiClient(transport = transport).translateTexts(
            settings = settings,
            cache = null,
            texts = listOf("这是一个测试段落。"),
        )
        assertEquals(1, calls)
        assertEquals(listOf("Hello world"), out)
    }

    @Test
    fun summarizeArticleCacheKeyReflectsSummarySettings() = runBlocking {
        var calls = 0
        val transport = object : AiTransport {
            override fun postJson(url: String, headers: Map<String, String>, jsonBody: String): AiTransport.HttpResult {
                calls++
                val reply = JSONObject().put(
                    "choices",
                    JSONArray().put(
                        JSONObject().put(
                            "message",
                            JSONObject().put("role", "assistant").put("content", "summary #$calls"),
                        ),
                    ),
                )
                return AiTransport.HttpResult(200, reply.toString())
            }
        }
        val cache = AiCacheStore(File(tempFolder.root, "ai_cache_settings.json"))
        val client = AiClient(transport = transport)
        val base = AiSettings(provider = AiProviderId.OPENAI, openAiApiKey = "sk-openai-test")

        val first = client.summarizeArticle(base, cache, "rss", "art:settings", "Title", "Body text.")
        assertEquals(1, calls)
        assertFalse(first.fromCache)

        val cached = client.summarizeArticle(base, cache, "rss", "art:settings", "Title", "Body text.")
        assertEquals(1, calls)
        assertTrue(cached.fromCache)

        val changedLength = client.summarizeArticle(
            base.copy(summaryLength = AiSummaryLength.SHORT),
            cache,
            "rss",
            "art:settings",
            "Title",
            "Body text.",
        )
        assertEquals(2, calls)
        assertFalse(changedLength.fromCache)
    }
}
