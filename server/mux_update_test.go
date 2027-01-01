package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// muxTestEnv is a machine for classifying: files that exist, their
// contents, the dirs this user may write, the package owning each path.
type muxTestEnv struct {
	goos     string
	home     string
	vars     map[string]string
	files    map[string]string
	writable map[string]bool
	owners   map[string]string
	root     bool
	inCtr    bool
	// real maps a directory to where its symlinks lead.
	real map[string]string
}

func (m muxTestEnv) env() muxUpdateEnv {
	return muxUpdateEnv{
		goos: m.goos, home: m.home, root: m.root, container: m.inCtr,
		getenv: func(k string) string { return m.vars[k] },
		stat: func(p string) (fs.FileInfo, error) {
			if _, ok := m.files[p]; ok {
				return nil, nil
			}
			return nil, fs.ErrNotExist
		},
		readFile: func(p string) ([]byte, error) {
			if c, ok := m.files[p]; ok {
				return []byte(c), nil
			}
			return nil, fs.ErrNotExist
		},
		writable: func(d string) bool { return m.writable[d] },
		owner:    func(_ context.Context, p string) string { return m.owners[p] },
		// The machine's own resolution for a real directory (a test's
		// temporary one sits under a symlink on macOS).
		real: func(d string) string {
			if r, ok := m.real[d]; ok {
				return r
			}
			return muxRealDir(d)
		},
	}
}

const muxCrates = `{"installs":{"zellij 0.46.0 (registry+https://github.com/rust-lang/crates.io-index)":{"bins":["zellij"]},` +
	`"psmux 3.4.0 (registry+https://github.com/rust-lang/crates.io-index)":{"bins":["tmux.exe","psmux.exe","pmux.exe"]}}}`

func TestClassifyMuxBin(t *testing.T) {
	lx := muxTestEnv{goos: "linux", home: "/home/u",
		files: map[string]string{
			"/home/linuxbrew/.linuxbrew/bin/brew": "", "/home/u/.cargo/.crates2.json": muxCrates,
			"/opt/cargo/.crates2.json": muxCrates,
		},
		writable: map[string]bool{"/home/linuxbrew/.linuxbrew/Cellar": true},
		owners:   map[string]string{"/usr/bin/tmux": muxKindApt, "/usr/bin/zellij": muxKindPacman},
	}
	mac := muxTestEnv{goos: "darwin", home: "/Users/u",
		files:    map[string]string{"/opt/homebrew/bin/brew": "", "/usr/local/bin/brew": ""},
		writable: map[string]bool{"/opt/homebrew/Cellar": true},
		owners:   map[string]string{"/usr/local/bin/tmux": muxKindApt}, // never asked off Linux
	}
	win := muxTestEnv{goos: "windows", home: `C:\Users\u`,
		vars: map[string]string{"LOCALAPPDATA": `C:\Users\u\AppData\Local`, "USERPROFILE": `C:\Users\u`,
			"ProgramFiles": `C:\Program Files`, "ProgramData": `C:\ProgramData`},
		files: map[string]string{`C:\Users\u\.cargo\.crates2.json`: muxCrates},
	}
	with := func(e muxTestEnv, vars map[string]string) muxTestEnv {
		e.vars = vars
		return e
	}
	notWritable := lx
	notWritable.writable = nil
	asRoot := lx
	asRoot.root = true
	noBrew := lx
	noBrew.files = map[string]string{}
	ctr := lx
	ctr.inCtr = true
	// Fedora Atomic: /home is /var/home, the binary's path is resolved.
	atomic := lx
	atomic.files = map[string]string{"/home/linuxbrew/.linuxbrew/bin/brew": ""}
	atomic.writable = map[string]bool{"/home/linuxbrew/.linuxbrew/Cellar": true}
	atomic.real = map[string]string{"/home/linuxbrew/.linuxbrew/Cellar": "/var/home/linuxbrew/.linuxbrew/Cellar",
		"/home/u/.local/bin": "/var/home/u/.local/bin"}
	for _, c := range []struct {
		name     string
		e        muxTestEnv
		backend  string
		bin, res string
		kind     string
		prefix   string
		dir      string
		noWrite  bool
	}{
		{"linuxbrew", lx, "tmux", "/home/linuxbrew/.linuxbrew/bin/tmux", "/home/linuxbrew/.linuxbrew/Cellar/tmux/3.6a/bin/tmux", muxKindHomebrew, "/home/linuxbrew/.linuxbrew", "", false},
		{"linuxbrew read only", notWritable, "zellij", "/x", "/home/linuxbrew/.linuxbrew/Cellar/zellij/0.46.1/bin/zellij", muxKindHomebrew, "/home/linuxbrew/.linuxbrew", "", true},
		{"linuxbrew as root", asRoot, "herdr", "/x", "/home/linuxbrew/.linuxbrew/Cellar/herdr/0.9.5/bin/herdr", muxKindHomebrew, "/home/linuxbrew/.linuxbrew", "", true},
		{"another formula", lx, "tmux", "/x", "/home/linuxbrew/.linuxbrew/Cellar/tmux-head/1/bin/tmux", muxKindManual, "", "", false},
		{"no brew beside", noBrew, "tmux", "/x", "/home/linuxbrew/.linuxbrew/Cellar/tmux/3.6a/bin/tmux", muxKindManual, "", "", false},
		{"container", ctr, "tmux", "/usr/bin/tmux", "/usr/bin/tmux", muxKindContainer, "", "", false},
		{"nix", lx, "tmux", "/x", "/nix/store/abc-tmux-3.6a/bin/tmux", muxKindNix, "", "", false},
		{"mise", lx, "herdr", "/x", "/home/u/.local/share/mise/installs/herdr/0.9.5/herdr", muxKindMise, "", "", false},
		{"mise data dir", with(lx, map[string]string{"MISE_DATA_DIR": "/data/mise"}), "zellij", "/x", "/data/mise/installs/zellij/0.46.1/zellij", muxKindMise, "", "", false},
		{"linuxbrew under a symlinked /home", atomic, "tmux", "/x", "/var/home/linuxbrew/.linuxbrew/Cellar/tmux/3.6a/bin/tmux", muxKindHomebrew, "/home/linuxbrew/.linuxbrew", "", false},
		{"herdr installer under a symlinked home", atomic, "herdr", "/x", "/var/home/u/.local/bin/herdr", muxKindHerdrSelf, "", "", false},
		{"herdr installer", lx, "herdr", "/home/u/.local/bin/herdr", "/home/u/.local/bin/herdr", muxKindHerdrSelf, "", "", false},
		{"herdr install dir", with(lx, map[string]string{"HERDR_INSTALL_DIR": "/opt/hd/"}), "herdr", "/x", "/opt/hd/herdr", muxKindHerdrSelf, "", "", false},
		{"herdr elsewhere", lx, "herdr", "/x", "/home/u/bin/herdr", muxKindManual, "", "", false},
		{"hc installer", lx, "hc", "/home/u/.local/bin/hc", "/home/u/.local/bin/herdr-core", muxKindHcSelf, "", "", false},
		{"hc install dir", with(lx, map[string]string{"HC_INSTALL_DIR": "/opt/hc"}), "hc", "/x", "/opt/hc/herdr-core", muxKindHcSelf, "", "", false},
		{"herdr-core as herdr", lx, "herdr", "/x", "/home/u/.local/bin/herdr-core", muxKindManual, "", "", false},
		{"cargo", lx, "zellij", "/x", "/home/u/.cargo/bin/zellij", muxKindCargo, "", "/home/u/.cargo/bin", false},
		{"cargo home", with(lx, map[string]string{"CARGO_HOME": "/opt/cargo"}), "zellij", "/x", "/opt/cargo/bin/zellij", muxKindCargo, "", "/opt/cargo/bin", false},
		{"cargo, not its crate", lx, "tmux", "/x", "/home/u/.cargo/bin/tmux", muxKindManual, "", "", false},
		{"cargo subdir", lx, "zellij", "/x", "/home/u/.cargo/bin/x/zellij", muxKindManual, "", "", false},
		{"snap", lx, "tmux", "/snap/bin/tmux", "/usr/bin/snap", muxKindSnap, "", "", false},
		{"apt", lx, "tmux", "/usr/bin/tmux", "/usr/bin/tmux", muxKindApt, "", "", false},
		{"pacman", lx, "zellij", "/usr/bin/zellij", "/usr/bin/zellij", muxKindPacman, "", "", false},
		{"by hand", lx, "zellij", "/usr/local/bin/zellij", "/usr/local/bin/zellij", muxKindManual, "", "", false},
		{"homebrew", mac, "zellij", "/opt/homebrew/bin/zellij", "/opt/homebrew/Cellar/zellij/0.46.1/bin/zellij", muxKindHomebrew, "/opt/homebrew", "", false},
		{"intel homebrew", mac, "tmux", "/usr/local/bin/tmux", "/usr/local/Cellar/tmux/3.6a/bin/tmux", muxKindHomebrew, "/usr/local", "", true},
		{"macports", mac, "tmux", "/opt/local/bin/tmux", "/opt/local/bin/tmux", muxKindMacPorts, "", "", false},
		{"Herdr Core.app", mac, "hc", "/Users/u/.local/bin/hc", "/Users/u/Applications/Herdr Core.app/Contents/MacOS/herdr-core", muxKindHcSelf, "", "", false},
		{"no owner asked on macOS", mac, "tmux", "/usr/local/bin/tmux", "/usr/local/bin/tmux", muxKindManual, "", "", false},
		{"winget", win, "psmux", "x", `C:\Users\u\AppData\Local\Microsoft\WinGet\Packages\marlocarlo.psmux_Microsoft.Winget.Source_8wekyb3d8bbwe\tmux.exe`, muxKindWinget, "", "", false},
		{"winget machine", win, "psmux", "x", `C:\Program Files\WinGet\Packages\marlocarlo.psmux_x\tmux.exe`, muxKindWingetMachine, "", "", false},
		{"scoop", win, "psmux", "x", `C:\Users\u\scoop\apps\psmux\current\tmux.exe`, muxKindScoop, "", "", false},
		{"scoop dir", with(win, map[string]string{"SCOOP": `D:\scoop`, "ProgramData": `C:\ProgramData`}), "psmux", "x", `D:\Scoop\shims\tmux.exe`, muxKindScoop, "", "", false},
		{"scoop global", win, "psmux", "x", `C:\ProgramData\scoop\apps\psmux\current\tmux.exe`, muxKindScoopGlobal, "", "", false},
		{"choco", win, "psmux", "x", `C:\ProgramData\chocolatey\lib\psmux\tools\tmux.exe`, muxKindChoco, "", "", false},
		{"psmux setup", win, "psmux", "x", `C:\Users\u\AppData\Local\psmux\tmux.exe`, muxKindPsmuxSetup, "", "", false},
		{"psmux cargo", win, "psmux", "x", `C:\Users\u\.cargo\bin\TMUX.EXE`, muxKindCargo, "", `C:\Users\u\.cargo\bin`, false},
		{"herdr on Windows", win, "herdr", "x", `C:\Users\u\AppData\Local\Programs\Herdr\versions\0.9.5\herdr.exe`, muxKindHerdrSelf, "", "", false},
		{"herdr's release folder on Windows", win, "herdr", `C:\Users\u\AppData\Local\Programs\Herdr\bin\herdr.exe`, `C:\Users\u\.herdr\packages\standalone\releases\0.9.5-x86_64-pc-windows-msvc\herdr.exe`, muxKindHerdrSelf, "", "", false},
		{"hc on Windows", win, "hc", "x", `c:\users\u\appdata\local\programs\herdr-core\herdr-core.exe`, muxKindHcSelf, "", "", false},
		{"Windows by hand", win, "psmux", "x", `D:\tools\tmux.exe`, muxKindManual, "", "", false},
		{"no LOCALAPPDATA", with(win, nil), "herdr", "x", `\Programs\Herdr\herdr.exe`, muxKindManual, "", "", false},
		{"no LOCALAPPDATA for hc", with(win, nil), "hc", "x", `\Programs\herdr-core\herdr-core.exe`, muxKindManual, "", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := classifyMuxBin(context.Background(), c.e.env(), c.backend, c.bin, c.res)
			if in.Kind != c.kind || in.Prefix != c.prefix || in.Dir != c.dir || in.NoWrite != c.noWrite || in.Bin != c.bin || in.Resolved != c.res {
				t.Errorf("= %+v, want %s prefix %q dir %q noWrite %v", in, c.kind, c.prefix, c.dir, c.noWrite)
			}
		})
	}
}

// cargo's list read wrongly, or too large, is no cargo install.
func TestClassifyMuxCargoList(t *testing.T) {
	for _, list := range []string{"{", `{"installs":{"zellij":{"bins":["zellij"]}}}`, strings.Repeat(" ", 4<<20+1)} {
		e := muxTestEnv{goos: "linux", home: "/h", files: map[string]string{"/h/.cargo/.crates2.json": list}}
		in := classifyMuxBin(context.Background(), e.env(), "zellij", "/h/.cargo/bin/zellij", "/h/.cargo/bin/zellij")
		want := muxKindManual
		if strings.HasPrefix(list, `{"installs"`) {
			want = muxKindCargo // a key without a version still names the crate
		}
		if in.Kind != want {
			t.Errorf("list %.20q: %s, want %s", list, in.Kind, want)
		}
	}
}

func TestMuxUpdateArgv(t *testing.T) {
	lx := muxTestEnv{goos: "linux", files: map[string]string{"/c/bin/cargo": ""}}
	both := muxTestEnv{goos: "linux", files: map[string]string{"/c/bin/cargo": "", "/c/bin/cargo-binstall": ""}}
	win := muxTestEnv{goos: "windows", files: map[string]string{`C:\c\bin\cargo.exe`: ""}}
	for _, c := range []struct {
		e       muxTestEnv
		backend string
		in      muxInstall
		latest  string
		want    []string
	}{
		{lx, "tmux", muxInstall{Kind: muxKindHomebrew, Prefix: "/opt/homebrew", Package: "tmux"}, "", []string{"/opt/homebrew/bin/brew", "upgrade", "--formula", "tmux"}},
		{lx, "tmux", muxInstall{Kind: muxKindHomebrew, Prefix: "/opt/homebrew", Package: "tmux", NoWrite: true}, "", nil},
		{lx, "herdr", muxInstall{Kind: muxKindHerdrSelf, Bin: "/h/.local/bin/herdr"}, "0.9.6", []string{"/h/.local/bin/herdr", "update"}},
		{lx, "hc", muxInstall{Kind: muxKindHcSelf, Bin: "/h/.local/bin/hc"}, "0.1.23", []string{"/h/.local/bin/hc", "update", "--version", "0.1.23", "--json"}},
		{lx, "hc", muxInstall{Kind: muxKindHcSelf, Bin: "/h/.local/bin/hc"}, "", nil},
		{both, "zellij", muxInstall{Kind: muxKindCargo, Dir: "/c/bin", Package: "zellij"}, "", []string{"/c/bin/cargo-binstall", "-y", "--disable-strategies", "quick-install", "zellij"}},
		{lx, "zellij", muxInstall{Kind: muxKindCargo, Dir: "/c/bin", Package: "zellij"}, "", []string{"/c/bin/cargo", "install", "--locked", "zellij"}},
		{muxTestEnv{goos: "linux"}, "zellij", muxInstall{Kind: muxKindCargo, Dir: "/c/bin", Package: "zellij"}, "", nil},
		{win, "zellij", muxInstall{Kind: muxKindCargo, Dir: `C:\c\bin`, Package: "zellij"}, "", []string{`C:\c\bin\cargo.exe`, "install", "--locked", "zellij"}},
		// Never psmux's: it ends every session.
		{win, "psmux", muxInstall{Kind: muxKindCargo, Dir: `C:\c\bin`, Package: "psmux"}, "", nil},
		{lx, "herdr", muxInstall{Kind: muxKindHcSelf}, "", nil},
		{lx, "tmux", muxInstall{Kind: muxKindHerdrSelf}, "", nil},
		{lx, "psmux", muxInstall{Kind: muxKindHcSelf}, "", nil},
		{lx, "hc", muxInstall{Kind: muxKindHomebrew, Prefix: "/p"}, "", nil},
		{lx, "tmux", muxInstall{Kind: muxKindApt}, "", nil},
	} {
		if got := muxUpdateArgv(c.e.env(), c.backend, c.in, c.latest); !slices.Equal(got, c.want) {
			t.Errorf("%s %+v = %q, want %q", c.backend, c.in, got, c.want)
		}
	}
}

func TestMuxShownCommand(t *testing.T) {
	for _, c := range []struct {
		backend string
		in      muxInstall
		cmd     string
		warn    string
	}{
		{"tmux", muxInstall{Kind: muxKindHomebrew, Prefix: "/opt/homebrew", Package: "tmux"}, "/opt/homebrew/bin/brew upgrade --formula tmux", muxWarnBrewNotWritable},
		{"tmux", muxInstall{Kind: muxKindApt, Package: "tmux"}, "sudo apt install --only-upgrade tmux", ""},
		{"tmux", muxInstall{Kind: muxKindDnf, Package: "tmux"}, "sudo dnf upgrade tmux", ""},
		{"tmux", muxInstall{Kind: muxKindZypper, Package: "tmux"}, "sudo zypper update tmux", ""},
		{"zellij", muxInstall{Kind: muxKindPacman, Package: "zellij"}, "sudo pacman -Syu", ""},
		{"zellij", muxInstall{Kind: muxKindApk, Package: "zellij"}, "sudo apk upgrade zellij", ""},
		{"tmux", muxInstall{Kind: muxKindMacPorts, Package: "tmux"}, "sudo port selfupdate && sudo port upgrade tmux", ""},
		{"tmux", muxInstall{Kind: muxKindSnap, Package: "tmux"}, "sudo snap refresh tmux", ""},
		{"zellij", muxInstall{Kind: muxKindNix, Package: "zellij"}, "nix profile upgrade zellij", ""},
		{"herdr", muxInstall{Kind: muxKindMise, Package: "herdr"}, "mise upgrade herdr", ""},
		{"psmux", muxInstall{Kind: muxKindCargo, Package: "psmux"}, "cargo install --locked psmux", ""},
		{"psmux", muxInstall{Kind: muxKindWinget}, "winget upgrade --id marlocarlo.psmux --exact", ""},
		{"psmux", muxInstall{Kind: muxKindWingetMachine}, "winget upgrade --id marlocarlo.psmux --exact", muxWarnElevated},
		{"psmux", muxInstall{Kind: muxKindScoop}, "scoop update psmux", ""},
		{"psmux", muxInstall{Kind: muxKindScoopGlobal}, "scoop update -g psmux", muxWarnElevated},
		{"psmux", muxInstall{Kind: muxKindChoco}, "choco upgrade psmux -y", muxWarnElevated},
		{"herdr", muxInstall{Kind: muxKindHerdrSelf, Bin: "/h/My Tools/herdr"}, "'/h/My Tools/herdr' update", ""},
		{"hc", muxInstall{Kind: muxKindHcSelf, Bin: `C:\Users\u\hc.exe`}, `C:\Users\u\hc.exe update`, ""},
		{"hc", muxInstall{Kind: muxKindManual, Bin: "/usr/local/bin/hc"}, "/usr/local/bin/hc update", ""},
		{"herdr", muxInstall{Kind: muxKindManual, Bin: "/opt/it's/herdr"}, `'/opt/it'\''s/herdr' update`, ""},
		{"zellij", muxInstall{Kind: muxKindManual}, "", ""},
		{"psmux", muxInstall{Kind: muxKindPsmuxSetup}, "", ""},
		{"tmux", muxInstall{Kind: muxKindContainer}, "", ""},
	} {
		cmd, warn := muxShownCommand("linux", c.backend, c.in)
		if cmd != c.cmd || warn != c.warn {
			t.Errorf("%s %s = %q %q, want %q %q", c.backend, c.in.Kind, cmd, warn, c.cmd, c.warn)
		}
	}
	for b, want := range map[string]string{"zellij": "zellij-org/zellij", "psmux": "psmux/psmux", "tmux": "tmux/tmux", "herdr": "", "hc": ""} {
		if got := muxReleaseURL(b); want == "" && got != "" || want != "" && !strings.Contains(got, "https://github.com/"+want+"/releases") {
			t.Errorf("muxReleaseURL(%s) = %q", b, got)
		}
	}
}

func TestParseMuxVersion(t *testing.T) {
	for _, c := range []struct{ backend, out, want string }{
		{"tmux", "tmux 3.6a\n", "3.6a"},
		{"tmux", "tmux next-3.7", "next-3.7"},
		{"tmux", "tmux master", ""},
		{"tmux", "tmux 3.6; rm -rf /", ""},
		{"psmux", "tmux 3.4.0\npsmux 3.4.0 (abc 2026-10-13)\n", "3.4.0"},
		{"zellij", "zellij 0.46.1\n", "0.46.1"},
		{"herdr", "herdr 0.9.5", "0.9.5"},
		{"herdr", "herdr 1.0.0-rc.1 (build x)", "1.0.0-rc.1"},
		{"hc", "hc 0.1.21\n", "0.1.21"},
		{"hc", "hc 0.1", ""},
		{"zellij", "", ""},
		{"zellij", "zellij 0.46.1\x1b[31m", ""},
	} {
		if got := parseMuxVersion(c.backend, c.out); got != c.want {
			t.Errorf("parseMuxVersion(%s, %q) = %q, want %q", c.backend, c.out, got, c.want)
		}
	}
	if !slices.Equal(muxVersionArgs("tmux"), []string{"-V"}) || !slices.Equal(muxVersionArgs("psmux"), []string{"-V"}) || !slices.Equal(muxVersionArgs("hc"), []string{"--version"}) {
		t.Error("muxVersionArgs")
	}
}

func TestMuxNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"3.6", "3.6a", true},
		{"3.6a", "3.6b", true},
		{"3.6b", "3.6a", false},
		{"3.6a", "3.6a", false},
		{"3.5a", "3.6", true},
		{"next-3.6", "3.6", false},
		{"0.45.0", "0.46.1", true},
		{"0.46.1", "0.45.0", false},
		{"1.0.0-rc.1", "1.0.0", true},
		{"1.0.0", "1.0.0-rc.1", false},
		{"", "1.0.0", false},
		{"1.0.0", "", false},
		{"x", "1.0.0", false},
	} {
		if got := muxNewer(c.a, c.b); got != c.want {
			t.Errorf("muxNewer(%q, %q) = %v", c.a, c.b, got)
		}
	}
	if muxThree("1.2-rc") != "1.2.0-rc" || muxThree("1.2.3") != "1.2.3" {
		t.Error("muxThree")
	}
}

func TestMuxIsAbs(t *testing.T) {
	for _, c := range []struct {
		goos, p string
		want    bool
	}{
		{"linux", "/usr/bin/tmux", true},
		{"linux", "tmux", false},
		{"linux", "", false},
		{"windows", `C:\x\tmux.exe`, true},
		{"windows", `c:/x/tmux.exe`, true},
		{"windows", `\\srv\share\tmux.exe`, true},
		{"windows", `\\`, false},
		{"windows", `C:tmux.exe`, false},
		{"windows", `\x\tmux.exe`, false},
		{"windows", `1:\x`, false},
		{"windows", "/usr/bin/tmux", false},
	} {
		if got := muxIsAbs(c.goos, c.p); got != c.want {
			t.Errorf("muxIsAbs(%s, %q) = %v", c.goos, c.p, got)
		}
	}
}

func TestMuxQuoteWords(t *testing.T) {
	if got := muxQuoteWords("windows", []string{`C:\Users\First Last\herdr.exe`, "update", "a'b"}); got != `& 'C:\Users\First Last\herdr.exe' update 'a''b'` {
		t.Errorf("PowerShell = %s", got)
	}
	if got := muxQuoteWords("linux", []string{"/a/b", "x y", "a'b", "--v=1,2"}); got != `/a/b 'x y' 'a'\''b' --v=1,2` {
		t.Errorf("= %s", got)
	}
}

// muxFakeUpdater is an updater whose machine, binary, version output and
// sources are the test's.
type muxFakeUpdater struct {
	*muxUpdater
	got  map[string]int // reads of each source
	urls map[string]string
	errs map[string]error
	brew string
	bErr error
}

func newMuxFakeUpdater(t *testing.T, backend string, e muxTestEnv, bin, version string) *muxFakeUpdater {
	t.Helper()
	f := &muxFakeUpdater{got: map[string]int{}, urls: map[string]string{}, errs: map[string]error{}}
	src := &muxLatestSource{now: time.Now, cache: map[string]muxLatestEntry{},
		get: func(_ context.Context, url string) ([]byte, error) {
			f.got[url]++
			if err := f.errs[url]; err != nil {
				return nil, err
			}
			return []byte(f.urls[url]), nil
		},
		brew: func(_ context.Context, brew, formula string) ([]byte, error) {
			f.got["brew "+brew+" "+formula]++
			return []byte(f.brew), f.bErr
		}}
	f.muxUpdater = &muxUpdater{backend: backend, env: e.env(), latest: src,
		resolve:       func() (string, error) { return bin, nil },
		output:        func(context.Context, string, ...string) ([]byte, error) { return []byte(version), nil },
		serverVersion: func(context.Context) string { return "" }}
	return f
}

func muxInfoIs(t *testing.T, got muxUpdateInfo, want muxUpdateInfo) {
	t.Helper()
	if got.Backend != want.Backend || got.Kind != want.Kind || got.Version != want.Version || got.ServerVersion != want.ServerVersion ||
		got.Latest != want.Latest || got.Newer != want.Newer || got.Action != want.Action || got.Command != want.Command ||
		got.URL != want.URL || !slices.Equal(got.Warnings, want.Warnings) {
		t.Errorf("info = %+v\n want %+v", got, want)
	}
}

// A Homebrew tmux (resolved through a real symlink): a button for brew's
// newer version; current, pinned or unread gives none or the command.
func TestMuxUpdateCheckHomebrew(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no Homebrew on Windows (and its symlinks)")
	}
	// The prefix is reached through a symlink, as macOS's temporary dirs
	// (/var is /private/var) and Fedora Atomic's /home are: the binary's
	// path is resolved, the prefix as Homebrew names it is not.
	dir := filepath.Join(t.TempDir(), "prefix")
	if err := os.Symlink(t.TempDir(), dir); err != nil {
		t.Fatal(err)
	}
	cellar := dir + "/Cellar/tmux/3.6a/bin"
	if err := os.MkdirAll(cellar, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, cellar+"/tmux", "")
	if err := os.MkdirAll(dir+"/bin", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(cellar+"/tmux", dir+"/bin/tmux"); err != nil {
		t.Fatal(err)
	}
	e := muxTestEnv{goos: "linux", home: "/nowhere", files: map[string]string{dir + "/bin/brew": ""}, writable: map[string]bool{dir + "/Cellar": true}}
	saved := muxBrewPrefixesFor
	t.Cleanup(func() { muxBrewPrefixesFor = saved })
	muxBrewPrefixesFor = func(string) []string { return []string{dir} }
	f := newMuxFakeUpdater(t, "tmux", e, dir+"/bin/tmux", "tmux 3.6a\n")

	brew := dir + "/bin/brew"
	f.brew = `{"formulae":[{"name":"tmux","installed_versions":["3.6a"],"current_version":"3.6b","pinned":false}],"casks":[]}`
	c := f.check(context.Background(), false)
	muxInfoIs(t, c.info, muxUpdateInfo{Backend: "tmux", Kind: muxKindHomebrew, Version: "3.6a", Latest: "3.6b", Newer: true,
		Action: muxActionButton, Command: brew + " upgrade --formula tmux"})
	if !slices.Equal(c.argv, []string{brew, "upgrade", "--formula", "tmux"}) {
		t.Errorf("argv = %q", c.argv)
	}
	if steps := f.steps(context.Background()); len(steps) != 1 || !slices.Equal(steps[0], c.argv) {
		t.Errorf("steps = %q", steps)
	}
	if f.got["brew "+brew+" tmux"] != 2 {
		t.Errorf("brew asked %d times: steps reads it again", f.got["brew "+brew+" tmux"])
	}

	f.brew = `{"formulae":[{"name":"tmux","current_version":"3.6b","pinned":true}]}`
	c = f.check(context.Background(), true)
	muxInfoIs(t, c.info, muxUpdateInfo{Backend: "tmux", Kind: muxKindHomebrew, Version: "3.6a", Latest: "3.6b", Newer: true,
		Action: muxActionCommand, Command: brew + " upgrade --formula tmux", Warnings: []string{muxWarnPinned}})

	f.brew = `{"formulae":[],"casks":[]}`
	c = f.check(context.Background(), true)
	muxInfoIs(t, c.info, muxUpdateInfo{Backend: "tmux", Kind: muxKindHomebrew, Version: "3.6a", Latest: "3.6a", Action: muxActionNone})
	if f.steps(context.Background()) != nil {
		t.Error("steps for a current formula")
	}

	f.bErr = errors.New("brew broke")
	c = f.check(context.Background(), true)
	muxInfoIs(t, c.info, muxUpdateInfo{Backend: "tmux", Kind: muxKindHomebrew, Version: "3.6a", Action: muxActionCommand,
		Command: brew + " upgrade --formula tmux", Warnings: []string{muxWarnCheckFailed}})
	f.bErr = nil

	// A Cellar this user cannot write: brew's command, its version still read.
	f.env.writable = func(string) bool { return false }
	f.brew = `{"formulae":[{"name":"tmux","current_version":"3.6b"}]}`
	c = f.check(context.Background(), true)
	muxInfoIs(t, c.info, muxUpdateInfo{Backend: "tmux", Kind: muxKindHomebrew, Version: "3.6a", Latest: "3.6b", Newer: true,
		Action: muxActionCommand, Command: brew + " upgrade --formula tmux", Warnings: []string{muxWarnBrewNotWritable}})
	f.brew = `{"formulae":[]}`
	c = f.check(context.Background(), true)
	muxInfoIs(t, c.info, muxUpdateInfo{Backend: "tmux", Kind: muxKindHomebrew, Version: "3.6a", Latest: "3.6a",
		Action: muxActionNone})

	// A server running as root never runs brew: the command alone.
	f.env.root = true
	asked := f.got["brew "+brew+" tmux"]
	c = f.check(context.Background(), true)
	muxInfoIs(t, c.info, muxUpdateInfo{Backend: "tmux", Kind: muxKindHomebrew, Version: "3.6a", Action: muxActionCommand,
		Command: brew + " upgrade --formula tmux", Warnings: []string{muxWarnBrewNotWritable}})
	if f.got["brew "+brew+" tmux"] != asked {
		t.Error("brew ran as root")
	}
}

// A distro's tmux: its command, nothing read from the network; a server
// older than the binary says to restart it.
func TestMuxUpdateCheckDistro(t *testing.T) {
	e := muxTestEnv{goos: "linux", home: "/h", owners: map[string]string{"/usr/bin/tmux": muxKindApt}}
	f := newMuxFakeUpdater(t, "tmux", e, "/usr/bin/tmux", "tmux 3.6a")
	f.serverVersion = func(context.Context) string { return "3.4" }
	c := f.check(context.Background(), false)
	muxInfoIs(t, c.info, muxUpdateInfo{Backend: "tmux", Kind: muxKindApt, Version: "3.6a", ServerVersion: "3.4", Action: muxActionCommand,
		Command: "sudo apt install --only-upgrade tmux", Warnings: []string{muxWarnRestartBackend}})
	if len(f.got) != 0 || c.argv != nil {
		t.Errorf("read %v, argv %q", f.got, c.argv)
	}
	// By hand: tmux's release page.
	f.env.owner = func(context.Context, string) string { return "" }
	f.serverVersion = func(context.Context) string { return "3.6a" }
	c = f.check(context.Background(), false)
	muxInfoIs(t, c.info, muxUpdateInfo{Backend: "tmux", Kind: muxKindManual, Version: "3.6a", ServerVersion: "3.6a", Action: muxActionCommand,
		URL: muxReleaseURL("tmux")})
}

func TestMuxUpdateCheckHerdr(t *testing.T) {
	e := muxTestEnv{goos: "linux", home: "/h"}
	f := newMuxFakeUpdater(t, "herdr", e, "/h/.local/bin/herdr", "herdr 0.9.5")
	f.serverVersion = func(context.Context) string { return "0.9.4" }
	f.urls[muxHerdrManifestURL] = `{"version":"0.9.6","protocol":22,"endpoint_generation":1}`
	c := f.check(context.Background(), false)
	muxInfoIs(t, c.info, muxUpdateInfo{Backend: "herdr", Kind: muxKindHerdrSelf, Version: "0.9.5", ServerVersion: "0.9.4", Latest: "0.9.6", Newer: true,
		Action: muxActionButton, Command: "/h/.local/bin/herdr update", Warnings: []string{muxWarnRestartBackend}})
	// The cache answers the route; a run reads the manifest again.
	f.check(context.Background(), false)
	if f.got[muxHerdrManifestURL] != 1 {
		t.Errorf("manifest read %d times", f.got[muxHerdrManifestURL])
	}
	f.urls[muxHerdrManifestURL] = `{"version":"0.10.0","protocol":23}`
	if steps := f.steps(context.Background()); steps != nil {
		t.Errorf("steps for another protocol = %q", steps)
	}
	c = f.check(context.Background(), false)
	muxInfoIs(t, c.info, muxUpdateInfo{Backend: "herdr", Kind: muxKindHerdrSelf, Version: "0.9.5", ServerVersion: "0.9.4", Latest: "0.10.0", Newer: true,
		Action: muxActionNone, Warnings: []string{muxWarnRestartBackend, muxWarnProtocol}})
	f.errs[muxHerdrManifestURL] = errors.New("offline")
	c = f.check(context.Background(), true)
	muxInfoIs(t, c.info, muxUpdateInfo{Backend: "herdr", Kind: muxKindHerdrSelf, Version: "0.9.5", ServerVersion: "0.9.4",
		Action: muxActionCommand, Command: "/h/.local/bin/herdr update", Warnings: []string{muxWarnRestartBackend, muxWarnCheckFailed}})
	// Current.
	delete(f.errs, muxHerdrManifestURL)
	f.urls[muxHerdrManifestURL] = `{"version":"0.9.5","protocol":22}`
	f.serverVersion = func(context.Context) string { return "" }
	c = f.check(context.Background(), true)
	muxInfoIs(t, c.info, muxUpdateInfo{Backend: "herdr", Kind: muxKindHerdrSelf, Version: "0.9.5", Latest: "0.9.5", Action: muxActionNone})
	// A manifest that says nothing usable.
	for _, bad := range []string{`{"version":"0.9.6"}`, `{"version":"x","protocol":22}`, `[`} {
		f.urls[muxHerdrManifestURL] = bad
		if c = f.check(context.Background(), true); c.info.Action != muxActionCommand || !slices.Contains(c.info.Warnings, muxWarnCheckFailed) {
			t.Errorf("manifest %s: %+v", bad, c.info)
		}
	}
}

// Herdr from Homebrew: brew's version, Herdr's manifest for the protocol.
func TestMuxUpdateCheckHerdrHomebrew(t *testing.T) {
	saved := muxBrewPrefixesFor
	t.Cleanup(func() { muxBrewPrefixesFor = saved })
	muxBrewPrefixesFor = func(string) []string { return []string{"/p"} }
	e := muxTestEnv{goos: "linux", home: "/h", files: map[string]string{"/p/bin/brew": ""}, writable: map[string]bool{"/p/Cellar": true}}
	f := newMuxFakeUpdater(t, "herdr", e, "/p/Cellar/herdr/0.9.5/bin/herdr", "herdr 0.9.5")
	f.brew = `{"formulae":[{"name":"herdr","current_version":"0.9.6"}]}`
	f.urls[muxHerdrManifestURL] = `{"version":"0.9.6","protocol":22}`
	c := f.check(context.Background(), false)
	if c.info.Action != muxActionButton || !slices.Equal(c.argv, []string{"/p/bin/brew", "upgrade", "--formula", "herdr"}) {
		t.Fatalf("= %+v %q", c.info, c.argv)
	}
	// The manifest is ahead of brew: its protocol says nothing of brew's.
	f.urls[muxHerdrManifestURL] = `{"version":"0.10.0","protocol":22}`
	if c = f.check(context.Background(), true); c.info.Action != muxActionCommand || !slices.Equal(c.info.Warnings, []string{muxWarnCheckFailed}) || c.argv != nil {
		t.Errorf("manifest ahead = %+v", c.info)
	}
	f.brew = `{"formulae":[{"name":"herdr","current_version":"0.10.0"}]}`
	f.urls[muxHerdrManifestURL] = `{"version":"0.10.0","protocol":23}`
	if c = f.check(context.Background(), true); c.info.Action != muxActionNone || !slices.Equal(c.info.Warnings, []string{muxWarnProtocol}) {
		t.Errorf("another protocol = %+v", c.info)
	}
	f.errs[muxHerdrManifestURL] = errors.New("offline")
	if c = f.check(context.Background(), true); c.info.Action != muxActionCommand || !slices.Equal(c.info.Warnings, []string{muxWarnCheckFailed}) || c.argv != nil {
		t.Errorf("no manifest = %+v", c.info)
	}
}

func TestMuxUpdateCheckHc(t *testing.T) {
	e := muxTestEnv{goos: "linux", home: "/h"}
	f := newMuxFakeUpdater(t, "hc", e, "/h/.local/bin/herdr-core", "hc 0.1.21\n")
	f.urls[muxHcManifestURL] = `{"version":"0.1.23","generation":1}`
	c := f.check(context.Background(), false)
	muxInfoIs(t, c.info, muxUpdateInfo{Backend: "hc", Kind: muxKindHcSelf, Version: "0.1.21", Latest: "0.1.23", Newer: true,
		Action: muxActionButton, Command: "/h/.local/bin/herdr-core update --version 0.1.23 --json"})
	f.urls[muxHcManifestURL] = `{"version":"0.2.0","generation":2}`
	if c = f.check(context.Background(), true); c.info.Action != muxActionNone || !slices.Equal(c.info.Warnings, []string{muxWarnProtocol}) {
		t.Errorf("generation 2 = %+v", c.info)
	}
	f.output = func(context.Context, string, ...string) ([]byte, error) { return []byte("hc 0.1.1"), nil }
	f.urls[muxHcManifestURL] = `{"version":"0.1.15","generation":1}`
	if c = f.check(context.Background(), true); c.info.Action != muxActionNone || !slices.Equal(c.info.Warnings, []string{muxWarnBelowMinimum}) {
		t.Errorf("below the minimum = %+v", c.info)
	}
	// An hc put in place by hand: its own updater's command.
	f.resolve = func() (string, error) { return "/opt/hc", nil }
	f.urls[muxHcManifestURL] = `{"version":"0.1.23","generation":1}`
	c = f.check(context.Background(), true)
	muxInfoIs(t, c.info, muxUpdateInfo{Backend: "hc", Kind: muxKindManual, Version: "0.1.1", Latest: "0.1.23", Newer: true,
		Action: muxActionCommand, Command: "/opt/hc update"})
	for _, bad := range []string{`{"version":"0.1.23"}`, `{"generation":1}`} {
		f.urls[muxHcManifestURL] = bad
		if c = f.check(context.Background(), true); !slices.Contains(c.info.Warnings, muxWarnCheckFailed) {
			t.Errorf("manifest %s: %+v", bad, c.info)
		}
	}
}

func TestMuxUpdateCheckZellijCargo(t *testing.T) {
	gh := muxGitHubLatestURL["zellij"]
	e := muxTestEnv{goos: "linux", home: "/h", files: map[string]string{"/h/.cargo/.crates2.json": muxCrates, "/h/.cargo/bin/cargo": ""}}
	f := newMuxFakeUpdater(t, "zellij", e, "/h/.cargo/bin/zellij", "zellij 0.46.0")
	f.urls[gh] = `{"tag_name":"v0.46.1"}`
	c := f.check(context.Background(), false)
	muxInfoIs(t, c.info, muxUpdateInfo{Backend: "zellij", Kind: muxKindCargo, Version: "0.46.0", Latest: "0.46.1", Newer: true,
		Action: muxActionButton, Command: "/h/.cargo/bin/cargo install --locked zellij"})
	f.urls[gh] = `{"tag_name":"v0.44.0"}`
	f.output = func(context.Context, string, ...string) ([]byte, error) { return []byte("zellij 0.43.0"), nil }
	if c = f.check(context.Background(), true); c.info.Action != muxActionNone || !slices.Equal(c.info.Warnings, []string{muxWarnBelowMinimum}) {
		t.Errorf("below the minimum = %+v", c.info)
	}
	// No cargo beside the binary: the command, never PATH's cargo.
	e.files = map[string]string{"/h/.cargo/.crates2.json": muxCrates}
	f.env = e.env()
	f.urls[gh] = `{"tag_name":"v0.46.1"}`
	c = f.check(context.Background(), true)
	muxInfoIs(t, c.info, muxUpdateInfo{Backend: "zellij", Kind: muxKindCargo, Version: "0.43.0", Latest: "0.46.1", Newer: true,
		Action: muxActionCommand, Command: "cargo install --locked zellij"})
	// A draft or a pre-release is no release.
	for _, bad := range []string{`{"tag_name":"v0.47.0","prerelease":true}`, `{"tag_name":"v0.47.0","draft":true}`, `{"tag_name":"nightly"}`} {
		f.urls[gh] = bad
		if c = f.check(context.Background(), true); !slices.Contains(c.info.Warnings, muxWarnCheckFailed) {
			t.Errorf("release %s: %+v", bad, c.info)
		}
	}
}

// A copy by hand, or psmux: the release page or the manager's command;
// psmux always says it ends every session.
func TestMuxUpdateCheckReleasePages(t *testing.T) {
	gh := muxGitHubLatestURL["zellij"]
	f := newMuxFakeUpdater(t, "zellij", muxTestEnv{goos: "linux", home: "/h"}, "/usr/local/bin/zellij", "zellij 0.46.1")
	f.urls[gh] = `{"tag_name":"v0.46.1"}`
	muxInfoIs(t, f.check(context.Background(), false).info, muxUpdateInfo{Backend: "zellij", Kind: muxKindManual, Version: "0.46.1", Latest: "0.46.1", Action: muxActionNone})
	f.urls[gh] = `{"tag_name":"v0.47.0"}`
	muxInfoIs(t, f.check(context.Background(), true).info, muxUpdateInfo{Backend: "zellij", Kind: muxKindManual, Version: "0.46.1", Latest: "0.47.0", Newer: true,
		Action: muxActionCommand, URL: muxReleaseURL("zellij")})

}

func TestMuxUpdateCheckWindowsPsmux(t *testing.T) {
	// The classification of a Windows install, through check: a path
	// absolute on this host stands for it.
	win := muxTestEnv{goos: "windows", home: `C:\Users\u`, vars: map[string]string{"LOCALAPPDATA": `C:\Users\u\AppData\Local`}}
	p := newMuxFakeUpdater(t, "psmux", win, `C:\Users\u\AppData\Local\Microsoft\WinGet\Packages\marlocarlo.psmux_x\tmux.exe`, "tmux 3.3.0\npsmux 3.3.0\n")
	p.urls[muxGitHubLatestURL["psmux"]] = `{"tag_name":"v3.4.0"}`
	c := p.check(context.Background(), false)
	muxInfoIs(t, c.info, muxUpdateInfo{Backend: "psmux", Kind: muxKindWinget, Version: "3.3.0", Latest: "3.4.0", Newer: true,
		Action: muxActionCommand, Command: "winget upgrade --id marlocarlo.psmux --exact", Warnings: []string{muxWarnEndsSessions}})
	if c.argv != nil {
		t.Errorf("argv %q", c.argv)
	}
	p.urls[muxGitHubLatestURL["psmux"]] = `{"tag_name":"v3.3.0"}`
	muxInfoIs(t, p.check(context.Background(), true).info, muxUpdateInfo{Backend: "psmux", Kind: muxKindWinget, Version: "3.3.0", Latest: "3.3.0",
		Action: muxActionNone, Warnings: []string{muxWarnEndsSessions}})
	p.errs[muxGitHubLatestURL["psmux"]] = errors.New("rate limited")
	muxInfoIs(t, p.check(context.Background(), true).info, muxUpdateInfo{Backend: "psmux", Kind: muxKindWinget, Version: "3.3.0",
		Action: muxActionCommand, Command: "winget upgrade --id marlocarlo.psmux --exact", Warnings: []string{muxWarnEndsSessions, muxWarnCheckFailed}})
}

// No binary, a relative one, a container: nothing to run.
func TestMuxUpdateCheckNothing(t *testing.T) {
	f := newMuxFakeUpdater(t, "zellij", muxTestEnv{goos: "linux", home: "/h"}, "zellij", "")
	muxInfoIs(t, f.check(context.Background(), false).info, muxUpdateInfo{Backend: "zellij", Kind: muxKindNotFound, Action: muxActionNone})
	f.resolve = func() (string, error) { return "", errors.New("not in PATH") }
	muxInfoIs(t, f.check(context.Background(), false).info, muxUpdateInfo{Backend: "zellij", Kind: muxKindNotFound, Action: muxActionNone})
	c := newMuxFakeUpdater(t, "tmux", muxTestEnv{goos: "linux", home: "/h", inCtr: true}, "/usr/bin/tmux", "tmux 3.4")
	muxInfoIs(t, c.check(context.Background(), false).info, muxUpdateInfo{Backend: "tmux", Kind: muxKindContainer, Version: "3.4", Action: muxActionNone})
	if len(c.got) != 0 {
		t.Errorf("a container read %v", c.got)
	}
	// A version that does not read: no version, no newer.
	c = newMuxFakeUpdater(t, "tmux", muxTestEnv{goos: "linux", home: "/h"}, "/usr/bin/tmux", "")
	c.output = func(context.Context, string, ...string) ([]byte, error) { return nil, errors.New("exit 1") }
	if info := c.check(context.Background(), false).info; info.Version != "" || info.Newer {
		t.Errorf("= %+v", info)
	}
}

func TestNewMuxUpdater(t *testing.T) {
	if newMuxUpdater(&fakeMux{}) != nil {
		t.Error("a fake backend has an updater")
	}
	savedPsmux := tmuxIsPsmux
	t.Cleanup(func() { tmuxIsPsmux = savedPsmux })
	for psmux, want := range map[bool]string{false: "tmux", true: "psmux"} {
		tmuxIsPsmux = psmux
		if u := newMuxUpdater(tmuxMux{}); u == nil || u.backend != want {
			t.Fatalf("tmux = %+v", u)
		}
	}
	tmuxIsPsmux = savedPsmux
	z := newMuxUpdater(&zellijMux{})
	if z == nil || z.backend != "zellij" || z.serverVersion(context.Background()) != "" {
		t.Fatalf("zellij = %+v", z)
	}
	h := &herdrMux{}
	h.version.Store("0.9.5")
	hu := newMuxUpdater(h)
	if hu == nil || hu.backend != "herdr" || hu.serverVersion(context.Background()) != "0.9.5" {
		t.Fatalf("herdr = %+v", hu)
	}
	if v := newMuxUpdater(&herdrMux{}).serverVersion(context.Background()); v != "" {
		t.Errorf("no ping yet = %q", v)
	}
	hc := newMuxUpdater(&hcMux{client: &hcClient{bin: "/h/.local/bin/hc"}})
	if bin, err := hc.resolve(); hc.backend != "hc" || bin != "/h/.local/bin/hc" || err != nil {
		t.Errorf("hc = %s %v", bin, err)
	}
	dir := t.TempDir()
	if muxRealDir(dir+"/missing") != dir+"/missing" {
		t.Error("a missing dir was changed")
	}
	// Windows needs a privilege for symlinks.
	if err := os.Symlink(dir, dir+"/link"); err == nil && muxRealDir(dir+"/link") != muxRealDir(dir) {
		t.Errorf("muxRealDir = %q", muxRealDir(dir+"/link"))
	}
	// An env without its own resolution resolves as the machine does.
	if r := (muxUpdateEnv{}).realDir(dir + "/missing"); r != dir+"/missing" {
		t.Errorf("realDir = %q", r)
	}
	if e := defaultMuxUpdateEnv(); e.real == nil || e.getenv == nil || e.stat == nil || e.readFile == nil || e.writable == nil || e.owner == nil {
		t.Error("defaultMuxUpdateEnv leaves a field empty")
	}
}

func TestMuxLookPathAndOutput(t *testing.T) {
	if _, err := muxLookPath("termote-no-such-binary"); err == nil {
		t.Error("found a missing binary")
	}
	sh, err := muxLookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	// This checks that the output is read and parsed, not the route's 5 second
	// bound: Git for Windows' sh can take longer than that to exit on a loaded
	// runner, and the deadline then ends it after it printed everything.
	setMuxUpdateVersionWait(t, time.Minute)
	out, err := muxOutput(context.Background(), sh, "-c", "echo tmux 3.6a")
	if err != nil || parseMuxVersion("tmux", string(out)) != "3.6a" {
		t.Errorf("muxOutput = %q %v", out, err)
	}
	t.Setenv("PATH", ".")
	if _, err := muxLookPath("sh"); err == nil {
		t.Error("a relative PATH entry was taken")
	}
	// A name with a slash is taken as it is: a relative one is refused.
	if runtime.GOOS != "windows" {
		dir := t.TempDir()
		writeFile(t, dir+"/tmux", "#!/bin/sh\n")
		if err := os.Chmod(dir+"/tmux", 0o755); err != nil {
			t.Fatal(err)
		}
		t.Chdir(dir)
		if _, err := muxLookPath("./tmux"); err == nil {
			t.Error("a relative path was taken")
		}
	}
}

func setMuxUpdateVersionWait(t *testing.T, d time.Duration) {
	t.Helper()
	saved := muxUpdateVersionWait
	muxUpdateVersionWait = d
	t.Cleanup(func() { muxUpdateVersionWait = saved })
}

// A command still running at muxUpdateVersionWait is ended with an error; on
// Windows that error is "exit status 1" (TerminateProcess), the failure a slow
// sh exit gave the test above. The wait holds even when a child of the command
// keeps stdout open: Git for Windows' bin/sh.exe is a launcher whose bash
// outlives it, and sh may run sleep as its child. What it printed is the next
// test's: a loaded machine may not even start sh within this wait.
func TestMuxOutputDeadline(t *testing.T) {
	sh, err := muxLookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	setMuxUpdateVersionWait(t, 300*time.Millisecond)
	start := time.Now()
	_, err = muxOutput(context.Background(), sh, "-c", "echo tmux 3.6a; sleep 10")
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("muxOutput took %v past a 300ms wait", took)
	}
	checkMuxOutputEnded(t, err)
}

// A command ended while it still runs gives what it had printed. The end comes
// once sh says it has printed, however long it took to start: muxOutput has one
// context for its own wait and its caller's end.
func TestMuxOutputEndedKeepsOutput(t *testing.T) {
	sh, err := muxLookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	setMuxUpdateVersionWait(t, time.Minute)
	ctx, end := context.WithCancel(context.Background())
	defer end()
	printed := filepath.Join(t.TempDir(), "printed")
	ended := make(chan time.Time, 1)
	go func() {
		for ctx.Err() == nil {
			if _, err := os.Stat(printed); err == nil {
				ended <- time.Now()
				end()
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()
	out, err := muxOutput(ctx, sh, "-c", `echo tmux 3.6a; : > "$1"; sleep 10`, "sh", filepath.ToSlash(printed))
	select {
	case at := <-ended:
		if took := time.Since(at); took > 5*time.Second {
			t.Errorf("muxOutput took %v past its end", took)
		}
	default:
		t.Fatalf("muxOutput = %q %v before it was ended", out, err)
	}
	checkMuxOutputEnded(t, err)
	if string(out) != "tmux 3.6a\n" {
		t.Errorf("output = %q", out)
	}
}

func checkMuxOutputEnded(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("a command past its end was not ended")
	}
	if runtime.GOOS == "windows" && err.Error() != "exit status 1" {
		t.Errorf("err = %v", err)
	}
}

// A command that exits at once while its child writes the version later,
// within the wait, still gives that version: the wait bounds the read, not
// the command's own exit.
func TestMuxOutputChildWritesWithinWait(t *testing.T) {
	sh, err := muxLookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	setMuxUpdateVersionWait(t, 10*time.Second)
	out, err := muxOutput(context.Background(), sh, "-c", "(sleep 2; echo tmux 3.6a) & exit 0")
	if err != nil || parseMuxVersion("tmux", string(out)) != "3.6a" {
		t.Errorf("muxOutput = %q %v", out, err)
	}
}

func TestMuxPackageOwner(t *testing.T) {
	if k := muxPackageOwner(context.Background(), "/termote/no/such/file"); k != "" {
		t.Errorf("a missing file is owned by %q", k)
	}
	saved := muxZypperPath
	t.Cleanup(func() { muxZypperPath = saved })
	for _, z := range []string{"/termote/no/zypper", "/"} {
		muxZypperPath = z
		muxPackageOwner(context.Background(), "/termote/no/such/file")
	}
	if _, err := os.Stat("/usr/bin/dpkg-query"); err == nil {
		if k := muxPackageOwner(context.Background(), "/usr/bin/dpkg-query"); k != muxKindApt {
			t.Errorf("dpkg-query is owned by %q", k)
		}
	}
}

// The running tmux server's version, read through a stand-in tmux (never
// the user's server); none when it fails.
func TestTmuxServerVersion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a shell script stands for tmux")
	}
	dir := t.TempDir()
	bin := dir + "/tmux"
	writeFile(t, bin, "#!/bin/sh\n[ \"$*\" = 'display-message -p #{version}' ] && echo 3.5a && exit 0\nexit 1\n")
	if err := os.Chmod(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	savedBin, savedSock := tmuxBin, tmuxSocket
	t.Cleanup(func() { tmuxBin, tmuxSocket = savedBin, savedSock })
	tmuxBin, tmuxSocket = bin, ""
	if v := tmuxServerVersion(context.Background()); v != "3.5a" {
		t.Errorf("= %q", v)
	}
	tmuxBin = dir + "/missing"
	if v := tmuxServerVersion(context.Background()); v != "" {
		t.Errorf("no tmux = %q", v)
	}
	// The updater resolves tmux, Zellij and Herdr through PATH.
	t.Setenv("PATH", dir)
	tmuxBin = "tmux"
	if p, err := newMuxUpdater(tmuxMux{}).resolve(); err != nil || p != bin {
		t.Errorf("tmux resolve = %q %v", p, err)
	}
	if _, err := newMuxUpdater(&zellijMux{}).resolve(); err == nil {
		t.Error("found a Zellij that is not there")
	}
	if _, err := newMuxUpdater(&herdrMux{}).resolve(); err == nil {
		t.Error("found a Herdr that is not there")
	}
}

func TestMuxDirWritable(t *testing.T) {
	dir := t.TempDir()
	if runtime.GOOS == "windows" {
		if muxDirWritable(dir) {
			t.Error("Windows has no Cellar to write")
		}
		return
	}
	if !muxDirWritable(dir) {
		t.Error("a temporary dir is not writable")
	}
	if muxDirWritable(dir + "/missing") {
		t.Error("a missing dir is writable")
	}
	if os.Geteuid() != 0 {
		if err := os.Chmod(dir, 0o500); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(dir, 0o700)
		if muxDirWritable(dir) {
			t.Error("a read-only dir is writable")
		}
	}
	if _, ok := muxUnder("linux", "/a/b", ""); ok {
		t.Error("an empty dir holds everything")
	}
}

// Settings suggests a move to the users of tmux, psmux and Zellij only, and
// not in a container, whose backend comes with its image.
func TestMuxUpdateSuggestsAMove(t *testing.T) {
	first := osMuxes("linux", hostArch())[0]
	for _, c := range []struct {
		backend   string
		container bool
		want      string
	}{{"tmux", false, first}, {"zellij", false, first}, {"herdr", false, ""}, {"hc", false, ""}, {"tmux", true, ""}} {
		f := newMuxFakeUpdater(t, c.backend, muxTestEnv{goos: "linux", home: "/nowhere"}, "/usr/bin/"+c.backend, "")
		f.env.container = c.container
		if got := f.check(context.Background(), false).info.SwitchTo; got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
}
