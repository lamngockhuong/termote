# Self-Test Checklist

Manual testing checklist for Termote features before release.

## Prerequisites

- [ ] tmux installed (macOS/Linux)
- [ ] psmux installed (Windows)
- [ ] herdr installed (only for Herdr backend testing, native; the container image has its own)
- [ ] zellij 0.45.0+ installed (only for Zellij backend testing, native Linux/macOS; the container image has its own)
- [ ] Go 1.27.5+ (for native build; an older Go downloads it when `GOTOOLCHAIN` is `auto`)
- [ ] Node.js 22.22+ or 24.15+ & pnpm (for PWA build)
- [ ] Docker or Podman (for container mode)
- [ ] Mobile device or emulator (for gesture testing)

---

## Installation

### Installer

- [ ] `curl -fsSL https://termote.ohnice.app/install.sh | sh` completes without error (Linux/macOS)
- [ ] `irm https://termote.ohnice.app/install.ps1 | iex` completes without error (Windows)
- [ ] Needs only curl/tar/sha256sum (or PowerShell on Windows); no sudo/admin prompt
- [ ] Verifies the archive's `.sha256`; a corrupted download is refused, not installed
- [ ] Picks the newest published stable release (1.0 or later) (never a 0.x, a pre-release, or a draft whose tag release-please already pushed)
- [ ] `TERMOTE_VERSION=X.Y.Z` (or `-rc.N`) pins/rescues a specific version
- [ ] Re-running the installer on an existing install prints `termote update` and changes nothing
- [ ] Installer never starts the server itself; it only prints `termote start`

### Native Mode (macOS/Linux)

- [ ] `termote start` completes without error
- [ ] Service registered (systemd user unit on Linux with a user systemd, detached
      process + PID file on WSL2 without one, launchd agent on macOS)
- [ ] Process running: `pgrep -f "termote serve"`
- [ ] PWA accessible at <http://127.0.0.1:7680>
- [ ] `termote stop` then a login (or `loginctl enable-linger`/reboot) starts it again
- [ ] No saved config, hc and tmux installed, hc's core stopped and no Herdr running: `termote start` in a terminal asks for the backend
      with hc first; Enter takes it, prints "Starting herdr-core..." and `termote status` says `ok` with no page open.
      The same first start from the desktop app opens the terminals on the first try
- [ ] No saved config, hc and tmux installed: `termote start --no-auth` runs on tmux
- [ ] No backend installed: `termote backend list` says so without an error; `termote backend install hc` names what it installs and
      asks; after yes `termote start` finds it in the same terminal, and the terminals still open after a reboot
- [ ] Desktop app, no Termote and no backend: **Install Termote** ends in an open terminal without a terminal window of your own.
      With Termote but no backend: **Install herdr-core and start** (Herdr on Windows on ARM) does too
- [ ] On tmux (psmux, Zellij) with two workspaces, a split and a program running: `termote backend switch hc` lists them and the
      program, asks, and the same workspaces, tabs, folders and splits open in the browser. `termote backend switch tmux` shows
      the program still running. The first command again makes nothing twice
- [ ] The same with an idle Claude Code, one that works and a job of the idle one: `termote backend switch hc --agents` lists which comes
      along and why the other stays; the idle one goes on with its conversation in the same tab, its job follows it, and
      going back with `--agents` returns it to its old pane
- [ ] Desktop app on tmux: Settings > Termote on this computer > **Move to herdr-core…** asks in a native dialog, moves, and then offers
      **Go back to tmux…**. In a browser, Settings > About shows the command instead
- [ ] Desktop app, network off: the install's page says what went wrong, with **Try again** and the other choices

### Native Mode (Windows)

- [ ] `termote start` completes without error
- [ ] Scheduled Task `Termote` registered, running hidden through wscript (no admin prompt)
- [ ] psmux + Termote running
- [ ] PWA accessible at <http://127.0.0.1:7690>

### Native Mode + Herdr (Linux)

- [ ] `termote start --mux herdr` completes without error (herdr on `PATH`)
- [ ] `curl 127.0.0.1:7680/api/mux/health` reports `"backend":"herdr"`
- [ ] After a reboot (or `herdr server stop`) with Herdr not running: open the PWA in a full tab; within about 15 s
      (the start grace) plus the 5 s poll, the workspaces are back with no extra tab created, `herdr status server`
      is running, and `herdr-autostart.log` shows in `termote logs all`; `termote stop` leaves Herdr running;
      a view-only device (paired with `--role view`) never starts it
- [ ] `--mux herdr --no-auth` is refused unless `--allow-herdr-no-auth` is also given
- [ ] PWA lists the same workspaces/tabs/panes as `herdr pane list`
- [ ] Selecting a tab/pane on the PWA does not change the Herdr desktop's focused tab
- [ ] Desktop, a tab of 2 panes side by side: leave pane 2 on the Chat view, go back to the terminal
      on pane 1, then click pane 2: its terminal takes the focus and the Chat view stays closed
- [ ] Agent status badge changes within one `pollInterval` after `herdr` reports a status change
- [ ] Desktop, Terminal view shown: start `claude` in a pane, then quit it with `/exit`: the Chat
      button never leaves the header; read from the Chat, `/exit` stays on the Chat view and ends
      on the start panel
- [ ] Typing from the PWA lands in the correct order in the Herdr pane (no interleaving)
- [ ] Font buttons, fit switch off: 14 shows as before; each step up makes the text 1px larger,
      and a pane larger than the screen can be dragged both ways on a phone
- [ ] Settings → Terminal → **Fit herdr pane to this device** on (test workspace only):
      `stty size` in the pane reports the PWA's size at the chosen font, and changes with it;
      typing on the desktop still works
- [ ] Hiding the PWA tab returns the desktop to its size within a second; showing it again
      takes the size back
- [ ] Opening the Chat view returns the desktop to its size; a tall Claude Code dialog (a
      multiSelect question with descriptions) shows as one steady card; back in the terminal the
      PWA takes the size again
- [ ] Resizing the pane on the desktop while the PWA drives it, then hiding the PWA: the PWA
      shows the desktop's new size
- [ ] Two browsers with the switch on: the one shown last takes the size, the other shows a
      toast and keeps showing the pane
- [ ] Turning the phone's network off while it drives: the desktop gets its size back within
      about 30 seconds
- [ ] `kill -9` of the server while the PWA drives: the desktop gets its size back

### Native Mode + Herdr (Windows)

- [ ] `termote start --mux herdr` completes without error (`herdr.exe` on `PATH`)
- [ ] `curl 127.0.0.1:7690/api/mux/health` reports `"backend":"herdr"` (named pipe of `%APPDATA%\herdr\herdr.sock`)
- [ ] With Herdr not running, opening the PWA in a full tab starts `herdr server` with no console window; it survives `schtasks /End /tn Termote` and `termote stop` (creation flags not yet verified on a real machine)
- [ ] With psmux and Herdr both present, the first `termote start` detects Herdr and asks (or picks psmux without a terminal)
- [ ] Stream, typing, paste, scroll and agent status badge work as on Linux
- [ ] Resizing the pane in Herdr (split, zoom) restarts `observe` at the new size
- [ ] No console window opens when `observe` starts from the Scheduled Task
- [ ] After `termote stop`, and after `Stop-Process -Force` on the server,
      `Get-CimInstance Win32_Process -Filter "Name='herdr.exe'"` lists no `terminal session observe`
      or `terminal session control`
- [ ] Stopping a stream that drives the pane size returns the desktop to its size

### Native Mode + Zellij (Linux/macOS)

- [ ] `termote start --mux zellij` completes without error (zellij 0.45.0+ on `PATH`); on Windows
      it is refused before anything is saved
- [ ] `curl 127.0.0.1:7680/api/mux/health` reports `"backend":"zellij"`
- [ ] PWA lists the same sessions/tabs/panes as `zellij list-sessions` and Zellij's own tab bar
      (no plugin panes, no EXITED sessions)
- [ ] Typing in a pane from the PWA lands in that pane
- [ ] With a desktop Zellij client attached, switching tabs on the phone does not move the desktop
      client
- [ ] Toolbar Ctrl P recalls shell history (Termote's client is in locked mode)
- [ ] New tab in a session a terminal (or Termote) has open works; in a session nobody has open it
      shows "open this Zellij session in a terminal (or in Termote) before adding a tab"
- [ ] Rename and close a non-default session; `main` cannot be renamed
- [ ] Select text shows the pane's history
- [ ] Files opens on the pane's directory
- [ ] Chat view works with Claude Code running in a Zellij pane
- [ ] A view-only device sees the pane's screen renders, with no input

### Container Mode

- [ ] `termote container up` completes without error
- [ ] Container running: `docker ps | grep termote` (or `podman ps`)
- [ ] PWA accessible at <http://127.0.0.1:7680>
- [ ] First `container up` without `--mux`: asks tmux/herdr/zellij in a terminal, uses tmux without one
- [ ] `container up --mux herdr`: PWA shows workspace `main`; typing, resize, create/rename/close tab work
- [ ] `container up --mux zellij`: PWA shows session `main`; typing, create/rename/close tab work
- [ ] `container up` without a flag keeps the saved backend; `--mux tmux` switches back
- [ ] `container up --mux herdr --no-auth` is refused unless `--allow-herdr-no-auth` is also given
- [ ] Claude Code running in a container pane changes its agent status badge
- [ ] Password and Host allowlist reach the container as `-e` values from the CLI's own
      environment (`docker inspect termote` shows no `--env-file`/mounted secret file)
- [ ] Rootless podman runs with `--userns=keep-id`; rootless Docker runs without `--user`
- [ ] `--workspace <dir>` mounts the given directory at `/workspace` with `--mount`
- [ ] `container up --build` (from a checkout) builds `termote:local` instead of pulling
- [ ] A native server already on the port makes `container up` refuse with a hint
- [ ] `container down` / `container logs [-f]` / `container status` work
- [ ] `container up` passes only the container's own hash (`TERMOTE_PASS_HASH`, no `TERMOTE_PASS`), and the
      container's password does not sign in to the native server
- [ ] `termote status`, `devices`, `pair`, `signins` and `url --open` reach the container through
      `socket-request` (no password); against a container of an older image they say to run `termote container up`
- [ ] On a config an older version saved (container without its own password), `container up` sets a new
      container password, says so once, and leaves the native one unchanged
- [ ] `container up --fresh` changes only the container's password, `start --fresh` only the native one
- [ ] `--no-auth` on either side keeps that side's saved password (does not clear it)
- [ ] `termote show-password` shows no password: it names `termote restart --fresh`/`--password-stdin` and exits 1

### Options (`start` and `container up`)

- [ ] `--lan` flag exposes to LAN (test from another device); the address the request arrived
      on is accepted even as the LAN IP changes
- [ ] `--no-auth` disables basic auth
- [ ] `--port <port>` changes port correctly
- [ ] `--tailscale <host[:port]>` configures Tailscale HTTPS and adds the name to the Host
      allowlist, applied without `sudo`
- [ ] An HTTPS port already serving something else (e.g. the other mode) is refused
- [ ] `--fresh` forces a new password (ignores the saved one)
- [ ] `--allow-host <name>` adds a name to the Host allowlist (persisted); a request with an
      unlisted `Host` header gets 403 pointing to `termote logs`, and the server log names that exact
      flag (the 403 itself never does)
- [ ] `--remove-host <name>` removes a previously allowed name
- [ ] A request from an unrecognised LAN hostname/IP is rejected (403) until added with
      `--allow-host`
- [ ] `--allow-path ~/notes` saves the folder and Files offers it under Places; a plain `start`
      keeps it; `--remove-path ~/notes` drops it
- [ ] `--allow-path` refuses `~`, `/`, `~/.ssh`, `~/.local`, a symlink into `~/.ssh` and a `.git`
      folder with a message, nothing saved; `~/.config/fish` is accepted
- [ ] A saved folder removed since is shown as skipped at `start`, with the `--remove-path` to drop
      it
- [ ] In a Place: browse, open, edit and save, find and content search, new file, rename, delete and
      Undo, download and paste an image land in that folder; a symlink out of it cannot be opened
- [ ] A view-only device sees no Places; Changes still shows the pane's repository
- [ ] `container up --allow-path ~/notes`: the container lists the Place and an edit reaches the host
      folder
- [ ] There is no `--ttyd` flag and no PowerShell `-Flag` parameter names in 1.0
- [ ] The default port held by another program: `termote start` prints
      `Port 7680 is in use; using 17680. Pin one with --port <port>` (Windows: 7690, then 17690), and later
      starts keep the new port
- [ ] `--port <n>` on a busy port is refused and nothing moves; `--port auto` lets the port move again; with
      `--cloudflare` or `--proxy-client-header` the port never moves
- [ ] `termote start --dry-run --json` while the port is busy: `portMoved` and `previousPort` are set, and nothing
      is saved

### Config Persistence

- [ ] Only the password's argon2id hash is saved (`TERMOTE_PASS_HASH`; Windows `PassHash`)
- [ ] A config saved before hashes still signs in; `start` hashes it at once (removing `secret`), a running
      `serve` after 10 minutes; paired devices pair again once
- [ ] `update --version` below 2.50.0 is refused while the config holds a hash (unless `--force`)
- [ ] Config file chmod 600 (Unix)
- [ ] Saved config reused on restart (port, LAN, auth, mux, allowlist, Tailscale, workspace)
- [ ] A new password is printed once, in a terminal only; through a pipe only the username and the commands to run

### Command Gate

- [ ] `termote gate config` first: note the value of `slots` and whether it is yours (`user`) or the `default`
- [ ] The Host sheet shows **Heavy commands**: after `termote gate config set slots 2`, two commands started with `termote gate -- sleep 60` (Windows:
      `termote gate -- powershell -NoProfile -Command "Start-Sleep 60"`) run, a third waits for a slot; a view-only device
      sees only how many. **Other machines** shows the same for each machine that is not disabled, and one
      that is offline holds up no other
- [ ] With that third command waiting, tap the slots in use in **Heavy commands**, choose 3 and save: it runs at once, and
      `termote gate config get slots` gives 3; **Use the default** and save goes back to
      the machine's default. On a server without sign-in the block shows only the command to run
- [ ] `termote gate status --all-machines` lists this machine and every other one, with the reason where one gave no answer
- [ ] After `termote gate config unset slots`, `termote gate config get slots` gives one for every 4 CPUs and 6 GB of
      memory, whichever is less, from 2 to 6 (2 where Termote cannot read either). If the number noted first was yours, set it again
- [ ] `termote gate advise` says to raise, lower or keep the slots, or why it cannot tell yet, with the numbers behind it;
      `termote gate config get slots` is the same afterwards
- [ ] Once those three commands have ended, `termote gate caches` lists the caches of your tools with sizes;
      `termote gate caches clean` asks for each one, and
      Enter, Ctrl-C and Ctrl-D clean nothing

### Uninstall

- [ ] `termote uninstall` stops the service, removes the registration, the `termote` command,
      the install root and the uploaded images, but keeps the saved config and logs (prints both paths)
- [ ] `termote uninstall` removes `~/.cache/termote/start-prompts` and the skill `skills install`
      wrote (`~/.claude/skills/termote-orchestrator`), and leaves a folder of that name you made
- [ ] With a worktree from `agents start --worktree`, `termote uninstall` (and `--purge`) keeps
      `~/.termote/worktrees` and prints its path
- [ ] With `termote gate watch --detach` running, `termote uninstall` ends it and removes the gate folder in the
      state directory
- [ ] `termote uninstall --purge` also removes the config and the logs; the menu's Uninstall asks
- [ ] Windows: after `termote uninstall` exits, `%LOCALAPPDATA%\termote` holds only `state\`
      (nothing with `--purge`), and no "The system cannot find the path specified." is printed

### Link/Unlink

- [ ] `termote link` creates the command in `~/.local/bin` (added to PATH by the installer)
- [ ] `termote help` works after linking
- [ ] `termote unlink` removes the command

### Update

- [ ] `termote update` updates to the latest stable release (1.0 or later)
- [ ] `termote update --version X.Y.Z` pins to a specific version
- [ ] `termote update --force` reinstalls the current version
- [ ] In a terminal the download shows its percentage on one line; `termote update --force | cat` shows none
- [ ] Update preserves saved configuration (port, LAN, auth, mux, allowlist, Tailscale)
- [ ] A health check on the new version passing keeps it; a failing one switches `current` back
      to the previous version and restarts it
- [ ] Refuses to run from a git checkout, and for a binary not installed by the installer
- [ ] Without `--version`, refuses a release older than the running one (except from a
      pre-release); with `--version`, warns on downgrade; skips reinstall if already on target version
- [ ] Only the current and previous version are kept under `versions/`
- [ ] `termote update` typed inside a Termote pane still completes (it does not kill its own pane)

### Other CLI Commands

- [ ] `termote status` (alias `health`) reports what the running server answers
- [ ] `termote logs` shows service logs
- [ ] `termote logs client` shows the UI debug log (older `.1` file first), without lines older than 7 days; `termote logs clean` empties both
- [ ] `termote version` shows the installed version
- [ ] The binary the service runs is removed (such as a checkout that was deleted): `termote restart`, also with
      `--dry-run`, is refused naming `termote start`, and changes nothing
- [ ] A start that does not become healthy says why (what systemd reports) and shows only the log lines written
      since that start

---

## PWA Features

### Basic

- [ ] PWA loads without console errors
- [ ] Terminal connects via the `/api/mux/stream` WebSocket
- [ ] Terminal renders correctly
- [ ] Typing sends input to terminal
- [ ] Output displays in terminal
- [ ] Terminal colors match dark mode theme
- [ ] Terminal colors match light mode theme
- [ ] Theme switching does not reconnect the terminal
- [ ] Correct terminal theme applied after page reload (F5)
- [ ] Resizing the window/panel resizes the PTY (`stty size` inside the terminal matches)
- [ ] Killing the shell inside the terminal shows an exit frame and a way to reconnect
- [ ] Reconnect after a network drop resumes the same pane without losing scrollback that the
      backend still has buffered
- [ ] Desktop: Icon list displays correctly (no layout issues)
- [ ] About page looks good in dark mode
- [ ] "More" (⋯) menu opens from the header on mobile and desktop
- [ ] "Clear cache & reload" in the More menu works (unregisters SW, clears caches, removes the kept Files/Changes tabs and drafts, ends the session on the server, reloads)
- [ ] With sign-in on, "Log out" in the More menu opens the sign-in page, and the old session no longer works after it (reload asks to sign in again); without sign-in (`--no-auth`) the item is not shown
- [ ] Log out with open Files tabs, an unsaved draft, a hidden workspace, renamed tabs and a command history, then sign in again in the same browser: all of them are back; another tab of the app open meanwhile removes none of them
- [ ] "Log out and clear this device" (and "Clear cache & reload"): after signing in again the Files tabs, drafts, tab names, hidden workspaces and command history are gone, in every tab of the app; a tab left on the sign-in page by an earlier plain Log out has no Chat draft or review comment of before then once signed in again

### Connection Indicator

- [ ] Shows "connecting" state (yellow pulsing dot) on initial load
- [ ] Shows "connected" state (green dot, Wifi icon) when active
- [ ] Shows "disconnected" state (red dot, WifiOff icon) when the server stays unreachable for about 4 seconds
- [ ] `termote restart` shows "connecting" and then "connected", never "disconnected"
- [ ] Clickable when disconnected — triggers a reconnect

### Toast Notifications

- [ ] Toast appears for clipboard errors, paste failures, update availability
- [ ] Auto-dismisses after ~4 seconds
- [ ] Appears near the top (never covers the toolbar), coloured by status (info, success, warning, danger)

### Settings

- [ ] Settings opens from the More (⋯) menu: full-screen sheet on phone, two-column dialog with a group rail on desktop
- [ ] Groups present: Appearance, Sidebar & tabs, Chat, Terminal, Keyboard, Notifications, Files; under
      the Agents heading Usage; Data last, About after it with the welcome screen or tour
- [ ] Interface style (Neutral, Terminal, Native) applies at once and persists after reload
- [ ] Escape closes Settings, Help & gestures and About
- [ ] IME send behavior toggle works (Send text only / Send + Enter)
- [ ] Paste source toggle works (System clipboard / "tmux buffer" on tmux, "Session buffer" otherwise)
- [ ] Toolbar default expanded toggle works
- [ ] Context menu disable toggle works
- [ ] Session tabs visibility toggle works (desktop)
- [ ] Poll interval selector works (3s to 5m)
- [ ] Update checker button works
- [ ] Show welcome screen and Take the tour available (About)
- [ ] Language: Auto / English / Tiếng Việt, applies to the whole app at once (no reload), `<html lang>` follows
- [ ] A device saved with `language: 'vi'` from before shows the Vietnamese banner; Got it or Switch to English hides it for good; Auto in a Vietnamese browser shows none
- [ ] Clear history button works
- [ ] Preferences persist after page reload
- [ ] A row's hint is out of sight: resting the mouse on the row shows it in a card over the name, and the next
      row's card opens at once; Tab into the row shows it too; Escape closes the card, not Settings
- [ ] Phone: a tap on a row's name shows its hint under the name, a second tap hides it, and the keyboard stays
      down; searching for a word only the hint has shows that hint
- [ ] Desktop window 1280 px wide or more: the dialog is up to 1152×768; on a phone it still fills the screen

### LAN Network

Native with `--lan`.

- [ ] On a network not trusted, a banner under the top bar offers Trust this network, Turn LAN off and Later; with
      `--no-auth` and blocking off it is red and has no Later
- [ ] Trust this network hides it on every device; Later hides it in that tab, also after a reload, until the
      machine is on another network
- [ ] Settings → LAN network lists the trusted networks with the one in use marked; in a tab
      where Later was not chosen, Stop trusting brings the banner back
- [ ] From a phone, turning on Block other devices on unknown networks asks first when it may cut the phone off, and a
      connection cut by it is told as that, not as an error
- [ ] With blocking on, Trust this network says which subnet can connect, and so do Settings → LAN network and
      `termote network`, naming each one when the machine is on several; with blocking off none of them does
- [ ] Without `--lan`, in the container, on a view-only device: neither the banner nor the group
- [ ] Desktop app: turning LAN access on says the networks in use become trusted, and no banner follows

### Color mode and themes

- [ ] Light mode theme (GitHub-style light palette)
- [ ] Dark mode theme (Monokai-style dark palette)
- [ ] System mode (follows OS preference)
- [ ] Color mode (Light / Dark / System) in Settings → Appearance and the command palette, not in the More menu
- [ ] Each color mode works with each interface style
- [ ] A theme picked under Settings → Appearance → Dark theme colors the app, the terminal and code at once in dark mode
      only; Follow style brings the style's colors back
- [ ] On a phone the theme of the mode not on screen is folded to its name, and opens with a tap
- [ ] Your themes: the sample, edited, imports through the preview, is used at once and after a reload; a wrong
      color names its field; the same name asks to replace; deleting it brings Follow style back
- [ ] With reduced motion enabled in the OS, animations are off
- [ ] Color mode and themes persist after reload

### Install/Offline

- [ ] PWA installable to homescreen (mobile/desktop)
- [ ] Service worker registered
- [ ] Offline mode shows cached shell

### Help & Documentation

- [ ] Help modal opens with its tabs: Shortcuts, Toolbar and tmux on a desktop; Gestures too on a touch screen
- [ ] Gestures tab shows swipe/pinch/long-press actions
- [ ] Toolbar tab shows all keyboard buttons and combos
- [ ] tmux tab shows window/pane/copy-mode commands
- [ ] Shortcuts is the first tab on a desktop and comes after Gestures on a touch screen; its filter finds a
      shortcut by name or key, and "Change keys in Settings" opens Settings → Shortcuts
- [ ] A command given another key in Settings is marked "changed" there, with its default key
- [ ] `?` opens the help outside the terminal and text boxes; in the terminal it types `?`

### About

- [ ] Version, author, license displayed
- [ ] GitHub, changelog, issues links work
- [ ] Sponsor links (MoMo, GitHub Sponsors, Buy Me a Coffee)

### UI Debug Mode

- [ ] Seven quick taps on the version in About turn it on (a native server, a device that may write); `?debug-ui` too, and leaves the address
- [ ] The `DBG` mark sits at the terminal's left edge, halfway down, over no button (phone portrait and landscape, desktop)
- [ ] The `DBG` mark shows the time left (2:00 right after extending); its menu extends it to 2 hours from now, shows the numbers over the page, turns it off
- [ ] A reload and a closed tab opened again keep it on; it turns off by itself after 2 hours
- [ ] `termote logs client` shows a line per event (visible part resized/scrolled, keyboard shown/hidden, focus into a field), with the server's version, pid and the page id
- [ ] A view-only device, and a server in a container, do not offer it; `?debug-ui` there turns it off with the reason

---

## Session Management (3 levels: group → tab → pane)

### Session Sidebar (groups)

- [ ] Desktop: sidebar shown; mobile: the header session chip ("Open sessions menu") opens the sessions list as a bottom sheet with "New session"
- [ ] Sidebar scrollable when many groups exist
- [ ] Sidebar collapse/expand toggle works (desktop)
- [ ] Collapsed sidebar shows icons only with tooltips (desktop)
- [ ] Create new session (tab) works
- [ ] Edit session name works
- [ ] Edit session icon via icon picker (emoji)
- [ ] Edit session description works
- [ ] Delete session works
- [ ] Clicking session switches terminal
- [ ] Active session highlighted in sidebar
- [ ] Sessions persist after page refresh
- [ ] Double-click to edit session (desktop)
- [ ] With `caps.groups`: every group has a header with a ⋯ menu, a single tmux session included
- [ ] "New tmux session" (tmux) / "New workspace" (Herdr) opens a dialog; a name and an absolute
      directory create it there (`tmux ls`, `herdr workspace list`), and its first tab shows
- [ ] The dialog says why it refused (relative or missing directory, a file, a name taken) and keeps
      what was typed; an empty directory starts in the home directory
- [ ] A name with `#(…)` or `#{…}` shows as typed in `tmux ls` and runs nothing
- [ ] Rename in the ⋯ menu edits the name in place; tmux's default session has no Rename
- [ ] Close asks first with the number of tabs; for tmux's default session it says a new, empty one
      starts and other devices are disconnected, and they reconnect to it
- [ ] Closing the group on screen shows the first group left
- [ ] Herdr: closing a workspace with worktrees shows "remove them first, or close it in Herdr"
- [ ] tmux: a session started outside Termote (`tmux new -s x`) shows as a group and can be closed

### Reordering (tmux 3.2+, Herdr 0.8.0+ on Linux/macOS)

Run Herdr on a throwaway socket and `HOME`, never your live Herdr.

- [ ] Desktop: drag a tab row above or below another of its group; a 2 px line shows where it
      lands; `tmux list-windows` (or Herdr's tab bar) shows the new order; a click still selects
- [ ] Desktop: Alt+↑/Alt+↓ on a focused tab row moves it; focus stays on the same row
- [ ] Desktop: drag a tab in the header row past another; the tab slides along the tab bar only
      (dragging down over the page keeps it in the bar), the tabs it passes slide aside to make
      room, it stays in its new place once dropped and the sidebar shows the same new order; Esc
      puts it back; a click still selects;
      view-only, or tmux older than 3.2, the header tabs do not drag
- [ ] Phone (390×844): Move up/Move down in the "Current session" ⋯ menu move the tab on screen,
      disabled at the ends of its group; swipe still reveals Edit/Delete
- [ ] Herdr: Move up/Move down in a workspace's ⋯ menu (disabled at the ends) and dragging its
      header move it; Herdr's sidebar agrees
- [ ] Herdr: a tab reordered in Herdr itself shows in the same order in Termote
- [ ] Herdr worktree group: the repository's workspace moves with its worktrees; a linked worktree
      has no Move and its route answers 409 `linked_worktree`
- [ ] Herdr worktree group: each linked worktree shows indented right under its repository's
      workspace, even one opened after other workspaces; with the repository's workspace closed
      its worktrees stay together, not indented
- [ ] Herdr worktree group: collapsing the repository's workspace hides its worktrees too, its
      badge showing the heaviest status among them; dragging a workspace after it draws the line
      below its last worktree
- [ ] Herdr restarted: the order is kept
- [ ] No reorder control while the agent filter or "blocked first" is on, nor on tmux older than
      3.2, psmux (Windows), Herdr older than 0.8.0 or Herdr on Windows; tmux sessions have no Move
- [ ] With the agent filter or "blocked first" on: the "Current session" row (phone) and a group's
      ⋯ menu say what to turn off to reorder; nothing said where the backend cannot reorder
- [ ] Search (desktop sidebar, phone sheet): the magnifier opens a focused box (no magnifier with a
      single session); typing part of a name, a description, a group, an agent or a process keeps
      the matches, any case and without diacritics; a collapsed group with a match opens and folds
      again once cleared; dragging and Move are off while searching and the ⋯ menu says "Clear the
      search…"; Enter opens the first match, ↓ moves to it (desktop); Esc clears, then closes
- [ ] Search with the agent filter on: a session must match both; "No sessions match" → Show all
      clears both
- [ ] Phone: the sessions sheet opens without the box and never raises the keyboard by itself; it
      opens on the whole list after a search
- [ ] tmux: a Chat draft and an attached image in one window stay with it when another window is
      moved across it, on a second open device too; an open Edit form stays on its window
- [ ] tmux: closing a tab whose id another device's move shifted says "The tab changed; try
      again" and closes nothing
- [ ] psmux: whether `tmux display-message -p '#{window_id}'` prints `@N` (record it here)

### Worktrees (Herdr 0.9.2+)

Run against a Herdr of its own (`HERDR_SOCKET_PATH`, `HOME` and XDG dirs under a temp dir; on
Windows also `USERPROFILE` and `APPDATA`), or on a repo you can throw away. Last checked on
Windows 11 (26200) with Herdr 0.9.4 (#395).

- [ ] A workspace's ⋯ menu has New worktree and Open worktree, Windows included (Herdr, psmux,
      herdr-core); Herdr 0.9.1 has neither (`caps.worktrees` false)
- [ ] Windows, psmux or herdr-core: Remove worktree while an editor outside Termote holds a file
      in it says a program still has a file open, deletes nothing (`git worktree list` still has
      it); closing the editor and removing again deletes the folder
- [ ] New worktree from Current HEAD and from another base: the workspace appears, is selected and
      its header shows the branch, on a phone (390×844) and on desktop
- [ ] Typing an existing branch hides the base ("Checks out the existing branch") and checks it
      out; an invalid name (`-x`, a bidi or zero-width character) is pointed out before sending
- [ ] Open worktree lists only linked worktrees; a closed one opens, an open one is selected
- [ ] Remove worktree (linked worktrees only) names the branch and path; a clean one goes, a
      dirty one asks a second time and Cancel keeps its files; the branch is kept
- [ ] Remove after another client changed the worktree says "This worktree changed; look again"
      and removes nothing
- [ ] After a Herdr server restart, the branch labels and Remove are still offered
- [ ] A slow repo (`strace -e inject`, a network mount) does not slow the sidebar

### Session Tabs (Desktop)

- [ ] Tabs share the header row when the setting is enabled
- [ ] Tabs scroll into view when switching
- [ ] Clicking tab switches session
- [ ] Active tab highlighted

### Pane Strip (multi-pane tabs, Herdr only)

- [ ] Pane strip is hidden for a tab with a single pane
- [ ] Pane strip appears for a tab with more than one pane, with an agent-status badge per pane
- [ ] Selecting a pane switches the stream without changing the Herdr desktop's focus
- [ ] The X next to a pane asks "Close pane?"; Cancel keeps it, "Close pane" closes only that pane
- [ ] Closing the streamed pane switches the stream to another pane of the same tab

### Deep Links

- [ ] `<base>/#/s/<group>/<tab>` opens that session after load
- [ ] Unknown ID keeps the current session and shows a toast
- [ ] Opening a link never sends keys or creates/closes a session
- [ ] Switching session/tab/pane updates the address without new history entries
- [ ] "Copy link" in the More menu copies the current link

### Agent Notifications

Use a production build (the service worker is off in `pnpm dev`) and a pane running Claude Code.

- [ ] Settings → Notifications → "Notify when an agent needs me": turning it on asks for permission;
      denied reads "Blocked in browser settings" and stays off
- [ ] Desktop Chrome, tab in the background: a permission dialog raises one "Agent needs you";
      clicking it focuses the tab on that pane
- [ ] A finished turn raises "Agent finished"; without push (an older server), the pane on
      screen in a focused window raises none; with push it raises one, replacing any earlier one
      for that pane
- [ ] Android Chrome (installed app), PWA closed: a dialog raises a push; tapping it opens the pane
- [ ] A tab nobody named, running Claude Code or Codex: the page's notification and a push name it by the
      conversation's title, as the tab bar does; hide its workspace, and both show the tab's own name (such as
      its number), never the title
- [ ] Desktop Chrome and Firefox, every Termote tab closed: a push arrives
- [ ] iPhone/iPad Home Screen app (iOS 16.4+): turning it on subscribes, a push arrives with the
      app closed; Safari shows the Home Screen hint instead
- [ ] A subscription revoked in the browser: the next push gets 410 and the server drops it
- [ ] `termote start --fresh`: no push reaches any device until it signs in again
- [ ] Log out: no more pushes to that device
- [ ] With a subscription and no page open, `tmux kill-session -t main`: `main` is not recreated
- [ ] `ls -l ~/.local/state/termote/push`: 0600 files in a 0700 dir

### Alerts to Another Service

Use a private channel or topic: the messages carry the names of the machine, workspaces, tabs and panes.

- [ ] Settings → Notifications → **Also send to**: pick ntfy, Slack, Discord, Telegram or JSON; the warning about
      the names shows, and once saved **Send a test** arrives
- [ ] With every Termote page closed, a permission dialog sends `<machine> · <workspace> › <tab> › claude: asks
      for permission`, without what it asks for; a tab nobody named goes by its own name (such as its number),
      never by the conversation's title
- [ ] "Finished turns" (Off / Long turns / Always) and the job alerts each stop when switched off
- [ ] **Link to the pane** on, saved from the LAN or Tailscale address: the link in the message opens that pane
      on another device; saved from `127.0.0.1` or the desktop app, Settings says the links do not work elsewhere
- [ ] After saving, the URL or token never shows again, only its host (`…` for Telegram)
- [ ] A wrong URL: **Send a test** fails, and Settings shows the last failure without the URL
- [ ] Choosing Off asks "Stop sending alerts?" and removes the destination; so does revoking the device that
      saved it, or a new password

### Agent Overview

Open it from the sidebar's grid button (desktop) or the view menu's "Agent overview" (phone).

- [ ] `#/overview` opens it over the panes; a reload keeps it; Esc, its close button, Back or
      picking a session leaves it; Copy link copies `#/overview`
- [ ] One card per pane running an agent, in every group: blocked first, then working, done, idle,
      the longest in its state first; the time matches on two devices with clocks set apart
- [ ] A Claude card shows its last message, branch and changed files, and its context share, tokens
      and model, on psmux too
- [ ] Claude Code on Opus 5.5 with no `--model`: the card's window is 1M, no `~`; after
      `/model claude-sonnet-4-6` it turns 200k, after `/model claude-sonnet-4-6[1m]` 1M again; the
      share matches the status line and `/context`
- [ ] A Codex card's share matches Codex's own "% context left" (100 minus it, within 1%)
- [ ] With a Codex pane on a ChatGPT plan, the Accounts strip shows its 5h and 7d windows, when each
      resets and "updated N min ago"; dimmed after 30 minutes; gone with no Codex pane
- [ ] The header chip shows `ctx N%` for a pane running an agent (and the fullest Codex window), only
      the fuller part on a phone, nothing on a plain shell; it opens the overview with focus on that pane's card, bordered in
      accent until focus leaves it; Settings →
      "Agent usage in the header" off hides it
- [ ] tmux/psmux: the note "Only the active pane of each window is tracked"; Herdr and Zellij: none
- [ ] A Claude card opens its Chat view (also in another group); its terminal button opens the
      terminal; a card of an agent without Chat opens the terminal
- [ ] The filter counts agents and does not change the sidebar's
- [ ] The overview's magnifier narrows the cards (tab, group, pane, agent, process) with the filter;
      Enter opens the first card, Esc clears the box and the overview stays; the Needs you queue
      is not searched
- [ ] Two Claude Code sessions asking for permission: "Needs you" shows the one waiting longest;
      tapping "Yes" twice in a row answers only it; "Answered" waits for Next, which shows the other
- [ ] A wizard (several tabs): answering a tab is no answer yet; Submit is
- [ ] Skip moves on; "Show again" brings skipped dialogs back
- [ ] View only: the dialog shows without buttons and says why
- [ ] Zellij: a dialog of a pane with no stream open is answered; the tab the terminal shows keeps
      its size
- [ ] A working agent quiet past Settings → "Stuck agent" (default 10 min) gets the hourglass line;
      it goes once the agent writes again; never while a subagent of it still writes
- [ ] Opening the overview leaves the Changes view as fast as before (20 repos open)
- [ ] History on a card: the strip of the last hour matches the Activity log for that agent; after
      moving its tmux window (or renaming its Zellij session from Termote) the strip is still its own
- [ ] A Claude Code session running 2-3 background subagents: History lists them `running` until each
      ends, then `done` within 3 s; one inside another is indented under it; closed, the button says
      "2 subagents, 1 running"
- [ ] With reduced motion on (OS setting), nothing in History moves
- [ ] Activity: newest first, the filter keeps only changes to that status; a row opens its pane, a row
      of a closed window does nothing; a column beside the cards on a wide screen, a sheet on a phone
      (360 px, no sideways scroll)

### Orchestrator

Native server (Linux or macOS), two or more panes running Claude Code or Codex, one of them the
orchestrator.

- [ ] `termote skills install` installs the skill for Claude Code and Codex; `skills status` shows it;
      `skills uninstall` removes it. From the termote-plugins marketplace instead (Claude Code
      `/plugin marketplace add lamngockhuong/termote-plugins`, `/plugin install termote@termote`;
      Codex `codex plugin marketplace add ...`, `codex plugin add termote@termote`) the skill loads too
- [ ] After `termote update` (or `brew upgrade termote && termote restart`) to a version with another
      skill, `skills status` says that the installed one matches; one you edited is left as it is, and
      the update names `termote skills install`
- [ ] An empty Plan tab's hint, and its **?** button, show the install lines, each copied by its button
- [ ] Asked to give a task to an agent in a new worktree, the orchestrator runs `agents start
      --worktree ... --job`: the job shows in the Plan, its card names the agent, pane and branch
- [ ] On Windows, `agents start --kind codex` (no prompt), then `agents send <pane> -` once its input
      box shows: Codex takes the message and `job set <id> --pane <pane> --state active` then works;
      while it shows hooks to review, `send` is refused (`input_not_ready`) and nothing is typed
- [ ] `job add --priority high --after <job>`: the card shows the high mark and **Waits on 1**; `jobs
      --ready` leaves it out until that job is done; making the first job wait on the second is
      refused (`job_cycle`)
- [ ] Hovering the waiting job's **Waits on 1** chip names the first job; the first job's card shows
      **Unlocks 1 job** naming the waiting one
- [ ] **Graph** above the Plan draws the two jobs as a chain, left to right, with an edge between;
      a job with no dependency is only counted below, with a **Columns** link back. Tapping a node opens
      its details; after a reload the Plan is still on **Graph**
- [ ] At 390px wide the graph is an indented outline; a job waiting on two jobs shows once, then
      _see above_; the page scrolls normally over it
- [ ] A job of a hidden workspace in a chain shows as **Hidden**, never its title
- [ ] In a repository with `gh` signed in, **New job**, pick its workspace, **From issue**: the open
      issues list; picking one an outsider wrote fills the title with `Issue owner/repo#n`, one a
      member wrote with its title; the job's details link the issue
- [ ] `job add --issue <n> --workspace <id>`, then `agents start --workspace <id> --kind claude --job
      <id>`: the agent's first message is the sentence about the issue (`gh issue view`, `Closes
      owner/repo#n`); once its pull request says `Closes`, the details say it closes the issue
- [ ] An agent of a job on a permission dialog: its job moves to **Waiting for you**
- [ ] **Copy ID** in a job's details copies its id
- [ ] `ask add --text 'Merge now?' --choice Yes --choice Later --job <id>` prints `Q1`: the overview
      button shows the count (a dot on the phone's view menu), the Plan's "Waiting on you" and the
      orchestrator's chat list it
- [ ] Answering with a choice types `Q1 answered in the PWA (choice 1): ...` into the orchestrator's
      input box; with a draft in that box the answer is kept and listed as on its way, then typed in
      once the draft is gone and the agent is at rest
- [ ] **Dismiss** types `Q1 dismissed in the PWA: ...` the same way; `agents wait --mine` reports it
      once
- [ ] `ask add --job <id> --review <file>` for a job with a worktree: the card lists the file, opens it
      read only, and **Request changes** with a note types `Q1 was answered in the PWA; run termote
      agents ask close Q1`, whose output is `changes requested: <note>`; editing the file before
      answering makes the card name it as changed and show it again; a job to do with an open question shows **Waits on you** and `start --job` refuses it
- [ ] A view-only device sees how many questions wait and their ids, never their text
- [ ] A machine open through Machines shows its Plan tab; its questions are answered and dismissed
      from there
- [ ] A job whose branch has a pull request: its card shows the pull request chip; `job ci <id>
      --refresh` reads it again; a failed check sent from the details arrives in the agent's input
- [ ] A review asking for changes on that pull request's latest commit shows in the job's details with
      its author, sends a push, and **Send the new reviews to the agent** pastes the number and the `gh`
      commands, never the review's text or author
- [ ] `job finish <id> --close --remove-worktree` is refused while the worktree has uncommitted
      changes or unpushed commits; once pushed it closes the tab, removes the worktree and the job
      is done
- [ ] A worktree made with `git worktree add`, with an uncommitted file: `agents start --worktree <its branch>
      --base main` says on stderr that `--base` is not used and starts the agent there; `job finish <id>
      --close --remove-worktree` is refused, `job finish <id> --close` closes the tab and its workspace, and
      the folder, the file and the branch stay
- [ ] **Finish and clean up** in the details of a job whose agent's tab nobody named: the dialog names the tab by
      the conversation's title, as the tab bar does, on a machine open through Machines too
- [ ] **Finish and clean up** in the details of a job in review that opened a worktree another job made, that job
      finished or not: the dialog names the worktree that stays, the tab closes, and the folder, its uncommitted
      files and the branch stay
- [ ] The worktree's workspace has a second tab, a shell at its prompt: `job finish` is refused naming
      it and its key; again with `--close-tabs <key>` it closes both tabs and removes the worktree.
      Instead of `--close-tabs`, **Review tabs** in the job's details confirms the same tabs. With
      `sleep 600` in that tab it is refused and nothing closes
- [ ] Two Claude Code workers in worktrees of a throwaway repository, started with a prompt that lets one
      message the other: a question sent with `SendMessage` is answered; a message asking to delete a file is
      refused and told to the user; between bypass and auto the message is held, and nobody but you approves it
- [ ] `jobs prune --dry-run` lists finished jobs only, and removes nothing
- [ ] herdr-core (`--mux hc`, Linux or macOS): an agent's `agents list --json` names its own pane as
      `self`, and `job finish` from that pane is not refused for an unknown pane
- [ ] `job export <id> --out jobs.json` writes jobs to do only, in a 0600 file, and refuses to overwrite one;
      `job import jobs.json --workspace <id> --dry-run` on another computer shows the prompts and adds nothing;
      without `--dry-run` the jobs are in its Plan, and a second import skips them

### Automation, Schedules and Pull Request Triggers

Native server, a git repository open as a workspace, a browser signed in with the password or a full device.

- [ ] Settings → Automation is off at first: an approved job stays in To do
- [ ] `job add` with `--kind claude --worktree <branch>`: the job's details show **Run on its own** with the agent,
      the mode, the worktree and the start of the prompt, and wait for **Approve**; `jobs --auto` lists the job
- [ ] Approve, then turn Automation on: within a minute the worktree is made, a tab opens without taking the
      focus, the agent starts and gets the prompt; a second approved job starts at least a minute later
- [ ] Changing the prompt of an approved job: "Changed since you approved it. Approve it again", and it does not
      start
- [ ] A mode that loosens the permissions shows the warning that a worktree is no boundary
- [ ] "Below CPU %" set under the CPU use now: Settings says `Waiting: CPU is at …%` and no job starts
- [ ] The agent asks to trust the folder: the start waits; closing that dialog stops the job until **Try again**
- [ ] A start that fails 3 times in a row stops the job with **Try again**, and a push says so
- [ ] The run shows "Termote's note to the agent", folded and read only; the agent asks its questions with
      `termote agents ask add`, not on its screen
- [ ] `termote agents automation off` turns it off; agents already running go on, and no command turns it on
- [ ] Approve a job without a worktree, then `cd` one pane of its workspace to another folder: its card says "Cannot
      start yet" with the reason and what to do, and so does `termote agents job show <id>`; the same with every pane
      in another folder, and with the workspace closed. Undone, the card no longer says it and the job starts
- [ ] A start that fails (the agent's command not on the PATH) shows "Start failed" with the reason on the job's card
- [ ] Container mode: Settings → Automation says it runs on a native server only
- [ ] Plan → **Schedules** → New schedule: `*/5 * * * *` previews the next five runs in the time zone picked, a
      bad expression says why; **Save and approve**, and the next run adds a job titled with its date and time
- [ ] The job of the last run still to do or under way: the next run is skipped, with a push for the first one
- [ ] Stop the server over a run's time by more than 2 minutes: no job is made, the Plan says a run was missed,
      **Run now** makes one job and **Skip** none
- [ ] `termote agents schedule propose <json>`: the proposal waits in the Plan and nothing runs until it is saved
- [ ] **Pull request triggers** → New trigger (needs `gh` signed in): name the authors and the base branch; the
      preview fills `{pr}`, `{head7}` and the other variables; an unknown `{name}` is refused; Bypass is not offered
- [ ] A new pull request by a named author into that base adds the job `<title> · PR #<n>`, whose worktree branch
      ends in `-pr<n>-r1-…`; one by another author, one into another base, and a draft add none
- [ ] A new commit on it, left alone for the quiet minutes once the first round is over: a job for round 2;
      Termote itself posts nothing on the pull request
- [ ] The same trigger with a **reviewer**: the form shows their account and saves only then; a pull request asking
      nobody, or only a team they are in, adds no job, and adds one at the next read once they are asked directly;
      after their review is in, a new commit still gets its round
- [ ] A trigger with reviewers on a machine with an older Termote: the form, and `trigger propose --machine`, say to
      update it, and nothing is saved there
- [ ] `termote agents trigger propose <json>`: it waits under **Draft triggers** with the pane it came from; an unknown
      `{name}`, a base GitHub does not have or an eleventh one is refused; nothing runs
- [ ] **Review** on a draft: the form is filled in, shows the GitHub account of each login, and saves only once it does;
      **See matching pull requests** lists the open ones and adds no job; saving turns the draft into a trigger

### Machines

Another Termote added with `termote machine add <alias>`.

- [ ] Opening a machine in the sidebar, then this one again: the page cross-fades with no blank page, and the list
      of machines is there from the first frame; with reduced motion on there is no fade
- [ ] Stop the machine's Termote: the sidebar shows **Retry** under it; start it, Retry: "Retrying…", then online
      at once. A view-only device sees no Retry
- [ ] A machine left offline: `termote logs` gets `machine <label>: still …` with ssh's reason, at most every 10
      minutes
- [ ] `termote machine ssh-hosts` lists the `Host` names of `~/.ssh/config` not added yet, without patterns such as
      `*.lan`
- [ ] With a machine open, Settings → Automation names it and asks before turning it on; approving a job there
      starts the agent on that machine
- [ ] The machine's schedules, proposals, missed runs and triggers show in its Plan; the forms name the machine, and
      a saved schedule is in `termote agents schedule list` there
- [ ] `termote agents --machine <m> schedule propose --workspace <id> <json>` shows in that machine's Plan as
      proposed from another Termote; so does `trigger propose`, under **Draft triggers on <machine>**
- [ ] A review's files on a machine open in the card, and the bar of a proposed worktree setup names the machine
- [ ] Settings → About with a machine open shows its terminal backend, and updates it in a tab there
- [ ] A machine on an older Termote: a notice to update it, without **Approve**

### Host Stats

- [ ] Header shows the Host chip, one value behind an icon on every screen: a gauge with the higher
      of CPU and RAM, or the battery when it is the worst part; hovering it shows every value
      (`Host: CPU 23%, RAM 61%, battery 84%`), and the session tabs keep their room
- [ ] Phone: the Host, agent usage and plan limits chips are one gauge button, its dot coloured by
      the fullest; tap it for a popover inside the screen with a Host row (opens the Host sheet), a
      This pane row (opens the overview on its card) and the plan limits; the ⋯ menu stays whole
- [ ] Tap the chip: the Host sheet shows the scope ("This machine"), CPU and memory lines filling
      from the right over 15 minutes, load 1/5/15, and meters for memory, swap (when there is
      some), disk and battery
- [ ] macOS: numbers within a few % of Activity Monitor, memory marked approximate (`~`), battery
      matches the menu bar (charging, time left)
- [ ] Linux: memory and swap agree with `free -b`, disk with `df ~`, load with `/proc/loadavg`
- [ ] Windows: CPU and memory agree with Task Manager, no load average, battery shown on a laptop
- [ ] WSL: scope "WSL virtual machine", a "Linux disk (virtual)" and a "Windows drive C:" meter; the
      battery shows when `ls /sys/class/power_supply` lists one, else no battery meter
- [ ] Container mode: scope "Container" with its note, no battery; with a 2 GB memory limit on
      the container (`podman update --memory 2g <name>`, or `docker update`) memory reads "Memory · container limit" of 2 GB and
      `termote status` shows `RAM n% (x/2 GB limit)`
- [ ] CPU above 80% or memory above 80% turns the chip amber, 95% red; a battery at 20% or less
      while discharging turns it amber, 10% red
- [ ] Settings > Sidebar & tabs > **Host stats in the header** off: the chip goes and no
      `/api/mux/system` request is sent
- [ ] A view-only device sees the chip and the sheet
- [ ] `termote status` prints a `Host:` line; `termote status --json` has a `system` object

### Fullscreen (Desktop)

- [ ] Fullscreen button visible in header (desktop only)
- [ ] Click toggles fullscreen mode
- [ ] Icon changes between Maximize/Minimize
- [ ] Esc/F11 exits fullscreen and syncs button state
- [ ] Button hidden where fullscreen is unavailable (iPhone landscape, or `document.fullscreenEnabled` false)

### Session Actions (Mobile)

- [ ] Edit/Delete buttons hidden by default
- [ ] Swipe left/right on session item reveals Edit/Delete buttons
- [ ] iPad (desktop sidebar, touch): swipe left/right on a sidebar row reveals Delete/Edit; a tap on
      an open row only closes it; a trackpad click still selects; long-press drag still reorders
- [ ] With `caps.reorderTabs`: Move up/Move down in the "Current session" ⋯ menu
- [ ] Phone: the "Current session" row and the agent filter stay pinned under the title while the
      list scrolls

### Sessions via API

- [ ] Sessions listed via API: `curl 127.0.0.1:7680/api/mux/snapshot`
- [ ] Switch session via API works
- [ ] `POST /api/mux/tabs/<id>/move {"index":0}` answers `{ok, id}` (the new id on tmux);
      `{"index":99}` → 400 `invalid_index`; a group move on tmux → 501 `unsupported`
- [ ] `DELETE /api/mux/tabs/<id>?key=<another window's @N>` → 409 `changed`, nothing closed
- [ ] Session state persists across terminal reconnects

---

### herdr-core (hc)

Linux or macOS, `termote start --mux hc` with hc 0.1.23, the herdr app closed.

- [ ] A core where the herdr app never ran: New workspace takes the name typed; Split right, then
      Split down on the new pane: three panes, the third below the second, in the layout view
- [ ] Zoom, Swap with next pane, Resize left and Rename pane work and survive a reload and
      `hc server restart` (the layout comes back the same); `hc doc get herdr-app` is still empty
- [ ] Open the herdr app on that core: Termote keeps its own layout. Settings → Terminal → **Layout
      source** → herdr-app: without a reload Termote follows the app's layout, the Pane menu offers only
      Split right, Split down and Close pane, and renaming a group shows in the app; back to Termote:
      the earlier layout comes back, not made again
- [ ] A core where the herdr app ran once and left its layout (`hc doc get herdr-app` not empty) and
      `hc doc get termote-layout` is empty (the machine of the report): Termote starts from the app's
      names, order and splits; a new tab is named at once, then renames, moves and splits;
      `hc doc get herdr-app` is unchanged
- [ ] `--no-auth --allow-hc-no-auth`: Layout source shows, greyed out, with the line saying it changes
      only from a signed-in browser or a paired device; a view-only device does not see it
- [ ] With the latest herdr app, in herdr-app's mode: (a) the app closed, a new named tab from the PWA;
      after 15 s open the app: the tab is in its space with its name, its pane not doubled; (b) the app
      open, a new tab from the PWA while dragging a tab in the app around the 15th second: nothing the
      app did is lost, no "Layout changed elsewhere"; (c) renames and reordering from both sides show on
      both
- [ ] In a pane, `hc run --bg -- sleep 300`: a tab right after the pane's tab; from another shell,
      `hc run --bg --no-parent`: under **Other terminals**; both rename and close; neither splits
- [ ] A blocked agent (`bash -c "printf '\033]7501;state=blocked:app=codex:kind=permission:progress=60:msg=QWxsb3c=\033\\\\'; sleep 60"`):
      the overview shows "Needs permission", the quoted reason "Allow" and 60%; a view-only device
      sees only the status
- [ ] Two computers on one tab of Termote's own layout: the last one to type or click sizes the panes
- [ ] Settings → Terminal → **Restore screen after a lost terminal**: shows the config.toml path;
      opening Settings changes nothing; on writes `restore_screen = true` there, off writes `false`;
      a broken config.toml greys the switch out and is left as it is

## Chat View (Claude Code, Codex)

Run on tmux (Linux/macOS), psmux (Windows) and Herdr (`herdr integration install claude` done).

### Availability

- [ ] A tab running `claude` shows the Terminal/Chat switcher; a tab without it does not
- [ ] Quitting Claude Code hides the switcher and returns to the terminal
- [ ] Phone: the header shows one view button (current view's icon) instead of tabs; it opens a
      menu of views with the current one checked, and the session name keeps its room
- [ ] tmux window split in two: the chat follows the pane with focus; switching focus mid-way
      never sends a message to the shell pane

### History

- [ ] The whole conversation shows: user messages (with a note for an attached image), markdown
      replies, tool calls collapsed with their result
- [ ] A new turn appears within 2 seconds; scrolling up keeps the position while new entries arrive
- [ ] An image in a reply shows as a text link and loads nothing (no request to another origin in
      the browser's network panel)
- [ ] `/clear` or `/resume` in the terminal: the chat switches to the new transcript within 2 seconds,
      without mixing the two
- [ ] Claude Code running 2-3 background subagents: a strip above the composer says
      `3 subagents running` and lists each with its type, description, last tool, time (counting up
      each second) and `↓ 30k tokens` close to the terminal's count; one folds the strip on a tap and
      the strip goes once the last one ends
- [ ] Stop those subagents with ctrl+x ctrl+k (twice) in Claude Code: within 3 s the strip goes,
      History marks each `stopped` and the card is no longer kept busy by them
- [ ] Claude Code's progress updates between tool calls (marked `· summary` in the terminal) show as messages, not
      folded under the steps
- [ ] Settings → Chat → **Show the reply being written** (off at first): while Claude Code writes, a dashed
      `✦ Claude Code is writing…` box shows the text of the terminal, also for a reply taller than the pane and with
      messages queued; it goes once the reply is in the conversation
- [ ] Settings → Chat → **Chat layout**: Cards and Bubbles change the look at once and keep the chat width; Bubbles
      titles each step; Classic looks as before

### Sending

- [ ] A multi-line message (with Vietnamese text) reaches Claude Code verbatim, as one turn
- [ ] While Claude Code works, a message is queued (a dashed `Queued` bubble at the end of the
      Chat view, "Press up to edit queued messages" in the terminal) and Claude Code reads it when
      it is ready; the bubble goes once the message shows in the conversation. A message queued
      from the terminal or `termote agents send` shows as a bubble too
- [ ] A dialog is open or the input box holds a draft: sending is refused with `input not ready`
      and the pane gets no key
- [ ] A message typed before `/clear` in another client is refused and the composer says the
      conversation changed
- [ ] `/` at the start of the message lists the commands (`/exit` first, then built-ins, the
      project's and the user's commands and skills with their tags); typing filters; tap, Enter
      or Tab fills `/name` without sending; arrows move, Escape or a space closes the list, and
      typing more of the name opens it again
- [ ] After `/name` and a space, for a skill with a long `argument-hint` (wider than a phone), its arguments show
      in grey after the name, over several lines on a phone; typing one hides them, and they are not sent
- [ ] `/` at the start of a later word (`ship it /rev`) lists only the custom commands and skills;
      a pick replaces that word; `see /usr/bin` opens no list
- [ ] On a phone the list sits above the keyboard and scrolls; each row is easy to tap
- [ ] `/model` (marked "opens in Terminal") is sent and the terminal shows its picker
- [ ] `/exit` asks first; Cancel sends nothing, Exit ends Claude Code and the app returns to the
      terminal
- [ ] (Once a view-only role exists, #236) view-only mode shows no composer and no answer
      buttons; until then this is covered by unit tests only

### Dialogs

- [ ] A permission dialog shows a card; each button picks that option, Cancel sends Escape
- [ ] A single-choice `AskUserQuestion` (≤ 9 options) shows buttons that pick the right option;
      "Type something" is an "Other…" button instead
- [ ] "Chat about this" has a button and returns Claude Code to the input box
- [ ] A wizard of single-choice questions is answered to the end, one card per tab: the step row
      marks the tab open and the tabs answered, and the Submit tab's "Submit answers" sends it
- [ ] Moving to another tab in the terminal (or answering on another device) before tapping
      sends nothing; the card shows the tab now open
- [ ] Tapping another step opens that tab (also backwards, and straight to Submit); a step that
      lands on another screen stops and the card shows it
- [ ] A multiSelect question or tab shows toggles: each tap ticks or unticks one option, "Next"
      moves on with the options kept and marks the tab answered
- [ ] "Other…" opens a field: a Vietnamese answer sent from it reaches Claude Code as the answer
      (single question), or moves a wizard to its next tab; Cancel closes the field, the dialog stays
- [ ] On a multiSelect tab, "Other…" adds the text as a ticked option that its button unticks;
      "Next" then moves on with it
- [ ] With the pointer on "Type something" in the terminal (or text typed into it and the pointer
      still there) the card is read-only; text typed there and left has no "Other…" button
- [ ] Moving the pointer in the terminal between opening "Other…" and Send sends nothing
      or stops before typing; the card shows the dialog now on screen
- [ ] Skipping a multiSelect tab with a step leaves it unanswered (Submit warns)
- [ ] A question whose options have previews shows one button per option (no preview text in
      the labels, no "Chat about this" button); a tap picks the option
- [ ] On a phone, a tall dialog card stays steady (the pane does not shrink under the Chat view)
- [ ] Two devices answer the same dialog: only one answer reaches the pane
- [ ] "Open terminal" switches to the terminal; the stream is still connected (no reconnect)
- [ ] A Claude Code menu over an idle input box ("Teach auto mode about your environment?") shows as a card and the
      agent as waiting; `termote agents send` is refused naming the menu; "Don't show again" is not taken from the CLI
- [ ] A message Claude Code holds from another session (two sessions in different permission modes, one sends the other a
      message) shows as a card with the sender, the message and two buttons, at a wide and a narrow pane; the agent shows
      as waiting and an alert goes out; Deny and Deliver each do what they say; `termote agents answer` shows no word of the
      message and is refused option 2
- [ ] The same message held twice: after Deny (and after Deliver) on the first card, the card says an identical dialog
      shows, its buttons come back after about 3 seconds, and the second message is still there to answer

### Commands From Chat

Settings → Chat → **Run commands from Chat** on (off at first), in a pane that shows only its shell.

- [ ] Off: the start composer's agent chip has no **Terminal**
- [ ] tmux: pick Terminal and send `ls`: "Is this command line empty?" asks first when the prompt is new to it, then
      the command shows with its output
- [ ] tmux: `read -p 'name? ' n` takes its answer from the box under the command; **Ctrl+C** stops a `sleep 600`
- [ ] Herdr and hc: after a command, the pane's last 200 lines show and follow it, in the chat width; Copy and Clear
      work
- [ ] Herdr and hc: at a `sudo` password prompt nothing is typed, and a command with a line break is refused
- [ ] Zellij and psmux: Terminal is not offered

### Mobile (iPhone Safari PWA, Android Chrome)

- [ ] The on-screen keyboard does not cover the composer
- [ ] iPhone Safari in landscape: typing in the composer and in the terminal, the field stays in sight
      above the keyboard and the app never collapses or jumps, though the keyboard is taller than the page;
      both right after turning the phone (toolbars folded) and once Safari's toolbars are back
- [ ] Phone width (390 px, also 320 px), Vietnamese and English: the start composer's send button stays inside
      its border; the agent and mode chips are cut short with an ellipsis instead
- [ ] The conversation scrolls smoothly; buttons are easy to hit

### Codex

Run on tmux (Linux/macOS), psmux (Windows) and Herdr (`herdr integration install codex` done).
On psmux, Chat messages work; a long one may take seconds to show (the paste is typed in chunks).

- [ ] A tab running `codex --no-daemon` shows the Terminal/Chat switcher; plain `codex` (shared
      daemon) does not
- [ ] User and Codex messages, commands and file changes show; a new turn appears within 2 seconds
- [ ] A message with Vietnamese text reaches Codex as one turn; one over 1000 characters too
      (Codex shows `[Pasted Content N chars]` before Enter)
- [ ] While Codex works, a message is queued with Tab ("Queued follow-up inputs" under the
      turn, a dashed `Queued` bubble in the Chat view) and runs after the turn; while its composer holds a
      draft, sending is refused (`Not sent: ...`) and the pane gets no key
- [ ] `/` at the start of the message lists Codex's built-ins (`/exit` first, no skill);
      `/model` is marked `opens in Terminal` and switches to the terminal; `/exit` and `/logout`
      ask first
- [ ] `$` at the start of a word, at the start of the message or after other text, lists the
      skills of `.codex/skills` (`project`), `~/.codex/skills` and `~/.agents/skills` (`user`)
      and Codex's bundled ones (`system`); a pick replaces only that word with `$name`
- [ ] A message `use $<skill> to ...` sent from the Chat view runs the skill in Codex
- [ ] tmux and psmux: after `/new` in the terminal and a first message, the Chat view shows the
      new conversation
- [ ] tmux and psmux: with the Chat view open, `/resume` of an older conversation shows that
      conversation right away, before any message
- [ ] Herdr: with the Chat view open, `/resume` shows the resumed conversation before any message
      (Herdr itself reports its id only at the first message)
- [ ] Restart the server while Codex holds two conversations: no Chat view until the next
      message, then the conversation on screen
- [ ] tmux: an approval dialog (run a command, make edits) shows a read-only card with "Answer
      this dialog in the terminal."
- [ ] Herdr: the approval card's buttons pick the option, "Cancel (Esc)" sends Escape
- [ ] Other Codex dialogs (model picker, ...) are read-only on both backends
- [ ] Windows: plain `codex` (its daemon is a child `codex.exe app-server`) has no Chat view;
      `codex --no-daemon` has one after its first message
- [ ] Windows: a Codex started from an elevated PowerShell has no Chat view; the log shows at
      most the one "holds no single rollout" line

### Starting an agent (Herdr)

Linux, Herdr 0.8.2 or later, `termote-dev serve --mux herdr` (or `termote start --mux herdr`).

- [ ] An idle pane offers the Chat view with the start composer, its agent chip listing "Claude Code",
      "Codex" and "OpenCode" (the menu opens over the chip, the agent picked has a check); a pane
      running `vim` does not; psmux offers none and `POST …/agent/start` answers 501
- [ ] Claude Code: `claude` runs, the state goes `starting` → `ready`, the conversation shows; a
      first message typed in the start composer shows at once with a working row until Herdr
      reports the session (note how long), then in the conversation
- [ ] Codex: the process runs as `codex --no-daemon` with the first message as its prompt; the
      Chat view shows the conversation
- [ ] `echo hi` half-typed, then a start: only the agent runs. Same at a `PS2` prompt (`echo \`
      Enter) and inside `cat <<EOF`
- [ ] A new directory where Claude Code asks to trust the folder: the Chat view stays, the trust
      card answers it, then the first message goes to Claude Code
- [ ] `PATH` without `codex`: `exited` within a few seconds, a warning toast with Open terminal;
      starting again at once says Herdr still holds the last start (409 `start_pending`, nothing
      typed), and works once 30 seconds have passed
- [ ] `curl` POST to a pane running `vim` → 409 `pane_busy`, nothing typed (screen unchanged)
- [ ] Two devices start at once: one gets 200, the other 409 `starting` and follows the same start
- [ ] `curl` `{"kind":"bash"}` → 400 `invalid_kind`; `{"kind":"claude","args":["--help"],"name":"x"}`
      → the agent starts without them, `herdr agent list` shows the alias `termote-claude-…`
- [ ] Kill a working Claude Code (`C-c C-c`), start a new one: no "Agent finished" notification
- [ ] `/exit` in an agent while its Chat view is open: the view stays on Chat and offers the start
      composer again (it no longer falls back to the Terminal)

Windows, Herdr 0.8.2 or later, pwsh as the pane shell, `termote start --mux herdr`.

- [ ] An idle pwsh pane offers the Chat view with the start composer; a first message starts Claude
      Code without it as prompt (409 `prompt_unsupported_shell`, sent again without), then the Chat
      sends it once Claude Code is ready; the start reaches `ready`, or `blocked` on the folder-trust dialog (answered in the Chat view)
- [ ] `ping -t 127.0.0.1`, `nvim` and a nested `cmd` running, then a
      `curl` POST → 409 `pane_busy` and the program keeps running (no Ctrl+C reached it)
- [ ] `Read-Host` waiting, or half-typed text, then a start: the prompt is cleared and only the
      agent runs (`Start-Sleep 60` and a `while ($true) {}` loop too)
- [ ] `Start-Job { Start-Sleep 300 }` running: 409 `pane_busy` (fail-closed); after `Remove-Job -Force`
      the pane is idle again
- [ ] `curl` `{"kind":"codex"}` starts `codex --no-daemon`; the snapshot's `caps.agentStartCodex` is true

### Starting an agent (tmux, Zellij, hc)

Linux/macOS with tmux and with Zellij (`termote start --mux tmux|zellij`); Windows with hc
(`termote start --mux hc`, pwsh as the pane shell).

- [ ] An idle pane offers the Chat view with the start composer, its agent chip listing
      "Claude Code", "Codex" (where Codex has a Chat view) and "OpenCode"; a pane running `vim`
      does not
- [ ] Claude Code: a first message typed in the composer shows at once with a working row; the
      pane shows `claude` typed at its prompt reading the message from its prompt file (never the
      text itself), the state goes `starting` → `ready`, and the conversation shows the message
- [ ] Codex: `codex '--no-daemon'` is typed with the message as prompt and its conversation shows.
      OpenCode: `opencode '--session' 'ses_…'` is typed and its Chat view shows. On hc with pwsh
      the prompt is refused: Codex and OpenCode start without it and the Chat view shows the
      message with Copy to send in the terminal
- [ ] `echo hi` half-typed, then a start: only the agent runs (also at a `PS2` prompt)
- [ ] A folder where Claude Code asks to trust it: `blocked`, the Chat view shows the trust card;
      declining it puts the first message back in the composer's draft
- [ ] `PATH` without `claude`: `exited` about 4 s after the start, a warning toast; a new start
      goes ahead at once (no `start_pending` outside Herdr)
- [ ] `curl` POST to a pane running `vim` → 409 `pane_busy`, nothing typed, `vim` keeps running
- [ ] Two devices start at once: one gets 200, the other 409 `starting`
- [ ] tmux: a pane in copy mode → 409 `pane_busy`; psmux: `caps.agentStart` is false

### Permission Modes and Extra Flags

- [ ] The start composer's mode chip lists, for Claude Code, Ask first, Plan, Accept edits, Auto and Bypass
      permissions; for Codex, Default, Read only, Workspace write and Bypass permissions; for OpenCode, Default and
      Auto-approve
- [ ] Claude Code in Ask first is typed with `--permission-mode manual` and asks before its first edit, also on an
      account whose own default is auto
- [ ] Settings → Permissions, "Started from the Chat", Claude Code: the next start and Resume use that mode, on this device only
- [ ] Bypass permissions: Claude Code's own warning shows as a card, and only accepting it there goes on
- [ ] `termote agents start --mode` takes `default`, `plan` and `read-only`, and refuses `bypass`
- [ ] A job with a bypass run: `start --job <id>` says it waits for your approval and opens nothing; approved in the PWA,
      the same command, with Automation off, prints "in bypass mode" and starts it; close its trust dialog instead and the card asks for your approval again
- [ ] A job with `--after-check`: `start --job <id>` says what it waits for until the job before passed its check, `job set
      --state done` on that one included; then it starts in a worktree at the commit that passed
- [ ] Commit once more in the worktree of a job that passed, in review: the job after it says that the work changed, `start --job`
      is refused with the same reason, and **Let the next jobs go on** has it start from the new commit
- [ ] Settings → Permissions, "Started from the CLI", Claude Code reads Auto at first: `termote agents start
      --workspace <id> --kind claude` without `--mode` says "in auto mode"; set to Ask first, the next one asks before its first command
- [ ] Desktop app, Settings → Starting agents: `--model=<name>` is saved and the mode chip shows `+1`; a flag such as
      `--permission-mode=plan`, or a word without `-`, is refused
- [ ] A saved flag the agent does not know: the start fails and offers "Retry without extra flags", which works

---

## Files and Changes

Run on tmux (Linux/macOS), psmux (Windows) and Herdr.

- [ ] psmux: the desktop header shows Files and Changes and the phone's view menu lists them; both
      show the pane's repo and follow `cd`, `Set-Location` and `pushd` in pwsh 7, and `cd /d` in
      cmd.exe, once the new directory holds for 2 s
- [ ] psmux: two sessions, each in another repo (both panes are `%1` there): each pane's Files
      shows its own repo, with both views open on two devices
- [ ] psmux: `cmd /c "cd /d C:\Windows && timeout 30"` moves the root to `C:\Windows` after 2 s and
      back when it ends; Windows PowerShell 5.1 (`powershell.exe`) keeps the directory it started
      in after `cd`, with no error in the view
- [ ] psmux: a directory with `#`, `%`, spaces and Vietnamese or Japanese characters opens; a UNC
      directory (`Set-Location \\localhost\c$\Windows`) shows "directory not available", and opens
      once `termote start --allow-path \\localhost\c$\Windows` makes it a Place

### Files

- [ ] Desktop: the "Files" and "Changes" header toggles open the view in the side panel, pressed
      again they close it; phone: both are in the view menu
- [ ] The tree shows the pane's root (its git toplevel, else its directory); Refresh reads it again
- [ ] A file changed outside Termote: Refresh shows the new text in the tab shown, without a flash of
      Loading; another tab shows it when picked; a file being edited keeps its draft
- [ ] Folders open and close by click and by arrow keys; Enter or a click opens a file
- [ ] A file shows with line numbers and its size; "Copy path" and "Wrap lines" work; Back returns
      to the tree
- [ ] A binary file or one over 4 MiB shows "Not previewable (binary, special file or larger than
      4 MiB)"; a text file between 1 and 4 MiB shows, without "Edit"; a file of 140,000 lines
      opens at once on a tablet and scrolls to its last line
- [ ] `.env` (lock icon in the tree) asks "Show this file?" first: Cancel closes its tab, Show
      shows it; switching tabs and back keeps it shown, closing its tab and opening it again asks
      again
- [ ] `.git` does not open ("This directory can't be shown")
- [ ] Trash (full device, server with a trash): the Trash button in the Files header (also with a
      file open, and in a Place) lists what was deleted while this folder was the root, newest
      first, with its folder, kind, when, size and "Removed by … at the latest"; a view-only
      device has no button
- [ ] Trash: delete a file, open Trash, Restore → it is back in the tree and leaves the list; a
      `.env` asks first; Delete permanently asks (Cancel focused) and removes it for good
- [ ] Trash: discard a change in Changes, then Restore its "Discarded change" from Trash → the
      text is back, an open tab of the file and Changes read it again; after editing the file
      first, the restore is refused ("changed since")
- [ ] Trash: with the sheet open on device A, delete a file on device B, then Empty trash on A →
      B's file is still in the trash (and B's Undo still works); only the entries A showed went
- [ ] Trash: a file deleted before `cd` into a subfolder does not show there, only when the pane is
      back in the first folder

### Go to Definition (Desktop)

- [ ] Hold Ctrl (Cmd on a Mac) over a name in a Go, JavaScript, TypeScript or Python file: it is underlined; a click
      goes to its declaration, in the same file or another, also while editing
- [ ] A name declared in several places opens a list to pick from; one declared nowhere says `No definition of
      <name> found`
- [ ] Alt+Left and Alt+Right (Mac: Ctrl+- and Ctrl+Shift+-) go back and forward through the places visited
- [ ] Ctrl/Cmd+Shift+click or a middle click opens the declaration in a new tab; on Linux the middle click pastes
      nothing into the editor

### Open Files as Tabs

- [ ] Desktop: a click opens a file in the preview tab (italic name), the next click replaces it;
      a double click (tree or tab), Edit or "Keep open" keeps it; a file already open shows its tab
- [ ] Switching tabs brings back the scroll offset (code, Markdown, table, editor) and the draft
- [ ] Closing a tab with unsaved changes asks "Discard changes?"; a middle click or Delete closes a
      tab; opening an 11th file closes the least recently used clean tab, never one with a draft
- [ ] Desktop: drag a file tab past another; the others slide aside, the drop keeps the new order
      (also after a reload), Escape mid-drag puts it back, a click without moving still shows the
      tab; Alt+Left/Right moves the focused tab; Files stays first; Changes' diff tabs drag too
- [ ] Right click a file, a folder, the tree's empty area, an empty root, a file tab (desktop) and a
      Changes row: each opens its menu at the pointer, never the browser's; Shift+F10 and a long
      press open it by the row
- [ ] Copy relative/absolute path gives the right text; Insert @path in terminal types it into the
      pane without Enter (from the pane's directory after a `cd`); New folder makes an empty folder,
      shown open; Upload files here writes into that folder; view-only shows the copies only
- [ ] Ctrl/Cmd+click or a middle click on a Markdown link opens a new tab; a plain click goes on in
      the same tab and Back returns
- [ ] Phone: no tab bar; "Open files (N)" in the file's bar and above the tree opens a sheet to
      switch, keep open and close; a long press on a Markdown link opens a new tab; nothing scrolls
      sideways at 360 px
- [ ] A file deleted outside Termote keeps its tab with "File not found" and "Close tab", its name
      struck through in the tab bar (tooltip "— File not found"); when the
      pane moves to another directory, clean tabs close and tabs with a draft ask (Discard and
      close / Keep)
- [ ] `cd` out of the root in the pane, then one Refresh: toast "The pane's directory changed"
      and the tree shows the new root at once; without Refresh the tree stays as it is

### Changes

- [ ] Header shows the branch; files are grouped as Conflicts, Staged, Changes, Untracked, each
      with its count and status letter
- [ ] A file staged and then changed again shows in Staged and in Changes, each opening its own diff
- [ ] A diff shows hunks with added/removed lines and "Staged" or "Not staged"; a rename shows
      `old → new`
- [ ] Phone shows one line-number column, desktop two
- [ ] A changed `.env` asks "Show this file?" before its diff
- [ ] A change made in the terminal shows within 5 seconds; committing (or staging) the open
      side closes its tab with "No changes left in <file>"; a tab being edited stays
- [ ] Outside a git repo: "Not a git repository: <dir>"; a clean tree: "No changes"
- [ ] Desktop: diffs open as tabs after a "Changes" tab: a click opens the preview tab, a double
      click (list or tab) or Edit keeps it; the staged and unstaged side of one file are two tabs,
      the staged one named "(staged)"
- [ ] Edit in one tab, switch to another and back: the editor and its draft are still there;
      switching tabs brings back the diff's scroll offset; closing the edited tab asks "Discard
      changes?"
- [ ] Phone: no tab bar; "Open files (N)" above the list and in the diff's bar opens the sheet

### Editing a File

- [ ] A text file has "Edit" (pencil); it shows the text in a box with "Cancel editing" and "Save";
      a `.md` file shows its source even with the preview on
- [ ] Change one line of a `docs/records/*.md` front matter on a phone, Save: toast "Saved", and
      on the host only that line changed (`git diff`); a file with `\r\n` line breaks keeps them
- [ ] Save stays off until the text changes; Ctrl+S (Cmd+S) saves; Cancel or Back with changes
      asks "Discard changes?"
- [ ] Edit, then change the file in the terminal, then Save: "The file changed on the host since
      you opened it"; the text stays; "Copy my text" copies it, "Reload" shows the host's version
- [ ] Switching view (or closing and reopening the panel) while editing keeps the text
- [ ] No "Edit" for a symlink, a file with mixed line breaks, an image, a file over 1 MiB, or
      `chmod 444` file (a save there: "The server can't write this file")
- [ ] `.env`: Edit appears only after "Show"; saving it works without asking again
- [ ] Changes: "Edit" on a modified or untracked text file ("Edit working copy" on the staged
      side), none on a deleted file, an image or a binary diff; after Save the unstaged diff
      shows the new text; editing the file back to the index version shows the list and "No
      changes left in <file>"
- [ ] No `.termote-edit-*` file is left next to the saved file
- [ ] (Once a view-only role exists, #236) view-only shows no "Edit", and `PUT files/content` is
      refused for that role; until then this is covered by unit tests only

### Markdown Preview

- [ ] A `.md` file opens rendered; the "Preview" (eye) button switches to the source and back, and
      the choice stays for the next Markdown file and after reload
- [ ] A relative link opens that file in the same tab (Back returns to the file it came from); a
      `#heading` link
      scrolls to it; an `http(s)` link opens in a new tab; a link leaving the pane's root is plain
      text
- [ ] Fenced code blocks are highlighted, labelled with their language and have "Copy code"
- [ ] Raw HTML (`<b>`, `<script>`) shows as text; an image shows as an "image: ..." link and loads
      nothing
- [ ] A `<details><summary>...</summary>` ... `</details>` block expands on tap and renders the
      Markdown inside; a `<details>` without `</details>` shows as text
- [ ] In a table cell, `<br>` breaks the line, `<ul><li>a</li><li>b</li></ul>` shows a list and
      `<details><summary>Why</summary>...</details>` expands on tap without opening a cut row; a
      `<ul>` without `</ul>` shows as text
- [ ] A Markdown file over 256 KiB opens rendered at once and the rest shows as you scroll, also on a
      phone, without the text jumping; the outline and a `#heading` link near its end land on the
      heading; Back and another tab return to the same place; scrolled far down and back, the top is
      there again; Find in file says `Searching…` with the matches so far, never `No matches` before
      the whole file is searched, the page scrolls meanwhile, and next and previous reach a match far away
- [ ] One made of a single table over 256 KiB shows "Too large to preview: shown as source"
- [ ] Changes: a changed `.md` file's "Preview" shows the current version rendered

### CSV and TSV Tables

- [ ] A `.csv` opens as a table; the "Preview" (eye) button switches to the source and back, and
      the choice stays for the next CSV and after reload, apart from Markdown's
- [ ] A `;` CSV and a `.tsv` read right; a quoted value with a comma or a line break stays one
      cell; a BOM never shows in the first header
- [ ] Sorting, "Filter rows", "Delimiter" and "Header row" change only the view (`git status`
      shows nothing)
- [ ] iPhone (Safari and the home-screen app): the header row stays on top and the row numbers on
      the left while scrolling both ways; "Records" shows one row at a time and the page never
      scrolls sideways
- [ ] A 1 MiB CSV opens and scrolls smoothly; a quote never closed shows "Unclosed quote on line
      N: shown as source"
- [ ] Edit on a table: tap a cell, change it, Apply, Save; `git diff` shows only that cell (a
      CRLF file stays CRLF); "Add row below", "Add a row at the end" and "Delete row" work, and
      Undo/Redo (Ctrl+Z, Ctrl+Shift+Z) walk back and forth
- [ ] Change the file from the terminal while editing (add a row above the edited one): Save says
      it changed; "Reload and reapply" puts the edit on the right row; a deleted row is listed
- [ ] iPhone: the cell sheet opens above the keyboard and Apply is reachable; the page never
      scrolls sideways while editing
- [ ] Drag the line at the right edge of a column name with the mouse: only that column changes,
      nothing sorts; a double-click on it fits the column; Tab to it, Left/Right step it and
      Enter fits it
- [ ] iPhone: drag the line with a finger (the table does not scroll meanwhile), double-tap it to
      fit the column, and the column never sorts
- [ ] "Columns": "Fit columns", "Reset widths", and "Wrap" on a column with long or multiline
      values: up to three lines per cell, `↵` kept, every row taller, PageDown and the arrow keys
      still land on the right row; off again, rows go back to their height
- [ ] "Columns" → "Lines" 6 on a wrapped cell of six lines shows all six; 10 on one of twelve shows
      ten, then cuts; the first row in view stays on top; the choice stays after showing another
      tab and coming back
- [ ] Desktop (mouse), a file you can edit, only viewing it: a click on a cell only selects it (no
      field, nothing asked); a double-click → editing starts, a field opens in that cell; Enter sets
      it, Shift+Enter breaks the line, Escape drops the typing and stays in editing, Tab and
      Shift+Tab move along the row and onto the next one, Ctrl+Z on the table undoes, Ctrl+S in the
      field saves; F2 on a cell in focus opens its field
- [ ] Desktop: type in a cell's field, then scroll it out of view or click elsewhere: the value is
      set; ⤢ opens the sheet with the typed value, "Add row below" and "Delete row" work; a value
      over 1024 characters or with `⟨U+202E⟩` opens the sheet
- [ ] Desktop: on a cell in focus, Home and End go to the first and last column of the row,
      Ctrl+Home and Ctrl+End (Cmd on a Mac) to the first and last cell of the table as sorted and
      filtered, scrolling it into view
- [ ] Desktop, a file you can edit: type `a` on a cell → its field opens with `a` (editing starts
      first when only viewing), Enter sets it, Escape keeps the old value; type with an IME
      (Vietnamese Telex, Japanese) on a cell: the text goes into the field (the first composed
      character may need typing again)
- [ ] Desktop, editing: Delete and Backspace clear the cell in focus, one Ctrl+Z brings it back;
      Save, then `git diff` shows only that cell
- [ ] iPhone: a tap on a cell still opens the sheet, viewing or editing, never a field
- [ ] A column's ⋯ → "Pin column" on the first column of a table wider than the screen: scrolled
      sideways, the first column and its name stay next to the row numbers (desktop Chrome, Safari);
      a cell edited in it or in another column shows whole, over the rows below; the choice stays
      after showing another tab and coming back, and goes on another "Delimiter" or "Header row"
- [ ] iPhone (375px), a wide first column pinned: it scrolls with the others, the table still
      scrolls sideways
- [ ] A table only viewed, a column's ⋯ → "Pin column" on its third column: it stays in place until
      scrolled to, then sticks next to the row numbers and the columns before it pass under it;
      "Columns" has "Unpin <name>", which unpins it; pinning another column moves the pin; "Unpin
      column" and "Hide column" in the ⋯ work, hiding the pinned column unpins it
- [ ] "Columns" → "Show": untick two columns: they leave the table and Records ("2 columns
      hidden"); filtering on a value only a hidden column has keeps its row; arrow keys and Tab in a
      cell skip them; the last column shown cannot be unticked; "Show all" brings them back; the
      choice stays after showing another tab and coming back, and goes on another "Header row"
- [ ] Desktop, a table only viewed: Ctrl+F (Cmd+F on a Mac) on a cell opens "Find" with the focus
      in it; type a value in three rows: "1 of 3", the three cells tinted, the first outlined, the
      row count unchanged; Enter and Shift+Enter go round, scrolling; F3 and Shift+F3 on a cell
      move the focus to the match; Escape closes it, the focus on the current match; F3 then opens
      it again on the next one
- [ ] "Find": "Aa", the boxed "ab" and ".*" (try `^b.t`); `(` shows "Invalid pattern"; with a column
      hidden its values are not found and the box says "Hidden columns not searched"; a typed
      `U+202E` shows as `⟨U+202E⟩` under the box; Ctrl+F in "Filter rows" or a cell's field is the
      browser's find
- [ ] "Find" on a 1 MiB CSV: typing in the box never stalls scrolling; `(a+)+$` with ".*" on a
      long value of `a`s shows "Search took too long" after 10 seconds (30 on the first search) and
      the page never freezes
- [ ] Editing with "Find" open: change a matching cell so it no longer matches: the count drops
      and the outline moves to the next match; F3 in a cell's field sets the value, then moves
- [ ] Desktop, editing: the ⋯ of a column name (or a right click, Shift+F10 on a cell) → "Insert
      column right": type its name, Enter; fill a cell of it; "Delete column" on another column says
      how many values go, Delete column; Save, then `git diff`: each row has one more delimiter where
      the column went in and lost the deleted cell, quoted cells keep their quotes, CRLF stays; Ctrl+Z
      walks each step back
- [ ] Desktop, editing: F2 or a double click on a column name renames it in place; "Insert row
      above" in a cell's sheet or in the menu of a cell adds the row before it; widths, wraps and
      hidden columns stay on their columns after a column is added or deleted
- [ ] Editing, add a column, then change the file from the terminal (add a column at the front and
      a row): Save says it changed; "Reload and reapply" puts the new column next to the same named
      column; rename that column in the terminal instead: the column edit is listed as not applied
- [ ] Desktop: Shift+arrows, Shift+click and a mouse drag select a range (tinted); Escape or a
      click drops it; Ctrl+C, then paste into Google Sheets, Excel or LibreOffice: the same cells,
      a multiline value in one cell; a hidden column is left out
- [ ] Desktop, editing: copy a 2×2 block from a spreadsheet, Ctrl+V on a cell: the four cells
      change, one Ctrl+Z takes them back; Save, then `git diff` shows only those cells; a block too
      wide is refused; one too long asks "Add N rows at the end?"; sorted, it is refused
- [ ] Desktop, editing: copy one cell, select a 3×2 range, Ctrl+V: all six cells get the value;
      copy a row of two cells onto a range of 3 rows × 2 columns: every row gets it; onto a range of
      3 columns the block is pasted once, from the top-left cell
- [ ] Desktop, editing: select a 2×3 range, Delete: all six cells are emptied, one Ctrl+Z brings
      them back; sorted, Backspace on a range empties the cells shown there; Save, then `git diff`
      shows only those cells
- [ ] Over plain HTTP on the LAN (`--lan`, no Tailscale): Ctrl+C and Ctrl+V on the table still
      work
- [ ] macOS (Chrome and Safari), no text selected: Cmd+C on a range, then paste into a spreadsheet:
      the same cells; Cmd+V on a cell while editing pastes the block, and the focus stays on the
      cell
- [ ] Widths and wraps go back to the defaults on another "Delimiter" or "Header row", stay after
      editing a cell, and stay after showing another tab and coming back (same first row)
- [ ] Press a row number: Records opens on that row (also after sorting); turning Records off
      shows the table where it was

### Images

- [ ] A PNG, JPEG, GIF and WebP open as the picture with "<width>×<height> · <size>"; a text file
      renamed to `.png` shows "Not previewable (not a PNG, JPEG, GIF, WebP or SVG image)"
- [ ] An image over 10 MiB shows "Larger than 10 MiB"; a Git LFS pointer shows "Stored in Git LFS:
      only the pointer is in git"
- [ ] An `.svg` opens as source; the "Image" button shows the picture, and the choice stays for
      the next SVG and after reload; opening `/api/mux/panes/<id>/files/raw?path=<x>.svg`
      directly downloads it and runs no script
- [ ] A sensitive name (`secrets.png`) asks "Show this file?" first
- [ ] Changes: a modified image shows "Before · Index" and "After · Working tree" (staged: "HEAD"
      and "Index"), side by side on desktop, stacked on a phone; a new image shows "Added", a
      deleted one "Deleted"; a staged rename names the old path
- [ ] Changes: replacing the image in the terminal, then Refresh, shows the new picture; waiting
      for the 5-second poll alone does not reload it

### Side Panel (Desktop)

- [ ] Dragging the panel's left edge resizes it, the terminal is fitted once on release;
      double-click resets the width; the width persists after reload
- [ ] The focused handle steps with arrow keys, Home/End go to the limits
- [ ] The terminal always keeps at least 360px next to the panel
- [ ] "Maximize panel" covers the terminal; "Restore panel" or Escape brings it back
- [ ] "Hide sidebar and tabs" also hides the sidebar, the header and the pane strip; pressed again they come back with the panel still maximized; Escape restores everything and the sidebar still resizes
- [ ] Narrowing the window to phone width moves the open view to the main area

---

## Mobile Gestures

Test on real mobile device:

| Gesture       | Expected Action                                              | Status |
| ------------- | ------------------------------------------------------------ | ------ |
| Swipe left    | Ctrl+C                                                       | [ ]    |
| Swipe right   | Tab                                                          | [ ]    |
| Drag up       | Scroll down, following the finger (tmux: one page per swipe) | [ ]    |
| Drag down     | Scroll up, following the finger (tmux: one page per swipe)   | [ ]    |
| Flick up/down | History keeps gliding, slows down, stops on the next touch   | [ ]    |
| Long press    | Paste                                                        | [ ]    |
| Pinch in      | Decrease font                                                | [ ]    |
| Pinch out     | Increase font                                                | [ ]    |
| Tap           | Focus terminal                                               | [ ]    |

### Scrolling & Copy Mode

- [ ] Scroll up/down acts as Page Up/Down when copy mode enabled
- [ ] Key toolbar, on a phone: hold an arrow or Backspace: it repeats after about 0.4 s and stops when the
      finger lifts, slides off the key or scrolls the row; a quick tap sends one; Esc, Tab and Enter never
      repeat; no menu opens and the on-screen keyboard stays as it was
- [ ] Terminal shrinks to fit above the toolbar when the mobile keyboard is open (bottom rows stay visible)
- [ ] Terminal fits above the toolbar in Vietnamese IME input mode
- [ ] Chrome on iOS: with its toolbars folded (the keyboard was up), the app reaches the bottom of the screen with no bare band under the composer; with them shown, the composer sits right above the bottom toolbar
- [ ] Chrome on iOS: with the keyboard up, the header stays in sight and the composer sits right above the keyboard
- [ ] Scrolling still works (not blocked by swipe gestures)

### Copy Text (Select text sheet)

- [ ] Android Chrome: long press in the sheet shows handles; Copy puts the selection on the clipboard
- [ ] iOS Safari (PWA): long press in the sheet shows handles and the system menu; Copy works
- [ ] The sheet shows the history (tmux and Herdr), Load more reads more, Copy all copies it all
- [ ] A bidi or zero-width character shows as `⟨U+XXXX⟩` and pastes as the character itself
- [ ] View-only device: the sheet opens from the View only bar, shows the screen only, sends no `/text` request
- [ ] Settings > Copy on select: releasing a mouse drag copies, with a short toast; off by default
- [ ] Copy on select with `tmux set -g mouse on`: a plain drag copies nothing and shows a toast naming Shift
      (Option on a Mac), once per page load; Shift+drag (Option+drag on a Mac) selects and copies
- [ ] Over plain HTTP on the LAN (no secure context): copying still works, or a clear error toast

### Welcome Screen and Tour

- [ ] First visit on a device (phone and desktop): the welcome screen shows once, with the real backend, sessions, waiting agents, device role and notifications
- [ ] Not shown again after a reload; not shown when the page opens on a link to a pane
- [ ] A view-only device gets no "Start a session" nor "Turn on" card
- [ ] EN | VI switches the text at once; a browser in Vietnamese starts in Vietnamese
- [ ] Take the tour: four steps on a phone and on desktop; a collapsed sidebar or a single pane leaves its step out
- [ ] Tour: →, Enter, ← and Esc work; a tap on the dimmed area does nothing

### Typing with an Android Keyboard

Check each keyboard on a real phone ([docs/android-device-testing.md](android-device-testing.md)
shows how to see the bytes the pane gets): Samsung Keyboard, Gboard and SwiftKey, in Vietnamese.

- [ ] `abc`, Backspace, Enter: the line is `ab`; Backspace keeps deleting past the start of the word
- [ ] Telex `vieetj nam` gives `việt nam`; `xin chaof` gives `xin chào`, with no character lost
      (SwiftKey capitalizes the first letter of the command: `Việt nam` and `Xin chào` pass)
- [ ] VNI (Samsung Keyboard, Qwerty VNI): `vie6t5 nam` gives `việt nam`, `d9u7o7n2g` gives `đường`
- [ ] A picked suggestion replaces the word typed (`teh` becomes the suggestion, not `teh` plus it)
- [ ] Only the first word of a command is capitalized, if any (SwiftKey capitalizes that one)

### Edge Cases

- [ ] Gestures work in IME input mode
- [ ] No accidental triggers during normal typing

---

## Virtual Keyboard Toolbar

### Bottom Row

- [ ] Toolbar visible above system keyboard
- [ ] Keyboard toggle button works (show/hide system keyboard)
- [ ] IME toggle button works (switch IME mode)
- [ ] Esc key sends Escape (clears Ctrl/Shift when one is on)
- [ ] Ctrl modifier toggles (visual indicator when active)
- [ ] Up/Down arrows work
- [ ] Enter key sends Enter
- [ ] Tab key sends Tab
- [ ] ⋯ (Extra keys) pinned at the right, outside the scrolling part
- [ ] Buttons use icons (readable size, not symbols)
- [ ] Long press on buttons does NOT trigger context menu

### Expanded Rows

- [ ] ⋯ shows the rows (Actions on mobile, Text · Scroll, Navigate) and hides them again
- [ ] History button opens command history dropdown and closes the expanded rows
- [ ] Tapping the history search box on a phone: the box stays on screen above the keyboard
- [ ] Opening the on-screen keyboard closes the expanded rows; ⋯ opens them again while it is up
- [ ] Shift modifier toggles (visual indicator when active); closing the rows turns it off
- [ ] ⇧Tab sends Shift+Tab
- [ ] Left/Right arrows work
- [ ] Home, End, Delete, Backspace, Page Up/Down and Insert keys work

### Ctrl Combos (float above the toolbar)

- [ ] Ctrl+C (interrupt) works
- [ ] Ctrl+D (EOF) works
- [ ] Ctrl+Z (suspend) works
- [ ] Ctrl+L (clear) works
- [ ] Ctrl+A (beginning of line) works
- [ ] Ctrl+E (end of line) works
- [ ] Ctrl+B (back one char) works
- [ ] Ctrl+X (cut) works
- [ ] Ctrl+K (kill to end) works
- [ ] Ctrl+U (kill to start) works
- [ ] Ctrl+W (kill word) works
- [ ] Ctrl+R (reverse search) works
- [ ] Ctrl+P (previous command) works
- [ ] Ctrl+N (next command) works

### Ctrl+Shift Combos

- [ ] Ctrl+Shift+C with a mouse selection copies it and sends nothing (Chrome, Firefox, Edge on Linux/Windows); without a selection the keys reach the program
- [ ] Cmd+C on macOS copies a mouse selection
- [ ] Ctrl+Shift+V (paste) works
- [ ] Ctrl+Shift+Z (redo) works
- [ ] Ctrl+Shift+X (cut) works

### Text · Scroll Row (expanded rows)

- [ ] tmux copy mode toggle works
- [ ] Select text key: next to copy mode on tmux, in its place on Herdr
- [ ] Paste button works (from configured source)
- [ ] Scroll up/down buttons work

### Font Size

- [ ] Font size adjustable (6–24px range)
- [ ] Default font size is 14px
- [ ] Font size persists after reload

### IME Support

- [ ] Vietnamese input (IME) supported on mobile
- [ ] IME send behavior respects settings (send-only / send+enter)

---

## Quick Actions (Mobile)

- [ ] No ⚡ key and no Quick actions sheet; the ⋯ (Extra keys) button sits pinned at the right end of the toolbar
- [ ] Tap ⋯ on mobile shows the Actions row (Clear, Cancel, Clear line, Exit) at the top of the expanded rows
- [ ] Clear action (sends 'clear' + Enter)
- [ ] Cancel action (sends Ctrl+C)
- [ ] Clear line action (sends Ctrl+U)
- [ ] Exit action (sends Ctrl+D)
- [ ] Haptic feedback on actions
- [ ] Bottom row at 390px: ⌨, 文, Esc, Ctrl, ↑, ↓, Enter, Tab; it scrolls sideways and ⋯ stays on screen
- [ ] The edge of the bottom row that still hides keys fades; no fade when every key fits
- [ ] Ctrl on (collapsed or expanded): its combos float above the toolbar, the terminal keeps its size
- [ ] ⇧Tab in the Navigate row sends Shift+Tab

---

## Image Attachments (Terminal)

- [ ] The keyboard toolbar shows an "Attach image" key next to Paste when the server takes uploads
- [ ] A PNG, JPEG, GIF or WebP image picked from it is uploaded and its host path (quoted when it
      holds a space) is typed into the pane with a trailing space, without Enter
- [ ] Pasting an image-only clipboard (paste in the terminal, Paste key, long press) uploads it the
      same way; a clipboard holding text pastes the text
- [ ] Over 10 MiB: "Image is larger than 10 MiB"; another type: "Only PNG, JPEG, GIF and WebP images
      can be attached"; HEIC: "HEIC images are not supported. Share the photo as JPEG"
- [ ] A slow upload shows "Uploading image…"; switching pane before it ends shows "Image uploaded:
      <path>" with Insert
- [ ] The file lands in the user cache dir (`~/.cache/termote/uploads` on Linux) under a random name
- [ ] (Once a view-only role exists, #236) view-only offers no Attach image key or action; until
      then this is covered by unit tests only

---

## Command History

- [ ] History dropdown opens from toolbar button
- [ ] Searchable (case-insensitive)
- [ ] Keyboard navigation (arrow up/down, Enter to select, Esc to close)
- [ ] Visual selection highlight with auto-scroll
- [ ] Remove individual commands (trash icon)
- [ ] Clear all button
- [ ] Max 100 commands stored
- [ ] History persists after reload

---

## Authentication & Request Guards

### Basic Auth

- [ ] Browser prompts for credentials on first access
- [ ] Valid credentials grant access
- [ ] Invalid credentials denied (401)
- [ ] Auth persists across page refreshes (session cookie)
- [ ] Session cookie prevents double auth prompt on mobile
- [ ] Clear Cache & Reload clears session cookie (re-prompts auth)
- [ ] An empty saved password no longer disables auth — `start` on such a config generates
      and saves a new password instead

### Host Allowlist

- [ ] Request with an unrecognised `Host` header gets 403 (Sec-Fetch aside)
- [ ] Loopback (`localhost`, `127.0.0.1`, `::1`) is always allowed
- [ ] The address a request arrived on is allowed automatically when started with `--lan`
- [ ] Tailscale name is allowed automatically when started with `--tailscale`
- [ ] A name added with `--allow-host` is allowed and persisted across a restart
- [ ] No `*`/wildcard value disables the check

### Write / CSRF Guard

- [ ] A cross-site POST (`Sec-Fetch-Site: cross-site`) to `/api/mux/*` is rejected
- [ ] A `text/plain` POST to `/api/mux/panes/{id}/keys` is rejected (415)
- [ ] `/api/mux/stream` rejects a cross-site Origin
- [ ] `/api/mux/stream` rejects a missing/expired/reused stream token

### Brute-Force Protection

- [ ] Rate limiter blocks after 5 failed attempts/min per IP (429)
- [ ] Rate limiter blocks a whole IPv6 /64 after 20 failed attempts/min (429)
- [ ] Behind `tailscale serve`, one tailnet user's 5 failed attempts do not block another tailnet user
- [ ] Server log shows `auth: failed login from <ip>` and `auth: <ip> blocked ...`, without the
      username or password sent
- [ ] Constant-time password comparison

### Server Hardening

- [ ] ReadHeaderTimeout set (Slowloris protection)
- [ ] Request body size limited (8KB on `/api/mux/*` writes)
- [ ] Internal errors logged server-side only, generic messages to clients
- [ ] `curl -sI -H 'Host: evil.example' http://127.0.0.1:7680/` (a 403) and `curl -sI
      http://127.0.0.1:7680/` both carry `Cross-Origin-Opener-Policy: same-origin`,
      `Cross-Origin-Resource-Policy: same-origin` and `Permissions-Policy: camera=(), ...`; copy on
      select and paste still work

### Paired Devices

- [ ] `termote pair --expires 7d`: the code's output says "valid for 7 days once used"; after pairing,
      `termote devices` shows the date under VALID UNTIL and "the password (kept when a browser signs out)" under PAIRED BY
- [ ] `termote pair` (no `--expires`) and Settings > Devices & sign-in > Pair a device default to 30 days;
      `--expires never` / **Never** pairs a device without a limit
- [ ] A view device paired with a limit, its `validUntil` set in the past in `devices.json` and the
      server restarted: the device is sent to `/login`, the list says "Expired", the log has one
      `audit: device-expired` line
- [ ] On a paired full device, Pair a device offers view only (no Role choice) and names
      `termote pair --role full`; a device with a limit offers no **Never**
- [ ] Revoke a full device that paired a view device: the confirmation names the view device and
      `termote start --fresh`; afterwards both are sent to `/login`, and `termote devices revoke`
      prints "Also revoked"
- [ ] Log out on a full device that paired a view device: the view device keeps working, listed as
      "Paired by a removed device"
- [ ] `termote logs`: `audit:` lines for each code, pairing, revoke and form sign-in, none for
      `termote status` polls, and no code, token or password in them

### Other Local Users (native Linux/Windows)

- [ ] `termote start` prints "Other local users allowed: none"
- [ ] Linux, a second OS user: `curl http://127.0.0.1:<port>/api/mux/health`, the same from
      `--interface 127.0.0.2`, and (with `--lan`) to the machine's LAN IP each fail (connection
      closed, no HTTP answer); `termote logs` has one `audit: local-user-refused uid="<uid>"
      user="<name>"` line and the `--allow-local-user` hint once
- [ ] Second user sends a request and closes at once (`printf 'GET / HTTP/1.0\r\n\r\n' | nc -q0
      127.0.0.1 <port>`, repeated): never answered
- [ ] `termote start --allow-local-user <second user>`: that user's `curl` now gets 401; `start`
      lists it; `--remove-local-user` refuses it again; a misspelled name is refused by `start`
- [ ] Root (`sudo curl`) and the server's own user are answered; another machine on the LAN is answered
- [ ] A reverse proxy (nginx as `www-data`) is refused until `--allow-local-user www-data`
- [ ] `tailscale serve` (Linux and Windows): the Tailscale URL works without any allow
- [ ] Windows, a second user (`runas /user:other cmd`): `curl` to `127.0.0.1` and `[::1]` refused,
      log names its SID
- [ ] WSL 2 (NAT and mirrored): the Windows browser reaches the server in WSL
- [ ] macOS: `--allow-local-user` prints that macOS does not check; the log says "not checked on this
      OS"; nothing is refused
- [ ] Container mode and `termote-dev serve` without a saved config: nothing is refused

### Signed-in Browsers

- [ ] Settings > Devices & sign-in lists this browser ("This browser"), how it signed in, the address,
      the browser and the last use; `termote signins` lists the same ids
- [ ] Sign out another browser from Settings: its open terminal closes and its next load goes to
      `/login`; `termote logs` has `audit: revoke-session ... via="settings"`
- [ ] Sign out all others keeps this browser; `termote signins revoke --all` signs out every browser
- [ ] Sign out "This browser" goes to `/login`
- [ ] On a paired full device the list shows, with no Sign out buttons; a view device gets no section
- [ ] `curl -u admin:<pw> http://127.0.0.1:<port>/api/mux/health` repeated adds no row
- [ ] Restart the server: every browser is signed out, paired devices stay signed in

### CLI Local Socket (native)

- [ ] `termote start`, then `termote status` says `Via: socket (no password sent)` and
      `termote status --json` has `"via": "socket"`; `~/.local/state/termote/run` is `drwx------`
      and `<port>.sock` is `srw-------` (Windows: no file, a named pipe)
- [ ] `termote update` (or `update --version X.Y.Z --force`), then `termote status` still says
      `Via: socket` — on systemd (Linux), launchd (macOS) and the Scheduled Task (Windows)
- [ ] `termote restart`, then `termote status` still says `Via: socket` — same three supervisors
- [ ] `termote stop`: the `.sock` file is gone; `kill -9` of the server leaves it, and the next start
      replaces it (`Via: socket` again)
- [ ] `termote pair`, `termote devices`, `termote signins` work; `termote logs` shows `ip="local"`
      and, for a revoke, `by="password" via="cli"`
- [ ] Container mode: `termote container status` and `termote status` keep working (over TCP)
- [ ] Two OS users on one machine: the second user cannot open the first one's socket (Linux/macOS:
      `nc -U` / `curl --unix-socket` gets "Permission denied"); its own `termote status` never says
      `Via: socket` for the first user's server

### Sign-in Link from the CLI

- [ ] `termote url --open` in a browser that is not signed in opens the app signed in, with no
      password prompt; Settings > Devices & sign-in lists it as "Link from the CLI"
- [ ] `termote url --open --group <g> --tab <t>` lands on that session (deep link kept)
- [ ] Opening the same `~/.local/state/termote/run/login-*.html` again (or after 30 s) shows "This
      sign-in link has expired", and the password sign-in still works right after (not locked)
- [ ] `ps`/Task Manager while it opens: the opener's and the browser's command line hold only the
      file path, never a token; stdout of `termote url --open` is the plain link
- [ ] macOS (`open`), Windows (`rundll32`, with a user name that has a space), WSL (`wslview`, the
      Windows browser opens the file), Linux (`xdg-open`)
- [ ] Firefox and Safari as the default browser: signed in at the app, never the sign-in page
- [ ] With the Tailscale URL as the primary link: signed in on the Tailscale name
- [ ] `.html` files set to open in an editor: no sign-in happens, `url --open` printed "If no browser
      opened, open the link above"
- [ ] `termote url --copy` / `--qr` print the plain link and write no `login-*.html`

### No Auth Mode

- [ ] `--no-auth` flag bypasses auth prompt
- [ ] Direct access without credentials
- [ ] `--mux herdr --no-auth` is refused unless `--allow-herdr-no-auth` is also given

---

## API Endpoints

```bash
# Health check
curl http://127.0.0.1:7680/api/mux/health

# Snapshot (groups → tabs → panes)
curl http://127.0.0.1:7680/api/mux/snapshot

# Create a tab
curl -X POST http://127.0.0.1:7680/api/mux/tabs \
  -H 'Content-Type: application/json' \
  -d '{"groupId":"main","name":"test"}'

# Select a tab
# Every write needs the JSON Content-Type, even without a body (else 415)
curl -X POST http://127.0.0.1:7680/api/mux/tabs/<id>/select \
  -H 'Content-Type: application/json'

# Rename a tab
curl -X PATCH http://127.0.0.1:7680/api/mux/tabs/<id> \
  -H 'Content-Type: application/json' \
  -d '{"name":"newname"}'

# Close a tab
curl -X DELETE http://127.0.0.1:7680/api/mux/tabs/<id> \
  -H 'Content-Type: application/json'

# Close a pane (Herdr only)
curl -X DELETE http://127.0.0.1:7680/api/mux/panes/<id> \
  -H 'Content-Type: application/json'

# Send keys to a pane
curl -X POST http://127.0.0.1:7680/api/mux/panes/<id>/keys \
  -H 'Content-Type: application/json' \
  -d '{"keys":"ls\n"}'

# Get a terminal stream token
curl http://127.0.0.1:7680/api/mux/stream-token
```

- [ ] Health endpoint returns 200 with `apiVersion`, `backend`, `version` and `install`
- [ ] Snapshot endpoint lists groups/tabs/panes
- [ ] Create tab works
- [ ] Select tab works (tmux; Herdr answers 501 because the PWA selects client-side)
- [ ] Rename tab works
- [ ] Close tab works
- [ ] Send keys works
- [ ] Stream token endpoint returns a valid single-use token (30s TTL)
- [ ] Invalid requests return proper errors (400/404/405/415)
- [ ] `/api/tmux/*` and `/terminal/` return 404/410, never a working response

---

## Cross-Platform

### Linux

- [ ] Container mode works
- [ ] Native mode works (tmux and Herdr backends)
- [ ] CLI detects correct architecture (x86_64/aarch64)

### macOS

- [ ] Container mode works (Docker Desktop or Podman)
- [ ] Native mode works
- [ ] Cross-compilation for Linux container works
- [ ] LAN IP detection works

### Windows

- [ ] Container mode works (Docker Desktop)
- [ ] Native mode works (psmux + Termote)
- [ ] The saved password is an argon2id hash, and a config from before hashes (DPAPI) still signs in and is saved with hashes
- [ ] Link/Unlink creates the global `termote` command
- [ ] `termote` flags use the same Go syntax as Unix (`--lan`, `--no-auth`, `--port`,
      `--tailscale`, `--fresh`, `--mux`, `--allow-host`, `--allow-herdr-no-auth`)

---

## Desktop App

Run on Windows (native and with a WSL target), Linux (with a tray and without) and macOS (not yet checked: issue
#1143).

### Menu and Web Access

- [ ] An agent on a permission dialog: within about 15 seconds the tray menu has it under `Waiting Agents (1)` as
      `<agent> · <workspace> / <tab> — needs you`; a click opens its pane, also with the window hidden. Without a
      tray, and on macOS, the menu bar has the list
- [ ] macOS: the status icon at the right of the menu bar reads well on a light and a dark menu bar; a left and a
      right click open its menu, which has the Windows tray menu's items; hovering it shows `Termote`, and the
      waiting count once an agent waits
- [ ] macOS: turn web access, keeping awake and the language over from the status icon, the Termote menu or
      Settings: both menus show the change. With another app in front, Web Access on the status icon brings its
      question forward, and Cancel leaves both checks as they were
- [ ] macOS: change the language, then: the titles in the menu bar follow, Edit still ends with AutoFill, Start
      Dictation and Emoji & Symbols, the app menu's Services still lists services, and Show All, Paste and Match Style
      and Bring All to Front do what they say
- [ ] macOS: Open Termote on the status icon shows the window when it is closed, minimised, or the app is hidden
      with Cmd+H; the Dock icon, its badge, and the Edit, View and Window menus with their keys work as before
- [ ] No agent waiting: "No agent is waiting"; an agent of a hidden workspace is only counted (`1 in hidden
      workspaces`); a tab named `a & b_c` reads the same in the menu
- [ ] A tab nobody named, running Claude Code or Codex: its row in the menu and its notification name it by the
      conversation's title, as the tab bar does; hide its workspace, and the notification shows the tab's own name
      (such as its number) and the menu only counts it, also for a worktree of a hidden checkout
- [ ] Linux: a tab named `Fix <b> & co`: a notification with buttons and one without (a question with four options)
      both show the name as written
- [ ] Web access on: **Open in Browser** opens the local address, and **Copy …** names and copies the Tailscale,
      Cloudflare or LAN address, else the local one; both are greyed out with web access off or the server stopped
- [ ] LAN access on, without Tailscale or Cloudflare: move the computer to another network, and within a minute **Copy …**
      and the page's **Copy link** use the new address, with neither the app nor the server restarted; with no network
      left, they use the local one
- [ ] The same with Docker running (WSL with mirrored networking too): the address is never that of a Docker network
- [ ] Web access on: the window's More menu has **Copy link**, which copies that address with the pane on screen
      (`…/#/s/…`, `?machine=…` for a machine) and opens it on a phone; it goes away with web access off, and comes
      back with it on, without reloading the page
- [ ] Web access off, another program takes the port, then turn it on: the question names the old and the new
      port, and the notice after it the address

### Notifications

- [ ] A permission dialog with the app behind: the notification has **Allow once** and **Deny**, and each answers
      the dialog; a question with up to three options has one button per option
- [ ] More than three options, a multi-step or multi-select question, a trust dialog, or an agent of a hidden
      workspace: no buttons, and a click opens the pane
- [ ] Answer in the terminal first, then press the button: a notice says the question changed, and nothing is typed
- [ ] A finished turn, Windows and macOS: a reply typed in the notification reaches the agent; Linux: **Reply** opens
      the Chat view with the cursor in the composer
- [ ] A reply while the agent's input box has a draft, or one that starts with `!`: it is not sent, a notice says it
      was kept, and it is in the composer once that Chat is open
- [ ] With the screen locked, neither a button nor a reply sends anything

### Links and Files

- [ ] `termote start --web=false`, then `termote url --group <g> --tab <t>` prints a `termote://open?…` link;
      `--open` opens that tab in the app, `--copy` and `--qr` work, and without a session it is refused
- [ ] In WSL the link has `target=wsl:<distro>`; `termote status --json` has `"appLink": true`
- [ ] A `termote://` link opens its pane with the app closed, open and hidden in the tray; a link to another target
      asks before it switches; `termote://other` opens no pane
- [ ] tmux: a link to a pane of another window shows a toast with **Open**, and moves nothing before that
- [ ] The zip or AppImage copy: Settings > Desktop app > **termote:// links** makes this copy open them, and "Stop
      opening them" undoes it; an installed copy opens them on its own
- [ ] Files, server on this computer: a file's menu, in the tree and on its tab, has **Open with Default App** and
      **Show in Finder** / **Explorer** / **Folder**, which selects the file; a browser and a machine do not have them
- [ ] A script or a file that may run asks "Run this file as a program?" with Cancel focused
- [ ] A server in WSL: **Show in Explorer** selects the file, also with a space in its name

### Start and Recovery

- [ ] `wsl --shutdown`, then open the app on a WSL target: "Starting Termote…" checks off WSL, Termote server and
      Terminals, then the app opens; a `termote://` link opened meanwhile opens its pane after that
- [ ] The server stopped: the startup page goes on to the offline page, whose **Show the app's log** shows the log
- [ ] Kill the page's process (Windows: the app's `msedgewebview2.exe` renderer): the window loads the same page
      again by itself; on macOS, after several times in a few minutes, "Termote stopped responding" with **Reload**
- [ ] Settings > Desktop app > **Open Termote when you log in** (off at first): after the next login Termote runs
      hidden in the tray, and its window opens at once; turned off in Task Manager, Settings says so and **Open
      startup settings** opens that list
- [ ] The app opened at login before the server is up: it goes on to Termote by itself once the server runs
- [ ] `termote restart --port <n>` while the app is open: the terminals come back without reopening the app

### Size, Password and Machines

- [ ] `Ctrl +`, `Ctrl -` and `Ctrl 0` (Cmd on macOS) change the size of every window, from 50% to 200%; the size is
      kept after a restart, and Settings > Desktop app > **Interface size** shows it, with Reset
- [ ] `F11` (macOS `Ctrl+Cmd+F`) turns full screen on and off for that window
- [ ] Settings > Shortcuts refuses these keys for another command
- [ ] Settings > Termote on this computer > **Set a new password**: **Generate one** never shows it; **Type my own**
      wants 8 characters, twice the same; the app is still signed in after the restart, a browser has to sign in again
- [ ] Settings > Machines > Add a machine offers the `Host` names of `~/.ssh/config`; picking one only fills the
      field, and nothing connects before **Connect**. A machine that is offline has **Retry**
- [ ] In a browser, Settings > Machines only lists the machines with their status, and says to add one with the desktop
      app or `termote machine add`; an offline one has **Retry**, except on a view-only device

### Log and Debug Mode

- [ ] Settings > Desktop app > **Desktop app log** shows `desktop.log`, follows it and saves it; **Open logs folder**
      and the menu's **Open Logs Folder** open its folder; it holds no URL, home path or pane name
- [ ] **Debug mode** (off at first, off again after 24 hours) logs the tray's clicks; `--debug` or
      `TERMOTE_DESKTOP_DEBUG=1` turns it on for one run, and Settings says so
- [ ] **Write a goroutine dump**, or `termote-desktop --dump` in a terminal, writes `goroutines-….txt` into the logs
      folder; with no copy running the command says so and exits 1
- [ ] Keep awake on and an agent working: the log has an `awake: holding` line; unplugged without "Also on
      battery", `awake: let go`
- [ ] With Automation on and two approved jobs, no `awake: let go` line comes between them (`awake: holding
      (pending job, …)`); an agent with only a server left in the background is let go 60 minutes after it last
      worked (`awake: let go (limit)`)

## Desktop App Windows

Run on Windows, Linux (GNOME without a tray, and a desktop with one) and macOS (macOS not yet checked: issue #1143).

- [ ] A machine in the sidebar opens a new window on that machine; the main window stays as it was
- [ ] A file in Files and a diff in Changes open a `solo` window; "Open in main window" sends the main window
      there and closes this one
- [ ] Tab/pane and overview from the header, Mod+Enter in the palette; Shift+Click opens a 1100×800 window
- [ ] The 9th window shows the "too many windows" toast; a double click on "Open in new window" opens one window
      and no toast
- [ ] A window for this server and for another machine both open; the diff of a renamed file under a deep
      Vietnamese path opens in a window
- [ ] The terminal in a second window types and receives; the main window's terminal keeps running
- [ ] DevTools (`make build-desktop`; a release package has none) in a second window: `window.__termoteDesktopToken` is gone once the page took it,
      `window.open('/')` answers `null`, `getUserMedia({video:true})` is refused
- [ ] Saving a file from a second window: the dialog sits on that window
- [ ] Changing the target (Windows with WSL): the other windows close before the main window loads the new one
- [ ] Stop the server, then Reload in the main window: it shows the offline page, the other windows close, the
      title falls back; start the server, "Try again": "Open in new window" works at once
- [ ] Closing the main window while others are open quits the app
- [ ] A notification while a second window has focus: no native notification (the page shows its banner);
      clicking one while the app is behind brings the main window forward
- [ ] Reload in a second window reloads only that window, in tray mode and in menu bar mode; Reload in the main
      window takes it back to `/`
- [ ] "Open in main window" from a focused second window, then switch to another app: native notifications show
- [ ] Titles: changing tab or opening a file changes that window's title within a second (title bar, taskbar or
      Dock); `●` while an agent waits; the target's label at the end with two targets
- [ ] A pane title with a bidi control (`printf '\033]2;A\u202eB\a'`): the window title has none
- [ ] A 200-character pane title of `U+2800` and letters: the window title still ends with `— Termote`; the
      server version is only in the menu
- [ ] A release package (`scripts/package-desktop.sh`) cannot be inspected: on macOS Safari's Develop menu does
      not list it under this Mac (a `make build-desktop` build is listed as `termote-desktop`); on Windows F12
      and the context menu's Inspect do nothing; on Linux the context menu has no Inspect Element
- [ ] DevTools (`make build-desktop`): `Window.SetTitle('x')`, `Window.Close()`, `Window.Hide()` of `@wailsio/runtime` are refused in
      every window; copying and pasting more than 512 KB still works; "Open link" still opens the system browser

## Desktop App Installers

CI installs the Windows setup and the Linux packages (`desktop-installer-windows`, `desktop-packages-linux`);
these need a person and the real systems.

- [ ] macOS: open the DMG, start Termote from its window: Settings > About says to drag it to Applications
- [ ] macOS, administrator: drag to `/Applications`, open, self-update from an older release works
- [ ] macOS, standard (non-admin) account: drag to `~/Applications`, open, self-update works
- [ ] Windows (amd64; arm64 too when there is a machine): install without admin, start from the Start menu,
      the setup and its pages are in Vietnamese on a Vietnamese Windows
- [ ] Windows: self-update the installed app from an older release; Installed apps shows the new version
- [ ] Windows: a newer setup while the app runs is refused; after quitting it upgrades and keeps the Desktop
      shortcut choice
- [ ] Windows: uninstall while a portable copy (the zip's exe) runs is refused; after quitting it, uninstall
      without the box keeps the portable copy's sign-in, with the box the next start asks to pair again
- [ ] Linux (Ubuntu 24.04): `sudo apt install ./<deb>`, start from the applications menu (icon shown),
      Settings > About names the package download; `sudo apt remove termote-desktop` leaves no file
- [ ] An app older than the newest release, on a server run from a checkout: the dialog offers only "App only",
      to the newest release, and says the server stays on its version; the app restarts as that version and
      still works with the checkout's server (or shows the page that names how to update Termote)
- [ ] An installed server older than the newest release: the dialog offers "Update server and app" and "App only";
      "App only" moves the app past the server, Settings > About then says the app is newer than Termote
- [ ] A server run from a checkout: no dialog offers to update the server (`termote update` refuses it)
- [ ] Settings > About > Update Termote in the app: no tab opens, Settings closes, the sidebar's bar shows
      "Updating the server" with a percentage that grows while the server's archive downloads and a pulsing bar
      in its other steps, then "Downloading v…" with a percentage that grows, then "v… is ready" with Restart;
      Restart opens the new version; the terminals keep working the whole time
- [ ] The same in a narrow window and in a focus window: the bar is an icon in the header that opens it
- [ ] ✕ while it downloads: "Cancelling…", then the bar goes, no `.termote-desktop-update-*` folder is left
      beside the app; Update Termote again starts over
- [ ] Ready, then quit the app instead of Restart: the next launch opens the new version, and `<it>.old` is gone
      at the launch after that
- [ ] Ready, ✕ (hide), then Update Termote again: the ready bar comes back and nothing downloads again
- [ ] Ready, then a second window of the app from another launch: Restart does not go on, the bar stays ready and
      says to close the other copy first; close it, then Restart: the new version opens, nothing downloaded again
- [ ] Ready, Restart refused by another copy, then quit both: the next launch opens the new version
- [ ] An update to a release that changes the API: after the server restarts the window shows `/desktop/update`
      (never the app-old page) with the progress and Restart
- [ ] Windows: ready, then sign out of Windows: the next launch runs the old version, with no marker left
- [ ] The same with the server inside WSL and on Windows: the percentage shows, and Details never shows a
      `::termote-progress::` line
- [ ] A server too old to tell its progress, or a Homebrew one: the bar only pulses, and the update completes
- [ ] A failed server update: the bar says the update did not finish, Details opens `/desktop/update` with the
      output
- [ ] An app older than the newest release: it downloads the new version by itself, with no dialog, and the bar offers
      Restart; the server keeps its version
- [ ] ✕ during that download skips the version, also at the next launch; ✕ once it is ready hides the bar until the
      next launch, and quitting then installs nothing
- [ ] Settings > Desktop app > **Download updates automatically** off: nothing is downloaded before Update Termote

---

## Build & CI/CD

```bash
make build
make test
```

- [ ] PWA builds without errors: `pnpm --filter termote build`
- [ ] TypeScript compiles: `pnpm --filter termote exec tsc --noEmit`
- [ ] Lint passes: `pnpm --filter termote lint:ci`
- [ ] Go builds without errors: `cd server && go build .`
- [ ] Go tests pass on Linux, macOS and Windows: `cd server && go test ./...`
- [ ] All shell tests pass: `make test`
- [ ] Website CI pipeline runs on push
- [ ] Website deploys successfully

---

## Unit Tests

```bash
pnpm --filter termote test
```

- [ ] All Vitest unit tests pass (hooks, utils, contexts)

## E2E Tests

Against a throwaway server with no saved config, started with the same `TERMOTE_PASS` (or
`TERMOTE_NO_AUTH=true`): Termote keeps only a hash of a saved password, so nothing reads it back.

```bash
TERMOTE_PASS=<pw> pnpm --filter termote test:e2e
```

- [ ] All Playwright tests pass
- [ ] Tests work headless
- [ ] Tests work with `--ui` flag

---

## Notes

_Add any issues or observations during testing:_

-

---

**Tested by:** **\*\***\_\_\_**\*\***

**Date:** **\*\***\_\_\_**\*\***

**Version:** **\*\***\_\_\_**\*\***
