#!/bin/sh
# Makes "Termote Dev" in ~/Applications on macOS: the desktop app's development build
# (desktop/termote-desktop, from `make build-desktop`) inside an app bundle, run with this
# checkout's server CLI (server/termote-dev) and opened from Spotlight or the Dock instead of a
# terminal (desktop/README.md#build-and-test).
#
#   desktop-dev-app.sh        (`make desktop-dev-app` builds first, then runs it)
#
# A bare binary has no bundle identifier, so macOS shows it no notifications (and its input
# methods log errors). A bundle alone is not enough either: macOS checks the running process's
# own signature, so the binary must be the bundle's executable and the bundle signed as a whole.
# Hence two bundles:
#
#   Termote Dev.app                         the launcher (no Dock icon): copies a newer build into
#                                           the inner bundle while it is not running, signs that
#                                           bundle again (ad hoc) and opens it
#   Termote Dev.app/Contents/Resources/Termote Dev.app
#                                           the app itself, app.ohnice.termote.dev, its
#                                           LSEnvironment pointing TERMOTE_DESKTOP_TERMOTE at
#                                           server/termote-dev; no termote:// URL scheme, which
#                                           stays the installed app's
#
# Run it again after moving the checkout: the launcher holds its absolute path. The development
# build shares its config folder with the installed app, so only one of the two runs at a time.
set -eu

die() { echo "desktop-dev-app: $1" >&2; exit 1; }

[ "$(uname -s)" = Darwin ] || die "the app bundle is for macOS only; elsewhere run desktop/termote-desktop"
REPO=$(cd "$(dirname "$0")/../.." && pwd)
[ -x "$REPO/desktop/termote-desktop" ] || die "no development build: run make build-desktop first"
[ -x "$REPO/server/termote-dev" ] ||
  echo "desktop-dev-app: server/termote-dev is missing; run ./scripts/termote.sh version (it builds it) before opening the app" >&2

APP="$HOME/Applications/Termote Dev.app"
INNER="$APP/Contents/Resources/Termote Dev.app"
ICON="$REPO/desktop/build/darwin/icons.icns"
mkdir -p "$APP/Contents/MacOS" "$INNER/Contents/MacOS" "$INNER/Contents/Resources"
cp "$ICON" "$APP/Contents/Resources/icons.icns"
cp "$ICON" "$INNER/Contents/Resources/icons.icns"

# The plist values are XML: escape the checkout's path.
xml_path=$(printf '%s' "$REPO" | sed -e 's/&/\&amp;/g' -e 's/</\&lt;/g' -e 's/>/\&gt;/g')

cat >"$INNER/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key><string>Termote Dev</string>
	<key>CFBundleDisplayName</key><string>Termote Dev</string>
	<key>CFBundleIdentifier</key><string>app.ohnice.termote.dev</string>
	<key>CFBundleExecutable</key><string>termote-desktop</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleIconFile</key><string>icons</string>
	<key>CFBundleVersion</key><string>0.0.0</string>
	<key>CFBundleShortVersionString</key><string>0.0.0</string>
	<key>LSMinimumSystemVersion</key><string>12.0.0</string>
	<key>NSHighResolutionCapable</key><true/>
	<key>LSEnvironment</key>
	<dict>
		<key>TERMOTE_DESKTOP_TERMOTE</key><string>$xml_path/server/termote-dev</string>
	</dict>
</dict>
</plist>
EOF
# The release's own list: macOS words its dialogs and system menu items by it.
plutil -insert CFBundleLocalizations \
  -json "$(plutil -extract CFBundleLocalizations json -o - "$REPO/desktop/build/darwin/Info.plist")" \
  "$INNER/Contents/Info.plist" || die "cannot write the app's languages into its Info.plist"

cat >"$APP/Contents/Info.plist" <<'EOF'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key><string>Termote Dev</string>
	<key>CFBundleDisplayName</key><string>Termote Dev</string>
	<key>CFBundleIdentifier</key><string>app.ohnice.termote.dev-launcher</string>
	<key>CFBundleExecutable</key><string>launcher</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleIconFile</key><string>icons</string>
	<key>CFBundleVersion</key><string>0.0.0</string>
	<key>LSMinimumSystemVersion</key><string>12.0.0</string>
	<key>LSUIElement</key><true/>
</dict>
</plist>
EOF

# The launcher: the checkout's path is quoted for sh once, here.
sh_path=$(printf '%s' "$REPO" | sed "s/'/'\\\\''/g")
{
  echo '#!/bin/sh'
  echo '# Made by scripts/dev/desktop-dev-app.sh: refreshes the inner bundle, then opens it.'
  echo "REPO='$sh_path'"
  cat <<'EOF'
src="$REPO/desktop/termote-desktop"
inner="$(cd "$(dirname "$0")/.." && pwd)/Resources/Termote Dev.app"
dst="$inner/Contents/MacOS/termote-desktop"
if [ ! -x "$src" ]; then
  osascript -e 'display alert "Termote Dev" message "No development build: run make build-desktop in the checkout."' >/dev/null
  exit 1
fi
if ! pgrep -qf "$dst" && { [ ! -x "$dst" ] || [ "$src" -nt "$dst" ]; }; then
  cp "$src" "$dst.tmp" && mv -f "$dst.tmp" "$dst" && codesign --force -s - "$inner" >/dev/null 2>&1
  # LaunchServices still knows the replaced binary, and macOS kills the new one
  # as a launch constraint violation until the bundle is registered again.
  /System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister -f "$inner"
fi
exec open "$inner"
EOF
} >"$APP/Contents/MacOS/launcher"
chmod +x "$APP/Contents/MacOS/launcher"

dst="$INNER/Contents/MacOS/termote-desktop"
running=
if pgrep -qf "$dst"; then
  running=1
  echo "desktop-dev-app: Termote Dev is running; quit it and open it again for the new build"
else
  cp "$REPO/desktop/termote-desktop" "$dst.tmp"
  mv -f "$dst.tmp" "$dst"
fi
codesign --force -s - "$INNER" >/dev/null 2>&1 || die "codesign failed on $INNER"
# Signing dates the binary now, so a build that was not copied would no longer
# be newer than it, and the launcher would open the old one for good.
[ -z "$running" ] || touch -t 200001010000 "$dst"
lsregister=/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister
"$lsregister" -f "$INNER" 2>/dev/null || true
"$lsregister" -f "$APP" 2>/dev/null || true
echo "desktop-dev-app: $APP (open it from Spotlight: Termote Dev)"
