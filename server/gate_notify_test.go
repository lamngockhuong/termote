package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestGateNotifier(t *testing.T) {
	var mu sync.Mutex
	var sent, logged []string
	var fail error
	n := newGateNotifier(func(f string, a ...any) { mu.Lock(); logged = append(logged, fmt.Sprintf(f, a...)); mu.Unlock() })
	n.send = func(_ context.Context, title, text string) error {
		mu.Lock()
		defer mu.Unlock()
		sent = append(sent, title+"|"+text)
		return fail
	}
	now := time.Now()
	measured := true
	see := func(v gateVerdict, after time.Duration) []string {
		sent = nil
		now = now.Add(after)
		n.update(gateResult{v, []gateReason{{Kind: loadCPU, Level: gateThrottle, Value: 90}, {Kind: loadMemory, Level: v, Value: 97}}}, func(x gateReason) bool { return measured && x.Kind == loadMemory }, now)
		n.sent.Wait()
		return sent
	}
	expect := func(got []string, want ...string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("sent %q, want %q", got, want)
		}
		for i := range want {
			if !strings.Contains(got[i], want[i]) {
				t.Errorf("sent %q, want %q", got[i], want[i])
			}
		}
	}
	expect(see(gateGo, 0))
	expect(see(gateHold, 0)) // once may be chance
	expect(see(gateHold, 0), "Termote|The machine is overloaded")
	if !strings.Contains(sent[0], "97%") {
		t.Errorf("no number: %q", sent)
	}
	expect(see(gateHold, time.Hour))
	expect(see(gateUnknown, time.Second))
	measured = false
	expect(see(gateGo, time.Second)) // the memory was not read: not known to be over
	measured = true
	expect(see(gateThrottle, time.Second), "room again")
	expect(see(gateGo, time.Second))
	expect(see(gateClean, 5*time.Minute))
	expect(see(gateClean, time.Second), "almost full")
	expect(see(gateGo, time.Second), "room again")
	expect(see(gateHold, 4*time.Minute))
	expect(see(gateHold, time.Second)) // too soon after the last trouble
	expect(see(gateGo, time.Second))   // and its end is not news either
	expect(see(gateHold, time.Minute))
	expect(see(gateHold, time.Second), "overloaded")
	measured = false
	expect(see(gateGo, time.Second))
	expect(see(gateGo, 5*time.Minute)) // out of sight for good
	measured = true
	expect(see(gateGo, time.Second))
	fail = errors.New("no bus")
	expect(see(gateHold, time.Minute))
	expect(see(gateHold, time.Second), "overloaded")
	expect(see(gateGo, time.Second), "room")
	if len(logged) != 1 || !strings.Contains(logged[0], "no bus") {
		t.Errorf("logged %q, want one line", logged)
	}
	// The watcher ends: what is being sent ends with it, unsaid.
	n.send = func(ctx context.Context, _, _ string) error { <-ctx.Done(); return ctx.Err() }
	n.tell("x")
	n.close()
	if len(logged) != 1 {
		t.Errorf("logged %q", logged)
	}
	if (gateResult{Verdict: gateHold}).worst() != (gateReason{}) {
		t.Error("a reason out of nothing")
	}
}

func TestGateNotifyCommands(t *testing.T) {
	names := func(goos, ps string) string {
		var out []string
		for _, x := range gateNotifyCommands(goos, ps, "Termote", `it's "95%" \`) {
			out = append(out, baseName(x.name))
		}
		return strings.Join(out, " ")
	}
	for _, x := range []struct{ goos, ps, want string }{{"linux", "", "notify-send"}, {"linux", "/mnt/c/powershell.exe", "notify-send powershell"},
		{"darwin", "", "osascript"}, {"windows", `C:\powershell.exe`, "powershell"}, {"windows", "", ""}} {
		if got := names(x.goos, x.ps); strings.ReplaceAll(got, ".exe", "") != x.want {
			t.Errorf("%s %q = %q, want %q", x.goos, x.ps, got, x.want)
		}
	}
	if got := gateNotifyCommands("darwin", "", "Termote", `it's "95%" \`)[0].args[1]; got != `display notification "it's \"95%\" \\" with title "Termote"` {
		t.Errorf("osascript = %s", got)
	}
	if s := toastScript("Termote", "it's 95%"); !strings.Contains(s, "'it''s 95%'") {
		t.Errorf("toast = %s", s)
	}
}

// The programs are found in PATH: here they are the test's own, and nothing is
// shown on the desktop.
func TestGateRunNotifyCommands(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake programs are shell scripts")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	got := filepath.Join(dir, "got")
	program := func(name, script string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	old := gatePowerShell
	old() // only looks where Windows PowerShell is
	defer func() { gatePowerShell = old }()
	gatePowerShell = func() string { return filepath.Join(dir, "powershell.exe") }
	program("notify-send", `printf '%s\n' "$@" > '`+got+`'`)
	program("powershell.exe", `echo toast > '`+got+`'`)
	read := func() string { b, _ := os.ReadFile(got); return string(b) }
	if runtime.GOOS == "linux" {
		if err := sendGateNotification(t.Context(), "Termote", "-x $(id) 95%"); err != nil || read() != "--app-name=Termote\n--\nTermote\n-x $(id) 95%\n" {
			t.Errorf("notify-send = %v, %q", err, read())
		}
		// Under WSL without a notification service Windows shows it.
		program("notify-send", "echo no service >&2; exit 1")
		if err := sendGateNotification(t.Context(), "Termote", "x"); err != nil || read() != "toast\n" {
			t.Errorf("fallback = %v, %q", err, read())
		}
	}
	program("bad", "echo no service >&2; exit 1")
	if err := runNotifyCommands(t.Context(), []gateNotifyCommand{{name: filepath.Join(dir, "bad")}}); err == nil || !strings.Contains(err.Error(), "no service") {
		t.Errorf("failed = %v", err)
	}
	if err := runNotifyCommands(t.Context(), []gateNotifyCommand{{name: filepath.Join(dir, "gone")}}); err == nil || !strings.Contains(err.Error(), "gone") {
		t.Errorf("a program that is not there = %v", err)
	}
	if runNotifyCommands(t.Context(), nil) == nil {
		t.Error("nothing to run, and no error")
	}
}

// It is over when all of the trouble is, also what came or could not be read
// since it was told.
func TestGateNotifierMovedTrouble(t *testing.T) {
	n := newGateNotifier(t.Logf)
	var sent []string
	n.send = func(_ context.Context, _, text string) error { sent = append(sent, text); return nil }
	now := time.Now()
	see := func(v gateVerdict, reasons string, read ...string) int {
		now = now.Add(time.Second)
		res := gateResult{Verdict: v}
		for _, k := range strings.Fields(reasons) {
			res.Reasons = append(res.Reasons, gateReason{Kind: k, Level: v})
		}
		n.update(res, func(x gateReason) bool { return slices.Contains(read, x.Kind) }, now)
		n.sent.Wait()
		return len(sent)
	}
	see(gateHold, loadCPU, loadCPU, loadMemory)
	if see(gateHold, loadCPU, loadCPU, loadMemory) != 1 {
		t.Fatalf("sent %q", sent)
	}
	see(gateHold, loadMemory, loadMemory) // the CPU was not read
	if see(gateGo, "", loadMemory) != 1 || see(gateGo, "", loadCPU) != 1 {
		t.Errorf("over too early: %q", sent)
	}
	if see(gateGo, "", loadCPU, loadMemory) != 2 {
		t.Errorf("never over: %q", sent)
	}
}
