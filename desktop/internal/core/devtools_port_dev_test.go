//go:build !production

package core

import (
	"slices"
	"testing"
)

func TestDevBuildOpensDevtoolsPortFromEnv(t *testing.T) {
	t.Setenv(DevtoolsPortEnv, "9333")
	if got := WebView2BrowserArgs(); !slices.Contains(got, "--remote-debugging-port=9333") {
		t.Fatalf("WebView2BrowserArgs() = %q, want the remote debugging port", got)
	}
	t.Setenv(DevtoolsPortEnv, "")
	if got := WebView2BrowserArgs(); len(got) != 1 {
		t.Fatalf("WebView2BrowserArgs() without the variable = %q", got)
	}
}
