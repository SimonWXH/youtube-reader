package com.simon.youtubereader.ui

import com.simon.youtubereader.data.ArticleItem
import com.simon.youtubereader.data.FullTextFetchPhase
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.yield
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Test

class FullTextAttemptTest {

    private fun article(id: String) = ArticleItem(id = id, sourceTitle = "Feed", title = "Title")

    @Test
    fun aFetchedResultPublishesTheUpdatedArticle() = runBlocking {
        val gate = CompletableDeferred<ArticleItem?>()
        val attempt = FullTextAttempt(this)
        var delivered: ArticleItem? = null

        attempt.start("a", { gate.await() }) { delivered = it }
        assertEquals(FullTextFetchPhase.FETCHING, attempt.phase)

        gate.complete(article("a"))
        yield()

        assertEquals(FullTextFetchPhase.SETTLED, attempt.phase)
        assertEquals("a", delivered?.id)
    }

    @Test
    fun aFailedResultShowsFailureAndPublishesNothing() = runBlocking {
        val gate = CompletableDeferred<ArticleItem?>()
        val attempt = FullTextAttempt(this)
        var delivered: ArticleItem? = null

        attempt.start("a", { gate.await() }) { delivered = it }
        gate.complete(null)
        yield()

        assertEquals(FullTextFetchPhase.FAILED, attempt.phase)
        assertNull(delivered)
    }

    @Test
    fun leavingTheArticleCancelsTheAttemptAndDropsItsLateResult() = runBlocking {
        val gate = CompletableDeferred<ArticleItem?>()
        val attempt = FullTextAttempt(this)
        var delivered: ArticleItem? = null

        attempt.start("a", { gate.await() }) { delivered = it }
        attempt.cancel()
        assertEquals(FullTextFetchPhase.SETTLED, attempt.phase)

        gate.complete(null)
        yield()

        assertEquals(FullTextFetchPhase.SETTLED, attempt.phase)
        assertNull(delivered)
    }

    @Test
    fun aLateFailureCannotBadgeTheArticleThatReplacedIt() = runBlocking {
        val first = CompletableDeferred<ArticleItem?>()
        val second = CompletableDeferred<ArticleItem?>()
        val attempt = FullTextAttempt(this)
        var firstDelivered = false
        var secondDelivered: ArticleItem? = null

        attempt.start("a", { first.await() }) { firstDelivered = true }
        attempt.cancel()
        attempt.start("b", { second.await() }) { secondDelivered = it }

        first.complete(null)
        yield()
        assertEquals(FullTextFetchPhase.FETCHING, attempt.phase)
        assertFalse(firstDelivered)

        second.complete(article("b"))
        yield()
        assertEquals(FullTextFetchPhase.SETTLED, attempt.phase)
        assertEquals("b", secondDelivered?.id)
    }

    @Test
    fun retryAfterAFailureCanSucceed() = runBlocking {
        val first = CompletableDeferred<ArticleItem?>()
        val second = CompletableDeferred<ArticleItem?>()
        val attempt = FullTextAttempt(this)

        attempt.start("a", { first.await() }) {}
        first.complete(null)
        yield()
        assertEquals(FullTextFetchPhase.FAILED, attempt.phase)

        attempt.start("a", { second.await() }) {}
        assertEquals(FullTextFetchPhase.FETCHING, attempt.phase)
        second.complete(article("a"))
        yield()

        assertEquals(FullTextFetchPhase.SETTLED, attempt.phase)
    }
}
