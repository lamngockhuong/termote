//go:build !production

package main

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// A development build (`make build-desktop`, go test) keeps DevTools, so
// TestReleaseBuildHasNoDevTools tells the two builds apart.
func TestDevBuildHasDevTools(t *testing.T) {
	if application.NewOpenDevToolsMenuItem() == nil {
		t.Fatal("a development build has no DevTools")
	}
}
