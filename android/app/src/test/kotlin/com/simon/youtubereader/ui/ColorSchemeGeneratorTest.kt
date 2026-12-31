package com.simon.youtubereader.ui

import androidx.compose.ui.graphics.Color
import com.simon.youtubereader.data.ColorPalettePreset
import com.simon.youtubereader.data.ColorSchemeStyle
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import kotlin.math.abs

class ColorSchemeGeneratorTest {
    private val maxChannelError = 1f / 255f

    private fun assertColorClose(expected: Color, actual: Color, label: String) {
        assertTrue(
            "$label red mismatch: expected=${expected.red}, actual=${actual.red}",
            abs(expected.red - actual.red) <= maxChannelError,
        )
        assertTrue(
            "$label green mismatch: expected=${expected.green}, actual=${actual.green}",
            abs(expected.green - actual.green) <= maxChannelError,
        )
        assertTrue(
            "$label blue mismatch: expected=${expected.blue}, actual=${actual.blue}",
            abs(expected.blue - actual.blue) <= maxChannelError,
        )
    }

    @Test
    fun oklchRoundTripMatchesSrgbWithinOneByte() {
        val samples = listOf(
            Color.Black,
            Color.White,
            Color(0xFF808080),
            Color(0xFF3F51B5),
            Color(0xFF4F7A8A),
            Color(0xFF2E6F4E),
            Color(0xFFC75B39),
            Color(0xFFB84A6A),
            Color(0xFF6B5BA6),
            Color(0xFF52606D),
            Color(0xFF0E6BA8),
        )
        for (sample in samples) {
            val oklch = colorToOklch(sample)
            val roundTrip = oklchToColor(oklch.l, oklch.c, oklch.h, oklch.alpha)
            assertColorClose(sample, roundTrip, "roundTrip($sample)")
        }
    }

    @Test
    fun oklchClampsOutOfGamutChromaToValidSrgb() {
        val clamped = oklchToColor(l = 0.7f, c = 0.5f, h = 140f)
        assertTrue(clamped.red in 0f..1f)
        assertTrue(clamped.green in 0f..1f)
        assertTrue(clamped.blue in 0f..1f)
        assertEquals(1f, clamped.alpha, 0f)
    }

    @Test
    fun buildFolioColorSchemeCoversAllPalettesStylesAndModes() {
        for (palette in ColorPalettePreset.entries) {
            for (style in ColorSchemeStyle.entries) {
                val light = buildFolioColorScheme(Color(palette.seedColorArgb), style, darkTheme = false, amoledPureBlack = false)
                val dark = buildFolioColorScheme(Color(palette.seedColorArgb), style, darkTheme = true, amoledPureBlack = false)
                val amoled = buildFolioColorScheme(Color(palette.seedColorArgb), style, darkTheme = true, amoledPureBlack = true)

                assertEquals(Color.White, light.surfaceContainerLowest)
                assertEquals(Color.White, light.onPrimary)
                assertTrue(dark.background.red > 0f || dark.background.green > 0f || dark.background.blue > 0f)
                assertEquals(Color.Black, amoled.background)
                assertEquals(Color(0xFF141414), amoled.surface)
                assertEquals(Color(0xFF0A0A0A), amoled.surfaceContainerLowest)
            }
        }
    }

    @Test
    fun readingThemesMatchAllFourDesignPresets() {
        assertEquals(listOf("soft", "slate", "ink", "night"), FolioReadingThemes.map { it.id })
        assertEquals(Color(0xFFF4EFE4), FolioReadingThemes[0].background)
        assertEquals(Color(0xFFEBF0F3), FolioReadingThemes[1].background)
        assertEquals(Color(0xFFFFFFFF), FolioReadingThemes[2].background)
        assertEquals(Color(0xFF141619), FolioReadingThemes[3].background)
    }
}
