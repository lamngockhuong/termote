package core

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/textproto"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// The app's own log: every line the app logs (the log package's lines, the
// Wails messages appLogHandler lets through), in <config>/logs/desktop.log,
// kept on the machine. A release build on Windows has no stderr, so without
// it nothing the app logs is seen.
//
// Only the copy that holds the rotator role (the primary, SetRotator) keeps
// the file open and rotates it: past appLogMax it becomes desktop.log.1. Any
// other copy opens, appends one line and closes, so it never holds the file
// while the primary rotates. On Windows every handle is opened with
// FILE_SHARE_DELETE (app_log_windows.go), so a rename succeeds while another
// handle is open; a rename that fails anyway keeps the lines (appended, then
// cut at appLogHard), never drops them.
//
// No line carries a password, a token, a cookie, a URL, a path under the
// user's home, a window title or a target's label: the app's own lines are
// written without them, ScrubLogLine takes out what an error's text may
// still hold, and appLogHandler drops Wails' payload attributes.

const (
	// AppLogName is the log's file name in LogsDir; AppLogOld the one
	// before it, CrashLogName where a crash's trace goes.
	AppLogName   = "desktop.log"
	AppLogOld    = "desktop.log.1"
	CrashLogName = "crash.txt"
	// appLogMax: a write that takes the log past it rotates it first;
	// appLogHard: past it a log that cannot rotate is emptied.
	appLogMax  = 1 << 20
	appLogHard = 2 << 20
	// appLogRetry: after a failed write, how long lines are counted instead
	// of written.
	appLogRetry = 30 * time.Second
	// crashLogMax: a crash file past it at start becomes crash.txt.1.
	crashLogMax = 1 << 20
)

// LogsDir is the folder of the app's log in its config dir.
func LogsDir(configDir string) string { return filepath.Join(configDir, "logs") }

// AppLog writes the app's log file.
type AppLog struct {
	dir string
	now func() time.Time

	mu      sync.Mutex
	f       *os.File
	size    int64
	rotator bool
	// dropped lines since a write failed; retryAt: when to try again.
	dropped int
	retryAt time.Time
}

// OpenAppLog makes the logs folder of the config dir (0700) and returns its
// log, holding no file until SetRotator.
func OpenAppLog(configDir string) (*AppLog, error) {
	dir := LogsDir(configDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &AppLog{dir: dir, now: time.Now}, nil
}

// Dir is the logs folder.
func (l *AppLog) Dir() string { return l.dir }

func (l *AppLog) path() string { return filepath.Join(l.dir, AppLogName) }

// SetRotator gives this copy the rotator role (it keeps the file open and
// rotates it) or takes it back (the file is closed). A nil log (none
// could be opened) does nothing.
func (l *AppLog) SetRotator(on bool) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.rotator = on
	if !on {
		l.closeFile()
	}
}

// Close closes the file; later lines are appended one at a time.
func (l *AppLog) Close() error {
	l.SetRotator(false)
	return nil
}

func (l *AppLog) closeFile() {
	if l.f != nil {
		l.f.Close()
		l.f = nil
	}
}

// Write appends p, one or more whole lines. It never fails: a line that
// cannot be written is counted, and the count written once writing works.
func (l *AppLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Before(l.retryAt) {
		l.dropped++
		return len(p), nil
	}
	if l.dropped > 0 {
		note := fmt.Sprintf("%s log: %d lines dropped: the log could not be written\n", now.Format("2006/01/02 15:04:05.000000"), l.dropped)
		if l.write([]byte(note)) != nil {
			l.fail(now)
			return len(p), nil
		}
		l.dropped = 0
	}
	if l.write(p) != nil {
		l.fail(now)
	}
	return len(p), nil
}

func (l *AppLog) fail(now time.Time) {
	l.dropped++
	l.retryAt = now.Add(appLogRetry)
	l.closeFile()
}

// write appends p: through the held file for the rotator, else through a
// file opened for this line only.
func (l *AppLog) write(p []byte) error {
	if !l.rotator {
		f, err := l.openCurrent()
		if err != nil {
			return err
		}
		_, err = f.Write(p)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		return err
	}
	if l.f == nil {
		if err := l.reopen(); err != nil {
			return err
		}
	}
	// The file's own size: other copies append to it too.
	if fi, err := l.f.Stat(); err == nil {
		l.size = fi.Size()
	}
	if l.size > 0 && l.size+int64(len(p)) > appLogMax {
		// Rotation renames the file at the name: when that is no longer
		// the held one (the user removed it, another copy made a new one),
		// renaming it would put that small file over the kept one. Open
		// the log again instead, and rotate by its size.
		if !names(l.f, l.path()) {
			l.closeFile()
			if err := l.reopen(); err != nil {
				return err
			}
		}
		if l.size > 0 && l.size+int64(len(p)) > appLogMax {
			l.rotate()
		}
	}
	n, err := l.f.Write(p)
	l.size += int64(n)
	return err
}

// openCurrent opens the log for one line, again when the rotator renamed it
// between the open and the check, so the line goes to the current file and
// not the one kept before it (short of a lock across copies, the window left
// is between the check and the write).
func (l *AppLog) openCurrent() (*os.File, error) {
	for try := 0; ; try++ {
		f, err := openAppend(l.path())
		if err != nil || try > 0 || names(f, l.path()) {
			return f, err
		}
		f.Close()
	}
}

// names reports whether name still names f's file.
func names(f *os.File, name string) bool {
	held, err := f.Stat()
	if err != nil {
		return false
	}
	cur, err := os.Stat(name)
	return err == nil && os.SameFile(held, cur)
}

// Recheck lets go of the held file when the log's name no longer names it
// (the user removed the file or its folder to start afresh): the next line
// opens the log again, folder included. The rotator runs it from time to
// time.
func (l *AppLog) Recheck() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f != nil && !names(l.f, l.path()) {
		l.closeFile()
	}
}

func (l *AppLog) reopen() error {
	// The user may have removed the folder to start afresh.
	if err := os.MkdirAll(l.dir, 0o700); err != nil {
		return err
	}
	f, err := openAppend(l.path())
	if err != nil {
		return err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	l.f, l.size = f, fi.Size()
	return nil
}

// rotate renames the log to AppLogOld and opens a new one. A rename that
// fails keeps the file (tried again at the next write); past appLogHard it
// is emptied, with a line that says so.
func (l *AppLog) rotate() {
	l.closeFile()
	err := os.Rename(l.path(), filepath.Join(l.dir, AppLogOld))
	if l.reopen() != nil {
		return
	}
	if err == nil || l.size <= appLogHard {
		return
	}
	if truncateShared(l.path()) != nil {
		return
	}
	l.size = 0
	note := l.now().Format("2006/01/02 15:04:05.000000") + " log: emptied: it could not be rotated (" + ErrKind(err) + ")\n"
	n, _ := l.f.Write([]byte(note))
	l.size = int64(n)
}

// CrashLog points the runtime's crash output (set: debug.SetCrashOutput)
// at crash.txt of the logs folder (0600), and again once that name no longer
// names the file it writes to: the output keeps a file, not a name, so a
// crash.txt the user removed would take a later trace with it.
type CrashLog struct {
	dir string
	set func(*os.File) error

	mu   sync.Mutex
	held os.FileInfo
}

// NewCrashLog is the crash file of the logs folder dir; set hands the
// runtime a file to write its trace to (it keeps its own copy).
func NewCrashLog(dir string, set func(*os.File) error) *CrashLog {
	return &CrashLog{dir: dir, set: set}
}

func (c *CrashLog) path() string { return filepath.Join(c.dir, CrashLogName) }

// Open points the crash output at crash.txt. With rotate (the primary only,
// once it is: two copies starting at once would each rename the other's
// file over the one kept) a file past crashLogMax becomes crash.txt.1 first.
func (c *CrashLog) Open(rotate bool) error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if rotate {
		if fi, err := os.Stat(c.path()); err == nil && fi.Size() > crashLogMax {
			_ = os.Rename(c.path(), c.path()+".1")
		}
	}
	return c.open()
}

func (c *CrashLog) open() error {
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return err
	}
	f, err := openAppend(c.path())
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if err := c.set(f); err != nil {
		return err
	}
	c.held = fi
	return nil
}

// Recheck points the crash output at crash.txt again when that name no
// longer names the file it writes to, or none was set yet.
func (c *CrashLog) Recheck() error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if cur, err := os.Stat(c.path()); err == nil && c.held != nil && os.SameFile(cur, c.held) {
		return nil
	}
	return c.open()
}

// AppLogText is what GET /desktop/app-log answers.
type AppLogText struct {
	Text string `json:"text"`
	// Cut: the log was longer than what is read; its end is shown.
	Cut bool `json:"cut"`
	// Crash names the crash file that holds a trace, the newer one when
	// both do (crash.txt, crash.txt.1); "" for none.
	Crash string `json:"crash"`
	// Dir is the logs folder, shown to the user.
	Dir string `json:"dir"`
}

// appLogReadTries bounds the reads of a log rotated while it was read.
const appLogReadTries = 3

// afterAppLogRead runs between a read of the log and its check; a test
// rotates the log there.
var afterAppLogRead = func() {}

// ReadAppLog reads the end of desktop.log.1 then desktop.log in dir, at most
// maxBytes in all; a first line cut by the limit is dropped. A rotation while
// it read (desktop.log no longer the file it was) would show lines twice or
// lose some: it reads again, a few times at most. Crash names the crash file
// holding a trace.
func ReadAppLog(dir string, maxBytes int) (AppLogText, error) {
	cur := filepath.Join(dir, AppLogName)
	for try := 1; ; try++ {
		before, berr := heldStat(cur)
		out, err := readAppLog(dir, maxBytes)
		if err != nil {
			return out, err
		}
		afterAppLogRead()
		after, aerr := os.Stat(cur)
		// Done when the log stayed the same file, or stayed absent; one
		// that appeared meanwhile may have rotated too.
		same := berr == nil && aerr == nil && os.SameFile(before, after)
		absent := berr != nil && aerr != nil
		if try == appLogReadTries || same || absent {
			return out, nil
		}
	}
}

// heldStat is name's file info read through a handle: on Windows, os.Stat's
// file identity is read from the name only when compared, by then perhaps
// another file's.
func heldStat(name string) (os.FileInfo, error) {
	f, err := openRead(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.Stat()
}

func readAppLog(dir string, maxBytes int) (AppLogText, error) {
	out := AppLogText{Dir: dir}
	// The newest file first, each read from its end: at most maxBytes, and
	// one byte more to tell whether the line before the kept part was cut.
	var all []byte
	left := maxBytes + 1
	for _, name := range []string{AppLogName, AppLogOld} {
		if left <= 0 {
			break
		}
		b, err := readTail(filepath.Join(dir, name), int64(left))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return AppLogText{}, err
		}
		all = append(b, all...)
		left -= len(b)
	}
	if len(all) > maxBytes {
		out.Cut = true
		// all holds the byte before the kept part: a newline there ends a
		// whole line, anything else starts a cut one.
		if i := bytes.IndexByte(all, '\n'); i >= 0 {
			all = all[i+1:]
		} else {
			all = nil
		}
	}
	out.Text = strings.ToValidUTF8(string(all), "\uFFFD")
	for _, name := range []string{CrashLogName, CrashLogName + ".1"} {
		if fi, err := os.Stat(filepath.Join(dir, name)); err == nil && fi.Size() > 0 {
			out.Crash = name
			break
		}
	}
	return out, nil
}

// readTail reads at most max bytes from the end of name.
func readTail(name string, max int64) ([]byte, error) {
	f, err := openRead(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if off := fi.Size() - max; off > 0 {
		if _, err := f.Seek(off, io.SeekStart); err != nil {
			return nil, err
		}
	}
	return io.ReadAll(io.LimitReader(f, max))
}

// LogOutput is the log package's output: each line scrubbed
// (ScrubLogLine), written to the log, then to stderr, whose error is
// ignored (a windowsgui build has none; io.MultiWriter would stop there).
func LogOutput(l *AppLog, stderr io.Writer) io.Writer {
	return logOutput{l: l, stderr: stderr}
}

type logOutput struct {
	l      *AppLog
	stderr io.Writer
}

func (o logOutput) Write(p []byte) (int, error) {
	line := []byte(ScrubLogLine(string(p)))
	if o.l != nil {
		_, _ = o.l.Write(line)
	}
	if o.stderr != nil {
		_, _ = o.stderr.Write(line)
	}
	return len(p), nil
}

// logPathTail is the rest of a path, spaces included (a folder named My
// Secret Project): up to a quote, an angle bracket, the end of the line, or
// a colon that ends a word (Go's "op path: error"). It may take more than
// the path; the log loses words, never keeps a name.
const logPathTail = `(?:[^"'<>\r\n:]|:[^\s"'<>])*`

var (
	// A URL: a scheme and //, then anything up to a space, a double quote or
	// an angle bracket; and a mailto: address.
	logURLRe = regexp.MustCompile(`\b[A-Za-z][A-Za-z0-9+.-]*://[^\s"<>]+|(?i)\bmailto:[^\s"<>]+`)
	// A path under a home folder, on any system the app reaches, and a WSL
	// distro's files seen from Windows.
	logHomeRe = regexp.MustCompile(`(?i)(/home/|/Users/|[A-Z]:[\\/]Users[\\/]|\\\\wsl(\$|\.localhost)\\)` + logPathTail)
	// userHomeRe matches the user's own home folder and what follows, made
	// once (nil without a home).
	userHomeRe = sync.OnceValue(func() *regexp.Regexp {
		home, err := os.UserHomeDir()
		if err != nil || len(home) < 2 {
			return nil
		}
		return homeRegexp(home)
	})
)

// homeRegexp matches home, with either separator and in any case, and the
// rest of its path.
func homeRegexp(home string) *regexp.Regexp {
	alts := []string{regexp.QuoteMeta(home)}
	if slash := filepath.ToSlash(home); slash != home {
		alts = append(alts, regexp.QuoteMeta(slash))
	}
	return regexp.MustCompile(`(?i)(` + strings.Join(alts, "|") + `)` + logPathTail)
}

// ScrubLogLine takes out of line what an error's text may hold that the log
// never keeps: a URL and a path under a home folder (the user's own, and any
// /home/, /Users/ or C:\Users\ path).
func ScrubLogLine(line string) string {
	if re := userHomeRe(); re != nil {
		line = re.ReplaceAllStringFunc(line, func(m string) string { return "<path>" + trailingPunct(m) })
	}
	line = logURLRe.ReplaceAllStringFunc(line, func(m string) string { return "<url>" + trailingPunct(m) })
	return logHomeRe.ReplaceAllStringFunc(line, func(m string) string { return "<path>" + trailingPunct(m) })
}

// trailingPunct is what ends m that the sentence holds, not the path: a
// colon, a comma, a period, a closing parenthesis, bracket or quote.
func trailingPunct(m string) string {
	return m[len(strings.TrimRight(m, ":,.;)]'")):]
}

// ErrKind is err for the log: an error naming a path, a URL, a host or a
// program gives its operation and its kind only (open: permission denied),
// a command its exit status; any other its text, scrubbed.
func ErrKind(err error) string { return errKind(err, false) }

// RemoteErrKind is ErrKind for an error of a request to another host: what
// none of ErrKind's kinds names may quote that host's answer (a malformed
// status line, a header), so it becomes a fixed word, never its text.
func RemoteErrKind(err error) string { return errKind(err, true) }

func errKind(err error, remote bool) string {
	if err == nil {
		return "<nil>"
	}
	// An HTTP client's error: what follows the URL is the transport's,
	// which quotes the other host's answer.
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Op + ": " + errKind(ue.Err, true)
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Op + ": " + errKind(pe.Err, remote)
	}
	var le *os.LinkError
	if errors.As(err, &le) {
		return le.Op + ": " + errKind(le.Err, remote)
	}
	// A network error names a host or an address: its operation and kind.
	var de *net.DNSError
	if errors.As(err, &de) {
		switch {
		case de.IsNotFound:
			return "lookup: no such host"
		case de.IsTimeout:
			return "lookup: timeout"
		}
		return "lookup: failed"
	}
	var oe *net.OpError
	if errors.As(err, &oe) {
		return oe.Op + ": " + errKind(oe.Err, remote)
	}
	var invalid x509.CertificateInvalidError
	var hostname x509.HostnameError
	var authority x509.UnknownAuthorityError
	var verify *tls.CertificateVerificationError
	if errors.As(err, &invalid) || errors.As(err, &hostname) || errors.As(err, &authority) || errors.As(err, &verify) {
		return "tls: certificate not trusted"
	}
	// A malformed answer quotes the line it failed on.
	var proto textproto.ProtocolError
	if errors.As(err, &proto) {
		return "protocol: malformed response"
	}
	var ee *exec.Error
	if errors.As(err, &ee) {
		return "exec: " + errKind(ee.Err, remote)
	}
	var ce *CommandError
	if errors.As(err, &ce) {
		if ce.Err != nil {
			return "command failed: " + errKind(ce.Err, remote)
		}
		return "command failed"
	}
	if remote {
		return remoteKind(err)
	}
	return ScrubLogLine(err.Error())
}

// remoteKind names an error of another host's answer that ErrKind has no
// kind for, by fixed words only.
func remoteKind(err error) string {
	switch {
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded) || os.IsTimeout(err):
		return "timeout"
	case errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF):
		return "connection closed"
	case strings.Contains(err.Error(), "malformed HTTP"):
		return "protocol: malformed response"
	}
	return "failed"
}

// appLogDropped are the attributes of a Wails record that may carry a
// payload (clipboard text, a request's URL or body, a launch argument, a
// file's path, a menu's label, a window's title): written as <dropped>.
var appLogDropped = map[string]bool{
	"url": true, "uri": true, "args": true, "arg": true, "message": true, "details": true,
	"path": true, "file": true, "payload": true, "filename": true, "label": true, "title": true,
}

// TrayPrefix starts every message of the Wails fork's tray and menu lines:
// the only Debug and Info messages the app's log keeps.
const TrayPrefix = "tray"

// NewWailsLogger is the logger given to Wails (Options.Logger): Warn and
// Error pass, Debug and Info only for messages starting with TrayPrefix,
// down to level; each record's payload attributes are dropped. Lines go to
// out (the log package's, so they are scrubbed like the app's own).
func NewWailsLogger(level slog.Leveler, out func(string)) *slog.Logger {
	return slog.New(&appLogHandler{level: level, out: out})
}

type appLogHandler struct {
	level  slog.Leveler
	out    func(string)
	attrs  []slog.Attr
	groups []string
}

func (h *appLogHandler) Enabled(_ context.Context, lv slog.Level) bool {
	return lv >= h.level.Level()
}

func (h *appLogHandler) Handle(_ context.Context, r slog.Record) error {
	if r.Level < h.level.Level() {
		return nil
	}
	if r.Level < slog.LevelWarn && !strings.HasPrefix(r.Message, TrayPrefix) {
		return nil
	}
	var buf bytes.Buffer
	th := slog.Handler(slog.NewTextHandler(&buf, &slog.HandlerOptions{
		Level: slog.LevelDebug,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && a.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return a
		},
	}))
	th = th.WithAttrs(h.attrs)
	for _, g := range h.groups {
		th = th.WithGroup(g)
	}
	nr := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
	r.Attrs(func(a slog.Attr) bool {
		nr.AddAttrs(dropPayload(a))
		return true
	})
	if err := th.Handle(context.Background(), nr); err != nil {
		return err
	}
	h.out("wails: " + strings.TrimRight(buf.String(), "\n"))
	return nil
}

func (h *appLogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	c := *h
	c.attrs = append(append([]slog.Attr(nil), h.attrs...), mapAttrs(attrs)...)
	return &c
}

func (h *appLogHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	c := *h
	c.groups = append(append([]string(nil), h.groups...), name)
	return &c
}

func mapAttrs(attrs []slog.Attr) []slog.Attr {
	out := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		out[i] = dropPayload(a)
	}
	return out
}

// dropPayload is a with a payload attribute's value replaced, in groups
// too, and an error given as its kind.
func dropPayload(a slog.Attr) slog.Attr {
	if appLogDropped[strings.ToLower(a.Key)] {
		return slog.String(a.Key, "<dropped>")
	}
	v := a.Value.Resolve()
	switch v.Kind() {
	case slog.KindGroup:
		return slog.Attr{Key: a.Key, Value: slog.GroupValue(mapAttrs(v.Group())...)}
	case slog.KindAny:
		if err, ok := v.Any().(error); ok {
			return slog.String(a.Key, ErrKind(err))
		}
		return slog.String(a.Key, ScrubLogLine(fmt.Sprint(v.Any())))
	case slog.KindString:
		return slog.String(a.Key, ScrubLogLine(v.String()))
	}
	return slog.Attr{Key: a.Key, Value: v}
}
