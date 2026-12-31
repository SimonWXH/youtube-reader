package com.simon.youtubereader

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class VersionConsistencyTest {

    @Test
    fun buildConfigVersionMatchesReleaseVersion() {
        assertEquals("0.1.0-beta.2", BuildConfig.VERSION_NAME)
    }

    @Test
    fun aboutVersionLabelKeepsPrereleaseSuffix() {
        val label = versionLabel("folio", BuildConfig.VERSION_NAME)
        assertEquals("folio 0.1.0-beta.2", label)
        assertEquals("0.1.0-beta.2", versionFromLabel(label))
    }

    @Test
    fun versionFromLabelFallsBackWhenBlank() {
        assertEquals("0.1.0", versionFromLabel(""))
        assertTrue(versionFromLabel("folio 0.1.0-beta.2").isNotEmpty())
    }
}
