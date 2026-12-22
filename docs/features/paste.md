---
title: "Paste into the terminal"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Paste into the terminal

Paste puts text into the current pane as if it had been typed, from the device's clipboard or, with
tmux, from the multiplexer's own paste buffer. On a phone it is a key and a long press; on a desktop
it is also the browser's own paste. When the clipboard holds only an image and the server takes
uploads, the image is uploaded and its path typed instead. When the browser refuses to read the
clipboard, a toast says why.

Related: [virtual-keyboard.md](virtual-keyboard.md), [gestures.md](gestures.md),
[uploads.md](uploads.md), [terminal-stream.md](terminal-stream.md), [mux-backends.md](mux-backends.md),
[desktop-app.md](desktop-app.md), [settings.md](settings.md).

## Where it is reached

| Entry point                                                 | Who                       | Source                                                                                          |
| ----------------------------------------------------------- | ------------------------- | ----------------------------------------------------------------------------------------------- |
| Paste key, Text · Scroll row of the key toolbar             | Full-access device        | Follows the paste source setting (`pwa/src/App.tsx#handlePaste`, `#KeyboardToolbar`)            |
| Long press on the terminal                                  | Full-access device, phone | Always the clipboard (`pwa/src/App.tsx#gestureHandlers`)                                        |
| ^⇧V combo of the toolbar                                    | Full-access device        | Always the clipboard (`pwa/src/App.tsx#handleCtrlShiftKey`)                                     |
| Browser paste (Ctrl+V, Cmd+V, context menu) in the terminal | Full-access device        | Taken before the terminal library sees it (`pwa/src/components/terminal-view.tsx#TerminalView`) |
| Settings → Keyboard → Paste button source                   | Any user, tmux/psmux only | `pwa/src/components/settings-modal.tsx#SettingsModal`, `pwa/src/App.tsx#SettingsModal`          |

## Behaviour

### Paste source

The **Paste button source** setting has two values: _System clipboard_ (default) and the multiplexer
buffer (`pwa/src/hooks/use-settings.ts#PasteSource`, `#resolveChatSendKey`, `#resolvePasteSource`,
`#pasteSource`). Any stored value other than the buffer reads as the clipboard.

- The setting row shows only when the backend has tmux copy mode, which tmux and psmux report
  (`pwa/src/components/settings-modal.tsx#SettingsModal`, `pwa/src/App.tsx#copyModeSupported`,
  `#SettingsModal`, `server/mux_tmux.go#tmuxMux.Caps`). The buffer option is labelled _tmux buffer_:
  the label is _Session buffer_ only when the backend is not `tmux`, but psmux also reports itself
  as `tmux` and only the tmux backend sets copy mode, so _Session buffer_ is never shown while the
  row is (`pwa/src/App.tsx#OverviewScreen`, `#SettingsModal`, `server/mux_tmux.go#tmuxMux`,
  `#tmuxMux.Name`, `#tmuxMux.Caps`). The settings guide's wording is wrong on this point.
- The buffer source applies to the Paste key only, and only on a backend with copy mode; on any
  other backend the key reads the clipboard whatever is saved (`pwa/src/App.tsx#handlePaste`).
- Long press and ^⇧V always read the clipboard (`pwa/src/App.tsx#gestureHandlers`,
  `#handleCtrlShiftKey`).

### Pasting the tmux buffer

The Paste key with the buffer source sends Ctrl+B, then `]` 50 ms later: tmux's default key for
pasting its buffer (`pwa/src/utils/terminal-bridge.ts#pasteTmuxBuffer`). No clipboard is read and no
toast shows, whether or not the buffer holds anything.

### Pasting the clipboard

Each clipboard paste goes through one path (`pwa/src/App.tsx#pasteClipboard`,
`pwa/src/utils/terminal-bridge.ts#pasteToTerminal`):

1. No terminal: nothing happens, silently.
2. In a browser without `navigator.clipboard.readText`, the result is _not supported_
   (`pwa/src/utils/terminal-bridge.ts#pasteToTerminal`).
3. When the server takes uploads and this is not the desktop app, the clipboard's items are read
   first. An item with text wins; an image is used only when no item has text; the image is then
   uploaded and its path typed ([uploads.md](uploads.md),
   `pwa/src/utils/terminal-bridge.ts#readClipboardItems`, `pwa/src/App.tsx#pasteClipboard`). If
   reading items fails, the text is read instead.
4. Empty text: nothing is pasted and no toast shows
   (`pwa/src/utils/terminal-bridge.ts#pasteToTerminal`, `pwa/src/App.tsx#shouldShowPasteError`).
5. Text is pasted into the pane. The result of the paste is not checked: if the stream is not
   connected the text is dropped and no toast shows
   (`pwa/src/utils/terminal-bridge.ts#pasteToTerminal`,
   `pwa/src/components/terminal-view.tsx#TerminalView`).

The desktop app reads text through its own clipboard, since its web view refuses the page's, and
never pastes an image this way (`pwa/src/utils/copy-text.ts#readClipboard`,
`pwa/src/utils/terminal-bridge.ts#pasteToTerminal`).

### How text reaches the pane

Every paste, from any entry point, has its control characters removed (tab and line breaks are kept)
and any bracketed-paste end marker taken out, so nothing in the text ends the paste early and
reaches the program as typed keys (`pwa/src/components/terminal-view.tsx#PASTE_END`,
`#TerminalView`). On a Herdr, herdr-core or Zellij pane running an agent the text is wrapped in
bracketed-paste markers; otherwise the terminal library brackets it when the program asked for that
(`pwa/src/App.tsx#App`, `pwa/src/components/terminal-view.tsx#Props.bracketedPaste`,
`#TerminalView`). On either path nothing is sent while the stream is not connected
(`pwa/src/components/terminal-view.tsx#TerminalView`, `pwa/src/hooks/use-term-socket.ts#send`).

### Browser paste event

A paste event in the terminal, on any device, with text pastes that text through the same cleaning
path; on a view-only device the event is still taken and the paste is then dropped. With no text, an
image is uploaded when the server takes uploads and the device is not view-only; otherwise the event
is left alone (`pwa/src/components/terminal-view.tsx#TerminalView`, `pwa/src/App.tsx#App`).

### Errors and toasts

A clipboard paste that fails shows a danger toast chosen by the reason
(`pwa/src/App.tsx#shouldShowPasteError`, `#getClipboardErrorMsg`, `#pasteClipboard`):

| Reason                       | When                                                                                                                            | Toast                                                           |
| ---------------------------- | ------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------- |
| Permission refused           | The browser throws `NotAllowedError` (`pwa/src/utils/terminal-bridge.ts#pasteToTerminal`)                                       | `shell.paste.denied`; from a long press `shell.paste.longPress` |
| Not a secure page            | `SecurityError`, or any other error on a page that is not a secure context (`pwa/src/utils/terminal-bridge.ts#pasteToTerminal`) | `shell.paste.notSecure`                                         |
| Not supported                | No `readText`, or a `TypeError` (`pwa/src/utils/terminal-bridge.ts#pasteToTerminal`)                                            | `shell.paste.unsupported`                                       |
| Anything else                | `pwa/src/utils/terminal-bridge.ts#pasteToTerminal`                                                                              | `shell.paste.failed`                                            |
| Empty clipboard, no terminal | -                                                                                                                               | None                                                            |

The toast uses the default duration and has no action (`pwa/src/App.tsx#pasteClipboard`,
`#toastIdRef`, `#showToast`).

## Permissions

| Role               | May                          | May not                                                                                                                                                   |
| ------------------ | ---------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Full-access device | Paste from every entry point | -                                                                                                                                                         |
| View-only device   | -                            | Paste: no toolbar, long press ignored, and the terminal drops it (`pwa/src/App.tsx#gestureHandlers`, `pwa/src/components/terminal-view.tsx#TerminalView`) |

## Validation and messages

Message identifiers: `shell.paste.denied`, `shell.paste.longPress`, `shell.paste.notSecure`,
`shell.paste.unsupported`, `shell.paste.failed`
(`pwa/src/i18n/messages/en/shell.ts#shell.paste.denied`). Settings: `settings.paste`,
`settings.paste.clipboard`, `settings.paste.clipboardDesc`, `settings.paste.bufferDesc`,
`shell.buffer.tmux`, `shell.buffer.session`.

## Data touched

The PWA setting `pasteSource`, saved in this browser
(`pwa/src/hooks/use-settings.ts#Settings.pasteSource`). An image pasted goes to the server's uploads
([uploads.md](uploads.md)). Clipboard contents are not stored.

## Known limits

- The buffer paste assumes tmux's default prefix Ctrl+B
  (`pwa/src/utils/terminal-bridge.ts#pasteTmuxBuffer`).
- A page over plain HTTP cannot read the clipboard; the toast shown is _not supported_, which points
  to the text input (`pwa/src/utils/terminal-bridge.ts#pasteToTerminal`,
  `pwa/src/i18n/messages/en/shell.ts#shell.paste.unsupported`). The permission toast instead says to
  check the browser settings, and the long-press one to use the Paste button
  (`pwa/src/i18n/messages/en/shell.ts#shell.paste.denied`).
- A clipboard holding text and an image pastes the text, never the image
  (`pwa/src/utils/terminal-bridge.ts#readClipboardItems`).

## Open questions

1. Over plain HTTP (a LAN address) browsers leave `navigator.clipboard` undefined, so the check at
   `pwa/src/utils/terminal-bridge.ts#pasteToTerminal` returns _not supported_ and the toast says
   "not supported" rather than the HTTPS message meant for that case. Should the secure-context
   check come first? (Lam Ngoc Khuong)
2. The gestures guide says long press is "not supported" on iOS Safari. The code does not detect
   iOS; the long-press toast shows only when the browser refuses permission. Is the guide's
   statement measured? (Lam Ngoc Khuong)
3. A tmux user whose prefix is not Ctrl+B gets `]` typed into the pane instead of a paste. Is that
   accepted? (Lam Ngoc Khuong)
