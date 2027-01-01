<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/branding/termote/social/banner-readme-dark.svg" />
    <img src="assets/branding/termote/social/banner-readme-light.svg" alt="Termote" width="600" />
  </picture>
</p>

<p align="center">
  <a href="https://github.com/lamngockhuong/termote/releases"><img src="https://img.shields.io/github/v/release/lamngockhuong/termote?style=flat-square&color=blue" alt="Release" /></a>
  <a href="https://github.com/lamngockhuong/termote/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/lamngockhuong/termote/ci.yml?branch=main&style=flat-square&label=CI" alt="CI" /></a>
  <a href="https://github.com/lamngockhuong/termote/blob/main/LICENSE"><img src="https://img.shields.io/github/license/lamngockhuong/termote?style=flat-square" alt="License" /></a>
  <a href="https://github.com/lamngockhuong/termote/stargazers"><img src="https://img.shields.io/github/stars/lamngockhuong/termote?style=flat-square&logo=github" alt="GitHub stars" /></a>
  <a href="https://ghcr.io/lamngockhuong/termote"><img src="https://img.shields.io/badge/GHCR-termote-blue?style=flat-square&logo=github" alt="GHCR" /></a>
  <a href="https://hub.docker.com/r/lamngockhuong/termote"><img src="https://img.shields.io/docker/pulls/lamngockhuong/termote?style=flat-square&logo=docker" alt="Docker Pulls" /></a>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.26-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go" />
  <img src="https://img.shields.io/badge/React-19-61DAFB?style=flat-square&logo=react&logoColor=black" alt="React" />
  <img src="https://img.shields.io/badge/TypeScript-7.0-3178C6?style=flat-square&logo=typescript&logoColor=white" alt="TypeScript" />
  <img src="https://img.shields.io/badge/PWA-ready-5A0FC8?style=flat-square&logo=pwa&logoColor=white" alt="PWA" />
</p>

<p align="center">
  <a href="https://launch.j2team.dev/products/termote?utm_source=badge-launched&utm_medium=badge&utm_campaign=badge-termote" target="_blank" rel="noopener noreferrer"><img src="https://launch.j2team.dev/badge/termote/dark" alt="Termote - Launched on J2TEAM Launch" width="170" height="36" loading="lazy" /></a>
  &nbsp;
  <a href="https://unikorn.vn/p/termote?ref=embed-termote" target="_blank"><img src="https://unikorn.vn/api/widgets/badge/termote?theme=dark" alt="Termote trên Unikorn.vn" width="170" height="42" /></a>
</p>

Remote control CLI tools (Claude Code, Codex, OpenCode, any terminal) from mobile/desktop via PWA.

> [!NOTE]
> Termote 1.0 does not upgrade a 0.x install. Uninstall 0.x as described in the
> [archived 0.x docs](https://termote.ohnice.app/0.x/), then install 1.0 with the
> [Quick Start](#quick-start) commands.

> **Termote** = Terminal + Remote
>
> 🇻🇳 [Tiếng Việt](README.vi.md) | 🇨🇳 [简体中文](README.zh-CN.md) | 🇯🇵 [日本語](README.ja.md) | 🇰🇷 [한국어](README.ko.md) | 🇪🇸 [Español](README.es.md) | 🇧🇷 [Português (BR)](README.pt-BR.md) | 🇫🇷 [Français](README.fr.md) | 🇩🇪 [Deutsch](README.de.md) | 🇷🇺 [Русский](README.ru.md) | 🇮🇩 [Bahasa Indonesia](README.id.md)

<p align="center">
  <a href="https://termote.ohnice.app/#see-it-in-a-minute"><img src="website/public/video/termote-intro.jpg" alt="Watch Termote in a minute (video)" width="720" /></a>
</p>

## Features

- **Session switching**: Multiple tmux sessions with create/edit/delete
- **Session tabs**: Horizontal tab bar for quick window switching
- **Herdr backend** (native or in the container): drive Herdr workspaces instead of tmux, with per-pane coding-agent status badges — see [Native Installation](https://termote.ohnice.app/installation/native/)
- **Chat view**: read and answer a pane running Claude Code, Codex (started with `--no-daemon`) or OpenCode 2 as a chat, with slash command suggestions, dialog answers, text quoted from the chat into the reply and running subagents, each subagent's own conversation one tap away — see [Agent Chat](https://termote.ohnice.app/usage/agent-chat/)
- **Session history**: list the Claude Code, Codex and OpenCode sessions that ran in a pane's folder, read one, resume it in a new tab or fork a running one — see [Resuming an Old Session](https://termote.ohnice.app/usage/agent-chat/#resuming-an-old-session)
- **Tokens and cost**: each agent session's tokens and estimated cost, with daily totals — see [Tokens and cost](https://termote.ohnice.app/usage/overview/#tokens-and-cost)
- **Files a session changed**: the files an agent session edited, listed in Changes and in the session history, each opening its diff — see [Changes](https://termote.ohnice.app/usage/changes/#files-a-session-changed)
- **Files and Changes views**: browse a pane's directory and its git changes, with a Markdown preview, on every backend including psmux on Windows — see [Files and Changes](https://termote.ohnice.app/usage/files/)
- **Chat queue and file links**: queue a message while the agent works; tap a file path the agent wrote to open it in Files, at its line
- **Review and staging**: comment on lines in Changes and Files and send the review to an agent; stage, unstage or discard a change by file or by hunk
- **Previews and editing in Files**: PDF, .xlsx and .docx previewed read-only; Shift-JIS, EUC-JP and UTF-16 files opened and saved; Markdown edited beside a live preview
- **Open in Windows** (WSL): copy a file's Windows path, or open a file or folder with its Windows program, when the server runs under WSL
- **Places**: offer a folder outside the pane in Files with `termote start --allow-path <dir>` — see [Places](https://termote.ohnice.app/usage/files/#places)
- **Tasks**: run a pane's `package.json` scripts and Makefile targets, send a failed run to an agent — see [Tasks](https://termote.ohnice.app/usage/tasks/)
- **Worktrees**: open a git worktree as a group of its own, from a new or existing branch (Herdr, tmux, Zellij, herdr-core, psmux) — see [Worktrees](https://termote.ohnice.app/usage/sessions/#worktrees)
- **Separate windows** (desktop): open a file, diff, tab, pane or the overview in its own window
- **Image attachments**: send an image from the phone to the terminal or to a Chat view message, so the agent can read it by path; an image pasted into Claude Code, Codex or OpenCode opens again from the Chat view
- **Zellij backend** (Linux, macOS, or the container): drive your Zellij sessions, tabs and panes instead of tmux (Zellij 0.45.0 or later), chosen with `--mux zellij` — see [Native Installation](https://termote.ohnice.app/installation/native/)
- **herdr-core backend** (native, every OS): show the spaces, tabs and panes the herdr app shows, as one more client of herdr-core (`hc` 0.1.16 or later), chosen with `--mux hc` — see [herdr-core Backend](https://termote.ohnice.app/installation/native/#herdr-core-backend)
- **Machines**: watch and drive the agents of your other computers from one Termote, over SSH with a key that can only reach Termote there (`termote machine add <alias>`) — see [Machines](https://termote.ohnice.app/usage/machines/)
- **Orchestrator**: one Claude Code or Codex session that coordinates the agents in your other panes: their status, a task for one of them, its answer, its dialogs, a new agent in its own worktree (`termote agents`) — see [Orchestrator](https://termote.ohnice.app/usage/orchestrator/). Its skill comes with Termote (`termote skills install`) or as a plugin from [termote-plugins](https://github.com/lamngockhuong/termote-plugins) (`/plugin marketplace add lamngockhuong/termote-plugins` in Claude Code, `codex plugin marketplace add lamngockhuong/termote-plugins` in Codex); install one of the two, not both
- **Plan and jobs**: the work the orchestrator hands out, as jobs with a priority, the jobs each waits on and a workspace, their pull requests and CI checks (failed ones sent back to the agent), and a finish that closes the tab and removes the worktree after your yes (`termote agents job ...`) — see [Orchestrator](https://termote.ohnice.app/usage/orchestrator/)
- **Questions for you**: the orchestrator records what it asks you (`termote agents ask add`); answer or dismiss each one from the Plan tab or the chat of the orchestrator that asked, on this Termote or on a machine's; jobs whose agent waits on a dialog show under **Waiting for you** — see [Questions waiting on you](https://termote.ohnice.app/usage/orchestrator/#questions-waiting-on-you)
- **Automation**: Termote starts the jobs you approved on its own, one at a time while the machine has room, and makes jobs from cron schedules and from pull requests opened into your repositories (Settings → Automation, off by default) — see [Start jobs on their own](https://termote.ohnice.app/usage/orchestrator/#start-jobs-on-their-own)
- **Heavy commands in turn**: `termote gate -- <command>` runs a build or a test run once the machine has room, a few at a time for all the agents on it; the Host sheet shows who runs and who waits, on your other machines too — see [Command Gate](https://termote.ohnice.app/usage/command-gate/)
- **Alerts elsewhere**: the server also sends its alerts to ntfy, Slack, Discord, Telegram or JSON to any URL, with the app closed — see [Also send to](https://termote.ohnice.app/usage/settings/#also-send-to)
- **Herdr plugin**: open the focused Herdr pane in Termote, show its link as a QR code for a phone, start or stop the server, without leaving Herdr — see [Herdr Plugin](https://termote.ohnice.app/usage/herdr-plugin/)
- **Mobile-friendly**: Virtual keyboard toolbar (Tab/Ctrl/Shift/arrows, expandable)
- **Gesture support**: Swipe for Ctrl+C, Tab, scrolling
- **Command history**: Recall previously sent commands with search
- **Quick actions**: The ⋯ key pinned at the end of the mobile toolbar shows an Actions row for common operations (clear, cancel, exit)
- **Interface styles**: Neutral, Terminal or Native, chosen in Settings, independent of light or dark mode, with an accent color shared by every style and built-in color themes such as Dracula or Gruvbox
- **Interface language**: English or Vietnamese, chosen in Settings; Auto follows the browser
- **Settings to go**: export this browser's settings to a file and import them in another, or review the settings a coding agent proposes with `termote settings propose` — see [Settings](https://termote.ohnice.app/usage/settings/#export-and-import)
- **GPU terminal**: the terminal is drawn with WebGL2 where the device has a GPU, which keeps large output smooth
- **Connection indicator**: Real-time server status with auto-detect disconnect
- **Update checker**: Automatic new version notification from GitHub releases
- **PWA**: Installable to homescreen, offline-capable
- **Persistent sessions**: tmux keeps sessions alive
- **Collapsible sidebar**: Desktop UI with toggleable session sidebar
- **Desktop app** (Windows, macOS, Linux; not code signed yet): Termote in a window of its own that needs no web port (`termote start --web=false`), with native notifications, and on Windows a Termote inside WSL as a target — see [Desktop app](https://termote.ohnice.app/installation/desktop/)
- **Fullscreen mode**: Immersive terminal experience
- **Runs as a service**: `termote start` registers a user service (systemd, launchd, Scheduled Task) that starts at login
- **Config persistence**: `termote start` saves its options, keeping only an argon2id hash of the password

## Screenshots

**[Try the demo](https://termote.ohnice.app/demo/)**: the real app in your browser, on a phone or a desktop, with fake data and no install.

<p align="center">
  <img src="docs/images/screenshots/phones.png" alt="Terminal, Chat and Changes on a phone" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/agents.png" alt="Session history, OpenCode and Machines on a phone" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/desktop.png" alt="Desktop: Chat and Changes on Herdr" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/desktop-app.png" alt="The desktop app on Windows: Chat in a window of its own" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/plan.png" alt="The Plan: questions waiting on you, a missed schedule and the jobs by state" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/ui-styles.png" alt="The Neutral, Terminal and Native interface styles, light and dark" width="720" />
</p>

## Architecture

```mermaid
flowchart TB
    subgraph Client["Client (Mobile/Desktop)"]
        PWA["PWA - React + xterm.js"]
        Gestures["Gesture Controls"]
        Keyboard["Virtual Keyboard"]
    end

    subgraph Server["Termote Server :7680"]
        Static["Static Files"]
        Stream["Terminal WebSocket /api/mux/stream"]
        API["REST API /api/mux/*"]
        Guard["Host allowlist + Origin/CSRF guard"]
        Auth["Basic Auth"]
    end

    subgraph Backend["Mux Backend (tmux/psmux, Herdr, Zellij or herdr-core)"]
        Mux["Mux interface"]
        tmux["tmux/psmux (PTY)"]
        herdr["Herdr"]
        zellij["Zellij"]
        hc["herdr-core (hc)"]
        Shell["Shell"]
        Tools["CLI Tools"]
    end

    Gestures --> PWA
    Keyboard --> PWA
    PWA --> Static
    PWA <--> Stream
    PWA --> API
    Guard -.-> Static & Stream & API
    Auth -.-> Static & Stream & API
    Stream --> Mux
    API --> Mux
    Mux --> tmux & herdr & zellij & hc
    tmux --> Shell --> Tools
```

Termote streams the terminal itself (PTY on Unix, ConPTY on Windows) into xterm.js in the PWA; there is no separate terminal process to proxy to. See [`docs/system-architecture.md`](docs/system-architecture.md) for the full request-guard model.

## Quick Start

> 📖 **New to Termote?** Check out the [Getting Started Guide](docs/getting-started.md) for a complete walkthrough with examples.

**Linux / macOS:**

```bash
curl -fsSL https://termote.ohnice.app/install.sh | sh
termote start
```

**Homebrew (macOS, Linux):**

```bash
brew install lamngockhuong/tap/termote
termote start
```

A Homebrew install updates with brew, not `termote update`: `brew upgrade termote && termote restart`. Remove it with `termote uninstall && brew uninstall termote`.

**Windows (PowerShell):**

```powershell
irm https://termote.ohnice.app/install.ps1 | iex
termote start
```

**With a coding agent:** paste the prompt from [Install with an agent](https://termote.ohnice.app/installation/agent/) into Claude Code, Codex or another agent. It follows [`agents.md`](https://termote.ohnice.app/agents.md), checks that the server answers, and leaves the password to you.

The installer needs only `curl`, `tar` and `sha256sum`/`shasum` (PowerShell on Windows), no sudo or admin rights. It verifies the checksum of the archive, installs the `termote` command, and starts nothing. `termote start` saves the options, creates a password the first time (printed once, and only in a terminal; Termote keeps only its hash, so forgot it? `termote restart --fresh` sets a new one), registers the service and starts it. Open `http://127.0.0.1:7680` (Windows: `http://127.0.0.1:7690`).

A terminal backend must be installed first, in the order Termote prefers them: [herdr-core](https://herdr.dev/core/) (`hc` 0.1.16 or later, native only), [Herdr](https://termote.ohnice.app/installation/native/), tmux (`sudo apt install tmux`, `brew install tmux`; on Windows psmux, `winget install psmux`) or [Zellij](https://zellij.dev/documentation/installation) 0.45.0 or later (Linux, macOS). On Windows on ARM, Herdr comes first: herdr-core has no build there. `termote backend install hc` (or `herdr`) installs one for your user after asking; `termote backend list` shows what is there. The first `start` takes a herdr-core or Herdr that already runs, else the first one installed, and asks when there are several and it runs in a terminal; change it later with `termote restart --mux <backend>`.

### Common options

```bash
termote start --lan                  # Listen on the LAN, not only this machine
termote start --tailscale myhost.ts.net  # Publish over Tailscale HTTPS
termote start --mux herdr            # Drive Herdr workspaces instead of tmux
termote start --mux zellij           # Drive Zellij sessions instead of tmux (Linux, macOS)
termote start --mux hc               # Show the herdr app's terminals through herdr-core
termote start --no-auth              # Disable basic auth (local use only)
```

Options are saved: a flag not given keeps its saved value, and a boolean is turned off with `=false` (`termote start --lan=false`). The flags are the same on every OS, PowerShell included.

### Everyday commands

```bash
termote status                       # What the running server reports
termote stop                         # Stop (it starts again at the next login)
termote restart                      # Restart with the saved options
termote logs follow                  # Tail the logs
termote restart --fresh              # Forgot the password: set a new one, shown once
termote url --qr                     # The link to open, as a QR code for a phone
termote pair                         # A one-time code that signs a new device in
termote devices                      # List the paired devices (devices revoke <id>)
termote machine add <ssh alias>      # Reach another computer's Termote (Machines in the sidebar)
termote gate -- pnpm build           # Run a heavy command once the machine has room
termote skills install               # The orchestrator skill for Claude Code and Codex
termote update                       # Update to the latest release
termote uninstall                    # Remove the service, the command, the install and uploads
```

`update` switches to the new version, restarts the service and switches back if the new version does not come up. `uninstall` keeps the configuration (`~/.config/termote`) and the logs (`~/.local/state/termote`) and prints both paths; `uninstall --purge` removes them too.

## Installation

### Pin a version

```bash
curl -fsSL https://termote.ohnice.app/install.sh | TERMOTE_VERSION=1.0.0 sh
termote update --version 1.0.0
```

```powershell
$env:TERMOTE_VERSION='1.0.0'; irm https://termote.ohnice.app/install.ps1 | iex
```

Without `TERMOTE_VERSION` the installer takes the newest stable release (1.0 or later) and leaves an existing install alone. With it, that version is installed beside the current one and becomes the active version, which also repairs a broken install. A pre-release (`X.Y.Z-rc.N`) is installed only when named this way (or with `termote update --version`), and only once it is published; see the [Deployment Guide](docs/deployment-guide.md#pre-releases).

### Container mode

```bash
termote container up                          # Run the published image (podman or docker)
termote container up --workspace ~/projects   # Mount a directory at /workspace
termote container status
termote container logs -f
termote container down
```

`container up` runs `ghcr.io/lamngockhuong/termote` at the version of the installed `termote`, with podman (preferred) or docker, on port 7680 with `~/termote-workspace` mounted at `/workspace`. It accepts `--port`, `--lan`, `--tailscale`, `--cloudflare`, `--no-auth`, `--mux`, `--allow-host`, `--allow-path`, `--user`, `--fresh`, `--workspace` and `--build` (a checkout only), saved apart from the options of `start`; the username is shared with the native server, but the container has its own password (`--fresh` changes only its own). Docker restarts the container after a reboot; rootless Podman has no daemon to do that, so run it as a Quadlet unit.

> **Security note**: Avoid mounting `$HOME` directly — sensitive directories like `.ssh`, `.gnupg` will be accessible in container. Mount specific project directories instead.

### Docker without the CLI

```bash
# Generates a password: docker exec termote cat /home/termote/.config/termote/password
docker run -d --name termote -p 7680:7680 \
  -v ~/projects:/workspace \
  ghcr.io/lamngockhuong/termote:latest

# With your own credentials
docker run -d --name termote -p 7680:7680 \
  -e TERMOTE_USER=admin -e TERMOTE_PASS=secret \
  ghcr.io/lamngockhuong/termote:latest
```

| Environment Variable | Description                                                                                      |
| -------------------- | ------------------------------------------------------------------------------------------------ |
| `TERMOTE_USER`       | Basic auth username (default: `admin`)                                                           |
| `TERMOTE_PASS`       | Basic auth password (default: auto-generated, saved in `/home/termote/.config/termote/password`) |
| `NO_AUTH`            | Set to `true` to disable authentication                                                          |

### Desktop app

The desktop app (Windows, macOS, Linux) is a separate download from the [download page](https://termote.ohnice.app/download/) (every file and its checksums are on the [releases page](https://github.com/lamngockhuong/termote/releases)): the installers and `termote update` never install or update it. It needs the native server on the same computer and reaches it through `termote desktop-link` rather than the network, so the web port can stay off:

```bash
termote start --web=false                  # No TCP port: only the CLI and the desktop app reach the server
termote pair --role full --expires never   # A code for the app's sign-in page (it names the device after the computer)
```

It is not code signed yet, so macOS Gatekeeper and Windows SmartScreen warn the first time it opens: check the file against its `.sha256` first, then click `Open Anyway` in `System Settings → Privacy & Security`, or `More info` → `Run anyway`. On Windows it can also reach a Termote inside a WSL distro (`Termote → Target → WSL: <distro>`). See [Desktop app](https://termote.ohnice.app/installation/desktop/) for the details.

### Build from source

```bash
git clone https://github.com/lamngockhuong/termote.git
cd termote
make build
./scripts/termote.sh start
```

`make build` builds the PWA and embeds it in `server/termote`; it needs Go, Node.js and pnpm. `scripts/termote.sh` (Windows: `scripts\termote.ps1`) only runs a checkout: it rebuilds the development binary when a source is newer, then runs it with the same arguments. `termote update` refuses to run in a checkout; use `git pull && make build`.

### Upgrading from 0.x

There is no upgrade from 0.x: 1.0 installs in a new place and does not read the 0.x configuration. Uninstall 0.x as described in the [archived 0.x docs](https://termote.ohnice.app/0.x/), then install 1.0 with the commands above.

## Deployment Modes

```mermaid
flowchart LR
    subgraph Container["Container Mode"]
        direction TB
        C1["Docker/Podman"] --> C2["Termote :7680 (streams terminal itself)"] --> C3["tmux / Herdr / Zellij"]
    end

    subgraph Native["Native Mode"]
        direction TB
        N1["Host System"] --> N2["Termote :7680 (streams terminal itself)"] --> N3["tmux/psmux, Herdr, Zellij or herdr-core + Host Tools"]
    end

    User["User"] --> Container & Native
```

| Mode      | Command                | Use Case                      | Platform              |
| --------- | ---------------------- | ----------------------------- | --------------------- |
| Native    | `termote start`        | Host tool access (claude, gh) | macOS, Linux, Windows |
| Container | `termote container up` | Isolated environment          | macOS, Linux, Windows |

The native server runs as a user service: a systemd user unit on Linux (a detached process where there is no user systemd, such as WSL2 without systemd), a launchd agent on macOS, a Scheduled Task at logon on Windows.

### Options of `start`

| Flag                              | Description                                                                                                                                                                                                                           |
| --------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--port <port>`                   | Port (default: 7680, Windows: 7690)                                                                                                                                                                                                   |
| `--lan[=false]`                   | Listen on every interface (default: localhost only)                                                                                                                                                                                   |
| `--tailscale <host[:port]>`       | Publish over Tailscale HTTPS (default port 443)                                                                                                                                                                                       |
| `--no-tailscale`                  | Stop publishing over Tailscale                                                                                                                                                                                                        |
| `--cloudflare <host>`             | Hostname of a Cloudflare Tunnel you run; warns when Cloudflare Access is not in front of it                                                                                                                                           |
| `--no-cloudflare`                 | Forget the Cloudflare hostname                                                                                                                                                                                                        |
| `--proxy-client-header <name>`    | Header a proxy sets to the client's address (default with `--cloudflare`: `CF-Connecting-IP`)                                                                                                                                         |
| `--no-proxy-client-header`        | Stop reading it                                                                                                                                                                                                                       |
| `--no-auth[=false]`               | Disable basic authentication                                                                                                                                                                                                          |
| `--mux <tmux\|herdr\|zellij\|hc>` | Terminal backend (default: the saved one; the first time a running hc or herdr, else the first installed of hc, herdr, tmux, zellij; with `--no-auth`, hc and herdr only with their allow flag; zellij: Linux, macOS; hc: herdr-core) |
| `--allow-host <name>`             | Allow an extra Host header value (repeatable; no wildcard, see security notes)                                                                                                                                                        |
| `--remove-host <name>`            | Remove an allowed Host name (repeatable)                                                                                                                                                                                              |
| `--allow-local-user <name>`       | Let another OS user of this machine connect, e.g. a reverse proxy (repeatable; Linux, Windows)                                                                                                                                        |
| `--remove-local-user <name>`      | Stop letting that user connect (repeatable)                                                                                                                                                                                           |
| `--allow-path <dir>`              | Offer a folder in Files, under Places (repeatable)                                                                                                                                                                                    |
| `--remove-path <dir>`             | Remove an allowed folder (repeatable)                                                                                                                                                                                                 |
| `--allow-herdr-no-auth`           | Required together with `--mux herdr --no-auth`                                                                                                                                                                                        |
| `--allow-hc-no-auth`              | Required together with `--mux hc --no-auth`                                                                                                                                                                                           |
| `--user <name>`                   | Login username (default: `admin`; shared with the container)                                                                                                                                                                          |
| `--fresh`                         | Set a new password                                                                                                                                                                                                                    |

### With Tailscale HTTPS

Uses `tailscale serve` for automatic HTTPS (no manual cert management):

```bash
termote start --tailscale myhost.ts.net                # Default port 443
termote start --tailscale myhost.ts.net:8765           # Custom port
termote container up --tailscale myhost.ts.net         # Container mode
sudo tailscale set --operator=$USER                    # Linux, once: let Termote run tailscale serve
```

The mapping is applied each time the server starts. `stop`, `start --no-tailscale` and `uninstall` remove only Termote's own mapping.

## Platform Support

| Platform | Container | Native | Installer     |
| -------- | --------- | ------ | ------------- |
| Linux    | ✓         | ✓      | `install.sh`  |
| macOS    | ✓         | ✓      | `install.sh`  |
| Windows  | ✓         | ✓      | `install.ps1` |

> **Windows Support**: Container mode requires Docker Desktop or Podman Desktop; native mode requires a terminal backend: [herdr-core](https://herdr.dev/core/) (not on ARM), [Herdr](https://herdr.dev/#install) or [psmux](https://github.com/psmux/psmux) (tmux-compatible terminal multiplexer for Windows), installed with `winget install psmux`.

## Mobile Usage

| Action           | Gesture             |
| ---------------- | ------------------- |
| Cancel/interrupt | Swipe left (Ctrl+C) |
| Tab completion   | Swipe right         |
| Scroll down      | Swipe up            |
| Scroll up        | Swipe down          |
| Paste            | Long press          |
| Font size        | Pinch in/out        |

Virtual toolbar provides: Tab, Esc, Ctrl, Shift, Arrow keys, and common key combos. Supports Ctrl+Shift combinations (paste, copy). Toggle between minimal and expanded mode for additional keys (Home, End, Delete, etc.).

## Project Structure

```
termote/
├── Makefile                # Build/test/run commands
├── Dockerfile              # Container image (Termote + tmux + herdr + zellij)
├── docker-compose.yml      # Development from a checkout only
├── entrypoint.sh           # Container entrypoint
├── docs/                   # Documentation
│   └── images/screenshots/ # App screenshots
├── desktop/                # Desktop app (Wails v3), reaches the server through `termote desktop-link`
├── pwa/                    # React PWA
│   └── src/
│       ├── components/
│       ├── contexts/
│       ├── hooks/
│       ├── types/
│       └── utils/
├── server/                 # Go server + CLI (single binary)
│   ├── main.go             # Entry point (no args = menu, `serve` = server, else CLI)
│   ├── serve.go            # Server (PWA, auth, guards)
│   ├── mux.go              # Mux interface + /api/mux/* routes
│   ├── mux_tmux.go         # tmux/psmux backend
│   ├── mux_herdr.go        # Herdr backend
│   ├── mux_zellij*.go      # Zellij backend (commands, Chat view and Files)
│   ├── zellij_*.go         # Termote's Zellij clients, view-only stream, a pane's shell
│   ├── mux_hc*.go, hc_*.go # herdr-core backend (hc connect client, herdr-app document)
│   ├── stream.go           # Terminal WebSocket (xterm.js stream)
│   ├── agent_*.go          # Chat view, session history, tokens and cost (Claude Code, Codex, OpenCode)
│   ├── job_*.go, ask_*.go  # The orchestrator's job ledger and its questions for the user
│   ├── gate_*.go           # termote gate: load, slots, the guard that runs a command, watcher, caches
│   ├── skills/             # The orchestrator skill (`termote skills install`, termote-plugins)
│   ├── cli*.go             # start/stop/update/container/logs/menu subcommands
│   └── webui/              # PWA embedded in the binary (filled by make build)
├── scripts/
│   ├── install.sh          # Unix online installer (curl | sh)
│   ├── install.ps1         # Windows online installer (irm | iex)
│   ├── termote.sh          # Unix shim: builds and runs a checkout
│   ├── termote.ps1         # Windows PowerShell shim: builds and runs a checkout
│   ├── termote-plugins.sh  # Writes the termote-plugins marketplace at each stable release
│   └── package-desktop.sh  # Builds and packages the desktop app for one platform
├── tests/                  # Test suite
│   ├── test-termote.sh     # Unix shim tests
│   ├── test-termote.ps1    # Windows shim tests
│   ├── test-install.sh     # Unix installer tests
│   ├── test-install.ps1    # Windows installer tests
│   └── test-entrypoints.sh # Container entrypoint tests
├── herdr-plugin/           # Herdr plugin (open a pane in Termote, QR code, start/stop)
├── video/                  # Remotion intro video
└── website/                # Astro Starlight docs site
    └── src/content/docs/   # MDX documentation
```

## Development

```bash
make build          # Build the PWA and embed it in server/termote
make test           # Run all tests
make health         # Check service health
make clean          # Stop containers
make build-desktop  # The desktop app (needs the system libraries in desktop/README.md)
make test-desktop   # Its tests (not part of make test, same libraries)

# E2E tests: a throwaway server with no saved config (its own HOME and XDG dirs), never your own;
# the specs need TERMOTE_PASS (or TERMOTE_NO_AUTH=true): Termote keeps only a hash of a saved password
TERMOTE_PASS=<pw> ./server/termote-dev serve &          # or TERMOTE_NO_AUTH=true
TERMOTE_PASS=<pw> pnpm --filter termote test:e2e       # Run Playwright tests
TERMOTE_PASS=<pw> pnpm --filter termote test:e2e:ui    # Run with UI debugger
```

**Manual Testing:** See [Self-Test Checklist](docs/self-test-checklist.md)

## Troubleshooting

### Session not persisting

- Check tmux: `tmux ls`
- Termote attaches with `tmux new-session -A` (attach-or-create)

### WebSocket errors

- Check termote logs: `termote container logs` (container) or `termote logs server` (native)
- The terminal WebSocket is `/api/mux/stream`, served by Termote itself — there is no separate terminal process to check

### Mobile keyboard issues

- Ensure viewport meta tag is present
- Test on real device, not emulator

### Native mode: server not starting

```bash
termote status             # What the running server reports
termote logs server        # Or: termote logs follow
lsof -i :7680              # Check what holds the port
termote start --fresh      # If the saved password can no longer be read
```

## Security Notes

- **Default: localhost only** - not exposed to LAN unless `--lan` flag used
- **Basic auth enabled by default** - use `--no-auth` to disable for local dev; the password is created by the first `termote start` and only its argon2id hash is saved
- **Host allowlist**: requests with an unrecognised `Host` header are rejected (DNS-rebinding protection); add trusted names with `--allow-host`, there is no wildcard to turn the check off
- **Origin/CSRF guards**: state-changing `/api/mux/*` requests and the `/api/mux/stream` WebSocket reject cross-site `Sec-Fetch-Site`/`Origin` and require a same-origin, single-use stream token
- **Built-in brute-force protection** - rate limiting (5 failed attempts/min per IP, 20/min per IPv6 /64)
- **Herdr backend**: exposes every Herdr workspace on the host, so `--mux herdr --no-auth` is refused unless `--allow-herdr-no-auth` is also given
- **Zellij backend**: exposes every running Zellij session of the user, as tmux does (no extra `--no-auth` guard); keys and Chat messages reach a pane only through a Termote Zellij client's terminal, never through process arguments other local users could read
- **herdr-core backend**: herdr-core has no login of its own, so `--mux hc --no-auth` is refused unless `--allow-hc-no-auth` is also given, and `container up --mux hc` is refused
- **Service files hold no secrets**: the systemd unit, launchd agent and Scheduled Task never contain the password
- Use HTTPS (Tailscale) for production
- Restrict to trusted networks/VPN
- What a signed-in or paired device can do, and what to do when one is lost: [Security model](docs/security-model.md)

## Other Projects

| Project                                        | Description                                                                                                        |
| ---------------------------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| [AI Team Kit](https://atk.khuong.dev/)         | Skills for Claude Code, Cursor and Codex that carry a project team's work from intake to release                   |
| [GitHub Flex](https://github-flex.ohnice.app/) | A cross-browser extension (Chrome & Firefox) that enhances GitHub's interface with productivity features           |
| [TabRest](https://tabrest.ohnice.app/)         | Chrome extension that automatically unloads inactive tabs to free memory                                           |
| [Specpin](https://specpin.ohnice.app/)         | Pin living, Git-versioned business specs onto the elements of your running web UI (browser extension + Go sidecar) |

## License

MIT
