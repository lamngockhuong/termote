---
title: "Virtual keyboard (key toolbar)"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Virtual keyboard (key toolbar)

The key toolbar sits under the terminal and gives a phone the keys its on-screen keyboard lacks: Esc,
Ctrl, Tab, arrows, Shift, Home/End, Page Up/Down and the Ctrl and Ctrl+Shift combinations a terminal
program needs. It also holds a text input for languages that compose characters through an input
method (IME), such as Vietnamese, Chinese or Japanese, and the keys that open command history,
paste, attach an image, select text and tmux copy mode. A desktop shows it too, and may hide it.

Related: [command-history.md](command-history.md), [quick-actions.md](quick-actions.md),
[paste.md](paste.md), [gestures.md](gestures.md), [android-keyboard-input.md](android-keyboard-input.md),
[uploads.md](uploads.md), [terminal-stream.md](terminal-stream.md), [settings.md](settings.md).

## Where it is reached

| Entry point                                    | Who                                                               | Note                                                                                                                                           |
| ---------------------------------------------- | ----------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------- |
| Bottom of the Terminal view                    | Full-access device, any screen                                    | Shown only while the Terminal view is the current view and the overview is not open (`pwa/src/App.tsx:3467-3516`)                              |
| Settings → Keyboard → Text input send behavior | Any user                                                          | Send text only, or Send + Enter (`pwa/src/components/settings-modal.tsx:1910-1921`)                                                            |
| Settings → Keyboard → Toolbar default expanded | Any user                                                          | `pwa/src/components/settings-modal.tsx:1936-1945`                                                                                              |
| Settings → Keyboard → Show key toolbar         | Desktop width only                                                | Not offered on a phone (`pwa/src/components/settings-modal.tsx:1946-1958`)                                                                     |
| Command palette: IME input                     | Full-access device on a desktop (fine pointer, wider than 767 px) | Switches to the Terminal view and opens the text input (`pwa/src/App.tsx:449`, `:3849`, `:2630-2633`, `pwa/src/utils/app-commands.ts:478-484`) |

"Phone" below means a window at most 767 px wide (`pwa/src/hooks/use-media-query.ts:16-18`).

## Behaviour

### Bottom row

The bottom row holds, in order: the keyboard toggle, the IME toggle, Esc, Ctrl, Up, Down, Enter and
Tab (`pwa/src/components/keyboard-toolbar.tsx:99-117`). It scrolls sideways when it does not fit; the
More key (⋯) sits outside the scrolling part, so it is always on screen
(`pwa/src/components/keyboard-toolbar.tsx:697-720`).

- The keyboard toggle hides the on-screen keyboard when it is open (it blurs the terminal), and
  focuses the terminal otherwise (`pwa/src/App.tsx:1699-1705`). It is the only key that lets the
  touch move focus, so the operating system opens its keyboard
  (`pwa/src/components/keyboard-toolbar.tsx:219-245`, `:588`).
- Every other key keeps focus on the terminal: a tap does not close the on-screen keyboard
  (`pwa/src/components/keyboard-toolbar.tsx:223-240`).
- Every key gives a haptic tap where the device supports it: light for keys, medium for More and
  the IME toggle (`pwa/src/components/keyboard-toolbar.tsx:365`, `:414`, `:444`).
- Enter while the terminal stream is down and not retrying asks for a reconnect instead of sending
  Enter (`pwa/src/App.tsx:1738-1748`).

### Expanded rows

When the More key is tapped, up to three labelled rows show above the bottom row
(`pwa/src/components/keyboard-toolbar.tsx:654-683`):

1. **Actions**, on a phone only: see [quick-actions.md](quick-actions.md) (`pwa/src/App.tsx:3514`).
2. **Text · Scroll**: command history, paste, attach image, select text, tmux copy mode, scroll up,
   scroll down (`pwa/src/components/keyboard-toolbar.tsx:121-140`, `:161-175`, row built at `:324`).
   Attach image shows only when the
   server takes uploads; tmux copy mode only when the backend has copy mode
   (`pwa/src/components/keyboard-toolbar.tsx:322-334`, `pwa/src/App.tsx:3496-3501`).
3. **Navigate**: Shift, ⇧Tab, Left, Right, Home, End, PgUp, PgDn, Delete, Backspace, Insert
   (`pwa/src/components/keyboard-toolbar.tsx:142-159`).

The rows start open when **Toolbar default expanded** is on (default off), read when the toolbar
first shows (`pwa/src/components/keyboard-toolbar.tsx:296`, `pwa/src/hooks/use-settings.ts:343`,
`pwa/src/App.tsx:3508`). They close by themselves:

- when the on-screen keyboard opens, only at the moment it opens; opening the rows again while it
  is up works (`pwa/src/components/keyboard-toolbar.tsx:419-425`);
- when command history is opened from its key (`pwa/src/components/keyboard-toolbar.tsx:449-455`).

Closing the rows also turns Shift off, since its key is no longer on screen
(`pwa/src/components/keyboard-toolbar.tsx:406-411`).

With copy mode (tmux, psmux) on a full-access device the scroll keys send Page Up/Page Down, which
page tmux's history only while it is in copy mode (`pwa/src/App.tsx:1500-1510`,
`pwa/src/utils/terminal-bridge.ts:319-327`). Otherwise they scroll 5 lines: through the backend
when it scrolls the pane itself (Herdr always, its xterm scrollback being 0; herdr-core in a
full-screen program that takes the mouse), else xterm's scrollback
(`pwa/src/utils/terminal-bridge.ts:228-242`, `pwa/src/components/terminal-view.tsx:492-519`,
`:1198-1200`, `server/mux_herdr.go:167`, `server/mux_hc_ops.go:57`). A view-only device always
scrolls xterm's scrollback (`pwa/src/App.tsx:3376-3379`).

### Modifiers

Ctrl and Shift are sticky: a tap turns the modifier on, the next key is sent with it, and the
modifier turns off (`pwa/src/components/keyboard-toolbar.tsx:480-516`).

| On                                      | Next key sends                                                                                                                                                                                                                                 |
| --------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Ctrl                                    | Ctrl+key; a letter becomes its control character (`pwa/src/utils/terminal-bridge.ts:69-79`)                                                                                                                                                    |
| Shift                                   | Shift+key; a letter becomes upper case (`pwa/src/utils/terminal-bridge.ts:80-83`)                                                                                                                                                              |
| Ctrl + Shift                            | ^⇧V pastes and ^⇧C copies a selection (`pwa/src/App.tsx:1789-1802`); any other letter goes out as its plain control character, the same as Ctrl alone: the Shift is dropped (`pwa/src/App.tsx:1803`, `pwa/src/utils/terminal-bridge.ts:69-79`) |
| Either                                  | An arrow, Home, End, PgUp/PgDn, Delete or Insert goes out as the xterm modified sequence, modifier 6 for both (`pwa/src/utils/terminal-bridge.ts:63-68`)                                                                                       |
| Either, on Tab, Enter, Esc or Backspace | The plain key; the modifier is dropped, except Shift+Tab = `ESC[Z` (`pwa/src/utils/terminal-bridge.ts:16-23`, `:59-62`, `:84-87`)                                                                                                              |

- While Ctrl alone is on, a floating row of combos shows above the toolbar: ^C ^D ^Z ^L ^A ^E ^B ^X
  ^K ^U ^W ^R ^P ^N. With Ctrl and Shift both on, the row is ^⇧C ^⇧V ^⇧Z ^⇧X
  (`pwa/src/components/keyboard-toolbar.tsx:177-199`, `:685-695`). It floats rather than adding a
  row, so the terminal keeps its size (`pwa/src/components/keyboard-toolbar.tsx:619-622`).
- ^⇧V pastes from the clipboard and ^⇧C copies the terminal's selection when there is one; without a
  selection ^⇧C is sent as Ctrl+C (0x03), which interrupts the program. ^⇧Z and ^⇧X likewise send
  ^Z and ^X (`pwa/src/App.tsx:1789-1806`, `pwa/src/utils/terminal-bridge.ts:69-79`). See
  [paste.md](paste.md).
- While Ctrl is on, focus moves to a hidden input, so a letter typed on the device's own keyboard is
  sent as Ctrl+letter and Ctrl turns off (`pwa/src/App.tsx:1707-1729`). Leaving that input turns
  Ctrl off (`pwa/src/App.tsx:3604-3615`).
- Esc while a modifier is on clears the modifiers and sends nothing
  (`pwa/src/components/keyboard-toolbar.tsx:495-500`).
- ⇧Tab always sends Shift+Tab (backtab), whatever modifier is on, then clears both
  (`pwa/src/components/keyboard-toolbar.tsx:488-494`, `pwa/src/utils/terminal-bridge.ts:59-62`).

### IME text input

The IME toggle replaces the toolbar with a full-width text field, a close key (✕) and a Send key
(`pwa/src/components/keyboard-toolbar.tsx:542-582`). The field takes focus when it opens, from the
toolbar or from the command palette (`pwa/src/components/keyboard-toolbar.tsx:364-385`). It turns
off autocomplete, autocorrect, auto-capitalisation and spell check
(`pwa/src/components/keyboard-toolbar.tsx:567-570`).

- Send, or Enter outside an active composition, sends the field's text to the terminal, clears the
  field and keeps focus in it (`pwa/src/components/keyboard-toolbar.tsx:387-404`). Enter while the
  input method is still composing does not send.
- Text that is empty or only spaces is not sent; the Send key is disabled
  (`pwa/src/components/keyboard-toolbar.tsx:388`, `:574`).
- With **Text input send behavior** set to _Send + Enter_, Enter is sent after the text; with the
  default _Send text only_, it is not (`pwa/src/App.tsx:1839-1848`, `pwa/src/hooks/use-settings.ts:224-228`, `:340`).
- Every text sent this way is saved to command history ([command-history.md](command-history.md),
  `pwa/src/App.tsx:1842`).
- A desktop that hides the toolbar still shows the IME field while it is open; closing it gives the
  focus back to the terminal (`pwa/src/App.tsx:1818-1828`, `:3488`).

### Hiding the toolbar on a desktop

With **Show key toolbar** off (default on), a desktop-width window shows no toolbar under the
terminal (`pwa/src/App.tsx:1818-1820`, `pwa/src/hooks/use-settings.ts:362`). A phone always shows it.
Select text, command history, attach image, IME input and tmux copy mode stay in the command
palette (`pwa/src/utils/app-commands.ts:453-495`), which needs a mouse or trackpad: a wide
touch-only screen with the toolbar hidden has neither (`pwa/src/App.tsx:449`, `:3849`).

## Permissions

| Role               | May                                    | May not                                                                                                                                                                                      |
| ------------------ | -------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Full-access device | Every key above                        | -                                                                                                                                                                                            |
| View-only device   | Nothing: a read-only bar shows instead | See or use the toolbar (`pwa/src/App.tsx:3467-3477`, `pwa/src/components/keyboard-toolbar.tsx:540`); the terminal also drops any input sent (`pwa/src/components/terminal-view.tsx:781-790`) |

## Validation and messages

| Rule                        | Message identifier                                                          |
| --------------------------- | --------------------------------------------------------------------------- |
| IME field placeholder       | `shell.keys.imePlaceholder` (`pwa/src/components/keyboard-toolbar.tsx:565`) |
| Labels of the expanded rows | `shell.keys.actions`, `shell.keys.textScroll`, `shell.keys.navigate`        |
| More key                    | `shell.keys.extra`                                                          |
| Settings rows               | `settings.ime`, `settings.toolbarExpanded`, `settings.keyToolbar`           |

## Data touched

No server data. Three PWA settings saved in this browser: `imeSendBehavior`,
`toolbarDefaultExpanded`, `showKeyToolbar` (`pwa/src/hooks/use-settings.ts:252-282`). Whether Ctrl,
Shift, the IME field and the expanded rows are on is kept in memory only and resets on reload
(`pwa/src/App.tsx:432-433`, `pwa/src/components/keyboard-toolbar.tsx:294-299`).

## Known limits

- The keys and combos are a fixed list in the code; there is no setting to add, remove or reorder
  them (`pwa/src/components/keyboard-toolbar.tsx:99-199`).
- There is no Alt (Meta) key and no Alt combo (`pwa/src/utils/terminal-bridge.ts:32-36` computes Alt,
  but no key sends it).
- Changing **Toolbar default expanded** does not open or close rows already on screen; it applies
  the next time the toolbar mounts (`pwa/src/components/keyboard-toolbar.tsx:296`).
- The tmux copy mode key toggles: it sends Ctrl+B, then `[` 50 ms later, to enter, and `q` to leave;
  it does nothing without copy mode. Entering assumes tmux's default prefix
  (`pwa/src/utils/terminal-bridge.ts:294-309`, `:330-334`).

## Open questions

1. A tmux user whose prefix is not Ctrl+B: the copy mode key sends the wrong keys. Is the default
   prefix a stated requirement, or should the server's prefix be used? (Lam Ngoc Khuong)
2. The user guide's Text · Scroll table says the scroll keys page "the terminal scrollback with
   Herdr"; the code scrolls Herdr's own history on the server (`server/mux_herdr.go:167`,
   `pwa/src/components/terminal-view.tsx:495`). Should the guide say so? (Lam Ngoc Khuong)
3. Should the absence of an Alt key be recorded as a decision, or is it a gap? (Lam Ngoc Khuong)
