#!/usr/bin/env bash
# The fixed demo server the performance measurement runs against
# (docs/performance-measurement.md): video/capture/demo-env.sh on Herdr, with a
# fixed number of Claude Code agents and jobs, so that two runs compare.
# Linux (WSL on Windows) and macOS.
#
#   scripts/perf/demo-server.sh start <work-dir>            build the demo, start it
#   scripts/perf/demo-server.sh serve <work-dir> app|web    start its server again, for the app or a browser
#   scripts/perf/demo-server.sh stop <work-dir>             stop it, remove <work-dir>
#   scripts/perf/demo-server.sh cli <work-dir> [args...]    run server/termote against it
#
# For the desktop app (app, as start leaves it) the server runs from a saved
# config, as `termote start` leaves one, which `termote desktop-link` needs:
# with no TCP port (--web=false), only the CLI and desktop sockets in a dir of
# this user's own, so no sign-in (a saved password is an argon2id hash only
# `start` writes) opens nothing to another local user. For a browser (web) it
# runs from the environment instead, on 127.0.0.1 with the password in
# <work-dir>/pass: every user of the machine reaches a port on the loopback
# (through WSL 2's, every Windows user).
#
# cli is what the desktop app runs as its Termote (on Windows through a .cmd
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

# start takes a new directory only: stop removes the dir its start made
if [ "$cmd" = start ] && ! mkdir "$work" 2>/dev/null; then
  echo "$work already exists: start takes a directory it creates" >&2
  exit 1
fi
[ -d "$work" ] || { [ "$cmd" = stop ] && exit 0; echo "no demo in $work" >&2; exit 1; }
work=$(cd "$work" && pwd)
# A demo's port is the one its start saved: stop, serve and cli reach that
# demo's Herdr whatever PERF_DEMO_PORT says now
if [ "$cmd" != start ] && [ -f "$work/port" ]; then port=$(cat "$work/port"); fi
sock="/tmp/termote-demo-$(id -u)-$port.sock"
config="$work/xdg/termote/config"
# The demo's environment in this shell, and nothing of the caller's (no
# TERMOTE_*): exported, so no value (the password) is ever an argument
# The values are read before anything is unset (a caller that exported
# work or sock would otherwise lose them); a variable bash cannot unset
# (SHELLOPTS) is no longer exported. PERF_RUN, the measurement's run id,
# goes through, so it can tell its own desktop-link from another run's
demo_env() {
  local path=$(cat "$work/path") w=$work s=$sock run=${PERF_RUN:-} v
  for v in $(compgen -e); do unset "$v" 2>/dev/null || export -n "$v" 2>/dev/null || true; done
  export PATH="$path" HOME="$w" SHELL=/bin/bash LANG=C.UTF-8 \
    XDG_CONFIG_HOME="$w/xdg" XDG_CACHE_HOME="$w/cache" XDG_STATE_HOME="$w/state" \
    XDG_DATA_HOME="$w/data" XDG_RUNTIME_DIR="$w/run" HERDR_SOCKET_PATH="$s"
  if [[ $run =~ ^[0-9a-f]{8}$ ]]; then export PERF_RUN="$run"; fi
}

mac=
[ "$(uname -s)" = Darwin ] && mac=1
# A server's start time (/proc/<pid>/stat, field 22; ps' on macOS), which a
# PID the system gives again does not keep
pid_start() {
  local stat
  if [ -n "$mac" ]; then
    stat=$(LC_ALL=C TZ=UTC ps -o lstart= -p "$1") && [ -n "$stat" ] || return 1
    printf '%s\n' "$stat"
    return
  fi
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
# The path of a process's program
pid_exe() {
  if [ -n "$mac" ]; then ps -o comm= -p "$1"; else readlink "/proc/$1/exe" 2>/dev/null; fi
}
# Whether <name>.pid is still the demo's server: this checkout's binary, and
# the start time recorded for it (when one was)
ours() {
  local pid exe
  pid=$(cat "$work/$1.pid" 2>/dev/null) || return 1
  # A rebuild replaces the binary under a running server: its exe then
  # reads "<path> (deleted)", and the start time still tells it apart
  exe=$(pid_exe "$pid") || return 1
  [ "${exe% (deleted)}" = "$root/server/termote" ] || return 1
  [ ! -f "$work/$1.start" ] || [ "$(pid_start "$pid")" = "$(cat "$work/$1.start")" ]
}
# Whether <pid> holds the TCP listener on <port> (/proc/net/tcp*, state
# 0A), so nothing is sent to another program that took the port
listens_tcp() {
  local pid=$1 hex inodes fd
  if [ -n "$mac" ]; then
    lsof -nP -a -p "$pid" -iTCP:"$2" -sTCP:LISTEN -t >/dev/null 2>&1
    return
  fi
  hex=$(printf ':%04X' "$2")
  inodes=$(awk -v p="$hex" '$4 == "0A" && substr($2, length($2) - 4) == p { print $10 }' /proc/net/tcp /proc/net/tcp6 2>/dev/null)
  [ -n "$inodes" ] || return 1
  for fd in /proc/"$pid"/fd/*; do
    case " $(echo $inodes) " in *" $(readlink "$fd" 2>/dev/null | sed -n 's/^socket:\[\([0-9]*\)\]$/\1/p') "*) return 0 ;; esac
  done
  return 1
}
# The process listening on the demo's Herdr socket (/proc/net/unix: a
# listening socket's flags are 00010000), by the inode one of its fds holds;
# on macOS the one lsof finds holding the socket's path
sock_owner() {
  local inode hit
  if [ -n "$mac" ]; then
    hit=$(lsof -nP -t "$sock" 2>/dev/null | head -1 || true)
    [ -n "$hit" ] || return 1
    echo "$hit"
    return
  fi
  inode=$(awk -v p="$sock" '$NF == p && $4 == "00010000" { print $7; exit }' /proc/net/unix)
  [ -n "$inode" ] || return 1
  # Another user's /proc is unreadable: find then fails, which pipefail
  # would take for the answer
  hit=$(find /proc/[0-9]*/fd -lname "socket:\[$inode\]" -print -quit 2>/dev/null || true)
  [ -n "$hit" ] || return 1
  hit=${hit#/proc/}
  echo "${hit%%/*}"
}
# Whether something still listens on the demo's Herdr socket
sock_alive() {
  [ -S "$sock" ] && python3 -c 'import socket, sys
s = socket.socket(socket.AF_UNIX)
s.settimeout(2)
s.connect(sys.argv[1])' "$sock" 2>/dev/null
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
    # From here what start made is its own: a start that fails stops it
    # again (a caller such as measure.mjs may also stop it: the second stop
    # finds no dir)
    trap '"$0" stop "$work" >/dev/null 2>&1 || true' EXIT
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
    # The Herdr this demo started, by PID and start time: after it is gone
    # another run may take the same socket path, and a late stop of this
    # dir must not stop that one
    if herdr_pid=$(sock_owner) && [ -n "$herdr_pid" ]; then
      echo "$herdr_pid" >"$work/herdr.pid"
      record herdr
    fi
    [ "$st" = 0 ] || exit "$st"
    for i in $(seq 1 "$jobs"); do
      prio=normal
      [ $((i % 3)) = 0 ] && prio=high
      "$0" cli "$work" agents job add --title "Demo job $i" --priority "$prio" >/dev/null
    done
    printf '{"agents":%d,"jobs":%d}\n' $((2 + extra_agents)) "$jobs" >"$work/counts.json"
    trap - EXIT
    ;;
  serve)
    mode=${1:?$usage}
    # Checked before the running server is stopped
    case $mode in app | web) ;; *)
      echo "$usage" >&2
      exit 2
      ;;
    esac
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
    esac
    echo $! >"$work/serve.pid"
    record serve
    new=$!
    # Each probe bounded (a listener that accepts and never answers), and
    # never through a proxy the caller's environment names
    for _ in $(seq 1 30); do
      if [ "$mode" = app ]; then
        curl -fsS --noproxy '*' --max-time 5 --unix-socket "$work/state/termote/run/$port.desktop.sock" \
          http://termote.desktop/api/mux/health >/dev/null 2>&1 && exit 0
      elif listens_tcp "$new" "$port"; then
        # Only to the port this server holds: another program on it never
        # gets the password, which goes through stdin, never in an argument
        printf 'user = "admin:%s"\n' "$pass" |
          curl -fsS --noproxy '*' --max-time 5 -K - "http://127.0.0.1:$port/api/mux/health" >/dev/null 2>&1 && exit 0
      fi
      kill -0 "$new" 2>/dev/null || break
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
      # Kept to check the stop, and to put back for another try:
      # demo-env.sh removes the records whether or not it stopped them
      # The socket's Herdr is this demo's when it is the one start recorded
      # (or start recorded none: a dir from before it did); another one is
      # left running
      keep_mux=
      if [ -f "$work/herdr.start" ] && sock_alive && [ "$(sock_owner)" != "$(cat "$work/herdr.pid")" -o "$(pid_start "$(cat "$work/herdr.pid")")" != "$(cat "$work/herdr.start")" ]; then
        keep_mux=1
      fi
      saved=$(mktemp -d)
      cp -p "$work"/{serve,machine}.{pid,start} "$work/mux" "$saved"/ 2>/dev/null || true
      # With the PATH start saved (where it found herdr), not this shell's:
      # a recovery shell without herdr would otherwise stop nothing
      demo_path=$PATH
      [ -f "$work/path" ] && demo_path=$(cat "$work/path")
      PATH="$demo_path" TERMOTE_PORT=$port DEMO_KEEP_MUX=$keep_mux "$root/video/capture/demo-env.sh" stop "$work" || true
      # Stopped: its servers gone and its Herdr socket answering no more
      # (a file left with nothing behind it is removed)
      left=
      for _ in $(seq 1 20); do
        left=
        for f in serve machine; do
          [ -f "$saved/$f.pid" ] && cp -p "$saved/$f".* "$work"/ 2>/dev/null && ours "$f" && left="$left $f"
          rm -f "$work/$f.pid" "$work/$f.start"
        done
        [ -z "$keep_mux" ] && sock_alive && left="$left herdr"
        [ -z "$left" ] && break
        sleep 0.5
      done
      if [ -n "$left" ]; then
        cp -p "$saved"/* "$work"/ 2>/dev/null || true
        rm -rf "$saved"
        echo "the demo in $work did not stop ($left ): kept for another stop" >&2
        exit 1
      fi
      rm -rf "$saved"
      [ -z "$keep_mux" ] && [ -S "$sock" ] && rm -f "$sock"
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
