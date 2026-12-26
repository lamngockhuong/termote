---
title: "Server lifecycle"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Server lifecycle

The commands that run the native Termote server on the user's own computer: `start` saves the
options and registers the server with the OS service manager, `stop`, `restart` and `status` act on
it, `logs` reads its log, `panel` shows it all in a popup, `link`/`unlink` put the `termote` command on
the PATH, and `uninstall` takes it all away. This spec covers what each command does to the service
and the saved options. Which network the server listens on is in
[network-access](network-access.md); the container is in [container-mode](container-mode.md).

## Where it is reached

| Entry point                                                      | Who                         | Note                                                                         |
| ---------------------------------------------------------------- | --------------------------- | ---------------------------------------------------------------------------- |
| `termote start [options]`                                        | The machine's user          | `server/cli_start.go#cli.cmdStart`                                           |
| `termote stop`                                                   | Same                        | `server/cli_start.go#cli.cmdStop`                                            |
| `termote restart [options]`                                      | Same; the desktop app       | `server/cli_start.go#cli.cmdRestart`                                         |
| `termote status` / `health` [`--json`] [`--no-probe`] [`--port`] | Same                        | `server/cli_start.go#cli.cmdStatus`, `server/cli_url.go#cli.printStatusJSON` |
| `termote logs [server\|client\|all\|follow\|clean]`              | Same                        | `server/cli_logs.go#cli.cmdLogs`                                             |
| `termote panel`                                                  | The Herdr plugin's popup    | `server/cli_panel.go#cli.cmdPanel`                                           |
| `termote link` / `unlink`                                        | Same                        | `server/cli_link.go#cli.cmdLink`, `#cli.cmdUnlink`                           |
| `termote uninstall [--purge]`                                    | Same                        | `server/cli_start.go#cli.cmdUninstall`                                       |
| OS service manager                                               | Nobody (boot, login, crash) | Runs `termote serve`; see below                                              |

The command names are dispatched in `server/cli.go#cli.dispatch`. `url` belongs to
[deep-links](deep-links.md), `update` to [self-update](self-update.md).

## Behaviour

### One lifecycle command at a time

`start`, `stop` and `restart` take the update lock in the install root; while an update holds it
they refuse with "an update is running; wait for it to finish, then try again"
(`server/cli_update_check.go#errUpdateRunning`, `#cli.holdLifecycleLock`;
`server/cli_start.go#cli.cmdStart`, `#cli.cmdStop`, `#cli.cmdRestart`). Outside an installer-made
install (a checkout, Homebrew) no lock is taken, and `--dry-run` returns before taking it
(`server/cli_update_check.go#cli.holdLifecycleLock`; `server/cli_start.go#cli.cmdStart`,
`#cli.cmdRestart`).

### start: saved options

A flag not given keeps its saved value; a boolean flag is turned off with `=false`; `--allow-host`,
`--allow-local-user` and `--allow-path` add to the saved lists and their `--remove-*` twins take an
entry out (`server/cli_start.go#mergeSaved`). `start` takes no positional argument
(`server/cli_start.go#cli.parseOptionArgs`). The options are saved to
`$XDG_CONFIG_HOME/termote/config` (default `~/.config/termote/config`; a relative `XDG_CONFIG_HOME`
is ignored), or `%APPDATA%\termote\config.json` on Windows (`server/cli.go#cli.configDir`,
`#cli.envDir`, `#cli.configFile`). `start` and `restart` also write a `start_options` audit line to
the server log (`server/cli_start.go#cli.stopAndSave`, `#cli.cmdRestart`).

Before anything stops, `start` runs every check that can fail, because the user may be connected
through the running server (`server/cli_start.go#cli.planStart`): the options' values, the backend
(detected when none is saved, then checked as installed), the Places, the password, a free port and
Tailscale. Only then does it stop the running server, wait for its port, save the options and
register the service (`server/cli_start.go#cli.stopAndSave`, `#cli.cmdStart`). It waits up to 15
seconds for the new server to answer and, if it does not, fails with what the service manager
reports (systemd's result and exit status; 203 names the registered binary) and at most 15 log lines
written after it started the service, never an earlier run's
(`server/cli_start.go#cli.startFailure`,
`server/cli_service_systemd.go#systemdSupervisor.LastFailure`).

- **Default port.** 7680, or 7690 on Windows (`server/cli.go#cli.defaultPort`).
- **Port in use.** A port the user never chose with `--port` moves to a free one (the default, then
  the default plus 10000 up to 40000, then one the OS gives) and stays there; a chosen port, or any
  port while `--cloudflare` or `--proxy-client-header` is set, is refused instead
  (`server/cli_port.go#pickPort`, `#autoPortAllowed`; `server/cli_start.go#startPlan.portErr`,
  `#notContainerPort`, `#cli.movePortIfBusy`). `--port auto` lets a pinned port move again
  (`server/cli_port.go#portFlag.Set`, `#mergePort`). A port held by another OS user, or one whose
  owner cannot be told, is refused rather than moved (`server/cli_port.go#otherUserHolds`;
  `server/cli_start.go#cli.movePortIfBusy`). A moved port never lands on the container's saved port
  (`server/cli_start.go#notContainerPort`, `#cli.movePortIfBusy`).
- **Backend refusals.** `--mux zellij` is refused on native Windows, and Herdr or herdr-core with
  `--no-auth` needs `--allow-herdr-no-auth`/`--allow-hc-no-auth`
  (`server/cli_start.go#cli.validateStart`, `#validateMux`); see [mux-backends](mux-backends.md).
- **New password.** A first start, or `--fresh`, makes one; only its argon2id hash is saved. It is
  printed once, only when stdout is a terminal and not in a Herdr plugin action; otherwise the
  username and the commands to run in the user's own terminal (`termote restart --password-stdin`,
  `termote url --open`) are printed (`showAccessInfo` in `cli_start.go`). A new password, or a new
  `--user`, signs out every paired device (`server/cli_start.go#startPlan.devicesWillSignOut`,
  `#cli.planStart`, `#cli.stopAndSave`); `--fresh` also takes back the plan limits consent
  (`server/cli_start.go#cli.stopAndSave`). See [authentication](authentication.md) and
  [device-pairing](device-pairing.md).
- **Access info.** After a start the CLI prints the local address, LAN addresses, Tailscale and
  Cloudflare URLs, the allowed hosts and Places, and a warning when auth is off or the LAN can reach
  the server (`server/cli_start.go#cli.warnExposure`, `#cli.showAccessInfo`).

### start --dry-run

`--dry-run` runs the same checks up to where the running server would stop, then prints the options
it would run with. It saves nothing, touches no service, asks nothing, and checks Tailscale without
publishing (`server/cli_start.go#cli.dryRunStart`). With `--json` it prints one object with the
port, whether it would move, web, LAN, auth, backend, Tailscale, Cloudflare, the lists,
`hasSavedConfig`, `hasService`, `devicesWillSignOut`, `availableMuxes`, `supportsTrustNetwork` and warnings, never a
password (`server/cli_start.go#dryRunResult`). `--json` without `--dry-run` is refused
(`server/cli_start.go#cli.parseOptionArgs`). `restart --dry-run` does the same for restart
(`server/cli_start.go#cli.cmdRestart`).

### Service registration per OS

The supervisors are tried in this order, and the first available one is used; the Windows Startup
folder is never "available" and is chosen only when creating the Scheduled Task fails
(`server/cli_service.go#cli.supervisors`, `#cli.preferredSupervisor`;
`server/cli_service_schtasks.go#startupSupervisor.Available`;
`server/cli_start.go#cli.registerService`):

| OS      | Supervisor                                            | Restart after a crash                                                                                | Starts at                                                          |
| ------- | ----------------------------------------------------- | ---------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------ |
| Linux   | `systemd --user` unit                                 | `Restart=on-failure` after 2 s, at most 5 in 60 s (`server/cli_service_systemd.go#systemdUnitFile`)  | Login (`default.target`)                                           |
| macOS   | launchd agent                                         | `KeepAlive` on failure, 5 s apart (`server/cli_service_launchd.go#launchdPlist`)                     | Login (`RunAtLoad`)                                                |
| Windows | Scheduled Task                                        | 3 times, 1 minute apart (`server/cli_service_schtasks.go#windowsTaskXML`)                            | Logon, no admin rights                                             |
| Windows | Startup folder (only when the task cannot be created) | None (`server/cli_service_schtasks.go#startupSupervisor`; `server/cli_start.go#cli.registerService`) | Logon                                                              |
| Any     | Detached process                                      | None (`server/cli_service.go#detachedSupervisor`)                                                    | Never; a warning says so (`server/cli_start.go#cli.reportStarted`) |

- systemd is used only when a user manager answers; WSL 2 without systemd, containers and SSH
  sessions without a user bus fall back to detached
  (`server/cli_service_systemd.go#systemdSupervisor.Available`).
- A user service stops at logout unless lingering is on; the CLI prints the `loginctl enable-linger`
  command, and warns louder with `--lan`
  (`server/cli_service_systemd.go#systemdSupervisor.lingerHint`, `#cli.lingerOff`,
  `#cli.lanLingerWarning`).
- Stopping or restarting the service keeps the tmux server and its shells alive (`KillMode=process`,
  `AbandonProcessGroup`) (`server/cli_service_systemd.go#systemdUnitFile`,
  `server/cli_service_launchd.go#launchdPlist`).
- The service runs with the PATH and a few XDG, locale and backend variables of the shell that ran
  `start`, never a `TERMOTE_*` variable (`server/cli_service.go#cli.serviceEnv`). The server reads
  only the saved config when one exists and ignores `TERMOTE_*`
  (`server/serve_config.go#cli.loadServeConfig`).
- When the saved password cannot be used (an edited hash, or one saved before hashes that no longer
  decrypts), `serve` stops with status 78, which the systemd unit does not restart
  (`RestartPreventExitStatus`); under launchd it exits 0 so `KeepAlive` leaves it down. Only
  `termote start --fresh` fixes it (`server/main.go#runServe`,
  `server/cli_service_systemd.go#systemdUnitFile`, `server/cli_service.go#exitConfigUnusable`). The
  Windows task's restart on failure has no exit-code exception
  (`server/cli_service_schtasks.go#windowsTaskXML`).
- One registration per user: `start` from another install takes it over and says so; other
  supervisors' registrations are removed (`server/cli_start.go#cli.registerService`).

### stop

Stops the registered service, waits until it is gone, and removes the Tailscale mapping. With a
service manager it says the server starts again at the next login
(`server/cli_start.go#cli.cmdStop`). Without a registered service it prints "Termote is not running"
and succeeds. It takes no argument (`server/cli_start.go#cli.cmdStop`).

### restart

Without options, it stops and starts the registered service with the saved options; it never
registers the service again, so the service keeps the PATH of the shell that ran `start`
(`server/cli_start.go#cli.cmdRestart`). Without a saved config or a service it refuses with "Termote
is not set up yet; run: termote start" (`server/cli_start.go#errNotSetUp`, `#cli.cmdRestart`). When
the registered service's binary no longer exists (a checkout or worktree whose dev shim ran `start`,
removed since), every `restart`, `--dry-run` too, refuses before it touches the service, in the same
"not set up yet" words, naming the binary: the desktop app then runs `start`, which registers the
binary on the user's PATH (`server/cli_start.go#cli.serviceExeGone`, `#cli.planStart`,
`#cli.cmdRestart`).

- **With options of start** (anything but `--web` alone), it runs start's checks and saves the
  options like `start`, then starts the service without registering it again
  (`server/cli_start.go#cli.restartWithOptions`, `#cli.cmdRestart`). The backend it already runs is
  not looked up in the caller's PATH (`server/cli_start.go#cli.planStart`).
- **With `--web` or `--web=false` alone**, it changes only the saved web mode
  (`server/cli_start.go#cli.cmdRestart`).
- **Port in use.** A plain `restart`, or `--web` alone, moves a port in use (unpinned, no tunnel or
  proxy) to a free one as `start` does, and saves the new port; a saved `--mux zellij` is refused on
  Windows (`server/cli_start.go#cli.cmdRestart`).
- **Saved password unreadable.** Restart with options refuses, since saving would drop it
  (`server/cli_start.go#cli.planStart`, `#cli.cmdRestart`).

### --web=false

This section owns `--web=false`; [network-access](network-access.md) and
[desktop-app](desktop-app.md) link here. The server opens no TCP port and serves only its local
sockets: the CLI's, the machine bridge's and the desktop app's (`server/cli_web.go#webOffLine`).
Only the CLI turns the port on again (`termote start --web`). It is refused while `--lan`,
`--tailscale`, `--cloudflare` or `--proxy-client-header` is given or saved; the message names the
flags that clear them (`server/cli_start.go#cli.validateStart`, `#webOffConflicts`,
`#cli.cmdRestart`). `container up` refuses `--web`
(`server/cli_container.go#cli.parseContainerArgs`). While web is off, `update` refuses a version
older than 2.38.0, which would open the port again (`server/cli_web.go#firstNoWebVersion`,
`#noWebDowngrade`), and a link to open is refused (`server/cli_web.go#errWebOff`). Turning it off
reminds the user to stop any tunnel pointing at the port (`server/cli_start.go#cli.reportStarted`).

### status

Asks the running server for its health, then prints version, backend, PID, host summary, bind or web
mode, auth, Tailscale, Cloudflare (with a live check of Cloudflare Access unless `--no-probe`) and
the supervisor (`cli_start.go`). It distinguishes a server with sign-in on whose local socket did
not answer (the CLI sends no password), a container running an image too old for `socket-request`, a
listener that is not Termote's, and one it could not verify (`server/cli_start.go#cli.cmdStatus`).
It exits 1 when the server is not running. `--json` prints the same report as JSON
(`server/cli_url.go#cli.printStatusJSON`).

### logs

`logs` or `logs all` prints the last 50 lines of every log, `logs server` the server's only,
`logs client` the devices' UI debug log, `logs follow` tails them until Ctrl+C, and `logs clean` empties every log file (with `--json`, a
list of files and bytes) (`server/cli.go#defaultLogLines`, `server/cli_logs.go#cli.cmdLogs`,
`#cli.cleanLogs`). `--lines` is at least 1 and `--max-bytes` at least 0; `--json` goes only with
`clean` (`server/cli_logs.go#cli.cmdLogs`). `logs api` is `logs server`, and `logs tail` and
`logs -f` are `logs follow`; a second number sets the line count (`logs server 100`)
(`server/cli_logs.go#cli.cmdLogs`). `clean` exits 1 when a log cannot be emptied
(`server/cli_logs.go#cli.cleanLogs`).

### panel

Draws the server's status, every address, and a QR code of the link to the session the Herdr popup
was opened on. Keys: `o` opens the link, `c` copies it, `s` starts a stopped server, `x` stops and
`r` restarts a running one, `q`/Esc closes. Outside a terminal it prints once and exits
(`server/cli_panel.go#cli.cmdPanel`). With web off there is no link to open or copy
(`server/cli_panel.go#cli.cmdPanel`).

### link and unlink

`link` creates `~/.local/bin/termote` as a symlink to the install (from a checkout, to the
checkout's shim) and warns when that folder is not on PATH. On Windows an install puts its own bin
folder on the user's PATH, and a checkout gets `termote.cmd` in `~/.local/bin`; a Homebrew install
needs nothing (`server/cli_link.go#cli.userBinDir`, `#cli.linkSource`, `#cli.cmdLink`,
`#cli.windowsLinkFile`, `#userPathScript`, `#cli.linkWindows`). `link` never replaces a regular file
at `~/.local/bin/termote` (`server/cli_link.go#cli.symlink`). `unlink` removes them; on Unix only a
symlink of Termote's own, to a `termote.sh` shim or an install's `current/bin/termote`
(`server/cli_link.go#cli.ownLink`, `#cli.cmdUnlink`).

### uninstall

Removes every service registration, Termote's Tailscale mapping, the command, the installed
versions, uploaded images, agents' start prompts, the orchestrator skill, Claude Code's status line
and question hook, and the plan limits consent (`server/cli_start.go#cli.cmdUninstall`). It keeps
the config (and the saved password), the logs, the Files trash, the recent groups, and the machines
list with Termote's SSH key unless `--purge`, which removes them and the container's state volume
(`server/cli_start.go#cli.cmdUninstall`). Agent worktrees are never removed, only named
(`server/cli_start.go#cli.cmdUninstall`). Run from a checkout or Homebrew while another install is
present, that install is left alone: the skill, status line, hooks and consent are not touched, only
the uploads and start prompts go, and `--purge` removes nothing
(`server/cli_start.go#cli.cmdUninstall`).

### debug profile

`termote debug profile <cpu|heap|goroutine|allocs> [--seconds <n>] [--out <file>]` asks the running
native server for one Go profile over its local socket and writes it, for `go tool pprof`
(`server/cli_debug.go#debugUsage`, `#cli.cmdDebug`). `--seconds` is 1 to 300, default 30 (for cpu)
(`server/debug_profile.go#debugProfileDefaultSeconds`, `#debugProfileMaxSeconds`,
`server/cli_debug.go#cli.cmdDebug`). The file, by default `termote-<kind>-<time>.pprof`, is created
before the request with mode 0600 and never through a file already there
(`server/cli_debug.go#cli.cmdDebug`). It is refused in container mode, which has no local socket
(`server/cli_debug.go#cli.cmdDebug`). The route `/api/mux/debug/profile` answers 404 to anything but
the local socket (`server/debug_profile.go#debugProfileRoute`, `#handleDebugProfile`).

### Interactive menu

`termote` with no command opens a numbered menu: Start (set options), Stop, Restart, Status, Update,
View logs, Clean logs, Container up, Container down, Uninstall, Exit. Outside a
terminal it prints the help and fails with "the menu needs a terminal; pass a command instead"
(`server/cli_menu.go#cli.cmdMenu`, `server/cli.go#cli.dispatch`).

## Permissions

| Role                        | May                                                                        | May not                                    |
| --------------------------- | -------------------------------------------------------------------------- | ------------------------------------------ |
| The OS user who ran `start` | Every command here                                                         | -                                          |
| A PWA user (full or view)   | Nothing here; no route starts, stops or turns web on (`server/cli_web.go`) | Change these options from the browser      |
| The desktop app             | `restart` with options, `start --dry-run --json`                           | Register the service again through restart |

## Validation and messages

| Rule                                           | Where                                         |
| ---------------------------------------------- | --------------------------------------------- |
| `--json` only with `--dry-run`                 | `server/cli_start.go#cli.parseOptionArgs`     |
| Port 1 to 65535                                | `server/cli_start.go#cli.validateStart`       |
| `--web=false` with a remote access flag        | `server/cli_start.go#cli.validateStart`       |
| Not set up (restart)                           | `server/cli_start.go#errNotSetUp`             |
| Registered binary gone (restart)               | `server/cli_start.go#cli.serviceExeGone`      |
| Update running                                 | `server/cli_update_check.go#errUpdateRunning` |
| Unknown log service                            | `server/cli_logs.go#cli.cmdLogs`              |
| Unknown profile kind, `--seconds` out of range | `server/cli_debug.go#cli.cmdDebug`            |

## Data touched

The saved config file (above), the service unit, plist or task, the PID file and the log files in the
state dir, and the paired devices store when the password changes.

## Known limits

- The detached fallback does not survive a reboot or crash.
- On Linux without lingering the server stops at logout.

## Open questions

1. `termote stop` says the server "starts again at the next login" while the systemd unit is enabled
   for `default.target`; is that the intended wording for a user with lingering on, where it starts at
   boot? Lam Ngoc Khuong.
