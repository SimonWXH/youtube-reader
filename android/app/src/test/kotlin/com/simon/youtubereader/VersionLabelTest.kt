package com.simon.youtubereader

import org.junit.Assert.assertEquals
import org.junit.Test

class VersionLabelTest {

    @Test
    fun joinsNameAndVersion() {
        assertEquals("folio 0.1.0-beta.2", versionLabel("folio", "0.1.0-beta.2"))
    }

    @Test
    fun dropsAMissingVersion() {
        assertEquals("folio", versionLabel("folio", null))
    }

    @Test
    fun dropsABlankVersion() {
        assertEquals("folio", versionLabel("folio", "   "))
    }

    @Test
    fun trimsTheVersion() {
        assertEquals("folio 0.1.0-beta.2", versionLabel("folio", " 0.1.0-beta.2 "))
    }
}
