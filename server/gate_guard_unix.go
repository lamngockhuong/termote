//go:build linux || darwin

package main

import (
	"bufio"
	"cmp"
	"context"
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

// inheritedFiles reads what inheritFiles gave, at least two; the command gets
// none of them.
func inheritedFiles(numbers string) (files []uintptr, ok bool) {
	for _, n := range strings.Split(numbers, ",") {
		fd, err := strconv.Atoi(n)
		if err != nil || fd < guardFirstFile {
			return nil, false
		}
		syscall.CloseOnExec(fd)
		files = append(files, uintptr(fd))
	}
	return files, len(files) >= 2
}

// extraFiles passes files to a new process at the same high numbers without a
// copy in this one: the server starts other programs meanwhile, which would
// inherit such a copy and keep a slot, or the guard's files, open for as long
// as they run.
func extraFiles(files []*os.File) (numbers string, extra []*os.File) {
	extra = append(make([]*os.File, guardFirstFile-3), files...) // from 3 on; nil is closed
	list := make([]string, len(files))
	for i := range files {
		list[i] = strconv.Itoa(guardFirstFile + i)
	}
	return strings.Join(list, ","), extra
}

// guardStartWait is how long a start whose caller gave up may still take: a
// command that has just begun is then ended the way any other is. A variable for
// tests.
var guardStartWait = 2 * time.Second

// guardedChild is the gate's side.
type guardedChild struct {
	cmd    *exec.Cmd // the guard
	group  checkGroup
	mu     sync.Mutex
	orders *os.File  // nil once the guard has ended
	paused chan bool // answers an order to pause: whether it stopped
	ended  chan gateExit
	// kept gives, once, how the command of a check ended when something of it
	// does not end: the guard stays, and with it the slot, until that has.
	kept chan gateExit
}

// startGateChild starts the guard and, through it, the command. It returns
// once the command runs or has failed to start. When ctx ends before that and
// the guard does not get on, nothing of it is left and ctx's error comes back.
func startGateChild(ctx context.Context, s gateSpec) (gateChild, error) {
	g, err := startGuard(ctx, s)
	if err != nil {
		return nil, err
	}
	return g, nil
}

func startGuard(ctx context.Context, s gateSpec) (*guardedChild, error) {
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
	shared := append([]*os.File{ordersOut, eventsIn}, s.locks...)
	var files string
	var extra []*os.File
	closeFiles := func() {}
	if s.out != nil {
		files, extra = extraFiles(shared)
	} else if files, closeFiles, err = inheritFiles(shared); err != nil {
		for _, f := range []*os.File{ordersOut, ordersIn, eventsOut, eventsIn} {
			f.Close()
		}
		return nil, errGateGuard{err}
	}
	cmd := exec.Command(s.exe, append([]string{"gate", "guard", files, priority, "--", s.path}, s.argv...)...)
	cmd.Env = s.vars
	if s.out != nil {
		cmd.Stdout, cmd.Stderr, cmd.Dir, cmd.ExtraFiles = s.out, s.out, s.dir, extra
		cmd.SysProcAttr = setupSysProcAttr()
		// A process left behind with the output open would hold Wait.
		cmd.WaitDelay = time.Second
	} else {
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	}
	err = cmd.Start()
	closeFiles()
	ordersOut.Close()
	eventsIn.Close()
	if err != nil {
		ordersIn.Close()
		eventsOut.Close()
		return nil, errGateGuard{err}
	}
	g := &guardedChild{cmd: cmd, group: guardGroup(cmd.Process.Pid), orders: ordersIn, paused: make(chan bool, 1), ended: make(chan gateExit, 1), kept: make(chan gateExit, 1)}
	started := make(chan error, 1)
	go g.follow(eventsOut, started, s.known)
	g.order("hold")
	select {
	case err = <-started:
	case <-ctx.Done():
		select {
		case err = <-started:
		case <-time.After(guardStartWait):
			// It hangs. What it holds may have begun without a word of it.
			g.giveUp(started)
			if s.out != nil {
				g.group.kill(cmd)
			}
			return nil, ctx.Err()
		}
	}
	if err != nil {
		return nil, err
	}
	return g, nil
}

// end ends a guard that hangs, with every process below it: while it is there,
// those whose parent has ended are found below it too. follow then ends what is
// left of the command, and only after that tells.
func (g *guardedChild) end() {
	endTree(g.group.guard)
	_ = g.cmd.Process.Kill() // this process's own child, also when nobody can look it up
}

// giveUp ends a guard whose start nobody waits for any more, and returns once
// follow has ended the command too, which may have started just now.
func (g *guardedChild) giveUp(started <-chan error) {
	g.end()
	if <-started == nil {
		<-g.ended
	}
}

// follow reads the guard's events until it ends. Once known has the command's
// process it lets that run.
func (g *guardedChild) follow(events *os.File, started chan<- error, known func(gateChild)) {
	defer events.Close()
	var command gateProc // told before it may run
	running := false
	var failed error
	var end *gateExit
	for sc := bufio.NewScanner(events); sc.Scan(); {
		word, rest, _ := strings.Cut(sc.Text(), " ")
		n, _ := strconv.Atoi(rest)
		switch word {
		case "held":
			_, _ = fmt.Sscan(rest, &command.pid, &command.start)
			if known != nil {
				known(g)
			}
			g.order("run")
		case "started":
			running = true
			started <- nil
		case "unheld":
			failed = errGateGuard{syscall.Errno(n)}
		case "unknown":
			failed = errGateGuard{errors.New("the system does not tell when it began")}
		case "failed":
			failed = syscall.Errno(n)
		case "paused", "unpaused":
			select {
			case g.paused <- word == "paused":
			default:
			}
		case "kept":
			g.kept <- gateExit{code: n}
		case "exit":
			end = &gateExit{code: n}
		}
	}
	_ = g.cmd.Wait()
	g.mu.Lock()
	g.orders.Close()
	g.orders = nil
	g.mu.Unlock()
	switch {
	case failed != nil:
		started <- failed
	case !running:
		endTree(command) // it may just have begun
		started <- errors.New("the process that starts it ended early")
	case end != nil:
		g.ended <- *end
	default:
		// Somebody killed the guard. The slot is still this gate's, and is
		// not free before the command is gone.
		endTree(command)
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
	case stopped := <-g.paused:
		if stopped {
			return nil
		}
	case <-time.After(guardPauseWait):
		g.order("resume")
	}
	return errors.New("the command did not stop")
}

func (g *guardedChild) resume()               { g.order("resume") }
func (g *guardedChild) done() <-chan gateExit { return g.ended }

// runGateGuard is `termote gate guard <files> <low|normal> -- <path> <argv>...`,
// files being the numbers of the orders, the events and the locks.
func runGateGuard(args []string) int {
	if len(args) < 5 || args[2] != "--" {
		return 2
	}
	files, ok := inheritedFiles(args[0])
	if !ok {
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

const (
	// guardRetry is how long the guard waits to try again to let a paused
	// command go on, guardRetries how often once the command has ended.
	guardRetry   = 50 * time.Millisecond
	guardRetries = 20
)

// Variables for tests.
var (
	gateProcs   = listProcs
	gateProcNow = lookProc
	guardHold   = holdCommand
)

// heldCommand is a process that waits to become the command: this program,
// started in the command's place. Killed at any point, the guard leaves either
// one that ends by itself or a command the gate knows.
type heldCommand struct {
	pid    int
	goOn   io.WriteCloser // one byte lets it run, closing alone ends it
	failed *os.File       // why it could not run the command; empty if it does
}

func holdCommand(low bool, path string, argv []string) (heldCommand, error) {
	wait, goOn, err := os.Pipe()
	if err != nil {
		return heldCommand{}, err
	}
	defer wait.Close()
	failed, tell, err := os.Pipe()
	if err != nil {
		goOn.Close()
		return heldCommand{}, err
	}
	defer tell.Close()
	pid := 0
	files, closeFiles, err := inheritFiles([]*os.File{wait, tell})
	if err == nil {
		path, argv = commandLine(low, path, argv)
		pid, err = startAtPriority(low, os.Args[0], append([]string{os.Args[0], "gate", "held", files, "--", path}, argv...))
		closeFiles()
	}
	if err != nil {
		goOn.Close()
		failed.Close()
	}
	return heldCommand{pid: pid, goOn: goOn, failed: failed}, err
}

// run lets the command run and tells once: 0 when it does, or has ended before
// it could, else the error number.
func (h heldCommand) run() <-chan int {
	_, _ = h.goOn.Write([]byte{'\n'})
	h.goOn.Close()
	began := make(chan int, 1)
	go func() {
		b, _ := io.ReadAll(h.failed)
		h.failed.Close()
		errno, _ := strconv.Atoi(string(b))
		began <- errno
	}()
	return began
}

// drop ends the held process, which has run nothing.
func (h heldCommand) drop() {
	h.goOn.Close()
	h.failed.Close()
	_, _ = syscall.Wait4(h.pid, nil, 0, nil)
}

// runGateHeld is `termote gate held <files> -- <path> <argv>...`, files being
// the numbers of heldCommand's two. It becomes the command, with its own PID,
// parent, group and standard files, once the guard says so.
func runGateHeld(args []string) int {
	if len(args) < 4 || args[1] != "--" {
		return 2
	}
	files, ok := inheritedFiles(args[0])
	if !ok {
		return 2
	}
	if n, _ := os.NewFile(files[0], "go on").Read(make([]byte, 1)); n == 0 {
		return 1 // the guard is gone
	}
	var errno syscall.Errno
	errors.As(syscall.Exec(args[2], args[3:], os.Environ()), &errno)
	_, _ = io.WriteString(os.NewFile(files[1], "failed"), strconv.Itoa(int(errno)))
	return 1
}

// guardCommand holds the command's process once the gate says so, lets it run
// when the gate knows it, and follows the gate's orders until the command ends,
// or the gate does.
func guardCommand(in io.Reader, events io.Writer, low bool, path string, argv []string) int {
	orders := make(chan string)
	go func() {
		for sc := bufio.NewScanner(in); sc.Scan(); {
			orders <- sc.Text()
		}
		close(orders)
	}()
	if <-orders != "hold" {
		return 1 // the gate is already gone
	}
	held, err := guardHold(low, path, argv)
	if err != nil {
		var errno syscall.Errno
		errors.As(err, &errno)
		fmt.Fprintf(events, "unheld %d\n", int(errno))
		return 0
	}
	// The gate knows the command before it runs, so it can end it should this
	// process be killed. Not collected yet, the PID is still the command's.
	command, _ := gateProcNow(held.pid)
	for i := 0; i < guardRetries && command.start == 0; i++ {
		time.Sleep(guardRetry)
		command, _ = gateProcNow(held.pid)
	}
	if command.start == 0 {
		held.drop()
		fmt.Fprintln(events, "unknown")
		return 0
	}
	if _, err := fmt.Fprintf(events, "held %d %d\n", command.pid, command.start); err != nil {
		held.drop() // the gate is gone
		return 1
	}
	// A signal of the user's that could not be given yet, as the command does
	// not run or could not be looked up, is not lost: it is tried again.
	var unsent []syscall.Signal
	keep := func(number string) {
		if n, err := strconv.Atoi(number); err == nil {
			unsent = append(unsent, syscall.Signal(n))
		}
	}
	for released := false; !released; {
		o, ok := <-orders
		if !ok {
			held.drop() // the gate is gone
			return 1
		}
		if number, ok := strings.CutPrefix(o, "signal "); ok {
			keep(number)
		}
		released = o == "run"
	}
	began := held.run()
	exited := make(chan int, 1)
	go reapChildren(held.pid, exited)
	var ended chan int // exited, once the gate was told that the command began
	self := gateProc{pid: os.Getpid()}
	// Leading a group of its own it guards a check, of which nothing goes on.
	leads := syscall.Getpgrp() == self.pid
	// What a pause stopped is kept until it goes on, and asked for again while
	// it cannot be looked up. lost is the signal to repeat.
	var stopped []gateProc
	var lost syscall.Signal
	var retry <-chan time.Time
	resume := func(again syscall.Signal) {
		lost = cmp.Or(again, lost)
		stopped, retry = continueProcs(stopped, lost), nil
		if len(stopped) > 0 {
			retry = time.After(guardRetry)
		} else {
			lost = 0
		}
	}
	send := func() {
		if began != nil {
			return
		}
		for ; len(unsent) > 0; unsent = unsent[1:] {
			if _, known := command.signal(unsent[0]); !known {
				retry = cmp.Or(retry, time.After(guardRetry))
				return
			}
		}
	}
	// tell says after wait, with the command's status, that some of a check does
	// not end: whoever waits for it goes on, and this process stays.
	tell := func(wait time.Duration, code int) *time.Timer {
		return time.AfterFunc(wait, func() { fmt.Fprintf(events, "kept %d\n", code) })
	}
	for {
		select {
		case errno := <-began:
			if errno != 0 {
				fmt.Fprintf(events, "failed %d\n", errno)
				return 0
			}
			fmt.Fprintln(events, "started")
			began, ended = nil, exited
			send()
		case code := <-ended:
			resume(0) // what a command killed during a pause leaves goes on
			for i := 0; i < guardRetries && len(stopped) > 0; i++ {
				time.Sleep(guardRetry)
				resume(0)
			}
			if leads {
				late := tell(2*setupKillWait, code)
				endOwnGroup(setupKillWait)
				late.Stop()
			}
			fmt.Fprintf(events, "exit %d\n", code)
			return 0
		case <-retry:
			resume(0)
			send()
		case o, ok := <-orders:
			if !ok {
				if leads {
					defer tell(setupKillWait, gateExitSignalBase+int(syscall.SIGKILL)).Stop()
				}
				endTree(self)
				if leads {
					endOwnGroup(0)
				}
				return 1
			}
			word, rest, _ := strings.Cut(o, " ")
			switch word {
			case "pause":
				// Looked at afresh, also when some of an earlier pause are
				// still to go on: others may run since, or always did.
				answer := "paused"
				more, whole := freezeTree(self, false)
				for _, p := range more {
					if !slices.ContainsFunc(stopped, p.same) {
						stopped = append(stopped, p)
					}
				}
				retry = nil
				if !whole {
					answer = "unpaused"
					resume(0)
				}
				fmt.Fprintln(events, answer)
			case "resume":
				resume(0)
			case "interrupted":
				n, _ := strconv.Atoi(rest)
				resume(lostWhileStopped(syscall.Signal(n)))
			case "signal":
				resume(0)
				keep(rest)
			}
			send()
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

func (p gateProc) same(q gateProc) bool { return p.pid == q.pid && p.start == q.start }

// signal sends sig unless p has ended, its PID perhaps being another's by now.
// known is false when that could not be found out: then nothing is sent, nor
// when it was not known at the start which process p is.
func (p gateProc) signal(sig syscall.Signal) (sent, known bool) {
	now, known := gateProcNow(p.pid)
	if !known || p.pid <= 0 || p.start == 0 || !now.same(p) {
		return false, known
	}
	return gateKill(p.pid, sig) == nil, true
}

// gateKill is syscall.Kill. A variable for tests.
var gateKill = syscall.Kill

// treeOf lists the processes under root, with root unless it is this process:
// none when root has ended, or when it was started is not known.
func treeOf(procs []gateProc, root gateProc) []gateProc {
	children := map[int][]gateProc{}
	var out []gateProc
	for _, p := range procs {
		if root.start != 0 && p.same(root) {
			out = append(out, p)
		}
		children[p.ppid] = append(children[p.ppid], p)
	}
	if len(out) == 0 && root.pid != os.Getpid() {
		return nil
	}
	seen := map[int]bool{root.pid: true}
	for next := []int{root.pid}; len(next) > 0; next = next[1:] {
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
// process may fork just before it stops, and gives up after a while. whole
// says all of them are stopped. One the kernel holds for a disk ('D', Linux)
// counts too once it was told to stop: it runs nothing more before it does, and
// a busy disk, when there are such, is what a pause is for.
func freezeTree(root gateProc, all bool) (stopped []gateProc, whole bool) {
	until := time.Now().Add(freezeWait)
	seen, told := map[int]bool{}, map[int]bool{}
	for range 100 {
		procs := gateProcs()
		rest := len(procs) > 0 // an empty list could not be read
		whole = rest
		for _, p := range treeOf(procs, root) {
			if p.state == 'Z' {
				continue
			}
			rest = rest && p.state == 'T'
			whole = whole && (p.state == 'T' || p.state == 'D' && told[p.pid])
			if seen[p.pid] {
				continue
			}
			seen[p.pid] = true
			if all || p.state != 'T' {
				if sent, _ := p.signal(syscall.SIGSTOP); sent {
					told[p.pid] = true
					stopped = append(stopped, p)
				}
			}
		}
		if rest || time.Now().After(until) {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	return stopped, whole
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
//
// It returns the ones that could not be looked up, still to continue.
func continueProcs(stopped []gateProc, again syscall.Signal) (left []gateProc) {
	for _, p := range stopped {
		group, err := syscall.Getpgid(p.pid)
		sent, known := p.signal(syscall.SIGCONT)
		if !known {
			left = append(left, p)
		}
		if sent && again != 0 && err == nil && group == syscall.Getpgrp() {
			_ = syscall.Kill(p.pid, again)
		}
	}
	return left
}

// endTree kills every process under root, and root itself when it is not this
// process, until none is left. They are all stopped first: a process killed
// while another still forks leaves the new one without a parent to find it by.
// One it killed counts until it is gone, also when its parent ended first and
// macOS gave it to launchd: a process takes a moment to end on a busy machine.
// It gives up when the processes cannot be listed for some seconds. One that
// takes no signal, such as another user's, it only looks for now and then.
func endTree(root gateProc) {
	unread := 0
	began := time.Now()
	var killed []gateProc
	for wait := 5 * time.Millisecond; ; wait = min(wait*2, 500*time.Millisecond) {
		if time.Since(began) < setupKillWait {
			freezeTree(root, true)
		} else {
			wait = lateEndPoll
		}
		procs := gateProcs()
		if len(procs) == 0 { // not even this one: the list could not be read
			if unread++; unread > 10 {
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
				if sent, _ := p.signal(syscall.SIGKILL); sent && !slices.ContainsFunc(killed, p.same) {
					killed = append(killed, p)
				}
			}
		}
		live = live || slices.ContainsFunc(procs, func(p gateProc) bool {
			return p.state != 'Z' && slices.ContainsFunc(killed, p.same)
		})
		if !live {
			return
		}
		time.Sleep(wait)
	}
}

// lateEndPoll is how often a process that does not end is looked for.
const lateEndPoll = 2 * time.Second

// endOwnGroup ends the other processes of this one's group, which it leads, and
// those below it that only made a group of their own: SIGTERM, then SIGKILL to
// what is still there after wait. One with a session of its own is a daemon on
// purpose and left alone. macOS gives an orphan to another parent, so there one
// that left the group is not found, nor would endTree find the others. It
// returns once none is left, however long that takes, and gives up only when the
// processes cannot be listed for a while.
func endOwnGroup(wait time.Duration) {
	self := os.Getpid()
	session, _ := unix.Getsid(0)
	sig, began := syscall.SIGTERM, time.Now()
	seen, poll := began, 20*time.Millisecond
	for told := map[int]bool{}; time.Since(seen) < wait+setupKillWait; time.Sleep(poll) {
		if time.Since(began) >= wait+setupKillWait {
			poll = lateEndPoll
		}
		if sig == syscall.SIGTERM && time.Since(began) >= wait {
			sig = syscall.SIGKILL
			clear(told)
		}
		procs := gateProcs()
		if len(procs) == 0 { // the list could not be read
			continue
		}
		left := false
		seen = time.Now()
		below := map[int]bool{}
		for _, p := range treeOf(procs, gateProc{pid: self}) {
			s, err := unix.Getsid(p.pid)
			below[p.pid] = err == nil && s == session
		}
		for _, p := range procs {
			// PID 0, which macOS lists for the kernel, is this process to getpgid.
			g, err := syscall.Getpgid(p.pid)
			if p.pid <= 0 || p.pid == self || p.state == 'Z' || err != nil || g != self && !below[p.pid] {
				continue
			}
			left = true
			if !told[p.pid] {
				told[p.pid], _ = p.signal(sig)
			}
		}
		if !left {
			return
		}
	}
}

// gateStartOf tells pid's process apart from a later one with that number: 0
// when it has ended. known is false when that could not be found out.
func gateStartOf(pid int) (start uint64, known bool) {
	p, known := gateProcNow(pid)
	return p.start, known
}

// ended reports whether p is certainly gone; one that only waits to be
// collected is.
func (p gateProc) ended() bool {
	now, known := gateProcNow(p.pid)
	return known && (!now.same(p) || now.state == 'Z')
}

// endGateProcess ends the process known by its PID and start time, and waits
// for it. A PID that is another's by now gets no signal.
func endGateProcess(pid int, start uint64, wait time.Duration) error {
	p := gateProc{pid: pid, start: start}
	if pid <= 0 || start == 0 {
		return errGateUncertain
	}
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL} {
		if _, known := p.signal(sig); !known {
			return errGateUncertain
		}
		for until := time.Now().Add(wait); time.Now().Before(until); time.Sleep(20 * time.Millisecond) {
			if p.ended() {
				return nil
			}
		}
	}
	return errors.New("it does not end")
}

// gateStillParent: an orphan is given another parent at once.
func gateStillParent(int, int) bool { return true }

// gateParents is the parent of every process.
func gateParents() map[int]int {
	out := map[int]int{}
	for _, p := range gateProcs() {
		out[p.pid] = p.ppid
	}
	return out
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
