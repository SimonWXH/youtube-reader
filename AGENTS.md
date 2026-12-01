# AGENTS.md

The rules below are settled decisions for this repository, not suggestions. Follow them; do not re-derive or contradict them.

## Overview and architecture

- YouTube Reader is an open-source, two-platform YouTube subscription reader for daily personal use: a native macOS client in Go/MyGo plus a native Android client.
- Core model: local-first, YouTube Data API v3 integration, channel avatars, standard long-form videos (Shorts filtered out), with optional RSS aggregation.
- All work stays inside the public repository `SimonWXH/youtube-reader`.
- Dual-platform by default: every feature is expected on both macOS and Android, with synced data (read state, favorites, and later notes and annotations). Shipping on one platform first is fine when that is the stated plan, but its data model and interactions must not block the other platform or the sync model later.

## Quality bar and design principles

- Commercial-grade bar: treat this as commercial-grade software despite personal use, holding UI/UX standards above comparable utility apps, and make the owner's near-obsessive standard the acceptance bar - every detail must be right, not merely functional.
- Pixel perfection across the shipping UI: spacing, alignment, borders, typography, dark mode, window resizing, button styles, the status popover, the detail pane, the settings screen, the top-right refresh and settings controls, and every control state - hover, pressed, focused, active, disabled, loading, empty, error.
- Bilingual interfaces: English and 简体中文, with an in-app language switch in settings, defaulting to English.

## Build, test, and package (macOS)

- Built with the MyGo toolchain and macOS Command Line Tools; there is no Xcode project.
- `make build`: compiles the helper into `resources/darwin`, builds the app with `mygo build`, and signs `dist/darwin-arm64/YouTube Reader.app` via `Scripts/sign-app.sh` (using the `SIGN_IDENTITY` identity when installed, or ad-hoc fallback).
- `make test`: `go vet ./...` and `go test ./...`.
- `make dmg`: packages the signed bundle and an `/Applications` symlink into a compressed disk image.
- `make run`: builds the app bundle and launches it via `open`.
- `make clean`: removes `dist/` and the staged helper binary.
- Local signing identity: ad-hoc signatures change on every build, causing macOS to treat each reinstall as a new background item and re-prompt that `ytreader-helper` can run in the background. Signing with a stable local self-signed Code Signing certificate (CN `YouTube Reader Local Signing`) lets macOS recognize reinstalls as the same program; CI, other clones without that certificate, and public release DMGs remain ad-hoc signed. On a new development machine, create that certificate in the local keychain first (see `README.md` build instructions).

## Local app delivery

- A merged pull request is not delivery: this project ships as a locally built Mac app. After landing changes:
  1. Quit the running app cleanly (`kill -TERM <pid>` if unresponsive).
  2. Run `make build` for a fresh bundle.
  3. Replace `/Applications/YouTube Reader.app` with `dist/darwin-arm64/YouTube Reader.app` via `ditto`.
  4. Verify the installed binary carries the expected change (matching hash or a literal unique to it) before reporting completion.
  5. Batch multiple landed changes into one rebuild and install cycle.
- A change is not "shipped", "done", or "delivered" until step 4 passes; when a PR has only just merged, report it as merged and not yet installed.

## Delivery and PR rules

- Delivery posture: `no-mistakes +yolo`.
- Every pull request reports the required `verify` check via GitHub Actions CI (`.github/workflows/ci.yml`); Markdown-only changes skip build and tests. When handing off or reporting a PR, state its real check result and merge state, including pending, failing, cancelled, or never-reported checks.
- Single-purpose PRs: one pull request does one thing; never bundle independent features, fixes or refactors.

## Maintaining this file

- Keep this file to knowledge useful to almost every future agent session; do not restate what the codebase already shows - point to the authoritative file or command.
- Prefer rewriting or pruning existing entries over appending new ones, and keep entries concise while preserving this bar for all agents.
