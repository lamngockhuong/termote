//go:build linux

package core

import (
	"context"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/godbus/dbus/v5"
	"golang.org/x/sys/unix"
)

// The Linux opener: the desktop portal's OpenURI, given a descriptor the
// app opened on the item itself (O_NOFOLLOW, checked against the server's
// id), so no path is read again between the check and the open. Without a
// portal: gio open, then xdg-open, by the path checked just before, and
// the file manager's ShowItems to show an item. A file the user did not
// confirm to run is read first: a program, a script or a launcher by its
// content (contentRuns) is asked about whatever its name.

const (
	portalOpenURI     = "org.freedesktop.portal.OpenURI"
	fileManagerDest   = "org.freedesktop.FileManager1"
	fileManagerPath   = dbus.ObjectPath("/org/freedesktop/FileManager1")
	fileManagerShowIt = fileManagerDest + ".ShowItems"
)

// errNoBus: no session bus to reach.
var errNoBus = errors.New("no session bus")

// linuxOpener's parts, which tests replace.
var (
	openerBus = sessionBus
	// openerDirs is where the fallback openers are looked for: never PATH.
	openerDirs = []string{"/usr/bin", "/bin"}
)

func systemOpen(ctx context.Context, item openItem, show, run bool) error {
	fd, err := openChecked(item, unix.O_RDONLY)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	if item.Kind == "file" && !show && !run {
		head := make([]byte, contentSniffMax)
		n, err := unix.Pread(fd, head, 0)
		if err != nil {
			return err
		}
		if contentRuns(head[:n]) != "" {
			return &openRuns{Why: "content"}
		}
	}
	method := portalOpenURI + ".OpenFile"
	if show {
		// The folder holding the item, the item selected where the file
		// manager can
		method = portalOpenURI + ".OpenDirectory"
	}
	err = portalOpen(ctx, method, fd)
	if !portalMissing(err) {
		// Opened, or refused by the portal: never past its refusal
		return err
	}
	if show {
		if showItem(ctx, item.Abs) == nil {
			return nil
		}
		// A file manager without ShowItems opens the folder holding it
		return fallbackOpen(filepath.Dir(item.Abs))
	}
	// By its path now: still the item checked, as late as can be
	var st unix.Stat_t
	if unix.Lstat(item.Abs, &st) != nil || !sameItem(item, &st) {
		return errOpenChanged
	}
	return fallbackOpen(item.Abs)
}

// portalMissing reports an error of a session without the portal or its
// method (OpenDirectory came with version 3): no bus, no service, no such
// object, interface or method.
func portalMissing(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, errNoBus) {
		return true
	}
	var de dbus.Error
	if !errors.As(err, &de) {
		// A timeout, a broken connection: it may have opened
		return false
	}
	switch de.Name {
	case "org.freedesktop.DBus.Error.ServiceUnknown", "org.freedesktop.DBus.Error.NameHasNoOwner",
		"org.freedesktop.DBus.Error.UnknownMethod", "org.freedesktop.DBus.Error.UnknownObject",
		"org.freedesktop.DBus.Error.UnknownInterface":
		return true
	}
	return false
}

// portalOpen asks the desktop portal to open fd with method (OpenFile or
// OpenDirectory); an error when there is no portal or it refused.
func portalOpen(ctx context.Context, method string, fd int) error {
	conn, err := openerBus()
	if err != nil {
		return errors.Join(errNoBus, err)
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, busCallTimeout)
	defer cancel()
	var handle dbus.ObjectPath
	return conn.Object(portalDest, portalPath).CallWithContext(ctx, method, 0,
		"", dbus.UnixFD(fd), map[string]dbus.Variant{}).Store(&handle)
}

// showItem asks the file manager to show abs selected in its folder.
func showItem(ctx context.Context, abs string) error {
	conn, err := openerBus()
	if err != nil {
		return err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, busCallTimeout)
	defer cancel()
	uri := (&url.URL{Scheme: "file", Path: abs}).String()
	return conn.Object(fileManagerDest, fileManagerPath).CallWithContext(ctx, fileManagerShowIt, 0,
		[]string{uri}, "").Err
}

// fallbackOpen opens abs with gio, else xdg-open, from openerDirs only:
// argv, never a shell; abs starts with "/", so it is never an option.
func fallbackOpen(abs string) error {
	for _, tool := range [][]string{{"gio", "open"}, {"xdg-open"}} {
		for _, dir := range openerDirs {
			bin := filepath.Join(dir, tool[0])
			if fi, err := os.Stat(bin); err != nil || !fi.Mode().IsRegular() {
				continue
			}
			cmd := exec.Command(bin, append(tool[1:], abs)...)
			cmd.Dir = "/"
			return startOpener(cmd, true)
		}
	}
	return errors.Join(errOpenUnsupported, errors.New("no portal, gio or xdg-open"))
}

// openFolder opens dir, the app's own logs folder (an absolute path), with
// gio or xdg-open.
func openFolder(dir string) error { return fallbackOpen(dir) }
