package com.simon.youtubereader.ui

import androidx.compose.material3.ColorScheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.ui.graphics.Color
import com.simon.youtubereader.data.ColorPalettePreset
import com.simon.youtubereader.data.ColorSchemeStyle
import kotlin.math.PI
import kotlin.math.roundToInt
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

private data class HslPaletteSpec(val hue: Float, val sat: Float)

private data class HslStyleSpec(
    val pSatMul: Float,
    val pMin: Float,
    val pMax: Float,
    val sMul: Float,
    val nSat: Float,
    val tShift: Float,
)

private fun hslPaletteSpec(preset: ColorPalettePreset): HslPaletteSpec = when (preset) {
    ColorPalettePreset.MIDNIGHT -> HslPaletteSpec(231f, 0.48f)
    ColorPalettePreset.NORDIC -> HslPaletteSpec(196f, 0.27f)
    ColorPalettePreset.FOREST -> HslPaletteSpec(150f, 0.42f)
    ColorPalettePreset.SUNSET -> HslPaletteSpec(14f, 0.55f)
    ColorPalettePreset.ROSE -> HslPaletteSpec(343f, 0.43f)
    ColorPalettePreset.LAVENDER -> HslPaletteSpec(253f, 0.30f)
    ColorPalettePreset.SLATE -> HslPaletteSpec(209f, 0.18f)
    ColorPalettePreset.OCEAN -> HslPaletteSpec(204f, 0.85f)
}

private fun hslStyleSpec(style: ColorSchemeStyle): HslStyleSpec = when (style) {
    ColorSchemeStyle.TONAL_SPOT -> HslStyleSpec(1f, 0.42f, 0.68f, 0.42f, 0.08f, 60f)
    ColorSchemeStyle.VIBRANT -> HslStyleSpec(1.25f, 0.60f, 0.90f, 0.65f, 0.12f, 45f)
    ColorSchemeStyle.EXPRESSIVE -> HslStyleSpec(1.15f, 0.54f, 0.82f, 0.55f, 0.14f, 150f)
    ColorSchemeStyle.NEUTRAL -> HslStyleSpec(0.35f, 0.10f, 0.28f, 0.20f, 0.04f, 30f)
}

/** CSS `hsl()` conversion matching the prototype's integer hue/saturation/lightness helpers. */
fun hslToColor(h: Float, s: Float, l: Float, alpha: Float = 1f): Color {
    val hue = ((h % 360f) + 360f) % 360f
    val sat = s.coerceIn(0f, 1f)
    val light = l.coerceIn(0f, 1f)
    val c = (1f - kotlin.math.abs(2f * light - 1f)) * sat
    val x = c * (1f - kotlin.math.abs((hue / 60f) % 2f - 1f))
    val m = light - c / 2f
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
        alpha = alpha,
    )
}

private fun HSL(h: Float, s: Float, l: Float): Color = hslToColor(h, s, l)

/**
 * The prototype passes hue/saturation/lightness through `Math.round` (whole
 * degrees and whole percent) before CSS parses the color, so palette tokens
 * must round the same way to match its rendered bytes exactly.
 */
private fun protoHsl(h: Float, s: Float, l: Float): Color {
    val hue = (((h % 360f) + 360f) % 360f).roundToInt().toFloat()
    val sat = (s.coerceIn(0f, 1f) * 100f).roundToInt() / 100f
    val light = (l.coerceIn(0f, 1f) * 100f).roundToInt() / 100f
    return HSL(hue, sat, light)
}

private fun interfaceName(preset: ColorPalettePreset): ColorPalettePreset = preset

/** Pure-black tokens for AMOLED when the system dynamic palette supplies the base colors. */
fun ColorScheme.withAmoledPureBlack(): ColorScheme = copy(
    background = Color.Black,
    surface = Color.Black,
    surfaceContainerLowest = Color(0xFF0A0A0A),
    surfaceContainerLow = Color.Black,
    surfaceContainer = Color(0xFF0B0B0B),
    surfaceContainerHigh = Color(0xFF1A1A1A),
    surfaceContainerHighest = Color(0xFF222222),
)

/** Pure-white tokens for AMOLED light mode when the system dynamic palette supplies the base colors. */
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
 * HSL tonal palette matching the prototype's `applyColorScheme()` exactly:
 * every surface derives from the palette hue and the style's neutral saturation
 * (so light mode keeps a near-neutral #F4F5F5 canvas instead of an OKLch tint).
 */
fun buildFolioColorScheme(
    seedColor: Color,
    style: ColorSchemeStyle,
    darkTheme: Boolean,
    amoledPureBlack: Boolean,
): ColorScheme = buildFolioColorScheme(
    palette = ColorPalettePreset.entries.firstOrNull { Color(it.seedColorArgb) == seedColor } ?: ColorPalettePreset.NORDIC,
    style = style,
    darkTheme = darkTheme,
    amoledPureBlack = amoledPureBlack,
)

fun buildFolioColorScheme(
    palette: ColorPalettePreset,
    style: ColorSchemeStyle,
    darkTheme: Boolean,
    amoledPureBlack: Boolean,
): ColorScheme {
    val p = hslPaletteSpec(palette)
    val st = hslStyleSpec(style)
    val h = p.hue
    val baseSat = p.sat.coerceIn(0.18f, 0.85f)
    val pSat = (baseSat * st.pSatMul).coerceIn(st.pMin, st.pMax)
    val sSat = (baseSat * st.sMul).coerceIn(0.06f, 0.48f)
    val nSat = st.nSat
    val secH = (h + if (style == ColorSchemeStyle.EXPRESSIVE) 24f else 8f) % 360f
    val terH = (h + st.tShift) % 360f

    if (darkTheme) {
        val amoled = amoledPureBlack
        return darkColorScheme(
            primary = protoHsl(h, pSat, 0.76f),
            onPrimary = protoHsl(h, pSat, 0.16f),
            primaryContainer = protoHsl(h, pSat * 0.85f, 0.26f),
            onPrimaryContainer = protoHsl(h, pSat * 0.8f, 0.91f),
            secondary = protoHsl(secH, sSat, 0.76f),
            onSecondary = protoHsl(secH, sSat, 0.16f),
            secondaryContainer = protoHsl(secH, sSat * 0.85f, 0.25f),
            onSecondaryContainer = protoHsl(secH, sSat * 0.75f, 0.9f),
            tertiary = protoHsl(terH, pSat * 0.7f, 0.76f),
            onTertiary = protoHsl(terH, pSat * 0.7f, 0.16f),
            tertiaryContainer = protoHsl(terH, pSat * 0.7f, 0.25f),
            onTertiaryContainer = protoHsl(terH, pSat * 0.7f, 0.9f),
            error = protoHsl(4f, 0.72f, 0.76f),
            onError = protoHsl(4f, 0.72f, 0.16f),
            errorContainer = protoHsl(4f, 0.48f, 0.24f),
            onErrorContainer = protoHsl(4f, 0.70f, 0.92f),
            background = if (amoled) Color.Black else protoHsl(h, nSat, 0.09f),
            onBackground = protoHsl(h, nSat * 0.5f, 0.92f),
            surface = if (amoled) Color(0xFF141414) else protoHsl(h, nSat, 0.155f),
            onSurface = protoHsl(h, nSat * 0.5f, 0.92f),
            surfaceVariant = if (amoled) Color(0xFF1D1D1D) else protoHsl(h, nSat, 0.195f),
            onSurfaceVariant = protoHsl(h, nSat, 0.72f),
            surfaceContainerLowest = if (amoled) Color(0xFF0A0A0A) else protoHsl(h, nSat, 0.125f),
            surfaceContainerLow = if (amoled) Color.Black else protoHsl(h, nSat, 0.09f),
            surfaceContainer = if (amoled) Color(0xFF141414) else protoHsl(h, nSat, 0.155f),
            surfaceContainerHigh = if (amoled) Color(0xFF1D1D1D) else protoHsl(h, nSat, 0.195f),
            surfaceContainerHighest = if (amoled) Color(0xFF262626) else protoHsl(h, nSat, 0.235f),
            outline = protoHsl(h, nSat * 1.2f, 0.48f),
            outlineVariant = if (amoled) Color(0xFF262626) else protoHsl(h, nSat * 1.2f, 0.26f),
        )
    }
    val pureLight = amoledPureBlack
    return lightColorScheme(
        primary = protoHsl(h, pSat, 0.36f),
        onPrimary = Color.White,
        primaryContainer = protoHsl(h, pSat * 0.72f, 0.90f),
        onPrimaryContainer = protoHsl(h, pSat * 0.9f, 0.16f),
        secondary = protoHsl(secH, sSat, 0.46f),
        onSecondary = Color.White,
        secondaryContainer = protoHsl(secH, sSat * 0.8f, 0.90f),
        onSecondaryContainer = protoHsl(secH, sSat * 0.9f, 0.17f),
        tertiary = protoHsl(terH, pSat * 0.65f, 0.46f),
        onTertiary = Color.White,
        tertiaryContainer = protoHsl(terH, pSat * 0.65f, 0.90f),
        onTertiaryContainer = protoHsl(terH, pSat * 0.8f, 0.17f),
        error = protoHsl(4f, 0.66f, 0.42f),
        onError = Color.White,
        errorContainer = protoHsl(4f, 0.78f, 0.93f),
        onErrorContainer = protoHsl(4f, 0.60f, 0.22f),
        background = if (pureLight) Color.White else protoHsl(h, nSat * 0.7f, 0.96f),
        onBackground = protoHsl(h, nSat, 0.12f),
        surface = protoHsl(h, nSat * 0.9f, 0.93f),
        onSurface = protoHsl(h, nSat, 0.12f),
        surfaceVariant = protoHsl(h, nSat, 0.895f),
        onSurfaceVariant = protoHsl(h, nSat * 1.1f, 0.36f),
        surfaceContainerLowest = Color.White,
        surfaceContainerLow = if (pureLight) Color.White else protoHsl(h, nSat * 0.7f, 0.96f),
        surfaceContainer = protoHsl(h, nSat * 0.9f, 0.93f),
        surfaceContainerHigh = protoHsl(h, nSat, 0.895f),
        surfaceContainerHighest = protoHsl(h, nSat, 0.865f),
        outline = protoHsl(h, nSat * 1.2f, 0.50f),
        outlineVariant = protoHsl(h, nSat * 1.1f, 0.84f),
    )
}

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
