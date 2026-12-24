---
title: "Terminal stream"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Terminal stream

The terminal view shows one pane live in the browser and sends what the person types back to it.
Termote opens the terminal itself: on Unix it runs the backend's attach command on a PTY, on Windows
on a ConPTY, and streams the bytes over a WebSocket to xterm.js. There is no ttyd or proxy in
between. The stream opens with a single-use token, follows the size of the browser window, and
reconnects by itself after a network drop or a sleep, except when a newer stream pushed it out.
Which pane is streamed comes from [session-tabs](session-tabs.md); how each backend attaches is in
[mux-backends](mux-backends.md).

## Where it is reached

| Entry point                                              | Who                   | Note                                                                                                                                                  |
| -------------------------------------------------------- | --------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| Terminal view of a pane                                  | Full and view clients | The default view of every pane                                                                                                                        |
| `GET /api/mux/stream-token`                              | Signed-in clients     | Returns `{token}` (`server/mux.go#registerMuxRoutes`, `server/serve.go#handleTerminalToken`)                                                          |
| `GET /api/mux/stream?token=&pane=&cols=&rows=[&drive=1]` | Same, as a WebSocket  | The stream itself (`server/stream.go#handleStream`, `pwa/src/hooks/use-term-socket.ts#streamURL`)                                                     |
| Desktop app                                              | Desktop app users     | The page cannot open a WebSocket to its own scheme, so the app's Go side opens it and relays it (`pwa/src/utils/term-transport.ts#openTermTransport`) |
| Header: fullscreen button, Reconnect                     | Everyone              | See Behaviour                                                                                                                                         |

## Behaviour

### Opening a stream

- The PWA fetches a token, then opens the WebSocket with the pane id and the terminal's size
  (`pwa/src/hooks/use-term-socket.ts#connect`). A token lives 30 seconds and opens one stream only
  (`server/serve.go#newStreamTokenStore`).
- A full client keeps one token fetched ahead, so the next stream needs only the handshake. A
  view-only client never keeps one (`pwa/src/utils/spare-stream-token.ts#spareAllowed`). When the
  spare token is refused (expired, or the server restarted), the PWA tries once more at once with a
  new token (`pwa/src/hooks/use-term-socket.ts#connect`).
- The server refuses the handshake when it is not a WebSocket (400), when `Sec-Fetch-Site` says
  another site (403), when the Origin is not in the Host allowlist (403), when the token is missing,
  used or expired (401), when no pane is given (400), or when the pane is not in the snapshot (400)
  (`server/stream.go#handleStream`). A request that is not a GET gets 405
  (`server/stream.go#handleStream`). A view-only stream on a backend that cannot attach a client
  that changes nothing gets 501 `unsupported` (`server/stream.go#handleStream`), and on tmux a
  view-only stream for a window that is not its session's current one gets 403 `view_only`
  (`server/stream.go#handleStream`).
- The token route refuses a direct browser navigation (`Sec-Fetch-Dest: document`) with 403
  (`server/serve.go#allowNonNavigationOnly`, `#handleTerminalToken`).
- The server then starts the backend's attach command. On tmux it first makes the pane's window
  current, then runs `tmux attach -E -t <session>` (`server/mux_tmux.go#tmuxAttachArgv`,
  `#tmuxMux.Attach`). A view-only stream on tmux does not select the window: it runs
  `tmux attach -E -r -t <session>`, which is read-only and ignores the client's size
  (`server/mux_tmux.go#tmuxViewAttachArgv`, `server/stream.go#handleStream`). The command runs on a
  PTY on Unix (`server/pty_unix.go#ptyStream`) and on a ConPTY inside a Job Object on Windows, so
  the child dies with the server (`server/pty_windows.go#conptyStream`). When the attach fails, the
  client gets an `error` frame "failed to open terminal" and the socket closes
  (`server/stream.go#handleStream`).
- The server reads no input from a new stream until the terminal's first output, for at most 3
  seconds (`server/stream.go#streamInputHold`, `#runStream`).

### Typing and size

- Binary frames from the client are typed into the pane; text frames are JSON control messages of at
  most 64 KiB (`server/stream.go#maxStreamMessage`, `#runStream`).
- The PWA fits the terminal to its box and sends a `resize` when the box has stayed the same size
  for 100 ms (`pwa/src/components/terminal-view.tsx#RESIZE_SETTLE_MS`, `#TerminalView`). The server
  ignores a resize without a size and keeps each side between 1 and 500 cells
  (`server/stream.go#maxTermDim`, `#clampDim`, `#runStream`). A stream opened without a size starts
  at 80 x 24, and a size given in the query is clamped the same way
  (`server/stream.go#defaultTermCols`, `#defaultTermRows`, `#handleStream`, `#queryDim`).
- Where the backend fixes the pane's size (Herdr and herdr-core, and a Zellij view-only stream),
  client resizes are ignored, the server sends `size` frames, and the PWA scales its font to fit
  (`server/stream.go#sizeReporter`, `server/hc_stream.go#hcStream.Drive`, `#hcStream.Sizes`,
  `server/zellij_view.go#zellijViewStream.Resize`, `#zellijViewStream.Sizes`,
  `pwa/src/components/terminal-view.tsx#serverSizeRef`).
- With the setting **fit pane to device** and a backend that allows it (Herdr, herdr-core), a full
  client on the terminal view drives the pane's size; the stream can open already driving with
  `drive=1` (`pwa/src/App.tsx#App`, `server/stream.go#handleStream`, `#runStream`).
- Every paste is cleaned before it is typed: end-of-paste markers and control characters other than
  tab and line breaks are removed (`pwa/src/components/terminal-view.tsx#cleanPaste`,
  `docs/security-invariants/access.md#security-invariants-access`). Pasting itself is described in
  [paste](paste.md).

### Reconnecting

| Condition                                                 | Outcome                                                                                                                                                                                                                                                           |
| --------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| The socket closes for any other reason                    | Retried after 1 s, doubling to at most 30 s, with jitter (`pwa/src/hooks/use-term-socket.ts#BACKOFF_BASE_MS`, `#BACKOFF_MAX_MS`, `#backoffDelay`, `#connect`)                                                                                                     |
| No output within 15 s of creating the socket              | Dropped and retried, even if the socket opened: only output clears the timer (`pwa/src/hooks/use-term-socket.ts#STREAM_START_TIMEOUT_MS`, `#connect`)                                                                                                             |
| A spare token is refused before the socket opens          | Retried at once with a fresh token (`pwa/src/hooks/use-term-socket.ts#connect`)                                                                                                                                                                                   |
| The device is revoked or the password session signed out  | Closed with 1008 at open, or within one 15 s ping during the stream (`server/stream.go#streamHub.addFor`, `#streamHub.recheck`, `#runStream`)                                                                                                                     |
| The server shuts down                                     | Closed with 1001 (`server/stream.go#runStream`)                                                                                                                                                                                                                   |
| The server misses a pong for 30 s                         | The server closes the stream (`server/stream.go#streamPingEvery`, `#streamPongTimeout`)                                                                                                                                                                           |
| Closed with code 4001: a newer stream pushed this one out | No automatic retry; the view shows Reconnect, so two devices do not push each other out in turn (`server/stream.go#streamDrainWait`, `#closeEvicted`, `pwa/src/hooks/use-term-socket.ts#connect`)                                                                 |
| The program in the pane exited (`exit` frame)             | No retry until the next snapshot still lists the pane, then once per exit, or Reconnect is pressed; a page shown again or the network coming back does not reopen it (`server/stream.go#runStream`, `pwa/src/hooks/use-term-socket.ts#connect`, `#useTermSocket`) |
| The page is hidden for 30 s                               | The stream is torn down; it reopens when the page shows again (`pwa/src/hooks/use-term-socket.ts#HIDDEN_CLOSE_MS`, `#useTermSocket`)                                                                                                                              |
| The network comes back after going offline                | Reopens at once (`pwa/src/hooks/use-term-socket.ts#useTermSocket`)                                                                                                                                                                                                |

The Reconnect button and the header's connection indicator both call the same reconnect
(`pwa/src/components/terminal-view.tsx#TerminalView`, the handle at
`pwa/src/components/terminal-view.tsx#TerminalView`, `pwa/src/App.tsx#App`). The button's text
depends on why the stream is down: disconnected, lost, or pushed out by a newer window
(`pwa/src/components/terminal-view.tsx#FAILED_TEXT`).

### Stream limits

- The server holds 8 streams at once, 16 on Herdr outside Windows and on herdr-core
  (`server/stream.go#maxStreamMessage`, `#maxStreams`, `#maxHerdrStreams`, `#maxStreamsFor`). Past
  the limit, any new stream pushes out the oldest view-only stream with 4001; when there is none, a
  full stream pushes out the oldest stream and a view-only one is refused with "too many viewers"
  (`server/stream.go#streamHub.addFor`, `#handleStream`).
- A view-only device holds at most 2 streams; a third pushes out that device's own oldest
  (`server/stream.go#maxViewStreamsPerDevice`, `#streamHub.addFor`).
- At most 32 unused tokens exist server-wide and 4 per view-only device
  (`server/serve.go#maxStreamTokens`, `#maxViewStreamTokens`, `#newStreamTokenStore`). A full
  client's new token pushes out the oldest view-only token, then the oldest token, and is never
  refused; a view-only client whose store is full of tokens it may not push out, or a request with
  Basic credentials alone, gets 429 `busy` (`server/serve.go#tokenInfo`, `#errTokensBusy`,
  `#tokenStore.generateGrant`, `#tokenStore.put`).

### States

```mermaid
stateDiagram-v2
  [*] --> connecting
  connecting --> connected: socket open
  connecting --> error: token fetch failed or no output in 15 s
  connecting --> disconnected: socket closed before opening
  connected --> error: no output in 15 s
  connected --> disconnected: socket closed
  connected --> evicted: close code 4001
  connected --> exited: exit frame
  connected --> disconnected: hidden for 30 s
  disconnected --> connecting: backoff timer, page shown, network back
  error --> connecting: backoff timer
  exited --> connecting: pane still listed, or Reconnect pressed
  evicted --> connecting: Reconnect pressed
```

`exited` is worded as `disconnected`, with the stream stopped. The app shows a lost connection as
connecting for its first 4 seconds, see [connection and sync](connection-and-sync.md). States from
`pwa/src/hooks/use-term-socket.ts#connect`, `#useTermSocket`.

### Fullscreen

The header's fullscreen button puts the whole page in browser fullscreen and back. It is not shown
where the browser cannot go fullscreen, such as an iPhone or an iframe without permission
(`pwa/src/hooks/use-fullscreen.ts#useFullscreen`, `pwa/src/App.tsx#fullscreenToggle`).

### Right-click menu

This spec owns the right-click setting; [settings](settings.md) links here.

- **Disable right-click menu** (Settings → Terminal) is on by default
  (`pwa/src/hooks/use-settings.ts#disableContextMenu`,
  `pwa/src/i18n/messages/en/settings.ts#settings.contextMenu`, `#settings.contextMenuDesc`). When
  on, the browser's context menu is blocked over the terminal; when off, the terminal stops the
  wrapper's block and the browser's menu opens there (`pwa/src/App.tsx#App`,
  `pwa/src/components/terminal-view.tsx#state`, `#failed`,
  `pwa/src/utils/terminal-bridge.ts#contextMenuHandlers`, `#blockContextMenu`,
  `#unblockContextMenu`).
- Over the rest of the app the browser menu is always blocked, except in a text field, on a link or
  image, in a region marked to keep it, and over selected text
  (`pwa/src/utils/context-menu-guard.ts#NATIVE_MENU_SELECTOR`, `#keepsNativeMenu`,
  `pwa/src/main.tsx`).

### Copy

- **Copy on select** (off by default): with a mouse, the end of a drag in the terminal copies what
  it selected, once per selection, inside the mouse-up so Safari and Firefox allow the write
  (`pwa/src/hooks/use-settings.ts#Settings.copyOnSelect`, `#copyOnSelect`,
  `pwa/src/components/terminal-view.tsx#TerminalView`). When the program in the pane took the drag
  as mouse reports (tmux mouse on, vim `mouse=a`), nothing is selected and the app is told so;
  holding Shift (Option on Apple) makes xterm.js select anyway
  (`pwa/src/components/terminal-view.tsx#Props.onDragReported`, `#TerminalView`).
- Ctrl+Shift+C copies a selection by key; see [virtual-keyboard](virtual-keyboard.md).
- **Select text** (the key toolbar's text-select key, or the palette) opens a sheet with the pane's
  text as plain characters, for the device's own selection: a long press and its handles on a phone,
  a drag with a mouse (`pwa/src/components/keyboard-toolbar.tsx#TEXT_KEYS`, `#handleKey`,
  `pwa/src/components/select-text-sheet.tsx#SelectTextSheet`, `pwa/src/App.tsx#openSelectText`). A
  full client on a backend with `paneText` reads the pane's history from the server; a view-only
  device sees the screen only (`pwa/src/App.tsx#SelectTextSheet`).

### Renderer

**GPU renderer** (on by default, kept per device) draws the terminal with WebGL2 where it runs;
otherwise xterm.js's DOM renderer draws (`pwa/src/hooks/use-settings.ts#Settings.gpuRenderer`,
`#gpuRenderer`, `#DEVICE_ONLY_KEYS`, `pwa/src/components/terminal-view.tsx#Props.fontFamily`,
`#Props.gpuRenderer`, `#TerminalView`). The DOM renderer is kept when WebGL2 is missing or fails to
load, when the browser's WebGL draws on the CPU (SwiftShader, llvmpipe, Basic Render Driver), and
past 8 WebGL terminals on one page; a context lost is retried when the page shows again
(`pwa/src/utils/terminal-webgl.ts#MAX_WEBGL_TERMINALS`, `#SOFTWARE_RENDERER`, `#loadWebgl`).

## Permissions

| Role                        | May                                                                     | May not                                                                                                                                                                                                                                                                                                                                                                                             |
| --------------------------- | ----------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Full client (or no sign-in) | Stream any listed pane, type, resize, drive the size                    | Hold more streams than the server limit                                                                                                                                                                                                                                                                                                                                                             |
| View-only client            | Watch a pane where the backend can attach a client that changes nothing | Type, resize or drive: the server drops every frame it sends (`server/stream.go#runStream`) and xterm takes no input (`pwa/src/components/terminal-view.tsx#TerminalView`). On tmux, watch any window but its session's current one (`server/stream.go#handleStream`). On a backend that cannot attach such a client the stream is refused with 501 `unsupported` (`server/stream.go#handleStream`) |
| Another site's page         | Nothing                                                                 | Mint tokens or open the stream (`server/serve.go#handleTerminalToken`, `server/stream.go#handleStream`)                                                                                                                                                                                                                                                                                             |

## Validation and messages

| Rule                                                                                      | Where                                                        | Answer                                       |
| ----------------------------------------------------------------------------------------- | ------------------------------------------------------------ | -------------------------------------------- |
| Token missing, used or expired                                                            | `server/stream.go#handleStream`                              | 401 "invalid or expired stream token"        |
| Store full of tokens this client may not push out (view-only, or Basic credentials alone) | `server/serve.go#errTokensBusy`, `#tokenStore.generateGrant` | 429 `busy`                                   |
| View-only stream, backend cannot attach one                                               | `server/stream.go#handleStream`                              | 501 `unsupported`                            |
| View-only stream, tmux window not current                                                 | `server/stream.go#handleStream`                              | 403 `view_only`                              |
| Device revoked or session signed out                                                      | `server/stream.go#handleStream`, `#runStream`                | close 1008                                   |
| Pane missing / unknown                                                                    | `server/stream.go#handleStream`                              | 400                                          |
| Attach failed                                                                             | `server/stream.go#handleStream`                              | `error` frame, close 1011                    |
| Too many view-only streams                                                                | `server/stream.go#handleStream`                              | `error` frame "too many viewers", close 1013 |

## Data touched

No stored data. The server keeps tokens and open streams in memory only
(`server/serve.go#newStreamTokenStore`, `server/stream.go#streamHub`, `#hubEntry`).

## Known limits

- A stream pushed out (4001) never reconnects by itself, by design
  (`server/stream.go#streamDrainWait`, `#closeEvicted`).
- The token travels in the query string; the server does not log the URL
  (`server/stream.go#handleStream`).

## Open questions

1. The user doc says the server keeps "at most 16 streams with Herdr and 8 with tmux and Zellij"
   (`website/src/content/docs/usage/sessions.mdx#open-in-a-new-window`). The code also gives
   herdr-core 16 and gives Herdr on Windows 8 (`server/stream.go#maxStreamsFor`).
   `docs/security-invariants/access.md#security-invariants-access` says "8 on every other backend"
   and has the same gap. Should both say so? (Lam Ngoc Khuong)

Which backends can stream to a view-only client is listed in [mux-backends](mux-backends.md).
