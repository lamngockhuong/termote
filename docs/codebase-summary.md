# Codebase Summary

## Directory Structure

Directories and file families only. Each source file opens with a comment that says what it
does; list a family with `ls` (for example `ls server/agent_*.go`) rather than relying on a copy
here.

```bash
termote/
├── Dockerfile, entrypoint.sh   # Container image (Termote + tmux + herdr + zellij) and its entrypoint
├── docker-compose.yml          # Development-only container run from a checkout
├── pwa/                        # React PWA (pnpm workspace package `termote`)
│   ├── src/
│   │   ├── App.tsx, main.tsx   # Root component and entry point
│   │   ├── app-views.ts        # Registry of a pane's views (terminal, chat, files, changes)
│   │   ├── ui-style.ts, index.css # Interface styles and design tokens (--tm-*)
│   │   ├── components/         # One component per file; chat-*, files-*/file-*, changes-*/diff-*,
│   │   │   │                   #   session-*, settings-*, keyboard-toolbar, prompt-card, ...
│   │   │   └── ui/             # Shared primitives (Button, Sheet, Menu, Switch, ConfirmDialog, ...)
│   │   ├── hooks/              # use-* hooks: settings, sessions, mux API, stream, per-pane stores
│   │   ├── i18n/               # t(), <Trans>, Intl formats, messages/<locale>/<area>.ts (EN, VI)
│   │   ├── contexts/           # Theme provider
│   │   ├── types/              # Group/Tab/Pane/AgentStatus types
│   │   ├── demo/               # The interactive demo (--mode demo only): /api/mux and the stream answered in the browser
│   │   ├── desktop-init.ts     # The desktop app's build (--mode desktop, build:desktop → dist-desktop): runs first
│   │   └── utils/              # Pure helpers: terminal bridge, highlighting, Markdown, uploads, deep links
│   ├── scripts/                # check-i18n.mjs: interface text outside t() (none allowed)
│   └── e2e/                    # Playwright specs; every spec imports `test` from fixtures.ts (CSP check);
│                               #   demo.spec.ts runs on the built demo (playwright.demo.config.ts)
├── server/                     # Go server + CLI, one binary, flat `package main`
│   ├── main.go                 # Entry point (`serve` runs the server, no args opens the menu)
│   ├── serve*.go, guard.go, security_headers.go # HTTP server, auth, Host/Origin guards, CSP
│   ├── mux*.go, stream*.go, pty_*.go # Mux interface + tmux/Herdr/Zellij/herdr-core backends, terminal WebSocket, PTY/ConPTY
│   ├── herdr_*.go              # Herdr JSON-RPC client, socket/pipe, observer lifetime
│   ├── zellij_*.go             # Termote's Zellij clients (input, full stream), view-only stream, a pane's shell
│   ├── hc_*.go                 # herdr-core: framed `hc connect`, typed RPC, autostart, attach stream
│   ├── agent*.go               # Chat view: Claude Code, Codex and OpenCode sessions, transcripts, dialogs, input
│   ├── files*.go               # Files/Changes views: pane root, tree, contents, git status/diff, images, saves
│   ├── uploads*.go             # `/api/mux/uploads` image store
│   ├── job_*.go, ask_*.go      # Orchestrator: job ledger, its pull requests and finish, questions for the user
│   ├── gate_*.go, cli_gate*.go # `termote gate`: load, slots, guard process, watcher, caches, `/api/mux/gate`
│   ├── skills/                 # Orchestrator skill embedded for `termote skills install` (and termote-plugins)
│   ├── cli*.go                 # CLI subcommands (start/stop, service, container, update, url, panel, ...)
│   ├── listener_owner*.go      # CLI sends the saved password only to the current user's listener
│   ├── local_socket*.go        # CLI ↔ native server over a Unix socket / named pipe, no password
│   ├── bridge_socket.go, cli_bridge.go # Another Termote over SSH: bridge socket, `termote bridge`
│   ├── machine_*.go, cli_machine*.go # Machines: store, ssh argv/master/transport, list, proxy, update
│   ├── peer_user_*.go          # Refuses connections from other local OS users (Linux, Windows)
│   ├── sessions.go, signin_routes.go, login_link.go # Password sessions list/revoke, CLI sign-in link
│   ├── install_layout.go, release_tags.go, tailscale.go # Install layout, release tags, tailscale serve
│   ├── testdata/               # Recorded agent screens and transcript fixtures
│   └── webui/                  # Embeds the built PWA into the binary
├── desktop/                    # Desktop app (Wails v3, its own Go module): the PWA's desktop build in a webview,
│   │                           #   reaching the server through `termote desktop-link` (desktop/README.md)
│   ├── main.go                 # Wails wiring: window, menu, dialogs, notifications
│   ├── internal/core/          # Proxy, transport, Streams relay, pairing, targets, web toggle, notifications
│   ├── build/                  # App icon, macOS Info.plist and icons.icns, Linux .desktop entry
│   └── winres/                 # Windows manifest and version info (built into rsrc_windows_*.syso)
├── herdr-plugin/               # Herdr plugin manifest (every command runs `Termote ...`)
├── scripts/                    # Release installers (install.sh/.ps1), checkout-only dev shims (termote.sh/.ps1),
│                               #   termote-plugins.sh (the plugin marketplace at each stable release),
│                               #   package-desktop.sh (the desktop app's release packages),
│                               #   dev/ (Android phone testing, docs/android-device-testing.md)
│                               #   perf/ (RAM and CPU before a release, docs/performance-measurement.md),
│                               #   import-library-themes.mjs (the website's theme files, by hand),
│                               #   i18n-status.mjs (what is left to translate, docs/translation-glossary.md)
├── tests/                      # Shell/PowerShell tests (dev shim, installers, entrypoints, Herdr plugin),
│                               #   test-perf-*.mjs, test-check-site-locales.mjs, test-i18n-status.mjs (node --test)
│   └── fixtures/               # Stand-in Claude Code and Codex for the Chat view E2E (Linux)
├── website/                    # Documentation site (Astro Starlight, EN + VI)
├── .github/workflows/          # CI, Release Please, release, website deploy (see CI/CD Workflows)
└── docs/                       # Documentation
```

## Where to Start

Entry points by concern. Behavior lives in the code and its tests; routes, limits and guards are
described in [`system-architecture.md`](system-architecture.md), conventions in
[`code-standards.md`](code-standards.md).

| Concern                                      | Start at                                                                                                                                                                                                                    |
| -------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| App shell: layout, header, menus, deep links | `pwa/src/App.tsx`, `components/app-header.tsx`, `utils/deep-link.ts`                                                                                                                                                        |
| Focus windows (Open in new window)           | `utils/focus-mode.ts`, `utils/open-window.ts`, `App.tsx` (`openLinkFile`, `openInMain`), `hooks/use-git-changes.ts` (`openLink`)                                                                                            |
| Terminal stream and keys                     | `components/terminal-view.tsx`, `hooks/use-term-socket.ts`, `utils/terminal-bridge.ts`                                                                                                                                      |
| Sessions (group → tab → pane)                | `hooks/use-local-sessions.ts`, `hooks/use-mux-api.ts`, `components/session-*.tsx`, `pane-strip.tsx`                                                                                                                         |
| Mobile input                                 | `components/keyboard-toolbar.tsx`, `quick-actions-menu.tsx`, `hooks/use-gestures.ts`                                                                                                                                        |
| Settings                                     | `hooks/use-settings.ts` (keys and defaults), `components/settings-modal.tsx`, `components/settings-search.tsx`                                                                                                              |
| Welcome screen (first visit)                 | `components/welcome-host.tsx` (when, real data), `welcome-sheet.tsx`, `utils/welcome.ts` (facts, `WELCOME_VERSION`), `utils/install-prompt.ts`                                                                              |
| Tour                                         | `components/spotlight-tour.tsx`, `utils/tour-steps.ts` (steps, placement), `hooks/use-anchor-rect.ts`; anchors are `data-tour` attributes                                                                                   |
| Interface text (EN, VI)                      | `pwa/src/i18n/` (`languages.ts`, `index.ts` locales, `catalogs.ts`, `translate.ts`, `i18n-context.tsx`, `trans.tsx`, `format.ts`, `messages/`), `pwa/scripts/check-i18n.mjs`                                                |
| Pane views (terminal, chat, files, changes)  | `pwa/src/app-views.ts`, then `components/chat-*`, `files-view.tsx`, `changes-view.tsx`                                                                                                                                      |
| Images in Files and Changes                  | `components/image-preview.tsx`, `image-compare.tsx`, `hooks/use-image-blob.ts`                                                                                                                                              |
| CSV/TSV as a table in Files                  | `components/table-preview.tsx`, `table-grid.tsx`, `hooks/use-csv-table.ts`, `utils/csv-parse.ts`                                                                                                                            |
| Editing a CSV/TSV table (cells, rows, 409)   | `components/cell-edit-sheet.tsx`, `utils/csv-edits.ts`, `utils/csv-patch.ts`, `file-viewer.tsx`                                                                                                                             |
| Editing a file in Files and Changes          | `components/file-editor.tsx`, `code-editor.tsx`, `file-viewer.tsx`, `markdown-edit-layout.tsx`, `hooks/use-scroll-sync.ts`, `utils/markdown-image-paste.ts`, `utils/cm-languages.ts`, `hooks/use-files.ts` (`useFileDraft`) |
| Creating a file in Files                     | `components/new-file-dialog.tsx`, `files-view.tsx`, `hooks/use-files.ts` (`created`)                                                                                                                                        |
| Server entry, auth, guards                   | `server/main.go`, `serve.go`, `guard.go`, `security_headers.go`                                                                                                                                                             |
| Mux backends                                 | `server/mux.go` (interface + routes), `mux_tmux.go`, `mux_herdr.go`, `mux_zellij*.go`, `zellij_*.go`, `mux_hc*.go`, `hc_*.go`                                                                                               |
| Chat view (server)                           | `server/agent.go`, then `agent_claude*.go` / `agent_codex*.go`, `agent_input.go`                                                                                                                                            |
| Agent overview (server)                      | `server/agent_activity.go` (status since, log), `agent_overview.go`, `agent_subagents.go`                                                                                                                                   |
| Agent overview (PWA)                         | `components/overview-screen.tsx`, `agent-card.tsx`, `needs-me-queue.tsx`, `hooks/use-agent-overview.ts`                                                                                                                     |
| Agent usage (context share, Codex limits)    | `server/agent_context_window.go`, `agent_claude_model.go`, `agent_claude_compact.go`; PWA `usage-*.tsx`, `account-usage-strip.tsx`                                                                                          |
| Agent tokens and estimated cost              | `server/agent_usage*.go`, `agent_journal_scan.go`, `agent_session_files.go`, `agent_pricing.go`, `agent_overview_usage.go`; PWA `usage-totals-strip.tsx`, `session-usage-line.tsx`, `utils/usage-cost.ts`                   |
| Agent history (PWA)                          | `components/status-timeline.tsx`, `subagent-tree.tsx`, `activity-log.tsx`, `hooks/use-activity-log.ts`                                                                                                                      |
| Files a session changed                      | `server/agent_touched*.go`; PWA `components/touched-files-list.tsx`, `hooks/use-touched-files.ts`                                                                                                                           |
| Session history and resume                   | `server/agent_history*.go`, `agent_resume.go`; PWA `components/agent-history-sheet.tsx`, `recent-sessions.tsx`, `hooks/use-agent-history.ts`, `use-resume-session.ts`                                                       |
| Starting an agent in an idle pane            | `server/agent_start.go`, `pwa/src/hooks/use-start-agent.ts`, `components/start-composer.tsx`                                                                                                                                |
| Files and Changes (server)                   | `server/files.go`, `files_root.go`, `files_git.go`, `files_git_commit.go`, `files_raw.go`, `files_write.go`, `files_create.go`, `files_image.go`                                                                            |
| Orchestrator CLI (`termote agents`)          | `server/cli_agents.go`, then `cli_agents_jobs.go`, `cli_agents_ask.go`, `cli_agents_finish.go`, `cli_agents_ci.go`; skill `server/skills/orchestrator/`                                                                     |
| Job ledger and questions (server)            | `server/job_store.go`, `job_routes.go`, `job_owner.go`, `job_deps.go`, `job_ci.go`, `job_finish.go`, `job_grants.go`, `ask_store.go`, `ask_routes.go`, `ask_deliver.go`, `ask_review_files.go`                              |
| Job automation (server)                      | `server/job_run.go`, `job_dispatch.go`, `job_dispatch_gate.go`, `cli_agents_job_run.go`                                                                                                                                     |
| Proposed pull request triggers (server)      | `server/pr_trigger_proposal.go`, `pr_trigger_proposal_store.go`, `pr_trigger_match.go`, `cli_agents_trigger.go`                                                                                                             |
| Job schedules (server)                       | `server/cron_expr.go`, `schedule_store.go`, `schedule_runner.go`, `schedule_routes.go`, `schedule_proposal.go`, `cli_agents_schedule.go`                                                                                    |
| Plan tab and questions (PWA)                 | `components/overview-jobs.tsx`, `job-card.tsx`, `job-detail.tsx`, `overview-asks.tsx`, `review-ask-files.tsx`, `chat-asks.tsx`, `orchestrator-icon.tsx`, `hooks/use-jobs.ts`, `utils/orchestrators.ts`                      |
| Command gate                                 | `server/cli_gate.go`, `gate_run.go`, `gate_slots.go`, `gate_pressure.go`, `gate_guard_*.go`, `gate_watch.go`, `gate_routes.go`, `gate_caches.go`; PWA `components/gate-section.tsx`, `gate-slots.tsx`, `utils/gate.ts`      |
| CLI                                          | `server/cli.go` (dispatch), then the `cli_<command>.go` file (see [CLI](#cli-go-servercligo))                                                                                                                               |

Two things the code does not explain on its own:

- Selecting a tab on Herdr, Zellij or herdr-core changes only which pane this client streams
  (`caps.clientSideSelect`); Herdr's own focus and the user's own Zellij clients stay where they
  were (on Zellij only Termote's client is moved).
- A split tab shows the pane strip on every backend. On tmux each pane is known by its `%N` and
  the stream shows the whole window: picking a pane gives it tmux's focus, shared by every
  client, and the pane shown follows that focus (a view-only device only sees the strip). psmux
  tabs always have one pane.

## Data Flow

```bash
User Input
    ↓
Gesture/Toolbar → sendKeyToTerminal()
    ↓
WebSocket binary frame → /api/mux/stream
    ↓
Termote → PTY/ConPTY → tmux/psmux, Herdr or Zellij pane (herdr-core: a channel of `hc connect`)
    ↓
Terminal output → WebSocket binary frame → xterm.js → display
```

## CLI (Go, `server/cli*.go`)

The CLI is a set of subcommands compiled into the `termote` binary. Run `termote help` for the
current command and flag list — it is generated from the same code that parses them, so it
never drifts from behavior.

**Commands:** `start [options]`, `stop`, `restart`, `status`/`health`, `url`, `panel`,
`container <cmd>` (`up`/`down`/`logs`/`status`), `update [--version X.Y.Z] [--force]`,
`uninstall [--purge]`, `logs [server|all|follow|clean]`, `link`, `unlink`,
`pair`, `devices`, `signins`, `machine <cmd>`, `bridge`, `socket-request` (what the CLI runs in the container), `settings <cmd>`, `agents <cmd>` (the
orchestrator's commands, jobs and questions), `skills <cmd>`, `debug profile <kind>`, `version`, `help agent`, `serve`,
`menu` (no arguments). There is no `install` command in 1.0 (it prints the replacement above).

**Config persistence:** Unix `~/.config/termote/config` (`KEY="value"`, chmod 600); Windows
`%APPDATA%\termote\config.json`. Each password is saved only as an argon2id hash (`password_hash.go`); a
config from before hashes (AES with a per-install `secret` file on Unix, DPAPI on Windows) is read once and
saved again with hashes. See `cli_config.go`.

**Versioned install layout:** `versions/<v>/bin/termote`, a `current` pointer switched
atomically by `update`, and only the current and previous version kept on disk (see
`install_layout.go`).

**Safe self-replacement:** `update` restarts the service to run the new `current` version;
nothing re-execs the running process.

### Release installers (`scripts/install.sh` / `install.ps1`)

Downloads the newest stable release (1.0 or later) (or `TERMOTE_VERSION`) for the OS/arch, verifies its
`.sha256` (mandatory), lays it out under the versioned install root, and prints `Termote
start` — they never start the server or touch any saved config.

## External Dependencies

| Package          | Purpose              |
| ---------------- | -------------------- |
| react            | UI framework (v19)   |
| @xterm/xterm     | Terminal emulator    |
| @xterm/addon-fit | Terminal auto-resize |
| hammerjs         | Touch gestures       |
| lucide-react     | Icons                |
| react-markdown   | Chat view markdown   |
| remark-gfm       | GFM tables, lists    |
| vite-plugin-pwa  | PWA generation       |
| tailwindcss      | Styling              |

## API Endpoints

See [`system-architecture.md`](system-architecture.md#communication-protocols) for the full
`/api/mux/*` shape and the terminal WebSocket protocol. All endpoints validate inputs and
enforce HTTP methods; invalid requests return 400/404/405/413 JSON errors.

## CI/CD Workflows

| Workflow             | Trigger                              | Purpose                                                                                                                                                                                                             |
| -------------------- | ------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `ci.yml`             | Push/PR                              | Build, lint, type check, PWA test, `go test` (Ubuntu/macOS/Windows), the desktop app's vet and test (three OS), Playwright E2E, website build                                                                       |
| `release-please.yml` | Push to `main` / Manual              | Create/update the release PR (draft release), then start `release.yml` on `main` for the new tag's version (`workflow_dispatch`)                                                                                    |
| `release.yml`        | Release Please / Manual, on `main`   | Build assets, push the image by digest, sign `checksums.txt` (after approval in the `release` environment), upload to the draft, move the Docker tags, publish, then call `deploy-website.yml` for a stable release |
| `desktop.yml`        | Called by `ci.yml` and `release.yml` | Package the desktop app (Linux AppImage, macOS zip, Windows zip) with no secret; CI tries the packages on pull requests, the release signs them                                                                     |
| `deploy-website.yml` | Called by `release.yml` / Manual     | Build + deploy the docs site to GitHub Pages (only after a stable release, not on every push to `main`)                                                                                                             |

### Release Flow

```bash
Commits pushed to main
       ↓
release-please.yml opens/updates the "chore: release x.y.z" PR (CHANGELOG)
       ↓
Merge PR → tag created → release-please.yml starts release.yml on the tag
       ↓
release.yml builds assets, pushes the image by digest, waits for approval
           in the `release` environment, signs checksums.txt, uploads to the draft,
           moves the Docker tags, then publishes (never public before both land)
       ↓
Stable release published → release.yml calls deploy-website.yml,
           updates the Homebrew tap and the termote-plugins marketplace
```

### Manual Release

```bash
make release VERSION=1.0.0      # Local: create + push tag
# Or: GitHub Actions UI → Run workflow → enter version
```

See [release-guide.md](release-guide.md) for full details.
