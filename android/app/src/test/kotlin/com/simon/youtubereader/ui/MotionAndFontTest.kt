package com.simon.youtubereader.ui

import org.junit.Assert.assertEquals
import org.junit.Test

class MotionAndFontTest {
    @Test
    fun motionScaleAndReduceMotionResolveExpectedDurations() {
        assertEquals(200, folioScaledDurationMs(FolioFastDurationMs, motionScale = FolioMotionScaleNormal, reduceMotion = false))
        assertEquals(70, folioScaledDurationMs(FolioFastDurationMs, motionScale = FolioMotionScaleSlow, reduceMotion = false))
        assertEquals(FolioReduceMotionFadeDurationMs, folioScaledDurationMs(FolioFastDurationMs, motionScale = FolioMotionScaleNormal, reduceMotion = true))
        assertEquals(FolioReduceMotionFadeDurationMs, folioScaledDurationMs(FolioFastDurationMs, motionScale = FolioMotionScaleSlow, reduceMotion = true))
    }

    @Test
    fun allTwentyFiveDesignKeyframesAreDeclared() {
        assertEquals(25, FolioKeyframe.entries.size)
        val names = FolioKeyframe.entries.map { it.cssName }.toSet()
        assertEquals(25, names.size)
    }

    @Test
    fun fontScaleResolvesNormalAndLarge() {
        assertEquals(1f, resolveFolioFontScale(fontScale13 = false), 0f)
        assertEquals(1.3f, resolveFolioFontScale(fontScale13 = true), 0f)
    }
}
