# Deployment Guide

## Prerequisites

| Dependency    | Native (Unix)                                     | Native (Windows)          | Container Mode |
| ------------- | ------------------------------------------------- | ------------------------- | -------------- |
| tmux          | One of tmux, herdr, zellij or hc (`--mux tmux`)   | -                         | -              |
| herdr         | One of tmux, herdr, zellij or hc (`--mux herdr`)  | One of psmux, herdr or hc | -              |
| zellij 0.45+  | One of tmux, herdr, zellij or hc (`--mux zellij`) | -                         | -              |
| hc 0.1.16+    | One of tmux, herdr, zellij or hc (`--mux hc`)     | One of psmux, herdr or hc | -              |
| psmux         | -                                                 | One of psmux, herdr or hc | -              |
| Docker/Podman | -                                                 | -                         | Required       |
| git 2.36+     | For Files and Changes                             | For Files and Changes     | In the image   |

Native mode needs one terminal backend. In the order Termote prefers them:

1. [herdr-core](https://herdr.dev/core/) (`hc` 0.1.16 or later), native only, on every OS but Windows on
   ARM, where it has no build and Herdr comes first (see [herdr-core backend](#herdr-core-backend))
2. [Herdr](https://herdr.dev/#install) (see [Herdr backend issues](#herdr-backend-issues))
3. tmux (psmux on Windows)
4. [Zellij](https://zellij.dev/documentation/installation) 0.45.0 or later (tested with 0.45.1), on Linux and
   macOS; on Windows `start --mux zellij` is refused before anything is saved

`termote backend list` shows which of them are here, and `termote backend install hc` (or `herdr`) installs one for
your user, after asking, with a copy of its own installer that Termote carries; never with `sudo`.

The first `termote start` takes a herdr-core or Herdr that already runs, else the first one installed; with
several installed and a terminal it asks, that one being the default. Without a terminal it prints what it took
and how to change it (`termote restart --mux <backend>`). With `--no-auth` it leaves out herdr-core and Herdr,
unless `--allow-hc-no-auth` or `--allow-herdr-no-auth` is given. The choice is saved, and a saved backend never
changes by itself.

`termote backend switch hc` (or `herdr`) moves from tmux, psmux or Zellij: it says what moves and asks, installs the
backend when it is missing, restarts Termote on it and makes your workspaces again there, with their tabs, names, folders and
about the same splits. What runs stays in the old backend, which is not stopped, and `termote backend switch tmux` (or `zellij`) goes
back. When the new backend does not start, Termote goes back to the old one by itself. `--dry-run` only shows what it would
do. `--agents` also takes your idle agents (Claude Code, Codex, OpenCode) along: each is ended and its conversation goes on in the
new backend, in its default permission mode; agents that work stay. It is for native mode: a container's backend comes with its image.

herdr-core and Herdr need not be running: `start` and `restart` start them, and so does
opening a page.

Files and Changes in a git repository use the host's git; following a link into another work tree of the
repository needs git 2.36 or later (`git worktree list -z`). With an older git such links are not followed,
and the server logs it once.

> **Windows Support**: native mode requires psmux, Herdr or herdr-core; container mode
> requires Docker Desktop or Podman Desktop. Report any issues on GitHub.

ttyd is not used anywhere in 1.0: Termote streams the terminal itself (PTY on Unix, ConPTY on
Windows) into xterm.js in the PWA. See [`system-architecture.md`](system-architecture.md) for
the request/stream design.

## Installing

```bash
curl -fsSL https://termote.ohnice.app/install.sh | sh      # Linux, macOS
```

```powershell
irm https://termote.ohnice.app/install.ps1 | iex           # Windows
```

```bash
brew install lamngockhuong/tap/termote                     # Homebrew: macOS, Linux
```

Homebrew installs the same release archives from the
[`lamngockhuong/homebrew-tap`](https://github.com/lamngockhuong/homebrew-tap) formula, which each
stable release updates. Then run `termote start`; the service runs
`<prefix>/opt/termote/bin/termote`, which `brew upgrade` keeps. Update with
`brew upgrade termote && termote restart` (`termote update` refuses a brew install and says
so), and remove it with `termote uninstall && brew uninstall termote`. Keep one install per
machine, the installer's or brew's: both register the same service, and the last `start` wins.

The installer needs only `curl`, `tar` and `sha256sum`/`shasum` (Windows: PowerShell) — no
sudo/admin. It downloads the newest stable release (1.0 or later) for your OS/arch, verifies its
`.sha256` (mandatory), lays it out under a versioned install root and prints `termote start` —
it never starts anything itself. From 1.10.0 on, `install.sh` also checks the release
signature (see Updating) when OpenSSL 3 is there. Without it (LibreSSL on macOS), and always
in `install.ps1` (Windows PowerShell has no Ed25519), the installer checks the same key's
`checksums.txt.sshsig` with `ssh-keygen -Y verify` (OpenSSH 8.1 or later: current macOS has it,
the OpenSSH of older Windows 10 builds, 7.7, does not) for a release from 2.14.0 on, and
refuses one that lacks it. With neither OpenSSL 3 nor such an `ssh-keygen`, it refuses a release
from 2.14.0 on: install one of them, or name the version and accept the sha256 alone with
`TERMOTE_VERSION=X.Y.Z TERMOTE_SKIP_SIGNATURE_CHECK=1`. A release before 2.14.0 that no tool there
can check installs only when `TERMOTE_VERSION` names it, with a note that the signature was not
checked. Without a pin, both refuse a newest release older than 1.10.0, which
has no signature to check. Pin a version, or rescue a broken install, with `TERMOTE_VERSION`:

```bash
curl -fsSL https://termote.ohnice.app/install.sh | TERMOTE_VERSION=1.0.0 sh
```

```powershell
$env:TERMOTE_VERSION = '1.0.0'; irm https://termote.ohnice.app/install.ps1 | iex
```

An existing install is left alone (the installer prints `termote update` instead) unless
`TERMOTE_VERSION` names a different version, in which case that version is laid down beside it
and made current.

### Pre-releases

A pre-release (`X.Y.Z-rc.N`) is never picked on its own: without `TERMOTE_VERSION` the installer,
like `termote update` without `--version`, takes the newest **published** stable release (1.0 or later). A
release counts once it is published, not when its tag appears: release-please pushes the tag
while the release is still a draft waiting for the `release` environment's approval, and a
draft's archives cannot be downloaded. Name the pre-release to install it:

```bash
curl -fsSL https://termote.ohnice.app/install.sh | TERMOTE_VERSION=1.13.0-rc.1 sh
termote update --version 1.13.0-rc.1   # an existing install
```

```powershell
$env:TERMOTE_VERSION = '1.13.0-rc.1'; irm https://termote.ohnice.app/install.ps1 | iex
```

It too has to be published first; until then the download fails with `still publishing`. The
site serves the installer of the last stable release (it is redeployed only after one, see
[`release-guide.md`](release-guide.md#website-deploys)); to run the pre-release's own installer,
take it from the tag:

```bash
curl -fsSL https://raw.githubusercontent.com/lamngockhuong/termote/v1.13.0-rc.1/scripts/install.sh | TERMOTE_VERSION=1.13.0-rc.1 sh
```

```powershell
$env:TERMOTE_VERSION = '1.13.0-rc.1'; irm https://raw.githubusercontent.com/lamngockhuong/termote/v1.13.0-rc.1/scripts/install.ps1 | iex
```

The tag's installer still needs `TERMOTE_VERSION`: without it, it takes the newest stable release
like any other. To go back to stable, run `termote update`. Before the final `X.Y.Z` is out
that is a downgrade (a pre-release sorts above the release before it), which `update` makes
with a warning.

**Coming from 0.x:** there is no in-place upgrade. Remove the 0.x version completely first (its
`uninstall` only stops it; see
[Coming from a 0.x install](getting-started.md#coming-from-a-0x-install) for the commands),
then install 1.0 fresh with the command above.

### With a coding agent

A coding agent (Claude Code, Codex, ...) on the machine can install and start Termote by
following [`/agents.md`](https://termote.ohnice.app/agents.md), the guide in
[`server/agent-guide.md`](../server/agent-guide.md); `termote help agent` prints the same guide
for the installed version, and both installers name that command. The guide tells the agent to ask
how the user will reach Termote, to check the result with `termote status --json`, and never to
read the password: off a terminal, `start` prints the username alone. The website page
[Install with an agent](https://termote.ohnice.app/installation/agent/) gives users the prompt to
paste. The site also serves `/llms.txt`, `/llms-full.txt` and `/llms-small.txt`
(`starlight-llms-txt`); the archived 0.x pages are left out of `llms-small.txt` and come last in
`llms-full.txt`. All three are served from the files committed under `website/`, never from the build;
`make llms` regenerates the last two on the release pull request, the only one where CI compares them.

## Deployment Modes

### Native

All services run natively (no container): Termote on port 7680 (7690 on Windows) serving the
PWA, the terminal stream and the API. There is nothing else to install for the terminal
transport — Termote opens it itself. A Homebrew install updates with brew, not `termote update`
(see Installing).

**Linux:**

```bash
sudo apt install tmux

termote start
termote start --lan
termote start --mux herdr   # Herdr backend instead of tmux
termote start --mux zellij  # Zellij sessions instead of tmux
termote start --mux hc      # the herdr app's terminals, through herdr-core
```

**macOS:**

```bash
brew install tmux

termote start
termote start --lan
termote start --mux zellij  # Zellij sessions instead of tmux (brew install zellij)
termote start --mux hc      # the herdr app's terminals, through herdr-core
```

**Windows (PowerShell):**

```powershell
# A terminal backend: herdr-core (recommended; on ARM: termote backend install herdr)
termote backend install hc
# or psmux, a tmux for Windows:
# winget install psmux

termote start
termote start --lan
termote start --mux herdr   # Herdr backend instead of psmux
termote start --mux hc      # the herdr app's terminals, through herdr-core
```

`start` registers the server with the OS supervisor so it survives logins: a systemd user unit
on Linux (falls back to a detached process + PID file where there is no user systemd, e.g.
WSL2), a launchd agent on macOS, a Scheduled Task on Windows (no admin needed). `stop` keeps
the registration — it starts again at the next login; `uninstall` removes it. Each user has one
registration, shared by every install (a second install, a checkout's dev shim): `start` from
another install takes it over and warns with the binary it ran before.

**When to use:** need host tool access (claude, git, node), no container overhead, or the
Herdr, Zellij or herdr-core backend.

**Zellij and the service:** `termote start` passes `ZELLIJ_SOCKET_DIR`, `XDG_RUNTIME_DIR` and, on
macOS, `TMPDIR` from the shell that runs it to the service (systemd, launchd or detached), so the
service finds the same Zellij sessions as that shell (Zellij looks in `ZELLIJ_SOCKET_DIR`, else
`$XDG_RUNTIME_DIR/zellij` on Linux, else `$TMPDIR/zellij-<uid>`). Every process Termote starts
drops `ZELLIJ`, `ZELLIJ_SESSION_NAME` and `ZELLIJ_PANE_ID` (a server started inside a Zellij pane
does not act as that pane) and keeps `ZELLIJ_SOCKET_DIR`.

### Container Mode (All-in-one)

```bash
termote container up
termote container up --no-auth      # localhost without auth
termote container up --lan          # LAN accessible
```

Single container with Termote + tmux, Herdr or Zellij (no ttyd), published at `-p <bind>:<port>:7680`. Runs
`ghcr.io/lamngockhuong/termote:<version of the installed binary>` with podman (preferred) or
docker (from 1.10.0 by the digest the release's signed `image-digest.txt` names, never by the
tag, which can be moved); from a git checkout (or `--build`) it builds `termote:local` from the `Dockerfile`
instead of pulling. Default workspace `~/termote-workspace`, mounted with `--mount` at
`/workspace`; change it with `--workspace <dir>`. The container runs as `--user <uid>:<gid>`
(rootless podman: `--userns=keep-id` instead; rootless Docker: no `--user` at all). The
username, password and Host allowlist are passed as `-e NAME` values taken from the CLI's own process
environment — never written to a file or a command-line argument (`docker inspect` still shows
them, as with any container env var). The container has its own password, apart from the native
server's: code running in the container can read it, so it opens only the container, never the host.
`container up --fresh` sets a new one for the container only and `start --fresh` for the native server
only; `--no-auth` on either side keeps that side's saved password rather than clearing it. The first
`container up` after an update from a version that shared the password gives the container a new one
and says so once: browsers signed in to the container with the password sign in again and devices
paired with the container pair again; the native server's are unaffected. Termote keeps only a hash of
each password (nothing shows one again), and the container gets only its own hash (`TERMOTE_PASS_HASH`).
The host's CLI reaches the container without a password, through `<runtime> exec` and the container's own
CLI socket (`server/cli_container_request.go`). The username is shared (`--user` on either side; the other takes it at its next
`termote restart` or `container up`).

**Container Runtime:** Auto-detects podman (preferred) or docker.

**Backend:** the image carries both tmux and a pinned [Herdr](https://herdr.dev) release;
`--mux <tmux|herdr>` picks one (Zellij, below, is a third). The first `container up` without `--mux` asks in a terminal and
uses tmux otherwise; the choice is saved with the container settings (apart from the native
`--mux`), and `--mux tmux` switches back. With `--mux herdr` the Herdr server runs inside the
container, so it sees only the container's terminals, never the host's Herdr or agents. No
Herdr client is attached there, so panes keep Herdr's own size and the PWA fits the terminal to
it rather than resizing the pane.

The image also ships Zellij 0.45.1 (the static build without Zellij's web server, pinned by version
and sha256 per arch), so `--mux zellij` works on any host, Windows included. The entrypoint uses
`ZELLIJ_SOCKET_DIR=/tmp/zellij`, writes the container's own Zellij config when there is none (no
setup wizard, tips or release notes) and starts the session `main`.

**When to use:** Simple setup, isolated environment.

## Command Options

`start` and `container up` share the same flag syntax on every OS in 1.0 (`--lan`, not
`-Lan`); a flag not given keeps its saved value, and a boolean is turned off with `=false`.

| Flag                              | Description                                                                                 | `start` | `container up` |
| --------------------------------- | ------------------------------------------------------------------------------------------- | ------- | -------------- |
| `--lan[=false]`                   | Listen on `0.0.0.0` instead of `127.0.0.1`                                                  | ✓       | ✓              |
| `--trust-network`                 | Trust the network this machine is on, with LAN access on (see Trusted networks below)       | ✓       | -              |
| `--web[=false]`                   | `=false`: no TCP port, only the local sockets (see Web off below)                           | ✓       | -              |
| `--tailscale <host[:port]>`       | Publish over Tailscale HTTPS (default port 443)                                             | ✓       | ✓              |
| `--no-tailscale`                  | Stop publishing over Tailscale                                                              | ✓       | ✓              |
| `--cloudflare <host>`             | Hostname of a Cloudflare Tunnel you run (see Cloudflare Tunnel below; not with `--no-auth`) | ✓       | ✓ (no `--lan`) |
| `--no-cloudflare`                 | Forget the Cloudflare hostname                                                              | ✓       | ✓              |
| `--proxy-client-header <name>`    | Header a proxy sets to the client's address (default with `--cloudflare`: CF-Connecting-IP) | ✓       | ✓ (no `--lan`) |
| `--no-proxy-client-header`        | Stop reading it                                                                             | ✓       | ✓              |
| `--no-auth[=false]`               | Disable basic authentication                                                                | ✓       | ✓              |
| `--port <port\|auto>`             | Listen port (default 7680, Windows 7690 for `start`); see Port in use below                 | ✓       | ✓              |
| `--mux <tmux\|herdr\|zellij\|hc>` | Terminal backend (`start`: detected the first time; container: asked; hc native only)       | ✓       | ✓              |
| `--allow-host <name>`             | Allow an extra Host header value (repeatable, no wildcard)                                  | ✓       | ✓              |
| `--remove-host <name>`            | Remove a previously allowed name (repeatable)                                               | ✓       | ✓              |
| `--allow-local-user <name>`       | Serve connections of another local OS user (repeatable)                                     | ✓       | -              |
| `--remove-local-user <name>`      | Stop serving that user's connections (repeatable)                                           | ✓       | -              |
| `--allow-path <dir>`              | Offer a folder as a Place in Files (repeatable; see Places below)                           | ✓       | ✓              |
| `--remove-path <dir>`             | Remove an allowed folder (repeatable)                                                       | ✓       | ✓              |
| `--allow-herdr-no-auth`           | Required together with `--mux herdr --no-auth`                                              | ✓       | ✓              |
| `--allow-hc-no-auth`              | Required together with `--mux hc --no-auth`                                                 | ✓       | -              |
| `--user <name>`                   | Login username (default `admin`; shared by both)                                            | ✓       | ✓              |
| `--fresh`                         | Set a new password (ignore the saved one)                                                   | ✓       | ✓              |
| `--password-stdin`                | The new password is the first line of stdin, at least 8 characters (implies `--fresh`)      | ✓       | -              |
| `--workspace <dir>`               | Mounted directory (default `~/termote-workspace`)                                           | -       | ✓              |
| `--build`                         | Build `termote:local` from a checkout instead of pulling                                    | -       | ✓              |

`update` takes `--version <X.Y.Z>` and `--force` instead. There is no `--ttyd` flag and no
PowerShell `-Flag` parameter names in 1.0.

## Trusted networks

With `--lan`, the native server remembers the networks you trust and `termote status` says when the machine is
on another one. `termote start --lan` typed in a terminal trusts the network the machine is on; a script says so
with `--trust-network`.

```bash
termote network                # the network now, the trusted ones, blocking
termote network trust          # trust the network this machine is on
termote network block on       # serve other machines only on a trusted network (off by default)
termote network forget <id>
```

The PWA shows a banner on a network you have not trusted, and has the same list and switch in Settings > LAN
network.

With blocking on, only addresses in the trusted network's subnet are served: phones on another VLAN, Docker
containers and a direct Tailscale address are refused even at home when theirs is outside it, and so is IPv6. `termote network` and Settings > LAN network name the subnets that can connect.
After replacing the router, run `termote network trust` on the machine or over SSH. Under WSL 2's NAT networking none of this applies; mirrored networking has not been verified. What it protects from:
[security-model.md](security-model.md#what-it-cannot-prevent).

## Config Persistence

`start` and `container up` save their settings automatically, separately from each other (a
`container` config and a native config can coexist, but share the same username; each has its own password):

- **Unix:** `~/.config/termote/config` (`$XDG_CONFIG_HOME`), 0600
- **Windows:** `%APPDATA%\termote\config.json`

Each password is saved only as an argon2id hash (`server/password_hash.go`). A config from before hashes
(a `secret` file beside it on Unix, DPAPI on Windows) still signs in, and is saved with hashes the next
time `start`, `restart` or `container up` runs, or after the server has run 10 minutes; that save
removes the `secret` file and signs every paired device out once. After that, `update` refuses a
version before 2.50.0 (which cannot read a hash) unless `--force`, followed by `termote start --fresh`.

Saved settings include the port, network flags (`--lan`, `--tailscale`), auth setting
(`--no-auth`), mux backend, the Host allowlist, the workspace (container only), the login
username (`--user`, default `admin`), the local users allowed with `--allow-local-user` (native
only), the folders allowed with `--allow-path` (each of native and container keeps its own list)
and the password's hash.

Running `start` from 1.20.0 or older (a rollback) saves the config
without those names; after updating again, give them back with `termote start --allow-local-user
<name>` (`start` prints the list it keeps).

Going back to a release from before pull request triggers while one is saved, or while the Plan still
shows the note about dropped triggers of the older kind: the older server reads `schedules.json` as newer,
changes nothing in it and runs none of its schedules. Remove every trigger and dismiss that note first,
before going back ([job automation](features/job-automation.md#known-limits)).

### Port in use

When the port `start`, `restart` (with or without options, and `restart --web`, the desktop app's Web access)
or `container up` would use is in use by another program, and the port was not chosen with `--port`, Termote moves to a free
one and keeps it for the next runs, even once the old one is free again. It tries the default port, then the
default plus 10000, 20000, 30000 and 40000 (7680 → 17680, 27680, 37680, 47680; the native server on
Windows 7690 → 17690, ...), then a port the OS gives, and prints `Port 7680 is in use; using 17680. Pin one
with --port <port>`. `termote url` and `termote status` show the new port; `start|restart --dry-run --json`
reports it as `port`, with `portMoved` and `previousPort`.

The port never moves when:

- it was chosen with `--port <port>`, now or in an earlier run (saved as `TERMOTE_PORT_PINNED` and
  `TERMOTE_CONTAINER_PORT_PINNED`, Windows `PortPinned`; a config saved before this existed counts a port
  other than the default as chosen). `--port auto` lets it move again;
- `--cloudflare` or `--proxy-client-header` is set, given or saved: the tunnel or proxy you run points at the
  port, so the command fails instead;
- a process of another user of this machine listens on the port, or Termote cannot tell whose it is (on
  macOS it sees only your own): links, bookmarks and the installed app still open that port, so the
  command fails and names it;
- the server only starts at login (`serve`): only the CLI moves a port.

The native server never takes the container's saved port, nor the container the native server's.

When the port cannot move once the running server has stopped (one of the cases above, or no port is
free), nothing is saved: Termote starts again as it ran, on the old port, and the command fails saying so.

## Places: Folders Outside the Pane

Files shows the pane's folder (its git repository, else its directory). To edit a folder outside
any repository, such as a shell config folder or notes, name it on the host; the PWA then lists it
under **Places** in the Files header (full-access devices only, never a view-only one):

```bash
termote start --allow-path ~/.config/fish --allow-path ~/notes
termote start --remove-path ~/notes          # drop one
termote container up --allow-path ~/notes    # the container keeps its own list and mounts it
```

A Place is browsed, searched, edited and pasted into like the pane's folder, under the same rules
(sensitive files ask before showing, `.git` is never served, deletes go to the trash). Changes
(git status and diffs) stays the pane's. The PWA never adds or removes a Place.

Refused, with a message naming why: a path that is not a directory; `/`, a drive root, your home
folder or any folder above it; `~/.ssh`, `~/.gnupg`, Termote's own config, state, data and cache
folders, anything inside them or any folder holding them (so `~/.config`, `~/.cache` and `~/.local`
are refused, but `~/.config/fish` is not); `/proc`, `/sys`, `/dev`; on Linux and macOS the folders
holding the host's control sockets (`/tmp`, `/run`, `/var/run`, `$TMPDIR`, `$XDG_RUNTIME_DIR`); a
`.git` folder or a bare repository. Each is
checked again at every `start` (a saved folder that now fails is shown as skipped, with the command
that removes it) and by the server when it starts. On Unix a path holding `:` cannot be saved. In
the container a path holding `,`, or holding or inside the workspace, is refused, and each Place is
mounted at `/places/<id>-<name>`. A Place on another file system than Termote's trash can only be
deleted permanently.

**Reusing saved config:**

- On restart, the existing config is loaded automatically; a flag not given on the command
  line keeps its saved value
- The password is reused unless `--fresh` is given; Termote keeps only its argon2id hash, so it cannot
  be shown again (forgot it? `termote restart --fresh` or `--password-stdin`, in your own terminal)
- A new password is printed once, only when stdout is a terminal (and not in a Herdr plugin action):
  run by a coding agent, a script or into a pipe, `start` and `container up` print the username and
  the commands to run in your own terminal instead (`termote restart --password-stdin`, or
  `termote url --open` to sign in without the password)
- The username is kept unless `--user <name>` is given: 1 to 64 letters, digits, `.`, `_`, `-`
  or `@`, starting with a letter or digit (no `:`, which separates it from the password)
- `termote restart` takes the same options as `start` (`termote restart --lan --port 7700`) and
  saves them after the same checks, but starts the registered service again without registering
  it: the service keeps the `PATH` of the shell that ran `start`. It refuses without a service
  ("not set up yet": run `start`)
- `termote start --dry-run --json` (or `restart --dry-run --json`) runs every check up to where the
  running server would stop and prints the options it would run with as one JSON object, with
  `hasService` and `devicesWillSignOut` (a new username or password makes every paired device pair
  again), and `availableMuxes`, the backends `--mux` would take on this machine (tmux, herdr, zellij,
  hc order; never zellij on Windows); it saves nothing, publishes nothing on Tailscale and never prints the password

```bash
# First start (saves config)
termote start --lan

# Restart later (reuses saved flags, password)
termote start

# Force a new password
termote start --fresh
```

## Tailscale HTTPS

Auto SSL via `tailscale serve --bg` (no manual cert management); the Tailscale name is also
added to the Host allowlist automatically. It is applied at every start (boot, restart,
update), and never runs with `sudo`:

```bash
termote start --tailscale myhost.ts.net
termote container up --tailscale myhost.ts.net:8765
termote start --tailscale myhost.ts.net --lan
```

On Linux, run `sudo tailscale set --operator=$USER` once — `start` prints this hint if the
`tailscale serve` call is refused. An HTTPS port already serving something else (for example
the native server, from `container up`) is refused too; pick another port
(`--tailscale host:8443`). The native server removes its mapping when it stops (a stop, or a
logout without lingering), so the Tailscale name
never leads to a port it no longer holds (a crash leaves it until the service restarts); it adds it again when it starts. `stop`,
`start --no-tailscale`, `container down` and `uninstall` remove only Termote's own mapping, and only while it still points at their own port
(`tailscale serve --https=<port> off`), never `tailscale serve reset`, which would drop
mappings that are not Termote's.

On native Windows a standard (non-administrator) user cannot open the `tailscaled` process, so the
server's local-user check refuses every connection `tailscale serve` makes
(`local-user-refused ... reason="Access is denied."` in the log, a 502 in the browser) and
`--tailscale` does not work there; `--allow-local-user` cannot help, as the account is never read.

## Cloudflare Tunnel

Termote does not run `cloudflared` and never sees the tunnel token: you create the tunnel in the
Cloudflare dashboard, point its public hostname at `http://127.0.0.1:7680` (Windows 7690; the
container's `--port`; the port `termote status` shows if Termote moved it, see Port in use), and run `cloudflared` as a service. Then name the hostname:

```bash
termote start --cloudflare term.example.com
termote container up --cloudflare term.example.com   # cloudflared on this host, no --lan
```

The hostname joins the Host allowlist, its `https://` URL shows in `url`, `panel` (QR code),
`status` and `status --json` (`cloudflare`, `urls.cloudflare`), and failed sign-ins count per
client by the `CF-Connecting-IP` header, so one stranger's wrong guesses do not lock out everyone else. Every
attempt through a proxy still shares one cap of 30 a minute; natively the rest of loopback (the CLI, a
local browser) has one of its own, while in a container they usually come from the bridge gateway and count
under its address. `--cloudflare` is refused with
`--no-auth`, and `container up` refuses a client header with `--lan` (LAN machines would come in
the way the proxy does).

`start`, `container up`, `status` and `panel` check from outside whether Cloudflare Access is in
front of the hostname (`status --json`: `cloudflareAccess` is `on`, `off` or `unknown`; `status
--no-probe` skips that check, as the desktop app does, and leaves it `""`) and warn when it is not: without Access anyone on the Internet reaches the sign-in page. Turn
Access on for the hostname. Other proxies: `--proxy-client-header X-Forwarded-For` for ngrok
(Termote takes the last entry); Dev Tunnels hides the client's address, so use a private tunnel
there instead. Step by step: [Cloudflare Tunnel](https://termote.ohnice.app/installation/cloudflare/).

## Environment Variables (no saved config only)

`termote serve` reads the saved config and ignores every `TERMOTE_*` variable whenever one
exists; these variables only configure the server when there is no saved config — the
container image (the CLI passes them as `-e NAME` from its own environment, never on the command line), or a
manual `go run`/`termote-dev serve` from a checkout:

| Variable                      | Default      | Description                                                                                                                                                                     |
| ----------------------------- | ------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `TERMOTE_PORT`                | `7680`       | Server listen port                                                                                                                                                              |
| `TERMOTE_BIND`                | `0.0.0.0`    | Server bind address                                                                                                                                                             |
| `TERMOTE_PWA_DIR`             | `./pwa/dist` | Path to PWA static files                                                                                                                                                        |
| `TERMOTE_USER`                | `admin`      | HTTP basic auth username                                                                                                                                                        |
| `TERMOTE_PASS_HASH`           | (empty)      | The password's argon2id hash (what `container up` passes); used before `TERMOTE_PASS`                                                                                           |
| `TERMOTE_PASS`                | (empty)      | HTTP basic auth password                                                                                                                                                        |
| `TERMOTE_NO_AUTH`             | `false`      | Disable basic auth                                                                                                                                                              |
| `TERMOTE_MUX`                 | `tmux`       | Backend: `tmux`, `herdr` or `zellij`; in the image, also picks what starts                                                                                                      |
| `TERMOTE_ALLOWED_HOSTS`       | (empty)      | Extra `Host` header values, comma-separated; loopback always allowed                                                                                                            |
| `TERMOTE_HERDR_ALLOW_NO_AUTH` | `false`      | Required with `TERMOTE_MUX=herdr` and `TERMOTE_NO_AUTH=true`                                                                                                                    |
| `TERMOTE_PROXY_CLIENT_HEADER` | (empty)      | Header a proxy sets to the client's address, trusted from any source in the container (else over loopback only); `container up` sets it only with the port on `127.0.0.1`       |
| `TERMOTE_WORKSPACE_HOME`      | (empty)      | Where your home dir sits in `/workspace` (`.`: the workspace itself) when the mounted workspace is it or holds it; view-only devices read nothing there. `container up` sets it |

You do not set these by hand for a normal install: `termote start`/`container up` compute and
save the equivalent settings from their flags.

## Port Mapping

```text
termote:7680 → /api/mux/stream (terminal WebSocket, xterm.js)
             → /api/mux/* (REST API)
             → /* (PWA static files)
```

## Security Hardening

### Basic Auth (Default)

- Enabled by default for all modes
- Credentials auto-generated on first run; an empty saved password no longer disables auth —
  `start`/`container up` generate and save a new one instead
- Use `--no-auth` only for local development. On Windows, with `--no-auth` on the native server,
  another user signed in to the same machine is kept out only by the check of which process owns a loopback connection, which
  rests on the PID the system's TCP table names; if it is passed, that user gets a shell as you (see
  [`security-model.md`](security-model.md))

### Paired devices and the view-only role

Instead of sharing the password, `termote pair` makes a one-time code (`--role view|full`, default
`view`; `--name`; `--expires 12h|7d|2w|never`, default `30d`) that a new device types at `/pair`;
`termote devices` lists the paired devices with their limit and who paired them, and
`termote devices revoke <id>` signs one out with every device it paired. Only the password (or the
CLI) pairs a full device; a paired device pairs view-only ones. A paired device holds a cookie valid
400 days, refused past its limit (a cookie is not bound to a port, so give Termote a host name of
its own). What a paired device can be trusted with: [`security-model.md`](security-model.md). The server must run with sign-in
on; with `--no-auth` the commands answer 501. A new password (`start --fresh`) signs every device out.
Devices live in `<stateDir>/devices/`; in the container that is the volume `termote-state-<uid>`,
kept by `container down` and removed by `uninstall --purge`. Design, limits and trade-offs:
[`system-architecture.md`](system-architecture.md#paired-devices-and-the-view-only-role).

### Host allowlist and write guard

- Requests with an unrecognised `Host` header are rejected (DNS-rebinding protection); the
  allowed set is loopback + (with `--lan`) the address the request arrived on + the Tailscale
  name + the Cloudflare hostname + `--allow-host` entries, with no wildcard to disable the check
- State-changing `/api/mux/*` requests and the terminal WebSocket require a same-site
  Origin and (for the WebSocket) a single-use token

See [`system-architecture.md`](system-architecture.md#security-model) for the full model.

### Connections from other local users

**Breaking change** (from the first release after 1.20.0): on Linux and Windows a native server refuses every
connection made from the machine itself (any loopback address, or its own LAN address with `--lan`)
by a process of another OS user. The server's own user and root/SYSTEM are always let in (on Windows,
a process created no later than its socket was bound: a reused PID, a row with no bind time and a clock
stepped back are refused for every user). On Windows a
SYSTEM process counts as SYSTEM only when the server's user can read its token; otherwise a process the
server's user can open but whose token it cannot read is let in only when it is a running service's
own process (per-user services excepted), and refused otherwise.

From the release after 2.1.0, on Windows: a process in session 0 is no longer let in for being there.
A proxy that a wrapper such as NSSM or WinSW, or IIS (ARR in `w3wp`), starts as a child process under an
account whose token the server's user cannot read is refused; register the proxy itself as the service,
or run it as the server's user. A connection whose owner cannot be found, or that is already closing,
is refused as well. The check runs on the connection's first read, at most 4 lookups at once, each
within 2 seconds.

A reverse proxy running as its own user (nginx as `www-data`, Caddy as `caddy`) is refused until it is
allowed; the log then shows an `audit: local-user-refused` line and, once per user:

```text
a connection of local user www-data was refused; if it is a reverse proxy you run, allow it with: termote start --allow-local-user www-data
```

```bash
termote start --allow-local-user www-data      # also a uid; DOMAIN\user on Windows
termote start --remove-local-user www-data
```

A name is checked when given (a user that does not exist is refused); a saved one whose user was
removed since is skipped by the server with a log line. Not covered: macOS (no check, `--allow-local-user`
has no effect there), the container and `termote serve` configured from the environment. WSL 2 lets
every Windows user in (a root relay in NAT mode, an unseen loopback client in mirrored mode). What is
left open: [`security-model.md`](security-model.md#what-it-cannot-prevent).

### The CLI's local socket

A native server also listens on a socket only its own OS user can open, and the CLI uses it for
`status`, `url`, `panel`, `pair`, `devices`, `signins` and the health wait of
`start`/`restart`/`update`, without sending the password:

- **Linux, macOS:** `<stateDir>/run/<port>.sock` (`~/.local/state/termote/run/7680.sock`; the dir
  `0700`, the socket `0600`). A socket left by a server that died is replaced; the old server removes
  its socket at exit only while it is its own and nothing else answers on it, so an update or restart
  never removes the new server's.
- **Windows:** the named pipe `\\.\pipe\termote-<SID>-<port>`, whose ACL names the user and SYSTEM;
  remote clients are refused.

Before sending a request the CLI checks that the server end runs as its own user or root/SYSTEM (on
Windows, that the pipe is owned by its own user or SYSTEM); a socket another user made is never used. Without a socket (the container, an older server, a socket
that cannot be opened: the server logs why) the CLI falls back to `127.0.0.1:<port>` with the saved
password, which goes only to a listener of the same user or root/SYSTEM; on Windows the native server
never gets it that way, and `termote status` says the pipe did not answer instead; a read sent on the socket that got no
answer is retried that way, a write never. `termote status` prints `Via: socket (no
password sent)` or `Via: TCP`, and `status --json` has `"via": "socket"|"tcp"` (both only when the server answered).

### Web off (no TCP port)

`termote start --web=false` runs the native server without its port: it listens on no TCP address at
all and serves only its local sockets, the CLI's, the machine bridge's and the desktop app's. Browsers
cannot reach it; the CLI (`status`, `agents`, `pair`, `devices`, `restart`, `update`) and the desktop
app can. `termote start --web` turns the port on again; a plain `termote start` keeps the saved mode,
and a config saved before 2.38.0 keeps the port on.

- It is refused while `--lan`, `--tailscale`, `--cloudflare` or `--proxy-client-header` is set, given
  or saved: add `--lan=false`, `--no-tailscale`, `--no-cloudflare` or `--no-proxy-client-header` in the
  same command. A tunnel or reverse proxy you run that points at the port must be stopped by you.
- If the CLI's or the desktop app's socket cannot be opened (a socket path longer than 103 bytes,
  another server on the same port), the server exits instead of running unreachable; `termote logs`
  says why.
- With web off nothing holds the port. On a machine with several users, another user can listen on it
  and serve a page that looks like Termote's sign-in to an old bookmark or an installed PWA: while web
  is off, that address is not Termote. When you turn web on again on a shared machine, make a new
  password with it: `termote start --web --fresh`.
- `termote status` prints `Web: off`, and `status --json` has `"web": false` with `urls.local` as `""`.
  `termote url` (and `--open`, `--copy`, `--qr`), the Herdr plugin's open action and sign-in links exit
  with a "web port is off" message; `termote pair` prints the code without a link, for the desktop app.
- `termote update` refuses a version older than 2.38.0 while web is off (it would open the port
  again): turn the port on first.
- Native only: `termote container up` refuses `--web`.

### The desktop app

The desktop app (Windows, macOS, Linux) shows Termote in a window of its own and reaches the server
through `termote desktop-link` over the desktop socket, so it works with the port on or off; with
`--web=false` it is the only way in besides the CLI. It is a separate download from the
[download page](https://termote.ohnice.app/download/); the
[releases page](https://github.com/lamngockhuong/termote/releases) has every file and its checksums
(`termote-desktop-<version>-<os>-<arch>`: a Linux AppImage, `.deb` and `.rpm`, a macOS DMG and zip of
`Termote.app`, a Windows setup and zip), listed in the signed `checksums.txt`; the installers and `termote update` do not install or update it.

```bash
termote start --web=false                                  # optional: no TCP port
```

- On its first run against a server, the app pairs itself as a full device: it runs that server's
  `termote pair --json --role full --name "Desktop (<computer>)" --expires never` (one JSON object on
  stdout: `code`, `role`, `name`, `expiresAt`, `validFor`, `target`) and redeems the code. The device is
  named after the computer the app runs on (plain `Desktop` when its name gives nothing usable, or a
  Termote refuses it), so `termote devices` tells one computer's app from another's; a second copy of the
  app on the same computer has the same name, and its PAIRED and LAST USED dates (Settings > Devices & sign-in also
  marks the current device) tell the stale one to revoke. After a sign-out or a revoke it waits for its
  "Pair automatically" button, with the manual form (a code from `termote pair --role full --expires never`,
  named the same way when the app redeems it, or the password) behind a "Sign in another way" link; when
  pairing by itself fails, the page says why and shows that form at once.
- A Termote older than 2.38.0 has no `desktop-link`: the app names it as too old, with its version, and
  offers to update it (`termote update` run by the app after a native dialog; below 1.10.0 only the
  installer line).
- Settings > About reads the target's `termote update --check --json` through the app (at most once an
  hour; the app never asks GitHub) and runs the update as a task in a new tab, as in a browser; where the
  task cannot type (`unsupported_shell`, `no_client`) the app runs `termote update` itself after a native
  dialog (a Homebrew install: `brew upgrade termote` then `termote restart`), never killing it. A 2.38.x
  Termote has no `--check`: Settings says so and still offers the update. After the server comes back on
  another version, the app starts its link again. A server whose API is newer than the app's page shows a
  page asking to update the app.

- It runs the `termote` on `PATH` (then where the installer or Homebrew puts it); `TERMOTE_DESKTOP_TERMOTE`
  names another. On Windows its target picker also lists WSL distros (`wsl.exe -d <distro>`, in a login shell), each paired on its own.
- Its "Web access" menu item runs the target's `termote restart --web` or `--web=false`, which keeps the
  registered service and its `PATH` (never `start`, which would register it again with the app's environment).
  Turning it on reads `restart --web --dry-run --json` first: when the port moves (see Port in use), the
  question names the old and the new port, and the app shows the new address once web access is on.
  While LAN, Tailscale, Cloudflare or a proxy header is saved, turning it off lists them with their addresses and,
  after **Turn all off**, turns them off with it (`termote restart --web=false --lan=false ...`).
- Settings > Termote on this computer also changes the start options (port, web, LAN, Tailscale, Cloudflare,
  proxy header, sign-in, backend, folders, hosts, username, local users, a new password, generated or typed
  twice, which the app passes on the CLI's standard input with `--password-stdin`). Apply has the
  target's CLI check the change (`--dry-run --json`), asks in a native dialog what it lets in (Cancel is the
  default for sign-in off and every change that opens Termote to more people, or signs the devices out), then
  runs `termote restart <options>` (`start <options>` with the user's `PATH` when no service is registered).
  When Termote does not come back, the app runs `restart` with the options it had, never with `--fresh`.
  After a change that signs every device out, the app pairs itself again. A Termote without `--dry-run`
  asks to be updated first.
- The builds are not code signed: macOS Gatekeeper and Windows SmartScreen warn at first launch. Linux needs
  GTK 4 and WebKitGTK 6.0 from the system (Ubuntu 24.04+, Debian 13+, a supported Fedora; CI tests Fedora 45),
  which the `.deb` and `.rpm` install as dependencies. A `.deb`/`.rpm` install does not update itself.

Install steps and the first-launch warnings: [Desktop app](https://termote.ohnice.app/installation/desktop/).
Building it from a checkout: [`desktop/README.md`](../desktop/README.md).

### Signed-in browsers

Every browser signed in with the password (the sign-in form, Basic auth, a CLI link) is listed in
Settings > Devices & sign-in and by `termote signins` (id, how it signed in, address, browser, last
use). `termote signins revoke <id>` or the row's button signs one out and closes its terminals;
`termote signins revoke --all` signs every browser out, and "Sign out all others" keeps the current
one. A full paired device sees the list but cannot sign anyone out. Sessions live in memory for 24
hours, at most 256 (the least recently used goes first), so a restart signs every browser out. curl
and the CLI sending Basic auth make no session.

### Network Isolation

```bash
# Localhost only (default)
termote start

# LAN (trusted network)
termote start --lan

# Tailscale (recommended for remote)
termote start --tailscale myhost.ts.net
```

### Recommendations

1. **Production**: Always use Tailscale HTTPS
2. **LAN**: Ensure network is trusted, consider VPN
3. **Never expose to public internet** without additional security
4. **Herdr backend**: only use `--allow-herdr-no-auth` when you understand it exposes every
   Herdr workspace on the host, not just the pane the PWA is showing. Zellij has no such extra
   guard: like tmux it exposes your running sessions, and `--no-auth` is for local development only
5. **A host name of its own**: browsers send cookies to every port of a host name, so any other
   web service on the same name (another port, another app on the same domain) receives the
   session cookie when the user opens it. On a server that runs anything else, reach Termote
   under a name only it answers on (its Tailscale name, or e.g. `termote.example.com`); Log out
   in the More menu ends a session on the server

## Health Check

```bash
make health
# Or manually:
termote status
termote status --json   # one JSON object for scripts (no password); exit 1 when not running
                        # ("configured": start saved options here)
curl http://127.0.0.1:7680/api/mux/health
curl http://127.0.0.1:7680/api/mux/system   # host stats: CPU, load, memory, swap, disks, battery
```

With the server running, `termote status` also prints what its machine has left, leaving out what
the OS does not give:

```
Host: CPU 23% · load 1.2 · RAM 61% (9.8/16 GB) · disk 120 GB free · battery 84% charging
```

`status --json` carries the same sample as `system` (without the history). `RAM ~37%` marks an
approximation (macOS has no exact used-memory figure). The numbers are those of whatever runs the
server: under WSL the line ends `(WSL VM)`, and memory and the Linux disk are the VM's (the Linux
disk is a virtual one that reports its maximum size); drive C: is listed as `C:`. In container mode
it ends `(container)`: CPU, load and disk are those of the kernel running the container (the host
on Linux, the container VM with Docker Desktop or podman machine); memory is the container's own
limit when it has one (cgroup v2 `memory.max`, else v1, shown as `RAM 50% (1/2 GB limit)`), and
there is no battery. The PWA shows the same numbers in the
header's Host chip (Settings > Sidebar & tabs > Host stats in the header) and, on a tap, a sheet with CPU
and memory over the last 15 minutes.

## Links and the Herdr Plugin

`termote url` prints the address to open, on Tailscale, else Cloudflare, else this machine's LAN address,
else `127.0.0.1` (never with the password; a container bridge's address is left out where the system's routes can
be read, else the first address in the system's order is taken): `--group/--tab/--pane` (the ids of
`/api/mux/snapshot`) and `--view` make it a deep link, `--herdr` takes them from a Herdr plugin
context, and `--open`, `--copy`, `--qr` open it, copy it or print a QR code. Only the link goes to
stdout.

`--open` (and the panel's open key) opens the app already signed in: the CLI asks the server for a
single-use token valid 30 seconds, writes it into an owner-only (`0600`; an owner-only ACL on Windows) page `<stateDir>/run/login-<random>.html`
and opens that file, which posts the token to `/login/link` (a `localhost` link given by hand is posted to `127.0.0.1`: a browser may try `::1` first, where another
user could listen). The token never appears in a command
line, a URL, the output or the browser history; files older than 2 minutes are removed by the next
`--open` or when the server starts. With `--no-auth` the plain link opens; with an older server, no saved
password or another user's listener on the port, the plain link opens with a warning saying why. Each such link makes a new session, listed under
Signed-in browsers.

The Herdr plugin in [`herdr-plugin/`](../herdr-plugin/README.md)
(`herdr plugin install lamngockhuong/termote/herdr-plugin`, Herdr 0.7.4+) runs these commands:
a `panel` popup (`termote panel`: status, every address, a QR code of the focused pane's link,
keys to open, copy, start, stop and restart) and the actions `panel`, `open`, `copy`, `start`,
`stop`, `restart`. On Linux and macOS each entry runs `herdr-plugin/bin/termote.sh`, which finds
`termote` on `PATH`, in `~/.local/bin` or in the install (Herdr's own `PATH` often lacks
`~/.local/bin`) and keeps the popup open when it is missing, too old or fails; Windows entries
(ids ending in `-windows`) run `termote` from the user `PATH`. It selects the pane only when the
server runs the Herdr backend. User guide:
[Herdr Plugin](https://termote.ohnice.app/usage/herdr-plugin/).

A server started detached (no systemd/launchd/Scheduled Task) from a Herdr pane or the plugin
drops Herdr's per-pane variables (`HERDR_ENV`, `HERDR_PANE_ID`, `HERDR_PLUGIN_*`, ...) and keeps
`HERDR_SOCKET_PATH`, so its terminals do not claim to be that pane.

## Troubleshooting

### Quick Diagnostics

```bash
# Health check (works for both modes)
termote status

# Check the port
ss -tlnp | grep 7680
lsof -i :7680
```

---

### Container Mode

#### View Logs

```bash
termote container logs
termote container logs -f    # Follow logs
```

#### Container won't start

```bash
# Check container status
termote container status
docker ps -a | grep termote   # or: podman ps -a | grep termote

# Port already in use: up moves a port not given with --port by itself
# (see Port in use); a pinned one has to be freed or changed
lsof -i :7680
termote container up --port 7690
```

#### Enter container for debugging

```bash
docker exec -it termote /bin/sh
# Inside container:
ps aux                      # Check processes (Termote, tmux)
curl 127.0.0.1:7680/api/mux/health  # Test API
```

#### Restart container

```bash
docker restart termote
# Or full reinstall:
termote container down
termote container up
```

---

### Native Mode

#### Check running processes

```bash
ps aux | grep termote
pgrep -f "termote serve"
```

#### View logs

```bash
termote logs server     # Recent log lines
termote logs follow     # Tail live (Ctrl+C to stop)
termote logs clean      # Delete log files
```

Logs and the PID file live in `~/.local/state/termote/` (`$XDG_STATE_HOME`) on Unix,
`%LOCALAPPDATA%\termote\state` on Windows. The output of a Herdr that Termote started goes to
`herdr-autostart.log` there: `logs all` and `follow` show it, `logs server` does not, `logs clean` removes it. Running the server binary directly in the
foreground prints to stdout/stderr instead:

```bash
cd server
go build -o termote-dev .
TERMOTE_PORT=7680 \
TERMOTE_BIND=127.0.0.1 \
TERMOTE_PWA_DIR=../pwa/dist \
./termote-dev serve
```

#### Server not starting

```bash
# Check if the dev binary exists
ls -la server/termote-dev

# Rebuild if missing
cd server && go build -o termote-dev .

# Check the PWA build exists
ls -la pwa/dist/

# Rebuild the PWA if missing
pnpm --filter termote build
```

#### tmux session issues

```bash
# List sessions
tmux list-sessions

# Attach to session
tmux attach -t main

# Kill and recreate session
tmux kill-session -t main
tmux new-session -d -s main
```

#### Herdr backend issues

With `--mux herdr` in native mode, Termote starts `herdr server` itself, detached, on `termote start` and
`restart`, and when a full PWA tab opens and nothing answers on Herdr's socket (in a container the entrypoint starts Herdr; serve never
does). When the service starts by itself, at login, a page does not start Herdr in the first 15 s (`termote start` and
`restart` end that wait), and after a failed start (or a
Herdr that dies within a minute) waits 30 s, doubling to 10 minutes. Herdr outlives `Termote
stop`, `restart` and `update` (as tmux does), so `termote stop` does not stop it; a Herdr stopped with
`herdr server stop` comes back while a full PWA tab is open. View-only devices never start it. There is
no opt-out flag. Rules: [`security-invariants/mux.md`](security-invariants/mux.md), Herdr autostart.

Panes of a Herdr started this way get the service's environment, as the tmux and psmux sessions serve
creates do: variables a login session or terminal sets (`SSH_AUTH_SOCK`, `DISPLAY`/`WAYLAND_DISPLAY`,
sometimes `DBUS_SESSION_BUS_ADDRESS`, `COLORTERM`) may be missing, while variables from the shell's rc
files come back because the pane shell reads them. Start Herdr yourself from that session to keep them.

```bash
# herdr must be on PATH (Termote starts `herdr server` itself on start, restart and when a full PWA tab opens
# and nothing answers; its output is in herdr-autostart.log, see `termote logs`)
which herdr

# Check the server picked the right backend
curl http://127.0.0.1:7680/api/mux/health   # {"backend":"herdr",...}
```

#### herdr-core backend

`--mux hc` makes Termote one more client of [herdr-core](https://herdr.dev/core/), the core the herdr
app talks to: it shows the spaces, tabs and panes the app shows on this machine. `start` checks that
`hc` 0.1.16 or later is on `PATH`, saves its path, and saves `HC_SESSION` and `HC_SOCKET` from the
shell that ran it (a later `start` from a shell without them keeps the saved values). The core is
started when a full page opens and it does not run, as with Herdr; `termote stop` and `uninstall`
never stop it. herdr-core has no login of its own, so `container up --mux hc` is refused and
`--mux hc --no-auth` needs `--allow-hc-no-auth`. User-facing details:
[herdr-core Backend](https://termote.ohnice.app/installation/native/#herdr-core-backend); design:
[`system-architecture.md`](system-architecture.md); rules:
[`security-invariants/mux.md`](security-invariants/mux.md), herdr-core.

```bash
# hc 0.1.16 or later must be on PATH before `termote start --mux hc`
hc --version

# Check the server picked the right backend
curl http://127.0.0.1:7680/api/mux/health   # {"backend":"hc",...}
```

#### Zellij backend issues

```bash
# zellij 0.45.0 or later must be on PATH before `termote start --mux zellij`
zellij --version

# The sessions the service sees: run from the shell that ran `termote start`
zellij list-sessions
```

- **A session is missing**: sessions kept only for resurrection (EXITED) are not listed, nor one
  whose name starts with `-` or is `help`/`options` (logged once). A service that sees no session
  you started was given another socket dir: run `termote start` again from that shell.
- **New tab fails with `no_client`**: Zellij lays a tab out only with a client attached (upstream
  issue #5594); open the session in a terminal, or in Termote, then add the tab.
- **503 `zellij_version_mismatch`**: sessions of another Zellij version still run after an upgrade;
  restart those sessions (or Termote) before creating one.
- **503 `zellij_socket_dir`**: the Zellij socket dir (`ZELLIJ_SOCKET_DIR`, else
  `$XDG_RUNTIME_DIR/zellij`, else `$TMPDIR/zellij-<uid>`) is not this user's, others can write it,
  or its `contract_version_1` is open to group or others; the server log says which. Fix the dir's
  owner or mode (`chmod 700`), or point `ZELLIJ_SOCKET_DIR` at a private dir.
- **A `TERMOTE_*` variable warned about in the log**: it is in a running Zellij server's
  environment, which its panes inherit and Zellij cannot unset; restart that session.

---

### Common Issues (Both Modes)

#### WebSocket / terminal connection failed

1. Check browser console for errors
2. Confirm the server answers at all:

   ```bash
   curl -v http://127.0.0.1:7680/  # Should return HTML
   ```

3. A rejected Host header answers 403; the server log (`termote logs`) has a
   `rejected request for host` line naming the exact `--allow-host <name>` to add

#### Authentication issues

```bash
# Check if auth is enabled
curl -v http://127.0.0.1:7680/

# 401 = auth enabled, need credentials
# 200 = auth disabled or credentials correct

# Forgot the password? It cannot be shown again (only its hash is kept); sign in without it
termote url --open             # this machine's browser, a single-use link

# Or set a new one (signs every paired device out)
termote start --fresh          # native
termote container up --fresh   # container
```

#### Session not persisting

```bash
# Check tmux sessions exist
tmux ls

# Container mode: check volume
docker inspect termote | grep -A5 Mounts

# Native mode: check tmux server
tmux list-sessions
```

#### PWA not loading / blank page

```bash
# Check the PWA build exists (checkout only)
ls -la pwa/dist/

# Rebuild the PWA
pnpm install --filter termote... && pnpm --filter termote build

# Container mode: rebuild image
termote container up --build
```

---

### API Debugging

```bash
# Health check
curl http://127.0.0.1:7680/api/mux/health

# Snapshot (groups/tabs/panes)
curl http://127.0.0.1:7680/api/mux/snapshot

# Host stats (the sampler's latest sample and 15 minutes of CPU/memory history)
curl http://127.0.0.1:7680/api/mux/system

# With auth
curl -u admin:password http://127.0.0.1:7680/api/mux/health   # or the name set with --user
```

## Updating

```bash
termote update                   # Update to the latest stable release (1.0 or later)
termote update --version 1.0.1   # Pin to a specific version
termote update --version 1.13.0-rc.1  # A pre-release (never picked without --version)
termote update --force           # Force reinstall current version
termote update --check           # Only say whether a newer release exists (changes nothing)
termote update --check --json    # The same as one JSON object: current, latest, install,
                                 # updateAvailable, command, reason
```

`update` downloads the archive and its checksum (mandatory) and, for 1.10.0 and later, the
release's `checksums.txt` with its signature, checked against the public key built into the
binary: a release published from a pushed tag, or an asset replaced afterwards, is refused even
when its checksums match. A release before 1.10.0 is checked against its `.sha256` alone, with a
warning, and only when named with `--version` on an install already on 1.10.0 or later: anyone who
can publish a release on GitHub decides which one is newest. It then unpacks it into a new
`versions/<v>`, switches the `current` pointer atomically, restarts the service and waits for
health to report the new version. It refuses in a git checkout, for a binary not installed
by the installer, and when the service runs another binary (registered from a checkout with
`./scripts/termote.sh start`, or on Windows by another install: the Scheduled Task is named
`Termote` for the whole machine, and only a task of the current user, whose launcher names the
binary it runs, is checked; run
`termote start` from the install first); the saved config and service registration are untouched, and only the
current and previous version are kept on disk.

### Updating the terminal backend

Settings > About also shows the terminal backend the server runs (tmux, psmux, Herdr, Zellij or
herdr-core): its version, a newer one when it can be known, and how to update it. The server finds
the binary it runs and tells how it was installed from its path; the newer version is read only when
Settings asks, at most once an hour (Herdr's and herdr-core's own manifests, GitHub's latest release for
Zellij from cargo or by hand and for psmux, `brew outdated` for Homebrew).

| Backend    | Update in a new tab (one click)                                                         | Command shown, run it yourself                                               |
| ---------- | --------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------- |
| tmux       | Homebrew (`brew upgrade --formula tmux`)                                                | apt, dnf, zypper, pacman, apk, MacPorts, snap, Nix, mise                     |
| Zellij     | Homebrew; cargo (`cargo-binstall` or `cargo install --locked zellij` beside the binary) | distro packages, MacPorts, Nix, mise; a copy by hand links the release page  |
| Herdr      | Herdr's installer (`herdr update`, never `--handoff`); Homebrew                         | mise, Nix                                                                    |
| herdr-core | its installer (`hc update --version <newer> --json`)                                    | anything else (`hc update`)                                                  |
| psmux      | never                                                                                   | winget, Scoop, cargo, Chocolatey (stop psmux first: this ends every session) |

The button runs as a task in a new tab, like Termote's own update, and only one of the two runs at a
time. It shows only for an install this user can update without admin rights (Homebrew when its
`Cellar` is this user's to write and the server is not root), and only for a newer release Termote
can drive: at or above its minimum (Zellij 0.45.0, herdr-core 0.1.16), Herdr's protocol and
herdr-core's generation equal to Termote's. Termote never restarts a backend server: a tmux or Herdr
server keeps running its old binary until you restart it (Settings says so), and `hc update` restarts
its core itself, keeping its terminals. Where the tab's shell cannot run the task (Windows PowerShell
5.1, Zellij with no client), run the command shown instead.

## Uninstall

```bash
termote uninstall          # keeps the config (and saved password), the logs, the recent group directories and the deleted files
termote uninstall --purge  # removes them too
```

Removes the service registration, Termote's Tailscale mapping, the `termote` command, the
install root and the images uploaded from the PWA (a cache: `~/.cache/termote/uploads`,
`~/Library/Caches/termote/uploads` on macOS, inside the install root on Windows), the prompt files
`agents start` left next to them (`~/.cache/termote/start-prompts`) and the orchestrator skill that
`termote skills install` wrote for Claude Code and Codex (a folder of that name Termote did not
write stays; one it wrote that now holds other files stays and is named). The saved
config (`~/.config/termote/`) and logs (`~/.local/state/termote/`) stay, so a reinstall keeps the
passwords, the native server's and the container's (signed-in devices stay signed in); the command prints
both paths. The files deleted from the PWA's Files view stay as well, in the trash next to the
uploads (`~/.cache/termote/trash`, `~/Library/Caches/termote/trash` on macOS): they are the
user's files, not a cache, so a plain `uninstall` prints their path and keeps them. `--purge`
removes all of these (the interactive menu asks). Run from a checkout while
a release is installed, `--purge` keeps them, since that install still uses them, and the skill
stays too.

The worktrees `agents start --worktree` made (`~/.termote/worktrees`; with `--mux hc` they are
herdr-app's, in `~/.herdr/worktrees`) hold your code, so neither `uninstall` nor `--purge` removes
them: the command prints the folder. Remove each with `git worktree remove` from its repository.

On Windows the command cannot delete the binary it runs from: what is still locked is removed
by a hidden PowerShell process once the command has exited.
