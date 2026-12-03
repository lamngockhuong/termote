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
