package com.simon.youtubereader.data

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.TimeoutCancellationException
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeout
import java.util.concurrent.ConcurrentLinkedQueue

/**
 * A small bounded worker pool for full-text extraction, mirroring macOS
 * `rssFullTextFetcher`: at most [MAX_CONCURRENT] articles are fetched at
 * once, each attempt is bounded by [TIMEOUT_MS], an article already queued
 * or in flight is never requested twice, and [keepOnly] drops every queued
 * (and cancels every in-flight) fetch except the one article the reader is
 * still looking at.
 */
class FullTextQueue(
    private val fetch: suspend (String) -> ArticleItem?,
    private val onResult: (suspend (String, ArticleItem?, Throwable?, Boolean) -> Unit)? = null,
    private val concurrency: Int = MAX_CONCURRENT,
    private val timeoutMillis: Long = TIMEOUT_MS,
    private val scope: CoroutineScope = CoroutineScope(SupervisorJob() + Dispatchers.Default),
) {
    constructor(
        concurrency: Int,
        timeoutMillis: Long,
        fetch: suspend (String) -> ArticleItem?,
        onResult: (suspend (String, ArticleItem?, Throwable?, Boolean) -> Unit)? = null,
        scope: CoroutineScope = CoroutineScope(SupervisorJob() + Dispatchers.Default),
    ) : this(fetch, onResult, concurrency, timeoutMillis, scope)

    constructor(
        concurrency: Int,
        fetch: suspend (String) -> ArticleItem?,
        onResult: (suspend (String, ArticleItem?, Throwable?, Boolean) -> Unit)? = null,
        scope: CoroutineScope = CoroutineScope(SupervisorJob() + Dispatchers.Default),
    ) : this(fetch, onResult, concurrency, TIMEOUT_MS, scope)

    constructor(
        fetch: suspend (String) -> ArticleItem?,
        concurrency: Int,
        timeoutMillis: Long,
        onResult: (suspend (String, ArticleItem?, Throwable?, Boolean) -> Unit)? = null,
        scope: CoroutineScope = CoroutineScope(SupervisorJob() + Dispatchers.Default),
    ) : this(fetch, onResult, concurrency, timeoutMillis, scope)

    private val lock = Any()
    private val queued = ArrayDeque<QueuedJob>()
    private val pending = mutableSetOf<String>()
    private val failed = mutableSetOf<String>()
    private val cancelHandles = mutableMapOf<String, CancelHandle>()
    private val stoppedTokens = mutableSetOf<Long>()
    private var running = 0
    private var nextToken = 0L

    fun request(articleId: String, manual: Boolean = false): FullTextFetchPhase {
        if (articleId.isBlank()) return FullTextFetchPhase.SETTLED
        synchronized(lock) {
            if (pending.contains(articleId)) {
                return FullTextFetchPhase.FETCHING
            }
            pending.add(articleId)
            failed.remove(articleId)
            queued.addLast(QueuedJob(articleId, manual))
        }
        pump()
        return phase(articleId)
    }

    fun enqueue(articleId: String, manual: Boolean = false): FullTextFetchPhase =
        request(articleId, manual)

    fun keepOnly(articleId: String) {
        val toCancel = ConcurrentLinkedQueue<() -> Unit>()
        synchronized(lock) {
            val kept = ArrayDeque<QueuedJob>()
            for (job in queued) {
                if (job.articleId == articleId) {
                    kept.addLast(job)
                } else {
                    pending.remove(job.articleId)
                }
            }
            queued.clear()
            queued.addAll(kept)

            val ids = cancelHandles.keys.toList()
            for (id in ids) {
                if (id == articleId) continue
                val handle = cancelHandles.remove(id) ?: continue
                stoppedTokens.add(handle.token)
                handle.stopped = true
                pending.remove(id)
                toCancel.add { handle.job.cancel() }
            }
        }
        var action = toCancel.poll()
        while (action != null) {
            action()
            action = toCancel.poll()
        }
        pump()
    }

    fun cancel(articleId: String) {
        val toCancel = ConcurrentLinkedQueue<() -> Unit>()
        synchronized(lock) {
            queued.removeAll { job -> job.articleId == articleId }
            pending.remove(articleId)
            val handle = cancelHandles.remove(articleId)
            if (handle != null) {
                stoppedTokens.add(handle.token)
                handle.stopped = true
                toCancel.add { handle.job.cancel() }
            }
        }
        var action = toCancel.poll()
        while (action != null) {
            action()
            action = toCancel.poll()
        }
        pump()
    }

    fun cancelAll() {
        val toCancel = ConcurrentLinkedQueue<() -> Unit>()
        synchronized(lock) {
            for (job in queued) pending.remove(job.articleId)
            queued.clear()
            for (handle in cancelHandles.values) {
                stoppedTokens.add(handle.token)
                handle.stopped = true
                toCancel.add { handle.job.cancel() }
            }
            cancelHandles.clear()
            pending.clear()
        }
        var action = toCancel.poll()
        while (action != null) {
            action()
            action = toCancel.poll()
        }
        pump()
    }

    fun phase(articleId: String): FullTextFetchPhase {
        synchronized(lock) {
            return when {
                pending.contains(articleId) -> FullTextFetchPhase.FETCHING
                failed.contains(articleId) -> FullTextFetchPhase.FAILED
                else -> FullTextFetchPhase.SETTLED
            }
        }
    }

    fun phaseOf(articleId: String): FullTextFetchPhase = phase(articleId)

    private fun pump() {
        val toStart = mutableListOf<QueuedJob>()
        synchronized(lock) {
            val free = (concurrency - running).coerceAtMost(queued.size)
            if (free <= 0) return
            repeat(free) {
                val job = queued.removeFirstOrNull() ?: return@repeat
                nextToken++
                val token = nextToken
                running++
                toStart.add(job.copy(token = token))
            }
        }
        for (job in toStart) {
            launchJob(job)
        }
    }

    private fun launchJob(job: QueuedJob) {
        val token = job.token
        val handleJob = scope.launch {
            var result: ArticleItem? = null
            var error: Throwable? = null
            var stopped = false
            try {
                result = withTimeout(timeoutMillis) {
                    fetch(job.articleId)
                }
            } catch (e: TimeoutCancellationException) {
                error = e
            } catch (e: kotlinx.coroutines.CancellationException) {
                stopped = synchronized(lock) { stoppedTokens.contains(token) }
                if (!stopped) error = e
            } catch (e: Throwable) {
                error = e
            }

            synchronized(lock) {
                val handle = cancelHandles[job.articleId]
                if (handle?.token == token) cancelHandles.remove(job.articleId)
                stoppedTokens.remove(token)
                if (stopped) {
                    pending.remove(job.articleId)
                } else {
                    pending.remove(job.articleId)
                    if (error != null || result == null) {
                        failed.add(job.articleId)
                    } else {
                        failed.remove(job.articleId)
                    }
                }
                running = (running - 1).coerceAtLeast(0)
            }

            if (!stopped && onResult != null) {
                try {
                    onResult(job.articleId, result, error, job.manual)
                } catch (_: Throwable) {
                }
            }
            pump()
        }

        synchronized(lock) {
            cancelHandles[job.articleId] = CancelHandle(token, handleJob, false)
        }
    }

    private data class QueuedJob(
        val articleId: String,
        val manual: Boolean,
        val token: Long = 0L,
    )

    private data class CancelHandle(
        val token: Long,
        val job: Job,
        var stopped: Boolean,
    )

    companion object {
        const val MAX_CONCURRENT = 3
        const val MAX_CONCURRENT_FEEDS = 3
        const val WORKERS = 3
        const val TIMEOUT_MS = 45_000L
        const val TIMEOUT = 45_000L
    }
}
