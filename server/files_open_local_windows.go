package main

import (
	"io/fs"
	"path/filepath"
	"strconv"
	"unsafe"

	"golang.org/x/sys/windows"
)

// openReparse opens p itself, never what it leads to, for its attributes.
func openReparse(p string) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return 0, err
	}
	return windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
}

// fileID names the item at abs by its volume's serial number and its file
// index, read from the item itself (never what it leads to): the desktop
// app compares them with its own right before it opens the path. A reparse
// point there now (a link swapped in since the Lstat) is refused.
func fileID(abs string, _ fs.FileInfo) (string, error) {
	h, err := openReparse(abs)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	var d windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &d); err != nil {
		return "", err
	}
	if d.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return "", errCreateSymlink
	}
	index := uint64(d.FileIndexHigh)<<32 | uint64(d.FileIndexLow)
	return strconv.FormatUint(uint64(d.VolumeSerialNumber), 10) + ":" + strconv.FormatUint(index, 10), nil
}

// isLinkTag: attributes and a reparse tag of a symbolic link or a junction,
// which Windows follows, maybe to another computer's share. Other reparse
// points (OneDrive's placeholders, app exec links, dedup) are not links.
func isLinkTag(attrs, tag uint32) bool {
	return attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 &&
		(tag == windows.IO_REPARSE_TAG_SYMLINK || tag == windows.IO_REPARSE_TAG_MOUNT_POINT)
}

// windowsLinksOnWay reports whether abs or a folder on the way up to its
// drive or share is a symbolic link or a junction, read from its reparse
// tag: Explorer shows the path it opens through them, and its navigation
// pane each folder on the way. Folders above the pane root are the user's,
// but a link there was not resolved by the server (the root is), so it is
// refused as files/open-windows refuses one (windowsLinksScript).
func windowsLinksOnWay(abs string) (bool, error) {
	vol := filepath.VolumeName(abs)
	for p := abs; len(p) > len(vol)+1; p = filepath.Dir(p) {
		link, err := isWindowsLink(p)
		if link || err != nil {
			return link, err
		}
	}
	return false, nil
}

// isWindowsLink reports whether p itself is a symbolic link or a junction.
func isWindowsLink(p string) (bool, error) {
	h, err := openReparse(p)
	if err != nil {
		return false, err
	}
	defer windows.CloseHandle(h)
	var info fileAttributeTagInfo
	if err := windows.GetFileInformationByHandleEx(h, windows.FileAttributeTagInfo,
		(*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		return false, err
	}
	return isLinkTag(info.FileAttributes, info.ReparseTag), nil
}
