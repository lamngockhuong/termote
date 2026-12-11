package core

import (
	"fmt"
	"strings"
	"testing"
)

func TestZoom(t *testing.T) {
	p, h := newTestProxy(t, nil)
	var got []string
	p.SetZoom = func(sender uint, factor float64) error {
		if sender != 1 {
			return ErrNotAWindow
		}
		got = append(got, fmt.Sprint(factor))
		return nil
	}
	w := do(h, "POST", "/desktop/zoom", strings.NewReader(`{"percent":90}`), jsonHeaders("1"))
	if w.Code != 204 || strings.Join(got, ",") != "0.9" {
		t.Fatalf("%d %s %q", w.Code, w.Body, got)
	}
	for _, body := range []string{`{"percent":95}`, `{"percent":0}`, `{"percent":500}`, `{}`} {
		w = do(h, "POST", "/desktop/zoom", strings.NewReader(body), jsonHeaders("1"))
		if w.Code != 400 {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	w = do(h, "POST", "/desktop/zoom", strings.NewReader(`{"percent":90,"x":1}`), jsonHeaders("1"))
	if w.Code != 400 {
		t.Errorf("unknown field: %d", w.Code)
	}
	w = do(h, "POST", "/desktop/zoom", strings.NewReader(`{"percent":90}`), jsonHeaders("9"))
	if w.Code != 403 || code(t, w) != "not_a_window" {
		t.Errorf("unknown window: %d %s", w.Code, w.Body)
	}
	w = do(h, "GET", "/desktop/zoom", nil, jsonHeaders("1"))
	if w.Code != 405 {
		t.Errorf("GET: %d", w.Code)
	}
	w = do(h, "POST", "/desktop/zoom", strings.NewReader(`{"percent":90}`), map[string]string{"Content-Type": "application/json", WindowIDHeader: "1"})
	if w.Code != 403 {
		t.Errorf("no token: %d", w.Code)
	}
	if len(got) != 1 {
		t.Errorf("zoomed by a refused request: %q", got)
	}
}

func TestZoomUnset(t *testing.T) {
	_, h := newTestProxy(t, nil)
	w := do(h, "POST", "/desktop/zoom", strings.NewReader(`{"percent":90}`), jsonHeaders("1"))
	if w.Code != 404 {
		t.Errorf("without a handler: %d", w.Code)
	}
}
