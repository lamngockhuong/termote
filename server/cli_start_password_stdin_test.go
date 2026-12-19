package main

import (
	"bufio"
	"io"
	"strings"
	"testing"
)

// blockingReader is a pipe whose writer never writes again: reading it
// fails the test.
type blockingReader struct{}

func (blockingReader) Read([]byte) (int, error) { panic("read past the limit") }

func TestParsePasswordStdinImpliesFresh(t *testing.T) {
	tc := newTestCLI(t, "linux")
	o, set, err := tc.parseOptionArgs("restart", []string{"--password-stdin"})
	if err != nil {
		t.Fatal(err)
	}
	if !o.passwordStdin || !o.fresh || !set["password-stdin"] {
		t.Fatalf("--password-stdin: %+v %v", o, set)
	}
}

func TestSetupAuthPasswordStdin(t *testing.T) {
	tc := newTestCLI(t, "linux")
	saved := &savedConfig{PasswordHash: testHash("old-password"), Container: &containerConfig{Port: 7680, PasswordHash: testHash("container-pass")}}
	read := func(stdin string) (string, bool, error) {
		tc.in = bufio.NewReader(strings.NewReader(stdin))
		a, err := tc.setupAuth(startOptions{fresh: true, passwordStdin: true}, nativeAuth(saved))
		if err == nil && !verifyPassword(a.hash, a.pass) {
			t.Fatalf("%q: hash %q is not the password's", stdin, a.hash)
		}
		return a.pass, a.fromStdin, err
	}
	for _, stdin := range []string{"chosen pass\n", "chosen pass\r\n", "chosen pass"} {
		if pass, fromStdin, err := read(stdin); err != nil || pass != "chosen pass" || !fromStdin {
			t.Fatalf("%q: %q %v %v", stdin, pass, fromStdin, err)
		}
	}
	// Only the first line is the password.
	if pass, _, err := read("first-line\nsecond-line\n"); err != nil || pass != "first-line" {
		t.Fatalf("first line: %q %v", pass, err)
	}
	for stdin, want := range map[string]string{
		"":                                  "no password",
		"\n":                                "no password",
		"abc12\n":                           "shorter than 8",
		strings.Repeat("x", 257) + "\n":     "longer than 256",
		"tab\there-pass\n":                  "control character",
		"container-pass\n":                  "other server's password",
		"bad-utf8-\xff-pass\n":              "control character",
		strings.Repeat("é", 7) + "\n":       "shorter than 8",
		"\x1b[31mcolored-password\x1b[0m\n": "control character",
	} {
		pass, _, err := read(stdin)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: want %q, got %q %v", stdin, want, pass, err)
		}
		if err != nil && strings.Contains(err.Error(), strings.TrimSpace(stdin)) && strings.TrimSpace(stdin) != "" {
			t.Errorf("%q: the error names the password: %v", stdin, err)
		}
	}
	// A line that never ends is refused once it is too long, without
	// waiting for the rest.
	tc.in = bufio.NewReader(io.MultiReader(strings.NewReader(strings.Repeat("x", 300)), blockingReader{}))
	if _, err := tc.setupAuth(startOptions{fresh: true, passwordStdin: true}, nativeAuth(saved)); err == nil || !strings.Contains(err.Error(), "longer than 256") {
		t.Fatalf("endless line: %v", err)
	}
	// The longest one, with CRLF.
	if pass, _, err := read(strings.Repeat("y", 256) + "\r\n"); err != nil || pass != strings.Repeat("y", 256) {
		t.Fatalf("256 bytes: %d %v", len(pass), err)
	}
	// Eight characters, counted as characters, not bytes.
	if pass, _, err := read(strings.Repeat("é", 8) + "\n"); err != nil || pass != strings.Repeat("é", 8) {
		t.Fatalf("8 runes: %q %v", pass, err)
	}
	// A dry run never reads stdin: it says a new password would be set.
	tc.in = bufio.NewReader(strings.NewReader(""))
	a, err := tc.setupAuth(startOptions{fresh: true, passwordStdin: true, dryRun: true}, nativeAuth(saved))
	if err != nil || !a.newPass() || a.pass == "old-password" || a.fromStdin || verifyPassword(a.hash, "old-password") {
		t.Fatalf("dry run: %+v %v", a, err)
	}
}

func TestPlanStartRefusesPasswordStdinWithoutSignIn(t *testing.T) {
	tc := newTestCLI(t, "linux")
	if err := tc.saveConfig(savedConfig{NoAuth: true, Mux: "tmux"}); err != nil {
		t.Fatal(err)
	}
	o, set, err := tc.parseOptionArgs("start", []string{"--password-stdin"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tc.planStart(o, set, false, true); err == nil || !strings.Contains(err.Error(), "sign-in is off") {
		t.Fatalf("got %v", err)
	}
}

// A password read from stdin is the caller's own: never printed back, even
// to a terminal.
func TestAccessInfoHidesStdinPassword(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.outTTY = true
	tc.showAccessInfo(startOptions{port: 7680, mux: "tmux", user: "bob", passwordStdin: true}, authResult{pass: "S3cret-pass", hash: testHash("S3cret-pass"), fromStdin: true})
	if out := tc.stdout.String(); strings.Contains(out, "S3cret-pass") || !strings.Contains(out, "Username: bob, with the password read from stdin") {
		t.Fatalf("output:\n%s", out)
	}
}
