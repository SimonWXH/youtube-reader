package com.simon.youtubereader.ui

import androidx.compose.material3.ColorScheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.ui.graphics.Color
import com.simon.youtubereader.data.ColorSchemeStyle
import kotlin.math.PI
import kotlin.math.atan2
import kotlin.math.cbrt
import kotlin.math.cos
import kotlin.math.pow
import kotlin.math.sin
import kotlin.math.sqrt

/**
 * Perceptual OKLch color representation matching CSS `oklch(L C H / alpha)`.
 */
data class OklchColor(
    val l: Float,
    val c: Float,
    val h: Float,
    val alpha: Float = 1f,
)

/**
 * Reading theme tokens matching `READING_THEMES` in `folio-android-clean.html`.
 */
data class FolioReadingThemeTokens(
    val id: String,
    val nameZh: String,
    val nameEn: String,
    val background: Color,
    val foreground: Color,
    val border: Color,
    val highlight: Color,
    val aiBackground: Color,
    val aiBorder: Color,
    val aiAccent: Color?,
    val aiBadgeBackground: Color?,
    val aiChipOnBackground: Color?,
    val aiChipOnBorder: Color?,
    val aiChipOnForeground: Color?,
    val aiDivider: Color,
)

val FolioReadingThemes: List<FolioReadingThemeTokens> = listOf(
    FolioReadingThemeTokens(
        id = "soft",
        nameZh = "柔和",
        nameEn = "Soft",
        background = Color(0xFFF4EFE4),
        foreground = Color(0xFF2B2620),
        border = Color(0xFFE1D8C5),
        highlight = Color(0xFFF2C648).copy(alpha = 0.45f),
        aiBackground = Color(0xFFEAE1CE),
        aiBorder = Color(0xFFD8CBB2),
        aiAccent = Color(0xFF7D5324),
        aiBadgeBackground = Color(0xFF7D5324).copy(alpha = 0.13f),
        aiChipOnBackground = Color(0xFFE6DAC2),
        aiChipOnBorder = Color(0xFFCEBE9E),
        aiChipOnForeground = Color(0xFF5E3D18),
        aiDivider = Color(0xFF624522).copy(alpha = 0.13f),
    ),
    FolioReadingThemeTokens(
        id = "slate",
        nameZh = "青灰",
        nameEn = "Slate",
        background = Color(0xFFEBF0F3),
        foreground = Color(0xFF1E2930),
        border = Color(0xFFD2DCE2),
        highlight = Color(0xFFF2C648).copy(alpha = 0.45f),
        aiBackground = Color(0xFFDFE8EE),
        aiBorder = Color(0xFFC4D3DC),
        aiAccent = Color(0xFF335C72),
        aiBadgeBackground = Color(0xFF335C72).copy(alpha = 0.13f),
        aiChipOnBackground = Color(0xFFD5E2EA),
        aiChipOnBorder = Color(0xFFB4C8D4),
        aiChipOnForeground = Color(0xFF234556),
        aiDivider = Color(0xFF234556).copy(alpha = 0.12f),
    ),
    FolioReadingThemeTokens(
        id = "ink",
        nameZh = "墨白",
        nameEn = "Ink",
        background = Color(0xFFFFFFFF),
        foreground = Color(0xFF16181A),
        border = Color(0xFFE4E7EB),
        highlight = Color(0xFFFFE066).copy(alpha = 0.55f),
        aiBackground = Color(0xFFF5F6F8),
        aiBorder = Color(0xFFE2E5EA),
        aiAccent = null,
        aiBadgeBackground = null,
        aiChipOnBackground = null,
        aiChipOnBorder = null,
        aiChipOnForeground = null,
        aiDivider = Color(0xFF16181A).copy(alpha = 0.08f),
    ),
    FolioReadingThemeTokens(
        id = "night",
        nameZh = "夜间",
        nameEn = "Night",
        background = Color(0xFF141619),
        foreground = Color(0xFFDDE1E6),
        border = Color(0xFF2A2F36),
        highlight = Color(0xFFFFD646).copy(alpha = 0.28f),
        aiBackground = Color(0xFF1C2026),
        aiBorder = Color(0xFF2D333C),
        aiAccent = Color(0xFF8FB5C6),
        aiBadgeBackground = Color(0xFF8FB5C6).copy(alpha = 0.15f),
        aiChipOnBackground = Color(0xFF8FB5C6).copy(alpha = 0.16f),
        aiChipOnBorder = Color(0xFF8FB5C6).copy(alpha = 0.34f),
        aiChipOnForeground = Color(0xFFB8D6E3),
        aiDivider = Color(0xFFDDE1E6).copy(alpha = 0.10f),
    ),
)

/**
 * Self-contained OKLch → OKLab → Linear sRGB → sRGB tonal palette generator
 * for the 8 preset color schemes and 4 scheme styles, aligned with
 * `folio-android-clean.html`. Includes gamut clamping to valid sRGB [0, 1].
 */
fun buildFolioColorScheme(
    seedColor: Color,
    style: ColorSchemeStyle,
    darkTheme: Boolean,
    amoledPureBlack: Boolean,
): ColorScheme {
    val seed = colorToOklch(seedColor)
    val baseHue = normalizeHue(seed.h)
    val baseChroma = seed.c.coerceIn(0.03f, 0.24f)

    val profile = when (style) {
        ColorSchemeStyle.TONAL_SPOT -> StyleProfile(
            primaryChroma = baseChroma.coerceIn(0.06f, 0.14f),
            secondaryChroma = (baseChroma * 0.42f).coerceIn(0.02f, 0.06f),
            tertiaryHueShift = 60f,
            neutralChroma = 0.010f,
        )
        ColorSchemeStyle.VIBRANT -> StyleProfile(
            primaryChroma = (baseChroma * 1.25f).coerceIn(0.10f, 0.20f),
            secondaryChroma = (baseChroma * 0.65f).coerceIn(0.04f, 0.10f),
            tertiaryHueShift = 45f,
            neutralChroma = 0.015f,
        )
        ColorSchemeStyle.EXPRESSIVE -> StyleProfile(
            primaryChroma = (baseChroma * 1.15f).coerceIn(0.09f, 0.18f),
            secondaryChroma = (baseChroma * 0.55f).coerceIn(0.035f, 0.09f),
            tertiaryHueShift = 150f,
            neutralChroma = 0.018f,
        )
        ColorSchemeStyle.NEUTRAL -> StyleProfile(
            primaryChroma = (baseChroma * 0.35f).coerceIn(0.015f, 0.05f),
            secondaryChroma = (baseChroma * 0.20f).coerceIn(0.01f, 0.03f),
            tertiaryHueShift = 30f,
            neutralChroma = 0.005f,
        )
    }

    val secondaryHue = normalizeHue(baseHue + if (style == ColorSchemeStyle.EXPRESSIVE) 24f else 15f)
    val tertiaryHue = normalizeHue(baseHue + profile.tertiaryHueShift)

    val scheme = if (darkTheme) {
        darkColorScheme(
            primary = oklchToColor(0.76f, profile.primaryChroma, baseHue),
            onPrimary = oklchToColor(0.20f, profile.primaryChroma * 0.6f, baseHue),
            primaryContainer = oklchToColor(0.39f, profile.primaryChroma * 0.62f, baseHue),
            onPrimaryContainer = oklchToColor(0.92f, profile.primaryChroma * 0.5f, baseHue),
            secondary = oklchToColor(0.76f, profile.secondaryChroma, secondaryHue),
            onSecondary = oklchToColor(0.20f, profile.secondaryChroma * 0.6f, secondaryHue),
            secondaryContainer = oklchToColor(0.32f, profile.secondaryChroma * 0.8f, secondaryHue),
            onSecondaryContainer = oklchToColor(0.92f, profile.secondaryChroma * 0.5f, secondaryHue),
            tertiary = oklchToColor(0.76f, profile.primaryChroma * 0.75f, tertiaryHue),
            onTertiary = oklchToColor(0.20f, profile.primaryChroma * 0.5f, tertiaryHue),
            tertiaryContainer = oklchToColor(0.32f, profile.primaryChroma * 0.7f, tertiaryHue),
            onTertiaryContainer = oklchToColor(0.92f, profile.primaryChroma * 0.45f, tertiaryHue),
            background = oklchToColor(0.205f, profile.neutralChroma * 0.65f, baseHue),
            onBackground = oklchToColor(0.92f, profile.neutralChroma * 0.5f, baseHue),
            surface = oklchToColor(0.205f, profile.neutralChroma * 0.65f, baseHue),
            onSurface = oklchToColor(0.92f, profile.neutralChroma * 0.5f, baseHue),
            surfaceVariant = oklchToColor(0.28f, profile.neutralChroma * 1.1f, baseHue),
            onSurfaceVariant = oklchToColor(0.74f, profile.neutralChroma * 1.0f, baseHue),
            surfaceContainerLowest = oklchToColor(0.242f, profile.neutralChroma * 0.7f, baseHue),
            surfaceContainerLow = oklchToColor(0.212f, profile.neutralChroma * 0.65f, baseHue),
            surfaceContainer = oklchToColor(0.258f, profile.neutralChroma * 0.75f, baseHue),
            surfaceContainerHigh = oklchToColor(0.285f, profile.neutralChroma * 0.85f, baseHue),
            surfaceContainerHighest = oklchToColor(0.32f, profile.neutralChroma * 0.95f, baseHue),
            outline = oklchToColor(0.54f, profile.neutralChroma * 1.2f, baseHue),
            outlineVariant = oklchToColor(0.32f, profile.neutralChroma * 1.0f, baseHue),
        )
    } else {
        lightColorScheme(
            primary = oklchToColor(0.50f, profile.primaryChroma, baseHue),
            onPrimary = Color.White,
            primaryContainer = oklchToColor(0.90f, profile.primaryChroma * 0.56f, baseHue),
            onPrimaryContainer = oklchToColor(0.23f, profile.primaryChroma * 0.75f, baseHue),
            secondary = oklchToColor(0.46f, profile.secondaryChroma, secondaryHue),
            onSecondary = Color.White,
            secondaryContainer = oklchToColor(0.91f, profile.secondaryChroma * 0.85f, secondaryHue),
            onSecondaryContainer = oklchToColor(0.24f, profile.secondaryChroma * 1.1f, secondaryHue),
            tertiary = oklchToColor(0.46f, profile.primaryChroma * 0.75f, tertiaryHue),
            onTertiary = Color.White,
            tertiaryContainer = oklchToColor(0.91f, profile.primaryChroma * 0.45f, tertiaryHue),
            onTertiaryContainer = oklchToColor(0.25f, profile.primaryChroma * 0.65f, tertiaryHue),
            background = oklchToColor(0.975f, profile.neutralChroma * 0.6f, baseHue),
            onBackground = oklchToColor(0.20f, profile.neutralChroma * 1.4f, baseHue),
            surface = oklchToColor(0.975f, profile.neutralChroma * 0.6f, baseHue),
            onSurface = oklchToColor(0.20f, profile.neutralChroma * 1.4f, baseHue),
            surfaceVariant = oklchToColor(0.91f, profile.neutralChroma * 1.2f, baseHue),
            onSurfaceVariant = oklchToColor(0.45f, profile.neutralChroma * 1.8f, baseHue),
            surfaceContainerLowest = Color.White,
            surfaceContainerLow = oklchToColor(0.958f, profile.neutralChroma * 0.8f, baseHue),
            surfaceContainer = oklchToColor(0.935f, profile.neutralChroma, baseHue),
            surfaceContainerHigh = oklchToColor(0.91f, profile.neutralChroma * 1.2f, baseHue),
            surfaceContainerHighest = oklchToColor(0.885f, profile.neutralChroma * 1.4f, baseHue),
            outline = oklchToColor(0.58f, profile.neutralChroma * 2.0f, baseHue),
            outlineVariant = oklchToColor(0.86f, profile.neutralChroma * 1.2f, baseHue),
        )
    }

    return when {
        darkTheme && amoledPureBlack -> scheme.withAmoledPureBlack()
        !darkTheme && amoledPureBlack -> scheme.withAmoledPureWhite()
        else -> scheme
    }
}

fun ColorScheme.withAmoledPureBlack(): ColorScheme = copy(
    background = Color.Black,
    surface = Color.Black,
    surfaceContainerLowest = Color(0xFF0B0B0B),
    surfaceContainerLow = Color.Black,
    surfaceContainer = Color(0xFF0B0B0B),
    surfaceContainerHigh = Color(0xFF1A1A1A),
    surfaceContainerHighest = Color(0xFF222222),
)

fun ColorScheme.withAmoledPureWhite(): ColorScheme = copy(
    background = Color.White,
    surface = Color.White,
    surfaceContainerLowest = Color.White,
    surfaceContainerLow = Color.White,
    surfaceContainer = Color.White,
    surfaceContainerHigh = Color.White,
    surfaceContainerHighest = Color.White,
)

/**
 * Converts OKLch (`l` in 0..1, `c` >= 0, `h` in degrees) to sRGB [Color]
 * via OKLab → Linear sRGB → sRGB transfer function with gamut clamping.
 */
fun oklchToColor(l: Float, c: Float, h: Float, alpha: Float = 1f): Color {
    val rad = normalizeHue(h) * (PI.toFloat() / 180f)
    val chroma = c.coerceAtLeast(0f)
    val a = chroma * cos(rad)
    val b = chroma * sin(rad)
    return oklabToColor(l, a, b, alpha)
}

/**
 * Converts OKLab to sRGB [Color] using Björn Ottosson's reference matrices.
 */
fun oklabToColor(l: Float, a: Float, b: Float, alpha: Float = 1f): Color {
    val l_ = l + 0.3963377774f * a + 0.2158037573f * b
    val m_ = l - 0.1055613458f * a - 0.0638541728f * b
    val s_ = l - 0.0894841775f * a - 1.2914855480f * b

    val l3 = l_ * l_ * l_
    val m3 = m_ * m_ * m_
    val s3 = s_ * s_ * s_

    val lr = +4.0767416621f * l3 - 3.3077115913f * m3 + 0.2309699292f * s3
    val lg = -1.2684380046f * l3 + 2.6097574011f * m3 - 0.3413193965f * s3
    val lb = -0.0041960863f * l3 - 0.7034186147f * m3 + 1.7076147010f * s3

    return Color(
        red = linearToSrgb(lr).coerceIn(0f, 1f),
        green = linearToSrgb(lg).coerceIn(0f, 1f),
        blue = linearToSrgb(lb).coerceIn(0f, 1f),
        alpha = alpha.coerceIn(0f, 1f),
    )
}

/**
 * Converts sRGB [Color] to [OklchColor] via sRGB → Linear sRGB → OKLab → OKLch.
 */
fun colorToOklch(color: Color): OklchColor {
    val r = srgbToLinear(color.red)
    val g = srgbToLinear(color.green)
    val b = srgbToLinear(color.blue)

    val l_ = cbrt(0.4122214708f * r + 0.5363325363f * g + 0.0514459929f * b)
    val m_ = cbrt(0.2119034982f * r + 0.6806995451f * g + 0.1073969566f * b)
    val s_ = cbrt(0.0883024619f * r + 0.2817188376f * g + 0.6299787005f * b)

    val l = 0.2104542553f * l_ + 0.7936177850f * m_ - 0.0040720468f * s_
    val a = 1.9779984951f * l_ - 2.4285922050f * m_ + 0.4505937099f * s_
    val okB = 0.0259040371f * l_ + 0.7827717662f * m_ - 0.8086757660f * s_

    val c = sqrt(a * a + okB * okB)
    val h = if (c < 1e-6f) 0f else normalizeHue(atan2(okB, a) * (180f / PI.toFloat()))
    return OklchColor(l = l, c = c, h = h, alpha = color.alpha)
}

private fun srgbToLinear(value: Float): Float {
    val v = value.coerceIn(0f, 1f)
    return if (v <= 0.04045f) v / 12.92f else ((v + 0.055f) / 1.055f).pow(2.4f)
}

private fun linearToSrgb(value: Float): Float {
    if (value <= 0f) return 0f
    if (value >= 1f) return 1f
    return if (value <= 0.0031308f) 12.92f * value else 1.055f * value.pow(1f / 2.4f) - 0.055f
}

private fun normalizeHue(h: Float): Float {
    val mod = h % 360f
    return if (mod < 0f) mod + 360f else mod
}

private data class StyleProfile(
    val primaryChroma: Float,
    val secondaryChroma: Float,
    val tertiaryHueShift: Float,
    val neutralChroma: Float,
)
