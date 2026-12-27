# folio

folio is a local-first subscription reader for one person, on macOS and Android. The macOS app is built with Go 1.27+ and MyGo v0.10.0 native UI (`github.com/egoist/mygo/ui`); there is no frontend, webview, HTML or JavaScript in the app chrome. The Android client lives in [`android/`](android/README.md) and is a separate Gradle build.

The interface is bilingual (English by default, 简体中文 switchable in Settings), ships light and dark palettes that are authored separately rather than inverted, and is organized into four workspaces: **Videos, RSS, Read Later and WeRead**. UI rules are authoritative in [`docs/design/ui-principles.md`](docs/design/ui-principles.md) (shared) and [`docs/macos/ui-spec.md`](docs/macos/ui-spec.md) (this client); the Android contract is under [`docs/android/`](docs/android/README.md).

## Requirements

- Go 1.27+
- macOS arm64 for the signed `.app` and DMG build
- A YouTube Data API v3 key entered in Settings (local only, never bundled or synced)

## Develop and build

```sh
go tool mygo dev
make test
make build
make dmg
make dmg-path
```

`make build` runs `Scripts/build-helper.sh` to build the standalone helper into `resources/darwin`, compiles the app, and signs `dist/darwin-arm64/folio.app` through `Scripts/sign-app.sh`: it uses the local stable signing identity when `SIGN_IDENTITY` (default `YouTube Reader Local Signing`) matches one installed in the keychain, and falls back to ad-hoc signing with `codesign --force --sign -` when it does not. `make dmg` packages that signed bundle and an `/Applications` symlink into a compressed UDZO disk image with `hdiutil`, and `make dmg-path` prints the image path. The build is signed locally, ad hoc on CI and on any machine without the identity, and not notarized; there is no Developer ID, Team ID, or stapler step.

Rebuilds stay the same program to macOS: `make build` signs with the self-signed code signing certificate `YouTube Reader Local Signing` while the keychain holds it, so every reinstall keeps one signature identity for the app and its background helper and macOS stops re-asking whether `ytreader-helper` may run in the background. Create that certificate once in the login keychain as a self-signed code signing certificate with exactly that name (Keychain Access -> Certificate Assistant -> Create a Certificate, Identity Type Self Signed Root, Certificate Type Code Signing) - no Apple Developer account, team, or trust setting is involved - and confirm that `security find-identity -p codesigning` lists it. A certified build prints `mode=local-identity identity="YouTube Reader Local Signing" sha1=<hash>` before it signs; the ad-hoc fallback line names the requested identity and the reason it did not match. The first build under a newly created certificate is still a one-time identity change, so one last background-activity approval can appear. `SIGN_IDENTITY` also takes another certificate name, a 40-character SHA-1 hash when two certificates share a name, or `-` to sign ad hoc on purpose.

## Installation

1. Open the disk image and drag **folio** into `/Applications`.
2. On first launch, macOS will block the unnotarized app. Allow it through **System Settings** -> **Privacy & Security** -> **Open Anyway**, or remove the quarantine attribute from the installed bundle with `xattr -d com.apple.quarantine "/Applications/folio.app"`.

See [`.github/release-notes.md`](.github/release-notes.md) for the complete first-launch instructions.

## Continuous integration and releases

`.github/workflows/ci.yml` is the macOS pull-request gate: it vets, tests, builds the app and DMG with `make dmg`, and verifies the image at `make dmg-path` on a macOS arm64 runner using the Go version from `go.mod`. Pull requests that change only Markdown files still report the required `verify` check, but skip the build and tests. There is no `push` trigger; after a direct push to `main` or a merge whose tree differs from the tested pull-request head, start CI manually with `workflow_dispatch`.

`.github/workflows/android.yml` is the independent Android pull-request gate (`android` check on `ubuntu-latest`); see [`android/README.md`](android/README.md#continuous-integration) for details.

`.github/workflows/release.yml` runs on pushed `v*` tags. The tag must be exactly `v` plus the matching version in both `mygo.json` and `android/app/build.gradle.kts` (`versionName`), for example `v0.1.0-beta.1` for version `0.1.0-beta.1`. Releases follow the deliberate prerelease-only policy: macOS (`make dmg` and `hdiutil verify`) and Android (`./gradlew --no-daemon lint testDebugUnitTest assembleRelease`) build in parallel, and the release job attaches both `youtube-reader-<version>-arm64.dmg` (ad-hoc signed UDZO) and `youtube-reader-<version>-android.apk` (R8-minified, debug-signed) with bilingual notes from `.github/release-notes.md` (falling back to GitHub-generated notes only when that file is absent) to a GitHub prerelease. There is no stable-release path.

## Features

- **Videos**: YouTube Data API v3 only (`channels.list`, `playlistItems.list`, `videos.list`), no `search.list` and no server. Shorts are filtered. Refresh reads at most three pages with a 30-day cutoff; a channel page can load 50 earlier uploads per click from a saved cursor (2 quota units). Channels and OPML groups are reordered and regrouped by drag, with counts and per-group fold state kept locally. Favorites, unread dots and per-channel notification opt-in (default off) sync or stay local as appropriate.
- **RSS**: dual-mode add (feed URL or website with `<link>` discovery), Smart Feeds (Today / All Unread / Starred), groups, starred articles, automatic per-feed full-text fetch with a three-worker queue and a 100-rune fallback to the feed summary, and OPML import/export. The reader is a native three-pane layout: article list, 36 em reading column, and a 24 pt section rail with hover previews. J/K/M/S and Command-O/Command-Shift-U drive the workspace without a pointer.
- **Read Later**: save a link directly or send an article from the RSS reader; bodies are fetched on demand and cached for offline reading. A left outline rail and a right highlight rail support jump navigation and text selection highlights; highlights store rune ranges per block so they survive font-size changes. Links, highlights and notes sync; bodies stay local. The Firefox extension under `extensions/firefox-read-later/` posts to `http://127.0.0.1:17832/read-later`.
- **WeRead**: web-cookie sign-in through a QR login panel or pasted Cookie, with four tabs (Today / Review / Shelf with book detail / Stats). Stats are built from `/web/book/readinfo` daily data; highlights, thoughts and popular highlights are synced. The official Skill gateway parser remains as a historical compatibility path. Pairing the Mac login to Android uses a one-time LAN code (six digits, 120-second lifetime) or QR payload; the Cookie never enters the sync file, logs or fixtures.
- **AI reading**: two providers (OpenCode Go and DeepSeek) with masked keys, reveal toggles, and per-provider model selectors populated from each provider's OpenAI-compatible `/models` endpoint. Summaries and translations use the selected model; keys and models stay on this Mac. Simplified-Chinese articles skip AI translation by default.
- **Settings**: a 520 × 540 window with General, Backups, Notifications, API and Reading panes. It owns refresh interval, Shorts, grid columns, interface language, the local helper, favorites backup, the sync file, notification consent, credentials and numeric font sizes for body/summary/translation.
- **Sync**: one JSON file (`~/Library/Application Support/YouTubeReader/youtube-reader-sync.json` by default, configurable in Settings) carries groups, membership, read states (any device read wins), favorites, RSS subscriptions/reads/stars, and Read Later items/highlights, with tombstones and atomic read-before-write. SQLite, API keys, AI keys and models, the WeRead Cookie, notification preferences, local UI preferences, locks, queues and logs are never synced.

Detailed screen-by-screen rules live in [`docs/macos/ui-spec.md`](docs/macos/ui-spec.md).

## Visual design

The main window uses its own frame: a hidden-inset title bar leaves the traffic lights inside a **40 pt unified top bar** (inset 14 pt from the left, vertically centered) carrying the folio wordmark, sidebar toggle and overflow menu, above a **48 pt navigation rail** whose four slots carry measured **15 pt icons** in the active workspace's brand colour and muted idle grey otherwise. The Videos page has no filter strip, so the grid starts directly below the top bar and its search field sits in the pinned sidebar header; the RSS workspace keeps its 44 pt filter strip. The 340 pt floating detail panel (280–480 pt) opens over the grid in 420 ms with a short jelly overshoot and closes in 220 ms; Reduce Motion switches instantly.

Main window and Settings share one token vocabulary in `ui/theme.go` and `ui/typography.go`: warm neutral surfaces (`#f7f7f5` / `#ffffff` light, `#191a1c` / `#25272b` dark), a single blue accent, and re-derived dark colors with small elevation steps instead of inverted light values. Reading text uses bundled Geist for Latin with LXGW WenKai and Sarasa UI SC fallbacks for Chinese; a reader can choose a system font instead. Spacing follows a single 4 pt ladder (4/8/12/16/20/24/32, extended to 40 and 48). The sidebar defaults to 260 pt and resizes 220–320 pt; the RSS article list defaults to 400 pt and resizes 260–480 pt while the reader keeps at least 320 pt and centers a 36 em text column. Every control exposes default, hover, focus, active, disabled, loading, error and success faces with a visible focus ring and a reduced-motion fallback. Empty, loading, error, offline and content states are all shipping views, not mockups.

## Known limitations

- Click routing depends on macOS delivering a notification click and on notification permission being granted. Physical cold-click verification for helper notifications remains manual.
- A narrow race can drop a notification handed off just before the app shows it; the helper never waits on the display.
- Notification permission must be granted in macOS System Settings the first time a notification is posted; refusal is remembered locally.
- LaunchAgent registration and live notification delivery still need manual verification on the captain's Mac.

## Verification

```sh
make test
make build
make dmg
hdiutil verify "$(make --no-print-directory dmg-path)"
codesign -dv --verbose=4 "dist/darwin-arm64/folio.app"
```

Re-run the status surface renders after touching it:

```sh
swift Scripts/status-icons.swift
MYGO_STATUS_SCREENSHOTS=/tmp/status-shots go test -run TestStatusScreenshots .
```

To confirm the disk image contains the install shortcut, attach it and check that `Applications` is a symlink to `/Applications`:

```sh
DMG=$(make --no-print-directory dmg-path)
MNT=$(mktemp -d)
hdiutil attach -readonly -nobrowse -mountpoint "$MNT" "$DMG"
ls -l "$MNT/Applications"
hdiutil detach "$MNT"
rmdir "$MNT"
```

MyGo automation can drive the built app for UI verification:

```sh
go build -tags e2e -o /tmp/ytreader-e2e-app .
MYGO_AUTOMATION=/tmp/ytreader-e2e.sock /tmp/ytreader-e2e-app
mygo-automation open --socket /tmp/ytreader-e2e.sock
mygo-automation snapshot -i
mygo-automation screenshot /tmp/ytreader.png
```

The `e2e` build also honours `YTREADER_APPEARANCE=light` or `dark` so both appearances can be captured on a machine whose system appearance is one of them. The override lives only in the build-tagged `e2e.go`; release builds never compile it.
