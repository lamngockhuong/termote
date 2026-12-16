---
title: "Plan limits"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Plan limits

Plan limits show how much of the Claude and Codex subscription windows (session, weekly) the accounts on
the server's machine have used, so the user can see from a phone when an agent is about to be rate
limited. The numbers come from three sources: what Codex transcripts record (always on), Claude Code's
status line once the user lets Termote become it (`termote statusline`), and the providers' usage APIs
once the user consents to Termote reading the agents' sign-ins. Both opt-ins are off by default and only
a signed-in browser turns them on. Token counts and cost per session are a different feature,
[tokens-and-cost](tokens-and-cost.md).

## Where it is reached

| Entry point                                                                     | Who                                       | Note                                                                                                                                                 |
| ------------------------------------------------------------------------------- | ----------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------- |
| Sidebar chip and its popover (Refresh, confirm a directory)                     | Any device                                | `pwa/src/components/plan-limits-chip.tsx:470-571`                                                                                                    |
| Overview accounts                                                               | Any device                                | Sent in the overview's `accounts`, `server/agent_overview.go:172-174`; see [agent-overview](agent-overview.md)                                       |
| Settings > Usage > Plan limits                                                  | A full device                             | `pwa/src/components/plan-limits-section.tsx:23-28`; see [settings](settings.md)                                                                      |
| `GET /api/mux/plan-limits`, `POST .../refresh`, `.../consent`, `.../statusline` | The PWA                                   | `server/plan_limits_routes.go:78-84`                                                                                                                 |
| `POST /api/mux/plan-limits/report`                                              | `termote statusline`, local socket only   | `server/plan_limits_routes.go:374-381`                                                                                                               |
| `termote statusline`                                                            | Claude Code, on every status line refresh | `server/cli_statusline.go:22-36`                                                                                                                     |
| `termote start --fresh`, `termote uninstall`                                    | The user, CLI                             | `start --fresh` takes the consent back (`server/cli_start.go:735-739`); `uninstall` also puts the status line back (`server/cli_start.go:1771-1776`) |
| Another Termote's Machines                                                      | A browser signed in there                 | `server/plan_limits_routes.go:28-31`; see [machines](machines.md)                                                                                    |

## Behaviour

### Which source wins

- A Claude directory whose status line reported within 30 minutes uses that report, and its usage API is
  not called (`server/plan_limits.go:24-25`, `server/plan_limits.go:45`, `server/plan_limits.go:372-377`).
  Reports count with or without the consent (`server/plan_limits.go:361-373`).
- Otherwise, with the consent on, the provider's usage API is read
  (`server/plan_limits.go:378-410`). A Codex account the API cannot tell keeps the limits its transcripts
  recorded (`server/plan_limits.go:345-353`).

### Which directories are read

- The default directories: `CLAUDE_CONFIG_DIR` and `CODEX_HOME` as saved by `start`, else `~/.claude` and
  `~/.codex` (`server/plan_limits.go:31-34`, `server/plan_limits.go:203-208`). They are read once the
  consent is on.
- A directory a pane's agent runs with is kept in a registry of at most 16 for 24 hours
  (`server/plan_limits.go:50-51`, `server/plan_limits.go:220-249`, `server/agent_overview.go:421-425`).
  Because any program in a pane can name one, it is read only after the user confirms it on its own in
  the chip's popover (`server/plan_limits.go:273-287`, `pwa/src/components/plan-limits-chip.tsx:483`,
  `pwa/src/components/plan-limits-chip.tsx:550-562`). Relative, UNC and device paths are ignored
  (`server/plan_limits.go:222-224`).
- The client confirms by account key, never by path (`server/plan_limits.go:642-671`).

### When a provider is asked

- Only when a client that shows the limits reads the overview with `?limits=1`, at most every 15 minutes
  per account (`server/plan_limits.go:36-40`, `server/plan_limits.go:421-436`). The PWA sends it only while
  plan limits are not set to Off on that device and the page is visible
  (`pwa/src/hooks/use-mux-api.ts:712-720`, `pwa/src/hooks/use-agent-overview.ts:65-72`). Every other read
  gets what is kept.
- Refresh asks every account at once, at most once a minute per account; when all were refreshed within
  the minute it is refused as `plan_limits_throttled` (`server/plan_limits.go:557-607`). With the consent
  off it is `plan_limits_off` (`server/plan_limits.go:566-569`).
- Turning the consent on starts the first reads (`server/plan_limits_routes.go:269-272`).
- A 401 or 403 marks the account expired, and a timeout or refused Keychain read marks it unreadable;
  neither is asked again until its login file changes or a client refreshes
  (`server/plan_limits.go:483-490`, `server/plan_limits.go:430-434`). A 429 waits `Retry-After`, 5 minutes
  at least (`server/plan_limits.go:536-541`). A failed read keeps the last numbers, marked unavailable
  (`server/plan_limits.go:496-503`).
- An expired `expiresAt` sends nothing (`server/plan_limits_claude.go:242`).

### Where the sign-ins are read

- Claude: `<dir>/.credentials.json`, and on macOS first the Keychain through `/usr/bin/security`; the email
  from `.claude.json` (`server/plan_limits_claude.go:36-48`, `server/plan_limits_keychain_darwin.go:23`).
  Codex: `<CODEX_HOME>/auth.json` (`server/plan_limits_codex.go:21-23`). The consent dialog lists exactly
  these places (`server/plan_limits_routes.go:193-214`).
- Tokens go only to `https://api.anthropic.com/api/oauth/usage` and
  `https://chatgpt.com/backend-api/wham/usage` (`server/plan_limits_claude.go:36`,
  `server/plan_limits_codex.go:21`). An answer larger than 64 KiB is dropped
  (`server/plan_limits.go:52`, `server/plan_limits.go:546-550`).

### Consent

- Turning the consent on in Settings opens a dialog listing every place read and the risks (the server, the
  unofficial APIs, the macOS Keychain, the panes' directories) (`pwa/src/components/plan-limits-section.tsx:184-231`).
- Turning it off forgets every confirmed directory and every reading, but keeps when each account was last
  asked, so turning it on again asks no provider within 15 minutes (`server/plan_limits.go:637-671`,
  `server/plan_limits_consent.go:94-105`). A read scheduled or answered after the consent was taken back
  is dropped (`server/plan_limits.go:452-482`).
- `start --fresh` takes the consent back, since whoever had the old password gave it
  (`server/cli_start.go:735-739`).

### The status line source

- Available only on a native server whose install keeps the executable path across updates (release,
  Homebrew or checkout); otherwise the switch shows why (`native_only`, `unstable_install`)
  (`server/plan_limits_routes.go:177-184`, `server/plan_limits.go:706-713`).
- Turning it on puts `'<stableExe>' statusline` in `statusLine.command` of the default Claude directory's
  `settings.json` and of confirmed pane directories (`server/plan_limits_routes.go:308-325`). What it
  replaced is first saved verbatim in a manifest, and only the `statusLine` key changes
  (`server/statusline.go:19-30`, `server/statusline.go:179-230`). A first copy of `settings.json` is kept
  as `settings.json.termote-bak` (`server/statusline.go:510-530`).
- It is refused when an administrator's managed settings set the status line, when `settings.json` cannot
  be read, or when it keeps changing during the write (3 tries) (`server/statusline.go:32-51`).
- Turning it off puts the original back only while the command is still the one Termote installed; a
  status line the user changed since is left alone (outcome `changed`) (`server/statusline.go:232-282`).
- On every refresh `termote statusline` runs the user's original command with the same stdin and prints
  its output and exit status, while sending the windows and the session's context share to the local
  socket within 150 ms; it never loads the config and never uses TCP (`server/cli_statusline.go:22-80`). A
  hook started by a status line that points back at Termote prints an empty line
  (`server/cli_statusline.go:48-51`).
- The server keeps a report only for a directory the manifest lists (`server/plan_limits.go:607-621`);
  a context share is kept for any session (`server/plan_limits_routes.go:392-401`).

### Uninstall

- `termote uninstall` puts back the status line of every directory in the manifest, says for each whether
  it was restored or left alone, and takes the consent back (`server/cli_start.go:1771-1776`,
  `server/statusline.go:532-558`). It does this only when no other install remains
  (`server/cli_start.go:1765-1772`).

### Display on the device

- Settings > Usage > Plan limits chooses Off, Used (default) or Remaining for every place a limit shows,
  and the weekly (default) or session window for the chip; Off takes no consent back
  (`pwa/src/utils/plan-limits.ts:13-25`).

## States

Each account reading is `ok`, `expired`, `unreadable`, `unavailable` or absent
(`server/plan_limits.go:57-64`). The consent is off or on; the status line is installed per directory or
not. N/A for a state diagram: three transitions or fewer each.

## Permissions

| Role                                                                                    | May                                                                                                | May not                                                                                                         |
| --------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------- |
| Browser signed in with the password or a paired device (full)                           | Turn the consent and the status line on or off, confirm directories, refresh, see paths and emails | –                                                                                                               |
| Other full clients: the CLI over the local socket, Basic auth, a server without sign-in | Turn either off, refresh, see paths and emails here                                                | Turn either on (403 `plan_limits_browser_only`, `server/plan_limits_routes.go:41-77`)                           |
| View-only device                                                                        | See the bars                                                                                       | Change anything; see an email or a path (`server/plan_limits_routes.go:56-65`, `server/plan_limits.go:340-343`) |
| Another Termote                                                                         | All routes but the report; paths and emails only to a browser signed in there                      | Send a report (`server/plan_limits_routes.go:374-381`)                                                          |

## Validation and messages

| Rule                                                                                                                                                              | Code                                                                                                   |
| ----------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------ |
| `enabled` required, at most 16 dirs (`server/plan_limits_routes.go:246-249`)                                                                                      | 400                                                                                                    |
| Body at most 4 KiB, a report 16 KiB (`server/plan_limits_routes.go:33-39`)                                                                                        | `plan_limits_too_large`                                                                                |
| Report: at most 16 windows of kind `session` or `weekly`, window up to 62 days, model up to 40 characters, valid context (`server/plan_limits_routes.go:366-432`) | 400                                                                                                    |
| Consent off / refreshed under a minute ago (`server/plan_limits.go:557-558`)                                                                                      | `plan_limits_off` / `plan_limits_throttled`                                                            |
| Status line not possible (`server/statusline.go:40-51`)                                                                                                           | `plan_limits_statusline_native_only`, `_settings_unreadable`, `_managed`, `_busy`, `_unstable_install` |
| Any other failure, details logged only (`server/plan_limits_routes.go:447-457`)                                                                                   | `plan_limits_failed`                                                                                   |

## Data touched

- `<stateDir>/plan-limits/consent.json`: on/off, since when, a salt and the keyed hashes of confirmed
  directories, never a path (`server/plan_limits_consent.go:16-34`). Who changed it goes to an
  `audit: plan_limits_consent` line (`server/plan_limits_routes.go:264-265`).
- `<stateDir>/plan-limits/statusline.json` (the manifest) and Claude Code's `settings.json`
  (`server/statusline.go:23-30`); audit line `plan_limits_statusline` (`server/plan_limits_routes.go:340-341`).
- The agents' login files are read, never written: opened read-only under `os.OpenRoot`
  (`server/plan_limits_claude.go:402-422`).

## Known limits

- A Codex sign-in kept in the OS keyring has no file and is not read. It reads as absent: no API account
  is shown for it, while the limits Codex's transcripts recorded still show
  (`server/plan_limits_claude.go:419-421`, `server/plan_limits.go:72-77`, `server/plan_limits.go:393-396`,
  `server/plan_limits.go:331-336`).
- The usage APIs are not public and may change; the consent dialog names this risk
  (`pwa/src/components/plan-limits-section.tsx:213-221`).
- `brew uninstall` does not run `termote uninstall`, so the status line stays until turned off
  (`website/src/content/docs/usage/overview.mdx:248-250`, a user doc statement not checked in code).

## Open questions

- The user doc lists what `termote uninstall` does but not that `start --fresh` also takes the consent back
  (`server/cli_start.go:735-739`, `website/src/content/docs/usage/overview.mdx:248-249`). Should it? Who
  answers: Lam Ngoc Khuong.
- `uninstall` skips putting the status line back when another install remains
  (`server/cli_start.go:1765-1772`), leaving `settings.json` pointing at Termote. Is that intended, and
  should the user doc say so? Who answers: Lam Ngoc Khuong.
- A Codex keyring sign-in reads as absent in the code (see Known limits), as the security invariant says.
  The user doc says it "reads as unavailable" (`website/src/content/docs/usage/overview.mdx:229-230`) and a
  code comment says "unreadable" (`server/plan_limits_codex.go:17-18`). Should both be corrected to
  "absent"? Who answers: Lam Ngoc Khuong.
