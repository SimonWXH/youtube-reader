package com.simon.youtubereader.ui

import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * The expected strings are the short clock form the macOS client shows for the
 * same `contentDetails.duration` values (`detailDuration`, detail.go:802-818,
 * over `core.DurationSeconds`, core/core.go:653-692).
 */
class CommonTest {

    @Test
    fun formatsMinutesAndSeconds() {
        assertEquals("12:00", formatDuration("PT12M"))
        assertEquals("9:05", formatDuration("PT9M5S"))
    }

    @Test
    fun formatsHoursWithPaddedMinutesAndSeconds() {
        assertEquals("1:02:03", formatDuration("PT1H2M3S"))
        assertEquals("2:00:00", formatDuration("PT2H"))
    }

    @Test
    fun floorsFractionalSeconds() {
        assertEquals("0:01", formatDuration("PT1.5S"))
    }

    @Test
    fun keepsUnparseableDurationsAsWritten() {
        assertEquals("12:34", formatDuration("12:34"))
        assertEquals("", formatDuration(""))
    }
}
