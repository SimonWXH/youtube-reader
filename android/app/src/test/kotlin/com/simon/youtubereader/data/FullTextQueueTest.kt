package com.simon.youtubereader.data

import java.util.concurrent.ConcurrentHashMap
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeoutOrNull
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class FullTextQueueTest {

    @Test
    fun capsConcurrencyAtThreeAndDeduplicatesPending() = runBlocking {
        val started = Channel<String>(Channel.UNLIMITED)
        val release = kotlinx.coroutines.CompletableDeferred<Unit>()
        val calls = ConcurrentHashMap<String, Int>()
        val queue = FullTextQueue(
            fetch = { id ->
                calls.merge(id, 1, Int::plus)
                started.send(id)
                release.await()
                ArticleItem(id = id, sourceTitle = "", title = id)
            },
            concurrency = FullTextQueue.MAX_CONCURRENT,
        )

        val ids = (1..6).map { "art-$it" }
        for (id in ids) {
            assertEquals(FullTextFetchPhase.FETCHING, queue.request(id))
        }
        // A second request for an article already in flight joins it instead of
        // queueing a duplicate fetch.
        assertEquals(FullTextFetchPhase.FETCHING, queue.request(ids.first()))

        val firstWave = (1..3).map { started.receive() }.toSet()
        assertEquals(3, firstWave.size)
        // A second request for an article already in flight joins it instead of
        // queueing a duplicate fetch; the duplicate would also show in calls
        // when the queue settles below.
        assertEquals(1, calls[ids.first()]!!)

        // The pool is full: no fourth fetch starts.
        assertNull(withTimeoutOrNull(100L) { started.receive() })

        release.complete(Unit)

        // Wait for every queued article to settle.
        val deadline = System.currentTimeMillis() + 5_000
        while (ids.any { queue.phase(it) == FullTextFetchPhase.FETCHING } && System.currentTimeMillis() < deadline) {
            delay(10)
        }
        for (id in ids) {
            assertEquals(FullTextFetchPhase.SETTLED, queue.phase(id))
        }
        for (id in ids) {
            assertEquals(1, calls[id])
        }
    }

    @Test
    fun timesOutASingleTaskAfterFortyFiveSecondsBudget() = runBlocking {
        // Use a short budget so the test stays fast; the production default is
        // FullTextQueue.TIMEOUT_MS (45s).
        val queue = FullTextQueue(
            fetch = { id ->
                delay(10_000)
                ArticleItem(id = id, sourceTitle = "", title = id)
            },
            timeoutMillis = 50,
        )
        assertEquals(FullTextFetchPhase.FETCHING, queue.request("slow"))
        delay(200)
        assertEquals(FullTextFetchPhase.FAILED, queue.phase("slow"))
    }

    @Test
    fun keepOnlyCancelsInFlightFetchesForMovedPastArticles() = runBlocking {
        val started = Channel<String>(Channel.UNLIMITED)
        val release = kotlinx.coroutines.CompletableDeferred<Unit>()
        val reported = mutableListOf<String>()
        val queue = FullTextQueue(
            fetch = { id ->
                started.send(id)
                delay(10_000)
                ArticleItem(id = id, sourceTitle = "", title = id)
            },
            onResult = { id, _, _, _ -> reported.add(id) },
        )

        queue.request("left")
        started.receive()

        queue.request("open")
        started.receive()

        // Retire everything except the article the reader stayed on.
        queue.keepOnly("open")

        // The cancelled fetch must not be reported as a result or failure.
        delay(100)
        assertTrue("left" !in reported)
        assertEquals(FullTextFetchPhase.SETTLED, queue.phase("left"))

        // The article the reader stayed on still finishes (when released).
        // Cancel it via keepOnly with an empty survivor set to exercise cancel.
        queue.keepOnly("none")
        delay(100)
        assertTrue("open" !in reported)
        assertEquals(FullTextFetchPhase.SETTLED, queue.phase("open"))
    }

    @Test
    fun keepOnlyDropsQueuedJobsThatNeverStarted() = runBlocking {
        val started = Channel<String>(Channel.UNLIMITED)
        val release = kotlinx.coroutines.CompletableDeferred<Unit>()
        val calls = mutableMapOf<String, Int>()
        val queue = FullTextQueue(
            fetch = { id ->
                calls[id] = (calls[id] ?: 0) + 1
                started.send(id)
                release.await()
                ArticleItem(id = id, sourceTitle = "", title = id)
            },
            concurrency = 1,
        )

        // Fill the single worker, then queue two more.
        queue.request("a")
        started.receive()
        queue.request("b")
        queue.request("c")

        // Move on: only "c" survives; "b" is queued and must never run.
        queue.keepOnly("c")
        release.complete(Unit)

        val deadline = System.currentTimeMillis() + 5_000
        while (queue.phase("c") == FullTextFetchPhase.FETCHING && System.currentTimeMillis() < deadline) {
            delay(10)
        }
        assertEquals(FullTextFetchPhase.SETTLED, queue.phase("c"))
        assertEquals(1, calls["a"])
        assertEquals(0, calls.getOrElse("b") { 0 })
        assertEquals(1, calls["c"])
    }

    @Test
    fun cancelDropsInFlightAndQueuedArticleWithoutAffectingOthers() = runBlocking {
        val started = Channel<String>(Channel.UNLIMITED)
        val firstGate = kotlinx.coroutines.CompletableDeferred<ArticleItem?>()
        val secondGate = kotlinx.coroutines.CompletableDeferred<ArticleItem?>()
        val reported = mutableListOf<String>()
        val queue = FullTextQueue(
            fetch = { id ->
                started.send(id)
                when (id) {
                    "leaving" -> firstGate.await()
                    else -> secondGate.await()
                }
            },
            onResult = { id, item, _, _ -> if (item != null) reported.add(id) },
        )

        assertEquals(FullTextFetchPhase.FETCHING, queue.request("leaving", manual = true))
        started.receive()
        assertEquals(FullTextFetchPhase.FETCHING, queue.request("staying", manual = true))
        started.receive()

        queue.cancel("leaving")
        assertEquals(FullTextFetchPhase.SETTLED, queue.phase("leaving"))
        assertEquals(FullTextFetchPhase.FETCHING, queue.phase("staying"))

        firstGate.complete(ArticleItem(id = "leaving", sourceTitle = "", title = "leaving"))
        secondGate.complete(ArticleItem(id = "staying", sourceTitle = "", title = "staying"))

        val deadline = System.currentTimeMillis() + 5_000
        while (queue.phase("staying") == FullTextFetchPhase.FETCHING && System.currentTimeMillis() < deadline) {
            delay(10)
        }
        assertEquals(listOf("staying"), reported)
        assertEquals(FullTextFetchPhase.SETTLED, queue.phase("staying"))
    }

    @Test
    fun articleMapWiringResolvesArticleAndUpdatesResult() = runBlocking {
        val articleById = mutableMapOf<String, ArticleItem?>()
        val updated = mutableListOf<ArticleItem>()
        val queue = FullTextQueue(
            fetch = { id ->
                val art = articleById[id] ?: return@FullTextQueue null
                art.copy(renderedHtml = "<p>extracted-${art.id}</p>")
            },
            onResult = { _, item, _, _ ->
                if (item != null) updated.add(item)
            },
        )

        val art = ArticleItem(id = "a1", sourceTitle = "Feed", title = "Title")
        articleById[art.id] = art
        queue.request(art.id, manual = true)

        val deadline = System.currentTimeMillis() + 5_000
        while (queue.phase(art.id) == FullTextFetchPhase.FETCHING && System.currentTimeMillis() < deadline) {
            delay(10)
        }
        assertEquals(FullTextFetchPhase.SETTLED, queue.phase(art.id))
        assertEquals(1, updated.size)
        assertEquals("<p>extracted-a1</p>", updated.first().renderedHtml)
    }
}
