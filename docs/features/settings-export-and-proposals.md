---
title: "Settings export, import and agent proposals"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-26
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

| Entry point                                                             | Who                                      | Note                                                                                                                                   |
| ----------------------------------------------------------------------- | ---------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------- |
| Settings → Data: Save to a file, Copy, Import a file…, paste and Review | Any user, view-only included             | `pwa/src/components/settings-modal.tsx#SettingsTransferSection`, `pwa/src/components/settings-transfer-section.tsx#SettingsDiffDialog` |
| `termote settings schema [--json]`                                      | An agent or user on the server's machine | `server/cli_settings.go#cli.settingsSchema`                                                                                            |
| `termote settings propose <json \| ->`                                  | Same, native install only                | `server/cli_settings.go#cli.settingsPropose`                                                                                           |
| `POST /api/mux/settings/proposal`                                       | The CLI, over the local socket only      | `server/settings_proposal_routes.go#postSettingsProposal`                                                                              |
| `GET /api/mux/settings/proposal`                                        | Every browser of this server             | `server/settings_proposal_routes.go#getSettingsProposal`                                                                               |
| Bar under the top bar: Review, Dismiss                                  | Every browser open on the server         | `pwa/src/App.tsx#SettingsProposalBar`, `pwa/src/components/settings-proposal-bar.tsx#SettingsProposalBar`                              |
| Web Push "settings"                                                     | Devices with notifications on            | `server/push_watch.go#pushWatcher.notifySettings`                                                                                      |

## Behaviour

### What travels

- One list names every setting that may be proposed or exported: the colour mode, the terminal font
  size, every setting in `termote-settings` except the device-only ones, the keyboard shortcuts and
  the user's own colour themes
  (`pwa/src/utils/settings-registry.ts#REGISTRY`). The server reads the same list from
  `server/pwa_settings_schema.json`, and tests check the two match
  (`pwa/src/utils/settings-registry.ts`, `server/pwa_settings.go#pwaSettingsSchemaJSON`).
- Device-only settings never travel: the welcome version seen, the language notice, the localhost
  notice, notifications, when a finished turn notifies, in-app alerts, the app badge, the GPU
  renderer, fitting the pane, and the three agent start modes. They need a permission prompt, belong
  to this device's push subscription, or are this device's own choice
  (`pwa/src/hooks/use-settings.ts#DEVICE_ONLY_KEYS`, `server/pwa_settings_schema.json`).

### Export

- **Save to a file** writes `termote-settings.json`; **Copy** puts the same text on the clipboard,
  with a message on success or failure
  (`pwa/src/components/settings-transfer-section.tsx#EXPORT_FILE_NAME`, `#save`, `#copy`).
- The file is `{"termote": "settings", "v": 1, "values": {…}}` with every setting in the list (the
  user's own themes only when there are some). The
  shortcuts name every command, `null` for one at its default, so an import reproduces them exactly
  (`pwa/src/utils/settings-registry.ts#EXPORT_VERSION`, `#exportSettings`).

### Import

- From a file, or text pasted then **Review** (the button is off while the box is empty)
  (`pwa/src/components/settings-transfer-section.tsx#review`, `#onFile`,
  `#SettingsTransferSection`).
- The text must be at most 64 KiB, valid JSON, an object with `termote: "settings"`, version 1 and a
  `values` object. A higher version is refused as coming from a newer Termote
  (`pwa/src/utils/settings-registry.ts#IMPORT_MAX_BYTES`, `#ImportError`, `#parseImport`).
- A readable file opens the before/after table titled "Import settings"; Apply writes the changes
  and says how many were applied (`pwa/src/components/settings-transfer-section.tsx#apply`,
  `#SettingsDiffDialog`).

### The before/after table

- One row per setting whose value would change, or one per command for shortcuts; a setting already
  at that value has no row (`pwa/src/utils/settings-registry.ts#diffSettings`).
- A row that cannot apply stays in the table, marked with why
  (`pwa/src/utils/settings-registry.ts#SkipReason`, `#checkValue`, `#shortcutChange`,
  `pwa/src/components/settings-diff-dialog.tsx#SKIP_LABEL`):
  - unknown: this version does not know the setting (a newer server or file);
  - invalid: not a value the setting can take, or a font or folder name with a hidden character;
  - device: a shortcut that does not work on this platform;
  - device-only: set on each device;
  - no theme: a chosen theme that would not be there for that mode, once the rows above it applied;
  - themes full: there is no room for one more of the user's own themes.
- Each colour theme has a row of its own, with its name and colours before and after, whether it is in
  use, and the terminal colours hard to read on a dark background; one refused says why
  (`pwa/src/utils/settings-registry.ts#themeChanges`,
  `pwa/src/components/settings-diff-dialog.tsx#ThemeDetails`). Themes are added or replaced, never
  deleted: one the file or proposal does not name stays. A mode whose theme is replaced by
  one without its colours gets a row of its own, back to "Follow style".
- Values show as words where they have one (on/off, empty, default), a shortcut as this platform
  writes it, and hidden characters as `⟨U+XXXX⟩`
  (`pwa/src/components/settings-diff-dialog.tsx#formatSettingValue`).
- **Apply** is off when nothing can apply. It writes each kind of storage once, so every view shows
  the change at once, and never writes a device-only setting. Where storage refuses the
  user's themes or `termote-settings`, nothing is changed and the table says so; if the themes
  already written cannot be put back either, it says that a part went through
  (`pwa/src/components/settings-diff-dialog.tsx#Sheet`,
  `pwa/src/utils/settings-registry.ts#applySettings`).
- The user's themes are read again on Apply: if another tab changed one the table shows, nothing is
  applied and the table shows the new rows (`pwa/src/utils/settings-registry.ts#applyReviewed`,
  `pwa/src/hooks/use-settings-review.ts#useSettingsReview`).

### Proposing from the CLI

- `settings schema` prints a table of key, values, default and description, then the device-only
  list and an example; `--json` prints the schema file as it is
  (`server/cli_settings.go#cli.settingsSchema`).
- `settings propose` takes one JSON object as its argument, or `-` to read it from stdin
  (`server/cli_settings.go#cli.settingsPropose`). It checks the proposal itself first and prints
  every problem, sorted by key, exiting 1 (`server/cli_settings.go#cli.settingsPropose`,
  `server/pwa_settings.go#validateSettingsProposal`).
- It refuses in container mode, which has no local socket, and names Export and Import instead
  (`server/cli_settings.go#cli.settingsPropose`). It says when Termote is not running, when the
  server is too old, or when the server refused (`server/cli_settings.go#cli.settingsPropose`).
- On success it prints the number of changes, the id and the local time it expires, and asks the
  user to open Termote (`server/cli_settings.go#cli.settingsPropose`).

### On the server

- Only a request over the local socket may post; TCP and the machine bridge get 403 `cli_only`,
  signed in or not (`server/settings_proposal_routes.go#postSettingsProposal`).
- The body is at most 32 KiB (413 `too_large`) and is checked again with the same validator (400
  `invalid_settings` with the problems) (`server/settings_proposal_routes.go#postSettingsProposal`,
  `server/pwa_settings.go#maxSettingsProposal`).
- The server keeps only the newest proposal, in memory, for 15 minutes on the wall clock. A new one
  replaces the old one (`server/settings_proposal.go#settingsProposalTTL`, `#settingsPushEvery`,
  `#settingsProposals.put`, `#settingsProposals.get`).
- It writes one audit line with the id and the key names, never a value
  (`server/settings_proposal_routes.go#postSettingsProposal`).
- A new proposal sends one Web Push of kind `settings`, with no id or value, at most every 5
  minutes, so an agent sending a fixed proposal again does not ring the phone each time
  (`server/settings_proposal.go#settingsPushEvery`, `#settingsProposals.put`,
  `server/push_watch.go#pushWatcher.notifySettings`).
- `GET` answers any role with the id, values and expiry, or 404 `not_found`; another site's page is
  refused; the answer is never cached (`server/settings_proposal_routes.go#getSettingsProposal`).

### In the browser

- The browser asks for a proposal only when the server says it offers them and no machine is open
  (`pwa/src/App.tsx#proposal`, `server/mux.go#Caps.SettingsProposals`). The session list names the
  current proposal; the browser fetches it once, and retries 5 s after a failed fetch
  (`pwa/src/hooks/use-settings-proposal.ts#useSettingsProposal`).
- The bar shows only when at least one value would change in this browser, and gives that count
  (`pwa/src/App.tsx#proposalRows`, `#proposalCount`, `#SettingsProposalBar`).
- **Review** opens the table on the proposal as it is at that moment. If a newer proposal arrives,
  or this one expires or disappears (a server restart), the table says so and Apply turns off
  (`pwa/src/App.tsx#SettingsProposalBar`, `#SettingsDiffDialog`,
  `pwa/src/components/settings-diff-dialog.tsx#Props`, `#SettingsDiffDialog`).
- **Apply** applies, shows a toast with the count and hides the proposal; **Dismiss** only hides it.
  Either way this browser never shows that proposal again, and its other tabs hide it at once
  (`pwa/src/App.tsx#applyProposal`, `#SettingsProposalBar`,
  `pwa/src/hooks/use-settings-proposal.ts#PROPOSAL_SEEN_KEY`). Where storage refuses the seen-list
  write, it shows again after a reload; the list keeps the last 10 ids
  (`pwa/src/hooks/use-settings-proposal.ts#SEEN_MAX`, `#markProposalSeen`).
- The bar goes away when the proposal expires, by the server's clock corrected for this device's
  offset (`pwa/src/hooks/use-settings-proposal.ts#proposalExpired`, `#useSettingsProposal`).

## Permissions

| Role                                  | May                                                                                                        | May not                                                                                    |
| ------------------------------------- | ---------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------ |
| Process of the server's OS user (CLI) | Propose settings over the local socket                                                                     | Propose over TCP or the bridge (`server/settings_proposal_routes.go#postSettingsProposal`) |
| Full-rights browser                   | Export, import, review, apply or dismiss a proposal                                                        | Propose                                                                                    |
| View-only browser                     | Same as full rights: these are its own settings (`server/settings_proposal_routes.go#getSettingsProposal`) | Propose                                                                                    |
| Browser with a machine open           | Export and import                                                                                          | See this server's proposal (`pwa/src/App.tsx#proposal`)                                    |

## Validation and messages

| Rule                                                                                     | Message or code                                                                               | Source                                                                                                       |
| ---------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------ |
| Proposal is one JSON object, not empty, at most 32 KiB                                   | CLI problem lines; 400 `invalid_settings`, 413 `too_large`                                    | `server/pwa_settings.go#validateSettingsProposal`, `server/settings_proposal_routes.go#postSettingsProposal` |
| Key known and not device-only; value within the schema's type and range                  | `unknown setting (see: termote settings schema)`, `set on the device only, never proposed`    | `server/pwa_settings.go#validateSettingsProposal`, `#checkSettingValue`                                      |
| Font and folder names: no control or hidden characters, byte limits                      | Per-key reason                                                                                | `server/pwa_settings.go#unsafeText`, `#checkSettingString`, `#checkFindExcludes`                             |
| Colour themes: the rules of [appearance.md](appearance.md), no unknown field, at most 12 | `customThemes: <id>: <reason>`                                                                | `server/pwa_themes.go#checkColorThemes`                                                                      |
| Shortcut chord in normal form, not refused on every platform                             | Per-key reason                                                                                | `server/pwa_settings.go#chordModifiers`                                                                      |
| Import file errors                                                                       | `settings.transfer.error.json`, `.format`, `.version`, `.tooLarge`                            | `pwa/src/components/settings-transfer-section.tsx#IMPORT_ERROR`                                              |
| File unreadable, save failed, copy failed                                                | `settings.transfer.readFailed`, `.saveFailed`, `.copyFailed`                                  | `pwa/src/components/settings-transfer-section.tsx#save`, `#copy`, `#onFile`                                  |
| Copied, applied (with count)                                                             | `settings.transfer.copied`, `settings.transfer.applied`                                       | `pwa/src/components/settings-transfer-section.tsx#copy`, `#apply`                                            |
| Nothing can apply                                                                        | `settings.diff.nothing`                                                                       | `pwa/src/components/settings-diff-dialog.tsx#Sheet`                                                          |
| Skipped rows                                                                             | `settings.diff.skip.unknown`, `.invalid`, `.device`, `.deviceOnly`, `.noTheme`, `.themesFull` | `pwa/src/components/settings-diff-dialog.tsx#SKIP_LABEL`                                                     |
| Themes changed in another tab; storage refused                                           | `settings.diff.changed`, `settings.diff.failed`                                               | `pwa/src/hooks/use-settings-review.ts#useSettingsReview`                                                     |
| Stale table                                                                              | `settings.diff.stale`, `settings.diff.gone`                                                   | `pwa/src/components/settings-diff-dialog.tsx#Sheet`                                                          |

## Data touched

- Browser `localStorage`: `termote-settings`, `termote-theme`, `terminal-font-size`,
  `termote-shortcuts` and `termote-color-themes` when applying (`pwa/src/utils/settings-registry.ts#applySettings`), and
  `termote-settings-proposal-seen` with the last 10 proposal ids applied or dismissed
  (`pwa/src/hooks/use-settings-proposal.ts#PROPOSAL_SEEN_KEY`, `#SEEN_MAX`).
- Server memory: the newest proposal only (`server/settings_proposal.go#settingsProposals`,
  `#newSettingsProposals`). The audit log: id and key names
  (`server/settings_proposal_routes.go#postSettingsProposal`).
- The security rules for this feature are in `docs/security-invariants/pwa.md` (Settings proposals).

## Known limits

- Container mode cannot propose: it has no local socket
  (`server/cli_settings.go#cli.settingsPropose`).
- A proposal is lost when the server restarts, and only the newest one is kept
  (`server/settings_proposal.go#settingsProposals.put`).
- A browser with a machine open does not see its own server's proposal until it goes back
  (`pwa/src/App.tsx#proposal`).
- The colour mode, the font size and the shortcuts are written last and swallow a refused write: the
  count of applied changes includes them all the same (`pwa/src/contexts/theme-context.tsx#setStoredTheme`,
  `pwa/src/hooks/use-font-size.ts#setStoredFontSize`). Read from the code, not tried on a device.

## Open questions

1. The import error `settings.transfer.error.format` writes the product name in lower case ("an
   export of termote settings",
   `pwa/src/i18n/messages/en/settings.ts#settings.transfer.error.format`), against the naming rule
   in `CLAUDE.md`. Should it read "Termote"? — Lam Ngoc Khuong
2. The user doc lists only notifications, the app badge, the GPU and fit-pane as staying on each
   device (`website/src/content/docs/usage/settings.mdx#export-and-import`); the code also keeps
   when a turn notifies, in-app alerts and the agent start modes there
   (`pwa/src/hooks/use-settings.ts#DEVICE_ONLY_KEYS`). Should the doc list them? — Lam Ngoc Khuong
