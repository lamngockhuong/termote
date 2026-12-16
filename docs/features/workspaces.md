---
title: "Workspaces and the sidebar"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-16
updated: 2026-12-16
---

# Workspaces and the sidebar

A workspace (a "group" in the code) is what each backend uses to gather tabs: a tmux session, a
Herdr workspace, a Zellij session or a herdr-core space. From the PWA a full-access person creates
one in a folder, renames it, closes it and, where the backend keeps an order, moves it. The server
remembers the last folders used, so the next workspace can start from one of them. Any person may
hide a workspace in this browser only. The sidebar lists the workspaces and their tabs. It has a
detailed and a compact layout, a search box, a filter by agent status, a "blocked first" sort,
swipe actions on touch screens, and Agents and Machines sections. What happens to the tabs inside
a workspace is in [session-tabs.md](session-tabs.md); other machines are in
[machines.md](machines.md); backends in [mux-backends.md](mux-backends.md).

## Where it is reached

| Entry point                                                                                    | Who                                                                                             | Source                                                                                               |
| ---------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------- |
| **New workspace** / **New tmux session** button (first clears an active filter and the search) | Full-access device                                                                              | `pwa/src/components/session-sidebar.tsx:1139-1154`, `:1142-1147`, dialog `pwa/src/App.tsx:3671-3690` |
| A workspace's **⋯** menu, right click, Shift+F10                                               | Any device (Hide); full (rest)                                                                  | `pwa/src/components/session-sidebar.tsx:926-1024`                                                    |
| `POST /api/mux/groups` `{name, cwd}`                                                           | Full-access device                                                                              | `server/mux_groups.go:58-116`                                                                        |
| `PATCH` / `DELETE /api/mux/groups/{id}`                                                        | Full-access device                                                                              | Rename `{name}` or close (`server/mux_groups.go:118-162`)                                            |
| `POST /api/mux/groups/{id}/move` `{index}`                                                     | Full-access device                                                                              | `server/mux_reorder.go:39-43`, `:58-99`                                                              |
| `GET /api/mux/recent-groups`, `DELETE …/{id}`                                                  | Full-access device                                                                              | `server/recent_group_routes.go:27-88`                                                                |
| Settings → layout → **Sidebar layout**, **Blocked sessions first**                             | Any device (they act on the desktop sidebar only, `pwa/src/components/session-sidebar.tsx:407`) | `pwa/src/components/settings-modal.tsx:1524-1537`, `:1613-1623`                                      |

## Behaviour

### What a workspace is on each backend

The PWA names the group after the backend: _workspace_ on a pane-stream backend, _Zellij session_
on Zellij, _tmux session_ otherwise (`pwa/src/App.tsx:775-779`,
`pwa/src/components/group-dialog.tsx:43-53`). The server says what is allowed through capabilities:
`groups` (create and close), `renameGroup` and `reorderGroups` (`server/mux.go:158-164`,
`:202-205`).

| Backend    | Create, close       | Rename                                                             | Move                                                         |
| ---------- | ------------------- | ------------------------------------------------------------------ | ------------------------------------------------------------ |
| tmux/psmux | Yes                 | Yes, except Termote's own session (`server/mux_tmux.go:1513-1514`) | No: no session order (`server/mux_tmux.go:1363`)             |
| Herdr      | Yes                 | Yes (`server/mux_herdr.go:1410-1420`)                              | Herdr 0.8.0+, not on Windows (`server/mux_herdr.go:200-202`) |
| Zellij     | Yes                 | Yes, except `main` (`server/mux_zellij.go:853-855`)                | No (`server/mux_zellij.go:810`)                              |
| herdr-core | Yes, without a name | Once the layout is known (`server/mux_hc_ops.go:61`)               | Same (`server/mux_hc_ops.go:61`, `server/mux_hc_doc.go:431`) |

### Creating a workspace

1. The dialog asks for a name and a directory; on herdr-core only the directory, since the space is
   named after its folder (`pwa/src/App.tsx:781-782`, `pwa/src/components/group-dialog.tsx:96-98`,
   `server/mux_groups.go:71-80`).
2. The PWA refuses an empty name and a name over 64 bytes before sending
   (`pwa/src/components/group-dialog.tsx:205-216`).
3. The server checks the name (at most 64 bytes, no control character, not ending in `;`,
   `server/mux_tmux.go:54-57`). tmux also refuses `: . * ? [ \`, a leading `=` or `-`, and `#` on
   psmux (`server/mux_tmux.go:1370-1373`). Zellij refuses a name `validZellijName` refuses (not passable,
   or ending in `;`) (`server/mux_zellij_cmd.go:370-374`, `server/mux_zellij.go:856`).
4. The server resolves the directory (see below), then creates the group, one create, rename or
   close at a time (`server/mux_groups.go:36-45`, `:81-97`). tmux reads the new session's
   name and directory back and kills it when they differ (`server/mux_tmux.go:1468-1481`).
5. A directory typed as an absolute path is recorded in the recent list; `~` and `~/…` are not (see
   open question 1) (`server/mux_groups.go:102-114`, `server/recent_group_store.go:315-319`).
6. The PWA selects the new workspace's first tab once a snapshot shows it, unless the dialog was
   cancelled meanwhile (`pwa/src/hooks/use-local-sessions.ts:1035-1058`). A hidden workspace's
   name given to the new one is unhidden (`pwa/src/App.tsx:3684-3686`). On a phone the sheet
   closes (`pwa/src/App.tsx:3687-3688`).

### The directory check

- Empty and `~` mean the server user's home; `~/dir` (also `~\dir` on Windows) is under it; no
  shell expands the path; `~user` is refused (`server/mux_groups.go:192-200`, `:233-241`).
- The path must be absolute. On Windows it must start with a drive letter: a UNC path
  (`\\host\share`, `\\?\`, `\\.\`) is refused, since the first stat would send the user's NTLM hash
  to that host (`server/mux_groups.go:243-258`).
- Spaces and invisible format characters around the path are dropped, so a path copied from the
  Files header works (`server/mux_groups.go:223-228`).
- Symlinks are resolved. A missing directory gives `not_found`, a file gives `not_directory`, any
  other stat failure `not_allowed` (`server/mux_groups.go:280-295`, `:260-273`).
- The path, as given and resolved, must not be under the files routes' deny list (system
  directories, key directories, Termote's own) (`server/mux_groups.go:296-302`,
  `server/files.go:167`, `server/serve.go:759-761`).
- The check runs in a goroutine bounded by the request timeout; a hung mount gives `busy`
  (`server/mux_groups.go:204-220`). It only catches mistakes: the shell can `cd` anywhere
  (`server/mux_groups.go:188-191`).

### Recent directories

- The server keeps up to 20 entries, newest first, in `<stateDir>/recent-groups/recent-groups.json`
  (`server/recent_group_store.go:20-30`, `server/install_layout.go:413`). An entry keeps the name,
  the path as typed, the resolved path and the time (`server/recent_group_store.go:49-55`).
- The same resolved directory moves to the top with the new name and keeps its id
  (`server/recent_group_store.go:315-331`). An entry whose name or paths would not be shown is not
  recorded (`server/recent_group_store.go:317-319`). On herdr-core the name is the folder's
  (`server/mux_groups.go:105-110`).
- The dialog shows the list above the fields, five until **Show {n} more**
  (`pwa/src/components/group-dialog.tsx:27`, `:248-303`). A tap fills the name and the directory;
  a name an open group uses becomes `name-2`, `name-3`, … (`pwa/src/components/group-dialog.tsx:32-39`,
  `:174-179`). The person still presses **Create**.
- The ✕ removes an entry on the server; it is hidden at once and put back if the server refuses,
  except `unknown_recent`, which counts as done (`pwa/src/components/group-dialog.tsx:181-197`).
- Reading drops entries now under a denied directory, comparing names only, never stat'ing
  (`server/recent_group_routes.go:43-70`). Hidden workspaces' names are left out
  (`pwa/src/components/group-dialog.tsx:164-169`).
- A file that cannot be read is renamed `recent-groups.json.bad-<ns>` and the list starts again; a
  file from a newer Termote is read only, and the ✕ is not shown
  (`server/recent_group_store.go:285-296`, `:263-265`, `pwa/src/components/group-dialog.tsx:279`).

### Renaming

The name is edited in place in the header. An empty or unchanged name just closes the field; over
64 bytes is refused locally (`pwa/src/components/session-sidebar.tsx:843-866`). Rename is offered
only where `renameGroup` holds, not on the default session, and not on **Other terminals**
(`pwa/src/App.tsx:862-865`, `:783-786`). A hidden workspace stays hidden under its new name
(`pwa/src/App.tsx:857-859`).

### Closing

**Close** asks first and names how many tabs end, with the processes still running. On Zellij it
adds that the session is deleted; on the default session, that Termote starts a new, empty one
(`pwa/src/App.tsx:3634-3662`). tmux kills the session; the next snapshot starts the default one
again (`server/mux_tmux.go:1496-1503`). Zellij runs `delete-session --force`
(`server/mux_zellij.go:919`). Herdr refuses a workspace with linked worktrees (`has_worktrees`, a
warning toast) (`server/mux_herdr.go:1447-1448`, `pwa/src/App.tsx:1918-1930`). **Other terminals**
on herdr-core is closed tab by tab (`pwa/src/hooks/use-local-sessions.ts:1147-1159`).
`unknown_group` shows nothing; other failures a danger toast.

### Moving

**Move up** and **Move down** in the menu, Alt+↑/↓ on a focused row, or drag on desktop
(`pwa/src/components/session-sidebar.tsx:488-493`, `:511-520`). A linked worktree and **Other
terminals** cannot move (`pwa/src/utils/reorder.ts:5-7`); a hidden workspace keeps its place and
the move steps over it (`pwa/src/components/session-sidebar.tsx:488-491`). The server runs one move
at a time, waits at most the mux timeout for the slot, and does not cancel a move when the client
leaves (`server/mux_reorder.go:79-92`). Moving is paused while a search, a filter or "blocked first"
is on, and a disabled menu line says what to undo (`pwa/src/components/session-sidebar.tsx:464-479`,
`:213-240`).

### Hiding workspaces

- **Hide** is in every workspace's menu, on a view-only device too
  (`pwa/src/components/session-sidebar.tsx:926-928`, `:962-977`). The list is kept in this browser
  under `termote-hidden-workspaces`, as keys of machine id and trimmed name
  (`pwa/src/utils/hidden-workspaces.ts:12-16`).
- Hiding also hides the linked worktrees and closes notifications of them
  (`pwa/src/hooks/use-hidden-workspaces.ts:66-79`, through `hiddenGroupIds`,
  `pwa/src/utils/hidden-workspaces.ts:36-42`); **Unhide** on a worktree unhides its checkout
  too (`:83-94`).
- Hidden workspaces leave the drawn list, but moves and counts use the full list
  (`pwa/src/components/session-sidebar.tsx:396-405`). A line under the list says how many are
  hidden, with **Show** (until **Hide again** or a reload) (`:1517-1540`,
  `pwa/src/hooks/use-hidden-workspaces.ts:117-118`).
- A workspace renamed while the page is open keeps its hidden state when the ids are the same
  between two reads (`pwa/src/hooks/use-hidden-workspaces.ts:120-150`). Other tabs of the browser
  follow through the `storage` event (`:153-161`). The service worker gets the list to leave names
  out of a push (`:164-166`). A focus window and a signed-out page save nothing (`:36-45`).

### The sidebar

- **Layout.** On desktop the sidebar is _detailed_ (each workspace with its tabs) or _compact_ (one
  line per workspace, its tabs in the header bar); compact is the default; a phone always lists
  tabs (`pwa/src/utils/sidebar-layout.ts:4-7`, `pwa/src/components/session-sidebar.tsx:406-407`,
  `:1319-1347`). Picking a compact line opens the group's own tab, or with a search its first match
  (`pwa/src/components/session-sidebar.tsx:1341-1347`).
- **Search.** A magnifier shows with more than one session. The box matches every word, case and
  diacritics folded, against the tab's name, description, group name and branch, agents, commands
  and pane labels (`pwa/src/components/session-sidebar.tsx:413-433`,
  `pwa/src/utils/session-search.ts:16-34`, `pwa/src/utils/text-fold.ts:3-14`). Enter opens the first
  match, ↓ focuses it, Esc clears and then closes (`pwa/src/components/session-search-field.tsx:45-54`,
  `pwa/src/components/session-sidebar.tsx:1490-1513`). It is never saved; closing the phone's
  sheet clears it (`pwa/src/components/session-sidebar.tsx:495-500`).
- **Agent filter.** _All_, _Needs you_ (a blocked pane), _Working_ and _Agents_ each with a count (_All_ shows its count only in the labelled variant,
  `pwa/src/components/agent-filter-bar.tsx:108-118`)
  (`pwa/src/utils/session-filter.ts:5-11`, `:33-47`, `pwa/src/components/agent-filter-bar.tsx:108-152`).
  The bar shows only in the detailed layout and while some session runs an agent; otherwise the
  saved filter acts as _All_ (`pwa/src/components/session-sidebar.tsx:408-412`, `:443`,
  `pwa/src/utils/session-filter.ts:66-73`). The filter is saved as `sidebarFilter`
  (`pwa/src/App.tsx:2975-2976`).
- **Blocked first.** With `sortBlockedFirst` on, tabs with a blocked pane come first in each group;
  off in the compact layout, where the switch is disabled (`pwa/src/utils/session-filter.ts:75-80`,
  `pwa/src/components/session-sidebar.tsx:446-458`, `pwa/src/components/settings-modal.tsx:1613-1623`).
- **Swipe.** On a phone, and on a touch-screen desktop row, a row slides 70 px: right shows Edit,
  left shows Remove. A move over 10 px, more sideways than down, starts the slide; a flick over
  0.3 px/ms or a slide over 25 px opens it; a tap closes it
  (`pwa/src/components/swipeable-session-item.tsx:28-29`, `:75-149`,
  `pwa/src/components/session-sidebar.tsx:793-825`). Remove is offered only with more than one tab
  and asks for confirmation (`pwa/src/components/session-sidebar.tsx:353`, `pwa/src/App.tsx:651-665`).
- **Agents.** In the compact layout, under the list: every pane running an agent, by status, each
  opening its pane; resizable, the height kept under `sidebar-agents-height`; nothing while no
  agent runs (`pwa/src/components/session-sidebar.tsx:1901-1911`,
  `pwa/src/components/sidebar-agents.tsx:39-66`, `:103-111`).
- **Machines.** Above the list, the machines this server reaches; nothing without one
  (`pwa/src/components/session-sidebar.tsx:1649`, `:1895`, `pwa/src/components/sidebar-machines.tsx:91-102`);
  see [machines.md](machines.md).

## Permissions

| Role               | May                                                 | May not                                                                                                                                                                                                              |
| ------------------ | --------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Full-access device | Create, rename, close, move; read and remove recent | -                                                                                                                                                                                                                    |
| View-only device   | Hide and unhide, search, filter, change the layout  | Every group route and the recent list: `requireWriteRole` (`server/mux_groups.go:59`, `:119`, `server/mux_reorder.go:62`, `server/recent_group_routes.go:29`, `:75`); no buttons (`pwa/src/App.tsx:835`, `:850-851`) |
| Another site       | -                                                   | Read the recent list (`crossSiteRejection`, `server/recent_group_routes.go:34-37`)                                                                                                                                   |

## Validation and messages

| Code               | When                                                                                                                          | Message                                                |
| ------------------ | ----------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------ |
| `invalid_name`     | Name refused (`server/mux_groups.go:21`)                                                                                      | `shell.group.invalidName`, `…invalidNameTmux`          |
| `invalid_cwd`      | Not absolute, UNC, control character, `~user` (`server/mux_groups.go:228-241`), `#` on psmux (`server/mux_tmux.go:1438-1440`) | `shell.group.invalidCwd`                               |
| `invalid_group_id` | Malformed group id, 400 (`server/mux_groups.go:22`)                                                                           | -                                                      |
| `unknown_group`    | No such group, 404 (`server/mux_groups.go:23`)                                                                                | Nothing shown on a close (`pwa/src/App.tsx:1924-1926`) |
| `not_found`        | No such directory                                                                                                             | `shell.group.notFound`                                 |
| `not_directory`    | A file                                                                                                                        | `shell.group.notDirectory`                             |
| `not_allowed`      | Denied directory, stat failure                                                                                                | `shell.group.notAllowed`                               |
| `busy`             | Hung directory, another group change running                                                                                  | `shell.group.busy`                                     |
| `exists`           | Name taken                                                                                                                    | `shell.group.exists`                                   |
| `unsupported`      | Backend lacks the operation                                                                                                   | `shell.group.unsupported`                              |
| `default_session`  | Rename of the default session                                                                                                 | `shell.group.renameFailed`                             |
| `has_worktrees`    | Herdr close with worktrees                                                                                                    | `shell.group.hasWorktrees`                             |
| Lost reply         | Not a `RequestError`                                                                                                          | `shell.group.maybeCreated`                             |

Sources: `server/mux_groups.go:21-33`, `pwa/src/components/group-dialog.tsx:65-82`, `:222-229`,
`pwa/src/components/session-sidebar.tsx:293-304`. Move refusals (`busy`, `invalid_index`,
`linked_worktree`, `unsupported`) show `shell.move.*` toasts
(`server/mux_reorder.go:13-23`, `pwa/src/components/session-sidebar.tsx:197-210`). Recent errors:
`recent_unavailable`, `newer_format`, `busy`, `unknown_recent` (`server/recent_group_store.go:38-43`);
any other failure is a generic 500 with the detail only logged (`server/recent_group_routes.go:103-114`).

## Data touched

- Backend sessions, workspaces or spaces; `<stateDir>/recent-groups/recent-groups.json` and `recent-groups.lock`, in a 0700 private
  directory (`server/recent_group_store.go:20-22`, `:94-107`).
- Browser storage: `termote-hidden-workspaces`, `sidebar-agents-height`, and the settings
  `sidebarLayout`, `sidebarFilter`, `sortBlockedFirst` in `termote-settings`
  (`pwa/src/hooks/use-settings.ts:83`, `:302-304`, `:373-375`).

## Known limits

- Hiding is by name: two workspaces of one name are hidden together, and it only takes the name off
  the screen (`pwa/src/utils/hidden-workspaces.ts:14-16`).

## Open questions

1. A directory typed as `~/proj` (or `~`) is never added to Recent: `record` gets the path as
   typed and `validCwdForm` refuses anything not absolute, silently (`server/mux_groups.go:111`,
   `server/recent_group_store.go:317-319`). The guide offers `~/dir` and excludes only "a group
   made in the home directory". Should the resolved path be recorded? (Lam Ngoc Khuong)
2. A stat failure other than "missing" (for example permission denied) returns `not_allowed`,
   whose message says the workspace "can't start in that directory", the same as a denied system
   directory (`server/mux_groups.go:293-294`). Should it have its own code? (Lam Ngoc Khuong)
3. Renaming the default session shows the generic `shell.group.renameFailed`, since `renameProblem`
   does not map `default_session` (`pwa/src/components/session-sidebar.tsx:293-304`). The menu hides
   Rename there, so it is reached only by a race. Is that accepted? (Lam Ngoc Khuong)
