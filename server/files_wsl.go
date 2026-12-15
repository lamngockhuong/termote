package main

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// wslTimeout bounds each wslpath call at startup and each explorer.exe run.
const wslTimeout = 10 * time.Second

var (
	errWSLUnavailable = &codedError{"unavailable", "Windows cannot be reached from here", http.StatusNotImplemented}
	errWSLSensitive   = &codedError{"sensitive", "sensitive file; reveal to open it", http.StatusForbidden}
	errWSLNotFile     = &codedError{"not_file", "not a file or folder", http.StatusBadRequest}
	errWSLBusy        = &codedError{"busy", "too many files at once; try again", http.StatusTooManyRequests}
	errWSLName        = &codedError{"windows_name", "Windows would read this path as another; not opened", http.StatusBadRequest}
	errWSLRuns        = &codedError{"runs_program", "Windows runs this file as a program; run to open it", http.StatusForbidden}
	errWSLReaches     = &codedError{"folder_reaches", "the folder holds or sits beside entries Windows may follow to another computer; not opened", http.StatusForbidden}
)

// wslWindows is how Windows names this WSL distribution's files, read once
// at startup; the zero value (not WSL, or a container under it) names none.
type wslWindows struct {
	// distro is the share of the distribution's root, without its trailing
	// backslash: `\\wsl.localhost\Ubuntu` (`\\wsl$\Ubuntu` on older WSL).
	distro string
	// mounts is where the Windows drives are mounted, with its trailing
	// slash ("/mnt/"): /mnt/c/x is C:\x, not the distribution's share.
	mounts string
	// explorer is explorer.exe as Linux reaches it, "" when Windows
	// programs cannot run here (interop off).
	explorer string
	// powershell is Windows PowerShell as Linux reaches it, which answers
	// for a drive path what Linux cannot see (windowsLinks); "" when missing.
	powershell string
}

// Test hooks: wslRun runs wslpath (and explorer.exe, without output);
// wslInteropFiles say whether Windows programs may run.
var (
	wslRun = func(ctx context.Context, name string, args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, name, args...)
		// Not under a share: a Windows program would start in its own dir
		cmd.Dir = "/"
		out, err := cmd.Output()
		return string(out), err
	}
	wslInteropFiles = []string{"/proc/sys/fs/binfmt_misc/WSLInterop", "/proc/sys/fs/binfmt_misc/WSLInterop-late"}
)

// detectWSLWindows reads how Windows names this distribution's files: only
// under WSL and outside a container (systemScope), never from the
// environment (WSL_DISTRO_NAME is not set for a systemd service).
func detectWSLWindows(scope string) wslWindows {
	if scope != scopeWSL {
		return wslWindows{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), wslTimeout)
	defer cancel()
	root, err := wslRun(ctx, "wslpath", "-w", "/")
	root = strings.TrimRight(strings.TrimSpace(root), `\`)
	if err != nil || !strings.HasPrefix(root, `\\`) || strings.ContainsAny(root, "\r\n") {
		log.Printf("wsl: no Windows path for this distribution")
		return wslWindows{}
	}
	out := wslWindows{distro: root}
	// C:\ is mounted at <mounts>c/, /mnt/ unless wsl.conf moved it
	if c, err := wslRun(ctx, "wslpath", "-u", `C:\`); err == nil {
		c = strings.TrimSpace(c)
		if m, ok := strings.CutSuffix(strings.TrimSuffix(c, "/"), "/c"); ok && strings.HasPrefix(m, "/") {
			out.mounts = strings.TrimSuffix(m, "/") + "/"
		}
	}
	if out.mounts != "" && wslInteropOn() {
		exe := out.mounts + "c/Windows/explorer.exe"
		if fi, err := os.Stat(exe); err == nil && fi.Mode().IsRegular() {
			out.explorer = exe
		}
		ps := out.mounts + "c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe"
		if fi, err := os.Stat(ps); err == nil && fi.Mode().IsRegular() {
			out.powershell = ps
		}
	}
	return out
}

// windowsLinksScript answers, for the drive path in $env:TERMOTE_OPEN_PATH,
// "link" when the item, a folder on the way to it or, for a folder, one of
// its entries is a symbolic link or a junction to Windows (an NT link to
// another computer's share that drvfs may show to Linux as a plain file),
// or an entry of one of its subfolders is a symbolic link (Explorer draws a
// subfolder's thumbnail from the pictures in it; a junction there, as pnpm
// and npm make in node_modules, only reaches a local volume), "none"
// otherwise. The item and the
// folders on the way are looked at before the folder is listed, and its
// entries before a subfolder is, so a link is never followed to list it.
// Other reparse points (OneDrive's placeholders) are not links. Written for
// Windows PowerShell 5.1, the one every Windows has (Split-Path's
// -LiteralPath with -Parent needs 6). A fixed
// script, no double quote in it, with the path as data: nothing of the path
// is read as PowerShell.
const windowsLinksScript = `$ErrorActionPreference = 'Stop'; ` +
	`$p = $env:TERMOTE_OPEN_PATH; ` +
	`function L($x) { $x.LinkType -eq 'SymbolicLink' -or $x.LinkType -eq 'Junction' }; ` +
	`$i = Get-Item -LiteralPath $p -Force; if (L $i) { 'link'; exit }; ` +
	`for ($d = [IO.Path]::GetDirectoryName($p); $d; $d = [IO.Path]::GetDirectoryName($d)) { if (L (Get-Item -LiteralPath $d -Force)) { 'link'; exit } }; ` +
	`if ($i.PSIsContainer) { $c = @(Get-ChildItem -LiteralPath $p -Force); ` +
	`foreach ($x in $c) { if (L $x) { 'link'; exit } }; ` +
	`foreach ($x in $c) { if ($x.PSIsContainer) { foreach ($y in Get-ChildItem -LiteralPath $x.FullName -Force) { if ($y.LinkType -eq 'SymbolicLink') { 'link'; exit } } } } }; ` +
	`'none'`

// wslRunPowershell runs Windows PowerShell with windowsLinksScript and the
// path in TERMOTE_OPEN_PATH, passed to Windows through WSLENV as is.
var wslRunPowershell = func(ctx context.Context, exe, winPath string) (string, error) {
	cmd := exec.CommandContext(ctx, exe, "-NoProfile", "-NonInteractive", "-Command", windowsLinksScript)
	cmd.Dir = "/"
	wslenv := "TERMOTE_OPEN_PATH"
	if v := os.Getenv("WSLENV"); v != "" {
		wslenv = v + ":" + wslenv
	}
	cmd.Env = append(os.Environ(), "TERMOTE_OPEN_PATH="+winPath, "WSLENV="+wslenv)
	out, err := cmd.Output()
	return string(out), err
}

// windowsLinks asks Windows whether the drive path winPath, a folder on the
// way to it or, for a folder, an entry in it or in a subfolder of it is a
// link (windowsLinksScript).
func (w wslWindows) windowsLinks(ctx context.Context, winPath string) (bool, error) {
	if w.powershell == "" {
		return false, errors.New("no powershell.exe to check the path's links")
	}
	out, err := wslRunPowershell(ctx, w.powershell, winPath)
	if err != nil {
		return false, err
	}
	switch strings.TrimSpace(out) {
	case "none":
		return false, nil
	case "link":
		return true, nil
	}
	return false, errors.New("powershell.exe answered neither link nor none")
}

// wslInteropOn: a binfmt entry for Windows programs is registered and on.
func wslInteropOn() bool {
	for _, p := range wslInteropFiles {
		if b, err := os.ReadFile(p); err == nil && strings.HasPrefix(string(b), "enabled") {
			return true
		}
	}
	return false
}

// windowsPath is how Windows names the absolute Linux path p: a drive path
// for one under the drives' mount (/mnt/c/x → C:\x), else one under the
// distribution's share. "" when this server names none.
func (w wslWindows) windowsPath(p string) string {
	if w.distro == "" || !strings.HasPrefix(p, "/") {
		return ""
	}
	if w.mounts != "" {
		if rest, ok := strings.CutPrefix(p, w.mounts); ok && len(rest) >= 1 {
			d := rest[0]
			if ((d >= 'a' && d <= 'z') || (d >= 'A' && d <= 'Z')) && (len(rest) == 1 || rest[1] == '/') {
				return strings.ToUpper(string(d)) + `:\` + strings.ReplaceAll(strings.TrimPrefix(rest[1:], "/"), "/", `\`)
			}
		}
	}
	if p == "/" {
		return w.distro + `\`
	}
	return w.distro + strings.ReplaceAll(p, "/", `\`)
}

type openWindowsRequest struct {
	Path   string `json:"path"`
	Reveal bool   `json:"reveal"`
	// Run: the user confirmed that Windows runs this file as a program
	Run bool `json:"run"`
	// Select: Explorer shows the folder holding the item, the item
	// selected, instead of opening it
	Select bool `json:"select"`
}

// handleOpenWindows serves POST files/open-windows?root=: Windows opens a
// file or folder under the root with its default program (a page in the
// browser, a folder in Explorer), or with select shows it in the folder
// holding it, on the machine the server runs on: never for another Termote
// over the machine bridge, whose user sits elsewhere. writeGuard has refused
// a cross-site or non-JSON POST already.
func (f *filesAPI) handleOpenWindows(w http.ResponseWriter, r *http.Request) {
	var in openWindowsRequest
	req, cancel, ok := f.startJSONWrite(w, r, "files open-windows", &in)
	if !ok {
		return
	}
	defer cancel()
	if f.wsl.explorer == "" || isBridge(r.Context()) {
		f.error(w, "files open-windows", errWSLUnavailable)
		return
	}
	select {
	case f.rawSlots <- struct{}{}:
		defer func() { <-f.rawSlots }()
	default:
		f.error(w, "files open-windows", errWSLBusy)
		return
	}
	rel, winPath, err := f.checkOpenWindows(req.root, in)
	if err != nil {
		f.error(w, "files open-windows", err)
		return
	}
	by, via := auditWho(r)
	kv := []any{"path", filepath.ToSlash(rel)}
	if in.Select {
		kv = append(kv, "select", true)
	}
	if in.Run {
		kv = append(kv, "run", true)
	}
	auditf("open-windows", append(kv, "by", by, "via", via)...)
	args := []string{winPath}
	if in.Select {
		// Two arguments: WSL quotes one holding a space whole, and Explorer
		// ignores a quoted "/select,<path>"; `/select, "C:\a b"` it reads.
		// windowsReadsAsIs refused a comma or a quote in the path.
		args = []string{"/select,", winPath}
	}
	ctx, stop := context.WithTimeout(context.Background(), wslTimeout)
	defer stop()
	// explorer.exe exits 1 when it handed the file on, as when it did not:
	// only a program that never ran is an error.
	if _, err := wslRun(ctx, f.wsl.explorer, args...); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			f.error(w, "files open-windows", err)
			return
		}
	}
	jsonOK(w, map[string]string{"path": filepath.ToSlash(rel)})
}

// checkOpenWindows checks rel under root as a download does, a folder
// allowed too: not denied, no symlink or junction on the way or at the end,
// a sensitive name only with reveal, a file Windows runs only with run
// (select shows a file without opening it), a path Windows reads as this
// one, and no folder Explorer shows reaching out (windowsShowReaches). It
// answers the Windows path to open.
func (f *filesAPI) checkOpenWindows(root filesRoot, in openWindowsRequest) (string, string, error) {
	rel, err := cleanRelPath(in.Path)
	if err != nil {
		return "", "", err
	}
	abs := filepath.ToSlash(filepath.Join(root.Root, rel))
	if !windowsReadsAsIs(abs) {
		return "", "", errWSLName
	}
	// On a Windows drive, Windows answers for the links in a subfolder
	// (windowsLinks): drvfs shows a junction there, as pnpm and npm make in
	// node_modules, as an absolute link the root never follows.
	thumbs := strings.HasPrefix(f.wsl.windowsPath(abs), `\\`)
	if f.createDenied(root, rel) {
		return "", "", errCreateNotAllowed
	}
	dir := true
	if rel != "." {
		fi, err := f.lstatOpen(root, rel, in.Reveal)
		if err != nil {
			return "", "", err
		}
		dir = fi.IsDir()
		if !in.Run && (fi.Mode().IsRegular() && !in.Select && windowsMayRun(rel) || dir && windowsFolderMayRun(rel)) {
			return "", "", errWSLRuns
		}
	}
	if !in.Run && len(shellFoldersOnWay(root.Root, rel)) > 0 {
		return "", "", errWSLRuns
	}
	if err := checkReaches(windowsShowReaches(root.Root, rel, dir, in.Select, thumbs)); err != nil {
		return "", "", err
	}
	winPath := f.wsl.windowsPath(abs)
	// Never a switch of explorer.exe, nor a line break in its command line
	if winPath == "" || strings.HasPrefix(winPath, "/") || strings.ContainsAny(winPath, "\x00\r\n\"") {
		return "", "", errWSLNotFile
	}
	// On a Windows drive, an NT link may show to Linux as a plain file:
	// Windows answers for it (the distribution's share shows Linux's view),
	// about the folder Explorer lists when it selects the item in it.
	shown := winPath
	if in.Select {
		shown = f.wsl.windowsPath(path.Dir(abs))
	}
	if !strings.HasPrefix(shown, `\\`) {
		ctx, cancel := context.WithTimeout(context.Background(), wslTimeout)
		defer cancel()
		if err := checkReaches(f.wsl.windowsLinks(ctx, shown)); err != nil {
			return "", "", err
		}
	}
	return rel, winPath, nil
}

// lstatOpen reads rel under root, not the root itself, as a download does:
// no symlink or junction on the way (walkParents) or at the end, only a
// file or a folder, a sensitive name only with reveal.
func (f *filesAPI) lstatOpen(root filesRoot, rel string, reveal bool) (fs.FileInfo, error) {
	rt, err := os.OpenRoot(root.Root)
	if err != nil {
		return nil, err
	}
	defer rt.Close()
	parent, err := f.walkParents(rt, root, filepath.Dir(rel), false)
	if err != nil {
		return nil, deleteError(err)
	}
	defer parent.Close()
	fi, err := parent.Lstat(filepath.Base(rel))
	if err != nil {
		return nil, deleteError(err)
	}
	if fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
		return nil, errCreateSymlink
	}
	if !fi.Mode().IsRegular() && !fi.IsDir() {
		return nil, errWSLNotFile
	}
	if sensitivePath(root.Root, rel) && !reveal {
		return nil, errWSLSensitive
	}
	return fi, nil
}

// wslTreeFields fills what the tree answer says about Windows: the root as
// Windows names it, and whether this client may open a file there. Nothing
// for another Termote over the machine bridge: the path names a file of
// this machine, not of the device its user holds.
func (f *filesAPI) wslTreeFields(res *treeResponse, root string, viewOnly, bridged bool) {
	if bridged {
		return
	}
	res.WindowsRoot = f.wsl.windowsPath(filepath.ToSlash(root))
	res.WindowsOpen = res.WindowsRoot != "" && f.wsl.explorer != "" && !viewOnly
}

// dropPaths is where Windows drives are mounted and the share Windows names
// this distribution by, for the snapshot's caps: the desktop app on Windows
// turns the path of a file dropped on it into this server's. Nothing to a
// view-only client, over the machine bridge (another computer's paths), or
// outside WSL. f may be nil.
func (f *filesAPI) dropPaths(r *http.Request) (mounts, share string) {
	if f == nil || isViewOnly(r) || isBridge(r.Context()) {
		return "", ""
	}
	return f.wsl.mounts, f.wsl.distro
}
