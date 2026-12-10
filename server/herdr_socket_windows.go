//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"slices"
	"strings"
	"unsafe"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// herdrPipePrefix is the local named pipe namespace. herdr serves its API on
// the pipe named after the socket path; the file at that path only records
// the server's pid.
const herdrPipePrefix = `\\.\pipe\`

// herdrSocketPath returns $HERDR_SOCKET_PATH, else herdr.sock in herdr's
// config directory. The pipe is named after the path string, so it is joined
// the way herdr joins it (Rust's PathBuf::join), without cleaning.
func herdrSocketPath() string {
	if p := os.Getenv("HERDR_SOCKET_PATH"); p != "" {
		return p
	}
	return herdrJoin(herdrConfigDir(), "herdr.sock")
}

// herdrConfigDir is herdr's config directory, where it keeps its session
// file whatever socket it serves, found in the order herdr itself uses:
// $XDG_CONFIG_HOME, %APPDATA%, %USERPROFILE%\AppData\Roaming, $HOME\.config,
// then the temp directory.
func herdrConfigDir() string {
	switch {
	case os.Getenv("XDG_CONFIG_HOME") != "":
		return herdrJoin(os.Getenv("XDG_CONFIG_HOME"), "herdr")
	case os.Getenv("APPDATA") != "":
		return herdrJoin(os.Getenv("APPDATA"), "herdr")
	case os.Getenv("USERPROFILE") != "":
		return herdrJoin(herdrJoin(herdrJoin(os.Getenv("USERPROFILE"), "AppData"), "Roaming"), "herdr")
	case os.Getenv("HOME") != "":
		return herdrJoin(os.Getenv("HOME"), ".config/herdr")
	default:
		return herdrJoin(os.TempDir(), "herdr")
	}
}

// herdrJoin appends elem to dir with a backslash unless dir already ends in a
// separator.
func herdrJoin(dir, elem string) string {
	if strings.HasSuffix(dir, `\`) || strings.HasSuffix(dir, "/") {
		return dir + elem
	}
	return dir + `\` + elem
}

// herdrPipeName is the pipe herdr listens on for the socket path; a path
// that already names a pipe is kept.
func herdrPipeName(path string) string {
	if strings.HasPrefix(path, herdrPipePrefix) {
		return path
	}
	return herdrPipePrefix + path
}

// dialHerdr connects to the named pipe of herdr's socket path. It fails at
// once when no pipe exists, and waits only while every instance is busy.
//
// Pipe names are shared by every user of the machine, unlike a socket in the
// user's own config directory: another local user could create the pipe
// before herdr starts and receive what is typed in the PWA. The connection is
// kept only if the pipe object is owned by, and served by a process of, the
// current user (checkPipeOwner).
func dialHerdr(ctx context.Context, path string) (net.Conn, error) {
	conn, err := winio.DialPipeContext(ctx, herdrPipeName(path))
	if err != nil {
		return nil, err
	}
	if err := checkPipeOwner(conn); err != nil {
		conn.Close()
		return nil, &herdrPipeUserError{err}
	}
	return conn, nil
}

// herdrExpectedOwners are the owners a herdr or herdr-core pipe may have:
// the current user, and the default owner this process's token gives what
// it creates (the Administrators group for an elevated token, which only an
// administrator can make the owner of an object). Tests replace it.
var herdrExpectedOwners = func() ([]*windows.SID, error) {
	tok := windows.GetCurrentProcessToken()
	u, err := tok.GetTokenUser()
	if err != nil {
		return nil, err
	}
	owners := []*windows.SID{u.User.Sid}
	if o, err := tokenDefaultOwner(tok); err == nil {
		owners = append(owners, o)
	}
	return owners, nil
}

// tokenDefaultOwner is the owner tok gives the objects it creates.
func tokenDefaultOwner(tok windows.Token) (*windows.SID, error) {
	n := uint32(64)
	for {
		b := make([]byte, n)
		err := windows.GetTokenInformation(tok, windows.TokenOwner, &b[0], uint32(len(b)), &n)
		if err == nil {
			// TOKEN_OWNER is one pointer to a SID inside b.
			return (*struct{ Owner *windows.SID })(unsafe.Pointer(&b[0])).Owner.Copy()
		}
		if err != windows.ERROR_INSUFFICIENT_BUFFER || n <= uint32(len(b)) {
			return nil, err
		}
	}
}

// checkPipeOwner fails unless the pipe behind conn is owned by one of
// herdrExpectedOwners: the pipe object itself, as pipeServerTrusted checks
// Termote's own pipe, not only the process serving it, whose PID another
// process may hold by the time it is looked up. The user of that process
// must be one of them too: every instance of a pipe shares its owner, so a
// pipe whose access lets another user create an instance would pass the
// owner alone. A pipe whose owner or server cannot be read is refused.
func checkPipeOwner(conn net.Conn) error {
	f, ok := conn.(interface{ Fd() uintptr })
	if !ok {
		return errors.New("herdr pipe: no handle to check its owner")
	}
	h := windows.Handle(f.Fd())
	want, err := herdrExpectedOwners()
	if err != nil {
		return fmt.Errorf("herdr pipe: current user: %w", err)
	}
	owner, err := pipeOwner(h)
	if err != nil {
		return fmt.Errorf("herdr pipe: cannot read its owner: %w", err)
	}
	if !slices.ContainsFunc(want, func(w *windows.SID) bool { return windows.EqualSid(owner, w) }) {
		return fmt.Errorf("the pipe is owned by another user (%s)", owner)
	}
	server, err := pipeServerUser(h)
	if err != nil {
		return fmt.Errorf("herdr pipe: cannot check its server: %w", err)
	}
	if !slices.ContainsFunc(want, func(w *windows.SID) bool { return windows.EqualSid(server, w) }) {
		return fmt.Errorf("the pipe is served by another user (%s)", server)
	}
	return nil
}

// pipeServerUser returns the user of the process serving pipe h; tests
// replace it.
var pipeServerUser = func(h windows.Handle) (*windows.SID, error) {
	var pid uint32
	if err := windows.GetNamedPipeServerProcessId(h, &pid); err != nil {
		return nil, err
	}
	proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(proc)
	var token windows.Token
	if err := windows.OpenProcessToken(proc, windows.TOKEN_QUERY, &token); err != nil {
		return nil, err
	}
	defer token.Close()
	u, err := token.GetTokenUser()
	if err != nil {
		return nil, err
	}
	// The SID lives in u's buffer; copy it before the token closes.
	return u.User.Sid.Copy()
}
