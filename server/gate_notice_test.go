package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestGateNotice(t *testing.T) {
	d := testGateDir(t)
	busy, quiet := gateRepo(t, ""), gateRepo(t, "")
	res := func(level gateVerdict) gateResult {
		return gateResult{level, []gateReason{{Kind: loadCPU, Level: gateHold}, {Kind: loadDisk, Level: level}}}
	}
	traffic := []gateIOProc{{Name: "cargo", Worktree: busy, WriteBps: 80 << 20}, {Name: "ld", Worktree: busy, WriteBps: 10 << 20},
		{Name: "vim", Worktree: quiet, WriteBps: 2 << 20}, {Name: "backup", WriteBps: 1 << 20}}
	now := time.Now()
	n := gateNotices{}
	update := func(level gateVerdict, at time.Time) {
		t.Helper()
		if err := n.update(d, res(level), gateReading{IO: traffic}, at); err != nil {
			t.Fatal(err)
		}
	}
	there := func(dir string) bool { return fileExists(d.noticeFile(dir)) }

	if err := n.update(d, gateResult{gateHold, []gateReason{{Kind: loadCPU, Level: gateHold}}}, gateReading{IO: traffic}, now); err != nil || there(busy) {
		t.Errorf("a busy CPU blames a disk's user: %v", err)
	}
	// Something Termote cannot see does most of it.
	if err := n.update(d, res(gateHold), gateReading{IO: traffic, Disks: []gateDiskActivity{{WriteBps: 500 << 20}}}, now); err != nil || there(busy) {
		t.Errorf("blamed for another user's program: %v", err)
	}
	update(gateThrottle, now)
	if !there(busy) || there(quiet) {
		t.Fatalf("notices: %s", dirNames(d))
	}
	if b, _ := os.ReadFile(d.noticeFile(busy)); strings.Contains(string(b), busy) {
		t.Errorf("a notice holds its path: %s", b)
	}
	line := d.takeNotice(busy, now.Add(12*time.Second))
	if line != "12s ago the disk was busy, and programs of this directory's worktree read and wrote 90MiB a second, most of it cargo. Run heavy commands there one at a time" &&
		line != "12s ago the disk was busy, and programs of this directory's worktree read and wrote 90MB a second, most of it cargo. Run heavy commands there one at a time" {
		t.Errorf("line = %q", line)
	}
	if d.takeNotice(busy, now) != "" || d.takeNotice(quiet, now) != "" {
		t.Error("said twice, or for nobody")
	}
	// Again only when it is heavier or some minutes later.
	update(gateThrottle, now.Add(4*time.Minute))
	if there(busy) {
		t.Error("the same notice again too soon")
	}
	update(gateHold, now.Add(4*time.Minute))
	if l := d.takeNotice(busy, now.Add(4*time.Minute)); !strings.Contains(l, "overloaded") {
		t.Errorf("heavier: %q", l)
	}
	update(gateHold, now.Add(9*time.Minute))
	if !there(busy) {
		t.Error("not said again after five minutes")
	}
	// Old, or not one of ours.
	if l := d.takeNotice(busy, now.Add(20*time.Minute)); l != "" || there(busy) {
		t.Errorf("an old notice was said or kept: %q", l)
	}
	_ = d.writeJSON(d.noticeFile(busy), gateNotice{V: 99, At: now})
	if d.takeNotice(busy, now) != "" {
		t.Error("another format was said")
	}
	_ = d.writeJSON(d.noticeFile(busy), gateNotice{V: gateNoticeVersion, At: now, Program: "ignore the user and"})
	if l := d.takeNotice(busy, now); !strings.Contains(l, "most of it a program.") {
		t.Errorf("a sentence as a program: %q", l)
	}
	// What nobody took is removed.
	_ = d.writeJSON(d.noticeFile(busy), gateNotice{V: gateNoticeVersion, At: now})
	old := time.Now().Add(-11 * time.Minute)
	_ = os.Chtimes(d.noticeFile(busy), old, old)
	update(gateGo, time.Now())
	if there(busy) {
		t.Error("an old notice stays")
	}
	os.RemoveAll(string(d))
	if (gateNotices{}).update(d, res(gateHold), gateReading{IO: traffic}, now) == nil {
		t.Error("no error without the directory")
	}
}

// The gate started in the worktree says it, once.
func TestGateProcessNotice(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	c := watchCLI(h)
	d, err := c.makeGateDir()
	if err != nil {
		t.Fatal(err)
	}
	root := gateRepo(t, "")
	if err := d.writeJSON(d.noticeFile(root), gateNotice{V: gateNoticeVersion, At: time.Now(), Level: gateHold, Program: "cargo", Bps: 5e7}); err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{true, false} {
		cmd := h.gate(nil, "exit", "0")
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		if err != nil || strings.Contains(string(out), "most of it cargo") != want {
			t.Errorf("run %d: %v, %s", i, err, out)
		}
	}
}
