package com.simon.youtubereader.ui

import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

/** Both languages must carry every string the new video page and sheet render. */
class LocalizedStringsTest {

    private fun values(path: String): Map<String, String> {
        val text = File(path).readText()
        val pattern = Regex("""<string\s+name="([^"]+)"\s*>(.*?)</string>""", RegexOption.DOT_MATCHES_ALL)
        return pattern.findAll(text).associate { it.groupValues[1] to it.groupValues[2].trim() }
    }

    @Test
    fun newVideoPageStringsAreTranslatedInBothLanguages() {
        val english = values("src/main/res/values/strings.xml")
        val chinese = values("src/main/res/values-zh-rCN/strings.xml")
        val newKeys = listOf(
            "filter_favorites",
            "filter_all_channels",
            "empty_favorites_title",
            "empty_favorites_body",
            "empty_channel_videos_title",
            "empty_channel_videos_body",
            "action_open_youtube",
            "action_favorite",
            "action_unfavorite",
            "favorite_saved",
            "favorite_removed",
            "sheet_channels_groups",
            "sheet_all_unwatched",
            "sheet_groups",
            "sheet_channels",
        )

        newKeys.forEach { key ->
            assertTrue("missing English value for $key", english[key]?.isNotBlank() == true)
            assertTrue("missing Chinese value for $key", chinese[key]?.isNotBlank() == true)
        }
    }
}
