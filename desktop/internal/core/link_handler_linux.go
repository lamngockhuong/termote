//go:build linux

package core

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// linuxLinkHandler is the AppImage's own entry in the user's applications
// ($XDG_DATA_HOME/applications, ~/.local/share/applications), which runs
// the AppImage file with the link, made the default handler of the scheme
// with xdg-mime. The .deb and .rpm's entry declares the scheme itself
// (termote-desktop-package.desktop).
type linuxLinkHandler struct {
	swap   *linuxSwap
	getenv func(string) string
	home   func() (string, error)
	tmp    func() string
	// run runs xdg-mime (argv only) and returns its output.
	run func(ctx context.Context, argv ...string) (string, error)
}

const (
	// linkEntryName is the entry the button writes: not the package's
	// name, so a .deb installed beside keeps its own.
	linkEntryName = "termote-desktop-appimage.desktop"
	// linkMime is the scheme's MIME type.
	linkMime = "x-scheme-handler/" + DeepLinkScheme
	// linkMimeWait bounds a run of xdg-mime.
	linkMimeWait = 5 * time.Second
)

func newLinkHandlerPlatform() linkHandlerPlatform {
	return &linuxLinkHandler{
		swap:   newSwapPlatform().(*linuxSwap),
		getenv: os.Getenv,
		home:   os.UserHomeDir,
		tmp:    os.TempDir,
		run:    runOutput,
	}
}

// runOutput runs argv and returns its standard output.
func runOutput(ctx context.Context, argv ...string) (string, error) {
	out, err := exec.CommandContext(ctx, argv[0], argv[1:]...).Output()
	return string(out), err
}

// installed: the .deb or .rpm, whose entry declares the scheme.
func (l *linuxLinkHandler) installed() bool {
	_, err := l.swap.appLocation()
	return errors.Is(err, errPackaged)
}

func (l *linuxLinkHandler) location() (string, string) {
	path, err := l.swap.appLocation()
	switch {
	case err != nil:
		return "", AutostartReasonExtracted
	case underTemp(path, l.tmp()):
		return "", AutostartReasonTemp
	}
	return path, ""
}

// dataHome and configHome are the user's XDG dirs; "" without a home.
func (l *linuxLinkHandler) dataHome() string { return l.xdgDir("XDG_DATA_HOME", ".local", "share") }

func (l *linuxLinkHandler) configHome() string { return l.xdgDir("XDG_CONFIG_HOME", ".config") }

func (l *linuxLinkHandler) xdgDir(env string, under ...string) string {
	if x := l.getenv(env); filepath.IsAbs(x) {
		return x
	}
	home, err := l.home()
	if err != nil || !filepath.IsAbs(home) {
		return ""
	}
	return filepath.Join(append([]string{home}, under...)...)
}

// file is the entry's path; "" without a home.
func (l *linuxLinkHandler) file() string {
	d := l.dataHome()
	if d == "" {
		return ""
	}
	return filepath.Join(d, "applications", linkEntryName)
}

func (l *linuxLinkHandler) read() (linkHandlerEntry, error) {
	f := l.file()
	if f == "" {
		return linkHandlerEntry{}, errors.New("no home directory")
	}
	var e linkHandlerEntry
	data, err := os.ReadFile(f)
	switch {
	case err == nil:
		e.present, e.target = true, parseDesktopEntry(data).target
	case !errors.Is(err, os.ErrNotExist):
		return linkHandlerEntry{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), linkMimeWait)
	defer cancel()
	// Without xdg-mime, or no default named: the entry tells.
	if out, err := l.run(ctx, "xdg-mime", "query", "default", linkMime); err == nil {
		def := strings.TrimSpace(out)
		e.otherDefault = def != "" && def != linkEntryName
	}
	return e, nil
}

func (l *linuxLinkHandler) write(path string) error {
	f := l.file()
	if f == "" {
		return errors.New("no home directory")
	}
	data, err := linkDesktopEntry(path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
		return err
	}
	if err := replaceFile(f, data, 0o644); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), linkMimeWait)
	defer cancel()
	if _, err := l.run(ctx, "xdg-mime", "default", linkEntryName, linkMime); err != nil {
		return errors.New("xdg-mime could not make the app the links' handler")
	}
	return nil
}

// remove deletes the entry and the default the button set (the exact line
// of mimeapps.list that names it), so the links go back to what opened them
// before, if anything.
func (l *linuxLinkHandler) remove() error {
	f := l.file()
	if f == "" {
		return errors.New("no home directory")
	}
	if err := removeIfThere(f); err != nil {
		return err
	}
	if c := l.configHome(); c != "" {
		return dropMimeDefault(filepath.Join(c, "mimeapps.list"))
	}
	return nil
}

func (l *linuxLinkHandler) samePath(a, b string) bool { return a == b }

// linkDesktopEntry is the entry that opens termote:// links with path, out
// of the applications menu (the AppImage has its own there).
func linkDesktopEntry(path string) ([]byte, error) {
	if !linkPathOK(path, unixAbs) {
		return nil, errAutostartPath
	}
	var b bytes.Buffer
	b.WriteString("[Desktop Entry]\n")
	b.WriteString("Type=Application\n")
	b.WriteString("Name=Termote\n")
	b.WriteString("Comment=Open termote:// links in Termote\n")
	b.WriteString("Exec=" + desktopExecArg(path) + " %u\n")
	b.WriteString("TryExec=" + desktopString(path) + "\n")
	b.WriteString("Icon=termote-desktop\n")
	b.WriteString("Terminal=false\n")
	b.WriteString("NoDisplay=true\n")
	b.WriteString("MimeType=" + linkMime + ";\n")
	return b.Bytes(), nil
}

// dropMimeDefault removes, from the mimeapps.list at path, the default the
// button set: the line x-scheme-handler/termote=termote-desktop-appimage.desktop
// of its [Default Applications] group, nothing else. No file, or no such
// line: nothing to do. A symlinked file (a dotfile manager's) is changed
// where it points, so the link stays.
func dropMimeDefault(path string) error {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	lines := strings.SplitAfter(string(data), "\n")
	group, kept, dropped := "", make([]string, 0, len(lines)), false
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
			group = t
		}
		if group == "[Default Applications]" && t == linkMime+"="+linkEntryName {
			dropped = true
			continue
		}
		kept = append(kept, line)
	}
	if !dropped {
		return nil
	}
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	return replaceFile(path, []byte(strings.Join(kept, "")), st.Mode().Perm())
}
