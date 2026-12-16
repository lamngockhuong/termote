//go:build darwin

package core

import (
	"context"
	"errors"
	"os/exec"

	"golang.org/x/sys/unix"
)

// The macOS opener: /usr/bin/open (open -R shows the item in Finder), by
// the path the app checked just before on a descriptor of the item itself.
// LaunchServices picks the app by more than the name the server checked: a
// folder's bundle bit, a file's type and creator codes, a resource fork,
// an "open with" choice of the file's own. Read on that descriptor right
// before open, any of them, or the quarantine of a file from the internet,
// asks the user first (macMetaRuns), unless they confirmed to run it or
// only show it. What changes after that read is not covered.

func systemOpen(ctx context.Context, item openItem, show, run bool) error {
	fd, err := openChecked(item, unix.O_RDONLY)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	if !show && !run {
		attrs, err := readMacAttrs(fd)
		if err != nil {
			return err
		}
		if why := macMetaRuns(attrs, item.Kind == "dir"); why != "" {
			return &openRuns{Why: why}
		}
	}
	args := []string{item.Abs}
	if show {
		args = []string{"-R", item.Abs}
	}
	cmd := exec.Command("/usr/bin/open", args...)
	cmd.Dir = "/"
	return startOpener(cmd, true)
}

// readMacAttrs reads the extended attributes macMetaRuns looks at from fd:
// the Finder information's 32 bytes, the others' presence and size.
func readMacAttrs(fd int) (map[string][]byte, error) {
	attrs := map[string][]byte{}
	for _, name := range []string{xattrFinderInfo, xattrResourceFork, xattrOpenWith, xattrQuarantine} {
		n, err := unix.Fgetxattr(fd, name, nil)
		if errors.Is(err, unix.ENOATTR) {
			continue
		}
		if err != nil {
			return nil, err
		}
		val := make([]byte, min(n, 64))
		if name == xattrFinderInfo {
			m, err := unix.Fgetxattr(fd, name, val)
			if err != nil {
				return nil, err
			}
			val = val[:m]
		}
		attrs[name] = val
	}
	return attrs, nil
}

// openFolder opens dir, the app's own logs folder, in Finder.
func openFolder(dir string) error {
	cmd := exec.Command("/usr/bin/open", dir)
	cmd.Dir = "/"
	return startOpener(cmd, true)
}
