# folio for Android

The Android client of folio. This directory is its own Gradle build — run every command here, not from the repository root, so the Go/MyGo macOS app and this client stay independent.

The phone presents the same four workspaces as macOS — **Videos, RSS, Read Later and WeRead** — as a four-item floating capsule bottom bar whose order and visibility are customized in `Settings → Customize bottom bar` (at least one tab stays visible; long-press drag reorders; the preference is local-only). Every primary page opens the full-screen Settings page from a gear in its top bar. All four workspaces are functional; none is a placeholder. Videos and RSS share `youtube-reader-sync.json` from a folder granted through the Storage Access Framework: a read on either device wins and is never taken back. The Mac publishes the RSS subscription list in `rss.feeds` and the phone fetches those feeds itself with conditional requests; read states, stars, Read Later items/highlights and WeRead metadata use the same serialized read-merge-write cycle.

Videos uses a two-column 16:9 grid by default. Tapping the search icon expands the top bar in place into back, input and clear; the channel/group destinations live in a `ModalBottomSheet`, so no filter strip or permanent search field takes space from the grid. A channel with no recent uploads shows an illustrated empty-state card that can load earlier history pages (50 uploads per page, 2 quota units, 24-hour quota pause, per-channel cursor). RSS keeps its filter capsules and search, opens articles in a full-screen reader with a 12–26 sp font slider and 28/36/48 em reading widths, and renders AI summary/translation with local-only keys and model choices. Read Later saves links, imports Raindrop files, caches bodies for offline use and shows outline/highlight rails. WeRead uses the web-cookie login with four tabs, and pairs the Mac's login once by QR or six-digit LAN code; the Cookie stays in private app storage and never enters the sync file.

Shared UI rules are in [`docs/design/ui-principles.md`](../docs/design/ui-principles.md); this client's binding contract, mapping and behavior spec are under [`docs/android/`](../docs/android/README.md).

## Requirements

- JDK 21 (CI uses Temurin 21; the toolchain accepts 17 and newer).
- The Android SDK with `platforms;android-37.1` and `build-tools;37.0.0`.
  Point `ANDROID_HOME` at the SDK, or write `local.properties` with `sdk.dir=/path/to/sdk` (that file is gitignored, and neither path should ever be committed).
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

`assembleDebug` writes `android/app/build/outputs/apk/debug/app-debug.apk`, lint writes `android/app/build/reports/lint-results-debug.html`, and the unit test report is at `android/app/build/reports/tests/testDebugUnitTest/index.html`. Install the APK on a running device or emulator with `"$ANDROID_HOME/platform-tools/adb" install -r app/build/outputs/apk/debug/app-debug.apk`.

### Instrumented gesture and motion tests

`android/app/src/androidTest/kotlin/com/simon/youtubereader/ui/GestureMotionRegressionTest.kt` runs Compose UI tests on a device or emulator, driving `MainActivity` with deterministic `debug_state` gesture fixtures (`gesture_dock`, `gesture_videos`, `gesture_readlater`, `gesture_readlater_confirm`, `gesture_dock_customize`, `gesture_reader_rails`) and `performTouchInput` double-click / long-press / swipe / drag gestures. Assertions cover bottom-bar double-tap and long-press, sliding pill indicator, video pager left/right swipes, swipe-up/down top-chrome collapse with `mainClock` frozen at 0%/50%/100% of the 200ms animation, Read Later swipe actions and pull-to-refresh, delete-confirmation sheet swipe-down dismiss, system back closing video search, bottom-bar drag reorder, reader tick-rail drag, and a Reduce Motion variant.

Run on a connected device (with animations enabled):

```sh
ANDROID_SERIAL=<serial> ./gradlew --no-daemon connectedDebugAndroidTest
```

Keep the device unlocked, leave system animations enabled, and accept any OEM per-install confirmation dialog (MIUI/HyperOS shows one for each USB install) while Gradle installs the app and test APKs. The tests launch each fixture with `am start` through `UiAutomation` because MIUI rejects activity starts initiated by the app's own instrumentation process.

CI runs the same task in the independent `android-instrumented` job on an API 31 emulator; the required `android` job stays emulator-free.

## Versions

Everything is pinned in [`gradle/libs.versions.toml`](gradle/libs.versions.toml).

| Piece | Version | Why |
| --- | --- | --- |
| Android Gradle plugin | 9.5.3 | Latest stable at the time of writing, and Compose 1.12+ needs AGP 9.1.2 or newer. AGP 9 compiles Kotlin itself, so there is no `org.jetbrains.kotlin.android` plugin. |
| Gradle | 9.9.3 | Pinned by the wrapper, with a distribution checksum. |
| Kotlin | 2.4.21 | Declared through the Compose compiler plugin, whose version aligns the Kotlin Gradle plugin AGP uses. |
| Compose BOM | 2026.11.01 | Maps Compose 1.13.0 and material3 1.5.0 as one set. |
| material3 | 1.5.0 (from the BOM) | The first stable line with the full Material 3 Expressive API, including `MaterialExpressiveTheme` and `MotionScheme.expressive()`. |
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
      data/YouTube*.kt          API, refresh, backfill cursor, notifications, WorkManager
      data/ReadLater*.kt        saved links, highlights, imports, local cache
      data/Weread*.kt           web-cookie parsing, stats, local cache, one-time pairing
      data/Ai*.kt               two providers, model lists, summary/translation cache
      ui/Theme.kt               MaterialExpressiveTheme + expressive/dark schemes + ExtendedColors
      ui/Motion.kt              press feedback, expressive content transitions
      ui/GestureDebugPreview.kt deterministic gesture debug_state fixtures
      ui/FloatingBottomBar.kt   floating four-tab capsule bottom bar
      ui/BottomBarConfig.kt     four-tab order/visibility model + local store
      ui/AppRoot.kt             destination shell, per-workspace state, overlays
      ui/Common.kt              shared state panes, read dot, relative time, thumbnails
      ui/videos/                two-column grid, inline search, channel sheet, detail, empty art
      ui/rss/                   feed list, full-screen reader, rails, AI card, highlights
      ui/readlater/             saved links, reader, highlights and import
      ui/weread/                four tabs, book detail, stats and pairing panel
      ui/settings/              settings page + bottom bar customizer
    src/main/res/values/        English strings, light theme
    src/main/res/values-zh-rCN/ 简体中文 strings
    src/main/res/values-night/  dark theme window background
    src/test/kotlin/            JVM unit tests
    src/androidTest/kotlin/     Compose instrumented gesture/motion tests
```

## Continuous integration

[`.github/workflows/android.yml`](../.github/workflows/android.yml) runs `./gradlew --no-daemon lint testDebugUnitTest assembleDebug` on `ubuntu-latest` with JDK 21 for every pull request and reports the `android` check. It installs the SDK packages listed above itself, so it does not depend on what the runner image happens to carry. A separate `android-instrumented` job boots an API 31 x86_64 emulator and runs `./gradlew --no-daemon connectedDebugAndroidTest` with animations enabled, in parallel with the fast job, so a gesture/motion regression is reported as its own `android-instrumented` check without slowing or blocking the main Android job. Add `android-instrumented` to the branch protection required checks to make it block merges. The macOS `verify` job in `ci.yml` is untouched and the three checks are independent.
