# Security invariants: PWA

Part of the [security invariants](README.md): notifications, settings proposals, color themes, the UI debug mode and the interactive demo.

- **Notifications / Web Push** (`/api/mux/push/*`, `caps.push`): the setting "Notify when an
  agent needs me" notifies when an agent becomes `blocked` or ends a turn (`working` →
  `done`/`idle`; a missing or `unknown` status keeps the last known one, a pane without an
  agent forgets it (tmux answers a slow lookup with the last agents found, not none), a first
  sighting never notifies; the PWA and `server/push_watch.go` share `server/testdata/agent-transitions.json`).
  `GET push/key` (auth, `hostGuard`) returns only the public key; `POST`/`DELETE push/subscribe`
  go through `writeGuard` (same-site JSON), `requireWriteRole` (a view-only client
  gets 403 `view_only`) and the 8 KB body limit, answer 200 `{ok}` (400 `invalid_endpoint`/`invalid_keys`/`invalid_done_mode`,
  503 `push_unavailable`), and no route lists or echoes a subscription. `POST` takes `doneMode`:
  exactly `off`, `long` or `always` (case-sensitive; anything else, `""` included, is 400
  `invalid_done_mode`), saved with the subscription; missing or `null` keeps the one saved for that
  endpoint (none for a new one, and none, as for a subscription saved before the field, means
  `always`). A `done` push goes only to the subscriptions whose mode allows it (`doneAllowed`:
  `long` sends a turn of at least 60 s or of unknown length); the length (`since` of the finished
  status minus `since` of the `working` one before it, both from the activity tracker) is used in
  the server only and never goes into the payload; `blocked` ignores the mode. Endpoints must be HTTPS
  on 443 at `fcm.googleapis.com`, `updates.push.services.mozilla.com`, `web.push.apple.com`,
  `*.push.apple.com` or `*.notify.windows.com` (no IP literal, no userinfo, 2048 bytes), checked
  at subscribe, at load and before each send; the dialled address must be public (`Dialer.Control`
  after DNS: no loopback, private, link-local, CGNAT, ULA, unspecified, multicast or IPv4-mapped),
  no proxy, no redirects. The payload is ids only (`{groupId, tabId, paneId, kind}`, aes128gcm,
  VAPID ES256 with `sub` `https://termote.ohnice.app` and 12 h tokens, stdlib only); `Topic` is an
  HMAC of pane and kind under a random key and `Urgency` is `high` for both kinds, so the push
  service learns neither. The service worker reads the names from the snapshot (3 s) and strips
  the characters `visibleUnsafe` marks (64 characters max); the pane's name (`Pane.Name`), when
  it has one, goes before the agent's. `Pane.Title` is used for one thing only: a tab nobody named
  (`Tab.autoNamed`) goes by the title Claude Code or Codex gave its conversation (`autoTabName`, at most
  32 characters, never a path, a lone word or a command line; cleaned as any name, and the backend's name
  when nothing is left), as the page shows it; never in a hidden workspace, whose tab keeps the backend's
  name, nor when the hidden list cannot be read. `notificationContent` and the worker's own copy give the
  same body (`notify-sw.test.ts` holds both to the same snapshots), and the title is read from the
  snapshot on the device, never in the push payload. A workspace hidden on this
  browser (`/__hidden` in the `termote-prefs` cache, written by `hooks/use-hidden-workspaces.ts`,
  keyed on the push's `machineId` and the group's name trimmed, as `hiddenKey` builds it) loses
  its name, and every one does when that entry is there but cannot be read (none is hidden
  without it); the page's own notifications do the same, shown for a while or not. A job's push
  (`job_review`, `job_ci_failed`, `job_merged`, `job_pr_review`, the job id only) shows its title
  read from `GET jobs?all=1` (`readJob`), but only the generic body (`jobFallback`, `jobOther`) when
  the job's workspace (`workspaceNow`, else `workspace`, as `jobWorkspace`) is hidden on this
  browser: its group in this server's `snapshot?peek=1` has a hidden key, or its repository
  checkout's for a linked worktree, as `hiddenGroupIds` finds it (`workspaceHidden`). The body is
  generic too when that entry is there but cannot be read, or when the list holds a key and the
  snapshot cannot be read; a job with no workspace, or one no longer in the snapshot, keeps its
  title, as on the page; the desktop app's notifications follow the same rule. The page keeps
  `notifyDone` at `/__notify-done` in the same cache (`utils/notify-prefs.ts`) so the worker's
  `pushsubscriptionchange` re-subscribe sends it (only a known value; none when unreadable, and the
  server keeps the saved one). For a pane's push (`blocked`/`done`), the worker asks the one window
  of the app that is `visible` and `focused` (`clients.matchAll`, same origin only) with
  `{type: 'termote-banner', kind, title, body, agent, hash, machine}` over a `MessageChannel`: the
  same cleaned names as the notification (a hidden workspace's left out), the pane's link and the
  machine id, nothing else. The page shows its banner only for `blocked`/`done` and a pane link
  (`parseDeepLink`), and only while it is still visible and focused, as text (never markup); it
  answers `{shown}` or `{quiet}` (banner off, or the pane open there). The worker then shows no
  notification, unless the subscription's endpoint is Apple's (`push.apple.com` or a subdomain,
  read from `pushManager.getSubscription()`): Safari revokes a push that shows nothing. No window,
  a throw, or no answer within 1 s shows the notification, so no alert is lost. The page's own
  banner (no push) has the same names and the same pane-open rule; the banner needs no permission
  and shows only on the page that raised it; every other push
  shows a notification (Safari revokes silent ones). State: `<stateDir>/push` (0700; `vapid.json` and
  `subscriptions.json` 0600, owner-only ACL on Windows, `%LOCALAPPDATA%` so it does not roam, no
  DPAPI), already on the Files deny list; at most 20 subscriptions, the least recently subscribed
  evicted; each bound to `gen` = HMAC(bindKey, user + `genSecret`, the saved hash or the plain
  password, as for paired devices in [`access.md`](access.md)), so `start --fresh`, a new password or
  the first save of a config from before hashes drops every device until it signs in again (its page re-subscribes). One made by a
  paired device carries its id and goes when the device ends (revoke, expiry, a cascade, a reload
  that no longer finds it), and at start for a device no longer live. One made by a browser signed
  in with the password carries its session id and goes when the session ends (revoked, signed out,
  expired, pushed out), and at start, since sessions live in memory; the watcher sends to none whose
  session has ended or whose device is revoked or past its `validUntil` (`pushStore.sendable`,
  `sessionAlive`/`deviceAlive`, the expiry on the wall clock), and reads no pane and polls no
  machine while only such ones are left (`anySendable`), since the timers that remove them run
  on the monotonic clock and fire late after the host slept; the store asks whether the session or
  device is still alive under its own lock when it adds one (the device store's lock taken after the
  push store's, never the reverse), so a subscribe racing its end is refused (401 `signed_out`)
  rather than left behind its removal; one made with Basic auth
  carries neither and stays, like one subscribed before session ids were recorded. One a
  device made before this (no id) reads as the password's until its page subscribes again (on load,
  and every 10 minutes while visible), so a device revoked before that keeps receiving pushes. Only 404/410
  drop a subscription; 401/403 are logged and kept ("check the server clock" when all fail); a log
  line names the push service's host, never the endpoint's path (`sendPush` returns a `*url.Error`'s
  cause, not the error that quotes the URL);
  429 and timeouts back the push service off (`Retry-After`, at most 1 h). The watcher runs only
  from `runServer`, every 5 s and only with a subscription, reading tmux through `peekSnapshot`,
  which reads the sessions there and never recreates the default one; the service worker names a
  push from `snapshot?peek=1`, which reads the same way. The PWA subscribes only while the active
  worker answers version 2 (`notify-sw.js` has the push handler), and repeats the subscribe POST
  on load, every 10 minutes while shown and when shown again. Log out deletes this device's subscription first.
  A click follows only a pane link (`#/s/...`): the worker keeps it in Cache Storage
  (`termote-notify`, for iOS, which drops the message to a resumed home screen app) and the page
  takes it once, kept since the page was last hidden and at most 60 s old, through
  `parseDeepLink`, and opens it as any deep link. Neither `focus()` nor `openWindow()` waits on it.
  The CSP is unchanged: the server, not the page, talks to push services. **App badge** (setting
  `appBadge`, on by default, `pwa/src/utils/app-badge.ts`): the page sets the Badging API count to the
  panes whose agent is `blocked` or `done` after every poll and when shown again; the service worker
  sets it on a push from the same `snapshot?peek=1` read it names the push from, never from the
  payload, which stays ids only: a revoked device's push gets 401/403 and clears the badge, an
  offline read keeps it, a visible page is left to set its own, and the setting is read from
  Cache Storage (`termote-prefs`, `/__badge`, on when unreadable). Log out and any 401 of the
  snapshot or health read clear it. The container opens
  `/home/termote/.local/state` 1777 like `.cache`/`.config`
- **Alert webhook** (`/api/mux/alerts/webhook`, `caps.alertWebhook`, `server/alert_webhook*.go`,
  Settings → Notifications → Also send to, `pwa/src/components/alert-webhook-section.tsx`): the
  server sends the push watcher's `blocked`, `done` (`doneAllowed` on its own mode) and job alerts
  (`job_review`, `job_ci_failed`, `job_merged`, `job_pr_review`, `job_dispatch_failed`, `job_check`) and a schedule's
  missed run (`schedule_missed`) to one outside destination too:
  ntfy, Slack, Discord, Telegram or JSON to any URL. Never `settings`, `worktree-setup`,
  `schedule_skipped`, `schedule_proposed` or `pr_trigger_proposed`. Unlike
  Web Push, a message carries names in plain text: the machine (this host's name, a machine's
  label), workspace, tab, pane, agent, a job's title and a schedule's title (never its prompt), each stripped of control and invisible
  runes and capped (64 bytes, a title 120 runes); hidden workspaces are not filtered (hiding only
  tidies the page), never what an agent asked or answered, nor a pane's title: a tab nobody named goes by
  its backend's name, never by the title of its conversation that the PWA shows
  (`TestAlertWebhookNeverSendsPaneTitle`). Choosing a destination always shows a
  warning saying so. The names go only to the webhook (`transitionsNamed`, `webhook.offer`), never
  into `pushEvent`: the Web Push payload and the desktop feed stay ids only. Slack names have `&<>`
  as entities and a zero-width space before `*_~` and the backtick; Discord names a backslash
  before each markdown character, and `allowed_mentions.parse` is empty; Telegram has no
  `parse_mode`. Every route needs a full client (`requireWriteRole`, the `GET` too) and same-site
  (`writeGuard` for `PUT`/`DELETE`/`POST`, `crossSiteRejection` in the `GET`), bodies at most
  8 KiB, `codedError`s (`alerts_unavailable` 503 without a push dir, `invalid_webhook` 400,
  `webhook_not_configured` 404, `webhook_failed` 502 naming fixed words only). The machine bridge
  is refused (`machineForbidden`): the destination is this machine's own, and the PWA calls it
  through `LOCAL_API` with a machine open. The secret (the URL, or Telegram's bot token) is kept
  in `<stateDir>/push/alert-webhook.json` (0600 through `writeStateFile`, owner-only ACL required)
  and never goes back to a client: the view shows `host/…` (Telegram `…`) and the chat id. It is
  never logged or put in an `audit:` line (those name the kind and who), and every error, log line,
  `lastError` and 502 is built from fixed words (`HTTP 404`, `no response`, `timed out`,
  `redirect not followed: use https`), never a Go error, which quotes the URL and with it
  Telegram's token. Input: at most 2048 bytes, an absolute http(s) URL without userinfo, the
  fragment dropped; Slack only `https://hooks.slack.com/services/…`, Discord only
  `https://{,ptb.,canary.}discord.com` or `discordapp.com` `/api/webhooks/…` (port 443), Telegram a
  token matching `\d{3,20}:[A-Za-z0-9_-]{20,100}` sent to `https://api.telegram.org` only and a
  numeric or `@name` chat id; ntfy and JSON take http or a LAN address by the user's choice (a
  self-hosted ntfy, `?auth=` in the URL). Slack, Discord and Telegram dial through `pushDialCheck`
  (public addresses after DNS); ntfy and JSON through a plain dialer. No proxy, no redirect (a 3xx
  is a failure), TLS 1.2+, 10 s per request, at most 4 KiB of the answer read and dropped, never
  returned. One alert is sent at a time and one waits: another is folded in (the more urgent stays,
  `blocked` > job > `done`, the newer when equal, with "(+N more alerts)"). A network error, 429 or
  5xx is tried again after 5 s, 30 s and 2 min (`Retry-After` at most 2 min) unless a newer alert
  waits; a new destination or a removal bumps a generation, so a send for the old one records
  nothing and stops. The file is bound to the user and password (`Gen`, the push store's
  `bindKey` HMAC; another password removes it at start) and to the paired device that set it
  (`Owner`; the password leaves it empty): revoking or expiring that device removes it
  (`deviceAuth.end`, and at start), and no message goes out once `deviceStore.alive` says no. The
  owner changes only with the destination, not when a switch is flipped. The links start with the
  `Origin` of the `PUT` (a loopback origin never replaces another, `reachableLink` says so; the
  desktop app's `termote.desktop` origin is never kept, and a base saved from it before links nowhere;
  `hasLink` says when the messages carry no link) and
  open a pane as `termote url` builds it (`?machine=<id>` for a machine's) or the Plan for a job.
  The watcher reads the panes and keeps the machines polled while a destination has an alert on
  (`alertWebhook.active`). A server that has one says so in its snapshot as the boolean
  `alertWebhookOn`, for a full client or the machine bridge only (a machine's snapshot read through
  the machine proxy carries it to that client, view-only too: one boolean), and another Termote polling it
  then sends none of that machine's alerts to its own destination (Web Push and the desktop feed
  still get them); a machine without the field (older) still goes through this server's, so no
  alert is lost. Removing or saving the destination, and a password change, delete a corrupt copy
  kept aside (`.bad`) too
- **Settings proposals** (`termote settings schema|propose`, `server/cli_settings.go`,
  `server/pwa_settings.go`, `server/pwa_settings_schema.json`, `server/settings_proposal*.go`,
  `caps.settingsProposals`; PWA `pwa/src/utils/settings-registry.ts`,
  `hooks/use-settings-proposal.ts`, `settings-proposal-bar.tsx`, `settings-diff-dialog.tsx`,
  `settings-transfer-section.tsx`): an agent proposes PWA settings and each browser decides for
  itself; the server never learns a device's settings and never applies anything. A proposal of a
  repository's worktree setup is another mechanism (`termote worktree-setup propose`): the server
  applies it, only for a browser that may give a grant; see Worktree setup in mux.md.
  `POST /api/mux/settings/proposal` checks `isLocalSocket` first: TCP and the machine bridge get 403
  `cli_only` with or without sign-in, `--no-auth` included. `writeGuard` lets it by (the CLI sends
  JSON from `termote.local-socket`) and `requireWriteRole` adds nothing: only processes of the
  server's OS user open that socket, and they are `authLocal`, full. The body is at most 32 KiB
  (413 `too_large`) and is checked again with the CLI's validator (`validateSettingsProposal`, every
  key in the schema, values in its ranges; 400 `invalid_settings` with `problems: [{key, reason}]`);
  the CLI's own check is never trusted. Free text (`terminalFont`) and each `findExcludes` name refuse
  control characters and characters that show nothing (`hiddenRune`, as prompt templates), so the
  before/after table hides nothing; a name is one directory name (the PWA's `findExcludeProblem`
  rules), and a chord must be in normal form and not one every platform refuses. The server keeps
  only the newest proposal, in memory, for 15 minutes on the wall clock (`Round(0)`, so a machine
  that slept compares as the PWA does), and writes one `audit: settings_proposed` line with the id
  and the key names, never a value. `GET` of the same path (every role: a view-only browser applies
  its own settings too) goes through `crossSiteRejection` with `no-store`; 404 `not_found` without
  one. A new proposal queues one Web Push `{"kind":"settings"}` (no id, no value) at most every 5
  minutes, on a topic of its own; the service worker shows it without reading anything and opens
  the server's own page, never a window open on a machine. The PWA reads `GET` from `LOCAL_API`
  only while no machine is open, applies nothing until Apply in the before/after table, applies only
  the proposal the dialog opened on (a newer id turns Apply off), and keeps the ids applied or
  dismissed in `termote-settings-proposal-seen` (the last 10). The settings that need a permission in
  a click (`notifyAgents`, `appBadge`), `notifyDone` (saved with this device's push subscription),
  `inAppAlerts` and
  the device's own markers (`welcomeSeenVersion`, `languageNoticeSeen`, `hasSeenLocalhostNotice`) are
  `deviceOnly` in the schema and
  `DEVICE_ONLY_KEYS` in the PWA: never proposed (the CLI and the server refuse them), never exported,
  never imported, never written by `applySettings`. Import reads at most 64 KiB, and every value goes
  through the setting's resolver: one the resolver would change, or with a hidden character, shows as
  skipped, never replaced by a default. Limits: the container has no local socket, so `settings
  propose` refuses there; a proposal is lost when the server restarts; every browser open on the
  server sees it, and one Dismiss there is enough. A color theme (`customThemes`, type `themes`) is
  checked by `checkColorThemes` (`server/pwa_themes.go`) and the PWA's `themeProblem`
  (`themes/parse-theme.ts`), which must agree on every case of `testdata/pwa-settings-cases.json`:
  decoded into maps, never a struct, so a field in another case or an unknown one is refused, never
  dropped; values are `#rrggbb` whole; the name takes no hidden or control character, tab and newline
  included; refused reasons quote field names (`%q`), never print them raw. The table shows a theme
  by name and colors, one row each; applying merges per id and never deletes, reads the storage
  again first, and stops on the new table when a theme it showed changed in another tab
- **Color themes** (settings `lightTheme` and `darkTheme`; `pwa/src/themes/apply-theme.ts`,
  `themes/theme-choice.ts`, `hooks/use-active-theme.ts`, the inline script of `pwa/index.html`): the
  colors of the chosen themes go into one `<style id="tm-theme">`, and into `localStorage`
  (`termote-theme-paint`) for the inline script to draw before the first paint. Anything on the
  origin can write there, so no CSS text is ever kept or read: both places build the rules from a
  fixed list of variable names (`THEME_VARIABLES`) and from values that match `THEME_COLOR` whole
  (`#rrggbb`, or `rgb(r g b / a)`), and a name outside the list is ignored. One value missing or
  wrong drops that mode's whole rule, so half a theme never covers the style's colors. The selector
  is fixed text; an id or a name of a theme never goes into CSS; Settings shows a
  name as text only, and draws its cards from the derived colors through React's `style`. The script uses the kept
  colors only when their version, `lightTheme`, `darkTheme` and `uiAccent` equal the saved settings;
  it has a `try` of its own, so bad data leaves the page in the style's colors, and the app then
  writes the element again from the settings. Without a theme the element and the key are removed.
  The script's copy of the names, the pattern and the checks is held to the TypeScript by
  `apply-theme.test.ts`, which runs both on the same data: change them together. The CSP is
  unchanged: the server and the desktop app hash the inline script from the page they serve, and
  `style-src` already allowed inline styles. Code is colored with `var(--tm-code-<role>)`, a fixed
  name per role (`utils/code-theme.ts`), and Mermaid and the terminal get the derived colors as
  values. The server checks a proposed `themeChoice` against the schema's ids for that mode, or the
  form `custom:[a-z0-9-]{1,40}` (`customThemeChoice`); the PWA reads a saved one by its form alone
  (`resolveThemeChoice`), and one it does not know draws the style's colors.
  **The user's own themes** (`themes/custom-themes.ts`, `parse-theme.ts`, `manage-themes.ts`,
  `your-themes.tsx`, `theme-import-dialog.tsx`) come from a file or pasted text of at most 64 KiB and
  live in `termote-color-themes`, a key of its own that each write reads again first, so an old tab
  never drops another tab's themes. Every entry goes through `themeProblem` on each read, because
  anything on the origin can write there: only one with a valid id, a name and `#rrggbb` colors is
  used, since the terminal and Mermaid take the derived colors without `THEME_COLOR`. One that fails
  is left out and stays in the storage. Ids are looked up with `Object.hasOwn`; `__proto__` does not
  match their form. A file holds colors and a name: no CSS, URL or code, and keys it does not know are
  dropped at import. A name is shown as text; the name of an exported file keeps `a-z`, `0-9` and `-`
  of it only. Nothing is saved before **Save and use**, and a replaced theme is announced there
- **UI debug mode** (`POST /api/mux/debug/ui`, `caps.clientDebug`, `server/client_debug.go`, `termote logs client`,
  `pwa/src/hooks/use-ui-debug.ts`, `pwa/src/utils/ui-debug*.ts`, `pwa/src/components/ui-debug-mark.tsx`): a device
  sends its layout measurements, written to `client-debug.log` in the log dir, never to the server's own log. The
  route goes through `writeGuard` (same-site JSON) and `requireWriteRole` (a view-only device gets 403 `view_only`;
  the snapshot offers `clientDebug` only to a client that may write, never over the bridge), takes POST only, and answers 503
  `client_debug_unavailable` in a container (whose log dir the host's `termote logs` does not read) or without a log
  dir, 400 `invalid_request` for a body that is not one JSON value, 429 `rate_limited` past a bucket of 20 requests refilled at 5 a second (one for the whole server, taken before
  the body is read), and reads at most 64 KB with unknown fields refused. Every entry is checked before any is
  written (400 `bad_ui_debug`, nothing written): the page id 8 to 32 lowercase hex digits, at most 50 entries, an
  event from a fixed list, numbers only under fixed keys, finite and at most 1e10 in size, strings only under fixed
  keys and at most their own length in characters (`mode`, `field`, `msg`, `src`, `dir`, `blocked`, `ua`). Each
  string loses its control, line and paragraph separator and bidi formatting characters and is then written
  quoted (`strconv.Quote`), so no value ends its line or forges another (`TestFormatClientDebugCannotForgeALine`).
  The server writes the time, version and pid itself. The PWA records a focused field's kind (`input:<type>`,
  `textarea`, `terminal`, `editable`), never its value, and no page text on purpose; the one free text is an error's
  or a rejection's message (at most 300 characters, from the engine or the code that threw), with the query and
  fragment of every URL in it, with a scheme or protocol-relative (`//host`), taken out (`messageOf`, which reads only the message's first 2000 characters, so a long one cannot keep the page busy). A script's URL loses its query and fragment too, and a CSP
  report gives its directive and the blocked URL's origin only. The
  file is opened for each write with mode 0600 and closed again (`termote logs clean` can empty it at any time); at
  2 MB it moves to `client-debug.log.1`, replacing the older one (a move that fails, as while a reader holds the
  file on Windows, copies it there and empties it instead; when that fails too, the write fails and nothing goes in,
  so the file never passes the cap), and lines older than 7 days (or without a time) are dropped at the first write
  after a start and then at most once an hour, and by `termote logs client` before it prints (when that fails it warns and leaves them out of what it
  prints). Each write, `termote logs client` and `termote logs clean` hold `client-debug.log.lock`
  (`lockStateFile`), so none moves, prunes or empties a file between another's read and its write; the two
  commands release it before they print, so output that stalls never holds up a write; a file larger than twice the cap is
  removed; a temporary file whose move fails is removed. A write that fails part way is cut back to the size before it (so the PWA's resend neither repeats a line nor
  joins a cut one; a cut that fails is logged), logged and answered 500 `ui_debug_write_failed`, with no OS text. Another Termote
  never reaches the route: it is not in the machine proxy's allowlist, and the bridge refuses `/api/mux/debug`
  (`machineForbidden`), so this log holds only this server's own devices. The PWA sends to this server
  (`LOCAL_API`) whatever machine is open, keeps the mode in `localStorage` for 2 hours from the last turn-on (a time
  further ahead reads as off; storage refused, reading or writing, keeps it for that page only; at its end it reads
  the stored end again, so another tab's extension holds), sends one batch at a time of at most 50 entries and 64 KB,
  counts a batch refused as it is (400) as lost, sends one not written (500), rate limited (429) or lost on the
  network again within its 200-entry queue, and turns the mode off on 401, 403 or 503, or after 5 server errors in a
  row (a 403 `view_only` also shows the view-only notice). The demo answers 503 `client_debug_unavailable`.
- **Interactive demo** (`pwa/src/demo/`, `pnpm --filter termote build:demo`, published at `/demo/`
  of the website by `deploy-website.yml`): the PWA built with `--mode demo` answers its own
  requests in the browser from fixtures. It talks to no Termote server and holds no credential.
  Vite replaces `import.meta.env.MODE` at build time, so the release build drops the branch that
  loads it (`pwa/src/main.tsx`) and its chunk; CI's build (`ci.yml`) fails when the non-demo
  build holds its marker (`DEMO_MARKER`, `termote-demo-mode`); `release.yml` does not repeat that
  check. `isDemo` (`pwa/src/utils/demo.ts`) only turns off the install offer and notifications,
  never a check. The fake `fetch` answers only `/api/mux/*` on
  the page's own origin and the fake WebSocket only the stream path; anything else goes to the
  browser's own. The demo build has its own CSP (`pwa/demo-csp.json`, a meta tag put in by
  `demoPolicy`, `connect-src 'self' https://api.github.com`), no manifest and no service worker
  (`VitePWA` disabled)
