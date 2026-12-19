package main

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

// recordedExec replaces containerExec, recording each call.
type recordedExec struct {
	argv   [][]string
	stdin  [][]byte
	stdout string
	stderr string
	err    error
}

func useRecordedExec(t *testing.T, f *recordedExec) {
	t.Helper()
	orig := containerExec
	containerExec = func(stdin []byte, name string, args ...string) ([]byte, []byte, error) {
		f.argv = append(f.argv, append([]string{name}, args...))
		f.stdin = append(f.stdin, stdin)
		return []byte(f.stdout), []byte(f.stderr), f.err
	}
	t.Cleanup(func() { containerExec = orig })
}

func TestContainerRequestRunsSocketRequest(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.runner.paths["podman"] = true
	f := &recordedExec{stdout: `{"status":200,"body":{"status":"ok","version":"2.50.0"}}` + "\n"}
	useRecordedExec(t, f)
	resp, code := tc.containerRequest(http.MethodPost, "/api/mux/devices/pair", []byte(`{"role":"view"}`))
	if code != http.StatusOK || resp == nil {
		t.Fatalf("code %d", code)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), `"version":"2.50.0"`) {
		t.Fatalf("body %s", body)
	}
	want := "podman exec -i " + containerName + " " + containerExe + " socket-request POST /api/mux/devices/pair"
	if got := strings.Join(f.argv[0], " "); got != want {
		t.Fatalf("argv %q, want %q", got, want)
	}
	if string(f.stdin[0]) != `{"role":"view"}` {
		t.Fatalf("stdin %q", f.stdin[0])
	}
	// No password anywhere on the command line.
	for _, a := range f.argv[0] {
		if strings.Contains(strings.ToLower(a), "pass") {
			t.Fatalf("argv names a password: %q", f.argv[0])
		}
	}
}

// What the container prints is untrusted: anything but one JSON object of
// the expected shape is no answer.
func TestContainerRequestRefusesBadOutput(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.runner.paths["docker"] = true
	for name, out := range map[string]string{
		"not json":     "hello",
		"two values":   `{"status":200}{"status":200}`,
		"bad status":   `{"status":42}`,
		"extra field":  `{"status":200,"exit":"now"}`,
		"string code":  `{"status":"200"}`,
		"broken body":  `{"status":200,"body":{]}`,
		"empty output": "",
	} {
		useRecordedExec(t, &recordedExec{stdout: out})
		if resp, code := tc.containerRequest(http.MethodGet, "/api/mux/health", nil); resp != nil || code != 0 {
			t.Errorf("%s: code %d, want no answer", name, code)
		}
	}
	// A body too large for socket-request is not sent at all.
	f := &recordedExec{stdout: `{"status":200}`}
	useRecordedExec(t, f)
	if _, code := tc.containerRequest(http.MethodPost, "/api/mux/devices/pair", make([]byte, socketRequestBodyMax+1)); code != 0 || len(f.argv) != 0 {
		t.Fatalf("oversized body: code %d, %d execs", code, len(f.argv))
	}
}

// Control characters in any string of the answer go before anything prints
// it: a device name from the container cannot drive the terminal.
func TestContainerRequestStripsControlCharacters(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.runner.paths["podman"] = true
	useRecordedExec(t, &recordedExec{stdout: `{"status":200,"body":{"devices":[{"name":"ph\u001b]0;pwned\u0007one","id":"a\u0000b"}],"k\u001bey":1}}`})
	resp, code := tc.containerRequest(http.MethodGet, "/api/mux/devices", nil)
	if code != http.StatusOK {
		t.Fatalf("code %d", code)
	}
	body, _ := io.ReadAll(resp.Body)
	if strings.ContainsAny(string(body), "\x1b\x07\x00") || strings.Contains(string(body), `\u001b`) || strings.Contains(string(body), `\u0007`) || strings.Contains(string(body), `\u0000`) {
		t.Fatalf("control characters kept: %s", body)
	}
	if !strings.Contains(string(body), `"ph]0;pwnedone"`) || !strings.Contains(string(body), `"key"`) {
		t.Fatalf("text lost: %s", body)
	}
}

// A container from before socket-request says how to update it; a
// container that does not run is not running.
func TestContainerRequestOldImageAndStopped(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.runner.paths["podman"] = true
	useRecordedExec(t, &recordedExec{stderr: "[ERROR] unknown command: socket-request\n", err: errors.New("exit status 2")})
	if _, code := tc.containerRequest(http.MethodGet, "/api/mux/health", nil); code != healthOldContainer {
		t.Fatalf("old image: code %d", code)
	}
	if !strings.Contains(describeCode(healthOldContainer), "termote container up") {
		t.Fatal("the old image's message does not name container up")
	}
	useRecordedExec(t, &recordedExec{stderr: "Error: no container with name or ID \"termote\" found\n", err: errors.New("exit status 125")})
	if _, code := tc.containerRequest(http.MethodGet, "/api/mux/health", nil); code != 0 {
		t.Fatalf("stopped container: code %d", code)
	}
	// Without a runtime nothing runs.
	tc.runner.paths["podman"] = false
	f := &recordedExec{}
	useRecordedExec(t, f)
	if _, code := tc.containerRequest(http.MethodGet, "/api/mux/health", nil); code != 0 || len(f.argv) != 0 {
		t.Fatalf("no runtime: code %d, %d execs", code, len(f.argv))
	}
}

// The device commands reach the container through exec when only it is set
// up, and print what it answered cleaned.
func TestDevicesListThroughContainerExec(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.runner.paths["podman"] = true
	if err := tc.saveConfig(savedConfig{Container: &containerConfig{Port: 7691, PasswordHash: testHash("container-pass")}}); err != nil {
		t.Fatal(err)
	}
	f := &recordedExec{stdout: `{"status":200,"body":{"devices":[]}}`}
	useRecordedExec(t, f)
	if code := tc.main([]string{"devices"}); code != 0 {
		t.Fatalf("devices: %d %s", code, tc.stderr.String())
	}
	if len(f.argv) == 0 || f.argv[0][len(f.argv[0])-1] != "/api/mux/devices" {
		t.Fatalf("execs %q", f.argv)
	}
	// A container from before socket-request: the command says to update it.
	useRecordedExec(t, &recordedExec{stderr: "unknown command: socket-request", err: errors.New("exit status 2")})
	tc.stderr.Reset()
	if code := tc.main([]string{"devices"}); code == 0 || !strings.Contains(tc.stderr.String(), "termote container up") {
		t.Fatalf("old container: %d %s", code, tc.stderr.String())
	}
}

func TestIsContainerPort(t *testing.T) {
	tc := newTestCLI(t, "linux")
	saved := &savedConfig{Port: 7680, Container: &containerConfig{Port: 7681}}
	if !tc.isContainerPort(saved, 7681) || tc.isContainerPort(saved, 7680) || tc.isContainerPort(nil, 7681) || tc.isContainerPort(&savedConfig{}, 7681) {
		t.Fatal("ports told apart wrongly")
	}
	// Both on one port: the container's while no native server is
	// registered.
	same := &savedConfig{Port: 7681, Container: &containerConfig{Port: 7681}}
	if !tc.isContainerPort(same, 7681) {
		t.Fatal("no native server registered: the container's port")
	}
}
