#!/bin/bash
# Tests for scripts/install.sh, run end to end against a fake curl that
# serves the release list and release archives from a local directory, with a
# fake Termote binary that logs its calls.
# Usage: make test-install

TEST_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$TEST_DIR")"
INSTALL_SCRIPT="$PROJECT_DIR/scripts/install.sh"
SSHSIG_SCRIPT="$PROJECT_DIR/scripts/release-sshsig.sh"
PASSED=0
FAILED=0

RED='\033[0;31m'
GREEN='\033[0;32m'
NC='\033[0m'

pass() {
    echo -e "${GREEN}PASS${NC}: $1"
    PASSED=$((PASSED + 1))
}

fail() {
    echo -e "${RED}FAIL${NC}: $1 (expected: $2, got: $3)"
    FAILED=$((FAILED + 1))
}

check() {
    if [[ "$2" == "$3" ]]; then pass "$1"; else fail "$1" "$2" "$3"; fi
}

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
RELEASES="$TMP/releases" # releases/v<version>/<asset>
FAKE_PATH="$TMP/bin"
mkdir -p "$RELEASES" "$FAKE_PATH"

case "$(uname -s)" in Darwin) OS=darwin ;; *) OS=linux ;; esac
case "$(uname -m)" in aarch64 | arm64) ARCH=arm64 ;; *) ARCH=amd64 ;; esac

sha256() { if command -v sha256sum >/dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi; }

# Fake curl: the release list comes from $FAKE_TAGS (HTTP $FAKE_TAGS_CODE; a
# tag ending in :draft or :pre is a draft or a pre-release),
# release downloads from $RELEASES; anything else fails like a 404 with -f.
cat >"$FAKE_PATH/curl" <<'EOF'
#!/bin/bash
out="" url="" write=""
while [[ $# -gt 0 ]]; do
    case "$1" in
        -o) out="$2"; shift ;;
        -w) write="$2"; shift ;;
        -H | -K) shift ;;
        -*) ;;
        *) url="$1" ;;
    esac
    shift
done
echo "$url" >>"$CURL_LOG"
case "$url" in
    */releases\?per_page=30)
        code="${FAKE_TAGS_CODE:-200}"
        body="["
        for t in $FAKE_TAGS; do
            tag="${t%%:*}" draft=false pre=false
            case "$t" in *:draft) draft=true ;; *:pre) pre=true ;; esac
            # Asset names and notes quoting a key must not count as a release.
            body="$body{\"tag_name\":\"$tag\",\"name\":\"$tag\",\"draft\":$draft,\"prerelease\":$pre,"
            body="$body\"assets\":[{\"name\":\"v9.9.9\"}],\"body\":\"see \\\"tag_name\\\": \\\"v9.9.8\\\", \\\"draft\\\": false\"},"
        done
        echo "${body%,}]" >"$out"
        [[ -n "$write" ]] && printf '%s' "$code"
        exit 0 ;;
    */releases/download/*)
        file="$RELEASES/${url#*/releases/download/}"
        [[ -f "$file" ]] || exit 22
        cp "$file" "$out" ;;
    *) exit 22 ;;
esac
EOF
chmod +x "$FAKE_PATH/curl"

# make_release <version> [checksum: good|bad|none]
make_release() {
    local v="$1" name="termote-$1-$OS-$ARCH" dir="$RELEASES/v$1" stage="$TMP/stage"
    mkdir -p "$dir" "$stage/$name/bin"
    cat >"$stage/$name/bin/termote" <<EOF
#!/bin/bash
echo "$v \$*" >>"\$BIN_LOG"
EOF
    chmod +x "$stage/$name/bin/termote"
    echo "MIT" >"$stage/$name/LICENSE"
    tar czf "$dir/$name.tar.gz" -C "$stage" "$name"
    rm -rf "${stage:?}/$name"
    case "${2:-good}" in
        good) (cd "$dir" && sha256 "$name.tar.gz" >"$name.tar.gz.sha256") ;;
        bad) echo "$(printf '0%.0s' $(seq 64))  $name.tar.gz" >"$dir/$name.tar.gz.sha256" ;;
        none) rm -f "$dir/$name.tar.gz.sha256" ;;
    esac
}

# run_install [VAR=value...]: runs the installer in a fresh HOME; the output
# lands in $OUT and the exit status in $CODE.
run_install() {
    OUT=$(env -i HOME="$HOME_DIR" PATH="$FAKE_PATH:/usr/bin:/bin" CURL_LOG="$TMP/curl.log" BIN_LOG="$TMP/bin.log" RELEASES="$RELEASES" \
        FAKE_TAGS="${FAKE_TAGS:-}" FAKE_TAGS_CODE="${FAKE_TAGS_CODE:-}" "$@" sh "$INSTALL_SCRIPT" 2>&1)
    CODE=$?
}

# fake_libressl: an openssl that cannot check a signature (LibreSSL on macOS);
# remove "$FAKE_PATH/openssl" after.
fake_libressl() {
    printf '#!/bin/sh\necho "LibreSSL 3.3.6"\n' >"$FAKE_PATH/openssl"
    chmod +x "$FAKE_PATH/openssl"
}

new_home() {
    HOME_DIR="$TMP/home-$1"
    rm -rf "$HOME_DIR"
    mkdir -p "$HOME_DIR"
    DATA="$HOME_DIR/.local/share/termote"
    : >"$TMP/curl.log"
    : >"$TMP/bin.log"
}

test_syntax() {
    echo "=== Syntax ==="
    if sh -n "$INSTALL_SCRIPT"; then pass "install.sh is valid sh"; else fail "syntax" "valid" "error"; fi
    # Code only: the comments explain both.
    local code
    code=$(grep -v '^[[:space:]]*#' "$INSTALL_SCRIPT")
    if echo "$code" | grep -q 'sudo '; then fail "no sudo" "none" "sudo"; else pass "no sudo"; fi
    if echo "$code" | grep -q 'releases/latest'; then fail "tag list" "no releases/latest" "releases/latest"; else pass "does not use releases/latest"; fi
}

test_fresh_install() {
    echo ""
    echo "=== Fresh install picks the newest published stable 1.x release ==="
    # Whoever publishes a release picks this version: an unsigned one needs a pin.
    new_home fresh-unsigned
    make_release 1.0.10
    FAKE_TAGS="v1.0.10" run_install
    [[ $CODE -ne 0 && ! -e "$DATA" ]] && echo "$OUT" | grep -q "predates signed releases" &&
        pass "unpinned release before 1.10.0 refused" || fail "unsigned latest" "refused" "$OUT"
    if grep -q "releases/download" "$TMP/curl.log"; then fail "unsigned latest" "no download" "downloaded"; else pass "unsigned latest not downloaded"; fi

    # The signature itself is tested in test_signed_releases: here a LibreSSL
    # cannot check it, so the newest release is refused unless it is named.
    new_home fresh
    local v
    for v in 1.10.1 1.10.10; do
        make_release "$v"
        : >"$RELEASES/v$v/checksums.txt"
        : >"$RELEASES/v$v/checksums.txt.sig"
    done
    fake_libressl
    fake_old_ssh_keygen
    FAKE_TAGS="v1.10.11:draft v1.10.12:pre v0.1.0 v1.0.10 v1.10.1 v1.10.10 v1.10.2 v1.11.0-rc.1 latest" run_install
    [[ $CODE -ne 0 && ! -e "$DATA/current" ]] && echo "$OUT" | grep -q "TERMOTE_VERSION=1.10.10" &&
        pass "unchecked signature: the newest stable 1.10.10 refused unless named" || fail "unpinned unchecked" "refused, 1.10.10 named" "$OUT"
    rm -rf "$DATA"
    : >"$TMP/curl.log"
    run_install TERMOTE_VERSION=1.10.10
    rm -f "$FAKE_PATH/openssl" "$FAKE_PATH/ssh-keygen"
    check "exit status" "0" "$CODE"
    check "current points at 1.10.10" "versions/1.10.10" "$(readlink "$DATA/current")"
    [[ -x "$DATA/versions/1.10.10/bin/termote" && -f "$DATA/versions/1.10.10/LICENSE" ]] &&
        pass "archive laid down as versions/<v> (bin/termote, LICENSE)" || fail "layout" "bin/termote + LICENSE" "$(ls -R "$DATA")"
    check "links the command through the new binary" "1.10.10 link" "$(cat "$TMP/bin.log")"
    echo "$OUT" | grep -q "termote start" && pass "prints the next step" || fail "next step" "termote start" "$OUT"
    # A system tmux (/usr/bin) counts as a backend: only what is fake is checked then.
    if ! PATH="$FAKE_PATH:/usr/bin:/bin" sh -c 'command -v hc || command -v herdr || command -v tmux || command -v zellij' >/dev/null; then
        [[ $(echo "$OUT" | grep -c "needs a terminal backend.*herdr-core.*recommended") -eq 1 ]] &&
            pass "says which backend to install when none is there" || fail "backend hint" "one line naming herdr-core first" "$OUT"
    fi
    echo "$OUT" | grep -q "termote help agent" && pass "points a coding agent at its guide" || fail "agent guide" "termote help agent" "$OUT"
    echo "$OUT" | grep -q "is not on your PATH" && pass "warns when ~/.local/bin is not on PATH" || fail "PATH hint" "warning" "$OUT"
    [[ -z "$(ls -A "$DATA" | grep -v -e '^versions$' -e '^current$')" ]] &&
        pass "no leftovers in the install dir" || fail "leftovers" "versions current" "$(ls -A "$DATA")"
}

test_backend_hint() {
    echo ""
    echo "=== A backend already there needs no hint ==="
    new_home backend
    make_release 1.0.10
    printf '#!/bin/sh\nexit 0\n' >"$FAKE_PATH/zellij"
    chmod +x "$FAKE_PATH/zellij"
    run_install TERMOTE_VERSION=1.0.10
    rm -f "$FAKE_PATH/zellij"
    check "exit status" "0" "$CODE"
    if echo "$OUT" | grep -q "needs a terminal backend"; then fail "backend hint" "none with a backend" "$OUT"; else pass "no hint with a backend"; fi
}

test_existing_install() {
    echo ""
    echo "=== An existing install is left alone ==="
    # Reuses the fresh home.
    : >"$TMP/curl.log"
    FAKE_TAGS="v1.0.10" run_install
    check "exit status" "0" "$CODE"
    echo "$OUT" | grep -q "termote update" && pass "points at termote update" || fail "message" "termote update" "$OUT"
    check "nothing downloaded" "" "$(cat "$TMP/curl.log")"
}

test_pin_and_rescue() {
    echo ""
    echo "=== TERMOTE_VERSION pins a version and rescues an install ==="
    new_home pin
    make_release 1.0.0-rc.1
    run_install TERMOTE_VERSION=1.0.0-rc.1
    check "pinned pre-release installs" "versions/1.0.0-rc.1" "$(readlink "$DATA/current")"
    if grep -q "api.github.com" "$TMP/curl.log"; then fail "pin skips the lookup" "no API call" "API called"; else pass "pin skips the tag lookup"; fi

    # Rescue: lay 1.0.1 beside the install and point current at it...
    make_release 1.0.1
    run_install TERMOTE_VERSION=v1.0.1
    check "rescue installs beside" "versions/1.0.1" "$(readlink "$DATA/current")"
    [[ -d "$DATA/versions/1.0.0-rc.1" ]] && pass "rescue keeps the other version" || fail "rescue" "old version kept" "removed"
    # ...and back, without a download when the version is on disk.
    : >"$TMP/curl.log"
    run_install TERMOTE_VERSION=1.0.0-rc.1
    check "rollback by pin" "versions/1.0.0-rc.1" "$(readlink "$DATA/current")"
    check "on-disk version is not downloaded" "" "$(cat "$TMP/curl.log")"
}

test_refusals() {
    echo ""
    echo "=== Refusals leave nothing behind ==="
    new_home bad
    run_install TERMOTE_VERSION=1.0
    [[ $CODE -ne 0 ]] && echo "$OUT" | grep -q "is not a version" && pass "malformed TERMOTE_VERSION" || fail "malformed" "refused" "$OUT"
    run_install TERMOTE_VERSION='1.0.0;rm -rf ~'
    [[ $CODE -ne 0 ]] && pass "TERMOTE_VERSION with shell characters refused" || fail "injection" "refused" "$OUT"
    # A part too large for shell arithmetic made release_signed false, which
    # skipped the signature check of a release with only a sha256.
    make_release 99999999999999999999.0.0
    # Nor is such a release the newest one an unpinned install picks.
    FAKE_TAGS="v1.0.10 v99999999999999999999.0.0" run_install
    [[ $CODE -ne 0 ]] && echo "$OUT" | grep -q "the newest release for .*, 1.0.10," && pass "release too large to compare is not the newest" || fail "oversized newest" "1.0.10 picked" "$OUT"
    run_install TERMOTE_VERSION=99999999999999999999.0.0
    [[ $CODE -ne 0 ]] && echo "$OUT" | grep -q "is not a version" && pass "TERMOTE_VERSION too large to compare refused" || fail "oversized version" "refused" "$OUT"

    make_release 2.0.0 bad
    run_install TERMOTE_VERSION=2.0.0
    [[ $CODE -ne 0 ]] && echo "$OUT" | grep -q "CHECKSUM MISMATCH" && pass "bad checksum refused" || fail "bad checksum" "refused" "$OUT"
    make_release 2.0.1 none
    run_install TERMOTE_VERSION=2.0.1
    [[ $CODE -ne 0 ]] && echo "$OUT" | grep -q "unverified" && pass "missing checksum refused" || fail "missing checksum" "refused" "$OUT"
    run_install TERMOTE_VERSION=9.9.9
    [[ $CODE -ne 0 ]] && echo "$OUT" | grep -q "still publishing" && pass "missing release explained" || fail "missing release" "refused" "$OUT"
    [[ ! -e "$DATA" ]] && pass "nothing written to the install dir" || fail "install dir" "absent" "$(ls -A "$DATA")"
    check "no binary ran" "" "$(cat "$TMP/bin.log")"

    FAKE_TAGS_CODE=403 FAKE_TAGS="v1.0.0" run_install
    [[ $CODE -ne 0 ]] && echo "$OUT" | grep -q "GH_TOKEN" && pass "rate limit names GH_TOKEN and TERMOTE_VERSION" || fail "rate limit" "hint" "$OUT"
    FAKE_TAGS="v0.1.0 v1.0.0-rc.1" run_install
    [[ $CODE -ne 0 ]] && echo "$OUT" | grep -q "no 1.x release" && pass "no stable 1.x release" || fail "no release" "refused" "$OUT"

    run_install "TERMOTE_VERSION=1.0.1
../evil"
    [[ $CODE -ne 0 ]] && pass "multi-line TERMOTE_VERSION refused" || fail "multi-line" "refused" "$OUT"

    # A .sha256 that lists another file does not vouch for this archive.
    make_release 2.0.2
    local n="termote-2.0.2-$OS-$ARCH"
    (cd "$RELEASES/v2.0.2" && sha256 "$n.tar.gz" | sed "s/$n.tar.gz/other.tar.gz/" >"$n.tar.gz.sha256")
    run_install TERMOTE_VERSION=2.0.2
    [[ $CODE -ne 0 ]] && echo "$OUT" | grep -q "does not list" && pass "checksum for another file refused" || fail "sha256 name" "refused" "$OUT"

    # Leftovers without a current pointer (an install cut short): installs.
    mkdir -p "$DATA/versions/0.9.0" "$DATA/.unpack-1"
    make_release 1.0.1
    run_install TERMOTE_VERSION=1.0.1
    check "installs over leftovers without current" "versions/1.0.1" "$(readlink "$DATA/current")"
    rm -rf "$DATA"

    mkdir -p "$DATA" && echo x >"$DATA/other"
    run_install TERMOTE_VERSION=1.0.1
    [[ $CODE -ne 0 ]] && echo "$OUT" | grep -q "not a Termote install" && pass "foreign dir refused" || fail "foreign dir" "refused" "$OUT"
}

test_unsupported_platform() {
    echo ""
    echo "=== Unsupported platform ==="
    new_home plat
    cat >"$FAKE_PATH/uname" <<'EOF'
#!/bin/sh
case "$1" in -s) echo FreeBSD ;; *) echo x86_64 ;; esac
EOF
    chmod +x "$FAKE_PATH/uname"
    run_install TERMOTE_VERSION=1.0.1
    rm -f "$FAKE_PATH/uname"
    [[ $CODE -ne 0 ]] && echo "$OUT" | grep -q "publishes no binary for FreeBSD" && pass "unsupported OS refused" || fail "unsupported OS" "refused" "$OUT"
}

# The real binary: `termote link` publishes ~/.local/bin/termote pointing at
# current, and the installed command runs.
test_real_binary() {
    echo ""
    echo "=== Real Termote binary ==="
    if ! command -v go >/dev/null 2>&1; then
        echo "SKIP: go not installed"
        return
    fi
    new_home real
    local v=1.2.3 name="termote-1.2.3-$OS-$ARCH" stage="$TMP/stage-real"
    mkdir -p "$stage/$name/bin" "$RELEASES/v$v"
    (cd "$PROJECT_DIR/server" && CGO_ENABLED=0 go build -o "$stage/$name/bin/termote" .) || { fail "build" "ok" "failed"; return; }
    echo MIT >"$stage/$name/LICENSE"
    tar czf "$RELEASES/v$v/$name.tar.gz" -C "$stage" "$name"
    (cd "$RELEASES/v$v" && sha256 "$name.tar.gz" >"$name.tar.gz.sha256")
    run_install TERMOTE_VERSION=$v
    check "exit status" "0" "$CODE"
    check "~/.local/bin/termote links current" "$DATA/current/bin/termote" "$(readlink "$HOME_DIR/.local/bin/termote")"
    local out
    out=$(HOME="$HOME_DIR" "$HOME_DIR/.local/bin/termote" version 2>&1)
    [[ "$out" =~ ^Termote\ v[0-9] ]] && pass "installed command runs: $out" || fail "installed command" "Termote vX" "$out"
}

# A copy of install.sh pinning a key made here, as a PEM and as an
# allowed-signers line, whose private half signs the fake releases (the real
# key signs only real releases). The PEM is read from a file: BSD awk
# refuses a newline in a -v value.
setup_signing() {
    openssl genpkey -algorithm ed25519 -out "$TMP/key.pem" 2>/dev/null
    openssl pkey -in "$TMP/key.pem" -pubout >"$TMP/pub.pem"
    local signer
    signer=$(sh "$SSHSIG_SCRIPT" signer "$TMP/key.pem") || { fail "allowed-signers line" "made" "$signer"; return 1; }
    SIGNED_SCRIPT="$TMP/install-signed.sh"
    awk -v q="'" -v signer="$signer" '
        FNR == NR { pem = pem (pem == "" ? "" : "\n") $0; next }
        /^# BEGIN RELEASE KEY/ { print; print "RELEASE_KEY=" q pem q; skip = 1; next }
        /^# END RELEASE KEY/ { skip = 0 }
        /^# BEGIN RELEASE SIGNER/ { print; print "RELEASE_SIGNER=" q signer q; skip = 1; next }
        /^# END RELEASE SIGNER/ { skip = 0 }
        !skip' "$TMP/pub.pem" "$INSTALL_SCRIPT" >"$SIGNED_SCRIPT"
    grep -q "BEGIN PUBLIC KEY" "$SIGNED_SCRIPT" && grep -qF "RELEASE_SIGNER='$signer'" "$SIGNED_SCRIPT" ||
        { fail "signed install.sh copy" "the test key" "$(head -c 200 "$SIGNED_SCRIPT")"; return 1; }
    # The installer runs with PATH=$FAKE_PATH:/usr/bin:/bin, where macOS has
    # LibreSSL: give it the OpenSSL 3 this test found.
    ln -sf "$(command -v openssl)" "$FAKE_PATH/openssl"
}

# sign_release <version> [good|otherkey|nosig|unlisted]: checksums.txt and
# its signature for a release made by make_release.
sign_release() {
    local dir="$RELEASES/v$1" name="termote-$1-$OS-$ARCH" key="$TMP/key.pem"
    (cd "$dir" && sha256 "$name.tar.gz" >checksums.txt)
    case "${2:-good}" in
        unlisted) (cd "$dir" && sha256 "$name.tar.gz" | sed "s/$name.tar.gz/other.tar.gz/" >checksums.txt) ;;
        otherkey) openssl genpkey -algorithm ed25519 -out "$TMP/other.pem" 2>/dev/null; key="$TMP/other.pem" ;;
    esac
    rm -f "$dir/checksums.txt.sig"
    [[ "${2:-good}" == nosig ]] && return
    openssl pkeyutl -sign -inkey "$key" -rawin -in "$dir/checksums.txt" -out "$dir/checksums.txt.sig"
}

# sshsign_release <version> [good|otherkey|none]: checksums.txt.sshsig for a
# release signed by sign_release.
sshsign_release() {
    local dir="$RELEASES/v$1" key="$TMP/key.pem"
    rm -f "$dir/checksums.txt.sshsig"
    case "${2:-good}" in
        none) return ;;
        otherkey) openssl genpkey -algorithm ed25519 -out "$TMP/other.pem" 2>/dev/null; key="$TMP/other.pem" ;;
    esac
    sh "$SSHSIG_SCRIPT" sign "$key" "$dir/checksums.txt" >"$dir/checksums.txt.sshsig"
}

# fake_old_ssh_keygen: an ssh-keygen before OpenSSH 8.1, with no -Y; remove
# "$FAKE_PATH/ssh-keygen" after.
fake_old_ssh_keygen() {
    printf '#!/bin/sh\necho "ssh-keygen: unknown option -- Y" >&2\nexit 1\n' >"$FAKE_PATH/ssh-keygen"
    chmod +x "$FAKE_PATH/ssh-keygen"
}

test_signed_releases() {
    echo ""
    echo "=== Signed releases (1.10.0 and later) ==="
    if ! openssl version 2>/dev/null | grep -qE '^OpenSSL [3-9]'; then
        echo "skipped: needs OpenSSL 3 to make the test key"
        return
    fi
    setup_signing || return
    local saved="$INSTALL_SCRIPT"
    INSTALL_SCRIPT="$SIGNED_SCRIPT"
    new_home signed
    make_release 1.10.0
    sign_release 1.10.0
    run_install TERMOTE_VERSION=1.10.0
    check "signed release installs" "0" "$CODE"
    echo "$OUT" | grep -q "Signature verified" && pass "says the signature was checked" || fail "signature" "verified" "$OUT"

    for mode in otherkey nosig unlisted; do
        new_home "signed-$mode"
        make_release 1.11.0
        sign_release 1.11.0 "$mode"
        run_install TERMOTE_VERSION=1.11.0
        [[ $CODE -ne 0 && ! -e "$DATA/current" ]] && pass "$mode: refused, nothing installed" || fail "$mode" "refused" "$OUT"
    done
    run_install TERMOTE_VERSION=1.11.0
    echo "$OUT" | grep -q "does not vouch" && pass "unlisted archive explained" || fail "unlisted" "does not vouch" "$OUT"

    # No OpenSSL 3 (LibreSSL on macOS): installs, and says the signature
    # was not checked.
    new_home signed-libressl
    sign_release 1.11.0
    rm -f "$FAKE_PATH/openssl"
    fake_libressl
    run_install TERMOTE_VERSION=1.11.0
    rm -f "$FAKE_PATH/openssl"
    check "installs without OpenSSL 3" "0" "$CODE"
    echo "$OUT" | grep -q "signature was not checked" && pass "says the signature was not checked" || fail "no openssl" "note" "$OUT"

    # No OpenSSL 3, an ssh-keygen with -Y verify: it checks checksums.txt.sshsig.
    if ssh-keygen -Y verify 2>&1 | grep -q 'option -- Y' || ! command -v ssh-keygen >/dev/null; then
        echo "skipped: ssh-keygen -Y verify (OpenSSH 8.1 or later) is not here"
    else
        test_ssh_signed_releases
    fi
    test_no_signature_tool

    # A 1.10.0 pre-release, like everything before 1.10.0, has no signature.
    new_home signed-rc
    make_release 1.10.0-rc.1
    run_install TERMOTE_VERSION=1.10.0-rc.1
    check "1.10.0-rc.1 needs no signature" "0" "$CODE"
    INSTALL_SCRIPT="$saved"
}

# Without OpenSSL 3, from FIRST_SSHSIG_VERSION on: ssh-keygen checks the
# SSHSIG signature and refuses a bad or missing one. Runs inside
# test_signed_releases (its signed script).
test_ssh_signed_releases() {
    local first
    first=$(sed -n 's/^FIRST_SSHSIG_VERSION=//p' "$INSTALL_SCRIPT")
    fake_libressl
    new_home ssh-signed
    make_release "$first"
    sign_release "$first"
    sshsign_release "$first"
    run_install TERMOTE_VERSION="$first"
    check "ssh-keygen: signed release installs" "0" "$CODE"
    echo "$OUT" | grep -q "Signature verified" && pass "ssh-keygen: says the signature was checked" || fail "ssh signature" "verified" "$OUT"

    local mode
    for mode in otherkey none unlisted; do
        new_home "ssh-signed-$mode"
        make_release "$first"
        if [[ $mode == unlisted ]]; then sign_release "$first" unlisted; sshsign_release "$first"; else sign_release "$first"; sshsign_release "$first" "$mode"; fi
        run_install TERMOTE_VERSION="$first"
        [[ $CODE -ne 0 && ! -e "$DATA/current" ]] && pass "ssh-keygen $mode: refused, nothing installed" || fail "ssh $mode" "refused" "$OUT"
        case $mode in
            otherkey) echo "$OUT" | grep -q "SIGNATURE CHECK FAILED" && pass "ssh-keygen: bad signature explained" || fail "ssh otherkey" "SIGNATURE CHECK FAILED" "$OUT" ;;
            none) echo "$OUT" | grep -q "has no checksums.txt.sshsig" && pass "ssh-keygen: missing .sshsig explained" || fail "ssh none" "has no checksums.txt.sshsig" "$OUT" ;;
            unlisted) echo "$OUT" | grep -q "does not vouch" && pass "ssh-keygen: unlisted archive explained" || fail "ssh unlisted" "does not vouch" "$OUT" ;;
        esac
    done
    rm -f "$FAKE_PATH/openssl"
}

# Neither OpenSSL 3 nor an ssh-keygen with -Y: a release from
# FIRST_SSHSIG_VERSION on is refused, since its sha256 comes from whoever
# published it, unless it is pinned and TERMOTE_SKIP_SIGNATURE_CHECK=1 says to
# go on. Runs inside test_signed_releases (its signed script).
test_no_signature_tool() {
    local first
    first=$(sed -n 's/^FIRST_SSHSIG_VERSION=//p' "$INSTALL_SCRIPT")
    fake_libressl
    fake_old_ssh_keygen
    make_release "$first"
    sign_release "$first"
    sshsign_release "$first"

    new_home no-tool-pinned
    run_install TERMOTE_VERSION="$first"
    [[ $CODE -ne 0 && ! -e "$DATA/current" ]] && echo "$OUT" | grep -q "TERMOTE_SKIP_SIGNATURE_CHECK=1" &&
        pass "no signature tool: pinned release refused, the opt-out named" || fail "no tool, pinned" "refused" "$OUT"

    new_home no-tool-unpinned
    FAKE_TAGS="v$first" run_install TERMOTE_SKIP_SIGNATURE_CHECK=1
    [[ $CODE -ne 0 && ! -e "$DATA/current" ]] && echo "$OUT" | grep -q "neither OpenSSL 3 nor ssh-keygen" &&
        pass "no signature tool: unpinned release refused even with the opt-out" || fail "no tool, unpinned" "refused" "$OUT"

    new_home no-tool-other-value
    run_install TERMOTE_VERSION="$first" TERMOTE_SKIP_SIGNATURE_CHECK=yes
    [[ $CODE -ne 0 && ! -e "$DATA/current" ]] &&
        pass "no signature tool: an opt-out other than 1 refused" || fail "no tool, value yes" "refused" "$OUT"

    new_home no-tool-opt-out
    run_install TERMOTE_VERSION="$first" TERMOTE_SKIP_SIGNATURE_CHECK=1
    check "no signature tool: pinned release with the opt-out installs" "0" "$CODE"
    check "no signature tool: current points at it" "versions/$first" "$(readlink "$DATA/current")"
    echo "$OUT" | grep -q "signature was not checked" && pass "no signature tool: says the signature was not checked" || fail "no tool, opt-out" "note" "$OUT"

    # Before FIRST_SSHSIG_VERSION no tool here could check it: the note only.
    new_home no-tool-older
    make_release 1.11.0
    sign_release 1.11.0
    run_install TERMOTE_VERSION=1.11.0
    check "no signature tool: a release before $first still installs" "0" "$CODE"
    echo "$OUT" | grep -q "signature was not checked" && pass "no signature tool: older release gets the note" || fail "no tool, older" "note" "$OUT"

    # Unpinned, that older release is refused: a fresh tag below
    # FIRST_SSHSIG_VERSION must not go in with only its publisher's sha256.
    new_home no-tool-older-unpinned
    FAKE_TAGS="v1.11.0" run_install TERMOTE_SKIP_SIGNATURE_CHECK=1
    [[ $CODE -ne 0 && ! -e "$DATA/current" ]] && echo "$OUT" | grep -q "TERMOTE_VERSION=1.11.0" &&
        pass "no signature tool: unpinned older release refused" || fail "no tool, older unpinned" "refused" "$OUT"
    rm -f "$FAKE_PATH/ssh-keygen" "$FAKE_PATH/openssl"
}

test_syntax
test_real_binary
test_fresh_install
test_existing_install
test_backend_hint
test_pin_and_rescue
test_refusals
test_unsupported_platform
test_signed_releases

echo ""
echo "=== Results ==="
echo -e "Passed: ${GREEN}$PASSED${NC}"
echo -e "Failed: ${RED}$FAILED${NC}"
[[ $FAILED -eq 0 ]]
