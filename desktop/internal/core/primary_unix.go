//go:build !windows

package core

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"syscall"
)

// sunPathMax is the longest socket path: sun_path holds 104 bytes on macOS
// (108 on Linux), its NUL included.
const sunPathMax = 103

// maxSocketPath is the longest socket path kept in the config dir; tests
// lower it.
var maxSocketPath = sunPathMax

// instanceSocketPath is the primary's socket: instance.sock in dir, or, when
// that path is too long for sun_path, a name hashed from dir in a dir of
// this user's own under the runtime dir (socketBase, privateTempDir).
func instanceSocketPath(dir string) (string, error) {
	p := filepath.Join(dir, instanceSockName)
	if len(p) <= maxSocketPath {
		return p, nil
	}
	tmp := filepath.Join(socketBase(), fmt.Sprintf("termote-desktop-%d", os.Getuid()))
	if err := privateTempDir(tmp); err != nil {
		return "", err
	}
	p = filepath.Join(tmp, instanceHash(dir)+".sock")
	if len(p) > sunPathMax {
		return "", errors.New("no socket path short enough")
	}
	return p, nil
}

// socketBase is where a socket too long for the config dir goes: the
// user's own XDG_RUNTIME_DIR when set (Linux: /run/user/<uid>, which no
// other user can write), else the temp dir (on macOS the user's own; on
// Linux shared, where privateTempDir refuses a name another user took).
func socketBase() string {
	if d := os.Getenv("XDG_RUNTIME_DIR"); filepath.IsAbs(d) {
		return d
	}
	return os.TempDir()
}

// privateTempDir makes dir, or keeps it when it is a dir (not a link) this
// user owns that no one else may open: on Linux the temp dir is shared, and
// another user may have made the name first.
func privateTempDir(dir string) error {
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !fi.IsDir() || !ok || int(st.Uid) != os.Getuid() || fi.Mode().Perm()&0o077 != 0 {
		return errors.New("the temp dir of the instance socket is not this user's own")
	}
	return nil
}

// listenInstance listens on the primary's socket, open to this user only
// (0600, in the config dir, 0700, or privateTempDir). A socket file left
// there is an earlier primary's that ended (the caller holds primary.lock):
// it goes first. The file goes with the listener.
func listenInstance(dir string) (net.Listener, func(), error) {
	p, err := instanceSocketPath(dir)
	if err != nil {
		return nil, nil, err
	}
	lockedRemove(p)
	ln, err := net.Listen("unix", p)
	if err != nil {
		return nil, nil, err
	}
	if err := os.Chmod(p, 0o600); err != nil {
		ln.Close()
		return nil, nil, err
	}
	return ln, func() {}, nil
}

// dialInstance connects to the primary's socket.
func dialInstance(dir string) (net.Conn, error) {
	p, err := instanceSocketPath(dir)
	if err != nil {
		return nil, err
	}
	return net.DialTimeout("unix", p, instanceIOWait)
}

// allowForeground: nothing to allow outside Windows.
func allowForeground(net.Conn) {}
