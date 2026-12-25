package main

import (
	"cmp"
	"context"
	"errors"
	"os"
	"slices"
	"strconv"
	"sync"
	"time"
)

// Which programs read and write most. Each OS gives the counters of the
// processes this user may read (readGateIO), a process's directory (procCwd)
// and its parents (gateParents); the rest is here.

// gateTopIO is how many programs a reading lists.
const gateTopIO = 5

// ioCounts are the bytes one process has read and written since it started,
// at Start, which tells it apart from a later one with its PID.
type ioCounts struct{ Read, Write, Start uint64 }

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
	start    uint64
}

// gateIOCounts says what the figures of gateIOProc hold: "disk", or "all" with
// pipes and the network.
func gateIOCounts() string {
	if gateIODiskOnly {
		return "disk"
	}
	return "all"
}

func (p gateIOProc) total() float64 { return p.ReadBps + p.WriteBps }

// ioActivity compares two samples: the processes that read or wrote, the one
// with the greatest weight first. One that came in between is left out.
func ioActivity(prev, cur gateIOTable, weight func(gateIOProc) float64) []gateIOProc {
	wall := cur.At.Sub(prev.At).Seconds()
	if wall <= 0 {
		return nil
	}
	// What a child had done before prev is no news when it ends and its parent
	// takes over its counters.
	ended := map[int]ioCounts{}
	if prev.Parents != nil {
		runs := func(pid int) bool {
			now, ok := cur.Procs[pid]
			was, had := prev.Procs[pid]
			return ok && (!had || now.Start == was.Start)
		}
		for pid, c := range prev.Procs {
			at := pid
			for hops := 0; !runs(at) && at > 1 && hops < 64; hops++ {
				at = prev.Parents[at]
			}
			if at != pid {
				x := ended[at]
				ended[at] = ioCounts{Read: x.Read + c.Read, Write: x.Write + c.Write}
			}
		}
	}
	var out []gateIOProc
	for pid, c := range cur.Procs {
		p, ok := prev.Procs[pid]
		// Never above c: a parent that did not wait took nothing over.
		p.Read = max(p.Read, min(c.Read, p.Read+ended[pid].Read))
		p.Write = max(p.Write, min(c.Write, p.Write+ended[pid].Write))
		if !ok || c.Start != p.Start || c.Read < p.Read || c.Write < p.Write {
			continue
		}
		x := gateIOProc{PID: pid, start: c.Start, ReadBps: round1(float64(c.Read-p.Read) / wall), WriteBps: round1(float64(c.Write-p.Write) / wall)}
		if weight(x) > 0 {
			out = append(out, x)
		}
	}
	slices.SortFunc(out, func(a, b gateIOProc) int {
		return cmp.Or(cmp.Compare(weight(b), weight(a)), cmp.Compare(a.PID, b.PID))
	})
	return out
}

// gateNobody stands for a program that cannot be named.
const gateNobody = "a program"

// gateWho is who a process is, and the directory it works in.
type gateWho struct{ name, agent, dir string }

// whoIs looks at p's process. When that has ended, or its PID is another's by
// now, what was read is not p's and none of it is told.
func whoIs(p gateIOProc, parents map[int]int) gateWho {
	w := gateWho{gateProgramOf(p.PID), gateAgentAbove(p.PID, parents, gateAgentAt, gateStillParent), procCwd(p.PID)}
	if start, _ := gateStartOf(p.PID); start == 0 || start != p.start {
		return gateWho{name: gateNobody}
	}
	return w
}

// gateAskWho is whoIs beside the caller: a process that hangs in the kernel may
// give no answer about its memory.
func gateAskWho(ctx context.Context, looks *gateLooks, p gateIOProc, parents map[int]int) func() gateWho {
	wait := gateAsk(ctx, looks, "process "+strconv.Itoa(p.PID), func() (gateWho, error) { return whoIs(p, parents), nil })
	return func() gateWho {
		w, err := wait()
		if err != nil {
			return gateWho{name: gateNobody}
		}
		return w
	}
}

// identifyIO fills in who the processes are. One outside every repository, or
// on a disk that gives no answer, has no worktree.
func identifyIO(ctx context.Context, looks *gateLooks, list []gateIOProc) []gateIOProc {
	if len(list) == 0 {
		return nil
	}
	parents, _ := gateTry(ctx, looks, "parents", func() (map[int]int, error) { return gateParents(), nil })
	asked := make([]func() gateWho, len(list))
	for i, p := range list {
		asked[i] = gateAskWho(ctx, looks, p, parents)
	}
	roots := map[string]func() (string, error){}
	dirs := make([]string, len(list))
	for i := range list {
		w := asked[i]()
		list[i].Name, list[i].Agent, dirs[i] = w.name, w.agent, w.dir
		if _, ok := roots[w.dir]; !ok && w.dir != "" {
			roots[w.dir] = sync.OnceValues(gateAsk(ctx, looks, "repository of "+w.dir, func() (string, error) { return gateProjectRoot(w.dir), nil }))
		}
	}
	for i, dir := range dirs {
		if root := roots[dir]; root != nil {
			list[i].Worktree, _ = root()
		}
	}
	return list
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
	return gateNobody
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

// gateAnyAgent reports whether a coding agent runs.
func gateAnyAgent() (bool, error) { return anyAgentOf(procAllPIDs()) }

func anyAgentOf(pids []int) (bool, error) {
	if len(pids) == 0 { // not even this one: the list could not be read
		return false, errors.New("the processes cannot be listed")
	}
	return slices.ContainsFunc(pids, func(pid int) bool { return gateAgentAt(pid) != "" }), nil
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
	before, err := gateTry(ctx, machineLooks, "io", readGateIO)
	if err != nil {
		return ""
	}
	select {
	case <-ctx.Done():
		return ""
	case <-time.After(gateWriterGap):
	}
	after, err := gateTry(ctx, machineLooks, "io", readGateIO)
	if err != nil {
		return ""
	}
	return topWriter(ctx, before, after)
}

func topWriter(ctx context.Context, before, after gateIOTable) string {
	top := ioActivity(before, after, func(p gateIOProc) float64 { return p.WriteBps })
	if len(top) == 0 {
		return ""
	}
	return gateAskWho(ctx, machineLooks, top[0], nil)().name
}
