#!/bin/bash
# Termote CLI shim for a git checkout: builds the Termote binary (with the
# PWA embedded) when its sources changed, then runs it with the same arguments.
# Installed releases run the Termote binary directly.
set -eo pipefail

# Resolve symlinks (the global `termote` command is one) without readlink -f.
src="${BASH_SOURCE[0]}"
while [[ -L "$src" ]]; do
    dir="$(CDPATH= cd -P "$(dirname "$src")" && pwd)"
    src="$(readlink "$src")"
    [[ "$src" != /* ]] && src="$dir/$src"
done
PROJECT_DIR="$(dirname "$(CDPATH= cd -P "$(dirname "$src")" && pwd)")"
export TERMOTE_PROJECT_DIR="$PROJECT_DIR"

info() { echo -e "\033[0;32m[INFO]\033[0m $1" >&2; }
warn() { echo -e "\033[1;33m[WARN]\033[0m $1" >&2; }
die() { echo -e "\033[0;31m[ERROR]\033[0m $1" >&2; exit 1; }

api="$PROJECT_DIR/server"
bin="$api/termote-dev"
pwa="$PROJECT_DIR/pwa"
[[ -f "$api/go.mod" ]] || die "not a Termote checkout ($api/go.mod missing); installed releases run 'termote' directly"

# Build the PWA once; later changes are rebuilt with: make build-pwa
if [[ -f "$pwa/package.json" && ! -f "$pwa/dist/index.html" ]]; then
    if command -v pnpm >/dev/null 2>&1; then
        info "Building the PWA..."
        (cd "$PROJECT_DIR" && pnpm install --frozen-lockfile --filter termote... >&2 && pnpm --filter termote build >&2) || die "PWA build failed"
    else
        warn "pnpm not found; the server will show a placeholder page instead of the app"
    fi
fi

# Rebuild when a Go source or the PWA build is newer than the binary.
stale() {
    [[ ! -x "$bin" || -n "$(find "$api" "$api/webui" -maxdepth 1 \( -name '*.go' -o -name 'go.mod' -o -name 'go.sum' \) -newer "$bin" | head -n 1)" ||
        ( -f "$pwa/dist/index.html" && "$pwa/dist/index.html" -nt "$bin" ) ]]
}
# One build at a time (the desktop app runs several commands at once, and
# builds racing over webui/dist and the binary all fail); the others wait,
# then run what it built. A killed build's lock (its pid gone, or none
# written within a minute) is taken over without waiting for it.
lock="$api/.termote-dev.lock" locked= dead=
if stale; then
    for _ in $(seq 1500); do
        mkdir "$lock" 2>/dev/null && { echo $$ >"$lock/pid"; locked=1; break; }
        [[ -d "$lock" ]] || die "cannot create $lock"
        pid=$(cat "$lock/pid" 2>/dev/null) || pid=
        # Dead on two reads in a row: not a build that just ended, whose
        # lock another run may have taken since.
        if [[ -n "$pid" ]] && ! ps -p "$pid" >/dev/null 2>&1; then
            [[ "$pid" == "$dead" ]] && rm -rf "$lock" && continue
            dead=$pid
        elif [[ -z "$pid" && -n "$(find "$lock" -maxdepth 0 -mmin +1 2>/dev/null)" ]]; then
            rm -rf "$lock" && continue
        fi
        sleep 0.2
    done
    [[ -n "$locked" ]] || die "another build of Termote has held $lock for 5 minutes; try again once it ends"
    trap 'rm -rf "$lock"' EXIT
fi
if [[ -n "$locked" ]] && stale; then
    if command -v go >/dev/null 2>&1; then
        info "Building Termote..."
        if [[ -f "$pwa/dist/index.html" ]]; then
            find "$api/webui/dist" -mindepth 1 ! -name .gitkeep -delete 2>/dev/null || true
            mkdir -p "$api/webui/dist" && cp -R "$pwa/dist/." "$api/webui/dist/"
        fi
        (cd "$api" && CGO_ENABLED=0 go build -ldflags="-s -w" -o termote-dev .) || die "Build failed"
    elif [[ -x "$bin" ]]; then
        warn "Go not found; running the existing (older) Termote build"
    else
        die "Go is required to build Termote in a checkout: https://go.dev/dl/"
    fi
fi

[[ -z "$locked" ]] || { rm -rf "$lock"; trap - EXIT; }
exec "$bin" "$@"
