---
title: "Connection and sync"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Connection and sync

The PWA keeps two links to the Termote server: the terminal stream, a WebSocket that carries one
pane's screen, and the session poll, a request for the list of groups, tabs and panes repeated on a
timer. This feature is how the app tells the user whether those links work, how it notices that one
dropped, how it gets the link back, and how often the session list catches up with changes made on
other devices. It is for anyone who opens Termote on a phone or a laptop whose network comes and
goes.

## Where it is reached

| Entry point                                         | Who                        | Note                                                                                                                                   |
| --------------------------------------------------- | -------------------------- | -------------------------------------------------------------------------------------------------------------------------------------- |
| Connection indicator in the header                  | Every signed-in user       | A coloured dot and a Wi-Fi icon; clickable while the link is down (`pwa/src/components/app-header.tsx#MobileHeader`, `#DesktopHeader`) |
| Dot on the mobile session chip                      | Phone users                | The same colour, without the retry button (`pwa/src/components/session-switcher-chip.tsx#SessionSwitcherChip`)                         |
| **Reconnect** button over the terminal              | Every user                 | Shown while the stream is down (`pwa/src/components/terminal-view.tsx#failed`, `#TerminalView`)                                        |
| Settings, Sidebar & tabs, **Session poll interval** | Every user                 | A list of eight intervals (`pwa/src/components/settings-modal.tsx#SettingsModal`); see [settings](settings.md)                         |
| Session poll                                        | Nobody (timer)             | `GET /api/mux/snapshot` on the chosen interval (`pwa/src/hooks/use-local-sessions.ts#useLocalSessions`)                                |
| Terminal stream                                     | Nobody (opened by the app) | `/api/mux/stream`; see [terminal stream](terminal-stream.md)                                                                           |

## Behaviour

### What the indicator shows

The indicator has six states: connecting, connected, disconnected, error, "disconnected by a
newer window" (evicted), and exited, which reads as disconnected (`pwa/src/components/connection-indicator.tsx#ConnectionState`). Connecting
is a pulsing warning-coloured dot, connected a green dot, and the four down states a red dot
(`pwa/src/components/connection-indicator.tsx#STATUS_COLORS`). On screens wider than a phone, a
Wi-Fi icon sits next to the dot, struck through only in the four down states
(`pwa/src/components/connection-indicator.tsx#ConnectionIndicator`). The label and tooltip use the
message keys `shell.connection.*` (`pwa/src/components/connection-indicator.tsx#STATUS_TEXT`).

The indicator follows the terminal stream, with three exceptions (`pwa/src/App.tsx#connectionState`):

- When the last session poll failed, the indicator shows disconnected even while the stream is
  connected. A failing poll can mark the link down, never up, and never hides a stream already shown
  as down (an evicted or exited one shows as such).
- When a focus window shows a file maximized, so no stream is open on purpose
  (`pwa/src/App.tsx#streamOff`), the indicator shows connected as long as the poll works.
- A connection that was up and is lost shows connecting for the first 4 seconds, so a
  `termote restart` or `termote update` does not flash as disconnected. The time counts from the
  first loss until the connection is up again, not from each failed retry. The poll and each
  terminal's stream have their own time; another session or pane opened in a terminal does not take
  over the time of the one before it. A connection that was
  never up, an evicted stream and a program that exited are shown as down at once
  (`pwa/src/hooks/use-connection-grace.ts#CONNECTION_GRACE_MS`, `#useConnectionGrace`). The
  **Reconnect** button over the terminal waits the same way
  (`pwa/src/components/terminal-view.tsx#TerminalView`).

### Retry by hand

While the link is down, the indicator is a button; clicking it reconnects the terminal stream
(`pwa/src/components/connection-indicator.tsx#ConnectionIndicator`, `pwa/src/App.tsx#App`). While
connecting or connected, it is disabled. The **Reconnect** button over the terminal does the same,
and its text names why the stream is down: "Disconnected", "Connection lost" (the error state) or
"Disconnected by a newer window" (`pwa/src/components/terminal-view.tsx#FAILED_TEXT`,
`#TerminalView`). A manual retry resets the back-off (`pwa/src/hooks/use-term-socket.ts#reconnect`).
Pressing Enter on the key toolbar while the stream is down reconnects it instead of sending the key
(`pwa/src/App.tsx#handleKey`).

### How a dropped stream is noticed

- **The socket closes.** The app waits, then reconnects, with a delay that doubles from 1 second up
  to 30 seconds, each delay picked at random between half and all of its step
  (`pwa/src/hooks/use-term-socket.ts#BACKOFF_BASE_MS`, `#BACKOFF_MAX_MS`, `#backoffDelay`,
  `#scheduleRetry`, `#connect`). A successful open resets the count
  (`pwa/src/hooks/use-term-socket.ts#connect`).
- **The token is refused.** A failed token fetch retries on the back-off in the error state; a spare
  token refused before the socket opened is retried at once with a fresh one, not on the back-off
  (`pwa/src/hooks/use-term-socket.ts#connect`).
- **The stream opens but shows nothing.** Every stream starts with a full redraw, so a stream with
  no output 15 seconds after it was created is closed and retried as an error
  (`pwa/src/hooks/use-term-socket.ts#STREAM_START_TIMEOUT_MS`, `#connect`).
- **The server stops hearing the client.** The server pings each stream every 15 seconds and closes
  it when no pong comes within 30 seconds (`server/stream.go#streamPingEvery`,
  `#streamPongTimeout`).
- **The page was in the background.** A page hidden for 30 seconds closes its stream and shows
  disconnected (`pwa/src/hooks/use-term-socket.ts#HIDDEN_CLOSE_MS`, `#useTermSocket`). When it is
  shown again, the stream reopens if the page was hidden that long or has no socket
  (`pwa/src/hooks/use-term-socket.ts#useTermSocket`). The long-hidden case reopens even when the old
  socket looks open, because a phone freezes timers in the background
  (`pwa/src/hooks/use-term-socket.ts#useTermSocket`).
- **The network went away and came back.** After the browser reported offline then online, the
  stream reopens unconditionally; an online event without a prior offline reopens only a missing
  socket (`pwa/src/hooks/use-term-socket.ts#useTermSocket`). Neither reopens while the page is
  hidden.

### When the app does not reconnect on its own

- **Evicted.** The server holds at most 8 streams, 16 with Herdr outside Windows and with herdr-core
  (`server/stream.go#maxStreams`, `#maxHerdrStreams`, `#maxStreamsFor`). A new stream past the limit
  closes the oldest view-only stream, else, for a full client, the oldest stream; a view-only device
  keeps at most 2 streams of its own (`server/stream.go#maxViewStreamsPerDevice`,
  `#streamHub.addFor`). The closed stream gets close code 4001 (`server/stream.go#closeEvicted`).
  The app then shows the evicted state and waits for the user, so two windows do not push each other
  out in turn (`pwa/src/hooks/use-term-socket.ts#CLOSE_EVICTED`, `#connect`).
- **Too many viewers.** A view-only stream never pushes out a full one: with no view-only stream to
  close it is refused with "too many viewers" (close 1013). That is not code 4001, so the app
  retries it on the normal back-off (`server/stream.go#streamHub.addFor`, `#handleStream`;
  `pwa/src/hooks/use-term-socket.ts#connect`).
- **The program exited.** A stream that ended with an exit frame shows disconnected and does not
  retry (`pwa/src/hooks/use-term-socket.ts#connect`). It reconnects once if a later session poll
  still lists the pane (`pwa/src/hooks/use-term-socket.ts#Options.paneSeen`, `#useTermSocket`).

### Session poll

The app reads the session list when it starts and then every interval chosen in Settings
(`pwa/src/hooks/use-local-sessions.ts#useLocalSessions`). The choices are 3, 5, 10, 15, 30, 60, 120
and 300 seconds; any other stored value counts as 5, the default
(`pwa/src/hooks/use-settings.ts#resolvePollInterval`, `#pollInterval`). The setting's description
shows the current interval (`pwa/src/components/settings-modal.tsx#SettingsModal`).

- **A poll still waiting.** A timer tick skips while an earlier read is still in flight, so a
  stalled connection does not pile up requests (`pwa/src/hooks/use-local-sessions.ts#inFlightRef`,
  `#useLocalSessions`).
- **Replies out of order.** Each read takes a number, and a reply older than the one already applied
  is dropped (`pwa/src/hooks/use-local-sessions.ts#readSeqRef`, `#appliedSeqRef`,
  `#refreshSessions`).
- **A pick made meanwhile.** A tab picked on this device after a read was sent is not undone by that
  read's reply (`pwa/src/hooks/use-local-sessions.ts#selectionVersionRef`, `#applySnapshot`).
- **The poll fails.** A read gives up after 10 seconds
  (`pwa/src/hooks/use-mux-api.ts#REQUEST_TIMEOUT_MS`, `#fetchSnapshot`). Any failure marks the
  server unreachable, which turns the indicator to disconnected
  (`pwa/src/hooks/use-local-sessions.ts#refreshSessions`). The next successful read marks it
  reachable again (`pwa/src/hooks/use-local-sessions.ts#refreshSessions`); when the stream comes back
  after a drop, the app reads the list once more at once instead of waiting for the timer, if the last
  read failed or one is still waiting (`pwa/src/App.tsx#droppedRef`,
  `pwa/src/hooks/use-local-sessions.ts#refreshAfterOutage`). A read that fails after a later one
  succeeded changes nothing. On the very first load
  only, the app shows a placeholder `shell` tab so the screen is not empty
  (`pwa/src/hooks/use-local-sessions.ts#refreshSessions`).
- **No tab at all.** When the server reports no tab and the device is not view-only, the app creates
  one shell tab and reads again; a view-only device waits
  (`pwa/src/hooks/use-local-sessions.ts#refreshSessions`).

How other devices' changes show up depends on the backend: with tmux the device follows its
session's current window; with Herdr, Zellij and herdr-core (the `clientSideSelect` capability) it
keeps its own pick (`pwa/src/hooks/use-local-sessions.ts#applySnapshot`, `#picked`, `#paneId`,
`#next`; `server/mux_herdr.go#herdrMux.Caps`, `server/mux_zellij.go#zellijMux.Caps`,
`server/mux_hc_ops.go#hcMux.Caps`). See [session tabs](session-tabs.md) and [mux backends](mux-backends.md).

### Large replies lost on the way

Some networks pass small packets and drop large ones. The app suspects this when a snapshot read
times out but a health read still answers, or when a stream opened and then timed out without output
(`pwa/src/hooks/use-local-sessions.ts#refreshSessions`, `pwa/src/hooks/use-term-socket.ts#connect`).
It then shows one warning toast per page load, for 15 seconds, with a **How to fix** link to the
Tailscale guide (`pwa/src/App.tsx#packetHintShownRef`,
`pwa/src/utils/large-packet-loss.ts#LARGE_PACKET_HELP_URL`).

### Version check after a reconnect

When the stream comes back after being down, and when the app is shown again (at most every 30
seconds), the app reads the server's health (`pwa/src/App.tsx#droppedRef`,
`pwa/src/utils/app-update.ts#SHOW_CHECK_GAP_MS`, `#checkOnShow`). Another API version reloads the
page, once per API version; another release only marks the page stale
(`pwa/src/utils/app-update.ts#checkServerVersion`). In the desktop app another API version opens the
app's own update page instead, and another release marks nothing stale
(`pwa/src/utils/app-update.ts#checkServerVersion`). This check reads the server's own version; the
check of GitHub for a newer release is separate, see [self-update](self-update.md).

## Permissions

| Role                      | May                                                                            | May not                                                        |
| ------------------------- | ------------------------------------------------------------------------------ | -------------------------------------------------------------- |
| Full                      | See the indicator, retry, change the poll interval, push out the oldest stream | -                                                              |
| View-only (paired device) | See the indicator, retry, change its own poll interval                         | Push out a full client's stream; create a tab when none exists |
| Not signed in             | Nothing of this feature                                                        | -                                                              |

View-only limits: `server/stream.go#streamHub.add`, `#streamHub.addFor`,
`pwa/src/hooks/use-local-sessions.ts#refreshSessions`.

## Validation and messages

| Case                  | Message key                                                                                                                                                                                                                                                                                                                       |
| --------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Indicator states      | `shell.connection.*` (`pwa/src/i18n/messages/en/shell.ts#shell.connection.connected`)                                                                                                                                                                                                                                             |
| Reconnect button      | `shell.terminal.reconnect` with `shell.connection.disconnected`, `shell.terminal.lost` or `shell.connection.evicted` (`pwa/src/i18n/messages/en/shell.ts#shell.connection.disconnected`, `#shell.connection.error`, `#shell.connection.evicted`, `#shell.terminal.reconnect`; `pwa/src/components/terminal-view.tsx#FAILED_TEXT`) |
| Large replies lost    | `shell.packetLoss`, `shell.packetLoss.fix` (`pwa/src/i18n/messages/en/shell.ts#shell.packetLoss`, `#shell.packetLoss.fix`)                                                                                                                                                                                                        |
| Poll interval setting | `settings.poll`, `settings.pollDesc` (`pwa/src/i18n/messages/en/settings.ts#settings.poll`, `#settings.pollDesc`)                                                                                                                                                                                                                 |

## Data touched

No server data is written. The poll interval is one of the app's settings
(`pwa/src/hooks/use-settings.ts#Settings.pollInterval`); the tab picked on this device is stored per
backend (`pwa/src/hooks/use-local-sessions.ts#storeSelection`).

## Known limits

- The session list is pulled on a timer, never pushed: a change made elsewhere shows at the next poll,
  up to 5 minutes later at the longest setting.
- An evicted window, or one whose program exited, stays down until the user reconnects.

## Open questions

1. The user guide's Connection Indicator table says Connecting is a "Blue dot" and Error a "Red X"
   (`website/src/content/docs/usage/sessions.mdx#connection-indicator`), while the code shows a
   pulsing warning-coloured dot for connecting and the same red dot for every down state
   (`pwa/src/components/connection-indicator.tsx#STATUS_COLORS`). Which is intended, and should the
   guide change? Lam Ngoc Khuong.
2. The poll interval and the 30-second hidden-page close are the same on every device. Is a shorter
   background close on phones (battery) wanted, or is 30 seconds a decision? Lam Ngoc Khuong.
