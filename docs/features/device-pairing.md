---
title: "Device pairing"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Device pairing

Pairing lets a phone or a colleague's browser sign in to Termote without being told the password. Someone
who is already signed in makes a one-time code such as `ABCDE-FGHJK`; the new device types it on the
`/pair` page (or opens the link or QR code), and from then on that device signs in by its own cookie. Each
paired device has a name, a role (`view` or `full`) and a time limit, and can be revoked on its own without
changing the password. Pairing needs sign-in on, so it does not exist with `--no-auth`. How the password
itself works is in [authentication.md](authentication.md).

## Where it is reached

| Entry point                                           | Who                 | Note                                                                               |
| ----------------------------------------------------- | ------------------- | ---------------------------------------------------------------------------------- |
| `termote pair [--role] [--name] [--expires] [--json]` | The machine's owner | Prints the code, a link and a QR code (`server/cli_devices.go:253`)                |
| Settings > Devices & sign-in > Pair a device          | A full client       | Role, how long it stays signed in, name, then the code and QR                      |
| `/pair` (GET form, POST code)                         | The new device      | Also reached from the sign-in page's "Have a pairing code?" (`server/login.go:71`) |
| `termote devices`, `termote devices revoke <id>`      | The machine's owner | List and revoke (`server/cli_devices.go:334`, `server/cli_devices.go:392`)         |
| Settings > Devices & sign-in list                     | A full client       | Same list, with Revoke                                                             |
| Expiry timer                                          | Nobody              | Ends a device when its time limit passes (`server/device_routes.go:82`)            |
| `termote start --fresh`                               | The machine's owner | Removes every device of the old password (`server/cli_devices.go:438`)             |

## Behaviour

### Making a code

- A code is 10 Crockford base32 characters, shown as two groups of 5, valid for 5 minutes and for one use
  only. At most 5 codes wait at once; a sixth answers 409 `too_many_codes` (`server/device_pairing.go:16`,
  `server/device_pairing.go:23`, `server/device_pairing.go:70`).
- Codes are held in memory and only as a SHA-256 hash; a restart forgets them (`server/device_pairing.go:13`, `server/device_pairing.go:52`).
- `termote pair` defaults to role `view` and a device valid 30 days; `--expires` takes `12h`, `7d`, `2w`
  (1 hour to 400 days) or `never` (`server/cli_devices.go:21`, `server/cli_devices.go:27`,
  `server/cli_devices.go:257`).
- With the web port off (`--web=false`), `pair` prints no link: the code is typed in the desktop app
  (`server/cli_devices.go:306`).
- `pair --json` prints one JSON object with the code, role, name, expiry, validity and which server made
  it (`native` or `container`); the desktop app reads it (`server/cli_devices.go:238`). See
  [desktop-app.md](desktop-app.md).
- The PWA's `POST /api/mux/devices/pair` answers the code, its expiry, a countdown in seconds, a link
  naming the host the browser used, and the QR code as a PNG data URL (`server/device_routes.go:381`).
- The PWA's Pair a device sheet starts on View only and sends `view` when the caller cannot pair a full
  device (`pwa/src/components/pair-device-sheet.tsx:157`, `pwa/src/components/pair-device-sheet.tsx:200`).
  Its default limit is 30 days, or the longest a device with a limit may pick
  (`pwa/src/components/pair-device-sheet.tsx:67`).

### Who may pair what

- Only the password (a session, Basic auth, the local socket) pairs a `full` device; a paired device
  asking for one gets 403 `full_needs_password` (`server/device_routes.go:401`).
- A device with a time limit pairs only devices with one, and none that outlasts it; asking for no limit
  from such a device answers 400 `invalid_validity` (`server/device_routes.go:187`). The store cuts the
  limit again when the code is used (`server/device_store.go:443`).
- When the device or browser session that made a code is revoked, its waiting codes are dropped
  (`server/device_pairing.go:122`, `server/device_routes.go:128`).

### Redeeming a code on `/pair`

- The code is read forgivingly: dashes and spaces dropped, upper-cased, `O` read as `0` and `I`/`L` as `1`
  (`server/device_pairing.go:137`).
- The device is named by the code's name, else the name typed on the form, else its browser
  ("iPhone Safari") (`server/pair_page.go:134`).
- The POST is refused with 403 when it is cross-site and with 415 when it is not form-encoded, before
  anything is counted (`server/serve.go:1739-1746`, `server/login.go:133`).
- A browser already signed in with the password or as a full device, or whose cookies name more than one
  live device with none chosen, is refused with 409 "This browser is already signed in. Log out first to
  pair it as another device." A view-only device may pair again; its old device is then revoked
  (`server/serve.go:1754-1759`, `server/serve.go:1804`).
- With no code waiting, a guess answers "Wrong or expired code." and is not counted
  (`server/serve.go:1763`). Otherwise wrong codes are rate limited by a limiter separate from the
  password's, with the same limits (5 per client, 20 per IPv6 /64, 30 shared, per minute) but never keyed
  by a tailnet login: past the limit, 429 "Too many wrong codes. Wait a minute and try again."
  (`server/serve.go:1541-1544`, `server/serve.go:1768-1771`, `server/device_routes.go:22`).
- A wrong guess uses up no code. The right code is gone once redeemed, whether the device is then added
  or not (`server/device_pairing.go:103-118`).
- At most 50 devices are paired; past that, 409 "Too many paired devices. Revoke one, then ask for a new
  code." (`server/device_store.go:32`, `server/serve.go:1788`). A code whose maker was revoked meanwhile
  answers "This code is no longer valid. Ask for a new code." (`server/serve.go:1792`).
- Success sets the device cookie and redirects to `/` (`server/serve.go:1807`).

### The device cookie

- The cookie is named `termote_device_<8 hex>` after the store, so two servers on one host name do not
  clear each other's (`server/device_store.go:203`). It is `HttpOnly`, `SameSite=Strict`, 400 days, and
  is never issued again; the device ends by revoke or by its time limit (`server/device_store.go:35`,
  `server/device_routes.go:267`).
- Only a hash of the device token is stored (`server/device_store.go:97`). Records are bound to the
  current username and the saved password hash (`genSecret`, `server/password_verifier.go`): after a
  password change, or the first save of a config from before hashes, they stop signing in, and `start --fresh`
  removes them (`server/device_store.go:199`, `server/device_store.go:583`).

### Listing

- `termote devices` prints id, name, role, paired, last used, valid until (`never`, a date, or
  `expired`) and paired by (`server/cli_devices.go:334`). "Paired by" reads "the password (kept when a
  browser signs out)", "unknown" (a record from before it was kept), "a signed-in browser (<id>)", the
  pairing device's name, or "a removed device" (`server/cli_devices.go:374-381`).
- Settings > Devices & sign-in shows each device's role and last use, where it came from, and its time
  limit or "Expired"; Revoke asks first, naming the devices it takes along and warning for a full device
  (`pwa/src/components/devices-section.tsx:43-68`, `:195-198`, `:274-284`).

### Revoking, and the cascade

- **`devices revoke <id>` or Settings Revoke:** removes the device and every device it paired, in one
  write, then ends what each holds: stream tokens, open streams, its waiting codes, push subscriptions
  and the alert destination it set (`server/device_store.go:509`, `server/device_routes.go:128`,
  `server/device_routes.go:449`). One level is enough: only a full device pairs, and what it pairs is
  view-only (`server/device_store.go:506`).
- **Revoking a full device** prints a warning to run `start --fresh`, since it could open a terminal
  (`server/cli_devices.go:429`).
- **Log out on a paired device** revokes only that device; the devices it paired stay
  (`server/device_store.go:499`, `server/serve.go:1828`).
- **Signing out a browser session** (`signins revoke`) revokes the devices that session paired and the
  devices those paired (`server/device_routes.go:169`, `server/device_store.go:545`).
- **Expiry:** a timer ends every device past its limit and writes an `audit:` line `device-expired`; each
  open stream also checks at every ping (`server/device_routes.go:102`, `server/device_routes.go:121`).

## States

```mermaid
stateDiagram-v2
    [*] --> CodeWaiting: pair (CLI or Settings)
    CodeWaiting --> [*]: 5 minutes pass, redeemed, or maker revoked
    CodeWaiting --> Paired: right code on /pair
    Paired --> [*]: revoked (itself or its parent), Log out, time limit, password changed
```

## Permissions

| Role                                | May                                                                                                                           | May not                                                                 |
| ----------------------------------- | ----------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------- |
| Password (session, Basic auth, CLI) | Pair `view` or `full`, any limit or none; list; revoke any device                                                             | N/A                                                                     |
| Full paired device                  | Pair `view` within its own limit; list; revoke any device, with no check on who paired it (`server/device_routes.go:449-466`) | Pair `full` (`server/device_routes.go:401`)                             |
| View-only paired device             | Log out (revokes itself)                                                                                                      | Pair, list, revoke: 403 `view_only` (`server/device_routes.go:382`)     |
| Not signed in                       | Open `/pair` and type a code                                                                                                  | Anything else                                                           |
| `--no-auth` server                  | N/A                                                                                                                           | Pairing routes answer 501 `unsupported` (`server/device_routes.go:364`) |

A view-only device holds at most 2 open terminals (`server/stream.go:130`). What else it can and cannot
see is listed in `website/src/content/docs/usage/devices.mdx` ("View only").

## Validation and messages

| Rule                                | Field      | Code                                                                       |
| ----------------------------------- | ---------- | -------------------------------------------------------------------------- |
| Role not `full` or `view`           | `role`     | `invalid_role` (`server/device_store.go:68`)                               |
| Name too long or with control chars | `name`     | `invalid_name` (`server/device_store.go:69`, `server/device_store.go:729`) |
| Validity outside 1 h – 400 days     | `validFor` | `invalid_validity` (`server/device_routes.go:17`)                          |
| Too many waiting codes              | N/A        | `too_many_codes` (`server/device_pairing.go:23`)                           |
| Too many devices                    | N/A        | `too_many_devices` (`server/device_store.go:66`)                           |
| Maker revoked                       | N/A        | `creator_gone` (`server/device_store.go:72`)                               |
| Unknown id on revoke                | `{id}`     | `unknown_device` (`server/device_store.go:67`)                             |

The PWA maps `too_many_codes`, `invalid_name`, `view_only`, `full_needs_password`, `creator_gone` and
`invalid_validity` to strings of their own under `settings.pair.*`; any other code shows
`settings.pair.failed` (`pwa/src/components/pair-device-sheet.tsx:100-118`).

## Data touched

- `<stateDir>/devices/devices.json` and `key.json`, under a file lock (`server/device_store.go:29`).
  In the container they live in the `termote-state-<uid>` volume
  (`website/src/content/docs/usage/devices.mdx:88`).
- Waiting codes: memory only.
- `audit:` lines `pair-code` (`server/device_routes.go:415`), `pair` (`server/serve.go:1799`), `revoke`
  (`server/device_routes.go:465`, `server/serve.go:1804`, `server/serve.go:1835`), `device-expired`
  (`server/device_routes.go:121`) and `device-gone` (`server/device_routes.go:54`).

## Known limits

- A device paired with `never` stays signed in until revoked; a cookie is shared by every service on the
  same host name (`website/src/content/docs/usage/devices.mdx:63`).
- An iOS home-screen app does not share cookies with Safari, so a scanned QR code cannot sign it in; it
  uses "Have a pairing code?" (`website/src/content/docs/usage/devices.mdx:44`).
- A device a browser paired before 2.0.1 is listed as paired with the password and stays when that
  browser signs out (`server/cli_devices.go:371`, `server/cli_devices.go:377`).

## Open questions

- A server restart forgets every waiting code (`server/device_pairing.go:13`), but
  `website/src/content/docs/usage/devices.mdx` says only that a code "works once and expires after 5
  minutes". Should the user doc say a restart ends it too? Who answers: Lam Ngoc Khuong.
- A full paired device can revoke any device, including a full one the password paired and the desktop
  app's (`server/device_routes.go:449-466`), while it may not sign a browser out. Is that intended? Who
  answers: Lam Ngoc Khuong.
