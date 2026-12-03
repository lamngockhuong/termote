package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestWindowPermissions(t *testing.T) {
	p := windowPermissions()
	for _, k := range []application.PermissionType{
		application.PermissionMicrophone, application.PermissionCamera, application.PermissionGeolocation,
	} {
		if p[k] != application.PermissionDeny {
			t.Errorf("kind %d: %d, want denied", k, p[k])
		}
	}
	for _, k := range []application.PermissionType{application.PermissionClipboardRead, application.PermissionNotifications} {
		if p[k] != application.PermissionAllow {
			t.Errorf("kind %d: %d, want allowed", k, p[k])
		}
	}
}

func TestJSString(t *testing.T) {
	in := "a\"</script>"
	got := jsString(in)
	var back string
	if strings.Contains(got, "</") || json.Unmarshal([]byte(got), &back) != nil || back != in {
		t.Fatal(got)
	}
}
