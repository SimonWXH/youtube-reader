package com.simon.youtubereader.ui

import androidx.compose.material3.ColorScheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.ui.graphics.Color
import com.simon.youtubereader.data.ColorSchemeStyle
import kotlin.math.abs

/**
 * Lightweight, self-contained HSL tonal palette generator for the 8 preset
 * color schemes and 4 scheme styles. Avoids pulling in heavy external color
 * libraries while producing accessible light/dark Material 3 schemes and
 * optional AMOLED pure black surfaces.
 */
fun buildFolioColorScheme(
    seedColor: Color,
    style: ColorSchemeStyle,
    darkTheme: Boolean,
    amoledPureBlack: Boolean,
): ColorScheme {
    val hsl = rgbToHsl(seedColor)
    val baseHue = hsl[0]
    val baseSat = hsl[1].coerceIn(0.18f, 0.85f)

    val (primarySat, secondarySat, tertiaryHueShift, neutralSat) = when (style) {
        ColorSchemeStyle.TONAL_SPOT -> StyleProfile(
            primarySat = baseSat.coerceIn(0.42f, 0.68f),
            secondarySat = (baseSat * 0.42f).coerceIn(0.14f, 0.30f),
            tertiaryHueShift = 60f,
            neutralSat = 0.08f,
        )
        ColorSchemeStyle.VIBRANT -> StyleProfile(
            primarySat = (baseSat * 1.25f).coerceIn(0.60f, 0.90f),
            secondarySat = (baseSat * 0.65f).coerceIn(0.28f, 0.48f),
            tertiaryHueShift = 45f,
            neutralSat = 0.12f,
        )
        ColorSchemeStyle.EXPRESSIVE -> StyleProfile(
            primarySat = (baseSat * 1.15f).coerceIn(0.54f, 0.82f),
            secondarySat = (baseSat * 0.55f).coerceIn(0.24f, 0.42f),
            tertiaryHueShift = 150f,
            neutralSat = 0.14f,
        )
        ColorSchemeStyle.NEUTRAL -> StyleProfile(
            primarySat = (baseSat * 0.35f).coerceIn(0.10f, 0.28f),
            secondarySat = (baseSat * 0.20f).coerceIn(0.06f, 0.16f),
            tertiaryHueShift = 30f,
            neutralSat = 0.04f,
        )
    }

    val secondaryHue = (baseHue + if (style == ColorSchemeStyle.EXPRESSIVE) 24f else 8f) % 360f
    val tertiaryHue = (baseHue + tertiaryHueShift) % 360f

    val scheme = if (darkTheme) {
        darkColorScheme(
            primary = hslToColor(baseHue, primarySat, 0.78f),
            onPrimary = hslToColor(baseHue, primarySat, 0.18f),
            primaryContainer = hslToColor(baseHue, primarySat * 0.9f, 0.28f),
            onPrimaryContainer = hslToColor(baseHue, primarySat * 0.85f, 0.90f),
            secondary = hslToColor(secondaryHue, secondarySat, 0.78f),
            onSecondary = hslToColor(secondaryHue, secondarySat, 0.18f),
            secondaryContainer = hslToColor(secondaryHue, secondarySat * 0.9f, 0.28f),
            onSecondaryContainer = hslToColor(secondaryHue, secondarySat * 0.85f, 0.90f),
            tertiary = hslToColor(tertiaryHue, primarySat * 0.8f, 0.78f),
            onTertiary = hslToColor(tertiaryHue, primarySat * 0.8f, 0.18f),
            tertiaryContainer = hslToColor(tertiaryHue, primarySat * 0.75f, 0.28f),
            onTertiaryContainer = hslToColor(tertiaryHue, primarySat * 0.75f, 0.90f),
            background = hslToColor(baseHue, neutralSat, 0.08f),
            onBackground = hslToColor(baseHue, neutralSat * 0.5f, 0.91f),
            surface = hslToColor(baseHue, neutralSat, 0.08f),
            onSurface = hslToColor(baseHue, neutralSat * 0.5f, 0.91f),
            surfaceVariant = hslToColor(baseHue, neutralSat * 1.4f, 0.24f),
            onSurfaceVariant = hslToColor(baseHue, neutralSat, 0.76f),
            surfaceContainerLowest = hslToColor(baseHue, neutralSat, 0.05f),
            surfaceContainerLow = hslToColor(baseHue, neutralSat, 0.11f),
            surfaceContainer = hslToColor(baseHue, neutralSat, 0.14f),
            surfaceContainerHigh = hslToColor(baseHue, neutralSat, 0.17f),
            surfaceContainerHighest = hslToColor(baseHue, neutralSat, 0.21f),
            outline = hslToColor(baseHue, neutralSat * 1.2f, 0.48f),
            outlineVariant = hslToColor(baseHue, neutralSat * 1.2f, 0.26f),
        )
    } else {
        lightColorScheme(
            primary = hslToColor(baseHue, primarySat, 0.36f),
            onPrimary = Color.White,
            primaryContainer = hslToColor(baseHue, primarySat * 0.85f, 0.89f),
            onPrimaryContainer = hslToColor(baseHue, primarySat, 0.14f),
            secondary = hslToColor(secondaryHue, secondarySat, 0.38f),
            onSecondary = Color.White,
            secondaryContainer = hslToColor(secondaryHue, secondarySat * 0.85f, 0.89f),
            onSecondaryContainer = hslToColor(secondaryHue, secondarySat, 0.14f),
            tertiary = hslToColor(tertiaryHue, primarySat * 0.8f, 0.36f),
            onTertiary = Color.White,
            tertiaryContainer = hslToColor(tertiaryHue, primarySat * 0.75f, 0.89f),
            onTertiaryContainer = hslToColor(tertiaryHue, primarySat * 0.8f, 0.14f),
            background = hslToColor(baseHue, neutralSat, 0.98f),
            onBackground = hslToColor(baseHue, neutralSat, 0.11f),
            surface = hslToColor(baseHue, neutralSat, 0.98f),
            onSurface = hslToColor(baseHue, neutralSat, 0.11f),
            surfaceVariant = hslToColor(baseHue, neutralSat * 1.2f, 0.91f),
            onSurfaceVariant = hslToColor(baseHue, neutralSat * 1.2f, 0.32f),
            surfaceContainerLowest = Color.White,
            surfaceContainerLow = hslToColor(baseHue, neutralSat, 0.96f),
            surfaceContainer = hslToColor(baseHue, neutralSat, 0.93f),
            surfaceContainerHigh = hslToColor(baseHue, neutralSat, 0.90f),
            surfaceContainerHighest = hslToColor(baseHue, neutralSat, 0.87f),
            outline = hslToColor(baseHue, neutralSat * 1.2f, 0.50f),
            outlineVariant = hslToColor(baseHue, neutralSat * 1.2f, 0.80f),
        )
    }

    return if (darkTheme && amoledPureBlack) scheme.withAmoledPureBlack() else scheme
}

fun ColorScheme.withAmoledPureBlack(): ColorScheme = copy(
    background = Color.Black,
    surface = Color.Black,
    surfaceContainerLowest = Color.Black,
    surfaceContainerLow = Color(0xFF0A0A0A),
    surfaceContainer = Color(0xFF121212),
    surfaceContainerHigh = Color(0xFF1A1A1A),
    surfaceContainerHighest = Color(0xFF222222),
)

private data class StyleProfile(
    val primarySat: Float,
    val secondarySat: Float,
    val tertiaryHueShift: Float,
    val neutralSat: Float,
)

private fun rgbToHsl(color: Color): FloatArray {
    val r = color.red
    val g = color.green
    val b = color.blue
    val max = maxOf(r, g, b)
    val min = minOf(r, g, b)
    val delta = max - min
    val l = (max + min) / 2f
    val s = if (delta == 0f) 0f else delta / (1f - abs(2f * l - 1f))
    val h = when {
        delta == 0f -> 0f
        max == r -> 60f * (((g - b) / delta) % 6f)
        max == g -> 60f * (((b - r) / delta) + 2f)
        else -> 60f * (((r - g) / delta) + 4f)
    }
    return floatArrayOf(if (h < 0f) h + 360f else h, s.coerceIn(0f, 1f), l.coerceIn(0f, 1f))
}

private fun hslToColor(h: Float, s: Float, l: Float): Color {
    val hue = ((h % 360f) + 360f) % 360f
    val sat = s.coerceIn(0f, 1f)
    val lig = l.coerceIn(0f, 1f)
    val c = (1f - abs(2f * lig - 1f)) * sat
    val x = c * (1f - abs((hue / 60f) % 2f - 1f))
    val m = lig - c / 2f
    val (r1, g1, b1) = when {
        hue < 60f -> Triple(c, x, 0f)
        hue < 120f -> Triple(x, c, 0f)
        hue < 180f -> Triple(0f, c, x)
        hue < 240f -> Triple(0f, x, c)
        hue < 300f -> Triple(x, 0f, c)
        else -> Triple(c, 0f, x)
    }
    return Color(
        red = (r1 + m).coerceIn(0f, 1f),
        green = (g1 + m).coerceIn(0f, 1f),
        blue = (b1 + m).coerceIn(0f, 1f),
        alpha = 1f,
    )
}
