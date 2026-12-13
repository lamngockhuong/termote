#!/usr/bin/env bash
# The fixed demo server the performance measurement runs against
# (docs/performance-measurement.md): video/capture/demo-env.sh on Herdr, with a
# fixed number of Claude Code agents and jobs, so that two runs compare.
# Linux (WSL on Windows) only, like demo-env.sh.
#
#   scripts/perf/demo-server.sh start <work-dir>            build the demo, start it
#   scripts/perf/demo-server.sh serve <work-dir> app|web    start its server again, for the app or a browser
#   scripts/perf/demo-server.sh stop <work-dir>             stop it, remove <work-dir>
#   scripts/perf/demo-server.sh cli <work-dir> [args...]    run server/termote against it
#
# For the desktop app (app, as start leaves it) the server runs from a saved
# config, as `termote start` leaves one, which `termote desktop-link` needs:
# with no TCP port (--web=false), only the CLI and desktop sockets in a dir of
# this user's own, so no sign-in (a saved password is encrypted with a key only
# `start` writes) opens nothing to another local user. For a browser (web) it
# runs from the environment instead, on 127.0.0.1 with the password in
# <work-dir>/pass: through WSL 2's loopback every Windows user of the machine
# reaches a port in WSL.
#
# cli is what the desktop app runs as its Termote (through a .cmd on Windows
# and wsl.exe): the demo's HOME, XDG dirs and Herdr socket, never the user's.
# PERF_DEMO_PORT changes the port start uses (default 7688); the other
# commands take the one the dir's start saved.
set -euo pipefail

usage="usage: demo-server.sh start|serve|stop|cli <work-dir> [args...]"
cmd=${1:?$usage}
work=${2:?$usage}
shift 2
root=$(cd "$(dirname "$0")/../.." && pwd)
port=${PERF_DEMO_PORT:-7688}
# The fixed data: the demo's two Claude Code agents and OpenCode, these
# extra Claude Code agents, and these jobs (counts.json, which measure.mjs
# records)
extra_agents=4
jobs=6

[ "$cmd" = start ] && mkdir -p "$work"
[ -d "$work" ] || { [ "$cmd" = stop ] && exit 0; echo "no demo in $work" >&2; exit 1; }
work=$(cd "$work" && pwd)
# A demo's port is the one its start saved: stop, serve and cli reach that
# demo's Herdr whatever PERF_DEMO_PORT says now
if [ "$cmd" != start ] && [ -f "$work/port" ]; then port=$(cat "$work/port"); fi
sock="/tmp/termote-demo-$(id -u)-$port.sock"
config="$work/xdg/termote/config"
# The demo's environment in this shell, and nothing of the caller's (no
# TERMOTE_*): exported, so no value (the password) is ever an argument
demo_env() {
  local path
  path=$(cat "$work/path")
  for v in $(compgen -e); do unset "$v"; done
  export PATH="$path" HOME="$work" SHELL=/bin/bash LANG=C.UTF-8 \
    XDG_CONFIG_HOME="$work/xdg" XDG_CACHE_HOME="$work/cache" XDG_STATE_HOME="$work/state" \
    XDG_DATA_HOME="$work/data" XDG_RUNTIME_DIR="$work/run" HERDR_SOCKET_PATH="$sock"
}

# A server's start time (/proc/<pid>/stat, field 22), which a PID the
# system gives again does not keep
pid_start() {
  local stat
  stat=$(cat "/proc/$1/stat" 2>/dev/null) || return 1
  stat=${stat##*) }
  # shellcheck disable=SC2086
  set -- $stat
  printf '%s\n' "${20}"
}
# Kept beside <name>.pid (serve, machine: what demo-env.sh starts)
record() {
  local pid
  pid=$(cat "$work/$1.pid" 2>/dev/null) || return 0
  pid_start "$pid" >"$work/$1.start" || rm -f "$work/$1.start"
}
# Whether <name>.pid is still the demo's server: this checkout's binary, and
# the start time recorded for it (when one was)
ours() {
  local pid
  pid=$(cat "$work/$1.pid" 2>/dev/null) || return 1
  [ "$(readlink "/proc/$pid/exe" 2>/dev/null)" = "$root/server/termote" ] || return 1
  [ ! -f "$work/$1.start" ] || [ "$(pid_start "$pid")" = "$(cat "$work/$1.start")" ]
}

case $cmd in
  start)
    # Another demo on this port (another run) keeps its Herdr: this one
    # starts nothing, so its stop stops nothing
    if [ -e "$sock" ]; then
      echo "a demo already runs on port $port ($sock): stop it, or set PERF_DEMO_PORT" >&2
      exit 1
    fi
    # Saved first: a start that stops half way leaves the port its stop
    # has to reach
    echo "$port" >"$work/port"
    # What cli runs with: the user's PATH as this shell has it (Herdr), as
    # wsl.exe --exec gives only the distro's default
    printf '%s\n' "$PATH" >"$work/path"
    # Nothing else of this shell: the demo's panes would inherit its tokens.
    # The servers' start times are kept even when it fails
    st=0
    env -i PATH="$PATH" HOME="$HOME" LANG=C.UTF-8 TERMOTE_PORT="$port" DEMO_SAVED_CONFIG=1 DEMO_AGENTS="$extra_agents" \
      "$root/video/capture/demo-env.sh" start "$work" herdr || st=$?
    record serve
    record machine
    [ "$st" = 0 ] || exit "$st"
    for i in $(seq 1 "$jobs"); do
      prio=normal
      [ $((i % 3)) = 0 ] && prio=high
      "$0" cli "$work" agents job add --title "Demo job $i" --priority "$prio" >/dev/null
    done
    printf '{"agents":%d,"jobs":%d}\n' $((2 + extra_agents)) "$jobs" >"$work/counts.json"
    ;;
  serve)
    mode=${1:?$usage}
    # The demo's own server only: a PID the system reused is left alone
    if ours serve; then
      old=$(cat "$work/serve.pid")
      kill "$old"
      for _ in $(seq 1 50); do kill -0 "$old" 2>/dev/null || break; sleep 0.2; done
      if kill -0 "$old" 2>/dev/null; then
        echo "the demo server (pid $old) did not stop" >&2
        exit 1
      fi
    fi
    case $mode in
      app)
        [ -f "$config.web" ] && mv "$config.web" "$config"
        (demo_env && exec nohup "$root/server/termote" serve >>"$work/serve.log" 2>&1) &
        ;;
      web)
        # Without the saved config serve reads the environment
        [ -f "$config" ] && mv "$config" "$config.web"
        pass=$(cat "$work/pass")
        (
          demo_env
          export TERMOTE_BIND=127.0.0.1 TERMOTE_PORT="$port" TERMOTE_PASS="$pass" TERMOTE_MUX=herdr
          exec nohup "$root/server/termote" serve >>"$work/serve.log" 2>&1
        ) &
        ;;
      *)
        echo "$usage" >&2
        exit 2
        ;;
    esac
    echo $! >"$work/serve.pid"
    record serve
    for _ in $(seq 1 30); do
      if [ "$mode" = app ]; then
        curl -fsS --unix-socket "$work/state/termote/run/$port.desktop.sock" \
          http://termote.desktop/api/mux/health >/dev/null 2>&1 && exit 0
      else
        # The password through stdin, never in an argument another user can read
        printf 'user = "admin:%s"\n' "$pass" |
          curl -fsS -K - "http://127.0.0.1:$port/api/mux/health" >/dev/null 2>&1 && exit 0
      fi
      sleep 1
    done
    echo "the demo server did not start: see $work/serve.log" >&2
    exit 1
    ;;
  stop)
    # Only a demo this dir started: demo-env.sh writes mux just before it
    # starts Herdr on the port's socket
    if [ -f "$work/mux" ]; then
      # A PID that is no longer the demo's server (the system gave it again)
      # is not signalled: demo-env.sh kills what the pid files name
      for f in serve machine; do
        [ -f "$work/$f.pid" ] && ! ours "$f" && rm -f "$work/$f.pid"
      done
      # With the PATH start saved (where it found herdr), not this shell's:
      # a recovery shell without herdr would otherwise stop nothing
      demo_path=$PATH
      [ -f "$work/path" ] && demo_path=$(cat "$work/path")
      PATH="$demo_path" TERMOTE_PORT=$port "$root/video/capture/demo-env.sh" stop "$work" || true
    fi
    # Only a dir this script made: it holds the demo's port file
    if [ -f "$work/port" ]; then rm -rf "$work"; fi
    ;;
  cli)
    demo_env
    exec "$root/server/termote" "$@"
    ;;
  *)
    echo "$usage" >&2
    exit 2
    ;;
esac
