package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// errRemoteLink: a link on the way leads off a local drive.
var errRemoteLink = errors.New("a link leads off a local drive")

// maxLinkHops bounds the links followed for one path, as Windows does.
const maxLinkHops = 63

// evalSymlinks is filepath.EvalSymlinks once every link on the way, and in
// the links it leads to, is known to stay on a drive letter or on the volume
// the path itself is on: following one to \\host\share (a symbolic link a
// repository or an archive can hold) would make Windows open an SMB
// connection and send that host the user's NTLM hash. A path the user named
// on a share (a Place) is theirs to open. Each step is read with Lstat and
// Readlink, which open the link itself, never its target.
func evalSymlinks(p string) (string, error) {
	if err := checkLocalLinks(p); err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(p)
}

// checkLocalLinks walks p as filepath.EvalSymlinks does (walkSymlinks in
// path/filepath/symlink.go), in the same order: a ".." is applied only once
// the link before it has been followed, and the rest of the path after a link
// is kept as written, so every path it Lstats is one EvalSymlinks would Lstat
// too. Before the walk enters the target of a link, that target's volume must
// be a drive letter or the volume p started on; a target rooted without a
// volume (\dir) lands on the drive of the working directory.
func checkLocalLinks(path string) error {
	start := filepath.VolumeName(path)
	if start == "" {
		abs, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		start = filepath.VolumeName(abs)
	}
	volLen := len(filepath.VolumeName(path))
	if volLen < len(path) && os.IsPathSeparator(path[volLen]) {
		volLen++
	}
	vol := path[:volLen]
	dest := vol
	hops := 0
	for begin, end := volLen, volLen; begin < len(path); begin = end {
		for begin < len(path) && os.IsPathSeparator(path[begin]) {
			begin++
		}
		end = begin
		for end < len(path) && !os.IsPathSeparator(path[end]) {
			end++
		}
		windowsDot := path[len(filepath.VolumeName(path)):] == "."
		switch c := path[begin:end]; {
		case c == "":
			return nil
		case c == "." && !windowsDot:
			continue
		case c == "..":
			r := len(dest) - 1
			for r >= volLen && !os.IsPathSeparator(dest[r]) {
				r--
			}
			if r < volLen || dest[r+1:] == ".." {
				if len(dest) > volLen {
					dest += string(filepath.Separator)
				}
				dest += ".."
			} else {
				dest = dest[:r]
			}
			continue
		}
		if len(dest) > len(filepath.VolumeName(dest)) && !os.IsPathSeparator(dest[len(dest)-1]) {
			dest += string(filepath.Separator)
		}
		dest += path[begin:end]
		fi, err := os.Lstat(dest)
		if err != nil {
			return nil // EvalSymlinks stops here too
		}
		if fi.Mode()&fs.ModeSymlink == 0 {
			if !fi.Mode().IsDir() && end < len(path) {
				return nil // not a folder: EvalSymlinks stops here too
			}
			continue
		}
		if hops++; hops > maxLinkHops {
			return errRemoteLink
		}
		link, err := os.Readlink(dest)
		if err != nil {
			return err
		}
		if windowsDot && !filepath.IsAbs(link) {
			return nil
		}
		if err := linkStaysLocal(link, start); err != nil {
			return err
		}
		path = link + path[end:]
		if v := len(filepath.VolumeName(link)); v > 0 {
			if v < len(link) && os.IsPathSeparator(link[v]) {
				v++
			}
			// volLen is kept, as walkSymlinks keeps it.
			vol = link[:v]
			dest, end = vol, v
		} else if len(link) > 0 && os.IsPathSeparator(link[0]) {
			vol, volLen = link[:1], 1
			dest, end = vol, 1
		} else {
			// Relative: replaces the link's own name in dest, on its volume.
			r := len(dest) - 1
			for r >= volLen && !os.IsPathSeparator(dest[r]) {
				r--
			}
			if r < volLen {
				dest = vol
			} else {
				dest = dest[:r]
			}
			end = 0
		}
	}
	return nil
}

// linkStaysLocal is errRemoteLink unless the target of a link, link as
// Readlink gave it, is on a drive letter or on the volume start (the one the
// path being walked began on). A relative target stays on its link's volume,
// already checked.
func linkStaysLocal(link, start string) error {
	v := filepath.VolumeName(link)
	if v == "" {
		if len(link) == 0 || !os.IsPathSeparator(link[0]) {
			return nil
		}
		abs, err := filepath.Abs(link[:1])
		if err != nil {
			return err
		}
		v = filepath.VolumeName(abs)
	}
	if driveVolume(v) || strings.EqualFold(v, start) {
		return nil
	}
	return errRemoteLink
}

// driveVolume reports whether v (filepath.VolumeName) is a drive letter,
// written plain or in the \\?\ form; a UNC share, \\?\UNC\ or a device
// path is not.
func driveVolume(v string) bool {
	v = strings.TrimPrefix(v, `\\?\`)
	if len(v) != 2 || v[1] != ':' {
		return false
	}
	c := v[0] | 0x20
	return c >= 'a' && c <= 'z'
}
