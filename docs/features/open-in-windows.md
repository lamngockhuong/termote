---
title: "Open in Windows"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Open in Windows

When the Termote server runs inside WSL on a Windows computer, the Files view can give a file's
path as Windows names it, and can ask Windows to open a file or folder with its default program, or
show it selected in Explorer. It is for the person who drives the pane from a browser on that same
Windows computer and wants the file in a Windows program, not in the terminal. Windows opens the
file on the computer the server runs on, so a user on a phone sees nothing happen there but a
toast. Browsing and editing the files themselves are in
[Files and Changes](files-and-changes.md).

## Where it is reached

| Entry point                                                        | Who                                      | Note                                                                                                                                                                                         |
| ------------------------------------------------------------------ | ---------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Copy Windows path** in a file's, folder's or tab's menu in Files | Any signed-in device, view-only included | Shown whenever the server names a Windows root; on a tab only for a tab of the current root (`pwa/src/components/file-actions-menu.tsx#groups`, `pwa/src/components/files-view.tsx#tabMenu`) |
| **Open in Windows** in the same menus                              | Full-access device                       | `pwa/src/components/file-actions-menu.tsx#groups`                                                                                                                                            |
| **Show in Explorer** beside it                                     | Full-access device                       | Sends the same request with `select` (`pwa/src/components/files-view.tsx#FileTree`)                                                                                                          |
| `POST /api/mux/panes/{id}/files/open-windows?root=`                | Same, through the API                    | `server/files.go#registerFilesRoutes`, `server/files_wsl.go#filesAPI.handleOpenWindows`                                                                                                      |
| Server start                                                       | Nobody                                   | Reads once how Windows names this distribution (`server/files_wsl.go#detectWSLWindows`)                                                                                                      |

## Behaviour

### Server detection at start

- Only when the server runs under WSL and not in a container, it asks `wslpath -w /` for the
  distribution's share (such as `\\wsl.localhost\Ubuntu`) and `wslpath -u C:\` for where the Windows
  drives are mounted (`server/files_wsl.go#detectWSLWindows`). It never reads `WSL_DISTRO_NAME`
  (`server/files_wsl.go#detectWSLWindows`).
- When WSL interop is on (the `WSLInterop` or `WSLInterop-late` entry reads `enabled`), it looks for
  `explorer.exe` and Windows PowerShell under the drives' mount
  (`server/files_wsl.go#detectWSLWindows`, `#wslInteropOn`). Without `explorer.exe`, opening is off;
  copying the path still works.
- Each `wslpath` call and each `explorer.exe` run is limited to 10 seconds
  (`server/files_wsl.go#wslTimeout`).

### How the Windows path is built

- A path under the drives' mount becomes a drive path: `/mnt/c/x/y` is `C:\x\y`
  (`server/files_wsl.go#wslWindows.windowsPath`).
- Any other path is placed under the distribution's share, `/` becoming `\`
  (`server/files_wsl.go#wslWindows.windowsPath`).
- The folder list answer carries the root as Windows names it and whether opening works for this
  client (`server/files_wsl.go#filesAPI.wslTreeFields`). **Copy Windows path** joins that root with
  the entry's path in the browser (`pwa/src/components/file-actions-menu.tsx#groups`).

### When the menus offer opening

- **Open in Windows** and **Show in Explorer** appear on a file or folder row only when the server
  said opening works, the row is not reached through a link, and the file is not a sensitive one
  (`pwa/src/components/files-view.tsx#rowItems`).
- On a file tab they appear only for a tab of the current root, not through a link, and a sensitive
  file only once its contents were shown (`pwa/src/components/files-view.tsx#tabMenu`).

### What the server checks before Windows opens anything

The request carries `path`, `reveal`, `run` and `select` (`server/files_wsl.go#openWindowsRequest`).
In order:

0. It must be a POST with `root`, same-site, from a full client (else `view_only`), with a JSON body
   (`server/files_wsl.go#filesAPI.handleOpenWindows`,
   `server/files_delete.go#filesAPI.startJSONWriteMax`).
1. Refused with `unavailable` when `explorer.exe` was not found, or when the request came from
   another Termote over the machine bridge (`server/files_wsl.go#filesAPI.handleOpenWindows`).
2. One of the four server-wide raw-read slots, shared with image reads and other raw reads, else
   `busy`, without waiting (`server/files_wsl.go#filesAPI.handleOpenWindows`,
   `server/files_raw.go#rawMaxRunning`).
3. The path must name the same file to Windows: no `\ : * ? " < > | ,`, no control character, no
   character from U+F000 to U+F0FF (which WSL maps back to those characters), and no name ending in
   a dot or a space (`server/files_wsl.go#filesAPI.checkOpenWindows`,
   `server/files_windows_checks.go#windowsReadsAsIs`), else `windows_name`.
4. A path Files never serves or never writes is refused with `not_allowed`
   (`server/files_wsl.go#filesAPI.checkOpenWindows`).
5. A link on the way or at the end is `symlink`; anything but a regular file or folder is
   `not_file`; a sensitive name without `reveal` is `sensitive`
   (`server/files_wsl.go#filesAPI.lstatOpen`).
6. A file Windows may run as a program, without `run`, is `runs_program`. Only extensions Windows is
   known to open just to show them (text and code, PDF, pictures) pass without asking; a name with
   no extension passes too, since Windows asks which program
   (`server/files_wsl.go#filesAPI.checkOpenWindows`,
   `server/files_windows_checks.go#windowsMayRun`). `select` shows a file without opening it, so it
   skips this check for files, but a folder named like a shell object, or a path through one, still
   asks (`server/files_wsl.go#filesAPI.checkOpenWindows`).
7. A folder that holds or sits beside entries Explorer may follow to another computer while it shows
   the folder (shortcuts, `desktop.ini`, links out of the root) is refused with `folder_reaches`,
   run or not (`server/files_wsl.go#filesAPI.checkOpenWindows`).
8. A Windows path that is empty or holds NUL, a line break or `"` is `not_file`
   (`server/files_wsl.go#filesAPI.checkOpenWindows`).
9. On a Windows drive, Windows PowerShell is asked with a fixed script whether the item, a folder on
   the way, or an entry of the folder is a link or junction; a link, a failure or no PowerShell
   refuses it with `folder_reaches` (`server/files_wsl.go#filesAPI.checkOpenWindows`,
   `#windowsLinksScript`, `#wslRunPowershell`, `#wslWindows.windowsLinks`).

When all pass, one `audit: open-windows` line is written with the path, `select` and `run`
(`server/files_wsl.go#filesAPI.handleOpenWindows`), and `explorer.exe` runs with the path as its
only argument, or with `/select,` and the path for **Show in Explorer**
(`server/files_wsl.go#filesAPI.handleOpenWindows`). Its exit status is ignored, because it exits 1
even when it handed the file on (`server/files_wsl.go#filesAPI.handleOpenWindows`).

### Asking before a file runs as a program

- On `runs_program` the browser asks **Run this file as a program?** with **Run** and **Cancel**,
  Cancel focused, and sends the same request once more with `run` on Run
  (`pwa/src/utils/open-in-windows.ts#openFileInWindows`,
  `pwa/src/components/files-view.tsx#PaneFiles`). Cancel sends nothing.
- Every other refusal shows a toast naming the reason by its code
  (`pwa/src/utils/open-in-windows.ts#openInWindowsError`); a success shows a toast that the file was
  opened or shown (`pwa/src/utils/open-in-windows.ts#openFileInWindows`).

### When the pane's root moved

A request whose `root` is no longer the pane's root gets 409 with the new root; the view moves to it
and says so (`server/files.go#filesAPI.startAt`,
`pwa/src/utils/open-in-windows.ts#openFileInWindows`).

## Permissions

| Role                                    | May                                                                  | May not                                                                                                                                                                                 |
| --------------------------------------- | -------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Full-access device or password sign-in  | Copy the Windows path; open or show a file or folder in Windows      | Open a sensitive file without showing it first                                                                                                                                          |
| View-only device                        | Copy the Windows path (`server/files_wsl.go#filesAPI.wslTreeFields`) | Open or show anything: the menu items are absent (`server/files_wsl.go#filesAPI.wslTreeFields`) and the route answers `view_only` (`server/files_delete.go#filesAPI.startJSONWriteMax`) |
| Another Termote over the machine bridge | Nothing                                                              | See the Windows root, or open anything (`server/files_wsl.go#filesAPI.handleOpenWindows`, `#filesAPI.wslTreeFields`)                                                                    |
| Server not under WSL, or in a container | Nothing                                                              | The route answers `unavailable`, after the view-only and root checks (`server/files_wsl.go#detectWSLWindows`, `#filesAPI.handleOpenWindows`)                                            |

## Validation and messages

| Code                                  | When                                  | Message key                                                             |
| ------------------------------------- | ------------------------------------- | ----------------------------------------------------------------------- |
| `unavailable`                         | No `explorer.exe`, or over the bridge | `files.openWindows.unavailable`                                         |
| `windows_name`                        | A character Windows reads differently | `files.openWindows.windowsName`                                         |
| `runs_program`                        | Windows may run the file              | Dialog `files.openWindows.askRun`, else `files.openWindows.runsProgram` |
| `folder_reaches`                      | Entries Explorer may follow elsewhere | `files.openWindows.folderReaches`                                       |
| `sensitive`, `not_allowed`, `symlink` | As above                              | `files.openWindows.sensitive`, `.notAllowed`, `.symlink`                |
| `busy`, `view_only`                   | No slot; view-only client             | `files.downloadError.busy`, `files.downloadError.viewOnly`              |
| `not_file`                            | Not a regular file or folder          | No own text: `files.openWindows.failed`                                 |
| HTTP 404                              | The file is gone                      | `files.downloadError.gone`                                              |

Mapping: `pwa/src/utils/open-in-windows.ts#openInWindowsError`.

## Data touched

No stored data. The server reads the file system under the pane's root or a Place and writes one
audit line per open. The same WSL detection also gives the desktop app on Windows the drives' mount
and share for files dropped on it (`server/files_wsl.go#filesAPI.dropPaths`); see [Desktop app](desktop-app.md).

## Known limits

- Termote cannot see what Windows does with the file once `explorer.exe` takes it: a toast says
  "opened" even when no program showed it (`server/files_wsl.go#filesAPI.handleOpenWindows`).
- The checks are of the folder as it is when opened; a file added to an open Explorer window later
  is not looked at (`docs/security-invariants/files-read.md`, entry "Opening a file in Windows").
- The desktop app's own open of a local file is a different route, refused under WSL in favour of
  this one (`server/files_open_local.go#filesAPI.localOpenFor`).
- `docs/security-invariants/files-read.md#security-invariants-files-reading-and-previews` says the
  PWA "offers no `select` yet". It is out of date: **Show in Explorer** on rows and tabs sends
  `select` (`pwa/src/components/files-view.tsx#tabMenu`, `#FileTree`,
  `pwa/src/utils/open-in-windows.ts#openFileInWindows`). That entry should be updated.

## Open questions

- `docs/security-invariants/files-read.md` (entry "Opening a file in Windows") seems to list "a name
  with no extension" among the types that are asked about, while the code opens such a file without
  asking (`server/files_windows_checks.go#windowsMayRun`). Which is intended? (Lam Ngoc Khuong)
