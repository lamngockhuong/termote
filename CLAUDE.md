# CLAUDE.md

Instructions for Claude Code when working with this repository.

## Project Overview

**Termote** = Terminal + Remote

A PWA for remotely controlling CLI tools (Claude Code, GitHub Copilot, any terminal) from mobile/desktop.

## Tech Stack

| Layer           | Technology                                                               |
| --------------- | ------------------------------------------------------------------------ |
| Frontend        | React 19 + TypeScript + Vite + TailwindCSS                               |
| PWA             | vite-plugin-pwa + Workbox                                                |
| Terminal        | xterm.js over WebSocket (Termote streams the PTY/ConPTY itself, no ttyd) |
| Server          | Go (termote serve mode)                                                  |
| Sessions        | tmux/psmux, Herdr workspaces, Zellij sessions or herdr-core (native)     |
| Package Manager | pnpm                                                                     |

## Project Structure

pnpm workspace: `pwa/` (React PWA), `server/` (Go server + CLI, one binary embedding the built PWA from
`server/webui/`), `desktop/` (the desktop app: Wails v3, its own Go module, reaching the server through
`termote desktop-link`; [`desktop/README.md`](desktop/README.md)), `website/` (Astro Starlight docs, EN + VI), `video/` (Remotion), `scripts/` (release
installers, dev shims, hooks), `tests/` (shell/PowerShell tests), `herdr-plugin/`. Directory map:
[`docs/codebase-summary.md`](docs/codebase-summary.md); where each feature lives:
[`docs/key-files.md`](docs/key-files.md).

## Deployment Modes

Termote 1.0 installs with the online installer (or Homebrew on macOS and Linux), then `termote start` (native) or
`termote container up` (container, podman/docker). See
[`docs/getting-started.md`](docs/getting-started.md) and
[`docs/deployment-guide.md`](docs/deployment-guide.md) for the full flag/config reference.

```bash
# Linux, macOS
curl -fsSL https://termote.ohnice.app/install.sh | sh
brew install lamngockhuong/tap/termote     # or Homebrew (macOS, Linux); update with
                                           # brew upgrade termote && termote restart
termote start                              # native: host tools (Claude Code, git, ...)
termote start --lan                        # native, LAN accessible
termote network block on                   # native + LAN: serve other machines only on a trusted network
termote start --web=false                  # native, no TCP port: only the local sockets (CLI, desktop app)
termote start --no-auth                    # native, without auth (local dev only)
termote start --tailscale host             # native, Tailscale HTTPS
termote start --cloudflare term.example.com  # native, behind a Cloudflare Tunnel you run
termote start --fresh                      # native, force a new password
termote start --mux herdr                  # native, Herdr backend instead of tmux
termote start --mux zellij                 # native, Zellij backend (Linux, macOS)
termote start --mux hc                     # native, herdr-core: the terminals herdr-app shows
termote start --allow-host box.local       # native, add a Host allowlist entry
termote start --allow-path ~/notes         # native, offer a folder as a Place in Files
termote restart --lan --port 7700          # change saved options without registering the service again
termote start --dry-run --json             # only check; print the options it would run with (no password)
termote backend install hc                 # install a terminal backend (or herdr); backend list: what is here
termote backend switch hc                  # move to another backend with the same workspaces and tabs (tmux: go back)
termote backend switch hc --agents         # the same, and idle agents go on there
termote container up                       # container mode (podman/docker)
termote container up --lan --port 7681     # container, LAN + custom port
termote container up --mux herdr           # container, Herdr inside it instead of tmux
termote container up --mux zellij          # container, Zellij inside it (any host)
termote start --user alice                 # native, log in as alice instead of admin
termote restart --fresh                    # forgot the password: a new one, shown once (in your own terminal)
termote machine add pi                     # reach another Termote over SSH (Machines in the sidebar)
termote machine update pi                  # update that machine's Termote to the latest release (--version pins)
termote link / unlink                      # create/remove the 'termote' global command
termote update                             # update to the latest release
termote update --version 1.0.0 --force     # pin/reinstall a specific version
termote update --check [--json]            # only say whether a newer release exists
```

```powershell
# Windows (PowerShell) — same commands, same flag syntax (no `-Flag` mapping in 1.0)
irm https://termote.ohnice.app/install.ps1 | iex
termote start
termote start --lan
termote start --mux herdr
termote logs follow                        # Tail all logs live (Ctrl+C to stop)
termote logs clean                         # Delete log files
termote update --version 1.0.0
```

There is no `install` command in 1.0 (it prints the replacement above), and the online
installer scripts (`scripts/install.sh`/`install.ps1`) only download, verify and lay out the
binary, then print `termote start` — they never start anything themselves.

## Development Commands

This is a **pnpm workspace** (`pnpm-workspace.yaml` at repo root). `pwa` (`termote`),
`website` (`@termote/website`) and `video` (`@termote/video`, dev dependencies only, see
`video/README.md`) share a single root `pnpm-lock.yaml`. Install once from the
root — no need to `cd` into each package.

```bash
# Using Makefile (recommended)
make build          # Build PWA + Termote
make test           # Run all tests
make start          # Start the server as a native service (through the dev shim)
make container-up   # Run the server in a container (podman/docker, through the dev shim)
make health         # Check service health
make brand-assets   # Regenerate icons/favicons/social images from assets/branding
make i18n-status    # What is missing or outdated in each language (docs/translation-glossary.md)

# Workspace commands (run from repo root)
pnpm install                          # Install ALL packages (single lockfile)
pnpm --filter termote dev             # PWA dev server
pnpm --filter @termote/website dev    # Website dev server
pnpm --filter termote build           # Build PWA only
pnpm -r build                         # Build every package
# Scope an install to one package + its deps (used by CI):
pnpm install --frozen-lockfile --filter termote...

# Manual commands
cd pwa && pnpm dev                     # Dev server (still works — pnpm is workspace-aware)
cd pwa && pnpm tsc --noEmit            # Type check
cd server && go build -o termote-dev . # Build server (checkout binary name)
```

### Cross-Compilation (macOS for Linux Container)

`termote container up --build` (from a checkout) cross-compiles `server/termote-linux-<arch>`
itself before building the image — the `Dockerfile` only copies a pre-built Linux binary in, it
never runs `go build`:

```bash
# What --build runs, equivalent to:
cd server && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o termote-linux-amd64 .
cd server && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="-s -w" -o termote-linux-arm64 .
```

## Architecture

Termote is the single server in every mode (PWA + terminal stream + API + auth). It opens the terminal itself
(PTY on Unix, ConPTY on Windows) and streams it to xterm.js over `/api/mux/stream`; there is no ttyd or proxy.
Default port 7680 (Windows 7690). Mux backend: tmux (psmux on Windows), Herdr (`--mux herdr`; a named pipe on
Windows), Zellij (`--mux zellij`; Linux and macOS natively, any host in the container) or herdr-core
(`--mux hc`; native only, through a framed `hc connect`). Container mode auto-detects podman, then docker. Full model, including the Host allowlist, Origin and
stream-token checks: [`docs/system-architecture.md`](docs/system-architecture.md).

## Code Conventions

- **File naming**: kebab-case for all files (e.g., `keyboard-toolbar.tsx`)
- **Product name**: write **Termote** (capitalized) wherever it names the product: UI and CLI messages, logs,
  docs, comments and tests. Keep `termote` lowercase only where it is the command (`termote start`), a path,
  file, package, container or identifier, or test data that stands for one
- **Components**: Function components with TypeScript
- **Hooks**: Prefix with `use-` (e.g., `use-session.ts`)
- **State**: React hooks (useState, useCallback, useMemo)
- **Styling**: TailwindCSS utility classes

### Shell Scripts

`scripts/install.sh`/`install.ps1` are the release installers: they download the archive for
the current OS/arch, verify its `.sha256` (mandatory; from 1.10.0 `install.sh` also checks the
release signature with OpenSSL 3, and both installers check `checksums.txt.sshsig` with
`ssh-keygen -Y verify` from 2.14.0 where there is no OpenSSL 3, refusing 2.14.0+ when neither can
unless `TERMOTE_VERSION` pins it and `TERMOTE_SKIP_SIGNATURE_CHECK=1` is set, and a signed release
before 2.14.0 that no tool can check unless `TERMOTE_VERSION` names it), lay it
out under the versioned install root and print `termote start` — they never start anything and hold
no CLI logic themselves. `scripts/release-sshsig.sh` makes that SSHSIG signature with openssl
alone, for the release workflow and the installer tests.
`scripts/termote.sh`/`termote.ps1` are a separate, checkout-only dev shim: they build the PWA
if missing, rebuild `server/termote-dev` when a Go source or the PWA build is newer, then run
it with the same arguments; they never run an installed release. Flags use the same Go syntax
on every OS in 1.0 (`--lan`, not `-Lan`), so neither script needs to map flag names.

All `start`/`stop`/`update`/`container`/`logs`/allowlist logic is Go in `server/cli*.go` — see
[`docs/code-standards.md`](docs/code-standards.md) for Go CLI conventions.

### CLI Commands

Subcommands of the `termote` binary (run directly after `link`, or via `./scripts/termote.sh`
from a checkout):

```
start [options]      Save the options, register the service and start it
stop                 Stop the server (it starts again at the next login)
restart [options]    Stop and start with the saved options; start's options (--fresh too) change them
                     first, without registering the service again (the service keeps its PATH)
status [--json]      Show what the running server reports (alias: health; --no-probe skips the Cloudflare Access check)
network <cmd>        The networks --lan is trusted on (native, local socket): status [--json], trust [<id>], forget <id>,
                     block on|off (other machines only from a trusted network, server/cli_network.go, server/lan_network*.go)
url [options]        Print the link to open, or a deep link to one session (termote:// with web off)
panel                Status, links and a QR code, with keys to open, copy, start, stop
container <cmd>      Run the server in a container: up, down, logs [-f], status
update               Update to the latest release (--check [--json]: only say whether one exists)
uninstall [--purge]  Remove the service, the command, the install, caches and the skill, take back the plan limits consent and
                     put Claude's status line back and remove its question hook (--purge: config, logs and the trash too; ~/.termote/worktrees is only named)
logs [service]       View logs (server, client: the devices' UI debug log, server/client_debug.go, all, follow,
                     clean [--json]: empties them); --lines, --max-bytes read each log's end
link / unlink        Create or remove the 'termote' command in ~/.local/bin
machine <cmd>        Machines reached over SSH: add <alias> [--label --print-key --remote-exe --no-check --yes], list, remove [--yes |
                     --keep-remote-key], disable|enable <id|label> (kept, not connected to, server/cli_machine_disable.go), status [--json], update <id|label> [--version --yes] (its own termote update over your
                     ssh, server/cli_machine_update.go), import --herdr, user-key [--create] [--json] (the user's own public key),
                     ssh-hosts [--json] (the Host names of ~/.ssh/config not added yet, server/cli_machine_ssh_hosts.go);
                     without a terminal (the desktop app): add --scan-host-key --json, then --host-key=<fp> [--dry-run --json]
                     with --allow-key, --allow-install=<v>, --allow-update=<v>, one flag per question (server/cli_machine_consent.go)
bridge               The forced command another termote's key runs here (never by hand)
desktop-link         What the desktop app runs to reach the desktop socket (never by hand; one long-lived process,
                     a yamux session over stdio, server/cli_desktop_link.go)
socket-request       What the host's CLI runs in the container, over `<runtime> exec`, to reach its server's CLI socket
                     (never by hand; a fixed list of routes, server/cli_socket_request.go, server/cli_container_request.go)
statusline           What Claude Code's status line runs once the PWA turned plan limits' status line source on (never by
                     hand; runs the user's own line, reports the limits over the local socket, server/cli_statusline.go)
claude-hook          What Claude Code runs for a question once the PWA turned Claude Code questions on (never by hand;
                     relays the hook's event over the local socket, prints the answer, server/cli_claude_hook.go)
settings <cmd>       PWA settings an agent may propose: schema [--json], propose <json|-> (native only, the user applies it per browser)
worktree-setup <cmd> A repository's worktree setup an agent may read or propose: show [--workspace <id>] [--json],
                     propose [--workspace <id>] <json|-> (native only; the user applies it in the PWA, server/worktree_setup_*.go)
agents <cmd>         The agents in the panes, for an orchestrator agent (native only, local socket): list, read, send,
                     wait <pane>@<seq>... | --job <id>... | --mine (<machine>::<pane>@<seq>, --job <machine>::<id>: a
                     machine's, in the same wait; 12: the machines stopped answering), answer [--delegated]
                     [--field <n>=<answer>] (a form: one answer per question, in order), stop --cursor, diff [--stat] [--base],
                     start --workspace <id> --kind <kind> [--worktree <branch> [--base <ref>]] [--title | --job <id>],
                     start --job <id> (a job whose run the user approved: as approved, in that mode, bypass too, Automation
                     off too, one start per approval of a mode that loosens, server/job_run_start.go; not under --machine),
                     jobs [--mine] [--ready], jobs prune [--older-than] [--dry-run], job add|show|set [--pr <n>]|remove
                     (the job ledger, server/job_store.go; remove and prune: finished jobs only),
                     job add|set [--priority] [--after <job>] [--no-after <job>] [--workspace] [--no-workspace]
                     (its order and workspace, server/job_deps.go),
                     job add|set [--issue <n>] [--no-issue] (a GitHub issue of the workspace's repository, read with
                     the user's gh, server/job_issue.go),
                     jobs --auto, job add|set [--kind] [--mode] [--worktree] [--base] [--setup] [--check] [--after-check] [--no-run]
                     (a run Termote starts on its own once the user approved it in the PWA and turned
                     Automation on, server/job_run.go, server/job_dispatch*.go; --check: the repository's check
                     commands run once the agent is done, server/job_check*.go; --after-check: it goes on from the
                     jobs it waits on once their check passed, start --job of it too, server/job_chain.go),
                     automation off (stops those starts on this computer; only the PWA turns them on, not under --machine,
                     server/cli_agents_automation.go),
                     job ci <id> [--refresh] [--send] (its pull requests via the user's gh, server/job_ci.go),
                     job finish <id> [--close] [--remove-worktree] (after the user's yes, server/job_finish.go; its own job,
                     or one whose own panes are closed; the user's own in the PWA: server/job_finish_user.go)
                     job export <id>... [--out <file>], job import <file|-> [--workspace] [--dry-run] (jobs to do
                     moved to another machine in a file, server/cli_agents_jobs_transfer.go; not under --machine)
                     schedule list [--json], schedule propose <json|-> (a job made on a cron expression, saved and
                     approved by the user in the PWA, server/schedule_*.go, server/cron_expr.go; under --machine, --workspace names the machine's)
                     trigger list [--json], trigger propose <json|-> (a job made for each new pull request, saved and
                     approved by the user in the PWA, server/pr_trigger_proposal*.go; under --machine as schedule propose)
                     ask add --text [--choice]... [--job <id>], ask add --job <id> --review <path>... (files of the
                     job's worktree the user approves in the PWA, server/ask_review_files.go), ask list [--all],
                     ask close <Qn> [--answer] (its questions for the user, answered or dismissed in the PWA,
                     server/ask_store.go; recorded first, then typed in, server/ask_deliver.go);
                     --machine <label|id> <cmd>: any but ask and automation on one of the machines, through this server
                     (server/cli_agents_machine.go; its jobs' owners here: server/remote_jobs.go)
skills <cmd>         The embedded orchestrator skill for Claude Code and Codex: install, uninstall [--agent], status [--json],
                     refresh (what an update runs with the new binary, and start and restart do: rewrites an installed one nobody
                     changed, by the SHA-256 of each file in its marker; never from a checkout)
                     (the same skill ships as the termote-plugins marketplace, scripts/termote-plugins.sh)
backend <cmd>        The terminal backends of this computer (native only): list [--json] (here, usable, how to get the others, `pick`: what a
                     first start takes), install <hc|herdr|tmux|zellij> [--yes] [--json] (for this user after a yes, never sudo:
                     the reviewed copy of upstream's installer in server/backend_scripts; tmux, zellij with a writable
                     Homebrew, psmux with winget; never changes the saved backend), switch <backend> [--agents --dry-run --yes --json] (moves Termote to it after a yes: hc and herdr get the workspaces
                     of the old backend again, its name goes back; rolls back when the new one does not start,
                     server/cli_backend_switch.go, server/cli_backend_recreate.go; --agents: idle agents go along, ended there and
                     resumed here, with their jobs and questions, server/cli_switch_agents.go, server/switch_agent*.go), license
                     (server/cli_backend.go, server/cli_backend_install.go, server/backend_find.go)
gate [options] -- <cmd> A heavy command run once the machine has room: slots shared by every process of the user (2 to 6, by its CPUs and memory), a wait
                     while it is overloaded, then the command unchanged, with its own status (75: it did not run);
                     --max-wait, --run-anyway, --low-priority, --pause-on-hold, --max-pause, --min-free, --label
                     (server/cli_gate.go, server/gate_run.go, server/gate_slots.go, server/gate_guard_*.go)
gate status          The machine's load and verdict, slots, commands that run and wait, and the programs that read and
                     write most; [--fresh] [--caches] [--json] (server/gate_status.go); --machine <label|id>, --all-machines:
                     those of machines, through this server (server/cli_gate_machine.go, server/gate_routes.go)
gate caches          What the caches of build tools take and the command that cleans each [--json]; caches clean [<name>...]
                     asks for each one, in the user's own terminal only, and has its own tool clean it
                     (server/gate_caches.go, server/cli_gate_caches.go)
gate watch           One watcher per user shares its readings with every gate; the server is it while a gate is used;
                     --interval, --idle-exit, --detach, --notify, --caches, --stop (server/gate_watch.go, server/cli_gate_watch.go)
gate advise          Whether more or fewer slots would suit the machine, from the gate's history of 14 days [--json]; changes nothing
                     (server/gate_advice.go, server/cli_gate_advise.go)
gate config <cmd>    Its settings: list, get, set, unset [--project: .termote/gate.json, which may only tighten them] [--json]
                     (server/gate_config.go)
debug profile <kind> The running server's Go profile (cpu, heap, goroutine, allocs) into a 0600 file for go tool pprof
                     (native only, local socket; --seconds <n> for cpu, default 30, at most 300; --out <file>; server/cli_debug.go)
pair [options]       Make a one-time code (5 min) that signs a new device in; --role <view|full> (default view), --name <name>, --expires <12h|7d|2w|never> (default 30d),
                     --json (one JSON object, what the desktop app runs to pair itself; never by hand)
devices              List the paired devices; `devices revoke <id>` signs one out with every device it paired
signins              List the browsers signed in with the password; `signins revoke <id>|--all` signs them out
version              Show version
help agent           A guide for coding agents that install and run Termote (server/agent-guide.md)
serve                Run the server in the foreground (what the service runs)
(no command)         Interactive menu
```

There is no `install` command in 1.0 (it prints the replacement above). `show-password` is gone from help and
the menu: Termote keeps only an argon2id hash of each password (`server/password_hash.go`), so it only names
`termote restart --fresh`/`--password-stdin` and exits 1.

`help agent` prints `server/agent-guide.md`, embedded in the binary; the website build copies the same
file to `/agents.md` (a test checks that every command and flag it names is in `termote help`). A new
password from `start`/`container up` is printed only when stdout is a terminal (not to an agent or a
pipe, nor in a Herdr plugin action), and only then: otherwise the username and the commands the user runs in
their own terminal, not through an agent (`termote restart --password-stdin`, or `termote url --open` to sign in).
No CLI command sends the password: the native server is reached over its local socket (required with sign-in
on), the container through `socket-request`.

`start` options (saved in the config; a flag not given keeps its saved value; a boolean is
turned off with `=false`): `--port <port|auto>` (default 7680, Windows 7690; a port not chosen with `--port`
that is in use moves to a free one, default +10000…+40000 then the OS's, and is kept, `server/cli_port.go`;
never with `--cloudflare`/`--proxy-client-header`; saved as `PortPinned`; `auto` unpins), `--lan[=false]` (typed in a terminal it trusts the network the machine is on),
`--trust-network` (trusts it without a terminal too; needs LAN on),
`--web[=false]` (`=false`: no TCP listener, only the CLI, bridge and desktop sockets, saved as `NoWeb`;
refused while `--lan`, `--tailscale`, `--cloudflare` or `--proxy-client-header` remains and by
`container up`; sign-in links refuse, `url` prints a `termote://` link for a session only, and `update` will not go below 2.38.0 while it is off),
`--tailscale <host[:port]>`, `--no-tailscale`, `--cloudflare <host>`/`--no-cloudflare` (a tunnel the user
runs; refused with `--no-auth`, and in `container up` with `--lan`),
`--proxy-client-header <name>`/`--no-proxy-client-header` (default with `--cloudflare`: `CF-Connecting-IP`),
`--no-auth[=false]`, `--mux <tmux|herdr|zellij|hc>` (zellij refused natively on Windows, hc in a container),
`--allow-host <name>` (repeatable), `--remove-host <name>` (repeatable),
`--allow-local-user <name>`/`--remove-local-user <name>` (repeatable; native Linux and Windows),
`--allow-path <dir>`/`--remove-path <dir>` (repeatable; a Place in Files, refused at or above home,
`~/.ssh`, `~/.gnupg`, Termote's dirs or a git dir; `container up` keeps its own list and mounts it),
`--allow-herdr-no-auth`, `--allow-hc-no-auth`, `--user <name>` (default `admin`, shared with the container; the
password is not: each has its own), `--fresh` (a new password for that side only), `--password-stdin` (`start`/`restart`:
the new password is stdin's first line, at least 8 characters, never argv; implies `--fresh`; what the desktop app runs), `--dry-run [--json]` (every check up to where
the running server would stop, Tailscale's without publishing; prints the options, `hasService`, `devicesWillSignOut`, `availableMuxes` and `supportsTrustNetwork`, never a
password, saves nothing; `restart --dry-run` too). `restart` takes the same options and saves them the same way, but never registers
the service again (`planStart`/`stopAndSave` in `server/cli_start.go`); the desktop app changes options only through it.
`update` takes `--version <X.Y.Z>` and `--force`.
`container up` additionally takes `--workspace <dir>` and `--build`. `url` prints `http://127.0.0.1:<port>` for this machine (never `localhost`, whose `::1` another
user could hold), and takes `--herdr` (ids from
the Herdr plugin context) or `--group/--tab/--pane`, `--view` (`terminal`, `chat`, `files`, `changes`, `tasks`:
`linkViews`, equal to the desktop app's `LinkViews`), and `--open`/`--copy`/`--qr`; only
the link goes to stdout. With web off it prints, for a session only, `termote://open?...` for the desktop app
(`target=wsl:<distro>` from `wslpath` under WSL, else `local`), `--open` hands that to `openURL` and never asks for
a sign-in token, and `status --json` says `appLink: true`; without a session it still refuses. There is no `--ttyd` flag
and no PowerShell `-Flag` variants in 1.0.

The `update` command:

- `--check [--json]` only reports: the version, the newest release update would take without a pin, the
  install kind and its command, or a reason (`server/cli_update_check.go`); it changes nothing and takes no lock
- Holds `<dataDir>/update.lock` while it runs: a second `update` refuses
- Fetches the newest published stable release (1.0 or later) from GitHub (the releases list, never the
  tags: a draft waiting for approval already has its tag), or uses `--version` to pin
- Downloads the archive + its checksum (mandatory) into `versions/<v>`, switches `current` atomically;
  from 1.10.0 (`firstSignedVersion`) the checksum must come from the release's `checksums.txt`,
  whose Ed25519 signature `checksums.txt.sig` verifies with `releasePublicKey`
  (`server/release_sign.go`, equal to the PEM in `install.sh`, a test checks)
- Restarts the service, waits until health reports the new version and keeps answering
- Otherwise switches `current` back to the previous version and restarts it (both kept)
- Preserves config and service registration; refuses in a git checkout, for a Homebrew install
  (it names `brew upgrade termote && termote restart`; the service runs `<prefix>/opt/termote/bin/termote`),
  or for a binary not installed by the installer, and when the registered service (systemd `ExecStart`, launchd
  `ProgramArguments`) runs another binary than this install's `current` one (a checkout's dev
  shim registered it); skips reinstall if already on target version
- Without `--version`, never goes back to an older release (whoever can mark the newer ones as
  pre-releases picks the newest), except from a pre-release to the newest stable; a named older
  version installs with a warning
- Without `--version`, never goes from a signed release (1.10.0+) back to an unsigned one: whoever
  can publish a release picks the newest, so that version has to be named (`install.sh` likewise
  refuses an unpinned release before 1.10.0)

## Container Runtime Support

`termote container up` auto-detects the container runtime in this priority:

1. **podman** (preferred, lighter-weight)
2. **docker** (fallback)

Both Docker Desktop and Podman work on all platforms (macOS, Linux).

## Security Rules

Before changing a route, guard, CLI command or file operation, read its entry in
[`docs/security-invariants/`](docs/security-invariants/README.md) (the README lists each area file's entries),
keep every invariant listed there, and update that entry in the same change. A new feature with a security surface
gets an entry in the file of its area, and its name in the README's list, not here.

- Every state-changing `/api/mux/*` route: `writeGuard` (same-site JSON; only `uploads` and `files/image` take a
  raw image body instead, and `files/upload` a raw `application/octet-stream` one), `requireWriteRole` first, a
  body limit, errors as `codedError` codes; same-site reads
  use `crossSiteRejection`
- Never take a filesystem path from the client: open through `os.Root` under the pane root, with the files
  deny lists and the sensitive-name `reveal` check (`files/mentioned` only compares one with the pane's own
  agent transcript, then serves that one file read only)
- tmux/psmux/Herdr/herdr-core: argv or RPC only, never a shell (hc: the typed allowlist, local
  terminal ids only; `doc.set` only for space/tab names and order, over the version read); exact targets (`$N:=i`, `=name`); names and paths into
  tmux formats go through `tmuxLiteral` (a pane name set with `set-option`, no `-F`, is stored verbatim and does
  not); psmux differs (no `=` before an index, no `#{n:}`)
- git only through the files routes' `gitRunner` (hooks, filters, fsmonitor off; `GIT_*`/`TERMOTE_*` stripped)
- Internal errors are logged only; never return OS, git or Herdr text to a client
- The password never goes into argv, a service unit/plist/task, a log or an `audit:` line; never `sudo`. The config
  keeps only its argon2id hash; no command shows or sends it, and an agent never runs `--password-stdin`, `--fresh` or
  `pair` for the user
- `serve` ignores `TERMOTE_*` when a saved config exists and strips them from its environment
- Every E2E spec imports `test` from `pwa/e2e/fixtures.ts` (fails a test on any CSP violation)

## Pre-commit Checks

**IMPORTANT:** Always run lint/format checks locally before committing to avoid CI failures.

`pnpm install` installs git hooks (lefthook, [`lefthook.yml`](lefthook.yml); they skip on a branch whose
hook files differ from `origin/HEAD`, else `origin/main`, see `scripts/install-git-hooks.mjs`) that run most of them
for you, checking only and never rewriting a file: `pre-commit` runs biome and `check-i18n.mjs` (`pwa/src`), `gofmt -l`
(`server/`) and dprint (markdown/mdx) on the staged files; `pre-push` runs `tsc --noEmit` when
`pwa/**` changed and `go vet ./...` for linux, windows and darwin when `server/**` changed. They never
run `go test` or the E2E suite. Skip them once with `LEFTHOOK=0 git commit ...` or `--no-verify`. CI
installs no hooks (`CI` is set).

```bash
# PWA (required before commit)
pnpm --filter termote lint

# server (Go)
cd server && go build . && go vet ./...

# Formatting (markdown/mdx via dprint)
make fmt-check

# Code references of docs/features: `path#name`, never a line number (docs/features/README.md)
make check-spec-refs
```

## Testing

```bash
make test             # Run all tests (Go + dev shim + install.sh + entrypoints)
make test-go          # go test ./... in server/
make test-hc          # hc backend against a real hc on PATH (a core of its own per test)
make test-cli         # Test the termote.sh dev shim
make test-install     # Test install.sh (fake curl)
make test-termote-plugins # Test the termote-plugins marketplace generator
make test-entrypoints # Test Docker entrypoints
make test-git-hooks   # Test the git hooks installer (prepare)
make test-i18n-status # Test the translation status script, which holds a release for late translations
make test-perf        # Test what make perf computes and the API names it shares with the request budget
make test-desktop     # The desktop app's tests (not in make test: needs GTK 4 + WebKitGTK 6.0 on Linux,
                      # Xcode tools on macOS; TERMOTE_DESKTOP_TEST_BIN=<termote> adds a real-server test)
make build-desktop    # The desktop app (desktop/termote-desktop); scripts/package-desktop.sh <os> <arch>
                      # <version> <out> builds and packages one platform as the release does

# Manual checks
pnpm --filter termote exec tsc --noEmit     # Type check
curl http://127.0.0.1:7680/api/mux/health   # Test API

# E2E tests (require a running throwaway server: its own HOME and XDG dirs, no saved config)
TERMOTE_PASS=<pw> ./server/termote-dev serve &   # or TERMOTE_NO_AUTH=true; never your own server
TERMOTE_PASS=<pw> pnpm --filter termote test:e2e     # Run Playwright tests
TERMOTE_PASS=<pw> pnpm --filter termote test:e2e:ui  # Run with UI debugger
```

The specs need `TERMOTE_PASS` (or `TERMOTE_NO_AUTH=true`): `pwa/playwright.config.ts` fails without either, since
Termote keeps only a hash of a saved password and nothing reads it back. `serve` ignores `TERMOTE_*` while a
saved config exists, so the server must run without one (CI's `e2e` jobs in `.github/workflows/ci.yml` do the same).

`pwa/e2e/worktrees.spec.ts` skips unless `TERMOTE_E2E_HERDR=1` (with `TERMOTE_E2E_REPO`): CI's
`e2e-herdr` job runs it against a headless Herdr 0.9.5 (sha256 pinned) on its own socket,
`HOME` and XDG dirs, a throwaway repo with a branch `e2e-base` and a workspace `e2e-repo`. Never
point it at your own Herdr.

`pwa/e2e/machines.spec.ts` skips unless `TERMOTE_E2E_MACHINE=1` (with `TERMOTE_E2E_MACHINE_HOME`): CI's
`e2e-machines` job starts a native server with a saved config in its own HOME and XDG dirs (the machine,
no sign-in, port 7681) and this server with `TERMOTE_E2E_MACHINE_BRIDGE` joining its bridge socket (no sshd).

`pwa/e2e/chat-view-opencode*.spec.ts` skip unless `TERMOTE_E2E_STATE` names the server's own (throwaway)
`XDG_STATE_HOME`: they write the service.json of a stand-in OpenCode service there (`pwa/e2e/fake-opencode.ts`,
127.0.0.1:7689) and refuse a real one's. CI's main E2E job sets it.

`pwa/e2e/orchestrator-asks.spec.ts` and `orchestrator-review-asks.spec.ts` skip unless `TERMOTE_E2E_ASKS=1`
(with `TMUX_SOCKET` and `TERMOTE_E2E_STATE`): they add questions over the server's local socket, which only a
native server (a saved config) opens, so CI's `e2e-machines` job runs them against that job's native machine
server (7681, without sign-in: no browser of it answers a review).

`pwa/e2e/hc.spec.ts` skips unless `TERMOTE_E2E_HC=1` (with `HC_SOCKET`, `HC_SESSION`,
`TERMOTE_E2E_HC_DIR` and `TERMOTE_PASS`): CI's `e2e-hc` job runs it against hc 0.1.23 (sha256 pinned)
on its own socket, `HOME` and XDG dirs, `headless = "80x24"` in that core's config, and the server
with sign-in on. `server/mux_hc_real_test.go` runs with `TERMOTE_TEST_HC=1` and refuses a socket
outside a temporary directory. Never point either at your own core.

`pwa/e2e/request-budget.spec.ts` fails when a screen asks the server for an API more often than its limit in
`pwa/e2e/request-budget.ts`: when one may be raised, and what it does not catch, is in
[`docs/performance-measurement.md`](docs/performance-measurement.md#request-budget).

On a real Android phone (keyboard input, `pwa/src/utils/android-input.ts`): a throwaway server reached
through `adb reverse`, Chrome driven over DevTools, keys tapped on the phone's own keyboard and the
pane's bytes printed, with `scripts/dev/android-*` and `raw-bytes.py`:
[`docs/android-device-testing.md`](docs/android-device-testing.md). Never touch the phone owner's
own tabs or server.

Windows equivalents: `tests/test-termote.ps1`, `tests/test-install.ps1`.
