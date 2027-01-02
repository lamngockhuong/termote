---
title: "Desktop app"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2027-01-02
---

# Desktop app

The desktop app (in `desktop/`, built with Wails v3) is a window onto a Termote server that needs no web
port. For example, with the server started as `termote start --web=false`, the app runs `termote
desktop-link` on the same computer, talks HTTP to the server over that process's stdin and stdout, pairs
itself once as a full device by running `termote pair --json`, and shows the PWA's desktop build in a
system webview, with native notifications, a waiting-agents count on its icon and a tray icon (on
macOS, a status icon in the menu bar). On Windows it can also reach a Termote inside a WSL distro.
Everything it changes on the server, it changes by running the server's own CLI.

## Where it is reached

| Entry point                                                              | Who                    | Note                                                                                                                                                                                                                                                 |
| ------------------------------------------------------------------------ | ---------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| The app's main window                                                    | The computer's user    | The PWA's desktop build, served from the app (`desktop/internal/core/proxy.go`)                                                                                                                                                                      |
| Tray icon (Windows, Linux with a tray host), Dock (macOS)                | The computer's user    | Opens the window again (`desktop/main.go#desktop.run`, `desktop/README.md#termote-desktop-app`)                                                                                                                                                      |
| Status icon in the menu bar (macOS)                                      | The computer's user    | Its menu opens the window again, among the tray menu's items (`desktop/status_icon.go#desktop.addStatusIcon`)                                                                                                                                        |
| Native notifications                                                     | The computer's user    | Agents waiting or done (`desktop/main.go#desktop.startNotifications`)                                                                                                                                                                                |
| `termote desktop-link`                                                   | The app, never by hand | One long-lived process per target (`server/cli_desktop_link.go#cli.cmdDesktopLink`)                                                                                                                                                                  |
| The server's desktop socket                                              | `desktop-link` only    | `<stateDir>/run/<port>.desktop.sock`, a named pipe on Windows (`server/desktop_socket.go`)                                                                                                                                                           |
| Settings > Termote on this computer, Machines, Logs, Skills, Desktop app | The app's user         | Shown only in the desktop build (`docs/key-files.md#key-files`; `pwa/src/components/logs-section.tsx#LogsSection`, `pwa/src/components/skills-section.tsx#SkillsSection`, `pwa/src/components/agent-start-flags-section.tsx#AgentStartFlagsSection`) |

## Behaviour

### Reaching the server: `desktop-link`

- The app starts `termote desktop-link` natively, or through `wsl.exe` for a WSL target, and keeps
  one process for every connection (`desktop/internal/core/transport.go`,
  `server/cli_desktop_link.go#cli.cmdDesktopLink`).
- `desktop-link` needs a native server here: with no saved config it fails with "no native Termote
  here: run 'termote start' on this machine first"; with none running, "the Termote server is not
  running here" (`server/cli_desktop_link.go#cli.cmdDesktopLink`).
- It then writes the greeting `TERMOTE-DESKTOP 1 <version>` and carries a yamux session; each stream
  the app opens is one connection to the desktop socket
  (`server/cli_desktop_link.go#cli.cmdDesktopLink`, `server/desktop_socket.go#desktopGreeting`). The
  app treats a missing greeting as "termote desktop-link did not start"
  (`desktop/internal/core/transport.go#Link.spawn`).
- A Termote older than 2.38.0 has no `desktop-link`; the app names it too old and offers to update
  it (`desktop/internal/core/transport.go#linkFirstVersion`,
  `desktop/README.md#termote-desktop-app`).
- **The socket signs nobody in.** A request arriving on it signs in exactly as one over TCP does (a
  password session, a paired device, or nothing with `--no-auth`), never as the CLI and never as
  another Termote (`server/desktop_socket.go`). Its Host is `termote.desktop`, accepted on that
  socket only (`server/desktop_socket.go#desktopSocketHost`,
  `server/guard.go#hostAllowlist.allows`). All its sign-in attempts count as one client for the rate
  limit (`server/serve.go#rateKey`).
- The terminal goes over Wails Streams, not a WebSocket
  (`desktop/internal/core/proxy.go#Proxy.serveAPI`).

### Signing in: automatic pairing

- On a target's first run the app runs
  `termote pair --json --role=full --name=<name> --expires=never` and redeems the code through the
  server's `/pair`, like a typed code. The code stays in the app's memory: never logged, put in an
  argv, sent to the webview or written to disk (`desktop/internal/core/autopair.go#pairArgsFor`,
  `#autoPair`).
- The name is "Desktop (<computer>)" from the host name, or plain "Desktop" when the CLI refuses it
  (`desktop/internal/core/device_name.go#appDeviceName`,
  `desktop/internal/core/autopair.go#runPairNamed`).
- Per target, at most one code is minted every 30 seconds and 3 per launch (past them `auto_limit`;
  a user's press of "Pair automatically" resets the count once), and attempts start at least 2
  seconds apart (`auto_wait`); a full device list maps to `auto_too_many_devices`
  (`desktop/internal/core/autopair.go#autoPairTimeout`, `#AutoPairer.Pair`, `#autoPair`).
- After Log out, a revoke, a new password or an upgrade that saved the password as a hash (which
  signs every paired device out once), the app does not pair again on its own: its sign-in page
  offers "Pair automatically", with the manual form behind it (`desktop/internal/core/autopair.go`,
  `desktop/README.md#termote-desktop-app`). The one exception: when a start-option change made in
  the app signed every device out, the app pairs again by itself, as a press would, trying up to 5
  times while the server comes back (`desktop/internal/core/autopair.go#pairAgainTries`,
  `#pairAgainGap`, `#PairAgain`, `desktop/server.go#desktop.pairAgain`). The app never revokes a
  device itself (`desktop/internal/core/autopair.go`).
- The header menu has no Log out in the desktop app; sign-out is in Settings > Devices & sign-in
  (`pwa/src/App.tsx#App`). Pairing rules are in [device-pairing.md](device-pairing.md).

### Pairing a phone

- Settings > Devices > Pair a device runs `pair --json --role=<r> --name=<n> --expires=<e>` after a
  native dialog naming the access and its duration, at most 5 codes per 10 minutes per target
  (`desktop/internal/core/phone.go#phoneMintWindow`).
- It needs the app's own session to be a full device or the password, and the code goes only to the page
  that asked, never to a log, an argv or a file (`desktop/internal/core/phone.go`).
- There is no password to show: Termote keeps only its hash. The server options set a new one with
  `--fresh --password-stdin` (see Changing the server).

### Changing the server: `restart`, `start`, `stop`

- **Web access** (menu): `termote restart --web` or `--web=false`. `restart` is used, not `start`,
  so the registered service keeps the user's PATH (`desktop/internal/core/webtoggle.go`). LAN, Tailscale,
  Cloudflare or a proxy header, with which the CLI refuses `--web=false`, are turned off with it after a
  dialog that lists them (`desktop/internal/core/webtoggle.go#WebOffChange`,
  `desktop/main.go#desktop.webOffWithAccess`). While the port is on,
  **Open in Browser** opens `urls.local` of `status --json` with the system browser, and **Copy
  &lt;address&gt;** copies the address another device most likely reaches (`urls.primary`, the one
  `termote url` prints; from a Termote that does not say, Tailscale, Cloudflare, the first LAN address, else local),
  naming it in the item's label (`WebLinks` in `desktop/internal/core/webtoggle.go`). With `--lan`, it follows the computer to another network, usually within
  half a minute: the server compares its addresses each time it reads its networks, every 15 seconds
  (`server/lan_network_monitor.go#lanMonitor.checkAddresses`), and the app reads them once when told of a change
  (`desktop/web_address.go#desktop.webAddressesChanged`). The page gets that address too, and its **Copy link** (More
  menu) joins it with the pane on screen (`desktop/main.go#webAddressScript`, see
  [deep-links.md](deep-links.md)).
- **Remote access remembered:** per target, the app's `settings.json` keeps what was on when web access went off,
  and apart from it the last name Tailscale, Cloudflare and the proxy header each ran with
  (`desktop/internal/core/remote_access.go#RemoteMemory`). Both come from the CLI's answer once a change the app
  applied succeeded (`desktop/internal/core/remote_access.go#SettingsStore.KeepRemoteAccess`). What was on is
  dropped once the app turned web access on, and replaced each time it turns it off; the names stay.
- **Web access on from the menu, as before:** with something on when web access went off, a dialog lists it and
  offers **This computer only**, **As before** and **Cancel** (the default); else the question is the plain one
  (`desktop/web_restore.go#desktop.askWebRestore`). A name whose option was off by then is not in it. As before is
  checked with a dry run first and never trusts the network the computer is on; for Cloudflare or a proxy header
  the dialog reminds the user to start their tunnel or proxy
  (`desktop/internal/core/remote_access.go#WebRestoreText`). When the CLI refuses it, the app shows why and offers
  this computer only (`desktop/web_restore.go#desktop.webOnRemembered`).
- **Remote access in Settings:** Tailscale, Cloudflare and the client address header each have a switch beside their
  name. Off, the name is only shown, the last one used, and never sent; on without a valid name, the row says so and
  Apply is blocked (`pwa/src/components/start-options-section.tsx#nameProblem`). Turning web access off turns them
  and the LAN off in the same draft, and turning it on again in that draft brings them back
  (`pwa/src/components/start-options-section.tsx#withWeb`); after an applied web off they stay off until the user
  turns one on. The app asks only the usual question, about exactly what the switches say.
- **Start, Stop, Restart** (offline page, Settings): stop and restart after a native dialog; start
  runs `restart` when a service is registered, else `start` with the saved options, else
  `start --web=false [--mux=<chosen>]`
  (`desktop/internal/core/server_control.go#ServerControl.start`).
- Server options change through `restart <flags>` when a service is registered (it keeps the
  service's PATH), else `start <flags>` with the PATH read from the user's shell, after a
  `--dry-run --json` check and a native dialog (`desktop/internal/core/start_options.go#command`).
- One kind of operation holds a target at a time: web access, update, server actions, install,
  options, machines, logs, skills. A second kind is refused with `busy`; holds of the same kind may
  overlap (`desktop/internal/core/opgate.go#OpWeb`).
- Every command and flag the app may run is listed in `desktop/internal/core/cli_contract.txt`; a
  server test checks each against `termote help` (`desktop/internal/core/cli_contract.txt`).

### What the app shows

- **The page and its guard:** the webview loads the PWA from the app. `/api/*` requests are
  forwarded to the server only with the per-launch token the app put into the page, compared in
  constant time and stripped, and only from the app's own origin; the app's own event feed
  `/api/mux/desktop*` is refused to the page (`desktop/internal/core/proxy.go#Proxy.tokenOK`,
  `#Proxy.serveAPI`, `pwa/src/utils/desktop-net.ts`).
- **Startup screen:** when the target cannot be reached, the page has a row for WSL, the server and the terminal
  backend, and one main button (`desktop/internal/core/backends.go#offlineOffers`): Install Termote, which brings
  herdr-core (Herdr on Windows on ARM) when no backend is there; Install and start, when only the backend is missing;
  Start, when both are there. The other backends are links below it, or their command to copy. Each asks in a native dialog
  first. A failed install or start shows what was said, a retry and the same choices
  (`#Proxy.offlineChoices`). A target that was started before, or whose Termote cannot list its backends,
  has Start alone (`#ServerControl.Backends`). A container's server, or one the user runs by hand, that answers
  `termote status` on a machine where Termote was never started does not count as running there
  (`desktop/internal/core/webtoggle.go#ServerStatus.nativeAnswers`). The words of the CLI that tell these states are in
  `desktop/internal/core/cli_messages.txt`; a test on each side checks them.
- **Backend:** Settings > Termote on this computer has a card to move to herdr-core or Herdr, to finish a move that was cut
  short, and to go back ([mux-backends.md](mux-backends.md)). The app runs the target's own `termote backend switch`
  after a native dialog that says what moves, with a button of its own to take the idle agents along; a Termote without that command gets no card
  (`desktop/internal/core/backend_switch.go#ServerControl.BackendOffer`, `desktop/server.go#desktop.switchBackend`).
- **Own pages:** offline (target unreachable, with Start and Install), crashed, app-old (server API
  newer than the app's page), update progress, server action progress, install progress
  (`desktop/internal/core/proxy.go#Proxy.Middleware`).
- **Notifications and badge:** native notifications for waiting and finished agents, answerable from
  the notification on some platforms, and the waiting count on the icon
  (`desktop/main.go#desktop.run`, `#desktop.startNotifications`; details per platform in
  `desktop/README.md#termote-desktop-app`).
- **Status icon (macOS):** an icon at the right of the menu bar whose click opens the tray menu's items, kept the
  same as the menu bar's Termote menu, with the tray icon's tooltip; the menu bar and the Dock icon stay as they
  are, and closing the window does not depend on it (`desktop/status_icon.go#desktop.addStatusIcon`,
  `desktop/main.go#desktop.menus`).
- **Menu bar (macOS):** its Edit and Window menus and the items of the app's own menu speak the app's language
  too, each item with the action and shortcut macOS gives it (`desktop/mac_menus.go#desktop.nameMacMenus`,
  `#fixMacRoles`). What macOS adds to them itself (Services, AutoFill, dictation, emoji) is in the system's words,
  and stays when the menu changes (`desktop/mac_menus_darwin.go#showMenuBar`).
- **Closing the window** hides it and the app keeps running, unless Settings > Desktop app turns
  that off; on Linux without a tray host closing always quits, since nothing could show it again
  (`desktop/windows.go#desktop.windowClosing`, `desktop/README.md#termote-desktop-app`).
- **Unsaved changes:** quitting, closing a window for good, Reload, switching to another target or restarting for an update asks first, in a native
  dialog, while a window edits a file whose changes the device does not keep (sensitive, or too large)
  (`desktop/unsaved.go#desktop.holdQuit`, `#desktop.allowRestart`, `pwa/src/utils/desktop-unsaved.ts#reportUnsaved`).
  A target that cannot be reached does not replace a page with such changes: the offline page waits until they
  are saved or discarded (`desktop/unsaved.go#windowSet.leaveUnreached`).
- **Updates:** Settings > About learns of a newer Termote from the target's
  `termote update --check --json`, never from GitHub; the app runs `termote update` itself after a
  native dialog, and updates its own binary separately (`desktop/internal/core/release.go`,
  `desktop/internal/core/updater.go#Updater.run`, `desktop/README.md#termote-desktop-app`). While the
  server's archive downloads, the bar and `/desktop/update` show its percentage; the checks, the install and
  the restart, a Homebrew install, an unknown size and a Termote too old to tell its progress show the
  pulsing bar alone (`desktop/internal/core/update_progress.go#askProgress`, `#parseUpdateProgress`,
  `pwa/src/components/update-progress-bar.tsx#percentOf`). See
  [self-update.md](self-update.md).
- **Machines:** added and removed through the CLI's consent flags; see [machines.md](machines.md)
  (`desktop/internal/core/cli_contract.txt`).

### Platform features

- **Keep awake:** while at least one agent of the target's own server works, the app holds the OS's
  "no idle sleep" (the display may still turn off, a closed lid still sleeps). It reads only the
  agents' statuses from the snapshot every 15 s and at once when an agent stops; two choices in the
  menu and Settings change it (`desktop/internal/core/awake.go#awakeInterval`,
  `desktop/awake.go#desktop.startAwake`, `#desktop.watchPower`, `#desktop.awakeChosen`). Once no agent
  works, the app asks that server whether work is about to go on by itself (`GET /api/mux/pending-work`,
  `server/pending_work.go#agentAPI.pendingWork`): the next job Automation would start or a start under way
  (`job`), a job's check that runs or a turn still to be judged (`check`), a wakeup a Claude Code session
  set itself (`wakeup`), or a background command of one (`background`). While there is any, it holds on,
  under its own bounds: 60 minutes after the last agent worked, 65 when a wakeup is due by then
  (`desktop/internal/core/awake_pending.go#awakeSpan`). The minutes start again when an agent works. With no agent seen
  working since the app started, only a job holds. Work that waits for the user (an open question, a dialog,
  a run not approved) does not count, and an older server, which has no such route, holds nothing. When the server
  gives no answer (a slow one, a failure) a hold there is stays for that ask, within the same bounds; the second in a
  row lets go, and none starts a hold (`#awakeSpan.ask`). A job held
  back by the gate (CPU, memory, plan limits) still counts, so a plan limit that lasts longer than the 60
  minutes lets the computer sleep.
- **Global shortcuts:** two fixed actions on keys the user picks in Settings > Desktop app: show or
  hide the main window, and bring it forward to open the next waiting agent. A key another app holds
  gets a notice (`desktop/shortcuts.go#nextWaitingEvent`, `#desktop.newShortcuts`,
  `#desktop.startShortcuts`).
- **Autostart:** off until turned on in Settings > Desktop app. It writes one registration of a
  fixed name in the user's own profile (Windows `HKCU\...\Run` value, Linux `~/.config/autostart`,
  macOS a LaunchAgent, the Microsoft Store copy its StartupTask), whose command is the app's own
  path and a fixed flag; the state is read from the OS each time
  (`desktop/internal/core/autostart.go`).
- **More windows:** Go opens extra windows on a link of the app when the page asks
  (`POST /desktop/window`); the webview never opens one itself (`desktop/windows.go#newWindow`,
  `#desktop.openWindow`).
- **Interface size:** one zoom level for every window, kept in the app's settings and changed by
  keys, the View menu or Settings > Desktop app; full screen is per window and not kept
  (`desktop/zoom.go`).
- **`termote://` links:** a link reaches the app from its command line, from another launch, or from
  macOS's Apple event; it waits at most a short hold until a target is open, opens only over the
  app's own start page, and a link to another target asks first (`desktop/deep_link.go#linkHold`).
- **Single instance:** a second launch hands over to the running copy (showing its window, or
  passing its link); a launch at login ends quietly when a copy runs; a copy that does not answer is
  reported (`desktop/instance.go#claimPrimary`).
- **Logs:** Settings > Termote on this computer > Logs reads the end of the server logs with the
  target's CLI; they can be followed, saved with the system dialog, or emptied after a native dialog
  (`pwa/src/components/logs-section.tsx#LogsSection`).
- **The app's own log:** Settings > Desktop app > Desktop app log shows `desktop.log` from the app's
  config dir, read by the app itself, not through the server; it can be followed, saved, or its
  folder opened. The offline page has no Settings: its Show the app's log link shows the log as a
  page of its own (`desktop/internal/core/app_log_page.go`), and the menu's Open Logs Folder opens
  the folder. The log keeps no password, token, URL, home path, window title or target name
  (`desktop/internal/core/app_log.go`, `pwa/src/components/desktop-app-log.tsx#DesktopAppLog`).
- **Debug mode:** a switch in Settings > Desktop app (off by default, off again by itself after 24 hours), or
  `TERMOTE_DESKTOP_DEBUG=1` or `--debug` for one run, adds a trace of the tray's click, the menu's rebuilds and
  the windows' state to the app's log: ids, kinds and durations, never a title or text
  (`desktop/internal/core/debug.go`, `desktop/debug.go`). On Windows the Wails fork logs why the tray menu did
  not open at Warn, always, and the right click's path at Debug, every message starting with `tray`
  (`desktop/wails_tray_log_test.go`).
- **Goroutine dump and watchdog:** `termote-desktop --dump` (it prints the file's path) or Write a goroutine dump
  in Settings > Desktop app makes the running copy write every goroutine's stack into its logs folder, answered
  even while its main thread hangs; when the main thread does not answer for 10 s the app logs it and writes
  one dump, then logs when it answers again. The 5 newest dumps are kept
  (`desktop/internal/core/dump.go`, `desktop/internal/core/watchdog.go`, `desktop/dump.go`).
- **Agent start flags:** Settings > Starting agents keeps extra flags each agent starts with, saved
  on the target's server, which takes the change only over its desktop socket
  (`pwa/src/components/agent-start-flags-section.tsx#AgentStartFlagsSection`).
- **Skills:** Settings > Skills installs or removes the orchestrator skill for Claude Code and Codex
  on the target with its CLI (`pwa/src/components/skills-section.tsx#SkillsSection`).

## States

```mermaid
stateDiagram-v2
    [*] --> Linking: app starts, target chosen
    Linking --> Offline: no greeting / server not running, no unsaved changes
    Offline --> Linking: Start, Install, or server comes up
    Linking --> SignedOut: 401
    SignedOut --> SignedIn: first run auto-pair, or Pair automatically / manual form
    SignedIn --> SignedOut: Log out, revoke, new password
    Linking --> TooOld: Termote before 2.38.0
```

## Permissions

| Role                                   | May                                                              | May not                                                                                       |
| -------------------------------------- | ---------------------------------------------------------------- | --------------------------------------------------------------------------------------------- |
| The app (a full paired device)         | Every PWA action; pair a phone; show the password after a dialog | Sign in by the socket alone (`server/desktop_socket.go`)                                      |
| Another local process of the same user | Open the desktop socket                                          | Gain any sign-in from it (`server/desktop_socket.go`)                                         |
| The webview page                       | `/api/*` with the launch token; the app's `/desktop/*` routes    | Read the app's event feed; open a WebSocket (`desktop/internal/core/proxy.go#Proxy.serveAPI`) |

## Validation and messages

N/A as identifiers: the app's messages are its own strings in
`desktop/internal/core/texts/`, a file per language, in English and Vietnamese
(`desktop/internal/core/texts.go#loadTexts`). A text another language lacks shows in English
(`desktop/internal/core/texts.go#lookupText`), so no title or button is ever empty.

What the system shows of the app follows the system's language, not the page's: the macOS Save dialog and
the menu items macOS adds (`desktop/build/darwin/Info.plist`), the Windows setup
(`desktop/build/windows/installer.nsi`) and the comments of the Linux entries, the ones the app writes included
(`desktop/internal/core/autostart.go#desktopComments`). Each has every language the app offers.

## Data touched

- The app's config dir: the chosen target and each target's cookies, kept apart
  (`desktop/internal/core/targets.go`).
- On the server: one paired device per app and target (see [device-pairing.md](device-pairing.md)).

## Known limits

- Only a native server can be reached; `desktop-link` needs a saved config
  (`server/cli_desktop_link.go#cli.cmdDesktopLink`).
- A WSL target in NAT mode has no address a phone reaches (`desktop/internal/core/phone.go`).
- The app's self-update swap and the per-platform notification details are described in
  `desktop/README.md`, not here.
- `CLAUDE.md` says the desktop app "changes options only through" `restart`; it also runs `start`
  whenever no service is registered (`desktop/internal/core/start_options.go#command`,
  `desktop/internal/core/server_control.go`).

## Open questions

- Should the platform features above (keep awake, shortcuts, autostart, windows, links) each get a spec of
  their own, or stay a section here? Who answers: Lam Ngoc Khuong.
