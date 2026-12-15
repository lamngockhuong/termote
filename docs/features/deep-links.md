---
title: "Deep links"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-15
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

| Entry point                                  | Who                    | Note                                                                                               |
| -------------------------------------------- | ---------------------- | -------------------------------------------------------------------------------------------------- |
| Address bar `#/s/<group>/<tab>[/<pane>][?…]` | Anyone who can sign in | Read on load and on every hash change (`pwa/src/App.tsx:2072-2102`)                                |
| **Copy link** in the More menu               | Anyone                 | Copies the link of what is on screen (`pwa/src/App.tsx:2239-2247`)                                 |
| `#/overview[?solo=1][&plan=1]`               | Anyone                 | The agent overview, see [agent-overview](agent-overview.md) (`pwa/src/utils/deep-link.ts:144-184`) |
| `termote url [options]`                      | Machine owner          | Prints a link from the command line (`server/cli_url.go:438-523`)                                  |
| Herdr plugin (`termote url --herdr`)         | Herdr user             | Link to the Herdr pane the plugin ran on (`server/cli_url.go:306-328`)                             |
| Notifications                                | Anyone with push       | A notification opens its pane by link (`pwa/src/utils/agent-notify.ts:202`)                        |

## Behaviour

### The address format

`#/s/<group>/<tab>[/<pane>][?view=<view>][&solo=1][&local=1][&file=<path>[&staged=1][&orig=<path>][&place=<id>]]`
(`pwa/src/utils/deep-link.ts:1-17`).

- `group`, `tab` and `pane` are the ids of the snapshot, each URI-encoded. A link with fewer than
  two or more than three parts, or with an empty, `.` or `..` part, is not a link
  (`pwa/src/utils/deep-link.ts:55-73`).
- `view` names a view of the pane. The terminal view is the default and is left out of the
  address (`pwa/src/utils/deep-link.ts:114-131`).
- `file` names a file for the Files view, or a diff for the Changes view, with `staged=1` and
  `orig` choosing the side, and `place` the Files place it is under. It is read only with
  `view=files` or `view=changes`. An absolute path, a drive letter, a backslash, a NUL, or an empty,
  `.` or `..` segment marks the link as naming a bad file (`pwa/src/utils/deep-link.ts:39-112`).
  The path is only a hint: the server still opens it under the pane's root
  (`pwa/src/utils/deep-link.ts:15-17`). Files are described in
  [files-and-changes](files-and-changes.md).
- `solo=1` opens a focus window (`pwa/src/utils/deep-link.ts:7-8`).
- `local=1` comes from the desktop app's `termote://` links. On tmux, where selecting is shared
  by every client, a pane that is not already its session's current one is offered rather than
  selected (`pwa/src/utils/deep-link.ts:8-12`,
  `pwa/src/hooks/use-local-sessions.ts:660-700`). The address written back never keeps it.

### Opening a link in the PWA

- The link waits until the first list of tabs has loaded, then selects once
  (`pwa/src/App.tsx:2072-2117`).
- When no tab has that group and tab id, nothing changes and a toast says so
  (`pwa/src/App.tsx:2118-2124`).
- When the tab exists but the pane does not, the tab opens on its own pane and a toast says the
  pane is gone (`pwa/src/App.tsx:2125-2128`).
- When the link names a view, that view is saved for the pane and shown
  (`pwa/src/App.tsx:2142-2151`). A view the pane does not offer falls back to the first view, the
  terminal (`pwa/src/App.tsx:1038-1039`).
- On tmux, selecting by link makes that window current for every client of the session, as a click
  does (see [session-tabs](session-tabs.md)).

### The address follows the screen

- Switching tab, pane or view replaces the address without adding a history entry, so copying the
  address gives a link to that very pane (`pwa/src/App.tsx:2155-2211`).
- The address carries the pane only where the backend picks panes per device (Herdr, Zellij,
  herdr-core). On tmux the address names group and tab only (`pwa/src/App.tsx:2163-2167`).

### `termote url`

| Option                    | Effect                                                                                                                                                                                             |
| ------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| none                      | Prints the server's main address (`server/cli_url.go:417-436`)                                                                                                                                     |
| `--group <id> --tab <id>` | Adds `#/s/<group>/<tab>`; the two go together (`server/cli_url.go:465-466`)                                                                                                                        |
| `--pane <id>`             | Adds the pane; needs `--group` and `--tab` (`server/cli_url.go:465-466`)                                                                                                                           |
| `--herdr`                 | Reads workspace, tab and pane from the Herdr plugin context, else from the `HERDR_*_ID` variables; cannot be mixed with the three above (`server/cli_url.go:306-328`, `server/cli_url.go:456-464`) |
| `--view <v>`              | One of `terminal`, `chat`, `files`, `changes`, `tasks` (`server/cli_url.go:330-334`, `server/cli_url.go:468-470`)                                                                                  |
| `--qr`                    | Also draws the link as a QR code in the terminal (`server/cli_url.go:490-492`, `server/cli_url.go:524-553`)                                                                                        |
| `--copy`                  | Copies the link with the system's clipboard command, else through the terminal (OSC 52) (`server/cli_url.go:493-499`, `server/cli_url.go:590-616`)                                                 |
| `--open`                  | Opens the link in the browser, signed in where sign-in is on (`server/cli_url.go:509-521`, `server/cli_login_link.go:60-63`)                                                                       |

- The main address is Tailscale's, else the Cloudflare tunnel's, else the first LAN address, else
  `http://127.0.0.1:<port>` (`server/cli_url.go:32-48`).
- Only the link goes to stdout, so `$(termote url)` gets just that; notes and warnings go to stderr
  (`server/cli_url.go:485-489`).
- The ids are URI-encoded as JavaScript does, so the link matches the one the PWA writes
  (`server/cli_url.go:272-302`).
- When the server is not running, it fails with "Termote is not running"
  (`server/cli_url.go:471-474`).
- When `--herdr` is used but the server runs another backend, the link opens the home screen and
  a warning says how to switch (`server/cli_url.go:421`, `server/cli_url.go:430-431`).
- When the web port is off (`--web=false`), there is no address: a session gets a
  `termote://open?group=…&tab=…[&pane=…][&view=…][&target=…]` link for the desktop app instead,
  and `--open` hands it to the desktop app. Without a session it fails
  (`server/cli_url.go:336-370`, `server/cli_url.go:423-427`, `server/cli_url.go:476-483`,
  `server/cli_url.go:500-508`). That link refuses a value over 256 bytes, a control character, or a
  query over 1024 bytes (`server/cli_url.go:340-343`, `server/cli_url.go:356-366`).

## Permissions

| Role                | May                                                          | May not                                                                                                                         |
| ------------------- | ------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------- |
| Full client         | Open any link, which may move tmux's shared window           | Use a link to type or to create or close anything (`pwa/src/utils/deep-link.ts:4-5`)                                            |
| View-only client    | Open a link; on tmux, only to its session's current window   | Move tmux's window (`pwa/src/hooks/use-local-sessions.ts:691-700`); open a Place from a file link (`pwa/src/App.tsx:2061-2065`) |
| No session          | Nothing: the page asks for sign-in first, as for any address |                                                                                                                                 |
| Machine owner (CLI) | Run `termote url`                                            |                                                                                                                                 |

## Validation and messages

| Rule                                    | Where                       | Message                               |
| --------------------------------------- | --------------------------- | ------------------------------------- |
| Unknown group or tab                    | `pwa/src/App.tsx:2122`      | `shell.link.noSession`                |
| Unknown pane                            | `pwa/src/App.tsx:2127`      | `shell.link.noPane`                   |
| Linked file missing or not allowed      | `pwa/src/App.tsx:2066-2069` | `shell.link.fileMissing`              |
| `url` given a positional argument       | `server/cli_url.go:452-454` | usage error                           |
| `--group` without `--tab`, and the like | `server/cli_url.go:465-466` | usage error                           |
| `--herdr` outside Herdr                 | `server/cli_url.go:325-327` | "no Herdr workspace and tab found: …" |

## Data touched

Nothing is stored. The PWA keeps the view a link named for its pane, as switching views does
(`pwa/src/App.tsx:2144`).

## Known limits

- A tmux id for a session other than Termote's own uses tmux's session id (`$3`), which changes
  when the tmux server restarts, so such a link stops working then
  (`website/src/content/docs/usage/sessions.mdx:424-427`).
- A link opened in a focus window keeps nothing on the device
  (`pwa/src/utils/deep-link.ts:7-8`).

## Open questions

1. The user doc lists `view=terminal|chat|files|changes`
   (`website/src/content/docs/usage/sessions.mdx:421`), but `termote url --view` also takes
   `tasks` (`server/cli_url.go:330-334`). Should the doc list `tasks`? (Lam Ngoc Khuong)
2. The PWA writes no pane into the address on tmux, while `termote url --pane` adds one on any
   backend, and on tmux opening it moves tmux's focus to that pane for every client
   (`server/cli_url.go:291-302`, `pwa/src/hooks/use-local-sessions.ts:680-708`). Is a pane in a tmux
   link meant to be supported? (Lam Ngoc Khuong)
