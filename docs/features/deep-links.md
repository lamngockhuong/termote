---
title: "Deep links"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-24
---

# Deep links

Every pane in Termote has an address, such as `http://127.0.0.1:7680/#/s/main/0?view=chat`, that
opens that workspace, tab, pane and view directly. A person copies it from the address bar or from
**Copy link**, sends it to another device, or gets one printed by `termote url`. The part after
`#` never reaches the server, so the server has no route for links and never logs them. A link
only selects what to show: it never types keys, and never creates or closes a tab. Tabs and their
ids are described in [session-tabs](session-tabs.md); focus windows opened from a link are in
[open-in-windows](open-in-windows.md).

## Where it is reached

| Entry point                                  | Who                    | Note                                                                                                    |
| -------------------------------------------- | ---------------------- | ------------------------------------------------------------------------------------------------------- |
| Address bar `#/s/<group>/<tab>[/<pane>][?…]` | Anyone who can sign in | Read on load and on every hash change (`pwa/src/App.tsx#App`)                                           |
| **Copy link** in the More menu               | Anyone                 | Copies the link of what is on screen (`pwa/src/App.tsx#copyLink`)                                       |
| `#/overview[?solo=1][&plan=1[&job=<id>]]`    | Anyone                 | The agent overview, see [agent-overview](agent-overview.md) (`pwa/src/utils/deep-link.ts#Screen`)       |
| `termote url [options]`                      | Machine owner          | Prints a link from the command line (`server/cli_url.go#cli.cmdURL`)                                    |
| Herdr plugin (`termote url --herdr`)         | Herdr user             | Link to the Herdr pane the plugin ran on (`server/cli_url.go#cli.herdrContext`); see Herdr plugin below |
| Notifications                                | Anyone with push       | A notification opens its pane by link (`pwa/src/utils/agent-notify.ts#hash`)                            |

## Behaviour

### The address format

`#/s/<group>/<tab>[/<pane>][?view=<view>][&solo=1][&local=1][&file=<path>[&staged=1][&orig=<path>][&place=<id>]]`
(`pwa/src/utils/deep-link.ts`).

- `group`, `tab` and `pane` are the ids of the snapshot, each URI-encoded. A link with fewer than
  two or more than three parts, or with an empty, `.` or `..` part, is not a link
  (`pwa/src/utils/deep-link.ts#parseDeepLink`).
- `view` names a view of the pane. The terminal view is the default and is left out of the address
  (`pwa/src/utils/deep-link.ts#formatDeepLink`).
- `file` names a file for the Files view, or a diff for the Changes view, with `staged=1` and `orig`
  choosing the side, and `place` the Files place it is under. It is read only with `view=files` or
  `view=changes`. An absolute path, a drive letter, a backslash, a NUL, or an empty, `.` or `..`
  segment marks the link as naming a bad file, and so does a `place` that is not 1 to 64 characters
  of `[A-Za-z0-9_-]` or an `orig` that fails the same path check
  (`pwa/src/utils/deep-link.ts#FILE_VIEWS`, `#PLACE_ID`, `#fileTarget`). The path is only a hint:
  the server still opens it under the pane's root (`pwa/src/utils/deep-link.ts`). Files are
  described in [files-and-changes](files-and-changes.md).
- `solo=1` opens a focus window (`pwa/src/utils/deep-link.ts`).
- `local=1` comes from the desktop app's `termote://` links. On tmux, where selecting is shared by
  every client, a pane that is not already its session's current one is offered rather than selected
  (`pwa/src/utils/deep-link.ts`, `pwa/src/hooks/use-local-sessions.ts#switchSession`). The address
  written back never keeps it.

### Opening a link in the PWA

- The link waits until the first list of tabs has loaded, then selects once (`pwa/src/App.tsx#App`).
- When no tab has that group and tab id, nothing changes and a toast says so
  (`pwa/src/App.tsx#App`).
- When the tab exists but the pane does not, the tab opens on its own pane and a toast says the pane
  is gone (`pwa/src/App.tsx#App`).
- When the link names a view, that view is saved for the pane and shown (`pwa/src/App.tsx#App`). A
  view the pane does not offer falls back to the first view, the terminal
  (`pwa/src/App.tsx#currentView`).
- A link naming a bad file shows `shell.link.fileMissing` before any request; a Changes link whose
  diff is not found shows `shell.link.noChanges` (`pwa/src/App.tsx#openLinkFile`).
- On tmux a link may still name a pane: the PWA gives that pane tmux's focus with the window, on
  purpose, and the PWA's own notifications build such links on every backend
  (`pwa/src/hooks/use-local-sessions.ts#switchSession`, `server/mux_tmux.go#tmuxMux.SelectTab`,
  `pwa/src/utils/agent-notify.ts#notificationContent`).
- On tmux, selecting by link makes that window current for every client of the session, as a click
  does (see [session-tabs](session-tabs.md)).

### The address follows the screen

- Switching tab, pane or view replaces the address without adding a history entry, so copying the
  address gives a link to that very pane (`pwa/src/App.tsx#App`).
- The address carries the pane only where the backend picks panes per device (Herdr, Zellij,
  herdr-core). On tmux the address bar names group and tab only (`pwa/src/App.tsx#currentLink`).
- In the desktop app, whose page has no address another device can open, **Copy link** puts the same
  link on the server's web address: the one the app's **Copy &lt;address&gt;** names (Tailscale's, else
  Cloudflare's, else the LAN address, else this computer's), with the machine open. The item is
  hidden while there is none: the web port is off, or the server is not running or not healthy
  (`pwa/src/App.tsx#copyLink`, `pwa/src/hooks/use-desktop-web-address.ts#useDesktopWebAddress`,
  `desktop/internal/core/webtoggle.go#WebLinks`).

### `termote url`

| Option                    | Effect                                                                                                                                                                                                                |
| ------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| none                      | Prints the server's main address (`server/cli_url.go#cli.resolveLink`)                                                                                                                                                |
| `--group <id> --tab <id>` | Adds `#/s/<group>/<tab>`; the two go together (`server/cli_url.go#cli.cmdURL`)                                                                                                                                        |
| `--pane <id>`             | Adds the pane; needs `--group` and `--tab` (`server/cli_url.go#cli.cmdURL`)                                                                                                                                           |
| `--herdr`                 | Reads workspace, tab and pane from the Herdr plugin context, else from the `HERDR_*_ID` variables; cannot be mixed with the three above (`server/cli_url.go#cli.herdrContext`, `#cli.cmdURL`)                         |
| `--view <v>`              | One of `terminal`, `chat`, `files`, `changes`, `tasks` (`server/cli_url.go#linkViews`, `#cli.cmdURL`)                                                                                                                 |
| `--qr`                    | Also draws the link as a QR code in the terminal (`server/cli_url.go#cli.cmdURL`, `#qrText`)                                                                                                                          |
| `--copy`                  | Copies the link with the system's clipboard command, else through the terminal (OSC 52) when stdout is a terminal, else fails with "no clipboard command was found" (`server/cli_url.go#cli.cmdURL`, `#cli.copyText`) |
| `--open`                  | Opens the link in the browser, signed in where sign-in is on (`server/cli_url.go#cli.cmdURL`, `server/cli_login_link.go#cli.openApp`)                                                                                 |

- The main address is Tailscale's, else the Cloudflare tunnel's, else the first LAN address, else
  `http://127.0.0.1:<port>` (`server/cli_url.go#cli.accessURLs`); `termote status --json` gives it as `urls.primary`.
- LAN addresses are ordered by the cards' routes (`server/lan_addresses.go#orderLANAddresses`): a real card with a
  gateway, any other card with one, a real card without, a VPN. The rest (a container's bridge, a host-only card)
  come last in `urls.lan` and are never the main address, even when no other is left. Where the routes cannot be
  read, the system's order stays and the first one is taken.
- Only the link goes to stdout, so `$(termote url)` gets just that; notes and warnings go to stderr
  (`server/cli_url.go#cli.cmdURL`).
- The ids are URI-encoded as JavaScript does, so the link matches the one the PWA writes
  (`server/cli_url.go#encodeURIComponent`, `#deepLink`, `#deepLink.hash`).
- When the server is not running, it fails with "Termote is not running"
  (`server/cli_url.go#cli.cmdURL`).
- When `--herdr` is used but the server runs another backend, the link opens the home screen and a
  warning says how to switch (`server/cli_url.go#cli.resolveLink`).
- When the web port is off (`--web=false`), there is no address: a session gets a
  `termote://open?group=…&tab=…[&pane=…][&view=…][&target=…]` link for the desktop app instead, and
  `--open` hands it to the desktop app. Without a session it fails
  (`server/cli_url.go#appLinkScheme`, `#cli.resolveLink`, `#cli.cmdURL`). That link refuses a value
  of `.` or `..`, over 256 bytes, not valid UTF-8 or with a control or format (bidi) character, and
  a query over 1024 bytes (`server/cli_url.go#appLinkMaxQuery`, `#deepLink.appLink`,
  `#appLinkControl`).

### Herdr plugin

The Herdr plugin (`herdr-plugin/`, Herdr 0.7.4 or later) runs the `termote` binary; it holds no
logic of its own (`herdr-plugin/herdr-plugin.toml`).

- Its actions, on a pane or workspace: show a popup panel with the link, QR code and server
  controls; open this pane in the browser (`url --herdr --open`); copy the link
  (`url --herdr --copy`); start, stop and restart the server (`herdr-plugin/herdr-plugin.toml`).
- On Linux and macOS the commands go through `bin/termote.sh`, which also tries the install's own
  paths when Herdr's PATH lacks `~/.local/bin`, prefers a copy that has the plugin's commands, and
  keeps a popup open on an error until a key is pressed (`herdr-plugin/bin/termote.sh#hold`,
  `#candidates`).
- Herdr allows each id once, so Windows, where the installer puts Termote on the user PATH, has its
  own entries with a `-windows` suffix (`herdr-plugin/herdr-plugin.toml`).
- The user doc is `website/src/content/docs/usage/herdr-plugin.mdx`.

## Permissions

| Role                | May                                                          | May not                                                                                                                                  |
| ------------------- | ------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------- |
| Full client         | Open any link, which may move tmux's shared window           | Use a link to type or to create or close anything (`pwa/src/utils/deep-link.ts`)                                                         |
| View-only client    | Open a link; on tmux, only to its session's current window   | Move tmux's window (`pwa/src/hooks/use-local-sessions.ts#switchSession`); open a Place from a file link (`pwa/src/App.tsx#openLinkFile`) |
| No session          | Nothing: the page asks for sign-in first, as for any address |                                                                                                                                          |
| Machine owner (CLI) | Run `termote url`                                            |                                                                                                                                          |

## Validation and messages

| Rule                                    | Where                                | Message                               |
| --------------------------------------- | ------------------------------------ | ------------------------------------- |
| Unknown group or tab                    | `pwa/src/App.tsx#App`                | `shell.link.noSession`                |
| Unknown pane                            | `pwa/src/App.tsx#App`                | `shell.link.noPane`                   |
| Linked file missing or not allowed      | `pwa/src/App.tsx#openLinkFile`       | `shell.link.fileMissing`              |
| Bad file, place or orig in the link     | `pwa/src/App.tsx#openLinkFile`       | `shell.link.fileMissing`              |
| Linked diff not found                   | `pwa/src/App.tsx#openLinkFile`       | `shell.link.noChanges`                |
| `url` given a positional argument       | `server/cli_url.go#cli.cmdURL`       | usage error                           |
| `--group` without `--tab`, and the like | `server/cli_url.go#cli.cmdURL`       | usage error                           |
| `--herdr` outside Herdr                 | `server/cli_url.go#cli.herdrContext` | "no Herdr workspace and tab found: …" |

## Data touched

Nothing is stored. The PWA keeps the view a link named for its pane, as switching views does
(`pwa/src/App.tsx#App`).

## Known limits

- A tmux id for a session other than Termote's own uses tmux's session id (`$3`), which changes when
  the tmux server restarts, so such a link stops working then
  (`website/src/content/docs/usage/sessions.mdx#deep-links`).
- A Zellij id comes from the session name, so renaming a session outside Termote breaks the link
  (`website/src/content/docs/usage/sessions.mdx#deep-links`).
- A link opened in a focus window keeps nothing on the device (`pwa/src/utils/deep-link.ts`).

## Open questions

1. The user doc lists `view=terminal|chat|files|changes`
   (`website/src/content/docs/usage/sessions.mdx#deep-links`), but `termote url --view` also takes
   `tasks` (`server/cli_url.go#linkViews`); that doc line also lacks `local=1` and `place`. Should
   the doc list them? (Lam Ngoc Khuong)
2. The PWA accepts a pane in a tmux link and moves tmux's focus to it, as notifications use, but the
   user doc says tmux links have "no `pane`"
   (`website/src/content/docs/usage/sessions.mdx#deep-links`). Should the doc change? (Lam Ngoc
   Khuong)
