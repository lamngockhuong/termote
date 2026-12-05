package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// zellijPaneOrderLookup: macOS 27 hides the environment of Apple's own
// programs (/bin/zsh, /bin/bash) from every other process, so a pane whose
// shell is one of them is found by its spawn order instead
// (zellijMatchByOrder).
const zellijPaneOrderLookup = true

// procEnviron is pid's environment from kern.procargs2.
func procEnviron(pid int) ([]string, bool) {
	_, _, env, ok := procArgs2(pid)
	return env, ok
}

// zellijSocketOwner finds the process of this user holding a socket named
// path, through lsof (which names a socket by the path it was bound to: a
// session renamed since is not found).
func zellijSocketOwner(path string) (int, error) {
	if fi, err := os.Lstat(path); err != nil || fi.Mode()&os.ModeSocket == 0 {
		return 0, errZellijServerNotFound
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "lsof", "-w", "-n", "-U", "-a", "-u", strconv.Itoa(os.Getuid()), "-Fpn").Output()
	if err != nil && len(out) == 0 {
		return 0, errZellijServerNotFound
	}
	var servers []int
	for _, pid := range parseLsofUnixOwners(string(out), path) {
		if args := procArgs(pid); len(args) >= 2 && args[1] == "--server" {
			servers = append(servers, pid)
		}
	}
	if len(servers) != 1 {
		return 0, errZellijServerNotFound
	}
	return servers[0], nil
}

// darwin's NODEV (no controlling terminal) and SZOMB (a zombie).
const (
	darwinNoDev = -1
	darwinSZomb = 5
)

// zellijServerChildren reads server's children now, from one
// kern.proc.all, and their working directories from one lsof.
func zellijServerChildren(server int) ([]zellijChild, error) {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, err
	}
	var kids []zellijChild
	for i := range procs {
		p := &procs[i]
		if int(p.Eproc.Ppid) != server || p.Eproc.Pcred.P_ruid != uint32(os.Getuid()) {
			continue
		}
		pid := int(p.Proc.P_pid)
		kids = append(kids, zellijChild{
			pid:    pid,
			start:  p.Proc.P_starttime.Sec*1_000_000 + int64(p.Proc.P_starttime.Usec),
			leader: p.Proc.P_stat != darwinSZomb && p.Eproc.Tdev != darwinNoDev && int(p.Eproc.Pgid) == pid,
		})
	}
	if len(kids) == 0 {
		return nil, nil
	}
	pids := make([]string, len(kids))
	for i, k := range kids {
		pids[i] = strconv.Itoa(k.pid)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "lsof", "-w", "-a", "-d", "cwd", "-p", strings.Join(pids, ","), "-Fpn").Output()
	if err != nil && len(out) == 0 {
		return nil, errors.New("lsof: no working directories")
	}
	cwds := parseLsofCwds(string(out))
	for i := range kids {
		kids[i].cwd = cwds[kids[i].pid]
	}
	return kids, nil
}
