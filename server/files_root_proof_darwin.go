package main

import (
	"os"
	"syscall"
	"time"
)

// fileIdentOf is fi's identity, owner and change time.
func fileIdentOf(fi os.FileInfo) (fileIdent, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return fileIdent{}, false
	}
	return fileIdent{dev: uint64(st.Dev), ino: uint64(st.Ino), uid: st.Uid, gid: st.Gid,
		ctime: time.Unix(st.Ctimespec.Unix())}, true
}
