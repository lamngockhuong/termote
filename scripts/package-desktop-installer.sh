#!/bin/sh
# Builds the desktop app's first-install packages from the self-update
# package scripts/package-desktop.sh already made for one platform, so both
# hold the very same binary:
#
#   macOS    termote-desktop-<v>-darwin-<arch>.dmg          (Termote.app and an
#            Applications link: drag to install)
#   Windows  termote-desktop-<v>-windows-<arch>-setup.exe   (per-user NSIS setup
#            into %LOCALAPPDATA%\Programs\Termote, and its uninstaller)
#   Linux    termote-desktop-<v>-linux-<arch>.deb and .rpm  (/usr/bin, naming GTK 4
#            and WebKitGTK 6.0 as dependencies)
#
# each with its .sha256 beside it; every file made is printed, one per line.
#
#   package-desktop-installer.sh <goos> <goarch> <version> <package> <out-dir>
#
# <package> is termote-desktop-<v>-<goos>-<goarch>.zip (macOS, Windows) or
# .AppImage (Linux), checked against the .sha256 beside it before use. The app
# updates itself only from those packages (desktop/internal/core/self_download.go),
# never from an installer, and this script is separate from package-desktop.sh
# so a failing installer step never stops a self-update package from shipping.
#
# Run from the repository root. macOS builds the DMG on macOS (hdiutil,
# codesign, ditto). Windows builds anywhere NSIS's Linux makensis runs (the
# Ubuntu 24.04 package, pinned by version and sha256, with 7z to check the
# result). Linux builds on Linux of the package's arch (it runs the AppImage
# to extract it), with nfpm pinned by version and sha256, dpkg-deb and rpm to
# check the result.
set -eu

die() { echo "package-desktop-installer: $1" >&2; exit 1; }

[ $# -eq 5 ] || die "usage: package-desktop-installer.sh <goos> <goarch> <version> <package> <out-dir>"
GOOS_T=$1 GOARCH_T=$2 VERSION=$3 PKG=$4 OUT=$5

printf '%s\n' "$VERSION" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$' ||
  die "version '$VERSION' is not X.Y.Z[-pre]"
case "$GOARCH_T" in amd64 | arm64) ;; *) die "unsupported arch: $GOARCH_T" ;; esac
case "$GOOS_T" in
linux) ext=AppImage ;;
darwin | windows) ext=zip ;;
*) die "unsupported OS: $GOOS_T" ;;
esac
[ -f desktop/build/windows/installer.nsi ] || die "run from the repository root"

# NSIS 3.09 (Ubuntu 24.04's 3.09-4ubuntu1, which carries the fix of
# CVE-2023-37378): makensis for x86_64 Linux and the stubs, plugins and
# includes it builds with, each checked against the sha256 Launchpad reports.
NSIS_DEB_VERSION=3.09-4ubuntu1
NSIS_SHA256=9e061bef1a8b611aeb2ea76d9a3bd7722b960ca1a9dff8e38d2ab51e5a8f5e5b
NSIS_COMMON_SHA256=49471b9debdee4751ebb4caf6b705cc4c678eebfaecefbe56362258893f85859
# nfpm 2.49.0, checked against the release's checksums.txt.
NFPM_VERSION=2.49.0
NFPM_SHA256_x86_64=2afaa5ffb5e3493402e31e7c67a5a1fb42133e3f66fc315ca0051934125561c7
NFPM_SHA256_arm64=d4eee71839e92c68cbd3b101640bad32d2856fc551acae0635be9118e48c9d9c

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d' ' -f1; else shasum -a 256 "$1" | cut -d' ' -f1; fi
}

# fetch <url> <file> <sha256>: downloads and checks a pinned file.
fetch() {
  curl -fsSL --retry 3 -o "$2" "$1" || die "cannot download $1"
  got=$(sha256 "$2")
  [ "$got" = "$3" ] || die "$1: sha256 $got, expected $3"
}

# retry <command...>: tries it up to 3 times (hdiutil may find the image busy).
retry() {
  n=1
  until "$@"; do
    [ "$n" -lt 3 ] || return 1
    n=$((n + 1))
    sleep 2
  done
}

need() { command -v "$1" >/dev/null 2>&1 || die "$1 is needed: $2"; }

name="termote-desktop-$VERSION-$GOOS_T-$GOARCH_T"
[ "$(basename "$PKG")" = "$name.$ext" ] || die "the package for $GOOS_T-$GOARCH_T v$VERSION is $name.$ext, not $(basename "$PKG")"
[ -f "$PKG" ] && [ -f "$PKG.sha256" ] || die "$PKG and its .sha256 must exist"
[ "$(cat "$PKG.sha256")" = "$(sha256 "$PKG")  $name.$ext" ] || die "$PKG does not match its .sha256"
PKG=$(cd "$(dirname "$PKG")" && pwd)/$name.$ext
mkdir -p "$OUT"
OUT=$(cd "$OUT" && pwd)
ROOT=$(pwd)
TMP=$(mktemp -d)
# Everything is built and checked here, and moved to <out-dir> only once every
# check passed: a failed run leaves no installer behind to upload.
BUILD="$TMP/out"
mkdir "$BUILD"
MNT=""
# A disk image still mounted is detached before anything is removed: its
# mount point is never inside the tree rm -rf removes.
cleanup() {
  if [ -n "$MNT" ]; then
    hdiutil detach -force "$MNT" >/dev/null 2>&1 || true
    rmdir "$MNT" 2>/dev/null || true
  fi
  rm -rf "$TMP"
}
trap cleanup EXIT

made=""
# emit <file>: writes its .sha256 and notes it as made.
emit() {
  (cd "$BUILD" && printf '%s  %s\n' "$(sha256 "$1")" "$1" >"$1.sha256")
  made="$made $1"
}

case "$GOOS_T" in
darwin)
  [ "$(uname -s)" = Darwin ] || die "the DMG builds on macOS (hdiutil)"
  stage="$TMP/stage"
  mkdir "$stage"
  ditto -x -k "$PKG" "$stage"
  [ "$(ls -A "$stage")" = Termote.app ] || die "the zip does not hold exactly Termote.app"
  codesign --verify --deep --strict "$stage/Termote.app" || die "the zip's bundle does not verify"
  ln -s /Applications "$stage/Applications"
  dmg="$name.dmg"
  retry hdiutil create -volname Termote -srcfolder "$stage" -fs HFS+ -format UDZO -ov "$BUILD/$dmg" >/dev/null ||
    die "hdiutil create failed"
  hdiutil verify "$BUILD/$dmg" >/dev/null 2>&1 || die "$dmg does not verify"
  MNT=$(mktemp -d)
  retry hdiutil attach -readonly -nobrowse -noautoopen -mountpoint "$MNT" "$BUILD/$dmg" >/dev/null ||
    die "cannot mount $dmg"
  codesign --verify --deep --strict "$MNT/Termote.app" || die "the DMG's bundle does not verify"
  [ "$(readlink "$MNT/Applications")" = /Applications ] || die "the DMG has no Applications link"
  bin=Termote.app/Contents/MacOS/termote-desktop
  [ "$(sha256 "$MNT/$bin")" = "$(sha256 "$stage/$bin")" ] || die "the DMG's binary is not the zip's"
  retry hdiutil detach "$MNT" >/dev/null || die "cannot detach $dmg"
  rmdir "$MNT"
  MNT=""
  emit "$dmg"
  ;;
windows)
  need dpkg-deb "it unpacks the pinned NSIS"
  need unzip "it reads the zip"
  sevenzip=""
  for t in 7z 7zz; do command -v "$t" >/dev/null 2>&1 && { sevenzip=$t; break; }; done
  [ -n "$sevenzip" ] || die "7z is needed: it checks the setup"
  [ "$(uname -s)-$(uname -m)" = Linux-x86_64 ] || die "the setup builds on x86_64 Linux (the pinned makensis)"

  # Every file of the zip must be one the uninstaller removes: self-update
  # replaces only the exe, so a new file needs an installer change.
  nsi="$ROOT/desktop/build/windows/installer.nsi"
  entries=$(unzip -Z1 "$PKG")
  for e in $entries; do
    f=${e#"$name"/}
    [ "$f" = "" ] && continue
    case "$f" in */*) die "the zip holds a folder ($e): the installer knows files only" ;; esac
    if [ "$f" = termote-desktop.exe ]; then
      grep -Fq 'Delete "$INSTDIR\${APPEXE}"' "$nsi" || die "the uninstaller does not remove $f"
    else
      grep -Fq "Delete \"\$INSTDIR\\$f\"" "$nsi" || die "the uninstaller does not remove $f: change installer.nsi"
    fi
  done
  mkdir "$TMP/zip"
  unzip -q "$PKG" -d "$TMP/zip"
  src="$TMP/zip/$name"
  [ -f "$src/termote-desktop.exe" ] && [ -f "$src/LICENSE" ] || die "the zip has no $name/termote-desktop.exe or LICENSE"

  nsis="$TMP/nsis"
  mkdir "$nsis"
  base="https://launchpad.net/ubuntu/+archive/primary/+files"
  fetch "$base/nsis_${NSIS_DEB_VERSION}_amd64.deb" "$TMP/nsis.deb" "$NSIS_SHA256"
  fetch "$base/nsis-common_${NSIS_DEB_VERSION}_all.deb" "$TMP/nsis-common.deb" "$NSIS_COMMON_SHA256"
  dpkg-deb -x "$TMP/nsis.deb" "$nsis"
  dpkg-deb -x "$TMP/nsis-common.deb" "$nsis"

  setup="$name-setup.exe"
  # VIProductVersion takes four numbers: a pre-release's X.Y.Z, then 0.
  NSISDIR="$nsis/usr/share/nsis" "$nsis/usr/bin/makensis" -V2 -INPUTCHARSET UTF8 \
    "-DVERSION=$VERSION" "-DVIVERSION=${VERSION%%-*}.0" "-DARCH=$GOARCH_T" "-DSRCDIR=$src" \
    "-DICON=$ROOT/desktop/build/windows/icon.ico" "-DOUTFILE=$BUILD/$setup" "$nsi" >"$TMP/makensis.log" 2>&1 ||
    { cat "$TMP/makensis.log" >&2; die "makensis failed"; }

  # The setup's exe is the zip's, byte for byte.
  path=$("$sevenzip" l -slt "$BUILD/$setup" | sed -n 's/^Path = //p' | grep -E '^(\$INSTDIR[\\/])?termote-desktop\.exe$' || true)
  [ "$(printf '%s\n' "$path" | grep -c .)" = 1 ] || die "$setup does not hold termote-desktop.exe once"
  "$sevenzip" e -so "$BUILD/$setup" "$path" >"$TMP/setup-exe" 2>/dev/null || die "cannot read $path from $setup"
  [ "$(sha256 "$TMP/setup-exe")" = "$(sha256 "$src/termote-desktop.exe")" ] || die "the setup's exe is not the zip's"
  emit "$setup"
  ;;
linux)
  case "$GOARCH_T" in amd64) a=x86_64 ;; arm64) a=aarch64 ;; esac
  [ "$(uname -s)-$(uname -m)" = "Linux-$a" ] || die "the linux-$GOARCH_T packages build on $a Linux (the AppImage runs to unpack itself)"
  need dpkg-deb "it checks the .deb"
  need rpm "it checks the .rpm"
  need rpm2cpio "it reads the .rpm"
  need cpio "it reads the .rpm"

  # The AppImage's own binary, entry and icon (no FUSE needed to extract).
  chmod +x "$PKG"
  (cd "$TMP" && "$PKG" --appimage-extract >/dev/null) || die "cannot extract the AppImage"
  app="$TMP/squashfs-root"
  for f in usr/bin/termote-desktop termote-desktop.desktop termote-desktop.png; do
    [ -f "$app/$f" ] || die "the AppImage has no $f"
  done
  # The icon goes where its size belongs in hicolor, which has no 1024x1024
  # folder (the AppImage's icon is 1024 pixels: 512x512 at scale 2).
  w=$(od -An -tu1 -j16 -N4 "$app/termote-desktop.png" | awk '{print $1*16777216+$2*65536+$3*256+$4}')
  h=$(od -An -tu1 -j20 -N4 "$app/termote-desktop.png" | awk '{print $1*16777216+$2*65536+$3*256+$4}')
  [ "$w" = "$h" ] || die "the icon is not square (${w}x$h)"
  case "$w" in
  16 | 22 | 24 | 32 | 48 | 64 | 96 | 128 | 256 | 512) icondir="${w}x$w" ;;
  1024) icondir="512x512@2" ;;
  *) die "no hicolor folder for a ${w}px icon" ;;
  esac

  case "$GOARCH_T" in amd64) na=x86_64 ;; arm64) na=arm64 ;; esac
  eval nfpm_sha=\$NFPM_SHA256_$na
  fetch "https://github.com/goreleaser/nfpm/releases/download/v$NFPM_VERSION/nfpm_${NFPM_VERSION}_Linux_$na.tar.gz" \
    "$TMP/nfpm.tar.gz" "$nfpm_sha"
  mkdir "$TMP/nfpm"
  tar -xzf "$TMP/nfpm.tar.gz" -C "$TMP/nfpm" nfpm

  core=${VERSION%%-*}
  pre=""
  case "$VERSION" in *-*) pre=${VERSION#*-} ;; esac
  # nfpm expands no variable in a file's path: the config's ${TERMOTE_*}
  # are filled in here (the values are this script's own: no | in them).
  sed -e "s|\${TERMOTE_ARCH}|$GOARCH_T|g" -e "s|\${TERMOTE_VERSION}|$core|g" -e "s|\${TERMOTE_PRERELEASE}|$pre|g" \
    -e "s|\${TERMOTE_ROOT}|$app|g" -e "s|\${TERMOTE_ICON_DIR}|$icondir|g" -e "s|\${TERMOTE_LICENSE}|$ROOT/LICENSE|g" \
    -e "s|\${TERMOTE_DESKTOP_ENTRY}|$ROOT/desktop/build/linux/termote-desktop-package.desktop|g" \
    desktop/build/linux/nfpm.yaml >"$TMP/nfpm.yaml"
  ! grep -q '\${' "$TMP/nfpm.yaml" || die "nfpm.yaml names a variable this script does not fill in"
  for p in deb rpm; do
    "$TMP/nfpm/nfpm" package -f "$TMP/nfpm.yaml" -p "$p" -t "$BUILD/$name.$p" >"$TMP/nfpm.log" 2>&1 ||
      { cat "$TMP/nfpm.log" >&2; die "nfpm $p failed"; }
  done

  # What each package says and holds, and its binary is the AppImage's.
  bin_sha=$(sha256 "$app/usr/bin/termote-desktop")
  files="/usr/bin/termote-desktop
/usr/share/applications/termote-desktop.desktop
/usr/share/doc/termote-desktop/copyright
/usr/share/icons/hicolor/$icondir/apps/termote-desktop.png"
  deb="$BUILD/$name.deb"
  [ "$(dpkg-deb --field "$deb" Package)" = termote-desktop ] || die "the .deb is not termote-desktop"
  [ "$(dpkg-deb --field "$deb" Architecture)" = "$GOARCH_T" ] || die "the .deb is not for $GOARCH_T"
  [ "$(dpkg-deb --field "$deb" Depends)" = "libgtk-4-1, libwebkitgtk-6.0-4" ] || die "the .deb's Depends: $(dpkg-deb --field "$deb" Depends)"
  [ "$(dpkg-deb --contents "$deb" | awk '$1 !~ /^d/ {sub(/^\./, "", $6); print $6}' | sort)" = "$files" ] ||
    die "the .deb holds: $(dpkg-deb --contents "$deb")"
  mkdir "$TMP/deb"
  dpkg-deb -x "$deb" "$TMP/deb"
  [ "$(sha256 "$TMP/deb/usr/bin/termote-desktop")" = "$bin_sha" ] || die "the .deb's binary is not the AppImage's"
  debver=$(dpkg-deb --field "$deb" Version)

  rpmf="$BUILD/$name.rpm"
  [ "$(rpm -qp --qf '%{NAME}' "$rpmf" 2>/dev/null)" = termote-desktop ] || die "the .rpm is not termote-desktop"
  [ "$(rpm -qp --requires "$rpmf" 2>/dev/null | grep -v '^rpmlib(' | sort | tr '\n' ' ')" = "gtk4 webkitgtk6.0 " ] ||
    die "the .rpm requires: $(rpm -qp --requires "$rpmf" 2>/dev/null | tr '\n' ' ')"
  [ "$(rpm -qp --list "$rpmf" 2>/dev/null | sort)" = "$files" ] || die "the .rpm holds: $(rpm -qp --list "$rpmf" 2>/dev/null)"
  mkdir "$TMP/rpm"
  (cd "$TMP/rpm" && rpm2cpio "$rpmf" | cpio -idm --quiet) || die "cannot unpack the .rpm"
  [ "$(sha256 "$TMP/rpm/usr/bin/termote-desktop")" = "$bin_sha" ] || die "the .rpm's binary is not the AppImage's"
  rpmver=$(rpm -qp --qf '%{VERSION}' "$rpmf" 2>/dev/null)

  # A pre-release sorts below its final release in both package managers.
  if [ -n "$pre" ]; then
    dpkg --compare-versions "$debver" lt "$core" || die "the .deb's $debver does not sort below $core"
    cmp=$(rpm --eval "%{lua: print(rpm.vercmp('$rpmver', '$core'))}")
    [ "$cmp" = -1 ] || die "the .rpm's $rpmver does not sort below $core"
  else
    [ "$debver" = "$VERSION" ] && [ "$rpmver" = "$VERSION" ] || die "the packages are $debver and $rpmver, not $VERSION"
  fi
  emit "$name.deb"
  emit "$name.rpm"
  ;;
esac

for f in $made; do
  mv "$BUILD/$f" "$BUILD/$f.sha256" "$OUT/"
  echo "$OUT/$f"
done
