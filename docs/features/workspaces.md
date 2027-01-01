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

| Entry point                                                                                    | Who                                                                                                 | Source                                                                                        |
| ---------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------- |
| **New workspace** / **New tmux session** button (first clears an active filter and the search) | Full-access device                                                                                  | `pwa/src/components/session-sidebar.tsx#newGroupButton`, dialog `pwa/src/App.tsx#GroupDialog` |
| A workspace's **⋯** menu, right click, Shift+F10                                               | Any device (Hide); full (rest)                                                                      | `pwa/src/components/session-sidebar.tsx#groupMenuItems`                                       |
| `POST /api/mux/groups` `{name, cwd}`                                                           | Full-access device                                                                                  | `server/mux_groups.go#groupAPI.handleCreate`                                                  |
| `PATCH` / `DELETE /api/mux/groups/{id}`                                                        | Full-access device                                                                                  | Rename `{name}` or close (`server/mux_groups.go#groupAPI.handleGroup`)                        |
| `POST /api/mux/groups/{id}/move` `{index}`                                                     | Full-access device                                                                                  | `server/mux_reorder.go#registerReorderRoutes`, `#reorderAPI.handle`                           |
| `GET /api/mux/recent-groups`, `DELETE …/{id}`                                                  | Full-access device                                                                                  | `server/recent_group_routes.go#registerRecentGroupRoutes`                                     |
| Settings → layout → **Sidebar layout**, **Blocked sessions first**                             | Any device (they act on the desktop sidebar only, `pwa/src/components/session-sidebar.tsx#compact`) | `pwa/src/components/settings-modal.tsx#SettingsModal`                                         |

## Behaviour

### What a workspace is on each backend

The PWA names the group after the backend: _workspace_ on a pane-stream backend, _Zellij session_ on
Zellij, _tmux session_ otherwise (`pwa/src/App.tsx#groupKind`,
`pwa/src/components/group-dialog.tsx#GROUP_NOUN`, `#groupNoun`). The server says what is allowed
through capabilities: `groups` (create and close), `renameGroup` and `reorderGroups`
(`server/mux.go#Caps.Groups`, `#Caps.RenameGroup`, `#Caps.ReorderGroups`).

| Backend    | Create, close       | Rename                                                                       | Move                                                                             |
| ---------- | ------------------- | ---------------------------------------------------------------------------- | -------------------------------------------------------------------------------- |
| tmux/psmux | Yes                 | Yes, except Termote's own session (`server/mux_tmux.go#tmuxMux.RenameGroup`) | No: no session order (`server/mux_tmux.go#tmuxMux.MoveGroup`)                    |
| Herdr      | Yes                 | Yes (`server/mux_herdr.go#herdrMux.RenameGroup`)                             | Herdr 0.8.0+, not on Windows (`server/mux_herdr.go#herdrCanReorder`)             |
| Zellij     | Yes                 | Yes, except `main` (`server/mux_zellij.go#zellijMux.RenameGroup`)            | No (`server/mux_zellij.go#zellijMux.MoveGroup`)                                  |
| herdr-core | Yes, without a name | Once the layout is known (`server/mux_hc_ops.go#hcMux.Caps`)                 | Same (`server/mux_hc_ops.go#hcMux.Caps`, `server/mux_hc_doc.go#hcMux.MoveGroup`) |

### Creating a workspace

1. The dialog asks for a name and a directory; on herdr-core only the directory, since the space is
   named after its folder (`pwa/src/App.tsx#namedGroups`, `#newGroupNamed`,
   `pwa/src/components/group-dialog.tsx#Props.named`, `server/mux_groups.go#groupAPI.handleCreate`).
2. The PWA refuses an empty name and a name over 64 bytes before sending
   (`pwa/src/components/group-dialog.tsx#submit`).
3. The server checks the name (at most 64 bytes, no control character, not ending in `;`,
   `server/mux_tmux.go#validateTmuxTarget`). tmux also refuses `: . * ? [ \`, a leading `=` or `-`,
   and `#` on psmux (`server/mux_tmux.go#validTmuxGroupName`). Zellij refuses a name
   `validZellijName` refuses (not passable, or ending in `;`)
   (`server/mux_zellij_cmd.go#validZellijName`, `server/mux_zellij.go#zellijMux.RenameGroup`).
4. The server resolves the directory (see below), then creates the group, one create, rename or
   close at a time (`server/mux_groups.go#groupAPI`, `#groupAPI.handleCreate`). tmux reads the new
   session's name and directory back and kills it when they differ
   (`server/mux_tmux.go#tmuxMux.NewGroup`).
5. A directory typed as an absolute path is recorded in the recent list; `~` and `~/…` are not (see
   open question 1) (`server/mux_groups.go#groupAPI.handleCreate`,
   `server/recent_group_store.go#recentGroupStore.record`).
6. The PWA selects the new workspace's first tab once a snapshot shows it, unless the dialog was
   cancelled meanwhile (`pwa/src/hooks/use-local-sessions.ts#showNewGroup`, `#createGroup`). A
   hidden workspace's name given to the new one is unhidden (`pwa/src/App.tsx#GroupDialog`). On a
   phone the sheet closes (`pwa/src/App.tsx#GroupDialog`).
7. On a desktop the new workspace's terminal takes the keyboard focus once the dialog is closed and a
   snapshot lists the workspace, unless the person moved the focus elsewhere in the meantime, as a
   new tab's does. A worktree created or opened from its dialog does the same
   (`pwa/src/App.tsx#noteMadeGroup`, `#focusNewTerminal`).

### The directory check

- Empty and `~` mean the server user's home; `~/dir` (also `~\dir` on Windows) is under it; no shell
  expands the path; `~user` is refused (`server/mux_groups.go#resolveGroupCwd`, `#homeRelativeCwd`).
- The path must be absolute. On Windows it must start with a drive letter: a UNC path
  (`\\host\share`, `\\?\`, `\\.\`) is refused, since the first stat would send the user's NTLM hash
  to that host (`server/mux_groups.go#validCwdForm`).
- Spaces and invisible format characters around the path are dropped, so a path copied from the
  Files header works (`server/mux_groups.go#trimCwdInput`).
- Symlinks are resolved. A missing directory gives `not_found`, a file gives `not_directory`, any
  other stat failure `not_allowed` (`server/mux_groups.go#checkGroupCwd`, `#missingCwd`).
- The path, as given and resolved, must not be under the files routes' deny list (system
  directories, key directories, Termote's own) (`server/mux_groups.go#checkGroupCwd`,
  `server/files.go#registerFilesRoutes`, `server/serve.go#buildServerWith`).
- The check runs in a goroutine bounded by the request timeout; a hung mount gives `busy`
  (`server/mux_groups.go#resolveGroupCwd`). It only catches mistakes: the shell can `cd` anywhere
  (`server/mux_groups.go#resolveGroupCwd`).

### Recent directories

- The server keeps up to 20 entries, newest first, in `<stateDir>/recent-groups/recent-groups.json`
  (`server/recent_group_store.go#recentGroupsFile`, `server/install_layout.go#cli.recentGroupsDir`).
  An entry keeps the name, the path as typed, the resolved path and the time
  (`server/recent_group_store.go#recentGroup`).
- The same resolved directory moves to the top with the new name and keeps its id
  (`server/recent_group_store.go#recentGroupStore.record`). An entry whose name or paths would not
  be shown is not recorded (`server/recent_group_store.go#recentGroupStore.record`). On herdr-core
  the name is the folder's (`server/mux_groups.go#groupAPI.handleCreate`).
- The dialog shows the list above the fields, five until **Show {n} more**
  (`pwa/src/components/group-dialog.tsx#RECENT_SHOWN`, `#IconButton`). A tap fills the name and the
  directory; a name an open group uses becomes `name-2`, `name-3`, …
  (`pwa/src/components/group-dialog.tsx#freeGroupName`, `#pickRecent`). The person still presses
  **Create**.
- The ✕ removes an entry on the server; it is hidden at once and put back if the server refuses,
  except `unknown_recent`, which counts as done
  (`pwa/src/components/group-dialog.tsx#removeRecent`).
- Reading drops entries now under a denied directory, comparing names only, never stat'ing
  (`server/recent_group_routes.go#registerRecentGroupRoutes`). Hidden workspaces' names are left out
  (`pwa/src/components/group-dialog.tsx#hiddenNames`, `#recentGroups`).
- A file that cannot be read is renamed `recent-groups.json.bad-<ns>` and the list starts again; a
  file from a newer Termote is read only, and the ✕ is not shown
  (`server/recent_group_store.go#recentGroupStore.setAsideLocked`, `#recentGroupStore.changeWithin`,
  `pwa/src/components/group-dialog.tsx#GroupDialog`).

### Renaming

The name is edited in place in the header. An empty or unchanged name just closes the field; over 64
bytes is refused locally (`pwa/src/components/session-sidebar.tsx#saveGroupRename`). Rename is
offered only where `renameGroup` holds, not on the default session, and not on **Other terminals**
(`pwa/src/App.tsx#groupActions`, `#isDefaultGroup`). A hidden workspace stays hidden under its new
name (`pwa/src/App.tsx#groupActions`).

### Closing

**Close** asks first and names how many tabs end, with the processes still running. On Zellij it
adds that the session is deleted; on the default session, that Termote starts a new, empty one
(`pwa/src/App.tsx#App`). tmux kills the session; the next snapshot starts the default one again
(`server/mux_tmux.go#tmuxMux.CloseGroup`). Zellij runs `delete-session --force`
(`server/mux_zellij.go#zellijMux.CloseGroup`). Herdr refuses a workspace with linked worktrees
(`has_worktrees`, a warning toast) (`server/mux_herdr.go#herdrGroupError`,
`pwa/src/App.tsx#confirmGroupClose`). **Other terminals** on herdr-core is closed tab by tab
(`pwa/src/hooks/use-local-sessions.ts#closeGroup`). `unknown_group` shows nothing; other failures a
danger toast.

### Moving

**Move up** and **Move down** in the menu, Alt+↑/↓ on a focused row, or drag on desktop
(`pwa/src/components/session-sidebar.tsx#groupStep`, `#stepGroup`, `#dragProps`). A linked worktree
and **Other terminals** cannot move (`pwa/src/utils/reorder.ts#movableGroups`); a hidden workspace
keeps its place and the move steps over it (`pwa/src/components/session-sidebar.tsx#groupStep`). The
server runs one move at a time, waits at most the mux timeout for the slot, and does not cancel a
move when the client leaves (`server/mux_reorder.go#reorderAPI.handle`). Moving is paused while a
search, a filter or "blocked first" is on, and a disabled menu line says what to undo
(`pwa/src/components/session-sidebar.tsx#SessionSidebar`, `#reorderPausedHint`).

### Hiding workspaces

- **Hide** is in every workspace's menu, on a view-only device too
  (`pwa/src/components/session-sidebar.tsx#groupMenuItems`). The list is kept in this browser under
  `termote-hidden-workspaces`, as keys of machine id and trimmed name
  (`pwa/src/utils/hidden-workspaces.ts#hiddenKey`).
- Hiding also hides the linked worktrees and closes notifications of them
  (`pwa/src/hooks/use-hidden-workspaces.ts#hide`, through `hiddenGroupIds`,
  `pwa/src/utils/hidden-workspaces.ts#hiddenGroupIds`); **Unhide** on a worktree unhides its
  checkout too (`pwa/src/utils/hidden-workspaces.ts#writeHiddenForWorker`).
- Hidden workspaces leave the drawn list, but moves and counts use the full list
  (`pwa/src/components/session-sidebar.tsx#hiddenSet`, `#listedGroups`, `#listedSessions`). A line
  under the list says how many are hidden, with **Show** (until **Hide again** or a reload)
  (`pwa/src/components/session-sidebar.tsx#hiddenCount`, `#hiddenLine`,
  `pwa/src/hooks/use-hidden-workspaces.ts#reveal`, `#rehide`).
- A workspace renamed while the page is open keeps its hidden state when the ids are the same
  between two reads (`pwa/src/hooks/use-hidden-workspaces.ts#lastNames`). Other tabs of the browser
  follow through the `storage` event (`pwa/src/hooks/use-hidden-workspaces.ts#useHiddenWorkspaces`).
  The service worker gets the list to leave names out of a push
  (`pwa/src/hooks/use-hidden-workspaces.ts#useHiddenWorkspaces`). A focus window and a signed-out
  page save nothing (`pwa/src/hooks/use-hidden-workspaces.ts#save`).

### The sidebar

- **Layout.** On desktop the sidebar is _detailed_ (each workspace with its tabs) or _compact_ (one
  line per workspace, its tabs in the header bar); compact is the default; a phone always lists tabs
  (`pwa/src/utils/sidebar-layout.ts#SidebarLayout`, `#DEFAULT_SIDEBAR_LAYOUT`,
  `pwa/src/components/session-sidebar.tsx#compact`, `#renderCompactGroup`). Picking a compact line
  opens the group's own tab, or with a search its first match
  (`pwa/src/components/session-sidebar.tsx#select`).
- **Search.** A magnifier shows with more than one session. The box matches every word, case and
  diacritics folded, against the tab's name, description, group name and branch, agents, commands
  and pane labels (`pwa/src/components/session-sidebar.tsx#SessionSidebar`,
  `pwa/src/utils/session-search.ts#matchesQuery`, `pwa/src/utils/text-fold.ts#fold`,
  `#searchTerms`). Enter opens the first match, ↓ focuses it, Esc clears and then closes
  (`pwa/src/components/session-search-field.tsx#onKey`,
  `pwa/src/components/session-sidebar.tsx#firstMatch`, `#searchField`). It is never saved; closing
  the phone's sheet clears it (`pwa/src/components/session-sidebar.tsx#SessionSidebar`).
- **Agent filter.** _All_, _Needs you_ (a blocked pane), _Working_ and _Agents_ each with a count
  (_All_ shows its count only in the labelled variant,
  `pwa/src/components/agent-filter-bar.tsx#options`)
  (`pwa/src/utils/session-filter.ts#SIDEBAR_FILTERS`, `#SidebarFilter`, `#matchesFilter`,
  `pwa/src/components/agent-filter-bar.tsx#AgentFilterBar`). The bar shows only in the detailed
  layout and while some session runs an agent; otherwise the saved filter acts as _All_
  (`pwa/src/components/session-sidebar.tsx#activeFilter`, `#filtering`, `#showFilterBar`,
  `pwa/src/utils/session-filter.ts#effectiveFilter`). The filter is saved as `sidebarFilter`
  (`pwa/src/App.tsx#App`).
- **Blocked first.** With `sortBlockedFirst` on, tabs with a blocked pane come first in each group;
  off in the compact layout, where the switch is disabled
  (`pwa/src/utils/session-filter.ts#blockedFirst`,
  `pwa/src/components/session-sidebar.tsx#sortsBlocked`, `#arrange`,
  `pwa/src/components/settings-modal.tsx#SettingsModal`).
- **Swipe.** On a phone, and on a touch-screen desktop row, a row slides 70 px: right shows Edit,
  left shows Remove. A move over 10 px, more sideways than down, starts the slide; a flick over 0.3
  px/ms or a slide over 25 px opens it; a tap closes it
  (`pwa/src/components/swipeable-session-item.tsx#ACTION_WIDTH`, `#SWIPE_THRESHOLD`,
  `#handleTouchMove`, `#handleTouchEnd`, `pwa/src/components/session-sidebar.tsx#renderDesktopItem`,
  `#renderItem`). Remove is offered only with more than one tab and asks for confirmation
  (`pwa/src/components/session-sidebar.tsx#canRemove`, `pwa/src/App.tsx#requestRemove`,
  `#cancelRemove`, `#confirmRemove`).
- **Agents.** In the compact layout, under the list: every pane running an agent, by status, each
  opening its pane; resizable, the height kept under `sidebar-agents-height`; nothing while no agent
  runs (`pwa/src/components/session-sidebar.tsx#SidebarAgents`,
  `pwa/src/components/sidebar-agents.tsx#AGENTS_HEIGHT_DEFAULT`, `#SidebarAgents`).
- **Machines.** Above the list, the machines this server reaches; nothing without one
  (`pwa/src/components/session-sidebar.tsx#Sheet`, `#SessionSidebar`,
  `pwa/src/components/sidebar-machines.tsx#SidebarMachines`); see [machines.md](machines.md).

## Permissions

| Role               | May                                                 | May not                                                                                                                                                                                                                                                                                          |
| ------------------ | --------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Full-access device | Create, rename, close, move; read and remove recent | -                                                                                                                                                                                                                                                                                                |
| View-only device   | Hide and unhide, search, filter, change the layout  | Every group route and the recent list: `requireWriteRole` (`server/mux_groups.go#groupAPI.handleCreate`, `#groupAPI.handleGroup`, `server/mux_reorder.go#reorderAPI.handle`, `server/recent_group_routes.go#registerRecentGroupRoutes`); no buttons (`pwa/src/App.tsx#reorder`, `#groupActions`) |
| Another site       | -                                                   | Read the recent list (`crossSiteRejection`, `server/recent_group_routes.go#registerRecentGroupRoutes`)                                                                                                                                                                                           |

## Validation and messages

| Code               | When                                                                                                                                         | Message                                                        |
| ------------------ | -------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------- |
| `invalid_name`     | Name refused (`server/mux_groups.go#errInvalidGroupName`)                                                                                    | `shell.group.invalidName`, `…invalidNameTmux`                  |
| `invalid_cwd`      | Not absolute, UNC, control character, `~user` (`server/mux_groups.go#homeRelativeCwd`), `#` on psmux (`server/mux_tmux.go#tmuxMux.NewGroup`) | `shell.group.invalidCwd`                                       |
| `invalid_group_id` | Malformed group id, 400 (`server/mux_groups.go#errInvalidGroupID`)                                                                           | -                                                              |
| `unknown_group`    | No such group, 404 (`server/mux_groups.go#errUnknownGroup`)                                                                                  | Nothing shown on a close (`pwa/src/App.tsx#confirmGroupClose`) |
| `not_found`        | No such directory                                                                                                                            | `shell.group.notFound`                                         |
| `not_directory`    | A file                                                                                                                                       | `shell.group.notDirectory`                                     |
| `not_allowed`      | Denied directory, stat failure                                                                                                               | `shell.group.notAllowed`                                       |
| `busy`             | Hung directory, another group change running                                                                                                 | `shell.group.busy`                                             |
| `exists`           | Name taken                                                                                                                                   | `shell.group.exists`                                           |
| `unsupported`      | Backend lacks the operation                                                                                                                  | `shell.group.unsupported`                                      |
| `default_session`  | Rename of the default session                                                                                                                | `shell.group.renameFailed`                                     |
| `has_worktrees`    | Herdr close with worktrees                                                                                                                   | `shell.group.hasWorktrees`                                     |
| Lost reply         | Not a `RequestError`                                                                                                                         | `shell.group.maybeCreated`                                     |

Sources: `server/mux_groups.go#errInvalidGroupName`,
`pwa/src/components/group-dialog.tsx#groupProblem`, `#submit`,
`pwa/src/components/session-sidebar.tsx#renameProblem`. Move refusals (`busy`, `invalid_index`,
`linked_worktree`, `unsupported`) show `shell.move.*` toasts
(`server/mux_reorder.go#errInvalidIndex`, `pwa/src/components/session-sidebar.tsx#moveProblem`).
Recent errors: `recent_unavailable`, `newer_format`, `busy`, `unknown_recent`
(`server/recent_group_store.go#errRecentUnavailable`); any other failure is a generic 500 with the
detail only logged (`server/recent_group_routes.go#writeRecentError`).

## Data touched

- Backend sessions, workspaces or spaces; `<stateDir>/recent-groups/recent-groups.json` and
  `recent-groups.lock`, in a 0700 private directory
  (`server/recent_group_store.go#recentGroupsFile`, `#recentGroupsLock`, `#newRecentGroupStore`).
- Browser storage: `termote-hidden-workspaces`, `sidebar-agents-height`, and the settings
  `sidebarLayout`, `sidebarFilter`, `sortBlockedFirst` in `termote-settings`
  (`pwa/src/hooks/use-settings.ts#STORAGE_KEY`, `#Settings`, `#DEFAULTS`).

## Known limits

- Hiding is by name: two workspaces of one name are hidden together, and it only takes the name off
  the screen (`pwa/src/utils/hidden-workspaces.ts#hiddenKey`).

## Open questions

1. A directory typed as `~/proj` (or `~`) is never added to Recent: `record` gets the path as typed
   and `validCwdForm` refuses anything not absolute, silently
   (`server/mux_groups.go#groupAPI.handleCreate`,
   `server/recent_group_store.go#recentGroupStore.record`). The guide offers `~/dir` and excludes
   only "a group made in the home directory". Should the resolved path be recorded? (Lam Ngoc
   Khuong)
2. A stat failure other than "missing" (for example permission denied) returns `not_allowed`, whose
   message says the workspace "can't start in that directory", the same as a denied system directory
   (`server/mux_groups.go#checkGroupCwd`). Should it have its own code? (Lam Ngoc Khuong)
3. Renaming the default session shows the generic `shell.group.renameFailed`, since `renameProblem`
   does not map `default_session` (`pwa/src/components/session-sidebar.tsx#renameProblem`). The menu
   hides Rename there, so it is reached only by a race. Is that accepted? (Lam Ngoc Khuong)
