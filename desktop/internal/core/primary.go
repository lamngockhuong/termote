package core

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"net"
	"os"
	"strings"
	"time"
)

// One copy of the app runs per config dir: the primary, which holds
// primary.lock exclusively for its whole life and listens on the instance
// channel (a Unix socket, a named pipe on Windows: primary_unix.go,
// primary_windows.go). Another launch takes no lock it keeps: it asks the
// primary to show its main window, over that channel, and ends. The Store's
// copy and a zip or setup install's have config dirs of their own, so each
// is a primary of its own.
//
// The channel carries one line and nothing else of the launch: no path,
// environment variable or other argument. Either the fixed show line, or an
// open line with the query of a deep link the launch was given, checked and
// written again by the sender (DeepLink.Query), and checked again here. The
// primary answers an open at once (instanceOpenOK) and keeps its link for
// the app, which opens it later: nothing slow runs while the channel
// waits. A copy that quits answers busy, and the launch tries again. A copy
// from before deep links closes the connection on an open line without a
// word: the launch then sends the show line, so the window still shows.
// The fixed dump line (termote-desktop --dump) asks for a goroutine dump:
// the answer carries the base name the primary chose, nothing of the
// sender's reaches a path. A copy from before dumps closes it without a
// word.
//
// An update hands over through the same lock: the old copy lets go of
// primary.lock and closes the channel with running.lock (ReleaseRunning),
// before it starts the new copy, which waits for the lock (it has the
// update's nonce). A launch without a nonce that finds primary.lock free
// while another process holds self-update.lock is in the middle of that
// handover: it lets the lock go again and waits for the new copy, which it
// then asks to show its window.

const (
	primaryLockName  = "primary.lock"
	instanceSockName = "instance.sock"
	// instancePipeFile names the pipe the primary listens on when the usual
	// name was taken (Windows).
	instancePipeFile = "instance.pipe"
	// instanceShowLine asks the primary to show its main window.
	instanceShowLine = "termote-desktop/1 show"
	instanceOK       = "ok"
	// instanceOpenPrefix starts a line asking to open a deep link: its
	// query follows. instanceOpenOK takes it; instanceBusy refuses it for
	// now (the copy quits).
	instanceOpenPrefix = "termote-desktop/1 open "
	instanceOpenOK     = "ok open"
	instanceBusy       = "busy"
	// instanceDumpLine asks the primary for a goroutine dump (dump.go); it
	// answers instanceDumpOK and the dump's base name, instanceBusy while
	// one is written, instanceTooFast right after one, or
	// instanceDumpFailed.
	instanceDumpLine   = "termote-desktop/1 dump"
	instanceDumpOK     = "ok dump "
	instanceTooFast    = "too-fast"
	instanceDumpFailed = "failed"
	// instanceMaxConns bounds the connections answered at once; one more
	// has instanceBusyWait to send its line, and as long to be answered
	// busy.
	instanceMaxConns = 16
	instanceBusyWait = 100 * time.Millisecond
	// instanceMaxLine bounds what the primary reads of a connection.
	instanceMaxLine = 2048
	// instanceShowGap is the least time between two windows shown.
	instanceShowGap = 250 * time.Millisecond
)

// instanceIOWait bounds a connection, on either side; tests shorten it.
var instanceIOWait = 2 * time.Second

// instanceDumpWait bounds a dump line's connection, on either side: the
// dump is written before the answer. Tests shorten it.
var instanceDumpWait = 10 * time.Second

// ClaimResult is what a starting copy does after Claim.
type ClaimResult int

const (
	// ClaimPrimary: this copy runs; it holds primary.lock.
	ClaimPrimary ClaimResult = iota
	// ClaimShown: the running copy showed its window; this one ends.
	ClaimShown
	// ClaimNoAnswer: a copy holds primary.lock but never answered; this one
	// tells the user and ends (never a second copy side by side).
	ClaimNoAnswer
	// ClaimLate: the new copy of an update never got the lock; it ends, and
	// the old copy gives up on it as on one that did not come up.
	ClaimLate
	// ClaimRunning: a launch at login (ClaimQuiet) found a copy running; it
	// ends without showing that copy's window or telling anything.
	ClaimRunning
)

// claimWaits are Claim's times; tests shorten them.
var claimWaits = struct {
	// nonce: how long the new copy of an update waits for the lock.
	nonce time.Duration
	// answer: how long a launch tries the lock and the channel.
	answer time.Duration
	// handover: how long a launch waits through an update's handover.
	handover time.Duration
	poll     time.Duration
}{10 * time.Second, 5 * time.Second, 15 * time.Second, 100 * time.Millisecond}

var (
	// errNoPrimary is a channel no primary listens on.
	errNoPrimary = errors.New("no primary copy answers")
	// errBusy: the primary quits, and asks the launch to try again.
	errBusy = errors.New("the primary copy is busy")
	// errNoOpen: the primary closed an open line without a word (a copy
	// from before deep links).
	errNoOpen = errors.New("the primary copy does not open links")
)

// Claim makes this copy the primary, or has the running primary show its
// window. nonce is the update's, "" for a launch of the user's.
func (l *InstanceLock) Claim(nonce string) ClaimResult { return l.claim(nonce, "") }

// ClaimLink is Claim for a launch with a deep link, whose query (checked,
// DeepLink.Query) goes to the running primary: ClaimShown once it took the
// link, or, from a copy that does not open links, once it showed its
// window. A primary that stays busy past the handover's time is asked to
// show its window only, and the link is dropped.
func (l *InstanceLock) ClaimLink(query string) ClaimResult { return l.claim("", query) }

func (l *InstanceLock) claim(nonce, open string) ClaimResult {
	start := time.Now()
	if nonce != "" {
		for {
			if l.takePrimary() == nil {
				return ClaimPrimary
			}
			if time.Since(start) > claimWaits.nonce {
				log.Printf("instance: the lock stayed held for %s: ending", claimWaits.nonce)
				return ClaimLate
			}
			time.Sleep(claimWaits.poll)
		}
	}
	wait := claimWaits.answer
	for {
		if l.takePrimary() == nil {
			if !l.updateHeld() || time.Since(start) > claimWaits.handover {
				return ClaimPrimary
			}
			// An update hands over: its new copy gets the lock.
			l.dropPrimary()
			wait = claimWaits.handover
		} else if err := sendLaunch(l.dir, open); err == nil {
			return ClaimShown
		} else if errors.Is(err, errBusy) {
			// It quits, maybe for an update: its new copy takes the link.
			wait = claimWaits.handover
		}
		if time.Since(start) > wait {
			if open != "" && sendShow(l.dir) == nil {
				log.Printf("instance: the running copy stayed busy: the link was dropped")
				return ClaimShown
			}
			return ClaimNoAnswer
		}
		time.Sleep(claimWaits.poll)
	}
}

// ClaimQuiet is Claim for the OS's launch at login: when a copy holds the
// lock (or an update hands over to its new copy), this one ends at once,
// asks no window to show and shows no dialog. With an update's nonce it is
// Claim.
func (l *InstanceLock) ClaimQuiet(nonce string) ClaimResult {
	if nonce != "" {
		return l.Claim(nonce)
	}
	start := time.Now()
	for {
		if l.takePrimary() != nil {
			return ClaimRunning
		}
		if !l.updateHeld() || time.Since(start) > claimWaits.handover {
			return ClaimPrimary
		}
		// An update hands over: its new copy gets the lock, and runs.
		l.dropPrimary()
		time.Sleep(claimWaits.poll)
	}
}

// takePrimary takes primary.lock without waiting.
func (l *InstanceLock) takePrimary() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.prim != nil {
		return nil
	}
	f, err := openLockFile(l.dir, primaryLockName)
	if err != nil {
		return err
	}
	if err := lockFile(f, true); err != nil {
		f.Close()
		return errLocked
	}
	l.prim = f
	return nil
}

// dropPrimary closes the channel and lets go of primary.lock.
func (l *InstanceLock) dropPrimary() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.dropPrimaryLocked()
}

// dropPrimaryLocked is dropPrimary with l.mu held: the channel closes
// before the lock goes, so a newer primary never finds this one's.
func (l *InstanceLock) dropPrimaryLocked() {
	if l.ln != nil {
		l.ln.Close()
		l.ln = nil
	}
	if l.lnDone != nil {
		l.lnDone()
		l.lnDone = nil
	}
	if l.prim != nil {
		_ = unlockFile(l.prim)
		l.prim.Close()
		l.prim = nil
	}
}

// updateHeld reports whether another process holds self-update.lock.
func (l *InstanceLock) updateHeld() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.upd != nil {
		return false
	}
	switch err := l.takeUpdate(); {
	case err == nil:
		l.dropUpdate()
		return false
	case errors.Is(err, errLocked):
		return true
	default:
		return false
	}
}

// ServeShow listens on the instance channel, which only this user can open,
// and runs onShow for each launch that asks (at most once every
// instanceShowGap), one launch at a time, until ReleaseRunning or Close.
// A launch is answered only when onShow takes it (true): one this copy
// refuses (it quits) tries again, and runs once this copy is gone. Only the
// primary listens: an error when this copy is not it. Open lines are
// dropped as any other line (ServeOpen takes them).
func (l *InstanceLock) ServeShow(onShow func() bool) error { return l.ServeOpen(onShow, nil) }

// SetDump has the channel answer a dump line (termote-desktop --dump) with
// what onDump returns: the base name of the dump written, or ErrDumpBusy,
// ErrDumpTooFast or another error. Without it a dump line is dropped as any
// other. It takes effect at ServeOpen.
func (l *InstanceLock) SetDump(onDump func() (string, error)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.onDump = onDump
}

// ServeOpen is ServeShow that also takes deep links: onOpen runs with each
// link a launch sends, checked again, and with show false when a window was
// shown less than instanceShowGap before (the link still opens: only the
// window is not brought forward again). It must not wait: shows and links
// are answered one at a time. false (the copy quits) answers busy.
//
// Each connection is answered on its own goroutine (at most
// instanceMaxConns at once): a dump line never waits for a show stuck on a
// hung main thread, and a show or link that waits instanceIOWait for the
// one before it is dropped unanswered.
func (l *InstanceLock) ServeOpen(onShow func() bool, onOpen func(link DeepLink, show bool) bool) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.prim == nil {
		return errors.New("not the primary copy")
	}
	if l.ln != nil {
		return errors.New("already listening")
	}
	ln, done, err := listenInstance(l.dir)
	if err != nil {
		return err
	}
	l.ln, l.lnDone = ln, done
	s := &instanceServer{
		onShow: onShow, onOpen: onOpen, onDump: l.onDump,
		ioWait: instanceIOWait, dumpWait: instanceDumpWait,
		conns: make(chan struct{}, instanceMaxConns), turn: make(chan struct{}, 1),
	}
	l.srv = s
	go s.serve(ln)
	return nil
}

// instanceServer answers the launches of one listener.
type instanceServer struct {
	onShow func() bool
	onOpen func(DeepLink, bool) bool
	onDump func() (string, error)
	// ioWait and dumpWait are instanceIOWait and instanceDumpWait when it
	// started.
	ioWait, dumpWait time.Duration
	// conns holds a slot per connection being answered; turn is held by
	// the show or open answered, and guards last, when the window was last
	// shown.
	conns chan struct{}
	turn  chan struct{}
	last  time.Time
}

func (s *instanceServer) serve(ln net.Listener) {
	for {
		c, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(50 * time.Millisecond)
			continue
		}
		select {
		case s.conns <- struct{}{}:
			go func() {
				defer func() { <-s.conns }()
				s.answer(c)
			}()
		default:
			// More launches at once than any user makes: told to try
			// again, briefly, and closed. Its line is read first: a pipe
			// closed under a sender's write loses the answer (Windows).
			_ = c.SetDeadline(time.Now().Add(instanceBusyWait))
			_, _ = readInstanceLine(c)
			_ = c.SetDeadline(time.Now().Add(instanceBusyWait))
			_, _ = io.WriteString(c, instanceBusy+"\n")
			c.Close()
			log.Printf("instance: dropped a connection: too many at once")
		}
	}
}

// answer reads one line from c, at most instanceMaxLine bytes within
// instanceIOWait, and answers it: a dump line at once, a show or an open
// line in its turn (answerShow), dropped when that turn does not come
// within instanceIOWait.
func (s *instanceServer) answer(c net.Conn) {
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(s.ioWait))
	line, err := readInstanceLine(c)
	if err == nil && line == instanceDumpLine && s.onDump != nil {
		answerDump(c, s.dumpWait, s.onDump)
		return
	}
	wait := time.NewTimer(s.ioWait)
	defer wait.Stop()
	select {
	case s.turn <- struct{}{}:
	case <-wait.C:
		log.Printf("instance: dropped a launch: the one before it is still answered")
		return
	}
	defer func() { <-s.turn }()
	s.last = answerShow(c, line, err, s.last, s.onShow, s.onOpen)
}

// answerDump has onDump write a goroutine dump, and answers with its base
// name, or with why there is none, within wait (the sender's).
func answerDump(c net.Conn, wait time.Duration, onDump func() (string, error)) {
	_ = c.SetDeadline(time.Now().Add(wait))
	name, err := onDump()
	answer := instanceDumpOK + name
	switch {
	case errors.Is(err, ErrDumpBusy):
		answer = instanceBusy
	case errors.Is(err, ErrDumpTooFast):
		answer = instanceTooFast
	case err != nil || !validDumpName(name):
		answer = instanceDumpFailed
	}
	_, _ = io.WriteString(c, answer+"\n")
}

// answerShow answers line, read with err: when it asks to show the window,
// shows it (unless it was shown less than instanceShowGap after last) and
// answers; an open line goes to onOpen (answerOpen). It returns when the
// window was last shown.
func answerShow(c net.Conn, line string, err error, last time.Time, onShow func() bool, onOpen func(DeepLink, bool) bool) time.Time {
	if q, ok := strings.CutPrefix(line, instanceOpenPrefix); err == nil && ok && onOpen != nil {
		return answerOpen(c, last, q, onOpen)
	}
	if err != nil || line != instanceShowLine {
		// Not what a launch sends: dropped, its bytes never logged.
		log.Printf("instance: dropped a connection that did not ask to show")
		return last
	}
	if now := time.Now(); now.Sub(last) >= instanceShowGap {
		if !onShow() {
			return last
		}
		last = now
	}
	_, _ = io.WriteString(c, instanceOK+"\n")
	return last
}

// answerOpen checks the query q of an open line again, hands its link to
// onOpen and answers: instanceOpenOK, or instanceBusy when onOpen refused.
// A query that is not a link's is dropped, unanswered and never logged.
// The gap since last only keeps the window from being brought forward
// again; the link is never dropped for it.
func answerOpen(c net.Conn, last time.Time, q string, onOpen func(DeepLink, bool) bool) time.Time {
	link, ok := ParseDeepLinkQuery(q)
	if !ok {
		log.Printf("instance: dropped a link that is not one the app opens")
		return last
	}
	now := time.Now()
	show := now.Sub(last) >= instanceShowGap
	if !onOpen(link, show) {
		_, _ = io.WriteString(c, instanceBusy+"\n")
		return last
	}
	if show {
		last = now
	}
	_, _ = io.WriteString(c, instanceOpenOK+"\n")
	return last
}

// readInstanceLine reads one line of at most instanceMaxLine bytes, its
// newline included.
func readInstanceLine(r io.Reader) (string, error) {
	line, err := bufio.NewReader(io.LimitReader(r, instanceMaxLine)).ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(line, "\n"), nil
}

// sendLaunch asks the primary of dir to open the link of query, or to show
// its window when query is "". A primary that closes an open line without a
// word is a copy from before deep links: it is asked to show its window.
func sendLaunch(dir, query string) error {
	if query == "" {
		return sendShow(dir)
	}
	err := sendOpen(dir, query)
	if errors.Is(err, errNoOpen) {
		log.Printf("instance: the running copy does not open links: its window is shown")
		return sendShow(dir)
	}
	return err
}

// sendOpen sends the primary of dir an open line with query: nil once it
// answered instanceOpenOK, errBusy when it quits, errNoOpen when it closed
// the connection without a word.
func sendOpen(dir, query string) error {
	c, err := dialInstance(dir)
	if err != nil {
		return errNoPrimary
	}
	defer c.Close()
	allowForeground(c)
	_ = c.SetDeadline(time.Now().Add(instanceIOWait))
	if _, err := io.WriteString(c, instanceOpenPrefix+query+"\n"); err != nil {
		return errNoOpen
	}
	line, err := readInstanceLine(c)
	switch {
	case err != nil:
		// Closed (or cut at its time) without an answer.
		return errNoOpen
	case line == instanceOpenOK:
		return nil
	case line == instanceBusy:
		return errBusy
	}
	return errNoPrimary
}

// SendLink hands the link of query to the primary of dir, trying again while
// it is busy, for at most the handover's time: what a copy that quits for
// its update does with a link it got meanwhile (macOS), so its new copy
// opens it. A primary that closes also cuts, without a word, a connection
// it had not accepted yet: only one that does so twice in a row is a copy
// that does not open links.
func SendLink(dir, query string) error {
	start := time.Now()
	cut := false
	for {
		err := sendOpen(dir, query)
		noOpen := errors.Is(err, errNoOpen)
		if err == nil || noOpen && cut || time.Since(start) > claimWaits.handover {
			return err
		}
		cut = noOpen
		time.Sleep(claimWaits.poll)
	}
}

// sendShow asks the primary of dir to show its window.
func sendShow(dir string) error {
	c, err := dialInstance(dir)
	if err != nil {
		return errNoPrimary
	}
	defer c.Close()
	allowForeground(c)
	_ = c.SetDeadline(time.Now().Add(instanceIOWait))
	if _, err := io.WriteString(c, instanceShowLine+"\n"); err != nil {
		return err
	}
	line, err := readInstanceLine(c)
	if err != nil {
		return err
	}
	if line != instanceOK {
		return errNoPrimary
	}
	return nil
}

var (
	// errDumpOld: the primary closed the dump line without a word (a copy
	// from before dumps).
	errDumpOld = errors.New("the running copy does not write goroutine dumps")
	// errDumpNoAnswer: the primary did not answer within instanceDumpWait,
	// or cut the connection.
	errDumpNoAnswer = errors.New("the running copy did not answer")
	// errDumpFailed: the primary could not write the dump.
	errDumpFailed = errors.New("the running copy could not write a goroutine dump")
)

// SendDump asks the primary of dir for a goroutine dump and returns its
// base name: errNoPrimary when no copy runs, ErrDumpBusy or ErrDumpTooFast
// as the primary answered, errDumpOld from a copy from before dumps.
func SendDump(dir string) (string, error) {
	c, err := dialInstance(dir)
	if err != nil {
		return "", errNoPrimary
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(instanceDumpWait))
	// A write that fails leaves nothing to read: the read says why.
	_, _ = io.WriteString(c, instanceDumpLine+"\n")
	line, err := readInstanceLine(c)
	switch {
	case errors.Is(err, io.EOF):
		// Closed without a word, as a copy from before dumps does.
		return "", errDumpOld
	case err != nil:
		// Its time ran out, or the connection was cut (too many at once,
		// the copy quits).
		return "", errDumpNoAnswer
	case line == instanceBusy:
		return "", ErrDumpBusy
	case line == instanceTooFast:
		return "", ErrDumpTooFast
	}
	if name, ok := strings.CutPrefix(line, instanceDumpOK); ok && validDumpName(name) {
		return name, nil
	}
	return "", errDumpFailed
}

// instanceHash names dir's channel outside it: the first 16 hex digits of
// its SHA-256.
func instanceHash(dir string) string {
	sum := sha256.Sum256([]byte(dir))
	return hex.EncodeToString(sum[:8])
}

// lockedRemove removes path, a file of the channel's, only while this copy
// holds primary.lock (callers do).
func lockedRemove(path string) {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("instance: cannot remove an old channel file: %v", ErrKind(err))
	}
}
