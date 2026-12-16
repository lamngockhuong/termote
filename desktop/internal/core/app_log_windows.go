package core

import (
	"io"
	"io/fs"
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

// Every handle of the log is opened with FILE_SHARE_DELETE (Go's os.OpenFile
// leaves it out), so the rotator's rename succeeds while another copy, or
// the page's read, has the file open. The files take the ACL of the folder,
// the user's own %LOCALAPPDATA%.

const shareAll = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE

func openShared(name string, access, disposition uint32) (*os.File, error) {
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: err}
	}
	h, err := windows.CreateFile(p, access, shareAll, nil, disposition, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: err}
	}
	return os.NewFile(uintptr(h), name), nil
}

// openAppend opens name for appending (FILE_APPEND_DATA without
// FILE_WRITE_DATA: every write goes to the end), made when missing.
func openAppend(name string) (*os.File, error) {
	return openShared(name, windows.FILE_APPEND_DATA|windows.FILE_READ_ATTRIBUTES|windows.SYNCHRONIZE, windows.OPEN_ALWAYS)
}

// openRead opens name for reading (its size too).
func openRead(name string) (*os.File, error) {
	return openShared(name, windows.GENERIC_READ, windows.OPEN_EXISTING)
}

// readShared reads name.
func readShared(name string) ([]byte, error) {
	f, err := openRead(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

// truncateShared empties name; an appending handle writes at its new end.
func truncateShared(name string) error {
	f, err := openShared(name, windows.GENERIC_WRITE, windows.OPEN_EXISTING)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Truncate(0)
}

// realFolder is dir as the file system holds it: a Store copy's
// %LOCALAPPDATA% is redirected into its package's LocalCache, which Explorer,
// running outside the package, does not see under the name the app uses.
// dir itself when it cannot be read.
func realFolder(dir string) string {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return dir
	}
	h, err := windows.CreateFile(p, windows.FILE_READ_ATTRIBUTES, shareAll, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return dir
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0) // VOLUME_NAME_DOS, FILE_NAME_NORMALIZED
	if err != nil || n == 0 || int(n) > len(buf) {
		return dir
	}
	real := windows.UTF16ToString(buf[:n])
	// \\?\C:\... and \\?\UNC\server\share\...
	if rest, ok := strings.CutPrefix(real, `\\?\UNC\`); ok {
		return `\\` + rest
	}
	return strings.TrimPrefix(real, `\\?\`)
}
