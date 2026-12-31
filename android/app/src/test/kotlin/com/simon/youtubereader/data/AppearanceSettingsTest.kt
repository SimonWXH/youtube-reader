package com.simon.youtubereader.data

import androidx.compose.ui.graphics.Color
import com.simon.youtubereader.ui.buildFolioColorScheme
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** Covers persistence wire names, theme resolution, and palette generation for Folio 1222 batch 1A. */
class AppearanceSettingsTest {

    @Test
    fun defaultsMatchExistingExperience() {
        val defaults = AppearanceSettings()
        assertEquals(ThemeMode.SYSTEM, defaults.themeMode)
        assertFalse(defaults.amoledPureBlack)
        assertFalse(defaults.dynamicColor)
        assertEquals(ColorPalettePreset.MIDNIGHT, defaults.palette)
        assertEquals(ColorSchemeStyle.TONAL_SPOT, defaults.schemeStyle)
        assertFalse(defaults.reduceMotion)
        assertTrue(defaults.hapticsEnabled)
    }

    @Test
    fun wireNameRoundTripsAndFallsBackSafely() {
        ThemeMode.entries.forEach { mode ->
            assertEquals(mode, ThemeMode.fromWireName(mode.wireName))
        }
        assertEquals(ThemeMode.SYSTEM, ThemeMode.fromWireName("unknown"))
        assertEquals(ThemeMode.SYSTEM, ThemeMode.fromWireName(null))

        ColorPalettePreset.entries.forEach { preset ->
            assertEquals(preset, ColorPalettePreset.fromWireName(preset.wireName))
        }
        assertEquals(ColorPalettePreset.MIDNIGHT, ColorPalettePreset.fromWireName("missing"))

        ColorSchemeStyle.entries.forEach { style ->
            assertEquals(style, ColorSchemeStyle.fromWireName(style.wireName))
        }
        assertEquals(ColorSchemeStyle.TONAL_SPOT, ColorSchemeStyle.fromWireName("legacy"))
    }

    @Test
    fun resolvesDarkThemeAndDynamicColorSupport() {
        assertFalse(resolveDarkTheme(ThemeMode.LIGHT, systemDark = true))
        assertTrue(resolveDarkTheme(ThemeMode.DARK, systemDark = false))
        assertTrue(resolveDarkTheme(ThemeMode.SYSTEM, systemDark = true))
        assertFalse(resolveDarkTheme(ThemeMode.SYSTEM, systemDark = false))

        assertFalse(isDynamicColorSupported(30))
        assertTrue(isDynamicColorSupported(31))
        assertTrue(isDynamicColorSupported(35))
    }

    @Test
    fun paletteGeneratorBuildsDistinctSchemesAndAppliesAmoled() {
        val midnight = buildFolioColorScheme(
            seedColor = Color(ColorPalettePreset.MIDNIGHT.seedColorArgb),
            style = ColorSchemeStyle.TONAL_SPOT,
            darkTheme = true,
            amoledPureBlack = false,
        )
        val forest = buildFolioColorScheme(
            seedColor = Color(ColorPalettePreset.FOREST.seedColorArgb),
            style = ColorSchemeStyle.TONAL_SPOT,
            darkTheme = true,
            amoledPureBlack = false,
        )
        assertNotEquals(midnight.primary, forest.primary)
        assertNotEquals(Color.Black, midnight.background)

        val amoled = buildFolioColorScheme(
            seedColor = Color(ColorPalettePreset.MIDNIGHT.seedColorArgb),
            style = ColorSchemeStyle.VIBRANT,
            darkTheme = true,
            amoledPureBlack = true,
        )
        assertEquals(Color.Black, amoled.background)
        assertEquals(Color(0xFF141414), amoled.surface)
        assertEquals(Color(0xFF0A0A0A), amoled.surfaceContainerLowest)

        val light = buildFolioColorScheme(
            seedColor = Color(ColorPalettePreset.SUNSET.seedColorArgb),
            style = ColorSchemeStyle.EXPRESSIVE,
            darkTheme = false,
            amoledPureBlack = true,
        )
        assertNotEquals(Color.Black, light.background)
    }
}
