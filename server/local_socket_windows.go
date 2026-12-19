package main

import (
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// localPipeName is the named pipe of the server on port, for the current
// user: \\.\pipe\termote-<SID>-<port>.
func localPipeName(port string) (string, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	return `\\.\pipe\termote-` + u.User.Sid.String() + "-" + port, nil
}

// ensureSocketDir makes dir, where the CLI writes its sign-in link files,
// open to its owner only (not the Administrators %LOCALAPPDATA% lets in),
// like the saved config.
func ensureSocketDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return restrictToOwner(dir)
}

// openLocalSocket listens on the named pipe for name (the port, or the
// bridge's or desktop's socket name). The pipe is owned by the current user
// (named, not the default owner, which is the Administrators group for an
// elevated process) and its ACL lets only that user and SYSTEM open it;
// go-winio refuses remote clients (FILE_PIPE_REJECT_REMOTE_CLIENTS). The
// first instance is created exclusively, so a pipe of the same name already
// there fails it. When that pipe is another server of this user, which
// answers and is trusted, this one opens none. Otherwise another user made
// the name first (pipe names are shared by the whole machine and this one
// can be guessed): the server listens on the same name with a random part
// added instead, writes that name to pipeNameFile in dir (the user's own,
// ensureSocketDir), where the clients read it (dialSocketOS), and logs an
// audit line. A pipe goes away with its last handle; the cleanup removes
// the name file.
func openLocalSocket(dir, name string) (net.Listener, func(), error) {
	pipe, err := localPipeName(name)
	if err != nil {
		return nil, nil, err
	}
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, nil, err
	}
	sid := u.User.Sid.String()
	cfg := &winio.PipeConfig{SecurityDescriptor: "O:" + sid + "D:P(A;;GA;;;" + sid + ")(A;;GA;;;SY)"}
	ln, err := winio.ListenPipe(pipe, cfg)
	if err == nil {
		if dir != "" {
			os.Remove(pipeNameFile(dir, name)) // a name an earlier server wrote
		}
		return ln, func() {}, nil
	}
	if dir == "" || ownPipeAnswers(pipe) {
		return nil, nil, err
	}
	// Another server of this user already moved to a name of its own.
	if alt := pipeNameFromFile(dir, name); alt != "" && ownPipeAnswers(alt) {
		return nil, nil, errLocalSocketBusy
	}
	log.Printf("audit: local pipe name taken pipe=%q: listening on another name", pipe)
	if err := ensureSocketDir(dir); err != nil {
		return nil, nil, err
	}
	alt := pipe + "-" + randomHex(16)
	ln, err = winio.ListenPipe(alt, cfg)
	if err != nil {
		return nil, nil, err
	}
	file := pipeNameFile(dir, name)
	if err := writePipeNameFile(file, alt); err != nil {
		ln.Close()
		return nil, nil, err
	}
	return ln, func() {
		// Only while it still names this pipe: a newer server may have
		// written its own.
		if b, err := os.ReadFile(file); err == nil && string(b) == alt {
			os.Remove(file)
		}
	}, nil
}

// pipeNameFile is the file in the socket dir that names the pipe for name
// when another user held its usual name (openLocalSocket).
func pipeNameFile(dir, name string) string {
	return filepath.Join(dir, name+".pipe")
}

// writePipeNameFile writes alt to file whole (a temporary file renamed over
// it), readable by its owner only.
func writePipeNameFile(file, alt string) error {
	tmp := file + "." + randomHex(4) + ".tmp"
	if err := os.WriteFile(tmp, []byte(alt), 0o600); err != nil {
		return err
	}
	if err := restrictToOwner(tmp); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, file); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// pipeNameFromFile is the pipe pipeNameFile in dir names for name: one of
// the usual name with a random part added (32 hex), or "".
func pipeNameFromFile(dir, name string) string {
	if dir == "" {
		return ""
	}
	pipe, err := localPipeName(name)
	if err != nil {
		return ""
	}
	b, err := os.ReadFile(pipeNameFile(dir, name))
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

// ownPipeAnswers reports whether pipe is served by a server this user
// trusts (pipeServerTrusted): another server on the same port.
func ownPipeAnswers(pipe string) bool {
	c, err := dialTrustedPipe(pipe)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// pipeOwner returns the owner of the pipe object behind handle h. Only an
// administrator can make another user, or SYSTEM, the owner of an object it
// creates. Tests replace it.
var pipeOwner = func(h windows.Handle) (*windows.SID, error) {
	sd, err := windows.GetSecurityInfo(h, windows.SE_KERNEL_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return nil, err
	}
	owner, _, err := sd.Owner()
	if err != nil || owner == nil {
		return nil, errLocalServerUntrusted
	}
	return owner.Copy()
}

// pipeServerTrusted reports whether the pipe behind handle h is owned by the
// current user or SYSTEM: the pipe object itself, not the process serving
// it, whose PID another process may hold by the time it is looked up.
func pipeServerTrusted(h windows.Handle) bool {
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

// dialSocketOS connects to the named pipe for name (the port, or the
// bridge's or desktop's socket name): the one the server wrote in dir when
// another user held the usual name (pipeNameFromFile), else the usual one.
// Each is kept only when the pipe is owned by the current user or SYSTEM:
// any user can create a pipe of any free name.
func dialSocketOS(dir, name string) (net.Conn, error) {
	if alt := pipeNameFromFile(dir, name); alt != "" {
		if c, err := dialTrustedPipe(alt); err == nil {
			return c, nil
		}
	}
	pipe, err := localPipeName(name)
	if err != nil {
		return nil, err
	}
	return dialTrustedPipe(pipe)
}

// dialTrustedPipe connects to pipe and keeps the connection only when the
// pipe is owned by the current user or SYSTEM (pipeServerTrusted).
func dialTrustedPipe(pipe string) (net.Conn, error) {
	timeout := localDialTimeout
	c, err := winio.DialPipe(pipe, &timeout)
	if err != nil {
		return nil, err
	}
	f, ok := c.(interface{ Fd() uintptr })
	if !ok || !pipeServerTrusted(windows.Handle(f.Fd())) {
		c.Close()
		return nil, errLocalServerUntrusted
	}
	return c, nil
}

// connPeerPID is the pid of the client of c (a connection on the local
// named pipe), or 0.
func connPeerPID(c net.Conn) int {
	f, ok := c.(interface{ Fd() uintptr })
	if !ok {
		return 0
	}
	var pid uint32
	if windows.GetNamedPipeClientProcessId(windows.Handle(f.Fd()), &pid) != nil {
		return 0
	}
	return int(pid)
}

// checkSocketPath: a named pipe's name has no such limit.
func checkSocketPath(dir, name string) error { return nil }
