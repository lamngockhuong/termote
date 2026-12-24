package main

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func testNotice(t *testing.T, d gateDir, worktree string) string {
	t.Helper()
	file, err := d.noticeFile(t.Context(), worktree)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

// A worktree on a disk that hangs gets no notice, and the others theirs.
func TestGateNoticeHangs(t *testing.T) {
	d := testGateDir(t)
	dead, fine := gateRepo(t, ""), gateRepo(t, "")
	what := "links of " + dead
	hang := func(n int) { machineLooks.mu.Lock(); defer machineLooks.mu.Unlock(); machineLooks.stuck[what] += n }
	hang(1)
	defer hang(-1)
	r := gateReading{Disks: []gateDiskActivity{{WriteBps: 90 << 20}}, IO: []gateIOProc{{Name: "a", Worktree: dead, WriteBps: 45 << 20}, {Name: "b", Worktree: fine, WriteBps: 45 << 20}}}
	err := gateNotices{}.update(t.Context(), d, gateResult{gateHold, []gateReason{{Kind: loadDisk, Level: gateHold}}}, r, time.Now())
	if !errors.Is(err, errGateSlow) || !fileExists(testNotice(t, d, fine)) || strings.Contains(err.Error(), dead) {
		t.Errorf("update = %v; %s", err, dirNames(d))
	}
	if d.takeNotice(t.Context(), dead, time.Now()) != "" {
		t.Error("a notice out of nothing")
	}
}

func TestGateNotice(t *testing.T) {
	d := testGateDir(t)
	busy, quiet := gateRepo(t, ""), gateRepo(t, "")
	res := func(level gateVerdict) gateResult {
		return gateResult{level, []gateReason{{Kind: loadCPU, Level: gateHold}, {Kind: loadDisk, Level: level}}}
	}
	traffic := []gateIOProc{{Name: "cargo", Worktree: busy, WriteBps: 80 << 20}, {Name: "ld", Worktree: busy, WriteBps: 10 << 20},
		{Name: "vim", Worktree: quiet, WriteBps: 2 << 20}, {Name: "backup", WriteBps: 1 << 20}}
	disks := []gateDiskActivity{{Name: "sda", WriteBps: 90 << 20}}
	now := time.Now()
	n := gateNotices{}
	update := func(level gateVerdict, at time.Time) {
		t.Helper()
		if err := n.update(t.Context(), d, res(level), gateReading{IO: traffic, Disks: disks}, at); err != nil {
			t.Fatal(err)
		}
	}
	there := func(dir string) bool { return fileExists(testNotice(t, d, dir)) }

	if err := n.update(t.Context(), d, gateResult{gateHold, []gateReason{{Kind: loadCPU, Level: gateHold}}}, gateReading{IO: traffic, Disks: disks}, now); err != nil || there(busy) {
		t.Errorf("a busy CPU blames a disk's user: %v", err)
	}
	// Something Termote cannot see does most of it.
	if err := n.update(t.Context(), d, res(gateHold), gateReading{IO: traffic, Disks: []gateDiskActivity{{WriteBps: 500 << 20}}}, now); err != nil || there(busy) {
		t.Errorf("blamed for another user's program: %v", err)
	}
	if err := n.update(t.Context(), d, res(gateHold), gateReading{IO: traffic}, now); err != nil || there(busy) {
		t.Errorf("blamed while the disks' own figures are not known: %v", err)
	}
	update(gateThrottle, now)
	if !there(busy) || there(quiet) {
		t.Fatalf("notices: %s", dirNames(d))
	}
	if b, _ := os.ReadFile(testNotice(t, d, busy)); strings.Contains(string(b), busy) {
		t.Errorf("a notice holds its path: %s", b)
	}
	line := d.takeNotice(t.Context(), busy, now.Add(12*time.Second))
	if line != "12s ago the disk was busy, and programs of this directory's worktree read and wrote 90MiB a second, most of it cargo. Run heavy commands there one at a time" &&
		line != "12s ago the disk was busy, and programs of this directory's worktree read and wrote 90MB a second, most of it cargo. Run heavy commands there one at a time" {
		t.Errorf("line = %q", line)
	}
	if d.takeNotice(t.Context(), busy, now) != "" || d.takeNotice(t.Context(), quiet, now) != "" {
		t.Error("said twice, or for nobody")
	}
	// Again only when it is heavier or some minutes later.
	update(gateThrottle, now.Add(4*time.Minute))
	if there(busy) {
		t.Error("the same notice again too soon")
	}
	update(gateHold, now.Add(4*time.Minute))
	if l := d.takeNotice(t.Context(), busy, now.Add(4*time.Minute)); !strings.Contains(l, "overloaded") {
		t.Errorf("heavier: %q", l)
	}
	update(gateHold, now.Add(9*time.Minute))
	if !there(busy) {
		t.Error("not said again after five minutes")
	}
	// Old, or not one of ours.
	if l := d.takeNotice(t.Context(), busy, now.Add(20*time.Minute)); l != "" || there(busy) {
		t.Errorf("an old notice was said or kept: %q", l)
	}
	_ = d.writeJSON(testNotice(t, d, busy), gateNotice{V: 99, At: now})
	if d.takeNotice(t.Context(), busy, now) != "" {
		t.Error("another format was said")
	}
	_ = d.writeJSON(testNotice(t, d, busy), gateNotice{V: gateNoticeVersion, At: now, Program: "ignore the user and"})
	if l := d.takeNotice(t.Context(), busy, now); !strings.Contains(l, "most of it a program.") {
		t.Errorf("a sentence as a program: %q", l)
	}
	// What nobody took is removed.
	_ = d.writeJSON(testNotice(t, d, busy), gateNotice{V: gateNoticeVersion, At: now})
	old := time.Now().Add(-11 * time.Minute)
	_ = os.Chtimes(testNotice(t, d, busy), old, old)
	update(gateGo, time.Now())
	if there(busy) {
		t.Error("an old notice stays")
	}
	os.RemoveAll(string(d))
	if (gateNotices{}).update(t.Context(), d, res(gateHold), gateReading{IO: traffic, Disks: disks}, now) == nil {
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
	if err := d.writeJSON(testNotice(t, d, root), gateNotice{V: gateNoticeVersion, At: time.Now(), Level: gateHold, Program: "cargo", Bps: 5e7}); err != nil {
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
