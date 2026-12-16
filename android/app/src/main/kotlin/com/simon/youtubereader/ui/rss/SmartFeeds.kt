package com.simon.youtubereader.ui.rss

import com.simon.youtubereader.data.ArticleItem

/**
 * The three smart feeds above the RSS list. Today matches the macOS
 * reader's 24-hour window, so an article stays "today" for a full day
 * after it was published regardless of the calendar date.
 */
object SmartFeeds {
    const val NONE = 0
    const val TODAY = 1
    const val ALL_UNREAD = 2
    const val STARRED = 3

    const val TODAY_WINDOW_MS = 24L * 60 * 60 * 1000

    data class Ids(val today: List<String>, val unread: List<String>, val starred: List<String>) {
        fun forFilter(filter: Int): List<String> = when (filter) {
            TODAY -> today
            ALL_UNREAD -> unread
            STARRED -> starred
            else -> unread
        }
    }

    fun ids(
        articles: List<ArticleItem>,
        readIds: Set<String>,
        starredIds: Set<String>,
        now: Long,
    ): Ids {
        val cutoff = now - TODAY_WINDOW_MS
        val today = mutableListOf<String>()
        val unread = mutableListOf<String>()
        val starred = mutableListOf<String>()
        for (article in articles) {
            if (!readIds.contains(article.id)) {
                unread += article.id
                if (article.publishedAtMillis in 1..Long.MAX_VALUE && article.publishedAtMillis >= cutoff) {
                    today += article.id
                }
            }
            if (starredIds.contains(article.id)) starred += article.id
        }
        return Ids(today = today, unread = unread, starred = starred)
    }

    fun filter(articles: List<ArticleItem>, filter: Int, ids: Ids): List<ArticleItem> {
        if (filter == NONE) return articles
        val keep = ids.forFilter(filter).toSet()
        return articles.filter { keep.contains(it.id) }
    }
}
