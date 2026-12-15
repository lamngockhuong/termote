---
title: "Files and Changes"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-15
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
[Tasks](tasks.md).

## Behaviour

### Which folder is the root

- The root is the git top level of the pane's working directory, or the directory itself outside a
  repository, without git, or when git does not trust the repository's owner
  (`server/files_root.go:825-883`).
- Files is offered only by a backend that reports pane directories; otherwise every route answers
  501 (`server/files.go:311-317`).
- Every write sends the root the client last saw. When the pane has moved to another root, the
  server answers 409 with the new root instead of acting (`server/files.go:274-276`,
  `server/files.go:1025-1028`). A write without `root` is refused (`server/files_delete.go:106-111`).
- **Refresh** asks for the root from where the pane is now (`server/files.go:545-548`).

### Paths a client may name

- A client path must be relative: an absolute path, `..` climbing out, or NUL is refused before
  anything opens (`server/files.go:418-431`). Files are then opened through Go's `os.Root` under the
  root, so a link cannot lead a read out of it (`server/files.go:598-620`).
- Never served, in any root: `/proc`, `/sys`, `/dev` (`server/files_os_unix.go:22`), the server
  user's `~/.ssh` and `~/.gnupg` (`server/files_places.go:178-186`), Termote's config and state dirs,
  its upload store and its trash (`server/main.go:82`, `server/serve.go:724`), and anything inside
  the repository's `.git`, by name or by where a link leads (`server/files.go:437-477`).
- Never written, on top of those: the install's data dir and the upload store
  (`server/files.go:108-111`, `server/files_create.go:169-171`).
- A folder lists at most 5000 entries (`server/files.go:28`).

### Sensitive names and reveal

- A name that usually holds secrets (`.env`, `*.pem`, `id_rsa*`, `credentials*`, `*.tfstate` and
  others), or anything under `.ssh`, `.gnupg`, `.aws`, `.kube`, `.docker`, `.config/gh` or
  `.config/gcloud`, is sensitive; a link to such a file is sensitive too
  (`server/files_sensitive.go:9-48`, `server/files.go:509-513`).
- A sensitive file is listed with a mark, and its contents are not read until the client asks
  again with `reveal` (`server/files.go:823-833`). A save, a stage or a discard of it needs
  `reveal` too (`server/files_write.go:181-183`, `server/files_git_apply.go:137-139`).
- This is a confirmation, not a boundary; the boundary is the deny list above
  (`server/files_sensitive.go:10-11`).

### Previewing a file

- A text file up to 4 MiB is shown; up to 1 MiB it is also editable (`server/files.go:29-34`).
  Larger, binary or special files answer "not previewable" with the reason
  (`server/files.go:872-874`, `server/files.go:885-887`).
- A file not in UTF-8 is detected and decoded (UTF-16, Shift-JIS, EUC-JP), at most two at a time
  server-wide (`server/files.go:875-888`). At most 16 reads run at once server-wide; the next gets
  429 `busy` (`server/files.go:46-51`).

### Editing, creating, renaming, deleting

- A save replaces the whole text and needs the hash of the version the client read; if the file
  changed since, it answers 409 `changed` and writes nothing (`server/files_write.go:232-234`). The
  same save sent twice is not a conflict (`server/files_write.go:227-231`). Saves of one file are
  serialised, and at most two run at once server-wide (`server/files_write.go:28`,
  `server/files_write.go:127-133`).
- The text must be UTF-8 without NUL or a lone carriage return (`server/files_write.go:184-189`).
- Create makes an empty file or folder and the folders above it, never replacing one
  (`server/files_create.go:61-65`). Rename moves a file under the same root, never replacing
  anything (`server/files_rename.go:48-50`).
- Delete moves a file to Termote's trash; an empty folder is removed; a file on another file system
  is deleted for good only after the client asks again (`server/files_delete.go:123-126`). Restore
  puts it back without replacing anything (`server/files_delete.go:395-397`). Trash entries are
  removed after 7 days (`server/files_trash.go:20-21`).

### Places

- A Place is a host folder named with `--allow-path`. It is refused when it is the home folder or
  above it, at, inside or above a folder Termote never serves (its own dirs, `/tmp`, `/run`,
  `/var/run` and the mux socket folders among them), or a git directory (`server/cli_allow_path.go:46-63`, `server/cli_allow_path.go:150-188`).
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
  changed file over 1 MiB (`server/files_git_apply.go:18-20`, `server/files_git_apply.go:90-92`,
  `server/files_git_apply.go:423`).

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
- Termote's trash under its state dir (delete, discard, restore).
- On the device: open tabs, drafts and recent files (`docs/key-files.md`, `files-persist.ts`).

## Known limits

- A save has no compare-and-swap with the file system: an agent writing the file between the last
  check and the rename still loses its change (`server/files_write.go:159-161`).
- Junctions on Windows are not followed, only symbolic links
  (`website/src/content/docs/usage/files.mdx` "Files").
- The full rule list for each route lives in `docs/security-invariants/files-read.md` and
  `docs/security-invariants/files-write.md`; this spec states the user-visible rules only.

## Open questions

- Discard of a hunk: is the 1 MiB limit (`server/files_git_apply.go:423`) meant to apply to a hunk
  discard too, or only to a whole-file discard as the user doc says? (Lam Ngoc Khuong)
