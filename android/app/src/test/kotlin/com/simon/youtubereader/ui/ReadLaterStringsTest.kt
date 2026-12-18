package com.simon.youtubereader.ui

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

/** Both languages carry every Read Later, tick rail and highlight string the new UI renders. */
class ReadLaterStringsTest {

    private fun values(path: String): Map<String, String> {
        val text = File(path).readText()
        val pattern = Regex("""<(?:string|plurals)\s+name="([^"]+)"\s*>(.*?)</(?:string|plurals)>""", RegexOption.DOT_MATCHES_ALL)
        return pattern.findAll(text).associate { it.groupValues[1] to it.groupValues[2].trim() }
    }

    @Test
    fun readLaterAndHighlightStringsExistInBothLanguages() {
        val english = values("src/main/res/values/strings.xml")
        val chinese = values("src/main/res/values-zh-rCN/strings.xml")
        val keys = listOf(
            "empty_setup_body_read_later",
            "empty_read_later_title",
            "empty_read_later_body",
            "empty_filtered_read_later_title",
            "empty_filtered_read_later_body",
            "read_later_add_link",
            "read_later_add_link_title",
            "read_later_add_link_helper",
            "read_later_invalid_url",
            "read_later_import_button",
            "read_later_search_hint",
            "read_later_source_raindrop",
            "read_later_source_rss",
            "read_later_source_manual",
            "read_later_unstar",
            "read_later_delete",
            "read_later_cached_offline",
            "read_later_highlights",
            "read_later_saved_badge",
            "action_save_to_read_later",
            "read_later_highlights_count",
            "read_later_notes_count",
            "read_later_link_added",
            "read_later_imported",
            "read_later_import_empty",
            "read_later_delete_done",
            "read_later_import_failed",
            "tick_rail_outline",
            "tick_rail_progress",
            "highlight_selected_count",
            "highlight_add_note",
            "highlight_edit_note",
            "highlight_save",
            "highlight_delete",
            "highlight_list_title",
            "highlight_synced_badge",
            "highlight_empty_body",
            "highlight_marked_passage",
            "highlight_block_label",
            "highlight_jump",
            "highlight_color_label",
            "highlight_note_hint",
            "highlight_saved",
            "highlight_removed",
        )
        keys.forEach { key ->
            assertTrue("missing English value for $key", english[key]?.isNotBlank() == true)
            assertTrue("missing Chinese value for $key", chinese[key]?.isNotBlank() == true)
            val enPlaceholders = Regex("%\\d+\\$[ds]").findAll(english[key].orEmpty()).map { it.value }.toSet()
            val zhPlaceholders = Regex("%\\d+\\$[ds]").findAll(chinese[key].orEmpty()).map { it.value }.toSet()
            assertEquals("format placeholders differ for $key", enPlaceholders, zhPlaceholders)
        }
    }
}
