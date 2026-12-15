//go:build darwin || linux

package core

import (
	"strconv"

	"golang.org/x/sys/unix"
)

// openChecked opens item's path itself with flags, never what a link there
// leads to (O_NOFOLLOW: a link is refused), and only when it is still the
// item the server checked: the same device and inode as the server's id,
// the same kind. The caller closes the descriptor. O_NONBLOCK: a FIFO
// swapped in does not hang the open (its kind then refuses it).
func openChecked(item openItem, flags int) (int, error) {
	fd, err := unix.Open(item.Abs, flags|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	if err != nil {
		return -1, errOpenChanged
	}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil || !sameItem(item, &st) {
		unix.Close(fd)
		return -1, errOpenChanged
	}
	return fd, nil
}

// sameItem reports whether st is item: its id as the server's fileID writes
// it (server/files_open_local_unix.go) and its kind.
func sameItem(item openItem, st *unix.Stat_t) bool {
	id := strconv.FormatUint(uint64(st.Dev), 10) + ":" + strconv.FormatUint(st.Ino, 10)
	switch st.Mode & unix.S_IFMT {
	case unix.S_IFREG:
		return id == item.ID && item.Kind == "file"
	case unix.S_IFDIR:
		return id == item.ID && item.Kind == "dir"
	}
	return false
}
