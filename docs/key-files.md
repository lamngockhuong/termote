# Key files

Where the main features live. Each source file opens with a comment saying what it holds; directories
and file families: [`codebase-summary.md`](codebase-summary.md).

| File                                              | Purpose                                                                                            |
| ------------------------------------------------- | -------------------------------------------------------------------------------------------------- |
| `pwa/src/App.tsx`                                 | Main app with gestures, toolbar, settings, sessions                                                |
| `pwa/src/components/keyboard-toolbar.tsx`         | Virtual keyboard for mobile                                                                        |
| `pwa/src/hooks/use-ui-debug.ts`                   | UI debug mode: measures, queues and sends to `/debug/ui`                                           |
| `pwa/src/components/ui-debug-mark.tsx`            | UI debug mode's mark, menu and on-page numbers                                                     |
| `pwa/src/components/settings-modal.tsx`           | Settings dialog: groups in four runs, two of them headed                                           |
| `pwa/src/components/settings-card.tsx`            | A titled card of rows, for a group of several parts                                                |
| `pwa/src/components/settings-search.tsx`          | Settings search: the box, rows that match themselves, gates                                        |
| `pwa/src/components/row-hint.tsx`                 | A settings row's hint: hidden, a card over the row, or a line                                      |
| `pwa/src/hooks/use-row-hint.ts`                   | When a row's hint shows: mouse rest, Tab, a tap on the name; Escape                                |
| `pwa/src/components/welcome-host.tsx`             | Welcome screen: once per device, from the app's real state                                         |
| `pwa/src/components/welcome-sheet.tsx`            | Welcome screen: setup, next actions, areas, EN/VI switch                                           |
| `pwa/src/components/spotlight-tour.tsx`           | Tour: dims the app, lights one part (`data-tour`) per step                                         |
| `pwa/src/utils/tour-steps.ts`                     | Tour steps (phone, desktop), which show, where the bubble goes                                     |
| `pwa/src/i18n/`                                   | `t()`, `<Trans>`, locales, messages per area (EN, VI)                                              |
| `pwa/src/components/language-notice.tsx`          | Once, to a device that picked VI before: the app speaks it now                                     |
| `pwa/src/components/session-tabs.tsx`             | Header tab bar, tab groups; menus: rename, icon, group, move                                       |
| `pwa/src/components/new-tab-form.tsx`             | A new tab's name and icon, under the header's tab bar                                              |
| `pwa/src/utils/tab-group.ts`                      | Tab groups (`review/PR 1`): the bar's order, drops, moves                                          |
| `pwa/src/utils/tab-auto-name.ts`                  | An unnamed tab's shown name: its Claude Code/Codex title                                           |
| `pwa/src/components/tab-icon.tsx`                 | A tab's icon: the picked one, else its agent's logo or default                                     |
| `pwa/src/components/agent-logo.tsx`               | Coding agents' logos (lobe-icons, MIT) keyed by agent name                                         |
| `pwa/src/utils/sidebar-layout.ts`                 | Sidebar layout setting: detailed (tabs listed) or compact                                          |
| `pwa/src/hooks/use-sidebar-width.ts`              | Sidebar width dragged from its right edge, saved in settings                                       |
| `pwa/src/components/compact-group-row.tsx`        | Compact sidebar: one workspace per line, its chip, tab count                                       |
| `pwa/src/utils/group-avatar.ts`                   | Workspace avatar: first letter, a stable `--tm-avatar-N`                                           |
| `pwa/src/components/tab-group-row.tsx`            | Tab groups in a row above the tab bar (tabGroupsLayout)                                            |
| `pwa/src/hooks/use-tab-move-steps.ts`             | Several tabs moved in turn (a tab group moved as one)                                              |
| `pwa/src/utils/pick-group-tab.ts`                 | Tab a picked workspace opens: last shown here, then server's                                       |
| `pwa/src/hooks/use-hidden-workspaces.ts`          | Workspaces hidden on this browser: hide, show, follow renames                                      |
| `pwa/src/utils/hidden-workspaces.ts`              | Their keys; whatever names a workspace filters with `shownIds`                                     |
| `pwa/src/components/sidebar-agents.tsx`           | Compact sidebar's Agents: by status, opens a pane, resizable                                       |
| `pwa/src/components/orchestrator-icon.tsx`        | Orchestrator mark (sidebar, panes, tabs) and chip; opens Plan                                      |
| `pwa/src/utils/orchestrators.ts`                  | Panes that own an unfinished job, an open ask, a machine's job                                     |
| `pwa/src/hooks/use-sidebar-agents-collapsed.ts`   | Agents section folded or not, kept on the device                                                   |
| `pwa/src/components/sidebar-row-classes.ts`       | Row classes of the sidebar's tabs, workspaces and agents                                           |
| `pwa/src/components/connection-indicator.tsx`     | Connection status indicator with retry                                                             |
| `pwa/src/components/localhost-notice.tsx`         | Offers a page opened through localhost the same at 127.0.0.1                                       |
| `pwa/src/utils/loopback-address.ts`               | Why 127.0.0.1, not localhost (::1); the page's 127.0.0.1 URL                                       |
| `pwa/src/components/command-history-dropdown.tsx` | Command search/recall UI                                                                           |
| `pwa/src/components/quick-actions-menu.tsx`       | Quick actions (Actions row of the expanded toolbar, mobile)                                        |
| `pwa/src/hooks/use-scroll-edges.ts`               | Which ends of a scroller hide content, the fading mask                                             |
| `pwa/src/hooks/use-wheel-scroll-x.ts`             | A vertical wheel scrolls a row of tabs sideways                                                    |
| `pwa/src/utils/classic-scrollbars.ts`             | Measures classic scrollbars, which index.css makes thin                                            |
| `pwa/src/utils/context-menu-guard.ts`             | Blocks the browser's menu on chrome, keeps it in text, fields                                      |
| `pwa/src/components/select-text-sheet.tsx`        | Select text: the pane's text to select and copy (phone)                                            |
| `pwa/src/hooks/use-pane-text.ts`                  | Pane text for the sheet: server history, else xterm buffer                                         |
| `pwa/src/utils/copy-text.ts`                      | Clipboard read/write (the app's in desktop), HTTP fallback                                         |
| `pwa/src/components/app-header.tsx`               | Header: session chip / tabs, More menu                                                             |
| `pwa/src/components/pane-layout-menu.tsx`         | Header Pane menu: rename, split, zoom, swap, resize, close                                         |
| `pwa/src/components/pane-rename-dialog.tsx`       | Rename pane: the name, checked as the server checks it                                             |
| `pwa/src/components/meta-chips.tsx`               | Herdr metadata chips (text only); a one-pane tab's name line                                       |
| `pwa/src/components/command-palette.tsx`          | Desktop palette: files, `>` commands, `:` line, `@` tabs                                           |
| `pwa/src/utils/app-commands.ts`                   | The app's commands, for the palette, keys and Settings                                             |
| `pwa/src/utils/palette-match.ts`                  | Palette prefixes, letter matching and ranking, `:line:col`                                         |
| `pwa/src/utils/shortcuts.ts`                      | Key chords: parse, show, refused keys, the keymap                                                  |
| `pwa/src/hooks/use-shortcuts.ts`                  | Saved keys, the one key listener, keys taken in the terminal                                       |
| `pwa/src/components/shortcuts-section.tsx`        | Settings > Shortcuts: change, remove, reset keys                                                   |
| `pwa/src/components/help-shortcuts.tsx`           | Usage Guide > Shortcuts: every key, read only; `?` opens it                                        |
| `pwa/src/utils/shortcut-guide.ts`                 | What that tab lists: commands with their keys, then fixed keys                                     |
| `pwa/src/utils/fixed-shortcuts.ts`                | The keys no setting changes, by area, each with its docs section                                   |
| `pwa/src/utils/editor-shortcuts.ts`               | The editor's keymaps, and its key list made from them                                              |
| `pwa/src/components/brand-mark.tsx`               | Prompt Owl symbol inline (sidebar, header when collapsed)                                          |
| `pwa/src/components/session-switcher-chip.tsx`    | Mobile header chip that opens the sessions sheet                                                   |
| `pwa/src/utils/reorder.ts`                        | Move up/down and drop indexes, groups that can move                                                |
| `pwa/src/utils/text-fold.ts`                      | Search terms: lower case, no diacritics, `đ` as `d`                                                |
| `pwa/src/utils/session-search.ts`                 | Which sessions and agent cards a search matches                                                    |
| `pwa/src/components/session-search-field.tsx`     | Search box and magnifier (sidebar, sessions sheet, overview)                                       |
| `pwa/src/utils/pane-remap.ts`                     | Tab keys: state by pane id follows a shifted tmux id                                               |
| `pwa/src/utils/chat-draft.ts`                     | Chat view drafts per pane (sessionStorage), remapped                                               |
| `pwa/src/utils/pane-view.ts`                      | View and side panel (maximized or not) each pane was left on                                       |
| `pwa/src/utils/files-persist.ts`                  | Files/Changes tabs, drafts, views, recent files on the device                                      |
| `pwa/src/utils/persisted-tabs.ts`                 | Which tab fields are kept, checked when read back                                                  |
| `pwa/src/utils/deep-link.ts`                      | Links: `#/s/…`, `#/overview`, `solo`, `file`, `staged`, `orig`                                     |
| `pwa/src/utils/focus-mode.ts`                     | Focus window (`solo=1`): read once, keeps nothing on device                                        |
| `pwa/src/utils/open-window.ts`                    | Open in new window: `window.open`, Shift for a popup                                               |
| `pwa/src/components/ui/`                          | Shared UI primitives (Button, Sheet, Menu, Switch, ...)                                            |
| `pwa/src/components/ui/resize-handle.tsx`         | Drag/arrow-key handle that resizes the side panel, files list                                      |
| `pwa/src/app-views.ts`                            | Views of a pane (terminal, chat, files, changes)                                                   |
| `pwa/src/utils/lazy-retry.tsx`                    | `lazy()` whose failed import can be retried (`retry()`)                                            |
| `pwa/src/components/lazy-boundary.tsx`            | Error boundary for lazy chunks: fallback and Try again                                             |
| `pwa/src/ui-style.ts`                             | Interface styles (neutral, terminal, native) and accent colors                                     |
| `pwa/src/markdown-style.ts`                       | Markdown styles of Chat replies and Files previews                                                 |
| `pwa/src/chat-width.ts`                           | Chat view column widths (`useChatColumn` applies them)                                             |
| `pwa/src/components/toast.tsx`                    | Toast notification component                                                                       |
| `pwa/src/hooks/use-settings.ts`                   | Settings state with localStorage persistence                                                       |
| `pwa/src/hooks/use-command-history.ts`            | Command history storage and management                                                             |
| `pwa/src/hooks/use-update-check.ts`               | Newest stable release on GitHub (rule of `termote update`)                                         |
| `pwa/src/utils/app-update.ts`                     | Server version vs this page, reload banner, SW skip waiting                                        |
| `pwa/src/components/updates-section.tsx`          | Settings > About: running/newest version, update command                                           |
| `pwa/src/components/mux-update-block.tsx`         | Settings > About: the terminal backend's version and update                                        |
| `pwa/src/components/machine-update-block.tsx`     | Settings > About: the open machine's Termote and its update                                        |
| `pwa/src/utils/star-prompt.ts`                    | Version this browser last ran; star prompt after an update                                         |
| `pwa/src/components/star-prompt-card.tsx`         | Settings > About: the one-time Star on GitHub card                                                 |
| `pwa/src/hooks/use-gestures.ts`                   | Hammer.js gesture handling                                                                         |
| `pwa/src/components/terminal-view.tsx`            | xterm.js terminal component (stream, resize, reconnect)                                            |
| `pwa/src/components/terminal-stack.tsx`           | Terminal area: the active pane, or Herdr's layout view                                             |
| `pwa/src/utils/layout-view.ts`                    | Layout view: when it shows, pane boxes, the font it fits at                                        |
| `pwa/src/utils/backend.ts`                        | Backends streaming one pane at their own size (Herdr, hc)                                          |
| `pwa/src/utils/terminal-bridge.ts`                | Drives the xterm.js terminal (key mapping, clipboard paste)                                        |
| `pwa/src/utils/terminal-webgl.ts`                 | WebGL renderer: load, DOM fallback, CPU renderers, 8 per page                                      |
| `pwa/src/utils/spare-stream-token.ts`             | A stream token fetched ahead (full role, or no sign-in)                                            |
| `pwa/src/utils/term-transport.ts`                 | Terminal stream: a WebSocket, or a Wails Stream (desktop app)                                      |
| `pwa/src/utils/desktop.ts`                        | Desktop build (`build:desktop`): `isDesktop()`, Wails runtime                                      |
| `pwa/src/utils/desktop-net.ts`                    | Desktop: proxy token on every request, links to the browser                                        |
| `pwa/src/desktop-init.ts`                         | main.tsx's first import: installs desktop-net.ts in that build                                     |
| `pwa/src/utils/desktop-save.ts`                   | Desktop: downloads saved through the app's save dialog                                             |
| `pwa/src/utils/desktop-windows.ts`                | Desktop: Open in new / main window through the app's Go side                                       |
| `desktop/main.go`                                 | Desktop app: Wails window, menu, dialogs, notifications                                            |
| `desktop/windows.go`                              | Desktop: windows Go opens for the page, titles, file drops                                         |
| `desktop/internal/core/windows.go`                | Desktop: window and title routes, link grammar, title filter                                       |
| `desktop/internal/core/runtime_filter.go`         | Desktop: the Wails runtime calls the page may make                                                 |
| `desktop/internal/core/proxy.go`                  | Desktop: token and Origin checks, `/api/*` to the server                                           |
| `desktop/internal/core/connect_page.go`           | Desktop: `/desktop/starting`, the startup page, no token                                           |
| `desktop/internal/core/connect_state.go`          | Desktop: a connection's steps and its `startup:` log lines                                         |
| `desktop/internal/core/page_shell.go`             | Desktop: the shared frame of the app's own pages                                                   |
| `desktop/internal/core/html_frame.go`             | Desktop: an HTML preview's frame by one-time key, no token                                         |
| `desktop/internal/core/opgate.go`                 | Desktop: one change per target (web, update, server)                                               |
| `desktop/internal/core/update_page.go`            | Desktop: update routes, its page, the status the PWA reads                                         |
| `desktop/internal/core/self_update.go`            | Desktop: the app's own update: download, ready, restart, quit                                      |
| `pwa/src/components/update-progress-bar.tsx`      | Desktop: the update's bar in the sidebar or the header                                             |
| `desktop/internal/core/server_control.go`         | Desktop: Start, Stop, Restart through the target's CLI                                             |
| `desktop/internal/core/server_page.go`            | Desktop: `/desktop/server*` routes, offline Start, its page                                        |
| `desktop/internal/core/userpath.go`               | Desktop: the user's shell PATH read before the first start                                         |
| `pwa/src/components/server-section.tsx`           | Settings > Termote on this computer (desktop app only)                                             |
| `desktop/internal/core/machines.go`               | Desktop: add and remove machines through the target's CLI                                          |
| `desktop/internal/core/logs.go`                   | Desktop: the target's logs read from their end, emptied                                            |
| `desktop/internal/core/skills.go`                 | Desktop: the orchestrator skill installed per agent                                                |
| `desktop/internal/core/tools_page.go`             | Desktop: `/desktop/machines*`, `/logs*`, `/skills` routes                                          |
| `desktop/internal/core/app_log.go`                | Desktop: the app's own log file, rotation, scrub, Wails filter                                     |
| `desktop/internal/core/app_log_page.go`           | Desktop: `/desktop/app-log` routes, open the logs folder                                           |
| `desktop/internal/core/debug.go`                  | Desktop: debug mode's switch and its trace queue                                                   |
| `desktop/debug.go`                                | Desktop: debug mode wiring, tray click trace                                                       |
| `desktop/internal/core/dump.go`                   | Desktop: goroutine dumps into the logs folder, `--dump`'s command                                  |
| `desktop/internal/core/watchdog.go`               | Desktop: the main thread's watchdog (probe, stall, recovery)                                       |
| `desktop/dump.go`                                 | Desktop: `--dump` and the watchdog's wiring                                                        |
| `pwa/src/components/desktop-app-log.tsx`          | Settings > Desktop app > Desktop app log (desktop app only)                                        |
| `pwa/src/components/machines-section.tsx`         | Settings > Machines: the add, step by step (desktop only)                                          |
| `pwa/src/components/logs-section.tsx`             | Settings > Termote on this computer > Logs (desktop app only)                                      |
| `pwa/src/components/skills-section.tsx`           | Settings > Skills: install for Claude Code, Codex (desktop)                                        |
| `server/cli_machine_consent.go`                   | `machine add` without a terminal: scan, pinned key, user-key                                       |
| `server/cli_machine_ssh_hosts.go`                 | `machine ssh-hosts`: Host names of ~/.ssh/config, offered to add                                   |
| `desktop/internal/core/transport.go`              | Desktop: the `termote desktop-link` process and its yamux                                          |
| `desktop/internal/core/streams.go`                | Desktop: the terminal over Wails Streams                                                           |
| `scripts/package-desktop.sh`                      | Desktop: build and package one platform as a release ships it                                      |
| `.github/workflows/desktop.yml`                   | Desktop: packages for every platform (CI and release)                                              |
| `pwa/src/utils/terminal-probe.ts`                 | E2E only: a terminal's rows read from its buffer                                                   |
| `pwa/src/components/chat-view.tsx`                | Chat view of a pane running Claude Code (lazy-loaded)                                              |
| `pwa/src/components/chat-composer.tsx`            | Chat view message box                                                                              |
| `pwa/src/components/chat-activity-row.tsx`        | Chat view: working line; what a done turn left running                                             |
| `pwa/src/components/chat-tool-card.tsx`           | Chat view tool call: `$` command, output, diff, Artifact link                                      |
| `pwa/src/components/chat-tool-run.tsx`            | Chat view: steps in a row as one run, timed, folded when done                                      |
| `pwa/src/components/chat-file-link.tsx`           | A file path in the Chat view, opened in Files on a click                                           |
| `pwa/src/components/chat-image-viewer.tsx`        | A transcript image, full screen from its thumbnail in the Chat                                     |
| `pwa/src/components/chat-image-thumb.tsx`         | A transcript image shown small in its message, read when near                                      |
| `pwa/src/utils/image-load-queue.ts`               | Thumbnail reads one at a time, retried on 429; viewer's read                                       |
| `pwa/src/utils/chat-file-links.ts`                | Which inline code is a path, its line, the path under the root                                     |
| `pwa/src/utils/file-position.ts`                  | `:line[:col]`, `:start-end` or `:a,b` after a name; find query                                     |
| `pwa/src/utils/line-diff.ts`                      | Line diff of an edit's old and new text, its summary                                               |
| `pwa/src/components/chat-attachments.tsx`         | Images attached to the next Chat message, above the box                                            |
| `pwa/src/components/chat-file-chips.tsx`          | Files dropped on the Chat composer, a chip each                                                    |
| `pwa/src/utils/chat-image-tokens.ts`              | `[Image #n]` tokens that place a message's images in its text                                      |
| `pwa/src/chat-agents.ts`                          | Agents with a Chat view (claude, codex, opencode), with input                                      |
| `pwa/src/components/start-composer.tsx`           | Idle pane's Chat composer: the first message starts the agent                                      |
| `pwa/src/components/agent-mode-chip.tsx`          | The composer's mode chip (modes: `pwa/src/utils/agent-modes.ts`)                                   |
| `pwa/src/components/agent-start-flags-*.tsx`      | Settings → Starting agents: the extra flags each agent starts with                                 |
| `pwa/src/components/cli-start-mode-row.tsx`       | Settings → Permissions: the mode of Claude Code's CLI starts                                       |
| `pwa/src/components/chat-pending-first.tsx`       | The first message's bubble and working row before its session                                      |
| `pwa/src/hooks/use-start-agent.ts`                | Sends a start, follows it (`GET agent/start`), toasts                                              |
| `pwa/src/utils/agent-start.ts`                    | Whether an agent can be started in the pane on screen                                              |
| `pwa/src/components/agent-history-sheet.tsx`      | Session history of a pane: list, read, resume, open or fork                                        |
| `pwa/src/components/agent-history-row.tsx`        | One session of the history: agent, title, age, branch, folder                                      |
| `pwa/src/components/history-transcript-view.tsx`  | An old session's conversation, read only                                                           |
| `pwa/src/components/chat-transcript-list.tsx`     | Messages and tool runs, shared by the Chat view and history                                        |
| `pwa/src/components/chat-turn-rail.tsx`           | Rail of the reader's own messages beside the Chat view: jump to one                                |
| `pwa/src/components/recent-sessions.tsx`          | Latest sessions of an idle pane's folder, to resume                                                |
| `pwa/src/hooks/use-agent-history.ts`              | Reads the history of a pane, page by page (no polling)                                             |
| `pwa/src/hooks/use-history-transcript.ts`         | Reads an old session's transcript, older pages on request                                          |
| `pwa/src/hooks/use-resume-session.ts`             | Sends a resume, tells a refusal, marks a running session                                           |
| `pwa/src/utils/session-age.ts`                    | How long ago a session was active (minutes, hours, days)                                           |
| `pwa/src/components/read-only-bar.tsx`            | Bottom bar without input (View only, a read-only chat)                                             |
| `pwa/src/components/prompt-card.tsx`              | Agent dialog as a card (answer buttons or read-only)                                               |
| `pwa/src/components/prompt-form.tsx`              | OpenCode form on that card: its fields, checked, sent at once                                      |
| `pwa/src/components/prompt-choice.tsx`            | The card's answer rows (numbered keys) and question tabs                                           |
| `pwa/src/components/prompt-draft.ts`              | What a question's card holds, kept per pane while it is asked                                      |
| `pwa/src/components/claude-hook-section.tsx`      | Settings: Claude Code questions through its hook, consent                                          |
| `pwa/src/components/overview-screen.tsx`          | Agent overview: Agents and Plan tabs, sections by status                                           |
| `pwa/src/components/overview-tabs.tsx`            | Overview tabs with counts; the last tab kept on the device                                         |
| `pwa/src/components/overview-usage-button.tsx`    | Overview header: today's tokens, opening totals and limits                                         |
| `pwa/src/components/overview-jobs.tsx`            | Plan tab: job columns or graph, Finished table, details                                            |
| `pwa/src/components/job-graph.tsx`                | Plan tab's graph view: chains of jobs, a phone's outline                                           |
| `pwa/src/utils/job-graph.ts`                      | Lays the jobs' dependencies out in layers and as an outline                                        |
| `pwa/src/components/job-workspace-filter.tsx`     | Plan tab: workspace filter, grouping, layout; per browser                                          |
| `pwa/src/components/job-card.tsx`                 | One job's compact card; a full client's opens its details                                          |
| `pwa/src/components/job-detail.tsx`               | A job's details: pane, Grants, Edit, every field it has                                            |
| `pwa/src/components/job-run-section.tsx`          | A job's run: Approve, Try again; Automation: `dispatch-settings-*`                                 |
| `pwa/src/components/job-edit-sheet.tsx`           | Add or change a job: title, prompt, priority, after, workspace                                     |
| `pwa/src/components/job-issue-picker.tsx`         | Pick an open issue of the workspace's repository for a job                                         |
| `pwa/src/components/job-grant-sheet.tsx`          | A job's grants: those in force, end one, give one more                                             |
| `pwa/src/utils/grant-prefix.ts`                   | A grant's prefix checked as the server does, a table copy                                          |
| `pwa/src/utils/job-ci.ts`                         | A job's pull requests: names and colours of the server's worst                                     |
| `pwa/src/hooks/use-jobs.ts`                       | Job ledger and open questions, read after each overview read                                       |
| `pwa/src/components/overview-asks.tsx`            | Plan: the orchestrators' questions, answered or dismissed                                          |
| `pwa/src/components/review-ask-files.tsx`         | A review question's files, opened read only                                                        |
| `pwa/src/components/chat-asks.tsx`                | Chat: this pane's orchestrator's open questions, answered here                                     |
| `pwa/src/components/overview-button.tsx`          | Overview button or menu dot with the count of open questions                                       |
| `pwa/src/utils/orchestrator-setup.ts`             | Plan's install sheet lines (`orchestrator-setup-sheet.tsx`)                                        |
| `pwa/src/demo/routes-jobs.ts`                     | Demo: the Plan's `/api/mux/jobs*` routes in the browser                                            |
| `pwa/src/utils/job-of-pane.ts`                    | The active job each pane works on, for the agent cards                                             |
| `pwa/src/components/agent-card.tsx`               | One agent: status age, job, last text, Branch/Context/Session                                      |
| `pwa/src/components/needs-me-queue.tsx`           | Overview: dialogs waiting on the user, answered one at a time                                      |
| `pwa/src/components/overview-dispatch.tsx`        | Overview: one message to the agents picked, with each outcome                                      |
| `pwa/src/utils/needs-me-queue.ts`                 | The queue's rules: card on top pinned, answers never move on                                       |
| `pwa/src/utils/agent-stuck.ts`                    | A working agent quiet past the setting (stuck hint)                                                |
| `pwa/src/hooks/use-agent-overview.ts`             | Polls `/api/mux/overview`; closed, only its accounts                                               |
| `pwa/src/hooks/use-pane-overview.ts`              | Header chip: polls `/api/mux/overview?pane=` for one pane                                          |
| `pwa/src/components/account-usage-strip.tsx`      | Each Claude and Codex account's limits, used or remaining                                          |
| `pwa/src/components/plan-limits-chip.tsx`         | Sidebar footer/rail/header chip and its plan limits popover                                        |
| `pwa/src/components/plan-limits-section.tsx`      | Settings: consent to read sign-ins, the status line source                                         |
| `pwa/src/components/sidebar-footer.tsx`           | The desktop sidebar's footer (expanded and rail)                                                   |
| `pwa/src/utils/plan-limits.ts`                    | Plan limits modes, window names, reset countdown, docs link                                        |
| `pwa/src/components/usage-totals-strip.tsx`       | Overview, history: tokens and cost today and in 7 days                                             |
| `pwa/src/components/session-usage-line.tsx`       | A session's tokens, cost and subagents' share                                                      |
| `pwa/src/hooks/use-usage-summary.ts`              | Polls the machine's or a folder's usage by 15 minutes                                              |
| `pwa/src/hooks/use-session-usage.ts`              | Reads an old session's tokens once                                                                 |
| `pwa/src/hooks/use-touched-files.ts`              | Files a session changed: polls the running one, reads old once                                     |
| `pwa/src/components/touched-files-list.tsx`       | Changes, history: files a session changed, with git status                                         |
| `pwa/src/utils/usage-cost.ts`                     | Folds buckets into local days; token and cost formats                                              |
| `pwa/src/components/usage-meter.tsx`              | Thin usage bar (`role="meter"`), coloured by level                                                 |
| `pwa/src/components/usage-chip.tsx`               | Header chip: the open pane's context share and Codex limit                                         |
| `pwa/src/components/host-chip.tsx`                | Header chip: CPU, RAM, battery of Termote's machine                                                |
| `pwa/src/components/host-sheet.tsx`               | Host sheet: scope, CPU/RAM lines, load, meters                                                     |
| `pwa/src/components/sparkline.tsx`                | Inline SVG line of the last values, gaps for nulls                                                 |
| `pwa/src/hooks/use-host-stats.ts`                 | Polls `/api/mux/system` (10 s) while visible and on                                                |
| `pwa/src/utils/host-format.ts`                    | Host levels (80/95, battery 20/10), bytes, minutes                                                 |
| `pwa/src/utils/usage-format.ts`                   | Usage labels: level, `~72%`, `5h`/`7d`, "resets 14:30"                                             |
| `pwa/src/utils/overview-order.ts`                 | Overview order by status; blocked oldest first, others newest                                      |
| `pwa/src/utils/agent-cards.ts`                    | Panes running an agent with their tab; grouped by status                                           |
| `pwa/src/hooks/use-now.ts`                        | Server time now, read every 30 s (overview, sidebar Agents)                                        |
| `pwa/src/components/status-timeline.tsx`          | A card's last hour by status, from the activity log                                                |
| `pwa/src/utils/timeline-segments.ts`              | Cuts a pane's events (by key) into the strip's segments                                            |
| `pwa/src/components/subagent-tree.tsx`            | Claude subagents: status, type, last tool, time, tokens                                            |
| `pwa/src/components/chat-subagents.tsx`           | Chat's strip of a Claude session's running subagents                                               |
| `pwa/src/hooks/use-subagents.ts`                  | Polls a pane's subagents while its card or Chat is open                                            |
| `pwa/src/hooks/use-subagent-transcript.ts`        | A subagent's chat, drawn by `subagent-transcript-sheet.tsx`                                        |
| `pwa/src/components/activity-log.tsx`             | Overview: every status change, newest first, opens its pane                                        |
| `pwa/src/hooks/use-activity-log.ts`               | Polls `/api/mux/activity` for new events while shown                                               |
| `pwa/src/hooks/use-agent-transcript.ts`           | Polls a pane's transcript, one store per pane                                                      |
| `pwa/src/hooks/use-agent-prompt.ts`               | Polls a pane's dialog and working line, one store per pane                                         |
| `pwa/src/hooks/use-agent-stop.ts`                 | A Stop of a pane's agent, held until its status changes                                            |
| `pwa/src/components/files-view.tsx`               | Files view: the pane's directory as a tree, opens a file                                           |
| `pwa/src/utils/files-tree-width.ts`               | Files list beside an open file: width limits, column threshold                                     |
| `pwa/src/components/places-menu.tsx`              | Files next to its root: the pane's folder or an allowed Place                                      |
| `pwa/src/utils/file-tabs.ts`                      | Open files as tabs: preview tab, pin, close, cap of 10 (LRU)                                       |
| `pwa/src/components/file-tab-bar.tsx`             | Desktop tab bar of open files (keys, middle click, pin, drag)                                      |
| `pwa/src/components/open-files-sheet.tsx`         | Phone: "Open files (N)" button and the sheet listing them                                          |
| `pwa/src/components/tab-close-dialogs.tsx`        | Files/Changes: Discard a tab's changes, close on a root move                                       |
| `pwa/src/hooks/use-long-press.ts`                 | Long press of a finger; hands a right click to a menu handler                                      |
| `pwa/src/components/changes-view.tsx`             | Changes view: git status grouped, diffs as tabs, edits a file                                      |
| `pwa/src/components/commit-view.tsx`              | Last commit from an empty Changes list: message, files, diffs                                      |
| `pwa/src/components/change-status.tsx`            | One changed file of a list: status letter, name, directory                                         |
| `pwa/src/components/file-editor.tsx`              | A file being edited: desktop editor or textarea, save errors                                       |
| `pwa/src/components/file-encoding-menu.tsx`       | A file's encoding in the header: reopen as another, as UTF-8                                       |
| `pwa/src/utils/file-encoding.ts`                  | Encoding names the Files view shows, the fixed set                                                 |
| `pwa/src/components/code-editor.tsx`              | Desktop editor (CodeMirror, lazy chunk), Vim mode                                                  |
| `pwa/src/utils/cm-languages.ts`                   | The desktop editor's languages, one chunk each                                                     |
| `pwa/src/components/new-file-dialog.tsx`          | Files: asks for a new file's or folder's path, creates it                                          |
| `pwa/src/components/file-actions-menu.tsx`        | Items of a file's menu (copy paths, @path, new, upload, …)                                         |
| `pwa/src/utils/file-paths.ts`                     | A tree path as copied (absolute) or typed for the agent (@)                                        |
| `pwa/src/components/group-dialog.tsx`             | New group: name, directory, why refused, recent directories                                        |
| `pwa/src/components/worktree-dialog.tsx`          | New/Open worktree, the Remove confirmations, why refused                                           |
| `pwa/src/utils/git-ref.ts`                        | Branch names the server accepts (validBranchName)                                                  |
| `pwa/src/components/file-search.tsx`              | Files: find a file by name under the root, results, switch                                         |
| `pwa/src/components/content-search.tsx`           | Files: Search tab, file contents, options, globs, results                                          |
| `pwa/src/utils/definition-find.ts`                | Go to definition: the file first, then files/search, checked                                       |
| `pwa/src/utils/definition-local.ts`               | Go to definition: names and declarations of a file (Lezer)                                         |
| `pwa/src/utils/definition-patterns.json`          | Declaration regexes per language, also tested by the server                                        |
| `pwa/src/hooks/use-go-to-definition.ts`           | Go to definition from a click: one result, a list, none                                            |
| `pwa/src/utils/cm-go-to-definition.ts`            | Go to definition in the desktop editor: Ctrl/Cmd+click, underline                                  |
| `pwa/src/components/definition-picker.tsx`        | Go to definition: the list of several declarations                                                 |
| `pwa/src/utils/history-keys.ts`                   | Files: the Back and Forward keys (Alt+Left/Right, Mac Ctrl+-)                                      |
| `pwa/src/components/delete-file-dialog.tsx`       | Files: asks before a delete, second ask for a permanent one                                        |
| `pwa/src/components/trash-sheet.tsx`              | Files: Trash button and sheet, restore or remove for good                                          |
| `pwa/src/components/rename-file-dialog.tsx`       | Files: a file's new path, renames/moves it, says why not                                           |
| `pwa/src/components/discard-change-dialog.tsx`    | Changes: asks before a discard of a file or a hunk                                                 |
| `pwa/src/utils/file-name.ts`                      | Name checks of New file and Rename, the base name selected                                         |
| `pwa/src/utils/download-file.ts`                  | Download: preflight, refusal messages, iOS share sheet                                             |
| `pwa/src/components/markdown-preview.tsx`         | Markdown file rendered in Files/Changes (links, code blocks)                                       |
| `pwa/src/components/markdown-outline.tsx`         | Outline of a Markdown preview: beside or over it                                                   |
| `pwa/src/components/markdown-table.tsx`           | Markdown table tools: expand, full screen, columns, tall cells                                     |
| `pwa/src/utils/table-prefs.ts`                    | Each Markdown table's set-up, kept per file and header row                                         |
| `pwa/src/components/markdown-edit-layout.tsx`     | Markdown being edited: source, side by side, or preview alone                                      |
| `pwa/src/hooks/use-scroll-sync.ts`                | Markdown editor and preview scrolled together, by source line                                      |
| `pwa/src/hooks/use-debounced-value.ts`            | A value once it stops changing (the draft's preview)                                               |
| `pwa/src/hooks/use-element-width.ts`              | An element's width, followed (side by side from 768px)                                             |
| `pwa/src/utils/markdown-image-paste.ts`           | An image pasted into Markdown: placeholder, relative link                                          |
| `pwa/src/components/fenced-code.tsx`              | Code block of rendered Markdown (preview, Chat): highlight                                         |
| `pwa/src/components/mermaid-block.tsx`            | A mermaid block: the diagram image, Show source, fallback                                          |
| `pwa/src/utils/mermaid-render.ts`                 | Diagram → `data:` SVG image: sandbox iframe, queue, timeouts                                       |
| `pwa/src/utils/mermaid-sandbox.ts`                | Sandboxed iframe's relay: starts the Pele worker from `blob:`                                      |
| `pwa/src/utils/mermaid-worker.ts`                 | Worker drawing a diagram with Pele, fixed options                                                  |
| `pwa/src/components/mermaid-export.tsx`           | A diagram's Share, Copy image and Download SVG buttons                                             |
| `pwa/src/utils/mermaid-export.ts`                 | Diagram → PNG (canvas) for share/clipboard, SVG download                                           |
| `pwa/src/components/image-viewer.tsx`             | Full-screen image viewer: zoom, pan, keys, Back closes it                                          |
| `pwa/src/hooks/use-zoom-pan.ts`                   | Pinch, drag, double tap, wheel zoom (Pointer Events)                                               |
| `pwa/src/utils/zoom-pan.ts`                       | Fit, zoom around a point, pan limits of the viewer                                                 |
| `pwa/src/hooks/use-history-close.ts`              | Viewer's history entry: Back closes, close pops it                                                 |
| `pwa/src/hooks/use-image-viewer.tsx`              | Opens the viewer from an image, closes it on a new URL                                             |
| `pwa/src/components/table-preview.tsx`            | CSV/TSV as a table: delimiter, header, filter, sort, Records                                       |
| `pwa/src/components/table-grid.tsx`               | Virtual grid of a table (sticky header and row numbers)                                            |
| `pwa/src/components/inline-cell-editor.tsx`       | A table cell edited in place (fine pointer): Enter, Esc, Tab                                       |
| `pwa/src/utils/table-columns.ts`                  | Column widths (fit, clamp) and row heights while wrapping                                          |
| `pwa/src/components/cell-sheet.tsx`               | One cell's whole value, unsafe characters shown, Copy                                              |
| `pwa/src/components/cell-edit-sheet.tsx`          | A cell being edited: its value, add/delete row, Apply                                              |
| `pwa/src/hooks/use-csv-table.ts`                  | Parses a table and its view, in a worker past 256 KiB                                              |
| `pwa/src/utils/csv-parse.ts`                      | RFC 4180 parser keeping each cell's range, delimiter sniffing                                      |
| `pwa/src/utils/csv-patch.ts`                      | Edits of a CSV as patches of cell ranges (cell, row)                                               |
| `pwa/src/utils/csv-edits.ts`                      | Table edits as ops: undo/redo, reapplied by row values                                             |
| `pwa/src/utils/csv-parse-client.ts`               | The table's worker: timeouts, falls back to the main thread                                        |
| `pwa/src/components/table-find-bar.tsx`           | Find in a table: query, options, `3 of 17`, Enter and Escape                                       |
| `pwa/src/hooks/use-csv-find.ts`                   | Cells that match, here or in the search worker                                                     |
| `pwa/src/utils/csv-find.ts`                       | Match case, whole cell, regex; matches in the order shown                                          |
| `pwa/src/utils/csv-find-client.ts`                | The search worker: ended on a timeout, never the main thread                                       |
| `pwa/src/components/preview-find.tsx`             | Find in file: Markdown/Word preview DOM, code view text, keys                                      |
| `pwa/src/hooks/use-text-find.ts`                  | Matches of a preview's text, here or in its search worker                                          |
| `pwa/src/utils/text-find.ts`                      | Match case, regex; matches as [start, end) offsets                                                 |
| `pwa/src/utils/text-find-client.ts`               | Preview search worker (text-find-worker.ts): ended on a timeout                                    |
| `pwa/src/utils/dom-text-index.ts`                 | A preview's text as one string, and Ranges back into the page                                      |
| `pwa/src/hooks/use-find-highlights.ts`            | Paints matches with the Highlight API; boxes the current without it                                |
| `pwa/src/utils/unsafe-chars.ts`                   | Control, bidi and zero-width spaces (strip or show)                                                |
| `pwa/src/utils/restore-failure.ts`                | Why a restore from the trash failed, for every Undo and Trash                                      |
| `pwa/src/components/image-preview.tsx`            | One image of Files/Changes (sizes, why it cannot be shown)                                         |
| `pwa/src/components/image-compare.tsx`            | Changes: an image's old and new versions side by side                                              |
| `pwa/src/hooks/use-image-blob.ts`                 | Reads `files/raw` into a `blob:` URL (SVG: `data:`), revokes                                       |
| `pwa/src/components/document-preview.tsx`         | A PDF, .xlsx or .docx: its viewer, or why, with Download                                           |
| `pwa/src/utils/document-path.ts`                  | Names shown as a document preview (PDF, .xlsx, .docx)                                              |
| `pwa/src/components/html-preview.tsx`             | An HTML file in a sandboxed frame: its label, Run scripts                                          |
| `pwa/src/utils/html-preview.ts`                   | `files/html` URL, its check, per-tab state, the desktop key                                        |
| `pwa/src/utils/prose.ts`                          | Look of a rendered document: headings, lists, code, tables                                         |
| `pwa/src/components/document-message.tsx`         | Why a document cannot be shown (server and viewer codes)                                           |
| `pwa/src/hooks/use-document-bytes.ts`             | Reads `files/document` into a Blob, read again per worker                                          |
| `pwa/src/utils/document-worker-client.ts`         | A document's worker: queue, timeouts, terminate                                                    |
| `pwa/src/utils/zip-guard.ts`                      | Checks a zip's declared entries before SheetJS or mammoth                                          |
| `pwa/src/components/pdf-preview.tsx`              | pdf.js viewer: one worker per document, find, zoom                                                 |
| `pwa/src/components/pdf-toolbar.tsx`              | Above a PDF: page, zoom and find, buttons only                                                     |
| `pwa/src/utils/pdf-options.ts`                    | Fixed `getDocument` options (no XFA, no wasm, own assets)                                          |
| `pwa/src/utils/pdf-runtime.ts`                    | Loads pdf.js, then its viewer; makes a document's worker                                           |
| `pwa/src/components/xlsx-preview.tsx`             | Sheet tabs over the table view, a sheet read at a time                                             |
| `pwa/src/utils/xlsx-worker.ts`                    | SheetJS in a worker: sheet names, then one sheet as TSV                                            |
| `pwa/src/utils/sheet-tsv.ts`                      | A sheet as TSV of at most 1 MiB and 200 columns                                                    |
| `pwa/src/components/docx-preview.tsx`             | A Word document from the worker's tree as React elements                                           |
| `pwa/src/utils/docx-worker.ts`                    | mammoth and xmldom in a worker, the result sanitized                                               |
| `pwa/src/components/drawing-preview.tsx`          | An Excalidraw file in Excalidraw; each change as its text                                          |
| `pwa/src/utils/drawing-path.ts`                   | Names shown as a drawing (.excalidraw, lib, .svg, .png, .md)                                       |
| `pwa/src/utils/drawing-scene.ts`                  | Reads a drawing of each kind, writes it as the file's text                                         |
| `pwa/src/utils/obsidian-drawing.ts`               | The scene in an Obsidian file: read, written with its texts                                        |
| `pwa/src/utils/drawing-assets.ts`                 | Excalidraw's fonts from this origin; FontFace keeps only those                                     |
| `pwa/src/utils/docx-sanitize.ts`                  | Allowlist of tags and attributes, limits, as a JSON tree                                           |
| `pwa/src/components/panel-toggles.tsx`            | Side panel toggles (Files, Changes), header or right bar                                           |
| `pwa/src/components/toolbar-rail.tsx`             | Desktop right bar: views, panels, Pane, fullscreen, palette                                        |
| `pwa/src/hooks/use-compact-labels.ts`             | Header view labels hidden while the session tabs overflow                                          |
| `pwa/src/hooks/use-files.ts`                      | File tree of a pane's root, one store per pane                                                     |
| `pwa/src/hooks/use-git-changes.ts`                | Polls a pane's git status, the Changes tabs, one store a pane                                      |
| `pwa/src/utils/highlight.ts`                      | Syntax highlighting through a Shiki worker, with a timeout                                         |
| `pwa/src/utils/upload-image.ts`                   | Uploads an image to the host (Chat, Markdown), error messages                                      |
| `pwa/src/utils/file-drop.ts`                      | Dropped files: desktop paths, WSL mapping, quoting                                                 |
| `pwa/src/utils/upload-file.ts`                    | Files upload: `check=1`, the bytes over XHR, reasons, drops                                        |
| `pwa/src/hooks/use-file-uploads.ts`               | Upload queue that outlives the view: ask, busy wait, summary                                       |
| `pwa/src/hooks/use-chat-attachments.ts`           | Images attached to a Chat view message (upload, ids, errors)                                       |
| `pwa/src/hooks/use-chat-files.ts`                 | Paths of files dropped on a Chat message (no upload)                                               |
| `pwa/src/hooks/use-file-drop.ts`                  | Makes the terminal or the composer take dropped files                                              |
| `pwa/src/hooks/use-agent-commands.ts`             | A pane's custom slash commands, read once and cached                                               |
| `server/main.go`                                  | Entry point (`serve` runs the server, no args opens the menu)                                      |
| `server/serve.go`                                 | Server (PWA static files, auth, guards)                                                            |
| `server/mux.go`                                   | `Mux` interface + `/api/mux/*` routes                                                              |
| `server/mux_tmux.go`                              | tmux/psmux backend                                                                                 |
| `server/psmux_owner*.go`                          | No psmux command while a port is not known to be the user's                                        |
| `server/files_links_windows.go`                   | Files never follows a Windows link off a drive letter                                              |
| `server/mux_groups.go`                            | `/api/mux/groups*`: create, rename, close a group; cwd check                                       |
| `server/mux_reorder.go`                           | `tabs/{id}/move`, `groups/{id}/move`: one slot, coded errors                                       |
| `server/mux_pane_layout.go`                       | `panes/{id}/split\|zoom\|swap\|resize`: checks, codes                                              |
| `server/mux_pane_name.go`                         | Pane names (`validPaneName`) and Herdr metadata (`cleanMeta`)                                      |
| `server/mux_herdr.go`                             | Herdr backend                                                                                      |
| `server/mux_herdr_layout.go`                      | Herdr pane layout: `pane.split/zoom/swap/resize`                                                   |
| `server/herdr_autostart.go`                       | Starts `herdr server` from a full client's snapshot                                                |
| `server/herdr_autostart_{unix,windows}.go`        | Per-OS detach flags and not-listening check                                                        |
| `server/mux_zellij.go`                            | Zellij backend: snapshot, tabs, sessions, input, text, attach                                      |
| `server/mux_zellij_cmd.go`                        | zellij runner (gate, retries), ids, names, version, sockets                                        |
| `server/mux_zellij_agent.go`                      | Zellij Chat view and Files (pane dir, capture, paste, keys)                                        |
| `server/mux_zellij_layout.go`                     | Zellij pane layout: split (hidden client), zoom, move, resize                                      |
| `server/zellij_client.go`                         | Termote's Zellij clients: placed on a pane, input, stream                                          |
| `server/zellij_view.go`                           | Zellij view-only stream: `subscribe` renders, size frames                                          |
| `server/zellij_pane_pid*.go`                      | A pane's shell: socket owner, PANE_ID or spawn order (macOS)                                       |
| `server/hc_frame.go`, `server/hc_conn.go`         | herdr-core: frames, typed RPC allowlist, channels, events                                          |
| `server/hc_autostart.go`, `server/hc_os_*.go`     | `hc connect` client, core-running check, autostart policy                                          |
| `server/mux_hc.go`                                | hc backend: follows events, reads both layout documents                                            |
| `server/mux_hc_model.go`                          | hc state, herdr-app document parser, snapshot, agent status                                        |
| `server/mux_hc_ops.go`                            | hc tabs, groups, split, close, input, text (`requirePane`)                                         |
| `server/mux_hc_doc.go`                            | hc herdr-app mode: names, order, new tabs placed (`doc.set`)                                       |
| `server/mux_hc_layout.go`                         | hc's own layout (`termote-layout`): source, tree, reconcile                                        |
| `server/mux_hc_layout_seed.go`                    | hc `termote-layout` made once from herdr-app's document                                            |
| `server/hc_layout_source.go`                      | hc layout source route (Termote or herdr-app, Settings)                                            |
| `server/mux_hc_layout_ops.go`                     | hc own-layout writes: split, zoom, swap, resize, names, order                                      |
| `server/mux_hc_unlabeled.go`                      | hc terminals without a space: helper tabs, Other terminals                                         |
| `server/hc_restore_screen.go`                     | herdr-core's `restore_screen` in its config.toml (Settings)                                        |
| `server/small_file.go`                            | Small regular file read and compare-and-rename (shared)                                            |
| `server/mux_hc_agent.go`                          | hc Files, Chat view and Tasks                                                                      |
| `server/hc_stream.go`                             | hc attach stream: size frames, drive, reattach, layout frames                                      |
| `server/mux_hc_seen.go`                           | Viewers per terminal and the shared `herdr.seen` label                                             |
| `server/mux_hc_opencode.go`                       | OpenCode sessions from 7501 records (`termote.opencode`)                                           |
| `server/mux_worktrees.go`                         | `/api/mux/worktrees*`: list, create, open, remove; name check                                      |
| `server/herdr_worktree_branches.go`               | Each worktree workspace's branch, read in the background                                           |
| `server/git_worktrees.go`                         | tmux, Zellij, hc: repo info, worktree list/add/remove, slug                                        |
| `server/git_worktree_acl_unlock_windows.go`       | Windows: worktree folder ACL, wait for a held folder on remove                                     |
| `server/git_worktree_mux.go`                      | tmux, Zellij, hc: worktree routes' backend over git and groups                                     |
| `server/git_worktree_nest.go`                     | tmux, Zellij, hc: nesting linked worktrees, cached, background                                     |
| `server/worktree_setup_store.go`                  | Worktree setup per repository: store, checks, limits                                               |
| `server/worktree_setup_routes.go`                 | `/api/mux/worktree-setup*`: read, change, suggest, rerun, log                                      |
| `server/worktree_setup_proposal.go`               | An agent's proposal of a worktree setup, applied in the PWA                                        |
| `server/worktree_setup_copy.go`                   | Setup copies and symlinks through `os.Root`, never overwrite                                       |
| `server/worktree_setup_run.go`                    | Setup and teardown commands: shell, env, timeout, stop                                             |
| `server/worktree_setup_registry.go`               | Setup runs by worktree: state, meta files, wait, stop                                              |
| `server/worktree_setup_log.go`                    | A run's log: 1 MiB head and tail, 50 runs or 7 days kept                                           |
| `server/worktree_setup_hooks.go`                  | Setup after a create, teardown before a remove or finish                                           |
| `server/worktree_setup_herdr.go`                  | Herdr: is the herdr-worktree-setup plugin on (a warning)                                           |
| `server/cli_worktree_setup.go`                    | `termote worktree-setup show\|propose`; agents start waits                                         |
| `server/stream.go`                                | Terminal WebSocket (`/api/mux/stream`)                                                             |
| `server/mux_pane_text.go`                         | `GET panes/{id}/text`: pane history as plain text, capped                                          |
| `server/agent.go`                                 | `/api/mux/panes/{id}/agent/*` routes, transcript reads                                             |
| `server/agent_activity.go`                        | Status since and change log of every agent (`/activity`)                                           |
| `server/agent_activity_follow.go`                 | Reads the snapshot while a messaged or started agent works                                         |
| `server/agent_activity_hold.go`                   | `/activity/hold`: holds `agents wait` until something changes                                      |
| `server/system.go`                                | Host stats types, scope (host, WSL VM, container)                                                  |
| `server/system_<os>.go`                           | Host stats per OS: CPU, load, memory, swap, disk, battery                                          |
| `server/system_parse.go`                          | Pure parsers: /proc, power_supply, pmset, ps, sysctl                                               |
| `server/system_sampler.go`                        | One sampler (5 s, 15 min history), `GET /api/mux/system`                                           |
| `server/agent_overview.go`                        | `/overview`: each agent's last text, context, git changes                                          |
| `server/agent_overview_accounts.go`               | `/overview?only=accounts`: panes read once a minute at most                                        |
| `server/agent_context_window.go`                  | Window of a model id, context share, Codex account key                                             |
| `server/agent_claude_compact.go`                  | Claude auto-compact window (settings, env, status line report)                                     |
| `server/plan_limits.go`                           | Plan limits: dir registry, refresh, source rule, `accounts`                                        |
| `server/plan_limits_claude.go`                    | Claude login (file, Keychain), usage API, `limits[]` parser                                        |
| `server/plan_limits_codex.go`                     | Codex `auth.json`, usage API, window parser                                                        |
| `server/plan_limits_consent.go`                   | `<stateDir>/plan-limits/consent.json`, revoked by uninstall                                        |
| `server/plan_limits_routes.go`                    | `/api/mux/plan-limits` routes                                                                      |
| `server/statusline.go`                            | Status line wrapper: manifest, install, restore, settings.json                                     |
| `server/cli_statusline.go`                        | `termote statusline`: runs the user's line, reports the limits                                     |
| `server/claude_hook.go`                           | Claude Code questions held for its hook, their release, answer                                     |
| `server/claude_hook_routes.go`                    | `/api/mux/claude-hook` routes (hook relay, state, settings)                                        |
| `server/claude_hook_install.go`                   | Hook entries in settings.json: manifest, install, uninstall                                        |
| `server/cli_claude_hook.go`                       | `termote claude-hook`: relays a hook event, prints the answer                                      |
| `server/agent_claude_hook_card.go`                | Card of a held question and its answer through the hook                                            |
| `server/agent_claude_model.go`                    | Last model a Claude Code transcript names                                                          |
| `server/agent_subagents.go`                       | `agent/subagents`: a Claude session's subagent tree                                                |
| `server/agent_subagent_transcript.go`             | `agent/subagents/{agentId}/transcript`: its own file                                               |
| `server/agent_image.go`                           | `agent/image`: a pasted image of a Claude/Codex chat, by ref                                       |
| `server/agent_claude.go`                          | Claude Code transcript (JSONL) and session file                                                    |
| `server/agent_opencode.go`                        | OpenCode TUI in a pane, status, messages as Chat view rows                                         |
| `server/agent_opencode_client.go`                 | OpenCode service: service.json, auth, bounded API reads                                            |
| `server/agent_opencode_input.go`                  | OpenCode writes: message, permission and form cards, answers                                       |
| `server/agent_opencode_commands.go`               | OpenCode `/` commands and `@` skills: lists, command, skills                                       |
| `server/agent_opencode_subagents.go`              | OpenCode subagent tree: child sessions from its service                                            |
| `server/agent_opencode_image.go`                  | OpenCode pasted images served again through its service                                            |
| `pwa/e2e/fake-opencode.ts`                        | E2E: OpenCode service stand-in, 2.3.0 recordings, real checks                                      |
| `scripts/claude-chat-tags.sh`                     | Tags Claude Code writes that the Chat view would show raw                                          |
| `scripts/codex-chat-items.sh`                     | Codex items and events the Chat view would not show                                                |
| `server/agent_claude_prompt.go`                   | Reads a Claude Code screen: input box, dialogs                                                     |
| `server/agent_activity_line.go`                   | Claude Code/Codex working line on screen (`agent/prompt`)                                          |
| `server/agent_input.go`                           | Sends a message, answers a dialog (checks before each write)                                       |
| `server/agent_interrupt.go`                       | `agent/interrupt`: Escape on a working line (OpenCode: API)                                        |
| `server/agent_submit_draft.go`                    | `agent/submit-draft`: Enter on the user's terminal draft                                           |
| `server/agent_commands*.go`                       | `agent/commands`: custom commands, skills (Codex: `$` skills)                                      |
| `server/agent_start.go`                           | `agent/start`: starts an agent in an idle Herdr pane                                               |
| `server/agent_start_shell.go`                     | `agent/start` on tmux, Zellij, hc: types the agent's line                                          |
| `server/agent_start_prompt.go`                    | A start's prompt: written to a file the typed line reads back                                      |
| `server/agent_start_mode.go`                      | A start's mode: names to flags; the check of the extra flags                                       |
| `server/agent_start_flags_*.go`                   | Extra flags per agent, saved; changed by the desktop app only                                      |
| `server/cli_start_mode_*.go`                      | The mode of a CLI start that names none; changed in Settings                                       |
| `server/agent_history.go`                         | `agent/history`: sessions of a pane's root, index, pages                                           |
| `server/agent_history_claude.go`                  | History: Claude Code project dirs, titles, cwd, branch                                             |
| `server/agent_history_codex.go`                   | History: Codex rollouts by day, `session_index.jsonl` names                                        |
| `server/agent_history_opencode.go`                | History: OpenCode root sessions from its service, fork                                             |
| `server/agent_journal_scan.go`                    | Reads agent journals incrementally, by file identity                                               |
| `server/agent_session_files.go`                   | A session's files: transcript, subagents, Codex children                                           |
| `server/agent_usage.go`                           | Token records of Claude and Codex journals, totals                                                 |
| `server/agent_usage_routes.go`                    | `agent/usage`, `agent/usage/summary`, `/usage` routes                                              |
| `server/agent_usage_opencode.go`                  | OpenCode tokens and recorded cost, from its service                                                |
| `server/agent_touched.go`                         | Files a session changed, from its Edit/Write/FileChange calls                                      |
| `server/agent_touched_route.go`                   | `agent/touched`: those files under the pane root, role view                                        |
| `server/agent_touched_opencode.go`                | Files an OpenCode session changed: its edit/write/patch calls                                      |
| `server/agent_pricing.go`                         | API list prices of Claude and OpenAI models, per request                                           |
| `server/agent_overview_usage.go`                  | Overview: a session's totals, read in the background                                               |
| `server/agent_resume.go`                          | Old session transcript, `agent/resume` (tab, shell, Claude)                                        |
| `server/agent_codex.go`                           | Codex rollout (JSONL): locate, parse, turn status                                                  |
| `server/agent_codex_prompt.go`                    | Reads a Codex screen: composer, approval dialogs                                                   |
| `server/agent_proc_codex.go`                      | Finds the Codex process holding a rollout (tmux, Herdr)                                            |
| `server/files.go`                                 | `/api/mux/panes/{id}/files/*` routes, tree and file contents                                       |
| `server/files_root.go`                            | Pane root (git toplevel), safe git runner                                                          |
| `server/files_places.go`                          | Places: folders allowed with `--allow-path`, served as roots                                       |
| `server/files_mentioned.go`                       | One file the pane's agent named, checked in its transcript                                         |
| `server/files_git.go`                             | git status and diff for the Changes view                                                           |
| `server/files_git_commit.go`                      | `files/commit`, `files/commit/diff`: HEAD and its file diffs                                       |
| `server/files_git_branch.go`                      | `files/branch*`: the branch since its base, and file diffs                                         |
| `server/files_git_blame.go`                       | `files/blame`: who last changed each line of a file                                                |
| `server/files_git_apply.go`                       | `POST files/changes/apply`: stage, unstage, discard a change                                       |
| `server/files_git_patch.go`                       | Hunk ids, the patch of one hunk, a hunk undone in Go                                               |
| `server/files_sensitive.go`                       | Names of files that usually hold secrets                                                           |
| `server/files_raw.go`                             | `files/raw`: an image's bytes (worktree, or a git version)                                         |
| `server/files_document.go`                        | `files/document`: a document's bytes to preview, 30 MiB                                            |
| `server/files_html.go`                            | `files/html`: an HTML file under the preview policy, 4 MiB                                         |
| `server/files_write.go`                           | `PUT files/content`: saves a text file (baseHash, rename)                                          |
| `server/files_encoding.go`                        | Detects, decodes and encodes UTF-8/16, Shift-JIS, EUC-JP                                           |
| `server/files_create.go`                          | `POST files/create`: an empty file, never replacing anything                                       |
| `server/files_image.go`                           | `POST files/image`: a pasted image beside its Markdown file                                        |
| `server/files_upload.go`                          | `POST files/upload`: a device's file, hidden temp then a link                                      |
| `server/files_find*.go`                           | `GET files/find`: file lists (git, walk), cache, ranking                                           |
| `server/files_search*.go`                         | `GET files/search`: lines of the listed files, globs, caps                                         |
| `server/files_delete.go`                          | `POST files/delete`/`restore`, `content?hash=1`                                                    |
| `server/files_rename.go`                          | `POST files/rename`: a file moved, never replacing anything                                        |
| `server/files_download.go`                        | `GET files/download`: a file as an attachment, `check=1`                                           |
| `server/files_trash*.go`                          | Trash store, sweep, no-replace rename/rmdir by descriptor                                          |
| `server/files_trash_list.go`                      | `GET files/trash`, `POST files/trash/delete`/`empty` by root                                       |
| `server/agent_proc*.go`                           | Finds Claude Code (or Codex) under a tmux/psmux pane                                               |
| `server/agent_proc_handles_windows.go`            | Windows: write handles of every process (handle table, 1 s)                                        |
| `server/agent_proc_files_windows.go`              | Windows: a process's open rollouts, checked again live                                             |
| `server/agent_proc_identity_windows.go`           | Windows: drive-letter paths only, volume + file index                                              |
| `server/auth_role.go`                             | Roles (full/view), `authInfo`, default refusal of view writes                                      |
| `server/device_store.go`                          | Paired-device store (`<stateDir>/devices`), tokens, `gen`                                          |
| `server/device_pairing.go`                        | Pairing codes (in memory, TTL, one use)                                                            |
| `server/device_routes.go`                         | `/api/mux/devices*` routes, device cookie, revoke                                                  |
| `server/pair_page.go`                             | `/pair`: the form a new device types its code into                                                 |
| `server/cli_devices.go`                           | `pair`, `devices`, `devices revoke`                                                                |
| `server/audit_log.go`                             | `audit:` lines of pairing, revoke, expiry and form sign-in                                         |
| `pwa/src/components/devices-section.tsx`          | Settings > Devices & sign-in: list, revoke, Pair a device                                          |
| `pwa/src/components/pair-device-sheet.tsx`        | Pair a device: role, name, the code and its QR                                                     |
| `pwa/src/hooks/use-devices.ts`                    | Paired devices list, pair and revoke calls                                                         |
| `server/guard.go`                                 | Host allowlist + Origin/Content-Type write guard                                                   |
| `server/login.go`                                 | Sign-in form for browsers (iOS home-screen app has no prompt)                                      |
| `server/brand.go`                                 | Inline owl mark and favicon of the `/login` and `/pair` pages                                      |
| `server/uploads.go`                               | `/api/mux/uploads`: image store (naming, quota, retention)                                         |
| `server/security_headers.go`                      | Content-Security-Policy and other security headers                                                 |
| `server/serve_config.go`                          | Server config from the saved config, else the environment                                          |
| `server/install_layout.go`                        | Versioned install layout (`versions/<v>`, `current`, prune)                                        |
| `server/tailscale.go`                             | `tailscale serve` mapping (apply/remove, never sudo)                                               |
| `server/cloudflare.go`                            | `--cloudflare`/`--proxy-client-header` flags, Access probe                                         |
| `server/release_tags.go`                          | Picks the newest published stable release (1.0 or later)                                           |
| `server/cli_start.go`                             | `start`/`stop`/`restart`: options, service registration                                            |
| `server/cli_allow_path.go`                        | `--allow-path` checks: deny lists, home, Termote's dirs, git                                       |
| `server/cli_service*.go`                          | OS supervisor registration (systemd/launchd/Scheduled Task)                                        |
| `server/cli_container.go`                         | `container up/down/logs/status`                                                                    |
| `server/cli_url.go`                               | `status --json`, `url` (deep link, open, copy, QR), Host line                                      |
| `server/cli_panel.go`                             | `panel`: the Herdr plugin's popup                                                                  |
| `server/cli_agent_guide.go`, `agent-guide.md`     | `help agent`: the guide for coding agents (also `/agents.md`)                                      |
| `server/listener_owner*.go`                       | Saved password sent only to the current user's listener                                            |
| `server/peer_user_listener.go`                    | Refuses connections from other local OS users (`peer_user_*`)                                      |
| `server/local_socket*.go`                         | CLI ↔ native server over a Unix socket / named pipe                                                |
| `server/peer_cred_decode.go`                      | The OpenBSD and NetBSD peer credential structs (uid, pid)                                          |
| `server/bridge_socket.go`                         | Machine bridge socket, `bridgeAuth` (`authMachine`)                                                |
| `server/cli_bridge.go`                            | `bridge`: the forced command another Termote's key runs                                            |
| `server/cli_machine.go`                           | `machine add/list/remove/status/import/whereami`                                                   |
| `server/cli_machine_update.go`                    | `machine update`: a machine's own `termote update` over ssh                                        |
| `server/machine_store.go`                         | `machines.json`: records, checks, atomic save                                                      |
| `server/machine_ssh_args.go`                      | Every ssh/ssh-keygen argv, forced command, key line                                                |
| `server/machine_conn.go`                          | ssh process as a `net.Conn`, greeting, stderr status                                               |
| `server/machine_link.go`                          | Per-machine transport, status, backoff, ControlMaster                                              |
| `server/machine_serve.go`                         | Manager from the config; the E2E bridge dialer                                                     |
| `server/machine_routes.go`                        | `/api/mux/machines`, `machines/reload`, snapshot poll                                              |
| `server/machine_proxy.go`                         | `/api/machines/{id}/mux/*` proxy, forwarded streams                                                |
| `pwa/src/utils/api-base.ts`                       | Open machine (`?machine=`), `apiBase()`, `LOCAL_API`                                               |
| `pwa/src/utils/machine-version.ts`                | Whether the open machine's Termote is new enough for a feature                                     |
| `pwa/src/contexts/open-machine-context.ts`        | The open machine's caps and label, for the parts far below App                                     |
| `pwa/src/hooks/use-machines.ts`                   | Machines list poll                                                                                 |
| `pwa/src/components/sidebar-machines.tsx`         | Sidebar Machines: status, busy agents, switch                                                      |
| `server/sessions.go`                              | Password sessions: metadata, list, revoke, `sessionAlive`                                          |
| `server/signin_routes.go`                         | `/api/mux/signins*`: list, revoke one or all others                                                |
| `server/cli_signins.go`                           | `signins`, `signins revoke <id>\|--all`                                                            |
| `server/login_link.go`                            | `/api/mux/login-links`, `/login/link`: CLI sign-in link                                            |
| `server/cli_login_link.go`                        | `url --open`: token into a 0600 file that posts it                                                 |
| `pwa/src/components/signins-section.tsx`          | Settings > Devices & sign-in: browsers signed in, sign out                                         |
| `pwa/src/hooks/use-signins.ts`                    | Signed-in browsers list and revoke calls                                                           |
| `server/pwa_settings_schema.json`                 | PWA settings an agent may propose; read by Go and PWA tests                                        |
| `server/pwa_settings.go`                          | Proposal validator shared by the CLI and the server                                                |
| `server/cli_settings.go`                          | `settings schema`, `settings propose` (local socket only)                                          |
| `server/cli_agents.go`                            | `agents list/read/send/wait/answer/stop/start` (local socket)                                      |
| `server/cli_agents_diff.go`                       | `agents diff`: branch commits and uncommitted changes as data                                      |
| `server/cli_agents_worktree.go`                   | `agents start --worktree`: make or reuse a worktree                                                |
| `server/cli_agents_self.go`                       | `agents list`: which pane the CLI runs in (tmux/Herdr/Zellij)                                      |
| `server/cli_agents_jobs.go`                       | `agents jobs`, `job add/show/set`, `wait --job`, start's job                                       |
| `server/cli_agents_jobs_transfer.go`              | `job export/import`: jobs to do moved between machines in a file                                   |
| `server/cli_agents_wait_mine.go`                  | `agents wait --mine`: unfinished jobs made or started here                                         |
| `server/cli_agents_wait_hold.go`                  | The pause between two polls of `agents wait`, held by the server                                   |
| `server/cli_agents_question.go`                   | A turn that ends with a question: `read` and `wait` say so                                         |
| `server/cli_agents_ask.go`                        | `agents ask add/list/close`: the questions for the user                                            |
| `server/cli_agents_finish.go`                     | `agents job finish`: checks it can make, the one request                                           |
| `server/cli_skills.go`                            | `skills install/uninstall/status`: the embedded skill                                              |
| `server/cli_debug.go`                             | `debug profile`: the server's Go profile over the local socket                                     |
| `server/cli_gate.go`                              | `termote gate -- <cmd>` and `termote gate config`                                                  |
| `server/gate_run.go`                              | One gated command: the waits, the run, pausing, signals, the lines on stderr                       |
| `server/gate_pressure.go`                         | How loaded the machine is (`gateReading`) and the verdict (`judgeGate`)                            |
| `server/gate_slots.go`, `server/gate_entry.go`    | Slots as file locks, and the records of the queue                                                  |
| `server/gate_config.go`                           | The gate's settings: flags, `TERMOTE_GATE_*`, the user's and the project's file                    |
| `server/gate_guard_*.go`                          | What ends a command's processes when its gate is killed (a guard process; a Job Object on Windows) |
| `server/debug_profile.go`                         | `/api/mux/debug/profile`: pprof, local socket only                                                 |
| `server/client_debug.go`                          | `/api/mux/debug/ui`: a device's UI debug entries, client-debug.log                                 |
| `server/skills/orchestrator/SKILL.md`             | Orchestrator skill, copied to the termote-plugins marketplace                                      |
| `scripts/termote-plugins.sh`                      | Writes the termote-plugins marketplace at each stable release                                      |
| `server/settings_proposal_routes.go`              | `/api/mux/settings/proposal`: CLI posts, every device reads                                        |
| `server/testdata/pwa-settings-cases.json`         | Proposal cases shared by the PWA and the server                                                    |
| `pwa/src/utils/settings-registry.ts`              | Read, compare, apply, export, import the proposable settings                                       |
| `pwa/src/hooks/use-settings-proposal.ts`          | The proposal to show, and the ids applied or dismissed                                             |
| `pwa/src/components/settings-diff-dialog.tsx`     | Before/after table: proposals, and Settings > Data                                                 |
| `server/template_store.go`                        | Prompt templates (`<stateDir>/templates`), limits, lock                                            |
| `server/template_routes.go`                       | `/api/mux/templates*`: list, save, delete, import                                                  |
| `server/recent_group_store.go`                    | Recent groups (`<stateDir>/recent-groups`), merge, set aside                                       |
| `server/recent_group_routes.go`                   | `/api/mux/recent-groups*`: list (deny filter), remove                                              |
| `server/testdata/template-hidden-chars.json`      | Hidden-character cases shared by the PWA and the server                                            |
| `pwa/src/hooks/use-prompt-templates.ts`           | Templates read for this server, and the writes                                                     |
| `pwa/src/utils/prompt-templates.ts`               | Variables, fill, checks, export and import files                                                   |
| `pwa/src/utils/pane-selection.ts`                 | Latest selection per pane (memory), for `{{selection}}`                                            |
| `pwa/src/utils/resolve-template-vars.ts`          | `{{file}}`, `{{selection}}`, `{{branch}}` for a pane                                               |
| `pwa/src/utils/template-fill-request.ts`          | The template picked, waiting for the fill dialog                                                   |
| `pwa/src/hooks/use-dom-selection.ts`              | Text selected in a file or the Chat: `{{selection}}`, Quote                                        |
| `pwa/src/utils/chat-quote.ts`                     | A Chat selection as shown, made a Markdown quote                                                   |
| `pwa/src/utils/chat-selection.ts`                 | The Chat selection kept per pane (memory) for Quote                                                |
| `pwa/src/components/template-fill-dialog.tsx`     | Fills a template's variables, then into the Chat draft                                             |
| `pwa/src/components/template-picker.tsx`          | Chat composer's Templates button: search and pick                                                  |
| `pwa/src/components/prompt-templates-section.tsx` | Settings > Prompt templates: list, delete, import, export                                          |
| `pwa/src/components/template-editor.tsx`          | Make or change a template                                                                          |
| `server/tasks.go`                                 | `/api/mux/panes/{id}/tasks`: a root's tasks and their runs                                         |
| `server/tasks_discover.go`                        | Reads `package.json` and the Makefile (nothing runs)                                               |
| `server/tasks_tools.go`                           | Other tools' tasks (Gradle, Cargo, just, ...) and their runner                                     |
| `server/tasks_tools_toml.go`                      | TOML size cap, pre-scan, typed decode, decode slots                                                |
| `server/tasks_run.go`                             | `.../tasks/run`: per-task lock, tab reuse, the typed line                                          |
| `server/mux_update.go`                            | The backend binary's install kind, its update argv or command                                      |
| `server/mux_update_latest.go`                     | The backend's newer version (manifests, GitHub, brew), cached                                      |
| `server/mux_update_route.go`                      | `GET /api/mux/mux-update`, guards, the `mux-update` task line                                      |
| `server/tasks_run_state.go`                       | `/api/mux/tasks/runs/{id}`: running, exited, ended, gone                                           |
| `server/tasks_shell.go`                           | `taskMux`, shells, quoting, the run's markers                                                      |
| `server/mux_{tmux,herdr,zellij}_tasks.go`         | Each backend's task tab, idle shell, typing, text                                                  |
| `server/task_store.go`                            | User tasks (`<stateDir>/tasks`), limits, lock                                                      |
| `server/job_store.go`                             | Job ledger (`<stateDir>/jobs`), limits, lock, review hook                                          |
| `server/job_routes.go`                            | `/api/mux/jobs*`: roles, live status, unread from transcript                                       |
| `server/job_owner.go`                             | A job's owner panes and `remoteOwned` for a full client's list                                     |
| `server/ask_store.go`                             | Orchestrator questions (Q1, Q2...) in the job file, limits                                         |
| `server/ask_routes.go`                            | `/api/mux/asks*`: add, close (socket); answer, dismiss (PWA)                                       |
| `server/ask_deliver.go`                           | Types recorded answers into the asker's pane, retried at rest                                      |
| `server/ask_review_files.go`                      | A review's files: checked paths, `asks/{id}/files/*` read routes                                   |
| `server/job_deps.go`                              | A job's priority and the jobs it waits on: checks, order                                           |
| `server/job_repo.go`                              | A job's repository: kept with its workspace, `workspaceNow`                                        |
| `server/job_identity.go`                          | A job's agent: activity key + pid and start time, or session                                       |
| `server/job_finish.go`                            | `/api/mux/jobs/{id}/finish`: checks, locks, close, remove                                          |
| `server/job_finish_git.go`                        | A job's worktree: clean, pushed or merged; branch delete                                           |
| `server/job_finish_tabs.go`                       | Idle shell tabs a confirmed finish closes with the worktree                                        |
| `server/job_run.go`                               | A job's run: proposal, digest, `run/approve` and `run/retry`                                       |
| `server/job_dispatch.go`                          | The dispatcher: leases, start, prompt at rest, resume, failures                                    |
| `server/job_check.go`                             | A job's check: when it runs, messages to the agent, the result                                     |
| `server/job_check_git.go`                         | What a check reads of the job's worktree before and after                                          |
| `server/job_dispatch_gate.go`                     | Automation's settings, the gate, `/api/mux/dispatch`                                               |
| `server/cli_agents_automation.go`                 | `termote agents automation off`                                                                    |
| `server/cli_agents_job_run.go`                    | `job add`/`set --kind --mode --worktree --base --setup --check`                                    |
| `server/cron_expr.go`                             | A schedule's cron expression: fields, next run, time zones                                         |
| `server/schedule_store.go`                        | `schedules.json`: schedules, proposals, lock order, input checks                                   |
| `server/schedule_runner.go`                       | The schedules' loop: `pendingFire`, missed and skipped runs                                        |
| `server/schedule_routes.go`                       | `/api/mux/schedules*`, `/api/mux/schedule-preview`                                                 |
| `server/schedule_proposal.go`                     | `/api/mux/schedule-proposals*`: an agent's proposal (CLI only)                                     |
| `server/cli_agents_schedule.go`                   | `termote agents schedule list`, `schedule propose`                                                 |
| `pwa/src/components/overview-schedules.tsx`       | The Plan's schedules; `schedules-too-old.tsx` for an older machine                                 |
| `pwa/src/utils/settled-save.ts`                   | A save whose answer was lost: one id per form, read again                                          |
| `server/pr_trigger_store.go`                      | Pull request triggers in `schedules.json`, the older kind dropped                                  |
| `server/pr_trigger.go`                            | The triggers' loop: rounds, stale and held jobs, a job per event                                   |
| `server/pr_trigger_vars.go`                       | The prompt's variables: checked, filled, title and branch suffix                                   |
| `server/pr_trigger_routes.go`                     | `/api/mux/pr-triggers*`, authors read as GitHub ids, default base                                  |
| `server/pr_trigger_gh.go`                         | The triggers' gh calls: open pull requests, users, a branch                                        |
| `server/pr_trigger_proposal.go`                   | `/api/mux/pr-trigger-proposals*`: an agent's proposal (CLI only)                                   |
| `server/pr_trigger_proposal_store.go`             | `pr-trigger-proposals.json`: at most 10, 7 days, never a trigger                                   |
| `server/pr_trigger_match.go`                      | What the form reads: authors' accounts, matching pull requests                                     |
| `server/cli_agents_trigger.go`                    | `termote agents trigger list`, `trigger propose`                                                   |
| `pwa/src/components/pr-trigger-matches.tsx`       | The open pull requests a trigger's conditions take, read once                                      |
| `pwa/src/hooks/use-pr-trigger-accounts.ts`        | The accounts a trigger's logins name, read when asked                                              |
| `server/base_fetch.go`                            | `baseFetcher`: the only network git, a trigger's base over https                                   |
| `server/job_grants.go`                            | Grants to answer dialogs: made only from a signed-in browser                                       |
| `server/job_pr.go`                                | A job's pull requests: summary, failing set, pins                                                  |
| `server/gh_runner.go`                             | The only `gh` call: env, `--repo`, budget, error codes                                             |
| `server/ssh_host.go`                              | An SSH remote's real host via `ssh -G`, for a job's `--repo`                                       |
| `server/job_ci.go`                                | Poller of the jobs' pull requests, where they are asked, push                                      |
| `server/job_ci_send.go`                           | Checks and reviews to the agent: messages, grants, `/ci`                                           |
| `server/cli_agents_ci.go`                         | `termote agents job ci`, `job set --pr`                                                            |
| `server/job_issue.go`                             | A job's GitHub issue: reads, `/jobs/issues`, the agent's line                                      |
| `pwa/src/components/job-ci-section.tsx`           | A job's pull requests in its details: send, attach, done                                           |
| `pwa/src/components/job-pr-chip.tsx`              | The pull request chip on a job's card                                                              |
| `server/agent_delegate.go`                        | `answer --delegated`: dialog vs waiting tool call, grant check                                     |
| `server/agent_delegate_rules.go`                  | Command chars, the allowlist check, denied paths, links                                            |
| `server/delegate_programs.json`                   | The programs and commands a bash grant may name                                                    |
| `server/task_routes.go`                           | `/api/mux/tasks*`: list, save, delete                                                              |
| `pwa/src/components/tasks-view.tsx`               | Tasks view: list, Run, Send to agent                                                               |
| `pwa/src/components/task-row.tsx`                 | One task: command, hooks, last run, buttons, its menu                                              |
| `pwa/src/components/agent-pane-picker.tsx`        | Which agent pane gets a run's output (kept per group)                                              |
| `pwa/src/hooks/use-tasks.ts`                      | A pane's tasks, Run, the runs polled                                                               |
| `pwa/src/hooks/use-task-groups-collapsed.ts`      | Folded Tasks sections, kept per device                                                             |
| `pwa/src/utils/task-failure-message.ts`           | A run's output between its markers, made into a message                                            |
| `pwa/src/utils/send-to-agent.ts`                  | Message to an agent after its cursor: Tasks, Review, Overview                                      |
| `pwa/src/utils/review-draft.ts`                   | Review comments: the draft per pane (`sessionStorage`)                                             |
| `pwa/src/utils/review-message.ts`                 | A review made into one message, quotes, limits                                                     |
| `pwa/src/utils/line-range.ts`                     | Lines picked in a diff, a file or an editor                                                        |
| `pwa/src/hooks/use-review-draft.ts`               | A pane's review comments, as they change                                                           |
| `pwa/src/hooks/use-review-composer.ts`            | A comment being written on lines, then added                                                       |
| `pwa/src/hooks/use-line-pick.ts`                  | Lines picked by their numbers (Shift, touch)                                                       |
| `pwa/src/hooks/use-line-window.ts`                | Blocks of a long file's lines in the page, near the view only                                      |
| `pwa/src/components/line-comment-bar.tsx`         | Line number buttons and the bar under picked lines                                                 |
| `pwa/src/components/review-comment-sheet.tsx`     | Write or edit a review comment                                                                     |
| `pwa/src/components/review-panel.tsx`             | Review button and panel: list, edit, Clear, Send                                                   |
| `pwa/src/hooks/use-user-tasks.ts`                 | User tasks read for this server, and the writes                                                    |
| `pwa/src/utils/user-tasks.ts`                     | User task checks and error texts                                                                   |
| `pwa/src/components/user-tasks-section.tsx`       | Settings > Tasks: list, delete                                                                     |
| `pwa/src/components/user-task-editor.tsx`         | Make or change a user task                                                                         |
| `pwa/src/components/user-task-delete.tsx`         | Delete a user task after asking (Settings, Tasks view)                                             |
| `server/push_routes.go`                           | `/api/mux/push/key`, `/api/mux/push/subscribe`                                                     |
| `server/push_store.go`                            | VAPID key + subscriptions (`<stateDir>/push`, allowlist)                                           |
| `server/instance_id.go`                           | The snapshot's `instanceId` (`<stateDir>/instance-id`)                                             |
| `server/push_watch.go`                            | Agent status transitions → Web Push (queue, back-off)                                              |
| `server/webpush.go`                               | aes128gcm + VAPID sender, hardened HTTP client                                                     |
| `server/alert_webhook.go`                         | Alert destination (`alert-webhook.json`): checks, view, owner                                      |
| `server/alert_webhook_post.go`                    | The request for ntfy, Slack, Discord, Telegram or JSON; its client                                 |
| `server/alert_webhook_send.go`                    | One alert at a time, folding, retries, Send a test                                                 |
| `server/alert_webhook_text.go`                    | A message's line (en, vi) and its link to the pane                                                 |
| `server/alert_webhook_routes.go`                  | `/api/mux/alerts/webhook` (+ `/test`)                                                              |
| `pwa/src/components/alert-webhook-section.tsx`    | Settings → Notifications → Also send to                                                            |
| `server/testdata/agent-transitions.json`          | Transition and turn-length cases shared by the PWA and server                                      |
| `pwa/src/utils/agent-notify.ts`                   | When an agent alerts (banner or notification), turn length                                         |
| `pwa/src/hooks/use-agent-notifications.ts`        | Alerts from the open page; answers the worker's banner ask                                         |
| `pwa/src/utils/agent-banner.ts`                   | The in-app banner's channel (one listener, 400 ms dedupe)                                          |
| `pwa/src/components/agent-banner.tsx`             | The droplet banner: top layer, inside an open modal dialog                                         |
| `pwa/src/hooks/use-swipe-dismiss.ts`              | Drag to dismiss, shared by the toast and the banner                                                |
| `pwa/src/utils/notify-prefs.ts`                   | `notifyDone` kept in Cache Storage for the worker                                                  |
| `pwa/src/hooks/use-push-subscription.ts`          | This device's Web Push subscription, repaired                                                      |
| `pwa/public/notify-sw.js`                         | SW handlers: push, notification click, resubscribe                                                 |
| `herdr-plugin/herdr-plugin.toml`                  | Herdr plugin manifest (actions + `panel` popup)                                                    |
| `pwa/src/demo/install-demo.ts`                    | Demo only: answers `fetch` and the stream in the browser                                           |
| `pwa/src/demo/router.ts`                          | Demo `/api/mux` routes; logs `demo: unhandled` otherwise                                           |
| `pwa/src/demo/state.ts`                           | Demo state in memory, from `pwa/src/demo/fixtures/`                                                |
| `pwa/src/demo/fake-stream.ts`                     | Demo terminal: recorded Claude Code screens replayed                                               |
| `pwa/demo-csp.json`                               | Demo page's meta CSP: the server's, a Go test keeps it equal                                       |
| `website/src/scripts/track-events.js`             | Website GoatCounter events (demo, install copy, app, GitHub)                                       |
| `website/src/pages/download.astro`                | `/download/` (`vi/` too): the desktop app's download page                                          |
| `website/src/components/DesktopDownload.astro`    | Its buttons per system and table of every file                                                     |
| `website/src/desktop-release.mjs`                 | Its links: each file from the newest release that has it                                           |
| `website/src/detect-platform.mjs`                 | Its first choice: the visitor's system and architecture                                            |
| `website/src/download-commands.mjs`               | Its commands (a Go test holds the release key to install.sh)                                       |
| `Dockerfile`                                      | Docker mode container                                                                              |
| `entrypoint.sh`                                   | Container entrypoint                                                                               |
