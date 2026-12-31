#!/bin/sh
# Termote installer: download the release for this platform, verify its
# sha256, lay it down under ~/.local/share/termote, and put `termote` on PATH.
#
#   curl -fsSL https://termote.ohnice.app/install.sh | sh
#   curl -fsSL https://termote.ohnice.app/install.sh | TERMOTE_VERSION=1.0.0 sh
#
# It never asks for sudo, never writes outside ~/.local/share/termote and
# ~/.local/bin, and never starts anything: it ends by printing `termote start`.
# Every file it fetches is a plain GitHub Release asset you can download and
# check by hand.
#
# TERMOTE_VERSION=X.Y.Z (or X.Y.Z-rc.N) installs that exact release and skips
# the lookup of the newest one. With a version already installed it is the
# rescue path: the named version is laid down beside it and `current` points
# at it. GH_TOKEN (or GITHUB_TOKEN) only raises the GitHub API rate limit.
# TERMOTE_SKIP_SIGNATURE_CHECK=1, with TERMOTE_VERSION, installs a 2.14.0 or
# later release on a machine with no tool to check its signature (the sha256
# is still checked); without it such a machine is refused. An older signed
# release that no tool here can check is installed only when TERMOTE_VERSION
# names it.
set -eu

REPO="lamngockhuong/termote"
DIR="${XDG_DATA_HOME:-$HOME/.local/share}/termote"
BIN_DIR="$HOME/.local/bin"

die() { echo "termote install: $1" >&2; exit 1; }

# A pinned version is checked before anything is fetched or touched.
PIN="${TERMOTE_VERSION:-}"
PIN="${PIN#v}"
if [ -n "$PIN" ]; then
  # One line only: grep checks each line on its own.
  case "$PIN" in *"
"*) die "TERMOTE_VERSION must be a single line." ;; esac
  # At most 9 digits a part, as for the newest release below: release_signed
  # compares them with shell arithmetic, which errors (reads as unsigned) past
  # the shell's integers.
  printf '%s\n' "$PIN" | grep -qE '^[0-9]{1,9}\.[0-9]{1,9}\.[0-9]{1,9}(-[0-9A-Za-z.]+)?$' ||
    die "TERMOTE_VERSION='$PIN' is not a version. It has to look like 1.0.0, or 1.0.0-rc.1 for a pre-release."
fi

command -v curl >/dev/null 2>&1 || die "curl is required. Install it with your package manager, then run this again."
command -v tar >/dev/null 2>&1 || die "tar is required. Install it with your package manager, then run this again."
if command -v sha256sum >/dev/null 2>&1; then SHA="sha256sum"
elif command -v shasum >/dev/null 2>&1; then SHA="shasum -a 256"
else die "no sha256 tool found (sha256sum or shasum). The download must be verified, so this stops here."
fi

case "$(uname -s)" in
  Linux) OS=linux ;;
  Darwin) OS=darwin ;;
  *) die "Termote publishes no binary for $(uname -s). On Windows run: irm https://termote.ohnice.app/install.ps1 | iex" ;;
esac
case "$(uname -m)" in
  x86_64 | amd64) ARCH=amd64 ;;
  aarch64 | arm64) ARCH=arm64 ;;
  *) die "Termote publishes no binary for $(uname -m). Build from source instead: https://github.com/${REPO}#build-from-source" ;;
esac

# Leave an existing install alone, unless a version was pinned. An install
# is a current pointer; without one (an install cut short, or removed with
# its logs kept) the dir may hold only what an install leaves behind.
RESCUE=0
if [ -L "$DIR/current" ]; then
  if [ -z "$PIN" ]; then
    echo "Termote is already installed at $DIR; leaving it alone."
    echo "To move it forward, run:  termote update"
    echo "To put one specific version there instead, run this again with TERMOTE_VERSION=X.Y.Z"
    exit 0
  fi
  echo "Termote is already installed at $DIR; laying $PIN down beside it and pointing current at it."
  RESCUE=1
elif [ -e "$DIR" ]; then
  for entry in "$DIR"/* "$DIR"/.[!.]*; do
    [ -e "$entry" ] || [ -L "$entry" ] || continue
    case "${entry##*/}" in
      versions | previous | .unpack-*) ;;
      *) die "$DIR exists and is not a Termote install. Move it aside, then run this again." ;;
    esac
  done
fi

# Downloads go to a scratch dir outside the install, so a failed or
# unverified download leaves nothing in it.
TMP=$(mktemp -d "${TMPDIR:-/tmp}/termote-install.XXXXXX") || die "could not create a temporary directory."
STAGE=""
trap 'rm -rf "$TMP" ${STAGE:+"$STAGE"}' EXIT
trap 'exit 130' INT HUP TERM

# The newest release: the published releases sorted by version, stable 1.x
# and later only. releases/latest is not used, as it can name a 0.x release.
# The tag list is not used either: release-please pushes the tag while the
# release is still a draft waiting for approval, with no archive yet.
if [ -n "$PIN" ]; then
  VERSION="$PIN"
else
  TOKEN="${GH_TOKEN:-${GITHUB_TOKEN:-}}"
  if [ -n "$TOKEN" ]; then
    # The token goes in a curl config file (mode 600), never on the command
    # line, where ps would show it.
    # Backslashes and quotes are escaped for the curl config syntax.
    ESCAPED=$(printf '%s' "$TOKEN" | sed 's/[\\"]/\\&/g')
    (umask 077 && printf 'header = "Authorization: Bearer %s"\n' "$ESCAPED" >"$TMP/auth.curlrc") || die "could not write $TMP/auth.curlrc."
    set -- -K "$TMP/auth.curlrc"
  else
    set --
  fi
  CODE=$(curl -sSL -o "$TMP/releases.json" -w '%{http_code}' -H 'Accept: application/vnd.github+json' "$@" \
    "https://api.github.com/repos/${REPO}/releases?per_page=30") ||
    die "could not reach api.github.com to list the releases. Check your network and try again."
  case "$CODE" in
    200) ;;
    403 | 429) die "GitHub's API rate limit says no (HTTP $CODE). Set GH_TOKEN to a GitHub token with no scopes, wait an hour, or name the version and skip this call:  TERMOTE_VERSION=X.Y.Z  (see https://github.com/${REPO}/releases)" ;;
    *) die "api.github.com answered HTTP $CODE for the releases of ${REPO}. Try again later, or name the version:  TERMOTE_VERSION=X.Y.Z" ;;
  esac
  # tag_name, draft and prerelease are keys of a release only (an asset or the
  # author has none), and a quote inside the notes is escaped, so they never
  # match there. A release is kept once all three were seen, in any order; a
  # token with push access also lists drafts.
  VERSION=$(grep -oE '"(tag_name|draft|prerelease)":[[:space:]]*("[^"]*"|true|false)' "$TMP/releases.json" |
    awk -F: '{ k = $1; v = $0; sub(/^[^:]*:[[:space:]]*/, "", v); gsub(/"/, "", k); gsub(/"/, "", v); r[k] = v
      if (("tag_name" in r) && ("draft" in r) && ("prerelease" in r)) {
        if (r["draft"] == "false" && r["prerelease"] == "false") print r["tag_name"]
        delete r["tag_name"]; delete r["draft"]; delete r["prerelease"]
      } }' |
    sed 's/^v//' | grep -E '^[0-9]{1,9}\.[0-9]{1,9}\.[0-9]{1,9}$' | grep -vE '^0\.' | sort -t. -k1,1n -k2,2n -k3,3n | tail -n 1 || true)
  [ -n "$VERSION" ] || die "no 1.x release found for ${REPO}. Name one with TERMOTE_VERSION=X.Y.Z (see https://github.com/${REPO}/releases)."
fi

# release_signed <version>: 1.10.0 and later (not a 1.10.0 pre-release).
release_signed() {
  core=${1%%-*}
  maj=${core%%.*}; rest=${core#*.}; min=${rest%%.*}
  if [ "$maj" -ne 1 ]; then [ "$maj" -gt 1 ]; return; fi
  [ "$min" -gt 10 ] || { [ "$min" -eq 10 ] && [ "$core" = "$1" ]; }
}

# Whoever can publish a release picks the unpinned version: never let it be
# one with no signature to check.
[ -n "$PIN" ] || release_signed "$VERSION" ||
  die "the newest release for ${REPO}, ${VERSION}, predates signed releases (1.10.0); refusing to install it without a pin. If you mean it: TERMOTE_VERSION=${VERSION}"

publish_name() {
  "$DIR/versions/$VERSION/bin/termote" link ||
    echo "note: 'termote link' did not publish the command; run '$DIR/current/bin/termote link' to see why."
}

finish() {
  case ":${PATH}:" in
    *":$BIN_DIR:"*) CMD=termote ;;
    *)
      CMD="$DIR/current/bin/termote"
      echo ""
      echo "note: $BIN_DIR is not on your PATH. Add it to your shell profile:"
      echo "  export PATH=\"$BIN_DIR:\$PATH\""
      ;;
  esac
  # start needs one; it says so too, but only once it runs.
  BACKEND_NOTE="
It needs a terminal backend, and none was found here. Install one first: herdr-core (https://herdr.dev/core/, recommended), Herdr (https://herdr.dev), tmux or Zellij.
"
  for b in hc herdr tmux zellij; do
    if command -v "$b" >/dev/null 2>&1; then BACKEND_NOTE=""; fi
  done
  cat <<EOF

Termote $VERSION is installed at $DIR, and nothing is running yet.
Start it (it asks for nothing; see '$CMD help' for options such as --lan):

  $CMD start
$BACKEND_NOTE
Setting this up with a coding agent? It can read: $CMD help agent

EOF
}

# The pinned version may already be on disk (a rollback): just point at it.
if [ "$RESCUE" -eq 1 ] && [ -d "$DIR/versions/$VERSION" ]; then
  [ -x "$DIR/versions/$VERSION/bin/termote" ] || die "$DIR/versions/$VERSION holds no runnable bin/termote. Move it aside and run this again."
  ln -sfn "versions/$VERSION" "$DIR/current" || die "could not point $DIR/current at versions/$VERSION."
  publish_name
  echo "Termote $VERSION was already in $DIR/versions; current now points at it and nothing was downloaded."
  finish
  exit 0
fi

# Download and verify before anything is unpacked; there is no way to skip
# the check.
NAME="termote-${VERSION}-${OS}-${ARCH}"
BASE="https://github.com/${REPO}/releases/download/v${VERSION}"
echo "Downloading Termote ${VERSION} for ${OS}-${ARCH}..."
curl -fsSL -o "$TMP/$NAME.tar.gz" "$BASE/$NAME.tar.gz" ||
  die "release ${VERSION} has no ${OS}-${ARCH} archive: the version does not exist, or it was released a few minutes ago and is still publishing (retry then). See https://github.com/${REPO}/releases"
curl -fsSL -o "$TMP/$NAME.tar.gz.sha256" "$BASE/$NAME.tar.gz.sha256" ||
  die "could not download $NAME.tar.gz.sha256; refusing to install an unverified binary."
# The .sha256 file must name this archive, then match it.
grep -q "[[:space:]]\*\{0,1\}$NAME.tar.gz\$" "$TMP/$NAME.tar.gz.sha256" ||
  die "$NAME.tar.gz.sha256 does not list $NAME.tar.gz; refusing to install an unverified binary."
(cd "$TMP" && $SHA -c "$NAME.tar.gz.sha256" >/dev/null 2>&1) ||
  die "CHECKSUM MISMATCH for $NAME.tar.gz: the download was discarded and nothing was installed. Try again; if it repeats, report it."

# From 1.10.0 on, a release's checksums.txt is signed with the key below by
# the release workflow, once a release is approved. OpenSSL 3 (most Linux)
# checks that signature and the archive's line in checksums.txt. Without it
# (LibreSSL on macOS), ssh-keygen -Y verify (OpenSSH 8.1 or later) checks the
# same key's SSHSIG signature, checksums.txt.sshsig, which releases carry
# from FIRST_SSHSIG_VERSION on. With neither, a release from
# FIRST_SSHSIG_VERSION on is refused, since whoever can publish a release
# also writes its sha256: only a pinned version with
# TERMOTE_SKIP_SIGNATURE_CHECK=1 goes on, relying on HTTPS and the sha256
# above. An older release that no tool here can check is refused too unless
# its version was named (then it gets a note): otherwise whoever can publish
# a release could put a fresh tag below FIRST_SSHSIG_VERSION, such as
# 2.13.99, at the top of the list with their own sha256. `termote update`
# checks the signature from then on.
# BEGIN RELEASE KEY
RELEASE_KEY='-----BEGIN PUBLIC KEY-----
MCowBQYDK2VwAyEAOr7k5razFbKPXHHupRqpC3u1QUJ1U6ESJghM9us9PaA=
-----END PUBLIC KEY-----'
# END RELEASE KEY
# The same key as an allowed-signers line (a Go test keeps the two equal).
# BEGIN RELEASE SIGNER
RELEASE_SIGNER='termote-release ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDq+5Oa2sxWyj1xx7qUaqQt7tUFCdVOhEiYITPbrPT2g'
# END RELEASE SIGNER
FIRST_SSHSIG_VERSION=2.14.0

# core_at_least <version> <x.y.z>: the version's x.y.z is at least x.y.z.
# Shell arithmetic, as release_signed: BusyBox sort has no -C.
core_at_least() {
  have=${1%%-*}; want=$2
  for _ in 1 2 3; do
    h=${have%%.*}; w=${want%%.*}
    if [ "$h" -ne "$w" ]; then [ "$h" -gt "$w" ]; return; fi
    have=${have#*.}; want=${want#*.}
  done
  return 0
}

# ssh_keygen_verifies: an ssh-keygen with -Y verify is here; an older one
# says "unknown option -- Y" (or "illegal option").
ssh_keygen_verifies() {
  command -v ssh-keygen >/dev/null 2>&1 || return 1
  ! ssh-keygen -Y verify 2>&1 | grep -q 'option -- Y'
}

if release_signed "$VERSION"; then
  curl -fsSL -o "$TMP/checksums.txt" "$BASE/checksums.txt" &&
    curl -fsSL -o "$TMP/checksums.txt.sig" "$BASE/checksums.txt.sig" ||
    die "release ${VERSION} has no signed checksums.txt; refusing to install it."
  BAD_SIGNATURE="SIGNATURE CHECK FAILED for release ${VERSION}: its checksums.txt is not signed by the Termote release key. Nothing was installed; report it."
  VERIFIED=0
  if command -v openssl >/dev/null 2>&1 && openssl version 2>/dev/null | grep -qE '^OpenSSL [3-9]'; then
    printf '%s\n' "$RELEASE_KEY" >"$TMP/release-key.pem"
    openssl pkeyutl -verify -pubin -inkey "$TMP/release-key.pem" -rawin \
      -in "$TMP/checksums.txt" -sigfile "$TMP/checksums.txt.sig" >/dev/null 2>&1 || die "$BAD_SIGNATURE"
    VERIFIED=1
  elif ssh_keygen_verifies; then
    if curl -fsSL -o "$TMP/checksums.txt.sshsig" "$BASE/checksums.txt.sshsig"; then
      printf '%s\n' "$RELEASE_SIGNER" >"$TMP/allowed_signers"
      ssh-keygen -Y verify -f "$TMP/allowed_signers" -I termote-release -n termote-release \
        -s "$TMP/checksums.txt.sshsig" <"$TMP/checksums.txt" >/dev/null 2>&1 || die "$BAD_SIGNATURE"
      VERIFIED=1
    elif core_at_least "$VERSION" "$FIRST_SSHSIG_VERSION"; then
      die "release ${VERSION} has no checksums.txt.sshsig; refusing to install it."
    fi
  fi
  if [ "$VERIFIED" -eq 1 ]; then
    SIGNED_SUM=$(awk -v n="$NAME.tar.gz" '$2 == n || $2 == "*" n { print $1 }' "$TMP/checksums.txt")
    ACTUAL_SUM=$($SHA "$TMP/$NAME.tar.gz" | cut -d' ' -f1)
    [ -n "$SIGNED_SUM" ] && [ "$SIGNED_SUM" = "$ACTUAL_SUM" ] ||
      die "the signed checksums.txt does not vouch for $NAME.tar.gz; nothing was installed."
    echo "Signature verified."
  elif core_at_least "$VERSION" "$FIRST_SSHSIG_VERSION"; then
    NO_TOOL="neither OpenSSL 3 nor ssh-keygen -Y verify (OpenSSH 8.1 or later) is here to check the signature of release ${VERSION}, so it was not installed. Install one of them and run this again"
    [ -n "$PIN" ] && [ "${TERMOTE_SKIP_SIGNATURE_CHECK:-}" = 1 ] ||
      die "${NO_TOOL}. To install it with only its sha256 checked, name the version and say so: TERMOTE_VERSION=${VERSION} TERMOTE_SKIP_SIGNATURE_CHECK=1"
    echo "note: the release signature was not checked (TERMOTE_SKIP_SIGNATURE_CHECK=1; the sha256 was). 'termote update' checks it from now on."
  else
    [ -n "$PIN" ] ||
      die "OpenSSL 3 is not here to check the signature of release ${VERSION}, the newest one, which carries no checksums.txt.sshsig, so it was not installed. Install OpenSSL 3 and run this again, or name the version: TERMOTE_VERSION=${VERSION}"
    echo "note: the release signature was not checked (the sha256 was): this needs OpenSSL 3, or ssh-keygen -Y verify (OpenSSH 8.1 or later) for ${FIRST_SSHSIG_VERSION} and later. 'termote update' checks it from now on."
  fi
fi

# Unpack beside versions/ (same file system), so the move into place is a
# rename: a version dir is never half written.
mkdir -p "$DIR/versions" || die "could not create $DIR/versions."
STAGE="$DIR/.unpack-$$"
mkdir -p "$STAGE" || die "could not create $STAGE."
tar -xzf "$TMP/$NAME.tar.gz" -C "$STAGE" || die "could not unpack $NAME.tar.gz."
[ -x "$STAGE/$NAME/bin/termote" ] || die "$NAME.tar.gz does not contain bin/termote; refusing to install it."
rm -rf "$DIR/versions/$VERSION"
mv "$STAGE/$NAME" "$DIR/versions/$VERSION" || die "could not move the payload into $DIR/versions/$VERSION."
ln -sfn "versions/$VERSION" "$DIR/current" || die "could not point $DIR/current at versions/$VERSION."

publish_name
finish
