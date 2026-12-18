package com.simon.youtubereader.ui.weread

import com.simon.youtubereader.data.WereadNote
import com.simon.youtubereader.data.WereadNoteKind
import org.junit.Assert.assertEquals
import org.junit.Test

/** The "Another book" action must skip every highlight from the current book. */
class WereadRecallTest {

    private fun note(id: String, bookId: String) =
        WereadNote(id = id, bookId = bookId, kind = WereadNoteKind.HIGHLIGHT, content = id)

    @Test
    fun nextBookSkipsRemainingHighlightsFromTheSameBook() {
        val highlights = listOf(
            note("a1", "b1"),
            note("a2", "b1"),
            note("a3", "b1"),
            note("b1", "b2"),
            note("b2", "b2"),
            note("c1", "b3"),
        )
        assertEquals(3, nextBookRecallOffset(highlights, 0))
        assertEquals(3, nextBookRecallOffset(highlights, 2))
        assertEquals(5, nextBookRecallOffset(highlights, 3))
        assertEquals(6, nextBookRecallOffset(highlights, 5))
    }

    @Test
    fun singleBookOrEmptyListKeepsTheCardOnTheSameQuote() {
        val oneBook = listOf(note("a1", "b1"), note("a2", "b1"))
        assertEquals(2, nextBookRecallOffset(oneBook, 0))
        assertEquals(1, nextBookRecallOffset(emptyList(), 1))
    }
}
