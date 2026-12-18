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
            "rss_search_hint",
            "reading_typography",
            "reading_font_size",
            "reading_font_size_value",
            "reading_font_decrease",
            "reading_font_increase",
            "reading_width",
            "reading_width_narrow",
            "reading_width_medium",
            "reading_width_wide",
            "ai_summary_badge",
            "ai_summary_regenerate",
            "ai_summary_regenerating",
            "ai_summary_generating",
            "ai_summary_failed",
            "ai_summary_expand",
            "ai_summary_collapse",
            "ai_mode_original",
            "ai_mode_bilingual",
            "ai_mode_translated",
            "ai_translation_failed",
            "ai_translating_body",
            "settings_ai_section",
            "settings_ai_provider",
            "settings_ai_opencode_go",
            "settings_ai_deepseek",
            "settings_ai_opencode_key",
            "settings_ai_deepseek_key",
            "settings_ai_key_hint",
            "settings_ai_key_active",
            "settings_ai_key_helper",
            "settings_ai_key_missing",
            "settings_ai_key_reveal",
            "settings_ai_key_hide",
            "settings_ai_translation_section",
            "settings_ai_prompt",
            "settings_ai_prompt_reset",
            "settings_ai_prompt_helper",
            "settings_ai_auto_titles",
            "settings_ai_auto_titles_helper",
            "settings_ai_auto_body",
            "settings_ai_auto_body_helper",
        )

        newKeys.forEach { key ->
            assertTrue("missing English value for $key", english[key]?.isNotBlank() == true)
            assertTrue("missing Chinese value for $key", chinese[key]?.isNotBlank() == true)
        }
    }
}
