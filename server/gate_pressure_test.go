package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func defaultGateConfig(t *testing.T) gateConfig {
	t.Helper()
	c, _, _ := newGateHome(t).cli()
	r, err := c.resolveGate("", nil)
	if err != nil {
		t.Fatal(err)
	}
	return r.cfg
}

func gateKinds(r gateResult) string {
	var out []string
	for _, x := range r.Reasons {
		out = append(out, x.Kind+":"+string(x.Level))
	}
	return strings.Join(out, " ")
}

func TestGateJudge(t *testing.T) {
	cfg := defaultGateConfig(t)
	const gb = 1 << 30
	roomy := gateVolume{Label: "workdir", Total: 1000 * gb, Free: 500 * gb, Counts: true, Disks: []string{"sda"}}
	vol := func(total, free uint64) gateVolume {
		v := roomy
		v.Total, v.Free = total, free
		return v
	}
	disk := func(name string, busy, latency float64) []gateDiskActivity {
		return []gateDiskActivity{{Name: name, Busy: &busy, LatencyMs: &latency}}
	}
	for _, x := range []struct {
		name  string
		r     gateReading
		vols  []gateVolume
		want  gateVerdict
		kinds string
	}{
		{"idle", gateReading{CPU: ptr(1.0), Memory: ptr(10.0)}, []gateVolume{roomy}, gateGo, ""},
		{"nothing measured", gateReading{}, nil, gateUnknown, ""},
		{"only space known", gateReading{}, []gateVolume{roomy}, gateGo, ""},
		{"cpu just under", gateReading{CPU: ptr(84.9)}, nil, gateGo, ""},
		{"cpu throttle", gateReading{CPU: ptr(85.0)}, nil, gateThrottle, "cpu:throttle"},
		{"cpu hold", gateReading{CPU: ptr(95.0)}, nil, gateHold, "cpu:hold"},
		{"memory throttle", gateReading{Memory: ptr(85.0)}, nil, gateThrottle, "memory:throttle"},
		{"memory hold", gateReading{Memory: ptr(92.0)}, nil, gateHold, "memory:hold"},
		{"disk", gateReading{Disks: disk("sda", 90, 60)}, []gateVolume{roomy}, gateHold, "disk:hold disk-latency:throttle"},
		{"another disk", gateReading{Disks: disk("sdb", 100, 900)}, []gateVolume{roomy}, gateGo, ""},
		{"psi", gateReading{PSI: &gatePSI{Memory: ptr(15.0), IO: ptr(30.0), CPU: ptr(100.0)}}, nil, gateHold, "psi-memory:hold psi-io:throttle psi-cpu:throttle"},
		{"almost full", gateReading{CPU: ptr(85.0)}, []gateVolume{vol(1000*gb, 9*gb)}, gateClean, "cpu:throttle space:clean"},
		{"hold over clean", gateReading{Memory: ptr(99.0)}, []gateVolume{vol(1000*gb, 9*gb)}, gateHold, "memory:hold space:clean"},
		{"small disk, a tenth free", gateReading{}, []gateVolume{vol(10*gb, gb)}, gateGo, ""},
		{"no size", gateReading{}, []gateVolume{vol(0, 0)}, gateUnknown, ""},
	} {
		got := judgeGate(x.r, x.vols, cfg)
		if got.Verdict != x.want || gateKinds(got) != x.kinds {
			t.Errorf("%s: %s %q, want %s %q", x.name, got.Verdict, gateKinds(got), x.want, x.kinds)
		}
	}
	shown := vol(1000*gb, 1)
	shown.Counts = false
	if got := judgeGate(gateReading{CPU: ptr(1.0)}, []gateVolume{shown}, cfg); got.Verdict != gateGo {
		t.Errorf("a volume that is only shown counts: %+v", got)
	}

	busy := judgeGate(gateReading{CPU: ptr(100.0), Memory: ptr(99.0)}, []gateVolume{vol(1000*gb, gb)}, cfg)
	if n := len(busy.blockers(false)); n != 2 {
		t.Errorf("alone, %d reasons to wait, want 2", n)
	}
	if b := busy.blockers(true); len(b) != 1 || b[0].Kind != loadMemory {
		t.Errorf("beside another command: %+v, want memory only", b)
	}
	if len(busy.space(true)) != 1 || len(busy.space(false)) != 0 {
		t.Errorf("1 GB of 1000 is under the hard floor: %+v", busy.Reasons)
	}
}

func TestGateFloors(t *testing.T) {
	cfg := gateConfig{MinFree: 1000, HardFree: 200}
	for _, x := range []struct{ total, own, project, warn, hard uint64 }{
		{1 << 20, 0, 0, 1000, 200},
		{5000, 0, 0, 500, 100},
		{5000, 4000, 0, 4000, 100},
		// A project's floor raises the one in effect and never lowers it.
		{1 << 20, 0, 10, 1000, 200},
		{1 << 20, 0, 3000, 3000, 200},
		{5000, 40, 10, 40, 100},
		{5000, 40, 60, 60, 100},
	} {
		if warn, hard := gateFloors(gateVolume{Total: x.total, MinFree: x.own, AtLeast: x.project}, cfg); warn != x.warn || hard != x.hard {
			t.Errorf("%+v: %d, %d", x, warn, hard)
		}
	}
}

func TestGateSamplerRead(t *testing.T) {
	at := time.Now()
	n := 0
	s := gateSampler{
		system: func(_ string, prev cpuTimes) (systemStats, cpuTimes, sysErrors) {
			return systemStats{CPU: &cpuStats{Percent: 12}, Memory: &memStats{Percent: 34}}, prev, nil
		},
		disks: func() (gateDiskTable, error) {
			n++
			return gateDiskTable{At: at.Add(time.Duration(n) * time.Second), Disks: map[string]diskCounters{"sda": {Ops: uint64(n) * 100}}}, nil
		},
		psi:     func() (*gatePSI, error) { return &gatePSI{CPU: ptr(1.0)}, nil },
		between: time.Millisecond,
	}
	r, err := s.read(context.Background())
	if err != nil || *r.CPU != 12 || *r.Memory != 34 || len(r.Disks) != 1 || r.PSI == nil || len(r.Missing) != 0 {
		t.Errorf("read = %+v, %v", r, err)
	}

	bad := errors.New("no")
	s.system = func(string, cpuTimes) (systemStats, cpuTimes, sysErrors) {
		return systemStats{}, cpuTimes{}, sysErrors{sysMemory: bad}
	}
	s.disks = func() (gateDiskTable, error) { return gateDiskTable{}, nil }
	s.psi = func() (*gatePSI, error) { return nil, bad }
	r, _ = s.read(context.Background())
	want := map[string]string{loadCPU: gateMissFirst, loadMemory: gateMissFailed, loadDisk: gateMissNoDisk, "psi": gateMissFailed}
	if !reflect.DeepEqual(r.Missing, want) {
		t.Errorf("missing = %v, want %v", r.Missing, want)
	}
	s.disks = func() (gateDiskTable, error) { return gateDiskTable{}, bad }
	if r, _ = s.read(context.Background()); r.Missing[loadDisk] != gateMissFailed {
		t.Errorf("disks failed: %v", r.Missing)
	}

	ctx, stop := context.WithCancel(context.Background())
	stop()
	s.between = time.Minute
	if _, err := s.read(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("stopped = %v", err)
	}
}

// This machine, whatever it is, gives what the gate reads on every OS.
func TestGateSamplerReal(t *testing.T) {
	s := newGateSampler()
	s.between = 100 * time.Millisecond
	r, err := s.read(context.Background())
	if err != nil || r.Memory == nil || *r.Memory <= 0 {
		t.Fatalf("read = %+v, %v", r, err)
	}
	if r.PSI != nil && runtime.GOOS != "linux" {
		t.Error("PSI outside Linux")
	}
	dir := t.TempDir()
	vols := gateVolumes(context.Background(), dir, dir, "", []gateVolumeFloor{{Path: dir, MinFree: 5}, {Path: dir, MinFree: 7, Project: true}, {Path: filepath.Join(dir, "gone"), MinFree: 9}})
	if len(vols) == 0 || vols[0].Label != "workdir" || vols[0].Total == 0 || vols[0].MinFree != 5 || vols[0].AtLeast != 7 || !vols[0].Counts {
		t.Fatalf("volumes = %+v", vols)
	}
	for _, v := range vols[1:] {
		if v.Counts {
			t.Errorf("one filesystem listed twice: %+v", vols)
		}
	}
	if !gateLocalFS(dir) || gateVolumeID(dir) == "" {
		t.Error("a local folder is not on a local disk")
	}
	// Windows answers by the drive letter alone.
	if gone := filepath.Join(dir, "gone"); runtime.GOOS != "windows" && (gateLocalFS(gone) || gateVolumeID(gone) != "") {
		t.Error("a missing folder is on a local disk")
	}
}

func TestGatePSI(t *testing.T) {
	dir := t.TempDir()
	if p, err := readPSIDir(dir); p != nil || err != nil {
		t.Errorf("without PSI = %+v, %v", p, err)
	}
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("cpu", "some avg10=1.50 avg60=0 avg300=0 total=1\nfull avg10=9.00 avg60=0 avg300=0 total=1\n")
	write("memory", "some avg10=50.00 avg60=0 avg300=0 total=1\nfull avg10=2.25 avg60=0 avg300=0 total=1\n")
	write("io", "nothing here\n")
	p, err := readPSIDir(dir)
	if err == nil || p == nil || *p.CPU != 1.5 || *p.Memory != 2.25 || p.IO != nil {
		t.Errorf("PSI = %+v, %v", p, err)
	}
	write("cpu", "some\n")
	write("memory", "full x=1\n")
	if p, err := readPSIDir(dir); p != nil || err == nil {
		t.Errorf("damaged = %+v, %v", p, err)
	}
	for _, bad := range []string{"some avg10=x", "some avg10=-1", "some avg10=101"} {
		if _, err := parsePSI([]byte(bad), "some"); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
}

const diskstatsFixture = `   1       0 ram0 0 0 0 0 0 0 0 0 0 0 0
   7       0 loop0 10 0 20 5 0 0 0 0 0 4 5 0 0 0 0 0 0
   8       0 sda 100 0 2000 50 40 0 800 30 0 70 80 0 0 0 0 0 0
   8       1 sda1 90 0 1800 45 40 0 800 30 0 65 75 0 0 0 0 0 0
 259       0 nvme0n1 1000 5 4000 100 500 6 2000 200 1 250 300
 259       1 nvme0n1p1 1000 5 4000 100 500 6 2000 200 1 250 300
 253       0 dm-0 1000 5 4000 100 500 6 2000 200 1 250 300
   9       0 md0 1 0 1 1 1 0 1 1 0 1 1
`

func TestGateDiskstats(t *testing.T) {
	if _, err := parseDiskstats([]byte("8 0 sda 1 2 3\n")); err == nil {
		t.Error("a short line was read")
	}
	got, err := parseDiskstats([]byte(diskstatsFixture))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]diskCounters{
		"sda":     {ReadBytes: 2000 * 512, WriteBytes: 800 * 512, Ops: 140, IOTime: 80 * time.Millisecond, Busy: 70 * time.Millisecond, HasBusy: true},
		"nvme0n1": {ReadBytes: 4000 * 512, WriteBytes: 2000 * 512, Ops: 1500, IOTime: 300 * time.Millisecond, Busy: 250 * time.Millisecond, HasBusy: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("disks = %+v", got)
	}
	if _, err := parseDiskstats([]byte("8 0 sda 1 2 x 4 5 6 7 8 9 10 11")); err == nil {
		t.Error("a word for a number was read")
	}
	for name, disk := range map[string]string{"sda": "", "sda12": "sda", "nvme0n1": "nvme0n", "nvme0n1p2": "nvme0n1", "mmcblk0p1": "mmcblk0", "12": ""} {
		if got := partitionDisk(name); got != disk {
			t.Errorf("partitionDisk(%s) = %q, want %q", name, got, disk)
		}
	}
}

func TestGateDiskActivity(t *testing.T) {
	at := time.Now()
	prev := gateDiskTable{At: at, Disks: map[string]diskCounters{
		"a": {Ops: 100, ReadBytes: 1000, WriteBytes: 1000, IOTime: time.Second, Busy: time.Second, HasBusy: true},
		"b": {Ops: 100}, "reset": {Ops: 100}, "c": {Busy: time.Second, HasBusy: true},
	}}
	cur := gateDiskTable{At: at.Add(2 * time.Second), Disks: map[string]diskCounters{
		"a": {Ops: 120, ReadBytes: 3000, WriteBytes: 5000, IOTime: 2 * time.Second, Busy: 2 * time.Second, HasBusy: true},
		"b": {Ops: 109, IOTime: time.Minute}, "reset": {Ops: 1}, "new": {}, "c": {HasBusy: true},
	}}
	got := diskActivity(prev, cur)
	if len(got) != 3 || got[0].Name != "a" || *got[0].Busy != 50 || *got[0].LatencyMs != 50 || got[0].ReadBps != 1000 || got[0].WriteBps != 2000 {
		t.Fatalf("activity = %+v", got)
	}
	if got[1].Busy != nil || got[1].LatencyMs != nil {
		t.Errorf("nine requests gave a latency, or no clock a busy time: %+v", got[1])
	}
	if *got[2].Busy != 0 {
		t.Errorf("a clock going back = %v%% busy", *got[2].Busy)
	}
	if diskActivity(cur, cur) != nil {
		t.Error("two samples of one moment were compared")
	}
}

const ioregFixture = `+-o IOBlockStorageDriver  <class IOBlockStorageDriver, id 0x1, registered>
  | {
  |   "Statistics" = {"Operations (Write)"=20,"Bytes (Read)"=4096,"Total Time (Write)"=3000000,"Operations (Read)"=10,"Total Time (Read)"=1000000,"Bytes (Write)"=8192}
  | }
  +-o APPLE SSD Media  <class IOMedia>
    | {
    |   "BSD Name" = "disk0"
    | }
    +-o Container  <class IOMedia>
      | {
      |   "BSD Name" = "disk0s2"
      | }
      +-o AppleAPFSVolume
        | {
        |   "BSD Name" = "disk3s5"
        |   "Statistics" = {"Bytes (Read)"=1}
        | }
+-o IOBlockStorageDriver  <class IOBlockStorageDriver, id 0x2, registered>
  | {
  |   "Statistics" = {"Operations (Read)"=1}
  | }
  +-o USB Media  <class IOMedia>
    | {
    |   "BSD Name" = "disk4"
    | }
`

func TestGateIoreg(t *testing.T) {
	disks, on, err := parseIoreg([]byte(ioregFixture))
	if err != nil {
		t.Fatal(err)
	}
	if want := (diskCounters{ReadBytes: 4096, WriteBytes: 8192, Ops: 30, IOTime: 4 * time.Millisecond}); disks["disk0"] != want || disks["disk4"].Ops != 1 || len(disks) != 2 {
		t.Errorf("disks = %+v", disks)
	}
	if on["disk3s5"] != "disk0" || on["disk0s2"] != "disk0" || on["disk4"] != "disk4" {
		t.Errorf("names = %v", on)
	}
	if _, _, err := parseIoreg([]byte("+-o nothing\n")); err == nil {
		t.Error("no disk was read as some")
	}
}

// Whether a trouble is over is known only from the number that told of it.
func TestGateReadingHas(t *testing.T) {
	r := gateReading{CPU: ptr(1.0), Disks: []gateDiskActivity{{Name: "sda", Busy: ptr(1.0)}}, PSI: &gatePSI{IO: ptr(1.0)}}
	vols := volumeLooks{there: []gateVolume{{Label: "home"}, {Label: "extra"}}, missed: []missedVolume{{gateVolume{Label: "extra"}, gateMissSlow}}}
	for x, want := range map[gateReason]bool{{Kind: loadCPU}: true, {Kind: loadMemory}: false, {Kind: loadDisk, Subject: "sda"}: true, {Kind: loadLatency, Subject: "sda"}: false,
		{Kind: loadDisk, Subject: "sdb"}: false, {Kind: loadPSIIO}: true, {Kind: loadPSIMemory}: false,
		{Kind: loadSpace, Subject: "home"}: true, {Kind: loadSpace, Subject: "extra"}: false, {Kind: loadSpace, Subject: "temp"}: false} {
		if got := r.has(x, vols); got != want {
			t.Errorf("%+v = %v", x, got)
		}
	}
	if (gateReading{}).has(gateReason{Kind: loadPSICPU}, vols) {
		t.Error("a number out of nothing")
	}
	none := func(string) (measuredVolume, error) { return measuredVolume{}, os.ErrNotExist }
	got := askVolumes(t.Context(), machineLooks, none, gatePlaces("/w", "", "", nil))
	if len(got.there) != 0 || len(got.missed) != 1 || got.missed[0].Label != "workdir" || got.missed[0].why != gateMissFailed {
		t.Errorf("without a Windows drive = %+v", got)
	}
}

// A share of the time that could not be read is missing, though others were.
func TestGatePSIPart(t *testing.T) {
	s := testSampler("")
	s.psi = func() (*gatePSI, error) { return &gatePSI{CPU: ptr(1.0)}, errSysFormat }
	r, _ := s.since(t.Context(), s.sample(t.Context()))
	if r.PSI == nil || r.Missing["psi"] != gateMissFailed || r.whole() {
		t.Errorf("reading = %+v", r)
	}
}
