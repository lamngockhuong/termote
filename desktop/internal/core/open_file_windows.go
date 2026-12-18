package core

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

// The Windows opener: Explorer from the Windows directory (never PATH, a
// shell or ShellExecute), the item's path as its argument; "/select," shows
// it selected in its folder. Explorer reads its command line itself and
// drops "/select," when the whole argument is quoted, as Go quotes one
// with a space, so the command line is written here: the switch, then the
// quoted path as an argument of its own (checked on Windows 11 for
// files/open-windows). The server refused a path holding a quote, a comma
// or any name Windows reads differently; the app refuses a quote again.
// Its exit status means nothing (1 even when it opened the item).

// errOpenQuote: a path the command line cannot carry.
var errOpenQuote = errors.New("a quote in the path")

func systemOpen(_ context.Context, item openItem, show, _ bool) error {
	if strings.ContainsRune(item.Abs, '"') {
		return errOpenQuote
	}
	if err := checkWindowsItem(item); err != nil {
		return err
	}
	dir, err := windows.GetWindowsDirectory()
	if err != nil {
		return err
	}
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	explorer := filepath.Join(dir, "explorer.exe")
	cmd := exec.Command(explorer)
	cmd.Dir = sys
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: explorerLine(explorer, item.Abs, show)}
	return startOpener(cmd, false)
}

// explorerLine is Explorer's command line for abs, which holds no quote.
func explorerLine(explorer, abs string, show bool) string {
	line := `"` + explorer + `" `
	if show {
		line += `/select, `
	}
	return line + `"` + abs + `"`
}

// checkWindowsItem reports errOpenChanged unless item's path is still the
// item the server checked: read on a handle of the path itself (never what
// a link there leads to; a reparse point there now is refused), the same
// volume serial and file index as the server's id, the same kind.
func checkWindowsItem(item openItem) error {
	name, err := windows.UTF16PtrFromString(item.Abs)
	if err != nil {
		return errOpenChanged
	}
	h, err := windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return errOpenChanged
	}
	defer windows.CloseHandle(h)
	var d windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &d); err != nil {
		return errOpenChanged
	}
	if !sameWindowsItem(item, &d) {
		return errOpenChanged
	}
	return nil
}

// sameWindowsItem reports whether d is item: no reparse point, its id as
// the server's fileID writes it (server/files_open_local_windows.go), its
// kind.
func sameWindowsItem(item openItem, d *windows.ByHandleFileInformation) bool {
	if d.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return false
	}
	index := uint64(d.FileIndexHigh)<<32 | uint64(d.FileIndexLow)
	id := strconv.FormatUint(uint64(d.VolumeSerialNumber), 10) + ":" + strconv.FormatUint(index, 10)
	kind := "file"
	if d.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
		kind = "dir"
	}
	return id == item.ID && kind == item.Kind
}

// openFolder opens dir, the app's own logs folder, with Explorer from the
// Windows directory; a path holding a quote is refused.
func openFolder(dir string) error {
	if strings.ContainsRune(dir, '"') {
		return errOpenQuote
	}
	win, err := windows.GetWindowsDirectory()
	if err != nil {
		return err
	}
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	explorer := filepath.Join(win, "explorer.exe")
	cmd := exec.Command(explorer)
	cmd.Dir = sys
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: explorerLine(explorer, dir, false)}
	return startOpener(cmd, false)
}
