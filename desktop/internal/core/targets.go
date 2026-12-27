package core

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unicode/utf16"
)

// A target is the Termote the app talks to: the one on this computer, or on
// Windows the one inside a WSL distro, reached through wsl.exe. The choice
// and each target's cookies are kept apart in the app's config dir.

// LocalTarget is the id of this computer's Termote.
const LocalTarget = "local"

// Target is one Termote the app can reach.
type Target struct {
	ID     string // LocalTarget or "wsl:<distro>"
	Label  string
	Distro string // the WSL distro, "" for this computer
	// bin is the Termote of this computer (Command finds it when "").
	bin string
}

// WSLTarget is the target of Termote inside distro.
func WSLTarget(distro string) Target {
	return Target{ID: "wsl:" + distro, Label: "WSL: " + distro, Distro: distro}
}

// NativeTarget is this computer's Termote, run as bin ("" finds it).
func NativeTarget(bin string) Target {
	return Target{ID: LocalTarget, Label: localLabel, bin: bin}
}

// Command is the argv that runs Termote with args on the target.
func (t Target) Command(args ...string) []string { return t.Tool("termote", args...) }

// toolNames are the commands Tool runs: termote, and brew to update a
// Homebrew install of it.
var toolNames = map[string]bool{"termote": true, "brew": true}

// toolScript is the code of the shell Tool runs inside WSL: the command is
// its $0 and the arguments its "$@", so neither is ever parsed as code. A
// termote not on the login shell's PATH (the installer's ~/.local/bin is
// not on every distro's) is run from the install's current version; with
// neither, exec fails with 127, which the link reads as not installed.
const toolScript = `c=$0
if [ "$c" = termote ] && ! command -v termote >/dev/null 2>&1; then
  f=${XDG_DATA_HOME:-$HOME/.local/share}/termote/current/bin/termote
  [ -x "$f" ] && c=$f
fi
exec "$c" "$@"`

// Tool is the argv that runs the command name with args on the target. name
// is one of toolNames, or an absolute path to one of them (a Homebrew
// prefix's bin); anything else is refused (nil, which runs nothing). Inside
// WSL a login shell runs it, so ~/.local/bin and Homebrew are on its PATH.
// On this computer a bare termote is found by findTermote.
func (t Target) Tool(name string, args ...string) []string {
	if !validTool(name) {
		return nil
	}
	if t.Distro != "" {
		return append([]string{"wsl.exe", "-d", t.Distro, "--exec", "/bin/sh", "-lc", toolScript, name}, args...)
	}
	bin := name
	if name == "termote" {
		if bin = t.bin; bin == "" {
			bin = findTermote(exec.LookPath, os.Getenv, runtime.GOOS)
		}
	}
	return append([]string{bin}, args...)
}

// validTool reports a name Tool runs: a bare name of toolNames, or a clean
// absolute path ending in one.
func validTool(name string) bool {
	if toolNames[name] {
		return true
	}
	slash := filepath.ToSlash(name)
	return path.IsAbs(slash) && path.Clean(slash) == slash && toolNames[path.Base(slash)]
}

// findTermote is this computer's Termote: the command on PATH, else where
// the installer or Homebrew puts it (an app started from a desktop menu may
// not have the user's shell PATH; the installer's current version when its
// `termote link` did not run), else "termote" (the start then fails as not
// installed).
func findTermote(lookPath func(string) (string, error), getenv func(string) string, goos string) string {
	if p, err := lookPath("termote"); err == nil && !strings.HasSuffix(strings.ToLower(p), ".cmd") {
		return p
	}
	var candidates []string
	if goos == "windows" {
		// The install's current version (scripts/install.ps1); its bin
		// dir on PATH holds a termote.cmd only.
		root := filepath.Join(getenv("LOCALAPPDATA"), "termote")
		if v, err := os.ReadFile(filepath.Join(root, "current.txt")); err == nil {
			if v := strings.TrimSpace(string(v)); v != "" && !strings.ContainsAny(v, `/\`) && v != ".." {
				candidates = append(candidates, filepath.Join(root, "versions", v, "bin", "termote.exe"))
			}
		}
	} else {
		home := getenv("HOME")
		data := getenv("XDG_DATA_HOME")
		if !filepath.IsAbs(data) {
			data = filepath.Join(home, ".local", "share")
		}
		candidates = append(candidates,
			filepath.Join(home, ".local", "bin", "termote"),
			filepath.Join(data, "termote", "current", "bin", "termote"),
			"/opt/homebrew/bin/termote",
			"/usr/local/bin/termote",
			"/home/linuxbrew/.linuxbrew/bin/termote",
		)
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return "termote"
}

// ParseWSLList reads `wsl.exe -l -q`: UTF-16LE unless WSL_UTF8=1 made it
// UTF-8, one distro per line. Docker Desktop's own distros are left out.
func ParseWSLList(out []byte) []string {
	text := wslText(out)
	var distros []string
	for line := range strings.SplitSeq(text, "\n") {
		name := strings.Trim(line, " \r\t\x00\ufeff")
		if name == "" || strings.HasPrefix(strings.ToLower(name), "docker-desktop") || !validDistro(name) {
			continue
		}
		distros = append(distros, name)
	}
	return distros
}

// wslText is what wsl.exe wrote of its own: UTF-16LE, unless WSL_UTF8=1
// made it UTF-8.
func wslText(out []byte) string {
	if len(out) < 2 || out[1] != 0 && (out[0] != 0xff || out[1] != 0xfe) {
		return string(out)
	}
	u := make([]uint16, 0, len(out)/2)
	for i := 0; i+1 < len(out); i += 2 {
		u = append(u, uint16(out[i])|uint16(out[i+1])<<8)
	}
	return string(utf16.Decode(u))
}

// validDistro is a distro name wsl.exe -d may be given.
func validDistro(name string) bool {
	if len(name) > 64 || strings.HasPrefix(name, "-") {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._-", r)) {
			return false
		}
	}
	return true
}

// Settings is what the app keeps in its config dir: the chosen target, the
// targets the app has signed in to once (automatic pairing runs on a
// target's first run only, so a sign-out or a revoke keeps its effect), and
// the app's own settings (app_settings.go), and the page's language, kept
// for the native dialogs and menu of the next start before a page loads
// ("en" or "vi"; SavedLocale).
type Settings struct {
	Target   string      `json:"target"`
	SignedIn []string    `json:"signedIn,omitempty"`
	App      AppSettings `json:"app"`
	Locale   string      `json:"locale,omitempty"`
	// RemoteAccess is, by target id, what was on when web access went off,
	// and the last names used (remote_access.go).
	RemoteAccess map[string]RemoteMemory `json:"remoteAccess,omitempty"`
}

// SettingsStore reads and writes the settings in dir, one change at a time.
type SettingsStore struct {
	mu  sync.Mutex
	dir string
	// debugRetired is the DebugSince of a debug setting ExpireDebug turned
	// off but could not save: App reads it as off, so a clock set back
	// never brings it back. retired: one is kept (a file without
	// debugSince has 0).
	debugRetired int64
	retired      bool
}

// NewSettingsStore returns the store of the settings in dir.
func NewSettingsStore(dir string) *SettingsStore { return &SettingsStore{dir: dir} }

// Load reads the settings.
func (s *SettingsStore) Load() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return LoadSettings(s.dir)
}

// SetTarget saves id as the chosen target.
func (s *SettingsStore) SetTarget(id string) error {
	return s.change(func(st *Settings) { st.Target = id })
}

// MarkSignedIn keeps that the app signed in to t; it is never cleared.
func (s *SettingsStore) MarkSignedIn(t Target) error {
	return s.change(func(st *Settings) {
		if !slices.Contains(st.SignedIn, t.ID) {
			st.SignedIn = append(st.SignedIn, t.ID)
		}
	})
}

// SignedIn reports whether the app signed in to t before: kept in the
// settings, or, from a version before they kept it, a cookie file of t's
// (written only when the server set or cleared a cookie of a sign-in).
func (s *SettingsStore) SignedIn(t Target) bool {
	if slices.Contains(s.Load().SignedIn, t.ID) {
		return true
	}
	_, err := os.Stat(CookiePath(s.dir, t))
	return err == nil
}

// SetLocale saves the page's language: only one the app speaks.
func (s *SettingsStore) SetLocale(locale string) error {
	if !slices.Contains(locales, locale) {
		return errors.New("unknown language")
	}
	return s.change(func(st *Settings) { st.Locale = locale })
}

// SavedLocale is the language saved in dir: "en" for none or one the app
// does not speak (the file is the user's to edit).
func SavedLocale(dir string) string {
	if l := LoadSettings(dir).Locale; slices.Contains(locales, l) {
		return l
	}
	return "en"
}

func (s *SettingsStore) change(fn func(*Settings)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := LoadSettings(s.dir)
	fn(&st)
	return SaveSettings(s.dir, st)
}

// ConfigDir is the app's own dir: <user config dir>/termote-desktop, on
// Windows under %LocalAppData% (os.UserCacheDir), not the roaming
// %AppData%: the device cookie kept there must not follow a roaming profile
// to a profile server or another machine. A packaged copy (the Store's) has
// a folder of its own, apart from a zip or setup install's.
func ConfigDir() (string, error) {
	return configDir(runtime.GOOS, Packaged(), os.UserConfigDir, os.UserCacheDir)
}

func configDir(goos string, packaged bool, config, local func() (string, error)) (string, error) {
	base := config
	if goos == "windows" {
		base = local
	}
	dir, err := base()
	if err != nil {
		return "", err
	}
	if packaged {
		return filepath.Join(dir, storeConfigName), nil
	}
	return filepath.Join(dir, "termote-desktop"), nil
}

// WebviewDataDir is the WebView2 data folder of the app whose config
// folder is dir: "" (WebView2's own, under the exe's name) unless packaged.
func WebviewDataDir(dir string) string { return webviewDataDir(Packaged(), dir) }

func webviewDataDir(packaged bool, dir string) string {
	if !packaged {
		return ""
	}
	return filepath.Join(dir, webviewDataName)
}

// LoadSettings reads the settings in dir; missing or unreadable ones are
// the zero value (no target chosen yet).
func LoadSettings(dir string) Settings {
	var s Settings
	if b, err := os.ReadFile(filepath.Join(dir, "settings.json")); err == nil {
		_ = json.Unmarshal(b, &s)
	}
	return s
}

// SaveSettings writes s in dir.
func SaveSettings(dir string, s Settings) error {
	b, _ := json.Marshal(s) // strings and booleans: it cannot fail
	return writePrivate(filepath.Join(dir, "settings.json"), b)
}

// CookiePath is where the cookies of target are kept in dir.
func CookiePath(dir string, t Target) string {
	name := "local"
	if t.Distro != "" {
		name = "wsl-" + t.Distro
	}
	return filepath.Join(dir, "cookies-"+name+".json")
}

// PickTarget is the target saved as id among targets, else the first.
func PickTarget(targets []Target, id string) Target {
	for _, t := range targets {
		if t.ID == id {
			return t
		}
	}
	return targets[0]
}
