#!/bin/bash
# Desktop spike on a macOS runner: isolated servers (this one and a "machine"),
# the app as an unsigned .app (ad-hoc signed) with a bundle id, its self test,
# the PWA smoke and the Go benchmarks. Results go to $OUT.
set -euo pipefail
WT=$(cd "$(dirname "$0")/../.." && pwd)
R=/tmp/sdk
OUT=${OUT:-$RUNNER_TEMP/spike-out}
mkdir -p $R $OUT/shots
# Screenshots every 10 s while the app runs (macOS has no headless WebKit)
( while true; do screencapture -x "$OUT/shots/$(date +%H%M%S).png" 2>/dev/null || true; sleep 10; done ) &
SHOTS=$!
trap 'kill $SHOTS 2>/dev/null || true' EXIT

cd $WT/pwa && pnpm exec vite build --outDir $R/web --emptyOutDir > $OUT/vite.log 2>&1
cd $WT/server && go build -o $R/termote .
cd $WT/desktop && go build -o $R/termote-spike-desktop .

envset() { export HOME=$1/h XDG_CONFIG_HOME=$1/c XDG_STATE_HOME=$1/s XDG_DATA_HOME=$1/d XDG_CACHE_HOME=$1/k SHELL=/bin/bash; }
M=$R/m; mkdir -p $M/{h,c,s,d,k} $R/{h,c,s,d,k}
( envset $M; export TMUX_SOCKET=$R/tmux-m.sock TMUX_SESSION=box
  $R/termote desktop-spike-config --port 7796 --password "$(openssl rand -hex 16)" >/dev/null
  tmux -S $TMUX_SOCKET new-session -d -s box -x 120 -y 40 -c $M/h
  nohup $R/termote serve > $OUT/serve-m.log 2>&1 & )
( envset $R; export TMUX_SOCKET=$R/tmux.sock TMUX_SESSION=spike
  mkdir -p $HOME/work
  head -c 37000000 /dev/urandom | base64 > $HOME/work/big50.txt
  head -c 104857600 /dev/urandom > $HOME/work/big100.bin
  printf '# notes\n' > $HOME/work/README.md
  $R/termote desktop-spike-config --port 7795 --password "$(openssl rand -hex 16)" >/dev/null
  tmux -S $TMUX_SOCKET new-session -d -s spike -x 120 -y 40 -c $HOME/work -n bulk 'bash --norc'
  tmux -S $TMUX_SOCKET new-window -t spike: -n lat -c $HOME/work cat
  mkdir -p $R/claude
  tmux -S $TMUX_SOCKET new-window -t spike: -n fake-claude-spike -c $HOME/work env CLAUDE_CONFIG_DIR=$R/claude bash $WT/tests/fixtures/fake-claude.sh
  tmux -S $TMUX_SOCKET select-window -t spike:bulk
  SPIKE_MACHINE_BRIDGE="Remote box=7796@$M/s/termote/run" nohup $R/termote serve > $OUT/serve.log 2>&1 & )
sleep 4
code() { ( envset $R; export TMUX_SOCKET=$R/tmux.sock TMUX_SESSION=spike; $R/termote pair --role full --name "$1" --expires never 2>&1 | sed -n 's/.*Code: \([A-Z0-9-]*\).*/\1/p' ); }

# The .app: a bundle id is what macOS notifications require
APP="$R/Termote Spike.app"
mkdir -p "$APP/Contents/MacOS"
cp $R/termote-spike-desktop "$APP/Contents/MacOS/termote-spike-desktop"
cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>app.ohnice.termote.spike</string>
<key>CFBundleName</key><string>Termote Spike</string>
<key>CFBundleExecutable</key><string>termote-spike-desktop</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>0.0.1</string>
<key>LSMinimumSystemVersion</key><string>12.0</string>
<key>NSHighResolutionCapable</key><true/>
</dict></plist>
PLIST
codesign --force --deep -s - "$APP"

LINK="cmd:$R/termote desktop-spike-link --socket-dir $R/s/termote/run --port 7795"
run_app() { # $1 name, $2 policy, $3 smoke
  SPIKE_LINK="$LINK" SPIKE_PWA_DIR=$R/web SPIKE_REPORT=$OUT/$1.json SPIKE_LOGFILE=$OUT/$1.log \
    SPIKE_PAIR_CODE=$(code Desktop) SPIKE_MACHINE=0d7929b76319cec3 SPIKE_LABEL=$1 SPIKE_POLICY=$2 SPIKE_SMOKE=$3 \
    gtimeout 900 "$APP/Contents/MacOS/termote-spike-desktop" || echo "$1 exit $?"
}
run_app macos-strict strict 0
run_app macos-token token 1
bench() { SPIKE_LINK="$1" SPIKE_PAIR_CODE=$(code bench) SPIKE_LABEL=$2 SPIKE_REPORT=$OUT/$2.json $R/termote-spike-desktop bench "${@:3}" > /dev/null; }
bench "$LINK" bench-macos-stdio-http http
bench "unix:$R/s/termote/run/7795.desktop.sock" bench-macos-unix-http http
bench "$LINK" bench-macos-stdio-echo echo lat
k=$((RANDOM % 800 + 100))
bench "$LINK" bench-macos-stdio-bulk bulk bulk "clear; cat ~/work/big50.txt; echo SPIKE_\$(($k+1))_END" "SPIKE_$((k+1))_END"
sw_vers > $OUT/sw_vers.txt
