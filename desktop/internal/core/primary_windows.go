//go:build windows

package core

import (
	"errors"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// errPipeUntrusted is a pipe another user owns.
var errPipeUntrusted = errors.New("the instance pipe is not this user's")

// instancePipeName is the primary's usual pipe for dir:
// \\.\pipe\termote-desktop-<SID>-<hash of dir>. The hash keeps the Store's
// copy and a zip or setup install's apart.
func instancePipeName(dir string) (string, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	return `\\.\pipe\termote-desktop-` + u.User.Sid.String() + "-" + instanceHash(dir), nil
}

// listenInstance listens on the primary's pipe, as the server listens on
// its own (server/local_socket_windows.go): owned by this user (named, not
// the Administrators group an elevated process would give), its ACL letting
// only that user and SYSTEM open it, remote clients refused (go-winio). The
// caller holds primary.lock, so the usual name is never another primary's
// of this dir: when it is taken, another user made it first (pipe names are
// the whole machine's and this one can be guessed), and the primary listens
// on the name with a random part added, which it writes to instance.pipe in
// dir (read by dialInstance). The name file goes with the listener.
func listenInstance(dir string) (net.Listener, func(), error) {
	pipe, err := instancePipeName(dir)
	if err != nil {
		return nil, nil, err
	}
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, nil, err
	}
	sid := u.User.Sid.String()
	cfg := &winio.PipeConfig{SecurityDescriptor: "O:" + sid + "D:P(A;;GA;;;" + sid + ")(A;;GA;;;SY)"}
	file := filepath.Join(dir, instancePipeFile)
	ln, err := winio.ListenPipe(pipe, cfg)
	if err == nil {
		lockedRemove(file) // a name an earlier primary wrote
		return ln, func() {}, nil
	}
	log.Printf("audit: instance pipe name taken pipe=%q: listening on another name", pipe)
	alt := pipe + "-" + newNonce()
	ln, err = winio.ListenPipe(alt, cfg)
	if err != nil {
		return nil, nil, err
	}
	if err := writePrivate(file, []byte(alt)); err != nil {
		ln.Close()
		return nil, nil, err
	}
	return ln, func() {
		if b, err := os.ReadFile(file); err == nil && string(b) == alt {
			os.Remove(file)
		}
	}, nil
}

// instancePipeFromFile is the pipe instance.pipe in dir names: the usual
// name with a random part added (32 hex digits), or "".
func instancePipeFromFile(dir string) string {
	pipe, err := instancePipeName(dir)
	if err != nil {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(dir, instancePipeFile))
	if err != nil {
		return ""
	}
	alt := string(b)
	suffix, ok := strings.CutPrefix(alt, pipe+"-")
	if !ok || len(suffix) != 32 || strings.Trim(suffix, "0123456789abcdef") != "" {
		return ""
	}
	return alt
}

// dialInstance connects to the primary's pipe: the one instance.pipe names,
// else the usual one, each kept only when this user or SYSTEM owns it (any
// user may create a pipe of a free name).
func dialInstance(dir string) (net.Conn, error) {
	if alt := instancePipeFromFile(dir); alt != "" {
		if c, err := dialTrustedPipe(alt); err == nil {
			return c, nil
		}
	}
	pipe, err := instancePipeName(dir)
	if err != nil {
		return nil, err
	}
	return dialTrustedPipe(pipe)
}

// dialTrustedPipe connects to pipe and keeps the connection only when the
// pipe object is owned by this user or SYSTEM (pipeTrusted).
func dialTrustedPipe(pipe string) (net.Conn, error) {
	timeout := instanceIOWait
	c, err := winio.DialPipe(pipe, &timeout)
	if err != nil {
		return nil, err
	}
	f, ok := c.(interface{ Fd() uintptr })
	if !ok || !pipeTrusted(windows.Handle(f.Fd())) {
		c.Close()
		return nil, errPipeUntrusted
	}
	return c, nil
}

// pipeOwner is the owner of the pipe object behind h. Only an administrator
// can make another user, or SYSTEM, the owner of an object it creates.
// Tests replace it.
var pipeOwner = func(h windows.Handle) (*windows.SID, error) {
	sd, err := windows.GetSecurityInfo(h, windows.SE_KERNEL_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return nil, err
	}
	owner, _, err := sd.Owner()
	if err != nil || owner == nil {
		return nil, errPipeUntrusted
	}
	return owner.Copy()
}

// pipeTrusted reports whether the pipe behind h is owned by this user or
// SYSTEM: the pipe object itself, not the process serving it, whose PID
// another process may hold by the time it is looked up.
func pipeTrusted(h windows.Handle) bool {
	owner, err := pipeOwner(h)
	if err != nil {
		return false
	}
	self, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return false
	}
	system, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		return false
	}
	return windows.EqualSid(owner, self.User.Sid) || windows.EqualSid(owner, system)
}

var procAllowSetForegroundWindow = windows.NewLazySystemDLL("user32.dll").NewProc("AllowSetForegroundWindow")

// allowForeground lets the primary serving c bring its window to the
// front: Windows refuses that to a process in the background, and the
// launch the user just made may hand its right on.
func allowForeground(c net.Conn) {
	f, ok := c.(interface{ Fd() uintptr })
	if !ok {
		return
	}
	var pid uint32
	if windows.GetNamedPipeServerProcessId(windows.Handle(f.Fd()), &pid) != nil || pid == 0 {
		return
	}
	_, _, _ = procAllowSetForegroundWindow.Call(uintptr(pid))
}
