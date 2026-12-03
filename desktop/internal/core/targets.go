package core

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf16"
)

// A target is the termote the app talks to: the one on this computer, or on
// Windows the one inside a WSL distro, reached through wsl.exe. The choice
// and each target's cookies are kept apart in the app's config dir.

// LocalTarget is the id of this computer's termote.
const LocalTarget = "local"

// Target is one termote the app can reach.
type Target struct {
	ID     string // LocalTarget or "wsl:<distro>"
	Label  string
	Distro string // the WSL distro, "" for this computer
	// bin is the termote of this computer (Command finds it when "").
	bin string
}

// WSLTarget is the target of termote inside distro.
func WSLTarget(distro string) Target {
	return Target{ID: "wsl:" + distro, Label: "WSL: " + distro, Distro: distro}
}

// NativeTarget is this computer's termote, run as bin ("" finds it).
func NativeTarget(bin string) Target {
	return Target{ID: LocalTarget, Label: "This computer", bin: bin}
}

// Command is the argv that runs termote with args on the target. Inside
// WSL a login shell runs it, so ~/.local/bin and Homebrew are on its PATH;
// the arguments go to it as "$@", never through the shell's parsing.
func (t Target) Command(args ...string) []string {
	if t.Distro != "" {
		return append([]string{"wsl.exe", "-d", t.Distro, "--exec", "/bin/sh", "-lc", `exec termote "$@"`, "termote"}, args...)
	}
	bin := t.bin
	if bin == "" {
		bin = findTermote(exec.LookPath, os.Getenv, runtime.GOOS)
	}
	return append([]string{bin}, args...)
}

// findTermote is this computer's termote: the command on PATH, else where
// the installer or Homebrew puts it (an app started from a desktop menu may
// not have the user's shell PATH), else "termote" (the start then fails as
// not installed).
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
		candidates = append(candidates,
			filepath.Join(home, ".local", "bin", "termote"),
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
	text := string(out)
	if len(out) >= 2 && (out[1] == 0 || out[0] == 0xff && out[1] == 0xfe) {
		u := make([]uint16, 0, len(out)/2)
		for i := 0; i+1 < len(out); i += 2 {
			u = append(u, uint16(out[i])|uint16(out[i+1])<<8)
		}
		text = string(utf16.Decode(u))
	}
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

// Settings is what the app keeps in its config dir: the chosen target.
type Settings struct {
	Target string `json:"target"`
}

// ConfigDir is the app's own dir: <user config dir>/termote-desktop, on
// Windows under %LocalAppData% (os.UserCacheDir), not the roaming
// %AppData%: the device cookie kept there must not follow a roaming profile
// to a profile server or another machine.
func ConfigDir() (string, error) {
	return configDir(runtime.GOOS, os.UserConfigDir, os.UserCacheDir)
}

func configDir(goos string, config, local func() (string, error)) (string, error) {
	base := config
	if goos == "windows" {
		base = local
	}
	dir, err := base()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "termote-desktop"), nil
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
	b, _ := json.Marshal(s) // a string: it cannot fail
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
