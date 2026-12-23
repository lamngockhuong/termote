---
title: "Plan limits"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-23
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

| Entry point                                                                     | Who                                       | Note                                                                                                                                                                |
| ------------------------------------------------------------------------------- | ----------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Sidebar chip and its popover (Refresh, confirm a directory)                     | Any device                                | `pwa/src/components/plan-limits-chip.tsx#AccountUsageStrip`                                                                                                         |
| Overview accounts                                                               | Any device                                | Sent in the overview's `accounts`, `server/agent_overview.go#agentAPI.handleOverview`; see [agent-overview](agent-overview.md)                                      |
| Settings > Usage > Plan limits                                                  | A full device                             | `pwa/src/components/plan-limits-section.tsx#PlanLimitsSection`; see [settings](settings.md)                                                                         |
| `GET /api/mux/plan-limits`, `POST .../refresh`, `.../consent`, `.../statusline` | The PWA                                   | `server/plan_limits_routes.go#agentAPI.registerPlanLimitsRoutes`                                                                                                    |
| `POST /api/mux/plan-limits/report`                                              | `termote statusline`, local socket only   | `server/plan_limits_routes.go#agentAPI.handlePlanLimitsReport`                                                                                                      |
| `termote statusline`                                                            | Claude Code, on every status line refresh | `server/cli_statusline.go`                                                                                                                                          |
| `termote start --fresh`, `termote uninstall`                                    | The user, CLI                             | `start --fresh` takes the consent back (`server/cli_start.go#cli.stopAndSave`); `uninstall` also puts the status line back (`server/cli_start.go#cli.cmdUninstall`) |
| Another Termote's Machines                                                      | A browser signed in there                 | `server/plan_limits_routes.go`; see [machines](machines.md)                                                                                                         |

## Behaviour

### Which source wins

- A Claude directory whose status line reported within 30 minutes uses that report, and its usage
  API is not called (`server/plan_limits.go#planFreshFor`, `#planLimits.accountsWithLoading`).
  Reports count with or without the consent
  (`server/plan_limits.go#planLimits.accountsWithLoading`).
- Otherwise, with the consent on, the provider's usage API is read
  (`server/plan_limits.go#planLimits.accountsWithLoading`). A Codex account the API cannot tell
  keeps the limits its transcripts recorded
  (`server/plan_limits.go#planLimits.accountsWithLoading`).

### Which directories are read

- The default directories: `CLAUDE_CONFIG_DIR` and `CODEX_HOME` as saved by `start`, else
  `~/.claude` and `~/.codex` (`server/plan_limits.go#planLimits.defaultDirs`). They are read once
  the consent is on.
- A directory a pane's agent runs with is kept in a registry of at most 16 for 24 hours
  (`server/plan_limits.go#planRegistryMax`, `#planRegistryKeep`, `#planLimits.seen`,
  `server/agent_overview.go#agentAPI.summarizePane`). Because any program in a pane can name one, it
  is read only after the user confirms it on its own in the chip's popover
  (`server/plan_limits.go#planLimits.pendingDirs`,
  `pwa/src/components/plan-limits-chip.tsx#pending`, `#ConfirmDialog`). Relative, UNC and device
  paths are ignored (`server/plan_limits.go#planLimits.seen`).
- The client confirms by account key, never by path (`server/plan_limits.go#planLimits.setConsent`).

### When the panes are read for it

- The accounts need the panes' agents only for the limits Codex transcripts record and for the
  directories the agents run with. While only the chip shows them, the PWA reads the overview with
  `?only=accounts` (`pwa/src/hooks/use-agent-overview.ts#useOverviewAccounts`), and the server reads
  the panes for it once a minute at most; a newer read of every pane, such as an open overview's, is
  used instead (`server/agent_overview_accounts.go#overviewAccountsEvery`,
  `#agentAPI.overviewAccounts`). What a Codex transcript records can so show up to a minute late in
  the chip; the status line's reports and the usage APIs' numbers do not wait for it.
- A read made before the first snapshot, or with no agent running, is not kept, so the first one with
  panes has the Codex numbers. Until one read got through every pane, one that did not is made again
  at the next request, 3 times in all; after that, a pane a read misses keeps the account it gave before,
  and a pane gone keeps none (`server/agent_overview_accounts.go#overviewAccountsTries`, `#keptAccounts.keep`).

### When a provider is asked

- Only when a client that shows the limits reads the overview with `?limits=1`, at most every 15
  minutes per account (`server/plan_limits.go#planLimits.dueLocked`). The PWA sends it only while
  plan limits are not set to Off on that device and the page is visible
  (`pwa/src/hooks/use-mux-api.ts#fetchOverview`, `pwa/src/hooks/use-agent-overview.ts#read`). Every
  other read gets what is kept.
- Refresh asks every account at once, at most once a minute per account; when all were refreshed
  within the minute it is refused as `plan_limits_throttled` (`server/plan_limits.go#errPlanOff`,
  `#errPlanThrottled`, `#planLimits.refresh`). With the consent off it is `plan_limits_off`
  (`server/plan_limits.go#planLimits.refresh`).
- Turning the consent on starts the first reads
  (`server/plan_limits_routes.go#agentAPI.handlePlanLimitsConsent`).
- A 401 or 403 marks the account expired, and a timeout or refused Keychain read marks it
  unreadable; neither is asked again until its login file changes or a client refreshes
  (`server/plan_limits.go#planLimits.fetch`, `#planLimits.dueLocked`). A 429 waits `Retry-After`, 5
  minutes at least (`server/plan_limits.go#planLimits.send`). A failed read keeps the last numbers,
  marked unavailable (`server/plan_limits.go#planLimits.fetch`).
- An expired `expiresAt` sends nothing (`server/plan_limits_claude.go#planLimits.fetchClaude`).

### Where the sign-ins are read

- Claude: `<dir>/.credentials.json`, and on macOS first the Keychain through `/usr/bin/security`;
  the email from `.claude.json` (`server/plan_limits_claude.go#claudeUsageURL`,
  `server/plan_limits_keychain_darwin.go#readKeychain`). Codex: `<CODEX_HOME>/auth.json`
  (`server/plan_limits_codex.go#codexUsageURL`, `#codexAuthFile`, `#codexClaimsKey`). The consent
  dialog lists exactly these places (`server/plan_limits_routes.go#planLimits.places`).
- Tokens go only to `https://api.anthropic.com/api/oauth/usage` and
  `https://chatgpt.com/backend-api/wham/usage` (`server/plan_limits_claude.go#claudeUsageURL`,
  `server/plan_limits_codex.go#codexUsageURL`). An answer larger than 64 KiB is dropped
  (`server/plan_limits.go#planBodyMax`, `#planLimits.send`).

### Consent

- Turning the consent on in Settings opens a dialog listing every place read and the risks (the
  server, the unofficial APIs, the macOS Keychain, the panes' directories)
  (`pwa/src/components/plan-limits-section.tsx#PlanLimitsSection`).
- Turning it off forgets every confirmed directory and every reading, but keeps when each account
  was last asked, so turning it on again asks no provider within 15 minutes
  (`server/plan_limits.go#planLimits.setConsent`,
  `server/plan_limits_consent.go#planConsent.enable`). A read scheduled or answered after the
  consent was taken back is dropped (`server/plan_limits.go#planLimits.fetch`).
- `start --fresh` takes the consent back, since whoever had the old password gave it
  (`server/cli_start.go#cli.stopAndSave`).

### The status line source

- Available only on a native server whose install keeps the executable path across updates (release,
  Homebrew or checkout); otherwise the switch shows why (`native_only`, `unstable_install`)
  (`server/plan_limits_routes.go#planLimits.view`, `server/plan_limits.go#newServePlanLimits`).
- Turning it on puts `'<stableExe>' statusline` in `statusLine.command` of the default Claude
  directory's `settings.json` and of confirmed pane directories
  (`server/plan_limits_routes.go#agentAPI.handlePlanLimitsStatusline`). What it replaced is first
  saved verbatim in a manifest, and only the `statusLine` key changes
  (`server/statusline.go#statuslineInstaller.install`). A first copy of `settings.json` is kept as
  `settings.json.termote-bak` (`server/statusline.go#removeSettingsBackup`, `#backupSettings`).
- It is refused when an administrator's managed settings set the status line, when `settings.json`
  cannot be read, or when it keeps changing during the write (3 tries)
  (`server/statusline.go#statuslineManifestFile`).
- Turning it off puts the original back only while the command is still the one Termote installed; a
  status line the user changed since is left alone (outcome `changed`)
  (`server/statusline.go#statuslineOutcome`).
- On every refresh `termote statusline` runs the user's original command with the same stdin and
  prints its output and exit status, while sending the windows and the session's context share to
  the local socket within 150 ms; it never loads the config and never uses TCP
  (`server/cli_statusline.go#statuslineStdinMax`). A hook started by a status line that points back
  at Termote prints an empty line (`server/cli_statusline.go#cli.cmdStatusline`).
- The server keeps a report only for a directory the manifest lists
  (`server/plan_limits.go#planLimits.report`); a context share is kept for any session
  (`server/plan_limits_routes.go#agentAPI.handlePlanLimitsReport`).

### Uninstall

- `termote uninstall` puts back the status line of every directory in the manifest, says for each
  whether it was restored or left alone, and takes the consent back
  (`server/cli_start.go#cli.cmdUninstall`, `server/statusline.go#cli.restoreStatuslines`,
  `#cli.revokePlanLimits`). It does this only when no other install remains
  (`server/cli_start.go#cli.cmdUninstall`).

### Display on the device

- Settings > Usage > Plan limits chooses Off, Used (default) or Remaining for every place a limit
  shows, and the weekly (default) or session window for the chip; Off takes no consent back
  (`pwa/src/utils/plan-limits.ts#PLAN_LIMITS_MODES`).

## States

Each account reading is `ok`, `expired`, `unreadable`, `unavailable` or absent
(`server/plan_limits.go#planOK`). The consent is off or on; the status line is installed per
directory or not. N/A for a state diagram: three transitions or fewer each.

## Permissions

| Role                                                                                    | May                                                                                                | May not                                                                                                                                     |
| --------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------- |
| Browser signed in with the password or a paired device (full)                           | Turn the consent and the status line on or off, confirm directories, refresh, see paths and emails | –                                                                                                                                           |
| Other full clients: the CLI over the local socket, Basic auth, a server without sign-in | Turn either off, refresh, see paths and emails here                                                | Turn either on (403 `plan_limits_browser_only`, `server/plan_limits_routes.go#errPlanBrowserOnly`)                                          |
| View-only device                                                                        | See the bars                                                                                       | Change anything; see an email or a path (`server/plan_limits_routes.go#planMaySee`, `server/plan_limits.go#planLimits.accountsWithLoading`) |
| Another Termote                                                                         | All routes but the report; paths and emails only to a browser signed in there                      | Send a report (`server/plan_limits_routes.go#agentAPI.handlePlanLimitsReport`)                                                              |

## Validation and messages

| Rule                                                                                                                                                                                                                                         | Code                                                                                                   |
| -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------ |
| `enabled` required, at most 16 dirs (`server/plan_limits_routes.go#agentAPI.handlePlanLimitsConsent`)                                                                                                                                        | 400                                                                                                    |
| Body at most 4 KiB, a report 16 KiB (`server/plan_limits_routes.go#planLimitsBody`)                                                                                                                                                          | `plan_limits_too_large`                                                                                |
| Report: at most 16 windows of kind `session` or `weekly`, window up to 62 days, model up to 40 characters, valid context (`server/plan_limits_routes.go#statuslineContext.valid`, `#agentAPI.handlePlanLimitsReport`, `#validReportWindows`) | 400                                                                                                    |
| Consent off / refreshed under a minute ago (`server/plan_limits.go#errPlanOff`, `#errPlanThrottled`)                                                                                                                                         | `plan_limits_off` / `plan_limits_throttled`                                                            |
| Status line not possible (`server/statusline.go#errStatuslineNativeOnly`)                                                                                                                                                                    | `plan_limits_statusline_native_only`, `_settings_unreadable`, `_managed`, `_busy`, `_unstable_install` |
| Any other failure, details logged only (`server/plan_limits_routes.go#writePlanError`)                                                                                                                                                       | `plan_limits_failed`                                                                                   |

## Data touched

- `<stateDir>/plan-limits/consent.json`: on/off, since when, a salt and the keyed hashes of
  confirmed directories, never a path (`server/plan_limits_consent.go#planConsentFile`,
  `#planConsent`). Who changed it goes to an `audit: plan_limits_consent` line
  (`server/plan_limits_routes.go#agentAPI.handlePlanLimitsConsent`).
- `<stateDir>/plan-limits/statusline.json` (the manifest) and Claude Code's `settings.json`
  (`server/statusline.go`); audit line `plan_limits_statusline`
  (`server/plan_limits_routes.go#agentAPI.handlePlanLimitsStatusline`).
- The agents' login files are read, never written: opened read-only under `os.OpenRoot`
  (`server/plan_limits_claude.go#readPlanFile`).

## Known limits

- A Codex sign-in kept in the OS keyring has no file and is not read. It reads as absent: no API
  account is shown for it, while the limits Codex's transcripts recorded still show
  (`server/plan_limits_claude.go#readPlanFile`, `server/plan_limits.go#planReadingOf`,
  `#planLimits.accountsWithLoading`).
- The usage APIs are not public and may change; the consent dialog names this risk
  (`pwa/src/components/plan-limits-section.tsx#PlanLimitsSection`).
- `brew uninstall` does not run `termote uninstall`, so the status line stays until turned off
  (`website/src/content/docs/usage/overview.mdx#risks`, a user doc statement not checked in code).

## Open questions

- The user doc lists what `termote uninstall` does but not that `start --fresh` also takes the
  consent back (`server/cli_start.go#cli.stopAndSave`,
  `website/src/content/docs/usage/overview.mdx#risks`). Should it? Who answers: Lam Ngoc Khuong.
- `uninstall` skips putting the status line back when another install remains
  (`server/cli_start.go#cli.cmdUninstall`), leaving `settings.json` pointing at Termote. Is that
  intended, and should the user doc say so? Who answers: Lam Ngoc Khuong.
- A Codex keyring sign-in reads as absent in the code (see Known limits), as the security invariant
  says. The user doc says it "reads as unavailable"
  (`website/src/content/docs/usage/overview.mdx#where-the-sign-ins-are-read`) and a code comment
  says "unreadable" (`server/plan_limits_codex.go`). Should both be corrected to "absent"? Who
  answers: Lam Ngoc Khuong.
