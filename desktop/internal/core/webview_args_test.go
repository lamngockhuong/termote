package core

import (
	"net/url"
	"slices"
	"testing"
)

func TestWebView2BrowserArgsMakeTheAppHostUnresolvable(t *testing.T) {
	t.Setenv(DevtoolsPortEnv, "")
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

func TestDevtoolsArgsFor(t *testing.T) {
	for _, tc := range []struct {
		port string
		want []string
	}{
		{"9333", []string{"--remote-debugging-port=9333"}},
		{"1024", []string{"--remote-debugging-port=1024"}},
		{"65535", []string{"--remote-debugging-port=65535"}},
		{"", nil},
		{"0", nil},
		{"80", nil},
		{"65536", nil},
		{"-1", nil},
		{"9333 --remote-allow-origins=*", nil},
		{"9333x", nil},
	} {
		if got := devtoolsArgsFor(tc.port); !slices.Equal(got, tc.want) {
			t.Errorf("devtoolsArgsFor(%q) = %q, want %q", tc.port, got, tc.want)
		}
	}
}
