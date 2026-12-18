package com.simon.youtubereader.ui

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialExpressiveTheme
import androidx.compose.material3.MotionScheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.expressiveLightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color

/**
 * Ink set for the quiet channel illustration card, ported from the macOS
 * `quietArtColors` so both platforms draw the same light and dark palette.
 * These live as theme tokens rather than in a composable so colour literals
 * stay in one place.
 */
@Immutable
data class QuietArtColors(
    val card: Color,
    val border: Color,
    val ink: Color,
    val soft: Color,
    val surface: Color,
    val yellow: Color,
    val green: Color,
    val coral: Color,
    val blue: Color,
    val deep: Color,
)

@Immutable
data class ExtendedColors(
    val quietArt: QuietArtColors,
)

val LightQuietArtColors = QuietArtColors(
    card = Color(0xFFF7F4EE),
    border = Color(0xFFE5DED2),
    ink = Color(0xFF3E3A35),
    soft = Color(0xFF8F877B),
    surface = Color(0xFFFFFDF8),
    yellow = Color(0xFFF2C879),
    green = Color(0xFFBFD8C2),
    coral = Color(0xFFE9A178),
    blue = Color(0xFF9BB7D4),
    deep = Color(0xFFE9A178),
)

val DarkQuietArtColors = QuietArtColors(
    card = Color(0xFF1C1B1A),
    border = Color(0xFF383431),
    ink = Color(0xFFEDE7DC),
    soft = Color(0xFFA8A096),
    surface = Color(0xFF272421),
    yellow = Color(0xFF6E5A35),
    green = Color(0xFF3D5A46),
    coral = Color(0xFFA85E42),
    blue = Color(0xFF46617E),
    deep = Color(0xFFE9A178),
)

val LocalExtendedColors = staticCompositionLocalOf {
    ExtendedColors(quietArt = LightQuietArtColors)
}

/**
 * The app's single theme entry point.
 *
 * Every screen sits inside [MaterialExpressiveTheme] with the expressive motion
 * scheme, so component motion (expanding sheets, morphing buttons) comes from
 * the theme rather than from per-screen animation specs. material3 1.5.0 ships
 * an expressive light scheme only, so dark mode pairs [darkColorScheme] with the
 * same motion scheme.
 */
@Composable
fun YouTubeReaderTheme(
    darkTheme: Boolean = isSystemInDarkTheme(),
    content: @Composable () -> Unit,
) {
    val extended = ExtendedColors(
        quietArt = if (darkTheme) DarkQuietArtColors else LightQuietArtColors,
    )
    CompositionLocalProvider(LocalExtendedColors provides extended) {
        MaterialExpressiveTheme(
            colorScheme = if (darkTheme) darkColorScheme() else expressiveLightColorScheme(),
            motionScheme = MotionScheme.expressive(),
            content = content,
        )
    }
}
