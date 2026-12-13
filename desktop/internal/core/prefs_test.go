package core

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestPrefs(t *testing.T) {
	p := &Prefs{}
	if p.Locale() != "en" || p.NotifyDone() != "always" || p.Hidden("x") {
		t.Fatal("defaults")
	}
	post := func(body string) int {
		w := httptest.NewRecorder()
		p.serveHTTP(w, httptest.NewRequest(http.MethodPost, "/desktop/prefs", strings.NewReader(body)))
		return w.Code
	}
	if st := post(`{"locale":"vi","notifyDone":"long","hidden":["\u0000proj"]}`); st != 204 {
		t.Fatalf("status %d", st)
	}
	if p.Locale() != "vi" || p.NotifyDone() != "long" || !p.Hidden("\x00proj") {
		t.Fatal("not taken")
	}
	// Unknown values change nothing; a field left out stays.
	post(`{"locale":"fr","notifyDone":"sometimes"}`)
	if p.Locale() != "vi" || p.NotifyDone() != "long" || !p.Hidden("\x00proj") {
		t.Fatal("unknown values taken")
	}
	post(`{"hidden":[]}`)
	if p.Hidden("\x00proj") {
		t.Fatal("hidden not replaced")
	}
	keys := make([]string, maxHidden+10)
	for i := range keys {
		keys[i] = strconv.Itoa(i)
	}
	b, _ := json.Marshal(map[string]any{"hidden": keys})
	post(string(b))
	if !p.Hidden("0") || p.Hidden(strconv.Itoa(maxHidden)) {
		t.Fatal("bound")
	}
	if st := post("{"); st != 400 {
		t.Fatalf("bad json %d", st)
	}
	if st := post(`{"hidden":["` + strings.Repeat("x", maxPrefsBody) + `"]}`); st != 400 {
		t.Fatalf("too big %d", st)
	}
	w := httptest.NewRecorder()
	p.serveHTTP(w, httptest.NewRequest(http.MethodGet, "/desktop/prefs", nil))
	if w.Code != 405 {
		t.Fatalf("GET %d", w.Code)
	}
}

// The language saved at the last run speaks until the page says; only one
// the app speaks is taken, and taking it back runs no OnLocale.
func TestPrefsRestore(t *testing.T) {
	p := &Prefs{OnLocale: func() { t.Fatal("OnLocale on a restore") }}
	p.Restore("fr")
	if p.Locale() != "en" {
		t.Fatal(p.Locale())
	}
	p.Restore("vi")
	if p.Locale() != "vi" {
		t.Fatal(p.Locale())
	}
}

func TestSavedLocale(t *testing.T) {
	dir := t.TempDir()
	if SavedLocale(dir) != "en" {
		t.Fatal("none saved")
	}
	s := NewSettingsStore(dir)
	if err := s.SetLocale("fr"); err == nil {
		t.Fatal("saved a language the app does not speak")
	}
	if err := s.SetTarget("local"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetLocale("vi"); err != nil {
		t.Fatal(err)
	}
	if SavedLocale(dir) != "vi" || s.Load().Target != "local" {
		t.Fatalf("%+v", s.Load())
	}
	// Edited by hand to one the app does not speak.
	st := s.Load()
	st.Locale = "../x"
	if err := SaveSettings(dir, st); err != nil {
		t.Fatal(err)
	}
	if SavedLocale(dir) != "en" {
		t.Fatal("an unknown language kept")
	}
}
