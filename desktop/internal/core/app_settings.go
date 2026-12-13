package core

import (
	"net/http"
	"runtime"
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
func (s *SettingsStore) App() AppSettings { return s.Load().App }

// SetCloseToBackground keeps whether closing the main window hides it.
func (s *SettingsStore) SetCloseToBackground(on bool) error {
	return s.change(func(st *Settings) { st.App.CloseToBackground = &on })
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
	// goos is the OS the answer names; runtime.GOOS when "".
	goos string
}

// appSettingsView is the GET (and POST) answer: the settings in effect,
// with what Go alone decides (read only).
type appSettingsView struct {
	CloseToBackground bool   `json:"closeToBackground"`
	CloseAvailable    bool   `json:"closeAvailable"`
	Platform          string `json:"platform"`
}

// appSettingsUpdate is a POST body: each field present replaces the
// choice, a field left out keeps it. Nothing else is accepted.
type appSettingsUpdate struct {
	CloseToBackground *bool `json:"closeToBackground"`
}

func (a *AppSettingsAPI) os() string {
	if a.goos != "" {
		return a.goos
	}
	return runtime.GOOS
}

func (a *AppSettingsAPI) view() appSettingsView {
	st := a.Store.App()
	return appSettingsView{
		CloseToBackground: st.KeepsRunning(),
		CloseAvailable:    CloseAvailable(a.os(), a.Tray),
		Platform:          a.os(),
	}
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
		if in.CloseToBackground != nil {
			if err := a.Store.SetCloseToBackground(*in.CloseToBackground); err != nil {
				writeJSONCode(w, http.StatusInternalServerError, "save_failed", "the settings could not be saved")
				return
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
