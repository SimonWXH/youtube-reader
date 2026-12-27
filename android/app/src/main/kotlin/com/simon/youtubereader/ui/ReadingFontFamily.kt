package com.simon.youtubereader.ui

import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import com.simon.youtubereader.R
import com.simon.youtubereader.data.ImportedFont

/** Font scale multipliers matching `--font-scale` in `folio-android-clean.html`. */
const val FolioFontScaleNormal = 1f
const val FolioFontScaleLarge = 1.3f

fun resolveFolioFontScale(fontScale13: Boolean): Float =
    if (fontScale13) FolioFontScaleLarge else FolioFontScaleNormal

/** Bundled Geist weights, used when no imported reading font is chosen. */
val GeistFontFamily: FontFamily = FontFamily(
    Font(R.font.geist_regular, FontWeight.Normal),
    Font(R.font.geist_medium, FontWeight.Medium),
    Font(R.font.geist_semibold, FontWeight.SemiBold),
)

/**
 * The Compose reading family for imported font files, with bundled Geist as
 * its fallback. The article body itself uses [com.simon.youtubereader.ui.rss.ArticleFont]
 * in the WebView; this gives the article header the same reading face.
 */
fun readingFontFamily(selected: ImportedFont?): FontFamily {
    if (selected == null || !selected.file.isFile) return GeistFontFamily
    return FontFamily(
        Font(selected.file, FontWeight.Normal),
        Font(R.font.geist_regular, FontWeight.Normal),
        Font(R.font.geist_medium, FontWeight.Medium),
        Font(R.font.geist_semibold, FontWeight.SemiBold),
    )
}
