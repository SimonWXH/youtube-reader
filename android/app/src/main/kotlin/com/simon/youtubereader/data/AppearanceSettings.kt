package com.simon.youtubereader.data

import android.content.Context
import android.os.Build

enum class ThemeMode(val wireName: String) {
    SYSTEM("system"),
    LIGHT("light"),
    DARK("dark"),
    ;

    companion object {
        fun fromWireName(value: String?): ThemeMode =
            entries.firstOrNull { it.wireName == value } ?: SYSTEM
    }
}

enum class ColorPalettePreset(val wireName: String, val seedColorArgb: Long) {
    MIDNIGHT("midnight", 0xFF3F51B5),
    NORDIC("nordic", 0xFF4F7A8A),
    FOREST("forest", 0xFF2E6F4E),
    SUNSET("sunset", 0xFFC75B39),
    ROSE("rose", 0xFFB84A6A),
    LAVENDER("lavender", 0xFF6B5BA6),
    SLATE("slate", 0xFF52606D),
    OCEAN("ocean", 0xFF0E6BA8),
    ;

    companion object {
        fun fromWireName(value: String?): ColorPalettePreset =
            entries.firstOrNull { it.wireName == value } ?: MIDNIGHT
    }
}

enum class ColorSchemeStyle(val wireName: String) {
    TONAL_SPOT("tonal_spot"),
    VIBRANT("vibrant"),
    EXPRESSIVE("expressive"),
    NEUTRAL("neutral"),
    ;

    companion object {
        fun fromWireName(value: String?): ColorSchemeStyle =
            entries.firstOrNull { it.wireName == value } ?: TONAL_SPOT
    }
}

data class AppearanceSettings(
    val themeMode: ThemeMode = ThemeMode.SYSTEM,
    val amoledPureBlack: Boolean = false,
    val dynamicColor: Boolean = false,
    val palette: ColorPalettePreset = ColorPalettePreset.MIDNIGHT,
    val schemeStyle: ColorSchemeStyle = ColorSchemeStyle.TONAL_SPOT,
    val reduceMotion: Boolean = false,
    val motionSlow: Boolean = false,
    val hapticsEnabled: Boolean = true,
    val dockFollowTheme: Boolean = false,
    val fontScale13: Boolean = false,
)

fun resolveDarkTheme(mode: ThemeMode, systemDark: Boolean): Boolean = when (mode) {
    ThemeMode.LIGHT -> false
    ThemeMode.DARK -> true
    ThemeMode.SYSTEM -> systemDark
}

fun isDynamicColorSupported(sdkInt: Int = Build.VERSION.SDK_INT): Boolean =
    sdkInt >= Build.VERSION_CODES.S

/** Local-only SharedPreferences store for appearance, motion, and haptics preferences. */
class AppearanceSettingsStore(context: Context) {
    private val prefs = context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    fun load(): AppearanceSettings = AppearanceSettings(
        themeMode = ThemeMode.fromWireName(prefs.getString(KEY_THEME, ThemeMode.SYSTEM.wireName)),
        amoledPureBlack = prefs.getBoolean(KEY_AMOLED_PURE_BLACK, false),
        dynamicColor = prefs.getBoolean(KEY_DYNAMIC_COLOR, false),
        palette = ColorPalettePreset.fromWireName(prefs.getString(KEY_PALETTE, ColorPalettePreset.MIDNIGHT.wireName)),
        schemeStyle = ColorSchemeStyle.fromWireName(prefs.getString(KEY_SCHEME_STYLE, ColorSchemeStyle.TONAL_SPOT.wireName)),
        reduceMotion = prefs.getBoolean(KEY_REDUCE_MOTION, false),
        motionSlow = prefs.getBoolean(KEY_MOTION_SLOW, false),
        hapticsEnabled = prefs.getBoolean(KEY_HAPTICS_ENABLED, true),
        dockFollowTheme = prefs.getBoolean(KEY_DOCK_FOLLOW_THEME, false),
        fontScale13 = prefs.getBoolean(KEY_FONT_SCALE_13, false),
    )

    fun save(settings: AppearanceSettings) {
        prefs.edit()
            .putString(KEY_THEME, settings.themeMode.wireName)
            .putBoolean(KEY_AMOLED_PURE_BLACK, settings.amoledPureBlack)
            .putBoolean(KEY_DYNAMIC_COLOR, settings.dynamicColor)
            .putString(KEY_PALETTE, settings.palette.wireName)
            .putString(KEY_SCHEME_STYLE, settings.schemeStyle.wireName)
            .putBoolean(KEY_REDUCE_MOTION, settings.reduceMotion)
            .putBoolean(KEY_MOTION_SLOW, settings.motionSlow)
            .putBoolean(KEY_HAPTICS_ENABLED, settings.hapticsEnabled)
            .putBoolean(KEY_DOCK_FOLLOW_THEME, settings.dockFollowTheme)
            .putBoolean(KEY_FONT_SCALE_13, settings.fontScale13)
            .apply()
    }

    companion object {
        const val PREFS_NAME = "youtube_reader"
        const val KEY_THEME = "theme"
        const val KEY_AMOLED_PURE_BLACK = "appearance_amoled_pure_black"
        const val KEY_DYNAMIC_COLOR = "appearance_dynamic_color"
        const val KEY_PALETTE = "appearance_palette"
        const val KEY_SCHEME_STYLE = "appearance_scheme_style"
        const val KEY_REDUCE_MOTION = "appearance_reduce_motion"
        const val KEY_MOTION_SLOW = "appearance_motion_slow"
        const val KEY_HAPTICS_ENABLED = "appearance_haptics_enabled"
        const val KEY_DOCK_FOLLOW_THEME = "appearance_dock_follow_theme"
        const val KEY_FONT_SCALE_13 = "appearance_font_scale_13"
    }
}
