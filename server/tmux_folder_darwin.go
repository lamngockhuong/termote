package main

import (
	"os"
	"time"

	"golang.org/x/sys/unix"
)

const (
	// foregroundWait bounds the wait for a shell to take its terminal back
	// from a command that just ended, or for the next one to start: at most
	// 2 ms was measured.
	foregroundWait = 100 * time.Millisecond
	foregroundPoll = time.Millisecond
)

// foregroundFolders is the folder the foreground job of each terminal works
// in, by the pid of the program the terminal was started with. A tmux on
// macOS asks for the folder of the job's first process only, and tells none
// once that one has ended: for as long as the rest of a pipeline runs
// (`git log | less`), and for a moment after each command. Here any process
// of the job tells it. One whose processes work in several folders, or
// with one of another user (sudo), is left out, as is one that does not
// settle within foregroundWait, which all of pids share: the folder of
// another process (the terminal's first shell, under a nested one) would be
// a guess.
func foregroundFolders(pids []int) map[int]string {
	dirs := map[int]string{}
	end := time.Now().Add(foregroundWait)
	for {
		var again []int
		for _, pid := range pids {
			dir, settled := foregroundFolder(pid)
			if dir != "" {
				dirs[pid] = dir
			}
			if !settled {
				again = append(again, pid)
			}
		}
		if pids = again; len(pids) == 0 || !time.Now().Before(end) {
			return dirs
		}
		time.Sleep(foregroundPoll)
	}
}

// foregroundFolder reads it once. settled: asking again in a moment would
// tell nothing more.
func foregroundFolder(pid int) (dir string, settled bool) {
	if pid <= 0 {
		return "", true
	}
	first, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || first.Proc.P_stat == darwinSZomb {
		return "", true
	}
	if first.Eproc.Tpgid <= 0 {
		return "", false
	}
	job, err := unix.SysctlKinfoProcSlice("kern.proc.pgrp", int(first.Eproc.Tpgid))
	if err != nil {
		return "", false
	}
	unread, others := false, false
	for _, p := range job {
		if p.Proc.P_stat == darwinSZomb {
			continue
		}
		d := procCwd(int(p.Proc.P_pid))
		switch {
		case d == "":
			// On its way out, unless it is another user's.
			unread = true
			others = others || p.Eproc.Ucred.Uid != uint32(os.Geteuid())
		case dir != "" && d != dir:
			return "", true
		default:
			dir = d
		}
	}
	if unread {
		// It may work elsewhere than the ones read.
		return "", others
	}
	return dir, dir != ""
}
