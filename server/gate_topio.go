package main

import (
	"cmp"
	"context"
	"os"
	"slices"
	"time"
)

// Which programs read and write most. Each OS gives the counters of the
// processes this user may read (readGateIO), a process's directory (procCwd)
// and its parents (gateParents); the rest is here.

// gateTopIO is how many programs a reading lists.
const gateTopIO = 5

// ioCounts are the bytes one process has read and written since it started.
type ioCounts struct{ Read, Write uint64 }

// gateIOTable is every readable process's counters at one moment.
type gateIOTable struct {
	At    time.Time
	Procs map[int]ioCounts
	// Parents is set where a process's counters take in those of the children
	// it has waited for (Linux).
	Parents map[int]int
}

// gateIOProc is what one process read and wrote between two samples. Name is
// its program's, never an argument; PID is for display only.
type gateIOProc struct {
	Name     string  `json:"name"`
	PID      int     `json:"pid"`
	ReadBps  float64 `json:"readBps"`
	WriteBps float64 `json:"writeBps"`
	Worktree string  `json:"worktree,omitempty"`
	Agent    string  `json:"agent,omitempty"`
}

func (p gateIOProc) total() float64 { return p.ReadBps + p.WriteBps }

// ioActivity compares two samples: the processes that read or wrote, the one
// with the greatest weight first. One that came in between, or whose PID has
// passed to another with lower counters, is left out.
func ioActivity(prev, cur gateIOTable, weight func(gateIOProc) float64) []gateIOProc {
	wall := cur.At.Sub(prev.At).Seconds()
	if wall <= 0 {
		return nil
	}
	// What a child had done before prev is no news when it ends and its parent
	// takes over its counters.
	ended := map[int]ioCounts{}
	if prev.Parents != nil {
		for pid, c := range prev.Procs {
			at, hops := pid, 0
			for _, runs := cur.Procs[at]; !runs && at > 1 && hops < 64; _, runs = cur.Procs[at] {
				at, hops = prev.Parents[at], hops+1
			}
			if at != pid {
				x := ended[at]
				ended[at] = ioCounts{x.Read + c.Read, x.Write + c.Write}
			}
		}
	}
	var out []gateIOProc
	for pid, c := range cur.Procs {
		p, ok := prev.Procs[pid]
		// Never above c: a parent that did not wait took nothing over.
		p.Read = max(p.Read, min(c.Read, p.Read+ended[pid].Read))
		p.Write = max(p.Write, min(c.Write, p.Write+ended[pid].Write))
		if !ok || c.Read < p.Read || c.Write < p.Write {
			continue
		}
		x := gateIOProc{PID: pid, ReadBps: round1(float64(c.Read-p.Read) / wall), WriteBps: round1(float64(c.Write-p.Write) / wall)}
		if weight(x) > 0 {
			out = append(out, x)
		}
	}
	slices.SortFunc(out, func(a, b gateIOProc) int {
		return cmp.Or(cmp.Compare(weight(b), weight(a)), cmp.Compare(a.PID, b.PID))
	})
	return out
}

// identifyIO fills in who the processes are. One outside every repository has
// no worktree.
func identifyIO(list []gateIOProc) []gateIOProc {
	if len(list) == 0 {
		return nil
	}
	parents := gateParents()
	for i := range list {
		p := &list[i]
		p.Name = gateProgramOf(p.PID)
		if dir := procCwd(p.PID); dir != "" {
			p.Worktree = projectRootSoon(dir)
		}
		p.Agent = gateAgentAbove(p.PID, parents, gateAgentAt, gateStillParent)
	}
	return list
}

// gateRootWait is how long a process's directory is looked at, and gateRootBusy
// holds the one look at a time.
const gateRootWait = time.Second

var gateRootBusy = make(chan struct{}, 1)

// projectRootSoon is gateProjectRoot for another process's directory, "" when
// the answer takes long: that may be a network disk that does not answer, and
// then one look waits for it and no other begins.
func projectRootSoon(dir string) string {
	return soon(gateRootWait, func() string { return gateProjectRoot(dir) })
}

func soon(wait time.Duration, look func() string) string {
	late := time.After(wait)
	select {
	case gateRootBusy <- struct{}{}:
	case <-late:
		return ""
	}
	found := make(chan string, 1)
	go func() { defer func() { <-gateRootBusy }(); found <- look() }()
	select {
	case root := <-found:
		return root
	case <-late:
		return ""
	}
}

// gateProgramOf names the program pid runs: a coding agent's by the agent, whose
// file may be named after its version.
func gateProgramOf(pid int) string {
	if a := gateAgentAt(pid); a != "" {
		return a
	}
	return gateProgramName(procExeBase(pid))
}

// gateProgramName is a program's name when it is fit to show to anybody: a
// repository can name a file with a sentence.
func gateProgramName(name string) string {
	if name = cutLabel(name); gateToldName.MatchString(name) {
		return name
	}
	return "a program"
}

// gateAgentAt names the coding agent process pid is, "" for any other.
func gateAgentAt(pid int) string {
	if args := procArgs(pid); len(args) > 0 && isClaudeArgv0(args[0]) {
		return "claude"
	}
	switch name := procExeBase(pid); name {
	case codexExeName, opencodeExeName:
		return name
	}
	return ""
}

// gateAgentAbove names the agent pid is, or runs under.
func gateAgentAbove(pid int, parents map[int]int, agentAt func(int) string, still func(parent, child int) bool) string {
	for hops := 0; pid > 1 && hops < 64; hops++ {
		if a := agentAt(pid); a != "" {
			return a
		}
		up := parents[pid]
		if !still(up, pid) {
			break
		}
		pid = up
	}
	return ""
}

// gateAnyAgent reports whether a coding agent runs. A variable for tests.
var gateAnyAgent = func() bool {
	return slices.ContainsFunc(procAllPIDs(), func(pid int) bool { return gateAgentAt(pid) != "" })
}

// gateHasAncestor reports whether pid is above this process.
func gateHasAncestor(pid int) bool { return ancestorOf(pid, os.Getppid(), gateParents()) }

func ancestorOf(pid, at int, parents map[int]int) bool {
	for hops := 0; at > 1 && hops < 256; hops++ {
		if at == pid {
			return true
		}
		at = parents[at]
	}
	return false
}

// gateWriterGap is how far apart the two looks of gateTopWriter are.
const gateWriterGap = 500 * time.Millisecond

// gateTopWriter names the program writing most to the disk, "" when none
// stands out, or where the system's figure is not one of the disk alone.
func gateTopWriter(ctx context.Context) string {
	if !gateIODiskOnly {
		return ""
	}
	before, err := readGateIO()
	if err != nil {
		return ""
	}
	select {
	case <-ctx.Done():
		return ""
	case <-time.After(gateWriterGap):
	}
	after, _ := readGateIO()
	return topWriter(before, after)
}

func topWriter(before, after gateIOTable) string {
	top := ioActivity(before, after, func(p gateIOProc) float64 { return p.WriteBps })
	if len(top) == 0 {
		return ""
	}
	return gateProgramOf(top[0].PID)
}
