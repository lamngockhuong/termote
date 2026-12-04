package core

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/godbus/dbus/v5"
)

func postBadge(b *Badge, body string) int {
	w := httptest.NewRecorder()
	b.serveHTTP(w, httptest.NewRequest(http.MethodPost, "/desktop/badge", strings.NewReader(body)))
	return w.Code
}

func TestBadgeTakesAWholeCountInRange(t *testing.T) {
	var shown []int
	b := NewBadge(func(n int) error {
		shown = append(shown, n)
		return nil
	})
	for _, body := range []string{`{"count":3}`, `{"count":0}`, `{"count":9999}`, `{"count":0,"other":1}`} {
		if st := postBadge(b, body); st != http.StatusNoContent {
			t.Fatalf("%s: %d", body, st)
		}
	}
	if !slices.Equal(shown, []int{3, 0, 9999, 0}) {
		t.Fatalf("shown %v", shown)
	}
	bad := []string{
		`{"count":-1}`, `{"count":10000}`, `{"count":1.5}`, `{"count":2.0}`, `{"count":1e2}`,
		`{"count":"3"}`, `{"count":null}`, `{"count":true}`, `{}`, `[]`, `3`, `{`,
		`{"count":99999999999999999999999}`,
		`{"count":1,"pad":"` + strings.Repeat("x", maxBadgeBody) + `"}`,
	}
	for _, body := range bad {
		if st := postBadge(b, body); st != http.StatusBadRequest {
			t.Errorf("%.40s: %d", body, st)
		}
	}
	if len(shown) != 4 {
		t.Fatalf("a refused count was shown: %v", shown)
	}
	w := httptest.NewRecorder()
	b.serveHTTP(w, httptest.NewRequest(http.MethodGet, "/desktop/badge", nil))
	if w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != http.MethodPost {
		t.Fatalf("GET %d", w.Code)
	}
}

func TestBadgeShowsOnlyAChangeAndRetriesAFailure(t *testing.T) {
	var shown []int
	fail := false
	b := NewBadge(func(n int) error {
		shown = append(shown, n)
		if fail {
			return errors.New("no window")
		}
		return nil
	})
	b.Set(2)
	b.Set(2)
	b.Set(0)
	b.Set(0)
	if !slices.Equal(shown, []int{2, 0}) {
		t.Fatalf("shown %v", shown)
	}
	fail = true
	if err := b.Set(4); err == nil {
		t.Fatal("failure not returned")
	}
	// The page still answers 204: the count is the app's to show.
	if st := postBadge(b, `{"count":4}`); st != http.StatusNoContent {
		t.Fatalf("status %d", st)
	}
	fail = false
	b.Set(4)
	if !slices.Equal(shown, []int{2, 0, 4, 4, 4}) {
		t.Fatalf("failure not retried: %v", shown)
	}
	b.Reapply()
	if !slices.Equal(shown, []int{2, 0, 4, 4, 4, 4}) {
		t.Fatalf("reapply: %v", shown)
	}
	// Without a way to show it, the count is only kept.
	if err := NewBadge(nil).Set(1); err != nil {
		t.Fatal(err)
	}
}

func TestBadgeLabel(t *testing.T) {
	for n, want := range map[int]string{-1: "", 0: "", 1: "1", 42: "42", 99: "99", 100: "99+", maxBadge: "99+"} {
		if got := BadgeLabel(n); got != want {
			t.Errorf("BadgeLabel(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestLauncherEntry(t *testing.T) {
	type signal struct {
		path   dbus.ObjectPath
		name   string
		values []any
	}
	var got []signal
	l := NewLauncherEntry(LinuxDesktopID)
	l.emit = func(path dbus.ObjectPath, name string, values ...any) error {
		got = append(got, signal{path, name, values})
		return nil
	}
	if err := l.Set(7); err != nil {
		t.Fatal(err)
	}
	l.Set(0)
	if len(got) != 2 || got[0].path != launcherEntryPath || !got[0].path.IsValid() ||
		got[0].name != "com.canonical.Unity.LauncherEntry.Update" {
		t.Fatalf("signals %+v", got)
	}
	if got[0].values[0] != "application://termote-desktop.desktop" {
		t.Fatalf("app uri %v", got[0].values[0])
	}
	props := got[0].values[1].(map[string]dbus.Variant)
	if props["count"].Value() != int64(7) || props["count-visible"].Value() != true {
		t.Fatalf("props %v", props)
	}
	props = got[1].values[1].(map[string]dbus.Variant)
	if props["count"].Value() != int64(0) || props["count-visible"].Value() != false {
		t.Fatalf("cleared %v", props)
	}
	if p := launcherProps(-3); p["count"].Value() != int64(0) {
		t.Fatalf("negative %v", p)
	}
}
