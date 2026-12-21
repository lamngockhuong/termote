---
title: "Notifications and alerts"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-16
updated: 2026-12-19
---

# Notifications and alerts

Termote tells the user when an agent needs them: its dialog waits for an answer (`blocked`) or it
finished a turn (`done`). Five channels carry this: a system notification (Web Push from the server,
or one shown by an open page), an in-app banner while the page is on screen, a count on the installed
app's icon, a `●` mark in the page title, and an outside destination the server posts to (the alert
webhook: ntfy, Slack, Discord, Telegram or JSON). Web Push carries ids only; only the webhook carries
names, and the settings warn about that.

Related: [settings.md](settings.md), [orchestrator-jobs.md](orchestrator-jobs.md),
[machines.md](machines.md), [device-pairing.md](device-pairing.md),
[authentication.md](authentication.md), [desktop-app.md](desktop-app.md).

## Where it is reached

| Entry point                                                                                                                 | Who                                                                                                                                                                                    | Source                                                                                                |
| --------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------- |
| Settings → Notifications → Notify when an agent needs me                                                                    | Full-access client; the row is not drawn where notifications are unsupported (demo, desktop app, no Notification or service worker), except on iPhone/iPad outside the Home Screen app | `pwa/src/components/settings-modal.tsx:787`, `:1985-1993`, `pwa/src/utils/notify-permission.ts:17-29` |
| Settings → Notifications → Alert in the app, When a turn finishes, Tab in the page title                                    | Any client                                                                                                                                                                             | `pwa/src/components/settings-modal.tsx:1994-2042`                                                     |
| Settings → Notifications → Stuck after N minutes (a hint, never a notification; see [agent-overview.md](agent-overview.md)) | Any client                                                                                                                                                                             | `pwa/src/components/settings-modal.tsx:2043-2049`                                                     |
| Settings → Notifications → Count on the app icon                                                                            | Any client, where supported                                                                                                                                                            | Shown only when `badgeSupported()` (`pwa/src/components/settings-modal.tsx:2021-2032`)                |
| Settings → Notifications → Also send to                                                                                     | Full-access client, `caps.alertWebhook`, or always while a machine is open (the rows read this server's route)                                                                         | `pwa/src/components/settings-modal.tsx:2020`, `pwa/src/App.tsx:3812-3815`                             |
| `GET /api/mux/push/key`, `POST`/`DELETE /api/mux/push/subscribe`                                                            | The PWA                                                                                                                                                                                | `server/push_routes.go:17-82`                                                                         |
| `GET`/`PUT`/`DELETE /api/mux/alerts/webhook`, `POST .../test`                                                               | The PWA                                                                                                                                                                                | `server/alert_webhook_routes.go:22-109`                                                               |

## Behaviour

### Which status changes alert

The server's push watcher reads the panes every 5 s (`server/push_watch.go:21`, `:321-337`) and
raises `blocked` when an agent becomes blocked, and `done` when a `working` agent becomes `done` or
`idle`; a first sighting raises nothing (`server/push_watch.go:238-249`). A pane listed without an
agent is forgotten; an agent with no status keeps the last known one (`server/push_watch.go:255-264`).
A `done` event carries how long the agent worked: the `since` of the new status minus the `since` of
the `working` one, unknown when the working status was first seen already running
(`server/push_watch.go:87-99`). The watcher reads nothing while no event has anywhere to go (no live
subscription, no desktop-app reader, no webhook alert on) and forgets the statuses then
(`server/push_watch.go:179-181`, `:339-343`). Machines' snapshots raise events the same way, keyed
under the machine id (`server/push_watch.go:367-394`). The open page applies the same rule to each
poll (`pwa/src/hooks/use-agent-notifications.ts:63-66`).

### When a turn finishes

The mode is `off`, `long` or `always`; `long` lets through a turn of at least 60 s or of unknown length
(`server/push_watch.go:67-80`, `pwa/src/utils/agent-notify.ts:34-47`). It filters `done` only;
`blocked` always alerts. The page applies the device's setting (`pwa/src/hooks/use-agent-notifications.ts:80-81`)
and the server applies the mode saved with each subscription (`server/push_watch.go:471-475`).

### Web Push

1. Turning **Notify when an agent needs me** on asks the browser for permission; when granted and the
   server has push, the subscribe starts in the same click, with nothing awaited in between
   (`pwa/src/components/settings-modal.tsx:798-811`). The switch is disabled while the browser
   denied it, on an iPhone/iPad outside the Home Screen app, or while the service worker lacks the
   current push handler (`pwa/src/components/settings-modal.tsx:787-797`, `:821-824`).
2. The page subscribes only while the active worker answers version 8
   (`pwa/src/utils/notify-permission.ts:14`, `:76`, `pwa/src/hooks/use-push-subscription.ts:168-170`),
   and repeats the subscribe on load, every 10 minutes while shown and when shown again
   (`pwa/src/hooks/use-push-subscription.ts:16`, `:132-153`). A changed mode is sent again 30 s later
   until the server confirms it (`pwa/src/hooks/use-push-subscription.ts:19`, `:82-92`).
3. The server stores the subscription bound to the credential and to the paired device or password
   session that made it (`server/push_routes.go:61-72`, `server/push_store.go:331-355`). A POST
   without `doneMode` keeps the saved one; a new one without it means `always`
   (`server/push_store.go:70-73`, `:346-351`).
4. Each event is sent to every live subscription that wants it, 4 at a time, 5 s each
   (`server/push_watch.go:22-27`, `:445-497`). The payload is the event's ids and kind only
   (`server/push_watch.go:35-57`); a schedule's event (`schedule_missed`, `schedule_skipped`,
   `schedule_proposed`) carries its kind alone, and the notification opens the Plan; the `Topic` is an HMAC of pane and kind, `Urgency` is `high` and the
   push service keeps an undelivered message 1 hour (`server/webpush.go:38-40`, `:232-236`,
   `server/push_watch.go:455`).
5. The service worker reads the names from `snapshot?peek=1` within 3 s
   (`pwa/public/notify-sw.js:170`, `:212`). When a window of the app is visible and focused it asks
   that window to show the banner instead and waits at most 1 s for its answer
   (`pwa/public/notify-sw.js:345`, `:570`); on Apple's push service it always shows the notification
   (`pwa/public/notify-sw.js:386`).
6. While the server confirms the subscription, the page itself shows no system notification, so
   nothing shows twice (`pwa/src/utils/agent-notify.ts:144`).
7. Log out removes this device's subscription before ending the session (`pwa/src/App.tsx:611-614`).
8. Every push request checks the endpoint again before sending, dials public addresses only after the
   DNS answer, uses no proxy, follows no redirect and needs TLS 1.2 or later
   (`server/webpush.go:197-209`, `:296-352`).

| Push service answer | Effect                                                                                                                                          |
| ------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| 2xx                 | Nothing more                                                                                                                                    |
| 404, 410            | The subscription is dropped (`server/push_watch.go:508-511`)                                                                                    |
| 401, 403            | Logged and kept; all rejected logs "check the server clock" (`server/push_watch.go:512-514`, `:522-524`)                                        |
| 429                 | The host is backed off for `Retry-After`, else 1 minute (`server/push_watch.go:515-517`)                                                        |
| Timeout             | Backed off 1 minute (`server/push_watch.go:502-505`); any back-off is capped at 1 hour (`server/webpush.go:52`, `server/push_watch.go:541-545`) |

### Without Web Push: the page's own alerts

Each event of a poll is routed (`pwa/src/utils/agent-notify.ts:140-150`): with push active, none; on a
visible and focused page, the banner (never for the pane on screen, and only with **Alert in the app**
on); otherwise a system notification when the setting is on and permission is granted. A banner that
cannot show falls back to a notification (`pwa/src/hooks/use-agent-notifications.ts:82-104`). Names in
a notification are cleaned and capped at 64 characters, and a workspace hidden on this browser is left
unnamed (`pwa/src/utils/agent-notify.ts:182-200`; names capped by `cleanName`, `:152-158`; `pwa/src/hooks/use-agent-notifications.ts:85-91`).
A click opens the pane through its deep link; a link kept by the worker is taken once, at most 60 s
old (`pwa/src/hooks/use-agent-notifications.ts:125-185`, `:254-277`).

### App badge and page title

The badge is the number of panes whose agent is `blocked` or `done` (a tab without listed panes
counts by its own status), set after every poll and when the page shows again, 0 when the setting is
off (`pwa/src/utils/app-badge.ts:15-29`, `pwa/src/hooks/use-app-badge.ts:14-35`). The desktop app
gets the count through its own route instead of the Badging API (`pwa/src/utils/app-badge.ts:50-66`).
The page title starts with `●` while that count is above 0 and **Tab in the page title** is on, and
names the open tab, or the task an agent named in its pane title (`pwa/src/utils/page-title.ts:6`,
`:20-31`, `pwa/src/App.tsx:2252-2279`). Off, the title is `Termote`, with another machine's label
before it when one is open.

### Alert webhook

1. **Choosing.** The PWA offers Off, ntfy, Slack, Discord, Telegram and JSON; choosing one always shows
   the plain-text warning (`pwa/src/components/alert-webhook-section.tsx:20-27`, `:150-162`). Telegram
   asks for a bot token and a chat id, the others for a URL
   (`pwa/src/components/alert-webhook-section.tsx:163-195`). Off with a saved destination asks first,
   then removes it (`pwa/src/components/alert-webhook-section.tsx:83-88`, `:274-288`).
2. **Saving.** An empty URL or token keeps the saved one while the kind stays
   (`server/alert_webhook.go:384-386`). The owner and the password binding change only when the
   destination itself changes (`server/alert_webhook.go:457-462`). The links in messages start with
   the saving page's origin; a loopback origin never replaces another, and the desktop app's
   (`termote.desktop`, which opens on no device) is never kept: saved from the app with no other
   base, messages carry no link (`linkBaseDesktop` in `server/alert_webhook.go`).
3. **Secret never returned.** A client sees `configured`, the kind, `host/…` (Telegram `…`), the chat
   id, the switches and the last result (`server/alert_webhook.go:134-149`, `:214-225`, `:340-361`).
4. **Alerts.** A new destination sends Needs you, Long turns, all five job alerts and a schedule's
   missed run (`server/alert_webhook.go:73`); each switch saves at once
   (`pwa/src/components/alert-webhook-section.tsx:117-125`). `settings`, `worktree-setup`,
   `schedule_skipped` and `schedule_proposed` events never go out (`server/alert_webhook.go:81-99`). A
   missed run names the schedule by its title, never its prompt, and links to the Plan
   ([job-automation.md](job-automation.md)). A machine that sends to its own destination is not
   sent again from here (`server/push_watch.go:367-394`).
5. **Message.** `machine · workspace › tab › pane: what`, the pane slot falling back to the agent's
   name, plus "(+N more alerts)" (`server/alert_webhook_text.go:115-175`). Names lose control and
   invisible runes and are capped at 64 bytes, a job title at 120 runes
   (`server/alert_webhook_text.go:13-14`, `:54-66`). Slack and Discord names are escaped, Discord's
   mentions are off, and Telegram has no parse mode (`server/alert_webhook_post.go:49-87`, `:123-152`).
6. **Queue.** One alert is sent at a time and one waits; a newer one folds into it, the more urgent
   staying (`blocked` > job > `done`) (`server/alert_webhook_send.go:85-102`,
   `server/alert_webhook_text.go:70-78`). A network error, 429 or 5xx is retried after 5 s, 30 s and
   2 min (`Retry-After` capped at 2 min) unless a newer alert waits; a changed or removed destination
   stops the retries, and so does the end of the device that set the destination
   (`server/alert_webhook_send.go:11-14`, `:141-170`). Events saved with an empty `done` are stored as
   `off` (`server/alert_webhook.go:428-431`).
7. **Test.** **Send a test** posts the test line now, outside the queue; two tests at once share one
   send (`server/alert_webhook_send.go:242-270`).

| Destination | Accepted input                                                                                       | Dials                           | Source                                                                     |
| ----------- | ---------------------------------------------------------------------------------------------------- | ------------------------------- | -------------------------------------------------------------------------- |
| Slack       | `https://hooks.slack.com/services/…`, port 443                                                       | Public addresses only           | `server/alert_webhook.go:165-168`                                          |
| Discord     | `https://` `discord.com`, `discordapp.com`, `ptb.`/`canary.discord.com`, `/api/webhooks/…`, port 443 | Public addresses only           | `server/alert_webhook.go:49`, `:169-172`                                   |
| Telegram    | Token `\d{3,20}:[A-Za-z0-9_-]{20,100}`, chat id numeric or `@name`                                   | `https://api.telegram.org` only | `server/alert_webhook.go:47-48`, `server/alert_webhook_post.go:28`, `:146` |
| ntfy, JSON  | Any absolute `http`/`https` URL                                                                      | Any address, LAN included       | `server/alert_webhook.go:173-176`, `server/alert_webhook_post.go:204-212`  |

Every URL is at most 2048 bytes, without user info, its fragment dropped (`server/alert_webhook.go:154-162`).
Every request: no proxy, no redirect followed, TLS 1.2 or later, 10 s, at most 4 KiB of the answer
read and dropped (`server/alert_webhook_post.go:17-22`, `:184-199`, `:241`).

## States

| Subscription state (this device) | Meaning                                                                                                                                                                                      |
| -------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Off                              | Setting off, no `caps.push`, view-only, or no Push API in the browser (`pwa/src/App.tsx:589-594`, `pwa/src/hooks/use-push-subscription.ts:70`); permission is handled by the Settings switch |
| Active (`pushActive`)            | The last subscribe was confirmed; the page stays quiet (`pwa/src/hooks/use-push-subscription.ts:30-35`)                                                                                      |
| Ended                            | Its session or device ended: never sent to (`server/push_store.go:408-435`), removed (`:374-394`)                                                                                            |

## Permissions

| Role                     | May                                                | May not                                                                                                                                       |
| ------------------------ | -------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------- |
| Full-access client       | Subscribe, set and test the webhook, every setting | -                                                                                                                                             |
| Another site's page      | -                                                  | Read the webhook (403, `server/alert_webhook_routes.go:26-30`)                                                                                |
| View-only device         | Banner, badge, page title                          | Subscribe (403 `view_only`, `server/push_routes.go:35`); see or change the webhook (`server/alert_webhook_routes.go:31`, `server/mux.go:588`) |
| Another Termote (bridge) | -                                                  | `/api/mux/push*`, `/api/mux/alerts*` (`server/bridge_socket.go:117`)                                                                          |

## Validation and messages

| Code                     | Status | When                                                                                              |
| ------------------------ | ------ | ------------------------------------------------------------------------------------------------- |
| `push_unavailable`       | 503    | No push store (`server/push_routes.go:9`)                                                         |
| `invalid_done_mode`      | 400    | `doneMode` not exactly `off`, `long` or `always` (`server/push_routes.go:11`, `:52-55`)           |
| `invalid_endpoint`       | 400    | Not https on 443 at FCM, Mozilla, Apple or WNS by name (`server/push_store.go:44-45`, `:269-302`) |
| `invalid_keys`           | 400    | Not a P-256 key and a 16-byte secret (`server/push_store.go:52`, `:306-316`)                      |
| `signed_out`             | 401    | The session or device ended meanwhile (`server/push_store.go:53`, `:340-342`)                     |
| `alerts_unavailable`     | 503    | No push dir (`server/alert_webhook.go:53`)                                                        |
| `invalid_webhook`        | 400    | Kind, URL, token, chat id or done mode refused (`server/alert_webhook.go:54`)                     |
| `webhook_not_configured` | 404    | Test without a destination (`server/alert_webhook_send.go:244-247`)                               |
| `webhook_failed`         | 502    | Test refused; fixed words only (`server/alert_webhook_routes.go:13-15`)                           |

The last error shown is built from fixed words: `HTTP <n>`, `no response`, `timed out`,
`redirect not followed: use https` (`server/alert_webhook_post.go:233-258`). Bodies are at most 8 KiB
(`server/mux.go:34`, `server/alert_webhook.go:30`).

## Data touched

- `<stateDir>/push/vapid.json` (VAPID key, Topic and binding keys) and `subscriptions.json`, at most
  20 entries, the least recently subscribed evicted (`server/push_store.go:28-39`, `:318-325`).
- `<stateDir>/push/alert-webhook.json` (0600, secret, events, owner, binding)
  (`server/alert_webhook.go:101-120`, `:257-263`).
- Browser settings `notifyAgents` (off), `notifyDone` (`always`), `inAppAlerts`, `appBadge`, `pageTitle`
  (on), the first four device-only (`pwa/src/hooks/use-settings.ts:391-395`, `:419-426`).

A new password drops every subscription and the webhook at start (`server/push_store.go:141-146`,
`:229`, `server/alert_webhook.go:256-263`). Revoking or expiring the device that set the webhook removes it
(`server/alert_webhook.go:505-529`, `server/device_routes.go:137`).

## Known limits

- A turn shorter than the 5 s watch may raise nothing (`server/push_watch.go:21`).
- A full Web Push queue loses its oldest event (`server/push_watch.go:23`, `:411-421`).
- ntfy and JSON use an unchecked dialer "which the user may run on their LAN"; loopback is not refused
  either (`server/alert_webhook_post.go:201-212`, `docs/security-invariants/pwa.md:126-128`).
- Webhook messages name hidden workspaces too: hiding is per browser only.

## Open questions

1. The settings guide says "With tmux, only the active pane of each window is watched"
   (`website/src/content/docs/usage/settings.mdx:427-428`), but the tmux snapshot lists every pane of
   every window, psmux excepted (`server/mux_tmux.go:645-652`). Is the guide's limit only psmux's
   now? (Lam Ngoc Khuong)
2. `docs/security-invariants/pwa.md:82-83` says the PWA subscribes while the worker answers version
   2; the code requires version 8 (`pwa/src/utils/notify-permission.ts:14`). Update the invariant?
   (Lam Ngoc Khuong)
3. A new webhook sends Long turns (`server/alert_webhook.go:70`), while the device setting defaults to
   Always (`pwa/src/hooks/use-settings.ts:392`); the guide names neither. Is the difference intended?
   (Lam Ngoc Khuong)
4. The guide's example `laptop · api › main › claude: needs you` reads as the agent's name, but the
   agent's name is used only when the pane has none (`server/alert_webhook_text.go:139-142`), and the
   invariant says a message carries the agent. Should a named pane's message name the agent too?
   (Lam Ngoc Khuong)
5. Only LAN is documented as intended for ntfy and JSON (`server/alert_webhook_post.go:201-212`,
   `docs/security-invariants/pwa.md:126-128`); loopback is accepted as a side effect, so any full
   client can make the server POST every alert to a service on `127.0.0.1`. Should loopback be
   refused? (Lam Ngoc Khuong)
