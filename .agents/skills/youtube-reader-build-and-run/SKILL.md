---
name: youtube-reader-build-and-run
description: Build, test, package, sign, and locally install the macOS app, and lint, test, and assemble the Android client. Load when building, running, testing, packaging a DMG, or delivering a landed change to /Applications.
---

# YouTube Reader build, run, test, and local delivery

`Makefile` owns the commands, `README.md` owns new-machine setup, and `.github/workflows/ci.yml` plus `android.yml` own what CI runs. This skill is the checklist, not a second source of truth; app structure, invariants, and the design contract live in `AGENTS.md` and the skills it points to.

## macOS app

- There is no Xcode project. `make build` compiles the helper into `resources/darwin`, builds the app with `mygo build`, and signs `dist/darwin-arm64/YouTube Reader.app` through `Scripts/sign-app.sh`.
- `make test` runs `go vet ./...` and `go test ./...`.
- `make dmg` packages the signed bundle plus an `/Applications` symlink into a compressed disk image, and `make dmg-path` prints the artifact path. `make run` builds and opens the app; `make clean` removes `dist/` and the staged helper.
- CI verifies packaging with `make dmg` followed by `hdiutil verify "$(make --no-print-directory dmg-path)"`.

## Signing

- `Scripts/sign-app.sh` signs with the `SIGN_IDENTITY` identity when it is installed and falls back to an ad-hoc signature otherwise. CI, clones without the certificate, and public release DMGs are always ad-hoc.
- A stable local self-signed Code Signing certificate (CN `YouTube Reader Local Signing`) keeps the designated requirement constant across rebuilds, so macOS recognises a reinstall as the same program instead of treating it as a new background item and re-prompting whether `ytreader-helper` may run in the background.
- Create that certificate once per development machine; `README.md` carries the steps. Do not silently turn a missing or unusable explicitly requested identity into an ad-hoc signature.

## Android client

- `android/` is its own Gradle build. Run every command from that directory, never from the repository root, so the two clients stay independent.
- One command covers lint, unit tests, and assembly: `./gradlew --no-daemon lint testDebugUnitTest assembleDebug`.
- Requires JDK 17 or newer (CI uses Temurin 21) and the SDK packages `platforms;android-37.1` and `build-tools;37.0.0`. Point `ANDROID_HOME` at the SDK, or write a gitignored `local.properties` with `sdk.dir=...`; never commit either.
- Gradle is not installed globally, so `./gradlew` downloads the pinned version.

## Local delivery after a change lands

A merged pull request is not delivery. All five steps must pass, and step 4 is the one that decides it:

1. Quit the running app cleanly, with `kill -TERM <pid>` when it is unresponsive.
2. Run `make build` for a fresh bundle.
3. Install with `ditto dist/darwin-arm64/YouTube Reader.app "/Applications/YouTube Reader.app"`.
4. Verify the installed binary carries this change, by a matching hash or a literal unique to it.
5. Batch several landed changes into one rebuild and install cycle, and name any manual step in the same message.

Until step 4 passes, report the change as merged and not yet installed.
