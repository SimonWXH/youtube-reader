#!/usr/bin/env bash
set -euo pipefail

# Signs the Firefox extension with Mozilla's free unlisted channel so a
# standard Firefox installs it permanently. Create AMO API keys at
# https://addons.mozilla.org/developers/addon/api/key/ and pass them as
# WEB_EXT_API_KEY and WEB_EXT_API_SECRET; the signed XPI lands in
# dist/firefox-signed/.
if [[ -z "${WEB_EXT_API_KEY:-}" || -z "${WEB_EXT_API_SECRET:-}" ]]; then
  echo "Set WEB_EXT_API_KEY and WEB_EXT_API_SECRET to your Mozilla AMO API credentials." >&2
  exit 1
fi

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
src="$root/extensions/firefox-read-later"
artifacts="$root/dist/firefox-signed"
mkdir -p "$artifacts"

npx --yes web-ext sign \
  --channel=unlisted \
  --source-dir "$src" \
  --artifacts-dir "$artifacts"
