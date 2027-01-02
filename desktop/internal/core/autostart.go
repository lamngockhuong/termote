package core

import (
	"bytes"
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Opening the app when the user logs in: off until the user turns it on in
// Settings > Desktop app. The app writes one registration of a fixed name
// per OS, in the user's own profile, whose command is the app's own path
// (found as self-update finds it) and the fixed flag AutostartFlag; nothing
// of it comes from the page:
//
//   - Windows: the value Termote of HKCU\...\CurrentVersion\Run;
//   - Linux: ~/.config/autostart/termote-desktop.desktop ($XDG_CONFIG_HOME);
//   - macOS: ~/Library/LaunchAgents/app.ohnice.termote.autostart.plist;
//   - the Microsoft Store's copy: the StartupTask TermoteStartup its package
//     declares, turned on and off through WinRT (startup_task_windows.go);
//     it writes no registry value and no file.
//
// The state is read from the OS each time, never kept in settings.json: the
// user may turn it off outside the app (Task Manager, the desktop's
// autostart tool), which the app reads and respects. A copy that cannot be
// registered (a build from source, a disk image, an extracted AppImage, a
// temporary folder) says why. At start, a registration that points at a
// file gone (or at self-update's .old) is pointed at this copy again; one
// that points at another copy still there is never taken over: the zip and
// the setup install share the config dir and the name.

// AutostartFlag is the flag the registration adds: the app opens hidden.
const AutostartFlag = "--autostart"

// AutostartState is what opening at login does now.
type AutostartState string

const (
	// AutostartOn: registered, and the OS runs it.
	AutostartOn AutostartState = "on"
	// AutostartOff: not registered.
	AutostartOff AutostartState = "off"
	// AutostartDisabledBySystem: registered, but the user turned it off in
	// the OS's own settings; the app does not turn it on again.
	AutostartDisabledBySystem AutostartState = "disabledBySystem"
	// AutostartUnverified: registered, but the OS does not tell whether it
	// runs (macOS: Login Items may turn it off).
	AutostartUnverified AutostartState = "unverified"
	// AutostartUnavailable: this copy cannot be registered (AutostartReason).
	AutostartUnavailable AutostartState = "unavailable"
	// AutostartManagedByPolicy: the organization's policy turned it on or
	// off (the Store's StartupTask); the app changes neither.
	AutostartManagedByPolicy AutostartState = "managedByPolicy"
)

// Why a copy cannot be registered: fixed words the page names.
const (
	AutostartReasonDev          = "dev"
	AutostartReasonDMG          = "dmg"
	AutostartReasonTranslocated = "translocated"
	AutostartReasonExtracted    = "extracted"
	AutostartReasonTemp         = "temp"
	AutostartReasonStore        = "store"
)

// ErrAutostartRefused is a turning on the app does not do: this copy cannot
// be registered, or the user turned it off in the OS's settings.
var ErrAutostartRefused = errors.New("opening at login cannot be changed here")

// errAutostartTimeout is a change the OS did not finish in time (the Store's
// StartupTask): it may still have happened, so the state is read again.
var errAutostartTimeout = errors.New("the OS did not answer in time")

// autostartEntry is the registration as the OS holds it.
type autostartEntry struct {
	// present: the registration of the fixed name exists.
	present bool
	// target is the path its command runs ("" when unreadable).
	target string
	// disabled: the user turned it off outside the app.
	disabled bool
	// policy: the organization's policy set it (present: on); the app
	// changes it neither way.
	policy bool
}

// autostartPlatform is one OS's registration.
type autostartPlatform interface {
	// location is the path to register for this copy, or why none.
	location() (path, reason string)
	read() (autostartEntry, error)
	write(path string) error
	remove() error
	// unverified: the OS does not tell whether a registration runs.
	unverified() bool
	// oldPath is what self-update renames path to while it swaps.
	oldPath(path string) string
	// samePath reports two paths naming one file (case-insensitive on
	// Windows).
	samePath(a, b string) bool
}

// Autostart reads and changes opening the app at login.
type Autostart struct {
	mu   sync.Mutex
	plat autostartPlatform
}

// NewAutostart is the registration of this copy, whose version is version
// (DevVersion never registers).
func NewAutostart(version string) *Autostart {
	return &Autostart{plat: newAutostartPlatform(version)}
}

// AutostartStatus is the state with, when unavailable, its reason.
type AutostartStatus struct {
	State  AutostartState
	Reason string
	// policyOn: managed by policy, which turned it on.
	policyOn bool
}

// On reports the switch's position: registered and not turned off.
func (s AutostartStatus) On() bool {
	return s.State == AutostartOn || s.State == AutostartUnverified ||
		(s.State == AutostartManagedByPolicy && s.policyOn)
}

// State reads what opening at login does now.
func (a *Autostart) State() AutostartStatus {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.stateLocked()
}

func (a *Autostart) stateLocked() AutostartStatus {
	if _, why := a.plat.location(); why != "" {
		return AutostartStatus{State: AutostartUnavailable, Reason: why}
	}
	e, err := a.plat.read()
	switch {
	case err != nil:
		return AutostartStatus{State: AutostartOff}
	case e.policy:
		return AutostartStatus{State: AutostartManagedByPolicy, policyOn: e.present}
	case !e.present:
		return AutostartStatus{State: AutostartOff}
	case e.disabled:
		return AutostartStatus{State: AutostartDisabledBySystem}
	case a.plat.unverified():
		return AutostartStatus{State: AutostartUnverified}
	}
	return AutostartStatus{State: AutostartOn}
}

// Set turns opening at login on or off. On is refused when this copy cannot
// be registered or the user turned it off in the OS's settings (the app
// never turns that on again), and does nothing when already registered (the
// copy registered first keeps it). Off removes the registration. Either is
// refused against the organization's policy, unless it already holds.
func (a *Autostart) Set(on bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !on {
		e, err := a.plat.read()
		switch {
		case err == nil && !e.present:
			return nil
		case err == nil && e.policy:
			return ErrAutostartRefused
		}
		return a.plat.remove()
	}
	path, why := a.plat.location()
	if why != "" {
		return ErrAutostartRefused
	}
	e, err := a.plat.read()
	if err != nil {
		return err
	}
	switch {
	case e.disabled:
		return ErrAutostartRefused
	case e.present:
		return nil
	case e.policy:
		return ErrAutostartRefused
	}
	return a.plat.write(path)
}

// Repair points a registration that is on at this copy again, only when the
// file it runs is gone or is this copy's .old of self-update: never one that
// runs another copy still there. It reports whether it wrote.
func (a *Autostart) Repair() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	path, why := a.plat.location()
	if why != "" {
		return false
	}
	e, err := a.plat.read()
	if err != nil || !e.present || e.disabled || e.policy || a.plat.samePath(e.target, path) {
		return false
	}
	if e.target != "" && !a.plat.samePath(e.target, a.plat.oldPath(path)) {
		if _, err := os.Stat(e.target); err == nil {
			return false
		}
	}
	return a.plat.write(path) == nil
}

// AutostartLaunch reports whether this launch is the OS's at login: the
// flag given, and no update's nonce (a new copy of an update always shows).
// A launch with an argument that starts with the link scheme never is: a
// launcher that split a link into arguments must not make it start hidden.
func AutostartLaunch(args []string, nonce string) bool {
	if nonce != "" || hasLinkArg(args) {
		return false
	}
	for _, a := range args {
		if a == AutostartFlag {
			return true
		}
	}
	return false
}

// underTemp reports whether path is in the temporary folder tmp (an
// archive opened in place, a download not moved). Both are resolved first:
// Windows' %TEMP% may hold a short 8.3 name, macOS's is behind /var's link.
func underTemp(path, tmp string) bool {
	if tmp == "" {
		return false
	}
	rel, err := filepath.Rel(resolvePath(tmp), resolvePath(path))
	return err == nil && rel != "." && !strings.HasPrefix(rel, "..")
}

// resolvePath is p with links and short names resolved as far as it
// exists, the rest kept as written.
func resolvePath(p string) string {
	p = filepath.Clean(p)
	rest := ""
	for {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Join(r, rest)
		}
		parent := filepath.Dir(p)
		if parent == p {
			return filepath.Join(p, rest)
		}
		rest = filepath.Join(filepath.Base(p), rest)
		p = parent
	}
}

// errAutostartPath is a path no registration may name.
var errAutostartPath = errors.New("the app's path cannot be registered")

// replaceFile writes data to path through a temporary file beside it,
// renamed over path (a link there is replaced, not written through), with
// mode.
func replaceFile(path string, data []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp, mode)
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// removeIfThere removes path; a path already gone is no error.
func removeIfThere(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Windows: the Run value's command, and Task Manager's StartupApproved.

// runValue is the Run value for exe: its path quoted, then the flag.
func runValue(exe string) string { return `"` + exe + `" ` + AutostartFlag }

// runTarget is the program a Run value starts: the quoted path, or the
// first word of an unquoted one.
func runTarget(cmd string) string {
	cmd = strings.TrimSpace(cmd)
	if rest, ok := strings.CutPrefix(cmd, `"`); ok {
		if i := strings.IndexByte(rest, '"'); i >= 0 {
			return rest[:i]
		}
		return ""
	}
	if i := strings.IndexByte(cmd, ' '); i >= 0 {
		return cmd[:i]
	}
	return cmd
}

// startupApprovedOff reads a StartupApproved\Run value: its first byte odd
// (0x03, 0x01) is turned off in Task Manager or Settings; even (0x02,
// 0x06), empty or missing is on.
func startupApprovedOff(v []byte) bool { return len(v) > 0 && v[0]&1 == 1 }

// Linux: the autostart .desktop file (Desktop Entry Specification).

// desktopEntryName is the autostart file's name.
const desktopEntryName = "termote-desktop.desktop"

// desktopExecArg is path as one quoted argument of an Exec key: the quoting
// rule's escapes (" ` $ \), then the string type's (\ again), and % doubled.
func desktopExecArg(path string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range path {
		switch r {
		case '"', '`', '$':
			b.WriteString(`\\`)
			b.WriteRune(r)
		case '\\':
			b.WriteString(`\\\\`)
		case '%':
			b.WriteString("%%")
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// desktopString is s as a value of the string type: \ escaped.
func desktopString(s string) string { return strings.ReplaceAll(s, `\`, `\\`) }

// desktopComments is the Comment key of an entry the app writes, one line per
// offered language: the text key in English, then each translation under its
// own locale (Comment[vi]; the specification writes zh-CN as zh_CN). The
// desktop picks by the session's language, not by the page's. Nothing reads a
// comment back: a file is known by its name and by what its Exec runs.
func desktopComments(key string) string {
	var b strings.Builder
	for _, lang := range locales {
		s := nativeTexts[lang][key]
		if s == "" {
			continue // the desktop shows the English one
		}
		name := "Comment"
		if lang != "en" {
			name += "[" + strings.ReplaceAll(lang, "-", "_") + "]"
		}
		b.WriteString(name + "=" + desktopString(s) + "\n")
	}
	return b.String()
}

// unixAbs reports whether p is an absolute path as Linux and macOS read it,
// on every OS the tests run on: the formats that name it are theirs.
func unixAbs(p string) bool { return strings.HasPrefix(p, "/") }

// desktopEntry is the autostart file that runs path hidden. TryExec makes
// the session skip it once the file is gone.
func desktopEntry(path string) ([]byte, error) {
	if hasControl(path) || !unixAbs(path) {
		return nil, errAutostartPath
	}
	var b bytes.Buffer
	b.WriteString("[Desktop Entry]\n")
	b.WriteString("Type=Application\n")
	b.WriteString("Name=Termote\n")
	b.WriteString(desktopComments("entry.autostart"))
	b.WriteString("Exec=" + desktopExecArg(path) + " " + AutostartFlag + "\n")
	b.WriteString("TryExec=" + desktopString(path) + "\n")
	b.WriteString("Terminal=false\n")
	b.WriteString("X-GNOME-Autostart-enabled=true\n")
	return b.Bytes(), nil
}

// unescapeDesktopString undoes the string type's escapes.
func unescapeDesktopString(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 's':
			b.WriteByte(' ')
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// execTarget is the program an Exec value runs: its first argument, quoted
// or not, with %% read as %.
func execTarget(exec string) string {
	s := strings.TrimSpace(unescapeDesktopString(exec))
	var b strings.Builder
	if rest, ok := strings.CutPrefix(s, `"`); ok {
		for i := 0; i < len(rest); i++ {
			switch c := rest[i]; {
			case c == '\\' && i+1 < len(rest):
				i++
				b.WriteByte(rest[i])
			case c == '"':
				return strings.ReplaceAll(b.String(), "%%", "%")
			default:
				b.WriteByte(c)
			}
		}
		return ""
	}
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		s = s[:i]
	}
	return strings.ReplaceAll(s, "%%", "%")
}

// parseDesktopEntry reads an autostart file: the program its Exec runs, and
// whether the desktop's tools turned it off (Hidden=true,
// X-GNOME-Autostart-enabled=false), in its [Desktop Entry] group only.
func parseDesktopEntry(data []byte) autostartEntry {
	e := autostartEntry{present: true}
	group := ""
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			group = line
			continue
		}
		if group != "[Desktop Entry]" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch k {
		case "Exec":
			e.target = execTarget(v)
		case "Hidden":
			if v == "true" {
				e.disabled = true
			}
		case "X-GNOME-Autostart-enabled":
			if v == "false" {
				e.disabled = true
			}
		}
	}
	return e
}

// macOS: the LaunchAgent's property list.

// launchAgentLabel is the LaunchAgent's label, and its file's name.
const launchAgentLabel = "app.ohnice.termote.autostart"

// launchAgentPlist is the LaunchAgent that runs exe, the app bundle's own
// executable (not through open(1), which would show the window), once at
// login, never again when it ends.
func launchAgentPlist(exe string) ([]byte, error) {
	if hasControl(exe) || !unixAbs(exe) {
		return nil, errAutostartPath
	}
	var b bytes.Buffer
	b.WriteString(xml.Header)
	b.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n")
	enc := xml.NewEncoder(&b)
	enc.Indent("", "\t")
	start := func(name string, attrs ...xml.Attr) {
		_ = enc.EncodeToken(xml.StartElement{Name: xml.Name{Local: name}, Attr: attrs})
	}
	end := func(name string) { _ = enc.EncodeToken(xml.EndElement{Name: xml.Name{Local: name}}) }
	text := func(name, s string) {
		start(name)
		_ = enc.EncodeToken(xml.CharData(s))
		end(name)
	}
	start("plist", xml.Attr{Name: xml.Name{Local: "version"}, Value: "1.0"})
	start("dict")
	text("key", "Label")
	text("string", launchAgentLabel)
	text("key", "ProgramArguments")
	start("array")
	text("string", exe)
	text("string", AutostartFlag)
	end("array")
	text("key", "RunAtLoad")
	start("true")
	end("true")
	text("key", "ProcessType")
	text("string", "Interactive")
	end("dict")
	end("plist")
	if err := enc.Flush(); err != nil {
		return nil, err
	}
	b.WriteByte('\n')
	return b.Bytes(), nil
}

// parseLaunchAgent reads a LaunchAgent's property list: the program its
// ProgramArguments run first, and Disabled.
func parseLaunchAgent(data []byte) autostartEntry {
	e := autostartEntry{present: true}
	dec := xml.NewDecoder(bytes.NewReader(data))
	var key, el string
	inArgs, first := false, true
	depth := 0
	for {
		tok, err := dec.Token()
		if err != nil {
			return e
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			el = t.Name.Local
			switch {
			case el == "array" && key == "ProgramArguments" && depth == 3:
				inArgs = true
			case el == "true" && key == "Disabled" && depth == 3:
				e.disabled = true
			}
		case xml.EndElement:
			if t.Name.Local == "array" && inArgs {
				inArgs = false
				key = ""
			}
			depth--
			el = ""
		case xml.CharData:
			switch {
			case el == "key" && depth == 3:
				key = string(t)
			case el == "string" && inArgs && first:
				e.target = string(t)
				first = false
			}
		}
	}
}
