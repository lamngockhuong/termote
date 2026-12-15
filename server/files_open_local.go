package main

import (
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

var (
	errOpenLocalUnavailable = &codedError{"unavailable", "only the desktop app on this machine opens a file with its app", http.StatusNotImplemented}
	errOpenLocalRuns        = &codedError{"runs_program", "the system runs this file as a program; run to open it", http.StatusForbidden}
)

// openLocalOS is the OS whose rules openMayRun applies to files/open-local;
// tests set another.
var openLocalOS = runtime.GOOS

type openLocalRequest struct {
	Path   string `json:"path"`
	Reveal bool   `json:"reveal"`
	// Run: the user confirmed that the system runs this file as a program
	Run bool `json:"run"`
	// Select: the file manager shows the folder holding the item, the item
	// selected, instead of opening it
	Select bool `json:"select"`
}

// openLocalResponse is what the desktop app opens: Abs, the item's absolute
// path on this machine, is checked by the app again (no link, the same ID)
// right before it hands it to the system's opener.
type openLocalResponse struct {
	// Path is the item under the root, "/"-separated
	Path string `json:"path"`
	Abs  string `json:"abs"`
	// Kind is "file" or "dir"
	Kind string `json:"kind"`
	// ID names the item itself, whatever its path: "<device>:<inode>" on
	// Unix, "<volume serial>:<file index>" on Windows, both decimal.
	ID string `json:"id"`
}

// localOpenFor: files/open-local answers this client, the desktop app on
// the machine the server runs on, signed in with write access: a request on
// the desktop socket, never from another Termote over the machine bridge,
// and only on a server that runs on the host (under WSL the app opens the
// file through files/open-windows; a container opens no desktop socket).
func (f *filesAPI) localOpenFor(r *http.Request, viewOnly bool) bool {
	return f.desktopOpen && !viewOnly && isDesktopSocket(r.Context()) && !isBridge(r.Context())
}

// handleOpenLocal serves POST files/open-local?root=: the desktop app opens
// a file or folder under the root with the system's app, or shows it in the
// file manager (select). The server only checks the path and answers where
// it is; it runs nothing: the app, in the user's graphical session, runs the
// system's opener. writeGuard has refused a cross-site or non-JSON POST
// already; startJSONWrite refuses a view-only client.
func (f *filesAPI) handleOpenLocal(w http.ResponseWriter, r *http.Request) {
	var in openLocalRequest
	req, cancel, ok := f.startJSONWrite(w, r, "files open-local", &in)
	if !ok {
		return
	}
	defer cancel()
	if !f.localOpenFor(r, false) {
		f.error(w, "files open-local", errOpenLocalUnavailable)
		return
	}
	select {
	case f.rawSlots <- struct{}{}:
		defer func() { <-f.rawSlots }()
	default:
		f.error(w, "files open-local", errWSLBusy)
		return
	}
	res, err := f.checkOpenLocal(req.root, in)
	if err != nil {
		f.error(w, "files open-local", err)
		return
	}
	by, via := auditWho(r)
	kv := []any{"path", res.Path}
	if in.Select {
		kv = append(kv, "select", true)
	}
	if in.Run {
		kv = append(kv, "run", true)
	}
	auditf("open-local", append(kv, "by", by, "via", via)...)
	jsonOK(w, res)
}

// checkOpenLocal checks rel under root as files/open-windows does: not
// denied, no symlink or junction on the way or at the end, only a file or a
// folder, a sensitive name only with reveal, a file the system may run only
// with run (openMayRun; select shows it without opening it). On Windows it
// also checks the names (the root and the part under it) and the folders
// Explorer shows as files/open-windows does, and the links on the way up
// to the drive (windowsLinksOnWay).
func (f *filesAPI) checkOpenLocal(root filesRoot, in openLocalRequest) (openLocalResponse, error) {
	var none openLocalResponse
	rel, err := cleanRelPath(in.Path)
	if err != nil {
		return none, err
	}
	abs := filepath.Join(root.Root, rel)
	// Never a switch of the opener, nor a line break in its command line
	if !filepath.IsAbs(abs) || strings.ContainsAny(abs, "\x00\r\n") {
		return none, errWSLNotFile
	}
	win := runtime.GOOS == "windows"
	if win && (!windowsRootReadsAsIs(root.Root) || rel != "." && !windowsReadsAsIs(filepath.ToSlash(rel))) {
		return none, errWSLName
	}
	if f.createDenied(root, rel) {
		return none, errCreateNotAllowed
	}
	var fi fs.FileInfo
	if rel != "." {
		fi, err = f.lstatOpen(root, rel, in.Reveal)
	} else if fi, err = os.Lstat(root.Root); err == nil && !fi.IsDir() {
		// The root is resolved (paneRoot): a link or a file here was
		// swapped in since
		err = errCreateSymlink
	}
	if err != nil {
		return none, err
	}
	if !in.Run && !in.Select && openMayRun(openLocalOS, filepath.Base(abs), fi.Mode()) {
		return none, errOpenLocalRuns
	}
	if win {
		if !in.Run && (len(shellFoldersOnWay(root.Root, rel)) > 0 || fi.IsDir() && windowsFolderMayRun(filepath.Base(abs))) {
			return none, errOpenLocalRuns
		}
		if err := checkReaches(windowsShowReaches(root.Root, rel, fi.IsDir(), in.Select, true)); err != nil {
			return none, err
		}
		if err := checkReaches(windowsLinksOnWay(abs)); err != nil {
			return none, err
		}
	}
	id, err := fileID(abs, fi)
	if err != nil {
		return none, err
	}
	kind := "file"
	if fi.IsDir() {
		kind = "dir"
	}
	return openLocalResponse{Path: filepath.ToSlash(rel), Abs: abs, Kind: kind, ID: id}, nil
}
