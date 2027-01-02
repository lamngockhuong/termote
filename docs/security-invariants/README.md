# Security invariants

What each server route, guard and CLI command must keep true, for maintainers changing them. Read the
entry of the code you touch before changing it, and update the entry in the same change. What this
protects for a user, and what it does not: [`security-model.md`](../security-model.md). How the pieces fit:
[`system-architecture.md`](../system-architecture.md).

Each area has its own file. A new entry goes into the file of its area, and its name goes into the
list under that file below, in the same change.

A change that adds an outbound connection (an HTTP request, a host it names, a dialer, or a program it runs that
reaches the network, such as `brew`, `ssh` or `gh`), or that reads a credential, updates the Privacy Policy in the
same change: [`website/src/content/docs/privacy.mdx`](../../website/src/content/docs/privacy.mdx) and
[`website/src/content/docs/vi/privacy.mdx`](../../website/src/content/docs/vi/privacy.mdx), and their effective date.

## [Access](access.md)

Covers who gets in and as what: config, sign-in, cookies, guards, devices, roles, local connections. Code: `server/serve.go`, `server/guard.go`, `server/login.go`, `server/auth_role.go`, `server/device_*.go`, `server/pair_page.go`, `server/stream.go`, `server/signin*.go`, `server/local_*.go`, `server/desktop_*.go`, `server/peer*.go`, `server/listener*.go`, `server/lan_network*.go`, `server/cli_network.go`, `server/security_headers.go`, `server/tailscale*.go`, `server/password_*.go`, `server/config_migrate.go`, `server/container_socket.go`, `server/cli_socket_request.go`, `server/cli_container_request.go`, the Cloudflare options.

- Service reads the saved config, ignoring the environment
- Logout
- Files served without sign-in
- Sign-in form
- Basic challenge
- Host allowlist
- Write/CSRF guard
- Terminal stream
- Paired devices
- View-only role
- Password verification
- Brute-force protection
- Server hardening
- Connections from other local users
- LAN network trust
- CLI local socket
- Desktop socket
- Server profiles
- Web off
- Signed-in browsers
- Sign-in link
- CLI sends no password
- Container CLI socket
- Error sanitization
- Content-Security-Policy
- Cloudflare hostname
- Tailscale mapping
- Port in use
- Config persistence

## [Mux backends and panes](mux.md)

Covers tmux, psmux, Herdr, Zellij and herdr-core, panes, groups, worktrees and the command gate. Code: `server/mux*.go`, `server/psmux*.go`, `server/herdr_*.go`, `server/zellij_*.go`, `server/hc_*.go`, `server/git_worktree*.go`, `server/system*.go`, `server/recent*.go`, `server/gate_*.go`, `server/cli_gate*.go`, `server/backend_*.go`, `server/cli_backend*.go`.

- Herdr guard
- Herdr autostart
- Backend start
- Backend install
- Backend switch
- Zellij sessions
- herdr-core
- herdr-core restore_screen
- herdr-core layout source
- Pane processes
- Host stats
- Pane text
- Pane cursor
- Pane layout
- Pane names and Herdr metadata
- Groups
- Reordering
- Worktrees
- Worktree setup
- Base fetch
- tmux sessions
- tmux panes
- Recent groups
- Mux backend update
- Command gate

## [Agent chat](agent-chat.md)

Covers the Chat view of Claude Code, Codex and OpenCode. Code: `server/agent_*.go` behind the Chat routes, the Codex and OpenCode readers, the OpenCode service client and Claude Code's question hook (`server/claude_hook*.go`, `server/cli_claude_hook.go`).

- Agent chat
- Agent interrupt
- Agent draft submit
- Codex chat
- Startup trust dialogs
- Held messages from another session
- OpenCode service client
- OpenCode chat
- Claude Code questions through its hook

## [Agents](agents.md)

Covers agent status, overview, subagents, starting and resuming agents, usage, prompt templates, tasks and review comments. Code: `server/agent_*.go` outside Chat, `server/cli_agents*.go`, `server/template*.go`, `server/task*.go`, `server/tasks*.go`.

- Agent activity
- Held waits
- Agent overview
- Plan limits
- Pending work
- Agent subagents
- Starting an agent
- Agent session history and resume
- Agent usage and cost
- Files a session touched
- Prompt templates
- Tasks
- Review comments
- Agents CLI
- Job ledger
- Job export and import
- Orchestrator asks
- Dialog delegation
- Job pull requests
- Job issues
- Finishing a job
- Job dispatcher
- Agents in the backend Termote left
- Schedules
- PR triggers

## [Files: reading and previews](files-read.md)

Covers Files/Changes, Places, previews, the editor, state kept on the device, downloads and opening files on Windows. Code: `server/files*.go` that read, `server/git_*.go`, the previews and editor in `pwa/src`.

- Files/Changes
- Branch since its base
- Places
- A file the agent named
- Review ask files
- HTML in a previewed Markdown file
- Tables in a previewed Markdown file
- Mermaid diagrams
- Full-screen image viewer
- Saving a file
- Desktop editor
- Files/Changes state kept on the device
- Downloading a file
- Opening a file in Windows
- Opening a file with the system's app
- Reading a document to preview
- Previewing an HTML file
- Office and PDF previews
- Excalidraw drawings

## [Files: changes](files-write.md)

Covers creating, saving pasted images, uploading, finding, searching, deleting, staging, renaming, image uploads, and the palette and windows that open files. Code: `server/files*.go` that write, `server/uploads*.go`, the Files menus and command palette in `pwa/src`.

- Command palette and app shortcuts
- Focus windows and file links
- Creating a file
- Files menus
- Pasting an image into Markdown
- Uploading a file
- Finding a file
- Searching file contents
- Deleting a file
- Staging and discarding a change
- Renaming a file
- Image uploads

## [PWA](pwa.md)

Covers notifications, settings proposals, color themes, the UI debug mode and the interactive demo. Code: `server/push*.go`, `server/webpush*.go`, `server/alert_webhook*.go`, `server/settings*.go`, `server/client_debug*.go`, the service worker, `pwa/src/themes/`, the inline script of `pwa/index.html`, the UI debug mode and demo in `pwa/src`.

- Notifications / Web Push
- Alert webhook
- Settings proposals
- Color themes
- UI debug mode
- Interactive demo

## [Desktop app](desktop.md)

Covers the desktop app and its proxy between the webview and the desktop socket. Code: `desktop/`, the desktop build in `pwa/src` (`utils/desktop*.ts`, `desktop-init.ts`, `components/desktop-sign-in.tsx`).

- Desktop proxy token
- Desktop proxy
- Desktop windows and device permissions
- Desktop window titles
- Desktop unsaved changes
- Desktop webview recovery
- Desktop file drop
- Desktop device cookie
- Desktop Content-Security-Policy
- Desktop HTML preview frame
- Desktop terminal relay
- Desktop save
- Desktop open with system app
- Desktop remote images
- Desktop notifications
- Desktop notification answers
- Desktop icon badge
- Desktop targets and web access
- Desktop server control
- Desktop start options
- Desktop phone access
- Desktop machines, logs and skills
- Desktop app log
- Desktop debug mode
- Desktop goroutine dump and watchdog
- Desktop backend choice
- Desktop backend switch
- Desktop install
- Desktop update
- Desktop self-update
- Desktop app settings
- Agent start flags
- Desktop keep awake
- Desktop waiting agents menu
- Desktop global shortcuts
- Desktop single instance
- Desktop launch at login
- Desktop deep links
- Desktop installers
- Desktop release build
- Desktop Microsoft Store channel

## [Machines](machines.md)

Covers other Termote servers reached over SSH. Code: `server/machine*.go`, `server/bridge*.go`, `server/cli_machine*.go`, `server/cli_bridge.go`, `server/cli_desktop_link.go`.

- Machine bridge
- Desktop link
- Machines CLI
- Machine transport
- Machine proxy
- Remote jobs index
- Disabled machine
- Machines list

## [Release and install](release.md)

Covers Homebrew, release integrity, the website build, git hooks and the agent guide. Code: `server/release*.go`, `server/cli_update*.go`, `scripts/install.*`, `scripts/release-*.sh`, `.github/workflows/`, `scripts/install-git-hooks.mjs`, `lefthook.yml`, `server/agent-guide.md`.

- Homebrew install
- Release integrity
- Update check and lock
- Desktop app release
- Git hooks
- Agent guide
- Orchestrator skill
