---
title: "Authentication"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-29
---

# Authentication

Termote protects the terminal with one saved username and password per server, and keeps only an
argon2id hash of the password, so nothing can show it again. A browser signs in on
the `/login` form (or with HTTP Basic auth), gets a session cookie for 24 hours, and from then on every
request carries that cookie. The CLI on the same machine signs in by itself and never sends the password. Wrong passwords are rate
limited per client, and two request guards (the Host allowlist and the cross-site check) refuse requests
before any password is compared. Paired devices, which sign in without the password, are in
[device-pairing.md](device-pairing.md).

## Where it is reached

| Entry point                                     | Who                                      | Note                                                                      |
| ----------------------------------------------- | ---------------------------------------- | ------------------------------------------------------------------------- |
| `termote start [--user <name>] [--fresh]`       | The machine's owner                      | Sets the username and the password, saved in the config                   |
| `termote start --no-auth`                       | The machine's owner                      | Turns sign-in off                                                         |
| `termote restart --fresh` / `--password-stdin`  | The machine's owner, in their terminal   | Sets a new password (see Forgot the password)                             |
| `/login` (GET form, POST check)                 | A browser                                | Shown in place of any page load that is not signed in                     |
| HTTP Basic auth on any request                  | `curl`, a script                         | The CLI never sends it                                                    |
| `POST /api/mux/logout`                          | A signed-in browser                      | Settings menu's Log out                                                   |
| `termote url --open` sign-in link               | The machine's owner                      | A single-use token valid 30 seconds (`server/login_link.go#loginLinkTTL`) |
| Settings > Devices & sign-in, `termote signins` | A full client                            | Lists browsers signed in with the password, signs them out                |
| Local socket                                    | The CLI run by the server's own OS user  | Signed in as full with no password (`server/local_socket.go`)             |
| The container's CLI socket                      | The host's CLI, through `socket-request` | Signed in as Basic auth, full (`server/container_socket.go`)              |

## Behaviour

### Username and password

- When `--user` is not given, the saved username is kept, and with none saved it is `admin`
  (`server/cli_start.go#mergeSaved`, `server/cli_config.go#savedConfig.authUser`,
  `server/cli.go#adminUser`).
- The password is saved only as an argon2id hash (`hashPassword` in `server/password_hash.go`); a
  config saved before hashes is read once more, its password hashed when it is saved again (by
  `start`, `restart` or `container up` at once, by `serve` after 10 minutes:
  `server/config_migrate.go`).
- When a password is saved and `--fresh` is not given, `start` reuses it (`setupAuth` in
  `server/cli_start.go`). With `--fresh`, or when the saved one cannot be used (an edited hash, an old
  encrypted one whose key is gone), a new one is set: read from stdin with `--password-stdin`, typed at
  an interactive prompt, or generated as 12 random letters and digits (`newPassword` in
  `server/cli_start.go`, `generatePassword` in `server/cli_config.go`). The native server and the container each keep their own password: a
  typed password equal to the other side's is replaced by a generated one, with a warning, and a
  generated one never equals it (`newPassword` in `server/cli_start.go`).
- A new password is printed once, only when stdout is a terminal and not inside a Herdr plugin action;
  otherwise the username and the commands to run in the user's own terminal, not through an agent:
  `termote restart --password-stdin` (the container: `termote container up --fresh`) or `termote url
  --open` (`showAccessInfo` in `server/cli_start.go`). `termote show-password` no longer shows
  anything: it names those commands and exits 1 (`cmdShowPassword` in `server/cli_menu.go`).
- A new password removes the paired devices of the old one (`pruneDevices` in `server/cli_start.go`,
  `server/cli_devices.go`). Only `--fresh` also takes back the plan limits consent; a new password
  set because the saved one could not be used does not.
- Paired devices and push subscriptions are bound to the saved hash (`genSecret` in
  `server/password_verifier.go`): the first save of a config from before hashes signs them all out
  once, silently, and each pairs again.
- The server refuses to start with sign-in on and an empty password, or with a username containing
  `:` (`server/guard.go#validateConfig`).

### Forgot the password

Nothing can show the saved password again. In a terminal of your own (not through a coding agent,
whose transcript would keep it):

- `termote restart --fresh` sets a generated password and prints it once; `termote restart
  --password-stdin` reads one of your own from stdin (at least 8 characters) and never prints it. The
  container's: `termote container up --fresh`.
- To sign in without the password: `termote url --open` opens this machine's browser signed in (a
  single-use link), and `termote pair` makes a code that signs another device in.
- A new password signs out every paired device and every browser of that server; on the native server
  it also takes back the plan limits consent.

### Signing in

- **A page load with no session** gets the sign-in form with HTTP 401, not a Basic auth prompt;
  other requests get 401. Only a client that shows no sign of a browser (no `Sec-Fetch-Mode`,
  `Accept-Language` or `Origin` header: `curl --anyauth`, `wget`) is also asked for Basic credentials
  with `WWW-Authenticate` (`server/serve.go#newBasicAuth`, `server/login.go#fromBrowser`).
- **Form POST:** the username is trimmed of spaces (a phone keyboard suggestion adds one), then both
  values are checked, the password first, then the username in constant time, with no short-circuit
  (`credsMatch` in `server/serve.go`). A hash is checked with argon2id, at most 2 at once; past 16
  waiting or 5 seconds the answer is 503 "The server is busy. Try again in a moment." with
  `Retry-After`, and the attempt is not counted (`verifyGate` in `server/password_verifier.go`). A
  match starts a session, writes an `audit:` line `login via form` and redirects to the `next` page
  (`server/serve.go#newBasicAuth`). A wrong pair answers 401 with "Wrong username or password."
  (`server/serve.go#newBasicAuth`).
- **Basic auth:** a right pair signs the request in as full; only a browser is given a session
  cookie, so CLI and `curl` requests do not fill the session list (`server/serve.go#newBasicAuth`).
  A browser is never asked for them, so it signs in with the form; credentials any client sends are
  checked and counted the same, whatever its headers.
- **Order of checks on a request:** public PWA files (`/manifest.webmanifest`, `/sw.js`, root
  `workbox-*.js`, and the app's icons by exact name, which a phone may read without the cookie when the
  app is added to its home screen) need no sign-in; then the local socket; then the session cookie; then a paired
  device's cookie; then Basic auth (`server/serve.go#newBasicAuth`, `#isPWAPublicPath`).

### Session cookie

- The cookie `termote_session` is `HttpOnly`, `SameSite=Strict`, `Path=/`, lives 24 hours, and is
  `Secure` when the request came over HTTPS directly or through a proxy
  (`server/serve.go#sessionCookieName`, `#newBasicAuth`, `server/guard.go#requestIsHTTPS`).
- At most 256 sessions are live; a new one past that pushes out the least recently used, whose
  browser signs in again (`server/serve.go#maxSessions`, `server/sessions.go#sessionAuth.start`). A
  Basic auth sign-in never pushes one out: it is refused as busy instead
  (`server/sessions.go#sessionAuth.start`, `server/serve.go#tokenStore.put`).
- Sessions are held in memory: a restart signs every browser out (`server/sessions.go#sessionAuth`,
  `server/signin_routes.go#registerSigninRoutes`;
  `website/src/content/docs/usage/security.mdx#what-it-cannot-prevent`).
- Log out ends the session on the server, closes its streams and expires the cookie; it needs no
  credentials and counts as no failure (`server/serve.go#newBasicAuth`). On a paired device it
  revokes that device (see [device-pairing.md](device-pairing.md)).

### Brute-force rate limiter

Each attempt is counted as a failure before the password is compared, and refunded when it proves
right or sent no credentials, so a burst of parallel guesses cannot all pass
(`server/serve.go#authRateLimiter.reserve`, `#newBasicAuth`).

| Key the attempt counts under                                             | Blocked after, within one minute | Citation                                 |
| ------------------------------------------------------------------------ | -------------------------------- | ---------------------------------------- |
| The client's address (or `px:`/`ts:` key, below)                         | 5 failures                       | `server/serve.go#authMaxFailures`        |
| The client's IPv6 /64                                                    | 20 failures                      | `server/serve.go#authMaxPrefixFailures`  |
| Every client through a proxy together, or every loopback client together | 30 failures                      | `server/serve.go#authMaxProxiedFailures` |

- The key is the address a proxy reports in the `--proxy-client-header` header (`CF-Connecting-IP`
  with `--cloudflare`); else, with `--tailscale` and a loopback request, the tailnet login; else the
  request's address. A request over the desktop app's socket always counts as one client
  (`server/serve.go#rateKey`).
- The proxy header is trusted only on a request that came over loopback (from any source only in the
  container); otherwise it is ignored. Of `X-Forwarded-For` only the last entry counts
  (`server/serve.go#proxyClientIP`).
- A sign-in link token is never counted against the limiter: a wrong or expired one only shows the
  expired-link message (`server/serve.go#newBasicAuth`). Only the CLI (Basic auth or the local
  socket) can make one, and at most 5 wait at once, the oldest going first
  (`server/login_link.go#maxLoginLinks`, `#registerLoginLinkRoutes`).
- A blocked form POST answers 429 with "Too many failed attempts. Wait a minute and try again."; a
  blocked Basic auth request answers 429 (`server/serve.go#newBasicAuth`).
- Pairing codes have a limiter of their own, so mistyped codes never lock out the password
  (`server/device_routes.go#deviceAuth`).

### Host allowlist and cross-site guard

- **Host allowlist:** a request whose `Host` is not `localhost`, `127.0.0.1`, `::1`, a name added
  with `--allow-host`, or (with LAN on) the address the request arrived on is refused with 403 "Host
  … is not allowed. The server log (termote logs) names the command that allows it." The command
  `termote start --allow-host <name>` goes to the server log only (`server/guard.go#loopbackHosts`,
  `#hostAllowlist.allows`, `#hostGuard`). There is no wildcard: `--allow-host *` is refused
  (`server/cli_config.go#validateHostName`).
- **Cross-site writes:** an `/api/` write whose `Sec-Fetch-Site` is not `same-origin`, or whose
  `Origin` host is not allowed, gets 403; one whose body is not `application/json` gets 415, except
  the image and file upload routes (`server/guard.go#writeGuard`, `#crossSiteRejection`). The
  `/login`, `/pair` and sign-in link POSTs are checked for a foreign Origin before the rate limiter
  counts them (`server/guard.go#writeGuard`, `server/login.go#foreignLoginOrigin`).
- **A form whose page is not known:** a `/login` or `/pair` POST with `Origin: null` and no
  `Sec-Fetch-Site` gets the form again, HTTP 403, with a line saying nothing was checked, to try
  again, and what to use if it comes back (HTTPS, `termote url --open`). No password or code is
  checked and nothing is counted (`server/login.go#unknownFormPage`, `#unknownPageMsg`). A page left
  open from before an update may show it once. The forms' pages are sent with
  `Referrer-Policy: same-origin`, so a browser names their Origin, and are never cached
  (`server/login.go#setFormPageHeaders`).
- The guards run outside sign-in, so a refused Host never reaches the password check
  (`server/serve.go#buildServerWith`).

### Signed-in browsers (signins)

- `GET /api/mux/signins` lists the password sessions: id, signed in, last used, expiry, how (form,
  basic, link), address and browser, with the caller's own marked current
  (`server/signin_routes.go#registerSigninRoutes`, `server/sessions.go#sessionAuth.list`).
  `termote signins` prints the same table (`server/cli_signins.go#cli.listSignins`).
- `DELETE /api/mux/signins/{id}` signs one out; `DELETE /api/mux/signins` signs out every session
  but the caller's own, and from the CLI (which has none) every one
  (`server/signin_routes.go#registerSigninRoutes`). CLI form: `termote signins revoke <id>|--all`
  (`server/cli_signins.go#cli.cmdSignins`).
- Signing a session out also revokes the devices it paired and the devices those paired; Log out
  does not (`server/signin_routes.go#registerSigninRoutes`,
  `server/device_store.go#deviceStore.revokePairedBy`). When the devices cannot be removed the
  answer is 500 `devices_not_revoked` (`server/signin_routes.go#errSessionDevicesKept`).
- An id whose session is already gone still revokes the devices it paired; with none, 404
  `unknown_session` (`server/signin_routes.go#registerSigninRoutes`).

### Sign-in off (`--no-auth`)

- Every request is served as full, with no identity (`server/auth_role.go#requestRole`). Pairing and
  signins routes answer 501 `unsupported` (`server/device_routes.go#registerDeviceRoutes`,
  `server/signin_routes.go#registerSigninRoutes`).
- `start` warns that anyone who reaches the port gets a shell, louder with LAN or Tailscale on
  (`server/cli_start.go#cli.warnExposure`). It is refused with `--cloudflare`, and with Herdr or
  herdr-core unless `--allow-herdr-no-auth`/`--allow-hc-no-auth` is also given
  (`server/guard.go#validateConfig`).

### Localhost notice

- A page opened through `localhost` shows a banner offering the same page at `127.0.0.1`, until it
  is dismissed (`pwa/src/components/localhost-notice.tsx#LocalhostNotice`,
  `pwa/src/App.tsx#LocalhostNotice`). That is another origin: the sign-in cookie does not follow, so
  the browser signs in again there (`pwa/src/components/localhost-notice.tsx#LocalhostNotice`).

## States

N/A: a session is either live or gone (expired, pushed out, signed out, revoked); there is no state
machine with more than one transition (`server/sessions.go#sessionAuth.endAs`).

## Permissions

| Role                                         | May                                                                                          | May not                                                                                                                                                                                                                                  |
| -------------------------------------------- | -------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Password (session, Basic auth, local socket) | Everything; list and sign out browsers; pair full or view devices                            | A password session cannot make a sign-in link; only Basic auth or the local socket can (`server/login_link.go#registerLoginLinkRoutes`, `server/auth_role.go#isCLI`)                                                                     |
| Full paired device                           | Every write; list browsers                                                                   | Sign a browser out, pair a full device, make a sign-in link (403 `full_needs_password`) (`server/signin_routes.go#registerSigninRoutes`, `server/device_routes.go#registerDeviceRoutes`, `server/login_link.go#registerLoginLinkRoutes`) |
| View-only paired device                      | Watch terminal, Chat, Files/Changes; Log out                                                 | Any write method on any path (403 `view_only`) (`server/auth_role.go#denyViewWrites`); list browsers                                                                                                                                     |
| Not signed in                                | Public PWA files, `/login`, `/login/link`, `/pair`, Log out (`server/serve.go#newBasicAuth`) | Anything else (401)                                                                                                                                                                                                                      |

A role left empty or unknown on a record reads as view, never full
(`server/auth_role.go#requestRole`).

## Validation and messages

| Rule                           | Field                       | Message / code                                                         |
| ------------------------------ | --------------------------- | ---------------------------------------------------------------------- |
| Wrong username or password     | form `username`, `password` | Form error text, HTTP 401 (`server/serve.go#newBasicAuth`)             |
| Too many checks at once        | any                         | Form error text or 503, `Retry-After` (`server/serve.go`)              |
| Too many failures              | any                         | Form error text, HTTP 429 (`server/serve.go#newBasicAuth`)             |
| Form body not form-encoded     | Content-Type                | 415 (`server/serve.go#newBasicAuth`)                                   |
| Cross-site form POST           | Origin                      | 403 "cross-site request rejected" (`server/serve.go#newBasicAuth`)     |
| Form's page not known          | Origin                      | 403, `unknownPageMsg` (`server/login.go#unknownPageMsg`)               |
| Expired or used sign-in link   | `t`                         | `linkExpiredMsg` (`server/login_link.go#linkExpiredMsg`)               |
| Revoke a sign-in from a device | caller                      | `full_needs_password` (`server/signin_routes.go#registerSigninRoutes`) |
| Unknown sign-in id             | `{id}`                      | `unknown_session` (`server/signin_routes.go#errUnknownSession`)        |

## Data touched

- The username and the password's argon2id hash in the saved config (`saveConfig` in
  `server/cli_config.go`); a config from before hashes loses its encrypted password and the `secret`
  file when it is saved again.
- Sessions and sign-in link tokens: memory only (`server/sessions.go#newSessionAuth`,
  `server/login_link.go#newLoginLinkStore`).
- `audit:` lines in the server log: `login` for form and link sign-ins, `revoke-session` for a
  signins revoke, `session-ended` for a session that expired or was pushed out
  (`server/serve.go#newBasicAuth`, `server/signin_routes.go#registerSigninRoutes`,
  `server/sessions.go#sessionAuth.endAs`). Basic auth and a password session's Log out are not
  logged; a Log out on a paired device logs its revoke (`server/serve.go#newBasicAuth`).

## Known limits

- Restarting the server signs every browser out; paired devices stay
  (`website/src/content/docs/usage/security.mdx#what-it-cannot-prevent`).
- Behind a proxy that sets no client header, every client shares one rate-limit key
  (`server/serve.go#authMaxProxiedFailures`).
- There is one username per server; there are no per-user accounts.
- Over plain HTTP, a browser or extension that always sends `Origin: null` cannot sign in with the form;
  HTTPS or `termote url --open` can (`server/login.go#unknownFormPage`). The forms were tried on
  Chrome, Firefox and WebKit on Linux, not on a real iPhone or a Safari before 16.4.
- A script that sends `Accept-Language` or `Origin` and waits to be asked for Basic credentials is not
  asked: it must send them with the request, as `curl -u` does (`server/login.go#fromBrowser`).

## Open questions

- The interactive password prompt always reads "Enter the password for admin" even when `--user`
  names another user (`server/cli_start.go#cli.setupAuth`). Is that intended? Who answers: Lam Ngoc
  Khuong.
- `website/src/content/docs/usage/security.mdx#what-the-server-enforces` says only "Failed sign-ins
  and wrong pairing codes are rate limited", without the numbers (5 per client, 20 per /64, 30
  shared, per minute). Should the user doc state them? Who answers: Lam Ngoc Khuong.
