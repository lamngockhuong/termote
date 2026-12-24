---
title: "Self-update"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-24
---

# Self-update

`termote update` moves an installer-made Termote to the newest stable release on GitHub, or to the
version `--version` names. For example, on v2.40.0 with v2.41.0 published, it downloads the v2.41.0
archive, checks its checksum against the signed `checksums.txt`, switches the `current` pointer, restarts
the service and waits until the server answers as v2.41.0; if it does not, it switches back to v2.40.0 and
restarts that. The PWA separately asks GitHub for the newest release and marks the header menu and
Settings, About, when the server is behind. Updating another computer is in [machines.md](machines.md);
the desktop app's own update is in [desktop-app.md](desktop-app.md).

## Where it is reached

| Entry point                                  | Who                                                         | Note                                                                                                                                                                                        |
| -------------------------------------------- | ----------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `termote update [--version X.Y.Z] [--force]` | The machine's owner                                         | `server/cli_update.go#cli.cmdUpdate`                                                                                                                                                        |
| `termote update --check [--json]`            | The owner, the desktop app                                  | Reports only; changes nothing, takes no lock (`server/cli_update.go#cli.cmdUpdate`)                                                                                                         |
| Header menu update mark                      | A full client, not a checkout                               | Opens Settings > About (`pwa/src/App.tsx#notifyUpdate`, `pwa/src/components/settings-menu.tsx#update`)                                                                                      |
| About dialog                                 | Any client                                                  | Names an available update (`pwa/src/App.tsx#AboutModal`)                                                                                                                                    |
| Settings > About "Update" button             | A full client, release or Homebrew install, no machine open | Runs `task:termote:update` in a new tab, or asks the desktop app (`pwa/src/App.tsx#updatable`, `#runUpdate`, `pwa/src/components/updates-section.tsx#Props.onRunUpdate`, `#UpdatesSection`) |
| Settings > About, terminal backend           | A full client                                               | The mux backend's version and update; see "Backend (mux) update" (`pwa/src/components/updates-section.tsx#MuxUpdateBlock`)                                                                  |
| Settings > About (Updates)                   | Any signed-in client                                        | Running and newest version, the update command (`pwa/src/components/updates-section.tsx#UpdatesSection`)                                                                                    |
| "Reload" banner                              | Any client                                                  | The server now runs another version than this page (`pwa/src/App.tsx#App`)                                                                                                                  |

## Behaviour

### Refusals before anything changes

In this order (`server/cli_update.go#cli.cmdUpdate`):

| Condition                                                                       | Outcome                                                                                                                                                                                                                                                                                                                            |
| ------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--version` not `X.Y.Z`                                                         | Usage error (`server/cli_update.go#cli.cmdUpdate`)                                                                                                                                                                                                                                                                                 |
| Running from a git checkout                                                     | "cannot update a git checkout; pull and rebuild instead" (`server/cli_update.go#cli.cmdUpdate`)                                                                                                                                                                                                                                    |
| A Homebrew install                                                              | Names `brew upgrade termote && termote restart` (`server/cli_update.go#cli.cmdUpdate`)                                                                                                                                                                                                                                             |
| A binary the installer did not lay out                                          | Refused, naming the versions dir (`server/cli_update.go#cli.cmdUpdate`)                                                                                                                                                                                                                                                            |
| The registered service runs another binary                                      | Refused, naming `<current exe> start` (`server/cli_update.go#cli.cmdUpdate`)                                                                                                                                                                                                                                                       |
| Another update holds `<dataDir>/update.lock`                                    | "an update is already running; wait for it to finish" (`server/cli_update_check.go#cli.lockUpdate`). `start`, `stop` and `restart` take the same lock and refuse while an update holds it: "an update is running; wait for it to finish, then try again" (`server/cli_update_check.go#errUpdateRunning`, `#cli.holdLifecycleLock`) |
| Already on the target, without `--force`                                        | "Already on v… Use --force to reinstall." and exit 0 (`server/cli_update.go#cli.cmdUpdate`)                                                                                                                                                                                                                                        |
| No pin, and the newest release is unsigned but this install is signed (1.10.0+) | Refused; the version has to be named (`server/cli_update_check.go#unpinnedRefusal`)                                                                                                                                                                                                                                                |
| No pin, and the newest release is older than this install (not a pre-release)   | Refused; the version has to be named (`server/cli_update_check.go#unpinnedRefusal`)                                                                                                                                                                                                                                                |
| Web port off and the target is below 2.38.0                                     | Refused: that version would open the port again (`server/cli_web.go#noWebDowngrade`, `#firstNoWebVersion`)                                                                                                                                                                                                                         |

A named older version is installed with the warning "Downgrading from v… to v…"
(`server/cli_update.go#cli.cmdUpdate`). One below 2.50.0 (`firstHashVersion`) is refused while the
saved config holds a password hash, which that version cannot read; with `--force` it is installed
with a warning to run `termote start --fresh` once it runs (`hashDowngrade` in
`server/cli_update.go`).

### Which release is the newest

The CLI lists up to 30 releases from the GitHub API and takes the highest stable `vX.Y.Z` at or
above 1.0.0 that is neither a draft nor a pre-release; it never uses the tag list, since a tag
exists while its release is still a draft waiting for approval
(`server/release_tags.go#cli.latestRelease`). A `GH_TOKEN` or `GITHUB_TOKEN` only raises the rate
limit (`server/release_tags.go#cli.latestRelease`). When the list cannot be read, the error tells
the user to name the version (`server/release_tags.go#cli.latestRelease`).

### Download and verification

- The archive is downloaded into a temporary folder before anything else changes
  (`server/cli_update.go#cli.cmdUpdate`).
- While it downloads, `update` shows how far it is, only when the server told a size of at most the
  download cap (`server/cli_update_progress.go#cli.watchDownload`): on a terminal, a percentage on one line
  redrawn in place; to a pipe, a file or an agent, nothing, unless `TERMOTE_UPDATE_PROGRESS=1` is in
  its environment, as the desktop app sets it. It then prints lines of
  `::termote-progress:: download <done> <total>` (bytes) and one `::termote-progress:: end` once the
  download ended or failed. A percentage is reported once, at most every 250 ms
  (`server/cli_update_progress.go#downloadProgress.report`). No other step has a percentage.
- From 1.10.0 on, its SHA-256 must appear in the release's `checksums.txt`, whose Ed25519 signature
  `checksums.txt.sig` must verify with the public key pinned in the binary; then "Signature and
  checksum verified" (`server/release_sign.go#firstSignedVersion`,
  `server/cli_update.go#cli.downloadVerified`). An older release named with `--version` is checked
  against its `.sha256` file alone, with a warning (`server/cli_update.go#cli.downloadVerified`).
- A bad signature or unreadable `checksums.txt` fails with "<error>; refusing to install v<X>"; a
  file the checksums do not list fails with "refusing to install an unverified binary"; a checksum
  mismatch fails with "nothing was installed" (`server/cli_update.go#cli.downloadVerified`). A 404
  says the version does not exist or is still publishing
  (`server/cli_update.go#cli.downloadVerified`).

### Switch, restart, rollback

1. The version is laid out in `versions/<v>` and `current` is switched to it
   (`server/cli_update.go#cli.cmdUpdate`).
2. **No service registered:** older versions are pruned and the CLI says "Updated to v…. Start it
   with: termote start" (`server/cli_update.go#cli.cmdUpdate`).
3. **A service:** it is stopped and started, then the CLI waits until health reports the new version
   and checks twice more, 1.5 s apart, that it still answers
   (`server/cli_update.go#cli.restartAndCheck`, `#updateStable`). Success prunes every version but
   `current` and `previous` and says "config unchanged" (`server/cli_update.go#cli.cmdUpdate`,
   `server/install_layout.go#cli.pruneVersions`).
4. **Failure:** `current` is switched back to the version that ran before and that one is restarted
   and checked the same way; the command still exits with an error naming both versions
   (`server/cli_update.go#cli.cmdUpdate`). With no previous version the error prints only the last
   15 log lines (`server/cli_update.go#cli.cmdUpdate`). A rollback below 2.38.0 while the web port
   is off is refused, both versions are kept, and the error names the `install.sh` command
   (`server/cli_update.go#cli.cmdUpdate`); so is one below 2.50.0 once the config holds a password
   hash, read again since the new version may have saved it (`hashDowngrade`). A rollback that does
   not come up either prints the log lines and the `install.sh` command that reinstalls one version
   by hand (`server/cli_update.go#cli.cmdUpdate`).
5. When a container started with `termote container up` still runs an image from before `socket-request`,
   the CLI says to update it with `termote container up`, since no command reaches it until then
   (`oldContainerHint` in `server/cli_update.go`).

### `update --check`

Prints one line, or with `--json` one object: `current`, `latest`, `install` kind,
`updateAvailable`, `command`, and `reason` (`rate_limited`, `unreachable`, `no_release`,
`older_than_current`, `unsigned`, `service_elsewhere`) (`server/cli_update_check.go#updateCheck`).
`updateAvailable` is true only when there is no reason and the newest differs from the running
version (`server/cli_update_check.go#cli.checkUpdate`).

### The PWA's update checker

- **Newest release:** the PWA reads the same GitHub releases list and applies the same rule (stable,
  not draft or pre-release, 1.0.0 or above), keeps the answer for one hour in `localStorage`, and
  after a failed ask waits 10 minutes before asking again
  (`pwa/src/hooks/use-update-check.ts#GITHUB_RELEASES`, `#CACHE_DURATION`, `#RETRY_GAP`,
  `#newestStable`). In the desktop app it asks the app instead, which runs
  `termote update --check --json` (`pwa/src/hooks/use-update-check.ts#DESKTOP_CHECK_PATH`).
- **Who is told:** the header menu shows "update" only when the client is not view-only and the
  server is not a checkout, on purpose: only whoever can act on it is marked; the About dialog shows
  it to everyone (`pwa/src/App.tsx#latestRelease`, `#updateVersion`, `#notifyUpdate`, `#App`,
  `#AboutModal`). Both open Settings > About (`pwa/src/App.tsx#openUpdates`).
- **Running it from the page:** a full client, with no machine open, on a release or Homebrew
  install gets an Update button in Settings > About. It runs `task:termote:update` in a new tab of
  the pane, or, in the desktop app, asks the app (its own dialog first); an update already running
  shows its tab (`pwa/src/App.tsx#updatable`, `#runUpdate`,
  `pwa/src/components/updates-section.tsx#UpdatesSection`).
- **Release check and reload:** the release check above is separate from the version check after a
  reconnect, which reloads the page on another API version; see
  [connection-and-sync.md](connection-and-sync.md).
- **Reload banner:** the server's version is read on start, when the terminal stream comes back and
  when the app is shown again (at most every 30 s). Another release than this page offers a Reload
  banner, once per version; another API version reloads the page at once
  (`pwa/src/utils/app-update.ts#checkServerVersion`, `#SHOW_CHECK_GAP_MS`,
  `pwa/src/App.tsx#droppedRef`).

### Backend (mux) update

- `GET /api/mux/mux-update` answers a same-site full client with the backend, how its binary was
  installed, its version (and the running server's), the newest release when known, and an action:
  `button`, `command` or `none` (`server/mux_update_route.go#muxUpdateInfo`,
  `#muxUpdateRoute.handle`). A view-only client gets 403 `view_only`
  (`server/mux_update_route.go#muxUpdateRoute.handle`).
- The install kind is one of Homebrew, Herdr's or herdr-core's own installer, cargo, winget, Scoop,
  Chocolatey, psmux's setup, Nix, mise, snap, MacPorts, a system package manager, a container, by
  hand, or not found (`server/mux_update.go#muxKindHomebrew`).
- Only kinds this user updates without admin rights get a button: Homebrew (tmux, Zellij, Herdr)
  when its prefix is writable, Herdr's and herdr-core's installers, and cargo for Zellij. psmux
  never gets one, since its update ends every session. Every other kind shows the command to run,
  such as `sudo apt install --only-upgrade …` (`server/mux_update.go#muxButtonKind`,
  `#muxShownCommand`).
- The button runs the `mux-update` task in a new tab, with absolute paths and no shell
  (`server/tasks_run.go#taskKindTermote`, `#taskNameUpdate`, `#taskNameMuxUpdate`,
  `server/mux_update.go#muxUpdateArgv`, `server/tasks.go#registerTaskRoutes`).
- The newest release is asked of the backend's GitHub releases and kept 1 hour, 10 minutes after a
  failure; a page never makes the server ask more often
  (`server/mux_update_latest.go#muxGitHubLatestURL`,
  `server/mux_update_route.go#muxUpdateRoute.handle`).
- Settings > About reads it each time Settings opens
  (`pwa/src/components/mux-update-block.tsx#MuxUpdateBlock`).
- With a machine open, the block is that machine's, under the machine's own section and named with
  it; its button runs the update in a tab there. The machine's command and link are never shown: by
  hand, the block says to update it in a terminal on that machine, with a release page from a fixed
  list (`pwa/src/components/mux-update-block.tsx#fromMachine`,
  `pwa/src/components/updates-section.tsx#UpdatesSection`).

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

| Role                        | May                                                                                                                                                               | May not                                                                                                                                                              |
| --------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| The machine's OS user (CLI) | Run `update`, `update --check`                                                                                                                                    | Update a checkout or Homebrew install                                                                                                                                |
| Full client in the PWA      | See the update mark and the command in Settings > About; run the update in a new tab (release or Homebrew install); run the backend's update when it has a button | Run it with a machine open, or on a checkout (`pwa/src/App.tsx#updatable`)                                                                                           |
| View-only device            | See Settings > About and the About dialog                                                                                                                         | Get the header menu's update mark, run either update, read the backend's update (`pwa/src/App.tsx#notifyUpdate`, `server/mux_update_route.go#muxUpdateRoute.handle`) |

## Validation and messages

Messages are the CLI's own text, quoted above with their lines. The PWA strings live under
`settings.updates.*` and `shell.update.*` (`pwa/src/components/updates-section.tsx#UpdatesSection`,
`pwa/src/App.tsx#App`).

## Data touched

- `<dataDir>/versions/<v>`, the `current` and `previous` pointers, and `<dataDir>/update.lock`
  (`server/cli_update.go#cli.cmdUpdate`, `server/cli_update_check.go#updateLockName`).
- The saved config is read for the port, the web mode and whether it holds a password hash, never changed
  (`server/cli_update.go#cli.cmdUpdate`).
- The PWA's cached newest release in `localStorage`
  (`pwa/src/hooks/use-update-check.ts#writeCache`).

## Known limits

- Without a pin, `update` never goes back to an older release or from a signed release to an
  unsigned one; whoever can publish or mark releases picks the newest, so going back has to be named
  (`server/cli_update_check.go#unpinnedRefusal`).

## Open questions

- How a container started with `termote container up` moves to a new release was not read for this spec,
  and `update` itself names no container case. Should it be covered here or in another spec? Who answers:
  Lam Ngoc Khuong.
