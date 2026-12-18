package com.simon.youtubereader.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import java.io.File

class FontNameReaderTest {
    @Test
    fun readsTheFamilyNameFromGeist() {
        val file = File("src/main/res/font/geist_regular.ttf")
        assertEquals("Geist", FontNameReader.familyName(file))
    }

    @Test
    fun missingOrNonFontFileReturnsNull() {
        assertNull(FontNameReader.familyName(File("src/main/res/font/does-not-exist.ttf")))
        assertNull(FontNameReader.familyName(File("src/main/res/values/strings.xml")))
    }

    @Test
    fun truncatedFontReturnsNull() {
        val truncated = File.createTempFile("truncated", ".ttf")
        try {
            truncated.writeBytes(byteArrayOf(0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0, 0, 0, 0, 0, 0))
            assertNull(FontNameReader.familyName(truncated))
        } finally {
            truncated.delete()
        }
    }
}
