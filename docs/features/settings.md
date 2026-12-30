---
title: "Settings"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Settings

Settings is the one screen where a person changes how Termote looks and behaves in the browser they
are using: the interface style, the terminal font, the sidebar, notifications, the editor and so on.
Almost every preference is kept in that browser alone, so a phone and a laptop can be set up
differently against the same server. This spec covers the screen as a whole, where the values are
kept and the few settings that belong to no other area. Each area's own settings are described in
that area's spec, linked below.

Related: [appearance.md](appearance.md), [interface-language.md](interface-language.md),
[settings-export-and-proposals.md](settings-export-and-proposals.md),
[welcome-tour.md](welcome-tour.md), [connection-and-sync.md](connection-and-sync.md),
[virtual-keyboard.md](virtual-keyboard.md), [paste.md](paste.md), [chat-view.md](chat-view.md),
[files-and-changes.md](files-and-changes.md), [plan-limits.md](plan-limits.md),
[claude-code-questions.md](claude-code-questions.md), [device-pairing.md](device-pairing.md),
[desktop-app.md](desktop-app.md), [machines.md](machines.md), [self-update.md](self-update.md),
[notifications.md](notifications.md), [prompt-templates.md](prompt-templates.md),
[command-palette-and-shortcuts.md](command-palette-and-shortcuts.md), [terminal-stream.md](terminal-stream.md).

## Where it is reached

| Entry point                                        | Who                      | Note                                                                                                                                                                                                         |
| -------------------------------------------------- | ------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| More (⋯) menu in the header → **Settings**         | Any user                 | On desktop opens at the last group shown (Appearance the first time); on a phone, at the list of groups (`pwa/src/components/settings-modal.tsx#openKey`, `#seenKey`, `#activeGroup`, `pwa/src/App.tsx#App`) |
| Command palette: open Settings, Devices, Shortcuts | Any user, keyboard       | Each command can also take a key of its own (`pwa/src/utils/app-commands.ts#allCommands`, `pwa/src/utils/shortcuts.ts#COMMAND_IDS`)                                                                          |
| Address `#/settings/updates`                       | A machine's update badge | Opens Settings at About, then drops the address so a reload does not reopen it (`pwa/src/App.tsx#openSettings`)                                                                                              |
| Welcome screen next actions                        | First visit              | Open Settings at Notifications or Devices (`pwa/src/components/welcome-host.tsx#onAction`)                                                                                                                   |

## Behaviour

### Layout

- When the window is 768 px wide or more, Settings is a two-column dialog: the group list on the
  left, the open group on the right. Below that width it is a full-screen sheet that opens at the
  list of groups, and a tap opens one group with a way back to the list
  (`pwa/src/hooks/use-media-query.ts#useIsMobile`,
  `pwa/src/components/settings-modal.tsx#phoneList`, `#SettingsModal`).
- The group open by default is Appearance (`pwa/src/components/settings-modal.tsx#activeGroup`).
  When the selected group is not offered on this device, the first group shows instead
  (`pwa/src/components/settings-modal.tsx#shownGroup`).
- On a phone, each group in the list shows its current value under its name where it has one, for
  example the style, the color theme on screen, accent, color mode and language under Appearance
  (`pwa/src/components/settings-modal.tsx#GroupDef.cards`, `#GroupDef.summary`, `#SettingsModal`).

### Groups

The groups come in four runs. Only the two middle runs have a heading: **Agents** and
**Connections** (`pwa/src/components/settings-modal.tsx#SettingsCluster`, `#CLUSTERS`,
`#CLUSTER_TITLE`). A group shows only where it can do something:

| Group (as shown)         | Run         | Shown when                                                                                                        | Source                                                                                                             |
| ------------------------ | ----------- | ----------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| Appearance               | first       | Always                                                                                                            | `pwa/src/components/settings-modal.tsx#SettingsModal`                                                              |
| Sidebar & tabs           | first       | Always                                                                                                            | `pwa/src/components/settings-modal.tsx#SettingsModal`                                                              |
| Chat                     | first       | Always                                                                                                            | `pwa/src/components/settings-modal.tsx#SettingsModal`                                                              |
| Terminal                 | first       | Always                                                                                                            | `pwa/src/components/settings-modal.tsx#SettingsModal`                                                              |
| Keyboard                 | first       | Always                                                                                                            | `pwa/src/components/settings-modal.tsx#SettingsModal`                                                              |
| Shortcuts                | first       | Desktop layout with a mouse or trackpad; see [command-palette-and-shortcuts.md](command-palette-and-shortcuts.md) | `pwa/src/components/settings-modal.tsx#SettingsModal`, `pwa/src/App.tsx#finePointer`, `#desktop`, `#SettingsModal` |
| Notifications            | first       | Always; see [notifications.md](notifications.md)                                                                  | `pwa/src/App.tsx#confirmWorktreeRemove`                                                                            |
| Files                    | first       | Always                                                                                                            | `pwa/src/App.tsx#openLinkFile`                                                                                     |
| Usage                    | Agents      | Always                                                                                                            | `pwa/src/App.tsx#App`                                                                                              |
| Claude Code questions    | Agents      | Device has full rights                                                                                            | `pwa/src/App.tsx#App`                                                                                              |
| Prompt templates         | Agents      | Server offers templates; see [prompt-templates.md](prompt-templates.md)                                           | `pwa/src/App.tsx#App`, `#SettingsModal`                                                                            |
| Tasks                    | Agents      | Full rights, and the server offers tasks or user tasks                                                            | `pwa/src/App.tsx#openShownWindow`, `#SettingsModal`                                                                |
| Skills                   | Agents      | Desktop app only                                                                                                  | `pwa/src/App.tsx#title`                                                                                            |
| Termote on this computer | Connections | Desktop app only                                                                                                  | `pwa/src/App.tsx#openInMain`                                                                                       |
| Machines                 | Connections | Desktop app only                                                                                                  | `pwa/src/App.tsx#App`                                                                                              |
| Devices & sign-in        | Connections | Paired devices or sign-ins can be listed here, or the desktop app with sign-in on                                 | `pwa/src/App.tsx#App`, `#SettingsModal`                                                                            |
| Desktop app              | Connections | Desktop app only                                                                                                  | `pwa/src/App.tsx#openFromOverview`                                                                                 |
| Data                     | last        | Always                                                                                                            | `pwa/src/App.tsx#openFromOverview`                                                                                 |
| About                    | last        | Always (the app always passes update state); its welcome and tour buttons only outside a focus window             | `pwa/src/App.tsx#overviewCanAnswer`, `#SettingsModal`                                                              |

All sources in the table are `pwa/src/components/settings-modal.tsx` unless named. The group names
come from `settings.group.*` in `pwa/src/i18n/messages/en/settings.ts`
(`pwa/src/i18n/messages/en/settings.ts#settings.group.appearance`, `#settings.group.data`,
`#settings.group.claudeQuestions`, `#settings.group.machines`, `#settings.group.desktopApp`,
`#settings.group.skills`), and Terminal, Files and Tasks from `common.terminal`, `common.files` and
`common.tasks` (`pwa/src/i18n/messages/en/common.ts#common.terminal`).

### Search and keys

- The search box finds a setting by its title, its keywords, its group's title or keywords, or its
  hint; a match on a group's title shows the whole group. The text is compared in lower case without
  diacritics (`pwa/src/components/settings-row.tsx#SettingsRow`,
  `pwa/src/components/settings-modal.tsx#texts`, `#groupTexts`, `#titleFound`,
  `pwa/src/utils/text-fold.ts#fold`, `#searchTerms`). In the Vietnamese app a title or keyword
  matches in Vietnamese or in English; a hint matches only in the app's language
  (`pwa/src/components/settings-search.tsx#useMessageTexts`).
- On desktop with a mouse, the box has focus when Settings opens, unless Settings opened at a group
  (`pwa/src/components/settings-modal.tsx#SettingsModal`). Ctrl+F (⌘F on Apple platforms), or `/`
  typed outside a field, moves focus to the box
  (`pwa/src/components/settings-modal.tsx#isSearchKey`, `#SettingsModal`).
- Esc first closes an open row hint, then empties a search that shows results, then closes Settings
  (`pwa/src/components/settings-modal.tsx#SettingsModal`). On a phone, Back inside a group returns
  to the list (`pwa/src/components/settings-modal.tsx#backToList`, `#cancel`).

### Settings owned by other specs

- **Session poll interval** (Sidebar & tabs): see [connection-and-sync.md](connection-and-sync.md).
- **Disable right-click menu** (Terminal): see [terminal-stream.md](terminal-stream.md).

### Where preferences are kept

Settings are saved in the browser's `localStorage` under four keys. Each write applies at once, and
other tabs of the same browser pick it up through the `storage` event:

| Key                  | Holds                                          | Source                                                                                                  |
| -------------------- | ---------------------------------------------- | ------------------------------------------------------------------------------------------------------- |
| `termote-settings`   | One JSON object with every other setting       | `pwa/src/hooks/use-settings.ts#STORAGE_KEY`, `#onStorage`, `#subscribe`, `#writeSettings`               |
| `termote-theme`      | Light, dark or system                          | `pwa/src/contexts/theme-context.tsx#THEME_KEY`, `#onThemeStorage`, `#subscribeTheme`, `#setStoredTheme` |
| `terminal-font-size` | Terminal font size, as text                    | `pwa/src/hooks/use-font-size.ts#FONT_SIZE_KEY`, `#onStorage`, `#subscribe`, `#setStoredFontSize`        |
| `termote-shortcuts`  | Keyboard shortcuts changed from their defaults | `pwa/src/hooks/use-shortcuts.ts#SHORTCUTS_KEY`, `#onStorage`, `#subscribe`, `#save`                     |

- Every value is checked when it is read. A missing, unknown or out-of-range value reads as that
  setting's default, and a key written by a newer version is kept as it is
  (`pwa/src/hooks/use-settings.ts#resolveSettings`, `#SETTING_RESOLVERS`).
- When storage is blocked (a private window, site data off), Settings reads as all defaults
  (`pwa/src/hooks/use-settings.ts#getSnapshot`).
- The defaults for every setting are in one table (`pwa/src/hooks/use-settings.ts#DEFAULTS`).
  `fitPaneToDevice` is the exception: its default is on with a mouse or trackpad and off with touch
  (`pwa/src/hooks/use-settings.ts#fitPaneDefault`, `#fitPaneToDevice`).
- A few settings are markers or device choices that never leave the browser: the welcome version
  seen, the language notice, the localhost notice, notifications, when a finished turn notifies
  (`notifyDone`), in-app alerts (`inAppAlerts`), the app badge, the GPU renderer, fitting the pane,
  and the modes agents start in (`pwa/src/hooks/use-settings.ts#DEVICE_ONLY_KEYS`). See
  [settings-export-and-proposals.md](settings-export-and-proposals.md).

## Permissions

| Role                      | May                                                  | May not                                                                                                                                                    |
| ------------------------- | ---------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Full-rights device        | Open Settings and change every group shown           | —                                                                                                                                                          |
| View-only device          | Open Settings and change this browser's own settings | See Claude Code questions or Tasks (`pwa/src/components/settings-modal.tsx#SettingsModal`); see device and sign-in lists (`pwa/src/App.tsx#SettingsModal`) |
| Browser (not desktop app) | Everything above                                     | See Skills, Termote on this computer, Machines, Desktop app (`pwa/src/components/settings-modal.tsx#signOut`)                                              |

## Validation and messages

Each setting's checks are listed in its area's spec. Row titles and hints come from
`pwa/src/i18n/messages/en/settings.ts`; for example `settings.poll`, `settings.pollDesc`
(`pwa/src/i18n/messages/en/settings.ts#settings.poll`, `#settings.pollDesc`) and
`settings.contextMenu`, `settings.contextMenuDesc`
(`pwa/src/i18n/messages/en/settings.ts#settings.contextMenu`, `#settings.contextMenuDesc`).

## Data touched

Only the browser's `localStorage` keys above. The server never stores a browser's settings
(`server/settings_proposal.go`).

## Known limits

- Settings are per browser and per origin: the same server opened under another host name or port
  starts from the defaults.
- A write that storage refuses (quota full, storage blocked) changes nothing and tells the user
  nothing. `termote-settings` is written with no guard: the setting keeps its old value, and the
  error escapes the click handler to the console only
  (`pwa/src/hooks/use-settings.ts#writeSettings`, `#updateSetting`). The theme and font size writes
  swallow the error and re-read storage, so the choice does not stick either
  (`pwa/src/contexts/theme-context.tsx#setStoredTheme`,
  `pwa/src/hooks/use-font-size.ts#setStoredFontSize`). Shortcuts keep the change in memory until the
  page reloads (`pwa/src/hooks/use-shortcuts.ts#save`). Read from the code, not tried on a device.

## Open questions

1. The user doc says settings are all saved under `termote-settings` and that **Clear cache &
   reload** resets them to defaults (`website/src/content/docs/usage/settings.mdx#persistence`). In
   the code the theme, font size and shortcuts have their own keys, and Clear cache & reload clears
   tabs, drafts, hidden workspaces and the command history but not these keys
   (`pwa/src/components/settings-menu.tsx#clearCacheAndReload`,
   `pwa/src/utils/files-persist.ts#clearAll`). Which is intended? — Lam Ngoc Khuong
2. The user doc says search finds a setting "in English or Vietnamese"
   (`website/src/content/docs/usage/settings.mdx`); in the English app only English words match
   (`pwa/src/components/settings-search.tsx#useMessageTexts`). Is that intended? — Lam Ngoc Khuong
3. Should a refused settings write (see Known limits) tell the user? — Lam Ngoc Khuong
