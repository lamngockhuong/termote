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

| Entry point                                                      | Who                         | Note                                                         |
| ---------------------------------------------------------------- | --------------------------- | ------------------------------------------------------------ |
| `termote start [options]`                                        | The machine's user          | `server/cli_start.go:767-801`                                |
| `termote stop`                                                   | Same                        | `server/cli_start.go:1434-1466`                              |
| `termote restart [options]`                                      | Same; the desktop app       | `server/cli_start.go:1476-1627`                              |
| `termote status` / `health` [`--json`] [`--no-probe`] [`--port`] | Same                        | `server/cli_start.go:1638-1728`, `server/cli_url.go:252-270` |
| `termote logs [server\|all\|follow\|clean]`                      | Same                        | `server/cli_logs.go:17-58`                                   |
| `termote panel`                                                  | The Herdr plugin's popup    | `server/cli_panel.go:14-77`                                  |
| `termote link` / `unlink`                                        | Same                        | `server/cli_link.go:24-48`, `:171-199`                       |
| `termote uninstall [--purge]`                                    | Same                        | `server/cli_start.go:1739-1812`                              |
| OS service manager                                               | Nobody (boot, login, crash) | Runs `termote serve`; see below                              |

The command names are dispatched in `server/cli.go:246-305`. `url` belongs to
[deep-links](deep-links.md), `update` to [self-update](self-update.md).

## Behaviour

### One lifecycle command at a time

`start`, `stop` and `restart` take the update lock in the install root; while an update holds it they
refuse with "an update is running; wait for it to finish, then try again"
(`server/cli_update_check.go:156`, `:164-176`; `cli_start.go:775-779`, `:1440-1444`, `:1493-1497`).
Outside an installer-made install (a checkout, Homebrew) no lock is taken, and `--dry-run` returns before
taking it (`server/cli_update_check.go:165-167`; `cli_start.go:772-775`, `:1484-1486`).

### start: saved options

A flag not given keeps its saved value; a boolean flag is turned off with `=false`; `--allow-host`,
`--allow-local-user` and `--allow-path` add to the saved lists and their `--remove-*` twins take an
entry out (`cli_start.go:138-191`). `start` takes no positional argument (`cli_start.go:111-113`).
The options are saved to `$XDG_CONFIG_HOME/termote/config` (default `~/.config/termote/config`; a
relative `XDG_CONFIG_HOME` is ignored), or `%APPDATA%\termote\config.json` on Windows
(`server/cli.go:391-398`, `:419-428`, `:430-435`). `start` and `restart` also write a `start_options`
audit line to the server log (`cli_start.go:734`, `:1603`).

Before anything stops, `start` runs every check that can fail, because the user may be connected
through the running server (`cli_start.go:491-591`): the options' values, the backend (detected when
none is saved, then checked as installed), the Places, the password, a free port and Tailscale. Only
then does it stop the running server, wait for its port, save the options and register the service
(`cli_start.go:665-744`, `:780-801`). It waits up to 15 seconds for the new server to answer and, if it
does not, fails with what the service manager reports (systemd's result and exit status; 203 names the
registered binary) and at most 15 log lines written after it started the service, never an earlier
run's (`cli_start.go:1990-2028`, `cli_service_systemd.go:201-231`).

- **Default port.** 7680, or 7690 on Windows (`server/cli.go:439-444`).
- **Port in use.** A port the user never chose with `--port` moves to a free one (the default, then
  the default plus 10000 up to 40000, then one the OS gives) and stays there; a chosen port, or any port
  while `--cloudflare` or `--proxy-client-header` is set, is refused instead
  (`server/cli_port.go:10-13`, `:46-74`; `cli_start.go:622-663`). `--port auto` lets a pinned port move
  again (`cli_port.go:114-118`, `:131-144`). A port held by another OS user, or one whose owner cannot be
  told, is refused rather than moved (`cli_port.go:76-90`; `cli_start.go:651-653`). A moved port never
  lands on the container's saved port (`cli_start.go:632-638`, `:654`).
- **Backend refusals.** `--mux zellij` is refused on native Windows, and Herdr or herdr-core with
  `--no-auth` needs `--allow-herdr-no-auth`/`--allow-hc-no-auth` (`cli_start.go:206-208`, `:262-269`);
  see [mux-backends](mux-backends.md).
- **New password.** A first start, or `--fresh`, makes one; only its argon2id hash is saved. It is
  printed once, only when stdout is a terminal and not in a Herdr plugin action; otherwise the username
  and the commands to run in the user's own terminal (`termote restart --password-stdin`, `termote url
  --open`) are printed (`showAccessInfo` in `cli_start.go`). A new password, or a new `--user`, signs out every paired
  device (`cli_start.go:472-475`, `:556`, `:740-742`); `--fresh` also takes back the plan limits consent
  (`cli_start.go:735-739`). See [authentication](authentication.md) and
  [device-pairing](device-pairing.md).
- **Access info.** After a start the CLI prints the local address, LAN addresses, Tailscale and
  Cloudflare URLs, the allowed hosts and Places, and a warning when auth is off or the LAN can reach the
  server (`cli_start.go:1814-1827`, `:1881-1921`).

### start --dry-run

`--dry-run` runs the same checks up to where the running server would stop, then prints the options it
would run with. It saves nothing, touches no service, asks nothing, and checks Tailscale without
publishing (`cli_start.go:866-927`). With `--json` it prints one object with the port, whether it would
move, web, LAN, auth, backend, Tailscale, Cloudflare, the lists, `hasSavedConfig`, `hasService`,
`devicesWillSignOut`, `availableMuxes` and warnings, never a password (`cli_start.go:833-864`).
`--json` without `--dry-run` is refused (`cli_start.go:116-118`). `restart --dry-run` does the same
for restart (`cli_start.go:1484-1486`).

### Service registration per OS

The supervisors are tried in this order, and the first available one is used; the Windows Startup folder
is never "available" and is chosen only when creating the Scheduled Task fails
(`server/cli_service.go:42-57`, `:78-86`; `cli_service_schtasks.go:294-295`; `cli_start.go:970-978`):

| OS      | Supervisor                                            | Restart after a crash                                                                     | Starts at                                         |
| ------- | ----------------------------------------------------- | ----------------------------------------------------------------------------------------- | ------------------------------------------------- |
| Linux   | `systemd --user` unit                                 | `Restart=on-failure` after 2 s, at most 5 in 60 s (`server/cli_service_systemd.go:43-58`) | Login (`default.target`)                          |
| macOS   | launchd agent                                         | `KeepAlive` on failure, 5 s apart (`server/cli_service_launchd.go:39-70`)                 | Login (`RunAtLoad`)                               |
| Windows | Scheduled Task                                        | 3 times, 1 minute apart (`server/cli_service_schtasks.go:41-80`)                          | Logon, no admin rights                            |
| Windows | Startup folder (only when the task cannot be created) | None (`cli_service_schtasks.go:287-299`; `cli_start.go:970-978`)                          | Logon                                             |
| Any     | Detached process                                      | None (`cli_service.go:174-180`)                                                           | Never; a warning says so (`cli_start.go:749-751`) |

- systemd is used only when a user manager answers; WSL 2 without systemd, containers and SSH
  sessions without a user bus fall back to detached (`cli_service_systemd.go:23-31`).
- A user service stops at logout unless lingering is on; the CLI prints the `loginctl enable-linger`
  command, and warns louder with `--lan` (`cli_service_systemd.go:93-124`).
- Stopping or restarting the service keeps the tmux server and its shells alive (`KillMode=process`,
  `AbandonProcessGroup`) (`cli_service_systemd.go:39-42`, `cli_service_launchd.go:39-41`).
- The service runs with the PATH and a few XDG, locale and backend variables of the shell that ran
  `start`, never a `TERMOTE_*` variable (`cli_service.go:88-112`). The server reads only the saved
  config when one exists and ignores `TERMOTE_*` (`server/serve_config.go:66-77`).
- When the saved password cannot be used (an edited hash, or one saved before hashes that no longer
  decrypts), `serve` stops with status 78, which the systemd unit does
  not restart (`RestartPreventExitStatus`); under launchd it exits 0 so `KeepAlive` leaves it down. Only
  `termote start --fresh` fixes it (`server/main.go:66-76`, `server/cli_service_systemd.go:50`,
  `cli_service.go:37-40`). The Windows task's restart on failure has no exit-code exception
  (`cli_service_schtasks.go:74-77`).
- One registration per user: `start` from another install takes it over and says so; other
  supervisors' registrations are removed (`cli_start.go:955-991`).

### stop

Stops the registered service, waits until it is gone, and removes the Tailscale mapping. With a
service manager it says the server starts again at the next login (`cli_start.go:1434-1466`). Without a
registered service it prints "Termote is not running" and succeeds. It takes no argument
(`cli_start.go:1435-1450`).

### restart

Without options, it stops and starts the registered service with the saved options; it never
registers the service again, so the service keeps the PATH of the shell that ran `start`
(`cli_start.go:1468-1475`). Without a saved config or a service it refuses with "Termote is not set up
yet; run: termote start" (`cli_start.go:487-489`, `:1503-1505`).
When the registered service's binary no longer exists (a checkout or worktree whose dev shim ran
`start`, removed since), every `restart`, `--dry-run` too, refuses before it touches the service, in
the same "not set up yet" words, naming the binary: the desktop app then runs `start`, which registers
the binary on the user's PATH (`cli_start.go:492-512`, `:525-527`, `:1533-1535`).

- **With options of start** (anything but `--web` alone), it runs start's checks and saves the options
  like `start`, then starts the service without registering it again (`cli_start.go:803-831`,
  `:1487-1491`). The backend it already runs is not looked up in the caller's PATH
  (`cli_start.go:521-529`).
- **With `--web` or `--web=false` alone**, it changes only the saved web mode (`cli_start.go:1492-1627`).
- **Port in use.** A plain `restart`, or `--web` alone, moves a port in use (unpinned, no tunnel or proxy)
  to a free one as `start` does, and saves the new port; a saved `--mux zellij` is refused on Windows
  (`cli_start.go:1506-1508`, `:1526-1607`).
- **Saved password unreadable.** Restart with options refuses, since saving would drop it
  (`cli_start.go:504-507`, `:1511-1514`).

### --web=false

This section owns `--web=false`; [network-access](network-access.md) and
[desktop-app](desktop-app.md) link here. The server opens no TCP port and serves only its local sockets: the CLI's, the machine bridge's and the
desktop app's (`server/cli_web.go:8-14`). Only the CLI turns the port on again (`termote start --web`).
It is refused while `--lan`, `--tailscale`, `--cloudflare` or `--proxy-client-header` is given or saved;
the message names the flags that clear them (`cli_start.go:229-256`, `:1515-1521`). `container up`
refuses `--web` (`server/cli_container.go:129-131`). While web is off, `update` refuses a version
older than 2.38.0, which would open the port again (`cli_web.go:20-23`, `:49-56`), and a link to open
is refused (`cli_web.go:16-18`). Turning it off reminds the user to stop any tunnel pointing at the
port (`cli_start.go:754-756`).

### status

Asks the running server for its health, then prints version, backend, PID, host summary, bind or web
mode, auth, Tailscale, Cloudflare (with a live check of Cloudflare Access unless `--no-probe`) and the
supervisor (`cli_start.go`). It distinguishes a server with sign-in on whose local socket did not answer
(the CLI sends no password), a container running an image too old for `socket-request`, a
listener that is not Termote's, and one it could not verify (`cli_start.go:1667-1679`). It exits 1
when the server is not running. `--json` prints the same report as JSON (`server/cli_url.go:252-270`).

### logs

`logs` or `logs all` prints the last 50 lines of every log, `logs server` the server's only, `logs
follow` tails them until Ctrl+C, and `logs clean` empties every log file (with `--json`, a list of files
and bytes) (`server/cli.go:24`, `server/cli_logs.go:17-58`, `:163-199`). `--lines` is at least 1 and
`--max-bytes` at least 0; `--json` goes only with `clean` (`cli_logs.go:39-44`). `logs api` is `logs
server`, and `logs tail` and `logs -f` are `logs follow`; a second number sets the line count (`logs
server 100`) (`cli_logs.go:33-38`, `:46`, `:50`). `clean` exits 1 when a log cannot be emptied
(`cli_logs.go:195-197`).

### panel

Draws the server's status, every address, and a QR code of the link to the session the Herdr popup was
opened on. Keys: `o` opens the link, `c` copies it, `s` starts a stopped server, `x` stops and `r`
restarts a running one, `q`/Esc closes. Outside a terminal it prints once and exits
(`server/cli_panel.go:10-77`). With web off there is no link to open or copy (`cli_panel.go:45-46`).

### link and unlink

`link` creates `~/.local/bin/termote` as a symlink to the install (from a checkout, to the checkout's
shim) and warns when that folder is not on PATH. On Windows an install puts its own bin folder on the
user's PATH, and a checkout gets `termote.cmd` in `~/.local/bin`; a Homebrew install needs nothing
(`server/cli_link.go:10-48`, `:98-148`). `link` never replaces a regular file at `~/.local/bin/termote`
(`cli_link.go:53-57`). `unlink` removes them; on Unix only a symlink of Termote's own, to a `termote.sh`
shim or an install's `current/bin/termote` (`cli_link.go:148-158`, `:171-199`).

### uninstall

Removes every service registration, Termote's Tailscale mapping, the command, the installed versions,
uploaded images, agents' start prompts, the orchestrator skill, Claude Code's status line and question
hook, and the plan limits consent (`cli_start.go:1730-1786`). It keeps the config (and the saved
password), the logs, the Files trash, the recent groups, and the machines list with Termote's SSH key
unless `--purge`, which removes them and the container's state volume (`cli_start.go:1777-1783`,
`:1796-1810`). Agent worktrees are never removed, only named (`cli_start.go:1793-1795`). Run from a
checkout or Homebrew while another install is present, that install is left alone: the skill, status
line, hooks and consent are not touched, only the uploads and start prompts go, and `--purge` removes
nothing (`cli_start.go:1762-1788`).

### debug profile

`termote debug profile <cpu|heap|goroutine|allocs> [--seconds <n>] [--out <file>]` asks the running native
server for one Go profile over its local socket and writes it, for `go tool pprof`
(`server/cli_debug.go:15-20`). `--seconds` is 1 to 300, default 30 (for cpu) (`server/debug_profile.go:29-30`,
`cli_debug.go:39-41`). The file, by default `termote-<kind>-<time>.pprof`, is created before the request
with mode 0600 and never through a file already there (`cli_debug.go:42-56`). It is refused in container
mode, which has no local socket (`cli_debug.go:45-48`). The route `/api/mux/debug/profile` answers 404 to
anything but the local socket (`server/debug_profile.go:24-25`, `:43-47`).

### Interactive menu

`termote` with no command opens a numbered menu: Start (set options), Stop, Restart, Status, Update, View
logs, Clean logs, Show password, Container up, Container down, Uninstall, Exit. Outside a terminal it
prints the help and fails with "the menu needs a terminal; pass a command instead"
(`server/cli_menu.go:11-40`, `server/cli.go:299`).

## Permissions

| Role                        | May                                                                       | May not                                    |
| --------------------------- | ------------------------------------------------------------------------- | ------------------------------------------ |
| The OS user who ran `start` | Every command here                                                        | -                                          |
| A PWA user (full or view)   | Nothing here; no route starts, stops or turns web on (`cli_web.go:10-11`) | Change these options from the browser      |
| The desktop app             | `restart` with options, `start --dry-run --json`                          | Register the service again through restart |

## Validation and messages

| Rule                                           | Where                     |
| ---------------------------------------------- | ------------------------- |
| `--json` only with `--dry-run`                 | `cli_start.go:116-118`    |
| Port 1 to 65535                                | `cli_start.go:200-202`    |
| `--web=false` with a remote access flag        | `cli_start.go:229-231`    |
| Not set up (restart)                           | `cli_start.go:487-489`    |
| Registered binary gone (restart)               | `cli_start.go:492-512`    |
| Update running                                 | `cli_update_check.go:156` |
| Unknown log service                            | `cli_logs.go:57`          |
| Unknown profile kind, `--seconds` out of range | `cli_debug.go:34-41`      |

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
