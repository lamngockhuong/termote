# Security invariants: Access

Part of the [security invariants](README.md): who gets in and as what: config, sign-in, cookies, guards, devices, roles, local connections.

- **Service reads the saved config, ignoring the environment**: when `~/.config/termote/config`
  exists, `termote serve` reads it and ignores every `TERMOTE_*` variable; only without a saved
  config (the container, a manual `go run`/`termote-dev serve`) do `TERMOTE_*` variables
  configure it. `serve` also strips every `TERMOTE_*` variable from its own environment, so no
  terminal it opens inherits one.
- Basic auth enabled by default (use `--no-auth` to disable for local dev); an empty saved
  password no longer disables auth — `start` generates and saves a new one instead
- **Logout** (`POST /api/mux/logout`, handled in `basicAuth`): a JSON write under `writeGuard`;
  removes the cookie's session from the store and expires the cookie (204), needs no
  credentials and counts as no failed login. The snapshot's `caps.auth` (set from the request
  `basicAuth` let through) tells the PWA to offer Log out. A cookie is never bound to a port:
  every service on the same host name receives it, so the docs tell users to give Termote a
  host name of its own (accepted risk; no `__Host-` prefix, which would not change that). A
  sibling subdomain can set a `termote_session` for the parent domain with a longer path, which
  the browser sends first: every cookie of that name is tried, not only the first, so it cannot
  hide this host's own and keep the user at the sign-in form, and Log out ends each one it carries;
  the device cookie the same: every copy is tried, it is cleared only when none names a device that
  can sign in, and Log out revokes each device its copies name. Copies that name more than one live
  device sign the request in as none of them (nothing is cleared): the request cannot tell this
  host's own copy from one a sibling planted with the token of a device of its own, which would
  otherwise run a full browser's requests as that (perhaps view-only) device
- Basic auth over HTTPS required for production
- **Files served without sign-in** (`isPWAPublicPath` in `server/serve.go`): the manifest, `/sw.js`, root
  `workbox-*.js` and the app's icons, which a phone may read without the cookie when the app is added to
  its home screen. Exact names (but workbox's), clean paths only: never a folder or a wildcard such as
  `*.png`, and only files that are the same in every install. The Host allowlist still applies to them
- **Sign-in form** (`/login`, `server/login.go`): a browser page load without a session gets
  a 401 with a plain HTML form (no script) and no `WWW-Authenticate`, since an iOS home-screen
  app never shows the Basic prompt and the prompt would otherwise sit on top of the form. The form
  POST must be urlencoded, at most 8 KB, not cross-site (`Sec-Fetch-Site`, or an `Origin` off the allowlist other than
  `null`), shares the Basic auth rate limiter and sets
  the same session cookie; `next` is kept only as a path on this server. Every page that draws the
  sign-in or the pairing form (`writeLoginPage`, `writePairPage`: the 401 of any address included)
  is sent with `Referrer-Policy: same-origin` and `Cache-Control: no-store` (`setFormPageHeaders`), in
  place of the `no-referrer` of every other response, under which a browser posts the form with
  `Origin: null`. A form POST with `Origin: null` and no `Sec-Fetch-Site` (`unknownFormPage`; browsers
  send that header only to HTTPS and loopback addresses) does not say which page sent it: it is
  answered 403 with the form again and `unknownPageMsg`, before the limiter counts it and before any
  password or code is checked. Never let such a POST through to the limiter, and never send these pages with
  `no-referrer`: nobody could sign in there over plain HTTP. `/login/link` alone still takes `null` (the CLI's file sends
  it; its token counts against no limiter). A POST with no `Origin` at all (curl) passes. Measured
  on Chrome 158, Firefox 162 and WebKit 27.2 on Linux; not tried on a real iPhone or an old Safari.
  Accepted: a browser or extension that always sends `Origin: null` cannot use the forms over plain
  HTTP; the message names HTTPS and `termote url --open`. The PWA opens `/login`
  when the snapshot or health read answers 401, and the service worker never serves its shell
  for `/login`
- **Basic challenge** (`challenge` in `server/serve.go`, `fromBrowser` in `server/login.go`): only a
  client that shows no sign of a browser (curl `--anyauth`, wget, PowerShell's `-Credential`) gets
  `WWW-Authenticate` with its 401. Never send it to a browser, on any path or method: only its user
  signs it in, with the form. A sign is `Sec-Fetch-Mode`, `Accept-Language` or `Origin`, present at
  all, whatever the value: over plain HTTP a browser sends no `Sec-Fetch-*` (but to loopback), and
  `Accept-Language` on every request, which a page can change but not leave out. Not the
  `User-Agent`: PowerShell's names a browser. These headers decide the challenge only: credentials a
  request carries are checked and counted whatever it says it is, so a guesser gains no try by
  setting one. Measured on Chrome 158, Firefox 162 and WebKit 27.2 on Linux; not on a real iPhone or
  an old Safari. Accepted: a client that sends one of these headers and waits for a challenge gets
  none, and must send its credentials up front; credentials a browser saved from the challenge of an
  older version are still taken until it forgets them
- Termote binds to `127.0.0.1` by default; only `--lan` makes it listen on `0.0.0.0`
- **Host allowlist** (`hostGuard`): requests with an unrecognised `Host` header get a 403; the
  allowed set is loopback + (with `--lan`) the address the request arrived on, so it keeps
  working as the LAN IP changes + the Tailscale name + the Cloudflare hostname (`--cloudflare`) +
  `--allow-host` entries, with no wildcard to disable the check. The 403 never names the
  `--allow-host` command: a DNS-rebinding page receives it in the victim's own browser, from loopback
  or the LAN like the user, and would get Termote to vouch for the command that lets it in. The
  command goes to the server log only (`rejected request for host`, at most one line per 10 s),
  and only for a name of letters, digits, `-`, `.` and `:` that does not start with `-`, so a
  Host header cannot put shell syntax into a line the user may paste
- **Write/CSRF guard** (`writeGuard`): state-changing `/api/mux/*` requests must be
  same-site (`Sec-Fetch-Site`/`Origin` on the allowlist) with `Content-Type: application/json`;
  only the paths `/api/mux/uploads` and `.../files/image` (`isFilesImagePath`, anchored, on the
  decoded path) take a raw `image/png|jpeg|gif|webp` body instead (their handlers take POST only),
  any other type there → 415 `unsupported_image`; and `.../files/upload` (`isFilesUploadPath`,
  anchored) without `check=1` takes a raw `application/octet-stream` body only, any other type
  there (a form's `multipart/form-data`, `text/plain` or urlencoded, which need no preflight) → 415
  `unsupported_type`
- **Terminal stream** (`/api/mux/stream`): same Origin check plus a single-use, 30s-TTL token
  fetched via `/api/mux/stream-token`, consumed on WebSocket upgrade. The token store holds 32
  (`maxStreamTokens`); a new full-role token pushes out the oldest, but one asked for with Basic
  credentials alone never does (`tokenInfo.noPush`, 429 `busy` instead): over plain HTTP a browser
  sends no `Sec-Fetch-Site`, so the route's cross-site check cannot see another site's page, and it
  attaches saved Basic credentials to that page's `no-cors` request. Every paste into the
  terminal (native paste events are taken in capture phase, ahead of xterm) goes through
  `cleanPaste` in `terminal-view.tsx`: end-of-paste markers and control characters other than
  tab and line breaks removed, since xterm brackets a paste without removing a marker inside it.
  The hub holds 16 streams server-wide on Herdr outside Windows (`maxStreamsFor`, its layout view
  streams up to 4 panes of a tab), 8 on every other backend (`maxStreams`); past it a full stream
  evicts the oldest view stream first, then the oldest stream (4001). A stream closed with 4001
  never reconnects by itself, a pane of the layout view included: that pane shows Reconnect in
  its own box, the layout stays, and no other stream opens (two devices never evict each other
  in a loop). The `{"type":"layout"}` frame carries nothing but its type. A new stream reads no input
  (keys, resize, drive, visible) before the terminal's first output, at most `streamInputHold` (3 s): an
  attach client not reading yet would drop it. A stream forwarded to a
  machine (`/api/machines/{id}/mux/stream`) is registered in a hub of its own (32, never evicting this
  server's), linked to the main one: a device revoke, a sign-out and shutdown close it, and a 15 s
  recheck closes it once its device or session is gone from the store or expired; its token is the
  machine's, consumed there. The PWA (`pwa/src/utils/spare-stream-token.ts`, the server unchanged)
  of a client whose snapshot says `caps.role` `full`, or has no `caps.role` (a server without
  sign-in: one with sign-in names every client's role, and a machine is always given one; never a
  view-only device, never before a snapshot's caps are in), keeps at most one unused token,
  fetched with a single request (no retry, given up after 5 s) after a stream opens, never on a timer, and used for the
  next stream only while younger than 20 s; there is no route to give one back, so a page has at
  most that one spare plus what is left of the 30 s TTL of one it dropped as too old. A stream
  refused before it opened with a spare is retried once at once with a token fetched then, not
  again: a server that stays down costs one request more than before, not one per retry
- **Paired devices** (`server/device_*.go`, `server/pair_page.go`, `server/cli_devices.go`,
  `caps.devices`): a device signs in with a one-time code instead of the password and gets its own
  cookie `termote_device_<8 hex of the store id>` (`HttpOnly`, `SameSite=Strict`, `Secure` on HTTPS,
  400 days, never reissued; the id keeps two servers on one host name from clearing each other's).
  The token is 32 random bytes, `tmd_` + base64url, shown once; only its SHA-256 is stored, in
  `<stateDir>/devices/` (0700; `key.json`, `devices.json` 0600, owner-only ACL on Windows), at most
  50 devices (409 `too_many_devices`), name 1–64 bytes. Each record carries `gen` = HMAC(store key,
  user + `genSecret`), where `genSecret` (`server/password_verifier.go`) is the saved argon2id hash, or
  the plain password of `TERMOTE_PASS` or of a config saved before hashes: another password makes a
  record ignored in memory, never deleted (a manual `serve` with another password must not end every
  device); only `start --fresh` removes them from disk. Saving a config from before hashes again,
  its password hashed, changes `genSecret` once, so every device and push subscription paired
  before stops signing in, silently (accepted: one pairing again per device after the upgrade). Every write rereads the file and applies one operation, holding an exclusive lock on
  `devices.lock` (0600, not a symlink; `flock`, `LockFileEx` on Windows) from the read to the rename,
  waiting at most 2 s (then the write fails and is logged), so another process (the CLI, a second
  `serve`) never writes back a revoked device. The process's own writes queue on `writeMu` before
  it, and the `lastUsedAt` flush made under `mu` by a lookup only tries both, leaving the uses for
  the next flush (shutdown waits). A file system that cannot lock (`ENOLCK`, `ENOTSUP`) writes
  unlocked and logs it once. A lookup stats the file at most each second, so a second process sees
  a revoke, and a reload ends what every device it no longer finds live holds (`onGone`, on its own
  goroutine: the hub's lock comes before the store's); `lastUsedAt` reaches disk each 5 minutes. `--no-auth`
  or an unusable dir: the store is not loaded, the routes answer 501 `unsupported`, `caps.devices`
  false. `basicAuth` order: public → `/login` → `/pair` → `/logout` → session cookie → device
  cookie (every copy of the name, as for the session cookie) → Basic; a session wins over a device
  cookie, and cookies none of which names a record that can sign in are cleared.
  Codes (`POST /api/mux/devices/pair` `{role, name?}`, full only, `writeGuard`) are 10 Crockford
  base32 characters shown `XXXXX-XXXXX` (typed `O`/`I`/`L` read as `0`/`1`), 5 minutes, once, in
  memory only, at most 5 waiting (409 `too_many_codes`); a revoked device's waiting codes go with
  it. `termote pair` calls the same route over the local socket, or for the container through
  `socket-request` (see CLI sends no password)
  and builds the link and QR as `url` does; `--role` defaults to `view`. `pair --json` prints one JSON
  object on stdout only (`code`, `role`, `name`, `expiresAt`, `validFor`, `target`: `native` or
  `container`, the server that made the code), no link, QR or ANSI; errors go to stderr as before and
  never carry the code. It is what the desktop app runs to pair itself: listed in `termote help`, never in
  the agent guide (`TestAgentGuideHasNoPairJSON`). `GET /pair[?code=]` only
  shows a script-free form; `POST /pair` (urlencoded, 8 KB) is checked like `/login`
  (`isCrossSiteLogin`, `writeGuard`'s `loginPath || pairPath`, `unknownFormPage`, its page's
  `setFormPageHeaders`), with no code waiting → 401 at once
  and not counted, wrong codes counted by a limiter of its own (5/min per IP, 20/min per /64, so a
  typo never locks the password login; behind a proxy every client shares one address). A browser
  already signed in as a session or full device, or whose cookies name more than one live device,
  → 409, never downgraded and its cookie never replaced; a view-only device paired
  again has its old record revoked. `safeNext` never returns `/pair…` and the service worker's
  `navigateFallbackDenylist` has `/pair`, so a code never reaches `next` or the history;
  `/login?next=/pair?code=…` (where an app page an older service worker served at `/pair` sends
  the browser) shows the pairing form with that code. The code's reply carries `expiresIn`
  (seconds) so the PWA counts down without trusting its own clock. Revoke
  (`DELETE /api/mux/devices/{id}`, `GET /api/mux/devices`, full only; Log out on a device revokes
  it): record written first, then its stream tokens dropped and its streams closed (a stream
  mid-handshake rechecks `alive`); a running request finishes. Container: the state dir is the
  volume `termote-state-<uid>` (kept by `container down`, removed by `uninstall --purge`);
  `container status` says when pairing is off. Time limit: `{validFor}` on the pair route (seconds,
  3600 to 400 days, absent or 0 = none, else 400 `invalid_validity`) becomes the record's
  `validUntil`, counted from the pairing; a maker with a limit must give one (400) and gets it cut
  to what it has left, and `add` cuts it again, so a device never outlasts its maker. Such a record
  stores its hash as `v2:<sha256>`: an older release never matches it (downgrade fails closed), and
  a `v2:` hash without `validUntil` is expired. Past it (`now >= validUntil`) `lookup` refuses and the
  cookie is cleared, `alive` is false, and one `time.AfterFunc` per process (re-armed through the
  store's `onReload` after each change or reload) closes its streams, stream tokens and codes. That
  timer runs on the monotonic clock and fires late after the host slept, so each open stream also
  asks `alive` (wall clock; it stats the file at most each second, like a lookup) at every 15 s ping
  (`streamHub.recheck`, outside the hub's lock): a stream of a device past its limit, or revoked by
  another process, closes within one ping, before or after a sleep; expired
  records stay listed (`expired`) until revoked; the cookie's `MaxAge` stays 400 days. Lineage:
  `pairedBy` (`password`, `session:<id>` or the maker's id; absent in older records, listed `unknown`); only the
  password (session, Basic: the CLI) makes a `full` code, a device gets 403 `full_needs_password`
  (also with Basic credentials as well: the device cookie is tried first). The maker must be live
  and valid in the very write that adds the device (`errCreatorGone`; `/pair` says "This code is no
  longer valid", not counted), and `codes.create` refuses a maker no longer `alive`. The DELETE
  route revokes the device and every live record it paired in one write (`revokeCascade`, one
  level) and answers `{ok, revoked}`; Log out and a view device paired again revoke only it. Audit:
  `auditf` (`server/audit_log.go`) logs `audit: <event> k="v"` (values `strconv.Quote`d, never a
  token, code, password or cookie) for `pair-code`, `pair`, `revoke` (`by`, `via`, `cascade`),
  `device-expired` (once per id and process), `device-gone via=reload` (a device another process
  revoked, ended by a reload) and `login via=form`; Basic sign-ins are not logged.
  What this does and does not protect: `docs/security-model.md`
- **View-only role** (`server/auth_role.go`, `caps.role` = `full|view`, `caps.viewStream`): Basic,
  session and `--no-auth` are always `full`; a device carries its role, and a role other than
  `full` (empty, unknown) reads as `view`. Another Termote over the machine bridge (`authMachine`) carries the role
  its `X-Termote-Role` names, `view` without one; the main server sends the role of the request it
  forwards, so a view-only device is view-only on every machine. `basicAuth` refuses every
  non-GET/HEAD/OPTIONS method of a view-only client on any path (403 `{"error", "code":
  "view_only"}`) before a handler runs, except `POST /api/mux/logout`; handlers repeat it with
  `requireWriteRole`, so a route added later is closed without remembering to. Reads: transcript,
  commands (the pane's project commands and skills only where Files would show them: none under a
  root Files hides from view-only, else only files git tracks, `projectView`; the user's and the
  plugins' stay), subagents (a background command's title empty, `viewSubagents`), snapshot (`viewSnapshot`: no tmux default session, and Herdr is not started; `withoutMeta`: no metadata and no pane process's `cwd`, which names projects, of panes the view stream may not show too, `TestWithoutMetaDropsCwd`), push key and `worktrees` GET (no worktree `path` and no `setup` run, `handleList`) are allowed; `agent/prompt` carries no
  `promptId`, body, options or free-text option, a form's fields by key, type and title only, and no
  title taken from the dialog's text rather than its header (a Claude dialog's title is kept only
  when it is a question's or one of `claudeDialogHeaders`, since a rule the text draws at column 0
  can pass for the top edge), and a row of question tabs (`steps`) only on a question (`select`,
  `multiselect`): Claude Code wraps a long line of a file it shows at the card's width, so a wrapped
  row of the file can look like tabs (it is body, `isQuestionDialog`; `viewCard`: these can hold the tool's
  input, the command or the file and its new content, and the card is read for any pane, not only
  one the view stream can show; its `activity` is the same as for `full`). Through the machine proxy
  the remote machine builds the card, so a machine on 2.29.1 or older still sends the whole card to
  a view-only device signed in here (accepted, Tech Lead 2026-11-19: it closes when the machine
  updates); `GET agent/start` and `files/content?hash=1` are 403; a Place never (`place=` → 403
  `view_only` before the root is resolved, `files/places` lists none, `caps.places` false); Files/Changes routes only when
  the pane root is a git toplevel that is neither the server user's home dir nor above it (through
  symlinks; `$HOME`, else the user database, else every root counts as one; in the container also
  `/workspace/<TERMOTE_WORKSPACE_HOME>` (a local relative path, `.` for `/workspace`), which
  `container up` sets to where the host home sits in a workspace at or above it, matching names as
  `underDir` does: without case on macOS and Windows, and on Linux when the folded path is the same
  directory (WSL `/mnt/c`, casefold, vfat), so `--workspace /users/a` with the home
  `/Users/a` sets `.`, and a path that only matches without case keeps the home's own spelling;
  `container up` first spells each existing name of `--workspace` as its directory lists it
  (`diskSpelling`), since a runtime's VM shares `/Users` and compares names with case), never with `reveal=1` (`requireFilesRead`), `files/find` ignores `fresh=1` and
  `ignored=1`, and `files/search` searches exactly that tracked list and ignores `fresh=1`. Tree, content, raw and diff (and `files/tree`'s `dir`, the pane's directory) serve a view-only client only the paths of the root's
  tracked list (`git ls-files -c`, the `committed` list of `findLists`, Find's cache: a file
  just added shows once the index or a directory above it changes, at the latest 30 s later; a file git does not track, ignored or not, is never in it: a
  repo under a dotfile dir or a secret nobody added stays hidden) and the directories above them,
  by the path and by where its symlinks lead (a diff or a version from git status: where it leads
  only, so a file deleted from the worktree but still in the index shows its diff, but never the
  entry of an untracked file: `diff` and `serveImageVersion` refuse it, `trackedOnly`, from the
  entry they read; nor what only `HEAD` still holds, as with the last commit: the staged diff of a
  file deleted or removed from the index (`git rm --cached`) or of a rename, and the staged old
  side of such an image, are 404 as if missing, `leftIndex`); `files/changes` leaves out, for a view-only client, every untracked entry and
  every entry `viewHides` would refuse; `agent/touched` gives it only the files of that list it may read, by name
  (see Files a session touched in [`agents.md`](agents.md)); names match
  exactly as git lists them (never folded: a case-sensitive volume on macOS keeps an ignored
  `notes.md` beside a tracked `Notes.md` hidden); anything else is 404 as if missing, a list cut
  short (`findMaxPaths`, git's output cap) refuses what it lacks, and a list that cannot be read
  refuses the request. The snapshot uses `peekSnapshot` (tmux does not recreate the default session).
  A view stream drops every input frame, `resize`, `drive` and `visible` (so it never counts as a
  viewer: no `herdr.seen`, no seen turn in the activity tracker); tmux attaches `-E -r` to the
  session's active window only (another `pane` → 403; tmux ≥ 3.2, older tmux and psmux → 501,
  `caps.viewStream` false), Herdr and hc only `observe`. Limits: 2 streams and 4 waiting stream tokens
  per view device; a view stream or token never evicts a full one (full evicts view first; a full
  hub with no view stream to evict → "too many viewers"). The PWA hides every write control and
  shows "View only" (`caps.role`); tmux follows each session's active window, Herdr selects tabs
  client-side but cannot scroll history. No Web Push. A view client reads whatever the agent
  printed in the terminal (accepted); its Chat view gets the user's and the agent's words only, no
  tool call, input or result and no command output, while an open dialog's card, read for any pane,
  shows its kind and header title, without the body, the options or anything else that can hold the
  tool's input (`viewCard`, above; see Agent chat in [`agent-chat.md`](agent-chat.md))
- Exclude sensitive dirs (.ssh, .gnupg, .aws, .config/gcloud) from container volume mounts
  (warned at `container up`)
- **Password verification** (`passwordVerifier`, `verifyGate` in `server/password_verifier.go`;
  `credsMatch` in `server/serve.go`): serve checks a password in one of two forms, a hash (the saved
  config's, or `TERMOTE_PASS_HASH` in the container) or plain (`TERMOTE_PASS`, or a config saved before
  hashes until it is saved again); the plain one is compared in constant time. The form POST and Basic
  auth check the password first, then the username in constant time, with no short-circuit, so the
  time does not tell a right username. At most 2 argon2 checks run at once per server, at most 16 wait;
  a request that would wait beyond them or longer than 5 s gets 503 with `Retry-After` (the form: "The
  server is busy") and its rate-limiter reservation is refunded, since the password was not checked.
  Nothing caches a result: every Basic auth request runs the check again (the CLI never sends one).
  Accepted risk: the gate is shared by every address, so whoever reaches the server from enough
  addresses to stay under the per-address limits below can keep it full, and a new password sign-in
  then gets 503 for as long as they keep at it. Signed-in sessions, paired devices and the CLI never
  run the check and keep working; no server-wide limit is added for it (decided 2026-12-19)
- **Brute-force protection**: built-in rate limiter (5 failed attempts/min per IP → 429, and
  20/min per IPv6 /64 so a host cannot take a new address for each try); the check and the
  count are one step, so a concurrent burst gets no more than 5 tries. With `--tailscale`, a
  password attempt over loopback that carries `Tailscale-User-Login` (`rateKey`; `tailscale serve`
  sets it for a tailnet user and removes one the client sent, not for a tagged node or Funnel)
  counts under `ts:<login>` instead of the address, so one tailnet user's typos never lock the
  others out; the header is ignored off loopback and without `--tailscale` (another proxy on
  loopback would pass a client's header through). With a proxy client header (`--proxy-client-header`,
  or `CF-Connecting-IP` implied by `--cloudflare`; `authOpts.ProxyHeader`), an attempt counts under
  `px:<address>` (`proxyClientIP`): the header's value, the last entry of `X-Forwarded-For`, used only
  when it parses as an IP address (zone dropped, IPv4-mapped unmapped), else the request's own
  address. A `px:` key comes before `Tailscale-User-Login`: cloudflared passes on what an Internet
  client sent, a login included, so that client could otherwise count its failures under a tailnet
  user's `ts:` key and lock that user out (cloudflared always sets its header; a value that is no
  address leaves the login, else the address, as the key). With `X-Forwarded-For` as the client
  header, a tailnet user whose request carries one counts under `px:` too. Natively the header is read over
  loopback only; in the container (`TERMOTE_PROXY_CLIENT_HEADER`, `ProxyClientAnySource`, set only
  when `runningInContainer`: a server run by hand from the environment reads it over loopback only)
  from any source, which is why `container up` refuses a client header with `--lan` (a LAN machine
  comes in through the gateway like the proxy) and passes it only with the port published on
  `127.0.0.1`. The /64 cap applies to `px:` addresses too, under a `px:` prefix of its own. Every
  attempt under a `ts:` or `px:` key also counts toward one shared cap of 30/min
  (`authMaxProxiedFailures`, key `proxied`): a local process setting a header itself (no owner check
  on macOS loopback), or a tailnet node whose `tailscale serve` passes the client's
  `CF-Connecting-IP` through (counted under that `px:` address then, not its login), guesses no faster
  than that with a header. Every attempt over loopback under its own address (no proxy key: the CLI,
  a local browser, and a `tailscale serve` request with no login, from a tagged node or Funnel)
  counts toward a cap of the same size of its own (`sharedKey`, key `loopback`), since any `127.x`
  source address is a new key: attempts under a `ts:` or `px:` key filling theirs do not lock it out,
  and a local process gets 30/min under each, 60 in all. The price of the shared cap: anyone
  reaching the tunnel can fill it with wrong passwords from a handful of addresses and lock every
  password sign-in through the tunnel (tailnet users' too) until the minute passes; sessions and
  paired devices already signed in keep working. Cloudflare Access in front of the tunnel stops
  this, and `status` warns when Access is off (accepted by the Tech Lead, 2026-11-08).
  A refund takes back all of them. A container without a client header still
  counts under the gateway address. The pairing limiter keys the same way except that it never
  reads `Tailscale-User-Login`. Failed logins and blocked clients are logged with the client
  address (`<proxy-reported address> via <proxy address>` for a `px:` key; the reported address is
  only what the proxy says), never the credentials, at most one line per 10s each. `validateConfig`
  refuses a header name that is not an HTTP token of at most 64 bytes, or is `Host`, `Cookie`,
  `Authorization` or `Proxy-Authorization`; `start` and `container up` check it the same way
- **Server hardening**: ReadHeaderTimeout (Slowloris protection), a 60s read deadline on every
  request, the terminal stream's handshake included (a body sent a byte at a time; hijacking the
  connection for the WebSocket clears it); an authenticated image upload
  extends it to 5 minutes (a slow mobile link), at most 256 sessions (a sign-in by the form or a
  link drops the least recently used; one by Basic auth only takes a free place, else the browser
  stays signed in by Basic auth without a cookie: a page of another site can load the server in
  frames that send the saved Basic credentials, and must not push the user's sessions out; such a
  page can still fill the free places until they expire after 24 h, residual risk accepted by the
  maintainer, 2026-11-14), request
  body size limits (8KB on `/api/mux/*`, 64KB on `agent/message`)
- **Connections from other local users** (`server/peer_user_*.go`, native only: `CheckLocalUsers`
  is set from the saved config, never for the container or an env-configured `serve`): a
  connection whose client address is loopback or one of the machine's own (`net.InterfaceAddrs`,
  30 s cache; an address not in it is another machine's only by a list whose read started after
  the connection arrived, so one added a moment ago is checked; lists are read at most once per
  100 ms, a miss waits for the next one and every miss waiting by then shares it, so a client
  cycling source addresses lists them at most that often; no address is remembered as
  remote; while the last read failed, or none succeeded yet, no address counts as another
  machine's; a client at the server's own address is local whatever the list says) is checked on its first read/write, never in `Accept` (64 lookups at once, at most 4
  `sock_diag` queries of them, 2 s, else refused). Linux: `sock_diag` exact lookup, `/proc/net/tcp*` fallback, only ESTABLISHED with an
  inode (a TIME_WAIT row reads uid 0). Windows: `GetExtendedTcpTable`
  (`TCP_TABLE_OWNER_MODULE_CONNECTIONS`) owner PID and bind time; the process opened at that PID
  must be created strictly before the socket was bound (else the PID may have gone to another
  process: refused, as are equal times, both read from a clock that ticks coarsely, and a row with no
  bind time), then its token SID. This holds only if the table's PID is the process that bound the
  socket: Microsoft documents it as the process that "issued a context bind", and says nothing of a
  socket created in one process and bound or connected in another after its handle passed on, so a
  socket handed on that way before its bind is not proven to be caught (accepted residual risk, see
  `docs/security-model.md`). With `--no-auth` (and `--allow-herdr-no-auth`) on Windows this check is
  the only boundary against another user signed in to the machine, and one that passed it would get a
  shell as the server's user (accepted, written in `docs/security-model.md` and the deployment
  guide). An unreadable token is trusted only for a
  running service's own PID, from the Service Control Manager (`EnumServicesStatusEx`, read after
  the process is opened, so the PID cannot change hands; a per-user service, type bit 0x40 or 0x80,
  is not one, as it runs as whoever logged on), never for being in session 0 (an SSH logon is too)
  or a service's child (sshd's session processes are). A process that cannot be opened is refused,
  service or not: a standard user cannot open `tailscaled`, so `tailscale serve` is refused. Both times are wall-clock FILETIMEs, so the
  comparison fails closed in one direction only: a clock stepped back between a process's start and
  its bind refuses that process until it binds again, but a clock stepped back between a socket's bind
  and the start of the process that later takes its PID lets that process pass for the socket's owner
  (an administrator's or the time service's change; recorded in `docs/security-model.md`). A whole-table read (`/proc`, Windows' tables and service list) is
  shared (`tableSnapshots`): a lookup waits for the first read that starts after it asked, and
  every lookup waiting then uses that read, so a flood costs about one read per batch, not one
  per connection. Trusted: own uid/SID, root/SYSTEM (on Windows only
  with a token the server's user can read), running Windows services as above, `--allow-local-user` names (checked to exist when given; a vanished one skipped at
  start). WSL 2 mirrored: an absent loopback client with an established server end (two looks,
  10 ms) is Windows, let through; NAT goes through root's relay (accepted: every Windows user).
  Not found, closed or timed out → refused, `audit: local-user-refused` (10 s per user, 64 users),
  the first naming `--allow-local-user`. macOS: no check (accepted). On by default (breaking for
  a reverse proxy under another user); a rollback's `start` drops the saved names. An address is
  this machine's only by this network namespace's interfaces: with `--lan`, a process in another
  namespace on the same machine that has an address of its own on the bridged network (an LXC
  container with `lxc-user-nic`, for one) connects as another machine would, with no owner lookup,
  and meets only the password (accepted, written in `docs/security-model.md`). Rootless podman
  connects from the host's namespace and is checked
- **LAN network trust** (`server/lan_network*.go`, `server/cli_network.go`; native with `--lan` only, else
  every route answers 501 `unsupported`): a network is its gateway's address, that gateway's MAC and the
  subnet. Never an SSID, a card's name, Windows' network category or the route with the lowest metric. One
  identified network that is not trusted makes the whole machine's state `unknown`, whichever card a
  connection came in on (Linux takes packets for another card's address).
  - A MAC counts only once confirmed after the last start, sleep or change of links, and for 60 s: by the
    system's ARP (a REACHABLE neighbour on Linux, `ResolveIpNetEntry2` on Windows), or by the gateway
    answering an empty UDP packet to port 9 while the table holds the same MAC before and after
    (`confirmByAnswer`). That packet leaves from the card and address in question, an answer on a socket not
    bound to the card does not count, and on Linux only an ICMP message the gateway itself sent does. A
    network that cannot be identified is never trusted, and `unidentified` is never `trusted`.
  - The MAC never leaves the server: `lan-networks.json` (0600, beside the config) holds it, no answer, log
    or `audit:` line does. The id the API gives a network is an HMAC with a key made at each start; a saved
    network's id is random. A card named after its MAC is shortened (`shownLinkName`).
  - Routes: `GET /api/mux/lan-network`, `POST .../trust`, `POST .../block`, `DELETE .../trusted/{id}`; full
    role only, `GET` too; `writeGuard`, a 1 KiB body, `codedError`. Never forwarded to a machine
    (`machineRouteRe`) nor reached over the bridge (`machineForbidden`). `lanNetwork` in the snapshot and in
    `GET /api/mux/machines` goes to a full client of this server only, never a view-only device or another
    Termote.
  - With `--no-auth` only this machine writes (`here`: the CLI or desktop socket, loopback, an address of its
    own, and no proxy header on the request), else 403 `network_local_only`: a stranger's device is a full
    one there and would clear the warning about itself. A forwarder that adds no header (`netsh
    interface portproxy`, `socat`) cannot be told from this machine (accepted).
  - `start`/`restart` trust the network only when the user typed `--lan` in a terminal (stdin and stdout
    both, so a script that keeps one of them does not), or with
    `--trust-network`: never `--dry-run`, `update`, a plain `restart`, nor a program that passes `--lan`
    (the desktop app does, to restore the options it saved). Trusting fails with a warning only. The desktop
    app adds `--trust-network` only to a change of its options that turns LAN access on, which its native dialog
    names, and never to the restart that puts the options back (`StartChange.Flags`, `restoreFlags`).
  - The PWA (`lan-network-banner.tsx`, `lan-network-section.tsx`) sends the id of the network it showed and never
    trusts another one by itself after `network_changed`; it always asks this server (`LOCAL_API`), never the open
    machine; a card's name goes through `visibleUnsafe`. **Later** hides the banner in that tab only, never while
    there is no sign-in and nothing is refused.
  - A file whose content cannot be used, or that has not been readable for 30 s, trusts nothing and counts
    as blocking on (what it held before counts until then, and it is read again at every look); `trust` and `block` keep it as
    `lan-networks.json.corrupt-<time>` and write a new one, `forget` leaves it. It stays in place until the new
    one replaces it, also when that write fails; when no link or copy of it can be made the change fails
    (`keepLANFile`). So blocking never reads as off in between.
  - Blocking (`block`, off by default) serves another machine only from the subnet of a trusted network this
    one is on now; `unknown`, `unidentified`, `offline`, and a source that may or may not be this machine's
    are refused before a byte is read, and so is one in that subnet while another card is on a network not
    identified whose subnet holds it too (`lanStatus.inTrusted`), and any IPv6 one, and `audit: lan-network-refused` names the source (one line per 10 s).
    The listener is wrapped outside the `CheckLocalUsers` branch, so macOS has it too. An address counts as
    this machine's only by a list read after the connection arrived, or when it is the connection's own
    destination. A reading older than 2 s by the wall clock is made again first, shared by the connections
    waiting.
  - While blocking holds and the state is `trusted`, the user is told which subnets can connect (`served` in the
    API's view, `lanStatus.served`: subnets only, never a gateway or a MAC, and none that a card on a network not
    identified covers; nothing where one covers a part, so no refused address is said to connect): the PWA after Trust this network and in Settings, the CLI in `trust`, `status` and
    `block on`. It is empty with blocking off. Only a full client reads it; the refused machine is still told nothing.
  - A connection is listed, then judged, then let in only if the status is still the one it was judged by;
    the sweep of a new status closes the open ones it no longer allows (terminals too): at once when the
    network is not trusted, the source is in no network the machine is still on, or the user changed something, after 5 regular reads (15 s apart) when it cannot
    be identified or there is none.
  - A first `unidentified` after `trusted` or `offline` (`lanStatus.unsureAt`) is read again at the next tick and
    only then warned about; until then the API says `checking`. That holds back the warning alone: the state is
    `unidentified` at once, so new connections are refused and nothing can be trusted. The read in between is no
    regular one and moves the next regular one by the time it took, so open connections close no sooner for it. A read
    for a connection never confirms a miss.
  - `unsupported` (WSL 2's NAT, other systems) blocks nothing: the API refuses to turn blocking on, and a
    saved one is reported as without effect. `update` and its rollback refuse a release before the first that
    blocks (`lanGuardDowngrade`) while LAN and blocking are on, checked again before the switch under the lock
    the server saves blocking with, held until that release runs (`holdLANGuard`).
  - Accepted, written in `docs/security-model.md`: a gateway MAC can be copied, so the password stays the
    boundary (with `--no-auth` there is none); the source address decides, not the card it came in on; up to 60 s may pass when the network changes with no sign of
    it; routers that share a virtual MAC (VRRP, HSRP), address and subnet look alike; loopback proxies pass.
  - Not verified: WSL 2 mirrored networking, with wire and Wi-Fi at once, and with two networks whose
    gateways share an address (Windows might forward the UDP packet whatever MAC it names)
- **CLI local socket** (`server/local_socket*.go`; what it may not do: a job grant, an option of a
  permission dialog that stops it asking, see Dialog delegation): the native server also serves on
  `<stateDir>/run/<port>.sock` (dir 0700 owned, not a symlink; socket 0600) or the pipe
  `\\.\pipe\termote-<SID>-<port>` (owner the user, named in its SDDL; ACL user + SYSTEM, remote
  refused, first instance exclusive). Pipe names are shared by the whole machine and this one can be
  guessed: when the name is already held and not by a server of this user that answers and is
  trusted (that one keeps it; so does one already on a name of its own), the server writes `audit:
  local pipe name taken`, listens on the same name plus `-<32 random hex>` with the same SDDL, and
  writes that name to `<stateDir>/run/<name>.pipe` (owner only, written whole); the CLI, the bridge and
  `desktop-link` try a name read there first (only the usual name plus 32 hex), then the usual one,
  each with the owner check below. The file is removed at the exit cleanup while it still names this
  server's pipe, and by a server that takes the usual name again. This applies to the bridge and
  desktop pipes too.
  A connection there gets a context mark from its type only and is `authLocal` (full, no
  password); `hostGuard` takes `termote.local-socket` only there; audit `ip=local`. The CLI checks
  the server end's owner (`SO_PEERCRED` on Linux and OpenBSD, `LOCAL_PEERCRED` on macOS and FreeBSD,
  `LOCAL_PEEREID` on NetBSD; on Windows the owner of the pipe object
  itself, `GetSecurityInfo`, never the user of the serving PID) is itself or root/SYSTEM before
  writing, uses that one connection, falls back to TCP without a password when the
  socket is missing or untrusted or a read got no answer (see CLI sends no password below), and
  never resends a write that was sent. With sign-in on the socket is required: `serve` stops when the
  CLI socket does not open, and a path longer than the OS takes is refused by `start` and `start
  --dry-run` too (`checkSocketPath`), the error naming a shorter `XDG_STATE_HOME`
  (`socketPathHint`, `server/local_socket.go`). `status` prints `Via: socket`
  or `Via: TCP` (`--json`: `via`). The exit cleanup removes the socket only while it is its own and
  nothing keeps answering on it for half a second (an update's new server keeps its socket; a copy of the
  closed listener a child process holds until it execs answers only briefly, `keepsAnswering`)
- **Desktop socket** (`server/desktop_socket.go`, `server/desktop_events.go`): a third socket beside
  the CLI's and the bridge's, `<stateDir>/run/<port>.desktop.sock` or the pipe
  `termote-<SID>-<port>-desktop`, opened through the same `openLocalSocket` (same modes, owner, SDDL,
  exclusive first instance, cleanup); the container opens none. It is a **transport only**: its
  connections get their own context mark (`desktopKey`, from the connection type only), never the
  CLI's or the bridge's, so `basicAuth` signs a request there in exactly as over TCP (session cookie,
  paired device, Basic auth, or 401; with `--no-auth`, nothing to sign in) and never as `authLocal` or
  `authMachine`. Any process of the same OS user can open it, so signing it in by connection would let
  an agent approve its own grants, proposals, dialogs, job runs and schedules (Job dispatcher and Schedules
  in [agents](agents.md), which Termote then starts on its own); the app instead pairs once as a full device
  (`termote pair --role full --name "Desktop (<computer>)" --expires never`, redeemed on the pair page over
  the socket), which `canGrant` takes as it takes any full device (`TestDesktopSocketRouteTable`). The app
  runs that command itself (`--json`), as the same OS user, on a target's first run (Desktop device
  cookie in [desktop](desktop.md)): nothing signs in by connection, and the code goes through `/pair`
  like a typed one.
  `hostGuard` takes `termote.desktop` there only (TCP, the CLI's socket and the bridge refuse it, even
  when `--allow-host` names it) and refuses `termote.local-socket` there; `writeGuard`,
  `crossSiteRejection` and the stream checks are unchanged, so the app's proxy sends what a
  same-origin page sends (`Origin: http://termote.desktop`). No local-user check wraps it (the
  socket's permissions do that). Audit `ip=desktop`; the login and pairing rate limits count the
  socket as one client (`rateKey` → `desktop`, no proxy header or tailnet login read there).
  `GET /api/mux/desktop/events` answers on this socket only (404 elsewhere, the bridge and the CLI's
  socket included), GET only, for a full role: NDJSON, a `hello` line with the last sequence number
  then one line per push watcher event (`kind`, ids, `workedMs`; never a name or screen text, as a
  Web Push carries), and one of kind `addresses`, which names no address and is never pushed, when the LAN monitor
  finds this machine's addresses changed (`lanMonitor.checkAddresses`), numbered so the app reads the snapshot again after a gap or a reconnect. Each
  reader has its own buffer (64, oldest dropped), apart from the Web Push queue; at most 8 readers
  (429 `desktop_feed_busy`). The handler clears the 60 s read deadline, gives each line a 10 s write
  deadline (a reader that stopped reading is dropped rather than holding the handler in a write) and
  ends when shutdown starts (`RegisterOnShutdown`), so it never holds `srv.Shutdown`. A connected reader makes the push watcher
  read the panes as a Web Push subscription does; it starts with a feed and no push store.
  `POST /api/mux/panes/{id}/files/open-local` is the second route that answers on this socket only
  (501 `unavailable` elsewhere, the bridge included, and on a server under WSL or in a container):
  it answers the absolute path of a checked file or folder for the app to open with the system's app
  (Opening a file with the system's app in [files-read](files-read.md)); the tree's `localOpen` says
  so only here
- **Server profiles** (`GET /api/mux/debug/profile`, `server/debug_profile.go`, `termote debug profile`,
  `server/cli_debug.go`): the server's Go profiles (cpu, heap, goroutine, allocs), for measuring what it spends
  CPU and memory on. Only a request that arrived on the CLI local socket gets one: over TCP, the desktop socket
  or the machine bridge the route answers 404, whatever the sign-in, so no browser, paired device or other
  Termote reaches it. Nothing runs until the command asks; a CPU profile lasts at most 300 s and stops when the
  client goes away, and only one runs at a time (409 while another does). Its request, a GET already read, gets
  a read deadline of the seconds asked for plus `requestReadTimeout` instead of the usual 60 s. The profile is taken into
  memory and sent only once it has stopped, within 30 s, so a client that stops reading cannot keep the profile
  (and its lock) running. A profile holds function names, call
  stacks and allocation sizes, never memory contents: the goroutine profile is the aggregated one (debug=0, no
  arguments), and net/http/pprof's `trace` and `cmdline` are not offered. Each request writes an
  `audit: debug_profile` line with the kind and the peer pid. The CLI writes the file with `O_EXCL` and mode
  0600 (on Windows an owner-only ACL, `restrictToOwner`, before any byte), never through a file or link already
  there; it makes the file before asking, and on a failure removes it only while the name is still that file
  (`os.SameFile`). The container has no local socket, so no profile.
- **Web off** (`termote start --web=false`, `server/cli_web.go`, `serveSockets` in `server/serve.go`;
  native only, `container up` refuses `--web`): saved as the negative `NoWeb` (`TERMOTE_NO_WEB`,
  Windows `NoWeb`, written only when true), so a config without it keeps the port on. The server then
  calls no `net.Listen`: nothing of it listens on TCP, so the Host allowlist, the local-user check and
  the Basic-auth TCP paths are not reached at all; it serves the CLI socket, the bridge and the desktop
  socket only. Failing to open the CLI's or the desktop's socket is fatal (the ones opened are closed
  again), so no server runs that nothing can reach; the live CLI socket (`errLocalSocketBusy`, the
  Windows pipe's exclusive first instance) keeps a second server from starting in place of the port;
  the PID file and `OnListen` come after the sockets open; serve ends when every socket stopped
  serving. Only the CLI, as this user, turns the port on again (`start --web` or `restart --web`): no
  route or socket request can. `restart --web[=false]` saves only `NoWeb` and starts the registered
  service again without registering it (the service keeps the environment `start` gave it, and the
  backend is not looked up in the caller's PATH); it checks the port is free before stopping when it
  turns web on (a port not pinned moves, as in **Port in use**, and is saved with `NoWeb`), refuses when a saved password cannot be read (saving again would drop it), and
  starts the server again as it ran when the config cannot be saved. `--web=false` is refused while `--lan`, `--tailscale`, `--cloudflare` or
  `--proxy-client-header` remains, given or saved (the message names `--lan=false`, `--no-tailscale`,
  `--no-cloudflare`, `--no-proxy-client-header`), and `validateConfig` refuses such a config written by
  hand, so no mapping or tunnel leads to a port nobody holds (another user could listen there); turning
  web off removes a saved Tailscale mapping as any change of `--tailscale` does, and start says that a
  tunnel or proxy the user runs must be stopped. With web off the CLI never falls back to TCP for that
  port (`localRequest`, `serverCall`: whatever answers there is not this server), waits for the old
  server's socket and PID instead of the port (`waitStopped` keyed on the old server's mode; with web on it
  waits for the port and the PID, since serve closes its listener before its cleanup ends), skips
  `portFree`, and sign-in links refuse (`errWebOff`: no token is posted to a port nobody holds); `pair`
  prints the code without a link. `url` keeps `linkInfo.url` `""` (the panel, `openApp` and
  `loginLinkFile` read that as web off) and, for a session only, puts in `linkInfo.appLink` a
  `termote://open?group=…&tab=…[&pane=…][&view=…][&target=…]` link that only selects a pane in the
  desktop app (Desktop deep links): its values written as `encodeURIComponent`, the default view left
  out, and a value or query the app would drop (`appLink`: empty, `.`/`..`, over 256 bytes, invalid
  UTF-8, a control or format character, a query over 1024 bytes) refused instead of printed. `target` is
  `wsl:<distro>` under WSL, the distro read from `wslpath -w /` (never `WSL_DISTRO_NAME`), left out when
  that gives no `\\<server>\<distro>`, and `local` elsewhere. `url` without a session, and `--herdr` on a
  backend other than Herdr, still refuse with `errWebOff`; `--open/--copy/--qr` use the app link, and
  `--open` hands it to `openURL` (wslview before xdg-open on Linux, so WSL opens the Windows app), never
  to `openApp`: no sign-in token is asked for. `--view` takes only `linkViews` (the app's `LinkViews`, a
  test of the app compares them) with web on too. `status --json` says `appLink: true` with web off
  (`TestURLAppLinkWebOff`, `TestURLAppLinkWebOffOtherBackend`, `TestURLAppLinkWebOffWSL`,
  `TestSignInLinkWebOff`, `TestPanelWebOff`). `update` refuses a release
  below `firstNoWebVersion` while web is off: it would ignore `NoWeb` and open the port. Its rollback
  after a failed health check is checked the same way (`noWebDowngrade` on the version it would go
  back to): below `firstNoWebVersion` it does not roll back, keeps both versions and says how to
  recover (`TestRollbackRefusesBelowNoWebVersion`, `TestStartWebTransitions`, `TestRestartWebTransitions`, `TestRunServerWebOff`, `TestStartWebOffEndToEnd`).
- **Signed-in browsers** (`server/sessions.go`, `server/signin_routes.go`, `caps.signins`): each
  password session (memory, 24 h, 256, LRU) keeps id (16 hex of the token's SHA-256), created,
  last used (1 min), `via` (`form|basic|link`), IP and a cleaned User-Agent (200 B). Basic auth
  makes a session only for a browser (`Sec-Fetch-Mode`, a navigation, or a session cookie held).
  `GET /api/mux/signins` (same-site read, not view) → `{sessions, canRevoke}`; `DELETE
  /api/mux/signins` revokes all but the caller's (the CLI: all); `DELETE /api/mux/signins/{id}`
  (404 `unknown_session`). A device gets 403 `full_needs_password` on revokes. Revoke: store
  first, then stream tokens (`sessionID`), then streams; one mid-handshake is refused by
  `sessionAlive` under the hub lock. `audit: revoke-session ... via=cli|settings devices=<ids>`. A
  revoke ends the cookie only: a client sending Basic every request is back at once (accepted;
  `--fresh`). A code a session makes carries `session:<id>` as its creator (`pair-code by=`, the
  device's `pairedBy`); the CLI's (local socket, or the container's CLI socket, signed in as Basic) stays `password`, as did a session's before
  2.0.1 (no migration: such a device is not revoked with its session, and Devices and
  `termote devices` list every `password` device as kept when a browser signs out). A session that
  leaves the store without a revoke ends like one (stream tokens, streams, codes; no devices): `start`
  ends the sessions its sign-in pushed out or swept as expired, and a timer per session revokes it at
  its expiry; each is logged `audit: session-ended id reason=expired|pushed-out`. Every token's
  expiry (`tokenStore.put`) is stored without a monotonic reading, so each check compares it with the
  wall clock; the timer fires late after the host slept, and each open stream asks `sessionAlive` at
  every 15 s ping, which closes a session's stream within one ping of its expiry. Every end of a session
  (revoke, Log out) drops its waiting codes (`onEnd`, after the session left the store; `create`
  asks `sessionAlive` under the codes' lock). A revoke (not Log out) then removes, in one locked
  write, every live device whose `pairedBy` is one of the revoked sessions and every device those
  paired, ending their tokens, streams and codes; the response adds `devices` (a count). A failed
  write still leaves the session revoked and answers 500 `devices_not_revoked`. A code redeemed
  while its session is revoked pairs nothing: `add` asks `sessionAlive` under the file lock, which
  the revoke takes only after dropping the session (409 `creator_gone`, not counted).
  Session ids live in memory: an id whose session is gone (a restart, Log out, a revoke whose write
  failed) still revokes its devices on `DELETE /api/mux/signins/{id}` (`signedOut: false`, audit
  `signedOut="false"`), 404 `unknown_session` when it paired none
- **Sign-in link** (`server/login_link.go`, `server/cli_login_link.go`): `url --open` and the
  panel's open key. `POST /api/mux/login-links` → `{token, expiresIn}` for the CLI only (Basic, which the container's CLI socket
  signs in as, or local socket, else 403 `full_needs_password`), single use, 30 s, 5 waiting. When another user's listener
  holds the port the CLI makes no token and opens the plain link with a warning (on Windows this
  rests on the table's PID even for the native server, whose token comes over its pipe but is posted
  by the browser over TCP; while the server listens, another account cannot bind its port on the same
  address or, with `--lan`, any, by Microsoft's different-account bind table, which
  `SO_EXCLUSIVEADDRUSE` does not change, so the server does not set it); otherwise it writes `<stateDir>/run/login-<16 hex>.html` (0600,
  `O_EXCL`, `no-referrer`) and opens the path; the page posts `t`/`hash` to `/login/link` (a `localhost` link posts to
  `127.0.0.1`: `::1` could be another user's listener, unseen by `lsof` on macOS)
  (urlencoded, 8 KB; the only cross-site exception is `Origin: null`). A valid token starts a
  `link` session and answers 200 + `meta refresh` (no script; a 303 would keep the navigation
  cross-site and drop the Strict cookie); a dead one shows the form, not rate limited. `safeNext`
  never returns `/login/link`; `hash` only `#` + URI-safe bytes, 512. Files older than 2 min are
  swept by the CLI and by `serve` at start. With `--no-auth` the plain link opens; with an old
  server or no password it opens with a warning saying why
- **CLI sends no password** (`localRequest`, `tcpRequest`, `checkedRequest` in `server/cli_start.go`;
  `serverRequest`, `containerRequest` in `server/cli_container_request.go`): Termote keeps only the
  hash of each password, so no command has one to send, and none sends Basic auth anywhere. The native
  server is reached over its local socket (CLI local socket above), required with sign-in on; when the
  socket is missing or untrusted, or a read got no answer (a write whose request was sent is never
  sent again), the CLI asks `127.0.0.1:<port>` over TCP without a
  password, which only a server with sign-in off answers, and a 401 there reads as "the server runs
  with sign-in on, but did not answer over its local socket" (`healthNoSocket`), never as a stopped
  server. With web off there is no TCP fallback. A TCP answer is believed only when every socket
  listening on the port runs as the current user or root/SYSTEM (`server/listener_owner*.go`:
  `/proc/net/tcp*` on Linux, `lsof` on macOS, on Windows the listener table
  `TCP_TABLE_OWNER_MODULE_LISTENER` and the token SID of the process at each owner PID, a process
  that cannot be opened, not created strictly before its socket was bound (the PID may have gone to
  another process; a clock stepped back between the server's start and its bind does it too, until a
  restart), with no bind time, or with an unreadable token, a service's included, counting as
  another user's), checked once the connection is made and before the request is written on it; on
  Linux the server end of that connection (its uid in `/proc/net/tcp*`) must be trusted too;
  otherwise the status reads "untrusted listener" (another user's socket seen) or "unverified
  listener" (the port answers but no listener is seen: a runtime forwarding it without a proxy
  process, macOS without `lsof`). The saved container's port (`isContainerPort`; a port the
  registered native server is saved on too stays the native server's) is reached through the
  container's CLI socket instead (Container CLI socket below), never over TCP with a password
- **Container CLI socket** (`server/container_socket.go`, `server/cli_socket_request.go`,
  `server/cli_container_request.go`): `container up` passes `TERMOTE_CONTAINER_CLI_SOCKET_DIR=/tmp/termote-cli`
  (the container's own `/tmp`, never the state volume, which outlives it), and the container's server
  opens one socket there, `cli.sock`, required with sign-in on. It is the CLI socket only: no machine
  bridge, no desktop socket, and none of what a native socket dir turns on (claude-hook, plan limits,
  sign-in link files). A connection there is signed in as Basic auth with the password was (`authBasic`,
  full role), never as `authLocal`, so every route only the native CLI may use refuses it as it refused
  the password; code running in the container can open it, as it could read the password the
  container's environment held before. The host reaches it only with `<runtime> exec -i termote
  /usr/local/bin/termote socket-request <METHOD> <path>`, which refuses to run outside a container
  or without `TERMOTE_CONTAINER_CLI_SOCKET_DIR` (on the host it could only reach the caller's own
  sockets) and sends only a fixed list (`socketRequestRoutes`): `GET` health and system; devices `GET`, `POST
  pair` and `DELETE <id>`; signins `GET`, `DELETE` all and `DELETE <id>`; `POST` login-links; ids
  `[A-Za-z0-9_-]{1,128}`. The body comes on stdin, at most 4 KB. Its one-line JSON answer is untrusted
  (the container's code, root on rootless docker and on Windows, can print anything): the exec is
  stopped after 15 s, at most 64 KB is read, it must be exactly one JSON object with no unknown field
  and a status from 100 to 599, and every string in its body loses its control characters
  (`parseContainerAnswer`, `stripControlJSON`) before anything prints it. A container running an
  image from before `socket-request` gets a message naming `termote container up`, and `update`
  says the same while one runs
- **Error sanitization**: internal errors logged server-side only, generic messages returned to clients
- **Content-Security-Policy** (`server/security_headers.go`): on every response, `script-src 'self'`
  plus the `sha256` of the inline theme script in the served `index.html` (hashed at startup,
  so a changed `TERMOTE_PWA_DIR` page needs a restart), `style-src 'self' 'unsafe-inline'`,
  `img-src 'self' data: blob:` (`blob:`: images the PWA read from `files/raw`; an SVG is shown as a `data:` URL, never a `blob:` one, which opened in a tab would be a document of this origin: `imageSource` in `pwa/src/hooks/use-image-blob.ts` never takes the response's type for a `blob:` URL, which gets the raster type the first bytes show, else `application/octet-stream`, and treats as SVG what has no raster signature and is typed SVG (MIME essence), named `.svg` or starts with `<`), `connect-src 'self'` + `ws://`/`wss://` of the request's `Host` (a
  name or IPv4) + `https://api.github.com`, `worker-src`/`manifest-src 'self'`,
  `object-src 'none'`, `base-uri`/`form-action 'self'`, `frame-ancestors 'none'`; plus
  `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer` (`same-origin` on the pages
  with the sign-in or pairing form, see Sign-in form), `X-Frame-Options: DENY`.
  The Mermaid sandbox page (exactly the path of a served `assets/mermaid-sandbox-*.html`, each
  hashed at startup; another spelling of the path or another name gets the app's policy, never
  framed) gets its own instead (`sandboxPolicy`): `default-src 'none'`,
  `script-src` its one inline script's `sha256` (`'none'` without the page), `worker-src blob:`,
  `base-uri`/`form-action 'none'`, `frame-ancestors 'self'` with `X-Frame-Options: SAMEORIGIN`,
  and `sandbox allow-scripts`, so it is an opaque origin even opened on its own. Its iframe's
  navigation is same-site and carries the session cookie like any page load.
  The HTML preview route (exactly `/api/mux/panes/{p}/files/html` or
  `/api/machines/{16 hex}/mux/panes/{p}/files/html`, `isHTMLPreviewPath`; a trailing or doubled slash,
  another suffix or an upper-case machine id gets the app's policy, never framed) gets
  `htmlPreviewPolicy` in place of the app's, chosen by its own `scripts=1`: `sandbox` (or `sandbox
  allow-scripts` with `script-src 'unsafe-inline'`), `default-src 'none'`, inline style, `data:`
  images, `base-uri`/`form-action 'none'`, `frame-ancestors 'self'` and no `X-Frame-Options` (the app's
  `frame-ancestors 'none'` and `script-src` would stop its frame and its scripts; a second policy added
  to the app's would be enforced with it). Previewing an HTML file in [`files-read.md`](files-read.md).
  `isolationHeaders`, wrapped outside `hostGuard` so its 403 carries them too, adds
  `Cross-Origin-Opener-Policy: same-origin`, `Cross-Origin-Resource-Policy: same-origin` and a
  `Permissions-Policy` turning off camera, microphone, geolocation, payment, USB, serial, HID,
  Bluetooth, MIDI and display capture (never the clipboard: paste and copy on select use it).
  Every E2E spec imports `test` from `pwa/e2e/fixtures.ts`, which fails a test on any CSP
  violation
- **Cloudflare hostname** (`--cloudflare <host>`, `server/cloudflare.go`): Termote never runs or
  watches `cloudflared` and never holds a tunnel token; the user runs the tunnel, pointed at
  `http://127.0.0.1:<port>`. The hostname (a DNS name of two labels or more, lower-cased; no scheme,
  port or path) is added to the Host allowlist and implies `CF-Connecting-IP` as the proxy client
  header unless `--proxy-client-header` names another. `start` and `container up` refuse it with
  `--no-auth`, a saved one included, and natively `validateConfig` also refuses `Cloudflare` with `NoAuth`
  (the container's `serve` is not told the hostname; only `container up` refuses there). After
  the server answers, `start`, `container up`, `status` (and `status --json`'s `cloudflareAccess`)
  and `panel` (once when it opens) probe `https://<host>/api/mux/health` from outside: no password,
  no cookie, no redirect followed, 5 s, headers only. A redirect to `/cdn-cgi/access/login` or a 401
  naming `cloudflare-access-protected-resource` is Access (`on`); Termote's own Basic challenge or a
  200 is `off` and prints a warning; anything else (403, 530, unreachable) is `unknown`. The probe
  only warns, never fails a command, and grants nothing: the server never trusts a `Cf-Access-*`
  header. The service worker's `navigateFallbackDenylist` has `/cdn-cgi/`: Access sets its cookie and signs
  out there, which the cached app in its place would prevent (`pwa/e2e/service-worker.spec.ts`)
- **Tailscale mapping**: `serve` removes its `tailscale serve` mapping when it stops (only while
  it still proxies to its port), so the name never leads to a free port another user could take;
  `start --lan` warns when lingering is off (the port is free while the user is logged out)
- **Port in use** (`server/cli_port.go`; `planStart`/`stopAndSave` and `cmdRestart` (plain `restart` and
  `restart --web`) in `server/cli_start.go`, `containerUp` in `server/cli_container.go`): only the CLI, as this user, moves
  a port; `serve` binds the saved port or fails, and no route or socket request changes it. A port in
  use moves only when it is not pinned (`PortPinned`, `TERMOTE_PORT_PINNED` and
  `TERMOTE_CONTAINER_PORT_PINNED`, Windows `PortPinned`, always written; `--port <n>` pins, `--port
  auto` unpins; a config without the key pins a port other than that side's default) and no
  `--cloudflare` or `--proxy-client-header` is set, given or saved (`autoPortAllowed`): a tunnel or
  proxy the user runs points at the port, and would otherwise lead to one another user could take.
  It moves only off a port whose listeners the `listenerOwnerOf` lookup of the health wait sees as
  this user's or root/SYSTEM's (`otherUserHolds`): links, bookmarks, the installed PWA and phones still
  open the old port, and cookies are not bound to a port, so a listener of another user, or one the
  lookup cannot see (unprivileged `lsof` on macOS shows only this user's sockets), fails the command
  as before. A registered service that does not run (`Status`) holds nothing, so its port is checked
  before anything stops, and the dry run reports the move; the server is waited for only when it ran.
  After the running server stopped, its port still answering with no serve process left is handled as
  a port in use, not as a server that did not stop. After `rm -f` the container's own port gets 2 s to
  be released by the runtime's proxy before it moves. When the port cannot move after the running
  server stopped (pinned, a tunnel or proxy, another user's listener, no port free, or Tailscale
  refusing the new one), nothing is saved and the server starts again as it ran, on the old port
  (`startAgain`, with the saved config, which waits for it there), and the error says so.
  The candidates are the default, then the default + 10000 to + 40000, then one the OS assigns
  (`pickPort`), each checked on the bind the server will use (`127.0.0.1`, `0.0.0.0` with `--lan`;
  the container on Windows always `127.0.0.1`). The native server skips the container's saved port
  (the CLI reaches that port through the container, `isContainerPort`) and the container the native server's, on
  every OS; on Windows the container also refuses the registered native server's saved port (exit 2) when the port may not move: given
  with `--port` now or before, or with `--cloudflare`/`--proxy-client-header` set. A port that
  moves after the running server or container stopped is published on Tailscale again
  (`setupTailscale` with the old port as the one it may replace) and, for the Windows container with
  `--lan`, the old portproxy rule is removed. The move is printed (`Port <old> is in use; using
  <new>`) and saved before the server starts; `start` and `restart` (with `--web` too) write it in the
  `start_options` audit line (`portMovedFrom`, `port`; `container up` writes none); the health wait then talks to the new port with the same owner check as any
  other (`TestPickPort`, `TestStartDryRunPortMoves`, `TestRestartWebPortTakenMoves`,
  `TestRestartMovesTheOwnPortTakenAfterStop`, `TestContainerUpPortMoves`,
  `TestContainerUpSkipsTheNativePortOnWindows`, `TestPortPinnedConfig`,
  `TestPortHeldByAnotherUserIsNotMoved`, `TestRestartMovesThePortOfAServiceThatDoesNotRun`,
  `TestPlainRestartMovesItsPort`, `TestPlainRestartKeepsAPortThatMayNotMove`,
  `TestPlainRestartMovesThePortOfAServiceThatDoesNotRun`, `TestRestartStartsAgainWhenNoPortIsFree`,
  `TestContainerUpMovesItsOwnPortAfterRemove`, `TestContainerUpSkipsTheNativeSavedPort`)
- **Config persistence**: the native server and the container each have their own saved password
  (only the username is shared), kept only as an argon2id hash in the PHC format
  (`server/password_hash.go`: m=19 MiB, t=2, p=1, a 16-byte random salt, a 32-byte hash): Unix
  `TERMOTE_PASS_HASH` and `TERMOTE_CONTAINER_PASS_HASH`, Windows `PassHash` (and the container's own
  `PassHash` in `Container`); the config file is chmod 600. A saved hash is read back with its own
  parameters, refused beyond m 64 MiB, t 10 or p 4, or with a salt or hash of another length, so an
  edited config cannot make each sign-in allocate gigabytes or spin. Nothing can show a password
  again: `termote show-password` (`--json` too) only names the commands that set a new one, with
  exit status 1. A config saved before hashes (Unix: AES-256-CBC with an HMAC keyed by the `secret` file, keys
  `TERMOTE_SAVED_PASS`/`TERMOTE_CONTAINER_SAVED_PASS` with their `_MAC`; Windows: DPAPI `EncryptedPass`)
  is only read: its password, decrypted into memory (`legacyPassword`), signs in until the config is
  saved again, and `saveConfig` (`server/cli_config.go`) then writes the hash and removes the
  `secret` file, which protects nothing more. `start`, `restart` and `container up` save at once;
  `serve` saves after running 10 minutes (`configMigrateDelay` in `server/config_migrate.go`, longer
  than `update`'s health wait, so a rollback to an older version still finds the config it reads),
  under the lifecycle lock (busy: tried again after the same delay), reading the config again first,
  and leaves it as it is when a side's password cannot be read. A decryption that fails is retried
  once by `loadConfig` (a save may have replaced the config and `secret` between two reads); one that
  still fails is unreadable and replaced by a new one at that side's next `start` or `container up`.
  `update` (and its rollback) refuses a version older than `firstHashVersion` (2.50.0,
  `hashDowngrade` in `server/cli_update.go`) while the config holds a hash, which that version could
  not read; `--force` goes anyway, and the error names `termote start --fresh` to set a password it
  reads. The password is never written to the systemd unit, launchd plist, Scheduled Task or any
  process command line. `start` and `container up` print a new password (`showAccessInfo`) once,
  only when stdout is a terminal and no Herdr plugin runs them (`HERDR_PLUGIN_ID`); otherwise only the
  username and, to run in the user's own terminal and not through an agent, `termote restart
  --password-stdin` (the container: `termote container up --fresh`) or `termote url --open`, since a
  coding agent's output, a pipe or a log can end up in a transcript or a file. The container never
  gets the native password, nor its own (`server/cli_container.go`, `containerAuth`/`setupAuth` in
  `server/cli_start.go`): `container up` passes the container's hash as `TERMOTE_PASS_HASH` (never
  `TERMOTE_PASS`), in its PID 1's environment, where code running in the container reads it, so it
  opens the container only; `entrypoint.sh` generates no password when it is set.
  `container up` runs with the container's saved password; with none saved (the first up, or a
  config an older version saved, when the container shared the native password) it sets a new one
  and never copies the native one; for an older config it then says once that the container has its
  own password and that the container's browsers sign in and its paired devices pair again (they are
  bound to the password). `start`, `restart` and `update` warn, from the saved config alone (no
  container runtime is asked), while a saved container with sign-in on has no password of its own
  and the native server has one (`sharesNativePassword` in `server/cli_start.go`): a container 2.33.0
  or earlier started, which may still run with the native password; the warning names `termote
  container up`, then `termote start --fresh`, and never a password. `container up --fresh`
  replaces only the container's password, `start --fresh` only the native one; `--no-auth` on
  either side keeps that side's saved password. A password typed at the prompt that equals the
  other side's is refused (a generated one is used), and a generated one never equals it.
  `start`/`restart --password-stdin` (implies `--fresh`; refused while sign-in stays off) reads the new
  native password from the first line of stdin, never argv, without echoing it, and never prints it,
  not even to a terminal (`readStdinPassword`, `showAccessInfo` in `server/cli_start.go`). It reads at most
  256 bytes and the line ending, refusing a longer line at once; an empty one, one under 8 characters or over 256 bytes, one
  with a control character or invalid UTF-8, and the container's own are refused before the running server
  stops, and the error never names it; a dry run reads nothing. Neither
  command writes the other side's password. `restart` with options of `start` (`--fresh` included)
  runs the same checks and saves the same way (`planStart`, `stopAndSave` in `server/cli_start.go`),
  but starts the registered service again without registering it, so its environment stays the one
  of the shell that ran `start`; it refuses without a saved config and a service ("not set up yet")
  and while a saved password cannot be read (saving again would drop it). `start --dry-run` and
  `restart --dry-run` (`dryRunStart`) run every check up to where the running server would stop,
  Tailscale's without publishing, asking nothing; they write no config, secret or service, and their
  JSON (`--json`) holds the options, `hasSavedConfig`, `hasService`, `devicesWillSignOut` and the
  checks' warnings, never a password or a secret (a test checks); a refusal exits as the command
  would, its `[ERROR]` line on stderr and nothing on stdout, and they write no audit line. Once
  `start`, `restart` with options or `restart --web[=false]` saved the config, the CLI appends one
  `audit: start_options command= changed=<option names> [devicesSignedOut] by="cli"` line to the
  server log (`termote.log`, `server/start_audit.go`), or `first="true" options=<names given>` on a
  first start; only option names, never a value (no password, username, host, folder or local user),
  and no line when nothing changed (tests check). It is the user's own log: it helps notice a change,
  it proves nothing.
