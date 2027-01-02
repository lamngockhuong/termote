---
title: "Command palette, keyboard shortcuts and Help"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-16
updated: 2026-12-16
---

# Command palette, keyboard shortcuts and Help

On a desktop, one palette reaches the pane's files, a line of the open file, the tabs and panes, and
every command of the app from the keyboard. Each command can carry a keyboard shortcut, which the
user changes in Settings → Shortcuts; the keys are kept in this browser. A phone has neither the
palette nor the shortcuts. The Help modal (_Usage Guide_) lists the touch gestures, the key toolbar
and tmux's own keys on every layout.

Related: [settings.md](settings.md), [files-and-changes.md](files-and-changes.md),
[session-tabs.md](session-tabs.md), [chat-view.md](chat-view.md), [gestures.md](gestures.md).

## Where it is reached

| Entry point                                         | Who            | Source                                                                                    |
| --------------------------------------------------- | -------------- | ----------------------------------------------------------------------------------------- |
| Mod+P: palette on _Go to file_                      | Desktop layout | `pwa/src/utils/app-commands.ts#allCommands`                                               |
| Mod+Shift+P: palette on _Commands_                  | Desktop layout | `pwa/src/utils/app-commands.ts#allCommands`                                               |
| _Command palette_ in the header's ⋯ menu            | Desktop layout | `pwa/src/components/settings-menu.tsx#SettingsMenu`, `pwa/src/App.tsx#App`                |
| ⌘ button on the right toolbar rail                  | Desktop layout | `pwa/src/components/toolbar-rail.tsx#ToolbarRail`, `pwa/src/App.tsx#ToolbarRail`          |
| Settings → Shortcuts                                | Desktop layout | `pwa/src/components/settings-modal.tsx#ShortcutsSection`, `pwa/src/App.tsx#SettingsModal` |
| _Help_ (_Help & gestures_ on a phone) in the ⋯ menu | Every layout   | `pwa/src/components/settings-menu.tsx#SettingsMenu`, `pwa/src/App.tsx#App`, `#HelpModal`  |
| _Show help_ command of the palette                  | Desktop layout | `pwa/src/utils/app-commands.ts#allCommands`, `pwa/src/App.tsx#commands`                   |

Mod is Cmd on Apple platforms and Ctrl elsewhere (`pwa/src/utils/shortcuts.ts`).

## Behaviour

### Desktop only

The palette, the shortcut dispatcher and the Shortcuts settings group exist only when the pointer is
fine and the window is wider than 767 px (`pwa/src/App.tsx#finePointer`, `#desktop`,
`pwa/src/hooks/use-media-query.ts#useIsMobile`): the palette renders only then
(`pwa/src/App.tsx#App`), the dispatcher is enabled only then (`pwa/src/App.tsx#App`), and Settings
gets the commands only then (`pwa/src/App.tsx#SettingsModal`). The palette's code is fetched while
the desktop is idle (`requestIdleCallback`; a 2 s timer where that is missing), so the first open
does not wait (`pwa/src/App.tsx#showFilesPanel`, `#PALETTE_PRELOAD_MS`). If it fails to load, a
danger toast says _Could not load the command palette_ and the next open tries again
(`pwa/src/App.tsx#App`, `pwa/src/i18n/messages/en/shell.ts#shell.paletteFailed`).

### One input, four modes

The first character of the input picks the list: nothing lists files, `>` commands, `:` a line of
the open file, `@` tabs and panes (`pwa/src/utils/palette-match.ts#PREFIXES`, `#parsePrefix`). The
palette opens with the prefix of the mode asked for (`pwa/src/components/command-palette.tsx#text`);
deleting or typing the prefix switches mode on the spot. Picking _Go to file_, _Show all commands_,
_Go to line_ or _Go to tab or pane_ from the list switches mode instead of closing
(`pwa/src/components/command-palette.tsx#MODE_OF`, `#runCommand`).

Keys in the input (`pwa/src/components/command-palette.tsx#onKeyDown`): ↑ and ↓ move and wrap, Page
Up and Page Down move ten rows, stopping at the ends while the arrows wrap
(`pwa/src/components/command-palette.tsx#onKeyDown`), Enter runs the row, Mod+Enter (Cmd on Apple,
Ctrl elsewhere) runs it "pinned". A palette shortcut pressed inside the palette switches to its
mode, or moves down the list when already in it. An Enter that ends an IME composition is ignored
(`pwa/src/utils/ime-composing.ts#imeComposing`).
Escape, the close button or a click outside close it (`pwa/src/components/ui/sheet.tsx#Sheet`). A
row that cannot run is listed dimmed with its reason, and Enter or a click on it does nothing
(`pwa/src/components/command-palette.tsx#choose`, `#CommandPalette`). The palette closes when
another pane comes on screen or the pane's id is remapped
(`pwa/src/components/command-palette.tsx#openedOn`).

### Go to file

- Needs the Files panel for the pane; otherwise one dimmed row _Open a file_ with _Not available for
  this pane_ (`pwa/src/components/command-palette.tsx#canFind`, `#CommandPalette`,
  `pwa/src/App.tsx#CommandPalette`).
- Empty query: the files opened lately under the pane's root (not the one on screen), then the other
  open file tabs; with none, _Type a file name_
  (`pwa/src/components/command-palette.tsx#CommandPalette`).
- Typed query: the server's find, debounced, files opened lately first; _No files match_ when empty,
  _Searching…_ once a search takes 300 ms (`pwa/src/components/command-palette.tsx#fresh`, `#slow`,
  `#CommandPalette`, `#SEARCHING_NOTICE_MS`). A `name:line[:col]` query opens the file there
  (`pwa/src/components/command-palette.tsx#target`, `#findName`, `#openFile`); see
  [files-and-changes.md](files-and-changes.md) for the find route.
- Enter before the results came opens the first result once they arrive
  (`pwa/src/components/command-palette.tsx#onKeyDown`, `#CommandPalette`). Mod+Enter opens it pinned
  (`pwa/src/components/command-palette.tsx#openFile`). A sensitive file shows a lock
  (`pwa/src/components/command-palette.tsx#CommandPalette`).

### Commands

The list holds every app command (grouped, with its key shown), then the pane agent's slash
commands, then prompt templates when the server keeps them
(`pwa/src/components/command-palette.tsx#commandItems`). Matching is a fuzzy subsequence that
favours word starts and adjacent letters (`pwa/src/utils/palette-match.ts#matchScore`,
`#rankByMatch`); in another language the English name matches too
(`pwa/src/components/command-palette.tsx#commandItems`).

- An agent command goes into the Chat draft when the pane has a Chat composer, else is typed into
  the terminal without Enter when the agent runs there; otherwise it is dimmed with _Open the
  agent's Chat to use its commands_ (`pwa/src/components/command-palette.tsx#inTerminal`,
  `#agentReason`, `#runAgentCommand`).
- A template opens the Chat and its fill dialog; it is dimmed on a view-only device or without a
  composer, and the list is read again each time `>` opens
  (`pwa/src/components/command-palette.tsx#CommandPalette`). See
  [prompt-templates.md](prompt-templates.md).
- A command marked to give focus back returns it where it was; the others leave it where the command
  put it (`pwa/src/utils/app-commands.ts#AppCommand.restoreFocus`,
  `pwa/src/components/command-palette.tsx#run`, `#runCommand`). The command runs once the palette
  has closed (`pwa/src/App.tsx#afterPalette`, `#runFromPalette`, `#closePalette`).

The command list, in order (`pwa/src/utils/app-commands.ts#allCommands`): Palette (Go to file, Show
all commands, Go to line, Go to tab or pane), View (terminal, Chat, Tasks, Files panel, Changes
panel, overview), Files (search in files), Tabs (new, previous, next), Panes (previous, next, split
right, split down, zoom, swap with next, and on a desktop resize left/right/up/down), Agent (start,
session history), App (Settings, Settings: Devices, switch machine, Settings: Shortcuts, help,
about, docs, toggle sidebar, full screen, open in a new window), Terminal (font larger, font
smaller, select text, command history, attach image, IME, tmux copy mode), and the light, dark and
system themes. Every id is listed in `COMMAND_IDS` (`pwa/src/utils/shortcuts.ts#COMMAND_IDS`).

Why a command is dimmed (`pwa/src/utils/app-commands.ts#VIEW_ONLY`, `#allCommands`, `#LEAVE_FOCUS`,
`#buildAppCommands`):

| Reason                           | Applies to                                                                                                                                                                                                                                                                                                         |
| -------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| _View only_                      | New tab, splits, zoom, swap, resize, Tasks, agent start, command history, attach image, IME, tmux copy                                                                                                                                                                                                             |
| _Not available for this backend_ | Pane layout commands without `paneLayout`; zoom, swap, resize without `paneArrange`; tmux copy                                                                                                                                                                                                                     |
| _Changes only the Herdr desktop_ | Zoom, swap, resize while the page shows one pane (`paneStream`)                                                                                                                                                                                                                                                    |
| _Not in a focus window_          | Go to tab or pane, overview, new/previous/next tab, toggle sidebar, open in a new window                                                                                                                                                                                                                           |
| _Not available for this pane_    | Files/Changes panel and search in files without the panel; session history not offered                                                                                                                                                                                                                             |
| Its own reason                   | No Chat, no tasks, Tasks view hidden (`tasksHidden`), an agent already runs or none can start (`hasAgent`, `cannotStart`), no previous/next tab or pane, no pane after (`noPaneAfter`), no devices, one machine, no full screen, no link, no uploads (`pwa/src/utils/app-commands.ts#agentReason`, `#allCommands`) |

### Go to line, and tabs and panes

- `:` needs an open file in Files (_Open a file first_); `120` or `120:5` (1 or more) goes there,
  anything else shows _Type a line number, or line:column_
  (`pwa/src/utils/palette-match.ts#parseLine`, `pwa/src/components/command-palette.tsx#lineItems`).
- `@` lists the tabs of every group shown, with the group's name or _Current tab_, then the panes of
  this tab when the client may pick a pane (`pwa/src/components/command-palette.tsx#sessionItems`,
  `pwa/src/App.tsx#CommandPalette`). Mod+Enter opens the tab or pane in a window of its own where
  that is offered ([open-in-windows.md](open-in-windows.md), `pwa/src/App.tsx#CommandPalette`). In a
  focus window every row is dimmed with _Not in a focus window_ (`pwa/src/App.tsx#CommandPalette`,
  `pwa/src/components/command-palette.tsx#shown`).

### Shortcuts

Only three commands have a default key: Mod+P (Go to file), Mod+Shift+P (Show all commands) and
Mod+Shift+F (search in files) (`pwa/src/utils/app-commands.ts#allCommands`,
`pwa/src/utils/shortcuts.ts#SEARCH_CONTENT_KEY`). A chord is the physical key (`KeyboardEvent.code`)
with its modifiers, so it does not change with the keyboard layout
(`pwa/src/utils/shortcuts.ts#keyFromCode`). AltGr never makes a chord
(`pwa/src/utils/shortcuts.ts#chordFromEvent`).

The dispatcher is one window listener in the bubble phase, so a focused element's own keys (Files,
the editor) come first (`pwa/src/hooks/use-shortcuts.ts#useShortcutDispatcher`). It ignores repeats,
IME composition and events already handled. Inside a dialog, menu or inert area a mapped chord does
nothing but is kept from the browser (`pwa/src/hooks/use-shortcuts.ts#BLOCKED`,
`#useShortcutDispatcher`). In the terminal only commands marked _also in the terminal_ run, and the
terminal then leaves the key alone (`pwa/src/hooks/use-shortcuts.ts#terminalShortcut`,
`#useShortcutDispatcher`). Show all commands runs in the terminal by default, Go to file only on
Apple, where Cmd+P never reaches the pane (`pwa/src/utils/app-commands.ts#allCommands`). Files
handles the search-in-files key itself and the dispatcher leaves it
(`pwa/src/components/files-view.tsx#searchKey`, `#isSearchKey`).

A chord can run in the terminal only when the terminal sends nothing for it: elsewhere Ctrl+Shift
with a letter other than C and V; on Apple Cmd (without Control) with a letter, digit or punctuation
key (`pwa/src/utils/shortcuts.ts#canRunInTerminal`).

When two commands share a chord, neither runs, except Show all commands, which always runs so the
palette stays reachable to fix the conflict (`pwa/src/utils/shortcuts.ts#PALETTE_COMMANDS`,
`#commandForChord`). A key the user gives one command is taken away from the command that had it by
default (`pwa/src/utils/shortcuts.ts#resolveKeymap`).

### Settings → Shortcuts

Lists every command by category with its key (_No key_ when none), filterable by name, English name
or key text (`pwa/src/components/shortcuts-section.tsx#q`, `#shown`, `#categories`, `#ShortcutRow`).
Per row (`pwa/src/components/shortcuts-section.tsx#Switch`):

- **Change** records the next key press, captured before anything else so no shortcut runs
  meanwhile; plain Escape gives up (`pwa/src/components/shortcuts-section.tsx#ShortcutsSection`).
- **Remove** (when a key is set) saves no key; **Reset** (when changed) returns the default; **Reset
  all shortcuts** asks first, then clears every change
  (`pwa/src/components/shortcuts-section.tsx#ShortcutsSection`, `#ConfirmDialog`).
- **Also in the terminal** switch, disabled when the chord cannot run there, labelled _The terminal
  uses this key_ then (`pwa/src/components/shortcuts-section.tsx#Switch`).
- Notes under the row: _Also used by {name}_ for a conflict (the key drawn in warning colour),
  _Replaced by your shortcut for {name}_, or the recording problem as an alert
  (`pwa/src/components/shortcuts-section.tsx#notes`, `#ShortcutRow`).

### Help modal

A sheet titled _Usage Guide_ with up to three topics (`pwa/src/components/help-modal.tsx#TABS`,
`#HelpModal`, `pwa/src/i18n/messages/en/help.ts#help.title`): _Gestures_ only in the phone layout,
_Toolbar_ always, _tmux_ only when the backend has tmux copy mode
(`pwa/src/components/help-modal.tsx#HelpModal`, `pwa/src/App.tsx#HelpModal`, `#copyModeSupported`).
The Toolbar topic lists the toolbar keys, the expanded row, the Ctrl and Ctrl+Shift combos, the
toolbar rows and the agent status badges, with the copy-mode items swapped for their non-tmux text
on other backends (`pwa/src/components/help-modal.tsx#UpDownIcon`, `#getGuide`). The tmux topic
lists keys typed after the prefix (`pwa/src/components/help-modal.tsx#TMUX_GUIDE`). A link at the
bottom opens the online usage guide in a new tab (`pwa/src/components/help-modal.tsx#Sheet`,
`pwa/src/utils/app-info.ts#links`). It lists no desktop shortcut and no palette key.

## Permissions

| Role               | May                                                                                        | May not                                                                                                                                                                                            |
| ------------------ | ------------------------------------------------------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Full-access device | Open the palette, run every command, change shortcuts                                      | -                                                                                                                                                                                                  |
| View-only device   | Open the palette, find files, go to a line or tab, view commands, change its own shortcuts | Commands dimmed _View only_ (`pwa/src/utils/app-commands.ts#layoutReason`, `#allCommands`), agent commands and templates (`pwa/src/components/command-palette.tsx#agentReason`, `#templateReason`) |
| Phone layout       | Open Help                                                                                  | Palette, shortcuts, Settings → Shortcuts (`pwa/src/App.tsx#desktop`)                                                                                                                               |

## Validation and messages

A recorded key is refused with a message (`pwa/src/utils/shortcuts.ts#usable`, `#isRefusedChord`,
`#DESKTOP_APP_KEYS`, `#desktopReservedChord`,
`pwa/src/components/shortcuts-section.tsx#ShortcutsSection`):

| Key pressed                                                                                               | Message                                                                  |
| --------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------ |
| A key without Ctrl/Cmd (other than F1–F12), or with Alt/Shift only                                        | `settings.shortcuts.useMod` (_Use ⌘ with a key_ / _Use Ctrl with a key_) |
| A key no chord can end with, pressed alone                                                                | `settings.shortcuts.unusable`                                            |
| Mod+W, T, N, Q, Mod+Shift+T, N, W, Ctrl+Tab, Ctrl+Shift+Tab                                               | `settings.shortcuts.browserKeeps`                                        |
| Mod+S                                                                                                     | `settings.shortcuts.usedByEditor`                                        |
| Ctrl+Shift+C, Ctrl+Shift+V (not Apple)                                                                    | `settings.shortcuts.usedByTerminal`                                      |
| Mod+A, C, V, X, Z                                                                                         | `settings.shortcuts.usedForText`                                         |
| In the desktop app: Mod+=, Mod+Shift+=, Mod+-, Mod+0, Mod+Shift+R, Mod+Shift+Q, F11 (Cmd+Ctrl+F on Apple) | `settings.shortcuts.usedByApp`                                           |

Messages: `settings.shortcuts.*` (`pwa/src/i18n/messages/en/settings.ts#settings.shortcuts.filter`),
`tasks.palette.*` (`pwa/src/i18n/messages/en/tasks.ts#tasks.palette.commands`), `tasks.commandOff.*`
(`pwa/src/i18n/messages/en/tasks.ts#tasks.commandOff.noFiles`), `shell.paletteFailed`, `help.*`.

## Data touched

- `localStorage` key `termote-shortcuts`:
  `{ v: 1, keys: { <commandId>: { key?: chord | null, inTerminal?: boolean } } }`, removed when no
  change is left (`pwa/src/hooks/use-shortcuts.ts#SHORTCUTS_KEY`, `#save`,
  `pwa/src/utils/shortcuts.ts#SavedShortcut`, `#SavedShortcuts`, `#SHORTCUTS_VERSION`). One per
  browser, kept after sign-out, for every server it opens. Read back with every invalid entry
  dropped (unknown id, bad or refused chord) (`pwa/src/utils/shortcuts.ts#readSaved`); a chord the
  desktop app reserves is dropped too (`pwa/src/utils/shortcuts.ts#readSaved`). Another tab's change
  is picked up through the `storage` event (`pwa/src/hooks/use-shortcuts.ts#onStorage`).
- An agent may propose shortcuts with `termote settings propose`; the server refuses a malformed
  chord, a chord not in normal form ("write X as Y") and the browser/text chords
  (`server/pwa_settings.go#chordRefused`, `#checkShortcut`); the rest of the PWA's refusals depend
  on the device, which shows them as skipped, as the server's own comment says
  (`server/pwa_settings.go#chordRefused`), and the user applies the rest per browser
  ([settings-export-and-proposals.md](settings-export-and-proposals.md),
  `pwa/src/hooks/use-shortcuts.ts#applyShortcutsPatch`).

## Known limits

- A proposal with a chord the PWA refuses only on some platforms (Ctrl+Tab, the terminal's
  Ctrl+Shift+C/V) passes the server and shows as skipped on the device; this split is intended
  (`server/pwa_settings.go#chordRefused`).
- Go to line and Go to tab or pane have no default key; only the palette's own prefix reaches them
  (`pwa/src/utils/app-commands.ts#allCommands`).
- A browser can take a chord first; Settings only says so in its intro, with Mod+W as the example
  (`pwa/src/i18n/messages/en/settings.ts#settings.shortcuts.intro`,
  `pwa/src/components/shortcuts-section.tsx#ShortcutsSection`).
- A shortcut does nothing while any dialog, including Settings, is focused
  (`pwa/src/hooks/use-shortcuts.ts#BLOCKED`).

## Open questions

1. The keyboard-shortcuts guide's refused list omits the desktop app's own keys (Mod+=, Mod+-,
   Mod+0, Mod+Shift+R, Mod+Shift+Q, F11 / Cmd+Ctrl+F) that `desktopReservedChord` refuses
   (`pwa/src/utils/shortcuts.ts#DESKTOP_APP_KEYS`, `#desktopReservedChord`). Should the guide list
   them? (Lam Ngoc Khuong)
2. The guide puts Ctrl+Shift+F in the "Opening the Palette" table, but it opens Files' content
   search, not the palette (`pwa/src/utils/app-commands.ts#allCommands`). Move it? (Lam Ngoc Khuong)
3. On a desktop the Help modal shows only the Toolbar and tmux topics and no palette or shortcut key,
   though the desktop may hide the key toolbar. Should Help list the desktop shortcuts?
   (Lam Ngoc Khuong)
