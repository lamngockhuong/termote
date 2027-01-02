package core

import (
	"bufio"
	"context"
	"errors"
	"io"
	"io/fs"
	"net"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/yamux"
)

// The app reaches its target's server through one long-lived
// `termote desktop-link` (natively, or through wsl.exe for a server inside
// WSL): after a greeting line, the process's stdio carries a yamux session,
// and every connection the app makes is a stream on it, which the link
// joins to the server's desktop socket. Starting a process per connection
// costs about 300 ms on Windows. The CLI finds the port and the socket dir
// and checks who holds the socket's server end, so the app repeats none of
// it.

// linkGreeting starts the line desktop-link writes first, followed by its
// version (desktopGreeting in server/desktop_socket.go).
const linkGreeting = "TERMOTE-DESKTOP 1 "

// ErrLinkClosed: the link was closed for good (the app quits, or switched
// to another target).
var ErrLinkClosed = errors.New("the link to Termote was closed")

// linkFirstVersion is the first Termote with desktop-link.
const linkFirstVersion = "2.38.0"

// helpLineRe is the first line of Termote's help, which a Termote without
// desktop-link prints on stdout before refusing the unknown command.
var helpLineRe = regexp.MustCompile(`^Termote v([0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?) - `)

// LinkError tells why the link could not start: Missing when no Termote
// command could be run, Old (with its Version) when that Termote predates
// desktop-link, else Message, the first line the command wrote to stderr
// (it names what is wrong: no Termote set up there, or no server running),
// or what went wrong reading its greeting. NotRunning: a line of stderr
// said the server is not running there, or that Termote was never started
// there (not always the first: wsl.exe may warn first); Timeout: no greeting
// came within greetTimeout.
type LinkError struct {
	Missing    bool
	Old        bool
	NotRunning bool
	Timeout    bool
	Version    string
	Message    string
}

// notRunningText is what desktop-link writes when no server holds the
// socket (server/cli_desktop_link.go).
const notRunningText = "is not running here"

// neverStartedText is what it writes where start saved no options: there is a
// Termote, but no server of its own, and never was. cli_messages.txt ties
// both to the CLI.
const neverStartedText = "no native Termote here"

func (e *LinkError) Error() string {
	switch {
	case e.Missing:
		return "Termote is not installed: " + e.Message
	case e.Old:
		return "termote " + e.Version + " is older than " + linkFirstVersion + ", which the desktop app needs"
	}
	return e.Message
}

// oldTermote is the version named by line, Termote's help heading, when it
// is older than linkFirstVersion.
func oldTermote(line string) (string, bool) {
	m := helpLineRe.FindStringSubmatch(line)
	if m == nil || !versionBefore(m[1], linkFirstVersion) {
		return "", false
	}
	return m[1], true
}

// versionBefore reports whether version a comes before release b (both
// X.Y.Z; a pre-release of b comes before it).
func versionBefore(a, b string) bool {
	core, pre, _ := strings.Cut(a, "-")
	x, y := strings.Split(core, "."), strings.Split(b, ".")
	for i := range 3 {
		n, _ := strconv.Atoi(x[i])
		m, _ := strconv.Atoi(y[i])
		if n != m {
			return n < m
		}
	}
	return pre != ""
}

// Link is the desktop-link process of one target, started on the first
// connection and again on the first one after it exited.
type Link struct {
	// argv is the command, computed at each start: on Windows it names the
	// install's current version, which an update changes.
	argv func() []string
	env  []string
	// greetTimeout bounds the wait for the greeting: wsl.exe may first
	// have to start the WSL VM.
	greetTimeout time.Duration
	// retryAfter: a start that failed less than this ago is not tried again
	// for a connection, so a page polling a stopped server does not start
	// a process for each request.
	retryAfter time.Duration
	// stopWait bounds the wait for the process to end once its session
	// closed, before it is killed.
	stopWait time.Duration
	// Shell: the command runs termote through a shell (inside WSL, where
	// argv[0] is wsl.exe and always runs), so the shell's exit 127 or its
	// "not found" tells that no Termote is installed there.
	Shell bool

	// starting holds one value while a start runs, so there is one at a time:
	// a channel, not a mutex, so a wait for it ends with its context.
	starting chan struct{}

	mu       sync.Mutex
	sess     *yamux.Session
	version  string
	closed   bool
	failedAt time.Time
	failErr  error
	// stopSpawn cancels the start waiting for its greeting, nil when none.
	stopSpawn context.CancelFunc
}

// NewLink returns the link that runs argv (the target's
// `termote desktop-link`). env, when not nil, is the process's environment.
func NewLink(argv, env []string) *Link {
	return NewLinkFunc(func() []string { return argv }, env)
}

// NewLinkFunc returns the link that runs what argv returns at each start.
func NewLinkFunc(argv func() []string, env []string) *Link {
	return &Link{argv: argv, env: env, starting: make(chan struct{}, 1), greetTimeout: 45 * time.Second, retryAfter: time.Second, stopWait: 3 * time.Second}
}

// DialContext opens a connection to the server: a new stream on the link's
// session, starting the link when it is not running.
func (l *Link) DialContext(ctx context.Context, _, _ string) (net.Conn, error) {
	var err error
	for range 2 {
		var s *yamux.Session
		if s, err = l.session(ctx, false); err != nil {
			return nil, err
		}
		var st *yamux.Stream
		if st, err = s.OpenStream(); err == nil {
			return st, nil
		}
		// The process ended under the session: start it again.
		s.Close()
	}
	return nil, err
}

// Check starts the link now if it is not running, even right after a start
// that failed, and reports why it cannot.
func (l *Link) Check(ctx context.Context) error {
	_, err := l.session(ctx, true)
	return err
}

// Running reports a session that runs now: a Check then starts nothing.
// A nil link runs none.
func (l *Link) Running() bool {
	return l != nil && l.current() != nil
}

// Version is the version of the Termote the link runs, from its greeting;
// "" before it started.
func (l *Link) Version() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.version
}

// Restart ends the running process, if any, so the next connection starts
// the command again (computed anew): after the target's Termote was
// updated. Under the start lock, so no start runs meanwhile, however long
// one takes; the open streams end with the process.
func (l *Link) Restart() {
	_ = l.restartIf(context.Background(), func(*yamux.Session) bool { return true })
}

// lockStart waits until no start runs and keeps others from starting until
// unlockStart. It returns ctx's error, without the lock, once ctx is done:
// a start may take up to greetTimeout.
func (l *Link) lockStart(ctx context.Context) error {
	select {
	case l.starting <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	// Both may have been ready.
	if err := ctx.Err(); err != nil {
		l.unlockStart()
		return err
	}
	return nil
}

func (l *Link) unlockStart() { <-l.starting }

// current is the session that runs now, nil when none does.
func (l *Link) current() *yamux.Session {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.sess == nil || l.sess.IsClosed() {
		return nil
	}
	return l.sess
}

// restartIf is Restart when still says so of the session that runs once no
// start does. It returns ctx's error, the session left as it is, when ctx
// is done first.
func (l *Link) restartIf(ctx context.Context, still func(*yamux.Session) bool) error {
	if err := l.lockStart(ctx); err != nil {
		return err
	}
	defer l.unlockStart()
	l.mu.Lock()
	s := l.sess
	if !still(s) {
		l.mu.Unlock()
		return nil
	}
	l.sess, l.version, l.failErr = nil, "", nil
	l.mu.Unlock()
	if s != nil {
		s.Close()
	}
	return nil
}

// Close ends the session and the process with it, or the start waiting
// for its greeting (wsl.exe of a target left behind would wait for up to
// greetTimeout); the link starts no more.
func (l *Link) Close() {
	l.mu.Lock()
	l.closed = true
	s, stop := l.sess, l.stopSpawn
	l.mu.Unlock()
	if stop != nil {
		stop()
	}
	if s != nil {
		s.Close()
	}
}

func (l *Link) session(ctx context.Context, force bool) (*yamux.Session, error) {
	if err := l.lockStart(ctx); err != nil {
		return nil, err
	}
	defer l.unlockStart()
	l.mu.Lock()
	s, closed, failedAt, failErr := l.sess, l.closed, l.failedAt, l.failErr
	l.mu.Unlock()
	switch {
	case closed:
		return nil, ErrLinkClosed
	case s != nil && !s.IsClosed():
		return s, nil
	case !force && failErr != nil && time.Since(failedAt) < l.retryAfter:
		return nil, failErr
	}
	sctx, stop := context.WithCancel(ctx)
	l.mu.Lock()
	if l.closed {
		// Closed since the read above: no start at all.
		l.mu.Unlock()
		stop()
		return nil, ErrLinkClosed
	}
	l.stopSpawn = stop
	l.mu.Unlock()
	s, version, err := l.spawn(sctx)
	stop()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.stopSpawn = nil
	if err != nil && l.closed {
		return nil, ErrLinkClosed
	}
	if err != nil {
		l.failedAt, l.failErr = time.Now(), err
		return nil, err
	}
	if l.closed {
		s.Close()
		return nil, ErrLinkClosed
	}
	l.sess, l.version, l.failErr = s, version, nil
	return s, nil
}

// spawn starts the process, reads its greeting and opens the yamux session
// on its stdio. The process is stopped once the session closes, and the
// session closes once the process ends.
func (l *Link) spawn(ctx context.Context) (*yamux.Session, string, error) {
	argv := l.argv()
	if len(argv) == 0 {
		return nil, "", &LinkError{Missing: true, Message: "no Termote command"}
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	hideWindow(cmd)
	cmd.Env = l.env
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, "", err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, "", err
	}
	stderr := &tailBuffer{max: 4096}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		missing := errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist)
		return nil, "", &LinkError{Missing: missing, Message: err.Error()}
	}
	br := bufio.NewReaderSize(stdout, 64<<10)
	type greeting struct {
		line string
		err  error
	}
	got := make(chan greeting, 1)
	go func() {
		line, err := br.ReadString('\n')
		got <- greeting{line, err}
	}()
	fail := func(reason string, timeout bool) (*yamux.Session, string, error) {
		_ = cmd.Process.Kill()
		werr := cmd.Wait()
		msg := stderr.firstLine()
		if msg != "" {
			reason = msg
		}
		return nil, "", &LinkError{Message: reason, Missing: l.Shell && shellMissing(werr, msg),
			NotRunning: stderr.contains(notRunningText) || stderr.contains(neverStartedText), Timeout: timeout}
	}
	timer := time.NewTimer(l.greetTimeout)
	defer timer.Stop()
	var g greeting
	select {
	case g = <-got:
	case <-timer.C:
		return fail("Termote did not answer", true)
	case <-ctx.Done():
		return fail(ctx.Err().Error(), false)
	}
	if g.err != nil || !strings.HasPrefix(g.line, linkGreeting) {
		if v, ok := oldTermote(g.line); ok {
			l.letEnd(cmd, stdout, br)
			return nil, "", &LinkError{Old: true, Version: v}
		}
		return fail("termote desktop-link did not start", false)
	}
	// Only a version is kept: it goes into the app's pages and log.
	version := CleanVersion(strings.TrimSpace(strings.TrimPrefix(g.line, linkGreeting)))
	conn := &stdioConn{r: br, w: stdin}
	sess, err := yamux.Client(conn, linkConfig())
	if err != nil {
		return fail(err.Error(), false)
	}
	stopWait := l.stopWait
	go func() {
		// Closing stdin ends the link's session and with it the process;
		// one that does not go is stopped.
		<-sess.CloseChan()
		stdin.Close()
		done := make(chan struct{})
		go func() {
			_ = cmd.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(stopWait):
			_ = cmd.Process.Kill()
			<-done
		}
	}()
	return sess, version, nil
}

// shellMissing reports a shell that found no termote to run: it exited
// with 127, or said "termote: not found" (wsl.exe may not pass the code on
// when it was stopped).
func shellMissing(err error, msg string) bool {
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 127 {
		return true
	}
	return strings.HasSuffix(msg, "termote: not found")
}

// letEnd lets a Termote that refused desktop-link end on its own: what it
// still prints is read and dropped, so it never blocks on a full pipe, and it
// is killed only when it has not ended within stopWait.
func (l *Link) letEnd(cmd *exec.Cmd, stdout io.ReadCloser, br io.Reader) {
	drained := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(br, 1<<20))
		close(drained)
	}()
	exited := make(chan struct{})
	go func() {
		<-drained
		_ = cmd.Wait()
		close(exited)
	}()
	select {
	case <-exited:
	case <-time.After(l.stopWait):
		_ = cmd.Process.Kill()
		// A process it started may still hold the pipe open: closing
		// our end ends the read.
		stdout.Close()
		<-exited
	}
}

// linkConfig is yamux's default with its log silenced: a session that ends
// is no error to report.
func linkConfig() *yamux.Config {
	cfg := yamux.DefaultConfig()
	cfg.LogOutput = io.Discard
	return cfg
}

// stdioConn is the process's stdout and stdin as the one connection yamux
// runs on.
type stdioConn struct {
	r io.Reader
	w io.WriteCloser
}

func (c *stdioConn) Read(p []byte) (int, error)  { return c.r.Read(p) }
func (c *stdioConn) Write(p []byte) (int, error) { return c.w.Write(p) }
func (c *stdioConn) Close() error                { return c.w.Close() }

// tailBuffer keeps the first max bytes written to it.
type tailBuffer struct {
	mu  sync.Mutex
	b   []byte
	max int
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if room := t.max - len(t.b); room > 0 {
		t.b = append(t.b, p[:min(room, len(p))]...)
	}
	return len(p), nil
}

// contains reports whether text was written.
func (t *tailBuffer) contains(text string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.Contains(string(t.b), text)
}

// firstLine is the first line written that is not blank, without the
// "[ERROR] " the CLI puts before it.
func (t *tailBuffer) firstLine() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	for line := range strings.SplitSeq(string(t.b), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return strings.TrimPrefix(line, "[ERROR] ")
		}
	}
	return ""
}
