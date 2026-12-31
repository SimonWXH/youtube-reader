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
            "sheet_all",
            "sheet_all_unwatched",
            "action_search",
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
            "settings_api_key_refreshing",
            "videos_refresh_failed",
            "videos_refresh_done",
            "videos_refresh_need_api_key",
            "videos_refresh_quota_paused",
            "videos_refresh_sync_unavailable",
            "videos_refresh_no_channels",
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

    @Test
    fun wereadAndFontFolderStringsAreTranslatedInBothLanguages() {
        val english = values("src/main/res/values/strings.xml")
        val chinese = values("src/main/res/values-zh-rCN/strings.xml")
        val newKeys = listOf(
            "settings_font_import",
            "settings_font_helper",
            "settings_font_remembered",
            "settings_font_rescan",
            "settings_font_forget",
            "settings_font_remember_failed",
            "settings_font_rescan_failed",
            "weread_sync",
            "weread_syncing",
            "weread_sync_done",
            "weread_badge_synced",
            "weread_badge_syncing",
            "weread_badge_logged_in",
            "weread_badge_offline",
            "weread_dismiss",
            "weread_login_title",
            "weread_login_help",
            "weread_login_label",
            "weread_login_submit",
            "weread_login_cancel",
            "weread_login_show",
            "weread_login_hide",
            "weread_login_open",
            "weread_login_relogin",
            "weread_login_signed_in",
            "weread_sign_out",
            "weread_error_cookie_invalid",
            "weread_error_cookie_missing",
            "weread_error_cookie_expired",
            "weread_error_network",
            "weread_error_server",
            "weread_empty_title",
            "weread_empty_body",
            "weread_tab_today",
            "weread_tab_review",
            "weread_tab_shelf",
            "weread_tab_stats",
            "weread_duration_hours_minutes",
            "weread_duration_hours",
            "weread_duration_minutes",
            "weread_duration_short_hours_minutes",
            "weread_duration_short_hours",
            "weread_duration_short_minutes",
            "weread_book_label",
            "weread_today_reading",
            "weread_cached_notes",
            "weread_cached_notes_synced",
            "weread_today_highlights",
            "weread_today_thoughts",
            "weread_today_streak",
            "weread_today_opened",
            "weread_today_no_book",
            "weread_recall_title",
            "weread_recall_next_quote",
            "weread_recall_next_book",
            "weread_recall_empty",
            "weread_empty_highlight",
            "weread_today_traces",
            "weread_today_traces_empty",
            "weread_review_random",
            "weread_review_by_book",
            "weread_review_by_month",
            "weread_review_calendar_title",
            "weread_review_calendar_month_count",
            "weread_review_day_notes",
            "weread_review_day_notes_empty",
            "weread_review_search_hint",
            "weread_review_search_results",
            "weread_review_search_empty",
            "weread_review_on_this_day",
            "weread_review_on_this_day_empty",
            "weread_review_by_book_empty",
            "weread_review_book_notes_empty",
            "weread_shelf_all",
            "weread_shelf_reading",
            "weread_shelf_finished",
            "weread_shelf_meta_progress",
            "weread_shelf_meta_finished",
            "weread_shelf_empty",
            "weread_shelf_section_empty",
            "weread_shelf_search_empty",
            "weread_detail_back",
            "weread_detail_breadcrumb",
            "weread_detail_meta",
            "weread_detail_counts",
            "weread_detail_sync_notes",
            "weread_detail_open",
            "weread_detail_new_note",
            "weread_detail_tab_highlights",
            "weread_detail_tab_notes",
            "weread_detail_tab_popular",
            "weread_detail_tab_reviews",
            "weread_detail_no_highlights",
            "weread_detail_no_thoughts",
            "weread_detail_no_reviews",
            "weread_detail_no_popular",
            "weread_detail_popular_loading",
            "weread_detail_popular_count",
            "weread_detail_position",
            "weread_detail_note_local",
            "weread_detail_note_dialog_title",
            "weread_detail_note_hint",
            "weread_detail_note_save",
            "weread_detail_note_delete",
            "weread_stats_week",
            "weread_stats_month",
            "weread_stats_year",
            "weread_stats_all",
            "weread_stats_reading_time",
            "weread_stats_sub",
            "weread_stats_daily",
            "weread_stats_top",
            "weread_stats_top_empty",
            "weread_stats_top_line",
            "weread_stats_preference",
            "weread_stats_preference_part",
        )

        newKeys.forEach { key ->
            assertTrue("missing English value for $key", english[key]?.isNotBlank() == true)
            assertTrue("missing Chinese value for $key", chinese[key]?.isNotBlank() == true)
        }
    }

    @Test
    fun bottomBarGestureAndBulkReadStringsAreTranslatedInBothLanguages() {
        val english = values("src/main/res/values/strings.xml")
        val chinese = values("src/main/res/values-zh-rCN/strings.xml")
        val keys = listOf(
            "bottom_bar_customize_subtitle",
            "bottom_bar_gestures_section",
            "bottom_bar_double_tap_videos_title",
            "bottom_bar_double_tap_videos_subtitle",
            "bottom_bar_double_tap_rss_title",
            "bottom_bar_double_tap_rss_subtitle",
            "bottom_bar_long_press_videos_title",
            "bottom_bar_long_press_videos_subtitle",
            "bottom_bar_long_press_rss_title",
            "bottom_bar_long_press_rss_subtitle",
            "bottom_bar_list_gestures_section",
            "bottom_bar_confirm_swipe_delete_title",
            "bottom_bar_confirm_swipe_delete_subtitle",
            "action_cancel",
            "action_undo",
            "mark_all_videos_read_confirm_title",
            "mark_all_videos_read_confirm_body",
            "mark_all_articles_read_confirm_title",
            "mark_all_articles_read_confirm_body",
            "videos_all_already_read",
            "rss_all_already_read",
            "read_later_confirm_delete_on",
            "read_later_confirm_delete_off",
            "read_later_confirm_delete_title",
            "read_later_confirm_delete_body",
            "read_later_deleted_item",
            "read_later_swipe_read",
        )
        val placeholderRegex = Regex("""%\d+\$[ds]""")
        keys.forEach { key ->
            assertTrue("missing English value for $key", english[key]?.isNotBlank() == true)
            assertTrue("missing Chinese value for $key", chinese[key]?.isNotBlank() == true)
            val enPlaceholders = placeholderRegex.findAll(english[key].orEmpty()).map { it.value }.toSet()
            val zhPlaceholders = placeholderRegex.findAll(chinese[key].orEmpty()).map { it.value }.toSet()
            assertTrue(
                "format placeholders differ for $key: en=$enPlaceholders zh=$zhPlaceholders",
                enPlaceholders == zhPlaceholders,
            )
        }
    }

    @Test
    fun channelsAndGroupsSheetStringsAreTranslatedInBothLanguages() {
        val english = values("src/main/res/values/strings.xml")
        val chinese = values("src/main/res/values-zh-rCN/strings.xml")
        val keys = listOf(
            "sheet_add_group",
            "sheet_add_channel",
            "rss_new_group_hint",
            "sheet_channel_input_hint",
            "rss_add_feed",
            "sheet_move_up",
            "sheet_move_down",
            "action_cancel",
            "sheet_unsubscribe",
            "sheet_unsubscribed",
            "action_undo",
        )
        val placeholderRegex = Regex("""%\d+\$[ds]""")
        keys.forEach { key ->
            assertTrue("missing English value for $key", english[key]?.isNotBlank() == true)
            assertTrue("missing Chinese value for $key", chinese[key]?.isNotBlank() == true)
            val enPlaceholders = placeholderRegex.findAll(english[key].orEmpty()).map { it.value }.toSet()
            val zhPlaceholders = placeholderRegex.findAll(chinese[key].orEmpty()).map { it.value }.toSet()
            assertTrue(
                "format placeholders differ for $key: en=$enPlaceholders zh=$zhPlaceholders",
                enPlaceholders == zhPlaceholders,
            )
        }
    }

    @Test
    fun prototypeAlignedAppearanceNavAndVideosStringsMatch() {
        val english = values("src/main/res/values/strings.xml")
        val chinese = values("src/main/res/values-zh-rCN/strings.xml")

        val expected = mapOf(
            "settings_theme" to ("Theme Mode" to "主题模式"),
            "settings_dock_follow_theme_title" to ("Accent bottom bar" to "底栏图标跟随主题色"),
            "settings_display_language_section" to ("Display &amp; Language" to "显示与语言"),
            "bottom_bar_customize" to ("Navigation Bar" to "导航栏定制"),
            "settings_sub_dock_title" to ("Navigation Bar" to "导航栏定制"),
            "bottom_bar_tabs_section" to ("Tab Order &amp; Visibility" to "标签排序与显隐"),
            "filter_all" to ("All" to "全部"),
            "filter_unwatched" to ("Unwatched" to "未看"),
            "filter_favorites" to ("Favorites" to "收藏"),
        )
        expected.forEach { (key, pair) ->
            org.junit.Assert.assertEquals("English mismatch for $key", pair.first, english[key])
            org.junit.Assert.assertEquals("Chinese mismatch for $key", pair.second, chinese[key])
        }
        assertTrue(english["bottom_bar_customize_hint"]?.isNotBlank() == true)
        assertTrue(chinese["bottom_bar_customize_hint"]?.isNotBlank() == true)
        assertTrue(chinese["settings_dock_follow_theme_subtitle"]?.contains("配色方案和风格") == true)
        assertTrue(chinese["empty_filtered_videos_body"]?.contains("未看") == true)
    }

    @Test
    fun bulkMarkReadToastStringsMatchThePrototypeInBothLanguages() {
        val english = values("src/main/res/values/strings.xml")
        val chinese = values("src/main/res/values-zh-rCN/strings.xml")
        assertTrue(english["toast_all_watched"]?.isNotBlank() == true)
        assertTrue(english["toast_all_read_rss"]?.isNotBlank() == true)
        assertTrue(english["action_read_done"]?.isNotBlank() == true)
        assertTrue(chinese["toast_all_watched"] == "已全部标记为已看")
        assertTrue(chinese["toast_all_read_rss"] == "已将当前列表标为已读")
        assertTrue(chinese["action_read_done"] == "已在本机标记已读")
    }
}
