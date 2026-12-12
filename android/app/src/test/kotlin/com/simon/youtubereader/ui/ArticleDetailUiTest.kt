package com.simon.youtubereader.ui

import com.simon.youtubereader.data.ArticleItem
import com.simon.youtubereader.data.FullTextFetchPhase
import com.simon.youtubereader.ui.rss.ArticleBodySource
import com.simon.youtubereader.ui.rss.ArticleDetailUi
import com.simon.youtubereader.ui.rss.ArticleReaderStatus
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class ArticleDetailUiTest {

    private fun article(
        renderedHtml: String = "<p>Feed body.</p>",
        feedRenderedHtml: String = "<p>Feed body.</p>",
        renderedSource: String = "feed",
        errorKind: String = "",
        link: String = "https://example.com/a",
    ) = ArticleItem(
        id = "a",
        sourceTitle = "Feed",
        title = "Title",
        feedId = "feed:one",
        link = link,
        renderedHtml = renderedHtml,
        renderedSource = renderedSource,
        feedRenderedHtml = feedRenderedHtml,
        errorKind = errorKind,
    )

    @Test
    fun fetchingKeepsTheFeedBodyAndTheOriginalLink() {
        val view = ArticleDetailUi.view(article(), FullTextFetchPhase.FETCHING)

        assertEquals(ArticleReaderStatus.FETCHING, view.status)
        assertEquals(ArticleBodySource.FEED, view.bodySource)
        assertTrue(view.showOriginalLink)
    }

    @Test
    fun failedAttemptKeepsTheFeedBodyAndOffersRetry() {
        val view = ArticleDetailUi.view(
            article(errorKind = "fetch"),
            FullTextFetchPhase.FAILED,
        )

        assertEquals(ArticleReaderStatus.FAILED, view.status)
        assertEquals(ArticleBodySource.FEED, view.bodySource)
        assertTrue(view.showOriginalLink)
    }

    @Test
    fun aFailedRefetchKeepsAnEarlierStoredBody() {
        val view = ArticleDetailUi.view(
            article(
                renderedHtml = "<p>Stored full text.</p>",
                renderedSource = "extracted",
                errorKind = "not-full-text",
            ),
            FullTextFetchPhase.FAILED,
        )

        assertEquals(ArticleReaderStatus.FAILED, view.status)
        assertEquals(ArticleBodySource.EXTRACTED, view.bodySource)
    }

    @Test
    fun aSettledExtractionShowsFetchedStatus() {
        val view = ArticleDetailUi.view(
            article(renderedHtml = "<p>Stored full text.</p>", renderedSource = "extracted"),
            FullTextFetchPhase.SETTLED,
        )

        assertEquals(ArticleReaderStatus.FETCHED, view.status)
        assertEquals(ArticleBodySource.EXTRACTED, view.bodySource)
    }

    @Test
    fun aSettledFeedArticleShowsNoExtractionBadge() {
        val view = ArticleDetailUi.view(article(), FullTextFetchPhase.SETTLED)

        assertEquals(ArticleReaderStatus.NONE, view.status)
        assertEquals(ArticleBodySource.FEED, view.bodySource)
    }

    @Test
    fun theOriginalLinkStaysVisibleInEveryPhase() {
        for (phase in FullTextFetchPhase.values()) {
            assertTrue(ArticleDetailUi.view(article(), phase).showOriginalLink)
            assertTrue(
                "even a failed retry keeps the link",
                ArticleDetailUi.view(article(errorKind = "fetch"), phase).showOriginalLink,
            )
        }
    }

    @Test
    fun anArticleWithNoBodyAtAllIsUnavailableButKeepsItsLink() {
        val view = ArticleDetailUi.view(
            article(renderedHtml = "", feedRenderedHtml = ""),
            FullTextFetchPhase.FAILED,
        )

        assertEquals(ArticleReaderStatus.FAILED, view.status)
        assertEquals(ArticleBodySource.UNAVAILABLE, view.bodySource)
        assertTrue(view.showOriginalLink)
    }
}
