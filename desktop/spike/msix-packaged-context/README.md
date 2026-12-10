# MSIX packaged-context spike

A one-off measurement for publishing the desktop app in the Microsoft Store (lamngockhuong/termote#1261): on a
real Windows machine, does a packaged full-trust app's child process (the Termote CLI, its installer, `wsl.exe`)
write its files and registry values into the package's private copy, and does the server it starts die with the
package? The answers decide whether the Store copy needs to start the CLI outside the package. Nothing here is
built or shipped by the release; the Store package itself is built in CI from the release's signed zips.

## Files

| File                      | What it is                                                                                   |
| ------------------------- | -------------------------------------------------------------------------------------------- |
| `msix-spike.ps1`          | Builds the test package, walks the checks, writes the results, cleans up                     |
| `AppxManifest.xml`        | The draft manifest; the script fills its `@...@` tokens                                      |
| `termote-spike-probe.ps1` | The probe the script runs inside the package (by the system's `powershell.exe`)              |
| `probe-src/`              | The same probe in Go, tried once from the package folder for its exe path and `EvalSymlinks` |

Build the Go probe and the kit on Linux or macOS (the `.exe` and the zip are never committed):

```sh
cd probe-src && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H windowsgui" -o ../termote-spike-probe.exe .
```

Then zip `msix-spike.ps1`, `termote-spike-probe.ps1`, `AppxManifest.xml`, `termote-spike-probe.exe` and this file.

## Before you start (on the Windows machine)

1. Extract the kit into one folder (for example `C:\spike`), then in PowerShell: `Unblock-File C:\spike\*`.
2. Install the Windows SDK (for `makeappx` and `signtool`): `winget install --id Microsoft.WindowsSDK.10.0.26100 -e`.
3. Check OpenSSH Client is there (`ssh-keygen`); Windows 11 has it under Settings > System > Optional features.
4. Leave Smart App Control as it is (once off, it cannot be turned back on without reinstalling Windows); the
   script records its state.
5. The script removes the Termote CLI (`termote uninstall --purge`) and moves the desktop app data aside when a
   round needs a clean start. It asks before each; the desktop data is only renamed (`*.spike-backup-*`) and
   Cleanup offers to put it back.

## Run it

In **Windows PowerShell** (not PowerShell 7, not as administrator), in the folder:

```powershell
powershell -ExecutionPolicy Bypass -File .\msix-spike.ps1 -Step Prepare   # downloads, verifies, packs, signs (one UAC prompt)
powershell -ExecutionPolicy Bypass -File .\msix-spike.ps1 -Step Run       # the checks, interactive
powershell -ExecutionPolicy Bypass -File .\msix-spike.ps1 -Step Run -From A1   # resume at a check
powershell -ExecutionPolicy Bypass -File .\msix-spike.ps1 -Step Cleanup
```

`Run` prints `>>> what to do`, waits for Enter, then takes a snapshot and asks a few questions. Check ids: R0, A1
to A6, A10, A11, B0, B1, B2, B5, B6, W1, B7, B8, C1, C2, N1.

Without a terminal (an agent running the script in the background), add `-AnswerDir <dir>`: each prompt is
written to `<dir>\pending.txt`, and the script goes on once the answer is written to `<dir>\answer.txt`.

The rounds:

- **A (clean profile):** the packaged app installs, starts, pairs, changes start options, restarts and updates a
  server it installed itself. Skipped if the CLI is kept.
- **B (server installed outside the package):** the same against a server the script installed and started, then
  a package update while the server updates (B7) and the package's removal (B8).
- **W1:** a WSL target (optional).
- **C1, C2:** the zip copy and the Store copy side by side, in both orders; the zip copy's own update and the
  setup while the Store copy runs.
- **N1:** notifications, tray, badge, links.

Results: `%USERPROFILE%\termote-msix-spike\results\summary.md` (the one to send back), `results.jsonl` and
`probe\` (details). They hold paths and the Windows user name, never a password (only the first 12 hex digits of
its sha256).

Cleanup removes the test package, the certificate from `LocalMachine\TrustedPeople` (UAC prompt) and from the
user's store together with its key, the probe's files and registry key, and the zip copy. No PFX is ever written:
the signing key is created non-exportable and deleted there.
