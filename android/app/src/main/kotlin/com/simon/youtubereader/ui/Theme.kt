package com.simon.youtubereader.ui

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialExpressiveTheme
import androidx.compose.material3.MotionScheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.expressiveLightColorScheme
import androidx.compose.runtime.Composable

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
    MaterialExpressiveTheme(
        colorScheme = if (darkTheme) darkColorScheme() else expressiveLightColorScheme(),
        motionScheme = MotionScheme.expressive(),
        content = content,
    )
}
