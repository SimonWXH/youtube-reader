package com.simon.youtubereader

import org.junit.Assert.assertEquals
import org.junit.Test

class VersionLabelTest {

    @Test
    fun joinsNameAndVersion() {
        assertEquals("YouTube Reader 0.1.0", versionLabel("YouTube Reader", "0.1.0"))
    }

    @Test
    fun dropsAMissingVersion() {
        assertEquals("YouTube Reader", versionLabel("YouTube Reader", null))
    }

    @Test
    fun dropsABlankVersion() {
        assertEquals("YouTube Reader", versionLabel("YouTube Reader", "   "))
    }

    @Test
    fun trimsTheVersion() {
        assertEquals("YouTube Reader 0.1.0", versionLabel("YouTube Reader", " 0.1.0 "))
    }
}
