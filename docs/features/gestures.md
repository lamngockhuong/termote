---
title: "Touch gestures on the terminal"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Touch gestures on the terminal

On a phone, the terminal area takes touch gestures in place of keys a phone keyboard does not have:
a swipe left interrupts (Ctrl+C), a swipe right completes (Tab), a drag scrolls the history, a long
press pastes the clipboard and a pinch changes the font size. They let a person drive a terminal
program with one thumb without opening the key toolbar.

Related: [virtual-keyboard.md](virtual-keyboard.md), [paste.md](paste.md),
[terminal-stream.md](terminal-stream.md), [mux-backends.md](mux-backends.md),
[welcome-tour.md](welcome-tour.md).

## Where it is reached

| Entry point                           | Who                   | Note                                                                                                                                                                                                                                            |
| ------------------------------------- | --------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| A layer over the terminal             | Phone (≤ 767 px wide) | Laid over the terminal only on a phone (`pwa/src/App.tsx:3427-3434`, `pwa/src/hooks/use-media-query.ts:16-18`)                                                                                                                                  |
| Help & gestures, welcome screen, tour | Phone (≤ 767 px wide) | Describe the gestures; the help's Gestures tab and the tour's gestures step are phone-only (`pwa/src/i18n/messages/en/help.ts:11-22`, `pwa/src/components/help-modal.tsx:266-272`, `pwa/src/App.tsx:3791`, `pwa/src/utils/tour-steps.ts:45-51`) |

The layer covers the terminal area only; the header, key toolbar and sheets sit outside it
(`pwa/src/App.tsx:3427-3434`). A desktop-width window has no layer, so it takes no gesture.

## Behaviour

Gesture recognition: a press counts as a long press after 500 ms; swipes and drags are recognised
in every direction; a second finger landing during a drag still pinches
(`pwa/src/hooks/use-gestures.ts:48-55`).

| Gesture      | Full-access device sends        | View-only device       | Source                                                         |
| ------------ | ------------------------------- | ---------------------- | -------------------------------------------------------------- |
| Swipe left   | Ctrl+C                          | Nothing                | `pwa/src/App.tsx:1663-1666`                                    |
| Swipe right  | Tab                             | Nothing                | `pwa/src/App.tsx:1667-1670`                                    |
| Drag up/down | Scrolls the history (see below) | Scrolls the scrollback | `pwa/src/App.tsx:1649-1680`                                    |
| Long press   | Pastes the system clipboard     | Nothing                | `pwa/src/App.tsx:1681-1683`                                    |
| Pinch in     | Font 2 px smaller, down to 6 px | Same                   | `pwa/src/App.tsx:1684`, `pwa/src/hooks/use-font-size.ts:72-74` |
| Pinch out    | Font 2 px larger, up to 24 px   | Same                   | `pwa/src/App.tsx:1685`, `pwa/src/hooks/use-font-size.ts:68-70` |

A tap on the layer does nothing: no tap handler is given, so a tap does not focus the terminal or
open the keyboard; the keyboard key of the toolbar does that (`pwa/src/App.tsx:1659-1686`,
`pwa/src/hooks/use-gestures.ts:115`).

### Dragging and scrolling

- A drag follows only the axis it started on, so a sideways swipe does not also scroll
  (`pwa/src/hooks/use-gestures.ts:60-61`, `:98-103`).
- When the backend has no tmux copy mode, or the device is view-only, a vertical drag moves the
  history with the finger, one row per row height dragged; dragging down shows older rows
  (`pwa/src/App.tsx:1649-1651`, `pwa/src/utils/terminal-bridge.ts:259-286`). The history moved is
  the backend's own when it scrolls the pane (Herdr), else xterm's scrollback
  (`pwa/src/utils/terminal-bridge.ts:285`). A fast release keeps it
  gliding, slowing down, until it stops or the next touch (`pwa/src/hooks/use-gestures.ts:19-23`,
  `:76-95`, `:109-112`).
- With tmux copy mode on a full-access device, a swipe up sends Page Down and a swipe down sends
  Page Up, one per swipe (`pwa/src/App.tsx:1675-1680`, `:1502-1512`,
  `pwa/src/utils/terminal-bridge.ts:319-327`).

### A pane larger than the screen

With a pane that keeps the backend's size (Herdr and herdr-core, which stream each pane at its own
size, or Zellij watched view-only; `pwa/src/App.tsx:717-718`, `:1653-1655`), a pane
wider than the screen is dragged sideways, and a swipe left or right sends nothing, so a stray
swipe does not interrupt an agent with Ctrl+C (`pwa/src/App.tsx:1653-1670`). A drag moves such a
pane first, to its edge, then scrolls the history (`pwa/src/App.tsx:1671-1674`,
`pwa/src/utils/terminal-bridge.ts:259-286`).

### Long press paste

A long press always reads the system clipboard, whatever the paste button source setting says, and
uploads an image when the clipboard holds only an image and the server takes uploads
(`pwa/src/App.tsx:1633-1647`). When the browser refuses permission, its toast says long press is
not supported and points to the Paste key; other failures share the Paste key's messages. See
[paste.md](paste.md).

### Font size

The size is saved in this browser and every terminal of it follows, other tabs included
(`pwa/src/hooks/use-font-size.ts:20-58`). A pinch fires a step for each pinch event the recogniser
reports, so one pinch can change the size by several steps (`pwa/src/hooks/use-gestures.ts:121-122`).
On a pane that keeps the backend's size and does not fit the screen at 14 px, the chosen size
counts zoom steps from the size that fits, each 2 px step showing as 1 px; when it fits at 14 px,
the chosen size applies, shrunk only as far as the grid needs
(`pwa/src/components/terminal-view.tsx:329-335`, `:581-597`).

## Permissions

| Role               | May                           | May not                                                                                                                                    |
| ------------------ | ----------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
| Full-access device | Every gesture                 | -                                                                                                                                          |
| View-only device   | Drag to scroll, pinch to zoom | Swipe left/right, long press (`pwa/src/App.tsx:1657-1683`); the terminal also drops input (`pwa/src/components/terminal-view.tsx:781-790`) |
| Desktop width      | -                             | Any gesture: no layer (`pwa/src/App.tsx:3428`)                                                                                             |

## Validation and messages

| Case                                     | Message identifier                                  |
| ---------------------------------------- | --------------------------------------------------- |
| Long press, clipboard permission refused | `shell.paste.longPress` (`pwa/src/App.tsx:280-281`) |
| Other clipboard failures                 | See [paste.md](paste.md)                            |

## Data touched

The terminal font size, saved in this browser under `terminal-font-size`
(`pwa/src/hooks/use-font-size.ts:7`, `:50-58`). Nothing on the server beyond the keys sent.

## Known limits

- The gestures and what they send are fixed in the code; there is no setting to change or turn them
  off (`pwa/src/App.tsx:1659-1686`).
- Text cannot be selected on the terminal itself on a phone, since a touch is a gesture; the Select
  text key is the way to copy (the layer: `pwa/src/App.tsx:3428-3433`; the key:
  `pwa/src/components/keyboard-toolbar.tsx:134-139`).

## Open questions

1. The user guide says that with tmux "the history is scrolled in tmux copy mode, one page per
   swipe". The code sends Page Up/Page Down without entering copy mode first
   (`pwa/src/utils/terminal-bridge.ts:319-327`), so outside copy mode the keys reach the program in
   the pane. Is entering copy mode expected, or should the guide change? (Lam Ngoc Khuong)
2. Is a tap meant to do nothing on the phone terminal, or was focusing on tap dropped by accident
   (the gesture hook still supports it, `pwa/src/hooks/use-gestures.ts:5`, `:115`)? (Lam Ngoc Khuong)
