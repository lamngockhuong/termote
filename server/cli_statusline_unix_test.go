//go:build !windows

package main

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestStatuslineHookKilledEndsTheCommand kills a running hook and checks
// that the user's command and what it started in the background end too.
func TestStatuslineHookKilledEndsTheCommand(t *testing.T) {
	for _, tt := range []struct {
		name string
		kill func(hook int) error
	}{
		{"SIGTERM", func(hook int) error { return syscall.Kill(hook, syscall.SIGTERM) }},
		{"SIGKILL", func(hook int) error { return syscall.Kill(hook, syscall.SIGKILL) }},
		{"group", func(hook int) error { return syscall.Kill(-hook, syscall.SIGKILL) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			home := filepath.Join(root, "home")
			claude := filepath.Join(home, ".claude")
			state := filepath.Join(root, "state")
			out := filepath.Join(root, "out")
			for _, d := range []string{claude, out} {
				if err := os.MkdirAll(d, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			command := "sleep 300 & echo $! > " + filepath.Join(out, "bg") +
				"; echo $$ > " + filepath.Join(out, "pid") + "; wait"
			s := newStatuslineInstaller(filepath.Join(state, "termote", "plan-limits"), "/x/termote", "release")
			raw, _ := json.Marshal(map[string]string{"type": "command", "command": command})
			s.mu.Lock()
			s.saveManifest(statuslineManifest{Entries: []statuslineEntry{{Dir: canonicalDir(claude), StatusLine: raw}}})
			s.mu.Unlock()

			hook := exec.Command(os.Args[0])
			hook.Env = append(os.Environ(), helperEnv+"=statusline-hook", "HOME="+home,
				"XDG_STATE_HOME="+state, "XDG_CONFIG_HOME="+filepath.Join(root, "config"),
				"CLAUDE_CONFIG_DIR=", statuslineEnvGuard+"=")
			hook.Stdin = strings.NewReader("{}")
			// Its own group, so killing the group spares the test.
			hook.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			if err := hook.Start(); err != nil {
				t.Fatal(err)
			}
			waited := false
			t.Cleanup(func() {
				syscall.Kill(-hook.Process.Pid, syscall.SIGKILL)
				if !waited {
					hook.Wait()
				}
			})
			pid := readPIDFile(t, filepath.Join(out, "pid"))
			bg := readPIDFile(t, filepath.Join(out, "bg"))
			group, err := syscall.Getpgid(pid)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { syscall.Kill(-group, syscall.SIGKILL) })
			if err := tt.kill(hook.Process.Pid); err != nil {
				t.Fatal(err)
			}
			hook.Wait()
			waited = true
			for _, p := range []int{pid, bg, -group} {
				if !processGone(p, 5*time.Second) {
					t.Errorf("%d still runs after the hook was killed", p)
				}
			}
		})
	}
}

// readPIDFile waits for a pid the user's command writes.
func readPIDFile(t *testing.T, path string) int {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(path); err == nil {
			if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && n > 0 {
				return n
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no pid in %s", path)
	return 0
}

// processGone says whether the process (a group when negative) is gone
// within d.
func processGone(pid int, d time.Duration) bool {
	deadline := time.Now().Add(d)
	for {
		if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(20 * time.Millisecond)
	}
}
