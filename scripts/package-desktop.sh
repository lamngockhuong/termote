#!/bin/sh
# Builds the desktop app for one platform and packages it the way a release
# ships it, one format per OS:
#
#   Linux    termote-desktop-<v>-linux-<arch>.AppImage   (GTK 4 and WebKitGTK 6.0
#            come from the system; nothing is bundled)
#   macOS    termote-desktop-<v>-darwin-<arch>.zip       (Termote.app, ad-hoc signed)
#   Windows  termote-desktop-<v>-windows-<arch>.zip      (termote-desktop.exe, LICENSE)
#
# each with its .sha256 beside it. The `termote-desktop-` prefix never matches
# the CLI's archive names (termote-<v>-<os>-<arch>.tar.gz|zip).
#
#   package-desktop.sh <goos> <goarch> <version> <out-dir>
#
# The app's own version goes into the binary (-X main.versionStamp): only a
# packaged build updates itself; `make build-desktop` keeps "dev".
#
# Every package is built with the `production` tag: without it Wails turns
# DevTools on in every window (the Web Inspector on macOS, WebView2's DevTools
# on Windows, WebKitGTK's inspector on Linux) whatever the window's options
# say. `make build-desktop` and `go test` keep them, for development.
#
# Run from the repository root after the PWA's desktop build is in
# desktop/frontend/pwa (`make build-desktop` copies it there). Linux and
# macOS build with cgo on their own OS (macOS builds both architectures);
# Windows builds anywhere with cgo off. The AppImage tools are pinned by
# version and sha256 and downloaded into a temporary directory.
set -eu

die() { echo "package-desktop: $1" >&2; exit 1; }

[ $# -eq 4 ] || die "usage: package-desktop.sh <goos> <goarch> <version> <out-dir>"
GOOS_T=$1 GOARCH_T=$2 VERSION=$3 OUT=$4

printf '%s\n' "$VERSION" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$' ||
  die "version '$VERSION' is not X.Y.Z[-pre]"
case "$GOARCH_T" in amd64 | arm64) ;; *) die "unsupported arch: $GOARCH_T" ;; esac
[ -f desktop/frontend/pwa/index.html ] || die "desktop/frontend/pwa has no PWA build; run make build-desktop first"

# appimagetool 1.9.1 and the type 2 runtime of 2025-11-08 (AppImage/type2-runtime),
# both checked against the sha256 GitHub reports for the release asset.
APPIMAGETOOL_VERSION=1.9.1
APPIMAGE_RUNTIME_VERSION=20251108
APPIMAGETOOL_SHA256_x86_64=ed4ce84f0d9caff66f50bcca6ff6f35aae54ce8135408b3fa33abfc3cb384eb0
APPIMAGETOOL_SHA256_aarch64=f0837e7448a0c1e4e650a93bb3e85802546e60654ef287576f46c71c126a9158
APPIMAGE_RUNTIME_SHA256_x86_64=2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d
APPIMAGE_RUNTIME_SHA256_aarch64=00cbdfcf917cc6c0ff6d3347d59e0ca1f7f45a6df1a428a0d6d8a78664d87444

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d' ' -f1; else shasum -a 256 "$1" | cut -d' ' -f1; fi
}

# fetch <url> <file> <sha256>: downloads and checks a pinned file.
fetch() {
  curl -fsSL --retry 3 -o "$2" "$1" || die "cannot download $1"
  got=$(sha256 "$2")
  [ "$got" = "$3" ] || die "$1: sha256 $got, expected $3"
}

# check_build <binary>: the build carries the release's version, which its
# own update compares with the server's (go version -m shows no -ldflags
# under -trimpath, so the stamp itself is looked for), and was built with
# the production tag, so no window of it can be inspected (go version -m
# keeps the tags under -trimpath).
check_build() {
  LC_ALL=C grep -a -F -q "termote-desktop-version=$VERSION" "$1" ||
    die "$1 does not carry termote-desktop-version=$VERSION"
  go version -m "$1" | grep -Eq "^[[:space:]]+build[[:space:]]+-tags=(.*,)?production(,.*)?\$" ||
    die "$1 was not built with -tags production (DevTools would be on)"
}

name="termote-desktop-$VERSION-$GOOS_T-$GOARCH_T"
mkdir -p "$OUT"
OUT=$(cd "$OUT" && pwd)
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

# Every module downloaded, then checked against go.sum, before it is built in.
(cd desktop && go mod download && go mod verify >/dev/null)

case "$GOOS_T" in
linux)
  [ "$(uname -s)" = Linux ] || die "the Linux app builds on Linux (cgo, WebKitGTK)"
  case "$GOARCH_T" in amd64) a=x86_64 ;; arm64) a=aarch64 ;; esac
  [ "$(uname -m)" = "$a" ] || die "build linux-$GOARCH_T on a $a machine (cgo)"
  (cd desktop && CGO_ENABLED=1 GOOS=linux GOARCH="$GOARCH_T" \
    go build -trimpath -tags production -ldflags="-s -w -X main.versionStamp=termote-desktop-version=$VERSION" -o "$TMP/termote-desktop" .)
  check_build "$TMP/termote-desktop"

  app="$TMP/Termote.AppDir"
  mkdir -p "$app/usr/bin"
  cp "$TMP/termote-desktop" "$app/usr/bin/termote-desktop"
  ln -s usr/bin/termote-desktop "$app/AppRun"
  cp desktop/build/linux/termote-desktop.desktop "$app/termote-desktop.desktop"
  cp desktop/build/appicon.png "$app/termote-desktop.png"
  ln -s termote-desktop.png "$app/.DirIcon"

  eval tool_sha=\$APPIMAGETOOL_SHA256_$a runtime_sha=\$APPIMAGE_RUNTIME_SHA256_$a
  fetch "https://github.com/AppImage/appimagetool/releases/download/$APPIMAGETOOL_VERSION/appimagetool-$a.AppImage" \
    "$TMP/appimagetool" "$tool_sha"
  fetch "https://github.com/AppImage/type2-runtime/releases/download/$APPIMAGE_RUNTIME_VERSION/runtime-$a" \
    "$TMP/runtime" "$runtime_sha"
  chmod +x "$TMP/appimagetool"
  # Extract-and-run: no FUSE needed to run the tool itself. No update
  # information is embedded, and appstream metadata is not checked.
  ARCH=$a NO_APPSTREAM=1 "$TMP/appimagetool" --appimage-extract-and-run --no-appstream \
    --runtime-file "$TMP/runtime" "$app" "$OUT/$name.AppImage" >"$TMP/appimagetool.log" 2>&1 ||
    { cat "$TMP/appimagetool.log" >&2; die "appimagetool failed"; }
  file="$name.AppImage"
  ;;
darwin)
  [ "$(uname -s)" = Darwin ] || die "the macOS app builds on macOS (cgo, WebKit)"
  # cgo cross-builds the other architecture on macOS: Go passes -arch to clang.
  (cd desktop && CGO_ENABLED=1 GOOS=darwin GOARCH="$GOARCH_T" MACOSX_DEPLOYMENT_TARGET=12.0 \
    go build -trimpath -tags production -ldflags="-s -w -X main.versionStamp=termote-desktop-version=$VERSION" -o "$TMP/termote-desktop" .)
  check_build "$TMP/termote-desktop"

  app="$TMP/Termote.app"
  mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
  cp "$TMP/termote-desktop" "$app/Contents/MacOS/termote-desktop"
  cp desktop/build/darwin/icons.icns "$app/Contents/Resources/icons.icns"
  # The bundle versions take X.Y.Z only: CFBundleVersion is digits and dots.
  short=${VERSION%%-*}
  sed "s|<string>0.0.0</string>|<string>$short</string>|g" desktop/build/darwin/Info.plist >"$app/Contents/Info.plist"
  plutil -lint "$app/Contents/Info.plist" >/dev/null || die "Info.plist does not parse"
  [ "$(plutil -extract CFBundleURLTypes.0.CFBundleURLSchemes.0 raw -o - "$app/Contents/Info.plist")" = termote ] ||
    die "Info.plist does not declare the termote:// links"
  # Ad-hoc, no identity and no key: it seals the bundle so Apple Silicon runs
  # it once Gatekeeper is told to (the app is not notarized).
  codesign --force --deep --sign - "$app"
  codesign --verify --deep --strict "$app" || die "the ad-hoc signature does not verify"
  (cd "$TMP" && ditto -c -k --keepParent Termote.app "$OUT/$name.zip")
  file="$name.zip"
  ;;
windows)
  # No cgo on Windows: Wails calls WebView2 through its own loader. The
  # committed rsrc_windows_<arch>.syso brings the icon, manifest and version.
  mkdir -p "$TMP/$name"
  (cd desktop && CGO_ENABLED=0 GOOS=windows GOARCH="$GOARCH_T" \
    go build -trimpath -tags production -ldflags="-s -w -H windowsgui -X main.versionStamp=termote-desktop-version=$VERSION" -o "$TMP/$name/termote-desktop.exe" .)
  check_build "$TMP/$name/termote-desktop.exe"
  cp LICENSE "$TMP/$name/"
  (cd "$TMP" && zip -qr "$OUT/$name.zip" "$name")
  file="$name.zip"
  ;;
*) die "unsupported OS: $GOOS_T" ;;
esac

(cd "$OUT" && printf '%s  %s\n' "$(sha256 "$file")" "$file" >"$file.sha256")
echo "$OUT/$file"
