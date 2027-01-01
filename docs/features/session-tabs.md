---
title: "Session tabs"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Session tabs

Termote shows the terminals of the chosen backend as workspaces, tabs and panes. A tab is a tmux
window, a Herdr tab, a Zellij tab or a herdr-core tab. This feature covers what a person does with
tabs and panes from the PWA: open a tab, switch to it, rename it, move it, close it, switch between
the panes of a split tab, rename or close a pane, and gather tabs into tab groups (`review/PR 1`).
The tabs live in the backend, not in Termote: every device and the backend's own tab bar show the
same tabs, and the PWA reads them again on a timer and after each action it takes
(`pwa/src/hooks/use-local-sessions.ts#addSession`, `#removeSession`, `#removePane`, `#renamePane`).
How each backend differs is in [mux-backends](mux-backends.md); the terminal shown inside a tab is
in [terminal-stream](terminal-stream.md).

## Where it is reached

| Entry point                                                  | Who                    | Note                                                                                                                           |
| ------------------------------------------------------------ | ---------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| Session tabs in the desktop header                           | Full and view clients  | Shown when the setting **Show session tabs** is on, or the sidebar is compact; never in a focus window (`pwa/src/App.tsx#App`) |
| Sidebar list, and the sessions sheet on a phone              | Full and view clients  | Same actions; see `website/src/content/docs/usage/sessions.mdx#managing-sessions`                                              |
| A tab's menu (right click, Shift+F10) and a tab group's menu | Full clients           | Rename, icon, move, tab group, new tab, close (`pwa/src/components/session-tabs.tsx#menuKey`, `#TAB_DIVIDER`, `#SessionTabs`)  |
| `POST /api/mux/tabs` `{groupId, name}`                       | Full clients           | Opens a tab (`server/mux.go#registerMuxRoutes`)                                                                                |
| `PATCH` / `DELETE /api/mux/tabs/{id}`                        | Full clients           | Rename `{name, key}` or close `?key=` (`server/mux.go#registerMuxRoutes`)                                                      |
| `POST /api/mux/tabs/{id}/select`                             | Full clients           | Makes the tab current on the backend (`server/mux.go#registerMuxRoutes`)                                                       |
| `POST /api/mux/tabs/{id}/move` `{index}`                     | Full clients           | Moves a tab within its workspace (`server/mux_reorder.go#registerReorderRoutes`, `#reorderAPI.handleMoveTab`)                  |
| `PATCH` / `DELETE /api/mux/panes/{id}`                       | Full clients           | Rename `{name}` or close a pane (`server/mux.go#registerMuxRoutes`)                                                            |
| Deep link `#/s/<group>/<tab>`                                | Anyone who can sign in | Selects a tab; see [deep-links](deep-links.md)                                                                                 |

## Behaviour

### The tab list is refreshed by polling

The PWA reads the snapshot on mount and then every **Session poll interval** seconds, skipping a
tick while a read is still on its way (`pwa/src/hooks/use-local-sessions.ts#useLocalSessions`). The
default interval is 5 seconds (`pwa/src/hooks/use-settings.ts#pollInterval`). A change made
elsewhere, in another device or in the backend itself, shows at the next read.

### Opening a tab

- When a full client adds a tab, it goes into the workspace of the tab on screen
  (`pwa/src/hooks/use-local-sessions.ts#addSession`). With tab groups on, a tab asked for without a
  name goes into the tab group of the tab on screen (`pwa/src/App.tsx#App`,
  `pwa/src/utils/tab-group.ts#tabGroupNewName`).
- When the name is empty, it stays empty and the backend names the tab, except on tmux or inside a
  tab group: there the tab gets the lowest number no tab of that group has yet, `review/2` or `2`
  (`pwa/src/utils/tab-group.ts#newTabName`).
- When Zellij has no client attached to the workspace, the server refuses with code `no_client` and
  the PWA shows that refusal in a toast (`server/mux_zellij.go#errZellijNoClient`,
  `pwa/src/hooks/use-local-sessions.ts#addSession`, `pwa/src/App.tsx#addTab`).
- When no tab is made for any other reason, the toast `shell.addTabFailed` says so, never with the
  server's own words, and a phone's sheet stays open (`pwa/src/hooks/use-mux-api.ts#createTab`,
  `pwa/src/hooks/use-local-sessions.ts#addSession`, `pwa/src/App.tsx#addTab`).
- With no workspace to put a tab in (herdr-core's other terminals are none), + and New open the New
  workspace dialog instead of a form, on a desktop, on the folded sidebar and on a phone; a form
  still open then does the same (`pwa/src/App.tsx#addTab`,
  `pwa/src/components/session-tabs.tsx#SessionTabs`, `pwa/src/components/tab-group-row.tsx#TabGroupRows`,
  `pwa/src/components/session-sidebar.tsx#SessionSidebar`).
- On a desktop the new tab's terminal takes the keyboard focus, unless the person moved the focus
  elsewhere in the meantime (`pwa/src/App.tsx#addTab`, `#focusNewTerminal`).

### Switching tabs and panes

- When the backend picks tabs per client (Herdr, Zellij, herdr-core), switching only changes what
  this device shows; the backend is not told (`pwa/src/hooks/use-local-sessions.ts#switchSession`,
  `server/mux_herdr.go#herdrMux.SelectTab`, `server/mux_zellij.go#zellijMux.SelectTab`,
  `server/mux_hc_ops.go#hcMux.SelectTab`).
- When the backend is tmux, switching makes the window current in its tmux session, so every client
  attached to that session follows it (`server/mux_tmux.go#tmuxMux.SelectTab`,
  `pwa/src/hooks/use-local-sessions.ts#switchSession`).
- When a view-only device on tmux asks for a tab that is not its session's current window, or for
  another pane, nothing changes: moving tmux's focus is a write
  (`pwa/src/hooks/use-local-sessions.ts#switchSession`).
- Switching to another pane of a split tab follows the same rule: per device on Herdr, Zellij and
  herdr-core, tmux's shared focus on tmux (`pwa/src/hooks/use-local-sessions.ts#selectPane`).

### Tabs that do not fit

When the header has no room for every tab, the tab bar scrolls sideways (mouse wheel, swipe). Its
scrollbar is hidden, so each end that still hides tabs fades and shows an arrow; pressing it scrolls
the bar that way and leaves the keyboard focus where it was
(`pwa/src/hooks/use-scroll-arrows.tsx#useScrollArrows`). The row of tab groups above the tab bar and
the open files' tabs in Files and Changes do the same
(`pwa/src/components/tab-group-row.tsx#TabGroupRows`,
`pwa/src/components/file-tab-bar.tsx#FileTabBar`).

### Renaming a tab

- When the backend can rename tabs, a full client renames from the tab's menu or with F2
  (`pwa/src/components/session-tabs.tsx#onTabKey`). Where it cannot, only the icon can be edited
  (`pwa/src/components/session-tabs.tsx#Props.renameTab`, `server/mux.go#Caps.RenameTab`), except a
  herdr-core terminal without Herdr's labels, which can always be renamed
  (`pwa/src/components/session-tabs.tsx#canRename`, `#renamable`).
- On tmux an empty name is refused, and so is a name over 64 bytes, with a control character, ending
  in `;` or starting with `-` (`server/mux_tmux.go#validateTmuxTarget`, `#validTmuxName`,
  `#tmuxMux.RenameTab`).
- On Herdr a new tab name must pass the same 64-byte, no-control-character, no-trailing-`;` check,
  and an empty rename is refused (`server/mux_tmux.go#validateTmuxTarget`,
  `server/mux_herdr.go#herdrMux.NewTab`, `#herdrMux.RenameTab`). On Zellij a name must be 1 to 64
  bytes of valid UTF-8 without control or format characters or a trailing `;`
  (`server/mux_zellij_cmd.go#validZellijTabName`, `server/mux_zellij.go#zellijMux.NewTab`). Each is
  a 400 input error.
- When the rename is refused, the tab keeps its old name and icon
  (`pwa/src/hooks/use-local-sessions.ts#updateSession`).
- The icon and description are kept in this browser, not on the server
  (`pwa/src/hooks/use-local-sessions.ts#SessionMeta`).

### Closing a tab

- A full client is asked to confirm before a tab closes, and the close button is not offered while
  only one tab is left (`pwa/src/App.tsx#requestRemove`, `#cancelRemove`, `#confirmRemove`, `#App`,
  `pwa/src/hooks/use-local-sessions.ts#removeSession`). Closing ends what runs in the tab.
- When the tab closed is the one on screen, the tab after it in the tab bar shows, else the one
  before it. A tab of a tab group shows another tab of its group while it has one
  (`pwa/src/hooks/use-local-sessions.ts#closeNeighbour`).
- When two people act at once: the close and the rename carry the tab's lasting key. If a move or a
  renumbering gave the tab's id to another tab meanwhile, the server refuses with 409 `changed` and
  does nothing (`server/mux.go#Mux.CloseTab`, `#Mux.RenameTab`,
  `server/mux_reorder.go#errTabChanged`, `server/mux_tmux.go#keyedTarget`). For a close, the PWA
  reads the list again and shows `shell.tabChanged`
  (`pwa/src/hooks/use-local-sessions.ts#removeSession`, `pwa/src/App.tsx#confirmRemove`). For a
  rename the refusal is swallowed: no toast, no read, and the tab keeps its old name
  (`pwa/src/hooks/use-mux-api.ts#tabWrite`, `pwa/src/hooks/use-local-sessions.ts#updateSession`).
- When Herdr asks for its own confirmation (the last tab of a workspace), the server answers 409
  `tab_confirm_required` (`server/mux_herdr.go#herdrMux.CloseTab`,
  `server/mux_reorder.go#errTabConfirmRequired`). See Open questions for what the PWA shows.

### Moving a tab

- Moving is offered only where the backend can reorder tabs: tmux 3.2 or later (not psmux), Herdr
  0.8.0 or later outside Windows, Zellij, and herdr-core while Termote keeps its own layout (the
  default) or once herdr-app has written its layout document (`server/mux.go#Caps.ReorderTabs`,
  `server/mux_hc_ops.go#hcMux.Caps`, `pwa/src/App.tsx#App`).
- One move runs at a time on the server; a second one waits, then gets 503 `busy`. On a backend
  without reordering the route answers 501 `unsupported`
  (`server/mux_reorder.go#errReorderUnsupported`, `#errReorderBusy`, `#reorderAPI.handle`).

### Panes

- A pane of a split tab is closed only when the tab has another pane; the last one is closed by
  closing the tab (`pwa/src/hooks/use-local-sessions.ts#removePane`). It asks for confirmation as a
  tab does (`pwa/src/App.tsx#pendingPaneId`).
- A pane name may be empty (clears it) or up to 64 bytes of UTF-8 without control or format
  characters, a leading `-` or a trailing `;`; anything else is 400 `invalid_name`
  (`server/mux_pane_name.go#errInvalidPaneName`, `#validPaneName`,
  `server/mux.go#registerMuxRoutes`).

### Pane layout

- A full client splits, zooms, swaps and resizes a pane through `POST /api/mux/panes/{id}/split`
  `{direction, cwd?}`, `zoom` `{mode}`, `swap` `{direction}` and `resize` `{direction, amount}`;
  each route needs the write role and a JSON body
  (`server/mux_pane_layout.go#registerPaneLayoutRoutes`, `#paneLayoutAPI.begin`).
- The PWA offers these actions only when the backend reports `paneLayout`, the device is not
  view-only and the tab is not an unlabeled herdr-core terminal; zoom, swap and resize also need
  `paneArrange` (`pwa/src/App.tsx#paneLayoutOn`, `#paneArrange`). `paneLayout` is on for tmux (not
  psmux), Herdr 0.9.3 or later outside Windows, Zellij 0.45.1 or later and herdr-core; `paneArrange`
  on herdr-core only while Termote keeps its own layout, and never for a view-only client
  (`server/mux.go#Caps.PaneLayout`, `#Caps.PaneArrange`, `#registerMuxRoutes`).
- A split puts the new pane to the `right` or `down`. Without `cwd` it starts in the pane's own
  folder; a given `cwd` is checked against the deny list as a new workspace's folder is
  (`server/mux_pane_layout.go#SplitDir`, `#paneLayoutAPI.handleSplit`,
  `server/mux_groups.go#resolveGroupCwd`).
- Zoom takes `toggle`, `on` or `off`; swap takes `prev` or `next` in the pane strip's order; resize
  takes `left`, `right`, `up` or `down` and an amount of 1 to 50 cells
  (`server/mux_pane_layout.go#SplitRight`).
- An action, once started, runs to its end even if the client leaves, bounded by the mux timeout
  (`server/mux_pane_layout.go#layoutContext`).
- **Fit herdr pane to this device** (off by default, kept per device) lets the device drive the
  pane's size while its terminal shows, on a backend that reports `driveSize` (Herdr, herdr-core)
  and never on a view-only device (`pwa/src/hooks/use-settings.ts#fitPaneToDevice`,
  `#DEVICE_ONLY_KEYS`, `pwa/src/App.tsx#App`, `server/mux_herdr.go#herdrMux.Caps`,
  `server/mux_hc_ops.go#hcMux.Caps`).

### Tab groups

- A tab's group is the part of its name before the first `/`: `review/PR 1` is tab `PR 1` of group
  `review`. Nothing else is stored, so every device and the backend show the same groups. A name
  starting with `/`, `~/`, `./` or `../`, or with an empty side, is a plain name
  (`pwa/src/utils/tab-group.ts#TAB_GROUP_SEPARATOR`).
- Every move into or out of a group is a rename, so where the backend cannot rename tabs, no
  regrouping is offered (`pwa/src/components/session-tabs.tsx#regroups`).
- A group can be collapsed by clicking its name. Which groups are collapsed is kept per browser
  (`pwa/src/components/session-tabs.tsx#collapsed`, `#setFolded`,
  `pwa/src/utils/tab-group.ts#collapsedKey`, `#readCollapsed`).
- **Sort tabs by name** moves the group's tabs on the server, one move at a time, so every device
  sees the new order (`pwa/src/components/session-tabs.tsx#sortGroup`, `#SessionTabs`,
  `pwa/src/hooks/use-tab-move-steps.ts#useTabMoveSteps`).
- Three desktop settings change the groups (`pwa/src/hooks/use-settings.ts#Settings`):
  - **Tab groups** (on by default): off, every tab shows its whole name
    (`pwa/src/hooks/use-settings.ts#tabGroups`).
  - **Tab groups layout**: `inline` (default) puts each group's name in the tab bar; `row` puts the
    groups on a line above it and the bar shows only the picked group's tabs
    (`pwa/src/utils/tab-groups-layout.ts#TAB_GROUPS_LAYOUTS`, `#TabGroupsLayout`,
    `#DEFAULT_TAB_GROUPS_LAYOUT`, `pwa/src/components/app-header.tsx#wantsRow`).
  - **Sort tabs in a group by name** (off by default): shows each group's tabs by name in this
    browser, whatever the order on the server (`pwa/src/hooks/use-settings.ts#tabGroupsSort`,
    `pwa/src/utils/tab-group.ts#stripItems`).

## Permissions

| Role                        | May                                                  | May not                                                                                                                                                                                                                                                                                                                                                             |
| --------------------------- | ---------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Full client (or no sign-in) | Every action above                                   | Close the last tab                                                                                                                                                                                                                                                                                                                                                  |
| View-only client            | See the tabs, switch on Herdr, Zellij and herdr-core | Add, rename, move, close, or change a pane's layout; on tmux, switch away from the current window. The server answers every write route, `POST /tabs/{id}/select` included, with 403 `view_only` (`server/auth_role.go#errViewOnly`, `#writeViewOnly`, `#requireWriteRole`, `server/mux.go#registerMuxRoutes`); the PWA hides those actions (`pwa/src/App.tsx#App`) |
| Focus window                | Show its one target                                  | Add tabs; the session tabs are hidden (`pwa/src/App.tsx#App`)                                                                                                                                                                                                                                                                                                       |

## Validation and messages

| Rule                                   | Where                                                                                   | Code or message key                                       |
| -------------------------------------- | --------------------------------------------------------------------------------------- | --------------------------------------------------------- |
| tmux tab name invalid or empty         | `server/mux_tmux.go#tmuxMux.NewTab`, `#tmuxMux.RenameTab`                               | 400, plain error text                                     |
| Herdr or Zellij tab name invalid       | `server/mux_herdr.go#herdrMux.NewTab`, `server/mux_zellij.go#zellijMux.NewTab`          | 400, plain error text                                     |
| Tab id changed under a close or rename | `server/mux_reorder.go#errTabChanged`                                                   | 409 `changed`; toast `shell.tabChanged`                   |
| Herdr wants its own confirmation       | `server/mux_reorder.go#errTabConfirmRequired`                                           | 409 `tab_confirm_required`                                |
| Zellij workspace with no client        | `server/mux_zellij.go#errZellijNoClient`                                                | 409 `no_client`                                           |
| Pane gone                              | `server/mux_pane_layout.go#errUnknownPane`                                              | 404 `unknown_pane`                                        |
| Pane layout word or amount invalid     | `server/mux_pane_layout.go#errInvalidDirection`, `#errInvalidMode`, `#errInvalidAmount` | 400 `invalid_direction`, `invalid_mode`, `invalid_amount` |
| Swap past the first or last pane       | `server/mux_pane_layout.go#errNoNeighbor`                                               | 409 `no_neighbor`                                         |
| No room for another pane (tmux)        | `server/mux_pane_layout.go#errNoRoom`                                                   | 409 `no_room`                                             |
| Pane name invalid                      | `server/mux_pane_name.go#errInvalidPaneName`                                            | 400 `invalid_name`                                        |
| Backend cannot do it                   | `server/mux.go#muxError`                                                                | 501                                                       |
| Any other backend failure              | `server/mux.go#muxError`                                                                | 500 "mux command failed"; the detail is only logged       |

## Data touched

No database. The tabs and their names live in the backend. The browser keeps each tab's icon and
description (`pwa/src/hooks/use-local-sessions.ts#SessionMeta`), the collapsed tab groups
(`pwa/src/utils/tab-group.ts#COLLAPSED_KEY`), and the tab last picked per backend and machine
(`pwa/src/hooks/use-local-sessions.ts#Selection`).

## Known limits

- Creating, renaming, moving, closing and hiding workspaces, and the sidebar, are in
  [workspaces](workspaces.md).
- On tmux, switching a tab moves every attached client, by tmux's design
  (`server/mux_tmux.go#tmuxMux.SelectTab`).

## Open questions

1. When Herdr answers `tab_confirm_required`, the PWA's close drops every refusal except `changed`
   without a message (`pwa/src/hooks/use-local-sessions.ts#removeSession`), so the tab just stays
   open, although a message key `errors.tab_confirm_required` exists
   (`pwa/src/i18n/messages/en/errors.ts#errors.tab_confirm_required`). Is the silent outcome
   intended? (Lam Ngoc Khuong)
