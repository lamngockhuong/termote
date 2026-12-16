---
title: "Settings export, import and agent proposals"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Settings export, import and agent proposals

Settings live in each browser (see [settings.md](settings.md)). Two ways move a set of them into a
browser without clicking through every row. **Export and import** carries one browser's settings to
another through a file or the clipboard. **Agent proposals** let a coding agent on the server's
machine suggest settings with `termote settings propose`; every open browser shows the suggestion,
and the user applies it, or not, in each browser. Both end in the same before/after table, and
nothing changes until **Apply**. The server never learns or applies a browser's settings.

Related: [settings.md](settings.md), [appearance.md](appearance.md),
[orchestrator-agents-cli.md](orchestrator-agents-cli.md), [machines.md](machines.md),
[authentication.md](authentication.md).

## Where it is reached

| Entry point                                                             | Who                                      | Note                                                                                                         |
| ----------------------------------------------------------------------- | ---------------------------------------- | ------------------------------------------------------------------------------------------------------------ |
| Settings → Data: Save to a file, Copy, Import a file…, paste and Review | Any user, view-only included             | `pwa/src/components/settings-modal.tsx:2403-2428`, `pwa/src/components/settings-transfer-section.tsx:27-164` |
| `termote settings schema [--json]`                                      | An agent or user on the server's machine | `server/cli_settings.go:36-59`                                                                               |
| `termote settings propose <json \| ->`                                  | Same, native install only                | `server/cli_settings.go:95-150`                                                                              |
| `POST /api/mux/settings/proposal`                                       | The CLI, over the local socket only      | `server/settings_proposal_routes.go:29-63`                                                                   |
| `GET /api/mux/settings/proposal`                                        | Every browser of this server             | `server/settings_proposal_routes.go:65-79`                                                                   |
| Bar under the top bar: Review, Dismiss                                  | Every browser open on the server         | `pwa/src/App.tsx:3217-3231`, `pwa/src/components/settings-proposal-bar.tsx:11-32`                            |
| Web Push "settings"                                                     | Devices with notifications on            | `server/push_watch.go:183-187`                                                                               |

## Behaviour

### What travels

- One list names every setting that may be proposed or exported: the colour mode, the terminal font
  size, every setting in `termote-settings` except the device-only ones, and the keyboard shortcuts
  (`pwa/src/utils/settings-registry.ts:59-79`). The server reads the same list from
  `server/pwa_settings_schema.json`, and tests check the two match (`pwa/src/utils/settings-registry.ts:1-5`,
  `server/pwa_settings.go:17-23`).
- Device-only settings never travel: the welcome version seen, the language notice, the localhost
  notice, notifications, when a finished turn notifies, in-app alerts, the app badge, the GPU
  renderer, fitting the pane, and the three agent start modes. They need a permission prompt, belong to
  this device's push subscription, or are this device's own choice
  (`pwa/src/hooks/use-settings.ts:410-432`, `server/pwa_settings_schema.json:3-16`).

### Export

- **Save to a file** writes `termote-settings.json`; **Copy** puts the same text on the clipboard,
  with a message on success or failure (`pwa/src/components/settings-transfer-section.tsx:18`, `:44-57`).
- The file is `{"termote": "settings", "v": 1, "values": {…}}` with every setting in the list. The
  shortcuts name every command, `null` for one at its default, so an import reproduces them exactly
  (`pwa/src/utils/settings-registry.ts:246-263`).

### Import

- From a file, or text pasted then **Review** (the button is off while the box is empty)
  (`pwa/src/components/settings-transfer-section.tsx:59-89`, `:123-154`).
- The text must be at most 64 KiB, valid JSON, an object with `termote: "settings"`, version 1 and a
  `values` object. A higher version is refused as coming from a newer Termote
  (`pwa/src/utils/settings-registry.ts:265-290`).
- A readable file opens the before/after table titled "Import settings"; Apply writes the changes
  and says how many were applied (`pwa/src/components/settings-transfer-section.tsx:91-99`, `:155-161`).

### The before/after table

- One row per setting whose value would change, or one per command for shortcuts; a setting already
  at that value has no row (`pwa/src/utils/settings-registry.ts:184-217`).
- A row that cannot apply stays in the table, marked with why (`pwa/src/utils/settings-registry.ts:81-84`,
  `:133-182`, `pwa/src/components/settings-diff-dialog.tsx:16-21`):
  - unknown: this version does not know the setting (a newer server or file);
  - invalid: not a value the setting can take, or a font or folder name with a hidden character;
  - device: a shortcut that does not work on this platform;
  - device-only: set on each device.
- Values show as words where they have one (on/off, empty, default), a shortcut as this platform
  writes it, and hidden characters as `⟨U+XXXX⟩` (`pwa/src/components/settings-diff-dialog.tsx:27-72`).
- **Apply** is off when nothing can apply. It writes each kind of storage once, so every view shows
  the change at once, and never writes a device-only setting (`pwa/src/components/settings-diff-dialog.tsx:174-183`,
  `pwa/src/utils/settings-registry.ts:219-244`).

### Proposing from the CLI

- `settings schema` prints a table of key, values, default and description, then the device-only
  list and an example; `--json` prints the schema file as it is (`server/cli_settings.go:36-59`).
- `settings propose` takes one JSON object as its argument, or `-` to read it from stdin
  (`server/cli_settings.go:98-108`). It checks the proposal itself first and prints every problem,
  sorted by key, exiting 1 (`:109-112`, `server/pwa_settings.go:100-144`).
- It refuses in container mode, which has no local socket, and names Export and Import instead
  (`server/cli_settings.go:113-117`). It says when Termote is not running, when the server is too old,
  or when the server refused (`:118-142`).
- On success it prints the number of changes, the id and the local time it expires, and asks the user
  to open Termote (`server/cli_settings.go:143-149`).

### On the server

- Only a request over the local socket may post; TCP and the machine bridge get 403 `cli_only`,
  signed in or not (`server/settings_proposal_routes.go:29-37`).
- The body is at most 32 KiB (413 `too_large`) and is checked again with the same validator (400
  `invalid_settings` with the problems) (`server/settings_proposal_routes.go:38-53`,
  `server/pwa_settings.go:25-27`).
- The server keeps only the newest proposal, in memory, for 15 minutes on the wall clock. A new one
  replaces the old one (`server/settings_proposal.go:11-21`, `:50-84`).
- It writes one audit line with the id and the key names, never a value
  (`server/settings_proposal_routes.go:55-61`).
- A new proposal sends one Web Push of kind `settings`, with no id or value, at most every 5 minutes,
  so an agent sending a fixed proposal again does not ring the phone each time
  (`server/settings_proposal.go:17-20`, `:60-68`, `server/push_watch.go:183-187`).
- `GET` answers any role with the id, values and expiry, or 404 `not_found`; another site's page is
  refused; the answer is never cached (`server/settings_proposal_routes.go:65-79`).

### In the browser

- The browser asks for a proposal only when the server says it offers them and no machine is open
  (`pwa/src/App.tsx:540-547`, `server/mux.go:243-246`). The session list names the current proposal;
  the browser fetches it once, and retries 5 s after a failed fetch
  (`pwa/src/hooks/use-settings-proposal.ts:87-136`).
- The bar shows only when at least one value would change in this browser, and gives that count
  (`pwa/src/App.tsx:563-566`, `:3217-3219`).
- **Review** opens the table on the proposal as it is at that moment. If a newer proposal arrives, or
  this one expires or disappears (a server restart), the table says so and Apply turns off
  (`pwa/src/App.tsx:3220-3225`, `:3264-3276`, `pwa/src/components/settings-diff-dialog.tsx:94-123`).
- **Apply** applies, shows a toast with the count and hides the proposal; **Dismiss** only hides it.
  Either way this browser never shows that proposal again, and its other tabs hide it at once
  (`pwa/src/App.tsx:571-579`, `:3227-3229`, `pwa/src/hooks/use-settings-proposal.ts:14-74`). Where storage
  refuses the seen-list write, it shows again after a reload; the list keeps the last 10 ids
  (`pwa/src/hooks/use-settings-proposal.ts:17`, `:62-73`).
- The bar goes away when the proposal expires, by the server's clock corrected for this device's
  offset (`pwa/src/hooks/use-settings-proposal.ts:76-85`, `:147-153`).

## Permissions

| Role                                  | May                                                                                          | May not                                                                     |
| ------------------------------------- | -------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------- |
| Process of the server's OS user (CLI) | Propose settings over the local socket                                                       | Propose over TCP or the bridge (`server/settings_proposal_routes.go:29-37`) |
| Full-rights browser                   | Export, import, review, apply or dismiss a proposal                                          | Propose                                                                     |
| View-only browser                     | Same as full rights: these are its own settings (`server/settings_proposal_routes.go:65-66`) | Propose                                                                     |
| Browser with a machine open           | Export and import                                                                            | See this server's proposal (`pwa/src/App.tsx:545`)                          |

## Validation and messages

| Rule                                                                    | Message or code                                                                            | Source                                                                       |
| ----------------------------------------------------------------------- | ------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------- |
| Proposal is one JSON object, not empty, at most 32 KiB                  | CLI problem lines; 400 `invalid_settings`, 413 `too_large`                                 | `server/pwa_settings.go:103-118`, `server/settings_proposal_routes.go:38-53` |
| Key known and not device-only; value within the schema's type and range | `unknown setting (see: termote settings schema)`, `set on the device only, never proposed` | `server/pwa_settings.go:119-131`, `:147-183`                                 |
| Font and folder names: no control or hidden characters, byte limits     | Per-key reason                                                                             | `server/pwa_settings.go:194-248`                                             |
| Shortcut chord in normal form, not refused on every platform            | Per-key reason                                                                             | `server/pwa_settings.go:250-356`                                             |
| Import file errors                                                      | `settings.transfer.error.json`, `.format`, `.version`, `.tooLarge`                         | `pwa/src/components/settings-transfer-section.tsx:20-25`                     |
| File unreadable, save failed, copy failed                               | `settings.transfer.readFailed`, `.saveFailed`, `.copyFailed`                               | `pwa/src/components/settings-transfer-section.tsx:50`, `:56`, `:85`          |
| Copied, applied (with count)                                            | `settings.transfer.copied`, `settings.transfer.applied`                                    | `pwa/src/components/settings-transfer-section.tsx:55`, `:98`                 |
| Nothing can apply                                                       | `settings.diff.nothing`                                                                    | `pwa/src/components/settings-diff-dialog.tsx:124-128`                        |
| Skipped rows                                                            | `settings.diff.skip.unknown`, `.invalid`, `.device`, `.deviceOnly`                         | `pwa/src/components/settings-diff-dialog.tsx:16-21`                          |
| Stale table                                                             | `settings.diff.stale`, `settings.diff.gone`                                                | `pwa/src/components/settings-diff-dialog.tsx:119-123`                        |

## Data touched

- Browser `localStorage`: `termote-settings`, `termote-theme`, `terminal-font-size`,
  `termote-shortcuts` when applying (`pwa/src/utils/settings-registry.ts:219-244`), and
  `termote-settings-proposal-seen` with the last 10 proposal ids applied or dismissed
  (`pwa/src/hooks/use-settings-proposal.ts:14-17`).
- Server memory: the newest proposal only (`server/settings_proposal.go:36-48`). The audit log: id and
  key names (`server/settings_proposal_routes.go:60-61`).
- The security rules for this feature are in `docs/security-invariants/pwa.md` (Settings proposals).

## Known limits

- Container mode cannot propose: it has no local socket (`server/cli_settings.go:113-117`).
- A proposal is lost when the server restarts, and only the newest one is kept
  (`server/settings_proposal.go:11-14`, `:50-59`).
- A browser with a machine open does not see its own server's proposal until it goes back
  (`pwa/src/App.tsx:545`).
- When storage refuses the write, Apply stops at `termote-settings` with an error in the console: the theme,
  font size and shortcuts in the same set are not written, and no message or toast shows. For an import the
  "applied" message does not show; for a proposal it is not marked seen and the bar stays
  (`pwa/src/utils/settings-registry.ts:239-242`, `pwa/src/hooks/use-settings.ts:601-607`,
  `pwa/src/components/settings-transfer-section.tsx:95-98`, `pwa/src/App.tsx:575-578`). Read from the code,
  not tried on a device.

## Open questions

1. The import error `settings.transfer.error.format` writes the product name in lower case ("an
   export of termote settings", `pwa/src/i18n/messages/en/settings.ts:946`), against the naming rule in
   `CLAUDE.md`. Should it read "Termote"? — Lam Ngoc Khuong
2. The user doc lists only notifications, the app badge, the GPU and fit-pane as staying on each
   device (`website/src/content/docs/usage/settings.mdx:745-752`); the code also keeps when a turn
   notifies, in-app alerts and the agent start modes there (`pwa/src/hooks/use-settings.ts:419-432`).
   Should the doc list them? — Lam Ngoc Khuong
