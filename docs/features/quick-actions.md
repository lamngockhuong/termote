---
title: "Quick actions (Actions row)"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Quick actions (Actions row)

On a phone, the key toolbar's expanded rows start with an **Actions** row of four labelled buttons
for the commands a person reaches for most in a shell: Clear, Cancel, Clear line and Exit. Each is
one tap with a word on it, where the same thing through the Ctrl key takes two taps and knowing
which letter to press.

Related: [virtual-keyboard.md](virtual-keyboard.md), [gestures.md](gestures.md),
[command-history.md](command-history.md).

## Where it is reached

| Entry point                                         | Who                                           | Note                                                                                                                                                                                                                      |
| --------------------------------------------------- | --------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Key toolbar → More (⋯) → Actions row, the first row | Full-access device on a phone (≤ 767 px wide) | Given to the toolbar only on a phone (`pwa/src/App.tsx#KeyboardToolbar`, `pwa/src/hooks/use-media-query.ts#useIsMobile`); drawn first among the expanded rows (`pwa/src/components/keyboard-toolbar.tsx#KeyboardToolbar`) |

The row shows only while the expanded rows are open: after a tap on More, or from the start when
**Toolbar default expanded** is on ([virtual-keyboard.md](virtual-keyboard.md),
`pwa/src/components/keyboard-toolbar.tsx#expanded`). A desktop-width window has no Actions row, and
no command palette entry runs these actions.

## Behaviour

### The four actions

The list is fixed in the code (`pwa/src/components/quick-actions-menu.tsx#QUICK_ACTIONS`):

| Button     | Sends                        | Source                                                    |
| ---------- | ---------------------------- | --------------------------------------------------------- |
| Clear      | The text `clear`, then Enter | `pwa/src/components/quick-actions-menu.tsx#QUICK_ACTIONS` |
| Cancel     | Ctrl+C                       | `pwa/src/components/quick-actions-menu.tsx#QUICK_ACTIONS` |
| Clear line | Ctrl+U                       | `pwa/src/components/quick-actions-menu.tsx#QUICK_ACTIONS` |
| Exit       | Ctrl+D                       | `pwa/src/components/quick-actions-menu.tsx#QUICK_ACTIONS` |

An action with a text sends the text then Enter; any other sends its key, with Ctrl when it says so
(`pwa/src/components/quick-actions-menu.tsx#runAction`). The keys go to the terminal of the current
pane (`pwa/src/App.tsx#quickActions`).

### What a tap does and does not do

- A tap gives a light haptic tap where the device supports it
  (`pwa/src/components/keyboard-toolbar.tsx#KeyboardToolbar`).
- It sends at once, with no confirmation, Exit included.
- It ignores the toolbar's sticky Ctrl and Shift: an action is sent as listed whether a modifier is
  on or not, and a modifier that is on stays on
  (`pwa/src/components/keyboard-toolbar.tsx#KeyboardToolbar` call the action directly, not the
  toolbar's key handling at `pwa/src/components/keyboard-toolbar.tsx#keyToSend`).
- Clear's text is not saved to command history (`pwa/src/App.tsx#quickActions` sends without
  recording).
- It does not close the expanded rows; they close when the on-screen keyboard opens, or the More key
  or the command history key is tapped (`pwa/src/components/keyboard-toolbar.tsx#toggleExpanded`,
  `#keyboardWasVisible`, `#handleKey`, [virtual-keyboard.md](virtual-keyboard.md)).
- Actions go straight to the terminal (`sendKeyToTerminal`), not through the toolbar's key handler,
  so Clear's Enter does not reconnect a dropped stream the way the toolbar's Enter does; on a stream
  that is down the keys are not delivered (`pwa/src/App.tsx#quickActions`, against
  `pwa/src/App.tsx#handleKey`; `pwa/src/hooks/use-term-socket.ts#send`).
- Labels are translated (`pwa/src/components/keyboard-toolbar.tsx#KeyboardToolbar`); the action sent
  is the same in every language.

### What the program sees

Each action is the plain key or text a person could type, sent whatever program runs in the pane;
the PWA does not look at which program that is (`pwa/src/App.tsx#quickActions`). Clear typed into an
agent such as Claude Code is the word `clear` submitted as input, not a shell command.

## Permissions

| Role                        | May                  | May not                                                                                                           |
| --------------------------- | -------------------- | ----------------------------------------------------------------------------------------------------------------- |
| Full-access device, phone   | Use the four actions | -                                                                                                                 |
| Full-access device, desktop | -                    | See the row (`pwa/src/App.tsx#KeyboardToolbar`)                                                                   |
| View-only device            | -                    | See the toolbar at all (`pwa/src/App.tsx#ReadOnlyBar`, `pwa/src/components/keyboard-toolbar.tsx#KeyboardToolbar`) |

## Validation and messages

| Item          | Message identifier                                                                                                                                  |
| ------------- | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| Row label     | `shell.keys.actions`                                                                                                                                |
| Button labels | `shell.action.clear`, `shell.action.cancel`, `shell.action.clearLine`, `shell.action.exit` (`pwa/src/i18n/messages/en/shell.ts#shell.action.clear`) |

## Data touched

None. The actions send keys over the terminal stream ([terminal-stream.md](terminal-stream.md)); no
setting or storage is read or written.

## Known limits

- The four actions are fixed; a user cannot add, remove or edit an action, or define a preset
  command of their own (`pwa/src/components/quick-actions-menu.tsx#QUICK_ACTIONS`).
- Phone only, by the code's choice (`pwa/src/App.tsx#quickActions`, `#KeyboardToolbar`).

## Open questions

1. Clear sends `clear` + Enter. On Windows with psmux, a `cmd.exe` pane has no `clear` command (its
   command is `cls`). Is Clear expected to work there, or should it send Ctrl+L? (Lam Ngoc Khuong)
2. Exit (Ctrl+D) at a shell prompt ends the shell, in one tap and with no confirmation. Is that
   accepted? (Lam Ngoc Khuong)
3. Is a user-defined preset command (a saved text with a label) wanted, or is the fixed list a
   decision to record here? (Lam Ngoc Khuong)
