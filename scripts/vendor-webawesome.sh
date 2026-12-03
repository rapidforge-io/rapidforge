#!/usr/bin/env bash
# Re-vendors Web Awesome into static/vendor/webawesome/<version>/ so RapidForge
# keeps working air-gapped. Run on a machine with npm registry access.
set -euo pipefail
VERSION="${1:-3.15.0}"
BI_VERSION=1.13.1
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="$ROOT/static/vendor/webawesome/$VERSION"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

cd "$TMP"
npm pack --silent "@awesome.me/webawesome@$VERSION"
npm pack --silent "bootstrap-icons@$BI_VERSION"
sha256sum ./*webawesome*.tgz > sha256.txt

rm -rf "$OUT"
mkdir -p "$OUT/icons/solid"
mkdir wa bi
tar xzf ./*webawesome*.tgz -C wa
tar xzf ./*bootstrap-icons*.tgz -C bi

cd wa/package/dist-cdn
cp -r webawesome.loader.js webawesome.js webawesome.d.ts chunks components styles \
  utilities events translations assets "$OUT/"
cp "$TMP"/bi/package/icons/*.svg "$OUT/icons/solid/"

# Icons: wa-icon resolves <setIconPath>/solid/<name>.svg. Bootstrap Icons are MIT
# and are the icon set Shoelace 2 shipped, so existing icon names keep working.
{
  echo "webawesome $VERSION"
  cat "$TMP/sha256.txt"
  echo "icons: bootstrap-icons $BI_VERSION (MIT) -> icons/solid/*.svg"
} > "$OUT/VERSION"

# Fail loudly if anything would try to reach the network at runtime.
if grep -rl "ka-[fp].fontawesome.com" "$OUT" --include="*.css" | grep -q .; then
  echo "vendor error: styles reference the Font Awesome CDN" >&2
  exit 1
fi
echo "vendored $OUT"
