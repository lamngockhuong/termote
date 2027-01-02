package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// leaderEndedJob is a shell command that works in dir and runs job there, a
// pipeline whose first process ends at once.
func leaderEndedJob(dir, job string) string {
	return fmt.Sprintf("cd '%s'; /usr/bin/true | %s; :", dir, job)
}

// jobShell is the argv of a shell with job control running command.
func jobShell(command string) []string {
	return []string{"/bin/bash", "--norc", "--noprofile", "-i", "-c", command}
}

// startJob runs argv in a terminal of its own and returns its pid once job
// processes of its foreground job are left and the job's first has ended.
func startJob(t *testing.T, argv []string, job int) int {
	t.Helper()
	s, err := startTerminal(argv, Size{Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	pid := s.(*ptyStream).cmd.Process.Pid
	waitUntil(t, "a job whose first process ended", func() bool { return leaderEnded(pid, job) })
	return pid
}

func leaderEnded(pid, job int) bool {
	first, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || first.Eproc.Tpgid <= 0 || procCwd(int(first.Eproc.Tpgid)) != "" {
		return false
	}
	n := 0
	procs, _ := unix.SysctlKinfoProcSlice("kern.proc.pgrp", int(first.Eproc.Tpgid))
	for _, p := range procs {
		if procExeBase(int(p.Proc.P_pid)) == "sleep" {
			n++
		}
	}
	return n == job
}

func rootInJob(pid int) bool {
	first, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return false
	}
	procs, _ := unix.SysctlKinfoProcSlice("kern.proc.pgrp", int(first.Eproc.Tpgid))
	return slices.ContainsFunc(procs, func(p unix.KinfoProc) bool { return p.Eproc.Ucred.Uid == 0 })
}

// The folder is the foreground job's own: not the one of the terminal's
// first shell, and none when the job's processes do not agree or the folder
// of one cannot be read.
func TestForegroundFolders(t *testing.T) {
	outer, inner := tempDirReal(t), tempDirReal(t)
	nested := startJob(t, jobShell(fmt.Sprintf("cd '%s'; /bin/bash --norc --noprofile -i -c \"%s\"; :", outer, leaderEndedJob(inner, "sleep 60"))), 1)
	apart := startJob(t, jobShell(leaderEndedJob(inner, "(cd /; exec sleep 60) | sleep 60")), 2)
	// top is setuid root: its folder cannot be read.
	mixed := startJob(t, jobShell(leaderEndedJob(inner, "/usr/bin/top -l 0 -s 5 | sleep 60")), 1)
	waitUntil(t, "a process of another user in the job", func() bool { return rootInJob(mixed) })
	ended := exec.Command("/usr/bin/true")
	if err := ended.Run(); err != nil {
		t.Fatal(err)
	}
	if got := procCwd(nested); got != outer {
		t.Fatalf("the first shell works in %q, want %q", got, outer)
	}
	got := foregroundFolders([]int{nested, apart, mixed, ended.Process.Pid, 0})
	if len(got) != 1 || got[nested] != inner {
		t.Errorf("folders = %v, want only %d in %q", got, nested, inner)
	}
}

// Every reader of a pane's folder gets the one of its foreground job when
// tmux tells none.
func TestTmuxFolderOfJobWithoutLeader(t *testing.T) {
	resetTmuxProcs(t)
	dir := tempDirReal(t)
	pid := startJob(t, jobShell(leaderEndedJob(dir, "sleep 60")), 1)
	useFakeTmux(t, "")
	log := filepath.Join(t.TempDir(), "split")
	script := fmt.Sprintf(`#!/bin/sh
case "$*" in
*list-panes*) echo '$0:0:0:0:%[1]d:4:bash0:' ;;
*split-window*) printf '%%s\n' "$*" >'%[2]s'; echo %%8 ;;
*window_zoomed_flag*) echo '$0:0:%%7:1:0:1:%[3]s' ;;
*session_name*) echo '$0:0:%%7:77:%[1]d:%[3]s:' ;;
*display-message*) echo '%%7:%[1]d' ;;
esac
`, pid, log, tmuxSession)
	if err := os.WriteFile(tmuxBin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if got := tmuxPaneProcesses(ctx)[tmuxWindowKey{"$0", "0"}]; len(got) != 1 || got[0].proc.Cwd != dir {
		t.Errorf("snapshot: %+v, want %q", got, dir)
	}
	if got, err := (tmuxMux{}).paneFolders(ctx); err != nil || !slices.Equal(got, []string{dir}) {
		t.Errorf("paneFolders = %q, %v", got, err)
	}
	if got, _, err := (tmuxMux{}).PaneDir(ctx, "%7"); err != nil || got != dir {
		t.Errorf("PaneDir = %q, %v", got, err)
	}
	if _, err := (tmuxMux{}).SplitPane(ctx, "%7", SplitRight, ""); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(log); !strings.Contains(string(b), " -c "+dir+" ") {
		t.Errorf("split ran %q, want it in %q", b, dir)
	}
}

// The same on a real tmux, which tells no folder for such a pane, and none
// of a dead pane's.
func TestTmuxRealFolderOfJobWithoutLeader(t *testing.T) {
	useRealTmux(t, "termote-job")
	resetTmuxProcs(t)
	ctx := context.Background()
	dir := tempDirReal(t)
	tmuxNewSession(t, "keep", "/")
	out, err := tmuxCmd(ctx, "new-session", "-d", "-s", "job", "-c", "/", "-P", "-F", "#{session_id}:#{pane_id}:#{pane_pid}",
		"exec /bin/bash --norc --noprofile -i -c \""+leaderEndedJob(dir, "sleep 60")+"\"").Output()
	f := strings.Split(strings.TrimSpace(string(out)), ":")
	if err != nil || len(f) != 3 {
		t.Fatalf("new-session = %q, %v", out, err)
	}
	var pid int
	fmt.Sscan(f[2], &pid)
	waitUntil(t, "a job whose first process ended", func() bool { return leaderEnded(pid, 1) })
	told := func(id string) string {
		out, err := tmuxCmd(ctx, "display-message", "-p", "-t", id, "#{pane_current_path}").Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}
	if got := told(f[1]); got != "" {
		t.Fatalf("tmux tells %q for the pane: the case is not the one tested", got)
	}
	snap, err := peekSnapshot(ctx, tmuxMux{})
	if i := groupIndex(snap.Groups, f[0]); err != nil || i < 0 || groupFolder(snap.Groups[i]) != dir {
		t.Errorf("snapshot %+v, %v, want %q", snap.Groups, err, dir)
	}
	if got, _, err := (tmuxMux{}).PaneDir(ctx, f[1]); err != nil || got != dir {
		t.Errorf("PaneDir = %q, %v", got, err)
	}
	split, err := tmuxMux{}.SplitPane(ctx, f[1], SplitRight, "")
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the split pane in the job's folder", func() bool { return told(split) == dir })
	if err := tmuxCmd(ctx, "set-option", "-g", "remain-on-exit", "on").Run(); err != nil {
		t.Fatal(err)
	}
	if err := tmuxCmd(ctx, "respawn-pane", "-k", "-t", split, "exec /usr/bin/true").Run(); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the folders of two live panes and a dead one", func() bool {
		got, err := tmuxMux{}.paneFolders(ctx)
		slices.Sort(got)
		return err == nil && slices.Equal(got, []string{"", "/", dir})
	})
}
