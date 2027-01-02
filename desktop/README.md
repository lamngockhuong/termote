# Termote desktop app

A window onto a Termote server that needs no web port: the app reaches the server through
`termote desktop-link` (the server's desktop socket, over the CLI's stdio), shows the PWA's desktop build
in a system webview (Wails v3), and shows native notifications and the count of agents waiting on its icon
(the dock on macOS, the taskbar button on Windows, the launcher on Linux docks that read a Unity
LauncherEntry, such as KDE Plasma's and Ubuntu's). Its dialogs, menu and own pages (offline, install, update) follow the language chosen in the page. On Windows it can also reach a Termote
inside a WSL distro.

Closing the main window keeps the app running in the background, so its notifications and the count go on:
the window hides, and the tray icon (Windows, and Linux with a tray host) or the Dock icon (macOS) opens it
again, as do Open Termote in the menu of the tray icon or of macOS's status icon and a click on a notification.
Quit Termote in that menu,
Quit and Cmd+Q on macOS, or `Ctrl+Shift+Q` in a window quits for good. The first time the window hides, a
notification says so once. Settings > Desktop app turns this off (closing the window then quits, as before);
on Linux without a tray host nothing could show the window again, so closing it always quits there
(`internal/core/app_settings.go`, `windowClosing` in `windows.go`).

On macOS a status icon at the right of the system's menu bar is the counterpart of the Windows tray icon: a click
opens a menu with the same items (Open Termote, the waiting agents, the target, web access, the version, keeping
the computer awake, Reload, the logs, Quit), and its tooltip shows the same line. It comes beside the app's menu
bar and the Dock icon and replaces neither, so `trayMode` stays off there: closing the window, the global shortcut
and the View menu do not depend on it. A Wails item has one native item, so this menu has items of its own
(`desktop.status`); whatever changes an item goes through `menus` or `eachMenu`, which reach both. Wails sets no
tooltip on macOS, so the app sets it on the icon's button itself. The image is a template one (black and an alpha,
from `assets/branding/termote/icons/menu-bar-icon.svg` through `make brand-assets`), which macOS colours for a light
or dark menu bar (`status_icon.go`, `status_icon_darwin.go`).

A notification of an agent waiting on a dialog can be answered from the notification itself. It shows the
dialog's title and its command or file (cut at 240 characters), or a question and its options numbered, with up
to three buttons: Allow once and Deny for a permission dialog (Allow once only when the whole command shows,
never an option that allows more), 1, 2, 3 for a question of one to three options ("Chat about this" and the
"Type something" option are never buttons; the body says to open the pane to type another answer). A question
with more options, a wizard of several questions, a form, a multiple choice, a trust dialog or a workspace hidden
on this device has no buttons: a click on the notification opens the pane, as before. Before it sends anything,
the app reads the dialog again: when it changed, was answered elsewhere, the agent moved to another session, the
pane had a new event, the screen is locked or the notification is older than 10 minutes, nothing is sent and a
notification says why. The dialog's text stays in the system's notification history after the answer
(`internal/core/notify_answer.go`).

|         | Buttons                                                                                          | Taken away once answered                                                   |
| ------- | ------------------------------------------------------------------------------------------------ | -------------------------------------------------------------------------- |
| macOS   | Yes; each needs the Mac unlocked, the lock screen shows "Agent needs you" instead of the command | Yes                                                                        |
| Windows | Yes                                                                                              | No: Windows keeps the toast in Action Center, its buttons no longer answer |
| Linux   | With a notification daemon that shows actions (GNOME, KDE, dunst...), else none                  | Yes                                                                        |

| Agent       | Buttons                                              |
| ----------- | ---------------------------------------------------- |
| Claude Code | Every backend                                        |
| OpenCode    | Deny only (its card may not hold the whole command)  |
| Codex       | Where the server can answer its dialog (not on tmux) |

A notification of an agent that finished its turn (Claude Code, Codex, OpenCode) takes the next message. On
macOS and Windows it has a reply field: what you type goes to the session the agent just finished, or into its
queue while it works. It is not sent when the agent's input box holds a draft (the draft stays), when the agent
moved to another session, when it starts with "!", when the screen is locked or when the notification is older
than 30 minutes; a notification says why, and the message is kept: open the pane's Chat (from that notification
or any other way) and it waits after your draft in the composer, not sent. A kept message lives in the app's
memory only, for 30 minutes: quitting or updating the app drops it. On Linux, whose notifications have no reply
field, the notification has a Reply button that opens the pane's Chat with the cursor in the composer
(`internal/core/notify_reply.go`, `internal/core/held_reply.go`).

|         | Done notification                                                          |
| ------- | -------------------------------------------------------------------------- |
| macOS   | Reply field; sending needs the Mac unlocked                                |
| Windows | Reply field                                                                |
| Linux   | Reply button that opens the pane's Chat (with a daemon that shows actions) |

While at least one agent of the target's server works (this computer's, or the WSL distro's; never an agent
on a machine reached over SSH), the app keeps the computer from going to sleep on its own, plugged in by
default and on battery too once chosen: the display can still turn off, and closing a laptop still puts it to
sleep. Go reads the target's `snapshot?peek=1` itself every 15 s, and at once when an agent stops, the event
feed connects again, the target, a choice or the power source changes; an agent in a workspace hidden on this
device counts too. When no agent works it asks the server whether work is about to go on by itself (the next
approved job, a job's check, a wakeup or a background command of a Claude Code session) and holds on while it is, at most 60
minutes after the last agent worked (65 for a wakeup due by then; `internal/core/awake_pending.go`). One ask the server does not answer (too slow, a failure) keeps the
hold, the second in a row lets go. It lets go as soon as neither is
there, the choice is off, the computer runs on battery
(unless chosen), the server cannot be read, the target changes or the app quits. The hold is the OS's own,
with no process to clean up, under the fixed reason `Termote: coding agents are working`: an IOKit
`PreventUserIdleSystemSleep` assertion on macOS (`pmset -g assertions`), a `PowerRequestSystemRequired` power
request on Windows (`powercfg /requests`, as administrator), and on Linux the desktop portal's Inhibit with
its suspend flag, or where no portal answers logind's `idle` inhibitor (`systemd-inhibit --list`). WSLg has
neither, so it says "not available" there. GNOME before the Inhibit portal may still suspend through
gnome-settings-daemon with only logind's `idle` inhibitor: a known limit. Settings > Desktop app and the
Termote menu (Keep Computer Awake While Agents Work, Also on Battery, and a line with the count while it holds)
turn it on and off; the tooltip of the tray icon, or of macOS's status icon, shows the same line (`internal/core/awake*.go`, `awake.go`).
`desktop.log` gets one line each time it starts holding (`awake: holding (2 working, on battery false)`, or
`(pending job, on battery false)` for work about to go on) and
each time it lets go, with why (`awake: let go (noAgents)`; `limit` for the 60 minutes, `unanswered`, `battery`, `off`, `unreachable`, `quit`, ...), or
`awake: release (<why>): <error>` when the OS refused the release, so whether the app kept the computer awake at
a given time can be read afterwards.

Two global shortcuts work while another app is in front or the window is hidden: Show or hide Termote, and
Next waiting agent (the main window comes forward and the page opens the next pane whose agent is blocked or
done after the one on screen, in the sidebar's order, never in a hidden workspace nor on a machine). Neither has
a key until one is chosen in Settings > Desktop app, so nothing is registered with the OS before that. A key
needs a modifier besides Shift and cannot be one of the app's own keys (Reload, Quit, the interface size). When another app or the system
already holds it, the old key stays and Settings says why; a kept key refused at start gets a notice each run.
Windows uses `RegisterHotKey`, macOS `RegisterEventHotKey` (no Accessibility permission), Linux X11 `XGrabKey`;
under Wayland only the desktop portal's GlobalShortcuts, where the desktop decides the final key (confirm or
change it in its keyboard settings), and where there is no such portal (GNOME before 48, WSLg) Settings says
it is not available. Hiding the window with the shortcut hides the app on macOS and minimises it on Linux
without a tray icon (`internal/core/global_shortcuts.go`, `shortcuts.go`, `toggleMain` in `windows.go`).

The Termote menu lists the agents waiting on the target's own server (never a machine's): blocked ones first,
then those that finished their turn, in the sidebar's order, at most 10 by name. In the menu of the tray icon, or of
macOS's status icon, they sit right under Open Termote; in a menu bar (macOS, Linux without a tray host) they are
the Waiting Agents submenu. A row
opens its pane in the main window, as a notification's click does, even while the window is hidden in the tray.
Rows are named as notifications are (`<agent> · <workspace> / <tab>`, then the status), never with the agent's
question; an agent in a workspace hidden on this device has no row, only a count, and until the page told which
workspaces are hidden (after each load, change of target or reconnect) the menu only counts. Go reads the
target's snapshot every 15 s and at once after the target's `blocked`/`done` events, through the same read as
keeping the computer awake, so both make one request when they read together. The icon's tooltip adds the
count. This count can differ from the icon's badge, which counts the server the page shows (maybe a machine) and
follows its own setting (`internal/core/waiting.go`, `waiting.go`).

Ctrl `+`, Ctrl `−` and Ctrl `0` (Cmd on macOS) make every window's interface larger, smaller, or 100% again, in
Chromium's steps from 50% to 200%; F11 (Ctrl+Cmd+F on macOS) toggles full screen. On macOS and on Linux without a
tray icon they are the View menu's items too. The size is one for every window, kept in `settings.json` and given
to each window as it opens; Settings > Desktop app shows it with buttons to change and reset it. Full screen is
not kept. The app takes these keys before the page: they no longer reach the terminal (Ctrl+- sent `^_`, readline's
undo), as in a browser where they are zoom too, and Settings > Shortcuts does not offer them. Wails v3.2.0 never
matched Ctrl+= nor Ctrl+- on Windows, matched no digit or punctuation key on Linux, and let a matched key reach
the page there too: the Wails fork `go.mod` replaces it with carries those fixes (`zoom.go`,
`internal/core/zoom.go`).

Only one copy of the app runs. Opening it again (the launcher, the Start menu, the Dock, the command line)
shows the running copy's window, even hidden in the tray, and the new launch ends. The two copies speak over a
socket only the user can open (a named pipe on Windows) with a fixed show line, or an open line carrying only a
checked `termote://` link; a copy that holds the app but never answers gets a dialog saying to quit it first
(`internal/core/primary*.go`, `instance.go`). The Microsoft Store copy and a zip or setup install are two apps
here, one running copy each.

A `termote://open?group=<g>&tab=<t>[&pane=<p>][&view=<v>][&target=local|wsl:<distro>]` link opens that tab or
pane in the app, whether the app is closed, open or hidden in the tray (`termote url --group … --tab …` or
`--herdr` prints one when the server runs with `--web=false`, and `--open` hands it to the system): the running copy gets it over the same
socket, and a launch before the app has started keeps it until the first target is chosen (at most 60 s). It only
chooses what the app shows: on tmux, a pane in another window or not the focused one is offered in a toast instead,
because choosing it there moves tmux's focus for every client; its Open button does that. A link to another target
than the one open (a WSL distro, or this computer) asks first in a native dialog. A link the app does not take
(another host, an unknown name, a value too long or with a control character) is dropped with one log line that
holds none of it (`internal/core/deep_link.go`, `deep_link.go`, `pwa/src/utils/deep-link.ts`). The setup, the
`.deb`/`.rpm`, the macOS bundle and the Store package register the scheme themselves; a zip copy and an AppImage
register it from Settings > Desktop app > termote:// links, which also removes it again, and only when it runs
that copy (`internal/core/link_handler*.go`: the key `HKCU\Software\Classes\termote`, or
`~/.local/share/applications/termote-desktop-appimage.desktop` made the default with `xdg-mime`). A build from
source never registers.

Settings > Desktop app turns on Open Termote when you log in, off by default. The app then opens hidden at the
next login, in the tray (Windows, Linux with a tray host) or the Dock (macOS), minimised on Linux without a tray
host, so its notifications, the count and keeping the computer awake run without the window; a target still to
be chosen shows its dialog. Each OS gets one registration of a fixed name, in the user's own profile, that runs
the app's own path with `--autostart`: the value `Termote` of `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
(zip and setup), `~/.config/autostart/termote-desktop.desktop` (`$XDG_CONFIG_HOME` when set; the AppImage file
itself, or `/usr/bin/termote-desktop` of the `.deb`/`.rpm`), and the LaunchAgent
`~/Library/LaunchAgents/app.ohnice.termote.autostart.plist`, which runs the bundle's executable directly and
takes effect at the next login. The Microsoft Store copy turns on instead the one StartupTask its package
declares (`TermoteStartup`, off by default), through WinRT `StartupTask.RequestEnableAsync` and `Disable`
(`internal/core/startup_task*.go`, no cgo, on one thread of its own in the multithreaded apartment); it writes no
registry value, and Windows' launch of that task (`AppInstance.GetActivatedEventArgs`, kind `StartupTask`,
`internal/core/activation_windows.go`) counts as `--autostart`. Turned off in Settings > Apps > Startup, it is
turned on again there; set by the organization's policy, Settings shows it locked (`managedByPolicy`). A build
from source, a copy in a disk image or run by App Translocation, an extracted AppImage and a copy in the
temporary folder cannot be registered, and Settings says why. Turned off in Task Manager or Settings > Apps > Startup, or by the desktop's
autostart tool (`Hidden=true`), Settings says so and the app does not turn it on again: it is turned on there
(on Windows a button opens that list). macOS does not tell the app whether Login Items turned it off, so
Settings only says where. The zip and the setup share one registration: the copy that registered first keeps it
until its file is gone, when the next copy that starts takes it over; uninstalling the setup removes the value
when it runs that install. A launch at login that finds the app running ends without a word; one opened by hand
while it starts shows its window once it runs. At login the app waits up to 30 s for a Linux tray host, and
when the server comes up after the app (a WSL target starts its distro then), the offline page goes on to
Termote once the event feed reaches it. Turn the switch off before deleting a zip copy, an AppImage or the
macOS app: Linux skips a file gone (`TryExec`) and Windows a Run value whose exe is gone, but launchd logs an
error at each login (`internal/core/autostart*.go`, `instance.go`, `main.go`). Some desktops (Hyprland, Sway
without `dex`) do not read `~/.config/autostart`.

When reaching the target takes longer than a moment (a WSL distro starting after `wsl --shutdown` or at login),
the main window shows a startup page instead of an empty PWA: one row per step, each waiting, turning or done. The
WSL row (a WSL target only) turns until the distro runs commands, the Termote server row until `termote
desktop-link` greeted (with its version), the Terminals row until the server's health answered (with its backend).
The page shows only after 400 ms without the link's greeting, so a target that answers at once goes straight to the
PWA. The app alone moves the window on: to Termote once it was reached, to a `termote://` link opened meanwhile,
or to the offline page. With systemd on, WSL itself waits up to 10 s for the distro's boot to finish before it runs
any command (its log says `WaitForBootProcess ... failed to start within 10000ms`), so a slow unit there delays
every step. Each step is one `startup:` line in the app's log, with no target name or error text
(`internal/core/connect_state.go`, `connect_page.go`, `main.go`).

When the process of a window's page ends (a crash, running out of memory, the OS ending it, often after a
long time hidden or asleep), the window does not stay blank. On Linux the app reloads that window's own view,
on the same page and pane, at once and then at most once every 30 s, even while the main window is hidden in
the tray (Wails watches nothing there: the app finds the window's `WebKitWebView` itself). On macOS WebKit
reloads it; after the 4th time in 5 minutes the app stops that loop: the main window shows a page saying so,
with a Reload button, and a window opened from it closes. On Windows WebView2, through Wails, loads the app's
start again (the pane open is lost) with no limit when the page keeps ending after it loaded; an offline page
it would load again goes on to the app once Termote is reached. The Reload menu item drops a reload waiting
(`internal/core/renderer_gone.go`, `webview_gone*.go`).

In Files, a file's or folder's menu (its row in the tree, or its tab) has **Open with Default App** and
**Show in Finder** (Explorer on Windows, Folder on Linux) when the target is the server on this computer. The
page posts `/desktop/open-file`; the server checks the path on `files/open-local`, which answers only on the
desktop socket, and gives back where the item is and which item it is; the app opens it again on its own
(`O_NOFOLLOW` on macOS and Linux, a handle of the item itself on Windows), refuses it unless it is still that
item, then runs the system's opener by absolute path, never a shell: `/usr/bin/open` (`-R` to show it),
the desktop portal's `OpenURI` with that descriptor (else `gio open`, `xdg-open`, and the file manager's
`ShowItems` to show it), `explorer.exe` from the Windows directory (`/select,` to show it). A file the system
may run as a program is asked about first, with Run and Cancel: the server's name and mode rules, then on macOS
the item's extended attributes (a bundle or alias flag, a file type or creator code, a resource fork, an "open
with" of its own, a quarantine) and on Linux a file's first bytes (a program, a script, a `.desktop` launcher,
a Windows program, a Flatpak reference). A server in WSL keeps Open in Windows, with Show in Explorer beside
it; a machine reached over SSH gets neither (`internal/core/open_file*.go`).

The server runs as usual, best without a TCP port at all:

```sh
termote start --web=false
```

On its first run against a server the app pairs itself as a full device: it runs that server's own
`termote pair --json --role full --name "Desktop (<computer>)" --expires never` and redeems the code, so no
code is typed. The device is named after the computer the app runs on (`internal/core/device_name.go`: its
host name up to the first dot, cleaned to what `--name` accepts, plain `Desktop` when nothing usable is left
or a Termote refuses the name), so `termote devices` and Settings > Devices & sign-in tell one computer's app from
another's. Its sign-out is in Settings > Devices & sign-in, not the header's menu: the app pairs itself again in one
press, so signing out is for signing in as another user or pairing anew. After a sign-out or a revoke it does not pair again on its own: its sign-in page offers "Pair
automatically", with the manual form (a code from `termote pair --role full --expires never`, which the app
names the same way when it redeems it, or the password) behind a "Sign in another way" link; when pairing by
itself fails, the page says why and shows that form at once. A Termote older than 2.38.0 has no `desktop-link`: the app names it as too old and offers to
update it.

Settings > About learns of a newer Termote from the target's own `termote update --check --json`
(`internal/core/release.go`; the app never asks GitHub). Unlike the browser, which types the update into a new
tab, the app runs `termote update` itself (`internal/core/updater.go`) after a native dialog, in the
background, and never kills it; a Homebrew install updates with brew by absolute path. The PWA stays on
screen: a bar at the bottom of the sidebar (in the header of a narrow or focus window) shows the update, with
a "Details" link to `/desktop/update`, the run's output (also where the old-termote page, which loads no PWA,
follows it). While the server's archive downloads, both show its percentage (`internal/core/update_progress.go`);
the other steps, a Homebrew install and a Termote too old to tell it only pulse. After Cancel nothing changes. When the server comes back on another version, the link starts
again (`version_watch.go`).

The app updates itself to the newest release (`internal/core/self_update.go`), whatever version its server runs:
one native dialog offers "Update server and app" (never for a checkout or an unknown install, which `termote
update` refuses), "App only" (to the newest release the server's check reports, past the server if need be; the
PWA's `apiVersion` check catches a server the app no longer speaks to) or Cancel. With both, the server goes
first and the app follows to the version it then runs. Where the app can update itself it does not wait for the
dialog to download: after the page's update check finds a newer signed release, it downloads that version on its own (only a stable
release while the app runs one; a pre-release stays for the dialog)
and the bar says "Restart" once it is ready (Settings > Desktop app > Download updates automatically, on by
default; it never updates the server, never restarts on its own, and a failure stays quiet, tried again at the
next launch). ✕ during such a download cancels it and that version is not downloaded on its own again (a newer one
is, and the update button still takes it); ✕ once it is ready only hides it until the next launch, and quitting
then does not install it. While the app's new version downloads or waits ready, "Update server and app" updates the
server alone, keeping it; when the server ends on a newer version than the one staged, the stage is dropped and
that newer one downloaded. The app downloads that version from the release in the
background, the sidebar's bar showing its percentage (`self_download.go`: fixed addresses, `checksums.txt`
checked with the pinned Ed25519 key in `release_key.go`, the package's sha256 checked as it is written), and
unpacks it beside itself; ✕ cancels the download. Once it is ready the bar says "Restart": the app then renames
itself to `<it>.old`, puts the new one in its place, quits and lets the new copy start (`self_swap*.go`); if the
new copy does not come up within 180 s the old one puts itself back. Quit the app instead (Quit, not closing
its window, which only hides it) and it installs the new version as it quits (not when the computer logs off or shuts down, on Windows), and the next launch opens
it; a new version that fails its first two starts puts the old one back. Opening the app again while it
downloads or waits only shows its window (one copy runs, see below); the restart hands that over to the new
copy (`instance_lock*.go`, `primary*.go`). Where it can: an AppImage run as one (Linux), `termote-desktop.exe` in a folder the user
can write without Smart App Control (Windows), `Termote.app` in a folder the user can write and not run from App
Translocation (macOS: `ditto` unpacks it, `codesign --verify` checks it is whole, `open -n` starts it, and the new
copy is found by its nonce with `pgrep`). The new bundle is written by the app, so it carries no quarantine and
opens without a Gatekeeper prompt. A copy run from its mounted DMG (`/Volumes/`) is told to drag it out, and the
`.deb`/`.rpm` install (exactly `/usr/bin/termote-desktop`) to download the new package; the Windows installer's
copy updates itself like the zip's, then writes its version into its Apps & features entry
(`uninstall_entry_windows.go`) once its start is final. `TestSelfSwapDarwinReal` runs the whole macOS update on a copy of a real
release when asked (its comment lists the variables).
A copy installed from the Microsoft Store (an MSIX package, `internal/core/packaged*.go`) never updates
itself: the Store does, and Settings, the app-old page and the server's update dialog say so, the dialog also
warning that the app may not open the server's new version until the Store updates it. Elsewhere, and in a development build, Settings names the version to download. A release build gets its version
from `scripts/package-desktop.sh` (`-X main.versionStamp=termote-desktop-version=<v>`); `make build-desktop`
builds `dev`, which never updates itself.

## Diagnostics

The app writes what it logs to `desktop.log` in the `logs` folder of its config dir, so a problem leaves
evidence even on Windows, where a release build has no console:

| Install              | Logs folder                                                                                                   |
| -------------------- | ------------------------------------------------------------------------------------------------------------- |
| Windows (zip, setup) | `%LOCALAPPDATA%\termote-desktop\logs`                                                                         |
| Windows (Store)      | `termote-desktop-store\logs`, under the package's own `LocalCache` (Windows redirects `%LOCALAPPDATA%` there) |
| macOS                | `~/Library/Application Support/termote-desktop/logs`                                                          |
| Linux                | `~/.config/termote-desktop/logs` (or `$XDG_CONFIG_HOME/termote-desktop/logs`)                                 |

Past 1 MB the log becomes `desktop.log.1` (one older file is kept); a crash writes its trace to `crash.txt`
there (past 1 MB it becomes `crash.txt.1` at the next start; Settings names the file that holds a trace). Settings > Desktop app > Desktop app log shows the log (read by the app itself, so it keeps working if
the server stops answering), and can follow it, save it, and open the folder. When no Termote answers, the
offline page's **Show the app's log** shows it too, and the menu's **Open Logs Folder** opens the folder. The
log holds the app's own lines and Wails' warnings and errors, never a password, a token, a URL, a path under
your home folder, a window title or a target's name (`internal/core/app_log.go`); still, look it over before
you attach it to a bug report.

**Debug mode** adds what the tray icon, the menu and the windows do: the tray's click (Windows, Linux), how long a menu
rebuild waited for the main thread, and each window shown, hidden, focused, minimised or closing, by its id
and kind, never its title (`debug.go`, `internal/core/debug.go`). Turn it on in Settings > Desktop app (it turns
itself off after 24 hours), or for one run with `TERMOTE_DESKTOP_DEBUG=1` or the `--debug` argument, which
the switch does not turn off:

```bash
TERMOTE_DESKTOP_DEBUG=1 termote-desktop        # Linux; macOS: open -a Termote --args --debug
```

```powershell
& "$env:LOCALAPPDATA\Programs\Termote\termote-desktop.exe" --debug   # where the setup installed it
```

The log's first line says how it is on (`debug=off`, `setting`, `env` or `flag`).

On Windows, Wails itself (the fork `go.mod` links) writes `wails: ... msg="tray ..."` lines: always when the tray
menu did not open (another one still showing for a second or more, `TrackPopupMenuEx` failed with its error number,
no position to show it at),
and with debug mode on, the right click's path too (the tray event, where the menu was placed,
`SetForegroundWindow`'s result, how long the menu stayed open and whether a row was chosen). They hold numbers
and fixed words only, never a coordinate or a menu's text (`wails_tray_log_test.go`).

A **goroutine dump** is every goroutine's stack, what each part of the app is doing at that moment, written
into the logs folder as `goroutines-<date>-<time>.txt` (on Windows with the process's GDI and USER object
counts). Ask the running copy for one with **Write a goroutine dump** in Settings > Desktop app, or from a
terminal, which works even while the app's window does not respond:

```bash
termote-desktop --dump        # macOS: /Applications/Termote.app/Contents/MacOS/termote-desktop --dump
```

```powershell
& "$env:LOCALAPPDATA\Programs\Termote\termote-desktop.exe" --dump | Out-String   # waits for it, prints its path
```

In `cmd.exe` the prompt comes back before the answer: run it with `start /wait` there, or use PowerShell
as above. It prints the dump's path, or why there is none (no copy running, one written a few seconds ago). The app also
watches its main thread: when it does not answer for 10 s, the log says so and one dump is written, and the log
says again when it answers. The 5 newest dumps are kept. The Microsoft Store copy has no command for a terminal:
use the Settings button there.

## System libraries

| OS      | Needs                                                                                                                                                                                                                                 |
| ------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Linux   | GTK 4 and WebKitGTK 6.0 (Debian/Ubuntu: `libgtk-4-dev libwebkitgtk-6.0-dev`; Fedora: `gtk4-devel webkitgtk6.0-devel`), a C compiler, and a notification daemon (`org.freedesktop.Notifications` on the session bus) for notifications |
| macOS   | Xcode command line tools (`xcode-select --install`); macOS 12 or later (Go's own minimum)                                                                                                                                             |
| Windows | WebView2 (part of Windows 10 and 11); no C compiler                                                                                                                                                                                   |

## Build and test

From the repository root:

```sh
make build-desktop   # the PWA's desktop build, embedded, then desktop/termote-desktop
make test-desktop    # go test ./... in desktop/
make desktop-syso    # after changing winres/ or the icon: regenerate rsrc_windows_*.syso
make desktop-dev-app # macOS only: make build-desktop, then the build as Termote Dev in ~/Applications
```

`make build-desktop` builds for the OS it runs on (macOS, Linux). The Windows development build is
`desktop/termote-desktop.exe`, from `make build-desktop-windows` run in WSL on the same checkout (no cgo).

The development build runs the `termote` it finds (on PATH, then the installed one) unless
`TERMOTE_DESKTOP_TERMOTE` names another. To try a checkout's server CLI too, build it, then run the app with it:

```sh
# macOS, Linux: termote.sh builds server/termote-dev before it runs it
./scripts/termote.sh version
TERMOTE_DESKTOP_TERMOTE="$PWD/server/termote-dev" ./desktop/termote-desktop
```

```powershell
# Windows (PowerShell): termote.ps1 builds server\termote-dev.exe before it runs it
.\scripts\termote.ps1 version
$env:TERMOTE_DESKTOP_TERMOTE = "$PWD\server\termote-dev.exe"; .\desktop\termote-desktop.exe
```

That only picks the CLI the app runs (`desktop-link`, start and stop): it reaches whichever server the
registered service runs, so a change in `server/` shows once the checkout's dev shim restarts the service
(`./scripts/termote.sh restart`, on Windows `.\scripts\termote.ps1 restart`); `termote restart` from the
installed one goes back.

On macOS only, `desktop/termote-desktop` run by itself has no bundle identifier: macOS shows it no notifications
(a dialog says "notifications require a valid bundle identifier" once a run) and its input methods log
`getApplicationProperty: called with invalid property` while you type. Linux and Windows have no such limit.
`make desktop-dev-app` ([`scripts/dev/desktop-dev-app.sh`](../scripts/dev/desktop-dev-app.sh)) puts the build in
a bundle of its own, `~/Applications/Termote Dev.app` (`app.ohnice.termote.dev`, no `termote://` scheme), with
`TERMOTE_DESKTOP_TERMOTE` set to the checkout's `server/termote-dev`. Open it from Spotlight: each launch copies
a newer `desktop/termote-desktop` in while the app is not running and signs the bundle again, so after
`make build-desktop` quit it and open it again. The binary has to be the bundle's own executable, signed with
the bundle: macOS checks the running process's signature, and refuses notifications to a binary signed alone
inside a bundle without listing it in System Settings > Notifications. The first launch asks to allow
notifications. A Dock icon kept from the running app opens the inner bundle directly, without the copy. Run the
target again after moving the checkout: the launcher holds its path.

A development build shares its config folder with the installed app, and only one copy runs per folder: while
the installed app runs, `desktop/termote-desktop` only brings its window forward and ends (it says so on
stderr). Quit the installed app first to try a development build.

On Windows, a development build flashes a terminal window for a moment at startup. It is harmless: without
`-tags production`, Wails logs its build information and, because `go.mod` replaces it with a fork, runs
`git` for the fork's commit without hiding the console. Release builds do not contain that code.

## Packages

`scripts/package-desktop.sh <goos> <goarch> <version> <out-dir>` builds one platform after
`make build-desktop` and packages it as a release ships it, with its `.sha256`:

| Platform | Package                                     | Built on                                    |
| -------- | ------------------------------------------- | ------------------------------------------- |
| Linux    | `termote-desktop-<v>-linux-<arch>.AppImage` | Linux of that arch (cgo); nothing bundled   |
| macOS    | `termote-desktop-<v>-darwin-<arch>.zip`     | macOS (cgo, both arches), signed ad hoc     |
| Windows  | `termote-desktop-<v>-windows-<arch>.zip`    | any OS (no cgo), `-H windowsgui`, needs zip |

Every package is built with `-tags production`, and the script refuses a binary without it: Wails 3.2.0
enables DevTools (the Web Inspector on macOS, WebView2's DevTools on Windows, WebKitGTK's inspector on Linux)
in every window of a build without that tag, whatever the window's options say, so a release window cannot be
inspected while `make build-desktop` and `go test` keep DevTools for development. The tag also makes Wails
discard its own log; the app writes Wails errors to its own log instead.

To measure or debug a running window from outside on Windows (memory, a heap snapshot, Playwright's
`connectOverCDP`), start a development build with `TERMOTE_DESKTOP_DEVTOOLS_PORT=<port>` (1024 to 65535): its
WebView2 then serves Chromium's remote debugging on `127.0.0.1:<port>`. Wails' WebView2 loader never reads
`WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS`, so that variable does nothing here. A second copy of the app shares the
first one's browser process and its arguments, so run it under another file name (its own data folder) when the
first is open. A release build ignores the variable.

WebKit has no such port. On macOS and Linux a development build started with
`TERMOTE_DESKTOP_DRIVE_SOCKET=<path>` opens the drive instead, a Unix socket that runs JavaScript in the main
window, minimizes it and counts its requests: what `make perf` uses
([performance measurement](../docs/performance-measurement.md#macos-and-linux-the-drive)). A release build does
not contain it.

The AppImage holds the binary, its `.desktop` entry and icon; GTK 4 and WebKitGTK 6.0 come from the
system. appimagetool and its runtime are downloaded at a pinned version and sha256. CI builds every
package on a pull request that touches `desktop/` (`.github/workflows/desktop.yml`); the release signs
them into `checksums.txt`.

### Installers

`scripts/package-desktop-installer.sh <goos> <goarch> <version> <package> <out-dir>` builds the first-install
packages from a package above (checked by its `.sha256`), so both hold the same binary, and checks each one:

| Platform | Installer                                         | Built on                                                     |
| -------- | ------------------------------------------------- | ------------------------------------------------------------ |
| macOS    | `termote-desktop-<v>-darwin-<arch>.dmg`           | macOS: `Termote.app` and an `Applications` link (`hdiutil`)  |
| Windows  | `termote-desktop-<v>-windows-<arch>-setup.exe`    | x86_64 Linux: NSIS 3.09 (Ubuntu 24.04's, pinned), needs 7z   |
| Linux    | `termote-desktop-<v>-linux-<arch>.deb` and `.rpm` | Linux of that arch: nfpm (pinned), needs dpkg-deb, rpm, cpio |

The Windows setup ([`build/windows/installer.nsi`](build/windows/installer.nsi), English and Vietnamese)
installs per user into `%LOCALAPPDATA%\Programs\Termote` with no directory page, adds a Start Menu shortcut,
an optional Desktop one (`/DESKTOPSHORTCUT` when silent) and the Apps & features entry `TermoteDesktop`, and
refuses while a copy of the app holds `running.lock` or `self-update.lock` (or an update marker is left). Its
uninstaller keeps `%LOCALAPPDATA%\termote-desktop` and `%AppData%\termote-desktop.exe` unless asked
(`/S /PURGE` when silent). Self-update replaces only the exe: a file added to the Windows zip must be added to
the installer and its uninstaller, or the script refuses the zip. The `.deb`/`.rpm`
([`build/linux/nfpm.yaml`](build/linux/nfpm.yaml)) install `/usr/bin/termote-desktop`, the same desktop entry
and the icon, and depend on GTK 4 and WebKitGTK 6.0. CI uploads them as a second artifact per leg
(`termote-desktop-installers-<os>-<arch>`), installs the Windows setup and the Linux packages on a pull request,
and the release ships them only when every leg made them, beside the packages above.

### Languages of the system's own words

The language chosen in the page does not reach these: each follows the system's language. macOS words the Save
dialog and the menu items it adds by the languages `CFBundleLocalizations` names in
[`build/darwin/Info.plist`](build/darwin/Info.plist), which goes into the bundle before it is signed
(`make desktop-dev-app` copies the list into Termote Dev). The Windows setup has its texts in `installer.nsi`, whose
"Quit Termote" is the app's menu item, and Linux desktops show `Comment[<locale>]` of the two `.desktop` files and of
the entries the app writes itself (`desktopComments` in `internal/core/autostart.go`, texts `entry.*`).
`internal/core/metadata_languages_test.go` reads the files and fails when one lacks a language the app offers.

### Microsoft Store bundle

`scripts/package-desktop-msix.ps1` (Windows, the Windows SDK's `makeappx`) builds
`termote-desktop-<v>-windows.msixbundle`, unsigned, from a release's two Windows zips: the manifest template
and logos are in [`build/windows/msix/`](build/windows/msix/) (the logos from `make brand-assets`), and the
script checks that each package holds its zip's exe byte for byte. `.github/workflows/desktop-msix.yml` builds
it after a stable release is published, from the zips verified against the signed `checksums.txt`, as a
workflow artifact the maintainer uploads to the Store; it is not a release asset (`docs/release-guide.md`).
The Store copy runs on Windows 11 only and keeps its own data, `%LOCALAPPDATA%\termote-desktop-store` and its
WebView2 folder inside it (in the package's private storage, removed with the app), apart from a zip or setup
install: it pairs with each server again as its own device, and nothing is moved between the two. The two may
run side by side, each a single instance with its own main window. Its manifest declares the StartupTask
`TermoteStartup` (`windows.startupTask`, off by default), which Settings > Desktop app turns on; turned off in
Settings > Apps > Startup, it is turned on again there. The listing:
[apps.microsoft.com/detail/9PC93GBDGRX7](https://apps.microsoft.com/detail/9PC93GBDGRX7) (Store ID `9PC93GBDGRX7`).

Before a release that ships a new Wails version, check its advisories (see `docs/release-guide.md`).

## Windows resources

The Windows resources (icon, manifest, version) are committed as `rsrc_windows_amd64.syso` and
`rsrc_windows_arm64.syso`, so a plain `go build` for Windows links them. The manifest asks for Common Controls
6: without it, Windows shows Yes and No on the app's dialogs instead of their own buttons.

`make test-desktop` runs the test against a real server when `TERMOTE_DESKTOP_TEST_BIN` names a Termote
binary: it starts that binary with `--web=false` in temporary HOME, XDG and tmux dirs of its own, pairs, and
stops it. Your own Termote is never reached.

`TERMOTE_DESKTOP_TERMOTE=<path>` makes the app run that Termote instead of the one it finds (on PATH, then
where the installer or Homebrew puts it).

Settings > Termote on this computer (`pwa/src/components/server-section.tsx`, the desktop build only) and the
offline page's "Start Termote" start, stop and restart the target's server through its own CLI
(`internal/core/server_control.go`, routes in `server_page.go`): stop and restart after a native dialog; start
runs `restart` when a service is registered, else `start --web=false` (or `start` with the saved options) with
the `PATH` read once from the user's own shell (`userpath.go`), so the service keeps the user's tools. Before
that first `start` the app runs `start --dry-run --json --web=false` and, when its `availableMuxes` lists more
than one backend, asks in a native dialog with a button each (`ServerControl.MuxOffer`, `askStart` in
`server.go`), then passes `--mux=<backend>`; an older CLI without the list starts as before. One
change of a target runs at a time (`opgate.go`: web access, updates, server actions), and the CLI's `start`,
`stop` and `restart` refuse while `termote update` holds `update.lock`.

Where Termote is not installed (for a WSL distro, its shell's exit 127), the offline page's "Install Termote"
runs the release installer the app carries after a native dialog (`internal/core/install.go`, routes in
`install_page.go`): `internal/core/installer/` holds copies of `scripts/install.sh` and `install.ps1`, which a
test keeps equal byte for byte, so after changing either script copy it there too. The app runs it with
`/bin/sh -s` (inside WSL through `wsl.exe`) or PowerShell's `-File`, without `TERMOTE_*`, `GH_TOKEN` or
`GITHUB_TOKEN` in its environment, then starts the new install as "Start Termote" does.

Settings > Devices > Pair a device (`pwa/src/components/phone-section.tsx`) lists where a phone reaches the target
(`internal/core/phone.go`, routes in `phone_page.go`): the addresses come from the target's own `status --json
--no-probe`, without loopback and virtual interfaces; a WSL target counts as NAT, which no phone reaches, unless
`.wslconfig` sets mirrored mode. A pairing code (`pair --json --role=<r> --name=<n> --expires=<e>`) needs the
app's own session to be a full device and a native dialog; the app draws the QR code itself (`rsc.io/qr`). It has
no password to show: Termote keeps only a hash of it.

Settings > Machines, Logs and Skills (`pwa/src/components/machines-section.tsx`, `logs-section.tsx`,
`skills-section.tsx`; routes in `internal/core/tools_page.go`) run the target's CLI too. Adding a machine asks
before it connects, then `machine add <alias> --scan-host-key --json` reads its host key with the user's ssh,
which a second dialog shows; Go keeps the accepted fingerprints itself and passes them as `--host-key=` to the
check (`--dry-run --json`) and the add, which asks each question in a dialog of its own and agrees with its flag
(`--allow-key`, `--allow-install=<v>`, `--allow-update=<v>`), never `--yes` (`internal/core/machines.go`). The add
form offers the `Host` names of the target's `~/.ssh/config` not added yet (`machine ssh-hosts --json`, names
only); a pick fills the alias and connects nothing. A machine that takes only a password gets the user's own public key (`machine user-key --json`, `--create` after a
dialog) with the steps to add it; the app never types an SSH password. Windows machines, `--remote-exe` and
`--print-key` stay in a terminal. Logs reads `logs <server|all> --lines=N --max-bytes=262144` and empties them
with `logs clean --json` after a dialog (`internal/core/logs.go`); Skills runs `skills status --json` and
`skills install|uninstall --agent=<claude|codex>` (`internal/core/skills.go`).

## Layout

| Path                                | What                                                                                                            |
| ----------------------------------- | --------------------------------------------------------------------------------------------------------------- |
| `main.go`                           | Wails wiring: main window, tray or menu bar (target, web access, server version), dialogs, notifications        |
| `windows.go`                        | The windows Go opens for the page, their shared options, token, titles, closing                                 |
| `unsaved.go`                        | The question before a quit, a close or an update's restart loses a file's unsaved changes                       |
| `internal/core/transport.go`        | The `desktop-link` process and its yamux session                                                                |
| `internal/core/proxy.go`            | The asset middleware: token, Origin checks, forwarding, offline page                                            |
| `internal/core/connect_state.go`    | Each connection's steps (WSL, link, health, done or failed), its `startup:` log lines                           |
| `internal/core/connect_page.go`     | `/desktop/starting`: the startup page, refreshed each second, never leaving by itself                           |
| `internal/core/page_shell.go`       | The look shared by the app's own pages: logo, title, status rows, both themes                                   |
| `internal/core/windows.go`          | `/desktop/window*`, `/desktop/title`, `/desktop/unsaved`: the link grammar, the title filter, the unsaved state |
| `internal/core/runtime_filter.go`   | The Wails runtime calls the page may make (clipboard, browser), split calls joined first                        |
| `internal/core/pairing.go`          | Sign-in through the server's `/pair` and `/login`, the app's own cookie store                                   |
| `internal/core/streams.go`          | The terminal over Wails Streams, relayed to the server's WebSocket                                              |
| `internal/core/csp.go`              | The server's security headers on the files the app serves                                                       |
| `internal/core/save.go`             | Downloads written where the save dialog says                                                                    |
| `internal/core/remote_image.go`     | `/desktop/image`: an https image of another host for a Markdown preview, once the user asks                     |
| `internal/core/prefs.go`            | The page's language and notification choices                                                                    |
| `internal/core/app_settings.go`     | `/desktop/app-settings`: the app's own settings (closing the window keeps it running), in settings.json         |
| `internal/core/awake*.go`           | Keeping the computer awake while agents work: the decision, the watcher, each OS's hold and power source        |
| `awake.go`                          | That watcher's menu items, status line and the icon's tooltip                                                   |
| `internal/core/waiting.go`          | The waiting agents of the target: the watcher, the list from the snapshot, its labels                           |
| `waiting.go`                        | That list in the Termote menus (an icon's block or the menu bar's submenu) and the icon's tooltip               |
| `status_icon*.go`                   | macOS's status icon: its menu, kept the same as the menu bar's, its template image, its tooltip                 |
| `internal/core/global_shortcuts.go` | The global shortcuts: the chord check, registering a change, their state (`portal_shortcuts_linux.go`: Wayland) |
| `shortcuts.go`                      | Those shortcuts wired to Wails: the two actions, the notice of a key refused at start                           |
| `internal/core/zoom.go`             | The interface size: its levels, the next one, a level read from the file brought to the nearest                 |
| `zoom.go`                           | The interface size and full screen keys, the View menu, the size given to every window                          |
| `mac_menus*.go`                     | macOS's App, Edit and Window menus: Wails' items in the page's language, never rebuilt (Services, Edit)         |
| `internal/core/primary*.go`         | One copy per config folder: `primary.lock`, the socket or pipe another launch asks to show the window on        |
| `instance.go`                       | That wired to the start: ending a second launch, showing the window, the dialog of a copy that does not answer  |
| `internal/core/deep_link.go`        | A `termote://` link: the check of every part, the query sent to the running copy, the app's own address of it   |
| `deep_link.go`                      | That link wired to the app: the one link waiting, the dialog for another target, the page sent to the pane      |
| `internal/core/link_handler*.go`    | The button that registers the scheme for a zip copy or an AppImage, and the state Settings shows                |
| `internal/core/autostart*.go`       | Opening at login: each OS's registration, its state read from the OS, the path registered, repair at start      |
| `internal/core/startup_task*.go`    | The Store copy's opening at login: its StartupTask through WinRT, the states read, waiting for an operation     |
| `internal/core/activation*.go`      | Whether Windows started the Store copy through that StartupTask: it then opens as with `--autostart`            |
| `internal/core/native_text.go`      | The words of the native dialogs and menu, as the page's language says                                           |
| `internal/core/texts.go`            | Every word of the app, read from `texts/<locale>.json`: dialogs, menu, its own pages, notifications             |
| `internal/core/packaged*.go`        | Whether this copy runs from an MSIX package (the Microsoft Store's): no self-update, its own data               |
| `internal/core/badge.go`            | The icon's count the page posts to `/desktop/badge`; `launcher_entry.go` shows it on Linux                      |
| `badge.go`                          | That count on the dock (macOS) or the taskbar button (Windows), through Wails' dock service                     |
| `internal/core/notify.go`           | The server's event feed turned into native notifications, each built on a worker (`notify_worker.go`)           |
| `internal/core/notify_answer.go`    | A blocked notification's buttons: which options, the in-memory tokens, a click checked again then answered      |
| `internal/core/notify_reply.go`     | A done notification's reply field (Reply button on Linux): the reply cleaned, checked, sent to the session      |
| `internal/core/held_reply.go`       | The replies not sent, kept in memory for the page (`/desktop/held-reply`) to put in the pane's composer         |
| `internal/core/notify_linux.go`     | Linux: the app's own client of the notification daemon, taking clicks only from the daemon's owner              |
| `internal/core/notify_categories*`  | macOS: the buttons' and the reply field's categories, registered with the app's own code                        |
| `internal/core/screen_lock*.go`     | Whether the screen is locked, on each OS: no answer from a notification then                                    |
| `internal/core/targets*.go`         | This computer and WSL distros                                                                                   |
| `internal/core/webtoggle.go`        | Web access on or off through `termote restart --web[=false]`                                                    |
| `internal/core/remote_access.go`    | What was on at web access off and the last names used, kept per target in settings.json; the menu's texts       |
| `web_restore.go`                    | The dialog that offers it when the menu turns web access on, and the change after it                            |
| `internal/core/opgate.go`           | One change of a target at a time: web access, updates, server actions, machines, logs, skills                   |
| `internal/core/server_control.go`   | Start, stop, restart and the status read (`server_page.go`: its routes and pages)                               |
| `internal/core/userpath.go`         | The user's shell `PATH`, read before the first `termote start`                                                  |
| `internal/core/install.go`          | Installing Termote with the installer the app carries (`installer/`; `install_page.go`: routes, page)           |
| `internal/core/phone.go`            | Pairing a phone: addresses, pairing codes and their QR codes (`phone_page.go`: routes)                          |
| `internal/core/machines.go`         | Machines: the add step by step with its dialogs, the removal, the user's public key                             |
| `internal/core/logs.go`             | Logs: their end read with the target's CLI, emptied after a dialog                                              |
| `internal/core/skills.go`           | Skills: the orchestrator skill's status, installed or removed per agent                                         |
| `internal/core/tools_page.go`       | The routes of Machines, Logs and Skills                                                                         |
| `tools.go`                          | Their native dialogs and the operation gate                                                                     |
| `server.go`                         | Server control's native dialogs and what the window shows after an action                                       |
| `install.go`                        | The install's dialog, then the new install's first start                                                        |
| `build/`                            | The app icon, macOS `Info.plist` and `icons.icns` (bundle id `app.ohnice.termote`), Linux `.desktop`            |
| `winres/`                           | The Windows manifest and version info, built into `rsrc_windows_*.syso`                                         |

What each part must keep true: [Desktop app](../docs/security-invariants/desktop.md) in the security
invariants.
