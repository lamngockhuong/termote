package core

import (
	"net/url"
	"slices"
	"testing"
)

func TestWebView2BrowserArgsMakeTheAppHostUnresolvable(t *testing.T) {
	u, err := url.Parse(appOrigin("windows"))
	if err != nil {
		t.Fatal(err)
	}
	want := `--host-resolver-rules="MAP ` + u.Hostname() + ` ~NOTFOUND"`
	if got := WebView2BrowserArgs(); !slices.Equal(got, []string{want}) {
		t.Fatalf("WebView2BrowserArgs() = %q, want [%q]", got, want)
	}
}

func TestBrowserArgsFor(t *testing.T) {
	for _, tc := range []struct {
		origin string
		want   []string
	}{
		{"http://wails.localhost", []string{`--host-resolver-rules="MAP wails.localhost ~NOTFOUND"`}},
		{"http://wails.localhost:8080", []string{`--host-resolver-rules="MAP wails.localhost ~NOTFOUND"`}},
		// A custom scheme has no network route to close.
		{"wails://localhost", nil},
		{"", nil},
		{"http://", nil},
	} {
		if got := browserArgsFor(tc.origin); !slices.Equal(got, tc.want) {
			t.Errorf("browserArgsFor(%q) = %q, want %q", tc.origin, got, tc.want)
		}
	}
}
