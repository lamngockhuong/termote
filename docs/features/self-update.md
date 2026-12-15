---
title: "Self-update"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-15
---

# Self-update

`termote update` moves an installer-made Termote to the newest stable release on GitHub, or to the
version `--version` names. For example, on v2.40.0 with v2.41.0 published, it downloads the v2.41.0
archive, checks its checksum against the signed `checksums.txt`, switches the `current` pointer, restarts
the service and waits until the server answers as v2.41.0; if it does not, it switches back to v2.40.0 and
restarts that. The PWA separately asks GitHub for the newest release and marks the header menu and Settings

> About when the server is behind. Updating another computer is in [machines.md](machines.md); the desktop
> app's own update is in [desktop-app.md](desktop-app.md).

## Where it is reached

| Entry point                                  | Who                        | Note                                                                                         |
| -------------------------------------------- | -------------------------- | -------------------------------------------------------------------------------------------- |
| `termote update [--version X.Y.Z] [--force]` | The machine's owner        | `server/cli_update.go:35`                                                                    |
| `termote update --check [--json]`            | The owner, the desktop app | Reports only; changes nothing, takes no lock (`server/cli_update.go:51`)                     |
| Header menu update mark, About dialog        | A full client              | Opens Settings > About (`pwa/src/App.tsx:1436`, `pwa/src/components/settings-menu.tsx:111`)  |
| Settings > About (Updates)                   | Any signed-in client       | Running and newest version, the update command (`pwa/src/components/updates-section.tsx:51`) |
| "Reload" banner                              | Any client                 | The server now runs another version than this page (`pwa/src/App.tsx:3186`)                  |

## Behaviour

### Refusals before anything changes

In this order (`server/cli_update.go:56`):

| Condition                                                                       | Outcome                                                                                          |
| ------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------ |
| `--version` not `X.Y.Z`                                                         | Usage error (`server/cli_update.go:58`)                                                          |
| Running from a git checkout                                                     | "cannot update a git checkout; pull and rebuild instead" (`server/cli_update.go:61`)             |
| A Homebrew install                                                              | Names `brew upgrade termote && termote restart` (`server/cli_update.go:64`)                      |
| A binary the installer did not lay out                                          | Refused, naming the versions dir (`server/cli_update.go:67`)                                     |
| The registered service runs another binary                                      | Refused, naming `<current exe> start` (`server/cli_update.go:70`)                                |
| Another update holds `<dataDir>/update.lock`                                    | "an update is already running; wait for it to finish" (`server/cli_update_check.go:186`)         |
| Already on the target, without `--force`                                        | "Already on v… Use --force to reinstall." and exit 0 (`server/cli_update.go:91`)                 |
| No pin, and the newest release is unsigned but this install is signed (1.10.0+) | Refused; the version has to be named (`server/cli_update_check.go:61`)                           |
| No pin, and the newest release is older than this install (not a pre-release)   | Refused; the version has to be named (`server/cli_update_check.go:64`)                           |
| Web port off and the target is below 2.38.0                                     | Refused: that version would open the port again (`server/cli_web.go:51`, `server/cli_web.go:23`) |

A named older version is installed with the warning "Downgrading from v… to v…" (`server/cli_update.go:100`).

### Which release is the newest

The CLI lists up to 30 releases from the GitHub API and takes the highest stable `vX.Y.Z` at or above
1.0.0 that is neither a draft nor a pre-release; it never uses the tag list, since a tag exists while its
release is still a draft waiting for approval (`server/release_tags.go:47`, `server/release_tags.go:62`,
`server/release_tags.go:82`). A `GH_TOKEN` or `GITHUB_TOKEN` only raises the rate limit
(`server/release_tags.go:50`). When the list cannot be read, the error tells the user to name the version
(`server/release_tags.go:68`).

### Download and verification

- The archive is downloaded into a temporary folder before anything else changes
  (`server/cli_update.go:109`, `server/cli_update.go:119`).
- From 1.10.0 on, its SHA-256 must appear in the release's `checksums.txt`, whose Ed25519 signature
  `checksums.txt.sig` must verify with the public key pinned in the binary; then "Signature and checksum
  verified" (`server/release_sign.go:25`, `server/cli_update.go:259`). An older release named with
  `--version` is checked against its `.sha256` file alone, with a warning (`server/cli_update.go:274`,
  `server/cli_update.go:283`).
- A missing or wrong checksum or signature always fails with "nothing was installed" or "refusing to
  install an unverified binary" (`server/cli_update.go:262`). A 404 says the version does not exist or is
  still publishing (`server/cli_update.go:255`).

### Switch, restart, rollback

1. The version is laid out in `versions/<v>` and `current` is switched to it (`server/cli_update.go:126`,
   `server/cli_update.go:132`).
2. **No service registered:** older versions are pruned and the CLI says "Updated to v…. Start it with:
   termote start" (`server/cli_update.go:136`).
3. **A service:** it is stopped and started, then the CLI waits until health reports the new version and
   checks twice more, 1.5 s apart, that it still answers (`server/cli_update.go:197`,
   `server/cli_update.go:219`, `server/cli_update.go:29`). Success prunes every version but `current` and
   `previous` and says "config unchanged" (`server/cli_update.go:147`, `server/install_layout.go:477`).
4. **Failure:** `current` is switched back to the version that ran before and that one is restarted and
   checked the same way; the command still exits with an error naming both versions
   (`server/cli_update.go:159`, `server/cli_update.go:174`, `server/cli_update.go:190`). If there is no
   previous version, or the rollback fails too, the error prints the last 15 log lines and the
   `install.sh` command that reinstalls one version by hand (`server/cli_update.go:164`,
   `server/cli_update.go:185`).
5. A downgrade to a version that ignores a saved non-`admin` username is accepted with a warning to sign
   in as `admin` (`server/cli_update.go:216`).

### `update --check`

Prints one line, or with `--json` one object: `current`, `latest`, `install` kind, `updateAvailable`,
`command`, and `reason` (`rate_limited`, `unreachable`, `no_release`, `older_than_current`, `unsigned`,
`service_elsewhere`) (`server/cli_update_check.go:24`). `updateAvailable` is true only when there is no
reason and the newest differs from the running version (`server/cli_update_check.go:127`).

### The PWA's update checker

- **Newest release:** the PWA reads the same GitHub releases list and applies the same rule (stable, not
  draft or pre-release, 1.0.0 or above), keeps the answer for one hour in `localStorage`, and after a
  failed ask waits 10 minutes before asking again (`pwa/src/hooks/use-update-check.ts:4`,
  `pwa/src/hooks/use-update-check.ts:9`, `pwa/src/hooks/use-update-check.ts:12`,
  `pwa/src/hooks/use-update-check.ts:107`). In the desktop app it asks the app instead, which runs
  `termote update --check --json` (`pwa/src/hooks/use-update-check.ts:16`).
- **Who is told:** the header menu shows "update" only when the client is not view-only and the server is
  not a checkout; the About dialog shows it to everyone (`pwa/src/App.tsx:1436`, `pwa/src/App.tsx:3180`,
  `pwa/src/App.tsx:3785`). Both open Settings > About (`pwa/src/App.tsx:1437`).
- **Reload banner:** the server's version is read on start, when the terminal stream comes back and when
  the app is shown again (at most every 30 s). Another release than this page offers a Reload banner, once
  per version; another API version reloads the page at once (`pwa/src/utils/app-update.ts:232`,
  `pwa/src/utils/app-update.ts:31`, `pwa/src/App.tsx:1454`).

## States

```mermaid
stateDiagram-v2
    [*] --> Checking: update
    Checking --> [*]: refused, or already on target
    Checking --> Downloaded: archive verified
    Downloaded --> Switched: current -> target
    Switched --> Done: service healthy on target (or no service)
    Switched --> RolledBack: target did not come up
    RolledBack --> [*]: previous running, error exit
    RolledBack --> Broken: rollback did not come up
    Done --> [*]
```

## Permissions

| Role                        | May                                                     | May not                                                    |
| --------------------------- | ------------------------------------------------------- | ---------------------------------------------------------- |
| The machine's OS user (CLI) | Run `update`, `update --check`                          | Update a checkout or Homebrew install                      |
| Full client in the PWA      | See the update mark and the command in Settings > About | Run the update of this server from the page                |
| View-only device            | See Settings > About and the About dialog               | Get the header menu's update mark (`pwa/src/App.tsx:1436`) |

## Validation and messages

Messages are the CLI's own text, quoted above with their lines. The PWA strings live under
`settings.updates.*` and `shell.update.*` (`pwa/src/components/updates-section.tsx:159`,
`pwa/src/App.tsx:3197`).

## Data touched

- `<dataDir>/versions/<v>`, the `current` and `previous` pointers, and `<dataDir>/update.lock`
  (`server/cli_update.go:132`, `server/cli_update.go:175`, `server/cli_update_check.go:15`).
- The saved config is read for the port, user and password, never changed (`server/cli_update.go:102`,
  `server/cli_update.go:144`).
- The PWA's cached newest release in `localStorage` (`pwa/src/hooks/use-update-check.ts:149`).

## Known limits

- Without a pin, `update` never goes back to an older release or from a signed release to an unsigned
  one; whoever can publish or mark releases picks the newest, so going back has to be named
  (`server/cli_update_check.go:52`).

## Open questions

- How a container started with `termote container up` moves to a new release was not read for this spec,
  and `update` itself names no container case. Should it be covered here or in another spec? Who answers:
  Lam Ngoc Khuong.
- The About dialog names an available update to every client, a view-only device included, while the
  header menu's mark is hidden from view-only devices and checkouts (`pwa/src/App.tsx:1436`,
  `pwa/src/App.tsx:3785`). Is the difference intended? Who answers: Lam Ngoc Khuong.
