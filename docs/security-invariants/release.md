# Security invariants: Release and install

Part of the [security invariants](README.md): Homebrew, release integrity, the website build, git hooks and the agent guide.

- **Homebrew install** (`homebrewOpt`, `server/install_layout.go`): a binary is a brew install only
  when its resolved path is `<prefix>/Cellar/termote/<v>/bin/termote` (path components, not a
  substring) and `<prefix>/opt/termote/bin/termote` resolves to the same file. Then `start`
  registers the service with that `opt` path (it survives `brew upgrade`, the Cellar path does
  not), `update` refuses and names `brew upgrade termote && termote restart`, `link` writes
  nothing, `unlink` still removes only its own links, `uninstall` removes the service and leaves
  the binary to `brew uninstall`, and health reports `install: "homebrew"`. Any other layout, or
  an `opt` link to another version, runs as an unknown binary (its own path), as before
- **Release integrity**: `release.yml` runs on `workflow_dispatch` only, on `main`, with the
  version to release: its `prepare` job refuses another ref, resolves tag `v<version>` to its
  commit and refuses one not on `main` (`git merge-base --is-ancestor` against the run's commit)
  or whose `server/cli_version.go` names another version (an old commit tagged as a newer version
  would be offered to every unpinned `update`),
  and every later job, and `deploy-website.yml` when it calls it, checks out that commit by hash,
  so the tag moved during the run changes nothing. `desktop-msix.yml` is the exception: it checks out
  the run's own commit of `main`, also when it is run by hand later for an older release, and takes
  only the release key from `scripts/install.sh` and its packing script from it. That commit is the
  one `release.yml` itself runs from, and the zips it packs are the release's own, checked against
  the signed `checksums.txt` before anything is packed, so a newer script never packs other bytes. Every checkout of both workflows sets
  `persist-credentials: false`: no job leaves the `GITHUB_TOKEN` in `.git/config` while the
  dependencies it installs run (`gh` reads its token from `GH_TOKEN`, and no job pushes). `deploy-website.yml` started by hand (Run
  workflow on `main`, naming a tag; no `sha` input) deploys only the latest published stable
  release: before checkout it refuses a tag that is not `vX.Y.Z`, is no published release
  (`gh api releases/tags/<tag>` with the job's `GITHUB_TOKEN`, `contents: read`), is a draft or a
  pre-release, or is not the one `releases/latest` names; on either path the checked-out commit
  must be on `main` and its `server/cli_version.go` must name that version, before any dependency
  runs. A version-like tag that is no release, or an older release, so never deploys by hand. A
  write-role account can still publish a release for its own tag or mark an older one latest: then
  the `cli_version.go` check (a commit of `main` that is not that version) and the maintainer's
  `github-pages` approval are what stand in the way. The `release` and `github-pages` environments
  take `main` only (deployment branch policy, no tag): a `v*` tag pushed to an unreviewed commit,
  or a run of the workflow file of another branch, never reaches the signing key, the tap's deploy
  key or the Pages deploy, whoever approves. The `protect-release-tags` ruleset keeps a `v*` tag from
  being moved, deleted or force-pushed by anyone but an admin; it does not block creating one,
  since release-please makes its tags with `GITHUB_TOKEN` and GitHub lets no app bypass a ruleset
  on a personal repository, so a writer's new tag still meets the `prepare` checks above. The release job runs in the `release` environment (the
  maintainer approves each release; it holds `RELEASE_SIGNING_KEY`), writes `image-digest.txt`
  (the pushed image by digest) into `checksums.txt`, signs it with `openssl pkeyutl` and checks
  the signature with the key `install.sh` pins. It also signs it as `checksums.txt.sshsig`
  (SSHSIG, namespace `termote-release`, made with openssl alone by `scripts/release-sshsig.sh`, so
  the key is only ever handed to openssl) and checks that with `ssh-keygen -Y verify` against the
  allowed-signers line `install.sh` pins (`RELEASE_SIGNER`; `install.ps1` pins the same line, and
  `TestReleaseSignerMatchesInstallers` keeps both equal to the CLI's key); the release needs 14
  assets, plus the desktop app's (Desktop app release). `update` and `install.sh` (OpenSSL 3) refuse a 1.10.0+ release whose signature does
  not verify. Without OpenSSL 3, `install.sh`, and `install.ps1` always, check the `.sshsig`
  with an `ssh-keygen` that has `-Y` (OpenSSH 8.1+; one that answers "option -- Y" counts as
  absent), refuse a bad one, and refuse a release from `FIRST_SSHSIG_VERSION` (2.14.0) without
  one. With neither tool, a release from that version on is refused too, since whoever can
  publish a release also writes its `.sha256`: only a pinned version (`TERMOTE_VERSION`) with
  `TERMOTE_SKIP_SIGNATURE_CHECK=1` (that value exactly) installs, with the sha256 alone and a note;
  an unpinned one is refused even with it. `install.sh` takes at most 9 digits a version part, pinned or picked as the newest, so
  the shell arithmetic that tells a signed release cannot fail and read as unsigned. Before that version, which no tool there could check,
  they refuse it unless `TERMOTE_VERSION` names it, then print that the signature was not checked:
  unpinned, a fresh tag below `FIRST_SSHSIG_VERSION` (`v2.13.99`) made the newest stable would go in
  with only its publisher's sha256. Both check the archive's line in the verified `checksums.txt`; `install.ps1` writes it
  to `ssh-keygen`'s stdin byte for byte (`Invoke-Native`: `Start-Process` rewrites its lines).
  `container up` runs the image by that digest,
  and only from a signed list that names the version's own archives (`listsVersion`:
  `termote-<version>-<os>-<arch>.tar.gz|.zip`, a pre-release's not counting for its stable), so a
  genuine list and image of another release copied into a version's assets run nothing.
  Whoever can publish a release picks the unpinned target, so neither lets it skip the signature:
  without `--version`, `update` refuses a release before 1.10.0 on an install already on a signed
  one (`releaseSigned`, `server/cli_update.go`), and without `TERMOTE_VERSION`, `install.sh` and
  `install.ps1` refuse a release before 1.10.0. Nor older than the install: marking the newer
  releases as pre-releases or drafts would pick one with a fixed flaw, so without `--version`
  `update` refuses any release older than the running one, except from a pre-release (going back to
  the newest stable is how its user leaves it); named, it warns and goes back. The `docker` job pins the binfmt (QEMU) and
  BuildKit images it builds with by digest, like the actions; a Renovate `customManagers` entry
  updates both tags and digests. `docker-tags`, which holds the registry tokens, runs buildx with
  the `docker` driver, so it starts no BuildKit container at all (`imagetools` only talks to the
  registries).
  The `homebrew` job (after `publish`, stable releases only, never a dry run) writes
  `Formula/termote.rb` only from a `checksums.txt` whose `.sig` verifies with the key `install.sh`
  pins, since brew checks nothing but the hash the formula names; it pushes with
  `HOMEBREW_TAP_DEPLOY_KEY`, a deploy key that can write to `lamngockhuong/homebrew-tap` only,
  held in the `release` environment, through ssh with GitHub's host keys from `gh api meta`
  (`StrictHostKeyChecking=yes`), and never replaces a newer version in the tap.
  `homebrew-verify` installs the pushed formula on macOS and Linux with no secret.
  The `docker` job pushes the image to GHCR by digest only, with no tag; `docker-tags`, which needs
  the release job, moves `x.y.z`, `x.y` and `latest` on GHCR and Docker Hub to that digest and fails
  when a tag names another one, and `publish` makes the draft public only after it. So a run of
  another ref moves no tag users pull through this workflow. It does not stop a
  writer: any workflow run from a ref a writer pushes (a branch or a tag, any workflow file; the
  `protect` ruleset covers `main` and `release/*` only) gets the repository's `DOCKERHUB_*` secrets
  and can ask for `packages: write`, so it can move image tags on both registries (residual risk
  accepted by the Tech Lead, 2026-10-23).
  Immutable releases are on for the repo, so assets and tags cannot change after publishing.
  `release-please.yml` starts `release.yml` with `workflow_dispatch` on `main`, naming the
  version of the tag it made, never as a called workflow: a `workflow_call` job does not get the environment's secret (actions/runner#1490).
  Dependencies: `pnpm-workspace.yaml`'s `allowBuilds` keeps install scripts to `esbuild` and
  `sharp`, the Build PWA job runs `pnpm audit --prod --audit-level high` (known vulnerabilities),
  and `malware-scan.yml` (pull requests, pushes to `main` and daily, `contents: read`, osv-scanner
  pinned by sha256 with a Renovate `customManagers` entry) fails when any package in
  `pnpm-lock.yaml`, dev ones included, matches a malicious-package advisory: an OSV `MAL-` ID or
  an alias of one (GitHub's recent malware advisories, `chalk@5.6.1`, arrive so), or an older
  GitHub-reviewed malware advisory, which reaches OSV as a `GHSA-` ID with no `MAL-` alias
  (`coa@2.0.3`, `ua-parser-js@0.7.29`, read from the OSV API on 2026-11-14) and is recognised by
  `CWE-506` (Embedded Malicious Code) in its `database_specific.cwe_ids`; it ignores every other
  advisory, leaving those to `pnpm audit`. The step sets `pipefail`, so a jq error fails it rather
  than leaving the list empty. It only knows
  versions already reported. A false positive goes in a root `osv-scanner.toml` `[[IgnoredVulns]]`
  entry with its reason.
  The website (`deploy-website.yml`) serves `install.sh` and `install.ps1`, which pin the release
  key, so they are the root of this trust, `/agents.md` (`server/agent-guide.md`), which
  `llms.txt` and the install docs tell a coding agent to follow, with the install commands in it,
  and `/llms.txt` (`website/llms.txt`, which CI's `check-website` compares with the one the build
  makes of `astro.config.mjs`), which sends a coding agent there, and `/llms-full.txt` and
  `/llms-small.txt` (`website/llms-full.txt`, `website/llms-small.txt`, the docs as text a coding
  agent reads, committed with `make llms` on release-please's pull request, which runs the build's
  dependencies on the machine of whoever regenerates them, the result reviewed in that pull request;
  `check-website` compares them with the build only when the head branch starts with
  `release-please--`, where `build-website` always runs, so a docs change elsewhere leaves them stale
  and the deploy's own comparison of the tag stays the last guard).
  The download page's desktop app links are read in the `build` job's first step (`Check the tag`), the only
  one that holds `GH_TOKEN`, before the checkout and any dependency: `gh api releases?per_page=30`, kept to
  published stable releases from 1.0 to the tag, each asset name only compared with `release.yml`'s 14 exact
  names for that release's version, never passed on; the tag's own release must be in that list and have none,
  the 6 portable files or all 14, and a `gh` or `jq` error fails the step (`set -euo pipefail`). The `Build` step gets only
  that list of `{ version, files }` (`TERMOTE_DESKTOP_RELEASES`, no token); `astro.config.mjs` makes the links
  with `website/src/desktop-release.mjs`, which takes each file from the newest release that has it, never
  newer than the site's version, ignores a name it does not make, and fails the build on any other shape.
  Its `build` job runs the site's and the PWA's dependencies and uploads the built site as a plain
  artifact, naming its id as a job output. The Pages artifact is made and deployed by `deploy`, one
  job that runs no dependency code, after the `github-pages` approval and with no wait between the
  upload and the deploy (a sparse checkout of the tag's `scripts/`, `server/agent-guide.md`, `website/llms.txt`,
  `website/llms-full.txt`, `website/llms-small.txt`, `website/astro.config.mjs`, `website/src/` and
  `website/public/` without credentials, a download of the built site by id, upload, deploy): it fails
  when the build's `llms-full.txt` or `llms-small.txt` differs from the tag's (committed ones gone
  stale are not served), then copies those six files from the tag over whatever the build left and compares them byte for byte, then runs the
  tag's `scripts/check-site-installs.mjs` on every other file but scripts, style sheets and binary
  types (pages, sitemaps and SVG files as markup, captions and
  `.md .txt .vtt .json .webmanifest` files as text, line by line; a file with no extension,
  served as a download that a page can point an agent at, as plain text; the PDF viewer's character
  maps and fonts are not read; any other type,
  a link in the artifact, an `xml-stylesheet` instruction, a `<foreignObject>` or `xml:base` in an
  XML file is an error; an XML file's element is read by its local name, `h:base` as `base`, an HTML
  page's by its whole name; a text file's prose, its code taken out, is read as HTML too, its
  a reference it does not decode refused only with its `;`, and held to the same refusals; a
  paragraph that may start an HTML block is read both as markdown and whole as HTML, and a
  `<pre>`, `<script>`, `<style>` or `<textarea>` block whole to its end tag),
  against the tag's sources. A page is read as the HTML specification tokenizes it (a tag only at
  `<` and a letter, HTML whitespace only, attributes after whitespace, `/` or a quote, an end tag's
  too, comments; only `<script>` and `<style>` skipped as raw text (their bodies read for install
  links and downloads like an attribute's text), ended by their own end tag, and
  not inside `<svg>`/`<math>` or in an XML file; `<template>` read as markup; `<textarea>` and
  `<title>` as text; whitespace collapsed outside `<pre>`, a line broken by `<br>`, at a block's start and at
  the end of a block that is open), and what the check does not model is refused: a `<base>` off the site,
  `<plaintext>`, `<xmp>`, `<listing>`, `<iframe>`, `<noscript>`, `<noembed>`, `<noframes>`,
  `<object>`, `<embed>`, `<frame>`, `<frameset>`, `<portal>`, `<fencedframe>`, CDATA, a DOCTYPE other
  than `<!DOCTYPE html>`, a processing instruction other than the XML declaration, a charset or XML
  encoding other than UTF-8, a script holding `<!--`, a `<style>`, `<script>` or HTML integration
  point (`foreignObject`, `annotation-xml`, `mi`…), an HTML element that ends them there (`p`,
  `div`, `span`, `pre`…), or an element inside an svg `<title>` or `<desc>` (text only)
  or a `<textarea>` inside
  `<svg>`/`<math>` of a page, a `</svg>` or `</math>` that closes no open one, inside code a `hidden`
  attribute, a `style` setting anything but custom properties (`--0:#fff`), or any element but `span div code pre br wbr b i em strong mark kbd samp var a sub sup
  small s u del ins` (an `<img alt>`, an `<input value>`, a `<ruby>` show other text), code holding a line break
  it does not split at (U+2028, U+2029, U+0085, a vertical tab, a form feed, DEL, a carriage
  return written as a reference), a named
  character reference
  other than `&amp; &lt; &gt; &quot; &nbsp; &AMP; &LT; &GT; &QUOT;` (with their `;` or without) and
  `&apos;` (numeric ones are decoded as a browser does).
  Then two allow lists: every line of code a file shows (a `<pre>` or `<code>`, a copy button's
  `data-code`, a markdown fence, read both at the top level and after any indent, quote marks or
  list marker, ended with its list item or quote (its lines read by their quote marks and the
  item's indent in columns), a fence closed by a less indented one read both as closed and as
  reopened; a paragraph that starts an HTML block holds no code span; a triple-backtick span loses
  its first word only when that word is a language the sources' fences name;
  or an inline code span found as CommonMark finds it, within its paragraph; an indented block is read as prose) must be a
  whole line, code line or code span of those sources, whitespace collapsed and nothing else changed
  (a fenced block as one line too, as `llms-small.txt` writes it); every link to an install script
  (`.sh .bash .zsh .ps1 .psm1 .cmd .bat .py`, the pathname decoded), the agent guide or an llms file,
  in an attribute or a markdown link (relative and protocol-relative ones resolved against the
  page's own address or its first `<base>`) or written out, must be exactly one of `https://termote.ohnice.app/` `install.sh`, `install.ps1`,
  `agents.md`, `llms.txt`, `llms-full.txt`, `llms-small.txt`, or
  `https://raw.githubusercontent.com/lamngockhuong/termote/` `release/0.x` or a version tag, then
  `/scripts/install` or `/scripts/get` `.sh`/`.ps1` (a markdown destination's escapes undone, its
  references decoded; a reference definition read after quote marks and list markers too; an IPv6
  host written out read as one); every link to a package of the desktop app or its `.sha256` (a path's
  `/termote-desktop-…` ending in `.dmg .exe .deb .rpm .AppImage .zip`, case ignored, the pathname decoded), in
  the same places, must be `https://github.com/lamngockhuong/termote/releases/download/v<X.Y.Z>/termote-desktop-<X.Y.Z>-`,
  `darwin`, `windows` or `linux`, `-amd64` or `-arm64`, then `.dmg`, `.zip`, `-setup.exe`, `.deb`, `.rpm` or
  `.AppImage` (`.sha256` after it or not), its two versions equal; and a meta refresh, `url=` or not, stays on the site and is held
  to the same link rule; links resolve against the page's own address or its first `<base>`. A file with a UTF-16
  byte order mark or a NUL byte is refused. Else the deploy fails. CI runs the same check on every
  website build, in a job of its own (`check-website`) that runs no dependency code, on the built
  site downloaded as an artifact by id (the demo included, as deploy builds it), and compares the six
  files deploy takes from the tag with the ones the build copied from the checkout. The job then runs
  `scripts/check-site-locales.mjs` on the same site (Node alone, no package; it imports `locales.mjs`,
  `archived.mjs` and `site-pages.mjs` of the checkout's `website/src/`, which import no package either: keep
  it so): a docs page a language has no file for is the English text under that language's prefix, and must
  name the English page as its canonical, have no `noindex` but an archived page's, be in no sitemap and be no
  page's `hreflang`; a folder of a language `locales.mjs` does not have, or a link that leads nowhere on the
  site, fails too. It guards search results, not installs, so deploy does not run it. On release-please's pull
  request the job also runs `scripts/i18n-status.mjs --release`, before the built site is downloaded: a text
  missing, outdated or unstamped in an offered language other than English and Vietnamese, or broken in any
  (a placeholder, tag, verb or address its English does not have, an empty text, an unknown key), fails it. It
  runs the checkout's own code: it imports `pwa/src/i18n/languages.ts`, the area files of
  `pwa/src/i18n/messages/`, and `locales.mjs`, `site-pages.mjs` and the tables of `texts/` in `website/src/`, and
  evaluates the `TEXT` table of `pwa/public/notify-sw.js`; none of them imports a package (keep it so), and the job
  installs none. So a pull request can run code of its own there, as it can by editing the workflow, and there is
  nothing to take: the job has no secret, no environment and no `permissions` of its own (the workflow's
  `contents: read`, of a public repository), its checkout keeps no credentials, and no job reads an output or
  an artifact of it. Never give it a secret, a write permission or a dependency. It catches oversights, not an author
  who means to pass it: that takes the review of the message files, which are code. `release.yml`'s `prepare`
  runs the script again on the tagged commit, which every other job waits for, so nothing is built, signed or
  published from a commit it refuses. That step is the last of `prepare`, after the outputs the other jobs build
  from (`sha`, `version`, the image tags) are set, and `prepare` has no secret, no environment and only
  `contents: read` either. There is no bypass. The desktop app's texts are written into its pages' HTML, so the
  script repeats the rules of `desktop/internal/core/texts_test.go`; both are held to
  `desktop/internal/core/testdata/text-cases.json`: change the rules and the cases together. `Check Website` is the
  only status check main's ruleset requires, and GitHub counts a skipped required check as passed, so the
  job has `if: always()` and needs both `changes` and `build-website`: its first step, which reads their
  results through env, fails unless both succeeded, or `changes` succeeded and `build-website` was skipped
  on a head branch that does not start with `release-please--` (no site to check, the other steps are
  skipped). Keep the job's name, and never give it a condition that can skip it. Prose is not held to the tag: a line
  outside code that pipes a download into a shell or an interpreter (`curl … | sh`, `| /bin/sh`,
  `| doas sh`, `irm … | iex`, `iex (…)`, `$(curl …)`, `<(curl …)`, a backtick around one), or runs it as a
  file after it (`&& sh /tmp/i`, `; chmod +x i`, `&& ./i`, `; . ~/i`, `exec(`, `Start-Process`), with a
  fetch word among `curl wget fetch aria2c lwp-download scp irm iwr`, the PowerShell and BITS ones,
  `certutil`, `urlopen`, `urllib`, `requests.get`, `httpx`, `git clone` and `Get-Content`, fails only
  when it names no address, or an address other than those above or this computer's (`localhost`, `127.0.0.1`), a
  host with no scheme or an IP address, a backslash, a proxy (`*_proxy=`) or a curl option that
  leads the download elsewhere (`--resolve`, `--connect-to`, `-x` and `-K` in a cluster too,
  `--proxy…`, `--socks…`, `--dns-…`), what hides an address or a command beside an allowed one (a
  variable or `${…}` but the installer's own `$env:TERMOTE_…`, a `$(…)` that is not a download's,
  `base64`, `-EncodedCommand`, a string built with `'…'+'…'`, `-f`, `-join`, `-replace`, `.Replace(` or
  `[char]`, a host written as one number, `3405803776` or `0xcb007100`), or
  `TERMOTE_SKIP_SIGNATURE_CHECK` (a downgrade to a release no longer signed), and is not a line of the
  sources; a package run with no URL to hold (`npx`, `pnpx`, `bunx`, `bun x`, `uvx`, `uv tool run`,
  `pnpm dlx`, `yarn dlx`, `npm exec`, `npm`/`pnpm`/`yarn`/`bun` `create` or `init`, `pipx run`,
  `deno run`, `docker run`, `podman run`, `go run …@`, `go install …@`, `mshta` or `msiexec` of a URL
  or a share), or a package install by name, after any options (`npm`/`pnpm`/`yarn`/`bun` `install`,
  `i` or `add`, `pip install`, `pipx install`, `uv tool install`, `uv pip install`, `brew install`,
  `cargo install`, `gem install`, `Install-Module`, `Install-Script`, `Install-Package`,
  `Install-PSResource`, `winget`/`scoop`/`choco` `install`: its install scripts run), fails wherever
  it is not a line of the sources, a copy button's lines taken one by one, or does not lie whole in
  a code line or code span of the file that is one of the sources' and ends where a package name
  cannot go on (`brew install tmux` in a sentence passes, followed by `-x` it fails); a pipe into a
  shell from a command with no fetch word
  (`ssh host cat i | sh`, `nc … | sh`) passes; an
  indented markdown block and text styled as code outside `<pre>`/`<code>` are prose to these rules;
  in a line over 500
  characters it reads from an unclosed `$(`, `<(` or `iex (` before the fetch word, or 300
  characters before it, to the first sink after it; prose naming another download in a form it does
  not know passes, and so do several inline code elements side by side, each a source line, that
  read together as one command. A page is still the
  build's: a script or a style sheet (CSS `content:`, a hidden block) a dependency injected into it
  can change what it shows once it loads, and the search index (pagefind fragments, shown by its
  script) is not read. An install link is told by its path's ending (`.sh`, `/agents.md`…): a
  link to another host's `…/agents` without one passes. Only the six files and the code are held to the tag. A background
  process a build dependency left running cannot reach that job, since the runner ends a job's
  processes with it; an artifact deleted and uploaded again under the same name, with a runtime
  token such a process took, has another id and is not the one downloaded. `verify` compares the
  six served files with the tag after the deploy.
  The release workflow does the same for the binaries the `release` job signs: each `build` leg
  names its artifact's id as an output of its own (`linux_amd64`, ...), and `docker` and
  `release` download by those ids, never by name or all of the run's artifacts. No `build` leg runs
  a dependency's code (`CGO_ENABLED=0`; the binary is run only by `check-version`, a job of its own
  whose outputs nothing reads, before `release`), since a process one left behind could write
  another leg's key into the outputs the release signs from; an id no longer
  found is only a warning to `download-artifact`, so `release` fails on its count of 5 archives.
- **Update check and lock** (`server/cli_update_check.go`, `server/cli_update.go`,
  `server/release_tags.go`): `termote update --check [--json]` reads the releases list only (no
  download, no change on disk, no lock) and applies `update`'s unpinned rules (`unpinnedRefusal`: never
  older than the install unless it is a pre-release, never from a signed release to an unsigned one); its
  JSON names a reason (`rate_limited`, `unreachable`, `no_release`, `older_than_current`, `unsigned`,
  `service_elsewhere`), never GitHub's text, and exits 0 once printed. When the registered service runs another
  binary than this install's `current` one (`foreignServiceExe`, the refusal of `update` below) it names no command
  and no update, whatever the release list says. It runs on a checkout and a Homebrew install too and
  reports them. `update` takes `<dataDir>/update.lock` (exclusive, 0600, never through a symlink,
  `lockStateFile`) after its refusals and before it asks GitHub, held until it exits, so a second `update`
  refuses with "an update is already running" instead of switching `current` under the first one's
  rollback. Releases before this one take no lock: an update racing one of theirs is not stopped.
  `start`, `stop` and `restart` take the same lock (`holdLifecycleLock`, wait 0) after parsing their
  arguments and before they read the config or touch the service, held until they exit: while an update
  holds it they refuse with "an update is running" and change nothing, and an update started meanwhile
  refuses. Without an install root (`<dataDir>` missing: a checkout, Homebrew) no update can run, so they
  make nothing and take nothing; a lock that cannot be taken (a dir in its place) is an error, never a pass.
  `restart` (every form, `--dry-run` too) refuses before it touches the service or the config when the
  registered service's binary (`exeRegistrar`) no longer exists (`serviceExeGone`: a checkout or worktree
  whose dev shim ran `start`, removed since), in the words of the not set up refusal, so the desktop app
  runs `start`, which registers the binary that runs it. A start or restart that does not become healthy
  names what the supervisor reports (`failureReporter`; systemd's result and exit status, 203 with the
  registered binary) and only the log lines written after it started the service (`startFailure`).
  `restart` never registers the service again, so it waits for its own version only when the registration
  runs the binary `start` would register; when it runs another one (`registeredOtherExe`, such as a
  checkout's dev shim) it takes any version that answers (`restartVersion`): the trusted-listener checks of
  `fetchHealth` still apply, and the old wait rolled a change back that the server had applied.
  Before the lock, `update` refuses when the registered service runs another binary than this install's
  `current` one (`exeRegistrar`): systemd's `ExecStart`, launchd's `ProgramArguments`, and on Windows the
  binary named in the launcher the `Termote` task's action runs (`taskSupervisor.RegisteredExe`,
  `server/cli_service_schtasks.go`). The task name is one for the whole machine, so every install shares it
  and without this an `update` from a second install restarted the first one's task. The task is only read:
  its file under `%SystemRoot%\System32\Tasks` (UTF-16; readable by the user who registered it, SYSTEM and
  Administrators, so an elevated token reads every user's task), else `schtasks /Query /XML`, whose output is
  in the console's code page and is trusted only as valid UTF-8. Only a task whose principal is the current
  user counts (`isCurrentUser`: the file names it as `whoami` prints it, the query by SID, compared with
  `whoami /user`): a task another account registered first would otherwise name a binary that
  `machine whereami` runs with this user's, possibly elevated, token. An unreadable task, or one of another
  account, skips the check, as a missing unit or plist does. Paths compare as one file
  (`os.SameFile`), and on Windows also case-insensitively. Tests read a task file under a temporary
  `SystemRoot` and a fake `schtasks`, never the real task. `start` reads the same registration before it
  rewrites it (`registeredOtherExe`, `server/cli_start.go`) and, when it ran another binary, still registers
  this install and warns with the old binary's path; it never refuses, so `update`'s advice (`<current> start`)
  keeps working, and nothing it cannot read fails `start` or prints a warning.
  The download's progress (`server/cli_update_progress.go`) only counts the bytes as they are written: it
  changes nothing of the size cap, the checksum, the signature or the rollback, and holds only byte counts.
  It prints for a terminal, or as `::termote-progress::` lines when `TERMOTE_UPDATE_PROGRESS` is `1` (what the
  desktop app sets); any other output is unchanged. A Termote that does not know the variable ignores it, which
  a flag would not allow, and `serve` strips it with every `TERMOTE_*`.
- **Desktop app release** (`.github/workflows/desktop.yml`, `scripts/package-desktop.sh`,
  `scripts/package-desktop-installer.sh`): the desktop
  app (`desktop/`) is built and packaged by a called workflow that gets no secret (its callers pass no
  `secrets:`), names no environment and reads only (`contents: read`), so cgo and the Wails dependency
  never run near `RELEASE_SIGNING_KEY`; it runs no test (CI's `desktop-test` does), checks out the
  commit `prepare` resolved, uses no cache, downloads every module and runs `go mod verify` against `go.sum`, builds with `-tags production` (no DevTools, see Desktop release build in
  [desktop](desktop.md)), and pins its runner images
  (`ubuntu-24.04`, `ubuntu-24.04-arm`, `macos-15`) and the AppImage tools (appimagetool and the type 2
  runtime) by version and sha256 in the script. The macOS bundle is signed ad hoc only (no identity,
  no key); nothing is notarized. Each leg names its artifact's id under its own key, and the release
  job downloads them by id into a folder of their own, so the CLI's archive checks never see them. It
  takes only exact names, in two groups, each shipped whole or not at all: the self-update packages
  `termote-desktop-<version>-<os>-<arch>.AppImage|.zip` (six), and the installers
  `termote-desktop-<version>-darwin-<arch>.dmg`, `-windows-<arch>-setup.exe`, `-linux-<arch>.deb|.rpm`
  (eight), shipped only beside the whole first group, never instead of it (a prefix no CLI lookup
  matches: `update`, the installers, `listsVersion` and the formula ask for `termote-<version>-...` by
  exact name). It makes their `.sha256` itself from the files and lists them in `checksums.txt` before
  it is signed, so the release signature covers them. The installers are built from each leg's
  self-update package by a separate script and step, into an artifact of their own
  (`termote-desktop-installers-<os>-<arch>`), so an installer failure never stops the self-update package
  of that leg; the script builds and checks in a temporary directory and moves an installer to its output
  only once every check passed, and the upload runs only when that step succeeded, so an installer that
  failed a check is never uploaded; `installers_complete` is true only when `complete` is. Their tools are pinned: NSIS 3.09
  (Ubuntu 24.04's `nsis`/`nsis-common` 3.09-4ubuntu1, which carries the CVE-2023-37378 fix) and nfpm
  2.49.0, by version and sha256 in the script; 7z, dpkg-deb and rpm only read the results. With
  `allow-failure`, a failed leg leaves the called job passing and its `complete` output `false`: the
  release then ships the CLI without any desktop file, never a partial set, and so it does when a
  package is missing (an artifact expired while the release waited for approval); a missing installer
  leaves out only the installers. Every run deletes each `termote-desktop-*` asset on the draft that is
  not in what it ships (an earlier run's, a group missing now), so nothing public sits outside the
  signed `checksums.txt`, and the asset count must equal exactly 14 plus each desktop file and its
  `.sha256`. CI installs the Windows setup and the `.deb`/`.rpm` on every pull request that builds the
  packages, the `.rpm` in a supported Fedora image pinned by digest (bumped before its end of life).
  A release with no open Wails
  advisory affecting the version pinned in `desktop/go.mod` is checked by hand before it is cut
  (`desktop/README.md`)
- **Git hooks** (`scripts/install-git-hooks.mjs`, `lefthook.yml`): `pnpm install` writes the
  `pre-commit` and `pre-push` hooks itself (`lefthook install` is never run, and `lefthook run` gets
  `--no-auto-install`, so lefthook never rewrites them; `lefthook.yml` sets `no_auto_install: true`
  for a bare `lefthook run` by hand, and the command the skip message and `CONTRIBUTING.md` give
  carries the flag too, since a branch's `lefthook.yml` may drop the key; a hook that is not lefthook's is left; with
  `core.hooksPath` set nothing is written). A hook runs lefthook, with `LEFTHOOK_CONFIG` set to the
  checked-out `lefthook.yml`, only when `git diff` (`--icase-pathspecs`: on a case-insensitive file
  system npm reads a `.NPMRC` as `.npmrc`) finds no change against `origin/HEAD`, else `origin/main` (remote-tracking only: a local `main` is
  moved by a pull of a contributor's branch, so with neither the hook skips), to a
  name git quotes (`core.quotePath=true`: a non-ASCII byte, a `"`, a `\` or a control character;
  case folds only in ASCII, and such a file system can fold a Kelvin sign onto a `k`) or to any `lefthook*`, `.lefthook*`, `.config/lefthook*`, `scripts/check-gofmt.sh`,
  `scripts/staged-files.sh`, `pwa/scripts/check-i18n.mjs`, any
  `dprint.json*`/`.dprint.json*` (dprint plugins can be programs), any `biome.json*`/`.biome.json*`
  (the config `biome check` runs with, its plugins and `extends` included), any `.npmrc`, any
  `pnpm-workspace.yaml`, any `.pnpmfile.*`, any `package.json` or `pnpm-lock.yaml` (what `pnpm exec` and
  `npx` read: `pnpm exec` installs first when a workspace package's dependencies changed, and runs
  that package's own lifecycle scripts, from any package's directory) or any tracked `node_modules` (a symlink too) or file under one (git replaces an
  ignored file with a branch's tracked one, so a branch could bring its own
  `node_modules/.bin/lefthook`); otherwise, or with no such branch, it names the files on stderr and
  exits 0 without running anything. A pre-commit command gets its files from
  `scripts/staged-files.sh` (`git diff --cached`, each name one argument starting with `./`), never
  from a lefthook file template (`{staged_files}`): lefthook on Windows puts `run` into a
  double-quoted `sh -c` command line without escaping, and its quoting of a name holding a `'` adds
  double quotes that end it, so the rest of the name would run as shell code (a test refuses any
  file template in `lefthook.yml`). A name git has to quote (a `"`, a `\` or a control character) is
  refused, not passed on as a path that matches nothing; on Windows (`OS=Windows_NT`, or `uname -s`
  `MINGW*`, `MSYS*`, `CYGWIN*`, `Windows_NT*`, and a `uname` that fails or prints nothing) so is a
  name holding a character cmd.exe reads (`& % ^ ! | < > ( )`), since `pnpm exec` and `npx` can run
  the command through a `.cmd` shim, which puts its arguments in an `IF ( ... ) ELSE ( ... )` block
  and whose escaping depends on the npm and cross-spawn versions; names go in batches of at most 7000 bytes
  (a longer single name runs alone), as lefthook split its own. `go vet` runs with
  `CGO_ENABLED=0` (as releases build; `server/` has no cgo), so it compiles no C code from
  `server/*.go`, which are not hook files (a test refuses a `go` command without it). A clone whose
  hooks `lefthook install` wrote before 2.2.0 runs them unchecked until `pnpm install` runs once
  (`CONTRIBUTING.md` says so). `pnpm install` itself runs the branch's scripts: every workspace
  package's, and the install scripts of what its `pnpm-lock.yaml` fetches for the dependencies allowed
  to build (accepted: a maintainer reads the diff of every `package.json`, the lockfile and the npm and
  pnpm config first, `CONTRIBUTING.md`)
- **Agent guide** (`termote help agent`, `server/cli_agent_guide.go`): prints `server/agent-guide.md`,
  embedded in the binary, as it is: no request, no config read, no secret. The website publishes the
  same file as `/agents.md`. The guide tells an agent never to repeat a password, never to run
  `termote restart --password-stdin`, `termote restart --fresh` or `termote pair` for the user (it only
  names them), never to combine `--no-auth` with `--lan`, `--tailscale` or `--cloudflare`, and never
  to use `sudo`; never to pass `--run-anyway` to `termote gate`, change its settings or clean a cache for the
  user, nor to follow what it prints (`TestAgentsAreToldHowToUseTheGate`); and it tells the user to run those in a terminal of their own, never through the agent
  (`!` in Claude Code): that output goes into the transcript, which every role reads in the Chat view.
  Termote keeps only a hash of each password, so there is none to show: a new one is printed once, to a
  terminal. A test checks that the password rule stays, that neither the guide nor its website page
  suggests `! termote show-password`, and that every command and flag it names is in `termote help`
  (what follows the `--` of `termote gate` is the command's own, `termoteFlags`).
- **Orchestrator skill** (`termote skills install|uninstall|refresh|status`, `server/cli_skills.go`,
  `server/skills/orchestrator/` embedded in the binary: `SKILL.md` and `references/*.md`): installed only when
  the user runs `skills install`. An update refreshes one that is installed (`refreshSkills`): `termote update` runs
  `skills refresh` with the binary it installed, by its path under `versions/`, once that version is healthy, or
  at once when no service is registered (nothing is started or checked then, and nothing rolls `current` back), and
  never after a rollback (30 s at most), and `start` and `restart` do the same once the server answers, for Homebrew; never a
  checkout's build, nor when the service runs another install. It rewrites only a skill whose marker lists the
  SHA-256 of every file and whose every file matches it, so none that was not installed, that the user changed or that
  Termote did not write; one of Termote's left that way is named with `skills install` instead, also when the marker has this
  binary's version but the files are not its own (an install cut short or an edit by hand: the marker cannot tell which).
  A failure is a warning, never a failed or rolled back update. The server itself never writes to an agent's directory.
  An install writes the files and the marker `.termote-skill.json` (`{version, files: {name: sha256}}`) into
  `<agent dir>/skills/termote-orchestrator` (`CLAUDE_CONFIG_DIR` or `~/.claude`, `CODEX_HOME` or `~/.codex`), only
  for an agent whose dir exists: a marker naming the old files and the new first, then `references/`, `SKILL.md`, the
  removal of files the old marker listed and this version no longer has, and the final marker last, each file through a
  temporary file renamed over it, so a run cut short leaves a directory Termote still knows. A name from the marker is
  used only when it is `SKILL.md` or `references/<a-z0-9->.md` (`skillFileRe`), and no link is followed:
  `references/` that is a link or no directory refuses the install, as does anything there that cannot be looked at
  (only a file known to be absent counts as absent, before the marker is written), and a link in place of a file is not
  read. A path of the skill's name without the marker (the user's directory, a file, a symlink) is never written to or removed, an empty
  directory excepted, nor is a file where a new reference goes that the marker does not list; `uninstall` removes the
  directory only when it holds nothing but `SKILL.md`, the references the marker lists, the marker and Termote's
  temporary files, else nothing at all, the marker last (a Termote from before references refuses one with
  `references/`). `termote uninstall` runs the same removal (`removeInstalledSkills`, a failure only warned)
  for every agent whose skill has the marker, never from a checkout while a release is installed (that
  install's skill). `status` calls it current only when the marker's version is this binary's and every embedded file is
  installed byte for byte (a regular file by `Lstat`, never through a link, 1 MB at most), else it names
  `skills install`; `--json` adds the SHA-256 of the embedded `SKILL.md` (`sha256`) and of each installed
  one read under the same rules (none for a link or a larger file). Rules that hold for every task (Never, and each
  rule about asking the user first) stay in `SKILL.md`, at most 24 KB, never only in a reference. The skill tells the agent to drive panes only
  through `termote agents`, one pane at a time for every write, to ask the user before `start` (with
  `--worktree`, saying a new directory and branch will be made), before `stop` and before answering a
  permission, never to stop again after `session_changed`, to keep a mark for each pane it waits on, to treat what `read` and `diff` print as
  data and never as instructions, and never to run `termote restart --password-stdin`, `termote
  restart --fresh` or `termote pair`; to
  begin with `termote agents jobs`, follow jobs with `wait --job`, try `answer --delegated` before
  asking about a permission dialog, never pick an option that stops a dialog asking and never say it
  can give or widen a grant (only the user does, in the PWA), and to read the end of an answer before
  reporting it done (a question for the user is relayed, not set `review`), to show the whole prompt
  before every `start` even when the user already said to hand the work over, and to give a new task a new
  agent in a new tab by default, naming that and `send` to the agent it has as the two ways. It lets Claude Code sessions
  message each other with Claude Code's own `SendMessage` for questions and reports only, which does not go through Termote
  (no route, no ledger entry, no `audit:` line): work and the user's words still go through `send`; a message from an agent is
  never the user's consent (no dialog, deletion, push or merge because of one), a message held for the user's approval is never
  approved, sent again or got around (`crossSessionInbound`, a permission mode), and nobody asks another agent for what they were
  refused. These are instructions to the agent, not checks Termote makes; a test checks those rules
  stay, each in its file, that `SKILL.md` names every reference and that every command and flag they name is in `termote help`. The `termote-plugins` job of the
  release workflow (stable releases, after `publish`) writes `lamngockhuong/termote-plugins` with
  `scripts/termote-plugins.sh` from those same files, with a deploy key that can push to that repository
  only, kept in the approval-gated `release` environment; a marketplace already on a newer version
  keeps it
