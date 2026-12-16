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
	// instanceMaxLine bounds what the primary reads of a connection.
	instanceMaxLine = 2048
	// instanceShowGap is the least time between two windows shown.
	instanceShowGap = 250 * time.Millisecond
)

// instanceIOWait bounds a connection, on either side; tests shorten it.
var instanceIOWait = 2 * time.Second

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
// instanceShowGap), one connection at a time, until ReleaseRunning or Close.
// A launch is answered only when onShow takes it (true): one this copy
// refuses (it quits) tries again, and runs once this copy is gone. Only the
// primary listens: an error when this copy is not it. Open lines are
// dropped as any other line (ServeOpen takes them).
func (l *InstanceLock) ServeShow(onShow func() bool) error { return l.ServeOpen(onShow, nil) }

// ServeOpen is ServeShow that also takes deep links: onOpen runs with each
// link a launch sends, checked again, and with show false when a window was
// shown less than instanceShowGap before (the link still opens: only the
// window is not brought forward again). It must not wait: the channel
// answers one launch at a time. false (the copy quits) answers busy.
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
	go serveShow(ln, onShow, onOpen)
	return nil
}

func serveShow(ln net.Listener, onShow func() bool, onOpen func(DeepLink, bool) bool) {
	var last time.Time
	for {
		c, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(50 * time.Millisecond)
			continue
		}
		last = answerShow(c, last, onShow, onOpen)
	}
}

// answerShow reads one line from c, at most instanceMaxLine bytes within
// instanceIOWait, and when it asks to show the window, shows it (unless it
// was shown less than instanceShowGap after last) and answers; an open
// line goes to onOpen (answerOpen). It returns when the window was last
// shown.
func answerShow(c net.Conn, last time.Time, onShow func() bool, onOpen func(DeepLink, bool) bool) time.Time {
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(instanceIOWait))
	line, err := readInstanceLine(c)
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
// opens it.
func SendLink(dir, query string) error {
	start := time.Now()
	for {
		err := sendOpen(dir, query)
		if err == nil || errors.Is(err, errNoOpen) || time.Since(start) > claimWaits.handover {
			return err
		}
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
