# Performance Measurement

How much RAM and CPU the desktop app and the PWA use, what the page asks the server for while it is idle, and which
functions the server spends its CPU in, measured the same way before each release so that one
release compares with the last. It covers the desktop app (Wails v3 on the system's webview) and the PWA in a
normal Chrome window, on Windows, macOS and Linux. A run compares only with runs of the same system: their
webviews, and what each system calls a process's memory, differ too much.

How often the PWA asks the server for each API is checked on every pull request instead:
[Request budget](#request-budget).

The kit lives in `scripts/perf/`, the results in [`docs/records/perf/`](records/perf/).

| File                              | What it does                                                                                                                                                   |
| --------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `scripts/perf/measure.mjs`        | Runs the scenarios: launches the app or Chrome, drives the page, samples, writes the record                                                                    |
| `scripts/perf/host-windows.mjs`   | What it does through WSL on Windows, with `sample.ps1`                                                                                                         |
| `scripts/perf/sample.ps1`         | Windows side, run through `powershell.exe`: launches, minimizes and stops the copies measure.mjs owns, and samples their process tree                          |
| `scripts/perf/host-unix.mjs`      | The same on macOS and Linux; `proc-tree.mjs` tells which processes are the copy's, and of which kind                                                           |
| `scripts/perf/proc-linux.mjs`     | Reads processes from `/proc` (Linux, and the server in WSL)                                                                                                    |
| `scripts/perf/macos-proc.py`      | Reads your processes on macOS, without root, and starts a copy                                                                                                 |
| `scripts/perf/page-cdp.mjs`       | A Chromium page (Chrome, WebView2) over its DevTools port                                                                                                      |
| `scripts/perf/page-drive.mjs`     | The app's page on macOS and Linux, over the [drive](#macos-and-linux-the-drive) of a development build                                                         |
| `scripts/perf/demo-server.sh`     | The fixed demo server: [`video/capture/demo-env.sh`](../video/capture/demo-env.sh) on Herdr from a saved config, 6 Claude Code agents, an OpenCode one, 6 jobs |
| `docs/records/perf/*.md`          | One record per run: `YYYY-MM-DD-<version>-<windows, macos or linux>.md`                                                                                        |
| `scripts/perf/numbers.mjs`        | What the samples of an idle window come to                                                                                                                     |
| `scripts/perf/api-name.mjs`       | The name an API's requests are counted under, shared with the request budget                                                                                   |
| `scripts/perf/api-cost.mjs`       | The requests, bytes and answer times per API                                                                                                                   |
| `scripts/perf/server-profile.mjs` | The server's CPU profile: takes it, reads it, or says why there is none                                                                                        |
| `scripts/perf/history.mjs`        | Reads `results.jsonl`, finds the run to compare with, and the tables (tests: `make test-perf`)                                                                 |
| `docs/records/perf/results.jsonl` | One line per run, every number of the record: what the next run compares with                                                                                  |

## Run it

In a checkout, on the system to measure:

- **macOS**: Node 22 or later, Go, pnpm, Herdr, `jq`, the Xcode command line tools (their `/usr/bin/python3` too) and
  Google Chrome.
- **Linux**: the same with GTK 4 and WebKitGTK 6.0's development packages
  ([`desktop/README.md`](../desktop/README.md)), `curl`, `perl`, `python3`, `openssl`, `ss` (iproute2), Chrome or
  Chromium, from a terminal in a desktop session. A Chromium that cannot open a profile under `/tmp` (Ubuntu's snap)
  does not do: name another with `--chrome`. One you downloaded may end at once on Ubuntu 23.10 or later ("No usable
  sandbox"): it needs an AppArmor profile, which Chrome's own package installs.
- **Windows**: from WSL, see [below](#windows-from-wsl).

On macOS and Linux a run refuses to record on battery power, and on macOS in Low Power Mode: both slow the CPU
down and draw fewer frames. It looks every 5 seconds at least from the start of each idle window to the end of the
server's profile, and a scenario that saw either once is not recorded, even when the computer was plugged in again
before the end. `--no-record` runs anyway. Keep the screen unlocked (on macOS the run keeps the display on): a locked
one shows no window, and S1, S2 and S4 then record nothing. S3 cannot tell: its window is minimized, so hidden either
way.

### Windows, from WSL

From WSL on the Windows machine (Node 22 or later, Go, pnpm, Herdr, `jq`, `curl`, `perl`, `python3` and `openssl` in WSL, Chrome
installed on Windows). WSL needs mirrored networking (`networkingMode=mirrored` under `[wsl2]` in
`%UserProfile%\.wslconfig`, then `wsl --shutdown`): the app's and Chrome's DevTools listen on Windows' loopback,
which WSL 2's default NAT does not let WSL reach as `127.0.0.1`. The run checks `wslinfo --networking-mode` and
stops when it is not mirrored.

### The commands

```sh
make perf                          # builds, then runs S1 to S4 against the demo server (about 45 min)
make perf PERF_ARGS="--scenarios S2 --idle 5"
make perf PERF_ARGS="--profile-seconds 0"   # without the server's CPU profile
make perf PERF_ARGS=--real         # your own server instead of the demo (see below)
node scripts/perf/measure.mjs --help
```

`make perf` runs `make build` (the server, which embeds the PWA) and `make build-desktop` (a **development** build of
the app, `desktop/termote-desktop`; from WSL `make build-desktop-windows`, `desktop/termote-desktop.exe`), then `measure.mjs`. Leave the machine alone
while it runs: other work on it shows in the CPU numbers.

What it starts, and removes at the end (also on Ctrl+C):

- the demo server in a `/tmp/termote-perf-*` dir: its own HOME, XDG dirs, Herdr socket and port 7688, never
  yours. It starts again before each scenario. For the app it runs from a saved config (which `desktop-link`
  needs) with no TCP port, only its sockets in a dir of your own, and no sign-in (a saved password is an
  argon2id hash only `termote start` writes). For Chrome it runs on 127.0.0.1 with a password, which
  `measure.mjs` types into the sign-in page: every user of the machine reaches a port on the loopback (through
  WSL 2's, every Windows user; [security model](security-model.md));
- on macOS and Linux, in that same dir: a copy of the app named `termote-perf-<id>` and Chrome's profile, each started
  with a HOME of its own there (on Linux its XDG dirs too), so its config, instance lock, cookies and WebKit's data are
  its own (on macOS, also empty folders with that name in your temporary and cache folders);
- on Windows, `termote-perf-*` in your Windows temporary folder (`%TEMP%`, which other users cannot read): a copy of the app
  named `termote-perf-<id>.exe` (a name of its own, so it never shares another copy's WebView2), with `%LOCALAPPDATA%` and `%APPDATA%` pointed inside it, so its config, instance
  lock, cookies and WebView2 folder are its own, and Chrome's profile. Your own copy of the app can stay open;
  the copy never reads its data;
- on Windows, `termote.cmd` there, which the copy runs as its Termote (`TERMOTE_DESKTOP_TERMOTE`): `wsl.exe` running
  `scripts/perf/demo-server.sh cli`, so `desktop-link` reaches the demo server;
- a Chrome window on a temporary profile with remote debugging on 127.0.0.1, for S4.

It stops only the processes it launched, by the PID and start time it got, with the children they started (a
process counts as a child only when it started after its parent: PIDs are reused).

### Windows: the development build and its DevTools port

A release build (`-tags production`) has no DevTools and ignores `TERMOTE_DESKTOP_DEVTOOLS_PORT`
([`desktop/README.md`](../desktop/README.md#packages),
[desktop security invariants](security-invariants/desktop.md)), so the measurement needs a development build:
`make build-desktop-windows`. Started with `TERMOTE_DESKTOP_DEVTOOLS_PORT=<port>`, its WebView2 serves
Chromium's remote debugging on `127.0.0.1:<port>`; `measure.mjs` uses 9339 for the app and 9340 for Chrome
(`--cdp-port`), and refuses to start when either already answers, or to measure a page whose port another
run's browser holds (the listener has to be in the tree it launched).

The development build differs from a release in DevTools and in Wails' own log only, which do not change what
is measured.

### macOS and Linux: the drive

WKWebView and WebKitGTK have no DevTools port a script can use, so a development build has a **drive** instead
(`desktop/internal/core/drive_dev.go`): started with `TERMOTE_DESKTOP_DRIVE_SOCKET=<path>`, it listens on that Unix
socket, in a folder that must be yours alone (0700). `measure.mjs` sends it the same JavaScript it sends over
DevTools, which WebKit's own call runs in the page (`callAsyncJavaScript`,
`webkit_web_view_call_async_javascript_function`), and asks it to minimize the window. A release build
(`-tags production`) does not contain it ([desktop security invariants](security-invariants/desktop.md)).

What differs from a run on Windows, while the drive is on:

- The app counts the page's requests itself, as WebKit keeps no resource timing for the app's own scheme. It counts
  from the request's arrival in the app to the end of its answer: the page's own queue is not in it, so compare these
  times with neither S4's nor Windows'.
- WebKit tells no JS heap, DOM node or listener count: they show `–`. It cannot be asked to collect garbage either, so
  a growth holds garbage not collected yet; look at a longer `--idle` before calling it a leak.
- On macOS, WebKit stops drawing a window that others cover, and the page then counts as hidden. The drive turns that
  off (`_setWindowOcclusionDetectionEnabled:`, a selector WebKit does not document), as the Chrome flags do for S4. A
  minimized window still counts as hidden.
- `--deep` reads Chromium only: with it, run `--scenarios S4`.

Which processes are the copy's: on Linux its children, as on Windows. On macOS launchd starts WebKit's processes, not
the app; the system keeps which app it holds responsible for each, and `macos-proc.py` reads that
(`responsibility_get_pid_responsible_for_pid`, not documented either). It starts the copy as responsible for itself,
or the terminal's app would be. A run stops when it finds no page process, instead of recording the app without it.

### Against your own server: `--real`

`--real` measures your own native Termote (the one `termote start` runs), never the default. A server that runs
only in a container (`termote container up`, with no native service) is not supported: the run stops before the
first scenario when `termote status` finds no server running, or one whose process is not a `termote serve` of
this machine (a container answering on the native port), and S4 stops when `termote pair` makes its
code on a container. The app's copy reaches the distro's Termote as its WSL target does (a login shell running
`termote`), and pairs itself as any first run of the app does; Chrome opens the server `termote status` names (the
one `termote pair` makes the code on) and signs in with that code (it is never printed), or, when that server runs with `--no-auth`, opens
the PWA without signing in. Only the `desktop-link` this run's copy started is measured (its wrapper marks it):
your own app's, even one that reconnects meanwhile, is left out. With S4, the run stops
before the first scenario when that server has no web port (`--web=false`) or `--port` names another port: `--port`
only checks. Its Claude Code agents are the panes the server says run `claude`, whatever they are named;
S1 needs none. Each copy revokes its own device at the end; if a run stops before that, revoke the device named
`Desktop (...)` or `Termote perf (Chrome)` in Settings > Devices.

The CPU profile is then one of your own server: `termote debug profile cpu` runs once per scenario (each writes an
`audit: debug_profile` line in its log), and costs it a little CPU for those 30 seconds.

The record of a real run holds the same numbers as a demo run, and its agent count: no workspace, pane, job,
path, user or host name. It is compared only with other real runs. Skip writing it with `--no-record`.

## Scenarios

The app is started again before each one: a window that has been open for a while carries what earlier views
left behind. Each scenario has an idle window (`--idle`, 10 minutes, a day at most) that the numbers come from.

| Scenario | What happens                                                                                                                           |
| -------- | -------------------------------------------------------------------------------------------------------------------------------------- |
| S1       | The app opens, its window shows, and it stays on the Terminal view                                                                     |
| S2       | Chat on every Claude Code agent in turn, three rounds (`--rounds`), then idle on the last one                                          |
| S3       | One visible round through every agent's Chat, then the window is minimized; while hidden, the selected agent changes every two minutes |
| S4       | S2 in Chrome on the PWA, to compare with the desktop app                                                                               |

After the idle window, and once every number of it is taken, the server's CPU is profiled for 30 seconds
(`--profile-seconds`, 1 to 300, 0 for not at all) while the page stays as it was: a window of its own, so that
profiling is in no RAM or CPU number. It adds about two minutes to a full run.

The page is driven only by JavaScript evaluated in it (clicks on the agent list and the view tabs).

## Reading a record

Per scenario, one row per kind of process over the idle window:

On Windows:

| Kind                                 | What it is                                                                                                                                    |
| ------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------- |
| `app`                                | `termote-perf-<id>.exe`, the app's Go process                                                                                                 |
| `link (wsl.exe)`                     | `cmd.exe`, `wsl.exe` and `conhost.exe` carrying `desktop-link` to WSL                                                                         |
| `webview2 <type>`                    | WebView2's processes by their `--type`: browser, renderer, gpu, network, storage, utility, crashpad-handler (in S4 Chrome's: `chrome <type>`) |
| `server (WSL)`, `desktop-link (WSL)` | The Termote server and its `desktop-link` processes, inside WSL                                                                               |
| `other (<file>)`                     | Anything else in the app's process tree, by its file name                                                                                     |

On macOS and Linux:

| Kind                           | What it is                                                                                              |
| ------------------------------ | ------------------------------------------------------------------------------------------------------- |
| `app`                          | `termote-perf-<id>`, the app's Go process                                                               |
| `webkit web`                   | The page's process (`com.apple.WebKit.WebContent`, `WebKitWebProcess`): what the renderer is on Windows |
| `webkit gpu`, `webkit network` | WebKit's other processes; WebKitGTK may have no GPU process                                             |
| `chrome <type>`                | Chrome's, in S4                                                                                         |
| `server`, `desktop-link`       | The Termote server, and the `desktop-link` process of this copy                                         |
| `other (<file>)`               | Anything else that belongs to the copy, by its file name                                                |

- **Private start / end**: at the start and end of the idle window, on Windows the private working set (Task Manager's
  Memory column), on macOS the physical footprint (Activity Monitor's Memory column, compressed memory included), on
  Linux `Private_Clean + Private_Dirty` of `smaps_rollup`. **Commit end** is the resident size on macOS and Linux. For a
  process in WSL they are as on Linux; for a Windows process Commit is its commit charge.
- **Growth (MB/min)**: the least-squares slope of the private working set over the idle window. A renderer
  that keeps growing while nothing happens is what this kit is for; a few tenths of a MB a minute is noise.
- **CPU avg / peak**: percent of one logical core, per sample interval (`--interval`, 10 s).
- **Page**: the JS heap after a forced GC, DOM nodes and event listeners (`Memory.getDOMCounters`), the
  page's visibility and its `requestAnimationFrame` callbacks in one second, at the start and end of the idle
  window, and the responses `fetch` and the page's own loads received while idle, summed
  from resource timing (`decodedBodySize`). The WebSocket of the terminal stream is not in it.
- **Requests per API**: what the page asked for during the idle window, one row per API under the name the
  [request budget](#read-its-table) uses.
  - **Requests/min**: how often. Compare it with the periods in `pwa/e2e/request-budget.ts`.
  - **KB/min**: the bodies of the answers, uncompressed, as `Fetched` counts them; not what went over the wire.
  - **Median (ms)**, **p95 (ms)**: from the page's request to the end of the answer, so it holds the browser's queue
    and, in the app, the way through `desktop-link`: compare S2 with S2, not with S4. Under 20 requests, p95 is the
    slowest one.
  - The rows can add up to a little less than the responses fetched while idle. From the code, that older number also
    holds what is not an API of the server (the app's own `/desktop/` routes, files) and the second before the window
    in which the frames are counted. This was read from the code, not checked request by request.
- **Server CPU**: from the profile after the idle window, in percent of one logical core, as the CPU columns are.
  - **Function, its own time**: the ten that ran the most themselves, of any package (Go's runtime and system calls
    are normal at the top of an idle server).
  - **Termote's function, with what it calls**: the ten of Termote's own (`main.`) with the most time under them, a
    handler with everything it does. The layers around every request are left out, and the rows overlap: do not add
    them up.
  - Go samples 100 times a second: at 1 % of a core, 30 seconds hold about 30 samples, so a function at 0.1 % is
    three of them. Read the first rows; to compare small ones, profile longer (`--profile-seconds 120`).
  - Compare it with an earlier profile only, not with the `server (WSL)` row: that one is the kernel's own count, over
    the idle window. On an idle server the two were seen to differ, and why is not known.
- A note says when the server restarted during the scenario (its PID changed): the numbers of that scenario
  then do not compare.

`measure.mjs` prints a table against the previous run of the same kind from `results.jsonl`: the same machine and system,
demo or real, `--deep` or not, and the same `--idle`, `--interval` and `--rounds`; a scenario whose server
restarted on either side shows no earlier number. Below it, each scenario's APIs and server functions are printed
against the same run. `(was –)` is a number the earlier record does not hold: one made before these numbers were
recorded, one without a profile, or a function that was not among its top ten. An API that only one of the two runs
asked for shows 0 requests in the other.

Records an append joined on one line (no newline) are split again, and a last record cut short (a run that
failed to append) is left out: the next run to record writes the file again without it, under a lock it holds
while it reads the file again and appends; a damaged line before the last stops the run before it measures. The machine is a random id kept in
`~/.local/state/termote/perf-machine-id` (under `XDG_STATE_HOME` when set), which names no host or user; a
record keeps it in `machine`. Another version of the system or its webview on the same machine still moves every number:
the record names both.

A run records nothing for a scenario whose sampler failed, or left fewer than 80 % of the samples its
window holds (and never fewer than 2): it stops with an error instead of writing a record of zeros.

### When there is no profile

The run goes on, and the record says why. The profile needs a server that opens Termote's local socket (one with a
saved config) and Go to read it (in WSL, for Windows):

- **S4 on the demo server never has one**: for Chrome, the demo runs from its environment, without a saved config.
  S1 to S3 have one, and so has S4 with `--real`.
- The running Termote is older than `termote debug profile`, did not answer, or another CPU profile was running.
- The server restarted, or may have, before the profile was done: it could be the profile of another server than the
  one measured.

The profile itself is kept nowhere. It is written, readable by you only (0600), in the run's own `/tmp/termote-perf-*`
folder, outside the repository, and removed as soon as its functions are read, or when it failed; the folder goes at
the end of the run, also on Ctrl+C. For a profile to look into, run `termote debug profile cpu` yourself.

### When to measure again

- Before each release, all four scenarios, as the [release guide](release-guide.md) lists.
- After a change to what an API does on the server, or to how often the PWA asks for it: S2, before and after.
- When the request budget had to be raised: it counts requests only, this shows what they cost.

A single run is one sample: when a number moved, run it again before looking for a cause.

## Traps

- **Only the page's own requests are counted.** The terminal's WebSocket, other browsers and devices, the CLI and the
  agents' hooks ask the server too: they are in its CPU and its profile, not in the table per API. A write shows under
  its path without its method, which resource timing does not hold.
- **Restart the app before each measurement.** `measure.mjs` does; when measuring by hand, a long-open window
  carries what earlier views left.
- **A copy with no saved target waits on "Choose a Termote".** With the WSL distros listed next to this
  computer and no target saved, the app opens its target picker and connects to nothing until someone picks.
  `sample.ps1` writes the copy's `settings.json` with this computer (`TERMOTE_DESKTOP_TERMOTE`) as its target
  before it starts.
- **Chrome stops drawing a window other windows cover.** On Windows it counts a covered window as hidden:
  `document.visibilityState` turns `hidden`, `requestAnimationFrame` stops, and the PWA's CPU reads near zero
  although a user who looks at it pays for every animation frame. `sample.ps1` starts Chrome with
  `--disable-features=CalculateNativeWinOcclusion` and `--disable-backgrounding-occluded-windows`, and every record
  shows the page's visibility and its animation frames a second at both ends of the idle window. `measure.mjs`
  records nothing for S1, S2 or S4 when the page was not visible or drew fewer than 20 frames a second, nor for
  S3 when its minimized page still counts as visible; nor for any scenario whose page changed visibility during the
  idle window (a `visibilitychange` listener: counting frames all along would itself make the page draw). The
  first record's S4 (2026-12-13) was measured covered and is marked invalid in `results.jsonl`, which keeps
  it from being compared with.
- **Hidden, the Chat view loads no conversation.** S3 shows one round first, so the minimized window has
  conversations to hold.
- **Memory dumps and heap snapshots inflate the renderer.** `--deep` adds a memory-infra dump (buffer partition,
  Blink GC, V8, malloc of the renderers) at the end of each scenario, and with `--snapshot-dir` a heap snapshot;
  both make the renderer bigger, so compare deep runs only with deep runs. A heap snapshot holds what the page
  showed (terminal and chat text, and with `--real` your own): keep it out of the repository. It is written
  readable by you only, so `--snapshot-dir` must be a folder in WSL's own file system, not a Windows drive under
  `/mnt`.
- **No CDP client may enable the Network domain.** With `Network.enable` and no buffer limit, the renderer keeps
  the body of every response, as it does while DevTools is open. Wails v3.2.0 enables it itself on Windows
  (`pkg/application/request_cancellation_windows.go`, to cancel requests); `desktop/go.mod` replaces it with a
  commit that passes buffer limits of 0 ([desktop security invariants](security-invariants/desktop.md)). A
  record measured before that fix is not comparable with one after it, and a measuring client that enabled
  the domain itself would add the growth back. `measure.mjs` refuses any
  `Network.*` call and uses only `Runtime`, `Memory`, `HeapProfiler` and, with `--deep`, `Tracing`.
- **The server can restart during a run** (an update, a crash): the record names the server version and flags a
  restart.
- **Anyone on the machine can drive the measured window.** A DevTools port takes no sign-in: while it is open,
  any local program of any Windows user can run code in the window, and through it reach the server it is
  connected to ([desktop security invariants](security-invariants/desktop.md)). Measure on a machine nobody
  else signs in to, `--real` above all, which connects the window to your own server.
- **A signal ends the run early, not at once.** Ctrl+C wakes the scenario's waits; it then ends as it would
  after a failure (with `--real`, revoking its device), for 30 seconds at most, before the cleanup stops what
  the run started.
- **Resource timing keeps 250 entries.** `measure.mjs` raises the buffer and clears it after summing each 30 s.

## Request budget

`pwa/e2e/request-budget.spec.ts` counts what the PWA asks the server while nothing happens, and fails when a screen
asks for an API more often than its limit. It runs with the other E2E specs in CI, on Linux (no
Windows, no `make perf`), and takes about 45 seconds.

It opens Terminal, Chat, Changes and Overview at once, each in a browser context of its own, on a tab where the
stand-in Claude Code (`tests/fixtures/fake-claude.sh`) works all along (Chat asks the most then), leaves them 6 seconds
to settle, then counts 30 seconds of requests per API.

### Run the budget

Against a throwaway server of its own HOME, XDG dirs and tmux socket, as the other E2E specs
([code standards](code-standards.md)):

```sh
cd pwa
TERMOTE_NO_AUTH=true TERMOTE_PORT=<port> TMUX_SOCKET=<socket> TMUX_SESSION=<session> \
  pnpm exec playwright test e2e/request-budget.spec.ts --workers=1
```

Name the file with its `e2e/` folder and `.spec.ts`: Playwright matches a filter anywhere in the whole path, so a
checkout in a folder named like the filter runs every spec. Without `TMUX_SOCKET` only the tests of the check itself
run.

### Read its table

Every run prints one table per screen, a passing one too; a failure prints what is over, then the same tables:

```text
Chat
API                          in 30 s  limit  a minute  limit a minute
panes/{id}/agent/prompt           56     37       112              74  OVER
panes/{id}/agent/transcript       20     25        40              50
```

- An API's name has its ids folded to `{id}` and keeps only the parameters that make it another read: `only=`,
  `pane=` and `all=` (`scripts/perf/api-name.mjs`). `overview`, `overview?pane=` and `overview?only=accounts` cost the
  server very different work, so they are counted apart. A word that file does not know shows as `{id}` too, so that no
  workspace or path is ever written down: add the words of a new route there.
- `OVER`: more requests than the limit.
- `OVER, not in the budget`: an API the screen's budget does not name, asked more than once. A new poll shows here.
- `NEVER ASKED`: the screen did not ask for an API it is known to poll, so it was not measured (the view did not open,
  or the poll is gone and its line has to go too).

### Limits, and when to raise one

They are all in `pwa/e2e/request-budget.ts`: per screen, each API with the period it is expected at. The limit is the
expected count in 30 seconds plus a fifth, rounded up, plus one. The periods are written there as numbers on purpose,
not read from the PWA's constants: a shorter period in the PWA has to fail the test, not move its limit.

Change a period, or add an API, only in the change that means to ask more often, and say in its pull request why the
user needs it and what one read costs the server. Lower it in the change that asks less often, or the budget no longer
guards the gain. Never raise a limit to make a failing run pass before knowing which code asks: the count hardly
depends on the machine, since nearly every poll waits for its answer before it sets the next timer, so a slow machine
asks less, not more.

### What it does not catch

- **A small change.** Up to a fifth more, and one read, is within the limit: 1 s to 0.9 s passes. 5 s to 3 s is at the
  edge: tried on every such poll, most failed by one read (10, limit 9), but `overview` and `jobs?all=1` on the
  Overview passed with 9, the time of each answer adding to their period.
- **A poll that rarely runs.** In 30 seconds it is asked too few times to tell: `jobs?all=1` from 15 s to 10 s (3,
  limit 4) and `machines` from 30 s to 15 s (2, limit 3) pass.
- **What is not open in the test**: other screens and dialogs, an agent at rest, a machine added, a hidden page.
- **What a request costs.** The budget counts requests; it says nothing about the server's CPU.

### Traps of counting requests

- **Many requests are not much CPU.** The cost is in what the server does for one: an API asked 12 times a minute that
  reads every pane can cost more than one asked 60 times that reads one. Find what costs CPU with
  `termote debug profile cpu`, not with this table.
- **Compare only under the same conditions**: the same screens, agent state, number of agents and settings (the list's
  refresh period moves `snapshot` and `overview`). Counts from your own server do not compare with the test's.
- **Do not merge a fast API with a slow one** to bring the count down: the fast part then waits for the slow one, and
  each read pays for both.
