package com.simon.youtubereader.ui.rss

import com.simon.youtubereader.data.ArticleItem
import org.junit.Assert.assertEquals
import org.junit.Test

class SmartFeedsTest {

    private val now = 1_800_000_000_000L
    private val hour = 60L * 60 * 1000

    private fun article(id: String, ageHours: Long?) = ArticleItem(
        id = id,
        sourceTitle = "Feed",
        title = "Title $id",
        publishedAtMillis = ageHours?.let { now - it * hour } ?: 0L,
    )

    @Test
    fun todayIsTheLastTwentyFourHoursOfUnread() {
        val articles = listOf(
            article("fresh", 1),
            article("edge", 23),
            article("old", 25),
            article("undated", null),
        )
        val ids = SmartFeeds.ids(articles, readIds = emptySet(), starredIds = emptySet(), now = now)

        assertEquals(listOf("fresh", "edge"), ids.today)
        assertEquals(listOf("fresh", "edge", "old", "undated"), ids.unread)
    }

    @Test
    fun todayDropsFutureStamps() {
        val articles = listOf(article("fresh", 1), article("future", -2))
        val ids = SmartFeeds.ids(articles, readIds = emptySet(), starredIds = emptySet(), now = now)

        assertEquals(listOf("fresh"), ids.today)
        assertEquals(listOf("fresh", "future"), ids.unread)
    }

    @Test
    fun readArticlesLeaveTodayAndUnreadButKeepTheirStar() {
        val articles = listOf(article("a", 1), article("b", 1))
        val ids = SmartFeeds.ids(articles, readIds = setOf("a"), starredIds = setOf("a"), now = now)

        assertEquals(listOf("b"), ids.today)
        assertEquals(listOf("b"), ids.unread)
        assertEquals(listOf("a"), ids.starred)
    }

    @Test
    fun filterKeepsOnlyTheSelectedFeedAndNoneKeepsEverything() {
        val articles = listOf(article("fresh", 1), article("old", 30))
        val ids = SmartFeeds.ids(articles, readIds = emptySet(), starredIds = emptySet(), now = now)

        assertEquals(articles, SmartFeeds.filter(articles, SmartFeeds.NONE, ids))
        assertEquals(listOf("fresh"), SmartFeeds.filter(articles, SmartFeeds.TODAY, ids).map { it.id })
        assertEquals(listOf("fresh", "old"), SmartFeeds.filter(articles, SmartFeeds.ALL_UNREAD, ids).map { it.id })
    }
}
