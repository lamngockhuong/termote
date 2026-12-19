package main

import (
	"errors"
	"strings"
	"testing"
)

func TestHashDowngrade(t *testing.T) {
	hashed := &savedConfig{PasswordHash: testHash("pw")}
	containerOnly := &savedConfig{Container: &containerConfig{PasswordHash: testHash("pw")}}
	for _, saved := range []*savedConfig{hashed, containerOnly} {
		err := hashDowngrade(saved, "2.49.0")
		if err == nil || !strings.Contains(err.Error(), "--force") || !strings.Contains(err.Error(), "termote start --fresh") {
			t.Errorf("%+v -> 2.49.0: %v", saved, err)
		}
	}
	for _, c := range []struct {
		saved  *savedConfig
		target string
	}{
		{hashed, firstHashVersion}, {hashed, "3.0.0"},
		// Nothing hashed yet: an older version still reads it.
		{&savedConfig{legacyPassword: "pw"}, "2.0.0"}, {&savedConfig{NoAuth: true}, "1.0.0"}, {nil, "1.0.0"},
	} {
		if err := hashDowngrade(c.saved, c.target); err != nil {
			t.Errorf("%+v -> %s refused: %v", c.saved, c.target, err)
		}
	}
}

// After an update the CLI says when the container still runs an image
// from before socket-request; nothing when it runs a current one or none.
func TestOldContainerHint(t *testing.T) {
	for _, tt := range []struct {
		name    string
		running bool
		exec    *recordedExec
		hint    bool
	}{
		{"old image", true, &recordedExec{stderr: "unknown command: socket-request", err: errors.New("exit status 2")}, true},
		{"current image", true, &recordedExec{stdout: `{"status":200,"body":{}}`}, false},
		{"not running", false, &recordedExec{}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tc := newTestCLI(t, "linux")
			tc.runner.paths["podman"] = true
			if tt.running {
				tc.runner.outputs["podman ps --filter name=^termote$ --filter status=running --format {{.Names}}"] = "termote\n"
			}
			useRecordedExec(t, tt.exec)
			tc.oldContainerHint()
			out := tc.stdout.String() + tc.stderr.String()
			if got := strings.Contains(out, "termote container up"); got != tt.hint {
				t.Fatalf("hint shown = %v:\n%s", got, out)
			}
			if !tt.running && len(tt.exec.argv) != 0 {
				t.Fatal("asked a container that does not run")
			}
		})
	}
}

// show-password can no longer show one: it names the commands that set a
// new password and fails, --json too, so a script reading it does not take
// the message for a password.
func TestShowPasswordIsGone(t *testing.T) {
	tc := newTestCLI(t, "linux")
	if err := tc.saveConfig(savedConfig{Port: 7680, PasswordHash: testHash("secret-pw-123")}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"show-password"}, {"show-password", "--json"}} {
		tc.stdout.Reset()
		tc.stderr.Reset()
		if code := tc.main(args); code != 1 {
			t.Fatalf("%v: code %d", args, code)
		}
		if tc.stdout.Len() != 0 {
			t.Fatalf("%v printed to stdout: %q", args, tc.stdout.String())
		}
		msg := tc.stderr.String()
		for _, want := range []string{"termote restart --fresh", "termote restart --password-stdin", "termote container up --fresh"} {
			if !strings.Contains(msg, want) {
				t.Fatalf("%v: %q does not name %s", args, msg, want)
			}
		}
		if strings.Contains(msg, "secret-pw-123") || strings.Contains(msg, "$argon2id$") {
			t.Fatalf("%v: printed the password or its hash", args)
		}
	}
	// No longer offered by help.
	tc.stdout.Reset()
	tc.main([]string{"help"})
	if strings.Contains(tc.stdout.String(), "show-password") {
		t.Fatal("help still offers show-password")
	}
}
