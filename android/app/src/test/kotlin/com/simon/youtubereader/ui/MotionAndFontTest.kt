package com.simon.youtubereader.ui

import org.junit.Assert.assertEquals
import org.junit.Test

class MotionAndFontTest {
    @Test
    fun motionScaleAndReduceMotionResolveExpectedDurations() {
        assertEquals(200, folioScaledDurationMs(FolioFastDurationMs, motionScale = FolioMotionScaleNormal, reduceMotion = false))
        // 0.35x slow-mo matches folio-android-clean.html (`base / motionSpeed`): 200 / 0.35 = 571ms.
        assertEquals(571, folioScaledDurationMs(FolioFastDurationMs, motionScale = FolioMotionScaleSlow, reduceMotion = false))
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
    fun cardStaggerDelaysMatchPrototypeAndScaleWithMotionSpeed() {
        assertEquals(
            listOf(0, 28, 52, 74, 94, 112, 128, 142, 154, 166),
            FolioCardStaggerDelaysMs.toList(),
        )
        assertEquals(0, folioCardStaggerDelayMs(0, motionScale = FolioMotionScaleNormal))
        assertEquals(94, folioCardStaggerDelayMs(4, motionScale = FolioMotionScaleNormal))
        assertEquals(166, folioCardStaggerDelayMs(99, motionScale = FolioMotionScaleNormal))
        // Slow-motion 0.35x divides the stagger delay like other prototype motion durations.
        assertEquals(80, folioCardStaggerDelayMs(1, motionScale = FolioMotionScaleSlow))
        assertEquals(474, folioCardStaggerDelayMs(9, motionScale = FolioMotionScaleSlow))
        assertEquals(0, folioCardStaggerDelayMs(5, motionScale = 0f))
    }

    @Test
    fun cardEntranceUsesPrototypeShiftFadeAndReduceMotionValues() {
        assertEquals(280, FolioCardShiftDurationMs)
        assertEquals(210, FolioCardAlphaDurationMs)
        assertEquals(10f, FolioCardShiftDistanceDp, 0f)
        assertEquals(140, FolioReduceMotionDetailFadeMs)
        assertEquals(0.35f, FolioReduceMotionCardStartAlpha, 0f)
        assertEquals(280, FolioMedDurationMs)
    }

    @Test
    fun fontScaleResolvesNormalAndLarge() {
        assertEquals(1f, resolveFolioFontScale(fontScale13 = false), 0f)
        assertEquals(1.3f, resolveFolioFontScale(fontScale13 = true), 0f)
    }
}
