// Root build file for the Android client. Plugins are declared here, without
// being applied, so that every module resolves the same AGP and Kotlin versions
// from `gradle/libs.versions.toml`.
//
// There is deliberately no `org.jetbrains.kotlin.android` plugin: AGP 9 compiles
// Kotlin itself, and declaring the Compose compiler plugin at the pinned Kotlin
// version aligns the Kotlin Gradle plugin AGP uses to that same version.
plugins {
    alias(libs.plugins.android.application) apply false
    alias(libs.plugins.kotlin.compose) apply false
}
