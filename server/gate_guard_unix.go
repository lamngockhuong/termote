//go:build linux || darwin

package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// The guard is a second Termote process between the gate and the command. The
// two share the slot's lock, so when the gate is killed the slot stays taken
// until the guard has ended every process of the command: a signal sent on the
// parent's death would reach the command alone and leave what it started
// running beside the next one.
//
// The gate writes orders to one file of the guard, one a line, and reads what
// happens from another; the locks follow. All of them close when the command
// starts, so a daemon the command leaves behind holds no slot. They have high
// numbers, named in the guard's arguments: the low ones may be files the caller
// opened for the command, such as the pipe of make's job server.

const guardFirstFile = 64

// inheritFiles copies files to free high numbers that a new process inherits.
func inheritFiles(files []*os.File) (numbers string, closeAll func(), err error) {
	var fds []int
	closeAll = func() {
		for _, fd := range fds {
			syscall.Close(fd)
		}
	}
	var list []string
	for _, f := range files {
		fd, err := unix.FcntlInt(f.Fd(), unix.F_DUPFD, guardFirstFile)
		if err != nil {
			closeAll()
			return "", nil, err
		}
		fds, list = append(fds, fd), append(list, strconv.Itoa(fd))
	}
	return strings.Join(list, ","), closeAll, nil
}

// guardedChild is the gate's side.
type guardedChild struct {
	mu     sync.Mutex
	orders *os.File      // nil once the guard has ended
	paused chan struct{} // answers an order to pause
	ended  chan gateExit
}

// startGateChild starts the guard and, through it, the command. It returns
// once the command runs or has failed to start.
func startGateChild(s gateSpec) (gateChild, error) {
	ordersOut, ordersIn, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	eventsOut, eventsIn, err := os.Pipe()
	if err != nil {
		ordersOut.Close()
		ordersIn.Close()
		return nil, err
	}
	priority := "normal"
	if s.low {
		priority = "low"
	}
	files, closeFiles, err := inheritFiles(append([]*os.File{ordersOut, eventsIn}, s.locks...))
	if err != nil {
		for _, f := range []*os.File{ordersOut, ordersIn, eventsOut, eventsIn} {
			f.Close()
		}
		return nil, errGateGuard{err}
	}
	cmd := exec.Command(s.exe, append([]string{"gate", "guard", files, priority, "--", s.path}, s.argv...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Env = s.vars
	err = cmd.Start()
	closeFiles()
	ordersOut.Close()
	eventsIn.Close()
	if err != nil {
		ordersIn.Close()
		eventsOut.Close()
		return nil, errGateGuard{err}
	}
	g := &guardedChild{orders: ordersIn, paused: make(chan struct{}, 1), ended: make(chan gateExit, 1)}
	started := make(chan error, 1)
	go g.follow(cmd, eventsOut, started)
	g.order("run")
	if err := <-started; err != nil {
		return nil, err
	}
	return g, nil
}

// follow reads the guard's events until it ends.
func (g *guardedChild) follow(cmd *exec.Cmd, events *os.File, started chan<- error) {
	defer events.Close()
	pid := 0
	var failed error
	var end *gateExit
	for sc := bufio.NewScanner(events); sc.Scan(); {
		word, rest, _ := strings.Cut(sc.Text(), " ")
		n, _ := strconv.Atoi(rest)
		switch word {
		case "started":
			pid = n
			started <- nil
		case "failed":
			failed = syscall.Errno(n)
		case "paused":
			select {
			case g.paused <- struct{}{}:
			default:
			}
		case "exit":
			end = &gateExit{code: n}
		}
	}
	_ = cmd.Wait()
	g.mu.Lock()
	g.orders.Close()
	g.orders = nil
	g.mu.Unlock()
	switch {
	case failed != nil:
		started <- failed
	case pid == 0:
		started <- errors.New("the process that starts it ended early")
	case end != nil:
		g.ended <- *end
	default:
		// Somebody killed the guard. The slot is still this gate's, and is
		// not free before the command is gone.
		endTree(pid)
		g.ended <- gateExit{code: gateExitSignalBase + int(syscall.SIGKILL), err: errors.New("the process guarding the command was killed, so the command was ended too")}
	}
}

func (g *guardedChild) order(s string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.orders != nil {
		_, _ = io.WriteString(g.orders, s+"\n")
	}
}

func (g *guardedChild) signal(sig os.Signal)      { g.orderSignal("signal", sig) }
func (g *guardedChild) interrupted(sig os.Signal) { g.orderSignal("interrupted", sig) }

func (g *guardedChild) orderSignal(word string, sig os.Signal) {
	if n, ok := sig.(syscall.Signal); ok {
		g.order(word + " " + strconv.Itoa(int(n)))
	}
}

// guardPauseWait bounds the wait for the guard's answer. A variable for tests.
var guardPauseWait = 5 * time.Second

func (g *guardedChild) pause() error {
	select { // an answer that came too late for an earlier pause
	case <-g.paused:
	default:
	}
	g.order("pause")
	select {
	case <-g.paused:
		return nil
	case <-time.After(guardPauseWait):
		g.order("resume")
		return errors.New("the command did not stop")
	}
}

func (g *guardedChild) resume()               { g.order("resume") }
func (g *guardedChild) done() <-chan gateExit { return g.ended }

// runGateGuard is `termote gate guard <files> <low|normal> -- <path> <argv>...`,
// files being the numbers of the orders, the events and the locks.
func runGateGuard(args []string) int {
	if len(args) < 5 || args[2] != "--" {
		return 2
	}
	var files []uintptr
	for _, n := range strings.Split(args[0], ",") {
		fd, err := strconv.Atoi(n)
		if err != nil || fd < guardFirstFile {
			return 2
		}
		syscall.CloseOnExec(fd)
		files = append(files, uintptr(fd))
	}
	if len(files) < 2 {
		return 2
	}
	// Taken, not ignored: an ignored signal would stay ignored in the
	// command. One the caller ignores (nohup) stays so for the command.
	taken := make(chan os.Signal, 1)
	if sigs := notIgnored(append(gateSignals(), gateStopSignals()...)); len(sigs) > 0 {
		signal.Notify(taken, sigs...)
	}
	becomeSubreaper()
	return guardCommand(os.NewFile(files[0], "orders"), os.NewFile(files[1], "events"), args[1] == "low", args[3], args[4:])
}

// guardCommand starts the command once the gate says so and follows its orders
// until the command ends, or the gate does.
func guardCommand(in io.Reader, events io.Writer, low bool, path string, argv []string) int {
	orders := make(chan string)
	go func() {
		for sc := bufio.NewScanner(in); sc.Scan(); {
			orders <- sc.Text()
		}
		close(orders)
	}()
	if <-orders != "run" {
		return 1 // the gate is already gone
	}
	pid, err := startAtPriority(low, path, argv)
	if err != nil {
		var errno syscall.Errno
		errors.As(err, &errno)
		fmt.Fprintf(events, "failed %d\n", int(errno))
		return 0
	}
	fmt.Fprintf(events, "started %d\n", pid)
	ended := make(chan int, 1)
	go reapChildren(pid, ended)
	var stopped []gateProc
	resume := func(again syscall.Signal) {
		continueProcs(stopped, again)
		stopped = nil
	}
	for {
		select {
		case code := <-ended:
			resume(0) // what a command killed during a pause leaves goes on
			fmt.Fprintf(events, "exit %d\n", code)
			return 0
		case o, ok := <-orders:
			if !ok {
				endTree(os.Getpid())
				return 1
			}
			word, rest, _ := strings.Cut(o, " ")
			switch word {
			case "pause":
				if len(stopped) == 0 {
					stopped = freezeTree(os.Getpid(), false)
				}
				fmt.Fprintln(events, "paused")
			case "resume":
				resume(0)
			case "interrupted":
				n, _ := strconv.Atoi(rest)
				resume(lostWhileStopped(syscall.Signal(n)))
			case "signal":
				resume(0)
				if n, err := strconv.Atoi(rest); err == nil {
					_ = syscall.Kill(pid, syscall.Signal(n))
				}
			}
		}
	}
}

// reapChildren collects every child, on Linux the orphans handed to the guard
// too, and reports the command's status.
func reapChildren(pid int, ended chan<- int) {
	for {
		var ws syscall.WaitStatus
		got, err := syscall.Wait4(-1, &ws, 0, nil)
		switch {
		case err == syscall.ECHILD:
			time.Sleep(20 * time.Millisecond)
		case err == nil && got == pid && ws.Signaled():
			ended <- gateExitSignalBase + int(ws.Signal())
		case err == nil && got == pid:
			ended <- ws.ExitStatus()
		}
	}
}

// gateProc is one process: its state is 'T' when stopped, 'Z' when it only
// waits to be collected. start tells two processes with one PID apart.
type gateProc struct {
	pid, ppid int
	state     byte
	start     uint64
}

// treeOf lists the processes under root, with root unless it is this process.
func treeOf(procs []gateProc, root int) []gateProc {
	children := map[int][]gateProc{}
	var out []gateProc
	for _, p := range procs {
		if p.pid == root && root != os.Getpid() {
			out = append(out, p)
		}
		children[p.ppid] = append(children[p.ppid], p)
	}
	seen := map[int]bool{root: true}
	for next := []int{root}; len(next) > 0; next = next[1:] {
		for _, p := range children[next[0]] {
			if !seen[p.pid] {
				seen[p.pid] = true
				out = append(out, p)
				next = append(next, p.pid)
			}
		}
	}
	return out
}

// freezeWait is well under guardPauseWait: signals for the command wait
// meanwhile.
const freezeWait = 2 * time.Second

// freezeTree stops every process under root and returns the ones it stopped;
// without all, one already stopped is left out, being somebody else's to
// continue. It looks again until a look finds everything at rest, since a
// process may fork just before it stops, and gives up after a while on one
// that does not, as one waiting for a busy disk.
func freezeTree(root int, all bool) []gateProc {
	var stopped []gateProc
	until := time.Now().Add(freezeWait)
	seen := map[int]bool{}
	for range 100 {
		rest := true
		for _, p := range treeOf(gateProcs(), root) {
			if p.state == 'Z' {
				continue
			}
			rest = rest && p.state == 'T'
			if seen[p.pid] {
				continue
			}
			seen[p.pid] = true
			if (all || p.state != 'T') && syscall.Kill(p.pid, syscall.SIGSTOP) == nil {
				stopped = append(stopped, p)
			}
		}
		if rest || time.Now().After(until) {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	return stopped
}

// lostWhileStopped is sig where a stopped process may never get it, else 0.
// macOS keeps a signal sent to a stopped process with several threads, such as
// a Go program, on a thread that then does not wake for it: Ctrl-C would only
// end the pause.
func lostWhileStopped(sig syscall.Signal) syscall.Signal {
	if runtime.GOOS == "darwin" {
		return sig
	}
	return 0
}

// continueProcs lets go on the processes a pause stopped and which are still
// the same. again, unless 0, is a signal the terminal gave its group meanwhile:
// each process of that group gets it once more at once, while the first is
// still pending, so that the two count as one. Later it would be a second
// Ctrl-C, which many programs take as an order to quit without cleaning up.
func continueProcs(stopped []gateProc, again syscall.Signal) {
	if len(stopped) == 0 {
		return
	}
	now := map[int]uint64{}
	for _, p := range gateProcs() {
		now[p.pid] = p.start
	}
	for _, p := range stopped {
		if start, ok := now[p.pid]; ok && start == p.start {
			group, err := syscall.Getpgid(p.pid)
			_ = syscall.Kill(p.pid, syscall.SIGCONT)
			if again != 0 && err == nil && group == syscall.Getpgrp() {
				_ = syscall.Kill(p.pid, again)
			}
		}
	}
}

// endTree kills every process under root, and root itself when it is not this
// process, until none is left. They are all stopped first: a process killed
// while another still forks leaves the new one without a parent to find it by.
func endTree(root int) {
	unread := 0
	for wait := 5 * time.Millisecond; ; wait = min(wait*2, 500*time.Millisecond) {
		freezeTree(root, true)
		procs := gateProcs()
		if len(procs) == 0 { // not even this one: the list could not be read
			if unread++; unread > 20 {
				return
			}
			time.Sleep(wait)
			continue
		}
		live := false
		// The deepest first: one that forks once more still has its parents.
		tree := treeOf(procs, root)
		slices.Reverse(tree)
		for _, p := range tree {
			if p.state != 'Z' {
				live = true
				_ = syscall.Kill(p.pid, syscall.SIGKILL)
			}
		}
		if !live {
			return
		}
		time.Sleep(wait)
	}
}

// gateHasAncestor reports whether pid is above this process.
func gateHasAncestor(pid int) bool {
	parent := map[int]int{}
	for _, p := range gateProcs() {
		parent[p.pid] = p.ppid
	}
	at := os.Getppid()
	for hops := 0; at > 1 && hops < 256; hops++ {
		if at == pid {
			return true
		}
		at = parent[at]
	}
	return false
}

// runNested replaces this process with the command: nothing of the gate stays
// between it and its caller.
func runNested(s gateSpec) error { return syscall.Exec(s.path, s.argv, s.vars) }

// gateOrphaned reports whether no shell could continue this process.
func gateOrphaned() bool { return orphanedGroup(gateProcs(), unix.Getpgid, unix.Getsid) }

// orphanedGroup reports whether no process of this one's group has a parent in
// another group of the same session, which is what could continue the group.
func orphanedGroup(procs []gateProc, groupOf, sessionOf func(int) (int, error)) bool {
	group, _ := groupOf(0)
	session, _ := sessionOf(0)
	for _, p := range procs {
		if p.state == 'Z' {
			continue
		}
		if g, err := groupOf(p.pid); err != nil || g != group {
			continue
		}
		g, err := groupOf(p.ppid)
		s, err2 := sessionOf(p.ppid)
		if err == nil && err2 == nil && g != group && s == session {
			return false
		}
	}
	return true
}
