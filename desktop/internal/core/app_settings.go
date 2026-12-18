package core

import (
	"errors"
	"log"
	"net/http"
	"runtime"
	"time"
)

// The app's own settings, which the page shows in Settings > Desktop app and
// changes through /desktop/app-settings. They are kept in settings.json with
// the target (SettingsStore), never in the page: Go reads them when the page
// is not loaded (a window closing). The page may change only the fields of
// appSettingsUpdate; the rest is Go's own.

// AppSettingsPath is the route of the app's settings.
const AppSettingsPath = "/desktop/app-settings"

// maxAppSettingsBody bounds a POST of the app's settings.
const maxAppSettingsBody = 4 << 10

// AppSettings are the app's settings as kept. A nil choice is the default.
type AppSettings struct {
	// CloseToBackground: closing the main window hides it, the app keeps
	// running (default on, where it can: CloseAvailable).
	CloseToBackground *bool `json:"closeToBackground,omitempty"`
	// CloseHintShown: the notice that the app still runs, after the main
	// window first hid, was sent once.
	CloseHintShown bool `json:"closeHintShown,omitempty"`
	// Awake: keeping the computer awake while agents work (awake.go).
	Awake AwakeSettings `json:"awake,omitzero"`
	// Shortcuts: the keys of the global shortcuts (global_shortcuts.go).
	Shortcuts ShortcutSettings `json:"shortcuts,omitzero"`
	// Zoom: the interface size of every window (zoom.go); nil is 100%.
	Zoom *float64 `json:"zoom,omitempty"`
	// AutoDownloadUpdates: a newer release of the app is downloaded on its
	// own and waits for the user's Restart (default on).
	AutoDownloadUpdates *bool `json:"autoDownloadUpdates,omitempty"`
	// SkippedUpdate: the version the user cancelled during its automatic
	// download, never downloaded on its own again. Go's own: the page
	// cannot set it.
	SkippedUpdate string `json:"skippedUpdate,omitempty"`
	// Debug: debug mode (debug.go), on until DebugMaxAge after DebugSince
	// (unix seconds, Go's own: the page cannot set it).
	Debug      bool  `json:"debug,omitempty"`
	DebugSince int64 `json:"debugSince,omitempty"`
}

// debugClockSkew is how far ahead of now DebugSince may be (a clock set
// back a little) and still count.
const debugClockSkew = time.Minute

// DebugOn reports whether the debug setting is on at now: on, and turned on
// less than DebugMaxAge before. A time further ahead of now than
// debugClockSkew (a clock that was wrong, a hand-edited file) counts as
// expired, so it never keeps debug mode on for longer.
func (a AppSettings) DebugOn(now time.Time) bool {
	since := time.Unix(a.DebugSince, 0)
	return a.Debug && now.Sub(since) < DebugMaxAge && !since.After(now.Add(debugClockSkew))
}

// DebugEnds is when the debug setting turns itself off; zero when it is off.
func (a AppSettings) DebugEnds() time.Time {
	if !a.Debug {
		return time.Time{}
	}
	return time.Unix(a.DebugSince, 0).Add(DebugMaxAge)
}

// AutoDownloads reports whether a newer release is downloaded on its own:
// the setting, on by default.
func (a AppSettings) AutoDownloads() bool {
	return a.AutoDownloadUpdates == nil || *a.AutoDownloadUpdates
}

// ZoomLevel is the interface size of every window: the level kept, brought
// to the nearest level when the file holds another number.
func (a AppSettings) ZoomLevel() float64 {
	if a.Zoom == nil {
		return 1
	}
	return NormalizeZoom(*a.Zoom)
}

// KeepsRunning reports whether closing the main window hides it: the
// setting, on by default.
func (a AppSettings) KeepsRunning() bool {
	return a.CloseToBackground == nil || *a.CloseToBackground
}

// CloseAvailable reports whether the app can keep running with its main
// window closed: on macOS (the Dock) and wherever its menu is on a tray
// icon. On Linux without a tray host nothing would show it again.
func CloseAvailable(goos string, tray bool) bool {
	return goos == "darwin" || tray
}

// App reads the app's settings.
// A debug setting turned off past its age but not saved reads as off.
func (s *SettingsStore) App() AppSettings {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := LoadSettings(s.dir).App
	if a.Debug && s.retired && a.DebugSince == s.debugRetired {
		a.Debug, a.DebugSince = false, 0
	}
	return a
}

// SetCloseToBackground keeps whether closing the main window hides it.
func (s *SettingsStore) SetCloseToBackground(on bool) error {
	return s.change(func(st *Settings) { st.App.CloseToBackground = &on })
}

// SetAutoDownloadUpdates keeps whether a newer release is downloaded on its
// own.
func (s *SettingsStore) SetAutoDownloadUpdates(on bool) error {
	return s.change(func(st *Settings) { st.App.AutoDownloadUpdates = &on })
}

// SetSkippedUpdate keeps the version not to download on its own again.
func (s *SettingsStore) SetSkippedUpdate(version string) error {
	return s.change(func(st *Settings) { st.App.SkippedUpdate = version })
}

// SetAwake keeps the choices of keeping the computer awake given; a nil
// one keeps its choice.
func (s *SettingsStore) SetAwake(whileWorking, onBattery *bool) error {
	return s.change(func(st *Settings) {
		if whileWorking != nil {
			on := *whileWorking
			st.App.Awake.WhileWorking = &on
		}
		if onBattery != nil {
			on := *onBattery
			st.App.Awake.OnBattery = &on
		}
	})
}

// SetZoom keeps the interface size f, a level of zoomSteps (100% is kept as
// none).
func (s *SettingsStore) SetZoom(f float64) error {
	return s.change(func(st *Settings) { st.App.Zoom = zoomField(f) })
}

// StepZoom moves the interface size one level in direction dir (0: back to
// 100%) and keeps it, in one change, so two keys pressed at once both
// count: level is the new size, changed false when it was there already.
func (s *SettingsStore) StepZoom(dir int) (level float64, changed bool, err error) {
	err = s.change(func(st *Settings) {
		cur := st.App.ZoomLevel()
		level = NextZoom(cur, dir)
		changed = level != cur
		st.App.Zoom = zoomField(level)
	})
	return level, changed, err
}

func zoomField(f float64) *float64 {
	if f == 1 {
		return nil
	}
	return &f
}

// SetDebug keeps the debug setting, on from now.
func (s *SettingsStore) SetDebug(on bool, now time.Time) error {
	return s.change(func(st *Settings) {
		st.App.Debug, st.App.DebugSince = on, 0
		if on {
			st.App.DebugSince = now.Unix()
		}
	})
}

// ExpireDebug turns the debug setting off when it was on for DebugMaxAge
// at now, or is one it turned off without saving: expired is true when it
// saved that. It turns off only the setting it checked, never one turned on
// again meanwhile. Not saved, the setting stays in the file but App reads
// it as off; a later call saves it again.
func (s *SettingsStore) ExpireDebug(now time.Time) (expired bool, err error) {
	s.mu.Lock()
	a := LoadSettings(s.dir).App
	isRetired := s.retired && a.DebugSince == s.debugRetired
	s.mu.Unlock()
	if !a.Debug || (!isRetired && a.DebugOn(now)) {
		return false, nil
	}
	since := a.DebugSince
	err = s.change(func(st *Settings) {
		if st.App.Debug && st.App.DebugSince == since {
			st.App.Debug, st.App.DebugSince, expired = false, 0, true
			// change holds mu.
			s.debugRetired, s.retired = since, true
		}
	})
	return expired && err == nil, err
}

// MarkCloseHintShown keeps that the notice was sent: first is true when it
// had not been, so the caller sends it this once.
func (s *SettingsStore) MarkCloseHintShown() (first bool, err error) {
	err = s.change(func(st *Settings) {
		first = !st.App.CloseHintShown
		st.App.CloseHintShown = true
	})
	return first, err
}

// AppSettingsAPI serves /desktop/app-settings.
type AppSettingsAPI struct {
	Store *SettingsStore
	// Tray: the app's menu is on a tray icon.
	Tray bool
	// Awake reads what keeping the computer awake does now; nil: not
	// supported. OnAwake runs after its choices changed.
	Awake   func() AwakeState
	OnAwake func()
	// Shortcuts registers the global shortcuts; nil: not supported.
	Shortcuts *GlobalShortcuts
	// OnZoom runs after the page changed the interface size, with the new
	// level: the windows take it.
	OnZoom func(level float64)
	// OnAutoDownload runs after the page turned downloading updates on its
	// own on or off.
	OnAutoDownload func(on bool)
	// Autostart opens the app at login; nil: not supported. OpenStartup
	// opens the OS's own list of startup apps (Windows); nil: none.
	Autostart   *Autostart
	OpenStartup func() error
	// Links is who opens termote:// links; nil: not supported.
	Links *LinkHandler
	// OnDebug runs after the page turned the debug setting on or off.
	// DebugRun is how this run turned debug mode on by itself (DebugEnvOn,
	// DebugFlagOn, "" for neither): the page says the switch does not turn
	// that off.
	OnDebug  func(on bool)
	DebugRun string
	// now is the clock; time.Now when nil.
	now func() time.Time
	// goos is the OS the answer names; runtime.GOOS when "".
	goos string
}

// appSettingsView is the GET (and POST) answer: the settings in effect,
// with what Go alone decides (read only).
type appSettingsView struct {
	CloseToBackground bool   `json:"closeToBackground"`
	CloseAvailable    bool   `json:"closeAvailable"`
	Platform          string `json:"platform"`
	// Awake are the choices in effect, AwakeState what Go does now.
	Awake      awakeView  `json:"awake"`
	AwakeState AwakeState `json:"awakeState"`
	// Shortcuts are the chords kept, ShortcutState what each does now and
	// ShortcutMode how this session gives the app global shortcuts.
	Shortcuts     ShortcutSettings `json:"shortcuts"`
	ShortcutState ShortcutStates   `json:"shortcutState"`
	ShortcutMode  ShortcutMode     `json:"shortcutMode"`
	// Zoom is the interface size of every window, a level of zoomSteps.
	Zoom float64 `json:"zoom"`
	// AutoDownloadUpdates: a newer release is downloaded on its own.
	AutoDownloadUpdates bool `json:"autoDownloadUpdates"`
	// LaunchAtLogin is the switch's position; LaunchAtLoginState what the
	// OS does (read from it each time), LaunchAtLoginReason why this copy
	// cannot be registered when unavailable.
	LaunchAtLogin       bool           `json:"launchAtLogin"`
	LaunchAtLoginState  AutostartState `json:"launchAtLoginState"`
	LaunchAtLoginReason string         `json:"launchAtLoginReason,omitempty"`
	// StartupSettings: the page may ask Go to open the OS's list of
	// startup apps (openStartupSettings).
	StartupSettings bool `json:"startupSettings"`
	// LinkHandler is who opens termote:// links now (link_handler.go).
	LinkHandler LinkHandlerState `json:"linkHandler"`
	// Debug is the debug setting as kept (not whether this run turned debug
	// mode on by itself); it turns itself off after DebugMaxAge.
	Debug bool `json:"debug"`
	// DebugRun is how this run turned debug mode on by itself: "env",
	// "flag", or left out.
	DebugRun string `json:"debugRun,omitempty"`
}

// awakeView is the choices of keeping the computer awake, with their
// defaults applied.
type awakeView struct {
	WhileWorking bool `json:"whileWorking"`
	OnBattery    bool `json:"onBattery"`
}

// appSettingsUpdate is a POST body: each field present replaces the
// choice, a field left out keeps it. Nothing else is accepted.
type appSettingsUpdate struct {
	CloseToBackground *bool            `json:"closeToBackground"`
	Awake             *awakeUpdate     `json:"awake"`
	Shortcuts         *shortcutsUpdate `json:"shortcuts"`
	Zoom              *float64         `json:"zoom"`
	LaunchAtLogin     *bool            `json:"launchAtLogin"`
	// AutoDownloadUpdates turns downloading updates on its own on or off.
	AutoDownloadUpdates *bool `json:"autoDownloadUpdates"`
	// OpenStartupSettings opens the OS's list of startup apps: only true.
	OpenStartupSettings *bool `json:"openStartupSettings"`
	// LinkHandler registers this copy to open termote:// links (true), or
	// removes its registration (false).
	LinkHandler *bool `json:"linkHandler"`
	// Debug turns the debug setting on or off.
	Debug *bool `json:"debug"`
}

// shortcutsUpdate is the part of a POST that changes a global shortcut's
// key: a chord, "" for none.
type shortcutsUpdate struct {
	Toggle      *string `json:"toggle"`
	NextWaiting *string `json:"nextWaiting"`
}

// awakeUpdate is the part of a POST that changes keeping the computer
// awake: two booleans, nothing else.
type awakeUpdate struct {
	WhileWorking *bool `json:"whileWorking"`
	OnBattery    *bool `json:"onBattery"`
}

func (a *AppSettingsAPI) os() string {
	if a.goos != "" {
		return a.goos
	}
	return runtime.GOOS
}

func (a *AppSettingsAPI) clock() time.Time {
	if a.now != nil {
		return a.now()
	}
	return time.Now()
}

func (a *AppSettingsAPI) view() appSettingsView {
	st := a.Store.App()
	awake := AwakeState{Reason: AwakeUnsupported}
	if a.Awake != nil {
		awake = a.Awake()
	}
	shortcuts := ShortcutStates{Toggle: ShortcutUnsupported, NextWaiting: ShortcutUnsupported}
	mode := ShortcutsUnsupported
	if a.Shortcuts != nil {
		shortcuts, mode = a.Shortcuts.State(), a.Shortcuts.Mode()
	}
	launch := AutostartStatus{State: AutostartUnavailable}
	if a.Autostart != nil {
		launch = a.Autostart.State()
	}
	links := LinkHandlerUnavailable
	if a.Links != nil {
		links = a.Links.State().State
	}
	return appSettingsView{
		LaunchAtLogin:       launch.On(),
		LaunchAtLoginState:  launch.State,
		LaunchAtLoginReason: launch.Reason,
		StartupSettings:     a.OpenStartup != nil,
		LinkHandler:         links,
		CloseToBackground:   st.KeepsRunning(),
		CloseAvailable:      CloseAvailable(a.os(), a.Tray),
		Platform:            a.os(),
		Awake:               awakeView{WhileWorking: st.Awake.Enabled(), OnBattery: st.Awake.Battery()},
		AwakeState:          awake,
		Shortcuts:           st.Shortcuts,
		ShortcutState:       shortcuts,
		ShortcutMode:        mode,
		Zoom:                st.ZoomLevel(),
		AutoDownloadUpdates: st.AutoDownloads(),
		Debug:               st.DebugOn(a.clock()),
		DebugRun:            a.DebugRun,
	}
}

// setShortcuts applies the keys of in, the first action's then the
// other's, and answers an error itself: false then.
func (a *AppSettingsAPI) setShortcuts(w http.ResponseWriter, in *shortcutsUpdate) bool {
	for _, c := range []struct {
		action ShortcutAction
		chord  *string
	}{{ShortcutToggle, in.Toggle}, {ShortcutNextWaiting, in.NextWaiting}} {
		if c.chord == nil {
			continue
		}
		if a.Shortcuts == nil {
			writeJSONCode(w, http.StatusBadRequest, "bad_shortcut", "global shortcuts are not supported")
			return false
		}
		switch err := a.Shortcuts.Set(c.action, *c.chord); {
		case err == nil:
		case errors.Is(err, ErrBadShortcut):
			writeJSONCode(w, http.StatusBadRequest, "bad_shortcut", "this key cannot be a global shortcut")
			return false
		case errors.Is(err, ErrShortcutTaken):
			writeJSONCode(w, http.StatusConflict, "shortcut_taken", "another app uses this key")
			return false
		default:
			writeJSONCode(w, http.StatusInternalServerError, "save_failed", "the settings could not be saved")
			return false
		}
	}
	return true
}

// setLaunchAtLogin registers or removes opening the app at login, and
// answers an error itself: false then.
func (a *AppSettingsAPI) setLaunchAtLogin(w http.ResponseWriter, on bool) bool {
	if a.Autostart == nil {
		writeJSONCode(w, http.StatusBadRequest, "bad_settings", "opening at login is not supported")
		return false
	}
	switch err := a.Autostart.Set(on); {
	case err == nil:
		return true
	case errors.Is(err, ErrAutostartRefused):
		writeJSONCode(w, http.StatusBadRequest, "bad_settings", "opening at login cannot be changed here")
	case errors.Is(err, errAutostartTimeout):
		// The OS may still have done it: the answer is what it reads now,
		// and nothing else of the body changes.
		log.Printf("app settings: opening at login: %v", ErrKind(err))
		writeJSON(w, a.view())
	default:
		log.Printf("app settings: opening at login: %v", ErrKind(err))
		writeJSONCode(w, http.StatusInternalServerError, "save_failed", "the settings could not be saved")
	}
	return false
}

// setLinkHandler registers this copy to open termote:// links or removes its
// registration, and answers an error itself: false then.
func (a *AppSettingsAPI) setLinkHandler(w http.ResponseWriter, on bool) bool {
	if a.Links == nil {
		writeJSONCode(w, http.StatusBadRequest, "bad_settings", "termote:// links are not supported")
		return false
	}
	switch err := a.Links.Set(on); {
	case err == nil:
		return true
	case errors.Is(err, ErrLinkHandlerRefused):
		writeJSONCode(w, http.StatusBadRequest, "bad_settings", "termote:// links cannot be changed here")
	default:
		log.Printf("app settings: termote:// links: %v", ErrKind(err))
		writeJSONCode(w, http.StatusInternalServerError, "save_failed", "the settings could not be saved")
	}
	return false
}

func (a *AppSettingsAPI) serveHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, a.view())
	case http.MethodPost:
		var in appSettingsUpdate
		if !readJSONBodyCode(w, r, maxAppSettingsBody, &in, "bad_settings") {
			return
		}
		// A level not offered is refused before anything changes.
		if in.Zoom != nil && !ValidZoom(*in.Zoom) {
			writeJSONCode(w, http.StatusBadRequest, "bad_settings", "this interface size is not offered")
			return
		}
		if in.OpenStartupSettings != nil && (!*in.OpenStartupSettings || a.OpenStartup == nil) {
			writeJSONCode(w, http.StatusBadRequest, "bad_settings", "the startup settings cannot be opened here")
			return
		}
		// Before every other field: a registration that fails changes
		// nothing else.
		if in.LaunchAtLogin != nil && !a.setLaunchAtLogin(w, *in.LaunchAtLogin) {
			return
		}
		// Before the other fields, as opening at login.
		if in.LinkHandler != nil && !a.setLinkHandler(w, *in.LinkHandler) {
			return
		}
		// First: a key refused changes nothing else.
		if in.Shortcuts != nil && !a.setShortcuts(w, in.Shortcuts) {
			return
		}
		if in.Zoom != nil {
			if err := a.Store.SetZoom(*in.Zoom); err != nil {
				writeJSONCode(w, http.StatusInternalServerError, "save_failed", "the settings could not be saved")
				return
			}
			if a.OnZoom != nil {
				a.OnZoom(*in.Zoom)
			}
		}
		if in.CloseToBackground != nil {
			if err := a.Store.SetCloseToBackground(*in.CloseToBackground); err != nil {
				writeJSONCode(w, http.StatusInternalServerError, "save_failed", "the settings could not be saved")
				return
			}
		}
		if in.AutoDownloadUpdates != nil {
			if err := a.Store.SetAutoDownloadUpdates(*in.AutoDownloadUpdates); err != nil {
				writeJSONCode(w, http.StatusInternalServerError, "save_failed", "the settings could not be saved")
				return
			}
			if a.OnAutoDownload != nil {
				a.OnAutoDownload(*in.AutoDownloadUpdates)
			}
		}
		if in.Debug != nil {
			if err := a.Store.SetDebug(*in.Debug, a.clock()); err != nil {
				writeJSONCode(w, http.StatusInternalServerError, "save_failed", "the settings could not be saved")
				return
			}
			if a.OnDebug != nil {
				a.OnDebug(*in.Debug)
			}
		}
		if in.Awake != nil && (in.Awake.WhileWorking != nil || in.Awake.OnBattery != nil) {
			if err := a.Store.SetAwake(in.Awake.WhileWorking, in.Awake.OnBattery); err != nil {
				writeJSONCode(w, http.StatusInternalServerError, "save_failed", "the settings could not be saved")
				return
			}
			if a.OnAwake != nil {
				a.OnAwake()
			}
		}
		if in.OpenStartupSettings != nil {
			if err := a.OpenStartup(); err != nil {
				log.Printf("app settings: cannot open the startup settings: %v", ErrKind(err))
			}
		}
		writeJSON(w, a.view())
	default:
		w.Header().Set("Allow", "GET, POST")
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// serveAppSettings answers the route; 404 without an API.
func (p *Proxy) serveAppSettings(w http.ResponseWriter, r *http.Request) {
	if p.AppSettings == nil || p.AppSettings.Store == nil {
		writeJSONCode(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	p.AppSettings.serveHTTP(w, r)
}
