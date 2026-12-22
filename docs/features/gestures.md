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

| Entry point                           | Who                   | Note                                                                                                                                                                                                                                                                                              |
| ------------------------------------- | --------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| A layer over the terminal             | Phone (≤ 767 px wide) | Laid over the terminal only on a phone (`pwa/src/App.tsx#App`, `pwa/src/hooks/use-media-query.ts#useIsMobile`)                                                                                                                                                                                    |
| Help & gestures, welcome screen, tour | Phone (≤ 767 px wide) | Describe the gestures; the help's Gestures tab and the tour's gestures step are phone-only (`pwa/src/i18n/messages/en/help.ts#help.gestures.title`, `pwa/src/components/help-modal.tsx#firstTab`, `#activeTab`, `#tabs`, `pwa/src/App.tsx#HelpModal`, `pwa/src/utils/tour-steps.ts#MOBILE_STEPS`) |

The layer covers the terminal area only; the header, key toolbar and sheets sit outside it
(`pwa/src/App.tsx#App`). A desktop-width window has no layer, so it takes no gesture.

## Behaviour

Gesture recognition: a press counts as a long press after 500 ms; swipes and drags are recognised in
every direction; a second finger landing during a drag still pinches
(`pwa/src/hooks/use-gestures.ts#useGestures`).

| Gesture      | Full-access device sends        | View-only device       | Source                                                                       |
| ------------ | ------------------------------- | ---------------------- | ---------------------------------------------------------------------------- |
| Swipe left   | Ctrl+C                          | Nothing                | `pwa/src/App.tsx#gestureHandlers`                                            |
| Swipe right  | Tab                             | Nothing                | `pwa/src/App.tsx#gestureHandlers`                                            |
| Drag up/down | Scrolls the history (see below) | Scrolls the scrollback | `pwa/src/App.tsx#dragsHistory`, `#fixedSize`, `#gestureHandlers`             |
| Long press   | Pastes the system clipboard     | Nothing                | `pwa/src/App.tsx#gestureHandlers`                                            |
| Pinch in     | Font 2 px smaller, down to 6 px | Same                   | `pwa/src/App.tsx#gestureHandlers`, `pwa/src/hooks/use-font-size.ts#decrease` |
| Pinch out    | Font 2 px larger, up to 24 px   | Same                   | `pwa/src/App.tsx#gestureHandlers`, `pwa/src/hooks/use-font-size.ts#increase` |

A tap on the layer does nothing: no tap handler is given, so a tap does not focus the terminal or
open the keyboard; the keyboard key of the toolbar does that (`pwa/src/App.tsx#gestureHandlers`,
`pwa/src/hooks/use-gestures.ts#useGestures`).

### Dragging and scrolling

- A drag follows only the axis it started on, so a sideways swipe does not also scroll
  (`pwa/src/hooks/use-gestures.ts#useGestures`).
- When the backend has no tmux copy mode, or the device is view-only, a vertical drag moves the
  history with the finger, one row per row height dragged; dragging down shows older rows
  (`pwa/src/App.tsx#dragsHistory`, `pwa/src/utils/terminal-bridge.ts#dragTerminal`). The history
  moved is the backend's own when it scrolls the pane (Herdr), else xterm's scrollback
  (`pwa/src/utils/terminal-bridge.ts#dragTerminal`). A fast release keeps it gliding, slowing down,
  until it stops or the next touch (`pwa/src/hooks/use-gestures.ts#GLIDE_FRICTION`,
  `#GLIDE_MIN_VELOCITY`, `#GLIDE_START_VELOCITY`, `#useGestures`).
- With tmux copy mode on a full-access device, a swipe up sends Page Down and a swipe down sends
  Page Up, one per swipe (`pwa/src/App.tsx#gestureHandlers`, `#handleScroll`,
  `pwa/src/utils/terminal-bridge.ts#scrollTmux`).

### A pane larger than the screen

With a pane that keeps the backend's size (Herdr and herdr-core, which stream each pane at its own
size, or Zellij watched view-only; `pwa/src/App.tsx#paneStream`, `#fixedSize`), a pane wider than
the screen is dragged sideways, and a swipe left or right sends nothing, so a stray swipe does not
interrupt an agent with Ctrl+C (`pwa/src/App.tsx#fixedSize`, `#gestureHandlers`). A drag moves such
a pane first, to its edge, then scrolls the history (`pwa/src/App.tsx#gestureHandlers`,
`pwa/src/utils/terminal-bridge.ts#dragTerminal`).

### Long press paste

A long press always reads the system clipboard, whatever the paste button source setting says, and
uploads an image when the clipboard holds only an image and the server takes uploads
(`pwa/src/App.tsx#pasteClipboard`). When the browser refuses permission, its toast says long press
is not supported and points to the Paste key; other failures share the Paste key's messages. See
[paste.md](paste.md).

### Font size

The size is saved in this browser and every terminal of it follows, other tabs included
(`pwa/src/hooks/use-font-size.ts#listeners`). A pinch fires a step for each pinch event the
recogniser reports, so one pinch can change the size by several steps
(`pwa/src/hooks/use-gestures.ts#useGestures`). On a pane that keeps the backend's size and does not
fit the screen at 14 px, the chosen size counts zoom steps from the size that fits, each 2 px step
showing as 1 px; when it fits at 14 px, the chosen size applies, shrunk only as far as the grid
needs (`pwa/src/components/terminal-view.tsx#zoomFontSize`, `#layout`).

## Permissions

| Role               | May                           | May not                                                                                                                                               |
| ------------------ | ----------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| Full-access device | Every gesture                 | -                                                                                                                                                     |
| View-only device   | Drag to scroll, pinch to zoom | Swipe left/right, long press (`pwa/src/App.tsx#gestureHandlers`); the terminal also drops input (`pwa/src/components/terminal-view.tsx#TerminalView`) |
| Desktop width      | -                             | Any gesture: no layer (`pwa/src/App.tsx#App`)                                                                                                         |

## Validation and messages

| Case                                     | Message identifier                                               |
| ---------------------------------------- | ---------------------------------------------------------------- |
| Long press, clipboard permission refused | `shell.paste.longPress` (`pwa/src/App.tsx#getClipboardErrorMsg`) |
| Other clipboard failures                 | See [paste.md](paste.md)                                         |

## Data touched

The terminal font size, saved in this browser under `terminal-font-size`
(`pwa/src/hooks/use-font-size.ts#FONT_SIZE_KEY`, `#setStoredFontSize`). Nothing on the server beyond
the keys sent.

## Known limits

- The gestures and what they send are fixed in the code; there is no setting to change or turn them
  off (`pwa/src/App.tsx#gestureHandlers`).
- Text cannot be selected on the terminal itself on a phone, since a touch is a gesture; the Select
  text key is the way to copy (the layer: `pwa/src/App.tsx#App`; the key:
  `pwa/src/components/keyboard-toolbar.tsx#TEXT_KEYS`).

## Open questions

1. The user guide says that with tmux "the history is scrolled in tmux copy mode, one page per
   swipe". The code sends Page Up/Page Down without entering copy mode first
   (`pwa/src/utils/terminal-bridge.ts#scrollTmux`), so outside copy mode the keys reach the program
   in the pane. Is entering copy mode expected, or should the guide change? (Lam Ngoc Khuong)
2. Is a tap meant to do nothing on the phone terminal, or was focusing on tap dropped by accident
   (the gesture hook still supports it, `pwa/src/hooks/use-gestures.ts#GestureHandlers.onTap`,
   `#useGestures`)? (Lam Ngoc Khuong)
