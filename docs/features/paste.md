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

| Entry point                                                 | Who                       | Source                                                                                       |
| ----------------------------------------------------------- | ------------------------- | -------------------------------------------------------------------------------------------- |
| Paste key, Text · Scroll row of the key toolbar             | Full-access device        | Follows the paste source setting (`pwa/src/App.tsx:1830-1837`, `:3498`)                      |
| Long press on the terminal                                  | Full-access device, phone | Always the clipboard (`pwa/src/App.tsx:1681-1683`)                                           |
| ^⇧V combo of the toolbar                                    | Full-access device        | Always the clipboard (`pwa/src/App.tsx:1789-1794`)                                           |
| Browser paste (Ctrl+V, Cmd+V, context menu) in the terminal | Full-access device        | Taken before the terminal library sees it (`pwa/src/components/terminal-view.tsx:1037-1064`) |
| Settings → Keyboard → Paste button source                   | Any user, tmux/psmux only | `pwa/src/components/settings-modal.tsx:1922-1935`, `pwa/src/App.tsx:3800`                    |

## Behaviour

### Paste source

The **Paste button source** setting has two values: _System clipboard_ (default) and the
multiplexer buffer (`pwa/src/hooks/use-settings.ts:233-241`, `:356`). Any stored value other than
the buffer reads as the clipboard.

- The setting row shows only when the backend has tmux copy mode, which tmux and psmux report
  (`pwa/src/components/settings-modal.tsx:1922`, `pwa/src/App.tsx:588`, `:3800`,
  `server/mux_tmux.go:328`). The buffer option is labelled _tmux buffer_: the label is _Session
  buffer_ only when the backend is not `tmux`, but psmux also reports itself as `tmux` and only the
  tmux backend sets copy mode, so _Session buffer_ is never shown while the row is
  (`pwa/src/App.tsx:3563`, `:3801-3805`, `server/mux_tmux.go:312-321`, `:328`). The settings guide's
  wording is wrong on this point.
- The buffer source applies to the Paste key only, and only on a backend with copy mode; on any other
  backend the key reads the clipboard whatever is saved (`pwa/src/App.tsx:1831-1837`).
- Long press and ^⇧V always read the clipboard (`pwa/src/App.tsx:1681-1683`, `:1791-1794`).

### Pasting the tmux buffer

The Paste key with the buffer source sends Ctrl+B, then `]` 50 ms later: tmux's default key for
pasting its buffer (`pwa/src/utils/terminal-bridge.ts:336-341`). No clipboard is read and no toast
shows, whether or not the buffer holds anything.

### Pasting the clipboard

Each clipboard paste goes through one path (`pwa/src/App.tsx:1633-1647`,
`pwa/src/utils/terminal-bridge.ts:141-181`):

1. No terminal: nothing happens, silently.
2. In a browser without `navigator.clipboard.readText`, the result is _not supported_
   (`pwa/src/utils/terminal-bridge.ts:152-155`).
3. When the server takes uploads and this is not the desktop app, the clipboard's items are read
   first. An item with text wins; an image is used only when no item has text; the image is then
   uploaded and its path typed ([uploads.md](uploads.md), `pwa/src/utils/terminal-bridge.ts:116-139`,
   `pwa/src/App.tsx:1642-1644`). If reading items fails, the text is read instead.
4. Empty text: nothing is pasted and no toast shows (`pwa/src/utils/terminal-bridge.ts:162`,
   `pwa/src/App.tsx:268-271`).
5. Text is pasted into the pane. The result of the paste is not checked: if the stream is not
   connected the text is dropped and no toast shows (`pwa/src/utils/terminal-bridge.ts:163-164`,
   `pwa/src/components/terminal-view.tsx:788-799`).

The desktop app reads text through its own clipboard, since its web view refuses the page's, and
never pastes an image this way (`pwa/src/utils/copy-text.ts:11-14`,
`pwa/src/utils/terminal-bridge.ts:149-157`).

### How text reaches the pane

Every paste, from any entry point, has its control characters removed (tab and line breaks are
kept) and any bracketed-paste end marker taken out, so nothing in the text ends the paste early and
reaches the program as typed keys (`pwa/src/components/terminal-view.tsx:274-299`, `:788-800`).
On a Herdr, herdr-core or Zellij pane running an agent the text is wrapped in bracketed-paste
markers; otherwise the terminal library brackets it when the program asked for that
(`pwa/src/App.tsx:3380-3382`, `pwa/src/components/terminal-view.tsx:93-94`, `:791-798`). On either
path nothing is sent while the stream is not connected (`pwa/src/components/terminal-view.tsx:791-797`,
`pwa/src/hooks/use-term-socket.ts:387-392`).

### Browser paste event

A paste event in the terminal, on any device, with text pastes that text through the same cleaning
path; on a view-only device the event is still taken and the paste is then dropped. With no text,
an image is uploaded when the server takes uploads and the device is not view-only; otherwise the
event is left alone (`pwa/src/components/terminal-view.tsx:1042-1063`, `:789`,
`pwa/src/App.tsx:3423`).

### Errors and toasts

A clipboard paste that fails shows a danger toast chosen by the reason
(`pwa/src/App.tsx:267-289`, `:1640-1641`):

| Reason                       | When                                                                                                                    | Toast                                                           |
| ---------------------------- | ----------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------- |
| Permission refused           | The browser throws `NotAllowedError` (`pwa/src/utils/terminal-bridge.ts:170-172`)                                       | `shell.paste.denied`; from a long press `shell.paste.longPress` |
| Not a secure page            | `SecurityError`, or any other error on a page that is not a secure context (`pwa/src/utils/terminal-bridge.ts:173-175`) | `shell.paste.notSecure`                                         |
| Not supported                | No `readText`, or a `TypeError` (`pwa/src/utils/terminal-bridge.ts:153-155`, `:176-178`)                                | `shell.paste.unsupported`                                       |
| Anything else                | `pwa/src/utils/terminal-bridge.ts:179`                                                                                  | `shell.paste.failed`                                            |
| Empty clipboard, no terminal | -                                                                                                                       | None                                                            |

The toast uses the default duration and has no action (`pwa/src/App.tsx:1641`, `:396-410`).

## Permissions

| Role               | May                          | May not                                                                                                                                                 |
| ------------------ | ---------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Full-access device | Paste from every entry point | -                                                                                                                                                       |
| View-only device   | -                            | Paste: no toolbar, long press ignored, and the terminal drops it (`pwa/src/App.tsx:1681-1683`, `pwa/src/components/terminal-view.tsx:788-790`, `:1055`) |

## Validation and messages

Message identifiers: `shell.paste.denied`, `shell.paste.longPress`, `shell.paste.notSecure`,
`shell.paste.unsupported`, `shell.paste.failed` (`pwa/src/i18n/messages/en/shell.ts:397-403`).
Settings: `settings.paste`, `settings.paste.clipboard`, `settings.paste.clipboardDesc`,
`settings.paste.bufferDesc`, `shell.buffer.tmux`, `shell.buffer.session`.

## Data touched

The PWA setting `pasteSource`, saved in this browser (`pwa/src/hooks/use-settings.ts:273`). An image
pasted goes to the server's uploads ([uploads.md](uploads.md)). Clipboard contents are not stored.

## Known limits

- The buffer paste assumes tmux's default prefix Ctrl+B (`pwa/src/utils/terminal-bridge.ts:339`).
- A page over plain HTTP cannot read the clipboard; the toast shown is _not supported_, which points
  to the text input (`pwa/src/utils/terminal-bridge.ts:153-155`, `pwa/src/i18n/messages/en/shell.ts:401-402`).
  The permission toast instead says to check the browser settings, and the long-press one to use the
  Paste button (`pwa/src/i18n/messages/en/shell.ts:397-399`).
- A clipboard holding text and an image pastes the text, never the image
  (`pwa/src/utils/terminal-bridge.ts:116-128`).

## Open questions

1. Over plain HTTP (a LAN address) browsers leave `navigator.clipboard` undefined, so the check at
   `pwa/src/utils/terminal-bridge.ts:153` returns _not supported_ and the toast says
   "not supported" rather than the HTTPS message meant for that case. Should the secure-context
   check come first? (Lam Ngoc Khuong)
2. The gestures guide says long press is "not supported" on iOS Safari. The code does not detect
   iOS; the long-press toast shows only when the browser refuses permission. Is the guide's
   statement measured? (Lam Ngoc Khuong)
3. A tmux user whose prefix is not Ctrl+B gets `]` typed into the pane instead of a paste. Is that
   accepted? (Lam Ngoc Khuong)
