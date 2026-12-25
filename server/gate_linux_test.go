package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A made-up /sys/dev/block: a partition of an NVMe disk, an encrypted volume
// on LVM over it, and a RAID over two disks.
func TestGateLinuxDisksOf(t *testing.T) {
	sys := t.TempDir()
	devices, block := filepath.Join(sys, "devices"), filepath.Join(sys, "block")
	mk := func(path string) string {
		p := filepath.Join(devices, path)
		if err := os.MkdirAll(p, 0o700); err != nil {
			t.Fatal(err)
		}
		return p
	}
	link := func(to, from string) {
		if err := os.MkdirAll(filepath.Dir(from), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, from); err != nil {
			t.Fatal(err)
		}
	}
	part := mk("nvme0n1/nvme0n1p2")
	if err := os.WriteFile(filepath.Join(part, "partition"), []byte("2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	lvm, crypt, sda, sdb, md := mk("dm-0"), mk("dm-1"), mk("sda"), mk("sdb"), mk("md0")
	link(part, filepath.Join(lvm, "slaves", "nvme0n1p2"))
	link(lvm, filepath.Join(crypt, "slaves", "dm-0"))
	link(sda, filepath.Join(md, "slaves", "sda"))
	link(sdb, filepath.Join(md, "slaves", "sdb"))
	link(filepath.Join(devices, "gone"), filepath.Join(md, "slaves", "gone"))
	for id, dev := range map[string]string{"259:2": part, "253:1": crypt, "8:0": sda, "9:0": md} {
		link(dev, filepath.Join(block, id))
	}
	mounts := filepath.Join(sys, "mountinfo")
	if err := os.WriteFile(mounts, []byte("short\n29 1 0:39 / / rw - btrfs /dev/root rw\n30 1 0:40 / /tmp rw - tmpfs tmpfs rw\n31 1 0:41 / /data rw shared:1 - btrfs /dev/no-such-disk rw\n32 1 0:42 / /x\\040y rw - btrfs /dev/sdz rw\n33 1 0:42 / /x\\040y rw - btrfs /dev/null rw\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The numbers are not those of the mounts, as with a btrfs subvolume.
	paths := map[string]string{"0:40": "/tmp/a", "0:41": "/data", "0:42": "/x y/z"}
	for path, want := range map[string]string{"/tmp/none": "tmpfs", "/tmpx": "/dev/root", "/data": "/dev/no-such-disk", "/x y/z": "/dev/null"} {
		if got := mountSource(mounts, path); got != want {
			t.Errorf("source of %s = %q", path, got)
		}
	}
	for id, want := range map[string][]string{
		"259:2": {"nvme0n1"}, "253:1": {"nvme0n1"}, "8:0": {"sda"}, "9:0": {"sda", "sdb"},
		"": nil, "7:7": nil, "0:40": nil, "0:41": nil, "0:42": nil, "0:99": nil,
	} {
		if got := linuxDisksOf(id, paths[id], block, mounts); !reflect.DeepEqual(got, want) {
			t.Errorf("%q = %v, want %v", id, got, want)
		}
	}
	if mountSource(filepath.Join(sys, "gone"), "/") != "" {
		t.Error("a missing mountinfo names a source")
	}
}

func TestGateLinuxStat(t *testing.T) {
	line := func(state string) string {
		return "7 (a) b (c) " + state + " 3 7 7 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 4242 0 0\n"
	}
	for in, want := range map[string]byte{"S": 'S', "t": 'T', "T": 'T', "Z": 'Z', "X": 'Z'} {
		if p, ok := parseGateStat(7, []byte(line(in))); !ok || p != (gateProc{7, 3, want, 4242}) {
			t.Errorf("%s = %+v, %v", in, p, ok)
		}
	}
	for _, bad := range []string{"", "7 (x) S 1", strings.Replace(line("S"), " 3 ", " x ", 1), strings.Replace(line("S"), "4242", "x", 1)} {
		if _, ok := parseGateStat(7, []byte(bad)); ok {
			t.Errorf("%q was read", bad)
		}
	}
}

// fakeProcIO makes procRoot a folder of the test's and returns a function that
// writes one process there.
func fakeProcIO(t *testing.T) func(pid, comm string, read, written int) string {
	gateLooksBack(t)
	oldRoot, oldProcs, oldNow := procRoot, gateProcs, gateProcNow
	procRoot = t.TempDir()
	gateProcs = func() (out []gateProc) {
		for _, pid := range procAllPIDs() {
			out = append(out, gateProc{pid: pid, ppid: 1, state: 'R', start: 5})
		}
		return out
	}
	gateProcNow = func(pid int) (gateProc, bool) { return gateProc{pid: pid, start: 5}, true }
	t.Cleanup(func() {
		gateLooksBack(t)
		procRoot, gateProcs, gateProcNow = oldRoot, oldProcs, oldNow
	})
	return func(pid, comm string, read, written int) string {
		dir := filepath.Join(procRoot, pid)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		_ = os.Remove(filepath.Join(dir, "exe"))
		_ = os.Symlink("/usr/bin/"+comm, filepath.Join(dir, "exe"))
		_ = os.WriteFile(filepath.Join(dir, "comm"), []byte(comm+"\n"), 0o600)
		_ = os.WriteFile(filepath.Join(dir, "io"), []byte("rchar: 1\nwchar: 99999999\nread_bytes: "+strconv.Itoa(read)+"\nwrite_bytes: "+strconv.Itoa(written)+"\ncancelled_write_bytes: 0\n"), 0o600)
		return dir
	}
}

func TestGateLinuxTopWriter(t *testing.T) {
	put := fakeProcIO(t)
	if _, err := readGateIO(); err == nil {
		t.Error("a system without the files gives counters")
	}
	if gateTopWriter(context.Background()) != "" {
		t.Error("nothing was read and a program is named")
	}
	put("1", "init", 0, 100)
	put("2", "backup", 0, 100)
	if err := os.MkdirAll(filepath.Join(procRoot, "3"), 0o700); err != nil {
		t.Fatal(err)
	}
	before, err := readGateIO()
	if err != nil || len(before.Procs) != 2 {
		t.Fatalf("read = %+v, %v", before, err)
	}
	later := func() gateIOTable {
		x, _ := readGateIO()
		x.At = before.At.Add(time.Second)
		return x
	}
	if topWriter(t.Context(), before, later()) != "" {
		t.Error("an idle machine has a top writer")
	}
	put("1", "init", 99999, 150)
	put("2", "backup", 0, 900)
	put("4", "new", 0, 99999)
	if got := topWriter(t.Context(), before, later()); got != "backup" {
		t.Errorf("top writer = %q", got)
	}
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if gateTopWriter(ctx) != "" {
		t.Error("a stopped look named a program")
	}
	gateLooksBack(t)
	if got := gateTopWriter(context.Background()); got != "" {
		t.Errorf("%q wrote nothing", got)
	}
	soon, stop := context.WithTimeout(context.Background(), gateWriterGap/4)
	defer stop()
	if gateTopWriter(soon) != "" {
		t.Error("a look stopped halfway named a program")
	}
	gateLooksBack(t)
	list, reads := gateProcs, 0
	gateProcs = func() []gateProc {
		if reads++; reads > 1 {
			return nil
		}
		return list()
	}
	if gateTopWriter(context.Background()) != "" || reads != 2 {
		t.Errorf("a program out of one look, %d reads", reads)
	}
}

func TestGateLinuxProcIO(t *testing.T) {
	for in, want := range map[string]bool{"read_bytes: 1\nwrite_bytes: 2\n": true, "read_bytes: 1\n": false, "read_bytes: x\nwrite_bytes: 2\n": false, "": false} {
		if _, ok := parseProcIO([]byte(in)); ok != want {
			t.Errorf("%q = %v", in, ok)
		}
	}
	put := fakeProcIO(t)
	for pid, to := range map[string]string{"5": "/work/app", "6": "/work/app (deleted)", "7": "pipe:[1]"} {
		_ = os.Symlink(to, filepath.Join(put(pid, "x", 0, 0), "cwd"))
	}
	if procCwd(5) != "/work/app" || procCwd(6) != "" || procCwd(7) != "" || procCwd(8) != "" {
		t.Errorf("cwd = %q %q %q %q", procCwd(5), procCwd(6), procCwd(7), procCwd(8))
	}
}

func TestGateLinuxPriority(t *testing.T) {
	if _, err := exec.LookPath("ionice"); err != nil {
		t.Skip("no ionice")
	}
	h := newGateHome(t)
	const show = "echo $(nice) $(ionice)"
	plain, err := exec.Command("/bin/sh", "-c", show).Output()
	if err != nil {
		t.Fatal(err)
	}
	// A caller that is lower already stays where it is.
	fields := strings.Fields(string(plain))
	if len(fields) == 0 {
		t.Fatalf("nice and ionice say %q", plain)
	}
	own, err := strconv.Atoi(fields[0])
	if err != nil {
		t.Fatal(err)
	}
	for flag, want := range map[string]string{"on": strconv.Itoa(max(own, gateNice)) + " idle", "off": string(plain)} {
		out, err := h.command("gate", "--low-priority="+flag, "--", "/bin/sh", "-c", show).Output()
		if err != nil || !strings.HasPrefix(string(out), want) {
			t.Errorf("%s = %q, %v; want %q", flag, out, err, want)
		}
	}
}

// An orphan is ended with the rest: its parent, a process of the command, is
// gone, so only the guard still leads to it.
func TestGateProcessKilledWithOrphan(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	work := t.TempDir()
	cmd := h.command("gate", "--", "/bin/sh", "-c", `"$1" do daemon "$2"; exec "$1" do tree "$2" 1`, "sh", h.exe, work)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	gateUntil(t, "both run", func() bool { return len(tickers(work)) == 2 })
	pids := tickers(work)
	testKill(cmd.Process.Pid)
	_ = cmd.Wait()
	gateUntil(t, "the slot is free", h.slotsFree)
	if anyAlive(pids) {
		t.Error("the slot was free while an orphan of the command ran")
	}
}

// pause and resume reach every process of the command, but not one that was
// stopped by somebody else.
func TestGateProcessPause(t *testing.T) {
	t.Parallel()
	h := newGateHome(t)
	h.reading(gateReading{})
	h.vars = append(h.vars, "GATE_TEST_PAUSE=20ms")
	work := t.TempDir()
	cmd := h.gate([]string{"--pause-on-hold"}, "tree", work, "3")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { testKill(cmd.Process.Pid); _ = cmd.Wait(); gateGone(t, tickers(work)) }()
	gateUntil(t, "three levels run", func() bool { return len(tickers(work)) == 3 })
	all := func(state byte) func() bool {
		return func() bool {
			n := 0
			for _, p := range gateProcs() {
				for _, pid := range tickers(work) {
					if p.pid == pid && (p.state == 'T') == (state == 'T') {
						n++
					}
				}
			}
			return n == 3
		}
	}
	h.reading(gateReading{Memory: ptr(99.0)})
	gateUntil(t, "all are stopped", all('T'))
	if h.slotsFree() {
		t.Error("a paused command holds no slot")
	}
	h.reading(gateReading{})
	gateUntil(t, "all go on", all('S'))
	time.Sleep(50 * time.Millisecond)
}

func TestGateSelf(t *testing.T) {
	if got := gateSelf("x"); got != "/proc/self/exe" {
		t.Errorf("self = %q", got)
	}
}

func TestGateLinuxAgentAt(t *testing.T) {
	put := fakeProcIO(t)
	for pid, comm := range map[string]string{"11": "codex", "12": "opencode", "13": "node", "14": "vim"} {
		dir := put(pid, comm, 0, 0)
		if comm == "node" {
			_ = os.WriteFile(filepath.Join(dir, "cmdline"), []byte("claude\x00--resume\x00"), 0o600)
		}
	}
	for pid, want := range map[int]string{11: "codex", 12: "opencode", 13: "claude", 14: "", 15: ""} {
		if got := gateAgentAt(pid); got != want {
			t.Errorf("%d = %q, want %q", pid, got, want)
		}
	}
	if a, b := gateProgramOf(13), gateProgramOf(14); a != "claude" || b != "vim" {
		t.Errorf("programs = %q, %q", a, b)
	}
	if some, err := gateAnyAgent(); !some || err != nil {
		t.Error("no agent found")
	}
}
