package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// An installer that does not end is ended with what it started.
func TestBackendRunnerEndsTheTree(t *testing.T) {
	pid := filepath.Join(t.TempDir(), "pid")
	script := `$p = Start-Process -PassThru -NoNewWindow ping.exe -ArgumentList '-n','600','127.0.0.1'
Set-Content -Encoding ascii -Path '` + pid + `' -Value $p.Id
Wait-Process -Id $p.Id`
	argv := []string{"powershell", "-NoProfile", "-NonInteractive", "-Command", script}
	start := time.Now()
	if err := runBackendProgram(io.Discard, "", os.Environ(), argv, 20*time.Second); !errors.Is(err, errBackendTime) {
		t.Fatalf("ended with %v", err)
	}
	if d := time.Since(start); d > 60*time.Second {
		t.Errorf("took %s", d)
	}
	p := strings.TrimSpace(string(mustRead(t, pid)))
	for end := time.Now().Add(5 * time.Second); setupProcAlive(t, p); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("what it started still runs")
		}
	}
}
