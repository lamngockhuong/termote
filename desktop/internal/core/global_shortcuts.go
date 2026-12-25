package core

import (
	"errors"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
)

// Global shortcuts: two fixed actions of the app (show or hide Termote, go
// to the next waiting agent) on keys the user picks in Settings > Desktop
// app, which fire while another app has focus. None by default: nothing is
// registered with the OS until a key is chosen. The page sends a chord as
// the PWA's shortcuts write it ("Mod+Shift+P", from KeyboardEvent.code);
// AcceleratorFromChord takes only keys of an allowlist with a modifier
// besides Shift, never a key of the app's own, and turns it into a Wails
// accelerator. The app sees only the presses of what it registered.

// ShortcutAction names one of the app's global shortcuts.
type ShortcutAction string

const (
	// ShortcutToggle shows the main window, or hides it when it is in
	// front.
	ShortcutToggle ShortcutAction = "toggle"
	// ShortcutNextWaiting brings the main window forward and has its page
	// open the next agent that waits.
	ShortcutNextWaiting ShortcutAction = "nextWaiting"
)

// ShortcutActions are every action, in the order Settings lists them.
var ShortcutActions = []ShortcutAction{ShortcutToggle, ShortcutNextWaiting}

// ShortcutSettings are the chords kept, "" for none.
type ShortcutSettings struct {
	Toggle      string `json:"toggle,omitempty"`
	NextWaiting string `json:"nextWaiting,omitempty"`
}

// Chord is the chord of action a.
func (s ShortcutSettings) Chord(a ShortcutAction) string {
	if a == ShortcutNextWaiting {
		return s.NextWaiting
	}
	return s.Toggle
}

func (s *ShortcutSettings) setChord(a ShortcutAction, chord string) {
	if a == ShortcutNextWaiting {
		s.NextWaiting = chord
		return
	}
	s.Toggle = chord
}

// SetShortcut keeps the chord of action a ("" for none).
func (s *SettingsStore) SetShortcut(a ShortcutAction, chord string) error {
	return s.change(func(st *Settings) { st.App.Shortcuts.setChord(a, chord) })
}

// ShortcutStatus is what a shortcut does now.
type ShortcutStatus string

const (
	// ShortcutNone: no key chosen.
	ShortcutNone ShortcutStatus = "none"
	// ShortcutActive: registered, it fires.
	ShortcutActive ShortcutStatus = "active"
	// ShortcutTaken: another app or the system holds the key; nothing is
	// registered.
	ShortcutTaken ShortcutStatus = "taken"
	// ShortcutRequested: asked of the desktop portal (Wayland), which
	// decides the final key.
	ShortcutRequested ShortcutStatus = "requested"
	// ShortcutRefused: the portal did not grant the shortcuts.
	ShortcutRefused ShortcutStatus = "refused"
	// ShortcutUnsupported: this desktop has no way to give the app a
	// global shortcut.
	ShortcutUnsupported ShortcutStatus = "unsupported"
)

// ShortcutMode is how the OS gives the app global shortcuts.
type ShortcutMode string

const (
	// ShortcutsDirect: the app grabs the key itself and learns at once
	// whether it got it (Windows, macOS, X11).
	ShortcutsDirect ShortcutMode = "direct"
	// ShortcutsPortal: the desktop portal binds it (Wayland); a refusal
	// comes later, through the app's error handler.
	ShortcutsPortal ShortcutMode = "portal"
	// ShortcutsUnsupported: no way (Wayland without the portal's
	// GlobalShortcuts).
	ShortcutsUnsupported ShortcutMode = "unsupported"
)

// ShortcutModeFor is the mode of this session: on Linux under Wayland the
// portal's, when it offers GlobalShortcuts. Wails picks its backend the
// same way (XDG_SESSION_TYPE, else WAYLAND_DISPLAY).
func ShortcutModeFor(goos string, getenv func(string) string, portal func() bool) ShortcutMode {
	if goos != "linux" || !waylandSession(getenv) {
		return ShortcutsDirect
	}
	if portal() {
		return ShortcutsPortal
	}
	return ShortcutsUnsupported
}

// CurrentShortcutMode is ShortcutModeFor this process.
func CurrentShortcutMode(goos string) ShortcutMode {
	return ShortcutModeFor(goos, os.Getenv, GlobalShortcutsPortal)
}

func waylandSession(getenv func(string) string) bool {
	switch strings.ToLower(getenv("XDG_SESSION_TYPE")) {
	case "wayland":
		return true
	case "x11":
		return false
	}
	return getenv("WAYLAND_DISPLAY") != ""
}

// PortalRefusal reports an error Wails' Wayland backend gives its error
// handler when the portal did not bind the shortcuts. Wails 3.2.0 starts
// each one with this text (global_shortcut_linux_portal.go); a test keeps
// it, and the release guide asks to check it on a Wails upgrade.
func PortalRefusal(err error) bool {
	return err != nil && strings.HasPrefix(err.Error(), "global shortcuts:")
}

var (
	// ErrBadShortcut: the chord is not one the app takes.
	ErrBadShortcut = errors.New("this key cannot be a global shortcut")
	// ErrShortcutTaken: the OS refused it, another app holds it.
	ErrShortcutTaken = errors.New("another app uses this key")
)

// maxChord bounds a chord's text.
const maxChord = 64

// chordKeys are the keys a global shortcut may end with (KeyboardEvent.code
// names, as the PWA writes them) and the key of Wails' accelerator; A-Z,
// 0-9 and F1-F24 too.
var chordKeys = map[string]string{
	"Space":        "Space",
	"ArrowUp":      "Up",
	"ArrowDown":    "Down",
	"ArrowLeft":    "Left",
	"ArrowRight":   "Right",
	"Comma":        ",",
	"Period":       ".",
	"Slash":        "/",
	"Semicolon":    ";",
	"Quote":        "'",
	"BracketLeft":  "[",
	"BracketRight": "]",
	"Backslash":    "\\",
	"Minus":        "-",
	"Equal":        "=",
	"Backquote":    "`",
}

func acceleratorKey(key string) (string, bool) {
	if len(key) == 1 && (key[0] >= 'A' && key[0] <= 'Z' || key[0] >= '0' && key[0] <= '9') {
		return key, true
	}
	if n, ok := strings.CutPrefix(key, "F"); ok && n != "" && n[0] != '0' {
		if i, err := strconv.Atoi(n); err == nil && i >= 1 && i <= 24 {
			return key, true
		}
	}
	k, ok := chordKeys[key]
	return k, ok
}

// The accelerator's modifiers, in the order it writes them.
const (
	accelCmdOrCtrl = "CmdOrCtrl"
	accelCtrl      = "Ctrl"
	accelAlt       = "OptionOrAlt"
	accelShift     = "Shift"
	accelSuper     = "Super"
)

// AcceleratorFromChord turns a chord into Wails' accelerator on goos: Mod
// is CmdOrCtrl, Ctrl the Control key, Alt OptionOrAlt, Meta Super (the
// Windows key; Cmd on macOS, the same key as Mod there). A chord needs a
// modifier besides Shift, ends with a key of the allowlist, and is never
// one of the app's own keys (appAccels); otherwise ErrBadShortcut.
func AcceleratorFromChord(chord, goos string) (string, error) {
	if chord == "" || len(chord) > maxChord {
		return "", ErrBadShortcut
	}
	tokens := strings.Split(chord, "+")
	key, ok := acceleratorKey(tokens[len(tokens)-1])
	if !ok {
		return "", ErrBadShortcut
	}
	mods, seen := map[string]bool{}, map[string]bool{}
	for _, t := range tokens[:len(tokens)-1] {
		var m string
		switch t {
		case "Mod":
			m = accelCmdOrCtrl
		case "Ctrl":
			// Off macOS, Mod is the Control key already.
			m = accelCtrl
			if goos != "darwin" {
				m = accelCmdOrCtrl
			}
		case "Alt":
			m = accelAlt
		case "Shift":
			m = accelShift
		case "Meta":
			// On macOS, Meta is Cmd: Mod's key.
			m = accelSuper
			if goos == "darwin" {
				m = accelCmdOrCtrl
			}
		default:
			return "", ErrBadShortcut
		}
		if seen[t] {
			return "", ErrBadShortcut
		}
		seen[t] = true
		mods[m] = true
	}
	parts := make([]string, 0, 6)
	for _, m := range []string{accelCmdOrCtrl, accelCtrl, accelAlt, accelShift, accelSuper} {
		if mods[m] {
			parts = append(parts, m)
		}
	}
	if len(parts) == 0 || len(parts) == 1 && parts[0] == accelShift {
		return "", ErrBadShortcut
	}
	accel := strings.Join(append(parts, key), "+")
	if appAccels[accel] || goos == "darwin" && accel == appMacFullscreenAccel {
		return "", ErrBadShortcut
	}
	return accel, nil
}

// appAccels are the app's own keys in its windows, as AcceleratorFromChord
// writes them: Reload and Quit (reloadShortcut and quitShortcut of the main
// package) and the interface size (its zoom shortcuts; Zoom In is Ctrl+=
// and Ctrl+Shift+=, which types "+"). Full screen is F11, never a global
// shortcut (no modifier), and Ctrl+Cmd+F on macOS.
var appAccels = map[string]bool{
	"CmdOrCtrl+Shift+R": true,
	"CmdOrCtrl+Shift+Q": true,
	"CmdOrCtrl+=":       true,
	"CmdOrCtrl+Shift+=": true,
	"CmdOrCtrl+-":       true,
	"CmdOrCtrl+0":       true,
}

const appMacFullscreenAccel = "CmdOrCtrl+Ctrl+F"

// chordSymbols are how a key shows in a chord, as the PWA's formatChord
// shows it.
var chordSymbols = map[string]string{
	"ArrowUp": "↑", "ArrowDown": "↓", "ArrowLeft": "←", "ArrowRight": "→",
	"Comma": ",", "Period": ".", "Slash": "/", "Semicolon": ";", "Quote": "'",
	"BracketLeft": "[", "BracketRight": "]", "Backslash": "\\", "Minus": "-",
	"Equal": "=", "Backquote": "`",
}

// FormatChord is how a notice names chord, as the PWA's Settings shows it:
// "⌘⇧P" on macOS, "Ctrl+Shift+P" elsewhere.
func FormatChord(chord, goos string) string {
	tokens := strings.Split(chord, "+")
	key := tokens[len(tokens)-1]
	if s, ok := chordSymbols[key]; ok {
		key = s
	}
	has := map[string]bool{}
	for _, t := range tokens[:len(tokens)-1] {
		has[t] = true
	}
	if goos == "darwin" {
		var b strings.Builder
		for _, m := range []struct{ name, sym string }{{"Ctrl", "⌃"}, {"Alt", "⌥"}, {"Shift", "⇧"}, {"Mod", "⌘"}, {"Meta", "⌘"}} {
			if has[m.name] {
				b.WriteString(m.sym)
			}
		}
		return b.String() + key
	}
	var parts []string
	for _, m := range []struct{ name, shown string }{{"Mod", "Ctrl"}, {"Ctrl", "Ctrl"}, {"Meta", "Win"}, {"Alt", "Alt"}, {"Shift", "Shift"}} {
		if has[m.name] {
			parts = append(parts, m.shown)
		}
	}
	return strings.Join(append(parts, key), "+")
}

// ShortcutRegistrar binds accelerators with the OS (Wails'
// GlobalShortcutManager in the app).
type ShortcutRegistrar interface {
	Register(accelerator string, callback func()) error
	Unregister(accelerator string) error
}

// GlobalShortcuts keeps the app's global shortcuts registered as the
// settings say.
type GlobalShortcuts struct {
	store   *SettingsStore
	reg     ShortcutRegistrar
	mode    ShortcutMode
	goos    string
	actions map[ShortcutAction]func()

	// mu is held across a registration (Wails runs it on the main
	// thread, which never takes mu).
	mu      sync.Mutex
	started bool
	// bound is the accelerator registered for each action.
	bound  map[ShortcutAction]string
	status map[ShortcutAction]ShortcutStatus
}

// NewGlobalShortcuts makes the shortcuts of store's settings, which run
// actions; nothing is registered before Start.
func NewGlobalShortcuts(store *SettingsStore, reg ShortcutRegistrar, mode ShortcutMode, goos string, actions map[ShortcutAction]func()) *GlobalShortcuts {
	return &GlobalShortcuts{
		store: store, reg: reg, mode: mode, goos: goos, actions: actions,
		bound: map[ShortcutAction]string{}, status: map[ShortcutAction]ShortcutStatus{},
	}
}

// Mode is how this session gives the app global shortcuts.
func (g *GlobalShortcuts) Mode() ShortcutMode { return g.mode }

// Start registers the shortcuts kept, once the app runs (the OS then
// answers at once): the actions whose key another app holds, for a
// notice. A chord kept that is not one the app takes is left alone.
func (g *GlobalShortcuts) Start() (taken []ShortcutAction) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.started {
		return nil
	}
	g.started = true
	kept := g.store.App().Shortcuts
	for _, a := range ShortcutActions {
		chord := kept.Chord(a)
		if chord == "" {
			continue
		}
		accel, err := AcceleratorFromChord(chord, g.goos)
		if err != nil {
			log.Printf("shortcuts: the kept %s key is not one the app takes", a)
			continue
		}
		if g.mode == ShortcutsUnsupported {
			continue
		}
		if err := g.reg.Register(accel, g.actions[a]); err != nil {
			log.Printf("shortcuts: cannot register the %s key: %v", a, ErrKind(err))
			g.status[a] = ShortcutTaken
			taken = append(taken, a)
			continue
		}
		g.bound[a] = accel
		g.status[a] = g.registered()
	}
	return taken
}

func (g *GlobalShortcuts) registered() ShortcutStatus {
	if g.mode == ShortcutsPortal {
		return ShortcutRequested
	}
	return ShortcutActive
}

// Set gives action a the chord ("" removes its key). The new key is
// registered first: when the OS refuses it (ErrShortcutTaken), the old one
// stays and nothing is kept. A chord the app does not take, or the other
// action's, is ErrBadShortcut.
func (g *GlobalShortcuts) Set(a ShortcutAction, chord string) error {
	if _, ok := g.actions[a]; !ok {
		return ErrBadShortcut
	}
	accel := ""
	if chord != "" {
		var err error
		if accel, err = AcceleratorFromChord(chord, g.goos); err != nil {
			return err
		}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	kept := g.store.App().Shortcuts
	if accel != "" {
		for _, o := range ShortcutActions {
			if other, err := AcceleratorFromChord(kept.Chord(o), g.goos); o != a && err == nil && other == accel {
				return ErrBadShortcut
			}
		}
	}
	old := g.bound[a]
	if !g.started || g.mode == ShortcutsUnsupported || accel == old {
		// Nothing to change with the OS: not running yet (Start
		// registers it), no way to, or the same key.
		return g.store.SetShortcut(a, chord)
	}
	if accel == "" {
		if err := g.store.SetShortcut(a, ""); err != nil {
			return err
		}
		g.unregister(old)
		delete(g.bound, a)
		g.status[a] = ShortcutNone
		return nil
	}
	if err := g.reg.Register(accel, g.actions[a]); err != nil {
		log.Printf("shortcuts: cannot register the %s key: %v", a, ErrKind(err))
		return ErrShortcutTaken
	}
	if err := g.store.SetShortcut(a, chord); err != nil {
		g.unregister(accel)
		return err
	}
	if old != "" {
		g.unregister(old)
	}
	g.bound[a] = accel
	g.status[a] = g.registered()
	return nil
}

func (g *GlobalShortcuts) unregister(accel string) {
	if err := g.reg.Unregister(accel); err != nil {
		log.Printf("shortcuts: cannot unregister a key: %v", ErrKind(err))
	}
}

// Refused marks the shortcuts the portal was asked for as refused (its
// answer comes through the app's error handler, PortalRefusal).
func (g *GlobalShortcuts) Refused() {
	g.mu.Lock()
	defer g.mu.Unlock()
	for a, s := range g.status {
		if s == ShortcutRequested {
			g.status[a] = ShortcutRefused
		}
	}
}

// ShortcutStates is what each shortcut does now.
type ShortcutStates struct {
	Toggle      ShortcutStatus `json:"toggle"`
	NextWaiting ShortcutStatus `json:"nextWaiting"`
}

// State reads what each shortcut does now. Before Start, or for a key not
// registered yet, it is none; every one is unsupported where the session
// has no way.
func (g *GlobalShortcuts) State() ShortcutStates {
	g.mu.Lock()
	defer g.mu.Unlock()
	kept := g.store.App().Shortcuts
	of := func(a ShortcutAction) ShortcutStatus {
		if g.mode == ShortcutsUnsupported {
			return ShortcutUnsupported
		}
		if kept.Chord(a) == "" {
			return ShortcutNone
		}
		if s, ok := g.status[a]; ok {
			return s
		}
		return ShortcutNone
	}
	return ShortcutStates{Toggle: of(ShortcutToggle), NextWaiting: of(ShortcutNextWaiting)}
}
