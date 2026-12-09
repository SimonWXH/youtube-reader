package com.simon.youtubereader.data

/**
 * The three states an article view can be in. The article screen always renders
 * something: feed content is never replaced by an empty view, and the original
 * link stays visible in every state, including [ERROR] and while a future
 * extraction is pending.
 *
 * [EXTRACTED] is a typed hole: extraction is not implemented yet, so any
 * attempt to fill it throws instead of silently producing content.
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

/**
 * Typed hole for the not-yet-implemented extraction result. Calling this always
 * throws; it exists so the state model has a named, unreachable slot rather
 * than an ad-hoc string.
 */
object ArticleExtraction {
    fun fill(html: String, baseUrl: String): Nothing =
        throw UnsupportedOperationException("article extraction is not implemented yet")
}
