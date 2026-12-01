package com.simon.youtubereader

/**
 * Formats the build caption drawn under the home title.
 *
 * A blank or missing version name leaves the app name alone instead of trailing
 * a separator, so the skeleton still reads correctly before a version is set.
 */
internal fun versionLabel(appName: String, versionName: String?): String {
    val version = versionName?.trim().orEmpty()
    return if (version.isEmpty()) appName else "$appName $version"
}
