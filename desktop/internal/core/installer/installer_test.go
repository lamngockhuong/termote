package installer

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// The copies the app carries are the release installers, byte for byte.
// After a change to scripts/install.sh or install.ps1, copy it here.
func TestCopiesMatchScripts(t *testing.T) {
	for name, got := range map[string][]byte{"install.sh": Shell(), "install.ps1": PowerShell()} {
		want, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "scripts", name))
		if err != nil {
			t.Fatal(err)
		}
		if len(got) == 0 || !bytes.Equal(got, want) {
			t.Errorf("desktop/internal/core/installer/%s differs from scripts/%s: copy it", name, name)
		}
	}
	// Each call is a copy of its own: a caller cannot change the next one's.
	Shell()[0] = 'x'
	if Shell()[0] != '#' {
		t.Error("Shell shares its bytes")
	}
}
