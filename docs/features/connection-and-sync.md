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

| Entry point                                         | Who                        | Note                                                                                                                |
| --------------------------------------------------- | -------------------------- | ------------------------------------------------------------------------------------------------------------------- |
| Connection indicator in the header                  | Every signed-in user       | A coloured dot and a Wi-Fi icon; clickable while the link is down (`pwa/src/components/app-header.tsx:190`, `:380`) |
| Dot on the mobile session chip                      | Phone users                | The same colour, without the retry button (`pwa/src/components/session-switcher-chip.tsx:63`)                       |
| **Reconnect** button over the terminal              | Every user                 | Shown while the stream is down (`pwa/src/components/terminal-view.tsx:1217`, `:1240-1250`)                          |
| Settings, Sidebar & tabs, **Session poll interval** | Every user                 | A list of eight intervals (`pwa/src/components/settings-modal.tsx:1652-1673`); see [settings](settings.md)          |
| Session poll                                        | Nobody (timer)             | `GET /api/mux/snapshot` on the chosen interval (`pwa/src/hooks/use-local-sessions.ts:645-653`)                      |
| Terminal stream                                     | Nobody (opened by the app) | `/api/mux/stream`; see [terminal stream](terminal-stream.md)                                                        |

## Behaviour

### What the indicator shows

The indicator has five states: connecting, connected, disconnected, error, and "disconnected by a
newer window" (evicted) (`pwa/src/components/connection-indicator.tsx:6-13`). Connecting is a pulsing
warning-coloured dot, connected a green dot, and the three down states a red dot
(`connection-indicator.tsx:24-30`). On screens wider than a phone, a Wi-Fi icon sits next to the dot,
struck through only in the three down states (`connection-indicator.tsx:68-77`). The label and tooltip
use the message keys `shell.connection.*` (`connection-indicator.tsx:32-38`).

The indicator follows the terminal stream, with two exceptions (`pwa/src/App.tsx:1443-1452`):

- When the last session poll failed, the indicator shows disconnected whatever the stream says. A
  failing poll can mark the link down, never up.
- When a focus window shows a file maximized, so no stream is open on purpose
  (`pwa/src/App.tsx:1391`), the indicator shows connected as long as the poll works.

### Retry by hand

While the link is down, the indicator is a button; clicking it reconnects the terminal stream
(`connection-indicator.tsx:54-66`, `pwa/src/App.tsx:3083`). While connecting or connected, it is
disabled. The **Reconnect** button over the terminal does the same, and its text names why the stream
is down: "Disconnected", "Connection lost" (the error state) or "Disconnected by a newer window"
(`pwa/src/components/terminal-view.tsx:149-154`, `:1246-1248`). A manual retry resets the back-off
(`pwa/src/hooks/use-term-socket.ts:407-410`). Pressing Enter on the key toolbar while the stream is down
reconnects it instead of sending the key (`pwa/src/App.tsx:1738-1744`).

### How a dropped stream is noticed

- **The socket closes.** The app waits, then reconnects, with a delay that doubles from 1 second up
  to 30 seconds, each delay picked at random between half and all of its step
  (`use-term-socket.ts:79-86`, `:197-203`, `:289`). A successful open resets the count
  (`use-term-socket.ts:248-251`).
- **The token is refused.** A failed token fetch retries on the back-off in the error state; a spare
  token refused before the socket opened is retried at once with a fresh one, not on the back-off
  (`use-term-socket.ts:207-211`, `:275-282`).
- **The stream opens but shows nothing.** Every stream starts with a full redraw, so a stream with no
  output 15 seconds after it was created is closed and retried as an error
  (`use-term-socket.ts:74-78`, `:240-246`).
- **The server stops hearing the client.** The server pings each stream every 15 seconds and closes it
  when no pong comes within 30 seconds (`server/stream.go:29-30`).
- **The page was in the background.** A page hidden for 30 seconds closes its stream and shows
  disconnected (`use-term-socket.ts:72-73`, `:337-348`). When it is shown again, the stream reopens if
  the page was hidden that long or has no socket (`use-term-socket.ts:350-355`). The long-hidden case
  reopens even when the old socket looks open, because a phone freezes timers in the background
  (`use-term-socket.ts:319-323`).
- **The network went away and came back.** After the browser reported offline then online, the stream
  reopens unconditionally; an online event without a prior offline reopens only a missing socket
  (`use-term-socket.ts:357-369`). Neither reopens while the page is hidden.

### When the app does not reconnect on its own

- **Evicted.** The server holds at most 8 streams, 16 with Herdr outside Windows and with herdr-core
  (`server/stream.go:24-27`, `:163-175`). A new stream past the limit closes the oldest view-only
  stream, else, for a full client, the oldest stream; a view-only device keeps at most 2 streams of
  its own (`server/stream.go:130`, `:207-227`). The closed stream gets close code 4001
  (`server/stream.go:32-35`). The app then shows the evicted state and waits for the user, so two
  windows do not push each other out in turn (`use-term-socket.ts:69-71`, `:283-287`).
- **Too many viewers.** A view-only stream never pushes out a full one: with no view-only stream to close
  it is refused with "too many viewers" (close 1013). That is not code 4001, so the app retries it on the
  normal back-off (`server/stream.go:218-223`, `:454-456`; `use-term-socket.ts:283-289`).
- **The program exited.** A stream that ended with an exit frame shows disconnected and does not retry
  (`use-term-socket.ts:283-287`). It reconnects once if a later session poll still lists the pane
  (`use-term-socket.ts:43-46`, `:312-317`).

### Session poll

The app reads the session list when it starts and then every interval chosen in Settings
(`use-local-sessions.ts:645-653`). The choices are 3, 5, 10, 15, 30, 60, 120 and 300 seconds; any
other stored value counts as 5, the default (`pwa/src/hooks/use-settings.ts:183-187`, `:351`). The
setting's description shows the current interval (`settings-modal.tsx:1655-1657`).

- **A poll still waiting.** A timer tick skips while an earlier read is still in flight, so a stalled
  connection does not pile up requests (`use-local-sessions.ts:425-427`, `:649-651`).
- **Replies out of order.** Each read takes a number, and a reply older than the one already applied
  is dropped (`use-local-sessions.ts:428-432`, `:590-591`).
- **A pick made meanwhile.** A tab picked on this device after a read was sent is not undone by that
  read's reply (`use-local-sessions.ts:415-417`, `:526`).
- **The poll fails.** A read gives up after 10 seconds (`pwa/src/hooks/use-mux-api.ts:12`, `:374-381`).
  Any failure marks the server unreachable, which turns the indicator to disconnected
  (`use-local-sessions.ts:618-620`). The next successful read marks it reachable again
  (`use-local-sessions.ts:617`). On the very first load only, the app shows a placeholder `shell` tab
  so the screen is not empty (`use-local-sessions.ts:626-639`).
- **No tab at all.** When the server reports no tab and the device is not view-only, the app creates
  one shell tab and reads again; a view-only device waits (`use-local-sessions.ts:582-589`).

How other devices' changes show up depends on the backend: with tmux the device follows its session's
current window; with Herdr, Zellij and herdr-core (the `clientSideSelect` capability) it keeps its own pick
(`use-local-sessions.ts:460-462`, `:538-568`; `server/mux_herdr.go:167`, `server/mux_zellij.go:146`,
`server/mux_hc_ops.go:57`). See [session tabs](session-tabs.md) and [mux backends](mux-backends.md).

### Large replies lost on the way

Some networks pass small packets and drop large ones. The app suspects this when a snapshot read times
out but a health read still answers, or when a stream opened and then timed out without output
(`use-local-sessions.ts:621-625`, `use-term-socket.ts:240-245`). It then shows one warning toast per
page load, for 15 seconds, with a **How to fix** link to the Tailscale guide
(`pwa/src/App.tsx:1479-1499`, `pwa/src/utils/large-packet-loss.ts:11-12`).

### Version check after a reconnect

When the stream comes back after being down, and when the app is shown again (at most every
30 seconds), the app reads the server's health (`pwa/src/App.tsx:1454-1477`,
`pwa/src/utils/app-update.ts:31`, `:272-277`). Another API version reloads the page, once per API
version; another release only marks the page stale (`app-update.ts:224-270`). In the desktop app another
API version opens the app's own update page instead, and another release marks nothing stale
(`app-update.ts:246-265`). This check reads the server's own version; the check of GitHub for a newer
release is separate, see [self-update](self-update.md).

## Permissions

| Role                      | May                                                                            | May not                                                        |
| ------------------------- | ------------------------------------------------------------------------------ | -------------------------------------------------------------- |
| Full                      | See the indicator, retry, change the poll interval, push out the oldest stream | -                                                              |
| View-only (paired device) | See the indicator, retry, change its own poll interval                         | Push out a full client's stream; create a tab when none exists |
| Not signed in             | Nothing of this feature                                                        | -                                                              |

View-only limits: `server/stream.go:181-227`, `use-local-sessions.ts:582-583`.

## Validation and messages

| Case                  | Message key                                                                                                                                                                      |
| --------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Indicator states      | `shell.connection.*` (`pwa/src/i18n/messages/en/shell.ts:87-91`)                                                                                                                 |
| Reconnect button      | `shell.terminal.reconnect` with `shell.connection.disconnected`, `shell.terminal.lost` or `shell.connection.evicted` (`shell.ts:89-91`, `:390-391`; `terminal-view.tsx:150-154`) |
| Large replies lost    | `shell.packetLoss`, `shell.packetLoss.fix` (`shell.ts:423-425`)                                                                                                                  |
| Poll interval setting | `settings.poll`, `settings.pollDesc` (`pwa/src/i18n/messages/en/settings.ts:480-481`)                                                                                            |

## Data touched

No server data is written. The poll interval is one of the app's settings
(`pwa/src/hooks/use-settings.ts:264`); the tab picked on this device is stored per backend
(`use-local-sessions.ts:445-448`).

## Known limits

- The session list is pulled on a timer, never pushed: a change made elsewhere shows at the next poll,
  up to 5 minutes later at the longest setting.
- An evicted window, or one whose program exited, stays down until the user reconnects.

## Open questions

1. The user guide's Connection Indicator table says Connecting is a "Blue dot" and Error a "Red X"
   (`website/src/content/docs/usage/sessions.mdx:546-556`), while the code shows a pulsing
   warning-coloured dot for connecting and the same red dot for every down state
   (`connection-indicator.tsx:24-30`). Which is intended, and should the guide change? Lam Ngoc Khuong.
2. The poll interval and the 30-second hidden-page close are the same on every device. Is a shorter
   background close on phones (battery) wanted, or is 30 seconds a decision? Lam Ngoc Khuong.
