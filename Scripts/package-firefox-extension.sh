#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
src="$root/extensions/firefox-read-later"
out="$root/dist/firefox-read-later.xpi"

mkdir -p "$root/dist"
rm -f "$out"
(
  cd "$src"
  zip -q -r -X "$out" . -x "*.DS_Store" "__MACOSX/*"
)
echo "Packaged $out"
