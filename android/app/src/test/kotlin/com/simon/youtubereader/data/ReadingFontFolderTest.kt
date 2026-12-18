package com.simon.youtubereader.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Pure rules behind the one-time font folder authorization. */
class ReadingFontFolderTest {

    @Test
    fun fontFolderLabelUsesTheFolderNameFromTheTreeId() {
        assertEquals("Fonts", ReadingFontStore.folderLabelFromTreeId("primary:Download/Fonts"))
        assertEquals("Fonts", ReadingFontStore.folderLabelFromTreeId("1234-5678:Fonts"))
        assertEquals("Fonts", ReadingFontStore.folderLabelFromTreeId("Fonts"))
    }

    @Test
    fun onlyTtfAndOtfFilesCountAsFonts() {
        assertTrue(ReadingFontStore.isFontFile("NotoSerifSC-Regular.otf"))
        assertTrue(ReadingFontStore.isFontFile("LXGWWenKai.TTF"))
        assertFalse(ReadingFontStore.isFontFile("readme.txt"))
        assertFalse(ReadingFontStore.isFontFile("font.ttf.part"))
    }
}
