---
title: "Command history"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-29
---

# Command history

Command history keeps the texts a person sent from the key toolbar's text input (IME), so they can
find one again by searching and send it with one tap instead of typing it on a phone a second time.
It lives in the browser, not on the server.

Related: [virtual-keyboard.md](virtual-keyboard.md), [settings.md](settings.md),
[settings-export-and-proposals.md](settings-export-and-proposals.md),
[session-history.md](session-history.md) (an agent's past sessions, a different feature).

## Where it is reached

| Entry point                                     | Who                                                                                                  | Note                                                                                                                                                       |
| ----------------------------------------------- | ---------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Clock key, Text · Scroll row of the key toolbar | Full-access device                                                                                   | Toggles the list open and closed (`pwa/src/components/keyboard-toolbar.tsx#TEXT_KEYS`, `pwa/src/App.tsx#KeyboardToolbar`)                                  |
| Command palette: Command history                | Full-access device on a desktop (fine pointer, wider than 767 px; `pwa/src/App.tsx#desktop`, `#App`) | Switches to the Terminal view and opens the list; disabled on a view-only device (`pwa/src/utils/app-commands.ts#allCommands`, `pwa/src/App.tsx#commands`) |
| Settings → Data → Clear Command History (n)     | Any user                                                                                             | Empties the whole history (`pwa/src/components/settings-modal.tsx#SettingsModal`, `pwa/src/App.tsx#SettingsModal`)                                         |

The list opens above the key toolbar, in the Terminal view only, not while the overview is open, and
not on a view-only device (`pwa/src/App.tsx#ReadOnlyBar`). It is there even on a desktop that hides
the key toolbar, so the palette command still opens it (`pwa/src/App.tsx#CommandHistoryDropdown`).

## Behaviour

### What is recorded

- Every text sent with Send (or Enter) from the toolbar's IME input is recorded
  (`pwa/src/App.tsx#handleSendText`). It is the only place that records
  (`pwa/src/hooks/use-command-history.ts#addCommand`, called only from
  `pwa/src/App.tsx#handleSendText`).
- Keys typed into the terminal, toolbar keys, quick actions, pastes and the Chat view's messages are
  not recorded: `addCommand` is called only at `pwa/src/App.tsx#handleSendText`; quick actions
  (`pwa/src/App.tsx#quickActions`), pastes (`pwa/src/App.tsx#pasteClipboard`) and history replays
  (`pwa/src/App.tsx#handleHistorySelect`) do not call it.
- The text is stored trimmed; text that is empty after trimming is not stored
  (`pwa/src/hooks/use-command-history.ts#addCommand`).
- A text already in the history moves to the top instead of appearing twice; the newest is first
  (`pwa/src/hooks/use-command-history.ts#addCommand`).
- At most 100 entries are kept; the oldest goes when a new one comes past that
  (`pwa/src/hooks/use-command-history.ts#MAX_COMMANDS`, `#newHistory`).

### Opening and searching

- Opening the list focuses its search field, with an empty search each time
  (`pwa/src/components/command-history-dropdown.tsx#CommandHistoryDropdown`, `#OpenDropdown`).
  Opening it from the clock key closes the toolbar's expanded rows
  (`pwa/src/components/keyboard-toolbar.tsx#handleKey`).
- The search keeps the entries whose text contains what is typed, ignoring case; a search of only
  spaces shows everything (`pwa/src/components/command-history-dropdown.tsx#filtered`).
- Empty list: one message for no history at all, another for a search that matches nothing
  (`pwa/src/components/command-history-dropdown.tsx#OpenDropdown`).
- Up and Down move the highlighted entry, Enter sends the highlighted one, Escape closes. Nothing is
  highlighted at first, so Enter before an arrow does nothing, nor does
  an Enter that confirms an input method's candidate
  (`pwa/src/components/command-history-dropdown.tsx#selectedIndex`, `#handleKeyDown`).
- Maximised side panel: opening it closes the history (`pwa/src/App.tsx#App`).

### Sending an entry

Tapping an entry, or Enter on the highlighted one, sends its text to the terminal followed by Enter,
then closes the list (`pwa/src/App.tsx#handleHistorySelect`). Enter is sent whatever **Text input
send behavior** says, so an entry always runs at once. Sending from the list does not move the entry
to the top (`pwa/src/App.tsx#handleHistorySelect` does not record).

### Removing entries

- Each entry has a delete key; at 640 px and wider it shows only while the pointer is over the entry
  (`pwa/src/components/command-history-dropdown.tsx#OpenDropdown`). It removes that entry at once,
  with no confirmation (`pwa/src/hooks/use-command-history.ts#removeCommand`).
- **Clear all history** at the foot of the list shows only while the history has entries, and
  empties it at once, with no confirmation
  (`pwa/src/components/command-history-dropdown.tsx#OpenDropdown`,
  `pwa/src/hooks/use-command-history.ts#clearHistory`).
- The Settings button shows the count and is disabled when the history is empty
  (`pwa/src/components/settings-modal.tsx#SettingsModal`).

### Signing out

- **Log out** keeps the history for the next sign-in on this browser; from then on no open tab changes
  it (`pwa/src/hooks/use-command-history.ts#saveHistory`, `pwa/src/utils/files-persist.ts#mayPersist`).
- **Log out and clear this device** and **Clear cache & reload** remove it, and every open tab forgets
  its copy and writes nothing back (`pwa/src/utils/files-persist.ts#DEVICE_KEYS`,
  `pwa/src/hooks/use-command-history.ts#forgetIfCleared`).

### Several tabs

The history is read from storage once per page load and kept in memory
(`pwa/src/hooks/use-command-history.ts#getSnapshot`). A text sent in another tab of the same browser
is written to storage, but this tab shows it only after a reload; a write here then overwrites the
other tab's additions with this tab's list (`pwa/src/hooks/use-command-history.ts#saveHistory`,
`#current`).

## Permissions

| Role               | May                                 | May not                                                                                                    |
| ------------------ | ----------------------------------- | ---------------------------------------------------------------------------------------------------------- |
| Full-access device | Record, search, send, remove, clear | -                                                                                                          |
| View-only device   | Clear it from Settings              | Open the list or send from it (`pwa/src/App.tsx#ReadOnlyBar`, `pwa/src/utils/app-commands.ts#allCommands`) |

## Validation and messages

| Case                   | Message identifier                                          |
| ---------------------- | ----------------------------------------------------------- |
| Search field           | `shell.history.placeholder`, `shell.history.search`         |
| No history             | `shell.history.empty`                                       |
| No match               | `shell.history.noMatch`                                     |
| Delete key of an entry | `shell.history.remove`                                      |
| Clear all              | `shell.history.clearAll`, Settings: `settings.clearHistory` |

## Data touched

This browser's local storage, key `termote-command-history`: a JSON list of `{id, text, timestamp}`,
newest first (`pwa/src/utils/files-persist.ts#COMMAND_HISTORY_KEY`,
`pwa/src/hooks/use-command-history.ts#MAX_COMMANDS`, `#HistoryCommand`, `#saveHistory`). An unreadable value reads as an empty history
(`pwa/src/hooks/use-command-history.ts#loadHistory`). Nothing is sent to the server, and the same
list serves every server and machine this browser opens.

## Known limits

- Per browser: the history is not synced across devices, and it is not part of the settings export
  (the export covers settings, theme, font size and shortcuts only,
  `pwa/src/utils/settings-registry.ts#SettingStore`).
- The list is shared by every session, pane and machine; there is no per-session history.
- Texts are stored in plain text in local storage, including any secret typed into the IME input
  (`pwa/src/hooks/use-command-history.ts#saveHistory`, `#newHistory`).

## Open questions

1. Two tabs of one browser overwrite each other's additions (see Several tabs). Is that accepted, or
   should the history follow storage changes as the font size does? (Lam Ngoc Khuong)
2. Anything sent through the IME input is kept, a password typed there included. Should some texts be
   excluded, or the risk stated to users? (Lam Ngoc Khuong)
3. Should the history follow the machine or server it was typed on rather than the browser?
   (Lam Ngoc Khuong)
