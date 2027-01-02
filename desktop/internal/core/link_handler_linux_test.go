//go:build linux

package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// linuxLinkHarness is a release AppImage (linuxHarness) whose user's data
// and config dirs are temporary ones, and whose xdg-mime is a fake that
// keeps the default it was given.
func linuxLinkHarness(t *testing.T) (*linuxLinkHandler, map[string]string, string, *string) {
	t.Helper()
	swap, env, appimage := linuxHarness(t)
	env["XDG_DATA_HOME"], env["XDG_CONFIG_HOME"] = t.TempDir(), t.TempDir()
	def := new(string)
	l := &linuxLinkHandler{
		swap:   swap,
		getenv: func(k string) string { return env[k] },
		home:   func() (string, error) { return "/nonexistent-home", nil },
		tmp:    func() string { return "/nonexistent-tmp" },
		run: func(_ context.Context, argv ...string) (string, error) {
			switch strings.Join(argv[:2], " ") {
			case "xdg-mime query":
				return *def + "\n", nil
			case "xdg-mime default":
				if argv[2] != linkEntryName || argv[3] != linkMime {
					t.Errorf("xdg-mime %q", argv)
				}
				*def = argv[2]
				return "", nil
			}
			t.Errorf("ran %q", argv)
			return "", errors.New("no")
		},
	}
	return l, env, appimage, def
}

func TestLinuxLinkHandler(t *testing.T) {
	l, env, appimage, def := linuxLinkHarness(t)
	h := &LinkHandler{version: "1.2.3", plat: l}
	if s := h.State(); s.State != LinkHandlerNone {
		t.Fatalf("before: %+v", s)
	}
	if err := h.Set(true); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(env["XDG_DATA_HOME"], "applications", linkEntryName)
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"Exec=\"" + appimage + "\" %u", "MimeType=x-scheme-handler/termote;", "NoDisplay=true"} {
		if !strings.Contains(string(data), line+"\n") {
			t.Errorf("no %q in\n%s", line, data)
		}
	}
	if *def != linkEntryName || h.State().State != LinkHandlerThis {
		t.Fatalf("after: %q %+v", *def, h.State())
	}
	// The .deb's entry made the default since: another app opens them.
	*def = "termote-desktop.desktop"
	if s := h.State(); s.State != LinkHandlerOther {
		t.Fatalf("another default: %+v", s)
	}
	// Removing takes the entry and the default the button set, and leaves
	// every other line of mimeapps.list.
	*def = linkEntryName
	mimeapps := filepath.Join(env["XDG_CONFIG_HOME"], "mimeapps.list")
	other := "[Added Associations]\n" + linkMime + "=" + linkEntryName + ";\n[Default Applications]\ntext/html=firefox.desktop\n" +
		linkMime + "=" + linkEntryName + "\n"
	os.WriteFile(mimeapps, []byte(other), 0o600)
	if err := h.Set(false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the entry stayed")
	}
	got, _ := os.ReadFile(mimeapps)
	if string(got) != "[Added Associations]\n"+linkMime+"="+linkEntryName+";\n[Default Applications]\ntext/html=firefox.desktop\n" {
		t.Fatalf("mimeapps.list:\n%s", got)
	}
	if st, _ := os.Stat(mimeapps); st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", st.Mode())
	}
}

// Another copy's entry (an older AppImage) stays when this one removes.
func TestLinuxLinkHandlerKeepsAnothers(t *testing.T) {
	l, env, _, def := linuxLinkHarness(t)
	h := &LinkHandler{version: "1.2.3", plat: l}
	file := filepath.Join(env["XDG_DATA_HOME"], "applications", linkEntryName)
	data, _ := linkDesktopEntry("/elsewhere/Termote.AppImage")
	os.MkdirAll(filepath.Dir(file), 0o700)
	os.WriteFile(file, data, 0o644)
	*def = linkEntryName
	if s := h.State(); s.State != LinkHandlerOther {
		t.Fatalf("%+v", s)
	}
	if err := h.Set(false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatal("another copy's entry was removed")
	}
}

// Without xdg-mime the entry alone tells; setting it then fails.
func TestLinuxLinkHandlerNoXdgMime(t *testing.T) {
	l, _, _, _ := linuxLinkHarness(t)
	l.run = func(context.Context, ...string) (string, error) { return "", errors.New("not found") }
	h := &LinkHandler{version: "1.2.3", plat: l}
	if err := h.Set(true); err == nil {
		t.Fatal("set without xdg-mime")
	}
	if s := h.State(); s.State != LinkHandlerThis {
		t.Fatalf("%+v", s)
	}
}

func TestLinuxLinkHandlerWhere(t *testing.T) {
	l, env, _, _ := linuxLinkHarness(t)
	if l.installed() {
		t.Fatal("an AppImage counted as installed")
	}
	// The .deb or .rpm.
	exe := l.swap.selfExe
	l.swap.selfExe = func() (string, error) { return packagedExe, nil }
	if !l.installed() {
		t.Fatal("the package not installed")
	}
	l.swap.selfExe = exe
	l.tmp = func() string { return filepath.Dir(env["APPIMAGE"]) }
	if _, why := l.location(); why != AutostartReasonTemp {
		t.Fatalf("temp: %q", why)
	}
	env["APPDIR"] = "/proc"
	if _, why := l.location(); why != AutostartReasonExtracted {
		t.Fatalf("extracted: %q", why)
	}
	// No home and no XDG dirs: nothing to read or write.
	env["XDG_DATA_HOME"], env["XDG_CONFIG_HOME"] = "", "relative"
	l.home = func() (string, error) { return "", errors.New("no home") }
	if _, err := l.read(); err == nil {
		t.Fatal("read without a home")
	}
	if l.write("/a") == nil || l.remove() == nil {
		t.Fatal("changed without a home")
	}
	l.home = func() (string, error) { return "/home/u", nil }
	if l.file() != "/home/u/.local/share/applications/"+linkEntryName || l.configHome() != "/home/u/.config" {
		t.Fatalf("%q %q", l.file(), l.configHome())
	}
	if _, err := linkDesktopEntry("relative"); err == nil {
		t.Fatal("a relative path written")
	}
}

func TestDropMimeDefault(t *testing.T) {
	dir := t.TempDir()
	if err := dropMimeDefault(filepath.Join(dir, "none")); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "mimeapps.list")
	// The line in another group, or naming another app: left.
	keep := "[Removed Associations]\n" + linkMime + "=" + linkEntryName + "\n[Default Applications]\n" + linkMime + "=other.desktop\n"
	os.WriteFile(p, []byte(keep), 0o644)
	if err := dropMimeDefault(p); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(p); string(got) != keep {
		t.Fatalf("%s", got)
	}
	os.Remove(p)
	os.Mkdir(p, 0o700)
	if dropMimeDefault(p) == nil {
		t.Fatal("a directory read")
	}
}

// A symlinked mimeapps.list stays a link; the file it points to changes.
func TestDropMimeDefaultSymlink(t *testing.T) {
	dir := t.TempDir()
	real, link := filepath.Join(dir, "dotfiles-mimeapps.list"), filepath.Join(dir, "mimeapps.list")
	os.WriteFile(real, []byte("[Default Applications]\n"+linkMime+"="+linkEntryName+"\ntext/html=f.desktop\n"), 0o644)
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if err := dropMimeDefault(link); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Lstat(link); err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the link was replaced")
	}
	if got, _ := os.ReadFile(real); string(got) != "[Default Applications]\ntext/html=f.desktop\n" {
		t.Fatalf("%s", got)
	}
}

// An entry an older version wrote, its comment in English only, is still this
// copy's: it opens the links, using the button again rewrites it with every
// language's comment, and it is removed.
func TestLinuxLinkHandlerOldEntry(t *testing.T) {
	l, env, appimage, def := linuxLinkHarness(t)
	h := &LinkHandler{version: "1.2.3", plat: l}
	file := filepath.Join(env["XDG_DATA_HOME"], "applications", linkEntryName)
	old := "[Desktop Entry]\nType=Application\nName=Termote\nComment=Open termote:// links in Termote\n" +
		"Exec=\"" + appimage + "\" %u\nTryExec=" + appimage + "\nIcon=termote-desktop\nTerminal=false\nNoDisplay=true\n" +
		"MimeType=x-scheme-handler/termote;\n"
	put := func() {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(old), 0o644); err != nil {
			t.Fatal(err)
		}
		*def = linkEntryName
	}
	put()
	if s := h.State(); s.State != LinkHandlerThis {
		t.Fatalf("state: %+v", s)
	}
	if err := h.Set(false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("not removed")
	}
	put()
	if err := h.Set(true); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(file)
	// Only the comments differ from the old entry.
	comments := desktopComments("entry.link")
	if want := strings.Replace(old, "Comment=Open termote:// links in Termote\n", comments, 1); string(data) != want {
		t.Fatalf("rewritten:\n%s\nwant:\n%s", data, want)
	}
	if h.State().State != LinkHandlerThis {
		t.Fatalf("after: %+v", h.State())
	}
}
