package com.simon.youtubereader.ui

import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

/** Both languages must carry every string the new video page and sheet render. */
class LocalizedStringsTest {

    private fun values(path: String): Map<String, String> {
        val text = File(path).readText()
        val pattern = Regex("""<(?:string|plurals)\s+name="([^"]+)"\s*>(.*?)</(?:string|plurals)>""", RegexOption.DOT_MATCHES_ALL)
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
            "nav_read_later",
            "nav_weread",
            "title_read_later",
            "title_weread",
            "placeholder_read_later_title",
            "placeholder_read_later_body",
            "placeholder_weread_title",
            "placeholder_weread_body",
            "empty_channel_history_title",
            "empty_channel_history_body",
            "empty_channel_history_body_done",
            "action_load_history",
            "action_load_more_history",
            "history_loading",
            "history_loaded",
            "history_hint",
            "history_error_title",
            "history_error_quota",
            "history_error_no_uploads",
            "history_error_network",
            "history_empty_page",
            "history_need_api_key",
            "action_open_settings",
            "settings_bottom_bar",
            "bottom_bar_customize",
            "bottom_bar_customize_hint",
            "bottom_bar_keep_one",
            "bottom_bar_shown",
            "bottom_bar_hidden",
            "settings_reading",
            "settings_reading_font",
            "settings_reading_font_default",
            "settings_reading_font_builtin",
            "settings_reading_font_current",
            "settings_font_import",
            "settings_font_helper",
            "settings_font_imported",
            "settings_font_import_none",
            "settings_font_import_skipped",
        )

        newKeys.forEach { key ->
            assertTrue("missing English value for $key", english[key]?.isNotBlank() == true)
            assertTrue("missing Chinese value for $key", chinese[key]?.isNotBlank() == true)
        }
    }
}
