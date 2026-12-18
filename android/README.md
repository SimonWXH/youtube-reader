# YouTube Reader for Android

The Android client of YouTube Reader. This directory is its own Gradle build -
run every command here, not from the repository root, so the Go/MyGo macOS app
and this client stay independent.

What ships today is the V1 vertical slice plus the first Android redesign phase:
the Videos and RSS lists and their detail screens read `youtube-reader-sync.json`
from a folder you grant through the Storage Access Framework, and marking a
video or an article read writes the same cross-device read record the macOS
client reads back. The Mac publishes the RSS subscription list in `rss.feeds`
and the phone fetches those feeds itself with conditional requests, keeping the
article bodies in a local cache. Only that list and the read state travel
through the sync file, a read is never taken back, so there is no mark-unread
here.

The primary navigation is a four-item floating capsule bottom bar (`Videos`,
`RSS`, `Read Later`, `WeRead`) whose order and visibility are customized in
`Settings -> Customize bottom bar` (at least one tab stays visible; long-press
drag reorders with `sh.calvin.reorderable`, and the preference is local-only).
Settings opens from the gear in each primary page's top bar instead of being a
bar tab. `Videos` uses a two-column 16:9 grid by default, and a channel with no
recent uploads shows an illustrated empty-state card that can load earlier
history pages through the YouTube Data API using the stored API key (50 uploads
per page, 2 quota units, 24-hour quota pause, per-channel cursor and backfilled
cache rows kept locally). `Read Later` and `WeRead` are standard empty-state
placeholder pages until their later phases.

## Requirements

- JDK 21 (CI uses Temurin 21; the toolchain accepts 17 and newer).
- The Android SDK with `platforms;android-37.1` and `build-tools;37.0.0`.
  Point `ANDROID_HOME` at the SDK, or write `local.properties` with
  `sdk.dir=/path/to/sdk` (that file is gitignored, and neither path should ever
  be committed).
- Gradle is not installed globally: `./gradlew` downloads the pinned Gradle.

```sh
export ANDROID_HOME="$HOME/Library/Android/sdk"
yes | "$ANDROID_HOME/cmdline-tools/latest/bin/sdkmanager" --install \
  "platforms;android-37.1" "build-tools;37.0.0"
```

## Build, lint and test

```sh
cd android
./gradlew --no-daemon lint testDebugUnitTest assembleDebug
```

`assembleDebug` writes `android/app/build/outputs/apk/debug/app-debug.apk`,
lint writes `android/app/build/reports/lint-results-debug.html`, and the unit
test report is at `android/app/build/reports/tests/testDebugUnitTest/index.html`.
Install the APK on a running device or emulator with
`"$ANDROID_HOME/platform-tools/adb" install -r app/build/outputs/apk/debug/app-debug.apk`.

There is no instrumentation (on-device) test yet, so nothing needs an emulator.

## Versions

Everything is pinned in [`gradle/libs.versions.toml`](gradle/libs.versions.toml).

| Piece | Version | Why |
| --- | --- | --- |
| Android Gradle plugin | 9.5.3 | Latest stable at the time of writing, and Compose 1.12+ needs AGP 9.1.2 or newer. AGP 9 compiles Kotlin itself, so there is no `org.jetbrains.kotlin.android` plugin. |
| Gradle | 9.9.3 | Pinned by the wrapper, with a distribution checksum. |
| Kotlin | 2.4.21 | Declared through the Compose compiler plugin, whose version aligns the Kotlin Gradle plugin AGP uses. |
| Compose BOM | 2026.11.01 | Maps Compose 1.13.0 and material3 1.5.0 as one set. |
| material3 | 1.5.0 (from the BOM) | The first stable line with the full Material 3 Expressive API, including `MaterialExpressiveTheme` and `MotionScheme.expressive()`. The 1.4.0 line has `MotionScheme` but no `MaterialExpressiveTheme`. |
| activity-compose | 1.13.0 | `enableEdgeToEdge()` and `setContent`. |
| compileSdk | 37, minor 1 | Compose 1.13 requires compiling against API 37.1 or newer; API 37.0 is rejected by its AAR metadata. |
| targetSdk | 37 | Targets the current platform behaviour. |
| minSdk | 24 | The lowest version worth supporting: it covers Android 7.0 and newer, where Compose, edge-to-edge and adaptive icons are all fully usable, and keeps pre-adaptive-icon devices on the fallback icon in `res/mipmap/ic_launcher.xml`. |
| reorderable | 3.1.0 | Apache-2.0 Compose drag-and-drop library (`sh.calvin.reorderable`) used by the bottom bar customizer; it provides long-press drag reorder for the four-tab row with `ReorderableRow` / `ReorderableItem` and haptics, which Compose foundation does not offer out of the box. |

## Layout

```
android/
  settings.gradle.kts           build root: declares the :app module and repositories
  build.gradle.kts              plugin versions, applied per module
  gradle/libs.versions.toml     every version in one place
  gradlew, gradle/wrapper/      the pinned Gradle
  app/
    build.gradle.kts            SDK levels, Compose and dependencies
    src/main/AndroidManifest.xml
    src/main/kotlin/com/simon/youtubereader/
      MainActivity.kt           enableEdgeToEdge() + setContent
      VersionLabel.kt           build caption formatting (the unit-tested seam)
      data/SyncFile.kt          lossless view over youtube-reader-sync.json + MergeSync
      data/SyncCycle.kt         read/merge pass over the tree: quarantine, staged write
      data/SyncRepository.kt    SAF tree, serialized read-merge-write cycles
      data/Rss*.kt              feed fetching, parsing, stable ids, article cache
      ui/Theme.kt               MaterialExpressiveTheme + MotionScheme.expressive(), quiet-art colors
      ui/Motion.kt              press feedback, expressive content transitions, floating pill surface
      ui/BottomBarConfig.kt     four-tab order/visibility model + local SharedPreferences store
      ui/FloatingBottomBar.kt   floating four-tab capsule bottom bar
      ui/PlaceholderScreen.kt   Read Later / WeRead empty placeholder pages with settings gear
      ui/AppRoot.kt             destination shell, filtered workspace state, backfill, detail overlays
      ui/Common.kt              shared state panes, read dot, relative time, thumbnails
      ui/videos/                two-column video grid, quiet channel empty state, backfill control, detail
      ui/rss/                   article list and article detail
      ui/settings/              settings page + bottom bar customizer
      data/ChannelHistory.kt    per-channel backfill cursor + uploads playlist derivation
    src/main/res/values/        English strings, light theme
    src/main/res/values-zh-rCN/ 简体中文 strings
    src/main/res/values-night/  dark theme window background
    src/test/kotlin/            JVM unit tests
```

## Continuous integration

[`.github/workflows/android.yml`](../.github/workflows/android.yml) runs
`./gradlew --no-daemon lint testDebugUnitTest assembleDebug` on `ubuntu-latest`
with JDK 21 for every pull request and reports the `android` check. It installs
the SDK packages listed above itself, so it does not depend on what the runner
image happens to carry. The macOS `verify` job in `ci.yml` is untouched and the
two checks are independent.
