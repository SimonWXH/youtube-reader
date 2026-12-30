package com.simon.youtubereader.ui

import android.os.Build
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.tween
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.MaterialExpressiveTheme
import androidx.compose.material3.MotionScheme
import androidx.compose.material3.dynamicDarkColorScheme
import androidx.compose.material3.dynamicLightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Density
import com.simon.youtubereader.data.AppearanceSettings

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
data class AiColors(
    val gradientStart: Color,
    val gradientEnd: Color,
    val sparkInk: Color,
)

@Immutable
data class WorkspaceBrandColors(
    val videos: Color,
    val rss: Color,
    val readLater: Color,
    val weRead: Color,
)

@Immutable
data class ExtendedColors(
    val quietArt: QuietArtColors,
    val ai: AiColors,
    val workspace: WorkspaceBrandColors,
    val warning: Color,
    val feedPalette: List<Color>,
    val feedInk: Color,
)

val LightWorkspaceBrandColors = WorkspaceBrandColors(
    videos = Color(0xFFFF0033),
    rss = Color(0xFF2BB24C),
    readLater = Color(0xFFF46B26),
    weRead = Color(0xFF35A8FF),
)

val DarkWorkspaceBrandColors = WorkspaceBrandColors(
    videos = Color(0xFFFF5B74),
    rss = Color(0xFF3AC75D),
    readLater = Color(0xFFFF8B52),
    weRead = Color(0xFF6CC3FF),
)

val LightAiColors = AiColors(
    gradientStart = Color(0xFF7C5CFF),
    gradientEnd = Color(0xFFF07FB5),
    sparkInk = Color(0xFF8A63FF),
)

val DarkAiColors = AiColors(
    gradientStart = Color(0xFF7C5CFF),
    gradientEnd = Color(0xFFF07FB5),
    sparkInk = Color(0xFFA78BFA),
)

val FeedGeometricPalette = listOf(
    Color(0xFFD95D4F),
    Color(0xFF2A9D8F),
    Color(0xFF3D7EA6),
    Color(0xFF7E64C4),
    Color(0xFFC95B83),
    Color(0xFF4E8F55),
    Color(0xFFD9882F),
    Color(0xFF3C8D9E),
)

val FeedGeometricInk = Color(0xFFFDF8EC).copy(alpha = 0.94f)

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
    ExtendedColors(
        quietArt = LightQuietArtColors,
        ai = LightAiColors,
        workspace = LightWorkspaceBrandColors,
        warning = Color(0xFF8A6224),
        feedPalette = FeedGeometricPalette,
        feedInk = FeedGeometricInk,
    )
}

/**
 * The appearance the app is rendering after the theme setting is applied,
 * which can differ from the system's colour scheme. Surfaces that paint their
 * own colours outside Compose, such as the article WebView, read this instead
 * of [isSystemInDarkTheme] so they never show the opposite scheme.
 */
val LocalAppDarkTheme = staticCompositionLocalOf { false }

/** True when the user enabled the in-app Reduce Motion toggle. */
val LocalReduceMotion = staticCompositionLocalOf { false }

/** Motion speed multiplier matching `--motion-scale` (`1f` normal, `0.35f` slow preview). */
val LocalMotionScale = staticCompositionLocalOf { 1f }

/** Font scale multiplier matching `--font-scale` (`1f` normal, `1.3f` large). */
val LocalFontScale = staticCompositionLocalOf { 1f }

/** True when global haptic feedback is enabled. */
val LocalHapticsEnabled = staticCompositionLocalOf { true }

/**
 * The app's single theme entry point.
 *
 * Every screen sits inside [MaterialExpressiveTheme]. Color schemes come from
 * Material You dynamic color when enabled and supported (Android 12+), or from
 * the OKLch tonal palette generator for the 8 preset palettes and 4 scheme
 * styles, with optional AMOLED pure black surfaces in dark mode.
 */
@Composable
fun YouTubeReaderTheme(
    darkTheme: Boolean = isSystemInDarkTheme(),
    appearance: AppearanceSettings = AppearanceSettings(),
    motionScale: Float = FolioMotionScaleNormal,
    content: @Composable () -> Unit,
) {
    val context = LocalContext.current
    val baseDensity = LocalDensity.current
    val fontScaleMultiplier = resolveFolioFontScale(appearance.fontScale13)
    val useDynamic = appearance.dynamicColor && Build.VERSION.SDK_INT >= Build.VERSION_CODES.S
    val baseScheme = if (useDynamic) {
        if (darkTheme) dynamicDarkColorScheme(context) else dynamicLightColorScheme(context)
    } else {
        buildFolioColorScheme(
            seedColor = Color(appearance.palette.seedColorArgb),
            style = appearance.schemeStyle,
            darkTheme = darkTheme,
            amoledPureBlack = appearance.amoledPureBlack,
        )
    }
    val colorScheme = when {
        useDynamic && darkTheme && appearance.amoledPureBlack -> baseScheme.withAmoledPureBlack()
        useDynamic && !darkTheme && appearance.amoledPureBlack -> baseScheme.withAmoledPureWhite()
        else -> baseScheme
    }
    val extended = ExtendedColors(
        quietArt = if (darkTheme) DarkQuietArtColors else LightQuietArtColors,
        ai = if (darkTheme) DarkAiColors else LightAiColors,
        workspace = if (darkTheme) DarkWorkspaceBrandColors else LightWorkspaceBrandColors,
        warning = if (darkTheme) Color(0xFFD4AB6A) else Color(0xFF8A6224),
        feedPalette = FeedGeometricPalette,
        feedInk = FeedGeometricInk,
    )
    val scaledDensity = Density(
        density = baseDensity.density,
        fontScale = baseDensity.fontScale * fontScaleMultiplier,
    )
    val effectiveMotionScale = if (appearance.motionSlow) FolioMotionScaleSlow else motionScale
    CompositionLocalProvider(
        LocalExtendedColors provides extended,
        LocalAppDarkTheme provides darkTheme,
        LocalReduceMotion provides appearance.reduceMotion,
        LocalMotionScale provides effectiveMotionScale,
        LocalFontScale provides fontScaleMultiplier,
        LocalHapticsEnabled provides appearance.hapticsEnabled,
        LocalDensity provides scaledDensity,
    ) {
        MaterialExpressiveTheme(
            colorScheme = colorScheme,
            motionScheme = if (appearance.reduceMotion) MotionScheme.standard() else MotionScheme.expressive(),
        ) {
            val wipeProgress = remember { Animatable(1f) }
            var lastDarkTheme by remember { mutableStateOf(darkTheme) }
            LaunchedEffect(darkTheme, appearance.reduceMotion, effectiveMotionScale) {
                if (darkTheme != lastDarkTheme) {
                    lastDarkTheme = darkTheme
                    if (appearance.reduceMotion) {
                        wipeProgress.snapTo(1f)
                    } else {
                        val dur = folioScaledDurationMs(
                            420,
                            motionScale = effectiveMotionScale,
                            reduceMotion = false,
                        )
                        wipeProgress.snapTo(0f)
                        wipeProgress.animateTo(1f, tween(durationMillis = dur, easing = FolioSpringSoftEasing))
                    }
                }
            }
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .graphicsLayer {
                        val p = wipeProgress.value
                        if (p < 1f) {
                            alpha = 0.25f + 0.75f * p
                            translationY = (1f - p) * 14f
                        }
                    },
            ) {
                content()
            }
        }
    }
}
