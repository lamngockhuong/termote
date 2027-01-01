# System Architecture

## High-Level Overview

**Unified Architecture (termote serve mode):**

```bash
┌─────────────────────────────────────────────────────────────────┐
│                         Client (Browser)                        │
│  ┌───────────────┐  ┌───────────────┐  ┌───────────────────┐    │
│  │ Session       │  │ xterm.js      │  │ Keyboard Toolbar  │    │
│  │ Sidebar       │  │ Terminal      │  │ + Gestures        │    │
│  └───────┬───────┘  └───────┬───────┘  └─────────┬─────────┘    │
│          │                  │                    │              │
│          │    WebSocket     │      direct calls  │              │
│          └────────┬─────────┴──────────┬─────────┘              │
└───────────────────┼────────────────────┼────────────────────────┘
                    │                    │
                    ▼                    ▼
┌─────────────────────────────────────────────────────────────────┐
│              Termote (Built-in Server) :7680                    │
│  - Basic Auth + Host allowlist + Origin/CSRF guard              │
│  - Terminal WebSocket (/api/mux/stream, xterm.js stream)        │
│  - Static file serving (PWA)                                    │
│  - Mux API endpoints (/api/mux/*)                                │
└────────────────────────┬────────────────────────────────────────┘
                         │
                         ▼
┌─────────────────────────────────────────────────────────────────┐
│        Mux backend (tmux/psmux, Herdr, Zellij or herdr-core)    │
│  Termote opens the terminal itself: a PTY on Unix, ConPTY on     │
│  Windows, attached to `tmux attach` (or, with Herdr, an          │
│  `observe`/`pane.send_text` session over Herdr's socket, or,    │
│  with Zellij, a `zellij attach` client of Termote's own, or,    │
│  with herdr-core, a channel of one framed `hc connect`)         │
└────────────────────────┬────────────────────────────────────────┘
                         ▼
┌─────────────────────────────────────────────────────────────────┐
│              tmux server: one or more sessions                  │
│  ┌──────────┐  ┌──────────┐  ┌──────────┐                       │
│  │ Window 0 │  │ Window 1 │  │ Window 2 │  ...                  │
│  │ claude   │  │ copilot  │  │ shell    │                       │
│  └──────────┘  └──────────┘  └──────────┘                       │
└─────────────────────────────────────────────────────────────────┘
```

There is no separate terminal server or WebSocket proxy: Termote owns the PTY/ConPTY and
streams its bytes straight to xterm.js. ttyd was removed in 1.0.0.

## Components

### PWA Frontend

React SPA with:

- **Terminal View**: xterm.js terminal fed directly by the `/api/mux/stream` WebSocket, in-place theme switching (no reload). Drawn by WebGL2 (`@xterm/addon-webgl`, its own chunk loaded with `import()`, `utils/terminal-webgl.ts`) while the device setting `gpuRenderer` is on (default; `deviceOnly`, never exported nor proposed by an agent): no WebGL2, a WebGL renderer drawing on the CPU (SwiftShader, llvmpipe, softpipe, Basic Render Driver, read once from `WEBGL_debug_renderer_info`; the chunk is then not fetched), a failed load or a lost context keeps or gives back xterm.js's DOM renderer, a context lost is replaced by a new addon when the page is shown again, and at most 8 terminals of a page use WebGL (`MAX_WEBGL_TERMINALS`; a Herdr layout view past it draws the rest with the DOM). The addon class is kept once imported, so a terminal made later (each Herdr pane mounts its own) starts on WebGL at once, and a stream measures the size it opens at only after `WebglHandle.ready` (WebGL attached or the DOM renderer kept, at most `WEBGL_READY_WAIT_MS`, 1 s): WebGL's cells are narrower than the DOM renderer's, and a size measured before would open a Herdr stream driving the pane at fewer columns than the terminal then fits. The glyph atlas is cleared when the font changes and when a font finishes loading (the Nerd Font symbols load with the first icon). The same stream opening again (pane and stream key as before: the page shown again, the network back) keeps its screen: the backend's redraw is held `REDRAW_HOLD_MS` (50 ms; tmux's attach clears the screen in a frame of its own) and written after a RIS (`ESC c`, xterm.js's `reset()`), so no blank frame shows; another stream (another tmux session, another pane) is reset at once, so keys never go out under the old screen or with the old program's modes
- **Hammer.js**: Touch gesture recognition (mobile only)
- **Session Sidebar**: Switch between groups (tmux sessions, Herdr workspaces or Zellij sessions), add/edit/remove (collapsible on desktop)
- **Tab groups** (`utils/tab-group.ts`, `components/session-tabs.tsx`): the desktop tab bar gathers a workspace's tabs by the part of their name before the first `/` (`review/PR 1` is the tab `PR 1` of the group `review`), each group's tabs after its coloured name (the avatar colour of the name) where its first tab is, shown without that part; tabs in no group stay where they are. The setting `tabGroups` (default on) turns this off: every tab then shows by its whole name, with no tab group in a tab's menu or the new tab form. The setting `tabGroupsLayout` (`inline`, the default, or `row`) moves the groups' names to a row above the tab bar (`components/tab-group-row.tsx`: a line of the header's whole width, the tabs in none under **No group**, `+` for a new group), and the bar then shows the tabs of the group on screen only, as plain tabs (`SessionTabs` `onlyGroup`): a move is still solved against every tab of the workspace, and collapsing, a group's own menu and drops into a group are the inline layout's; a group dragged along the row (or Alt+Arrow on it) has its tabs put together just before the first tab of the group that then follows it (`rowMoveSteps`), one move after the other (`hooks/use-tab-move-steps.ts`, which the tab bar's own group move uses too). The setting `tabGroupsSort` (default off) shows a group's tabs by name in either layout (`sortTabsByName`: numbers by their value, any case); only the drawing changes, so a bar asked for another order of them is solved as the sorted one (`sortStripTabs`): a drop or a step within the group asks no move, and a tab that joins takes the place of its name. **Sort tabs by name** (the group's menu, or a tab's in it, with `onMove`) changes the server's order instead: the group's tabs together where its first tab is, by name (`sortGroupOrder`), one move after the other; off when they already are. A click on the name collapses the group (only the tab on screen of its tabs stays), kept per browser in `localStorage` by workspace and name. Nothing else is stored and no route is added: the name the backend keeps is the whole one, so every move in or out is a rename (where `caps.renameTab`): the tab's menu (**Add to tab group**), the group's menu (rename, ungroup: each tab renamed in turn), or a drag that lands after a group's name or between its tabs (joins) or away from its own (leaves), renamed before any move since a tmux move renumbers windows. A move is worked out against what the bar shows (`solveTabMove`: no move, then a move of the tab, then of another tab, whichever leaves the bar as dropped), since the bar draws a group where its first tab is on the server; a group dragged by its name (or Alt+Arrow on it) moves as one, with a single move where one is enough, else its tabs one after the other, each found again by its lasting key since a tmux move renumbers windows. Alt+Arrow on a tab steps it within its group, out of it at its edge, or past a whole group; a new tab takes the group of the tab on screen or the one the new session form names
- **Session Tabs**: Browser-like tabs in the header row for tab switching (hidden/shown via setting), add/remove via UI
- **Session Chip** (mobile): Header chip that opens the sessions list as a bottom sheet; there is no bottom navigation
- **Pane Strip**: Second-level switcher shown only when a tab has more than one pane (split panes; on tmux it moves the shared focus, not the stream)
- **Pane Menu**: Header menu (`pane-layout-menu.tsx`) and palette category `Panes` to split, zoom, swap, resize and close the pane shown, and to pick the previous or next pane (no default key); hidden on a view-only device and without `caps.paneLayout` (the palette keeps the commands, disabled with the reason); with `caps.paneStream` (Herdr, whose stream is one pane) it offers split and close alone in the pane strip, since zoom, swap and resize would change only the desktop, and all of them in the layout view; zoom, swap and resize also need `caps.paneArrange` where the backend sends it (herdr-core: only in its own layout). While the tab is zoomed, Zoom ends the zoom on the zoomed pane
- **Herdr layout view** (`terminal-stack.tsx`, `utils/layout-view.ts`): on a desktop with full rights, a Herdr tab of 2 to 4 panes (`MAX_LAYOUT_PANES`) shows as the desktop arranges them, from the snapshot's `tab.layout` (`{cols, rows, zoomed, zoomedPaneId?, panes:[{id,x,y,cols,rows}]}`, cells from the top left of the tab's area): a terminal per pane, each its own `observe` stream, placed at its rect, all at the font the area fits at (measured from the terminal font's cell, rows rounded up as xterm.js draws them). Picking a pane (a click, the strip, the palette) changes only the page's pane, never Herdr's focus. No pane drives the size, except on herdr-core in Termote's own layout, where each pane is driven to its box (`drivePanes`) and the page that last had a key, a focus or a click takes the driving back. A zoom on the desktop shows the zoomed pane alone and the page works on it. The pane strip stays in use on a phone, view-only, with more than 4 panes (a toast says so once per tab and page load, also on opening a tab already past it, and again after the tab has been back under the limit, a snapshot without its layout aside; `layoutPanesOverLimit`), without `caps.paneLayout`/`caps.paneStream`, with the setting off (`herdrLayoutView`, on by default), or when the font would fall below `MIN_FONT_SIZE` (it comes back a pixel above it). Strip and layout are one React tree, so picking a pane, a zoom, or switching between them opens no stream for the active pane
- **Agent Status Badge**: Per-pane coding-agent status (idle/working/blocked/done) shown next to the pane. Herdr and hc report it; tmux and Zellij read it from the agent's session file (`claudeStatus`, Codex) as idle, working or blocked, and the activity tracker shows a turn no one saw as done (see Agent notifications). A Claude Code whose status says idle or done but whose screen shows a select menu (an onboarding nudge over its input box) is shown blocked: before each snapshot is observed the tracker has those agents' screens read (`agentAPI.menuBlocked`, through the prompt read's capture cache, 4 at once, nothing read for a working or blocked agent; every reader shares a pane's check for 5 s, until its status or session changes or its dialog is answered, `server/agent_menu_checks.go`, so a menu can show or clear that much later, while the Chat and an answer always read the screen itself), and answering the menu leaves it idle, not a finished turn
- **App icon badge** (`use-app-badge.ts`, setting `appBadge`): the installed app's icon counts the panes whose agent is blocked or done (Windows, macOS, ChromeOS, iOS 16.4+; not Android or Linux Chromium). In the desktop app the page posts the count to `/desktop/badge` instead (see Desktop app)
- **Keyboard Toolbar**: Virtual keys, Ctrl combos, scroll controls (respects default expanded setting)
- **More Menu**: Font size (mobile), Settings, Help (Help & gestures on a phone), About, Copy link, Clear cache & reload
- **Interface Styles**: Neutral, Terminal, Native; semantic tokens in `pwa/src/index.css`, selected by `data-ui-style` on `<html>` (see [design-guidelines.md](design-guidelines.md))
- **Settings**: grouped sheet/dialog; IME behavior, interface style, toolbar expanded, context menu control, session tabs visibility, poll interval, welcome screen and tour (and their language), update check (inline toast), history clear
- **Session Poll Interval**: Configurable sync frequency (3s-5m, default 5s) to control snapshot polling rate
- **Connection Indicator**: Real-time auto-detection of server status (connecting/connected/disconnected/error), clickable to retry
- **Command History**: Search/recall previously sent commands (mobile-friendly delete buttons), persisted in localStorage
- **Quick Actions**: On mobile, the keyboard toolbar's expanded rows (the ⋯ key pinned at the end of its bottom row) start with an Actions row of preset commands (clear, cancel, clear line, exit)
- **Files and Changes**: views of the pane's directory (`caps.files`), where a text file can also be edited and saved: a tree with a highlighted file viewer, and `git status` with per-file diffs. Files keeps each open file in a tab (`pwa/src/utils/file-tabs.ts`: a preview tab, pinned tabs, at most 10, the least recently used clean one closed past that), in memory only; only the tab shown has a viewer, the others keep their scroll offset, link trail and Show. Changes keeps its diffs as tabs of its own with the same rules (`use-git-changes.ts`: one tab per side of a file, keyed `staged:orig:path`, holding its editor, Show and scroll; a side git status stops listing closes its tab unless it is being edited). A tab bar on desktop (`file-tab-bar.tsx`), a sheet of open files on mobile (`open-files-sheet.tsx`). A side panel next to the terminal on desktop (header toggles), views of the header's view menu on mobile. Shiki runs in a module worker (`pwa/src/utils/highlight-worker.ts`); the worker, its themes and grammars are built under `assets/shiki/` (with every other module worker: CSV), left out of the precache and cached on first use
- **Deep Links**: `#/s/<group>/<tab>[/<pane>][?view=]` selects a session (never sends input); the address bar follows the current session via `replaceState`
- **Context Menu Control**: Block/unblock right-click on the terminal
- **Font Controls**: Adjustable font size (6-24px)
- **Fullscreen Toggle**: Desktop-only fullscreen mode via Fullscreen API
- **Update Check**: Auto-detect new releases via GitHub API, inline result in settings dialog
- **Responsive Layout**: Collapsible desktop sidebar, mobile slide-over panel

### Termote Server

Go HTTP server providing:

- **Static file serving**: PWA assets from /pwa/dist
- **Terminal WebSocket**: `/api/mux/stream` opens a PTY/ConPTY attached to the selected pane and streams it as binary WebSocket frames; a text control frame carries resize (client→server) and exit/error/size (server→client)
- **Authentication**: Basic auth or a sign-in form (`/login`, for browsers: an iOS home-screen app never shows the Basic prompt), then a session cookie, rate-limited, plus a Host allowlist and an Origin/CSRF write guard in front of everything; `POST /api/mux/logout` ends the session on the server (the More menu's Log out, shown when the snapshot reports `caps.auth`)
- **Paired devices**: `/pair` and `/api/mux/devices*` — a one-time code signs a device in with its own cookie and a role (`full` or `view`) (see [Paired devices and the view-only role](#paired-devices-and-the-view-only-role))
- **Mux API endpoints**: `/api/mux/*` — snapshot (groups→tabs→panes), tab create/rename/close/select, pane close/rename/split/zoom/swap/resize, send-keys, health
- **Web Push**: `/api/mux/push/*` — the server's key and this device's subscription; a watcher sends a push when an agent needs the user (see [Agent notifications](#agent-notifications-apimuxpush))
- **Agent chat endpoints**: `/api/mux/panes/{id}/agent/*` — the transcript of the Claude Code, Codex or OpenCode session in a pane, sending it a message, reading and answering its dialogs (see [Agent chat](#agent-chat-apimuxpanesidagent))

Configuration: when `termote serve` finds a saved config (`~/.config/termote/config`), it reads
that and ignores every `TERMOTE_*` variable, then strips them from its own environment so
nothing it opens inherits one. Only without a saved config (the container image, a manual
`go run`/`termote-dev serve` from a checkout) does the environment configure it:

| Variable                      | Default      | Description                                                                                                                                    |
| ----------------------------- | ------------ | ---------------------------------------------------------------------------------------------------------------------------------------------- |
| `TERMOTE_PORT`                | `7680`       | Server listen port                                                                                                                             |
| `TERMOTE_BIND`                | `0.0.0.0`    | Server bind address                                                                                                                            |
| `TERMOTE_PWA_DIR`             | `./pwa/dist` | Path to PWA static files                                                                                                                       |
| `TERMOTE_USER`                | `admin`      | HTTP basic auth username                                                                                                                       |
| `TERMOTE_PASS_HASH`           | (empty)      | The password's argon2id hash (what `container up` passes); used before `TERMOTE_PASS`                                                          |
| `TERMOTE_PASS`                | (empty)      | HTTP basic auth password                                                                                                                       |
| `TERMOTE_NO_AUTH`             | `false`      | Disable basic auth                                                                                                                             |
| `TERMOTE_MUX`                 | `tmux`       | Backend: `tmux`, `herdr`, `zellij` or `hc` (native only); in the image, also picks what starts                                                 |
| `TERMOTE_ALLOWED_HOSTS`       | (empty)      | Extra `Host` header values allowed, comma-separated; loopback is always allowed                                                                |
| `TERMOTE_HERDR_ALLOW_NO_AUTH` | `false`      | Required together with `TERMOTE_MUX=herdr` and `TERMOTE_NO_AUTH=true`                                                                          |
| `TERMOTE_HC_ALLOW_NO_AUTH`    | `false`      | Required together with `TERMOTE_MUX=hc` and `TERMOTE_NO_AUTH=true`                                                                             |
| `TERMOTE_WORKSPACE_HOME`      | (empty)      | The host home dir's place in `/workspace` (`.`: the workspace) when the workspace holds it: view-only Files refuse it (`container up` sets it) |

For a native install, `termote start` computes the equivalent of `TERMOTE_ALLOWED_HOSTS` from
`--lan`/`--tailscale`/`--cloudflare`/`--allow-host` and saves it in the config; see `serveConfigFromSaved` in
`server/serve_config.go`.

### Mux Backend

`server/mux.go` defines a `Mux` interface (snapshot, select/new/rename/close tab, send-keys,
attach a terminal, health) with three implementations:

- **`mux_tmux.go`** (tmux on Unix, psmux on Windows): every session on the tmux server is a
  group (sessions made outside Termote too), a window is a tab, and each pane of a window is a
  pane, known by tmux's own id (`%N`, from one `list-panes -a` per snapshot); a tab id alone
  still names the window's active pane. The stream shows the whole window. The default session (`TMUX_SESSION`, `main`) is listed first, keeps its name as
  group id and bare window indexes as tab ids (`0`), and is made again by the next snapshot when
  it is missing; any other session is addressed by tmux's session id (group `$3`, tab `$3:1`),
  which a rename keeps and a tmux server restart changes. Every command targets exactly (`$N:=i`,
  `=main:=i`: no prefix match on the session name or on a window name), and `display-message` replies are checked against the session and window asked
  for. psmux has no `=` before a window index (it answers `can't find window: =0` with exit 0,
  and `select-window`/`send-keys` do nothing) and never matches a window name, so on Windows the
  index is bare (`$N:i`, `=main:i`) and a tab is selected only after `display-message` answered
  for that window. A stream runs `attach -E -t <session>` after selecting the window, so every client of a
  session shares its current window, as in 0.x; the PWA keeps which session it shows per device
  and opens a new stream when it switches session.
- **`mux_herdr.go`** (native mode only, `TERMOTE_MUX=herdr`): drives a Herdr server over its
  socket. A Herdr workspace is a group, a Herdr tab is a tab, a Herdr pane is a pane. Selecting
  a tab in the PWA only changes which pane the client streams (`Caps.ClientSideSelect`); it
  never changes what is shown on the Herdr desktop. When nothing listens on Herdr's socket, a full client's `GET /api/mux/snapshot` makes serve start `herdr server` detached in the
  background (`herdr_autostart*.go`; rules and limits in `security-invariants/mux.md`, Herdr autostart), as `termote start` and `restart` do
  over the CLI socket (`backend_start.go`): the snapshot request answers its old
  error, the PWA's 5 s poll finds Herdr. Peek, view-only snapshots, the stream and the event subscription never start it. It outlives
  `termote stop`, like a tmux server, and a full PWA tab starts one stopped with `herdr server stop` again, as tmux recreates its default
  session. By default the stream follows the pane's
  real size (`terminal session observe`) and sends keys with `pane.send_text` through a single
  serialising writer. A pane is one PTY with one size, so the PWA cannot have its own size next
  to the desktop's; when the client asks to drive it (`Caps.DriveSize`, see the stream protocol
  below) the stream switches to `terminal session control --takeover` at the client's size,
  resizes it in place by writing `terminal.resize` to its stdin, and switches back to `observe`
  when the client gives the size back, another client takes over, or `control` ends for any
  other reason while the pane is still there. Ending `control` (stdin closed, or the process
  killed) returns the PTY to the desktop's size; keys still go through `pane.send_text`. Mode
  switches are at least 500ms apart. `observe` runs at the pane's rect, except a zoomed pane,
  which runs at the tab's `area` (a zoomed layout keeps the split's rects while the zoomed PTY
  grows, and a smaller observer would cut its last lines); focusing another pane of a zoomed tab
  moves the zoom with no `layout.updated`, so `tab_focused` on a zoomed tab reads `pane.layout`
  again. A new size restarts `observe` only once it has held for 150 ms (a border dragged on the
  desktop sends dozens a second). Per-pane agent
  status comes from Herdr's `pane.agent_status_changed` event and is surfaced as the PWA's
  agent-status badge, refreshed at most once per `pollInterval`. The OS-specific parts are split
  by build tag: `herdr_socket_*.go` finds and dials the socket (a Unix socket, or on Windows the
  named pipe `\\.\pipe\<socket path>`, kept only when its server runs as the same user), and
  `herdr_observer_*.go` stops `observe` and `control` (a process group on Unix, a
  `KILL_ON_JOB_CLOSE` Job Object on Windows, so it dies with the server as a ConPTY terminal
  does). On macOS a `control` left behind by a server killed with `kill -9` keeps the pane at
  the client's size until the next `termote serve` reaps it.
- **`mux_zellij.go`** (`TERMOTE_MUX=zellij`, Linux and macOS, or the container; Zellij 0.45.0 or
  later, tested with 0.45.1; the last a first start picks): a Zellij session is a group, a Zellij tab is a
  tab, a terminal pane is a pane (plugin panes are not shown). Every running session of the user
  is listed, as with tmux; sessions kept only for resurrection (EXITED) are not, and a name that
  starts with `-` or is `help`/`options` is left out (logged once). Ids derive from the session
  name, so a rename outside Termote changes them (the PWA's selection falls back to another tab);
  a rename from Termote keeps the selection and drafts. The default session `main` is created when
  none runs (only by a full client, never by `peekSnapshot`), cannot be renamed, and closing it
  deletes it (the next load recreates it empty); closing any session from Termote deletes it, with
  no resurrection entry. Tabs can be reordered (`move-tab`, one step at a time); sessions cannot
  (501). Zellij lays out a new tab only with a client attached (upstream issue #5594), so a new
  tab in a session with no terminal and no Termote stream on it is 409 `no_client`. Selecting a
  tab is client-side, as on Herdr. `mux_zellij_cmd.go` runs the `zellij` CLI (ids, name checks,
  version, socket dir: `ZELLIJ_SOCKET_DIR`, else `$XDG_RUNTIME_DIR/zellij` on Linux, else
  `$TMPDIR/zellij-<uid>`); while sessions of another Zellij contract version run, creating a
  session is 503 `zellij_version_mismatch`. `zellij_client.go` holds Termote's own clients: a full
  stream is a `zellij attach` client in a PTY (Zellij draws its tab and status bars; a tab takes the
  size of the smallest client viewing it). A new client lands on another client's tab, so it is
  placed under a per-session slot by a keystroke bound to nothing (it becomes the client CLI
  actions act on), `focus-pane-id`, and a check that every other client stayed put; a user typing
  at that moment who got moved is moved back and the placement retried (503 `busy` after
  repeated tries; the PWA reconnects). The client is then switched to locked mode, so Zellij's
  mode keys do not act and the toolbar's Ctrl combos reach the pane (the user's own locked-mode
  bindings, such as the default Ctrl g, still do). A stream whose client leaves its pane (a click
  on another pane or tab inside it) is closed, and the PWA reopens it on its pane. Typed keys and
  Chat messages reach a pane only through such a client's PTY (the stream's, else a hidden one
  kept about 5 s), never through argv. `zellij_view.go` is the view-only stream (`zellij
  subscribe` on one pane: screen renders, no input). `mux_zellij_agent.go` finds the Chat view's
  agent and the Files root; `zellij_pane_pid*.go` finds a pane's shell only among the children of
  the process listening on the session's socket, by an exact `ZELLIJ_PANE_ID` (anything ambiguous:
  no Chat view). macOS 27 hides that variable for Apple's shells (`/bin/zsh`, `/bin/bash`), so on
  macOS a pane no environment names is matched by spawn order, checked against two pane listings and
  each pane's directory (`zellijMatchByOrder`; a running command pane, or any doubt, finds none). On macOS `lsof` names the socket by the path it was bound to, so a session
  renamed after it started has no Chat view until restarted; Linux follows a rename. At start
  `serve` warns in the log about a running Zellij server whose environment holds a `TERMOTE_*`
  variable (its panes inherit it; Zellij cannot unset it), and every process it starts drops
  `ZELLIJ`, `ZELLIJ_SESSION_NAME` and `ZELLIJ_PANE_ID` (keeping `ZELLIJ_SOCKET_DIR`).
- **`mux_hc*.go`** (`TERMOTE_MUX=hc`, native on Linux, macOS and Windows, never in a container;
  hc 0.1.16 or later; preferred on a first start): Termote is one more client of herdr-core, the core
  herdr-app talks to, and shows this machine's terminals in herdr-app's spaces, tabs and panes. `hc_conn.go` runs one
  `hc connect` child in framed mode (hc finds the core's socket or named pipe itself): typed RPCs,
  the events stream and each attach share it on credit-counted channels. `hc_autostart.go` starts
  the core only for a full client's page snapshot, or for `termote start` and `restart` (`backend_start.go`), as
  Herdr's autostart does. `mux_hc.go` follows
  the events and reads both layout documents (`doc.get`): herdr-app's and Termote's own
  `termote-layout`, whose `source` field says who keeps the layout, one choice per core
  (`hc_layout_source.go`, Settings; Termote unless it is `herdr-app`, known only once
  `termote-layout` was read on the current connection). `mux_hc_model.go` builds the snapshot: a
  terminal with a `herdr.space` label is a pane, grouped by `herdr.space` and `herdr.tab`. In
  Termote's mode (the default, whether or not herdr-app's document exists) Termote keeps the layout
  in `termote-layout` (`mux_hc_layout.go`, `mux_hc_layout_ops.go`): a split tree per tab (right or
  down, ratios, zoom) and the order of spaces and tabs, brought in line with the terminals on every
  read; names go to `termote.*` labels. The first read of a `termote-layout` never `seeded` makes it
  once from herdr-app's document (`mux_hc_layout_seed.go`: names, order, splits from the measured
  sizes), and herdr-app's document is never written. In herdr-app's mode Termote follows herdr-app's
  document (`Caps.PaneArrange` off); `mux_hc_doc.go` writes back only space and tab names and their
  order (`doc.set` over the version read, the source checked again after each write), and a new tab
  herdr-app has not adopted after `nameWait` (15 s) is placed in its space in herdr-app's shape, only
  while the document's version is the one read before the wait. Switching the source takes effect at
  once (snapshot, caps, each stream's layout key). A terminal without a `herdr.space` (`mux_hc_unlabeled.go`) shows
  in a tab of one pane: a helper right after its parent's tab, the rest in the group of other
  terminals (`~other`). A space is named as herdr-app names it (its name, else the git checkout
  or folder of its first terminal); a tab without a name is its position. New tabs, splits and
  closes are `terminal.run` with labels (herdr-app picks them up) and `terminal.kill`; in
  herdr-app's mode, zoom, swap, resize and pane names answer `unsupported`. Agent status, a
  blocked agent's kind and reason and its progress come from the program's own OSC 7501 report;
  `herdr.seen` is shared with every Herdr client
  (`mux_hc_seen.go`). An OpenCode run without `--session` gets its session from its 7501 records, bound to
  that process, confirmed by its service and kept in `termote.opencode` (`mux_hc_opencode.go`).
  `hc_stream.go` attaches a full client as a viewer that may type at the terminal's size, a view-only one
  with `observe`, and attaches again after the core restarts; in
  Termote's own layout the layout view drives each pane to its box, one driver per terminal (the
  last client to interact). `hc_restore_screen.go` reads and writes `restore_screen` in the core's
  `config.toml` for Settings.

**Pane layout** (`server/mux_pane_layout.go`, `caps.paneLayout`): `POST
/api/mux/panes/{id}/split|zoom|swap|resize` call the `Mux` methods `SplitPane`, `ZoomPane`,
`SwapPane` and `ResizePane`. The route checks every argument (a few fixed words, cells 1–50, a
`cwd` checked like a new group's) before a backend is asked, and every pane route answers a pane
that is gone with 404 `unknown_pane` (code that must tell uses `paneMissing(err)`). A backend or
version without an action answers 501 `unsupported`. The PWA sends no `cwd`: a new pane starts in
the pane's own directory. Per backend:

- tmux (`mux_tmux.go`; never psmux): `split-window -d` (the focus stays), `resize-pane -Z` with
  the zoom read from `#{window_zoomed_flag}` and `#{pane_active}`, a swap with the next or
  previous pane of the window by `swap-pane -d` then `select-pane` back (no wrap: 409
  `no_neighbor`), `resize-pane -L|R|U|D`. Zoom gives the pane the window's focus, for every client.
- Herdr 0.9.3 or later, not on Windows (`mux_herdr_layout.go`): `pane.split` with `focus:false`,
  `pane.zoom`, `pane.swap` with the neighbour in the strip's order (its `reason` mapped to 404 or
  409), `pane.resize` whose `amount` is a share of the tab, so cells are divided by the tab's
  width or height from `pane.layout`. Zoom focuses the pane in Herdr, for every client.
- Zellij 0.45.1 or later (`mux_zellij_layout.go`): `new-pane` through a hidden client on the
  pane (never the client a stream uses), which ignores `--cwd`, so a `cwd` other than the pane's
  answers 501; `toggle-fullscreen` from the listing's `is_fullscreen`; swap is `move-pane` or
  `move-pane-backwards`, which turns the tab's panes around one place (the strip keeps its order);
  resize runs `resize increase <dir>` once per 5 cells, at most 5 times. Zoom moves every client
  viewing the tab to the pane.

After a split the PWA picks the new pane only where it selects panes itself
(`caps.clientSideSelect`: Herdr, Zellij); on tmux the pane shown follows tmux's focus.

**Foreground process** (`server/mux_process.go`): each pane of the snapshot carries
`process: {name, cwd?}` when the backend can tell, and a tmux tab also carries `processes` for
every pane of its window (the snapshot holds only the active one), in pane order. The name is
the first word of what the OS reports (cut at whitespace, `=` or `:`, then after the last `/`),
at most 32 bytes, with control and format characters (zero-width, bidi) removed; argv and the
environment never leave the server. tmux fills it from one `list-panes -a` call
(`#{pane_current_command}`, `#{pane_current_path}`, each after its byte length from `#{n:}`,
with `-u` on tmux so the lengths match without a UTF-8 locale; on macOS a folder tmux does not tell,
because the first process of the pane's job has ended, is read from the job's other processes,
`server/tmux_folder_darwin.go`), read as a stream keyed by session
id and window index, never split into lines; a parse that stops drops the window it stopped in,
a window missing from a reply keeps its last names for 10 s (psmux sometimes prints nothing),
and a failure never fails the snapshot. psmux expands no `#{n:}`, so it gets a one-line-per-pane
format of its own (`psmuxPaneFormat`), `<nonce>|#{session_id}|#{window_index}|#{pane_index}|#{pane_active}|#{pane_current_command}|#{pane_current_path}`
with a random nonce per call: a line runs to the next line break followed by the nonce, so a line
break in a path the pane announced (OSC 7) cannot start a pane of its own, and the path, last, keeps
any `|`. A path with a control character is dropped (the pane keeps its process); a line not led by
the nonce, without 6 fields, or with a control character before the path stops the parse like a
bad length. Herdr fills it from
`pane.process_info` (the foreground group leader's `name`; `argv`/`cmdline` are not decoded)
through a cache apart from the snapshot cache: a name is fresh for 5 s, and a snapshot never
waits for a read: it serves the names already read (none on the first one after a start) while
stale ones are read in the background, one refresh at a time, 4 calls at once within 1.5 s; a
name whose reads have failed for 15 s is dropped, and an `invalid_request` (a Herdr without the
method; a closed pane answers `pane_not_found`) stops the calls, and serving names, for 5
minutes. The cwd comes from the pane's `foreground_cwd` (else `cwd`) in `session.snapshot`, so a
pane carries it with an empty name until its name is read (finishing a job finds the panes in its
worktree by it). Zellij fills it
from its pane list (the command's first word and the pane's cwd). herdr-core fills it from the
terminal's `foreground`; until the core has read that, a new terminal carries the folder it started in
with an empty name, so its repository is known at once.
The snapshot route refuses cross-site reads (`crossSiteRejection`), as the other pane reads do.
The PWA shows the names in the sessions list and the pane strip, and the close confirmations
add "Running: …"; the cwd is not shown.

## Communication Protocols

### Terminal WebSocket (`/api/mux/stream`)

```bash
Client → Server:
  - binary frame                      (input bytes)
  - {"type":"resize","cols":N,"rows":N} (text frame)
  - {"type":"drive","on":true|false}   (caps.driveSize: take over / give back the pane size)
  - {"type":"visible","on":true|false} (a full client has the pane on screen; hc writes herdr.seen,
                                        the others count it as a viewer of unseen turns)

Server → Client:
  - binary frame                      (output bytes)
  - {"type":"size","cols":N,"rows":N,"driving":B,"reason":R}   (Herdr)
  - {"type":"layout"}                 (Herdr, herdr-core: the layout or an agent of the pane's tab changed)
  - {"type":"exit","code":N}
  - {"type":"error","message":"..."}
```

The size frame comes before any output at that size. With Herdr it always carries `driving`:
`false` means the size is the desktop's and client resizes are ignored; `true` means the client
drives it, so its resizes reach the pane. `reason` (`taken-over` or `failed`) is only set when
driving stopped without the client asking. `?drive=1` on the URL opens the stream already
driving, so a reconnect does not start at the desktop size first. tmux ignores `drive`. The
PWA asks to drive only while its terminal shows: under another view (Chat) it gives the size
back, since Claude Code cuts a dialog taller than the pane (the tab row and the question scroll
off), and the Chat view could no longer read it. Under another view the terminal also keeps its
size (no fit, no resize sent): the view's input area below it grows with a dialog card, which
would otherwise shrink the pane until the dialog no longer fits, and the card would come and go.

A Herdr stream sends `{"type":"layout"}` to every stream of a tab whose layout changed (a split,
a close, a zoom, a resize, a swap of two panes of one size, which changes no size), once the
changes have held for 150 ms. It is sent too when an agent starts or ends in the pane (Herdr:
`pane_agent_detected` or `pane_agent_status_changed` for that pane; herdr-core: an agent appears
in or leaves a terminal of the tab, its turns excepted), so the Chat view comes and goes without
waiting for the snapshot poll. The PWA reads the snapshot again on it, or on a size frame
other than a stream's first. Clients that do not know the frame ignore it. tmux and Zellij learn
an agent only from the next snapshot.

The connection requires a same-origin/allowed Origin, a single-use token minted by
`GET /api/mux/stream-token` (30s TTL, consumed on upgrade), and `?pane=<id>` naming an
existing pane from the last snapshot. A client whose snapshot says `caps.role` `full`, or no role
(a server without sign-in), fetches one
token ahead after each stream opens (`utils/spare-stream-token.ts`): the next stream within 20 s
(a tmux session switch, the first stream of a layout view) opens with only its WebSocket
handshake. A stream refused before it opened with that token is retried once at once with a token
fetched then. A view-only device and a page whose caps are not in yet never keep one.

### Mux API (REST, JSON)

```bash
GET    /api/mux/snapshot          → {apiVersion, backend, caps, serverNow, groups:[{id,name,worktree?:{linked,branch?},meta?,tabs:[{id,key,name,active,processes?,panes:[{id,active,title,name?,agent?:{name,status,since?,sinceFirstSeen?},process?,meta?:[{key,value}]}]}]}]}   (meta: Herdr, not to a view-only client)
GET    /api/mux/overview[?pane=]  → {serverNow, panes:[{paneId,key,lastText?,lastTs?,branch?,changed?,changedTruncated?,usage?:{contextTokens,model?,contextWindow?,contextPercent?,exact},accountKey?,unavailable?:["transcript"|"changes"],cursor?}], accounts?:[{key,agent:"codex"|"claude",plan?,email?,state?,source?,windows:[{usedPercent,windowMinutes,resetsAt?,kind?,model?,label?}],updatedAt?}]}
GET    /api/mux/activity?after=   → {events:[{seq,ts,key,groupId,tabId,paneId,agent,from,to}], latest, oldest, reset?, serverNow} | 400 invalid_after
GET    /api/mux/activity/hold?mark=&ms=[&pane=]...[&jobs=1][&job=]... → {mark} once it is another mark or ms passed   (CLI local socket only, else 404)
GET    /api/mux/panes/{id}/agent/subagents → {nodes:[{id,type,description?,status:running|done|stopped|error,statusGuessed?,startTs?,endTs?,lastTool?,tokens?,depth,children}], truncated?} | 404
POST   /api/mux/tabs               body: {groupId, name}       → {ok, id}
PATCH  /api/mux/tabs/{id}          body: {name, key?}          → {ok} | 409 changed
DELETE /api/mux/tabs/{id}?key=                                  → {ok} | 409 changed
POST   /api/mux/tabs/{id}/select                                 → {ok}
POST   /api/mux/tabs/{id}/move     body: {index}               → {ok, id} | {error, code}   (caps.reorderTabs)
POST   /api/mux/groups/{id}/move   body: {index}               → {ok, id} | {error, code}   (caps.reorderGroups)
DELETE /api/mux/panes/{id}                                      → {ok}   (herdr, zellij; else 501)
PATCH  /api/mux/panes/{id}         body: {name}                 → {ok} | {error, code}   (caps.renamePane; "" clears)
POST   /api/mux/groups             body: {name, cwd}            → {ok, id} | {error, code}   (caps.groups)
PATCH  /api/mux/groups/{id}        body: {name}                 → {ok} | {error, code}
DELETE /api/mux/groups/{id}                                     → {ok} | {error, code}
GET    /api/mux/worktrees?groupId=                              → {repoName, worktrees:[{path?,branch?,linked,openable,groupId?,setup?}], branches} | {error, code}   (caps.worktrees; view-only: no path, no setup)
POST   /api/mux/worktrees          body: {groupId, branch, base, label}  → {ok, id, setup?} | {error, code}
POST   /api/mux/worktrees/open     body: {groupId, branch}      → {ok, id, alreadyOpen} | {error, code}
DELETE /api/mux/worktrees/{id}     body: {force, path, branch, closed?}  → {ok, teardown?} | {error, code}   (closed: a worktree no group shows, id a group of its repository)
GET    /api/mux/worktrees/{id}/nested-repos                     → {repos, total, cut} | {error, code}   (full client; repositories in ignored folders a remove deletes, names only)
GET    /api/mux/worktree-setup?groupId=                     → {repoName, entry|null, readOnly, serverPath, herdrPlugin, canGrant, defaults}   (caps.worktreeSetup, full client)
PUT    /api/mux/worktree-setup     body: {groupId, entry, updated}  → {ok, entry} | 409 worktree_setup_conflict {current}   (canGrant; DELETE: {groupId, updated})
GET    /api/mux/worktree-setup/suggest?groupId=&q=          → {files, truncated}   (ignored files, names only)
POST   /api/mux/worktree-setup/rerun body: {groupId, path, branch} → {ok, setup:{runId,state,hasCommands,warnings,timeoutSec}}   (canGrant)
GET    /api/mux/worktree-setup/runs/{runId}[/log]           → {runId, kind, state, exit?, warnings, ...} | text/plain
GET    /api/mux/worktree-setup/proposal                     → {id, repoName, entry, current, stale, expiresAt, canGrant}   (POST: local socket only; apply/DELETE: canGrant)
POST   /api/mux/panes/{id}/keys    body: {keys}                 → {ok}
POST   /api/mux/panes/{id}/scroll  body: {lines}                → {ok}   (caps.scroll or caps.altScroll, else 501)
GET    /api/mux/panes/{id}/text?lines=N                         → {text, lines, truncated, more, cursor?} | {error, code}   (caps.paneText; full only; cursor {col, row, atEnd}: tmux)
GET    /api/mux/health             → {status, apiVersion, backend, version, pid, install}
POST   /api/mux/logout             body: {}                      → 204   (sign-in on only, else 404)
POST   /api/mux/devices/pair       body: {role, name?, validFor?}  → {code, expiresAt, expiresIn, url, qr, validFor} | {error, code}   (full only; sign-in on, else 501; 400 invalid_validity, 403 full_needs_password)
GET    /api/mux/devices                                          → {devices:[{id,name,role,createdAt,lastUsedAt,current,validUntil,expired,pairedBy,pairedByName?}]}   (full only)
DELETE /api/mux/devices/{id}                                     → {ok, revoked:[ids]} | 404 unknown_device   (full only)
GET    /api/mux/push/key                                        → {publicKey} | 503 push_unavailable   (caps.push)
POST   /api/mux/push/subscribe     body: {endpoint, keys:{p256dh, auth}}  → {ok} | {error, code}
DELETE /api/mux/push/subscribe     body: {endpoint}             → {ok}   (unknown endpoint too)
GET    /api/mux/panes/{id}/agent/transcript?cursor=&before=     → {agent, sessionId, status, entries, cursor, before, reset}
       ?head=1: → {agent, sessionId, cursor} only, no entry read (a cursor to reply with)
GET    /api/mux/panes/{id}/agent/image?src=<part.image>          → the image bytes (PNG/JPEG/GIF/WebP) | 404 not_found | 429 busy
POST   /api/mux/panes/{id}/agent/message  body: {text, cursor, images?, at?, replaceDraft?, via?: "notification"}  → 204 | 202 (queued) | 409 input_has_draft {draft} | agent_blocked {prompt} | 403 shell_refused
POST   /api/mux/panes/{id}/agent/submit-draft body: {cursor, draft} → 204 | 409 draft_changed | input_not_ready | session_changed | 403 draft_cli_refused | 502 draft_not_submitted
GET    /api/mux/panes/{id}/agent/prompt                          → {prompt: null | {promptId, kind, title, body, options, steps, freeText, cut, held}}
POST   /api/mux/panes/{id}/agent/interrupt body: {cursor} → 204 | 409 agent_not_working | agent_blocked | agent_no_turn | interrupt_pending | session_changed
GET    /api/mux/jobs?all=1&workspace=                            → {jobs, readOnly, serverNow, canGrant}   (view-only: id, title, state, branch, live, updated)
       ?keptThrough=<the last list's keptThrough>: jobs not changed since come without prompt and note, marked kept (full clients; the PWA fills them in)
       ?listHash=<the last list's listHash>: → {unchanged: true, listHash, serverNow} while the list this client would get is the same (every role; events and pull requests count, serverNow does not)
POST   /api/mux/jobs                       body: {title, prompt?, note?, state?, pane?, createdBy? (socket), startedBy? (socket; "" clears), workspace?, worktree? (socket)} → 201 {job}
PATCH  /api/mux/jobs/{id}                  body: {title?, prompt?, note?, state?, pane?, startedBy? (socket; "" clears), worktree? (socket), updated (browser)} → {job} | 409 job_conflict {job}
DELETE /api/mux/jobs/{id}?updated=                               → {ok}
POST   /api/mux/jobs/runs/approve          body: {jobs: [{id, updated, digest, after?, shown?, checkSum?}]} (signed-in browser only) → {jobs} | 409 runs_refused {jobs: [{id, code}]}
POST   /api/mux/jobs/{id}/event            body: {kind, text?, lastTs?, cursor?, sig?, diff?} (socket only) → {job}
POST   /api/mux/jobs/{id}/grants           body: {kind: bash|edit, prefix?, minutes?} (signed-in browser only) → 201 {job, grant}
DELETE /api/mux/jobs/{id}/grants/{gid}     (signed-in browser only)  → {job}
POST   /api/mux/panes/{id}/agent/answer   body: {promptId, choice, via?: "notification"} | {promptId, delegated: true} (socket) → 204 | 403 answer_always_refused | answer_dialog_cut | answer_not_allowed | 409 delegation_out_of_scope {reason}
GET    /api/mux/panes/{id}/agent/commands                        → {commands: [{name, description, source, kind, argumentHint?}]}
POST   /api/mux/panes/{id}/agent/start    body: {kind, prompt?} → {ok, state: "starting", prompt} | {error, code}   (caps.agentStart; codex: caps.agentStartCodex)
GET    /api/mux/panes/{id}/agent/start                           → {kind, state} | 404 no_start
GET    /api/mux/panes/{id}/agent/history?agent=&cursor=          → {sessions: [{agent, id, title, titleSource, cwd, branch?, updatedAt, live?}], next?, truncated}
GET    /api/mux/panes/{id}/agent/history/search?q=&case=1&agent=&cursor= (full role) → {sessions: [{…a history row, matches, hits: [{id, role, ts?, text, ranges, open?}]}], searched, next?, truncated, titlesOnly?} | 429 busy
GET    /api/mux/panes/{id}/agent/history/{session}/transcript?agent=&before= → as agent/transcript | 404 session_not_found
POST   /api/mux/panes/{id}/agent/resume   body: {agent, session, where: tab|here, fork?} → {ok, tabId, paneId} | 409 session_live {tabId, paneId} (caps.tasks)
GET    /api/mux/panes/{id}/files/tree?path=&root=               → {root, isRepo, dir?, path, entries, truncated}
GET    /api/mux/panes/{id}/files/content?path=&root=&reveal=&encoding= → {root, path, size, text, hash, encoding, bom?, editable, notEditable?} | {…, previewable: false, reason} | {…, sensitive: true}
GET    /api/mux/panes/{id}/files/content?path=&root=&hash=1     → {root, path, size, hash} (never the contents, sensitive or not)
PUT    /api/mux/panes/{id}/files/content?root=  body: {path, baseHash, text, reveal, encoding?, saveAs?} → {root, path, size, hash, encoding, bom?} | {error, code, reason?, line?, char?}
POST   /api/mux/panes/{id}/files/create?root=   body: {path, reveal}           → 201 {root, path} | {error, code[, path]}
POST   /api/mux/panes/{id}/files/image?root=&dir=&reveal=  body: raw PNG/JPEG/GIF/WebP → 201 {root, path} | {error, code}
POST   /api/mux/panes/{id}/files/upload?root=&dir=&name=&reveal=  body: raw application/octet-stream (≤ 100 MiB) → 201 {root, path} | {error, code}
POST   /api/mux/panes/{id}/files/upload?…&check=1  body: {} (JSON)          → 200 {root, path} (the name it would get) | {error, code}
POST   /api/mux/panes/{id}/files/delete?root=   body: {path, kind, baseHash, reveal, permanent} → {root, path[, trashId, size, permanent]} | {error, code}
POST   /api/mux/panes/{id}/files/restore?root=  body: {trashId, reveal}         → {root, path} | {error, code}
GET    /api/mux/panes/{id}/files/trash?root=                    → {root, entries: [{trashId, path, kind, deletedAt, expiresAt, size, sensitive?}], truncated?} | {error, code}
POST   /api/mux/panes/{id}/files/trash/delete?root= body: {trashId}         → {root, trashId} | {error, code}
POST   /api/mux/panes/{id}/files/trash/empty?root=  body: {trashIds}        → {root, removed, failed} | {error, code}
POST   /api/mux/panes/{id}/files/changes/apply?root= body: {action, path, orig, hunk, baseHash, reveal, permanent} → {root, path[, trashId, permanent]} | {error, code}
POST   /api/mux/panes/{id}/files/rename?root=   body: {path, newPath, reveal}  → {root, path} | {error, code[, path]}
GET    /api/mux/panes/{id}/files/find?q=&root=&ignored=1&exclude=&fresh=1 → {root, isRepo, results, truncated, incomplete} | {error, code}
GET    /api/mux/panes/{id}/files/search?q=&root=&case=1&word=1&regex=1&files=&skip=&exclude=&fresh=1 → {root, isRepo, files, truncated, incomplete, skipped} | {error, code}
GET    /api/mux/panes/{id}/files/changes?root=                  → {root, isRepo, branch, entries, truncated}
GET    /api/mux/panes/{id}/files/diff?path=&orig=&staged=&root=&reveal= → {root, path, binary, conflict, truncated, sensitive, reason, hunks}
GET    /api/mux/panes/{id}/files/branch?base=&root=             → {root, isRepo, branch, base, mergeBase, commits, files, truncated} | 400 invalid_base | 404 base_not_found | 409 base_required | no_merge_base
GET    /api/mux/panes/{id}/files/branch/diff?base=&path=&orig=&root=&reveal= → as files/diff, for one file between the merge base and HEAD
GET    /api/mux/panes/{id}/files/blame?path=&hash=&root=&reveal= → {root, path, lines, commits, ranges, uncommitted} | {root, path, sensitive} | {error, code}
GET    /api/mux/panes/{id}/files/raw?path=&root=&reveal=[&side=old|new&staged=&orig=] → image bytes | {error, code}
GET    /api/mux/panes/{id}/files/download?path=&root=&reveal=[&check=1] → file bytes (attachment) | {root, path, size} (check=1) | {error, code}
POST   /api/mux/uploads            body: raw image (image/png|jpeg|gif|webp) → {id, path, insert}
```

`/uploads` (`caps.uploads`) saves an image on the host so an agent can read it by path: the
host clipboard is empty when the image sits on a phone. The PWA types `insert` (the path,
double-quoted when it holds a space) plus a space into the pane it was picked for, from the
toolbar's Attach key, an image pasted into the terminal, the Paste
key, a long press or Ctrl+Shift+V (each only for an image without text; with text, the text is
pasted). If the user moved to another
pane while it uploaded, nothing is typed: a toast offers to insert it into the current one.
Errors answer a JSON `code`: `unsupported_image` (415: not one of the four types, or bytes of
another type), `too_large` (413, over 10 MB), `busy` (429, two uploads already running),
`storage_full` (507), `uploads_unavailable` (503, no usable upload dir). Files live in
`os.UserCacheDir()/termote/uploads`, 7 days or until 200 MB (see Security Model).

The Chat view's composer uploads the same way (its image button, or an image pasted into the
box) and sends the ids as `images` in `agent/message`, at most 5; `text` may then be empty.
Each image puts an `[Image #n]` token in the box where the caret is; deleting the token removes
the image, removing the image removes its token. On send the tokens are cut out of `text` and
`at` gives each image's place, a UTF-8 byte offset into `text` in image order (none: every
image before the text; offsets not one per image, in order, on a character boundary → 400
`invalid_request`). Text starting with `!` still goes after every image, so it is never a shell
escape; a `/` command keeps its images in its arguments, as Claude Code runs it (its images are in
the `isMeta` row that expands it, which the transcript read lists on the command).
The server resolves each id in the store (an unknown one → 400 `invalid_request` with the bad
ids in `images`; no store → 503 `uploads_unavailable`), pastes each path on its own and waits
until the draft shows that many `[Image #N]` tokens (Claude Code and Codex both draw this for a
path pasted alone, not for a path inside other text). The text around the images is pasted in
turn, each part confirmed before the next (text after images alone gets a space first), and
the whole draft is confirmed before and after Enter. The request's time budget grows with the
number of images. When a step after the first paste fails, the box is cleared with one `C-c`
only if the same idle agent shows nothing but this request's paste (the code is then the step's
own, e.g. `paste_not_confirmed`); anything else answers 409 `partial_paste` and leaves the box.

The session history (`/agent/history`, `server/agent_history*.go`) lists the Claude Code and Codex
sessions whose recorded cwd is the pane's root (as Files finds it) or under it, read from the
server user's own Claude Code dir and `CODEX_HOME` (at most 2000 files per agent, 64 KB at each
end of a transcript), and OpenCode's root sessions in that folder or under it, from its service
(see OpenCode below), newest first, 30 a page; `live` names the pane that runs one now.
`/agent/history/search` looks for a phrase in what the user and the agent said in those sessions
(OpenCode's: in their titles only), newest session first: a reply covers what 3 seconds reach, and
`next` goes on. The words are read from the transcripts once and kept in memory (at most 64 MB,
dropped 10 minutes after the last search); a hit's `open` is a `before` of the transcript route that
shows it (`server/agent_history_search.go`, `server/agent_history_text.go`). An old
session's transcript is read through the same reader as the Chat view's. A Codex fork's rollout
holds only what is said after the fork, so its transcript is the parent's rollout up to the fork,
then its own (`server/agent_codex_fork.go`). `/agent/resume` types
`claude --resume <id>` (`--fork-session` with `fork`), `codex resume --no-daemon <id>`
(`codex fork --no-daemon <id>` with `fork`) or `opencode --session <id>` (a fork's new id, made
by the service, with `fork`) into a
new tab of the pane's group, or into the pane's own idle shell, as Tasks types a task
(`taskMux`; not on psmux); in a pane where Claude Code or Codex waits at its prompt, a session of
that agent and of its own dir is opened by sending it `/resume <id>` as a message (`resumeInAgent`;
Codex's TUI takes an id, `SlashCommand::Resume` with inline args, read in 0.130.0 and 0.172.0; the Chat view
follows the rollout it opens as below); a session running in a pane is never opened twice (409
`session_live`). The rules are in `docs/security-invariants/agents.md` (Tasks).

`/agent/start` (`caps.agentStart`: Herdr 0.8.2 or later, on Linux, macOS and Windows; tmux,
Zellij and hc where the agent is found under a pane's shell, not psmux) starts
Claude Code (`kind: "claude"`), Codex (`"codex"`, run as `codex --no-daemon`; only where Codex
has a Chat view, `caps.agentStartCodex`, else 501 `unsupported`) or OpenCode (`"opencode"`, run
as `opencode --session <id>` with a new id the server makes)
in a pane that shows only its shell, through Herdr's `agent.start`. Only `kind` and an optional `prompt` are read: the
arguments come from a fixed table, and a prompt (the agent's first message) is never typed: it is
written to a private file that the line Termote types itself reads back (on Herdr too, instead of
`agent.start`; bash, zsh, sh and fish, not on Windows, see `docs/security-invariants/agents.md`). The alias Herdr tracks the agent by is the server's (`termote-<kind>-<8 hex>`, one
retry on `agent_name_taken`). The pane is resolved before the pane lock (the one `message` and
`answer` take; a write waits for it at most `agentRequestMost` less its own bound, else 409
`input_busy`, so one over a machine ends before the hub's header wait); then a start of this server still running there answers 409 `starting`; a
pane whose foreground is not its shell alone, read again for up to 1.5 s, answers 409
`pane_busy` with nothing typed (on Windows Herdr never reports a program other than an agent or
the shell as foreground, so the shell must also have no child process, else a running `ping` or
`nvim` would read idle and the `C-c` would kill it; a shell with a long-lived child is never
idle; work running inside pwsh itself, a `.ps1` script included, still reads idle and is stopped
by the `C-c`, an accepted gap). Herdr keeps a start pending until its deadline even when the
command failed at once (not installed), refuses another start meanwhile, and lets an expired one
go only when it is read: the server reads `agent.get` on the pane id first, which releases an
expired one, and answers 409 `start_pending` with nothing typed while one is held. Otherwise the
server types `C-c` (clearing half-typed text, a
continuation prompt, a heredoc or a `read`), checks the shell again after 200 ms (409
`pane_busy`), then calls `agent.start` with a 30 s startup deadline. Herdr types the command
and answers at once, so the POST answers 200 `starting`; the PWA then polls the GET every 2 s,
which reads `agent.get` by the alias: `ready` (interactive), `blocked` (a first-run dialog),
`exited` (also when no agent was seen and the pane shows only its shell again 4 s after the
start), or `timeout` 35 s after the start, kept 60 s once final (a refused start leaves it). Other codes: 400
`invalid_kind`, 404 `not_found`, 501 `unsupported` (also Herdr's `unsupported_agent_kind` and an
older Herdr's `invalid_request` naming the method), 504 `start_unknown` (the `agent.start`
call timed out; the start is followed as if typed) and 500 `start_failed`. The Chat view is
offered on such a pane on every backend with `caps.agentStart` and holds the start composer: the first
message starts the agent with it as `prompt` (`pwa/src/components/start-composer.tsx`).
tmux, Zellij and hc have no `agent.start`: Termote types the line itself (`shellStarter`,
`server/agent_start_shell.go`), with the same checks as a resume in the pane (`IdleShell`, `C-c`,
`IdleShell` again, a supported shell, `TypeLine` with the arguments quoted for it), and follows
the start by pane id from what the Chat view reads: `ready` once the agent's process runs in the
pane, `blocked` when its status says so, `exited` when another agent or only the shell shows
again 4 s after the start.

`/worktrees` (`caps.worktrees`: Herdr 0.9.2 or later; tmux and psmux; Zellij; hc) is driven
from a group's menu. On Herdr it calls Herdr's `worktree.*`; on tmux, Zellij
and hc Termote runs git itself (`gitWorktreeMux`, `server/git_worktree_mux.go`) and opens or
closes the group through the backend's own `NewGroup`/`CloseGroup`: a group's worktree is the one
its first pane works in, a new checkout goes to `~/.herdr/worktrees/<repo>/<slug>` (hc, where
herdr-app keeps its own) or `~/.termote/worktrees/<repo>/<slug>` (tmux, Zellij; under
`/workspace` in the container), and git runs with hooks and, for the checkout, filters off. The
GET lists the worktrees of the group's repository (`worktree.list`, or `git worktree list`) and
its local branches, newest commit first, read by the server's
own git (`for-each-ref`, at most 500). The POST checks out `branch` in a new worktree, made from
`base` (empty: the current HEAD) when the branch is new; Herdr ignores the base of a branch that
exists, so that pair answers 409 `branch_exists` instead. A new name git keeps from being made
beside another branch (`test/x` while `test` exists, or the other way round: a branch name cannot
also be a folder of branch names) answers 409 `branch_clash`, before anything is made. `open` opens an existing linked
worktree (by its branch), never a branch without one. The DELETE carries the path and branch the
user confirmed and removes nothing unless the workspace still shows that linked checkout (409
`changed`); without `force` a worktree with changes answers 409 `dirty`, which the PWA asks
about a second time. Removing deletes the checkout (ignored files too; the panes end first with
`force`, and on Windows always, where Herdr also checks for changes itself) and closes the workspace; the branch is kept. With Termote's own git on Windows the delete waits for the closed groups' programs to let go of the folder and answers 409 `in_use`, nothing deleted, when one still holds a file there. Changes run one at a time (503
`busy` after a 5 s wait) and outlive the client for up to 60 s; past that the answer is 504
`unknown` (the change may still finish). On tmux, Zellij and hc the group closes before `git
worktree remove`, so a remove git refuses then leaves the checkout and the group closed. The
snapshot's `worktree` marks a group of a worktree group (`linked`: a linked worktree, else the repository's own checkout); its `branch`
is read from `worktree.list` in the background, at most every 10 s per repository and never on
the snapshot's own path, so it can be missing for a moment. On tmux, Zellij and hc the snapshot
route nests by git the same way (`gitNester`, `server/git_worktree_nest.go`): each group's first
pane folder is looked up in the background and cached for 10 s, so a group can show unnested for a
few seconds. As Herdr's sidebar draws them, the
snapshot lists a repository's linked worktrees right after its own checkout, whose id is their
`parent` (the PWA indents them under it); with the checkout not open they stay together where
the first one is. Only the snapshot is reordered: a move reads the backend's own order (hc's moves through the
nested view, so a linked worktree alone is 409 `linked_worktree`). See Security Model.

The worktree setup (`server/worktree_setup_*.go`) is kept per repository in the state dir, keyed by
the main checkout's real path, and changed only from the PWA by a browser that may give a grant; an
agent reads it or proposes one (`termote worktree-setup show|propose`, over the local socket). After
a create, still in the worktree slot, Termote copies the chosen files from the main checkout through
`os.Root` (never overwriting) and makes the symlinks, then runs the setup commands in the background
(`/bin/sh -c`, or Windows PowerShell; the worktree's variables, no `TERMOTE_*` or `GIT_*`; one
timeout for the block, which ends the whole process tree). `agents start --worktree` waits for them
before it starts the agent. Before the remove route and `agents job finish` remove a worktree, its
teardown commands run there; a failure never keeps it. Each run's output goes only to its own log
under the state dir, which a full client reads; the worktree list and the job ledger carry its
state.

`/move` reorders. `index` is the final 0-based position: for a tab, among its own group's tabs
(never into another group); for a group, among the groups that can move. It must be a JSON
integer with `0 <= index < n` (else 400 `invalid_index`, also when the list changed between the
server's read and the move); the current position answers 200 and changes nothing. The server
reads the order fresh for each move (Herdr: the view cache is dropped first) and turns the index
into the backend's call:

- Herdr (`caps.reorderTabs` and `caps.reorderGroups` from Herdr 0.8.0, not on Windows until
  checked there): `tab.move` with `insert_index` (a gap in the list before the tab is taken out:
  `index + 1` when moving down); `workspace.move_block` for a workspace, as Herdr's own sidebar
  drag sends it: the workspace followed by every other workspace of its repository (a worktree
  group moves as a block, packed), before the movable workspace now at `index` (none: the end).
  A linked worktree cannot move: 409 `linked_worktree`. Herdr ids never change. The snapshot
  lists tabs in Herdr's order (a tab's `number` is its creation number, not its position).
- tmux (`caps.reorderTabs` from the tmux _server's_ 3.2, read with `display-message -p
  '#{version}'` and cached once it parses; never on psmux, whose `move-window` ignores `-s`):
  one `move-window -b -t <window at index>` moving up, `-a` moving down, with `-d` only when the
  window is not the current one, so the current window stays current. tmux has no session order:
  the group route answers 501 `unsupported`.
- Zellij (`caps.reorderTabs`): `move-tab` one step at a time, the position read again after each;
  the tab keeps its id. Sessions have no order: the group route answers 501 `unsupported`.

A tmux tab id is a window index, and tmux shifts every window from the target to the first free
index: the moved window and that run get new ids, and the route answers the moved tab's new
`id`. Each tab therefore carries a `key` that never changes while the backend runs (tmux's
window id `@N`, Herdr the tab id). The PWA compares each snapshot's ids and keys: user-authored
state kept by pane id (a Chat draft, its attached images, an unsaved file edit, the Files and
Changes views with their open tabs, the last agent statuses notifications compare) moves to the
id its tab has now, the other caches of every shifted id (transcript, prompt, custom commands)
are dropped and read again, an open tab rename form or close
confirmation follows its key (and closes when the tab is gone), and the selection follows. Tab
close and rename send the key (`?key=`, `{name, key}`): tmux acts on `@N` only while it still
sits at the id's index, else 409 `changed` with nothing touched; Herdr compares the key with
the id. Without a key both routes behave as before. Deep links and other devices' saved
selections naming a shifted index open another tab afterwards, and keys typed on another device
within one poll of a move can reach the window that took the id (accepted). Moves run one at a
time (one slot, 503 `busy` after a 5 s wait) and outlive the client; other codes: 400
`invalid_tab_id`/`invalid_group_id`, 404 `unknown_tab`/`unknown_group`, 501 `unsupported`
(also a backend without the method). The PWA applies snapshot replies in request order, so a
poll sent before a move never shows the old order after the move's refresh, and ignores another
move until that refresh is in.

`caps.scroll` (Herdr): the stream only carries screen renders, so no history reaches the
xterm.js scrollback. The PWA turns the mouse wheel and the scroll buttons into
`/scroll` calls instead: `lines` rows back into the pane's history (negative: toward the live
screen, at most 10000 either way), clamped by Herdr. This moves the pane's shared view, so the
Herdr desktop scrolls with it; typing in the PWA returns it to the live screen first.
An agent that leaves no history in Herdr (Claude Code in fullscreen mode draws on the alternate
screen) gets SGR wheel reports instead, one per row and at most 50 per call; returning to the
live screen sends Claude Code's Ctrl+End. A pane without an agent is never sent wheel reports.

`caps.altScroll` (herdr-core): the stream carries the program's own bytes, so a plain shell
scrolls the xterm.js scrollback. A program on the alternate screen (Claude Code in fullscreen
mode) keeps its history itself, and the PWA has nothing to scroll there: while its xterm.js
shows the alternate screen and the program asked for mouse reports, a drag or the scroll buttons
go to `/scroll`, which types the same SGR wheel reports (one per row, at most 50) and Claude
Code's Ctrl+End to return to the live screen. The mouse wheel stays xterm.js's own: it reports
the wheel to such a program itself.

Zellij has no `caps.scroll`: a Zellij pane's viewport is shared by every client, so the mouse
wheel in the full stream scrolls through Zellij itself, for every client viewing that pane.

`caps.paneText` (tmux, not psmux; Herdr; Zellij `dump-screen --full`): `GET /text` returns the pane's plain text, `lines`
(1–5000, default 1000; else 400 `invalid_lines`) rows of history and the screen, wrapped rows
joined (tmux `capture-pane -p -J -S -N` on the exact window target, Herdr `pane.read` with
`source: recent_unwrapped`, `format: text`; an older Herdr's `invalid_request` → 501). A same-site
read (`crossSiteRejection`, as the snapshot) refused to a view-only client (403 `view_only`): its
role shows the screen, never the history. At most 2 MiB, the oldest lines dropped first at a line
boundary (`truncated`). `more`: the pane holds history rows past `lines` (tmux
`#{history_size}`, Herdr `pane.get`'s `max_offset_from_bottom`; `-S` counts rows, not joined
lines, so the line count cannot tell), never with `truncated`. Control characters other than tab and line feed removed, format
characters (bidi, zero-width) kept; `Cache-Control: no-store`. The PWA's Select text sheet reads
it, and falls back to the xterm.js buffer (the screen only on Herdr) on a view-only device or any
refusal.

`apiVersion` is bumped on every breaking change to this API; the PWA compares it with its own
build and reloads on mismatch. A health `version` other than the PWA's own (or a new service
worker waiting, `registerType: 'prompt'`) only shows a Reload banner, so an unsaved edit is never
lost to a reload; the reload tells the waiting worker to skip waiting first. `install`
(`release`, `homebrew`, `checkout`, `container`, `unknown`; the PWA reads a kind it does not know as `unknown`) names the update command Settings > About shows. The old `/api/tmux/*` paths and the `/terminal/` iframe route
are gone; `/terminal/` now answers `410 Gone` so a stale cached PWA bundle gets a readable
error instead of a broken page.

### Agent chat (`/api/mux/panes/{id}/agent/*`)

The PWA's Chat view is a second way to look at a pane running Claude Code, Codex or OpenCode,
offered when the snapshot reports `caps.agentChat` and the pane's `agent.name` is `claude`,
`codex` or `opencode` (`pwa/src/chat-agents.ts`; OpenCode: see OpenCode below). It is the same session as the terminal, not a session of its own:
nothing runs headless. Both agents take a message and a dialog answer under the rules in
"Writes" below, each with its own screen reader
(`agentScreenReaders`: `agent_claude_prompt.go`, `agent_codex_prompt.go`); `commands` lists
Claude Code's custom commands and skills, or Codex's skills (see Custom commands below).

Claude Code's questions (AskUserQuestion) can also arrive as data, beside the screen reader. Once a
signed-in browser turns "Claude Code questions" on in Settings, Termote adds three hook entries to the
`hooks` of Claude Code's `settings.json` (`claude_hook_install.go`, manifest in
`<stateDir>/claude-hook/manifest.json`): `PermissionRequest` and `PostToolUse` for `AskUserQuestion`, and
`Stop`, each running `<stableExe> claude-hook` in exec form (on Windows through PowerShell: exec form cannot spawn the `.cmd` launcher). The command (`cli_claude_hook.go`) relays the
event to `POST /api/mux/claude-hook` over the local socket; the server holds a `PermissionRequest` of
exactly one Claude pane's session (`claude_hook.go`) and, while it is held, `agent/prompt` gives a card
built from its JSON (`agent_claude_hook_card.go`: one question a `select`/`multiselect` card, several a
`form`), whatever the screen shows. `agent/answer` sends the answer back as the hook's output, keyed by
each question's words as the terminal sends them; no key goes to the pane. The terminal draws its own
dialog all along: answered there first, the `PostToolUse` releases the request and the card falls back
to the screen. A release (Esc, the hook's timeout, `Stop`, another session, 24 h) prints nothing, which
leaves Claude Code's dialog as it was. Permission dialogs stay on the screen reader. Routes:
`GET /api/mux/claude-hook/state`, `POST /api/mux/claude-hook/settings`. Invariants:
[`security-invariants/agent-chat.md`](security-invariants/agent-chat.md), Claude Code questions through its hook.

The snapshot lags an agent's start and exit: on tmux a pane's process walk is cached for 3 s
(`agentTreeTTL`), so a Claude Code that just started runs before its agent is reported; on Herdr
the foreground process name is cached for 5 s (`herdrProcFresh`) and read again in the background, so one that just quit still
names the pane's process while its agent is gone. Neither moment offers the Chat (the pane runs
no agent and no shell to start one in), so a pane that offered it keeps offering it for
`CHAT_HOLD_MS` (6 s, `pwa/src/hooks/use-chat-hold.ts`), reading the snapshot every second
meanwhile. The Chat shows a neutral line until the snapshot catches up; a hold never carries over
to another pane.

**Finding the session.** Herdr reports the session id itself (`agent_session` on the pane;
`herdr integration install claude` must have been run). Herdr does not expose the pane's
process, so there is no start-time check, and the transcript is looked up in the config dir of
a Claude Code started by the server's user (the server's own `CLAUDE_CONFIG_DIR`, else
`~/.claude`). On tmux, psmux and Zellij (whose pane shell is found as in Mux Backend) the
server walks the process tree under the pane's shell (at most 6 levels, 256 processes) and takes the first
process with a session file `<claudeDir>/sessions/<pid>.json` in its **own** Claude config dir
(`CLAUDE_CONFIG_DIR`, else `~/.claude`, read from `/proc/<pid>/environ` on Linux) whose
`procStart` matches the process's real start time, and on Linux whose `pidDomain` matches this
pid namespace. Claude Code never removes those files, so a file alone proves nothing: a dead
session's pid can be reused by another process. On Windows (psmux, hc) `CLAUDE_CONFIG_DIR` is read
from the process's PEB environment block, else `%USERPROFILE%\.claude`. tmux pane ids in these routes are the
window's active pane: a split window chats with the pane that has focus. Reads and writes go to
tmux's own pane id (`%N`, unique on the server, which stays on its pane) on tmux, and to the
window (`$N:i`, from psmux's reply rather than the client's id, so one window has one pane lock)
on psmux, which numbers panes per session: every session has a `%1`, and `-t %1` reaches the
most recent one. On psmux the target follows the window's focus; the process, session and
screen checks before each write still apply.

Claude Code writes its transcript only with a session's first message. Until then
`transcript` answers an empty conversation (`reset`, no entries) whose cursor names the session
with no file, so the Chat view can send that message; the read after it finds the file under
another identity than the cursor's and starts over.

**Finding a Codex session.** Only a Codex TUI run with `--no-daemon` writes its own rollout. By default a shared
`codex app-server --managed-daemon` writes the rollout of every pane, outside every pane's
process tree but the one that started it, and Herdr's hook runs in that daemon and reports the
session to the wrong pane: such panes have no Chat view on either backend. On tmux the walk
above also takes a process as Codex when all of these hold: its executable is named `codex`
(`/proc/<pid>/exe` on Linux, the exec path in `kern.procargs2` on macOS), checked before any of
its files are listed, so a pane without Codex costs no fd scan; its argv does not contain
`app-server`; it holds open **for writing** (`fdinfo` flags on Linux, `lsof` on macOS) a regular
file `rollout-*-<uuid>.jsonl` that resolves inside `<CODEX_HOME>/sessions`, with `CODEX_HOME`
read from its environment (else `$HOME/.codex`); and the file has
`session_meta.thread_source` `user` (sub-agent threads are skipped). After `/new` and `/resume`
the process holds several such rollouts (Codex 0.167.0 keeps the old ones open): `/new` opens
the new thread's rollout at its first message, `/resume` opens the resumed one again on a new fd
or handle and writes nothing until the next message. `pickCodexRollout`
(`server/agent_proc_codex.go`) compares each lookup with the previous one of the same process
(pid and start time, remembered per process; gone processes are forgotten when 256 are kept):
the one file on a new fd or handle wins, then the file written last among those written since
(size or last write time; a tie goes to the file picked before), then the file picked before
while it is still held. Anything else (no previous lookup, as after a server restart, several
files on new opens, the pick gone) cannot tell a resumed thread from the one written last, so no
file is picked and the pane has no Chat view until Codex writes again: a message sent from a
wrong pick would reach another thread. Herdr reports the session id
(`herdr integration install codex`); the server accepts it only when a process among all of the
host's passes the same checks holding that very rollout, and takes `CODEX_HOME` from that
process. Herdr's hook reports a thread reached with `/new` or `/resume` only at its first
message, so the pane shows the rollout that process is on now by the same rule, and the id as
Herdr reports it only when the process's rollouts cannot be told apart; a pane whose hook once
ran in a daemon can name another pane's session. A Codex started with `codex resume` gets no
session id from the hook until its first message (Herdr 0.9.5, Codex 0.169.0), so when Herdr
says a pane runs Codex but names no session a process holds, the pane is looked up as on tmux:
the Codex under its `shell_pid` (`pane.process_info`, `paneCodexSession`), with the same checks. On Windows (psmux, Herdr) the files a
process holds come from the system handle table (`NtQuerySystemInformation`
`SystemExtendedHandleInformation`, cached 1 s): File handles with write or append access of a
`codex` process the server's user can open are duplicated with `FILE_READ_ATTRIBUTES` only and
checked again in a table read after the duplicate (the cached one can be 1 s old), the
path taken from `GetFinalPathNameByHandle` (drive letters only, never UNC), the identity from
`GetFileInformationByHandle` (volume serial and file index); the argv from
`NtQueryInformationProcess`, `CODEX_HOME` from its PEB environment block, else `%USERPROFILE%\.codex`. Any failure or a listing
past 2 s gives no session; an elevated Codex cannot be opened, so it has none either (expected,
not checked live). On tmux, a Codex found
in a pane without such a rollout is logged once per run (usually a Codex before its first
message or in daemon mode), so a Codex update that moves its files does not go unnoticed. Checked with Codex 0.159.3, and
on Windows with 0.162.0 (psmux, Herdr).

The rollout read is the file that process holds: its resolved path and file identity
(dev:inode) are recorded when it is found, and `transcript` refuses a file whose identity
changed. Entries come from `event_msg` `item_completed` rows, one per `TurnItem` variant of
`codex-rs/protocol` (`codexItemTypes`: messages, reasoning summaries, plans, commands, file
changes, MCP, dynamic and extension calls, image views and generations, web searches, subagent
calls and activity, hook prompts, reviews, compactions). A legacy-mode rollout writes events in
their place (`user_message`, `agent_message`, `agent_reasoning`, `patch_apply_end`,
`mcp_tool_call_end`, …: `codexLegacyItems`), read as the matching item. `turn_aborted` and
`thread_rolled_back` show as notes. The messages Codex adds for the model (`response_item`) are
never shown. `scripts/codex-chat-items.sh` (`make codex-chat-items`) compares these lists with the
Codex source at the installed version and with the local rollouts. The tmux status reads back from the end to the latest of `task_started` (working),
`task_complete` or `turn_aborted` (idle); it is never `blocked`, since the rollout does not record
an approval request (so a dialog is never answerable on tmux, see Writes). `thread_settings_applied` is skipped: Codex writes it for a model change in
the middle of a turn as well as for a resume. A `task_started` written more than 5 s before the
Codex process holding the rollout started (`codexStartSlack`) is a turn a killed Codex never ended, so a resumed
session reads as idle (`codexStatus`); the scan remembered per rollout keeps the row's time, not the
answer, since two processes can hold one rollout. The start is `procStart` as wall time
(`procStartWall`): on macOS `ps`'s `lstart` and on Windows the creation FILETIME are wall times already; on
Linux it is clock ticks since boot, added to the boot's wall time. That one moves when the clock is
set while Codex runs (a WSL VM after the host slept), so the server keeps each move it sees and
takes the earliest since the process started; on macOS and Windows it takes off all the clock was
set back since the server started (`bootClock`, `server/agent_proc_clock.go`). Where the start cannot
be told (a Codex older than the server among them, as the clock may have been set before that), the
turn reads as working until the next one ends. Herdr reports its own status.

**Transcript.** `<claudeDir>/projects/*/<sessionId>.jsonl`, with `sessionId` a UUID and the
resolved path inside that config dir. The path a search found is kept per config dir and session and checked again on
each use (resolved inside the config dir, a regular file), so the project dirs are listed once per session, not
on every read; a session with no file yet is searched for each time. Reads are incremental from a signed `cursor` (a position
in one file), or backwards with `before`; lines over 2 MB are skipped and image blocks are
dropped from the entries. When the cursor names another session or a file that was replaced,
the server reads the end of the current file again and answers `reset: true`: the entries
replace what the client holds (a `/clear` or a resume changed the session). Reads are shared
between clients through a 500 ms cache per pane.

**Custom commands.** `commands` lists the slash commands and skills the Chat composer
suggests after `/`, next to Claude Code's built-ins (a static list in the PWA,
`pwa/src/utils/slash-commands.ts`). It reads `.claude/commands/**/*.md` and
`.claude/skills/*/SKILL.md` under the pane's root (the Files view's root; none on a backend
without pane directories, or a root in a denied dir), then `commands/` and `skills/` in the
session's Claude config dir, each opened as an `os.Root`, so a symlink leading out of it is not
followed. A file that is itself a symlink is never read (inside the root it could still name
`.env`), symlinked dirs under `commands/` are not walked, and a file the files routes would
refuse (a denied dir, a sensitive name) is skipped. A command in a subdirectory is named `dir:name`; a skill takes its front matter `name`,
else its directory, and one with `user-invocable: false` is left out. Only the first 8 KB of a
file is read, for the front matter `description` or else the first line, clipped to 200
characters, and for `argument-hint`, clipped to 300 (`argumentHint`, which the composer shows in grey
after a message that is only `/name` and a space): the body never leaves the server. A top-level entry of `skills/` that is a symlink to
a dir is followed when its target resolves inside the config dir, the pane's root or the server
user's `~/.agents/skills` (where skill managers install): the target is opened as an `os.Root`
of its own and only its `SKILL.md` is read, a regular file and not a symlink.

On Windows a directory junction (a mount-point reparse point, which Go reports as irregular, not
as a symlink) in `skills/` is followed under the same rules. Every containment check of these
routes (the allowed dirs, linked skill dirs, the plugins base, `installPath` and `projectPath`)
compares real paths from `GetFinalPathNameByHandle` (`resolveLinkedDir`), because since Go 1.23
`filepath.EvalSymlinks` leaves a junction unresolved. Other reparse tags are never followed; a
junction's own target must be a drive-letter path (not UNC, `\\?\`, `\\.\`, a volume GUID) before
anything follows it. A resolved path not on a drive letter is refused, so an allowed dir on a UNC
share or a mapped network drive (it resolves to UNC) no longer follows links into it. Accepted
gap: a chain through a real symlink to a UNC path is opened by Windows before that refusal (an
SMB connection, as the symlink path already did); creating such a symlink needs symlink privilege
or Developer Mode.

Plugins add a third source, `plugin`, after the user's. `<config dir>/plugins/installed_plugins.json`
gives each `<name>@<marketplace>` its installs; `enabledPlugins` in the config dir's
`settings.json`, then the project's `.claude/settings.json` and `.claude/settings.local.json`,
turns it on or off (a later scope wins). An install made for another project (`projectPath`) does
not count, and an `installPath` is opened (as an `os.Root`) only when it resolves inside
`<config dir>/plugins/`: no path taken from the JSON is followed elsewhere. A plugin's
`commands/**/*.md` and `skills/*/SKILL.md` are named `<plugin>:<name>`; a symlinked skill dir in
it may only lead elsewhere in the plugin. The JSON files sit at fixed paths and may be symlinks
(dotfile managers link `settings.json`); only `enabledPlugins`, `installPath` and `projectPath`
are read from them. At most 50 plugins and 500 entries in all; a JSON file over 1 MB or not
valid is ignored, which leaves the project's and the user's commands.

At most 500 entries per dir and 5000 dir entries looked at, `commands/` walked 4 levels deep; a
name met twice keeps the first (project, then user, then plugin). It is a GET, so it checks
`Sec-Fetch-Site`/`Origin` itself like the files routes, and answers 404 without an agent session.
Results are cached 5 s per root and config dir.

For a Codex pane (`server/agent_commands_codex.go`) `commands` lists skills only, which the
composer suggests after `$` at the start of any word (Codex runs `$name` anywhere in a message;
`/` there offers Codex 0.162.0's built-ins, a static list next to Claude Code's). It follows
how Codex 0.164.0 loads skills (`codex-rs/ext/skills`). The roots, in Termote's order:

- `project`: `.codex/skills` and `.agents/skills` of the pane's root, then, when the root is a
  repo holding the pane's directory (`filesRoot.Dir`, which settles with the root), of each dir
  down to it, top down (at most 32; none at or below a `.git`). Codex's trust in the project is
  not looked at: Codex reads these dirs either way, trust only gates its config and hooks.
- `user`: `skills/` in the session's `CODEX_HOME` and the server user's `~/.agents/skills`.
- `system`: `CODEX_HOME/skills/.system` (bundled with Codex, unless `[skills.bundled] enabled =
  false`) and `/etc/codex/skills` (never opened on Windows, where it is not an absolute path).
- `plugin` (`server/agent_commands_codex_plugins.go`, as Codex loads plugins,
  `codex-rs/core-plugins`): the plugins `CODEX_HOME/config.toml` enables (an entry's `enabled`,
  else `[plugins._default]`, else on; `[features] plugins = false`, a file that does not decode or
  an entry of the wrong type turns them all off; the `openai-*` marketplaces are left out), each
  from its active version under `plugins/cache/<marketplace>/<name>/` (`local`, else the highest
  by semver, else bytewise), with the namespace and skill dirs of its manifest (a root
  `plugin.json` with an Agent Plugins `$schema`, then `.codex-plugin/`, `.claude-plugin/`,
  `.cursor-plugin/`).

The repo root's dirs come first, then the user's, the system ones, the dirs below the repo root
and the plugins; a name met twice keeps the first, except that a plugin's skill wins, so a dir
further down (a vendored dependency) cannot stand in for a skill of the repo or the user. Codex
itself keeps every skill of a name.

Each root is walked as Codex walks it (`walkCodexSkills`, `server/agent_commands_codex_walk.go`):
breadth first, each dir read whole and sorted, a `SKILL.md` up to 6 dirs down (the root's own
too) and on below it, hidden dirs left out; an Agent Plugin's dirs one level only. A symlinked
dir is followed through an `os.Root` of its target, only into the dirs of its scope and never into
`CODEX_HOME/plugins` or `.system`; the system root follows none. A skill under a plugin manifest
(`.codex-plugin`/`.claude-plugin`/`.cursor-plugin/plugin.json`, in the root, below it, or above it
up to the dir the root belongs to) is named `<plugin>:<skill>`; a plugin's own skills keep the
plugin's namespace. Each `SKILL.md` is read as Codex parses it (`codexSkillMeta`): front matter
between `---` lines and a description are required, the body never stands in, names are
`[A-Za-z0-9_:-]` of at most 64 runes (129 with the namespace), and `user-invocable` is a Claude
Code field Codex ignores. Each root has 2000 dirs and 20000 entries (every project root sharing
one budget, each plugin its own), a reply 2000 skills, and the whole listing 2 s, after which
what was read is returned.

`config.toml` is decoded once (`server/agent_commands_codex_config.go`) into plain values, keys
matched exactly as serde matches them. Its `[[skills.config]]` rules turn skills off by name or
by `SKILL.md` path, applied in order before names are deduplicated, as
`resolve_disabled_paths` does, so another skill of the name still shows; any value of the wrong
type, or more than 1000 entries, and no rule applies.

Codex's custom prompts (`CODEX_HOME/prompts`) are not read: Codex 0.162.0 no longer has them. Not
looked at either, so the list can differ from what Codex runs: a project's `.codex/config.toml`,
profiles, `-c`, `project_root_markers`, a skill's `agents/openai.yaml` (`policy.products`), YAML
that does not parse beyond a name or description set twice, front matter that closes past
the first 8 KB, and a namespace manifest that is a symlink or larger than 1 MB (Codex reads
both). Cached 5 s per root, pane directory and `CODEX_HOME`, apart from
Claude Code's.

**Writes: only on positive evidence.** The two POST routes pass the Host allowlist, auth and
`writeGuard` like every other write. Each then takes a lock on the pane, re-reads the session
bypassing every cache, and checks it is still the process and session the client saw; anything
else is refused and sends nothing:

| Code                      | Status | Meaning                                                                                |
| ------------------------- | ------ | -------------------------------------------------------------------------------------- |
| `session_changed`         | 409    | The pane runs another session now (the client's `cursor` names the old one)            |
| `target_changed`          | 409    | The agent is no longer in this pane, or its process, session or rollout changed        |
| `input_has_draft`         | 409    | The input box holds text that is not this message (typed in the terminal)              |
| `agent_blocked`           | 409    | The agent waits on a dialog (its status, or a card on its screen); `prompt` names it   |
| `input_not_ready`         | 409    | Not an input box: copy mode, a screen it cannot read, an agent not ready               |
| `paste_not_confirmed`     | 409    | The pasted text did not show in the input box; Enter was not sent                      |
| `delivered_not_submitted` | 502    | The text is in the input box but was not submitted; check the terminal                 |
| `prompt_changed`          | 409    | The dialog on screen is not the one the client answered; the reply carries the new one |
| `prompt_expired`          | 409    | The `promptId` was already used, is unknown, or is older than 60 s                     |
| `answer_not_confirmed`    | 502    | The key was sent but the dialog is still open                                          |
| `held_same_dialog`        | 502    | A held message was answered, and an identical dialog shows: a second one, or the first |
| `text_not_confirmed`      | 502    | A typed answer did not show in the free-text option, or was not submitted              |
| `invalid_choice`          | 400    | `choice` is not one of the dialog's options                                            |
| `invalid_text`            | 400    | A typed answer is empty or holds a control character (a newline or tab included)       |
| `text_too_long`           | 413    | The text is over 16 KB (a typed answer: 1 KB); the reply carries `limit`               |
| `invalid_request`         | 400    | The body is not the JSON the route expects                                             |

`message` pastes the text (bracketed paste, through a named tmux buffer or Herdr's writer) only
when the screen shows an empty input box, waits until the text shows in it, checks the session
again, then sends Enter. A box that already holds this very message as text, left by an earlier
send whose paste showed only after `paste_not_confirmed`, is submitted as it is, without a second
paste; any other draft is refused `input_has_draft`, unless the body carries `replaceDraft: true`
(the Chat view's "Clear it and send" on that refusal): the server then clears the box with C-c,
only for an idle agent, and sends the message once the box shows empty. A working agent (status `working`) still shows its input box and takes
the message into its own queue, read when it is ready (Claude Code 2.1.310 shows "Press up to
edit queued messages" in the box, read as empty): the route then answers 202 instead of 204, and
the Chat view shows it waiting (OpenCode, whose queue is not read: the composer says it is queued). `GET .../agent/prompt` also returns `queued`: the
messages waiting in the agent's queue, read off its screen (`server/agent_queued.go`: Claude Code's
`❯` blocks on a background above the "… to send now" row, Codex's rows under "Queued follow-up
inputs"), which the Chat view shows at the end of the conversation until the transcript has them
(`pwa/src/components/chat-queued.tsx`). A message (no built-in or unknown command, no `!` line; the agent's own command or skill is one) leaves the composer's box, its images too,
the moment it is sent and shows at the end of the conversation at once, its images from the composer's previews ("Sending…" only if the send takes over 0.6s),
then the agent's working row, until the transcript has a user message after the one last when it was sent; a refused
send puts the box and its images back, a queued one moves to the queue (`pwa/src/utils/chat-outgoing.ts`). A `blocked` agent is still refused. On psmux `paste-buffer -b` finds no buffer (3.3.8), so `Paste` types the
bracketed paste (`ESC[200~` … `ESC[201~`, LF sent as CR) as hex bytes through `send-keys -H -t
<exact target>`, in chunks of at most 4096 bytes cut at rune starts (`send-keys -l` turns a line
break into the text `\n`); a chunk failing after the first, or the first cut short by the
deadline, is followed by a best-effort end marker (never split across chunks), so the program does
not stay in paste mode. Accepted gap: unlike tmux's single paste-buffer write, psmux types the
paste in up to 5 `send-keys` calls (about 0.2 s each), so stream input from another device can land
inside it, and an agent exiting between chunks leaves the rest typed into the shell.
The wait for the text to show is 2 s plus 6 ms a character, at most 30 s, for Codex and for every
agent on psmux (Claude Code on tmux and Herdr keeps 2 s), polled as before. For those agents the
poll then goes on while the draft in the box keeps changing (a change within the last 2 s), up to
2 s plus 20 ms a character, so a long paste or a loaded machine is waited for and a stalled paste
still fails closed (#410); the route's time budget and read deadline grow with that limit.
The text is at most 16 KB (UTF-8 bytes; the body 64 KB), with control
characters other than newline and tab removed, so it cannot end the paste early.

**Why not Herdr's `agent.prompt`** (#359, tested against Herdr 0.9.5 with Claude Code 2.1.314).
On Herdr, `message` keeps the paste above rather than `agent.prompt` + `agent.wait`:

- `agent.prompt` writes the text and Enter as one submission and refuses only an agent whose
  Herdr status is `blocked` (`agent_blocked`, nothing written). A draft in the box is not
  refused: with `DRAFT-AAA` typed, the agent received `DRAFT-AAA <text>`. Checking the box
  before the call leaves a window in which someone else's typing is submitted with the
  message; the paste path sends Enter only once the box shows exactly the pasted text.
- `wait` with `until: ["working"]` confirms a prompt sent to an idle agent (about 0.5 s;
  `agent_prompt_stalled` after 5 s), but returns at once for an agent already working, so it
  proves nothing for a queued message and cannot tell 202 from 204. Without `until` it waits for
  the turn to end and times out on a long one.
- It always sends Enter, so it cannot queue with Codex's Tab (`agentQueueing`), and it takes no
  images.

Worth revisiting if Herdr's `agent.prompt` gains a refusal for a non-empty input box.

**Codex writes.** The same routes, with these differences. The pane lock is keyed by the pane's
backend address alone, so two agents in turn on one pane share it. `sameAgent` also compares
the rollout (resolved path and dev:inode), so a Codex that moved to another rollout is
`target_changed`. The screen reader (`server/agent_codex_prompt.go`, checked against recorded
screens of Codex 0.159.3 and 0.160.0 on tmux and Herdr, `server/testdata/codex/screens`) draws
no frame to lean on: the composer is a `›` row at column 0 not in reverse video, with at most
four footer rows under it. A message is sent only onto an empty composer (Codex's faint
placeholder counts as empty), with status idle, done or working. While Codex works (its status,
or, since the rollout lags, a working line `• Working (… esc to interrupt)` in the rows above the
composer, read right before the key and above the "Queued follow-up inputs" block) the message
is submitted with Tab, which queues it for after the turn; Enter would steer the running turn.
A `/` command is refused while Codex works: Tab would take the popup's pick instead; one that
Codex started working on between the first check and the key stays in the composer, unsent
(`delivered_not_submitted`). The paste must show in the composer before Enter:
for a paste over 1000 characters Codex shows `[Pasted Content N chars]` instead of the text,
and that token is matched against the text's length. A dialog-like text the model printed above
the composer is never a dialog: an approval dialog is recognised only with its footer ("Press
enter to confirm or esc to cancel") as the last row, a known title (run a command, make edits)
with no row at column 0 between it and the numbered options, and every option ending in the key
Codex shows for it. If a second approval title sits in that stretch, the rows above the title
reach the top of the screen without a row at column 0 (the dialog's top may have scrolled off),
or the options do not parse, the card is read only (`unsupported`). The body is sent whole, as
for Claude Code.

Who may answer is decided by `dialogStatus`: the agent's own status must say a dialog is open.
On Herdr it reports `blocked`, so an approval card has options and a single-use `promptId`;
`answer` sends the option's digit, or Escape for `"cancel"`. On tmux the rollout records no
approval request, so the status is never `blocked`: `AgentSession.DialogsReadOnly` makes
`prompt` answer `unsupported` with no options and no `promptId` (the PWA shows "Answer this
dialog in the terminal."), and `answer` has nothing to consume. Other Codex dialogs (model
picker, rate-limit prompt, …) are always read only, on either backend. A list, picker or other
dialog screen (`/model` and its effort step, a rate-limit or new-model prompt) has a selected
numbered `› N.` row, the options after it numbered on, and a footer of key hints such as `enter
select · esc back` or `enter/esc confirm · ^c quit` as the last row or two; herdr draws that row in
colours, not reverse video. It reads as a read-only dialog, never as a composer draft (a typed
`1. foo` has the composer's hint rows under it instead), so `/model` is confirmed submitted and a
message onto an open dialog gets 409 `agent_blocked`.

`prompt` reads the screen and recognises the dialog anchored at its bottom: `permission`, a
single-choice `select` (at most 9 options), a `multiselect` tab, or `unsupported` for anything
else, which the PWA shows read-only with a way to the terminal. A Claude Code menu that is neither
(numbered options under `❯`, a footer of only the keys that move, pick with Enter and cancel, such
as `enter to confirm · esc to cancel`) is a `select` picked with the arrows and Enter, also when
Claude Code draws it over its input box (an onboarding nudge), where it leaves its status idle (the
server reports that agent `blocked` all the same, `agentAPI.menuBlocked`); the
CLI never picks its option that stops it asking ("Don't show again"). A message from another
session that Claude Code holds is a `held` card (`{from, reason, truncated, deliver}` beside the message in
`body`), its agent `blocked` the same way; only a signed-in browser delivers it, and the CLI is not shown it
(`server/agent_claude_held.go`). A question keeps its buttons,
"Chat about this" included; its free-text option is not one of them. That option is the last
one above "Chat about this": its label is "Type something" (drawn faint under the pointer, so
text typed to read the same is not taken for it) until text is typed into it, then the text,
wrapped onto the rows below it. With the pointer (`❯`) on it a digit is typed into the text
instead of picking an option, so the question is `unsupported` until the pointer moves off it.
A tab is `multiselect` only when every option but "Chat about this" has a box. The body and
every option's detail are sent whole, never cut (the dialog search, `claudeMaxDialogRows`,
bounds them), so the card can show all a dialog asks. The dialog's top edge is a rule at column
0: a rule inside a command (a heredoc's separator) is indented, so it is never taken for the edge
and the card never starts partway through the command (the end of a long row that goes on at column 0,
as Claude Code before 2.1.235 can draw, is told from the edge by `dialogEdge`). Claude Code 2.1.288 draws a command's rows
behind a `│`, a file's behind its line number and a carriage return in a file as `�`, and refuses a
Bash command holding a control character, so neither a wide character nor a carriage return puts
a rule at column 0 (recorded on tmux and Herdr). A dialog taller than the pane (a long file to
create, a long command) has its top edge and title above the screen and in no history (Claude
Code 2.1.319 on Herdr 0.9.5): with no rule at column 0 anywhere above the footer, the screen's
first row is inside the dialog, and only a `permission` dialog is read that way, its question as
the title and every row the screen shows above it as the body, after a `…` row saying the card,
like the terminal, does not show the dialog's start. In a narrow pane Claude Code can draw `3. No`
over the last row of a wrapped path above it without clearing that row's end (`3. Nooject`):
the last option of a `permission` dialog, under one that wraps, reading `No` followed by anything
but `,` is read as `No`, and the option above gets `…` for the row it lost. In the PWA the card
takes at most 70% of the screen, its content scrolls and the Cancel row stays at its foot. A body
taller than its box shows a fade and **Show all**; on a `permission` card only the refusing
options can be tapped until the body is opened or scrolled to its end, so a long command is not approved unread.

While the free-text option is empty the prompt carries it as `freeText` (`{index, label}`), and
`answer` takes `{"text": "..."}` for it: at most 1 KB (UTF-8 bytes), not blank, with no control
character at all (a newline or tab included). The text is refused whole, never cut or cleaned,
and the promptId stays usable. Then, one key at a time, each checked on a new read of the same
question (title, text, tabs, free-text option):

1. the pointer onto the option: its digit on a single-choice question; Down a row at a time on
   a multiSelect tab, where a digit only toggles it (so `freeText` is offered there only with
   the pointer on an option above it);
2. once the option shows its placeholder under the pointer and the session is the same, the
   text, pasted;
3. once the option shows the text (ticked, on a multiSelect tab) and the session is still the
   same: Enter on a single-choice question, which picks it (a wizard moves to the next tab);
   Up on a multiSelect tab, which leaves the text ticked and the tab answerable for "Next".

Escape is never sent: inside the option it leaves the whole dialog. A read that does not show
the step's effect stops before the next key: `prompt_changed` with the dialog now on screen,
`answer_not_confirmed` when the pointer did not move, Enter did not close the question or Up
did not leave the option, `text_not_confirmed` when the text did not show (the text itself: a
`[Pasted text #n]` token is not taken for it) or the session changed after it was pasted (the
text may be left in the option). A promptId reused for the same dialog holds its latest read,
since the signature leaves out the pointer that decides whether a multiSelect tab offers
`freeText`. Holding
text with the pointer away, the option is a toggle of a multiSelect tab like the others; on a
single-choice question it has no button, since its digit only moves the pointer into it.

Options with previews draw the preview of the option under the pointer on the right of the
option rows; a footer offering "n to add notes" announces them. Each option row is read up to
where the preview box starts (two spaces or more, then its edge: not a column, since a wide
character takes two columns), and the preview's own rows and the "Notes" row are skipped. A
preview the footer does not announce makes the question `unsupported`. "Chat about this" there
has no number (so no button) and there is no free-text option. A digit only moves the pointer on such a question, so `answer` sends the digit, waits for
the pointer to be on that option of the same question (title, tabs, options), and only then
sends Enter; a pointer already there gets Enter alone.

An `AskUserQuestion` with several questions (a tab row `←  ☒ Size  ☐ Drink  ✔ Submit  →`) is
answered one tab at a time. The row becomes `steps` (`label`, `answered`, `current`); the tab
open is the one Claude Code draws on a background colour, which is also part of the dialog's
signature, so two tabs that read the same are told apart. A digit on a single-choice tab picks
the option and moves to the next tab, a new screen with its own signature and `promptId`. On a
`multiselect` tab (options carry `checked`) a digit toggles one option and the tab stays open;
`"next"` sends Right, which leaves the tab with its options kept (a single multiSelect question
has `✔ Submit` as its second tab). `{"step": n}` opens another tab: Right or Left one key at a
time, and after each key the screen must show the same tabs (by label) with the next one open,
and a tab the arrows pass must not be `unsupported`; otherwise nothing more is sent and the
reply carries the dialog on screen (`prompt_changed`, or `step_not_confirmed` when the tab did
not change). Leaving a multiSelect tab with nothing ticked does not answer it. The row does not wrap: Left
on the first tab and Right on Submit do nothing. A tab row is read only whole, from `←` to
`→` with at least one question, Submit last and exactly one tab open; a row cut or wrapped by a
narrow pane, or one whose open tab is not known, is `unsupported`. Escape on the Submit tab
declines the questions, as `2. Cancel` does. The Submit tab ("Review your answers", `1. Submit answers` / `2. Cancel`) is
drawn without a footer: it is recognised only when the tab row sits right under the dialog's
top rule with Submit open, no other rule follows, and its options are the last rows.
Claude Code 2.1.339 draws these dialogs another way, read as well: the first row is `Ask` and the
tabs two spaces or more apart (`Ask  Size ✔   Drink   Submit`, an answered tab ending in `✔`,
the open one in reverse video), read whole only when Submit is last; one question is headed
`Ask · <header>`, which becomes the title; the free-text option reads `Type something else`;
there is no "Chat about this"; the Submit tab has a footer; and a single multiSelect question has
no tab row but a Submit row under its options. That question is a `multiselect` only with that row
on screen: a digit toggles an option, and `"next"` sends Right, waits until the screen shows the
pointer on the Submit row of the same question, then sends Enter (Enter alone when the pointer is
already there; no Enter when Right did not get there). The PWA labels that button **Send**.
Every client polling one dialog gets the same single-use `promptId`. `answer` consumes it,
checks the session, the agent's status (on tmux the session file must say a dialog is open)
and the dialog's signature on screen, then sends the option's digit, Escape for `"cancel"`, or
the arrows above. The keys a route may send are Enter, Tab (a Codex message queued while it
works), Escape, C-c, Left, Right, Up, Down and the digits 1–9 (`agentKeys`).
A screen the detector does not recognise is never written to.

**OpenCode.** An OpenCode 2.x TUI (an executable named `opencode`, `server/agent_opencode.go`)
is read and written only through the user's own background service (`opencode serve --service`,
which an `opencode` started while none runs starts itself): never `opencode.db`, the TUI's screen
or the `opencode` CLI, and no key is ever sent to the pane. `server/agent_opencode_client.go` reads
`service.json` under `$XDG_STATE_HOME/opencode` (else `~/.local/state/opencode`), connects only to
the loopback address it names on a port the server's own user (or root) holds, checks that `/api/info`
names the same pid and a version of at least 2.0.0, and sends the password as HTTP Basic auth; a
checked service is kept 30 s (a 401 or 403 drops it at once). The session is the one the TUI's argv
names (`--session <id>`) on tmux, psmux, Zellij and hc, and the one Herdr's OpenCode integration
reports on Herdr: the service tells no client which session it shows, so a plain `opencode` has
none. Its messages come from the service's list with its own cursor (only settled ones: an open
answer is held until it completes), its status from `session.active` and the session's pending
permissions and forms (blocked while one waits); on Herdr, Herdr's own status is kept, except a
`blocked` the service does not confirm for the pane's session or a running subagent of it (Herdr 0.9.5
keeps it after a failed turn with nothing to answer, #1288), which becomes the service's `idle` or
`working`; a snapshot that asked the service is reused for 5 s instead of 30. A message is `session.prompt` with
`delivery: "queue"` (202 while a turn runs or waits on a dialog), a listed `/name` `session.command`, a permission
answer `.../permission/{id}/reply` (`once`, `always` or `reject`), a form answer
`.../form/{id}/reply` or its cancel `DELETE .../form/{id}`. History, resume and fork, the
subagent tree, pasted images, the context chip, tokens and cost and the files a session changed
read the same service. Without a running service (OpenCode run with `--standalone` or `--server`,
#831; container mode, #832) the pane shows only OpenCode's logo. The rules are in
`docs/security-invariants/agent-chat.md` (OpenCode service client, OpenCode chat); the E2E specs
`pwa/e2e/chat-view-opencode*.spec.ts` run against a stand-in service
(`pwa/e2e/fake-opencode.ts`, recordings of 2.3.0) that passes the same checks.

The Chat view renders the agent's markdown without raw HTML and never loads images: an image
becomes a text link, so a transcript cannot make the browser fetch another origin. The routes
call `requireAgentRead`/`requireWriteRole`, where a view-only role (#236) will be enforced;
the PWA's `readOnly` mode already hides the composer and the answer buttons.

### Files and changes (`/api/mux/panes/{id}/files/*`)

The PWA's Files and Changes views read a pane's directory, offered when the snapshot reports
`caps.files`: tmux (`#{pane_current_path}` of the window's active pane; psmux on Windows too),
Herdr (`foreground_cwd`, else `cwd`, of the pane; a Herdr that reports neither answers 501) and
Zellij on Linux and macOS (the pane's cwd as Zellij lists it).
psmux reports the working directory of the pane's foreground process, read live: pwsh 7 and
cmd.exe keep it in step with `cd`, Windows PowerShell 5.1 does not (the pane keeps the directory it
started in, unless the profile sets `[Environment]::CurrentDirectory = $PWD.ProviderPath` in
`prompt`), and a child that changes its own directory after it starts is not followed. Every route is
registered for every backend and answers 501 where it is off. Eight are read-only GETs (`find`, `search` and
`download` included); `PUT files/content` saves a text file, `POST files/create` creates an empty one,
`POST files/upload` saves a file from the device (`check=1` first; `unsupported_type` 415, `upload_busy`
429, `timeout` 408 are its own codes) and
`POST files/delete` / `files/restore` remove a file and put it back, `GET files/trash` lists the
root's trash and `POST files/trash/delete` / `files/trash/empty` remove entries of it for good,
`POST files/changes/apply` stages,
unstages or discards a change (Staging and discarding a change), `POST files/rename` moves a
file to a new path, never replacing anything, and `GET files/download` sends a file as an
attachment (see Saving a file, Creating a file, Uploading a file, Finding a file, Searching file
contents, Deleting a file, Renaming a file, Downloading a file).

**Places.** A Files request with `place=<id>` reads a folder the operator allowed with
`--allow-path` instead of the pane's root (`server/files_places.go`): `filesAPI.start` picks the
root, so every handler below it is unchanged. The list is fixed when `serve` starts (the saved
config natively, `TERMOTE_PLACES` in the container, where each is mounted at
`/places/<id>-<name>`); `GET /api/mux/files/places` lists it to a full client and `caps.places`
says there is one. Changes never takes a Place. In the PWA a pane's Files store holds the Place it
shows; switching works as the root moving (`rootChanged`), drafts and tabs are keyed by root and
path, and the Place is kept with the pane's tabs. Rules: Places in
[`security-invariants/files-read.md`](security-invariants/files-read.md).

**Kept on the device.** The open Files and Changes tabs, each pane's last view and the unsaved
drafts of files not shown as sensitive are kept in the browser's `localStorage`
(`pwa/src/utils/files-persist.ts`) under the snapshot's `instanceId` (made once, kept in
`<stateDir>/instance-id`) and the pane's key, so they come back when the app opens again on the same
server. Drafts come back in `applySnapshot`, before any view reads a file; restored tabs send their
saved root, so a pane that moved answers 409 as usual. Log out keeps them for the next sign-in on
this browser and stops every tab writing; Log out and clear this device and Clear cache & reload
remove them, with the tab list, the hidden workspaces and the command history, in every tab; the rules
are in [`security-invariants/files-read.md`](security-invariants/files-read.md) (Files/Changes state kept on the device).

**Root.** The pane's directory, raised to `git rev-parse --show-toplevel` when it is in a
repository and a `.git` sits at that toplevel (a `core.worktree` naming another directory, even
`/`, leaves the pane's directory as the root); resolutions are cached for 2 s. A directory a foreground command only passes
through does not move the root: a new root is taken once reads at least 2 s apart
agree on it, except a `files/tree` read with `now=1`, which the PWA sends for Refresh: it takes
where the pane is now, so a `cd` shows on one Refresh. The settled root is per pane, so that
Refresh moves it for Changes and agent commands too. A `cd` alone tells the PWA nothing and
reads nothing. Every response
carries `root`; a client sends back the root it saw, and gets `409 {error, root}` with the
current one when it moved, so it reloads instead of mixing two trees. `safe.directory` is
passed for the toplevel only when it belongs to the server's user (or is under `/workspace` in
the container).

**Paths.** A client path is relative to the root: absolute paths, `..`, NUL and (Windows)
drive or device names are refused with 400, and every open goes through `os.Root`, so a symlink
that leaves the root fails too (400 `path outside root`), except one leading into another work
tree of the same repository (`server/files_linked.go`: `git worktree list`, git 2.36 or later, the path read through
`os.Root` at that work tree by tree, content, raw and document, read-only, full clients only;
`server/files_find_linked.go` adds what an untracked directory link holds to Find's lists, as
that work tree's `git ls-files` sorts it). Termote's config and state
directories (`serveConfig.FilesDenyDirs`, filled by `runServe`), `/proc`, `/sys`, `/dev`, the
repository's `.git` and its git directory wherever it is (`git rev-parse --absolute-git-dir`,
for a `--separate-git-dir` inside the root) are never served (403 `path not allowed`), checked
on the path and on what it resolves to; `.git` is also left out of listings, and a symlink into
one of them is listed without its target's type or size. Files are opened non-blocking and judged on
the open handle: anything not a regular file, over 4 MiB, or binary (a NUL in the first 8 KiB,
or not UTF-8) is answered `previewable: false` with a `reason`. A file over 1 MiB is shown but
not editable (`notEditable: too-large`). A directory lists at most 5000
entries.

**Sensitive files.** Names that usually hold secrets (`server/files_sensitive.go`: `.env*`,
keys, `.netrc`, `credentials*`, `*.tfstate`, anything under `.ssh`, `.aws`, …) are listed with
`sensitive: true`, through symlinks and on either side of a rename. Their contents and diffs are
returned only with `reveal=1`, which the PWA sends after the user confirms, every time. This is
a warning, not a boundary; the deny list above is the boundary.

**git.** `changes` runs `git status --porcelain=v2 -z --branch` (at most 5000 entries, cached
2 s per root); `diff` serves only a path that status lists, on the side asked for
(`git diff [--cached] -M -- :(literal)<orig> :(literal)<path>`, at most 1 MiB, then
`truncated`). An untracked or conflicted file has no diff: it is read whole through `os.Root`
with the content route's checks. git is run as an argument array (no shell), with `GIT_*` and
`TERMOTE_*` removed from its environment and overrides a repository cannot undo:
`core.fsmonitor=false`, `core.hooksPath` set to an empty directory Termote owns, by absolute path
(`<user cache dir>/termote/no-hooks`; no hook file runs, even the `post-index-change` an index refresh
would trigger; not the null device, since Windows' `NUL` is relative to the worktree), `hook.<name>.enabled=false` for every hook
its config defines (git 2.54 and later run those whatever `core.hooksPath` says),
`diff.autoRefreshIndex=false`, every `filter.<driver>` it configures emptied, `--no-ext-diff`, `--no-textconv`,
`--ignore-submodules=all`, no lazy fetch and no transport at all (an empty
`GIT_ALLOW_PROTOCOL`, which a repository's `protocol.<name>.allow` cannot re-enable). Each
command has a 10 s timeout (503 `git timed out`) and takes one of two server-wide slots, a root
at most one of them (a write aside; the overview's status and blame answer busy meanwhile); nothing a client sends
becomes a git option. On Linux and macOS a repository whose ignore or attributes file (`.gitignore`,
`.gitattributes`, `info/exclude`, `info/attributes`, what `core.excludesFile` and
`core.attributesFile` name) is a FIFO or a socket is browsed as a plain directory
(`blockingGitFile`), since git would wait on opening it until the timeout.

**Images (`raw`).** The bytes of one image, for the PWA to show through a `blob:` URL (an SVG
through a `data:` URL, see below). Without
`side` it reads the file in the worktree, with the content route's checks in the same order
(missing → 404, then sensitive without `reveal=1` → 403 `sensitive`), streamed from the open
handle, never buffered whole. With `side=old|new` (and `staged`, `orig` picking the entry as
`diff` does) it serves one version of an entry git status lists: unstaged old is the index
(`:0:<path>`, or `:0:<orig>` for an unstaged rename or copy; none for untracked,
intent-to-add or a conflict), unstaged new the worktree (none when deleted), staged old
`HEAD:<orig or path>` (none when added), staged new `:0:<path>` (none when deleted). The index
is always named with stage `0`, since git reads `:1:a.png` as stage 1 of `a.png`. A version
from git is read with one `git cat-file --batch` (the name on stdin, a name holding `\r` or `\n`
is 400), with filter drivers disabled and without taking a status/diff slot or backing the
root off; a missing object is 404 `no_version`, a request whose time ran out 503. The type is
told from the first bytes by the helper uploads use (PNG, JPEG, GIF, WebP), plus SVG only when
the path ends in `.svg` and its first element is `<svg`. Limits: 10 MiB (413 `too_large`) and
40 megapixels, read from the header: the largest GIF frame (with its offset) or logical screen,
and a WebP's first chunk (VP8, VP8L, or the VP8X canvas) (413 `too_many_pixels`); anything else is
415 `not_image`, a Git LFS pointer 415 `lfs_pointer`. At most 4 run at once server-wide (429
`busy`), each with a 2-minute write deadline. A response carries `Content-Disposition: inline`,
`Cache-Control: no-store` and `Cross-Origin-Resource-Policy: same-origin` (another site's
`<img>` cannot probe for files); an SVG also gets a second CSP,
`sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src data:`, and
`Content-Disposition: attachment`, so opening its URL runs no script under Termote's origin.

**Saving a file (`PUT content`).** Replaces the whole text of an existing file (no delete or
rename; a new file comes from `POST create`, below) in `server/files_write.go`. A signed-in user already has a shell in the
terminal, so the route grants nothing new; what it guards is not overwriting an agent's change
and not opening a write path into what the reads refuse.

- The `root` query is required (400 without it, 409 with the new root once the pane's moved);
  the body is `{path, baseHash, text, reveal}`. `baseHash` is the `hash` GET `content` returned
  (sha256 of the bytes read): bytes on disk that differ from it answer 409 `changed`, unless
  they already equal the text being saved, which answers 200 (a save repeated after a lost
  reply is not a conflict). There is no overwrite.
- The path checks of a read (`cleanRelPath`, deny dirs, `.git`, the git dir) plus a write-only
  deny list: the install's data dir (its `current` pointer picks the binary the service runs)
  and the upload store. A sensitive name needs `reveal: true` (403 `sensitive`).
- The parent directory is opened once through `os.Root` after checking no component of the
  path is a symlink, and every later step uses that handle. The file must be a regular file
  with one link, owned by the server user (Unix), writable by its owner, UTF-8 without NUL,
  and with uniform line breaks (all `\n` or all `\r\n`); otherwise 422 `not_editable` with a
  `reason` (`symlink`, `not-regular`, `hardlink`, `mixed-eol`, `nul`) or 403 `permission`
  (`not-writable`, `other-owner`, EACCES). GET `content` runs the same check and reports it as
  `editable`/`notEditable`, so the PWA offers Edit only where a save would be taken.
- The PWA only handles UTF-8: `server/files_encoding.go` decodes a UTF-16 (with a BOM),
  Shift-JIS or EUC-JP file on read and encodes the saved text back to the file's own encoding
  and BOM (`encoding`), or to UTF-8 (`saveAs`), refusing a character it cannot hold (422
  `unencodable`) and a file that would not encode back to its bytes (`lossy-encoding`); a save
  without `encoding` is taken for a UTF-8 file only (`encoding-required`).
- The text arrives with `\n` line breaks (a textarea's); a `\r\n` file gets them back. Text
  with NUL or a lone `\r` is 422 `not_text`; the file and the final bytes are at most 1 MiB
  (413 `too_large`). The body has its own limit, 6 MiB + 64 KiB (JSON writes a control
  character in six bytes), not the 8 KB of other routes; 2 saves at a time server-wide (429
  `busy`), and once authenticated and given a slot the read deadline grows to 5 minutes.
- The new bytes go to `.termote-edit-<random>` in the same directory (`O_EXCL`, 0600, the
  file's mode set on the open handle, then `fsync`), the file is read again and must still
  hold what was checked, then the temporary file is renamed over it. A read-only mount (EROFS,
  Windows `ERROR_WRITE_PROTECT`) answers 403 `read_only` and a full disk or quota 507
  `storage_full`, as a create does; EACCES 403 `permission`. Any failure removes the
  temporary file, and a save removes ones older than 10 minutes left in its directory (only
  names of exactly that form: a user's `.termote-edit-notes` stays). Every
  `.termote-edit-*` name counts as sensitive. Saves of one file are serialised in the process,
  and a save drops the root's cached git status, so the Changes view's next read sees it.
- Limits: a file system has no compare-and-swap, so an agent writing the file between the
  last read and the rename still loses its change (the lock and the second read only narrow
  that window). The rename makes a new inode: ACLs, xattrs and SELinux labels of the old file
  are not kept (its owner is, since a file of another user is refused). File contents are never
  logged.

**Pasting an image (`POST image`).** An image pasted into a Markdown file being edited, as its
raw bytes, written by `server/files_image.go` as `pasted-YYYYMMDD-HHMMSS.<ext>` in the file's
directory, or its `assets/` directory when that is a real one; opened `O_EXCL`, never replacing
anything, and checked (type, 40 MP) as it streams to disk. `writeGuard` takes an image body on
this path as on uploads. The guards, their order and the accepted risks are in
[`security-invariants/files-write.md`](security-invariants/files-write.md) ("Pasting an image into Markdown").

**Creating a file (`POST create`).** Creates an empty file, and the directories missing above
it, in `server/files_create.go`; the text then goes through `PUT content`. As for a save, the
route grants nothing a shell does not; what it guards is never replacing anything and never
making anything inside what the reads and saves refuse, through a symlink, a junction or a
short name included.

- The `root` query is required (400, 409 with the new root once it moved); the body
  `{path, reveal}` is read with the 8 KB JSON limit before anything else, and the read deadline
  is not extended. 201 `{root, path}` on success.
- The name is checked before anything touches the disk (400 `invalid_name`): no empty component
  (a leading, doubled or trailing separator), at most 32 components and 1024 bytes, 255 bytes a
  component, none ending in a dot or a space (Windows drops them, so `a.` would open `a`), no
  control character (`files/raw` refuses a name with a line break), no `<>:"|?*` on Windows, not a `.termote-edit-<16 hex>` name, then `cleanRelPath` (a Windows
  device name too).
- The deny dirs, `.git` and the git dir, and the write-only deny list answer 403 `not_allowed`;
  a sensitive name needs `reveal: true` (403 `sensitive`).
- One lock per root (creates in a root run one at a time), taken after the name checks and
  before one of the 2 write slots shared with saves (429 `busy` when none is free): a create
  waiting on another one in its root holds no slot, so it never makes a save get 429. The walk opens each directory from
  the one before: `Lstat`, `Mkdir` (0777 under the umask) when it is missing, `OpenRoot`, and
  the directory opened must be `SameFile` with the one checked. A symlink, a Windows junction
  (Go reports it irregular, neither a symlink nor a directory), or a directory swapped in
  between, answers 403 `symlink`; a parent that is a file 409 `not_directory`;
  EACCES 403 `permission`; EROFS (Windows `ERROR_WRITE_PROTECT`) 403 `read_only`; ENOSPC or
  EDQUOT (Windows `ERROR_DISK_FULL`, `ERROR_HANDLE_DISK_FULL`, `ERROR_DISK_QUOTA_EXCEEDED`) 507
  `storage_full`, the code uploads use. Each directory is checked against the deny lists again once it
  exists, before anything is made inside it: a path that does not exist yet can only be
  compared by name, which misses an 8.3 name (`TERMOT~1`) or a junction.
- The file is opened `O_CREATE|O_EXCL` (0666 under the umask) on its parent's handle: anything
  already there, a dangling symlink included, answers 409 `exists` with `path`, the name as a
  create would have reported it (`/`-separated), and is never replaced; the PWA's Open it opens
  that `path`. A reply that arrives after the user closed the box opens nothing: the PWA only
  reads the tree again.
  Directories made before a later step fails stay, as with `mkdir -p`. A create drops the
  root's cached git status.
- Accepted risk: a new file can be one another tool trusts or runs (`.claude/settings.local.json`,
  `.claude/commands/*.md`, `.vscode/tasks.json`, `.github/workflows/*`, a systemd or launchd
  unit when the root is the home directory). A signed-in user has a shell anyway; the
  view-only role (#236) must refuse creates as well as saves.

**Finding a file (`GET find`).** Names under the root that match a query, for the PWA's "Find a
file" box, in `server/files_find.go` and `server/files_find_match.go`. The `root` query is
required as elsewhere. It answers names only (`path`, `ignored`, `sensitive`), never contents.

- `q` is trimmed and must be 1 to 256 bytes. `exclude` (repeated) names folders to skip: at most
  50, each one directory name of at most 255 bytes, not `.` or `..`, with no `/`, `\`, NUL, `*`,
  `?` or `[` (400 `invalid_exclude`). `ignored=1` adds ignored files; `fresh=1` skips the cache.
- In a repository the list is `git ls-files -co --exclude-standard --deduplicate -z`, minus the
  files deleted from disk (`ls-files -d`), with the directories git lists (a nested repository, a
  submodule) dropped; a view-only client's list is `git ls-files -c` (tracked files only).
  Tracked files are always searched, even under an excluded name. With `ignored=1`,
  `git ls-files -o -i --exclude-standard --directory -z` is added and the ignored directories it
  names are walked through `os.Root`, never entering an excluded name at any depth.
  Outside a repository the root is walked, excluded names never entered, symlinked directories
  and junctions not entered, symlinks to files listed.
- Limits: 200 results (`truncated`), 200,000 paths read, depth 32, a walk of 5 s and 16 MiB of
  git output; past the last three the list is `incomplete`. A git timeout answers 503 but does
  not make the root back off, so Changes keeps working. A root's file list is cached for 30 s
  and dropped by a save, create, delete or restore; the PWA's Refresh sends `fresh=1`.
- `.git`, the git dir and the deny dirs (config and state, the upload store, the trash) never
  appear, checked through symlinks.

**Searching file contents (`GET search`).** The lines of the files under the root that match a
query, for the Files view's Search tab, in `server/files_search.go` and
`server/files_search_glob.go`. It reads files in Go, not with `git grep`: one regex syntax in and
out of a repository, match ranges for free, and the same deny, sensitive and binary checks as
every other files read.

- The files are Find's list (same cache entry: the PWA sends its `exclude` names), sorted by
  path. A view-only client searches the list it may read (the files git tracks). Ignored files are
  never searched.
- `q` (1 to 256 bytes, not trimmed) is a literal unless `regex=1` (Go RE2 syntax); `case=1`
  matches case, `word=1` adds `\b` (ASCII word characters). `files` and `skip` are globs (a glob
  without `/` matches the base name, `**` any number of folders, a trailing `/` a folder). An
  invalid pattern or glob answers 400 `invalid_regex` / `invalid_glob`, a regex that can match
  empty text 400 `empty_match`. A line is searched once; its other matches only in the window
  sent, so a long line's highlights past its first match are found without the text around the
  window.
- Sensitive files are never read (`skipped.sensitive`); under a root holding a home folder,
  dot-files and dot-folders are skipped too (`skipped.hidden`); binary, non-UTF-8 and larger
  than 1 MiB files are counted and skipped.
- The answer groups matching lines by file: `line` (1-based), `text` (the line, or 240
  characters of it around the first match), `col` and `ranges` in UTF-16 code units. Limits:
  2000 lines (`truncated`), 100 per file (`more`), 16 KiB per line, 256 MiB and 5 s per search
  (`incomplete`), two searches at once (429 `busy`).
- The PWA searches as the user types (300 ms pause, from 2 characters), opens a result in the
  preview tab at its line (`line`/`jump` on the tab; Markdown, CSV/TSV and SVG show their source
  in that tab only) and keeps the results while a file is open, so Back shows them again without
  a request.

**Deleting a file (`POST delete`, `POST restore`).** `server/files_delete.go` and
`server/files_trash.go`. As for a save, a signed-in user has a shell; what these guard is losing
a change an agent just made and never touching what the reads refuse.

- Same guards as create and save: `writeGuard`, the handler's cross-site check, `requireWriteRole`,
  `root` required (400, 409 once it moved). The body is `{path, kind: "file"|"dir", baseHash,
  reveal, permanent}`. `baseHash` must be the file's sha256 (409 `changed` otherwise); the PWA
  takes it from the open text or from GET `content?hash=1`, which answers size and hash without
  reading the contents out, a sensitive file included. A file over 512 MiB gets no hash (413
  `too_large`): it is deleted from a terminal.
- A file is renamed into the trash, `os.UserCacheDir()/termote/trash` (`serveConfig.TrashDir`,
  set by `serve`): created 0700, refused when a symlink or (Unix) owned by another user, and then
  the route answers 503 `trash_unavailable`. The snapshot's `Caps.trash` tells the PWA. An empty
  directory is removed with `rmdir`, with a record so that restore makes it again; a non-empty one
  is 409 `not_empty`, and the root itself is never deleted.
- Refusals: a symlink or junction on the path or as the target 403 `symlink`; several hard links
  409 `hardlink`; another owner 403 `permission`; read-only 403 `read_only`; deny dirs 403
  `not_allowed`; a sensitive name without `reveal: true` 403 `sensitive`; no free write slot 429
  `busy`.
- Another file system (`EXDEV`: WSL `/mnt/c`, a volume, the container's `/workspace` bind mount)
  cannot be renamed into the trash: 409 `cross_device` and nothing is deleted. The PWA then asks
  a second time ("Delete permanently? This cannot be undone.") and only then sends
  `permanent: true`, which removes the file with no Undo. So in the container every delete under
  `/workspace` is permanent, after the second confirmation.
- `POST restore` takes `{trashId, reveal}` and puts the entry back at its path, making missing
  parent directories; it never replaces anything (409 `exists`).
- The trash keeps an entry 7 days, at most 1 GiB in all (the oldest go first), and never removes
  one younger than an hour (`trashMaxAge`, `trashMaxTotal`, `trashMinAge`).
- `GET trash` lists the entries deleted under the root, newest first, at most 500 (`truncated`),
  full clients only; `POST trash/delete` (`{trashId}`) and `POST trash/empty` (`{trashIds}`, the
  ids the client listed and no other) remove entries for good, whatever their age
  (`server/files_trash_list.go`). The scope is the exact root of the record: something deleted
  while the root was another folder (before a `cd`, or from a Place or a repository holding this
  one) shows only when that folder is the root again. An entry from another root is 404
  `not_in_trash` for a delete, as one gone is.
  `uninstall` keeps it (see Uninstall).

**Renaming a file (`POST rename`).** `server/files_rename.go`. A regular file goes to a new path
under the same root: a rename, or a move whose missing directories are made. What this guards is
never replacing a file, and never losing one a step fails on.

- Same guards as create and delete; body `{path, newPath, reveal}` → `{root, path}`, the new
  path as the server cleaned it. No trash is involved, so renames work with `Caps.trash` off.
- The source is checked as a delete checks it (deny dirs, parents opened without making any, no
  symlink or junction, a regular file of the server user's) but is never opened or hashed. The
  new path takes a create's rules for its base name and for each directory it makes; a sensitive
  name on either side needs `reveal: true`.
- The move never replaces anything: `RENAME_NOREPLACE` (Linux), `RENAME_EXCL` (macOS),
  `MoveFileEx` without the replace flag (Windows); a name already there is 409 `exists` with its
  path. Where the file system lacks the flag (always on the BSDs, so a folder cannot be renamed there),
  a hard link is made and the old name removed only
  while it is still the file checked. A new name differing only in case from the file itself
  goes through a temporary `.termote-rename-<16 hex>` name, both moves never replacing. What
  landed must be the file checked, or it goes back (409 `changed`, with `path` when it cannot).
- `cross_device` (a mount inside the root) moves nothing, never a copy; on Windows a file held
  open by another program is 409 `in_use`.
- The PWA moves every tab, unsaved draft and Changes editor of the old path to the new one, in
  every pane of the root, refuses a new path whose file has unsaved changes, and offers Undo, a
  second rename back. Changes shows a deleted and an untracked file until the user stages.

**Uploading a file (`POST upload`).** A file from the device (the Upload button, a drop on
Files, a paste of files in the tree) becomes a new file in a folder of the root, in
`server/files_upload.go`; the PWA's queue is `hooks/use-file-uploads.ts`. The client asks with
`check=1` (JSON, nothing created, no slot taken) before sending any byte, since a refusal sent
while a large body is still coming reaches the browser as a reset connection; the answer is the
name the file would get, a refusal, or `upload_busy` while another upload holds the server's one
slot. The upload itself is a raw `application/octet-stream` body of at most 100 MiB, read with a
2-minute idle and 30-minute total deadline into a hidden `.termote-upload-<16 hex>` file, then
hard-linked to the first free name (`name`, `name (2)` … `name (99)`) under the root's lock, so
nothing is ever replaced and a visible name only holds a whole file. The guards, their order and
the accepted risks are in [`security-invariants/files-write.md`](security-invariants/files-write.md) ("Uploading a
file").

**Downloading a file (`GET download`).** `server/files_download.go`. Any regular file under the
root, up to 100 MiB, goes to the device as a download the browser never renders.

- `requireWriteRole` first (a view-only client gets 403 `view_only`, also for `check=1`), then
  the GET guards of the other reads (`begin`: cross-site check, `nosniff`, the `root` query, 409
  once it moved).
- The path is checked as a delete checks it, read only: `createDenied` (the deny dirs, `.git`
  and the git dir, plus the install's data dir and the upload store, so a file Files can show
  there is still 403 `not_allowed`), parents opened by `walkParents` (a symlink, junction or
  swapped directory is 403 `symlink`, a missing one 404), then `Lstat` of the file: a symlink is
  403 `symlink`, a directory, FIFO, socket or device 400 `not_file` (never opened). A sensitive
  name needs `reveal=1` (403 `sensitive`, checked after the `Lstat`, so a missing one is 404).
  The handle opened must be the file checked (`SameFile`, else 409 `changed`); its size from
  `Stat` must be at most 100 MiB (413 `too_large`).
- It shares the 4 `files/raw` slots, taken without waiting (429 `busy`). The answer is
  `application/octet-stream`, `Content-Disposition: attachment; filename*=UTF-8''<name>` (the
  base name without control or format characters), `Cache-Control: no-store`, CORP
  `same-origin`, and a second CSP `sandbox; default-src 'none'` on every answer of the route.
  Exactly the size from `Stat` is sent (`CopyN` in 256 KiB chunks), each chunk with a 2-minute
  write deadline and the whole within 30 minutes, so a client that stops reading frees its slot.
- One `audit: download path=<relative> size by via` line right before the bytes, none for a
  refusal or a `check=1`.
- `check=1` runs every check without sending bytes or taking a slot (a full pool is still 429)
  and answers `{root, path, size}`; the PWA calls it first so each refusal gets a message, then
  clicks a link with `download`. In the iOS home-screen app, where such a link does nothing, it
  skips the check (the read answers the same codes and the tap's activation is kept for the
  sheet), reads the bytes and hands them to `navigator.share({files})`; when the activation ran
  out a toast's Save shares from a new tap, and a `blob:` link is used only when the sheet takes
  no file.

**Guards.** Basic auth and the Host allowlist like every route; GETs pass `writeGuard`, so the
handlers check `Sec-Fetch-Site`/`Origin` themselves (403 cross-site), which keeps another page
from making a `--no-auth` server run git. `PUT content`, `POST create`, `POST delete`, `POST restore` and `POST rename` go through
`writeGuard` like every write (same-site, `application/json`) and their handlers check again;
`POST image` takes a raw image body and `POST upload` a raw `application/octet-stream` one (its
`check=1` is JSON), same-site all the same.
Other methods get 405.
`requireFilesRead` and `requireFilesWrite` are where a view-only role (#236) will be enforced;
`requireWriteRole` is still a stub, so today a view-only client is kept from editing only by
the PWA, which hides Edit, New file and Delete in `readOnly` mode.

**PWA.** Edit (Files, and the diff of a file the working tree still has as text in Changes)
turns the file into an editor (`file-editor.tsx`); a Markdown file shows its source, its preview
beside it, or the preview alone (`markdown-edit-layout.tsx`, see below). Where the main
pointer is fine (`(pointer: fine)`: a mouse) it is CodeMirror 6 (`code-editor.tsx`), a chunk
loaded the first time a file is edited: line numbers, syntax colors, search and replace (Ctrl+F,
Ctrl+H), go to line (Ctrl+G), several cursors, and Vim keys when Settings turns them on. Phones and
touch tablets keep the plain `<textarea>`, as does a desktop whose editor chunk failed to load
(with a Retry banner). Both give the text with `\n` line breaks. Each language
(`utils/cm-languages.ts`, mapped from the `LanguageId`s of `highlight-langs.ts`) and Vim mode are
chunks of their own under `assets/cm/` (`vite.config.ts`): the service worker never installs them
upfront and caches each the first time it is fetched, like `assets/shiki/`. The editor opens at a
content search result's match (line and column) and, from Changes' unstaged side, at the diff's
first change.
The draft is kept per pane and path in `use-files.ts` (`useFileDraft`), in memory only, so a
remount, a switch of view or tab or a move of the root does not lose it (a draft read under an
old root can no longer be saved, only copied); Files and Changes share the draft of a path.
Several files can have drafts at once; closing a tab with one asks first, a move of the root
asks before closing the old root's tabs that have one, and leaving the page asks while any
file has one; a 409 `changed` keeps it with Reload and Copy my text, and a
timeout says the save may have gone through (saving again is safe). In Changes the editor
lives in the diff's tab; a save goes back to the unstaged diff, read again (in the tab that side
already has, else this one), and the tab closes once git status no longer lists it.

A Markdown draft shows as `markdownEditLayout` (Settings, per device: `source`, `split` by
default, `preview`). Side by side only with a fine pointer and a viewer at least 768px wide
(`use-element-width.ts`; the desktop side panel is 440px by default), else the source and the preview take
turns, the saved choice kept. The preview alone hides the editor, never unmounts it (undo, the
selection and Vim stay), and the save banner sits above both. The preview reads the draft
debounced (250 ms, 600 ms past 65,536 characters) and deferred, as an element kept until that text changes,
so a key never parses the Markdown; a Mermaid block being edited keeps its last image and draws
again once its source has stayed the same for 800 ms. Its blocks carry `data-line` (the line of
the file they start on: `rehypeSourceLines`, front matter counted) and the two sides scroll
together through `use-scroll-sync.ts`, by interpolating between those lines; a scroll caused by
the other side is ignored, and when the preview is laid out again the side the user works in
stays put. Following a link of the preview leaves the file at the editor's offset, which Back
restores. An image pasted alone (`imageFromClipboard`) is checked at once, a placeholder goes in
at the cursor, and `POST files/image` saves it (one paste at a time); the placeholder becomes a
relative link in the editor while it is open (one undoable change), else in the draft; a draft
discarded or a placeholder undone gets no link, and the user is told the image's path.

New file (the Files header, over the tree only) asks for a path from the root in a sheet
(`new-file-dialog.tsx`), prefilled with the directory the tree has focus in. A sensitive name
is created after a second ask. Once made, the store (`created`) reads the root and every
directory above the file again, opens them, and opens the file in a pinned tab straight into
editing (the tab's `intent`, with the reveal it was created with): the draft, `hash` and `editable` come from GET `content`. A 409 `exists`
offers Open it; a lost reply says the file may have been made, with Refresh, and never guesses
from the tree.

Find (`file-search.tsx`) is a box at the top of the Files view (above the keyboard on a phone).
It asks `find` after a 150 ms pause and shows the results in place of the tree (ignored ones
dimmed and tagged, a lock for a sensitive name); opening one opens the tree down to the file, and
Back returns to the results. "Include ignored" (setting `findIncludeIgnored`, only in a repository)
and the excluded folder names (setting `findExcludes`, defaults in `use-settings.ts`, edited in
Settings → Files) are sent as `ignored` and `exclude`. The Changes view has a client-side filter
on the path (a rename's source too) once the list has more than 15 entries; it asks the server
for nothing.

Delete is in a tree row's menu, on the Delete key of the focused row and in an open file's header
(`delete-file-dialog.tsx`; the dialog shows the full path and Cancel has the focus). It sends the
hash it has or reads one with `content?hash=1`, then shows a toast with Undo (`files/restore`) for
10 s. A 409 `cross_device` opens the second, permanent confirmation described above. The Trash
button in the Files header (full clients with `Caps.trash`, once the root is read, with a file
open too) opens `trash-sheet.tsx`, read each time it opens for the root shown: Restore (a
sensitive entry asks first and sends `reveal`; a discarded change reads its open tab and Changes
again), Delete permanently and Empty trash (the entries shown), each confirmed by
`ui/confirm-dialog.tsx`. Files' Undo, Changes' Undo and the sheet tell a failed restore through
`utils/restore-failure.ts`; `not_in_trash` (restored or removed elsewhere) is said neutrally.

One store per pane for the tree (`use-files.ts`) and for the status
(`use-git-changes.ts`, polled every 5 s while a view shows it and the page is visible, backing
off to a minute on errors), shared by the mobile view and the desktop panel. Highlighting runs
in a worker with a 3 s timeout and only for files up to 256 KiB, 5000 lines and 2000 characters
a line; tokens are rendered as spans, never as HTML. A Markdown file (`.md`, `.markdown`, `.mdx`,
up to 256 KiB) is previewed by `markdown-preview.tsx` (lazy chunk): its raw HTML is parsed with
the markdown (rehype-raw) and only a GitHub-like allow list of tags and attributes is kept
(`utils/markdown-html.ts`, rehype-sanitize; ids prefixed `user-content-`, URLs checked again with
`safeUrl`), React building the elements (the Chat view keeps raw HTML as text,
`utils/markdown-safety.ts`); a relative image is read through `files/raw` near the screen
(`hooks/use-markdown-image.ts`, three at a time) and shown from a `blob:` or `data:` URL, an
external one stays a link (in the desktop app, once the user asks for that file's, an https one
is read by the app through `GET /desktop/image`, `desktop/internal/core/remote_image.go`); fenced code goes through the same worker, and relative links are resolved client side by
`utils/markdown-links.ts` against the file's directory (a leading `/` is the root); a path that
would leave the root is never built, so never requested. A `mermaid` block is drawn by Pele in
a worker (`utils/mermaid-worker.ts`) that a hidden `<iframe sandbox="allow-scripts">` of
`/assets/mermaid-sandbox-<hash>.html` starts from a `blob:` URL (`utils/mermaid-sandbox.ts`; an opaque origin,
under a policy of its own, so a flaw in Pele reaches neither the app nor the API), the page being
one inline script that `vite.config.ts` builds with Pele's every diagram type, out of the
precache. `utils/mermaid-render.ts` shows the result as a `data:` SVG image (render options fixed
in the worker, never taken from the file; a diagram still drawing 10 s after it started removes
the iframe, which ends the worker), its source shown with a reason whenever it cannot be. A diagram, and an image of Files or Changes,
opens in `components/image-viewer.tsx` (lazy chunk) with the URL already shown: zoom and pan by
Pointer Events, one history entry of its own so Back closes it. Following a link reads the target's
parent directory to tell file from folder; the files store keeps a Back trail with scroll
offsets. Changes previews the working-tree version of a changed Markdown file the same way.
An image (`.png`, `.jpg`, `.jpeg`, `.gif`, `.webp`) opens through `raw` instead: Files shows it
(`image-preview.tsx`), Changes shows its two versions side by side, stacked on a phone
(`image-compare.tsx`), reading nothing for a side without a version. An SVG shows as text or a
diff until the user picks "Image" (setting `svgPreview`). `use-image-blob.ts` turns each read
into a `blob:` URL (an SVG into a `data:` URL: opened in a tab of its own, a `blob:` SVG would be
a document of Termote's origin without the server's `sandbox` policy, while a `data:` one has an
opaque origin), keeps the previous image while reading again, and revokes every `blob:` URL once
replaced or unmounted; Changes reads again on a refresh or a new status, not on every poll.

### Host stats (`/api/mux/system`)

`server/system_sampler.go` runs one goroutine, started by `runServer` and stopped with it, that reads
the machine every 5 s through `collectSystem` (`server/system_<os>.go`: `/proc` and
`/sys/class/power_supply` on Linux and WSL, sysctl, `ps` and `pmset` on macOS, kernel32 on Windows)
and keeps the latest sample plus 180 points of CPU and memory (15 minutes) in memory. Requests,
however many, answer from it; only a request before the first tick reads one sample itself. CPU is a
delta of cumulative counters on Linux and Windows (so the first sample has none) and the summed
per-process `%cpu` on macOS. The scope says whose numbers they are: `container` when a container
marker exists, else `wsl` under WSL, else `host`. In a container with a memory limit (cgroup v2 `memory.max`, else v1), memory is that limit and the
cgroup's usage less inactive file cache, marked `limit`. A reading the OS does not give is `null`; its error
is logged once until it works again. The PWA polls every 10 s while the page is visible and the Host
chip is on or its sheet open; `termote status` asks once.

`GET /api/mux/gate` (`server/gate_routes.go`) is the load as `termote gate` judges it, its slots and its queue. The
gate's watcher runs as long as the server and measures disks, stalls and the busiest programs every 5 s only while that
is wanted: until 15 s after the last request, for all clients together, and until a minute after the last command of
`termote gate` ran or waited. A view-only client gets the numbers and counts in a type of its own.
The Host sheet asks it for this machine and, through `/api/machines/{id}/mux/gate`, for every other one, each 5 s
after its last answer while the sheet is open.
`GET /api/mux/gate/slots` (`server/gate_slots_route.go`) gives a client with full access the number of slots, the machine's
default, whether the user set it and what the history advises; `PUT` with `{"slots": 3}`, or `{"slots": null}` for the default,
changes it for a browser signed in here or on a Termote that forwards it. Waiting gates read the file again at each try.

The gate itself is no part of the server: each `termote gate -- <cmd>` is a process of its own that takes a slot, a
locked file in `<state dir>/gate`, and runs the command under a guard process (a Job Object on Windows) that ends
the whole command and only then frees the slot when the gate is killed. The server is one more user of those files:
it takes a slot for a job's check, and shares what it measures with the gates.
See [Command gate](features/command-gate.md).

### Agent activity (`/api/mux/activity`)

`server/agent_activity.go` records, for each pane with an agent, its status and when it began,
and keeps the last 500 status changes (an agent appearing has `from: ""`, going `to: ""`).
It is fed only by the snapshot reads that already run: the snapshot route, a stream
attaching and the push watcher's tick; besides those, a dialog answered through
`agent/answer` moves its pane from `blocked` to `working`, so the next read that still shows
it blocked (the next question of the same dialog, another tab) records a new dialog that
`termote agents wait` reports. An answer that stays in the dialog (a tick, a wizard's question,
another tab: `staysInDialog`) keeps the `since` the dialog began with; any other gives the next
one its own. While such a wait runs, its request to `/api/mux/activity/hold` is
held until something it waits on may have changed, and one loop reads the snapshot every 2 s for all of
them (`server/agent_activity_hold.go`). With no page open, no push subscription and no such wait
nothing is recorded, and a restart starts over: every agent is then first seen (`sinceFirstSeen`,
shown as "≥"). Each read takes a generation before it starts; one finishing after a newer one
changes nothing. The snapshot carries each agent's `since` and the server's `serverNow`, from
which the PWA keeps its clock offset (`useLocalSessions().clockOffset`), so two devices show
the same time in a status.

An event's `key` is the pane's as `pwa/src/utils/pane-remap.ts` `paneKeys` gives it (a tmux
tab's window id, any other pane's id) and its ids are the ones it had then. Limits:

- tmux: only the active pane of each window is a pane, so an agent in another split is not
  tracked, and a change of the active pane makes the old agent go and the new one first seen.
- psmux (and a tmux without window ids) keys a pane by window index: when a session's tabs
  change, its panes are forgotten without events and first seen again.
- Zellij: renaming a session from Termote moves its history to the new group id; a rename
  outside Termote starts it again. Herdr and Zellij track every pane.

### Agent overview (`/api/mux/overview`)

`server/agent_overview.go` answers, in one read for every card, what the snapshot lacks: the
last assistant text, when the agent last wrote (`lastTs`, the newest transcript row with a
timestamp), Claude's context size (`input + cache_read + cache_creation` tokens of the last
assistant row, which every row of one message repeats, so never summed) and model, and the
branch and number of changed files. The panes are those of the activity tracker's last snapshot;
the transcript tail comes through the Chat view's read cache. Branch and changes are read in the
background, one `git status` at a time, only when a git slot is free and without backing the
root off, so the Changes view always comes first; until read, a pane answers `unavailable:
["changes"]`. With `?only=accounts` (the plan limits chip while the overview is closed,
`server/agent_overview_accounts.go`) it answers the accounts alone and reads the panes once a
minute at most.

How full the context is (`server/agent_context_window.go`): Claude's transcript records the
tokens of each request but never the window. Claude Code (from 2.1.270) writes the model it runs as
an `attachment` row of type `model` when the session starts and on each `/model` switch
(`identity.modelId`, e.g. `claude-opus-5[1m]`); `claudeModels` (`server/agent_claude_model.go`)
keeps the last one per transcript, scanning only what was appended since its last scan; a read
that finds a scan still running does without it (`TryLock`) instead of waiting on a first scan of a
large transcript.
`claudeWindowOfModel` tells the window from the id as Claude Code's own model table does
(`context.native_1m`, 2.1.300): 1M for an id ending in `[1m]`, for every model from the 5 family on
and for Opus from 4.7; 200k for any other (all `exact`). Without a model row (an older Claude Code)
the `--model` of its argv decides (read on Linux, macOS and Windows; an alias such as `opus` tells
nothing), then the model of the request's own row, which never carries the `[1m]` of an opt-in and
so only proves a 1M model of its own. Otherwise it is assumed 200k (`exact: false`, shown with `~`),
unless the tokens already exceed 200k, which only the 1M window
holds. `CLAUDE_CODE_DISABLE_1M_CONTEXT` in the agent's environment is not read.
Claude Code (from 2.1.3xx) compacts at an auto-compact window that can be smaller than the model's,
and measures its own percentage against it, so the share is taken of that window when it is smaller
(`server/agent_claude_compact.go`): `CLAUDE_CODE_AUTO_COMPACT_WINDOW` (the `env` of its settings, else
the process's environment, read with the process during the walk), else `autoCompactWindow` of
`<claudeDir>/settings.json`, then `<cwd>/.claude/settings.json` and `settings.local.json` (the cwd of
the transcript row), per model (`modelSettings.<model>`, where `/autocompact` saves it) or for every
model; `auto` keeps the model's window. A window Anthropic's server picks for `auto` is in no file:
when Termote's status line is on, `termote statusline` reports the session's tokens and
`used_percentage`, and the window is the configured one if that percentage allows it, else the
roundest number it allows (kept 10 minutes per session). Managed settings are not read. Codex writes an `event_msg`/`token_count` row
after each request: `last_token_usage.total_tokens` in `model_context_window`; the share leaves out
Codex's 12k baseline on both sides, as Codex's own "% context left" does
(`TokenUsage::percent_of_context_window_remaining`, checked against 0.162.1). The parser puts that
row on the last assistant entry before it and adds no entry, so the transcript is unchanged.

The same rows carry the account's rate limits (5 h and 7 d windows for a ChatGPT plan), returned
once per `CODEX_HOME` as `accounts`, the newest row of any pane using it winning; panes name theirs
by `accountKey`. An API-key login records none, and there is no line. `?pane=<id>`, which the
header's usage chip polls, reads that pane alone and never queues its changes, so the chip costs
what one card does; the overview screen keeps its own full read.

#### Plan limits

`server/plan_limits.go` adds every Claude and Codex account of the machine to `accounts`, merged per
request (state `ok|expired|unreadable|unavailable`, source `transcript|api|statusline`, email to a full
client only; windows carry `kind`, a weekly window of one model its `model`). Three sources, one rule:
a Claude config dir whose status line reported in the last 30 minutes uses that report and its API is
not called; otherwise, once the user consented in the PWA (`<stateDir>/plan-limits/consent.json`),
the provider's usage API with the user's own login (`plan_limits_claude.go`: `.credentials.json` or
the macOS Keychain, `api.anthropic.com/api/oauth/usage`; `plan_limits_codex.go`: `auth.json`,
`chatgpt.com/backend-api/wham/usage`); Codex without the API keeps its transcript's limits. The
directories are the defaults `start` saved (`CLAUDE_CONFIG_DIR`, `CODEX_HOME`) and those the panes'
agents run with, each pane one read only after its own confirm. Reads start only from an overview
request with `?limits=1` (the PWA sends it only while plan limits are not off in that browser), every
15 minutes per account at most (`planRefreshEvery`), in the background; any other read gets what is
kept, and a refresh asks at once (once a minute at most). The token is read for each request and
dropped. The status line source (`statusline.go`, `cli_statusline.go`): the PWA puts
`<stableExe> statusline` in Claude Code's `statusLine`, keeping the original in
`<stateDir>/plan-limits/statusline.json`; the hook runs the original and posts the normalized
`rate_limits` to `POST /api/mux/plan-limits/report` over the local socket within 150 ms; `Termote
uninstall` puts the original back. Routes: `GET /api/mux/plan-limits` (state),
`POST /api/mux/plan-limits/{refresh,consent,statusline,report}`. The PWA shows them in the sidebar's
footer (`plan-limits-chip.tsx`), its popover, the overview's Accounts strip and the header chip, as
used or remaining (`planLimitsMode`). Invariants:
[`security-invariants/agents.md`](security-invariants/agents.md), Plan limits.

When a Claude session has running subagents, `lastTs` is the newest of the transcript's last row
and those subagents' files, so an agent waiting on its subagents is not taken as stuck. That read
only takes the transcript's new rows and the directory listing (shared for 2 s), never a meta or
subagent file.

For a pane the snapshot shows running Claude Code `working`, the read also captures its screen
through the prompt route's cache and sends `background`, what its working line says it only waits
for (a background agent, shells): the card hides Stop for it, as the Chat composer does.

### Job ledger (`/api/mux/jobs*`)

`server/job_store.go` keeps the work an orchestrator agent hands out, in
`<stateDir>/jobs/jobs.json` (the tasks file's pattern: a lock file, read again before every
change, a corrupt or newer file never written). `termote agents start` records a job, the other
`agents` commands add to its history (`/event`, socket only), and the PWA's Plan section lists,
adds and edits jobs. A job's agent is the one the pane's agent lookup found when it was given the
job (`server/job_identity.go`): its activity key with the process id and start time, or, without
a process (Herdr's own agents), its session id, so an agent at a tmux `%N` reused after a restart
is not the job's. Nothing the ledger stores is about what the agent does now: each `GET` reads it
from the tracker's last snapshot, the cached agent lookup, the overview's background read and the
agent's newest transcript entry (never a message of the user's), and calls a turn `unread` when that
entry is later than the read mark the CLI's `read` moved, or belongs to another conversation. `wait --job` polls this, so a turn that
ended before the wait or while the server was down is still reported. A job moved to `review`
pushes `job_review` with its id.

A job also has a priority (`high`, `normal`, `low`), the jobs it waits on (`after`) and a workspace
(`server/job_deps.go`). These only change what is shown, which jobs `jobs --ready` lists and the
refusal of `start --job` while a job it waits on is not done; no state change reads them. Only a
`done` job satisfies a dependency: a failed or abandoned one keeps the job waiting, flagged, for the
user to decide, and a change that would make jobs wait on each other is refused (`job_cycle`). A
finished job (`done`, `failed`, `abandoned`) is removed 30 days after its last change, at the next
write of the ledger, with the questions it leaves with nothing to wait for; the PWA marks the ones
close to it, and `jobs prune` removes them earlier.

A user signed in to the PWA gives a job's agent grants (`server/job_grants.go`): run commands that
start with a prefix, or edit files in the job's worktree, for up to a day. A prefix names a program
and the command the user allows (`npm test`, `pnpm run lint`, `cargo build`, `rg`), and only the ones
in one table, `server/delegate_programs.json`, are taken. `termote agents answer
<pane> --delegated` asks the server to answer the open permission dialog under one; the server
compares the dialog on screen with the single tool call the main transcript has waiting, applies
the rules of `server/agent_delegate_rules.go` and chooses the option labelled `Yes`
(`server/agent_delegate.go`). The full list of checks is the Dialog delegation entry of
[`security-invariants/agents.md`](security-invariants/agents.md).

The server also follows each unfinished job's pull requests (`server/job_ci.go`, native only):
with the `gh` the user signed in on the server's machine (`server/gh_runner.go`, the only place
`gh` runs, with one `--repo=` the server works out from the job's worktree or agent folder
through `gitRunner`, never in a repository), it reads the pull requests of the job's branch,
those of an `upstream` remote for a fork (but none the user detached), and any attached by number, every 20 s to 5 minutes,
and keeps a summary on the job. A new set of failed checks or every pull request merged is
pushed by the job's id. `POST /api/mux/jobs/{id}/ci` reads them again or sends the failed checks'
names to the job's agent (`server/job_ci_send.go`); a `ci` grant given in the PWA lets the server
send them on its own, at most three times, without the checks' names. Termote never writes to GitHub. The checks are the Job
pull requests entry of [`security-invariants/agents.md`](security-invariants/agents.md).

`termote agents job finish <id>` (`POST /api/mux/jobs/{id}/finish`, local socket only,
`server/job_finish.go`) ends a job after the user said yes: it closes the job's tab and removes its
worktree through the same backend calls as the PWA's close tab and remove worktree. Every check
runs before anything closes and again under the pane's lock right before it: the agent at rest with
its last turn read, nothing else in its tab or the worktree, the worktree made by the job, clean, and
its work pushed or merged (`server/job_finish_git.go`). The other tabs of the worktree's workspace
close with it only when every pane in them is a shell waiting at an empty prompt and the user
confirmed exactly those tabs, with `--close-tabs` or in the PWA (`server/job_finish_tabs.go`). The
command finishes a job of the pane it runs in, or one whose own panes are all closed; the user
finishes any from the PWA (`POST /api/mux/jobs/{id}/finish/user`, `server/job_finish_user.go`). A job
in review becomes `done`. The checks
are the Finishing a job entry of [`security-invariants/agents.md`](security-invariants/agents.md).

### Orchestrator questions (`/api/mux/asks*`)

`server/ask_store.go` keeps the questions an orchestrator puts to the user (`termote agents ask
add`), in the job ledger's file under its lock, so a question outlives a compacted conversation and
keeps its id (`Q1`, `Q2`... from a counter that only grows). A question belongs to the pane of the
orchestrator that added it, or of the agent its job was given to: its activity key and the agent
that ran there, which an answer must still find there. At most 20 open per pane and 200 in all;
answered ones make room, oldest first, never one still to deliver.

Only `termote agents`, over the local socket, adds, closes or marks one reported; the server looks
up the orchestrator's agent from the pane named in the body, never from a key in the request
(`server/ask_routes.go`). A full client reads them and answers or dismisses one: the server records
it first, then types a fixed English message (`Q3 answered in the PWA (choice 2): ...`,
`Q3 dismissed in the PWA: ...`) into the asker's input box, checked under the pane's lock as a job's
failed checks are; an agent busy or away gets it later from the deliverer (`server/ask_deliver.go`),
at least once, and `wait --mine` tells the orchestrator once too. A review names files of the job's
worktree, read through `asks/{id}/files/*` and answered only from a signed-in browser
(`server/ask_review_files.go`). A view-only client sees how many wait and their ids, never
their text. The machine proxy forwards the list, a review's files, an answer and a dismissal only, so another
Termote's browser answers through its Machines, never its CLI. The PWA reads them with the ledger
after each overview read (`use-jobs.ts`) and shows them in the Plan, in the chat of the orchestrator
that asked and as a count on the overview button. The checks are the Orchestrator asks entry of
[`security-invariants/agents.md`](security-invariants/agents.md).

### Agent tokens and estimated cost (`/agent/usage`, `/agent/usage/summary`, `/usage`)

`server/agent_usage*.go` adds up the tokens of Claude Code transcripts and Codex rollouts, never a
terminal's output. Claude Code writes a row per content block, every row of one message repeating
its `usage`, so a request counts once by `message.id`; `<synthetic>` rows are skipped, and the 5
minute and 1 hour cache writes are priced apart. Codex 0.165 writes a `token_usage_record` per
response (`response_id`, `thread_id`): a subagent's rollout repeats its parent's rows, so only the
rollout's own thread counts; an older rollout only has `token_count` events, whose
`total_token_usage` adds up the thread, and the difference between two is what the responses
between cost. A fork's total goes on from its parent's (seen with Codex 0.169, which copies
none of the parent's rows into the fork's rollout), so a fork's first total is only a base. `input_tokens` counts the cached input in, so it is taken out.

`journalScanner` (`server/agent_journal_scan.go`) reads each file once: by resolved path, the next
read starts where the last ended while the file is the same (`os.SameFile`) and not shorter, only
complete lines, only those naming the rows it needs. Usage keeps one per agent; the files a
session touched can keep another. `sessionFiles` (`server/agent_session_files.go`) lists a session's
journal, then its Claude Code subagents' files or the rollouts of the Codex threads it started
(by `parent_thread_id`, through the history's index), with the checks of the routes that read
them elsewhere.

A session's totals go by model, its subagents apart; the summaries (the pane root's sessions, or
every file of the server's user written in the last 8 days, at most 5000 per agent) go by agent
and 15 minutes in UTC, a request counted once across files (a forked session copies messages),
and the PWA folds them into its own today and last 7 days. Costs are estimates per request from
the API list prices built into `server/agent_pricing.go` (exact id, else the longest prefix
followed by a date or a word; a long request may pay a long context price); a model without a
price only counts tokens. The overview's `sessionUsage` is read in the background, one session
at a time, as the changes are.

### Files a session changed (`/api/mux/panes/{id}/agent/touched`)

`server/agent_touched.go` reads, with its own `journalScanner` per agent, the paths of the tool calls
that changed a file: Claude Code's `Edit`, `MultiEdit`, `Write` and `NotebookEdit` whose result is
not an error (a call still waiting for its result counts as running), Codex's completed
`FileChange` items and a legacy rollout's successful `patch_apply_end` events. A relative path is
made absolute against the cwd the journal records. The session's own rows and its subagents'
files (`sessionFiles`) are added up, a file changed only by subagents marked so; a sidechain row
of the main transcript and the history a subagent's rollout copies from its parent are skipped.
A file changed by a shell command is never seen.

An OpenCode session has no journal: `server/agent_touched_opencode.go` reads its assistant messages
through its service (`type=assistant`, newest first, at most 5000) and keeps its `edit` and `write`
calls by their `path` and its `patch` calls by the file lines of their patch text, completed or
still running; a failed or declined call (`error`), a fork's copies of its parent's messages
(`msg_…_<n>`) and other tools are skipped. Paths are made absolute against the directory the
service records for the session; its subagents' sessions (`parentID`, two levels) are read the same
way. `session.diff` is not used: it compares snapshots, so it holds shell commands and the user's own
changes too. An idle session's list is kept until its `time.updated` or `time.idle` changes.

`server/agent_touched_route.go` compares each path with the pane root as a string first (without
case on Windows and macOS), so a path outside it is never looked up on disk, then resolves the ones
inside and drops, only counting them, those that lead outside or that Files never serves (a deny
dir, the git dir); the 2000 latest of the root are kept. The reply holds only paths relative to the root: the PWA joins them with
the git status Changes already read and opens a diff or a file through the Files routes, so no
content goes through this route. A view-only device gets only the root's tracked files it may read,
by name. In the PWA, Changes offers "Changed by this session" for a pane running Claude Code,
Codex or OpenCode (polled every 5 s while shown), and an old session of the history lists its files under
"Files changed".

### Agent subagents (`/api/mux/panes/{id}/agent/subagents`)

`server/agent_subagents.go` lists the subagents of a pane's Claude session from
`<claudeDir>/projects/<proj>/<sessionId>/subagents`: each `agent-<id>.meta.json` gives the type,
description and `parentAgentId` (nesting), and each `agent-<id>.jsonl` its start (first line), last
tool and tokens (its tail: input, cache read, cache write and output of the last assistant row that
is not `<synthetic>`, as Claude Code counts a subagent's tokens). Subagents run in the background, so the Agent call's tool result says
nothing about the end; the end is a `queue-operation` row of the session's transcript whose
`<task-notification>` names the agent id and a `<status>` (`completed` is `done`, `killed` and
`stopped` are `stopped`, anything else `error`). Background shell commands write the same rows with ids that match no file and are
dropped. Stopping background agents from the prompt (ctrl+x ctrl+k) writes no such row for them;
Claude Code rewrites each one's meta file with `stoppedByUser: true`, which ends it as `stopped` at the
meta file's mtime, unless an end row comes later or its file is written more than 30 s after that
(resumed). The first read takes the transcript's last `agentTailMax` bytes, later ones go on from
the offset kept per session, so it is never read whole again. When that read found no
`queue-operation` row or did not start at the beginning of the file, a subagent whose file has
been quiet for 10 minutes is taken as done (`statusGuessed`). One read is shared for 2 s; at most
200 nodes and 4 levels (`truncated`). Every step of the directory path must be a plain directory
(no symlink or junction) and only plain files with the expected names are read.

### Agent notifications (`/api/mux/push/*`)

The setting "Notify when an agent needs me" notifies when a pane's agent becomes `blocked`
(from a known other status) or goes from `working` to `done`/`idle`. A missing or `unknown`
status keeps the last known one, and a first sighting never notifies. The PWA
(`pwa/src/utils/agent-notify.ts`) and the server (`server/push_watch.go`) run the same rule,
held to `server/testdata/agent-transitions.json`. The server watcher keys its last statuses by
the pane's key (tmux `%N`, Herdr the pane id), never by the pane id a tmux window move shifts,
so one agent's status is never paired with another's; events still carry the current ids.
Each remembered status keeps the `since` the activity tracker set with it, so a `done` event knows
how long the agent worked before the turn ended: `since` of the finished status minus `since` of
the `working` status before it (time blocked on the user is not in it). The length is unknown
when the `working` status was first seen already in it (`sinceFirstSeen`), a `since` is missing,
or it goes back; it decides who hears of the event and never goes into the push payload. A status
read again keeps the `since` it began with, since a read that began before a newer one carries the
newer one's `since`.
Each device picks which finished turns alert it (`notifyDone`: off, long turns of 60 s or more,
always), saved with its push subscription (`doneMode`) and applied by the page too. While the page
is on screen (visible and focused), an agent of another pane shows the in-app banner
(`components/agent-banner.tsx`, setting `inAppAlerts`) instead of a notification: the page raises it
itself without push; with push, the service worker asks the focused window (`termote-banner` over a
`MessageChannel`, 1 s) and shows no notification once that window showed the banner or wants no
alert for the pane, except to Apple's push service, which revokes a push that shows nothing.

```
Agent status (Herdr event / Claude session file)
  ├── PWA open: each snapshot poll → transitions → notifyDone (done only) → no confirmed push
  │     on this device: on screen → banner (not the pane open; a banner that cannot show
  │     notifies), not on screen → notify through the service worker
  └── server watcher, every 5 s, only with ≥1 sendable subscription or ≥1 desktop feed reader
        → peekSnapshot (never creates) → transitions
        ├── desktop feed (each reader: 64, oldest dropped, numbered; see Desktop socket)
        └── queue (64, oldest dropped) → sender (4 at a time, 5 s each)
              → push service (allowlist, IP check after DNS, no proxy, no redirects)
  notify-sw.js: push → /api/mux/snapshot?peek=1 (3 s) → app badge, names → focused window?
                → termote-banner (1 s): shown or quiet → no notification (Apple: shown anyway)
                → otherwise showNotification
                notificationclick → keep hash in Cache Storage (termote-notify)
                  → focus a window + postMessage(hash), or openWindow
  page: the message, or the kept hash when it shows again (read at 0/0.3/1/2.5 s, taken once,
        kept since the page was last hidden, ≤ 60 s old)
        (iOS resumes a home screen app without delivering the message)
                pushsubscriptionchange → POST the new subscription
```

- **A dialog right after another**: a pane read `blocked` twice in a row raises nothing, unless
  its `since` is newer, as the first dialog was answered through Termote in between. That is told once
  two reads show it, since a status may lag just after an answer (`newDialog` in
  `server/push_watch.go` and `pwa/src/utils/agent-notify.ts`). A dialog answered in the terminal
  between two reads leaves no trace.
- **Unseen turns** (`server/agent_activity.go`, `server/native_viewers.go`): on tmux, Zellij and
  Herdr the server keeps, in memory and shared by every device, which panes ended a turn while no
  one looked, and every snapshot shows them as `done` until someone does. A viewer is a full
  client with the pane on screen (its stream's `visible` frames; tmux counts every pane of the
  session's current window, since one stream follows tab switches; Herdr and Zellij count one
  pane), or a desktop terminal attached to tmux or Zellij that is not Termote's own (tmux: with a
  key in the last 5 minutes, every pane of its window; Zellij reports no activity, so every
  attached client counts, every pane of the tab it shows). A
  view-only client never counts. Seen in Termote, Herdr's `done` shows `idle` while the Herdr app
  may still show `done`. Limits: unseen turns are lost on a server restart and on a psmux tab
  renumbering; a turn shorter than the poll can go unnoticed; the activity log still records
  `idle`; psmux on Windows counts no desktop client (its `list-clients` and ConPTY pids are
  unchecked). hc keeps `herdr.seen`.
- **App badge**: the page counts the panes `blocked` or `done` after each poll; the service
  worker counts them from the snapshot it reads for a push (the payload stays ids only), clears
  the badge on 401/403 and leaves it to a visible page. A device whose page is closed keeps its
  count until the next push or until the page opens. Both count as
  `server/testdata/badge-snapshot.json` says.
- **Watcher**: started by `runServer` only. tmux's `peekSnapshot` reads the sessions there
  without `ensureSession`, so a closed default session is not recreated, and the others still
  notify; `snapshot?peek=1` (the service worker naming a push) reads the same way; Herdr's `Snapshot` is cached
  and has no side effects (only a full client's snapshot route may start Herdr, never the watcher). Reads and sends run apart, so a slow push service never delays a
  read. A 404/410 drops the subscription; 401/403 is logged and kept; 429 backs that push
  service off for its `Retry-After` (at most 1 h), a timeout for 1 minute.
- **Payload**: `{groupId, tabId, paneId, kind}`, aes128gcm (RFC 8291), VAPID (RFC 8292,
  `sub` = `https://termote.ohnice.app`, 12 h tokens), `TTL: 3600`, `Urgency: high` for both
  kinds, `Topic` = HMAC of pane and kind. Standard library only (`server/webpush.go`).
- **Storage** (`server/push_store.go`): `<stateDir>/push/` (0700): `vapid.json` (private key,
  `topicKey`, `bindKey`) and `subscriptions.json` (at most 20, the least recently subscribed
  evicted), both 0600, written through an `O_EXCL` temp file and a rename. Each subscription
  carries `gen` = HMAC(bindKey, user + the verifier's `genSecret`: the saved hash, or a plain
  password); a server started with another credential drops the others.
- **PWA** (`pwa/src/hooks/use-push-subscription.ts`): subscribes in the click that turns the
  setting on (a repair started meanwhile waits for it), and repeats the subscribe POST (an
  upsert) on load, when `caps.push` turns on, every 10 minutes while shown and when shown again
  after as long; a new server key makes it subscribe again. Nothing subscribes while the active
  service worker answers an older version than 3 (2 has no settings proposal push, 1 no push
  handler).
  The page notifies itself only while the server has not confirmed this device's
  subscription. Log out removes the subscription first.

### Settings proposals (`/api/mux/settings/proposal`)

An agent proposes PWA settings with `termote settings propose <json>`; every browser shows them and
the user applies them there. The settings stay in each browser; the server only holds the newest
proposal, in memory, for 15 minutes.

```
termote settings propose ─ checks with server/pwa_settings_schema.json
  └── local socket only → POST /api/mux/settings/proposal (TCP, bridge: 403 cli_only)
        → checked again → kept (one, 15 min) → audit line (keys only)
        → Web Push {"kind":"settings"} (at most every 5 min)
snapshot.settingsProposal {id, expiresAt} (never over the machine bridge)
  └── PWA (no machine open) → GET /api/mux/settings/proposal → before/after table
        → Apply: this browser's storage through settings-registry.ts; Dismiss: hidden here
```

Settings > Data moves the same settings between browsers through the same table.
Notifications and the app badge are never proposed, exported or imported.

## Machines over SSH

The main server reaches the Termote of other computers (`termote machine add`, `server/cli_machine.go`).

```
PWA ──► main Termote ── /api/machines/{id}/mux/* ──► ssh -S <master> ... -- <alias> bridge
                                                       │ (key: command="termote bridge",restrict)
                                                       ▼
                                          machine: termote bridge ──► <port>.bridge.sock
                                                                         │ authMachine, role from
                                                                         ▼ X-Termote-Role
                                                                      /api/mux/* there
```

- **Remote side** (`server/bridge_socket.go`, `server/cli_bridge.go`): the native server opens a bridge
  socket beside the CLI's. `termote bridge` writes `TERMOTE-BRIDGE 1 <version>` and joins stdin/stdout to
  it. Requests there are `authMachine`, view unless `X-Termote-Role: full`, and never reach devices,
  sign-ins, Web Push or sign-in links.
- **Transport** (`server/machine_link.go`, `server/machine_conn.go`): one ControlMaster per machine (not on
  Windows), one ssh per HTTP connection, all tracked and stopped with the server; status
  `connecting|online|offline|unauthorized|hostkey|incompatible` with a backoff after a failure.
- **API** (`server/machine_routes.go`, `server/machine_proxy.go`): `GET /api/mux/machines` lists machines
  and their agents (a poll of each one's snapshot); `/api/machines/{id}/mux/{rest}` forwards an allowlist of
  routes after this server's guards, with the cross-site checks done at the edge. Forwarded streams sit in
  a hub of their own that a revoke or sign-out closes. Web Push events of a machine carry `machineId`.
- **PWA** (`pwa/src/utils/api-base.ts`): the open machine is the page's `?machine=<id>`; `apiBase()`
  sends pane, files and stream requests to it, while health, sign-out, Web Push, devices and sign-ins stay
  local (`LOCAL_API`).

Every invariant: [`security-invariants/machines.md`](security-invariants/machines.md) (Machine bridge, Machines CLI,
Machine transport, Machine proxy, Machines list).

## Desktop socket

The desktop app reaches the server without a TCP port, through a third socket beside the CLI's and the
bridge's (`server/desktop_socket.go`, `server/cli_desktop_link.go`, `server/desktop_events.go`).

```
desktop app ── spawns ──► termote desktop-link (natively, or wsl.exe -- termote desktop-link)
     │                         │ TERMOTE-DESKTOP 1 <version>, then one yamux session over stdio
     └── one stream per ──────►│ each stream: dialSocketOS (owner check) ──► <port>.desktop.sock
         HTTP connection                                                    │ signs in as over TCP
                                                                            ▼
                                                                      /api/mux/* here
```

- **Socket** (`server/desktop_socket.go`): `<stateDir>/run/<port>.desktop.sock` or the pipe
  `termote-<SID>-<port>-desktop`, opened by `serveLocalSocket` with the CLI's and the bridge's. A transport
  only: a request there signs in as over TCP (the app pairs once as a full device), never as the CLI or
  another Termote. Host `termote.desktop`, accepted there only; audit and rate limit `ip=desktop`.
- **Link** (`server/cli_desktop_link.go`): one long-lived process per app, since starting one per
  connection costs about 300 ms on Windows. It checks the server end's owner before its greeting and for
  every stream, and joins each stream to a new connection to the socket (`joinConn`, shared with
  `termote bridge`).
- **Notifications** (`server/desktop_events.go`): `GET /api/mux/desktop/events`, on the desktop socket
  only, streams the push watcher's events as NDJSON (a `hello` line, then one numbered event per line).
  The watcher reads the panes while a reader is connected even without a Web Push subscription; each
  reader has its own bounded buffer, and the feed ends when shutdown starts. With `--lan`, an `addresses` line says
  that the machine's addresses changed, and the app reads those it offers again.

Every invariant: [`security-invariants/access.md`](security-invariants/access.md) (Desktop socket) and
[`security-invariants/machines.md`](security-invariants/machines.md) (Desktop link).

## Desktop app

The app (`desktop/`, its own Go module on Wails v3) shows the PWA's desktop build (`pnpm build:desktop`,
embedded) in the system webview: WebView2 on Windows, WKWebView on macOS, WebKitGTK 6.0 on Linux. It never
opens a TCP port and runs no server of its own; it signs in as a paired full device.

```
webview (wails://localhost, the embedded PWA)
   │ fetch /api/* + X-Termote-Desktop (per-launch token, main frame only)
   ▼
asset middleware (internal/core/proxy.go) ── checks the token, Origin, Sec-Fetch-Site
   │ Host termote.desktop, the device cookie the app keeps; page cookies removed
   │                                    terminal: Wails Streams (internal/core/streams.go)
   │                                       └─► WebSocket /api/mux/stream over the same link
   ▼
yamux stream ──► termote desktop-link (natively, or through wsl.exe -d <distro> in a login shell)
                     └─► <port>.desktop.sock ──► the server, as in "Desktop socket" above
Go side alone: GET /api/mux/desktop/events ──► native notifications (internal/core/notify.go)
```

- **Icon badge** (`internal/core/badge.go`, `desktop/badge.go`): the webview has no Badging API, so the
  page posts its count (`applyBadge` in `pwa/src/utils/app-badge.ts`, only when it changes) to
  `POST /desktop/badge` (token, `{"count": 0..9999}`). Go shows it through Wails' dock service, started by
  hand and never bound to the page: the dock's badge on macOS, an overlay on the taskbar button on Windows
  (`99+` past 99; applied again when a window of the app gets the focus, since the overlay goes to the window
  Windows last focused), and on Linux a Unity LauncherEntry signal on the session bus for `termote-desktop.desktop`,
  which the docks of KDE Plasma and Ubuntu show (others ignore it). 0 clears it, and so does the offline page
  (no page counts there); after a target switch the new page sends its own count.

- **Windows** (`windows.go`, `internal/core/windows.go`): the webview opens no window itself; "Open in new
  window" asks Go (`POST /desktop/window`), which opens a Wails window on a link of the app, built from the
  same options as the main one (device permissions, shortcuts, token). Each window's title follows its
  page's `document.title` (`POST /desktop/title`), with Go's own " — Termote" after it. Changing the
  target, the offline page and closing the main window close them. The proxy lets the page call only the
  Wails runtime's clipboard and browser-open methods (`internal/core/runtime_filter.go`).
- **Targets** (`internal/core/targets*.go`): "This computer" and, on Windows, each WSL distro; the choice
  and each target's device cookie are saved apart in the app's config dir (0600).
- **Web access** (`internal/core/webtoggle.go`): the menu runs the target's `termote restart --web[=false]`
  after a confirmation (restart keeps the registered service and the `PATH` start gave it; a Termote without
  it is told to update), and restarts in the previous mode when health fails after it. Off while LAN, Tailscale,
  Cloudflare or a proxy header is saved, it lists them with their addresses, then turns them off together through
  the start options (`StartOptions.PreviewFrom`/`Apply`, `WebOffChange`). While the port is on, Open in Browser
  and Copy &lt;address&gt; use the addresses `status --json` gave (`WebLinks`).
- **Packaging** (`scripts/package-desktop.sh`, `.github/workflows/desktop.yml`): a Linux AppImage (GTK and
  WebKitGTK from the system), a macOS zip of `Termote.app` (signed ad hoc), a Windows zip; CI builds them on
  pull requests that touch the app, the release signs them into `checksums.txt`. Not code signed or
  notarized yet.

Every invariant: [`security-invariants/desktop.md`](security-invariants/desktop.md) and, for the release,
[`security-invariants/release.md`](security-invariants/release.md) (Desktop app release).

## Paired devices and the view-only role

The code is `server/auth_role.go` (roles, the default refusal), `server/device_store.go` (store),
`server/device_pairing.go` (codes), `server/device_routes.go` (routes, revoke), `server/pair_page.go`
(`/pair`) and `server/cli_devices.go` (`termote pair`, `termote devices`).

- **Identity**: `basicAuth` tries the session cookie, then the device cookie
  `termote_device_<store id>`, then Basic. Session and Basic are always `full`; a device carries its
  role, and a role other than `full` (empty, unknown) reads as `view`; `--no-auth` has no identity and
  is `full`. The snapshot reports `caps.role`, `caps.devices` and `caps.viewStream`. A view-only
  client's Chat transcript is the conversation's words only: no tool part, no note, and a
  compaction summary as `Context compacted` (`viewTranscript`).
- **Store**: `<stateDir>/devices/` (`key.json`, `devices.json`, 0700/0600), only the SHA-256 of each
  token; at most 50 devices. Records of another password are ignored, not deleted; `start --fresh`
  deletes them. The container keeps the directory in the volume `termote-state-<uid>`.
- **Pairing**: a 10-character code (`XXXXX-XXXXX`), 5 minutes, once, at most 5 waiting, redeemed by
  `POST /pair` under its own rate limiter. A browser already signed in is refused (409). Only the
  password (a session, Basic auth: the CLI) makes a `full` code; a device asking gets 403
  `full_needs_password`, also when it sends Basic credentials too (the device cookie is tried first).
  A code is refused once its maker is revoked, and redeeming one whose maker went meanwhile pairs
  nothing ("This code is no longer valid", `creator_gone`, not counted as a wrong code): the maker is
  checked live and valid in the same write that adds the device.
- **Time limit**: `validFor` (seconds, `[3600, 400 days]`, absent or 0: none; else 400
  `invalid_validity`) becomes the record's `validUntil`, counted from the pairing. A maker with a
  limit must give one and gets it cut to what it has left, and the store cuts it again at the
  pairing, so a device never outlasts its maker. A record with a limit stores its hash as
  `v2:<sha256>`: a release before this one never matches it (a downgrade fails closed), and a `v2:`
  hash without `validUntil` (an older release wrote the file back) is expired. Past `validUntil`
  (`now >= validUntil`) the cookie is refused and cleared and `alive` is false; one timer per
  process, set to the nearest `validUntil` after every change or reload of the file, closes the
  device's streams, stream tokens and codes when it is reached. Expired records stay listed
  (`expired`) and count towards the 50 until revoked. The cookie's `MaxAge` stays 400 days.
- **Lineage**: each record has `pairedBy` (`password` for the CLI over Basic auth or the local
  socket, `session:<id>` for a browser signed in with the password, or the maker's device id;
  absent in older records, listed as `unknown`). A full device pairs view devices only and a view
  device pairs nothing, so the tree is one level deep under a device or a session. A code carries
  the same creator; a session's end (revoke, Log out) drops its waiting codes, and `add` refuses a
  code whose session is gone (409 `creator_gone`), asked under the devices lock.
- **Audit**: one `audit:` line in the server log per `pair-code`, `pair`, `revoke` (`by`:
  `password`, `session:<id>` or `device:<id>`; `via`:
  `devices`, `cli`, `logout`, `repair`; `cascade`), `device-expired` (once per device and process)
  and `login via=form`; every value quoted (`strconv.Quote`), never a token, code, password or
  cookie. Basic sign-ins are not logged (the CLI and its health polls sign in on every request).
  Behind a proxy `ip` is the proxy's. See [`security-model.md`](security-model.md).
- **View-only**: `basicAuth` refuses every write method with 403 `view_only` before any handler
  (except logout); handlers repeat the check with `requireWriteRole`. Reads that change state have
  a view branch: the snapshot does not recreate sessions, a tmux stream attaches read-only to the
  active window (tmux 3.2+; older tmux and psmux: 501), a Herdr stream is `observe` only, a Zellij stream is `zellij subscribe`
  on one pane (read-only by construction, no history scrolling), and every
  input frame, resize and `drive` is dropped. Files only in a git repo that is neither the server
  user's home dir nor above it (nor the container's `/workspace` when it holds the host home), and
  only the paths `git ls-files -c` lists (Find's 30 s cache), anything else 404; Changes leaves out
  untracked files;
  no `reveal=1`, no `content?hash=1`, no `find?ignored=1`; `agent/prompt` carries no `promptId`.
- **Revoke**: removes the record, drops its stream tokens, closes its open streams and the codes it
  made; a running request finishes. `DELETE /api/mux/devices/{id}` (Settings > Devices & sign-in, `Termote
  devices revoke`) also removes every live record whose `pairedBy` is the id, in the same write, and
  answers their ids; Log out and a view device paired again revoke only the device itself. A second
  process sharing the state dir refuses the revoked devices once it reads the file again (at most
  each second), but does not close the streams it has open.

## Deployment Modes

### Container Mode (All-in-one)

```bash
termote container up
```

Single container with Termote + tmux, Herdr or Zellij (no ttyd).
Uses `Dockerfile` (`debian:stable-slim`, pinned by digest, `tini -s` as PID 1) and `entrypoint.sh`.
Runs `ghcr.io/lamngockhuong/termote:<version>` (from 1.10.0 by the digest in the release's
signed `image-digest.txt`) with podman (preferred) or docker; from a git
checkout (or `--build`) it builds `termote:local` from the Dockerfile instead of pulling.

**Container Runtime:** Auto-detects podman or docker (podman preferred).

`container up --mux herdr` sets `TERMOTE_MUX=herdr`: `entrypoint.sh` then starts `herdr server`
(a child of tini, without any `TERMOTE_*` variable) with `XDG_CONFIG_HOME=/tmp` and
`HERDR_SOCKET_PATH=/tmp/herdr/herdr.sock`, creates the workspace `main`, and exports only
`HERDR_SOCKET_PATH` so `termote serve` uses the same socket (its config directory stays out of
the world-writable `/tmp`). A server that does not answer within 10s
stops the container. The Herdr binary is pinned by version and sha256 per arch in the
`Dockerfile`. This Herdr sees only the container's terminals.

`container up --mux zellij` sets `TERMOTE_MUX=zellij`: `entrypoint.sh` uses
`ZELLIJ_SOCKET_DIR=/tmp/zellij`, writes the container's own Zellij config when none exists (no setup
wizard, tips or release notes) and starts the session `main`. The image ships Zellij 0.45.1, the
static build without Zellij's web server, pinned by version and sha256 per arch.

The container runs as the host uid, which cannot create directories in the root-owned
`/home/termote`; the image creates `/home/termote/.cache` mode 1777 (sticky, like `/tmp`) so
`termote serve` can create its upload dir `~/.cache/termote/uploads` (0700, its own). The
agent runs in the same container, so the path it is given is valid there. `/home/termote/.config`
is 1777 too, so a password the entrypoint generates (neither `TERMOTE_PASS_HASH` nor `TERMOTE_PASS`) goes to
`~/.config/termote/password` (0600) rather than to the container log; where it cannot be written
(a read-only root), the entrypoint stops with an error instead of printing it.

### Native

```bash
termote start
termote start --mux herdr   # Herdr backend instead of tmux
termote start --mux zellij  # Zellij backend (Linux, macOS)
termote start --mux hc      # herdr-core: the terminals herdr-app shows
```

All services run natively (no container): Termote on port 7680 (7690 on Windows) serving the
PWA, the terminal stream and the API. `start` detects the backend the first time (herdr if its
socket answers, else tmux, else the first of herdr, zellij and hc that `--mux` would accept:
installed, Zellij 0.45.0 or later, hc `hcMinVersion` or later), registers the server with the OS supervisor (systemd user unit,
launchd agent, or a Windows Scheduled Task) and starts it.

Auto-detects OS via `runtime.GOOS`. Works on macOS, Linux and Windows (with psmux instead of tmux,
or Herdr on every OS; Zellij on Linux and macOS, native `--mux zellij` is refused on Windows
before anything is saved). `start` passes `ZELLIJ_SOCKET_DIR`, `XDG_RUNTIME_DIR` and, on macOS,
`TMPDIR` from its shell to the service, so it sees the same Zellij sessions as that shell.
herdr-core only with `--mux hc` or the menu: `start` finds `hc` on `PATH` (absolute), checks it is
0.1.16 or later and saves its path, and its shell's `HC_SESSION` and `HC_SOCKET` (one the shell lacks
keeps the saved value) in the config, so the service talks to the same core on every OS.
A container refuses `--mux hc`.

### With Tailscale

```bash
termote start --tailscale myhost.ts.net
termote container up --tailscale myhost.ts.net
```

- Auto SSL via `tailscale serve --bg` (no manual cert management, never run with sudo)
- Access via Tailscale network (default port 443); the Tailscale name is also added to the
  Host allowlist automatically
- `serve` re-applies the mapping at every start (boot, restart, update) and removes it when it
  stops, so the name never leads to a port another user could take; `stop`,
  `start --no-tailscale` and `uninstall` remove only Termote's own mapping
  (`tailscale serve --https=<port> off`, never `serve reset`)

### With a Cloudflare Tunnel

```bash
termote start --cloudflare term.example.com
termote container up --cloudflare term.example.com
```

- The user runs `cloudflared` (a service pointed at `http://127.0.0.1:<port>`); Termote never runs
  it nor holds its token, only allows the hostname as a Host and shows its URL
- Failed sign-ins count per client by `CF-Connecting-IP` (`rateKey`, `px:<address>`), all of them
  under the shared cap for proxied attempts; `--proxy-client-header` names another header
- `start`, `container up`, `status` and `panel` probe the hostname from outside and warn when
  Cloudflare Access is not in front of it (`server/cloudflare.go`)

### Uninstall

```bash
termote uninstall [--purge]
```

Removes the service registration, Termote's Tailscale mapping, the `termote` command, the
install root, the upload store and the `agents start` prompt files (caches, `removeUploads` and
`removeStartPrompts`) and the orchestrator skill Termote wrote (`removeInstalledSkills`, the same
checks as `skills uninstall`; not from a checkout while a release is installed); the saved config and logs stay unless `--purge` is
given (the command prints both paths). The trash of the Files view's deletes
(`<cache dir>/termote/trash`) stays too, since those are the user's files and not a cache; the
command prints its path, and `--purge` removes it (`removeTrash` in `server/install_layout.go`). The
worktrees of `agents start --worktree` (`~/.termote/worktrees`) are the user's code: never removed,
`--purge` included; the command prints the folder. On Windows the running binary stays locked, so
`uninstall` starts a windowless PowerShell in a console of its own (`CREATE_NO_WINDOW`; with
`DETACHED_PROCESS` Windows PowerShell exits without running the script) that waits for its PID
to exit, then removes what was left (`removeLater` in `server/install_layout.go`). The
launcher `bin\termote.cmd` runs the exe after `(goto) 2>nul`, which leaves the batch first, so
`cmd.exe` never reads it again after `uninstall` deleted it and the exe's exit code is kept
(`& exit /b` reads on to the end of the file and returns 0 under `cmd /c`).

### Self-Update

```bash
termote update                  # Update to the latest stable 1.x release
termote update --version 1.0.1  # Pin to a specific version
termote update --force           # Force reinstall current version
```

**Update flow** (`server/cli_update.go`):

1. Fetch the newest published stable 1.x release from GitHub (the releases list, not the tags: a draft still waiting for approval already has its tag) (or use `--version` to pin)
2. Download the archive and its checksum (mandatory), verify it; from 1.10.0 the checksum comes
   from the release's `checksums.txt`, whose Ed25519 signature (`checksums.txt.sig`) must verify
   with the key pinned in the binary (`server/release_sign.go`). The download's percentage shows on a terminal
   and in the desktop app (`server/cli_update_progress.go`)
3. Unpack into `versions/<v>`, switch the `current` pointer atomically
4. Restart the service, wait until health reports the new version and keeps answering
5. Otherwise switch `current` back to the previous version and restart it (both kept)

**Safeguards:**

- Refuses to run from a git checkout, or for a binary not installed by the installer; a Homebrew
  install is told to run `brew upgrade termote && termote restart`
- Without `--version`, refuses a release older than the running one, except from a pre-release
  (going back to the newest stable); with `--version`, warns on downgrade and goes back
- Without `--version`, refuses to go from a signed release (1.10.0 or later) to one before 1.10.0
- Skips reinstall if already on target version (unless `--force`)
- Preserves the saved config and service registration; keeps only the current and previous
  version on disk

## Security Model

1. **Network**: VPN/Tailscale or local network only
2. **Auth**: Basic auth over HTTPS (use `--no-auth` for local dev only); an empty saved
   password no longer disables auth — `start` generates a new one and prints it once; only its
   argon2id hash is saved (`server/password_hash.go`), so nothing shows it again (`termote restart
   --fresh` sets a new one); a paired device signs in with its own cookie and
   role instead (see [Paired devices and the view-only role](#paired-devices-and-the-view-only-role))
3. **Session cookies**: Stored after initial basic auth to prevent double prompts on mobile;
   Log out (`POST /api/mux/logout`, a JSON write under the same guard) removes the session on
   the server and expires the cookie, so a copied cookie stops working too. Cookies are not
   bound to a port: any service on the same host name receives this one, so Termote needs a host
   name of its own (accepted, see the deployment guide). Only a browser gets a session from Basic
   auth (`Sec-Fetch-Mode`, a page load, or a session cookie it already holds), so curl and the CLI
   never push real sessions out of the 256 kept; see item 18 for the list and revoke
4. **Host allowlist**: every request's `Host` header must match loopback, the address the
   request arrived on when `--lan` is set, the Tailscale name (`--tailscale`), the Cloudflare
   hostname (`--cloudflare`), or a name added
   with `--allow-host`; there is no wildcard, so DNS rebinding from an attacker-controlled page
   cannot reach the server
5. **Write/CSRF guard**: state-changing `/api/mux/*` requests must be same-site
   (`Sec-Fetch-Site`/`Origin` on the allowlist) and `Content-Type: application/json`, except
   `/api/mux/uploads` and `files/image`, which take a raw `image/png|jpeg|gif|webp` body, and
   `files/upload`, which takes a raw `application/octet-stream` one: those types are not
   CORS-safelisted either, so another site's request still needs a preflight that is never
   answered; multipart, `text/plain` and urlencoded bodies, which a form posts without one, stay
   refused
6. **Terminal access** (`/api/mux/stream`): same Origin check, plus a single-use 30s-TTL token
   minted by `/api/mux/stream-token` and consumed on WebSocket upgrade. Every paste (Ctrl+V,
   the iOS Paste menu, the toolbar) loses its end-of-paste markers and control characters other
   than tab and line breaks before it is sent, so text a page put on the clipboard cannot end a
   bracketed paste early and reach the program as typed keys
7. **Herdr guard**: `--mux herdr --no-auth` is refused unless `--allow-herdr-no-auth` is also
   given, since Herdr exposes every workspace on the host, not just this session's pane. tmux
   likewise lists every session on its server, the user's own included (accepted): ids and
   targets are exact (`$N`, `=name`), so no request reaches a session by a prefix of its name.
   `--mux hc --no-auth` likewise needs `--allow-hc-no-auth`: herdr-core has no auth of its own,
   so serve refuses it too, and never runs it in a container
8. **Session**: tmux isolates terminal processes; Herdr sessions are isolated by Herdr itself.
   Zellij, like tmux, exposes every running session of the user and has no extra `--no-auth`
   guard; keys and Chat messages reach a Zellij pane only through a Termote client's PTY, never
   argv, which other local users could read
9. **Rate limiting**: 5 failed basic-auth attempts/min per IP (per tailnet login behind
   `tailscale serve`, with 30/min for all of the proxied attempts together and 30/min for the rest
   of loopback), and 20/min per IPv6 /64 → 429
   (expired entries swept at most every 10s, so many source addresses cannot make each failure
   scan the whole table);
   failed logins, blocked clients and rejected Hosts are logged with the client address (never
   the credentials), each at most one line per 10s
10. **Agent chat**: on tmux/psmux the server reads only the transcript in the Claude config
    dir of the process found in the pane, proven by its start time (Herdr names the session
    itself, read from the server user's config dir); a Codex rollout only when a process named
    `codex`, not an `app-server`, holds it open for writing inside its `CODEX_HOME/sessions`,
    the identity checked again after opening; every write, Codex's included, re-checks the
    target and the screen and sends nothing on doubt, and a Codex approval dialog is answerable
    only where Herdr reports the agent blocked (read only on tmux); a message's images are
    upload ids resolved by the server, never paths, and a failed send clears the input box
    (one `C-c`) only when it holds nothing but its own paste; markdown images in the Chat
    view never load
11. **Files and changes**: reads, plus `PUT content` saving a text file, `POST create`
    making an empty one, never replacing anything, and `POST delete` moving a file into a 0700
    trash only when its hash is the one the client read (see above); paths confined to the pane's root by `os.Root`; Termote's
    config/state dirs, `/proc`, `/sys`, `/dev` and `.git` never served (a path differing only in
    case is checked by directory identity, for mounts that ignore case); sensitive files only
    with `reveal=1`; git run without a shell and with every repo-configured program disabled;
    `Sec-Fetch-Site`/`Origin` checked on these GETs too
12. **Image uploads**: at most 10 MB and 2 at a time; the 60s read deadline every request gets
    grows to 5 minutes only after auth and once the upload has a slot; the type is read from the bytes; a random server-chosen
    name, written to a `.part` (0600) then renamed, in a 0700 dir that must be a real dir owned
    by the server user; 10 MB reserved against a 200 MB quota before writing; files older than
    7 days go, then the oldest past the quota, never one younger than an hour, and nothing but
    the store's own names
13. **Content-Security-Policy**: every response for an allowed `Host` carries
    `default-src 'self'`; `script-src 'self'` plus the `sha256` of each inline script in the
    served `index.html` (the pre-paint theme script), computed at startup, so no other inline
    script runs; `style-src 'self' 'unsafe-inline'` (xterm.js and React set inline styles);
    `img-src 'self' data: blob:` (`blob:` is an image the page read itself from `files/raw`);
    `connect-src 'self'`, `ws://`/`wss://` of the request's `Host` (a
    name or IPv4 address) and `https://api.github.com` (update check);
    `worker-src`/`manifest-src 'self'`;
    `object-src 'none'`, `base-uri`/`form-action 'self'`, `frame-ancestors 'none'`. With it go
    `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer` (`same-origin` on the
    sign-in and pairing form pages, so their POST carries its Origin) and
    `X-Frame-Options: DENY`. Every E2E spec fails on a CSP violation (`pwa/e2e/fixtures.ts`).
    `isolationHeaders` wraps `hostGuard`, so every response, its 403 included, also carries
    `Cross-Origin-Opener-Policy: same-origin`, `Cross-Origin-Resource-Policy: same-origin` and a
    `Permissions-Policy` turning off camera, microphone, geolocation, payment, USB, serial, HID,
    Bluetooth, MIDI and display capture (never the clipboard)
14. **Web Push**: only the public key leaves the server; subscriptions are never returned.
    Endpoints must be HTTPS on 443 at a known push service (`fcm.googleapis.com`,
    `updates.push.services.mozilla.com`, `web.push.apple.com`, `*.push.apple.com`,
    `*.notify.windows.com`), checked at subscribe, at load and before each send; the address
    dialled must be public (no loopback, private, link-local, CGNAT, ULA, multicast or
    IPv4-mapped), with no proxy and no redirects. Payloads carry ids only; the names are read
    by the service worker from the snapshot and stripped of control, bidi and zero-width space characters
15. **Worktrees** (Herdr; Termote's git for tmux, Zellij and hc): writes go through the write guard and `requireWriteRole`; the GET
    refuses any cross-site or `Sec-Fetch-Site: none` read. Branch and base names are checked
    against git's ref rules and more (no leading `-`, which Herdr would pass to git as an option,
    no `HEAD`, no control, format or space character, so a name cannot pose as another in the
    Remove confirmation). Herdr never gets `trust_repository`, a `path` or `close_group`; its
    messages (git's stderr, with paths) are logged, never returned. A remove is bound to the
    path and branch the user confirmed. On Herdr, create and remove run git with the user's own
    config, hooks and filters included, as typing the command would. On tmux, Zellij and hc no
    path comes from the client (the server builds it from the branch under a fixed base, and
    re-derives a remove's from git's list), git runs only through the files routes' `gitRunner`
    with hooks off (filters off for the checkout and `status`), and the group closes before the
    remove. A remove deletes ignored files.
16. **Connections from other local users** (`server/peer_user_*.go`): a native server (run from
    the saved config, `CheckLocalUsers`) wraps its listener so each connection is checked on its
    own goroutine before its first read or write, never in `Accept`. A client address that is
    loopback or one of the machine's own (`net.InterfaceAddrs`, kept 30 s; a miss re-reads it at
    once unless a read is less than 100 ms old, and an address a read missed is taken as another
    machine's for 30 s, at most 1024 of them) is looked up; another machine's is not. Linux asks `sock_diag` for the exact
    socket (client end local, server end remote), falling back to `/proc/net/tcp*` where netlink is
    refused; only an ESTABLISHED socket with an inode counts, since the kernel reports a closed one
    (TIME_WAIT) as uid 0. A whole-table read (`/proc`, Windows) is shared by every lookup waiting
    for it (`tableSnapshots`), each waiting for a read that started after it asked. Windows reads the owner PID and bind time from `GetExtendedTcpTable` (IPv4 and IPv6
    tables, ESTABLISHED rows), refuses a PID whose process was created after the socket was bound
    (the PID went to another process), and reads that process's token SID; a process whose token
    cannot be read counts as a service only when the Service Control Manager lists its PID as a
    running service's, not a per-user service's (those run as whoever logged on). Trusted: the server's own uid/SID, root
    (`0`) or SYSTEM (`S-1-5-18`), running services on Windows, and each `--allow-local-user`
    name (resolved at start, a missing one skipped with a log line). Under WSL 2 mirrored
    networking (`wslinfo --networking-mode`), a loopback client absent from the tables whose
    server end stays established, looked at twice 10 ms apart, is Windows and is let through.
    At most 64 lookups run at once, 4 `sock_diag` queries among them. No owner found, a closed
    socket, a lookup not done within 2 s: refused. A refusal
    closes the connection and logs `audit: local-user-refused uid|sid=... user=... reason=...
    from=...`, at most once per 10 s per user (64 users, the rest share one limit), the first one
    of a user with the `--allow-local-user` hint. macOS checks nothing (`peerOwner` is nil)
17. **The CLI's local socket** (`server/local_socket*.go`): `runServer` serves the same handler
    on `<stateDir>/run/<port>.sock` (dir 0700 checked owned and not a symlink, socket chmod 0600
    and checked again) or the named pipe `\\.\pipe\termote-<SID>-<port>` (owner the user, named in its SDDL; ACL:
    the user and SYSTEM, remote clients refused, first instance exclusive). Connections accepted there carry a
    context mark set from the connection type only (`localSocketConnContext`), and `basicAuth`
    signs them in as `authLocal`, full, with no password; `hostGuard` accepts the Host
    `termote.local-socket` on that socket only, and audit lines name `ip=local`. The CLI checks
    the dir, then the server end's owner (`SO_PEERCRED`, `LOCAL_PEERCRED`, `LOCAL_PEEREID` on NetBSD, or on Windows the owner
    of the pipe object, `GetSecurityInfo`, never the serving process) is itself or root/SYSTEM, and sends one request on that very connection. A
    missing or untrusted socket, or a read that got no answer, falls back to TCP without a password
    (`tcpRequest`), which only a server with sign-in off answers: the CLI sends no password anywhere,
    and with sign-in on `serve` does not run without this socket. The container opens one CLI socket
    of its own (`server/container_socket.go`), signed in as Basic auth rather than `authLocal`, which the
    host reaches through `<runtime> exec termote socket-request` (`server/cli_container_request.go`); a
    write that was sent but got no answer is never sent again. A stale socket is replaced at start; the
    cleanup at exit removes it only while it is the one made there and nothing answers on it
18. **Password sessions** (`server/sessions.go`, `server/signin_routes.go`, `caps.signins`): each
    session keeps its id (first 16 hex of the token's SHA-256, never the token), creation, last
    use (moved at most once a minute), how it signed in (`form`, `basic`, `link`), address and a
    cleaned User-Agent (200 bytes). `GET /api/mux/signins` → `{sessions, canRevoke}` (same-site
    read, full only), `DELETE /api/mux/signins` revokes every session but the caller's (the CLI
    has none, so all) → `{ok, revoked, devices}`, `DELETE /api/mux/signins/{id}` one →
    `{ok, signedOut, devices}` (404 `unknown_session`). A paired device lists them but gets 403
    `full_needs_password` on a revoke. A revoke removes the session, then its stream tokens, then
    closes its streams (a stream still opening asks `sessionAlive` under the hub's lock and is
    refused), then removes in one locked write the devices the session paired and those they paired
    (`devices`: how many); a failed write leaves the session revoked and answers 500
    `devices_not_revoked`. An id whose session is gone (a restart, Log out, a revoke whose write
    failed) still revokes its devices (`signedOut: false`); with none it is 404. Log out drops only
    the session's waiting codes. `audit: revoke-session id=... by=... via=cli|settings
    signedOut=... devices=<ids>`. `termote signins [revoke <id>|--all]` calls the same routes
19. **Sign-in link** (`server/login_link.go`, `server/cli_login_link.go`): `POST
    /api/mux/login-links` answers `{token, expiresIn}` only to the CLI (Basic auth or the local
    socket; a session or device gets 403 `full_needs_password`), a single-use token valid 30 s, at
    most 5 waiting. When another user's listener holds the port the CLI asks for no token and opens the
    plain link with a warning; otherwise it writes the token
    into `<stateDir>/run/login-<16 hex>.html` (0600, `O_EXCL`) and opens that path; the page posts
    `t` and the deep link `hash` to `/login/link`, on `127.0.0.1` when the link names `localhost`
    (`linkPostHost`: a browser may try `::1` first, which another user could hold unseen on macOS). That POST is urlencoded, 8 KB, and its only
    cross-site exception is `Origin: null` (a `file://` page); a valid token starts a `link`
    session and answers 200 with a script-free page whose `meta refresh` goes on to `/#<hash>`,
    so the `SameSite=Strict` cookie is sent (a 303 would still be cross-site). A dead token shows
    the sign-in form, not counted by the rate limiter. `next` never names `/login/link`. Files
    older than 2 minutes are swept by the CLI before writing one and by `serve` at start

## Scalability Notes

- Single-user design (no multi-tenancy)
- Sessions limited by tmux/Herdr capacity (~dozens)
- Terminal WebSocket connections are persistent; the server caps concurrent streams (16 on Herdr
  outside Windows, whose layout view streams each pane; 8 on other backends) and evicts the
  oldest one past the limit
