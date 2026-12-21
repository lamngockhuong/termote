---
title: "Authentication"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-19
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

| Entry point                                     | Who                                      | Note                                                            |
| ----------------------------------------------- | ---------------------------------------- | --------------------------------------------------------------- |
| `termote start [--user <name>] [--fresh]`       | The machine's owner                      | Sets the username and the password, saved in the config         |
| `termote start --no-auth`                       | The machine's owner                      | Turns sign-in off                                               |
| `termote restart --fresh` / `--password-stdin`  | The machine's owner, in their terminal   | Sets a new password (see Forgot the password)                   |
| `/login` (GET form, POST check)                 | A browser                                | Shown in place of any page load that is not signed in           |
| HTTP Basic auth on any request                  | `curl`, a script                         | The CLI never sends it                                          |
| `POST /api/mux/logout`                          | A signed-in browser                      | Settings menu's Log out                                         |
| `termote url --open` sign-in link               | The machine's owner                      | A single-use token valid 30 seconds (`server/login_link.go:25`) |
| Settings > Devices & sign-in, `termote signins` | A full client                            | Lists browsers signed in with the password, signs them out      |
| Local socket                                    | The CLI run by the server's own OS user  | Signed in as full with no password (`server/local_socket.go`)   |
| The container's CLI socket                      | The host's CLI, through `socket-request` | Signed in as Basic auth, full (`server/container_socket.go`)    |

## Behaviour

### Username and password

- When `--user` is not given, the saved username is kept, and with none saved it is `admin`
  (`server/cli_start.go:169`, `server/cli_config.go:119`, `server/cli.go:22`).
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
- The server refuses to start with sign-in on and an empty password, or with a username containing `:`
  (`server/guard.go:249`).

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

- **A page load with no session** gets the sign-in form with HTTP 401, not a Basic auth prompt; other
  requests get 401, with a `WWW-Authenticate` challenge only when the client sent no `Sec-Fetch-Mode`
  (`server/serve.go:1602`).
- **Form POST:** the username is trimmed of spaces (a phone keyboard suggestion adds one), then both
  values are checked, the password first, then the username in constant time, with no short-circuit
  (`credsMatch` in `server/serve.go`). A hash is checked with argon2id, at most 2 at once; past 16
  waiting or 5 seconds the answer is 503 "The server is busy. Try again in a moment." with
  `Retry-After`, and the attempt is not counted (`verifyGate` in `server/password_verifier.go`). A match starts a
  session, writes an `audit:` line `login via form` and redirects to the `next` page
  (`server/serve.go:1669`). A wrong pair answers 401 with "Wrong username or password."
  (`server/serve.go:1662`).
- **Basic auth:** a right pair signs the request in as full; only a browser is given a session cookie,
  so CLI and `curl` requests do not fill the session list (`server/serve.go:1910`, `server/serve.go:1926`).
- **Order of checks on a request:** public PWA files (`/manifest.webmanifest`, `/sw.js`, root
  `workbox-*.js`) need no sign-in; then the local socket; then the session cookie; then a paired device's
  cookie; then Basic auth (`server/serve.go:1857`, `server/serve.go:1882`, `server/serve.go:1888`,
  `server/serve.go:1506`).

### Session cookie

- The cookie `termote_session` is `HttpOnly`, `SameSite=Strict`, `Path=/`, lives 24 hours, and is
  `Secure` when the request came over HTTPS directly or through a proxy (`server/serve.go:1519`,
  `server/serve.go:1562`, `server/guard.go:285`).
- At most 256 sessions are live; a new one past that pushes out the least recently used, whose browser
  signs in again (`server/serve.go:1524`, `server/sessions.go:81`). A Basic auth sign-in never pushes one
  out: it is refused as busy instead (`server/sessions.go:77-80`, `server/serve.go:368-373`).
- Sessions are held in memory: a restart signs every browser out (`server/sessions.go:52-53`,
  `server/signin_routes.go:110-112`; `website/src/content/docs/usage/security.mdx:172`).
- Log out ends the session on the server, closes its streams and expires the cookie; it needs no
  credentials and counts as no failure (`server/serve.go:1814`). On a paired device it revokes that
  device (see [device-pairing.md](device-pairing.md)).

### Brute-force rate limiter

Each attempt is counted as a failure before the password is compared, and refunded when it proves right
or sent no credentials, so a burst of parallel guesses cannot all pass (`server/serve.go:1414`,
`server/serve.go:1910`).

| Key the attempt counts under                                             | Blocked after, within one minute | Citation               |
| ------------------------------------------------------------------------ | -------------------------------- | ---------------------- |
| The client's address (or `px:`/`ts:` key, below)                         | 5 failures                       | `server/serve.go:1185` |
| The client's IPv6 /64                                                    | 20 failures                      | `server/serve.go:1191` |
| Every client through a proxy together, or every loopback client together | 30 failures                      | `server/serve.go:1204` |

- The key is the address a proxy reports in the `--proxy-client-header` header (`CF-Connecting-IP` with
  `--cloudflare`); else, with `--tailscale` and a loopback request, the tailnet login; else the request's
  address. A request over the desktop app's socket always counts as one client (`server/serve.go:1251`).
- The proxy header is trusted only on a request that came over loopback (from any source only in the
  container); otherwise it is ignored. Of `X-Forwarded-For` only the last entry counts
  (`server/serve.go:1268-1282`).
- A sign-in link token is never counted against the limiter: a wrong or expired one only shows the
  expired-link message (`server/serve.go:1673-1677`, `server/serve.go:1708-1711`). Only the CLI (Basic
  auth or the local socket) can make one, and at most 5 wait at once, the oldest going first
  (`server/login_link.go:27`, `server/login_link.go:50-52`).
- A blocked form POST answers 429 with "Too many failed attempts. Wait a minute and try again."; a
  blocked Basic auth request answers 429 (`server/serve.go:1657`, `server/serve.go:1907`).
- Pairing codes have a limiter of their own, so mistyped codes never lock out the password
  (`server/device_routes.go:22`).

### Host allowlist and cross-site guard

- **Host allowlist:** a request whose `Host` is not `localhost`, `127.0.0.1`, `::1`, a name added with
  `--allow-host`, or (with LAN on) the address the request arrived on is refused with 403 "Host … is not
  allowed. The server log (termote logs) names the command that allows it." The command
  `termote start --allow-host <name>` goes to the server log only (`server/guard.go:18`,
  `server/guard.go:62`, `server/guard.go:122`). There is no wildcard: `--allow-host *` is refused
  (`server/cli_config.go:770`).
- **Cross-site writes:** an `/api/` write whose `Sec-Fetch-Site` is not `same-origin`, or whose `Origin`
  host is not allowed, gets 403; one whose body is not `application/json` gets 415, except the image and
  file upload routes (`server/guard.go:171`, `server/guard.go:228`). The `/login`, `/pair` and sign-in
  link POSTs are checked for a foreign Origin before the rate limiter counts them (`server/guard.go:176`,
  `server/login.go:142`).
- The guards run outside sign-in, so a refused Host never reaches the password check
  (`server/serve.go:828`).

### Signed-in browsers (signins)

- `GET /api/mux/signins` lists the password sessions: id, signed in, last used, expiry, how (form, basic,
  link), address and browser, with the caller's own marked current (`server/signin_routes.go:64`,
  `server/sessions.go:172`). `termote signins` prints the same table (`server/cli_signins.go:49`).
- `DELETE /api/mux/signins/{id}` signs one out; `DELETE /api/mux/signins` signs out every session but
  the caller's own, and from the CLI (which has none) every one (`server/signin_routes.go:89`,
  `server/signin_routes.go:101`). CLI form: `termote signins revoke <id>|--all`
  (`server/cli_signins.go:28`).
- Signing a session out also revokes the devices it paired and the devices those paired; Log out does
  not (`server/signin_routes.go:25`, `server/device_store.go:545`). When the devices cannot be removed
  the answer is 500 `devices_not_revoked` (`server/signin_routes.go:12`).
- An id whose session is already gone still revokes the devices it paired; with none, 404
  `unknown_session` (`server/signin_routes.go:110-122`).

### Sign-in off (`--no-auth`)

- Every request is served as full, with no identity (`server/auth_role.go:75`). Pairing and signins
  routes answer 501 `unsupported` (`server/device_routes.go:364`, `server/signin_routes.go:28`).
- `start` warns that anyone who reaches the port gets a shell, louder with LAN or Tailscale on
  (`server/cli_start.go:1817`). It is refused with `--cloudflare`, and with Herdr or herdr-core unless
  `--allow-herdr-no-auth`/`--allow-hc-no-auth` is also given (`server/guard.go:258-271`).

### Localhost notice

- A page opened through `localhost` shows a banner offering the same page at `127.0.0.1`, until it is
  dismissed (`pwa/src/components/localhost-notice.tsx:10-38`, `pwa/src/App.tsx:3277-3278`). That is
  another origin: the sign-in cookie does not follow, so the browser signs in again there
  (`pwa/src/components/localhost-notice.tsx:10-13`).

## States

N/A: a session is either live or gone (expired, pushed out, signed out, revoked); there is no state
machine with more than one transition (`server/sessions.go:121`).

## Permissions

| Role                                         | May                                                                                       | May not                                                                                                                                                                          |
| -------------------------------------------- | ----------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Password (session, Basic auth, local socket) | Everything; list and sign out browsers; pair full or view devices                         | A password session cannot make a sign-in link; only Basic auth or the local socket can (`server/login_link.go:50`, `server/auth_role.go:35`)                                     |
| Full paired device                           | Every write; list browsers                                                                | Sign a browser out, pair a full device, make a sign-in link (403 `full_needs_password`) (`server/signin_routes.go:35`, `server/device_routes.go:401`, `server/login_link.go:50`) |
| View-only paired device                      | Watch terminal, Chat, Files/Changes; Log out                                              | Any write method on any path (403 `view_only`) (`server/auth_role.go:136`); list browsers                                                                                        |
| Not signed in                                | Public PWA files, `/login`, `/login/link`, `/pair`, Log out (`server/serve.go:1866-1876`) | Anything else (401)                                                                                                                                                              |

A role left empty or unknown on a record reads as view, never full (`server/auth_role.go:73`).

## Validation and messages

| Rule                           | Field                       | Message / code                                             |
| ------------------------------ | --------------------------- | ---------------------------------------------------------- |
| Wrong username or password     | form `username`, `password` | Form error text, HTTP 401 (`server/serve.go:1662`)         |
| Too many checks at once        | any                         | Form error text or 503, `Retry-After` (`server/serve.go`)  |
| Too many failures              | any                         | Form error text, HTTP 429 (`server/serve.go:1657`)         |
| Form body not form-encoded     | Content-Type                | 415 (`server/serve.go:1642`)                               |
| Cross-site form POST           | Origin                      | 403 "cross-site request rejected" (`server/serve.go:1638`) |
| Expired or used sign-in link   | `t`                         | `linkExpiredMsg` (`server/login_link.go:94`)               |
| Revoke a sign-in from a device | caller                      | `full_needs_password` (`server/signin_routes.go:35`)       |
| Unknown sign-in id             | `{id}`                      | `unknown_session` (`server/signin_routes.go:9`)            |

## Data touched

- The username and the password's argon2id hash in the saved config (`saveConfig` in
  `server/cli_config.go`); a config from before hashes loses its encrypted password and the `secret`
  file when it is saved again.
- Sessions and sign-in link tokens: memory only (`server/sessions.go:67`, `server/login_link.go:34`).
- `audit:` lines in the server log: `login` for form and link sign-ins, `revoke-session` for a signins
  revoke, `session-ended` for a session that expired or was pushed out (`server/serve.go:1669`,
  `server/serve.go:1716`, `server/signin_routes.go:93`, `server/signin_routes.go:123`,
  `server/sessions.go:118-123`). Basic auth and a password session's Log out are not logged; a Log out on
  a paired device logs its revoke (`server/serve.go:1814-1850`, `server/serve.go:1835`).

## Known limits

- Restarting the server signs every browser out; paired devices stay
  (`website/src/content/docs/usage/security.mdx:172`).
- Behind a proxy that sets no client header, every client shares one rate-limit key
  (`server/serve.go:1204`).
- There is one username per server; there are no per-user accounts.

## Open questions

- The interactive password prompt always reads "Enter the password for admin" even when `--user` names
  another user (`server/cli_start.go:1090`). Is that intended? Who answers: Lam Ngoc Khuong.
- `security.mdx:63` says only "Failed sign-ins and wrong pairing codes are rate limited", without the
  numbers (5 per client, 20 per /64, 30 shared, per minute). Should the user doc state them? Who
  answers: Lam Ngoc Khuong.
