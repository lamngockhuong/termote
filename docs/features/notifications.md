---
title: "Notifications and alerts"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-16
updated: 2026-12-26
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

| Entry point                                                                                                                 | Who                                                                                                                                                                                    | Source                                                                                                            |
| --------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------- |
| Settings → Notifications → Notify when an agent needs me                                                                    | Full-access client; the row is not drawn where notifications are unsupported (demo, desktop app, no Notification or service worker), except on iPhone/iPad outside the Home Screen app | `pwa/src/components/settings-modal.tsx#NotifyAgentsRow`, `pwa/src/utils/notify-permission.ts#notificationSupport` |
| Settings → Notifications → Alert in the app, When a turn finishes, Tab in the page title                                    | Any client                                                                                                                                                                             | `pwa/src/components/settings-modal.tsx#AlertWebhookSection`                                                       |
| Settings → Notifications → Stuck after N minutes (a hint, never a notification; see [agent-overview.md](agent-overview.md)) | Any client                                                                                                                                                                             | `pwa/src/components/settings-modal.tsx#SettingsModal`                                                             |
| Settings → Notifications → Count on the app icon                                                                            | Any client, where supported                                                                                                                                                            | Shown only when `badgeSupported()` (`pwa/src/components/settings-modal.tsx#SettingsModal`)                        |
| Settings → Notifications → Also send to                                                                                     | Full-access client, `caps.alertWebhook`, or always while a machine is open (the rows read this server's route)                                                                         | `pwa/src/components/settings-modal.tsx#AlertWebhookSection`, `pwa/src/App.tsx#SettingsModal`                      |
| `GET /api/mux/push/key`, `POST`/`DELETE /api/mux/push/subscribe`                                                            | The PWA                                                                                                                                                                                | `server/push_routes.go#registerPushRoutes`                                                                        |
| `GET`/`PUT`/`DELETE /api/mux/alerts/webhook`, `POST .../test`                                                               | The PWA                                                                                                                                                                                | `server/alert_webhook_routes.go#registerAlertWebhookRoutes`                                                       |

## Behaviour

### Which status changes alert

The server's push watcher reads the panes every 5 s (`server/push_watch.go#pushWatchInterval`,
`#pushWatcher.run`, `#pushWatcher.tick`) and raises `blocked` when an agent becomes blocked, and
`done` when a `working` agent becomes `done` or `idle`; a first sighting raises nothing
(`server/push_watch.go#pushTransitionKind`). A pane listed without an agent is forgotten; an agent
with no status keeps the last known one (`server/push_watch.go#foldPaneStatus`). A `done` event
carries how long the agent worked: the `since` of the new status minus the `since` of the `working`
one, unknown when the working status was first seen already running
(`server/push_watch.go#workedMs`). The watcher reads nothing while no event has anywhere to go (no
live subscription, no desktop-app reader, no webhook alert on) and forgets the statuses then
(`server/push_watch.go#pushWatcher.active`, `#pushWatcher.tick`). Machines' snapshots raise events
the same way, keyed under the machine id (`server/push_watch.go#pushWatcher.observeMachine`,
`#pushWatcher.enqueue`). The open page applies the same rule to each poll
(`pwa/src/hooks/use-agent-notifications.ts#useAgentNotifications`).

### When a turn finishes

The mode is `off`, `long` or `always`; `long` lets through a turn of at least 60 s or of unknown
length (`server/push_watch.go#longTurn`, `#doneAllowed`,
`pwa/src/utils/agent-notify.ts#NotifyDoneMode`, `#doneAllowed`). It filters `done` only; `blocked`
always alerts. The page applies the device's setting
(`pwa/src/hooks/use-agent-notifications.ts#useAgentNotifications`) and the server applies the mode
saved with each subscription (`server/push_watch.go#pushWatcher.deliverEvent`).

### Web Push

1. Turning **Notify when an agent needs me** on asks the browser for permission; when granted and
   the server has push, the subscribe starts in the same click, with nothing awaited in between
   (`pwa/src/components/settings-modal.tsx#toggle`). The switch is disabled while the browser denied
   it, on an iPhone/iPad outside the Home Screen app, or while the service worker lacks the current
   push handler (`pwa/src/components/settings-modal.tsx#NotifyAgentsRow`).
2. The page subscribes only while the active worker answers version 11
   (`pwa/src/utils/notify-permission.ts#NOTIFY_WORKER_VERSION`, `#notifyWorkerReady`,
   `pwa/src/hooks/use-push-subscription.ts#enable`), and repeats the subscribe on load, every 10
   minutes while shown and when shown again
   (`pwa/src/hooks/use-push-subscription.ts#REPAIR_EVERY_MS`, `#usePushSubscription`). A changed
   mode is sent again 30 s later until the server confirms it
   (`pwa/src/hooks/use-push-subscription.ts#MODE_RETRY_MS`, `#settleMode`).
3. The server stores the subscription bound to the credential and to the paired device or password
   session that made it (`server/push_routes.go#registerPushRoutes`,
   `server/push_store.go#pushStore.add`). A POST without `doneMode` keeps the saved one; a new one
   without it means `always` (`server/push_store.go#pushSub.DoneMode`, `#pushStore.add`).
4. Each event is sent to every live subscription that wants it, 4 at a time, 5 s each
   (`server/push_watch.go#pushQueueLen`, `#pushParallel`, `#pushSendTimeout`,
   `#pushWatcher.deliverEvent`). The payload is the event's ids and kind only
   (`server/push_watch.go#pushEvent`); a schedule's event (`schedule_missed`, `schedule_skipped`,
   `schedule_proposed`) or a proposed pull request trigger's (`pr_trigger_proposed`) carries its kind alone, and the notification opens the Plan; the `Topic` is
   an HMAC of pane and kind, `Urgency` is `high` and the push service keeps an undelivered message 1
   hour (`server/webpush.go#pushTTL`, `#sendPush`, `server/push_watch.go#pushWatcher.deliverEvent`).
5. The service worker reads the names from `snapshot?peek=1` within 3 s (`pwa/public/notify-sw.js`).
   When a window of the app is visible and focused it asks that window to show the banner instead
   and waits at most 1 s for its answer (`pwa/public/notify-sw.js`); on Apple's push service it
   always shows the notification (`pwa/public/notify-sw.js`).
6. While the server confirms the subscription, the page itself shows no system notification, so
   nothing shows twice (`pwa/src/utils/agent-notify.ts#alertRoute`).
7. Log out removes this device's subscription before ending the session
   (`pwa/src/App.tsx#disablePush`, `#endSession`).
8. Every push request checks the endpoint again before sending, dials public addresses only after
   the DNS answer, uses no proxy, follows no redirect and needs TLS 1.2 or later
   (`server/webpush.go#pushEndpointCheck`, `#sendPush`, `#blockedPushAddr`).

| Push service answer | Effect                                                                                                                                                                                      |
| ------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 2xx                 | Nothing more                                                                                                                                                                                |
| 404, 410            | The subscription is dropped (`server/push_watch.go#pushWatcher.deliverEvent`)                                                                                                               |
| 401, 403            | Logged and kept; all rejected logs "check the server clock" (`server/push_watch.go#pushWatcher.deliverEvent`)                                                                               |
| 429                 | The host is backed off for `Retry-After`, else 1 minute (`server/push_watch.go#pushWatcher.deliverEvent`)                                                                                   |
| Timeout             | Backed off 1 minute (`server/push_watch.go#pushWatcher.deliverEvent`); any back-off is capped at 1 hour (`server/webpush.go#pushMaxRetryAfter`, `server/push_watch.go#pushWatcher.backOff`) |

### Without Web Push: the page's own alerts

Each event of a poll is routed (`pwa/src/utils/agent-notify.ts#alertRoute`): with push active, none;
on a visible and focused page, the banner (never for the pane on screen, and only with **Alert in
the app** on); otherwise a system notification when the setting is on and permission is granted. A
banner that cannot show falls back to a notification
(`pwa/src/hooks/use-agent-notifications.ts#useAgentNotifications`). Names in a notification are
cleaned and capped at 64 characters. A tab nobody named goes by the title Claude Code or Codex gave
its conversation, as in the tab bar (`pwa/src/utils/tab-auto-name.ts#autoTabName`; the service worker
has its own copy, `pwa/public/notify-sw.js`, and so has the desktop app, for its notifications and its
waiting agents menu, `desktop/internal/core/tab_name.go#shownTabName`). A workspace hidden on this browser is left unnamed, and
its tabs keep the backend's name; in the desktop app's notifications every tab does until the page has said
which workspaces are hidden
(`pwa/src/utils/agent-notify.ts#notificationContent`; names capped by `cleanName`,
`pwa/src/utils/agent-notify.ts#NAME_MAX`, `#cleanName`;
`pwa/src/hooks/use-agent-notifications.ts#useAgentNotifications`). A click opens the pane through
its deep link, and a job's the Plan on that job
(`pwa/src/utils/deep-link.ts#formatOverviewJobLink`): its card is marked and scrolled to, and its
details open where the device may read them (`pwa/src/components/overview-jobs.tsx#OverviewJobs`). The list stays on it for 15 s, or until the user scrolls or presses there, as a read may move it to another column or to the finished jobs (`pwa/src/components/overview-jobs.tsx#FOLLOW_MS`). A link kept by the worker is taken once, at most 60 s old
(`pwa/src/hooks/use-agent-notifications.ts#useAgentNotifications`, `#takePendingLink`).

### App badge and page title

The badge is the number of panes whose agent is `blocked` or `done` (a tab without listed panes
counts by its own status), set after every poll and when the page shows again, 0 when the setting is
off (`pwa/src/utils/app-badge.ts#badgeCount`, `#waiting`,
`pwa/src/hooks/use-app-badge.ts#useAppBadge`). The desktop app gets the count through its own route
instead of the Badging API (`pwa/src/utils/app-badge.ts#applyBadge`, `#postDesktopBadge`). The page
title starts with `●` while that count is above 0 and **Tab in the page title** is on, and names the
open tab, or the task an agent named in its pane title (`pwa/src/utils/page-title.ts#WAITING_MARK`,
`#agentTitle`, `#pageTitle`, `pwa/src/App.tsx#App`). Off, the title is `Termote`, with another
machine's label before it when one is open.

### Alert webhook

1. **Choosing.** The PWA offers Off, ntfy, Slack, Discord, Telegram and JSON; choosing one always
   shows the plain-text warning (`pwa/src/components/alert-webhook-section.tsx#CHOICES`,
   `#AlertWebhookSection`). Telegram asks for a bot token and a chat id, the others for a URL
   (`pwa/src/components/alert-webhook-section.tsx#AlertWebhookSection`). Off with a saved
   destination asks first, then removes it (`pwa/src/components/alert-webhook-section.tsx#pick`,
   `#ConfirmDialog`).
2. **Saving.** An empty URL or token keeps the saved one while the kind stays
   (`server/alert_webhook.go#alertWebhook.save`). The owner and the password binding change only
   when the destination itself changes (`server/alert_webhook.go#alertWebhook.save`). The links in
   messages start with the saving page's origin; a loopback origin never replaces another, and the
   desktop app's (`termote.desktop`, which opens on no device) is never kept: saved from the app
   with no other base, messages carry no link (`linkBaseDesktop` in `server/alert_webhook.go`).
3. **Secret never returned.** A client sees `configured`, the kind, `host/…` (Telegram `…`), the
   chat id, the switches and the last result (`server/alert_webhook.go#webhookView`,
   `#webhookTarget`, `#alertWebhook.view`).
4. **Alerts.** A new destination sends Needs you, Long turns, all five job alerts and a schedule's
   missed run (`server/alert_webhook.go#defaultWebhookEvents`); each switch saves at once
   (`pwa/src/components/alert-webhook-section.tsx#change`). `settings`, `worktree-setup`,
   `schedule_skipped`, `schedule_proposed` and `pr_trigger_proposed` events never go out
   (`server/alert_webhook.go#webhookEvents.wants`). A missed run names the schedule by its title,
   never its prompt, and links to the Plan ([job-automation.md](job-automation.md)). A machine that
   sends to its own destination is not sent again from here
   (`server/push_watch.go#pushWatcher.observeMachine`, `#pushWatcher.enqueue`).
5. **Message.** `machine · workspace › tab › pane: what`, the pane slot falling back to the agent's
   name, plus "(+N more alerts)" (`server/alert_webhook_text.go#messageText`). A tab nobody named goes by
   the backend's name, such as a number, never by its conversation's title
   (`server/push_watch.go#transitionsNamed`). Names lose control
   and invisible runes and are capped at 64 bytes, a job title at 120 runes
   (`server/alert_webhook_text.go#webhookMaxTitle`, `#webhookName`, `#webhookTitle`). Slack and
   Discord names are escaped, Discord's mentions are off, and Telegram has no parse mode
   (`server/alert_webhook_post.go#slackEscape`, `#slackLinkEscape`, `#discordEscape`,
   `#buildWebhookPost`).
6. **Queue.** One alert is sent at a time and one waits; a newer one folds into it, the more urgent
   staying (`blocked` > job > `done`) (`server/alert_webhook_send.go#alertWebhook.send`,
   `server/alert_webhook_text.go#webhookPriority`). A network error, 429 or 5xx is retried after 5
   s, 30 s and 2 min (`Retry-After` capped at 2 min) unless a newer alert waits; a changed or
   removed destination stops the retries, and so does the end of the device that set the destination
   (`server/alert_webhook_send.go#webhookMaxRetryAfter`, `#alertWebhook.deliver`). Events saved with
   an empty `done` are stored as `off` (`server/alert_webhook.go#alertWebhook.save`).
7. **Test.** **Send a test** posts the test line now, outside the queue; two tests at once share one
   send (`server/alert_webhook_send.go#alertWebhook.test`).

| Destination | Accepted input                                                                                       | Dials                           | Source                                                                                                                        |
| ----------- | ---------------------------------------------------------------------------------------------------- | ------------------------------- | ----------------------------------------------------------------------------------------------------------------------------- |
| Slack       | `https://hooks.slack.com/services/…`, port 443                                                       | Public addresses only           | `server/alert_webhook.go#checkWebhookURL`                                                                                     |
| Discord     | `https://` `discord.com`, `discordapp.com`, `ptb.`/`canary.discord.com`, `/api/webhooks/…`, port 443 | Public addresses only           | `server/alert_webhook.go#discordWebhookHosts`, `#checkWebhookURL`                                                             |
| Telegram    | Token `\d{3,20}:[A-Za-z0-9_-]{20,100}`, chat id numeric or `@name`                                   | `https://api.telegram.org` only | `server/alert_webhook.go#telegramTokenRe`, `#telegramChatRe`, `server/alert_webhook_post.go#telegramAPI`, `#buildWebhookPost` |
| ntfy, JSON  | Any absolute `http`/`https` URL                                                                      | Any address, LAN included       | `server/alert_webhook.go#checkWebhookURL`, `server/alert_webhook_post.go#alertWebhook.defaultDo`                              |

Every URL is at most 2048 bytes, without user info, its fragment dropped
(`server/alert_webhook.go#checkWebhookURL`). Every request: no proxy, no redirect followed, TLS 1.2
or later, 10 s, at most 4 KiB of the answer read and dropped
(`server/alert_webhook_post.go#webhookTimeout`, `#webhookMaxResponse`, `#webhookHTTPClient`,
`#alertWebhook.post`).

## States

| Subscription state (this device) | Meaning                                                                                                                                                                                                                                                     |
| -------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Off                              | Setting off, no `caps.push`, view-only, or no Push API in the browser (`pwa/src/App.tsx#push`, `pwa/src/hooks/use-push-subscription.ts#on`); permission is handled by the Settings switch                                                                   |
| Active (`pushActive`)            | The last subscribe was confirmed; the page stays quiet (`pwa/src/hooks/use-push-subscription.ts#usePushSubscription`)                                                                                                                                       |
| Ended                            | Its session or device ended: never sent to (`server/push_store.go#pushStore.sendable`, `#pushStore.anySendable`, `#pushStore.endedLocked`), removed (`server/push_store.go#pushStore.removeDevices`, `#pushStore.removeSessions`, `#pushStore.removeWhere`) |

## Permissions

| Role                     | May                                                | May not                                                                                                                                                                                             |
| ------------------------ | -------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Full-access client       | Subscribe, set and test the webhook, every setting | -                                                                                                                                                                                                   |
| Another site's page      | -                                                  | Read the webhook (403, `server/alert_webhook_routes.go#registerAlertWebhookRoutes`)                                                                                                                 |
| View-only device         | Banner, badge, page title                          | Subscribe (403 `view_only`, `server/push_routes.go#registerPushRoutes`); see or change the webhook (`server/alert_webhook_routes.go#registerAlertWebhookRoutes`, `server/mux.go#registerMuxRoutes`) |
| Another Termote (bridge) | -                                                  | `/api/mux/push*`, `/api/mux/alerts*` (`server/bridge_socket.go#machineForbidden`)                                                                                                                   |

## Validation and messages

| Code                     | Status | When                                                                                                                             |
| ------------------------ | ------ | -------------------------------------------------------------------------------------------------------------------------------- |
| `push_unavailable`       | 503    | No push store (`server/push_routes.go#errPushUnavailable`)                                                                       |
| `invalid_done_mode`      | 400    | `doneMode` not exactly `off`, `long` or `always` (`server/push_routes.go#errInvalidDoneMode`, `#registerPushRoutes`)             |
| `invalid_endpoint`       | 400    | Not https on 443 at FCM, Mozilla, Apple or WNS by name (`server/push_store.go#pushHosts`, `#pushHostSuffixes`, `#validEndpoint`) |
| `invalid_keys`           | 400    | Not a P-256 key and a 16-byte secret (`server/push_store.go#errPushInvalidKeys`, `#validSubKeys`)                                |
| `signed_out`             | 401    | The session or device ended meanwhile (`server/push_store.go#errPushSignedOut`, `#pushStore.add`)                                |
| `alerts_unavailable`     | 503    | No push dir (`server/alert_webhook.go#errAlertsUnavailable`)                                                                     |
| `invalid_webhook`        | 400    | Kind, URL, token, chat id or done mode refused (`server/alert_webhook.go#errInvalidWebhook`)                                     |
| `webhook_not_configured` | 404    | Test without a destination (`server/alert_webhook_send.go#alertWebhook.test`)                                                    |
| `webhook_failed`         | 502    | Test refused; fixed words only (`server/alert_webhook_routes.go#errWebhookFailed`)                                               |

The last error shown is built from fixed words: `HTTP <n>`, `no response`, `timed out`,
`redirect not followed: use https` (`server/alert_webhook_post.go#alertWebhook.post`,
`#httpStatusText`). Bodies are at most 8 KiB (`server/mux.go#maxJSONBody`,
`server/alert_webhook.go#webhookBody`).

## Data touched

- `<stateDir>/push/vapid.json` (VAPID key, Topic and binding keys) and `subscriptions.json`, at most
  20 entries, the least recently subscribed evicted (`server/push_store.go#pushMaxSubs`,
  `#capSubs`).
- `<stateDir>/push/alert-webhook.json` (0600, secret, events, owner, binding)
  (`server/alert_webhook.go#webhookConfig`, `#saveWebhookConfig`).
- Browser settings `notifyAgents` (off), `notifyDone` (`always`), `inAppAlerts`, `appBadge`,
  `pageTitle` (on), the first four device-only (`pwa/src/hooks/use-settings.ts#DEFAULTS`,
  `#DEVICE_ONLY_KEYS`).

A new password drops every subscription and the webhook at start
(`server/push_store.go#newPushStore`, `#pushStore.loadSubs`,
`server/alert_webhook.go#loadWebhookConfig`). Revoking or expiring the device that set the webhook
removes it (`server/alert_webhook.go#alertWebhook.removeDevices`,
`server/device_routes.go#deviceAuth.end`).

## Known limits

- A turn shorter than the 5 s watch may raise nothing (`server/push_watch.go#pushWatchInterval`).
- A full Web Push queue loses its oldest event (`server/push_watch.go#pushQueueLen`,
  `#pushWatcher.enqueueNamed`).
- ntfy and JSON use an unchecked dialer "which the user may run on their LAN"; loopback is not
  refused either (`server/alert_webhook_post.go#alertWebhook.defaultDo`,
  `docs/security-invariants/pwa.md#security-invariants-pwa`).
- Webhook messages name hidden workspaces too: hiding is per browser only.

## Open questions

1. The settings guide says "With tmux, only the active pane of each window is watched"
   (`website/src/content/docs/usage/settings.mdx#notify-when-an-agent-needs-me`), but the tmux
   snapshot lists every pane of every window, psmux excepted (`server/mux_tmux.go#listTmuxPanes`).
   Is the guide's limit only psmux's now? (Lam Ngoc Khuong)
2. `docs/security-invariants/pwa.md#security-invariants-pwa` says the PWA subscribes while the
   worker answers version 2; the code requires version 11
   (`pwa/src/utils/notify-permission.ts#NOTIFY_WORKER_VERSION`). Update the invariant? (Lam Ngoc
   Khuong)
3. A new webhook sends Long turns (`server/alert_webhook.go#defaultWebhookEvents`), while the device
   setting defaults to Always (`pwa/src/hooks/use-settings.ts#notifyDone`); the guide names neither.
   Is the difference intended? (Lam Ngoc Khuong)
4. The guide's example `laptop · api › main › claude: needs you` reads as the agent's name, but the
   agent's name is used only when the pane has none (`server/alert_webhook_text.go#messageText`),
   and the invariant says a message carries the agent. Should a named pane's message name the agent
   too? (Lam Ngoc Khuong)
5. Only LAN is documented as intended for ntfy and JSON
   (`server/alert_webhook_post.go#alertWebhook.defaultDo`,
   `docs/security-invariants/pwa.md#security-invariants-pwa`); loopback is accepted as a side
   effect, so any full client can make the server POST every alert to a service on `127.0.0.1`.
   Should loopback be refused? (Lam Ngoc Khuong)
