# Security invariants: Files: reading and previews

Part of the [security invariants](README.md): Files/Changes, Places, previews, the editor, state kept on the device, downloads and opening files on Windows.

- **Files/Changes** (`/api/mux/panes/{id}/files/*`): GETs that also check
  `Sec-Fetch-Site`/`Origin` (and the writes below; none is read-only any more, Changes included: `POST files/changes/apply` writes the index); every path is opened through `os.Root` under the pane's root (its
  git toplevel when a `.git` sits at it, else its directory) or a Place's (see Places); the server
  user's `~/.ssh` and `~/.gnupg` (in every root, a pane at `~` included), Termote's config/state dirs, the
  upload store and the trash (a pane in the home dir would otherwise serve a deleted `.env` under
  its random name),
  `/proc`, `/sys`, `/dev`, `.git` and the repo's git dir (`--separate-git-dir`) are never served
  (on Linux a path differing only in case is denied when its directory is the same one: WSL
  `/mnt/c`, casefold, vfat);
  sensitive names (`.env`, keys, ...) return contents or a diff only with `reveal=1`.
  A path that leaves the root through a symlink (the path itself or a directory above it,
  `server/files_linked.go`) is read by `files/tree`, `files/content`, `files/raw` (the worktree
  file, never a `side`) and `files/document` (`rootFor`) only for a full client, only when it
  resolves inside another work tree of the root's own repository (`git worktree list --porcelain
  -z` through `gitRunner`, git 2.36 or later: an older git fails it, logged once, and no link is
  followed; bare entries, paths that do not resolve and work trees whose `.git` does
  not lead back to the shared git dir or a `worktrees/<name>` under it left out (`ownWorktrees`: git
  lists a work tree from that record, which can name any directory), the deepest work tree holding
  it), and only when that path is under no deny dir, the root's git dir, the shared
  git dir (`commonGitDir`) or a `.git` below that work tree (a link listed inside such a directory
  is checked the same way); it is opened through `os.Root` at that work tree by its resolved path,
  never by the link, so a swap stays in that work tree. Anything else, or a view-only client:
  refused as before (400 `path outside root`, view-only 404). Sensitive names are checked on the
  path and where it leads (`reveal`); a save, rename or delete never goes through it (`editable:
  false`, `symlink`; the write routes refuse a symlink on the way). Find's tracked and ignored
  lists (`server/files_find_linked.go`, never the view-only `committed` list nor its
  `files`/`dirs` index) add the files under an untracked symlink of the root (`git ls-files -o
  --directory`, at most `maxLinkedDirs` = 64) that leads to such a directory, listed by that work
  tree's own `git ls-files` (`:(literal)` pathspec, the `findCall` limits, `--exclude-standard`,
  `safe.directory` set to that work tree only when the root had one; an ignored ancestor git names
  whole is read as the linked directory only; ignored dirs walked through `os.Root` at that work
  tree; a link of an excluded name is not walked) and named under the link, within one
  `findMaxPaths` budget; a tracked symlink, or one inside an untracked directory, is not looked at.
  A git failure there only marks the list incomplete. `findResults` and the content search check
  each such path through `linkedTarget` (deny dirs, git dirs) and open it through `os.Root` at that
  work tree; a view-only client's `committed` list holds none, and its search never opens one. The
  list's stamp stats a directory under the link by its path (`stampStat`, its time only). The work
  trees are listed once per root every `filesRootTTL` (`worktreeRoots`). A Windows junction is not
  followed (Go reports it irregular): only a symlink is.
  The pane's root moves only once reads 2 s apart agree on it (`rootSettle`), except for
  `GET files/tree?now=1` (Refresh), which takes it from where the pane is now
  (`rootResolver.paneRootNow`): still the directory the backend reports, resolved by the server,
  never a path from the client; ignored with `place=` and on every other route. The settled root
  is the pane's, shared by every reader (Files, Changes, the overview's changes, agent commands)
  and every client, a view-only one included (it is set before `viewHidesRoot`, which still
  refuses that client the root): one Refresh moves it for all of them, only ever to the
  directory the pane reports, and plain reads settle it again as before. The settle state is kept
  per pane for as long as it lives: on tmux by its pane id and the server's pid, since a restarted
  server numbers its panes from `%0` again and a new pane must not start from an old one's root;
  on psmux, which numbers panes per session (two sessions both have `%1`) and hands out session ids
  out of order, by the session id, the pane id and the pane's pid (`PaneDir`). psmux finds a
  session's server through `<session>.port` in its data dir (`PSMUX_DATA_DIR`, else `.psmux` in the
  user's profile) and sends that port its key without checking who listens: while a server is gone
  and its file stays, another user could listen there and get the keys typed. So no psmux command or
  attach starts (`psmuxPorts`, `server/psmux_owner.go`, checked at most every 2 s; the log names
  the `.port` file to remove, the client gets 503 `psmux_port_taken`) while a recorded port is
  listened on by a process of another user than the server's, SYSTEM, LOCAL SERVICE or NETWORK
  SERVICE (`listenerOwnersOn`; a process whose token cannot be read counts as another
  user's); a free port or a missing data dir passes. What cannot be read refuses too (503
  `psmux_ports_unverified`, the reason in the log): a profile directory that cannot be read (with no
  `PSMUX_DATA_DIR`; psmux may still find one), a data dir that exists but cannot be listed, a
  `.port` file, the TCP table, or the server's own account while something listens on the port; `tcpTable` reads again with a buffer of what
  the table last needed plus half and 64 rows more, up to 5 times, so sockets opened between reads
  cannot make it give up and be taken for nothing listening. Not covered: a process that takes the
  port within those 2 s. psmux reports the
  foreground process's directory verbatim (`#`, `%`, non-ASCII and a UNC path are not expanded or
  changed) and refuses `:` in a session name, so the path, read last, stays whole (the line is
  split into at most 6 fields, so a `|` in a path the pane announced stays in it and the windows
  after it are kept). From psmux 3.4
  that path can be what the pane printed (OSC 7 / OSC 9;9 while `ssh.exe` or `wsl.exe` runs in it),
  so a remote host can name `\\host\share`: on Windows a pane's directory not on a drive letter (a
  drive path in the `\\?\` form is one; `\\?\UNC\` and `\\.\` are not) is refused, whatever the
  backend (`mayBeFromPaneOutput`: Herdr reports its process's directory, which may also have come
  from what the pane printed; 400 `directory not available`, as a directory that is gone) before
  anything stats it, unless it is inside a Place (`--allow-path`). The refusal (`refusesDir`) is in
  `rootResolver.resolve` itself on Windows, not only in the Files routes' `paneRootAt`, so every
  caller handing it a pane's directory goes through it before any `Lstat`, `Stat` or git: the
  worktree routes (`source`, `list` in `server/git_worktree_mux.go`), the snapshot's nesting by git
  (`gitNester` through `repoInfo`) and herdr-core's repository tops (`resolveTop`); a refused folder
  is outside any repository there. A symbolic link
  in a tree (a repository or an archive can hold one to `\\host\share`) is never followed off a
  drive letter: on Windows every path the Files routes resolve goes through `evalSymlinks`
  (`server/files_links_windows.go`), which walks the path in the order `filepath.EvalSymlinks` does
  (a `..` applied only once the link before it has been followed, the rest after a link kept as
  written, so it stats nothing `EvalSymlinks` would not), reads each link on the way with `Lstat`/`Readlink`
  (the link itself, never its target) and refuses (`errRemoteLink`, the path kept as it is, as one
  that does not resolve) a link whose target, or a link that target leads through, is a UNC,
  `\\?\UNC\` or device path on another volume than the path started on (a Place the user named on
  a share keeps working, a link out of it to another share does not; a target rooted without a
  volume is on the working directory's drive), before
  `filepath.EvalSymlinks` runs; `os.Root` refuses a link whose
  target starts with a separator, as every UNC one does.
  A repository's own files can make git open a share too, in every command it runs (`rev-parse`,
  `config`, `status`, `log`), and git cannot be asked first (`git config --no-includes` reads the
  repository's config, includes and all, as it starts). So on Windows, before any git command, in
  every directory git runs in and not only one `resolve` returned (`gitRunner.output` calls
  `checkRepoRoot`: blame through a link into another work tree, `worktree add` in the git dir, Find
  in a linked folder; the answer kept 2 s per directory, and forgotten as soon as Termote writes
  under it, so a config include a discard restores is read by the next git, and every answer
  forgotten after a new worktree's checkout, which may write a file a repository's config includes),
  Termote reads the
  repository git would find there (bounded by 10 s, `boundedRepoCheck`: past it the root is refused;
  a check still running is never started twice, a caller for the same resolved root waits for it
  within its own bound; only a regular file is read, never a device or FIFO that could block the read) (walking up, stopping only
  at a git dir git takes too, and trying a directory itself as a bare repository when its `.git`
  is no repository git takes, as git does) as text (`repoConfigRefused`, `server/git_repo_config.go`) and refuses
  it (400 `directory not available`, as a refused pane directory, the reason in the log only) when
  a `.git` file's `gitdir:` (a `.git` link followed, once checked, to the gitfile or git dir it
  leads to, as git follows it), its `commondir`, a line of `objects/info/alternates` (the lines of every file to depth 5, the repository's own
  at 0, as git looks at them; each objects directory read once, as git takes it once),
  a linked worktree's `gitdir` (the `worktrees` folder itself opened only once `realRepoDir` has
  checked the links on its way, as every other file it reads) or the `gitdir:` of the `.git` file that one names names a path off a
  drive letter outside the Places (the test `refusesDir` uses; a share, `\\?\UNC\`, `\\.\`, and an
  NT path `\??\UNC\` alike), or when `config`, `config.worktree` (the git dir's, and the common
  dir's too, which git run there reads) or any local file they include (followed
  10 deep; read only from a git dir holding a `HEAD`, as git reads them only from one) sets `include.path`, `includeIf.*.path`, `core.worktree`, `core.excludesFile`,
  `core.attributesFile`, `mailmap.file` or `diff.orderFile` to one (`:(optional)` read past). In a
  config value but `core.worktree` (`configPath`), one after git's `%(prefix)/` is checked as git uses it (an absolute
  path as written; a relative one is git's own install directory, not read), and one under `~/` is
  the user's home as git finds it (`HOME`, else `HOMEDRIVE` and `HOMEPATH`, else the profile), read
  like any local include (`~user/`, another user's home, is not read); a `gitdir:`, `commondir`,
  alternates line, worktree `gitdir` or `core.worktree` is read literally, as git reads it (`repoPath`).
  Any of these paths holding a NUL byte refuses the repository (`errRepoNUL`: git cuts the value
  there, so the check would look at another path than the one git opens), and each is checked for a
  link off a drive both as written (a `..` after a link going up from where it leads, as git's
  realpath goes) and cleaned (as Windows opens it). An entry git opens by name that is a link off a
  drive refuses it too: the common dir's `objects` and `refs` before `HEAD` is looked at (git opens
  them to tell a repository), and, in a git dir git takes, every entry of the git dir and the common
  dir (`index`, `packed-refs`, `info`, ...) and of the common dir's `info`, `objects`, `objects/info`
  and `objects/pack`, and everything under the common dir's `refs`, `logs` and `worktrees` and the git
  dir's own `logs` (`checkRepoLinks`, never following a link; loose objects are not walked, an
  accepted gap); a folder of more than 4096 entries (`repoEntriesMax`), or more than 100000 entries
  under those trees (`repoTreeEntriesMax`), is refused. Its parser
  (`parseGitConfig`) takes git's syntax strictly, and a file it cannot parse or read, includes too
  deep, more than 256 config and alternates files read for one git dir (`repoFollowMax`: files that
  name each other many times over), or a link on the way off a drive (`evalSymlinks`) refuses the
  repository rather than passing it. The path a key that opens a file names is followed for such a link from every place a relative
  one starts (the config file's folder, the git dir, the directory git runs in, and the
  `core.worktree` that `config` or `config.worktree` sets: the last of each, the one git uses, and
  never one from an include, which git does not read for it); only a link off a drive refuses there, another error does not. Before a
  heavy git command (`gitCall.heavy`: status, `ls-files -o`, diff, find; git looks into every
  untracked folder for a nested repository, reading its `.git` file and the git dir it names, and
  nothing turns that off), `checkRepoTree` (`server/git_nested_repo.go`, kept and forgotten with
  the root's check) walks the whole work tree from its top, ignored folders too, never following a
  link to a folder nor looking inside a `.git` entry, and checks each nested repository as
  `checkGitDir` checks the repository; a work tree of more than 20000 folders (`repoTreeMaxDirs`)
  is refused as one off a drive. Elsewhere than Windows `repoConfigRefused` and `checkRepoTree`
  read nothing. Behind it, on Windows, `gitEntryTarget` refuses a `.git`
  file in a directory on a drive that names a git dir off one outside the Places
  (`gitfileOffDrive`, which reads the Places from `gitEntryPlaces`) before resolving it (a linked
  worktree's own `.git` file, read by `ownWorktree`), and the worktree list resolves each path with
  `evalSymlinks`.
  `GET files/content` takes an `encoding` of a fixed set (`utf-8`, `utf-16le`, `utf-16be`,
  `shift_jis`, `euc-jp`; another → 400, ignored by `?hash=1`) or detects one
  (`server/files_encoding.go`: a BOM, then valid UTF-8, then Shift-JIS/EUC-JP only when the
  bytes are valid in it and enough of the result is kana and kanji, a half-width katakana
  counting as kana only next to another; UTF-16 without a BOM is never guessed); its `hash` is
  the sha256 of the bytes read, never of the decoded text. A sensitive name without `reveal=1` is
  answered before anything is decoded; a read as another encoding than UTF-8, or one that
  detects the encoding of bytes not valid UTF-8, takes one of 2 server-wide slots (429 `busy`), of
  which a view-only client never takes the last free one (`takeSlot`); a UTF-8 read none. It reads at most 4 MiB (`maxViewSize`, past it `previewable: false`,
  `too-large`); a save, a discard, content search and a whole-file diff stay at 1 MiB
  (`maxPreviewSize`), so a file shown past that is `editable: false`, `notEditable: too-large`.
  Every read, of any size, takes one of 16 server-wide `readSlots`, and a read past 1 MiB (by its
  size before the read, or the bytes read) one of 2 server-wide `largeReadSlots` too (429 `busy`; a
  view-only client never takes the last free one of either, `takeSlot`), held until the answer is
  written under a 2-minute write deadline (its JSON escapes `<`, `>`, `&` and control bytes to six
  bytes each, so a 1 MiB file of control bytes answers about 6 MiB): many clients that never read
  their answers hold at most 16 of them in memory, each for 2 minutes at most
  (`TestFilesContentReadViewLeavesLastSlot`); a sensitive name not revealed takes none.
  The git reads whose answer is built whole in memory take one of the same `readSlots` before git
  runs, held through git's wait and run until the answer is written, under the same 2-minute write
  deadline set when it is taken (`holdReadSlot`; 429 `busy`, a view-only client never the last free
  one): the three diffs (`files/diff`, `files/branch/diff`, `files/commit/diff`; up to 1 MiB of git's
  output or an untracked file's text), blame (`files/blame`, up to 8 MiB of git output), Changes
  (`files/changes`, up to 8 MiB of status output) and the file lists of the last commit
  (`files/commit`) and of the branch (`files/branch`), each more once escaped. The git semaphore is
  given back when git exits, before the answer is written (`TestFilesGitReadsViewLeaveLastReadSlot`).
  The answer is gzipped when `Accept-Encoding` takes gzip (`jsonOKGzip`, `Vary: Accept-Encoding`):
  it holds a file's text and hash but no session token; a browser request from another site carries
  no session (`SameSite=Strict` cookies) or is refused by `Sec-Fetch-Site`/`Origin`, and the PWA
  reads a file again only when the user asks, so nothing makes the many requests a compression
  oracle (guessing a file's secret by the answer's length) needs.
  Content search and git diffs stay UTF-8 only. A repository git refuses for its owner ("dubious
  ownership") is read as a git repository (`safe.directory` set to its work tree) only when
  `trustRepo` trusts the work tree, its git dir and the work tree's `.git` entry alike: each owned by
  the server user (Unix), or inside the container's `/workspace` or a Place; the `.git` entry is
  checked before git runs with `safe.directory` (`trustGitEntry`), the git dir git names right
  after; anything else is browsed as a plain directory. What git answered for a directory's
  repository (`toplevel`) and for its `core.excludesFile` and `core.attributesFile`
  (`gitFileSettings`) is kept past 2 s only while a proof holds (`proveRoot`,
  `server/files_root_proof.go`), built afresh from stats at every use: each directory from the
  pane's up to the first `.git` (none below it, nor a `HEAD`), the `.git` entry and where it leads
  now, `commondir`, `HEAD`, `objects`, `refs`, and every config file git reads, missing ones
  included (the repository's, `config.worktree`, the user's two, where `safe.directory` is); files
  with their ctime, which no program can set back, and every link on the way to a config file. So a `.git` removed, replaced or pointing elsewhere, or a
  `safe.directory` taken back, is asked about again. Never kept: an error or a directory with no
  repository, a work tree, `.git` or git dir the server's user does not own and every call with `safe.directory`,
  a `.git`, `HEAD`, `objects` or `refs` that is a link, a config that has an include, sets
  `core.worktree` or names an ignore file as `:(optional)` (`configReachesOut`), an answer other
  than what the proof found, files changed in the last 2 s or while git ran (a directory's ctime counts here), and anything on
  Windows (no ctime). Looking at the files ends after 2 s (`proofTimeout`, a mount that hangs), one
  look per directory and 16 at once in each of the two caches; past either, git is asked under its own timeout. A file
  is read only once open and seen to be a regular one (`readAtMost`, the `.git` file too). At most 256 directories, 5 minutes each. The checks of the answer itself
  (`gitEntryLeadsTo`, `blockingGitFile`'s look for a FIFO) still run each time. git runs
  without a shell, with `GIT_*`/`TERMOTE_*` stripped, hooks (`core.hooksPath` to an empty
  directory Termote owns, `<user cache dir>/termote/no-hooks` (`noHooksDir`: absolute, a real directory,
  empty, and on Unix 0700 and owned by the server user (`checkPrivateDir`), else no git runs at all,
  `errNoHooksDir`: Files browses the folder as a plain directory, as with no git, and the allow-path
  probe counts it as a git dir). Never the null device: Windows' `NUL` is relative, and git resolves a
  relative `core.hooksPath` against the worktree, where a repository can ship
  `NUL/post-index-change`. Neither reaches a hook defined in config: every `hook.<name>.*` the config
  lists, includes followed, gets `-c hook.<name>.enabled=false` on every command, looked up in
  the same `git config` call as the filter drivers. That call is cached per root for 2 s, except
  for a command that could run a filter or a hook (`noFilters`, `write`), which reads it afresh:
  an include can name a file a checkout has just written (a new worktree's branch), and a list
  read before it would leave that file's filter on. A name `-c` cannot carry (`=`, a line break)
  fails the command, `errUnsafeRepoConfig`, and so does a list longer than the 1 MiB that is read
  (a cut list never counts as whole), and a config git cannot read fails it with git's own
  error), index refresh on diff,
  fsmonitor, filter drivers, external diff and textconv off, `mailmap.file` and `mailmap.blob`
  emptied (blame opens the file wherever the repository's config points it; `log` also passes
  `--no-mailmap`; `diff.orderFile` cannot be emptied, git refuses an empty one, so only
  `repoConfigRefused` checks it), on Windows
  `core.excludesFile` and `core.attributesFile` emptied behind `repoConfigRefused` (`status` opens
  either wherever the repository's config points it; empty means no file, so the user's global
  ignore and attributes files no longer apply there, the repository's `.gitignore`,
  `.gitattributes` and `info/exclude` still do), and `core.symlinks=false` and
  `core.protectNTFS=true` whatever the repository sets (a new worktree's checkout writes a committed
  link as a file holding its target, so Git for Windows never looks a `\\host\share` target up),
  submodules ignored, 10s timeout, 2 at a time (a heavy command of a view-only client waits rather
  than take the last free slot, `waitSlot`, so view-only devices cannot hold both), and 1 at a
  time per root except a write; a
  `tryOnly` call (the overview's status, blame) answers busy while its root runs another, as when it
  would take the last slot (a command that writes the index runs under the
  same `-c` overrides but another timeout and cancellation: Staging and discarding a change in [`files-write.md`](files-write.md)); a call
  that waited for its root's slot checks the root's backoff again before it runs. git waits on
  opening a FIFO it reads as an ignore or attributes file until the timeout (git 2.34: every one
  below, and a `.gitignore` in any directory it walks), so on Linux and macOS a root is browsed as a
  plain directory, its git dir still denied, before any status, when one of these is a FIFO or a
  socket (`blockingGitFile`; `/dev/null`, a directory or a missing file pass, as git reads or skips
  them at once): the work tree's `.gitignore` and `.gitattributes`, not followed (git opens them
  without following a link), the shared git dir's `info/exclude` and `info/attributes` (a linked
  worktree reads those of its repository), and what `core.excludesFile` and `core.attributesFile`
  name, followed (read with `git config --type=path`, relative to the root; more than 64 KiB of these
  settings, not all read, counts as a FIFO, `errGitSettingsCut`); the user's global files
  still apply. Not looked for (not covered): a `.gitignore` or `.gitattributes` deeper in the tree
  (that is a walk of the tree), another file git opens that is a FIFO (`config` and its includes,
  `HEAD`, `index`, `packed-refs`, `shallow`, `info/sparse-checkout`, `objects/info/alternates`,
  `.gitmodules`, `.mailmap` for blame, what `diff.orderFile` names off Windows), and a root reached without `resolve` (Find and blame through
  a link into another worktree of the repository, a worktree's dirty check). Such a root's heavy git
  waits out the timeout holding one of the two slots, so other roots keep the other; a status then
  backs it off 30 s, while Find and a worktree's branch list (`noBackoff`) try again on the next
  request; two such roots can hold both slots.
  `files/raw` serves an image's bytes (Files: the worktree file, streamed from the open handle;
  Changes: `side=old|new` of an entry git status lists, picked like `diff`, never a client rev):
  the index is always `:0:<path>` (git reads `:1:a.png` as stage 1), `HEAD:<orig‖path>` for the
  staged old side, read by one `git cat-file --batch` (no filters, not `heavy`: no status/diff
  slot, no backoff; a name with `\r` or `\n` → 400, missing → 404 `no_version`, time out → 503). The type
  comes from the first bytes through `imageTypeOf` (shared with uploads: PNG/JPEG/GIF/WebP), plus
  SVG only for a `.svg` path whose first element is `<svg`; 10 MiB (413 `too_large`), 40 MP
  (PNG/JPEG header, a GIF's largest frame with its offset, a WebP's first chunk; 413
  `too_many_pixels`), else 415 `not_image`, a Git LFS pointer 415
  `lfs_pointer`, a sensitive name without `reveal=1` 403 `sensitive`. 4 at a time server-wide
  (429 `busy`), of which a view-only client never takes the last free one (`takeRawSlot`, through `takeSlot`;
  downloads and hashes, full only, share them), 2-minute write deadline, `Cross-Origin-Resource-Policy: same-origin`,
  `Cache-Control: no-store`; an SVG also gets a second CSP
  (`sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src data:`) and
  `Content-Disposition: attachment`.
  The last commit (`files/commit`, `files/commit/diff`, `server/files_git_commit.go`) reads `HEAD`
  only: `rev-parse --verify --quiet HEAD^{commit}`, then `log -1` and `diff-tree` of that hash
  against its first parent (`--root` for a root commit), never a client rev. `commit/diff` takes
  the hash the client saw only to compare: another one than the current `HEAD` is 409
  `head_moved`, before any path reaches git. The path (and a rename's source) must be one that
  commit's `diff-tree` lists, under the same deny lists and `reveal=1` for a sensitive name, then
  goes in as `:(literal)` after `--`; a view-only client goes through `viewHides` with the path
  checked against the root's tracked list, as in Changes, and reads the diff only of a path in it:
  a file the commit deleted (or stopped tracking), a rename's source and a file removed from the
  index since the commit (`git rm --cached`, which only `HEAD` still holds) stay listed by name, but
  their diff is 404 as if missing (history is not what it may read); a full client reads them all. A commit's
  file list is kept 30 s per root and hash (a hash never changes what it names); a sensitive name
  is checked again when its diff is read. Message and author are shown with `visibleUnsafe`.
  Blame (`files/blame`, `server/files_git_blame.go`) is a read route (`begin`: `crossSiteRejection`,
  a view-only client allowed, through `viewHides` like `content`, `reveal=1` refused to it). The
  file is read like `content`'s: `cleanRelPath`, the deny lists, `rootFor` (a link into another
  work tree of the repository is followed, git then runs in that work tree with `safe.directory`
  set to it only when the root had one), opened through `os.Root`, a regular file of at most
  `maxPreviewSize` (1 MiB, else 413 `too_large`, no large-read slot), a sensitive name without
  `reveal=1` answers `{sensitive: true}` before the hash is compared. The client sends the sha256
  of the bytes it shows (`hash`, required, else 400); other bytes on disk are 409 `file_changed`.
  Those bytes go to `git blame --incremental --no-ignore-revs-file --no-textconv --contents - --
  <path>` on stdin, so git never opens the worktree path, and the path (where a symlink inside the
  root leads) only names the history to follow from `HEAD`: no client rev reaches git. `heavy`
  with `tryOnly` and `noBackoff`: it never takes the last free git slot nor waits for one (503
  `busy`), and a slow one never backs the root off, so one long history cannot hold up Changes.
  `noFilters`, output capped at 8 MiB (413 `too_large`). A request out of time is 503, never
  `not_tracked`; a failure for a path `HEAD` does not hold (`cat-file -e HEAD:./<path>`) is 404
  `not_tracked`, outside a repo 404 `not_repo`; any other git failure is logged only. Blame serves
  a Place that is its own repo (full role only, as every Place route); a file with a
  `working-tree-encoding` attribute whose lines git counts otherwise is a plain 500. The answer holds the line
  count, runs of lines per commit hash (the all-zero hash goes to `uncommitted`) and per commit
  only author name, author time and a summary cut at 512 bytes: no e-mail, no line text. git
  applies the repo's `.mailmap` to the author name (a read, nothing runs).
- **Branch since its base** (`GET files/branch?base=&root=`, `GET files/branch/diff?base=&path=&orig=&root=&reveal=`,
  `server/files_git_branch.go`): read only, through `f.begin` (`requireMethod(GET)`,
  `crossSiteRejection`, the pane's root, the view-only rules) and `gitRunner` only. `base` is a
  branch name checked as a worktree branch is (`validBranchName`: no `-` start, no `..`, no `@{`,
  never `HEAD`) and resolved with `rev-parse --verify --end-of-options` as `refs/heads/<base>`, else
  `refs/remotes/<base>` (`origin/main`), never as a commit hash or a tag, which would show a file as
  it was at any commit of HEAD's history, to a view-only client too (`base_not_found`); every later git call gets
  only full hashes (the merge base and HEAD). Without `base`, the branch the repo's main worktree has
  checked out; detached, or the pane's own branch, answers `base_required`. A path must be one of
  the range's `--name-status` list (with its `orig` for a rename), then passes the deny lists, and a
  sensitive name answers `sensitive` without its text unless `reveal`; a view-only client sees only
  the files it could open, never a deleted file's or a rename source's text, and never reveals.
  Errors are codes (`invalid_base`, `base_not_found`, `base_required`, `no_merge_base`); git's text
  is logged only. `merge-base` and `rev-list --count`, whose cost grows with the history, run as
  heavy commands (the git semaphore, one per root), so a client's requests, a view-only one's
  included, never start more of them at once than it allows.
- **Places** (`--allow-path`, `server/cli_allow_path.go`, `server/files_places.go`): folders the
  operator names on the host with `termote start --allow-path <dir>` / `--remove-path <dir>`
  (saved like `--allow-host`, `TERMOTE_ALLOWED_PATHS` `:`-separated on Unix, refused by the Unix
  encoder when a path holds `:`; `AllowPath` in the Windows JSON) or `container up` (its own list).
  No route adds, removes or widens one: the client only picks one by an opaque id, `place=<id>`
  (the first 16 hex of the sha256 of the host path; the container passes the host ids), and an id
  not in the list is 404 `unknown_place`, never a path lookup. `validateAllowPath` refuses, on the
  path as typed and on its `EvalSymlinks` form: not a directory; a volume root, the home dir or one
  above it; a path at, inside or above `~/.ssh`, `~/.gnupg`, Termote's config, state, data and cache
  dirs (the cache holds the trash and uploads), `/proc` `/sys` `/dev`, and on Unix the dirs holding
  the host's control sockets (`/tmp`, `/run`, `/var/run`, `$TMPDIR`, `$XDG_RUNTIME_DIR`: mounted in
  the container they would let a terminal drive the host's tmux or docker), and the user's own mux
  sockets elsewhere (`muxControlDirs`: Herdr's config dir `$XDG_CONFIG_HOME/herdr` or
  `~/.config/herdr`, which holds `herdr.sock`; herdr-core's state dir `$XDG_STATE_HOME/herdr-core`
  or `~/.local/state/herdr-core`; the folders of `$HERDR_SOCKET_PATH` and `$HC_SOCKET`;
  `$ZELLIJ_SOCKET_DIR`; `$TMUX_TMPDIR`; an absolute value only) (so `~/.config`,
  `~/.cache` and `~/.local` are refused, `~/.config/fish` is not); a
  component matching `isGitDirName`, or a dir git (through a `gitRunner` that checks the repository
  first as the server's does, `checkedGitRunner`) calls a git dir or a bare repo (a config whose
  hooks or filter drivers cannot be turned off, or a repository that check refuses, counts as one); a quote, line
  break or NUL; an unknown home (fails closed). `start` refuses a new path that
  fails (exit 2, nothing saved or stopped) and re-checks every saved one, printing a failing one as
  skipped with the `--remove-path` that drops it; `serve` checks each again against its own user and
  dirs and skips a failing one with a log line. Each request re-resolves the Place (1 s cache) and
  refuses one that leads elsewhere than when `serve` started (403 `place_moved`, logged). The root is
  the Place itself, never a repo around it (`isRepo` only when the git toplevel is the Place), and an
  enclosing repo's git dir stays a deny extra. From there every Files check of a pane root applies
  unchanged (`os.Root`, deny lists, `reveal=1`, trash, `writeDeny`, `requireWriteRole`). Full role
  only (see View-only role in [`access.md`](access.md)). Changes stays pane-scoped: `changes`, `changes/apply`, `diff`,
  `commit`, `commit/diff` and `raw` with `side=` refuse `place` (400 `place_not_supported`);
  `blame` is a Files route and serves a Place whose git toplevel is the Place. A
  file's write lock is keyed by its absolute path and a write drops the find/status caches of every
  root that holds it or lies in it, so a pane root and a Place inside it never interleave saves of
  one file (the per-root lock of creates, deletes and renames is still per root string: a create
  in one and a rename in the other are not serialised, each still checked on its own handles).
  The PWA sends no `place` from a view-only client, and a Place refused (`view_only`,
  `unknown_place`, `place_moved`) sends the view back to the pane's folder.
  `GET /api/mux/files/places` (`requireMethod` GET, `crossSiteRejection`, `requireFilesRead`)
  lists `id`, `name` and the resolved path. In the container each Place is mounted at
  `/places/<id>-<name>` (`[A-Za-z0-9._-]`), refused with `,` or overlapping the workspace, a saved
  one failing on the host is not mounted; `TERMOTE_PLACES` (JSON id, name, container path) goes by
  name with `-e`, is in `termoteEnvKeys`, and `trustRepo` trusts these mounts like `/workspace`.
  A Place on another file system than the trash gets permanent delete only (`cross_device`).
- **A file the agent named** (`POST /api/mux/panes/{id}/files/mentioned` `{path}`,
  `server/files_mentioned.go`; the Chat view's link to a path outside the pane's root): the one
  route that takes a host path from the client, and only to compare it, never to look anything up
  by it first. `requireMethod` POST, `crossSiteRejection`, `requireWriteRole` (a view-only client
  never sees a tool's input, where most paths are; the PWA does not ask from one), `decodeJSON`
  (`maxJSONBody`). With `agent` and `session` (the History's session read), the transcript is that
  past session's, found as `history/{session}/transcript` finds it (`historySessionID`, then
  `findHistorySession` among the sessions of the pane's root, `historyAgentSession`); an unknown or
  invalid one answers `not_mentioned`. The path must be absolute, at most 4096 bytes, without NUL or a `.`/`..` part,
  and not a volume root. On Windows a path the pane-directory test refuses (`refusesDir`: off a drive
  letter outside the Places, a share, `\\?\UNC\`, `\\.\`) is 403 before the transcript is read or
  anything stats it: opening it would send that host the user's NTLM hash; a path on a drive whose
  way leads through a link off a drive (`evalSymlinks`, `errRemoteLink`) is 403 too, after the
  transcript check and before any stat. The server then reads the pane's own agent transcript, found as the
  transcript route finds it (`agentAPI.session`, the adapter's `Locate`: Claude Code and Codex;
  OpenCode and a pane without an agent answer `not_mentioned`), a chunk at a time, and answers
  404 `not_mentioned` unless the path is there as written or in its JSON-escaped form, as a whole
  path (`wholePath`: not the tail of a longer path nor the head of one; a `\n`/`\r`/`\t` escape
  before it is a line break). A path with a git dir component (as named or where it leads,
  `gitDirOnPath`) or under a deny dir (`denied`) is 403; a folder or a missing file is 404. It
  answers an opaque id (`m-` + 32 random hex, never a Place id's 16 hex), kept in memory per pane
  for an hour after its last use (at most 128, the oldest dropped), with the folder as `root` and
  the base name as `path`. The Files routes take the id as `place=`: `startAt` refuses it from a
  view-only client like a Place, then `mentionedRoot` serves it only to the pane it was opened
  for (another pane: 404 `unknown_place`), only on `GET` `content`, `raw` (no `side`) and
  `document` (anything else, `tree`, `find`, `search` and every write included: 400
  `place_not_supported`), only for the base name it was opened for (403 otherwise), and checks
  `gitDirOnPath` again at each read. The root is the file's folder with no repo (`IsRepo` false,
  so no git runs and no linked work tree is looked up), so `content` applies its own checks
  unchanged: `os.Root` (a symlink leaving the folder is refused), the deny lists, the
  sensitive-name `reveal`, the size limits. In the PWA such a file is a Files tab of its own
  (`FileTab.mentioned` holds the id), pinned: read only (no edit, rename, delete, download, blame, review
  comment or link followed), kept when the pane's root moves, and never kept on the device.
- **Review ask files** (`GET /api/mux/asks/{id}/files/content?path=` and `.../files/raw?path=`,
  `server/ask_review_files.go`; the files a review ask names, see Agents, Orchestrator asks): the
  PWA reads them read only, never through another route. `requireMethod` GET (a `POST` is 405),
  `crossSiteRejection`, `requireWriteRole` (a view role is refused before the ledger is read), then
  the ask: a valid id of this ledger's review (none of a machine's, `ask_not_found`), the `path`
  exactly one of those the ask holds (else 400 `review_file_invalid`), its job still with a worktree
  (409 `review_no_worktree`). At each read the path is checked again as when the ask was added
  (`reviewFileOK`: `cleanRelPath`, the deny lists, `sensitivePath`, `os.Root` at the worktree, a
  regular file), so a file made a link to a secret or out of the worktree since is refused (400
  `review_file_invalid`). `content` then reads it as `files/content` does (no `reveal`, the size and
  encoding limits, `filesTimeout`) and always answers `editable: false` (`notEditable: review`);
  `raw` serves an image as the worktree's images are served (`rawSlots`, `serveWorktreeImage`). A
  missing file is `review_file_invalid`; other errors are logged only. Another
  Termote's full client reads a machine's review through the Machine proxy (`GET`/`HEAD` only): the
  machine makes every check above itself, and the proxy keeps the image type and the policy its own
  (`confineMachineImageType` for `/files/raw`, `svgPolicy`), so a machine cannot have this origin serve
  a page (`TestMachineReviewFilesFromSignedInBrowser`, `TestConfineMachineImageType`). The PWA shows a Markdown file rendered (a link to another file leads nowhere; an anchor scrolls within the file and an http(s) link
  opens in a new tab with `noopener noreferrer`, as in Files; an image the route refuses shows a
  message), an image as itself, other text as plain text (`visibleUnsafe`). The answer approves the
  bytes the agent asked about, not only the paths: `ask add --review` keeps the SHA-256 of each file
  (`hashes`, read through `os.Root`, at most `maxReviewHashBytes`, 64 MiB, a larger file refused as
  `review_file_invalid`), and an answer hashes each again first; a file changed, gone, unreadable or
  no longer one a review may name, or a job without its worktree, refuses the answer with
  `409 review_files_changed` and those files (`files`), nothing recorded, and an
  `audit: ask_review_changed` line with their count (`TestAskReviewFilesChanged`). The PWA reads the
  open file again and names them. Nothing tells the agent: the user dismisses the card (the agent's
  `wait --mine` reports the dismissal) and tells it to ask again about the new version. A
  dismissal is not checked, nor an ask added before hashes were kept (it has none). The limit left: a
  file changed and changed back before the answer reads as unchanged, which is what was asked.
- **HTML in a previewed Markdown file** (`filesHtmlPlugins` in `pwa/src/utils/markdown-html.ts`,
  `pwa/src/components/markdown-preview.tsx`, Files/Changes only, web, PWA and desktop app alike): a
  file's raw HTML is parsed with its markdown into one tree and only an allow list of it is kept;
  React builds the elements from that tree, never `innerHTML`/`dangerouslySetInnerHTML`, and the
  page's CSP is unchanged. A file over 256 KiB is rendered in chunks
  (`pwa/src/utils/markdown-chunks.ts`), each through the same plugins; what runs after them
  (`rehypeChunkNotes`, `rehypeChunkHeadingIds`) only sets numbers and ids, with the prefix below. Find
  in such a file parses its chunks through the same plugins in a same-origin module worker
  (`pwa/src/utils/markdown-text-worker.ts`; `worker-src 'self'`, the CSP unchanged) that answers plain
  text only, never HTML or a tree, and is ended when find closes or after 20 s on one request; the page
  only searches that text and makes `Range`s of it. The user's regular expression runs in the search
  worker, never in the page. The marks it reads in the page (`data-find-part`, `data-chunk`) are the
  app's: the schema below drops a file's `data-*`. The
  rehype plugins run in this order: `rehypeRawOrText` (rehype-raw, the
  parse5 a browser does; HTML nested deep enough to overflow its recursive conversion, a few
  thousand levels, is caught as a `RangeError` and the file's HTML then shows as text), then
  `rehypeHtmlDepth` (with a stack, no recursion: an element nested past 64 levels becomes its text,
  so hast-util-sanitize and React never recurse deeper), then rehype-sanitize with
  `FILES_HTML_SCHEMA`, then `rehypeSafeUrls`. The schema is built from nothing, not from
  `defaultSchema`: tags `p div span img picture source a br sub sup kbd b i em strong del details
  summary table thead tbody tfoot tr th td caption colgroup col h1`–`h6 ul ol li hr code pre
  blockquote section input`; any other tag is dropped and its text kept, but `script` and `style`
  are dropped whole (`template` content is never a child); no comment, no doctype. Attributes:
  `align` only `left|center|right|justify` (on `p`, `div`, headings, `th`, `td`), `width`/`height`
  on `img` only `^\d{1,5}$`, `colspan`/`rowspan` only `^\d{1,3}$`, `alt`, `title`, `href` on `a`,
  `src`/`srcset` on `img`, `srcset` on `source` (only inside `picture`), `open` on `details`; no
  `on*`, `style`, `class` or `data-*` from the file, so it cannot take the app's classes or marks
  (`md-table`, `data-cell`, `data-line`, ...). Only what markdown makes itself is kept beyond that,
  with its values only: a footnote's `data-footnote-*`, `aria-describedby`/`aria-label` and the
  classes `sr-only`, `footnotes`, `data-footnote-backref`; a task list's `task-list-item`,
  `contains-task-list` and `input`, always `type=checkbox` and `disabled`; a code block's class
  only `^language-`. HTML can write the same values; none changes anything of the app. Every `id`,
  `name` and `aria-describedby` gets the prefix `user-content-` once (rehype-sanitize's
  `clobber`; remark-rehype runs with `clobberPrefix: ''`), so none equals an id of the app or a
  global of the page (`document.getElementById`, `window.location`); `findAnchor` matches `#x`
  against that prefix, on ids and on an `<a name>`'s `data-name`. `href`, `src` and `srcset` keep
  only `http`/`https` or a relative path (the schema's `protocols`), and `rehypeSafeUrls` checks
  each again, each `srcset` candidate too, with `safeUrl` after dropping control characters and
  blanks from the scheme: `javascript:` in any case or entity form, `data:`, `vbscript:`, `file:`,
  `//host` and `\\host` are removed. Links then follow the preview's rules (relative ones stay
  under the pane's root, http(s) ones open in a new tab with `noopener noreferrer`). A relative
  image (`![]()` or `<img>`) is read through `files/raw` (`useMarkdownImage` in
  `pwa/src/hooks/use-markdown-image.ts`) with every check of that route (pane root, deny lists,
  never `reveal`, so a sensitive one stays a link, its size and pixel limits and slots), only once
  within 200px of the visible part, at most three at a time across previews (a `busy` refusal is
  tried again three times), and shown from a `blob:` URL of the raster type its bytes show or,
  for an SVG, a `data:` URL (`imageSource`), revoked when replaced or unmounted; a read that fails
  leaves the link it was. An image on another host is a link and never loads on the web and in
  the PWA; in the desktop app it loads only once the user asks for that file's (see Desktop remote
  images in `desktop.md`), and never an http one. `srcset` is never rendered and a `<source>`
  renders nothing. The Chat view never uses this: its HTML stays text (`htmlAsText`).
- **Tables in a previewed Markdown file** (`pwa/src/components/markdown-table.tsx`,
  `pwa/src/utils/table-prefs.ts`, Files/Changes only): the tools (expand, full screen, column
  resize and hide, tall cells cut) are React elements and plain CSS (`.md-table`, `.md-cell`,
  `data-cell`, `data-clamped`, `tr[data-open]` in `index.css`); no `innerHTML`. An HTML table
  of the file goes through the same `MdTable`; the file cannot give those classes or marks to its
  own content, since the schema drops `class`, `data-*` and `style` (see HTML in a previewed
  Markdown file). A table without a header row gets no column tools and keeps no set-up. A cell's
  content keeps the preview's link and image rules, in full screen too, where a link is followed
  only once the full screen's history entry is gone. The set-up is kept in this browser's
  `localStorage` (`termote-md-tables`, `loadTables`/`saveTables` in `files-persist.ts`), keyed by
  the file's path and its header texts (the header part cut at 512 characters, so a file cannot
  make a key of any size): read into a prototype-less object, every value checked for its shape
  (booleans, column indexes, finite widths) before use, at most 300 tables, the oldest written
  dropped first. Since a key names a file of the pane root, it goes with the Files records: each
  table expires 14 days after it was last written (dropped on read, swept when the PWA loads),
  every sign-out that removes the Files records removes it, and nothing is written once this tab
  or another one signed out. A failed write (full, no storage, signed out) keeps the set-up for
  the view only. Nothing of it reaches the server.
- **Mermaid diagrams** (`pwa/src/utils/mermaid-render.ts`, `mermaid-sandbox.ts`, `mermaid-worker.ts`,
  `mermaid-block.tsx`, through `fenced-code.tsx`): a `mermaid` fenced block of a previewed Markdown
  file or of a Chat view message (agent text, as untrusted as a file) is drawn in the PWA
  only, by Pele (pinned to an exact version) in a worker that a hidden
  `<iframe sandbox="allow-scripts">` of `/assets/mermaid-sandbox-<hash>.html` starts from a `blob:` URL, so code
  a flaw in Pele lets a diagram run lives in an opaque origin: it reads no cookie (and none of
  the server's goes with its requests), nothing of the app, and its page's own policy (see
  Content-Security-Policy in [`access.md`](access.md)) refuses every connection; the page treats each message of the frame
  as untrusted (only from `frame.contentWindow`, objects only, an unknown error read as
  `render_failed`), posts to it with `'*'` (its origin is opaque) and the frame relays only from
  its `parent`, copying the three request fields. The sandbox page is one inline script (built by
  `pwa/vite.config.ts`: the relay with the worker's IIFE bundle, every diagram type of Pele, as a
  string; `</script` and `<!--` escaped inside it), since an opaque origin can load nothing from
  the server; named by its content, it is cached as an asset (a year, immutable) and by the
  service worker at runtime (`mermaid`), left out of the precache and never the navigation
  fallback (`/assets/` is on its denylist).
  Shown as an `<img>` whose
  `src` is a `data:image/svg+xml` URL, so no script runs, no link navigates and nothing it names
  loads; the SVG string never enters the DOM, and nothing is added to `body`. The worker gets the
  source and the page's font list only; its render options are fixed there and never taken from
  the file: `links: false`, `images: false` (a shape's `img:` is drawn without the image, nothing
  fetched), no `icons`, `math` or `config` (Pele inserts icon and math markup unfiltered), `limit`
  50 000 characters, `maxEdges` 500. A `%%{init}%%` directive or front matter `config:` changes
  only Pele's own layout settings; HTML labels, `click` callbacks and `javascript:` links are not
  drawn, and a `style`/`classDef` holding `url(...)` or `@import` is refused (a syntax error) or
  dropped, depending on the diagram type. Only
  `PeleError.code` leaves the worker, never its message (it quotes the diagram). Dark colors go
  into the SVG's root `style` as `--pele-*` values (an `<img>` sees no page CSS). Never rendered
  (shown as code with a reason): over 50 KB (checked before the worker is asked) or over Pele's
  limits; a syntax error; a diagram type Pele does not know; 10 s past the moment drawing started
  (the iframe is removed, which ends its worker; the next diagram starts a new one); the sandbox
  saying it is broken (its worker failed to start or load), not ready 2 s after its page loaded
  (an error or sign-in page), or not ready and answering within 30 s. One diagram in the sandbox
  at a time, only near the viewport, 50 results cached by source and theme. Export (`utils/mermaid-export.ts`, `mermaid-export.tsx`): the PNG
  is that same `data:` URL decoded into an `Image` and drawn on a detached canvas (filled with
  the theme's background, at most 2×, 16 M pixels and 16 384 px a side), the SVG file that URL
  decoded in JS: Pele's output under the fixed options above as `svgToDataUrl` writes it,
  plus `background:<theme color>` in its root `style` (opened on its own, outside an `<img>`,
  it holds no script, link, image or external `url()`); nothing is fetched (`connect-src` has no `data:`), no CSP source added, and the
  SVG never enters the DOM. Share and Copy image only in a secure context (Web Share,
  `ClipboardItem`), the SVG download through a `blob:` link revoked after 60 s (the share sheet
  in the iOS Home Screen app). The saved name is the Markdown file's base name less its extension
  and `UNSAFE_CHARS`, plus `-mermaid-N`
- **Full-screen image viewer** (`pwa/src/components/image-viewer.tsx`, lazy chunk, mounted only
  while open): a Mermaid diagram, an image in Files and each side of an image in Changes open in
  a modal `<dialog>` showing the same URL already on screen (`data:`/`blob:`; nothing is read
  again, no request is made); a `blob:` URL replaced (and revoked) while it is open closes it.
  It pushes one history entry at the same URL (`history.state.termoteViewer`, a random id, no
  hashchange) so Back closes it; X, Escape and Android's `cancel` pop that entry
  (`use-history-close.ts`: one `back()` at a time, none while another is pending); `App.tsx`
  does not replace the address on that entry and drops a mark a reload left. Zoom/pan is Pointer
  Events and `transform` (`use-zoom-pan.ts`, `utils/zoom-pan.ts`; 0.5×–8× of fit, panning keeps
  the image on screen), `touch-action: none` on its stage, wheel listener non-passive; an SVG is
  drawn again at its zoomed size once a gesture ends. Its title is the app's name for the image
  (`visibleUnsafe` path, or "Mermaid diagram N"), never text from the file. Extra bar buttons
  (`actions`) are opt-in, given by a Mermaid block only, in a bar below the stage; their
  messages are the app's own text, in a `role="status"` node there, the dialog's name staying
  the title
- **Saving a file** (`PUT files/content?root=`, `server/files_write.go`): replaces the whole text
  of an existing file (a new one comes from `POST files/create`, see Creating a file in [`files-write.md`](files-write.md)). `writeGuard` (same-site JSON) plus the handler's own cross-site check and
  `requireWriteRole`; the `root` query is required (400, 409 once it moved). Body
  `{path, baseHash, text, reveal, encoding?, saveAs?}`: `encoding` (what GET `content` read the
  text as) from the fixed set of Files/Changes, `saveAs` only `utf-8` and only with `encoding`
  (else 400). Bytes on disk that already equal what the text encodes to are 200 (a repeated save
  is no conflict, a save as UTF-8 sent again too, with either line breaks), checked with
  `encoding` before anything about those bytes, without it after the checks of the file and its
  text; otherwise bytes other than `baseHash` (GET `content`'s `hash`, sha256 of the raw bytes) → 409
  `changed` (with `encoding`, before any fault of the text they decode to); never an overwrite. The read's path checks plus a write-only deny list (the
  install's data dir, the upload store); a sensitive name needs `reveal: true` (403
  `sensitive`). No component of the path may be a symlink; the parent is opened once through
  `os.Root` and used for every step. The file must be regular, one link, owned by the server user
  (Unix), owner-writable, without NUL once decoded from `encoding`, line breaks all `\n` or all
  `\r\n`, every byte valid in `encoding` (`invalid-encoding`, a save as UTF-8 too: those bytes
  would be lost) and encoding back to the very bytes read (`lossy-encoding`, not asked of a save
  as UTF-8) (422 `not_editable` + `reason`, or 403 `permission`; writing the new text on a read-only mount → 403
  `read_only`, on a full disk or quota → 507 `storage_full`, as a create); GET `content` reports the same check as
  `editable`/`notEditable`. Without `encoding` (a client or a kept draft from before encodings)
  the file must be valid UTF-8 whose BOM the text keeps (text starts with U+FEFF exactly when the
  file starts with `EF BB BF`), else 422 `not_editable` + `encoding-required`: no such save
  writes UTF-8 over a Shift-JIS, EUC-JP or UTF-16 file or drops a BOM. Text arrives with `\n` (a
  `\r\n` file gets them back), NUL or a lone `\r` → 422 `not_text`. It is encoded strictly, in
  `encoding` with the file's BOM, or as UTF-8 without one for `saveAs`: for Shift-JIS and EUC-JP
  a fixed table of characters an Apple keyboard types (〜 − ‖ ¢ £ ¬ — ¥) is first replaced by
  their full-width forms, and a character still not held → 422 `unencodable` + `line` and `char`
  (from the client's text, never the file's), never a `?`. At most 1 MiB once encoded (413
  `too_large`); body limit 6 MiB + 64 KiB, unchanged: a 1 MiB file decodes to at most 3 MiB of
  UTF-8 (half-width katakana) and JSON spells a control character in 6 bytes. 2 saves at a time
  (429 `busy`), read deadline 5 minutes once authenticated with a slot. A release from before
  encodings has none of these checks: a draft of a non-UTF-8 file kept on a device and saved
  after `termote update --version` back to one is written as UTF-8. Written to
  `.termote-edit-<random>` in the same directory (`O_EXCL`, mode set on the handle, `fsync`),
  the file read again, then renamed over it; the temporary file goes on any failure, ones older
  than 10 minutes are swept (only names of that exact form), every `.termote-edit-*` name is
  sensitive, and a save drops the root's cached git status. Saves of one file are serialised; an agent writing between the last read and the rename still loses its change (no
  compare-and-swap), and the rename drops ACLs/xattrs. A view-only client gets 403 `view_only`. The draft is kept in browser storage only as
  "Files/Changes state kept on the device" allows, never a sensitive file's
- **Desktop editor** (`pwa/src/components/code-editor.tsx`, CodeMirror 6, lazy chunk; languages
  and Vim mode in `assets/cm/`, never precached): shown only where `(pointer: fine)`; it edits
  the same draft as the textarea and saves through the same `PUT files/content` (Ctrl+S, and `:w`
  in Vim, only when there is something to save). No CSP source added: CodeMirror and
  `@replit/codemirror-vim` run no `eval` or `new Function`, and their styles are inline
  (`style-src 'unsafe-inline'`). Its `aria-label` is the app's text with the path, never the
  file's. Vim keeps its registers and search and `:` histories in module state shared by every
  editor: when the editor of a sensitive file the user chose to show (`reveal`) closes, they are
  dropped (`Vim.resetVimGlobalState_`). Escape is stopped at the editor while Vim is on, so the
  key that leaves insert mode does not restore a maximized panel
- **Files/Changes state kept on the device** (`pwa/src/utils/files-persist.ts`,
  `persisted-tabs.ts`, `pane-view.ts`; server `server/instance_id.go`): the snapshot's
  `instanceId` (16 random hex digits made once with `crypto/rand`, kept in `<stateDir>/instance-id`
  0600 through `writeStateFile`, made again when unreadable as one; not a secret, never logged;
  the state dir is in `FilesDenyDirs`) names the server. The PWA keeps in `localStorage`, under
  `termote-{files-tabs,changes-tabs,file-drafts,pane-view,recent-files}:<instanceId>:<pane key>[:<root>\0<path>]`
  with the pane's key and group name in each record: the open Files and Changes tabs (paths,
  scroll offsets, history, table layout), the Place the Files view shows (its id, kept even
  without a tab; one the server no longer offers falls back to the pane's folder), each pane's last view, the unsaved draft of a file
  (`root, path, baseHash, base, crlf, encoding, text, cells`; a draft whose `encoding` is not
  one of the fixed set of Files/Changes is not restored), and the files the user opened lately (at
  most 20 `root, path` pairs, written when the user opens a file from the tree, a search, a link
  or the command palette, never when tabs are restored or a file is created). Never kept: a tab
  or draft of a sensitive file the user chose to show (`reveal`/`revealed`: neither its name nor
  its text), nor such a file in a tab's Back history (an entry marked `reveal`, set by a link or
  a rename) or in the files opened lately (showing it, or a rename to it marked `reveal`, takes
  it out; a sensitive file not shown keeps its path, as its tab does), `intent`, the tree's open
  directories. A draft is written at once (never delayed) while it differs from
  the text read, removed at once on Save, Discard or back to that text; at most 1,000,000
  characters each and 1,500,000 for all, measured as stored JSON; too big, no room or a
  sensitive file's → in memory only, and `beforeunload` asks, the desktop app (Desktop unsaved changes), or the page's own dialog before the
  app itself leaves it: a new version's reload, another machine, signing out (`pwa/src/utils/leave-guard.ts`; Clear cache & reload and Log out and
  clear this device ask about every draft with changes, before they remove any) (it asks only for such drafts, for
  one another tab of the browser wrote or removed since, and for every one once this tab signed
  out).
  Drafts are written and read back only for a client that may write: a snapshot with
  `caps.role` `view` removes every kept draft. They come back once per pane in `applySnapshot`
  (`hydrateDrafts`), before any view reads a file, never over a draft in memory (one kept under
  the key of a version before Places, `:<path>`, is moved to its root's key; that read goes after
  one release); a record of
  another instance, or whose group name differs (a tmux `@N` used again after tmux restarted),
  is not read (a tab or view record is removed, a draft left to expire). A group renamed while
  the PWA is open (tmux, Herdr: the keys stay; Zellij: they move with it) takes its records
  along. Reading the file again: equal to the draft → the draft
  goes; another `hash` than `baseHash` → the `changed` banner (Save still never overwrites;
  Reload asks before dropping the draft); now sensitive → the draft goes; gone → a banner to
  copy or discard it. Restored tabs send their saved `root`: a pane that moved answers 409 and
  `rootChanged` closes clean tabs and asks about those with drafts. Records expire 14 days after
  they were written (a draft: after its text last changed), swept when the PWA loads. Log out,
  revoking this device in Devices and signing this browser out in Signed-in browsers keep every
  record for the next sign-in on this browser (the tab records still waiting written first), stop
  every later write and removal in this tab and set `termote-signed-out-keep`, on which every other
  tab of the origin stops too and removes nothing (its records, the tab list, the hidden
  workspaces and the command history stay; its Chat and review drafts in `sessionStorage` stay). Log out and clear this
  device (for a shared computer) and Clear cache & reload (before it ends the session, also when
  sign-in is off or the request fails) remove every record, the tab list (`termote-sessions`),
  the hidden workspaces (`termote-hidden-workspaces`, and the worker's `/__hidden` copy) and the
  command history (`termote-command-history`, and each tab's copy in memory), stop
  every later write in this tab (pending ones included) and set `termote-signed-out`, on which
  every other tab of the origin does the same and forgets its tabs and drafts. A tab that does not
  hear it (on `/login` after a plain Log out, or discarded by the browser) comes back with its
  `sessionStorage`: as the PWA loads there (and when a pane's are read from storage), the Chat drafts,
  the review comments and what Chat ran in a shell are dropped unless written after the time `termote-signed-out` holds
  (`clearedAt`). A Chat draft's time is beside it (`termote-chat-draft-at:<paneId>`; both are written or neither), a review
  comment's in its record (`at`), and both keep it when they follow their pane (`remapChatDrafts`,
  `adoptChatDrafts` and the reviews' own); one whose time is not known (a Chat draft an older version
  kept) stays only on a browser never cleared. Each write and
  removal first checks both keys (`mayPersist`, which `use-local-sessions.ts`,
  `use-hidden-workspaces.ts` and `use-command-history.ts` check too before writing their keys), so a tab not yet told writes
  nothing back after a clear, nor as if still signed in after a kept sign-out. A tab of an older
  version knows only `termote-signed-out`: it never removes what a kept sign-out keeps. Accepted
  gaps: a 401 (session expired, revoked from another device, server restarted) removes nothing,
  and `/login` runs no script, so a revoked device keeps its drafts until the PWA opens there again
  or 14 days pass, and a tab left there holds its Chat and review drafts in `sessionStorage` until
  the PWA loads in it or it is closed, a clear in another tab included; after a kept sign-out the next person to sign in on this browser finds them
  (the shared-computer case is what Log out and clear this device is for); a non-sensitive file can still hold a secret;
  psmux keys panes by window index, so after windows are renumbered tabs and drafts may not come
  back; a group renamed while the PWA is closed (tmux, Herdr) leaves its records unread; another
  tab of the browser editing the same file: the last write wins
- **Downloading a file** (`GET files/download?root=&path=&reveal=[&check=1]`,
  `server/files_download.go`): any regular file under the pane root, at most 100 MiB, as a download
  the browser never renders. `requireWriteRole` first (a view-only client gets 403 `view_only`,
  `check=1` too), then `begin` (`requireMethod(GET)`, the files routes' cross-site check, `nosniff`,
  `root` 409 once it moved). The path: `cleanRelPath` (`.` → 400 `not_file`), `createDenied` (the
  read deny list plus the install's data dir and the upload store → 403 `not_allowed`: such a file
  shows in Files but is not downloaded), parents through `walkParents` (a symlink, junction or
  swapped directory → 403 `symlink`, missing → 404), the file's `Lstat` (symlink/junction → 403
  `symlink`, directory, FIFO, socket or device → 400 `not_file`, never opened), a sensitive name
  without `reveal=1` → 403 `sensitive` (after the `Lstat`: a missing one stays 404), opened
  `O_NONBLOCK`, `SameFile` with the `Lstat` (409 `changed`), size from `Stat` over 100 MiB → 413
  `too_large`. It shares the 4 `files/raw` slots (429 `busy`, no wait). Headers:
  `application/octet-stream`, `Content-Disposition: attachment; filename*=UTF-8''<name>` (RFC 5987
  escaped, the base name without control or format characters, `download` when nothing is left),
  `Content-Length`, `Cache-Control: no-store`, CORP `same-origin`, and a second CSP `sandbox;
  default-src 'none'` on every answer of the route. Exactly the `Stat` size is sent (`CopyN`, 256
  KiB chunks; a file that grew sends no more), each chunk under a 2-minute write deadline and the
  whole within 30 minutes, so a client that stops reading frees its slot. One `audit: download
  path="<relative>" size by via` line (`by`: `password`, `session:<id>`, `device:<id>` or `none`; `via`:
  `session|device|basic|local|none`) right before the bytes, none for a refusal or `check=1`.
  `check=1` runs every check, takes no slot (a full pool still answers 429), sends no bytes and
  answers `{root, path, size}` (`no-store`): the PWA calls it first so each refusal gets a toast (a
  link with `download` never tells the page why it failed), then clicks a same-origin `<a
  download>`; between the check and the download a change shows as the browser's own failed
  download. In the iOS home-screen app (`isIos` and `isStandalone`), where such a link does nothing,
  the PWA skips `check=1` (the read of the bytes answers the same codes, and the tap's activation,
  about 5 s, is kept for the sheet), reads the bytes and calls `navigator.share({files})`; a
  `NotAllowedError` (the activation ran out) shows a toast whose Save shares from a new tap, closing
  the sheet is silent, and a `blob:` link revoked after 60 s is used only when `canShare` refuses
  the file. Download is in the open file's header (not for a sensitive file not shown, nor for a
  path through a link the tree has read) and on each regular file's row menu (a sensitive one asks
  first); never on a directory or a symlink row, never for a view-only client. Out of scope:
  directories, git versions, ranges
- **Opening a file in Windows** (`POST files/open-windows?root=` `{path, reveal, run, select}`,
  `server/files_wsl.go`; its Windows checks are in `server/files_windows_checks.go`, shared with
  files/open-local on Windows itself): only when the server runs under WSL outside a container
  (`systemScope() == "wsl"`), with WSL interop on (`WSLInterop` or `WSLInterop-late` reads
  `enabled`) and `explorer.exe` found under the drives' mount (`wslpath -u C:\` at startup, never
  `WSL_DISTRO_NAME` or `PATH`), and never over the machine bridge (`isBridge`: the user of another
  Termote sits at another device); otherwise 501 `unavailable`. `startJSONWrite` (POST, `root`
  required, `writeGuard`, `requireWriteRole`: a view-only client gets 403 `view_only`), one of the 4
  `files/raw` slots (429 `busy`, no wait). The path: `cleanRelPath` (`.` is the root, opened as a
  folder); then the absolute Linux path (root and `rel`) must name the same file to Windows
  (`windowsReadsAsIs`), else 400 `windows_name` before anything is stat'd or run: no `\` (a
  separator to Windows, so a Linux name `..\..\x` opens a file outside the root, checked on WSL),
  no `,` (explorer.exe splits its argument there and opens what is before it: `a.txt,z` opened
  `a.txt`), no `:` (a stream), no `* ? " < > |` or control character (not allowed in a Windows
  name), no component ending in `.` or a space (Windows drops it: `a.cmd.` opens `a.cmd`), no
  U+F000 to U+F0FF (WSL shows a Linux name holding one of those characters to Windows with it moved
  there and moves it back on access, so `d` U+F03A opens the Linux `d:`); then
  `createDenied` → 403 `not_allowed`, parents through `walkParents` (symlink, junction or
  swapped directory → 403 `symlink`, missing → 404), the entry's `Lstat` (symlink/junction → 403
  `symlink`; only a regular file or a directory, else 400 `not_file`), a sensitive name without
  `reveal` → 403 `sensitive`, a regular file Windows may run as a program without `run: true` → 403
  `runs_program` (`windowsMayRun`): an allow list, not a deny list, since a deny list kept missing
  types Windows or a common program runs on open (`.sh` with Git for Windows, `.py` with the `py`
  launcher, `.wsb`, a theme, a disk image). Only an extension in `openViews` (text and code,
  `.pdf`, pictures; compared in ASCII lower case) opens without asking. Left out, so
  asked about: a type whose program acts on what the file says as it opens it (Office, ODF and
  `.rtf` fetch a remote template, Excel opens `.csv`/`.tsv`, an `.xml` names the Office program, a
  browser opens `.html .htm .svg .epub`, an interpreter may own `.lua` or `.jl`, Photoshop and
  ExtendScript run a `.jsx`, WinGHCi a `.hs`, and a media player such as VLC reads a sound or a
  video by its content, a playlist naming another computer's share among them; `.ts` and `.mts` are
  transport streams as well as TypeScript), and `.zip`, which
  Explorer shows as a folder without the folder check below, and so does a name with no extension (Windows asks which program);
  any other, a dotfile's whole name included, asks, and so does any extension holding a byte beyond
  ASCII (Windows folds case its own way: U+017F is an S to it). A directory named like a shell object
  (an extension starting `.{`, `x.{CLSID}`) asks too, and so does any path through one (a folder of
  the path named so, the pane root or the Place and the folders above it included: Explorer runs its
  handler to reach what is below it); a path through one that the folder check below refuses (a
  Folder Shortcut's `target.lnk`) is refused, run or not, 403 `folder_reaches`. A directory, the root included, that directly
  holds a `.url .lnk .scf .library-ms .searchconnector-ms .search-ms .website .settingcontent-ms`, a theme (`.theme
  .themepack .deskthemepack`, whose thumbnail has loaded a remote wallpaper), a `.pif`, a name whose
  extension holds a byte beyond ASCII (`x.ſcf` is a `.scf` to Windows), a name like a shell object
  (`x.{CLSID}`, file or folder: a Folder Shortcut resolves its `target.lnk` to show it) or a `desktop.ini`
  (any case, a letter beyond ASCII standing for any letter: `desktop.ıni`), each name read as Win32 reads
  it, without trailing dots or spaces (`x.{CLSID}.`, `a.lnk`, which Linux can write under `/mnt/c`),
  or holds a subfolder,
  or a link to a folder inside the pane root (Windows may follow it), that holds a `desktop.ini`, which
  Explorer reads to show that subfolder, or, on the distribution's share, a link out of the pane root,
  a link to nothing or an entry neither a file nor a folder (Explorer draws the subfolder's thumbnail
  from the pictures in it; on a Windows drive Windows answers for those, below, since drvfs shows a
  junction there, as pnpm and npm make in `node_modules`, as an absolute link) (or,
  in the folder itself, a link out of the pane root, a link to nothing, which may be an
  NT link to another computer's share under `/mnt/c` that Linux cannot follow, an entry neither a
  file nor a folder, more than 10000 entries across
  both levels, or one that cannot be read; a shortcut deeper down is not shown, so not looked for)
  is refused, run or not, 403 `folder_reaches`. So is a folder below the root when a folder
  Explorer's navigation pane shows on the way to it, expanded to it, holds a `desktop.ini`, a name
  like a shell object, a link that cannot be followed inside the pane root or an entry neither a file
  nor a folder (a dangling link at a repository's root refuses each folder below it): each folder
  from the root down to its parent, and the folders beside each (their own count of 10000 entries;
  the shell object on the way itself is the one `run` was asked about; a second shell object on the
  way, at any depth, the root's included, is refused even with `run`).
  Explorer reads their icon or the folder's settings from a location they name, a
  share on another computer among them, while it only shows the folder, sending the Windows user's
  NTLM hash there. On a Windows drive (`/mnt/<letter>`), where drvfs may show an NT link to another
  computer's share as a plain file, Windows itself is asked before `explorer.exe` runs: Windows
  PowerShell, found at startup beside `explorer.exe`, run with `-Command` and a fixed script (no
  double quote in it), the path in `TERMOTE_OPEN_PATH` passed through `WSLENV` (no character of the
  path is read as PowerShell), answers whether the file or folder, a folder on the way to it up to the
  drive's root, or, only once those are known not to be links, an entry of the folder is a symbolic
  link or a junction, or, only once every entry is known not to be one, an entry of one of its
  subfolders is a symbolic link (a junction there, as pnpm and npm make in `node_modules`, only
  reaches a local volume) (so no link is followed to list it; a subfolder that cannot be listed, as
  a drive's `System Volume Information`, fails); a link, any other answer, a failure, a
  timeout (10 s) or no PowerShell refuses it, 403 `folder_reaches`. Other reparse points (OneDrive's placeholders) are not links. The
  distribution's share shows Linux's own view and is not asked. The check is of the folder as it is when opened: a file a later `git pull` adds
  to the open Explorer window is not looked at, nor is a folder above the root but for a shell
  object on the way. Windows
  asks before running a file only when its zone says so (on the machine checked, a `.cmd` under
  `\\wsl.localhost` was asked about, one under `/mnt/c` ran at once), so Termote asks itself. The Windows path is built from the absolute
  path (`/mnt/<x>/…` → `X:\…`, else the distribution's share from `wslpath -w /`) and refused (400
  `not_file`) when it is empty or holds NUL, a line break or `"`; `explorer.exe` runs with it as its only argv entry (never a shell, `cmd.exe` or
  `start`), or with `select: true` with two, `/select,` then the path (Explorer shows the folder holding
  it, the item selected: WSL interop quotes an argument holding a space whole, and Explorer ignores a
  quoted `"/select,<path>"`, checked on Windows 11; `/select, "C:\a b\c d.txt"` selects it, the path
  holding no `,` or `"` (`windowsReadsAsIs`)), cwd `/`, a 10 s timeout, its exit status ignored (it exits 1 on success); a program that
  never started is logged and answered as an internal error. One `audit: open-windows path by via`
  line before the run, with `select=true` then `run=true` after `path` when asked. `select` never
  asks about the file as a program (it is shown, not opened), but a directory named like a shell
  object and a path through one still ask, and the folder checks above apply to the folder Explorer
  lists, the one holding the item (`windowsShowReaches`: its entries, the item itself left to `run`,
  and the folders on the way to it; selecting the root lists the folder above it, read as a root of
  its own), and on a Windows drive PowerShell is asked about that folder. Windows then opens it with the default program for its type, on the machine
  the server runs on: a full client can run a Windows program this way, as it can from its shell.
  The tree answer carries `windowsRoot` (the root as Windows names it, also to a view-only client:
  it already gets `root`) and `windowsOpen` (full role and the route usable), neither over the
  machine bridge. The PWA offers Copy
  Windows path on every row and tab menu, and Open in Windows on a file's or folder's row and on a
  tab of the current root, never for a sensitive file not shown nor for a path through a link (it
  offers no `select` yet). On
  `runs_program` it asks first ("Run this file as a program?", naming the file and that Windows
  runs it with the Windows account's access; Run and Cancel, Cancel focused), then sends the same
  request with `run: true` once; Cancel sends nothing. `windows_name` shows that the path has a
  character Windows reads differently
- **Opening a file with the system's app** (`POST files/open-local?root=` `{path, reveal, run,
  select}`, `server/files_open_local.go`): the desktop app opens a file or folder under the pane
  root with the system's default app, or shows it selected in the file manager (`select`), on the
  machine both run on. The server checks the path and answers where it is; it runs nothing (it runs
  as a service, which may lack the graphical session's environment; the app is in that session). It
  answers only a request on the desktop socket (`isDesktopSocket`, see Desktop socket in
  [access](access.md)), never over the machine bridge (`isBridge`), and only on a server on the host
  (`systemScope() == "host"`, read once at startup: under WSL the path names a Linux file, which
  files/open-windows opens; a container opens no desktop socket); otherwise 501 `unavailable`, so a
  browser over TCP, another Termote's user and the app in WSLg never get a path from it.
  `startJSONWrite` (POST, `root` required, `writeGuard`, `requireWriteRole`: a view-only client gets
  403 `view_only`), one of the 4 `files/raw` slots (429 `busy`, no wait). The path, in
  files/open-windows' order: `cleanRelPath` (`.` is the root); an absolute path holding NUL or a line
  break → 400 `not_file`; on Windows the root must be a full drive path (`X:\…`) or a share
  (`\\host\share\…`), no `\\?\` or device path, and its names past that, and the part under it
  (never the absolute path: every one holds `:` and `\`), must read as they are
  (`windowsRootReadsAsIs`, `windowsReadsAsIs`), else 400 `windows_name`; `createDenied` → 403
  `not_allowed`; `walkParents` and the entry's `Lstat` (`lstatOpen`, shared with files/open-windows:
  link or junction → 403 `symlink`, missing → 404, only a regular file or a directory, else 400
  `not_file`); the root itself, resolved already, must still be a directory (a link or a file
  swapped in → 403 `symlink`); a sensitive name without `reveal` → 403 `sensitive`. Then, unless
  `select` (shown, not opened) or `run: true`, an item the system may run as a program → 403
  `runs_program` (`openMayRun`): on Windows `windowsMayRun` and `windowsFolderMayRun` as for
  files/open-windows; on macOS and Linux, stricter, since they run what Windows only asks about: a
  name with no extension (macOS opens a Unix program in Terminal, which runs it), a regular file with
  any execute bit whatever its extension, an extension not in `openViews` or holding a byte beyond
  ASCII (`.desktop`, `.command`, `.tool`, `.terminal`, `.fileloc`, `.webloc`, `.inetloc`, `.html`...
  all ask), and on macOS every directory with an extension (LaunchServices takes many such folders
  for a bundle and runs it; an allow list of none rather than a list of bundle extensions). On
  Windows itself the rest of files/open-windows' checks apply too: a directory named like a shell
  object or a path through one asks (`select` included: Explorer runs the handler to show it), and
  `windowsShowReaches` refuses (403 `folder_reaches`) the folder Explorer lists (the folder opened,
  or with `select` the one holding the item; the root's parent when the root is selected) and the
  folders its navigation pane shows on the way, each as files/open-windows checks them, a subfolder's
  links included (Go reads a junction as it is, so nothing is asked of PowerShell); and the item and
  every folder above it up to its drive or share must not be a symbolic link or a junction, read
  from its reparse tag on a handle opened with `FILE_FLAG_OPEN_REPARSE_POINT` (`windowsLinksOnWay`;
  a folder above the root was never resolved by the server; other reparse points, OneDrive's
  placeholders among them, are not links), else 403 `folder_reaches`; an error reading any of these
  refuses too. One `audit: open-local path by via` line, with `select=true` then `run=true` after
  `path` when asked, before the answer. The answer is `{path, abs, kind, id}`: `abs` the absolute
  path on this machine, `kind` `file` or `dir`, `id` the item itself, decimal `<device>:<inode>` from
  the `Lstat` on Unix, `<volume serial>:<file index>` on Windows from a handle opened on the item
  itself (a reparse point there now → 403 `symlink`): the app compares it with its own read of
  `abs` right before it opens it, so a path swapped for a link or another item since is not opened;
  what changes after that read is not covered: a folder's
  contents (a `desktop.ini` added since, a bundle's `Contents/`), a file's contents or, on macOS,
  its extended attributes, and a file manager drawing thumbnails reads the files it shows, as it
  does when the user opens that folder. The tree answer carries `localOpen` (`localOpenFor`: the
  desktop socket, not the bridge, not a view-only client, a server on the host). What the app checks
  before it opens the answer (the id, and macOS metadata or Linux content that runs a file whatever its
  name) is in Desktop open with system app ([desktop](desktop.md))
- **Reading a document to preview** (`GET files/document?root=&path=&reveal=`,
  `server/files_document.go`): the bytes of a `.pdf`, `.xlsx` or `.docx` under the pane root, for
  the PWA to parse in a worker. Read like `files/raw`'s worktree file: `begin`, `viewHides` (a
  view-only client reads it too, as it reads `files/raw` and `content`, only what git lists, and
  never with `reveal=1`, refused 403 for it as on every read route),
  `cleanRelPath`, the read deny list, `os.Root` `O_NONBLOCK` and every check on the open handle in
  `content()`'s order (missing → 404 even for a sensitive name; a sensitive name without
  `reveal=1` → 403 `sensitive`; not a regular file → 415 `not_document`). `side` is refused (400):
  Changes keeps showing these as binary. The kind comes from the name and is checked on the first
  1 024 bytes: a PDF holds `%PDF-`, an `.xlsx`/`.docx` starts `PK\x03\x04`, else 415
  `not_document`; an OLE compound file (a password-protected or IRM Office file) → 415 `encrypted`;
  a Git LFS pointer → 415 `lfs_pointer`. Over 30 MiB → 413 `too_large` with `size` in the body
  (`tooLargeError`). It shares the 4 `files/raw` slots (429 `busy`, "too many files at
  once"), taken through `takeRawSlot` like `files/raw`, so a view-only client never holds the last
  one. Sent by `writeDownload` (256 KiB chunks, 2-minute idle deadline each, 30 minutes in
  all) with its headers and a second CSP `sandbox; default-src 'none'` on every answer. One
  `audit: document path="<relative>" size by via` line before the bytes, none for a refusal
- **Previewing an HTML file** (`GET files/html?root=|rootId=&path=&reveal=[&scripts=1][&check=1]`,
  `server/files_html.go`): the bytes of an `.html` or `.htm` (any case) under the pane root, for the
  PWA to show in a sandboxed frame. A path the router matched but `isHTMLPreviewPath` does not (an
  escaped slash in the pane segment, which a Place leaves unresolved) answers 404 `not_found` before
  anything is read, so the bytes never go out under the app's policy. Read in `files/document`'s order: `begin` (GET only,
  `crossSiteRejection`, `nosniff`, 409 for a changed `root`), 409 for a `rootId` of another root, `side` refused (400), `viewHides` (a
  view-only client reads only what git lists, never with `reveal=1`, 403 `view_only`), `cleanRelPath`,
  the name (else 415 `not_html`), the read deny list, `os.Root` `O_NONBLOCK` through `rootFor`, and on
  the open handle: a sensitive name without `reveal=1` → 403 `sensitive` (a missing one stays 404), not
  a regular file → 415 `not_html`, over 4 MiB (`maxViewSize`) → 413 `too_large` with `size`
  (`tooLargeError`), a Git LFS pointer → 415 `lfs_pointer`. It shares the 4 `files/raw` slots through
  `takeRawSlot` (429 `busy`; a view-only client never holds the last one). `check=1` runs every check
  without taking a slot (still 429 when none is free, or only the last for a view-only client), reads
  only the start the LFS pointer test needs, and
  answers `{root, path, size, rootId}` with `no-store`, so the PWA can say why a preview fails (a frame
  never tells the page). A page whose scripts run can read its own address and navigate its frame, so the
  frame's URL never holds the root's absolute path: the check (the app's own `fetch`) sends `root`, and
  the frame names it by the `rootId` that check gave (`withRootId`), an HMAC-SHA256 of the root cut to
  128 bits under a key drawn at each server start and never sent (`rootIDs`), so it tells nothing of the
  path, a guess included. The URL still holds the file's path in the root, the pane and Place ids and
  the file's hash. Known and accepted: a Place id is a hash without a key, the same natively and in the
  container, so unlike `rootId` it is an identifier, not a way to keep a Place's path secret. A server without `rootId` (an older machine) gets a frame URL without either. The frame stays hidden until it loaded and
  the PWA ran the check once more with `root` (`checkLoaded`): a root that is another now, or a check that
  fails, takes the frame away, and an id that is another (a server started again, or replaced by an older
  version) frames the page again. So a page of another root is never shown, though where the frame's own
  request compared nothing its scripts, when run, may have started in the sandbox. The answer is `text/html; charset=utf-8` when the bytes are valid UTF-8, else
  `text/html` (the page's BOM or `<meta charset>` picks; a file in another encoding without one shows
  wrong characters, accepted). With `scripts=1` and valid UTF-8 bytes, `withStorageShim` puts the fixed
  ASCII `htmlStorageShim` script in after a leading BOM, whitespace, comments and the doctype (else at
  the start), so the page keeps its standards mode; it takes no input from the request or the file.
  Where reading `localStorage` or `sessionStorage` throws in the sandbox, it defines that one on the
  frame's window as a `Map` kept in the frame's memory (empty at each load, never the browser's storage
  nor Termote's, no network); `Content-Length` counts it, the audit's `size` is the file's. Then
  `no-store`, CORP `same-origin`, `Referrer-Policy: no-referrer`, no
  `Content-Disposition`, sent by `sendChunks` (`writeDownload`'s deadlines). One `audit: html
  path="<relative>" size scripts by via` line before the bytes, none for a refusal or `check=1`.
  `securityHeaders` gives every answer of the route, a refusal included, exactly one policy in place of
  the app's (Content-Security-Policy in [`access.md`](access.md)): without `scripts=1` (exactly `1`;
  `true`, `01` or `Scripts=1` are not) `sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src
  data:; base-uri 'none'; form-action 'none'; frame-ancestors 'self'` (no script runs at all), with it
  `sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline'; …` with the same rest
  (`htmlPreviewPolicy`). Either way the page is an opaque origin (no cookie, storage or same-origin read
  of Termote's, opened on its own too), loads and sends nothing over the network (`default-src 'none'`
  covers `connect-src`, images other than `data:`, fonts and frames), and is framed by a page of this
  origin only. Relative resources (`./style.css`, `./app.js`) and a whole folder are not served: a
  non-goal. `caps.htmlPreview` (the snapshot, with Files) tells the PWA the route exists. The PWA
  (`pwa/src/components/html-preview.tsx`, `pwa/src/utils/html-preview.ts`) offers Preview on an
  `.html`/`.htm` read as text only in Files (not Changes, not a file the agent named, whose `place`
  opens no `files/html`) and only when the server, or the machine whose page is open, reports
  `caps.htmlPreview`; the file opens as its source, and a view-only client previews and runs scripts
  too. It calls `check=1` first and shows the refusal's reason in place of a frame. In the desktop app
  the frame's `src` is the app's `/desktop/html-frame?key=<k>`, never the `/api` URL (Desktop HTML preview
  frame in [`desktop.md`](desktop.md)). The frame is
  `<iframe sandbox="">` (or `sandbox="allow-scripts"`), `referrerpolicy="no-referrer"`, `allow=""`, never
  with `allow-same-origin`, `allow-top-navigation*`, `allow-popups*`, `allow-forms` or `allow-modals`,
  and a new element for each `src`. Termote draws above it, outside the frame where the page cannot
  draw: "HTML preview: the file's content, not Termote", the name (`visibleUnsafe`), the scripts'
  state, Run/Stop scripts and the sentence that scripts run isolated and cannot read Termote but can
  send this file's content elsewhere; the border turns to the warning colour while scripts run. The
  preview and scripts are chosen per tab and file in a module `Map` only (never `localStorage`, the
  files state kept on the device, a setting or a settings proposal): another tab of the same file
  starts with the source, a tab that shows another file or closes (`keepHtmlPreviews`) forgets it, a
  reload forgets all. A second `load` of the frame (the page followed a link, a `meta refresh` or set
  `location`) replaces it with a message and Reload. Residual risks, accepted: a page can navigate its
  own frame to any address (no `allow-top-navigation`, so never the tab), and with scripts it can carry
  the file's content out that way; a script can keep the tab's thread busy or hang it
- **Office and PDF previews** (`pwa/src/components/document-preview.tsx` and its viewers): the
  page's CSP is not loosened for them (no `'unsafe-eval'`, no `'wasm-unsafe-eval'`, no `font-src
  data:`); every E2E spec fails on a violation of the page or of any worker
  (`pwa/e2e/fixtures.ts`). Parsing runs in workers only, each request with a timeout (30 s to load
  the worker, 20 s per request, `DocumentWorkerClient`); on timeout or failure the worker is
  `terminate()`d and the viewer says why with Download (full clients). PDF: one worker per
  document, owned by the viewer (`new PDFWorker({port})`; pdf.js never terminates a port it was
  given), ended on close, failure or a 20 s open timeout; `getDocument` gets fixed options only
  (`pdf-options.ts`: `enableXfa: false`, `useWasm: false`, `wasmUrl`/`cMapUrl`/
  `standardFontDataUrl` under `/assets/doc/pdfjs-<version>/`, `maxImageSize` 40 MP), no scripting
  manager, annotations shown but not editable, `maxCanvasPixels` 16 M; `wasmUrl` only serves the
  JS fallback decoders of JPEG 2000 and JBIG2. External links open in a new tab with `noopener
  noreferrer nofollow`; internal ones move between pages without touching `location.hash`.
  `.xlsx`/`.docx`: `zip-guard.ts` runs first in the worker and checks only what the zip declares
  (no ZIP64, no data descriptor, local header equal to the central one, no repeated name, at most
  2 000 entries, 100 MiB per entry and 200 MiB in all); what really bounds a zip bomb is the
  timeout and `terminate()`, and an entry that inflates past the worker's memory before the
  timeout ends the worker (or, at worst, the tab), never the page's data. A sheet is read by the
  cells it holds, not by the range it declares (rows up to the last with data, 201 columns), a
  row at a time until its TSV reaches 1 MiB: it reaches the table view as at most 1 MiB and 200
  columns (the size its main-thread fallback was built for), cut by rows with a note. A `.docx` is
  converted by mammoth, parsed by xmldom and filtered by an allowlist in the worker
  (`docx-sanitize.ts`: no `id`, no `#` link, `href` only `http(s)`/`mailto`, images only
  `data:image/(png|jpeg|gif|webp)`, spans 1–1000; limits of 5 Mi UTF-16 units of text, 50 000 nodes, depth
  64, 20 MiB of images); the page gets a JSON tree, checks each tag and attribute again and builds
  React elements. No `innerHTML` or `dangerouslySetInnerHTML` in `pwa/src` outside tests
- **Excalidraw drawings** (`pwa/src/components/drawing-preview.tsx`, `pwa/src/utils/drawing-*.ts`,
  `pwa/src/utils/obsidian-drawing.ts`): no route of their own. `.excalidraw`, `.excalidrawlib`,
  `.excalidraw.svg` and `.excalidraw.md` are read through `files/content` and written only through
  the same save as the text editor (a draft marked `drawing`, the base hash, the write role); a
  client that may not save gets Excalidraw's view mode and no change is taken. `.excalidraw.png` is
  read through `files/raw` and never written. The page's CSP is not loosened: Excalidraw's fonts,
  every one of them, are served from `/assets/drawing/excalidraw-<version>/fonts/`;
  `drawing-assets.ts` sets `window.EXCALIDRAW_ASSET_PATH` before the editor's chunk loads (its
  modules read it as they start) and wraps `window.FontFace` so a face made from a `src` string
  keeps only this origin's and `data:` sources (Excalidraw names its CDN, `esm.sh`, after each of
  its fonts, and Chrome reports a violation for every such source of a face made). Excalidraw's
  own open, save to a file, export, save as image, browsing and publishing libraries and its
  links to its own sites are off (`drawing-preview.css`, its main menu given without them) (export subsets fonts with
  WebAssembly, which the policy does not run), `aiEnabled` is off, and `validateEmbeddable`
  refuses every link (an embedded page would be a frame of any site); an `.excalidraw.svg` is
  written by `exportToSvg` with `exportEmbedScene` and `skipInliningFonts`. A file saved never
  names the page's origin (a host of the user's): `EXCALIDRAW_EXPORT_SOURCE` is set to
  `https://excalidraw.com` with the asset path, and a file's own `source` is written back. Only a
  library file's library is ever written: Excalidraw reports the library of any file. A file is parsed by
  Excalidraw's own `loadFromBlob`/`loadLibraryFromBlob`; an Obsidian file's scene is the fenced
  block under its Drawing heading (LZ-string or plain JSON), and a save rewrites only that block
  and the Text Elements section. The editor, the packages only it imports and its fonts are built
  under `assets/drawing/` (`drawingModules` in `pwa/vite.config.ts`), never precached by the
  service worker. `pwa/e2e/files-drawing.spec.ts` fails on any violation and on any request that
  leaves this origin
