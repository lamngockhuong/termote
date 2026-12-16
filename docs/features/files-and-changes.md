---
title: "Files and Changes"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Files and Changes

Files lets a user browse, preview and edit the files of the pane on screen from a browser or a
phone, without typing commands in the terminal. Changes shows what git reports as changed in the
same folder and lets the user review each diff, stage or unstage it, or throw it away. Both views
work on one folder, the pane's root: the top of the git repository the pane's program is in, or
that program's working directory outside a repository. Files can also show a few host folders the
operator allowed, called Places. Every path is checked on the server, so a client can only reach
files under that root.

## Where it is reached

| Entry point                                                                         | Who                   | Note                                                                   |
| ----------------------------------------------------------------------------------- | --------------------- | ---------------------------------------------------------------------- |
| **Files** and **Changes** buttons in the header (desktop), or the view menu (phone) | Signed-in user        | `website/src/content/docs/usage/files.mdx` "Where to Find Them"        |
| **Places** menu at the top of Files; **Pane folder** goes back                      | Full-access device    | Lists `GET /api/mux/files/places` (`server/files_places.go:197-215`)   |
| `/api/mux/panes/{id}/files/*`                                                       | Same, through the API | Route list at `server/files.go:174-205`                                |
| `termote start --allow-path <dir>` / `--remove-path <dir>`                          | Host operator         | The only way to add or remove a Place (`server/files_places.go:17-19`) |
| A file path the agent printed in the Chat view                                      | Signed-in user        | Opens in Files; see [Chat view](chat-view.md)                          |

Uploading files into a folder of Files is in [Uploads](uploads.md); opening a file in Windows
under WSL is in [Open in Windows](open-in-windows.md); running scripts of the root is in
[Tasks](tasks.md); rendered previews (Markdown, tables, PDF and Office files, HTML, drawings, image
compare) are in [File previews](file-previews.md).

## Behaviour

### Which folder is the root

- The root is the git top level of the pane's working directory, or the directory itself outside a
  repository or without git (`server/files_root.go:825-880`).
- When git refuses the repository for its owner, the server still trusts it, passing
  `safe.directory`, if its own user owns it, or in the container when it is the mounted workspace or
  a Place; otherwise the root is the plain directory (`server/files_root.go:853-866`,
  `server/files_root.go:1053-1085`).
- Files is offered only by a backend that reports pane directories; otherwise every route answers
  501 (`server/files.go:311-317`).
- Every write sends the root the client last saw. When the pane has moved to another root, the
  server answers 409 with the new root instead of acting (`server/files.go:274-276`,
  `server/files.go:1025-1028`). A write without `root` is refused (`server/files_delete.go:106-111`).
- **Refresh** asks for the root from where the pane is now (`server/files.go:545-548`).

### Paths a client may name

- A client path must be relative: an absolute path, `..` climbing out, or NUL is refused before
  anything opens (`server/files.go:418-431`). Files are then opened through Go's `os.Root` under the
  root, so a link cannot lead a read out of it (`server/files.go:598-620`), except, for a full
  client, a link into another worktree of the same repository, which is listed and read but never
  saved through (`server/files.go:595-597`, `server/files.go:890-894`).
- Never served, in any root: `/proc`, `/sys`, `/dev` (`server/files_os_unix.go:22`), the server
  user's `~/.ssh` and `~/.gnupg` (`server/files_places.go:178-186`), Termote's config and state dirs,
  its upload store and its trash (`server/main.go:82`, `server/serve.go:721-725`), and anything inside
  the repository's `.git`, by name or by where a link leads (`server/files.go:437-477`).
- Never written, on top of those: the install's data dir, the upload store and the trash
  (`server/serve.go:725`, `server/files.go:108-111`, `server/files_create.go:169-171`).
- A folder lists at most 5000 entries (`server/files.go:28`).

### Sensitive names and reveal

- A name that usually holds secrets (`.env`, `*.pem`, `id_rsa*`, `credentials*`, `*.tfstate` and
  others), or anything under `.ssh`, `.gnupg`, `.aws`, `.kube`, `.docker`, `.config/gh` or
  `.config/gcloud`, is sensitive; a link to such a file is sensitive too
  (`server/files_sensitive.go:9-48`, `server/files.go:507-512`).
- A sensitive file is listed with a mark, and its contents are not read until the client asks
  again with `reveal` (`server/files.go:823-833`). A save, a stage or a discard of it needs
  `reveal` too (`server/files_write.go:181-183`, `server/files_git_apply.go:137-139`).
- This is a confirmation, not a boundary; the boundary is the deny list above
  (`server/files_sensitive.go:10-11`).

### Previewing a file

- A text file up to 4 MiB is shown; up to 1 MiB it is also editable (`server/files.go:29-34`).
  Larger, binary or special files answer "not previewable" with the reason
  (`server/files.go:872-874`, `server/files.go:885-887`).
- A file not in UTF-8 is detected and decoded (UTF-16 LE/BE, Shift-JIS, EUC-JP,
  `server/files_encoding.go:21-25`), at most two at a time server-wide (`server/files.go:875-888`).
  At most 16 reads run at once server-wide, and a file over 1 MiB also takes one of two large-read
  slots; the next gets 429 `busy` (`server/files.go:42-51`).

### Editing, creating, renaming, deleting

- A save replaces the whole text and needs the hash of the version the client read; if the file
  changed since, it answers 409 `changed` and writes nothing (`server/files_write.go:232-234`). The
  same save sent twice is not a conflict (`server/files_write.go:227-231`). Saves of one file are
  serialised (`server/files_write.go:190-191`), and at most two run at once server-wide
  (`server/files_write.go:28`, `server/files_write.go:127-133`).
- The text must be UTF-8 without NUL or a lone carriage return (`server/files_write.go:184-189`).
- Create makes an empty file or folder and the folders above it, never replacing one
  (`server/files_create.go:61-65`). Rename moves a file under the same root, never replacing
  anything (`server/files_rename.go:48-50`).
- Delete moves a file to Termote's trash; an empty folder is removed; a file on another file system
  is deleted for good only after the client asks again (`server/files_delete.go:123-126`). Deleting
  a file needs the hash of the version read (`server/files_delete.go:170-172`); a file over 512 MiB
  is refused with 413 `too_large` and one with several hard links with 409 `hardlink`
  (`server/files_delete.go:15-17`, `server/files_delete.go:24-25`). Restore puts it back without
  replacing anything (`server/files_delete.go:395-397`). Trash entries are removed after 7 days, or
  oldest first past 1 GiB in total, but never one younger than an hour (`server/files_trash.go:20-26`).

### Places

- A Place is a host folder named with `--allow-path`. It is refused when it is the home folder or
  above it, at, inside or above a folder Termote never serves (its own dirs, `/tmp`, `/run`,
  `/var/run` and the mux socket folders among them), or a git directory
  (`server/cli_allow_path.go:46-63`, `server/cli_allow_path.go:66-112`,
  `server/cli_allow_path.go:150-188`).
- The server checks each Place again at start and skips a failing one with a log line
  (`server/files_places.go:94-125`). On every request it resolves the folder again and refuses it
  with `place_moved` once it leads elsewhere than at start (`server/files_places.go:142-155`).
- A Place's root is the Place itself, never a repository around it (`server/files_places.go:160-163`).
- Changes, diffs, stage/unstage/discard and the last commit are never served for a Place: 400
  `place_not_supported` (`server/files_places.go:166-176`).

### Changes: status and diffs

- Changes lists `git status` of the pane's root with the branch (`server/files_git.go:304-324`).
  Outside a repository the list is empty.
- git runs only through one runner: hooks off (an empty hooks dir), filters emptied, fsmonitor and
  the untracked cache off, no network transport, and `GIT_*` and `TERMOTE_*` stripped from its
  environment (`server/files_root.go:154-157`, `server/files_root.go:276-293`,
  `server/files_root.go:317-370`).

### Changes: stage, unstage, discard

- The action names a file git status lists, or one hunk of its diff (`server/files_git_apply.go:41-62`).
  The server reads a fresh status and refuses a file it no longer lists (`server/files_git_apply.go:114-129`).
- Refused: a file with a merge conflict, 409 `conflict` (`server/files_git_apply.go:119-124`); a
  change of a kind the action does not take, 409 `unsupported` (`server/files_git_apply.go:134-136`);
  a file that goes through a git filter such as LFS, 409 `filtered` (`server/files_git_apply.go:140`,
  `server/files_git_apply.go:172-176`); another git command holding the index lock, 409
  `index_locked` (`server/files_git_apply.go:205`).
- Discard keeps what it replaces in the trash, so it can be undone; it needs a trash and refuses a
  changed file over 1 MiB, a hunk discard included (`server/files_git_apply.go:18-20`,
  `server/files_git_apply.go:90-92`, `server/files_write.go:452-454`,
  `server/files_git_apply.go:333`). For a whole-file or deleted-file discard the index version is
  held to the same limit (`server/files_git_apply.go:423`).

### Tabs and Go to definition

- Open files show as tabs; past 10 the least recently used tab without unsaved changes closes
  (`pwa/src/utils/file-tabs.ts:5-6`).
- In a Go, JavaScript/TypeScript or Python file, Ctrl/Cmd+click on a name goes to its declaration
  (`pwa/src/utils/definition-langs.ts:9`, `pwa/src/utils/definition-langs.ts:41-52`). It looks in the
  file first, then searches the root through the files routes, reads the first 10 matching files to
  check them, and lists at most 50 places (`pwa/src/utils/definition-find.ts:32-43`). One result opens
  directly; several show a list.
- Ctrl/Cmd+Shift+click or a middle click opens the declaration in a new pinned tab, unless it is in
  the same file (`pwa/src/utils/definition-langs.ts:49-51`, `pwa/src/hooks/use-files.ts:689-693`).
  A middle click on a name never pastes the primary selection (`pwa/src/components/code-block.tsx:509`).

### Find a file, search contents, download

- **Find** matches a query of at most 256 bytes against the root's file list and answers at most
  200 paths, marked truncated past that (`server/files_find.go:17-23`, `server/files_find.go:501-530`).
  The list is cached for 30 seconds, and a walk stops at 200,000 paths or after 5 seconds, which
  leaves it incomplete (`server/files_find.go:24-40`). At most 50 folder names are excluded per find
  (`server/files_find.go:23`); the names come from the **Excluded folders** setting below.
- **Search** looks for text or a regular expression in the files of that list. At most two
  searches run server-wide, and the next gets 429 `busy`; a view-only client never takes the last
  slot (`server/files_search.go:26-27`, `server/files_search.go:258-262`). One search reads at most
  256 MiB for at most 5 seconds and answers at most 2000 lines, 100 per file; a line over 16 KiB is
  matched on its start only (`server/files_search.go:36-49`). A pattern compiling to more than 1000
  instructions is refused (`server/files_search.go:142`). File and skip globs are capped at 20 each
  (`server/files_search_glob.go:10-15`).
- A view-only client finds and searches only what git tracks, and never makes the server rebuild a
  list (`server/files_find.go:507-511`, `server/files_search.go:243-247`).
- **Download** sends a file of at most 100 MiB, with a sandbox content policy so it runs nothing
  under Termote's origin. It needs the write role, shares the four raw-read slots, and drops a
  client idle for 2 minutes or past 30 minutes in all (`server/files_download.go:14-33`,
  `server/files_download.go:54-80`, `server/files_download.go:145`). `check=1` only asks whether it
  would be served (`server/files_download.go:66-71`).

### Blame

- Blame shows, for each line of the file shown, which commit reachable from HEAD last changed it
  (`server/files_git_blame.go:54-78`). The client sends the hash of what it shows; a file changed
  since gets 409 `file_changed`, a file not in the last commit 404 `not_tracked`, a file over 1 MiB
  413 `too_large`, and a busy git 503 `busy` (`server/files_git_blame.go:24-30`). git's output is
  capped at 8 MiB and a commit summary at 512 bytes (`server/files_git_blame.go:16-22`).
- A view-only client gets blame only for a file it may read (`server/files_git_blame.go:61-64`).
  The PWA shows it in a gutter beside the lines (`pwa/src/components/blame-gutter.tsx`,
  `pwa/src/hooks/use-file-blame.ts`).

### Last commit, branch diff, files a session changed

- **Last commit** lists HEAD's message and files, and shows each file's diff; a diff asked for a
  commit that is no longer HEAD is refused so the client reads the commit again
  (`server/files_git_commit.go:25-26`, `server/files_git_commit.go:171-196`). A commit's file list is
  kept 30 seconds (`server/files_git_commit.go:20-22`).
- **Branch diff** lists what the pane's branch changed since it left a base branch: the files
  between the merge base and HEAD, and how many commits HEAD is past it. The base defaults to the
  branch the main worktree has checked out; a path is only ever one of the list
  (`server/files_git_branch.go:14-20`, `server/files_git_branch.go:165-190`).
- **Files a session changed** lists the files an agent's session touched through its tool calls,
  as paths relative to the root, never their contents. A path outside the root, under a deny dir or
  in the git dir is only counted; at most the latest 2000 are listed
  (`server/agent_touched_route.go:13-26`, `server/agent_touched.go:27`). A view-only client gets only
  the tracked files it may read, by name (`server/agent_touched_route.go:23-26`).

### Review comments

- In Changes or Files the user picks lines (Shift extends the range), writes a comment, and adds it
  to the pane's review (`pwa/src/components/line-comment-bar.tsx:6-7`,
  `pwa/src/components/line-comment-bar.tsx:35-38`, `pwa/src/hooks/use-review-composer.ts:14-16`).
- A review holds at most 50 comments of at most 4 KiB each, kept for this browser tab only
  (`pwa/src/utils/review-draft.ts:4-6`, `pwa/src/utils/review-draft.ts:39-40`,
  `pwa/src/utils/review-draft.ts:85-117`); when the browser cannot store it, a warning says it is lost
  on reload (`pwa/src/hooks/use-review-composer.ts:50-52`).
- **Review** in the pane's header sends all comments to an agent as one message, written in English
  whatever the app's language: the pane's own agent, else the one last picked for its group, else
  the user is asked (`pwa/src/components/review-panel.tsx:50-51`,
  `pwa/src/components/review-panel.tsx:63-66`, `pwa/src/components/review-panel.tsx:86-100`). It is
  refused when no agent is open, when the device may not send, or when the message is too long
  (`pwa/src/components/review-panel.tsx:91-99`). Only what was sent is removed; a comment added
  meanwhile stays (`pwa/src/components/review-panel.tsx:106-107`).

### Editor details

- A Markdown file being edited shows as source, preview, or both side by side (the default), chosen
  per device (`pwa/src/hooks/use-settings.ts:166-172`, `pwa/src/hooks/use-settings.ts:378`); side by
  side needs a mouse and a wide enough view (`website/src/content/docs/usage/file-editing.mdx:96-119`).
  Rich previews of other kinds are in [File previews](file-previews.md).
- The encoding menu in the Files header reads the file again as another encoding, or saves it as
  UTF-8 after asking; the PWA never converts, the server decodes and encodes
  (`pwa/src/components/file-encoding-menu.tsx:10-28`, `pwa/src/utils/file-encoding.ts:7`).
- The **Trash** sheet lists what was deleted while the root was this folder; an entry goes back to
  its path or goes for good, or every entry shown does (`pwa/src/components/trash-sheet.tsx:51-56`).
  The routes need `root`, the write role, and at most 500 ids per empty; each purge is audited
  (`server/files_trash_list.go:18`, `server/files_trash_list.go:187-200`,
  `server/files_trash_list.go:229-270`).
- Editor settings (desktop): font size (default 13), tab size (default 4), line wrap and Vim keys
  (`pwa/src/hooks/use-settings.ts:331-334`, `pwa/src/hooks/use-settings.ts:402-405`). **Excluded
  folders** names folders find and search skip, by default `node_modules`, `.venv`, `dist`, `build`,
  `target` and others (`pwa/src/hooks/use-settings.ts:87-100`, `pwa/src/hooks/use-settings.ts:316`,
  `pwa/src/components/settings-modal.tsx:2074-2075`).

## Permissions

| Role                                   | May                                                                                                                                                                                | May not                                                                                                                                                                          |
| -------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Full-access device or password sign-in | Everything above, Places included                                                                                                                                                  | Reach a denied path                                                                                                                                                              |
| View-only device                       | Browse and read files git tracks, in a repository that is not the home folder or above it; see changes of tracked files (`server/files.go:291-304`, `server/files_git.go:325-330`) | Reveal a sensitive file (`server/auth_role.go:112-118`); see Places (`server/files_places.go:208-213`, `server/files.go:260-264`); write anything (`server/files_delete.go:112`) |
| Another page, cross-site               | Nothing                                                                                                                                                                            | Every route checks the request is same-site first (`server/files.go:243-247`)                                                                                                    |

## Validation and messages

Errors are answered as JSON codes; OS and git text is only logged (`server/files.go:986-1047`).
Codes named above: `changed`, `sensitive`, `not_text`, `too_large`, `busy`, `permission`,
`read_only`, `storage_full` (`server/files_write.go:37-49`), `unknown_place`, `place_moved`,
`place_not_supported` (`server/files_places.go:41-45`), `invalid_action`, `conflict`,
`unsupported`, `filtered`, `index_locked` (`server/files_git_apply.go:22-28`). The PWA turns them
into messages under the `files.*` keys of `pwa/src/i18n/messages/en/files.ts`.

## Data touched

- Files under the pane's root or a Place, and the repository's index (stage, unstage).
- Termote's trash in the user's cache dir, `termote/trash` (delete, discard, restore;
  `server/files_trash.go:80-89`).
- On the device: open tabs, drafts and recent files (`docs/key-files.md`, `files-persist.ts`).

## Known limits

- A save has no compare-and-swap with the file system: an agent writing the file between the last
  check and the rename still loses its change (`server/files_write.go:159-161`).
- Junctions on Windows are not followed, only symbolic links
  (`website/src/content/docs/usage/files.mdx` "Files").
- The full rule list for each route lives in `docs/security-invariants/files-read.md` and
  `docs/security-invariants/files-write.md`; this spec states the user-visible rules only.

- The user doc says the 1 MiB discard limit applies to a whole file only; the code applies it to a
  hunk discard too (`server/files_write.go:452-454`). The user doc is the one to correct.

## Open questions

None at present. Questions about the rich previews are in [File previews](file-previews.md).
