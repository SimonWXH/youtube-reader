package com.simon.youtubereader.data

import android.content.Context
import kotlinx.coroutines.CancellationException
import java.io.File

/**
 * Fetches, sanitizes, and caches full-text bodies for Read Later items locally
 * using the existing [ArticlePageFetcher] and [ArticleHtmlSanitizer].
 */
class ReadLaterRepository internal constructor(
    private val store: ReadLaterLocalStore,
    private val pageFetcher: ArticlePageFetcher = ArticlePageFetcher(),
) {
    constructor(context: Context) : this(
        store = ReadLaterLocalStore(File(context.applicationContext.filesDir, ReadLaterLocalStore.CACHE_FILE_NAME)),
    )

    suspend fun getExtraction(itemId: String): ReadLaterExtraction? = store.getExtraction(itemId)

    suspend fun allExtractions(): Map<String, ReadLaterExtraction> = store.allExtractions()

    suspend fun saveLocalNote(highlightId: String, note: String) {
        store.saveLocalNote(highlightId, note)
    }

    suspend fun localNotes(): Map<String, String> = store.localNotesSnapshot()

    suspend fun fetchAndCache(item: ReadLaterItem, forceRefetch: Boolean = false): ReadLaterExtraction {
        if (!forceRefetch) {
            store.getExtraction(item.id)?.let { return it }
            store.getExtractionByUrl(item.url)?.let { reusable ->
                val copied = reusable.copy(itemId = item.id)
                return store.saveExtraction(copied)
            }
        }
        val now = System.currentTimeMillis()
        val extracted = try {
            pageFetcher.fetchAndExtract(item.url)
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            null
        }
        if (extracted == null) {
            return store.saveExtraction(
                ReadLaterExtraction(
                    itemId = item.id,
                    url = item.url,
                    title = item.title,
                    fetchedAt = now,
                    errorKind = RssRepository.EXTRACTION_ERROR_FETCH,
                ),
            )
        }
        val baseUrl = extracted.url.ifBlank { item.url }
        val sanitized = ArticleHtmlSanitizer.sanitize(extracted.content, baseUrl)
        if (sanitized.isBlank()) {
            return store.saveExtraction(
                ReadLaterExtraction(
                    itemId = item.id,
                    url = item.url,
                    title = extracted.title.ifBlank { item.title },
                    fetchedAt = now,
                    errorKind = RssRepository.EXTRACTION_ERROR_NO_TEXT,
                ),
            )
        }
        val plain = ArticleBlocks.plainTextForSummary(sanitized)
        val wordCount = ReadLaterIdentity.estimateWordCount(plain).coerceAtLeast(extracted.wordCount)
        val excerpt = extracted.excerpt.trim().ifBlank { buildExcerpt(plain) }
        return store.saveExtraction(
            ReadLaterExtraction(
                itemId = item.id,
                url = item.url,
                title = extracted.title.ifBlank { item.title },
                sanitizedHtml = sanitized,
                baseUrl = baseUrl,
                author = extracted.author,
                datePublished = extracted.datePublished,
                leadImageUrl = extracted.leadImageUrl,
                excerpt = excerpt,
                wordCount = wordCount,
                fetchedAt = now,
            ),
        )
    }

    companion object {
        /** Builds a concise two-line excerpt from extracted plain text. */
        fun buildExcerpt(plainText: String, maxChars: Int = ReadLaterItem.DEFAULT_EXCERPT_MAX_CHARS): String {
            val collapsed = plainText.replace(Regex("\\s+"), " ").trim()
            if (collapsed.isEmpty() || maxChars <= 0) return ""
            if (collapsed.length <= maxChars) return collapsed
            return collapsed.take(maxChars).trimEnd() + "…"
        }

        /** Adapts a Read Later item + optional extraction into [ArticleItem] for the shared reader UI. */
        fun toArticleItem(
            item: ReadLaterItem,
            extraction: ReadLaterExtraction?,
            avatarUrl: String = "",
        ): ArticleItem {
            val host = ReadLaterIdentity.hostOf(item.url)
            val published = extraction?.datePublished.orEmpty().ifBlank {
                if (item.createdAt > 0L) {
                    java.text.SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ss'Z'", java.util.Locale.US).apply {
                        timeZone = java.util.TimeZone.getTimeZone("UTC")
                    }.format(java.util.Date(item.createdAt))
                } else {
                    ""
                }
            }
            val succeeded = extraction?.succeeded() == true
            val title = item.title.ifBlank { extraction?.title.orEmpty() }.ifBlank { host.ifEmpty { item.url } }
            return ArticleItem(
                id = item.id,
                sourceTitle = host.ifEmpty { item.source.wireValue },
                title = title,
                feedId = item.sourceRef.ifBlank { "read-later:${item.source.wireValue}" },
                link = item.url,
                author = extraction?.author.orEmpty(),
                publishedAt = published,
                publishedAtMillis = item.createdAt,
                summary = extraction?.excerpt.orEmpty().ifBlank { item.twoLineExcerpt() },
                heroImageUrl = extraction?.leadImageUrl.orEmpty(),
                renderedHtml = if (succeeded) extraction.sanitizedHtml else "",
                renderedSource = if (succeeded) "extracted" else "read-later",
                baseUrl = extraction?.baseUrl.orEmpty().ifBlank { item.url },
                errorKind = extraction?.errorKind.orEmpty(),
                retryAfterAt = extraction?.retryAfterAt ?: 0L,
                feedRenderedHtml = "",
                feedBaseUrl = item.url,
                feedAvatarUrl = avatarUrl,
            )
        }
    }
}
