package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Exit statuses of the gate itself; anything else is the command's own.
const (
	gateExitNotRun     = 75  // it waited, or the disk is full: the command did not run
	gateExitCannotRun  = 126 // found, but not started
	gateExitNotFound   = 127
	gateExitSignalBase = 128 // plus the signal's number
)

// findGateCommand resolves a command as typing it would. On Windows a program
// found only because it lies in the current directory is refused: it could be
// any repository's git.exe. A Unix PATH that names the current directory is the
// user's own choice.
func findGateCommand(name string) (string, error) {
	path, err := exec.LookPath(name)
	switch {
	case err == nil:
	case errors.Is(err, exec.ErrDot) && runtime.GOOS != "windows":
	case errors.Is(err, exec.ErrDot):
		return "", &exitError{code: gateExitNotFound, msg: plainText(name) + `: only found in the current directory; write .\ before it to run it`}
	case errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist):
		return "", &exitError{code: gateExitNotFound, msg: plainText(name) + ": command not found"}
	default:
		return "", &exitError{code: gateExitCannotRun, msg: plainText(name) + ": cannot be run (not an executable file, or no permission)"}
	}
	// The guard starts it by this path, whatever PATH says there.
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	return path, nil
}

// isBatchFile reports whether Windows runs path through cmd.exe.
func isBatchFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".cmd" || ext == ".bat"
}

// maxBatchLine is the longest command line cmd.exe reads.
const maxBatchLine = 8191

// batchLine is the command line that runs the batch file path with args
// through cmd.exe, which reads the line itself before the batch file does, and
// again where the file says %*.
//
// Every argument is put in quotes, and stays inside them for cmd.exe: a quote
// in it is doubled, which programs built with the usual C runtime (Node.js
// too) read back as one. Inside quotes only % is special (delayed expansion of
// ! is off); each one is followed by an expansion that is always empty, so no
// %NAME% is ever left whole. A line break ends the line whatever the quotes,
// so an argument with one is refused.
func batchLine(path string, args []string) (string, error) {
	var b strings.Builder
	b.WriteString(`cmd.exe /d /e:ON /v:OFF /s /c "`)
	for i, a := range append([]string{path}, args...) {
		if strings.ContainsAny(a, "\r\n\x00") {
			return "", errors.New("an argument with a line break cannot be passed to a .cmd or .bat file")
		}
		if i > 0 {
			b.WriteByte(' ')
		}
		quoteBatchArg(&b, a)
	}
	b.WriteByte('"')
	if b.Len() > maxBatchLine {
		return "", errors.New("the arguments are too long for a .cmd or .bat file (8191 characters)")
	}
	return b.String(), nil
}

func quoteBatchArg(b *strings.Builder, a string) {
	b.WriteByte('"')
	slashes := 0
	for _, r := range a {
		switch r {
		case '\\':
			slashes++
			b.WriteRune(r)
			continue
		case '"':
			// Backslashes before a quote count double when read back.
			b.WriteString(strings.Repeat(`\`, slashes) + `""`)
		case '%':
			b.WriteString("%%cd:~,%")
		default:
			b.WriteRune(r)
		}
		slashes = 0
	}
	b.WriteString(strings.Repeat(`\`, slashes) + `"`)
}

// withGateEntry is the environment of a command run under the record id.
func withGateEntry(vars []string, id string) []string {
	out := make([]string, 0, len(vars)+1)
	for _, kv := range vars {
		k, _, _ := strings.Cut(kv, "=")
		if k != gateEnvEntry && !(runtime.GOOS == "windows" && strings.EqualFold(k, gateEnvEntry)) {
			out = append(out, kv)
		}
	}
	return append(out, gateEnvEntry+"="+id)
}

// gateSpec is a command ready to start. It shares this process's standard
// streams and directory, unless out is set.
type gateSpec struct {
	exe   string // the Termote binary, for the guard
	path  string
	argv  []string
	vars  []string   // its environment
	low   bool       // low CPU and disk priority
	locks []*os.File // the slot's and the record's locks
	// known, unless nil, gets the command while its process is still held: it
	// runs only once known has returned. Not called on Windows, which has no
	// guard.
	known func(gateChild)
	// out, set by the server for a check: the command's output, its input
	// empty, in dir and in a process group of its own.
	out io.Writer
	dir string
}

// gateExit is how a command ended: its status, and what went wrong besides.
type gateExit struct {
	code int
	err  error
}

// gateChild is a started command with every process it starts.
type gateChild interface {
	// signal passes a signal on to the command, letting it run first when it
	// is paused.
	signal(os.Signal)
	// pause stops every process of the command, resume lets them go on.
	pause() error
	resume()
	// interrupted lets a paused command go on that got sig from the terminal
	// itself.
	interrupted(sig os.Signal)
	// done gives the one gateExit once the command has ended.
	done() <-chan gateExit
}

// errGateGuard is a guard that did not start: nothing is wrong with the command.
type errGateGuard struct{ err error }

func (e errGateGuard) Error() string {
	return fmt.Sprintf("Termote could not start its own process (%v). If Termote was just updated, run the command again", e.err)
}
func (e errGateGuard) Unwrap() error { return e.err }
