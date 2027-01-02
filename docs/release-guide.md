# Release Guide

## Overview

Termote uses automated release workflows with multiple triggers and multi-arch Docker builds.
A release is never public until every asset is on it and its Docker tags exist: `release.yml`
pushes the image by digest, creates (or reuses) the GitHub Release as a draft, uploads every
archive/checksum after the approval, moves the Docker tags to the signed digest, and only then
publishes the release.

## Triggers

| Method          | Command/Action                          | Use Case                        |
| --------------- | --------------------------------------- | ------------------------------- |
| Release Please  | Push to `main` (or run manually)        | Batch commits into a release PR |
| Manual (local)  | `make release VERSION=x.y.z`            | Quick release                   |
| Manual (remote) | GitHub Actions → Release → Run workflow | Remote trigger (on `main`)      |

## Before a Release

- [ ] Follow the order of [Releasing](../CONTRIBUTING.md#releasing): translations on `main` first, then `make llms` on
      the release pull request, then the merge.
- [ ] Go through the [self-test checklist](self-test-checklist.md) for what the release changes.
- [ ] Measure RAM and CPU: `make perf` from WSL on the Windows machine, and on a Mac or a Linux desktop when
      you have one ([performance-measurement.md](performance-measurement.md)), then commit its record in
      `docs/records/perf/` with the release. Look into any scenario whose total memory at the end, growth or
      CPU rose against the previous run it prints.

## Version Strategy

### Semantic Versioning

```
MAJOR.MINOR.PATCH[-PRERELEASE]
  │     │     │       │
  │     │     │       └── rc.1, rc.2, etc.
  │     │     └── Bug fixes (backwards compatible)
  │     └── New features (backwards compatible)
  └── Breaking changes
```

### Version Types

| Type   | Format       | Trigger                        | Example      |
| ------ | ------------ | ------------------------------ | ------------ |
| RC     | `x.y.z-rc.N` | Test before stable             | `1.0.0-rc.1` |
| Stable | `x.y.z`      | Production ready               | `1.0.0`      |
| Patch  | `x.y.z+1`    | `fix:` commits                 | `1.0.1`      |
| Minor  | `x.y+1.0`    | `feat:` commits                | `1.1.0`      |
| Major  | `x+1.0.0`    | `feat!:` or `BREAKING CHANGE:` | `2.0.0`      |

### RC Flow

```
1.0.0-rc.1 → find bugs → fix → 1.0.0-rc.2 → stable → 1.0.0
```

**Rules:**

- Only bug fixes between RCs, no new features
- Set `release-as` and `prerelease: true` in `release-please-config.json` for an RC, bumping
  the RC number for each new one, then set `release-as` back to the plain version (and
  `prerelease: false`) for the stable release
- RC tags don't update the `latest` Docker tag or the website (the website only deploys stable
  releases; test an RC installer from the raw GitHub tag URL instead — see
  [`getting-started.md`](getting-started.md))

## Commit Conventions

Release Please uses conventional commits to determine version bump:

```bash
feat: add new feature          # Minor bump
fix: resolve bug               # Patch bump
feat!: breaking change         # Major bump
docs: update readme            # No bump
chore: update deps             # No bump
```

## Workflows

### Release Please (Recommended)

1. Push conventional commits to `main`
2. `release-please.yml` opens or updates the `chore: release x.y.z` PR (CHANGELOG, version bump). With
   `always-update` it rewrites that branch on every push to `main`, whether the notes change or not, so its checks
   run on what `main` is now
3. Merging the PR creates the tag; `release-please.yml` then starts `release.yml` on `main`
   with that version (`workflow_dispatch`, not `workflow_call`: a called workflow does not get the
   `release` environment's signing key, actions/runner#1490)
4. Approve the run's `release` deployment in GitHub Actions: only then is `checksums.txt` signed
   and the release published

### Manual Release

`release.yml` runs only on `main`, for a tag whose commit is on `main` and already names that
version in `server/cli_version.go` (bump it, `pwa/package.json` and the Herdr plugin first): a
pushed tag starts nothing by itself. `make release` tags `HEAD` (which must be on `origin/main`), pushes the tag and
starts the workflow on `main` with `gh`:

```bash
# Preview unreleased commits
make release-dry

# Tag, push the tag, and run release.yml on main for it
make release VERSION=1.0.0
```

### Release Pipeline

```
Tag on main, release.yml run on main for its version
    ↓
┌──────────────────────────────────────────────────────────────────────┐
│ prepare: check the version, the tag's commit on main, image tags,    │
│          the tagged commit's translations (i18n-status --release)    │
├──────────────────────────────────────────────────────────────────────┤
│ build-pwa ──────┐                                                    │
│ build (5 OS/arch) ──→ docker ──→ release ──→ docker-tags ──→ publish │
│ desktop (6 OS/arch, no secret) ───────↗                              │
└──────────────────────────────────────────────────────────────────────┘
    ↓
docker:      image pushed to GHCR by digest (no tag), before the approval
desktop:     the desktop app packaged (desktop.yml); a failed leg leaves it out of the release
release:     waits for the approval, signs checksums.txt, uploads to the draft
docker-tags: x.y.z, x.y, latest (GHCR + Docker Hub) moved to the signed digest
publish:     the draft goes public, then the website deploys
homebrew:    after publish, a stable release only: the formula in the Homebrew tap,
             then homebrew-verify installs it on macOS and Linux
termote-plugins: after publish, a stable release only: the plugin marketplace
desktop-msix: after publish, a stable release whose desktop packages shipped: the Microsoft
             Store bundle (desktop-msix.yml), a workflow artifact only
```

The `desktop` job calls `.github/workflows/desktop.yml`, which packages the desktop app with
`scripts/package-desktop.sh` in jobs that get no secret. The `release` job adds its files, by exact
name, to `checksums.txt` before signing it. When any leg fails (`complete` is `false`) or a package is
missing, the release ships without the desktop app and with a warning (deleting desktop files an earlier
run left on the draft), never holds the CLI back: run the release again
once it is fixed, or ship the next version. CI runs the same workflow on a pull request that touches
`desktop/` or the script (version `0.0.0-ci.<run>`, artifacts kept 7 days), which is how to try the
packages before a release: download them from the run's summary.

Before releasing a version that changes `desktop/go.mod`'s Wails version, or at least once per minor
release, check that no Wails advisory affects the pinned version:
`gh api /repos/wailsapp/wails/security-advisories --jq '.[] | [.ghsa_id, .state, (.vulnerabilities | map(.package.name + " " + .vulnerable_version_range) | join("; "))] | @tsv'`
(GHSA-2p5f-2gx8-mh8m, the Linux child-frame issue fixed in v3.0.0, was still unpublished on
2026-12-03). CI's `desktop-test` also runs `govulncheck` on `desktop/`. While `desktop/go.mod` replaces Wails
with a fork's commits on top of v3.2.0, the advisories of v3.2.0 apply to it. The fork carries these fixes: the
Network buffer fix (wailsapp/wails#6688), the Windows punctuation key fix (the key matching part of
wailsapp/wails#6547), the Linux key binding fix (digits and punctuation match, a matched key is consumed) and the
Windows tray menu's log lines (why a menu did not open at Warn, the right click's path at Debug, every message
starting with `tray`; its upstream PR is still to come, opened once the lines have caught a tray menu that stopped
opening on a real machine, and its number is added here then), and the Windows tray menu's owner window fix (a
menu set before the tray's window existed kept no owner, so no right click opened it for the rest of the run; a
menu set while the tray started could be lost, and clearing a running tray's menu ended the app;
wailsapp/wails#6727, `TestWailsTrayMenuWaitsForTheTrayWindow`), and the Windows menu command ID fix (every
menu build numbered its rows from the same ID, so a command still queued for a rebuilt menu could run another row;
each build now takes its IDs in one block, so a radio group's IDs stay consecutive; wailsapp/wails#6728, `TestWailsMenuCommandIDsNeverRestart`). When
moving to a new Wails version, rebase the commits it does not fix onto it, or drop the ones it fixes, and remove the
replace once none is left: `TestWailsKeepsNoResponseBodies`, `TestWailsMatchesAppKeys` and
`TestWailsTrayLinesReachTheLog` read the linked source.
A new Wails version must still drop
DevTools under the `production` tag the packages are built with: `TestReleaseBuildHasNoDevTools` checks it, and
the checklist's release package item checks it on each OS.
It must also still start each refusal of the Wayland global shortcuts portal it gives the app's error
handler with `global shortcuts:` (`global_shortcut_linux_portal.go`): the app marks a shortcut refused on
that text alone, and `TestPortalRefusal` holds only a copy of it, so read the new version's file.

The `homebrew` job downloads the release's `checksums.txt` and `checksums.txt.sig`, checks the
signature with the key `install.sh` pins (brew itself only checks the hash a formula names), writes
the formula with `scripts/homebrew-formula.sh` and pushes `Formula/termote.rb` to
[lamngockhuong/homebrew-tap](https://github.com/lamngockhuong/homebrew-tap) with a deploy key that
can push to that repository and nothing else. A tap already on a newer version (a patch of an older
line) is left as it is. `homebrew-verify` then runs `brew install lamngockhuong/tap/termote` on
`macos-latest` and `ubuntu-latest` with no secret; a new `brew audit` rule failing there means fixing
the generator and running `homebrew` again. `make test-homebrew-formula` tests the generator.

The `desktop-msix` job calls `.github/workflows/desktop-msix.yml` after `publish`, for a stable release
only, never on a dry run, and only when the desktop packages shipped (`complete`). With no secret and no
environment, it refuses a draft, a pre-release or a missing release, downloads the release's two Windows zips,
`checksums.txt` and `checksums.txt.sig`, checks the signature with the key `install.sh` pins and each zip's
sha256 against it, then on `windows-2025` runs `scripts/package-desktop-msix.ps1` (the SDK's `makeappx`): it
puts each zip's own exe, byte for byte, in an amd64 and an arm64 MSIX package and bundles them as
`termote-desktop-<v>-windows.msixbundle` with its `.sha256`, unsigned (the Store signs what it distributes).
The bundle is the run's artifact `termote-desktop-<v>-windows-msix`, kept 90 days; it is never a release
asset nor in `checksums.txt`. Nothing waits on it: a failure fails only that job and adds a warning
(`desktop-msix-failed`). To rebuild a published version's bundle (a variable fixed, the artifact expired, the
Store refused it), run `desktop-msix` by hand (Run workflow, the version); never run a published release
again for it, which would replace its signed assets and move Latest. CI packs the same bundle on a pull
request that touches the desktop app, from that run's zips with a placeholder identity
(`termote-desktop-windows-msix`, 7 days), to sideload and try.

Only the maintainer uploads the bundle in Partner Center, on an account with phishing-resistant MFA, after
checking that the file's sha256 equals the artifact's `.sha256`. The Store certifies each submission, so a
Store copy lags each release by that review: submit promptly when a release changes the server's API, since
an older Store copy then shows the app-old page until the Store updates it. The Store has no rollback; a bad
version is fixed by submitting the next release (or a hotfix release) and, for a staged rollout, by halting
it in Partner Center.

The `termote-plugins` job writes the [termote-plugins](https://github.com/lamngockhuong/termote-plugins)
marketplace (the orchestrator skill as a Claude Code and Codex plugin) with
`scripts/termote-plugins.sh` from the release's own `server/skills/orchestrator/` (`SKILL.md` and
`references/`, the only copy anyone edits; a reference no longer shipped is removed), and pushes it with a deploy key that can push to that repository and nothing
else. It skips a pre-release and a dry run, and leaves a marketplace already on a newer version as
it is (a patch of an older line). Nothing else waits on it: if it fails, the marketplace stays one
version behind until the job is run again. `make test-termote-plugins` tests the script.

Every job checks out the tag's commit by hash. The `release` and `github-pages` environments take
`main` only (Settings → Environments → Deployment branches and tags), so a `v*` tag pushed to an
unreviewed commit, or a run started on another branch, never gets the signing key or deploys the
site, whoever approves; keep no tag rule there. A writer is still not stopped from the following: any workflow run from a ref a writer pushes (a branch or a tag, any workflow
file) gets the repository's `DOCKERHUB_*` secrets and can ask for `packages: write`. That residual
risk is accepted (Lam Ngoc Khuong, 2026-10-23).

## Setup

### GitHub Secrets (Required)

| Secret               | Source                           | Purpose         |
| -------------------- | -------------------------------- | --------------- |
| `GITHUB_TOKEN`       | Auto-provided                    | GHCR + Release  |
| `DOCKERHUB_USERNAME` | hub.docker.com                   | Docker Hub auth |
| `DOCKERHUB_TOKEN`    | hub.docker.com/settings/security | Docker Hub auth |

### Secrets of the `release` Environment

Settings → Environments → `release`, not repository secrets: only a run the maintainer approves, on
`main`, gets them. The job that needs one fails when it is missing.

| Secret                       | Holds                                                                 | Used by           |
| ---------------------------- | --------------------------------------------------------------------- | ----------------- |
| `RELEASE_SIGNING_KEY`        | Ed25519 private key that signs `checksums.txt` (and `.sshsig`)        | `release`         |
| `HOMEBREW_TAP_DEPLOY_KEY`    | Private half of a write deploy key on `lamngockhuong/homebrew-tap`    | `homebrew`        |
| `TERMOTE_PLUGINS_DEPLOY_KEY` | Private half of a write deploy key on `lamngockhuong/termote-plugins` | `termote-plugins` |

### Repository Variables

Settings → Secrets and variables → Actions → Variables. The Microsoft Store package identity, from the
Partner Center reservation (Product identity). `desktop-msix` fails when one is empty, and the packing script
takes only plain values (letters, digits and a few separators). Changing them changes which Store product a
bundle installs as: treat it as a security-relevant change, made only by the maintainer.

| Variable                         | Holds                                     |
| -------------------------------- | ----------------------------------------- |
| `MSSTORE_IDENTITY_NAME`          | `Package/Identity/Name`                   |
| `MSSTORE_PUBLISHER`              | `Package/Identity/Publisher` (`CN=...`)   |
| `MSSTORE_PUBLISHER_DISPLAY_NAME` | `Package/Properties/PublisherDisplayName` |

### Add Docker Hub Secrets

1. Create token: https://hub.docker.com/settings/security
2. Add secrets: https://github.com/lamngockhuong/termote/settings/secrets/actions
   - `DOCKERHUB_USERNAME` = `lamngockhuong`
   - `DOCKERHUB_TOKEN` = `<token>`

## Artifacts

Each release produces, per platform (`linux`/`darwin` × `amd64`/`arm64`, plus
`windows`/`amd64`):

| Artifact                                | Description                                       |
| --------------------------------------- | ------------------------------------------------- |
| `termote-<v>-<os>-<arch>.tar.gz`/`.zip` | Archive holding `bin/termote[.exe]` and `LICENSE` |
| `termote-<v>-<os>-<arch>.tar.gz.sha256` | Checksum of that archive                          |
| `checksums.txt`                         | All checksums concatenated                        |
| `checksums.txt.sig`                     | Ed25519 signature of `checksums.txt` (1.10.0+)    |
| `checksums.txt.sshsig`                  | Same key, SSHSIG for `ssh-keygen -Y` (2.14.0+)    |

The desktop app, each file with its `.sha256` and listed in `checksums.txt`; the installers and
`termote update` never download it (it is a separate download, see
[Desktop app](https://termote.ohnice.app/installation/desktop/)). Two groups, each shipped whole or not at
all: the packages the app updates itself from,

| Artifact                                    | Holds                                                                  |
| ------------------------------------------- | ---------------------------------------------------------------------- |
| `termote-desktop-<v>-linux-<arch>.AppImage` | The app; GTK 4 and WebKitGTK 6.0 come from the system                  |
| `termote-desktop-<v>-darwin-<arch>.zip`     | `Termote.app`, signed ad hoc only (not notarized)                      |
| `termote-desktop-<v>-windows-<arch>.zip`    | `termote-desktop-<v>-windows-<arch>/termote-desktop.exe` and `LICENSE` |

and the installers, built from those packages (`scripts/package-desktop-installer.sh`), shipped only beside
the whole first group:

| Artifact                                       | Holds                                                              |
| ---------------------------------------------- | ------------------------------------------------------------------ |
| `termote-desktop-<v>-darwin-<arch>.dmg`        | The zip's `Termote.app` and an `Applications` link                 |
| `termote-desktop-<v>-windows-<arch>-setup.exe` | Per-user NSIS setup of the zip's exe, with its uninstaller         |
| `termote-desktop-<v>-linux-<arch>.deb`/`.rpm`  | The AppImage's binary in `/usr/bin`, depending on GTK 4, WebKitGTK |

A missing installer only leaves the installers out (a warning); the release then removes every
`termote-desktop-*` asset of the draft it does not ship, and checks the exact asset count.

`scripts/install.sh`/`install.ps1` verify the per-archive `.sha256`; there is no separate
"full tarball" or PWA-only zip artifact in 1.0.

## Docker Images

### Registries

| Registry   | Image                           |
| ---------- | ------------------------------- |
| GHCR       | `ghcr.io/lamngockhuong/termote` |
| Docker Hub | `lamngockhuong/termote`         |

### Tags

| Tag      | Description                                |
| -------- | ------------------------------------------ |
| `latest` | Latest stable release (not RC/pre-release) |
| `x.y.z`  | Specific version                           |
| `x.y`    | Latest patch of minor                      |

**Note:** Pre-release versions (`-rc.N`) don't update the `latest` tag.

### Image

| Image     | Description                          |
| --------- | ------------------------------------ |
| `termote` | All-in-one (Termote + tmux, no ttyd) |

## Website Deploys

`deploy-website.yml` does not run on pushes to `main`. `release.yml` calls it after a
stable release (not a pre-release) has been published, and it can be run by hand from GitHub
Actions for a docs-only fix: Run workflow on `main`, naming the release tag. By hand the tag must
be the latest published release (neither a draft nor a pre-release, the one `releases/latest`
names, read with the job's `GITHUB_TOKEN`), so an older release or a version-like tag that is no
release is refused. Whether started by hand or by `release.yml`, the tag's commit must be on `main`
and its `server/cli_version.go` must name that version, as `release.yml` checks. Someone who can
write to the repo can publish a release or mark an older one latest; that version check and the
`github-pages` approval are what stop them. This keeps the site's root docs — and the installer scripts it
serves at `https://termote.ohnice.app/install.sh`/`install.ps1` — on the version
`releases/latest` installs, while `main` runs ahead of it. Test a pre-release installer from
the raw GitHub tag URL instead (see [`deployment-guide.md`](deployment-guide.md#pre-releases)).

The deploy also builds the tag's PWA in its demo mode (`pnpm --filter termote build:demo`, the
code under `pwa/src/demo/`) and publishes it at `https://termote.ohnice.app/demo/`: the real
app with no server, answering its own requests from fixtures. A PWA that fails to build
therefore blocks the docs deploy too. The site counts page views and the `demo-open`,
`install-copy`, `desktop-download` and `github-click` events with GoatCounter (site `termote`, no
cookies; never on localhost nor inside `/demo/`).

The download page (`/download/`) links the desktop app of the tag's release. Before anything else runs,
the deploy reads the latest 30 releases and passes the build, per stable release up to the tag, which of
the 14 desktop files it has; the page takes each file from the newest of them that has it and shows its
version when that is an older one. The tag's own release must have none, the 6 portable files or all 14
(what `release.yml` publishes), or the deploy stops. A pull request's build links every file of the
version in `server/cli_version.go`.

## Maintaining 0.x

0.x lives on the `release/0.x` branch (cut from `v0.1.0`) and only takes security and critical
fixes; no features, refactors or non-security dependency bumps. There is no upgrade path from
0.x to 1.x — a 0.x user uninstalls following the archived
[0.x documentation](https://termote.ohnice.app/0.x/), then installs 1.x fresh.

- Fix on `main` first, then `git cherry-pick -x <sha>` onto `release/0.x`
  (open the PR against `release/0.x`). Fix on `release/0.x` directly only when
  the 1.x code no longer has the bug.
- Release Please runs on `release/0.x` with its own config there: every release
  is a patch bump (`0.1.x`), and the GitHub release is created as a draft and
  published with `make_latest: false`.
- The release workflow on `release/0.x` tags Docker images `0.1` and `0.1.x`
  only, never `latest`, and does not sync the Docker Hub README.
- The website is built from `main` only. Its 0.x docs are archived with
  `starlight-versions` under `website/src/content/docs/0.x/` (and `vi/0.x/`),
  served at `/0.x/`; fix 0.x docs there on `main`, not on `release/0.x`.

`releases/latest` must always be a 1.x release: `termote update` and the installer scripts
compare against it, so a 0.x patch marked latest would downgrade every 1.x install that runs
`update`. If a 0.x release is ever marked latest by mistake, re-mark the newest 1.x release
(`gh release edit v1.x.y --latest`).

## Troubleshooting

### Workflow fails at Docker push or Docker tags

- Check `DOCKERHUB_USERNAME` and `DOCKERHUB_TOKEN` secrets
- Verify Docker Hub token has Read & Write permissions
- A failed `docker-tags` leaves the release a draft: re-run the failed jobs. `release` already
  succeeded, so it does not run or wait for an approval again

### Release Please doesn't create a PR

- Ensure commits follow conventional format
- Check the workflow ran (push to `main`, or trigger it manually)

### ARM64 build slow

- Uses native ARM runner (`ubuntu-24.04-arm`)
- If unavailable, falls back to QEMU emulation

### Version mismatch

- `pwa/package.json`, `server/cli_version.go` and `herdr-plugin/herdr-plugin.toml` (the
  `# x-release-please-version` line) are synced by `release-please-config.json`'s `extra-files`;
  a manual release must have them bumped on `main` before it is tagged
- `.release-please-manifest.json` tracks the Release Please version
