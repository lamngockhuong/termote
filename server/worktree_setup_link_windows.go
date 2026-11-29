//go:build windows

package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// makeSetupLink makes rel in the worktree a link to target (absolute, in
// the main checkout): a junction for a folder, which needs no privilege; a
// symlink for a file, which Windows refuses without Developer Mode or
// admin rights, reported then rather than copied instead. "" when made,
// "exists" when something is there, or why it was refused.
func makeSetupLink(dst *os.Root, wt, rel, target string, dir bool) string {
	if !dir {
		err := dst.Symlink(target, rel)
		switch {
		case err == nil:
			return ""
		case errors.Is(err, fs.ErrExist):
			return "exists"
		case errors.Is(err, windows.ERROR_PRIVILEGE_NOT_HELD), errors.Is(err, fs.ErrPermission):
			return "symlink_not_permitted: Windows allows a file symlink only with Developer Mode or as an administrator"
		}
		return "the symlink cannot be made"
	}
	if err := dst.Mkdir(rel, 0o700); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return "exists"
		}
		return "the junction cannot be made"
	}
	// The folder just made, through the root: still a plain folder.
	if fi, err := dst.Lstat(rel); err != nil || !fi.IsDir() || fi.Mode()&fs.ModeSymlink != 0 {
		return "the junction cannot be made"
	}
	link := filepath.Join(wt, rel)
	// setJunction opens the folder by its path: every folder above it must
	// still be the worktree's own, none of them a link made meanwhile.
	realWT, err1 := filepath.EvalSymlinks(wt)
	realParent, err2 := filepath.EvalSymlinks(filepath.Dir(link))
	if err1 != nil || err2 != nil || !sameDirPath(realParent, filepath.Join(realWT, filepath.Dir(rel))) {
		dst.Remove(rel)
		return "the junction cannot be made"
	}
	if err := setJunction(link, target); err != nil {
		dst.Remove(rel)
		return "the junction cannot be made"
	}
	if !isJunction(link) {
		return "the junction cannot be made"
	}
	return ""
}

// setJunction turns the empty folder link into a junction to target, an
// absolute drive path (FSCTL_SET_REPARSE_POINT with a mount point buffer).
func setJunction(link, target string) error {
	if _, ok := winDrivePath(target); !ok {
		return errors.New("not a drive path")
	}
	sub, err := windows.UTF16FromString(`\??\` + target)
	if err != nil {
		return err
	}
	print, err := windows.UTF16FromString(target)
	if err != nil {
		return err
	}
	// Lengths in bytes, without the NUL each name ends with.
	subLen, printLen := (len(sub)-1)*2, (len(print)-1)*2
	pathBuf := append(sub, print...)
	const header = 8 // the four offsets and lengths
	dataLen := header + len(pathBuf)*2
	buf := make([]byte, 8+dataLen)
	le := func(off int, v uint32, size int) {
		for i := range size {
			buf[off+i] = byte(v >> (8 * i))
		}
	}
	le(0, windows.IO_REPARSE_TAG_MOUNT_POINT, 4)
	le(4, uint32(dataLen), 2)
	le(8, 0, 2)                 // SubstituteNameOffset
	le(10, uint32(subLen), 2)   // SubstituteNameLength
	le(12, uint32(subLen+2), 2) // PrintNameOffset
	le(14, uint32(printLen), 2) // PrintNameLength
	for i, c := range pathBuf {
		le(16+2*i, uint32(c), 2)
	}
	name, err := windows.UTF16PtrFromString(link)
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	var n uint32
	return windows.DeviceIoControl(h, windows.FSCTL_SET_REPARSE_POINT, (*byte)(unsafe.Pointer(&buf[0])), uint32(len(buf)), nil, 0, &n, nil)
}
