---
title: "Command history"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Command history

Command history keeps the texts a person sent from the key toolbar's text input (IME), so they can
find one again by searching and send it with one tap instead of typing it on a phone a second time.
It lives in the browser, not on the server.

Related: [virtual-keyboard.md](virtual-keyboard.md), [settings.md](settings.md),
[settings-export-and-proposals.md](settings-export-and-proposals.md),
[session-history.md](session-history.md) (an agent's past sessions, a different feature).

## Where it is reached

| Entry point                                     | Who                                                                                               | Note                                                                                                                                                    |
| ----------------------------------------------- | ------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Clock key, Text · Scroll row of the key toolbar | Full-access device                                                                                | Toggles the list open and closed (`pwa/src/components/keyboard-toolbar.tsx:122-127`, `pwa/src/App.tsx:3509-3512`)                                       |
| Command palette: Command history                | Full-access device on a desktop (fine pointer, wider than 767 px; `pwa/src/App.tsx:449`, `:3849`) | Switches to the Terminal view and opens the list; disabled on a view-only device (`pwa/src/utils/app-commands.ts:459-465`, `pwa/src/App.tsx:2625-2628`) |
| Settings → Data → Clear Command History (n)     | Any user                                                                                          | Empties the whole history (`pwa/src/components/settings-modal.tsx:2412-2423`, `pwa/src/App.tsx:3846-3847`)                                              |

The list opens above the key toolbar, in the Terminal view only, not while the overview is open,
and not on a view-only device (`pwa/src/App.tsx:3467-3487`). It is there even on a desktop that hides the key toolbar, so the
palette command still opens it (`pwa/src/App.tsx:3480-3488`).

## Behaviour

### What is recorded

- Every text sent with Send (or Enter) from the toolbar's IME input is recorded
  (`pwa/src/App.tsx:1839-1848`). It is the only place that records
  (`pwa/src/hooks/use-command-history.ts:49`, called only from `pwa/src/App.tsx:1842`).
- Keys typed into the terminal, toolbar keys, quick actions, pastes and the Chat view's messages are
  not recorded: `addCommand` is called only at `pwa/src/App.tsx:1842`; quick actions
  (`pwa/src/App.tsx:1852-1863`), pastes (`:1635-1647`) and history replays (`:1865-1872`) do not
  call it.
- The text is stored trimmed; text that is empty after trimming is not stored
  (`pwa/src/hooks/use-command-history.ts:50-51`).
- A text already in the history moves to the top instead of appearing twice; the newest is first
  (`pwa/src/hooks/use-command-history.ts:53-64`).
- At most 100 entries are kept; the oldest goes when a new one comes past that
  (`pwa/src/hooks/use-command-history.ts:4`, `:64`).

### Opening and searching

- Opening the list focuses its search field, with an empty search each time
  (`pwa/src/components/command-history-dropdown.tsx:17-25`, `:45-47`). Opening it from the clock key
  closes the toolbar's expanded rows (`pwa/src/components/keyboard-toolbar.tsx:449-455`).
- The search keeps the entries whose text contains what is typed, ignoring case; a search of only
  spaces shows everything (`pwa/src/components/command-history-dropdown.tsx:49-51`).
- Empty list: one message for no history at all, another for a search that matches nothing
  (`pwa/src/components/command-history-dropdown.tsx:141-144`).
- Up and Down move the highlighted entry, Enter sends the highlighted one, Escape closes. Nothing is
  highlighted at first, so Enter before an arrow does nothing
  (`pwa/src/components/command-history-dropdown.tsx:41`, `:58-85`).
- Maximised side panel: opening it closes the history (`pwa/src/App.tsx:1383`).

### Sending an entry

Tapping an entry, or Enter on the highlighted one, sends its text to the terminal followed by Enter,
then closes the list (`pwa/src/App.tsx:1865-1872`). Enter is sent whatever **Text input send
behavior** says, so an entry always runs at once. Sending from the list does not move the entry to
the top (`pwa/src/App.tsx:1865-1872` does not record).

### Removing entries

- Each entry has a delete key; at 640 px and wider it shows only while the pointer is over the
  entry (`pwa/src/components/command-history-dropdown.tsx:163-172`). It removes that entry at once, with no
  confirmation (`pwa/src/hooks/use-command-history.ts:69-72`).
- **Clear all history** at the foot of the list shows only while the history has entries, and empties
  it at once, with no confirmation (`pwa/src/components/command-history-dropdown.tsx:178-188`,
  `pwa/src/hooks/use-command-history.ts:74-76`).
- The Settings button shows the count and is disabled when the history is empty
  (`pwa/src/components/settings-modal.tsx:2414-2421`).

### Several tabs

The history is read from storage once per page load and kept in memory
(`pwa/src/hooks/use-command-history.ts:37-43`). A text sent in another tab of the same browser is
written to storage, but this tab shows it only after a reload; a write here then overwrites the
other tab's additions with this tab's list (`pwa/src/hooks/use-command-history.ts:26-30`, `:53`).

## Permissions

| Role               | May                                 | May not                                                                                          |
| ------------------ | ----------------------------------- | ------------------------------------------------------------------------------------------------ |
| Full-access device | Record, search, send, remove, clear | -                                                                                                |
| View-only device   | Clear it from Settings              | Open the list or send from it (`pwa/src/App.tsx:3467-3477`, `pwa/src/utils/app-commands.ts:463`) |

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
newest first (`pwa/src/hooks/use-command-history.ts:3-10`, `:26-30`). An unreadable value reads as an
empty history (`pwa/src/hooks/use-command-history.ts:17-24`). Nothing is sent to the server, and the
same list serves every server and machine this browser opens.

## Known limits

- Per browser: the history is not synced across devices, and it is not part of the settings export
  (the export covers settings, theme, font size and shortcuts only, `pwa/src/utils/settings-registry.ts:41`).
- The list is shared by every session, pane and machine; there is no per-session history.
- Texts are stored in plain text in local storage, including any secret typed into the IME input
  (`pwa/src/hooks/use-command-history.ts:26-27`, `:61-62`).

## Open questions

1. Two tabs of one browser overwrite each other's additions (see Several tabs). Is that accepted, or
   should the history follow storage changes as the font size does? (Lam Ngoc Khuong)
2. Anything sent through the IME input is kept, a password typed there included. Should some texts be
   excluded, or the risk stated to users? (Lam Ngoc Khuong)
3. Should the history follow the machine or server it was typed on rather than the browser?
   (Lam Ngoc Khuong)
