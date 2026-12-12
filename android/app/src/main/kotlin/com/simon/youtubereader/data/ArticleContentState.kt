package com.simon.youtubereader.data

/**
 * The three states an article view can be in. The article screen always renders
 * something: feed content is never replaced by an empty view, and the original
 * link stays visible in every state, including [ERROR] and while extraction
 * is pending.
 *
 * [EXTRACTED] content only ever appears after an explicit trigger - the
 * user asking for the reader view, or the feed setting
 * `readerViewAlwaysEnabled` (report section 2.1). There is no length
 * heuristic and extraction never silently replaces feed content.
 */
enum class ArticleContentState(val wireValue: String) {
    FEED_CONTENT("feedContent"),
    EXTRACTED("extracted"),
    ERROR("error");

    companion object {
        fun fromWire(value: String?): ArticleContentState = when (value?.trim()?.lowercase()) {
            "extracted" -> EXTRACTED
            "error" -> ERROR
            else -> FEED_CONTENT
        }
    }
}

/** Why an extraction was triggered; recorded with the extraction, never guessed. */
enum class ExtractionTrigger {
    USER,
    FEED_SETTING,
}

/**
 * Trigger resolution for local extraction. Returns null when nothing asked
 * for extraction, so no network call happens on the strength of content
 * length or any other heuristic (report sections 2.1 and 8.2).
 */
object ArticleExtraction {

    fun resolveTrigger(userRequested: Boolean, feedSettingEnabled: Boolean): ExtractionTrigger? = when {
        userRequested -> ExtractionTrigger.USER
        feedSettingEnabled -> ExtractionTrigger.FEED_SETTING
        else -> null
    }

    /** A feed with the setting on extracts on open, unless already extracted. */
    fun shouldExtractOnOpen(feedSettingEnabled: Boolean, alreadyExtracted: Boolean): Boolean =
        feedSettingEnabled && !alreadyExtracted

    /** Typed hole left by the render base; extraction wiring replaces it at call sites. */
    fun fill(html: String, url: String): Nothing = throw UnsupportedOperationException()
}

/** What the reader's full-text action is showing for the open article. */
enum class FullTextFetchPhase { SETTLED, FETCHING, FAILED }

object FullTextFetch {
    /**
     * The phase one finished attempt leaves behind. Null is the
     * repository's only failure signal - it keeps feed content on screen
     * and offers the retry - so anything else settled the article.
     */
    fun outcomePhase(extracted: ArticleItem?): FullTextFetchPhase =
        if (extracted == null) FullTextFetchPhase.FAILED else FullTextFetchPhase.SETTLED
}
