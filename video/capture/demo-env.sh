#!/usr/bin/env bash
# Starts a throwaway Termote with demo content, for the intro video's captures
# (pwa/e2e/capture-video.spec.ts). Linux; on macOS only what the performance
# measurement starts (DEMO_SAVED_CONFIG=1 on Herdr).
#
#   video/capture/demo-env.sh start <work-dir> [herdr|tmux]   build the demo, start the server
#   video/capture/demo-env.sh stop <work-dir>                  stop it and its Herdr or tmux
#
# Everything lives under <work-dir>, which shows on screen (use /tmp/dev): a
# git repo `acme-api` with uncommitted changes, a Claude Code config dir
# holding a finished conversation, and a copy of tests/fixtures/fake-claude.sh
# whose recorded screens name that repo. Under Herdr the stand-in reports its
# state and session id to Herdr (`pane report-agent`), which is what gives the
# pane its Chat view there.
# The server runs from server/termote (`make build`) with its own HOME, XDG
# dirs, Herdr or tmux socket and port (TERMOTE_PORT, default 7686 for Herdr,
# 7685 for tmux), never the user's. The password is written to
# <work-dir>/pass for the spec (TERMOTE_PASS).
#
# The performance measurement (scripts/perf/demo-server.sh) sets two more:
#   DEMO_SAVED_CONFIG=1  the server runs from a saved config, as `termote start`
#                        leaves one, so the desktop app's `termote desktop-link`
#                        reaches it: no TCP port (--web=false), only the CLI and
#                        desktop sockets in a dir of this user's own, so that no
#                        sign-in (a saved password is an argon2id hash only
#                        `start` writes) opens nothing to another local user;
#                        and no second machine (serve reads its bridge from the
#                        environment only without a saved config)
#   DEMO_AGENTS=<n>      n more Claude Code workspaces (svc-1 ... svc-n, Herdr
#                        only), each the stand-in on a session of its own that
#                        starts with the demo's conversation
#   DEMO_KEEP_MUX=1      stop leaves the Herdr or tmux on the port's socket
#                        alone (its caller found another demo's there)
set -euo pipefail

usage="usage: demo-env.sh start <work-dir> [herdr|tmux] | stop <work-dir>"
cmd=${1:?$usage}
work=$(mkdir -p "${2:?$usage}" && cd "$2" && pwd)
root=$(cd "$(dirname "$0")/../.." && pwd)
mux=${3:-$(cat "$work/mux" 2>/dev/null || echo herdr)}
case $mux in
  herdr) port=${TERMOTE_PORT:-7686} ;;
  tmux) port=${TERMOTE_PORT:-7685} ;;
  *) echo "$usage" >&2; exit 2 ;;
esac
# A socket path must fit in 108 bytes, which a work dir may not leave room for
sock="/tmp/termote-demo-$(id -u)-$port.sock"
h() { HERDR_SOCKET_PATH="$sock" herdr "$@"; }
# The second machine (Machines in the sidebar): another Termote on this
# computer, whose bridge socket the demo's server joins as SSH would
mport=$((port + 10))
machine="$work/machine"

if [ "$cmd" = stop ]; then
  for pid in serve machine; do
    [ -f "$work/$pid.pid" ] && kill "$(cat "$work/$pid.pid")" 2>/dev/null || true
  done
  tmux -S "$machine/tmux/tmux-$(id -u)/default" kill-server 2>/dev/null || true
  if [ "${DEMO_KEEP_MUX:-}" = 1 ]; then
    :
  elif [ "$mux" = herdr ]; then
    h server stop >/dev/null 2>&1 || true
  else
    tmux -S "$sock" kill-server 2>/dev/null || true
  fi
  rm -f "$work/serve.pid" "$work/machine.pid" "$work/mux" "$sock.agent"
  exit 0
fi
[ "$cmd" = start ] || { echo "unknown command: $cmd" >&2; exit 2; }
[ -x "$root/server/termote" ] || { echo "run make build first" >&2; exit 1; }
if [ -f "$work/serve.pid" ] && kill -0 "$(cat "$work/serve.pid")" 2>/dev/null; then
  echo "already running (pid $(cat "$work/serve.pid"))" >&2
  exit 1
fi

# The work dir is the shell's HOME, so the prompt reads ~/acme-api; the
# Files and Changes views show the repo's absolute path, so keep it short
# (/tmp/dev gives /tmp/dev/acme-api).
home="$work"
repo="$home/acme-api"
# .herdr/worktrees: the worktree a capture made (Herdr puts them there)
rm -rf "$repo" "$home/web" "$home/mobile" "$home/.claude" "$home/.herdr/worktrees" "$work/kit" "$work/opencode"
mkdir -p "$work/bin"

# A prompt that names no real user or host
cat >"$home/.bashrc" <<'EOF'
PS1='\[\e[32m\]dev@laptop\[\e[0m\]:\[\e[34m\]\w\[\e[0m\]$ '
EOF
# tmux starts login shells, which read this instead
echo '. ~/.bashrc' >"$home/.bash_profile"

# --- The repo: a small Go API, committed, then the agent's edits on top ---
mkdir -p "$repo/auth" "$repo/.claude/commands"
cd "$repo"
cat >go.mod <<'EOF'
module acme-api

go 1.26
EOF
cat >main.go <<'EOF'
package main

import (
	"log"
	"net/http"

	"acme-api/auth"
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /login", auth.Login)
	log.Println("listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}
EOF
cat >auth/login.go <<'EOF'
package auth

import (
	"encoding/json"
	"net/http"
)

type credentials struct {
	User     string `json:"user"`
	Password string `json:"password"`
}

// Login checks a user's password and starts a session.
func Login(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if !checkPassword(c.User, c.Password) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	startSession(w, c.User)
}

func checkPassword(user, password string) bool { return user == "demo" && password == "demo" }

func startSession(w http.ResponseWriter, user string) {
	http.SetCookie(w, &http.Cookie{Name: "session", Value: user, HttpOnly: true})
}
EOF
cat >auth/login_test.go <<'EOF'
package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLoginRejectsWrongPassword(t *testing.T) {
	r := httptest.NewRequest("POST", "/login", strings.NewReader(`{"user":"demo","password":"x"}`))
	w := httptest.NewRecorder()
	Login(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("got %d", w.Code)
	}
}
EOF
cat >README.md <<'EOF'
# acme-api

A small HTTP API: sign-in, sessions and rate limiting.

## How a sign-in flows

```mermaid
flowchart TD
    C[Client] -->|POST /login| L{Rate limit}
    L -->|over 5/min| R[429 Too Many Requests]
    L -->|ok| P[Check password]
    P -->|wrong| U[401]
    P -->|right| S[Start session]
```

## Run

```sh
go run .
go test ./...
```
EOF
cat >.claude/commands/review.md <<'EOF'
---
description: Review the uncommitted changes
---
Review the diff.
EOF
cat >.claude/commands/ship.md <<'EOF'
---
description: Run the tests, commit and open a pull request
---
Ship it.
EOF
# Make targets beside the Go tasks of go.mod, for the Tasks view
printf 'run:\n\tgo run .\n\nlint:\n\tgo vet ./...\n\nmigrate:\n\t@echo "migrations: up to date"\n' >Makefile
git init -q -b main
# Two authors, so the file viewer's blame has more than one name
commit() {
  GIT_AUTHOR_DATE="$3" GIT_COMMITTER_DATE="$3" \
    git -c user.name="$1" -c user.email="$2" commit -qm "$4"
}
git add -A
# Days ago (python3: date -d is GNU's only)
ago() { python3 -c 'import sys, time
print(time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(time.time() - int(sys.argv[1]) * 86400)))' "$1"; }
commit Dev dev@example.com "$(ago 21)" "feat: sign-in endpoint"
perl -pi -e 's|"bad request"|"invalid JSON body"|' auth/login.go
git add -A
commit "Alex Kim" alex@example.com "$(ago 5)" "fix(auth): say what was wrong with a bad sign-in request"

# The agent's edits, left uncommitted for the Changes view
cat >auth/ratelimit.go <<'EOF'
package auth

import (
	"sync"
	"time"
)

// limiter allows max attempts per window for each client address.
type limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string][]time.Time
}

func newLimiter(max int, window time.Duration) *limiter {
	return &limiter{max: max, window: window, hits: map[string][]time.Time{}}
}

// allow records an attempt from addr and reports whether it is within the limit.
func (l *limiter) allow(addr string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	kept := l.hits[addr][:0]
	for _, t := range l.hits[addr] {
		if now.Sub(t) < l.window {
			kept = append(kept, t)
		}
	}
	if len(kept) >= l.max {
		l.hits[addr] = kept
		return false
	}
	l.hits[addr] = append(kept, now)
	return true
}
EOF
perl -0pi -e 's|"net/http"\n\)|"net"\n\t"net/http"\n\t"time"\n)\n\n// Five attempts a minute per client address.\nvar attempts = newLimiter(5, time.Minute)|; s|func Login\(w http.ResponseWriter, r \*http.Request\) \{\n|func Login(w http.ResponseWriter, r *http.Request) {\n\taddr, _, _ := net.SplitHostPort(r.RemoteAddr)\n\tif !attempts.allow(addr) {\n\t\thttp.Error(w, "too many attempts", http.StatusTooManyRequests)\n\t\treturn\n\t}\n|' auth/login.go
cat >>auth/login_test.go <<'EOF'

func TestLoginLimitsAttempts(t *testing.T) {
	attempts = newLimiter(5, time.Minute)
	for i := 0; i < 6; i++ {
		r := httptest.NewRequest("POST", "/login", strings.NewReader(`{"user":"demo","password":"x"}`))
		w := httptest.NewRecorder()
		Login(w, r)
		if i == 5 && w.Code != http.StatusTooManyRequests {
			t.Fatalf("6th attempt: got %d", w.Code)
		}
	}
}
EOF
perl -0pi -e 's|"testing"\n|"testing"\n\t"time"\n|' auth/login_test.go
gofmt -w auth 2>/dev/null || true

# --- Claude Code: a finished conversation about those edits ---
# The server user's config dir: where Termote looks for a session Herdr names
claude="$home/.claude"
sid=6f1c2a4e-8b3d-4c5e-9f70-1a2b3c4d5e6f
project="$claude/projects/$(printf '%s' "$repo" | tr -c 'A-Za-z0-9' '-')"
mkdir -p "$project" "$claude/sessions"
python3 - "$project/$sid.jsonl" "$repo" <<'EOF'
import json, sys, time
path, repo = sys.argv[1], sys.argv[2]
# Minutes ago, so the tokens count as today's
start = time.time() - 20 * 60
login = open(f"{repo}/auth/login.go").read()
lines, n = [], 0
# Each reply carries its model and usage, as Claude Code writes them: the
# session's tokens and estimated cost in the Chat view and the history
usage = {"input_tokens": 2400, "cache_read_input_tokens": 41000,
    "cache_creation_input_tokens": 6200,
    "cache_creation": {"ephemeral_5m_input_tokens": 6200, "ephemeral_1h_input_tokens": 0},
    "output_tokens": 900}
def entry(role, content):
    global n
    n += 1
    message = {"role": role, "content": content}
    if role == "assistant":
        message.update(id=f"msg_demo_{n:04d}", model="claude-sonnet-5-5", usage=usage)
    lines.append(json.dumps({"type": role, "uuid": f"demo-seed-{n:04d}",
        "timestamp": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(start + 20 * n)),
        "cwd": repo, "message": message}))
entry("user", "Add rate limiting to the login endpoint: 5 tries a minute per IP")
entry("assistant", [{"type": "text", "text": "I'll read the login handler first."},
    {"type": "tool_use", "id": "t1", "name": "Read", "input": {"file_path": f"{repo}/auth/login.go"}}])
entry("user", [{"type": "tool_result", "tool_use_id": "t1", "content": "33 lines"}])
entry("assistant", [{"type": "text", "text": "Adding a small per-address limiter and checking it before the password."},
    {"type": "tool_use", "id": "t2", "name": "Write", "input": {"file_path": f"{repo}/auth/ratelimit.go",
        "content": open(f"{repo}/auth/ratelimit.go").read()}}])
entry("user", [{"type": "tool_result", "tool_use_id": "t2", "content": "File created"}])
entry("assistant", [{"type": "tool_use", "id": "t3", "name": "Edit", "input": {"file_path": f"{repo}/auth/login.go",
    "old_string": "func Login(w http.ResponseWriter, r *http.Request) {\n\tvar c credentials",
    "new_string": "func Login(w http.ResponseWriter, r *http.Request) {\n\taddr, _, _ := net.SplitHostPort(r.RemoteAddr)\n\tif !attempts.allow(addr) {\n\t\thttp.Error(w, \"too many attempts\", http.StatusTooManyRequests)\n\t\treturn\n\t}\n\tvar c credentials"}}])
entry("user", [{"type": "tool_result", "tool_use_id": "t3", "content": "File updated"}])
entry("assistant", [{"type": "text", "text": "Login is now **rate limited**:\n\n- 5 attempts a minute per client address (`auth/ratelimit.go`)\n- the 6th gets `429 Too Many Requests`\n- a test covers it in `auth/login_test.go`\n\nWant me to run the tests?"}])
open(path, "w").write("\n".join(lines) + "\n")
EOF
# Two earlier sessions in the repo, for the pane's session history: each a
# finished exchange, two and four days back (within the week's tokens)
python3 - "$project" "$repo" <<'EOF'
import json, os, sys, time
project, repo = sys.argv[1], sys.argv[2]
past = [
    ("2b7d0e91-4f3a-4c1e-8d52-7a9e0c1b2d3f", 2,
     "Add a /health endpoint that reports the build version",
     "Added `GET /health`: it answers `200` with the build version and uptime."),
    ("9c4e1a07-6b2d-4f8e-a315-0d7c9b8e6f1a", 4,
     "The login test is flaky on CI, find out why",
     "The test shared the limiter between runs. It now gets its own, and passes 50 runs in a row."),
]
for i, (sid, days, ask, answer) in enumerate(past):
    t = time.time() - days * 86400 - 3 * 3600
    ts = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(t))
    rows = [
        {"type": "user", "uuid": f"demo-past-{i}-1", "timestamp": ts, "cwd": repo,
         "message": {"role": "user", "content": ask}},
        {"type": "assistant", "uuid": f"demo-past-{i}-2", "timestamp": ts, "cwd": repo,
         "message": {"role": "assistant", "id": f"msg_demo_past_{i}", "model": "claude-sonnet-5-5",
             "content": [{"type": "text", "text": answer}],
             "usage": {"input_tokens": 1800 + 700 * i, "cache_read_input_tokens": 22000 + 9000 * i,
                 "cache_creation_input_tokens": 3000, "output_tokens": 600 + 200 * i}}},
    ]
    f = os.path.join(project, sid + ".jsonl")
    open(f, "w").write("".join(json.dumps(r) + "\n" for r in rows))
    os.utime(f, (t, t))
EOF

# --- The stand-in, its screens rewritten to name the demo repo ---
kit="$work/kit"
mkdir -p "$kit/tests/fixtures" "$kit/server/testdata/claude"
cp "$root/tests/fixtures/fake-claude.sh" "$kit/tests/fixtures/"
cp -R "$root/server/testdata/claude/screens" "$kit/server/testdata/claude/"
perl -Mutf8 -CSD -pi -e '
  s{/…/00000000-0000-4000-8000-000000000000/scratchpad/lab}{~/acme-api}g;
  s{/tmp/lab}{~/acme-api}g;
  s{^.*Your login expires in 2 days.*$}{}g;
  s{Run this exact shell command with the Bash tool: touch scratch-one\.txt}{Run the auth tests}g;
  s{Creating a file named scratch-one\.txt}{Running the auth tests}g;
  s{Create a file named scratch-one\.txt}{Run the tests of the auth package}g;
  s{touch scratch-one\.txt}{go test ./auth/...}g;
  s{Đã tạo file .*scratch-one\.txt.*\.}{All auth tests pass.}g;
  s{Viết một bài thơ 30 dòng về mùa thu, không dùng công cụ nào\.}{Yes, run the auth tests}g;
' "$kit/server/testdata/claude/screens/"*.txt
# Option 2 of the permission dialog, two rows in the recording
perl -0pi -e 's{Yes, and always allow access to.*?from this project}{Yes, and don\x27t ask again for \e[1mgo test\e[0m in this project}s' \
  "$kit/server/testdata/claude/screens/2.1.286-permission-bash.txt"
# The tests turn works a few seconds under the recorded working line before it
# asks, so the Chat view's working line can be taken
perl -pi -e '
  s{\*permission\*\)}{*tests*)\n      printf "\\e[H\\e[2J\\e[3J"\n      dialog 2.1.312-working-thinking.txt\n      sleep 8};
  s{touch scratch-one\.txt}{go test ./auth/...}g;
  s{Create a file named scratch-one\.txt}{Run the tests of the auth package}g;
  s{Created scratch-one\.txt\.}{ok  acme-api/auth  0.41s: both tests pass.}g;
' "$kit/tests/fixtures/fake-claude.sh"
# Under Herdr, each status also goes to Herdr: the state from a source of its
# own (Herdr takes the lifecycle of a known agent only from such a source or
# from detecting the real process), the session id as Claude Code's Herdr hook
# reports it (herdr:claude). FAKE_HERDR_STATE pins the state reported, for a
# pane that stays busy.
perl -0pi -e 's{(  mv "\$f.tmp" "\$f"\n)\}}{$1  if [ -n "\$\{HERDR_PANE_ID:-\}" ]; then
    local st=idle
    case \$1 in busy) st=working ;; waiting) st=blocked ;; esac
    st=\$\{FAKE_HERDR_STATE:-\$st\}
    herdr pane report-agent --source termote-demo --seq "\$(date +%s%N)" --agent claude \\
      --state "\$st" "\$HERDR_PANE_ID" >/dev/null 2>&1 || true
    herdr pane report-agent-session --source herdr:claude --seq "\$(date +%s%N)" --agent claude \\
      --agent-session-id "\$sid" "\$HERDR_PANE_ID" >/dev/null 2>&1 || true
  fi
\}}' "$kit/tests/fixtures/fake-claude.sh"

# A dev server log for a second tab
cat >"$work/bin/api-log.sh" <<'EOF'
#!/usr/bin/env bash
# The terminal title names the pane in Termote's pane strip
printf '\e]0;api\a\e[2m$ go run .\e[0m\n2026/10/11 09:00:01 listening on :8080\n'
paths=("POST /login 200" "GET /me 200" "POST /login 401" "POST /login 429" "GET /health 200")
i=0
while :; do
  p=${paths[$((i % ${#paths[@]}))]}
  printf '2026/10/11 09:%02d:%02d %s %dms\n' $((i / 60 % 60)) $((i % 60)) "$p" $((3 + i % 17))
  i=$((i + 1))
  sleep 1
done
EOF
chmod +x "$work/bin/api-log.sh"

# --- The server ---
pass=$(openssl rand -hex 12)
printf '%s\n' "$pass" >"$work/pass"
chmod 600 "$work/pass"
# A clean start: go test would answer (cached), Herdr would restore the last
# run's workspaces next to the new ones
rm -rf "$work/cache" "$work/state" "$work/xdg" "$work/data" "$work/run"
mkdir -p "$work/xdg" "$work/cache/go-tmp" "$work/state" "$work/data"
mkdir -m 700 "$work/run"
echo "$mux" >"$work/mux"
# Run from inside your own Herdr or tmux, their variables would point the
# demo's server and panes at them; SSH_AUTH_SOCK would hand the demo's panes
# your SSH agent (Herdr links <socket>.agent to it)
unset HERDR_ENV HERDR_SOCKET_PATH HERDR_PANE_ID HERDR_TAB_ID HERDR_WORKSPACE_ID TMUX TMUX_PANE CLAUDE_CONFIG_DIR SSH_AUTH_SOCK
# GOTMPDIR: a go test cut short by the demo's stop leaves its files in here,
# which goes with the demo, not in /tmp
demo_env=(HOME="$home" SHELL=/bin/bash GOTMPDIR="$work/cache/go-tmp"
  XDG_CONFIG_HOME="$work/xdg" XDG_CACHE_HOME="$work/cache" XDG_STATE_HOME="$work/state"
  XDG_DATA_HOME="$work/data" XDG_RUNTIME_DIR="$work/run")
if [ "$mux" = herdr ]; then
  env "${demo_env[@]}" HERDR_SOCKET_PATH="$sock" nohup herdr server >"$work/herdr.log" 2>&1 &
  for _ in $(seq 1 30); do h api snapshot >/dev/null 2>&1 && break; sleep 0.5; done
  h api snapshot >/dev/null
  mux_env=(TERMOTE_MUX=herdr HERDR_SOCKET_PATH="$sock")
else
  mux_env=(TMUX_SOCKET="$sock" TMUX_SESSION=acme-api)
fi

# The second machine: a native Termote on tmux with a saved config (which
# opens its bridge socket), its own HOME, XDG dirs and tmux, no sign-in of
# its own (it is reached only through the demo's server), a model training
# run and a nightly backup in its sessions
rm -rf "$machine"
if [ -z "${DEMO_SAVED_CONFIG:-}" ]; then
mkdir -p "$machine/home" "$machine/config/termote" "$machine/state" "$machine/cache" "$machine/data"
mkdir -m 700 "$machine/tmux"
cat >"$machine/home/.bashrc" <<'EOF'
PS1='\[\e[32m\]dev@build-server\[\e[0m\]:\[\e[34m\]\w\[\e[0m\]$ '
EOF
echo '. ~/.bashrc' >"$machine/home/.bash_profile"
# No status line: it shows the host name
echo 'set -g status off' >"$machine/home/.tmux.conf"
printf 'TERMOTE_PORT="%s"\nTERMOTE_NO_AUTH="true"\nTERMOTE_MUX="tmux"\nTERMOTE_BIND="127.0.0.1"\n' "$mport" \
  >"$machine/config/termote/config"
chmod 600 "$machine/config/termote/config"
machine_env=(HOME="$machine/home" SHELL=/bin/bash TMUX_TMPDIR="$machine/tmux"
  XDG_CONFIG_HOME="$machine/config" XDG_CACHE_HOME="$machine/cache"
  XDG_STATE_HOME="$machine/state" XDG_DATA_HOME="$machine/data")
mt() { env "${machine_env[@]}" tmux "$@"; }
# main is the session Termote opens first there
mt new-session -d -s main -n train -c "$machine/home"
mt send-keys -t '=main:=0' "clear && printf 'epoch 14/20  loss 0.412  acc 0.887  eta 38m\n'" Enter
mt new-session -d -s backup -n nightly -c "$machine/home"
mt send-keys -t '=backup:=0' "clear && printf 'backup: 128 GB to s3, done in 11m\n'" Enter
env "${machine_env[@]}" nohup "$root/server/termote" serve >"$machine/serve.log" 2>&1 &
echo $! >"$work/machine.pid"
bridge="$machine/state/termote/run"
for _ in $(seq 1 30); do [ -S "$bridge/$mport.bridge.sock" ] && break; sleep 0.5; done
[ -S "$bridge/$mport.bridge.sock" ] || { cat "$machine/serve.log" >&2; exit 1; }
fi

if [ -n "${DEMO_SAVED_CONFIG:-}" ]; then
  # Sockets only, no sign-in; serve then ignores every TERMOTE_* variable,
  # so none is passed. The Herdr or tmux socket still comes from the
  # environment.
  mkdir -p "$work/xdg/termote"
  printf 'TERMOTE_PORT="%s"\nTERMOTE_NO_AUTH="true"\nTERMOTE_NO_WEB="true"\nTERMOTE_MUX="%s"\nTERMOTE_HERDR_ALLOW_NO_AUTH="true"\n' \
    "$port" "$mux" >"$work/xdg/termote/config"
  chmod 600 "$work/xdg/termote/config"
  for v in $(env | sed -n 's/^\(TERMOTE_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$v"; done
  env "${demo_env[@]}" "${mux_env[@]}" nohup "$root/server/termote" serve >"$work/serve.log" 2>&1 &
else
  # TERMOTE_PWA_DIR serves a PWA built elsewhere (a checkout whose
  # server/webui/dist is empty)
  env "${demo_env[@]}" "${mux_env[@]}" ${TERMOTE_PWA_DIR:+TERMOTE_PWA_DIR="$TERMOTE_PWA_DIR"} \
    TERMOTE_E2E_MACHINE_BRIDGE="build-server=$mport@$bridge" \
    TERMOTE_BIND=127.0.0.1 TERMOTE_PORT="$port" TERMOTE_PASS="$pass" \
    nohup "$root/server/termote" serve >"$work/serve.log" 2>&1 &
fi
echo $! >"$work/serve.pid"
snapshot() {
  if [ -n "${DEMO_SAVED_CONFIG:-}" ]; then
    curl -fsS --unix-socket "$work/state/termote/run/$port.desktop.sock" http://termote.desktop/api/mux/snapshot
  else
    curl -fsS -u "admin:$pass" "http://127.0.0.1:$port/api/mux/snapshot"
  fi
}
for _ in $(seq 1 30); do
  # On tmux the first snapshot also creates the default session
  snapshot >/dev/null 2>&1 && break
  sleep 1
done
snapshot >/dev/null || {
  cat "$work/serve.log" >&2
  exit 1
}

# A child of the pane's shell, as Claude Code is: Herdr takes no report for a
# pane whose shell was replaced
fake_claude="clear; env CLAUDE_CONFIG_DIR=$claude bash $kit/tests/fixtures/fake-claude.sh"
mkdir -p "$home/web"

if [ "$mux" = herdr ]; then
  # Types a command into a Herdr pane's shell
  run() { h pane send-text "$1" "$2" >/dev/null && h pane send-keys "$1" Enter >/dev/null; }
  # Workspace acme-api: tab claude (Claude Code, the dev server beside it), tab shell
  ws=$(h workspace create --cwd "$repo" --label acme-api --focus | jq -r .result.workspace.workspace_id)
  claude_pane=$(h pane list | jq -r --arg w "$ws" '.result.panes[] | select(.workspace_id == $w) | .pane_id')
  h tab rename "$ws:t1" claude >/dev/null
  api_pane=$(h pane split "$claude_pane" --direction right --ratio 0.62 --cwd "$repo" --no-focus | jq -r '.. | .pane_id? // empty' | head -1)
  run "$api_pane" "clear; exec $work/bin/api-log.sh"
  run "$claude_pane" "$fake_claude"
  shell_pane=$(h tab create --workspace "$ws" --cwd "$repo" --label shell --no-focus | jq -r '.. | .pane_id? // empty' | head -1)
  run "$shell_pane" "clear && git status --short && git --no-pager diff --stat && go test -v ./auth/..."
  # Workspace web: another Claude Code, busy; infra: a shell
  web=$(h workspace create --cwd "$home/web" --label web --no-focus | jq -r .result.workspace.workspace_id)
  web_pane=$(h pane list | jq -r --arg w "$web" '.result.panes[] | select(.workspace_id == $w) | .pane_id')
  h tab rename "$web:t1" claude >/dev/null
  run "$web_pane" "${fake_claude/env /env FAKE_HERDR_STATE=working }"
  infra=$(h workspace create --cwd "$home" --label infra --no-focus | jq -r .result.workspace.workspace_id)
  infra_pane=$(h pane list | jq -r --arg w "$infra" '.result.panes[] | select(.workspace_id == $w) | .pane_id')
  h tab rename "$infra:t1" deploy >/dev/null
  run "$infra_pane" "clear && printf 'staging: 3/3 healthy\nproduction: 6/6 healthy\n'"
  # Workspace mobile: OpenCode on session ses_demo_mobile. The stand-in TUI
  # runs under a copy of bash named opencode, which is how Termote and Herdr
  # take the process for OpenCode; its conversation comes from the stand-in
  # service the capture spec starts (pwa/e2e/fake-opencode.ts), which writes
  # its service.json into the demo's XDG_STATE_HOME
  mkdir -p "$home/mobile" "$work/opencode"
  cp "$(command -v bash)" "$work/opencode/opencode"
  # macOS kills a copy of its own bash until it is signed again
  if [ "$(uname -s)" = Darwin ]; then codesign -f -s - "$work/opencode/opencode" 2>/dev/null; fi
  mobile=$(h workspace create --cwd "$home/mobile" --label mobile --no-focus | jq -r .result.workspace.workspace_id)
  mobile_pane=$(h pane list | jq -r --arg w "$mobile" '.result.panes[] | select(.workspace_id == $w) | .pane_id')
  h tab rename "$mobile:t1" opencode >/dev/null
  run "$mobile_pane" "clear; $work/opencode/opencode $root/tests/fixtures/fake-opencode-tui.sh --session ses_demo_mobile"
  h pane report-agent --source termote-demo --seq "$(date +%s%N)" --agent opencode --state idle \
    "$mobile_pane" >/dev/null 2>&1 || true
  # The welcome workspace Herdr opens on start, if any, goes
  for w in $(h workspace list | jq -r '.result.workspaces[] | select(.label != "acme-api" and .label != "web" and .label != "infra" and .label != "mobile") | .workspace_id'); do
    h workspace close "$w" >/dev/null 2>&1 || true
  done
  # The measurement's extra agents, after the welcome workspace went
  for i in $(seq 1 "${DEMO_AGENTS:-0}"); do
    dir="$home/svc-$i"
    mkdir -p "$dir"
    isid=$(printf '6f1c2a4e-8b3d-4c5e-9f70-%012d' "$i")
    iproject="$claude/projects/$(printf '%s' "$dir" | tr -c 'A-Za-z0-9' '-')"
    mkdir -p "$iproject"
    cp "$project/$sid.jsonl" "$iproject/$isid.jsonl"
    iws=$(h workspace create --cwd "$dir" --label "svc-$i" --no-focus | jq -r .result.workspace.workspace_id)
    ipane=$(h pane list | jq -r --arg w "$iws" '.result.panes[] | select(.workspace_id == $w) | .pane_id')
    h tab rename "$iws:t1" claude >/dev/null
    run "$ipane" "${fake_claude/env /env FAKE_CLAUDE_SESSION=$isid }"
  done
  echo "panes: claude $claude_pane, api $api_pane, shell $shell_pane, web $web_pane" >"$work/panes"
else
  t() { tmux -S "$sock" "$@"; }
  # No status line: it shows the host name
  t set -g status off
  # acme-api: a shell, the dev server, Claude Code
  t rename-window -t '=acme-api:=0' shell
  t send-keys -t '=acme-api:=0' "cd ~/acme-api && clear && git status --short && git --no-pager diff --stat && go test -v ./auth/..." Enter
  t new-window -d -t 'acme-api:' -n api -c "$repo" "$work/bin/api-log.sh"
  t new-window -t 'acme-api:' -n claude -c "$repo" bash -c "$fake_claude"
  # Two more groups for the sessions list
  t new-session -d -s web -n dev -c "$home" bash
  t send-keys -t '=web:=0' "clear && printf '  VITE v7.1.0  ready in 412 ms\n\n  ➜  Local:   http://localhost:5173/\n'" Enter
  t new-session -d -s infra -n deploy -c "$home" bash
  t send-keys -t '=infra:=0' "clear && printf 'staging: 3/3 healthy\nproduction: 6/6 healthy\n'" Enter
fi

if [ -n "${DEMO_SAVED_CONFIG:-}" ]; then
  echo "Termote demo ($mux) on its sockets in $work/state/termote/run (no TCP port)"
else
  echo "Termote demo ($mux) on http://127.0.0.1:$port (user admin, password in $work/pass)"
fi
