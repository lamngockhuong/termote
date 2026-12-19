package main

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// containerCLI is an installed release (not a checkout) with a fake docker.
// Its `docker run` records the arguments and environment and listens on the
// published port, like the real container would; its `docker exec ...
// socket-request` (containerExec) answers health while that runs.
type containerCLI struct {
	*testCLI
	runArgs []string
	runEnv  map[string]string
	srv     *http.Server
	// execCalls are the containerExec commands run.
	execCalls [][]string
	// oldImage: the container runs an image from before socket-request.
	oldImage bool
}

// fakeContainerExec replaces containerExec for the test with exec.
func fakeContainerExec(t *testing.T, exec func(stdin []byte, name string, args ...string) ([]byte, []byte, error)) {
	t.Helper()
	old := containerExec
	containerExec = exec
	t.Cleanup(func() { containerExec = old })
}

func newContainerCLI(t *testing.T) *containerCLI {
	cc := &containerCLI{testCLI: newTestCLI(t, "linux")}
	cc.exe = filepath.Join(cc.versionsDir(), "1.0.0", "bin", "termote")
	cc.runner.paths["docker"] = true
	cc.runner.outputs["docker rm -f termote"] = ""
	cc.runner.onOutput = func(argv, env []string) (string, bool) {
		if len(argv) < 2 || argv[0] != "docker" || argv[1] != "run" {
			return "", false
		}
		cc.runArgs = argv
		cc.runEnv = map[string]string{}
		for _, kv := range env {
			k, v, _ := strings.Cut(kv, "=")
			cc.runEnv[k] = v
		}
		port := strings.Split(argv[slices.Index(argv, "-p")+1], ":")[1]
		ln, err := net.Listen("tcp", "127.0.0.1:"+port)
		if err != nil {
			return "", false
		}
		cc.srv = &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// The CLI reaches the container through exec only.
			w.WriteHeader(http.StatusUnauthorized)
		})}
		go cc.srv.Serve(ln)
		return "abc123\n", true
	}
	fakeContainerExec(t, func(_ []byte, name string, args ...string) ([]byte, []byte, error) {
		cc.execCalls = append(cc.execCalls, append([]string{name}, args...))
		switch {
		case cc.srv == nil:
			return nil, []byte("Error: No such container: termote"), errors.New("exit status 1")
		case cc.oldImage:
			return nil, []byte("Error: unknown command: socket-request"), errors.New("exit status 1")
		}
		return []byte(fmt.Sprintf(`{"status":200,"body":{"status":"ok","version":%q}}`, cc.version)), nil, nil
	})
	t.Cleanup(func() {
		if cc.srv != nil {
			cc.srv.Close()
		}
	})
	return cc
}

func TestContainerUpRunsTheReleaseImage(t *testing.T) {
	cc := newContainerCLI(t)
	cc.saveConfig(savedConfig{Port: 7690, Mux: "herdr", PasswordHash: testHash("native-pass"), AllowHosts: []string{"native.lan"}})
	port := freePort(t)
	ws := filepath.Join(t.TempDir(), "ws")
	if code := cc.main([]string{"container", "up", "--port", strconv.Itoa(port), "--lan", "--allow-host", "c.lan", "--workspace", ws}); code != 0 {
		t.Fatalf("code %d\n%s%s", code, cc.stdout.String(), cc.stderr.String())
	}
	if !cc.runner.called("docker pull ghcr.io/lamngockhuong/termote:1.0.0") {
		t.Fatalf("image not pulled: %v", cc.runner.calls)
	}
	args := strings.Join(cc.runArgs, " ")
	wants := []string{"--name termote", "--restart unless-stopped", fmt.Sprintf("-p 0.0.0.0:%d:7680", port),
		"--mount type=bind,src=" + ws + ",dst=/workspace", "-e TERMOTE_PASS_HASH", "-e TERMOTE_WORKSPACE_HOME", "-e TERMOTE_CONTAINER_CLI_SOCKET_DIR", "ghcr.io/lamngockhuong/termote:1.0.0",
		"--mount type=volume,src=" + containerStateVolume() + ",dst=/home/termote/.local/state"}
	if os.Getuid() >= 0 { // no uid on Windows, so no --user
		wants = append(wants, "--user "+strconv.Itoa(os.Getuid())+":")
	}
	for _, want := range wants {
		if !strings.Contains(args, want) {
			t.Errorf("run args miss %q: %s", want, args)
		}
	}
	cfg, _ := cc.loadConfig()
	containerHash := cfg.Container.PasswordHash
	if strings.Contains(args, containerHash) || strings.Contains(args, "native-pass") || strings.Contains(args, "TERMOTE_PASS_HASH=") {
		t.Fatalf("password or its hash on the command line: %s", args)
	}
	// The container gets a password of its own, never the native one, and
	// only its hash.
	if !validPasswordHash(containerHash) || verifyPassword(containerHash, "native-pass") || containerHash == cfg.PasswordHash {
		t.Fatalf("container password hash %q", containerHash)
	}
	for k, v := range cc.runEnv {
		if strings.Contains(v, "native-pass") || strings.Contains(v, cfg.PasswordHash) {
			t.Fatalf("native password passed to the container in %s", k)
		}
	}
	// The runtime forwards only the variables named with -e: no password.
	if slices.Contains(cc.runArgs, "TERMOTE_PASS") {
		t.Fatalf("a password passed to the container: %s", args)
	}
	if cc.runEnv["TERMOTE_PASS_HASH"] != containerHash || cc.runEnv["NO_AUTH"] != "false" || cc.runEnv["TERMOTE_USER"] != adminUser ||
		cc.runEnv["TERMOTE_CONTAINER_CLI_SOCKET_DIR"] != containerCLISocketDir ||
		!strings.Contains(cc.runEnv["TERMOTE_ALLOWED_HOSTS"], "c.lan") || !strings.Contains(cc.runEnv["TERMOTE_ALLOWED_HOSTS"], "192.168.1.20") {
		t.Fatalf("run env %v", cc.runEnv)
	}
	// Its health is read through exec, never with a password over TCP.
	health := "docker exec -i termote /usr/local/bin/termote socket-request GET /api/mux/health"
	if len(cc.execCalls) == 0 || strings.Join(cc.execCalls[len(cc.execCalls)-1], " ") != health {
		t.Fatalf("health not read through exec: %v", cc.execCalls)
	}
	if !isDir(ws) {
		t.Fatal("workspace not created")
	}
	if cc.runEnv["TERMOTE_WORKSPACE_HOME"] != "" {
		t.Errorf("TERMOTE_WORKSPACE_HOME = %q for a workspace below no home", cc.runEnv["TERMOTE_WORKSPACE_HOME"])
	}
	// The container settings are saved apart; the native ones and the
	// native password stay.
	if cfg.Port != 7690 || cfg.Mux != "herdr" || strings.Join(cfg.AllowHosts, ",") != "native.lan" || !verifyPassword(cfg.PasswordHash, "native-pass") {
		t.Fatalf("native config changed: %+v", cfg)
	}
	if k := cfg.Container; k == nil || k.Port != port || !k.LAN || k.Workspace != ws || strings.Join(k.AllowHosts, ",") != "c.lan" {
		t.Fatalf("container config %+v", cfg.Container)
	}

	// A second up keeps the saved container settings; --lan=false turns one off.
	cc.srv.Close()
	cc.srv = nil
	cc.runArgs = nil
	if code := cc.main([]string{"container", "up", "--lan=false"}); code != 0 {
		t.Fatalf("second up: %s", cc.stderr.String())
	}
	if args := strings.Join(cc.runArgs, " "); !strings.Contains(args, fmt.Sprintf("-p 127.0.0.1:%d:7680", port)) || !strings.Contains(args, ws) {
		t.Fatalf("saved settings not reused: %s", args)
	}
	if cc.runEnv["TERMOTE_PASS_HASH"] != containerHash {
		t.Fatalf("saved container password not reused: %q", cc.runEnv["TERMOTE_PASS_HASH"])
	}
}

// A config an older version saved, where the container ran with the native
// server's password: up gives the container a new one of its own, says so
// once, and leaves the native one as it was.
func TestContainerUpGivesTheContainerItsOwnPassword(t *testing.T) {
	cc := newContainerCLI(t)
	port := freePort(t)
	cc.saveConfig(savedConfig{Port: 7690, PasswordHash: testHash("native-pass"), Container: &containerConfig{Port: port, Mux: "tmux", Workspace: filepath.Join(t.TempDir(), "ws")}})
	if code := cc.main([]string{"container", "up"}); code != 0 {
		t.Fatalf("up: %s%s", cc.stdout.String(), cc.stderr.String())
	}
	cfg, _ := cc.loadConfig()
	got := cfg.Container.PasswordHash
	if !verifyPassword(cfg.PasswordHash, "native-pass") || !validPasswordHash(got) || verifyPassword(got, "native-pass") {
		t.Fatalf("native %q, container %q", cfg.PasswordHash, got)
	}
	if cc.runEnv["TERMOTE_PASS_HASH"] != got {
		t.Fatalf("container ran with %q, saved %q", cc.runEnv["TERMOTE_PASS_HASH"], got)
	}
	out := cc.stdout.String()
	if !strings.Contains(out, "container now has its own password") || strings.Contains(out, "show-password") {
		t.Errorf("change not reported, or a command that is gone named:\n%s", out)
	}
	// Off a terminal the new password is not printed: no credentials box,
	// the command that shows a new one in a terminal instead.
	if strings.Contains(out, "native server shares") || strings.Contains(out, "TERMOTE CREDENTIALS") || !strings.Contains(out, "termote container up --fresh") {
		t.Errorf("shared password reported, or the password printed off a terminal:\n%s", out)
	}

	// Once: the next up reuses it and says nothing about it.
	cc.srv.Close()
	cc.srv = nil
	cc.stdout.Reset()
	if code := cc.main([]string{"container", "up"}); code != 0 {
		t.Fatalf("second up: %s", cc.stderr.String())
	}
	if cc.runEnv["TERMOTE_PASS_HASH"] != got || strings.Contains(cc.stdout.String(), "now has its own password") {
		t.Fatalf("second up: env %q\n%s", cc.runEnv["TERMOTE_PASS_HASH"], cc.stdout.String())
	}

	// --fresh changes the container's only.
	cc.srv.Close()
	cc.srv = nil
	if code := cc.main([]string{"container", "up", "--fresh"}); code != 0 {
		t.Fatalf("up --fresh: %s", cc.stderr.String())
	}
	cfg, _ = cc.loadConfig()
	if !verifyPassword(cfg.PasswordHash, "native-pass") || cfg.Container.PasswordHash == got || verifyPassword(cfg.Container.PasswordHash, "native-pass") ||
		cc.runEnv["TERMOTE_PASS_HASH"] != cfg.Container.PasswordHash {
		t.Fatalf("--fresh: native %q, container %q, env %q", cfg.PasswordHash, cfg.Container.PasswordHash, cc.runEnv["TERMOTE_PASS_HASH"])
	}
}

func TestContainerUpRefusesBusyPort(t *testing.T) {
	cc := newContainerCLI(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	if code := cc.main([]string{"container", "up", "--port", strconv.Itoa(port)}); code != 1 || !strings.Contains(cc.stderr.String(), "--port") {
		t.Fatalf("code %d stderr %q", code, cc.stderr.String())
	}
	if cc.runArgs != nil {
		t.Fatal("container started on a busy port")
	}
}

func TestContainerUpBuildsFromCheckout(t *testing.T) {
	cc := newContainerCLI(t)
	cc.exe = filepath.Join(cc.projectDir, "server", "termote-dev")
	cc.version = cliVersion
	writeFile(t, filepath.Join(cc.projectDir, "pwa", "package.json"), "{}")
	writeFile(t, filepath.Join(cc.projectDir, "pwa", "dist", "index.html"), "<html>")
	writeFile(t, filepath.Join(cc.projectDir, "Dockerfile"), "FROM x")
	if code := cc.main([]string{"container", "up", "--port", strconv.Itoa(freePort(t)), "--no-auth"}); code != 0 {
		t.Fatalf("code %d %s", code, cc.stderr.String())
	}
	for _, want := range []string{"pnpm --filter termote build", "go build -ldflags=-s -w -o termote-linux-amd64 .", "docker build -t termote:local ."} {
		if !cc.runner.called(want) {
			t.Errorf("missing %q: %v", want, cc.runner.calls)
		}
	}
	if cc.runner.called("docker pull") || cc.runArgs[len(cc.runArgs)-1] != "termote:local" {
		t.Fatalf("checkout ran %v", cc.runArgs)
	}
	if cc.runEnv["NO_AUTH"] != "true" || cc.runEnv["TERMOTE_PASS_HASH"] != "" {
		t.Fatalf("no-auth env: TERMOTE_PASS_HASH %q, NO_AUTH %q", cc.runEnv["TERMOTE_PASS_HASH"], cc.runEnv["NO_AUTH"])
	}

	release := newContainerCLI(t)
	if code := release.main([]string{"container", "up", "--build"}); code != 1 || !strings.Contains(release.stderr.String(), "checkout") {
		t.Fatalf("--build outside a checkout: %d %s", code, release.stderr.String())
	}
}

func TestContainerDownLogsStatus(t *testing.T) {
	cc := newContainerCLI(t)
	cc.runner.paths["tailscale"] = true
	cc.runner.outputs["tailscale serve --https=8443 off"] = ""
	cc.runner.outputs["tailscale serve status --json"] = `{"Web":{"box.ts.net:8443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:7681"}}}}}`
	cc.saveConfig(savedConfig{PasswordHash: testHash("p"), Tailscale: "native.ts.net", Container: &containerConfig{Port: 7681, Tailscale: "box.ts.net:8443"}})
	if code := cc.main([]string{"container", "down"}); code != 0 || !cc.runner.called("docker rm -f termote") {
		t.Fatalf("down: %d %v", code, cc.runner.calls)
	}
	// Only the container's mapping goes; the native one (443) stays.
	if !cc.runner.called("tailscale serve --https=8443 off") || cc.runner.called("tailscale serve --https=443 off") {
		t.Fatalf("tailscale calls %v", cc.runner.calls)
	}
	cc.main([]string{"container", "logs", "-f"})
	if !cc.runner.called("docker logs --tail 50 -f termote") {
		t.Fatalf("logs: %v", cc.runner.calls)
	}
	if code := cc.main([]string{"container", "status"}); code != 1 || !strings.Contains(cc.stdout.String(), "no container") {
		t.Fatalf("status without a container: %d\n%s", code, cc.stdout.String())
	}
	if code := cc.main([]string{"container", "bogus"}); code != 2 {
		t.Fatalf("unknown subcommand code %d", code)
	}
}

// The username is shared with the native server: up passes the saved one (or
// --user) to the container through the environment, never the command line.
func TestContainerUpUser(t *testing.T) {
	cc := newContainerCLI(t)
	cc.saveConfig(savedConfig{Port: 7690, User: "bob", PasswordHash: testHash("native-pass")})
	port := strconv.Itoa(freePort(t))
	if code := cc.main([]string{"container", "up", "--port", port}); code != 0 {
		t.Fatalf("up: %s", cc.stderr.String())
	}
	args := strings.Join(cc.runArgs, " ")
	if cc.runEnv["TERMOTE_USER"] != "bob" || !strings.Contains(args, "-e TERMOTE_USER") || strings.Contains(args, "TERMOTE_USER=") {
		t.Fatalf("saved user not passed: env %v args %s", cc.runEnv, args)
	}
	if strings.Contains(cc.stdout.String(), "shares this username") {
		t.Errorf("unchanged username reported:\n%s", cc.stdout.String())
	}

	cc.srv.Close()
	cc.srv = nil
	cc.stdout.Reset()
	if code := cc.main([]string{"container", "up", "--user", "carol"}); code != 0 {
		t.Fatalf("up --user: %s", cc.stderr.String())
	}
	if cfg, _ := cc.loadConfig(); cc.runEnv["TERMOTE_USER"] != "carol" || cfg.User != "carol" || cfg.Port != 7690 {
		t.Fatalf("--user carol: env %v config %+v", cc.runEnv, cfg)
	}
	if out := cc.stdout.String(); !strings.Contains(out, "native server shares this username") {
		t.Errorf("new username not reported:\n%s", out)
	}

	cc.runArgs = nil
	if code := cc.main([]string{"container", "up", "--user", "bad:name"}); code != 2 || cc.runArgs != nil {
		t.Fatalf("bad --user: code %d, ran %v", code, cc.runArgs)
	}
	if cfg, _ := cc.loadConfig(); cfg.User != "carol" {
		t.Fatalf("refused --user saved: %+v", cfg)
	}
}

// --no-auth on the container keeps its own saved password and the native
// one, and passes neither to the container.
func TestContainerNoAuthKeepsThePasswords(t *testing.T) {
	cc := newContainerCLI(t)
	port := freePort(t)
	cc.saveConfig(savedConfig{Port: 7690, PasswordHash: testHash("native-pass"), Container: &containerConfig{Port: port, Mux: "tmux", Workspace: filepath.Join(t.TempDir(), "ws"), PasswordHash: testHash("container-pass")}})
	if code := cc.main([]string{"container", "up", "--no-auth"}); code != 0 {
		t.Fatalf("up: %s", cc.stderr.String())
	}
	if cfg, _ := cc.loadConfig(); !verifyPassword(cfg.PasswordHash, "native-pass") || !verifyPassword(cfg.Container.PasswordHash, "container-pass") || !cfg.Container.NoAuth {
		t.Fatalf("container --no-auth changed a password: %+v %+v", cfg, cfg.Container)
	}
	if cc.runEnv["TERMOTE_PASS_HASH"] != "" || cc.runEnv["NO_AUTH"] != "true" {
		t.Fatalf("--no-auth env: TERMOTE_PASS_HASH %q, NO_AUTH %q", cc.runEnv["TERMOTE_PASS_HASH"], cc.runEnv["NO_AUTH"])
	}
}

func TestContainerUserArgs(t *testing.T) {
	if os.Getuid() < 0 {
		t.Skip("no uid on Windows")
	}
	cc := newContainerCLI(t)
	cc.runner.outputs["podman info --format {{.Host.Security.Rootless}}"] = "true\n"
	if got := strings.Join(cc.containerUserArgs("podman"), " "); got != "--userns=keep-id" {
		t.Errorf("rootless podman: %q", got)
	}
	cc.runner.outputs["docker info --format {{.SecurityOptions}}"] = "[name=seccomp,profile=builtin name=rootless]\n"
	if got := cc.containerUserArgs("docker"); len(got) != 0 {
		t.Errorf("rootless docker: %v", got)
	}
	cc.runner.outputs["docker info --format {{.SecurityOptions}}"] = "[name=seccomp,profile=builtin]\n"
	if got := strings.Join(cc.containerUserArgs("docker"), " "); !strings.HasPrefix(got, "--user ") {
		t.Errorf("rootful docker: %q", got)
	}
}

// A container up that fails on the port or Tailscale leaves the running
// container alone.
func TestContainerUpChecksBeforeReplacing(t *testing.T) {
	cc := newContainerCLI(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	busy := ln.Addr().(*net.TCPAddr).Port
	cc.saveConfig(savedConfig{PasswordHash: testHash("p"), Container: &containerConfig{Port: freePort(t)}})
	cc.main([]string{"container", "up", "--port", strconv.Itoa(busy)})
	cc.runner.paths["tailscale"] = true
	cc.runner.outputs["tailscale serve status --json"] = `{"Web":{"box.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:7690"}}}}}`
	if code := cc.main([]string{"container", "up", "--tailscale", "box.ts.net"}); code != 1 || !strings.Contains(cc.stderr.String(), "already serves") {
		t.Fatalf("tailscale takeover: %d %s", code, cc.stderr.String())
	}
	if cc.runner.called("docker rm -f termote") {
		t.Fatal("the running container was removed by an up that failed")
	}
}

// The container's backend is its own: --mux is saved with the container
// settings and reaches the server through TERMOTE_MUX, never argv.
func TestContainerUpMux(t *testing.T) {
	cc := newContainerCLI(t)
	// The native server's herdr does not decide the container's backend.
	cc.saveConfig(savedConfig{Port: 7690, Mux: "herdr", PasswordHash: testHash("p")})
	port := strconv.Itoa(freePort(t))
	up := func(args ...string) int {
		t.Helper()
		if cc.srv != nil {
			cc.srv.Close()
			cc.srv = nil
		}
		cc.runArgs, cc.runEnv = nil, nil
		cc.stdout.Reset()
		cc.stderr.Reset()
		return cc.main(append([]string{"container", "up"}, args...))
	}
	containerMux := func() string {
		t.Helper()
		cfg, _ := cc.loadConfig()
		if cfg.Mux != "herdr" {
			t.Fatalf("native backend changed: %q", cfg.Mux)
		}
		return cfg.Container.Mux
	}

	// First up, no terminal: tmux, with a hint.
	if code := up("--port", port); code != 0 {
		t.Fatalf("first up: %s", cc.stderr.String())
	}
	if cc.runEnv["TERMOTE_MUX"] != "tmux" || containerMux() != "tmux" || !strings.Contains(cc.stdout.String(), "--mux herdr") {
		t.Fatalf("default backend: env %v saved %q\n%s", cc.runEnv, containerMux(), cc.stdout.String())
	}
	if code := up("--mux", "herdr"); code != 0 {
		t.Fatalf("--mux herdr: %s", cc.stderr.String())
	}
	args := strings.Join(cc.runArgs, " ")
	if !strings.Contains(args, "-e TERMOTE_MUX") || strings.Contains(args, "TERMOTE_MUX=") || cc.runEnv["TERMOTE_MUX"] != "herdr" ||
		cc.runEnv["TERMOTE_HERDR_ALLOW_NO_AUTH"] != "false" || containerMux() != "herdr" {
		t.Fatalf("--mux herdr: args %s env %v", args, cc.runEnv)
	}
	if !strings.Contains(cc.stdout.String(), "Backend: herdr") {
		t.Fatalf("access info names another backend:\n%s", cc.stdout.String())
	}
	// The saved backend is kept; --mux tmux switches back.
	if code := up(); code != 0 || cc.runEnv["TERMOTE_MUX"] != "herdr" {
		t.Fatalf("saved herdr not kept: %d %v", code, cc.runEnv)
	}
	if code := up("--mux", "tmux"); code != 0 || cc.runEnv["TERMOTE_MUX"] != "tmux" || containerMux() != "tmux" {
		t.Fatalf("--mux tmux: %d %v", code, cc.runEnv)
	}

	if code := up("--mux", "screen"); code != 2 || !strings.Contains(cc.stderr.String(), `unknown --mux "screen" (use: tmux, herdr, zellij)`) {
		t.Fatalf("--mux screen: %d %s", code, cc.stderr.String())
	}
	if code := up("--mux", "zellij"); code != 0 || cc.runEnv["TERMOTE_MUX"] != "zellij" || containerMux() != "zellij" {
		t.Fatalf("--mux zellij: %d %v %s", code, cc.runEnv, cc.stderr.String())
	}
	if code := up("--mux", "tmux"); code != 0 {
		t.Fatalf("back to tmux: %s", cc.stderr.String())
	}
	// herdr without auth needs --allow-herdr-no-auth, also when no-auth is saved.
	if code := up("--mux", "herdr", "--no-auth"); code != 2 || !strings.Contains(cc.stderr.String(), "--allow-herdr-no-auth") || cc.runArgs != nil {
		t.Fatalf("--mux herdr --no-auth: %d %s", code, cc.stderr.String())
	}
	if code := up("--no-auth"); code != 0 {
		t.Fatalf("tmux --no-auth: %s", cc.stderr.String())
	}
	if code := up("--mux", "herdr"); code != 2 || cc.runArgs != nil {
		t.Fatalf("saved no-auth + --mux herdr: %d %s", code, cc.stderr.String())
	}
	if code := up("--mux", "herdr", "--allow-herdr-no-auth"); code != 0 || cc.runEnv["TERMOTE_HERDR_ALLOW_NO_AUTH"] != "true" || cc.runEnv["NO_AUTH"] != "true" {
		t.Fatalf("--allow-herdr-no-auth: %d %v %s", code, cc.runEnv, cc.stderr.String())
	}
	if cfg, _ := cc.loadConfig(); !cfg.Container.HerdrAllowNoAuth {
		t.Fatalf("--allow-herdr-no-auth not saved: %+v", cfg.Container)
	}
}

// The first up in a terminal asks for the backend, tmux first.
func TestContainerUpAsksForMux(t *testing.T) {
	for _, tt := range []struct {
		answer, want string
	}{{"2\n", "herdr"}, {"1\n", "tmux"}, {"", "tmux"}} {
		cc := newContainerCLI(t)
		cc.interactive = true
		cc.readPassword = func() (string, error) { return "typed-in", nil }
		cc.in = bufio.NewReader(strings.NewReader(tt.answer))
		if code := cc.main([]string{"container", "up", "--port", strconv.Itoa(freePort(t))}); code != 0 {
			t.Fatalf("answer %q: %s", tt.answer, cc.stderr.String())
		}
		cfg, _ := cc.loadConfig()
		if cc.runEnv["TERMOTE_MUX"] != tt.want || cfg.Container.Mux != tt.want {
			t.Fatalf("answer %q: env %v saved %q", tt.answer, cc.runEnv, cfg.Container.Mux)
		}
		// The typed password is saved as its hash, and only that reaches
		// the container.
		if !verifyPassword(cfg.Container.PasswordHash, "typed-in") || cc.runEnv["TERMOTE_PASS_HASH"] != cfg.Container.PasswordHash ||
			strings.Contains(strings.Join(cc.runArgs, " "), "typed-in") || strings.Contains(fmt.Sprint(cc.runEnv), "typed-in") {
			t.Fatalf("answer %q: typed password not hashed, or passed on: hash %q env %v", tt.answer, cfg.Container.PasswordHash, cc.runEnv)
		}
	}
	// Once saved, it is not asked again.
	cc := newContainerCLI(t)
	cc.interactive = true
	cc.saveConfig(savedConfig{PasswordHash: testHash("p"), Container: &containerConfig{Port: freePort(t), Mux: "herdr"}})
	if code := cc.main([]string{"container", "up"}); code != 0 || strings.Contains(cc.stdout.String(), "Select") || cc.runEnv["TERMOTE_MUX"] != "herdr" {
		t.Fatalf("saved backend asked again: %d %v\n%s", code, cc.runEnv, cc.stdout.String())
	}
}

// A workspace that is the host home dir, or holds it, tells the container
// where the home dir sits in it; one below it, or beside it, tells nothing.
func TestWorkspaceHome(t *testing.T) {
	cc := newContainerCLI(t)
	for ws, want := range map[string]string{
		cc.home:                       ".",
		filepath.Dir(cc.home):         filepath.Base(cc.home),
		filepath.Join(cc.home, "src"): "",
		t.TempDir():                   "",
	} {
		if got := cc.workspaceHome(ws); got != want {
			t.Errorf("workspaceHome(%s) = %q, want %q", ws, got, want)
		}
	}
}

// Where file names are compared without case, a workspace spelled with
// another case still holds the home dir, and the path keeps home's spelling.
func TestWorkspaceHomeIgnoresCase(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("file names keep their case here")
	}
	// Windows has a real C:\Users, which would resolve to its own spelling.
	root := "/"
	if runtime.GOOS == "windows" {
		root = `\termote-no-such-dir\`
	}
	cc := newContainerCLI(t)
	cc.home = root + "Users/a"
	for ws, want := range map[string]string{
		root + "users/a": ".",
		root + "USERS":   "a",
		root + "users/b": "",
	} {
		if got := cc.workspaceHome(ws); got != want {
			t.Errorf("workspaceHome(%s) = %q, want %q", ws, got, want)
		}
	}
}

// On Linux a workspace differing from the home only in case holds it when
// the folded path is the same directory (a mount that ignores case, stood in
// for here by a symlink).
func TestWorkspaceHomeCaseFoldedMount(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("darwin and windows compare names without case")
	}
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "users"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("users", filepath.Join(root, "Users")); err != nil {
		t.Fatal(err)
	}
	cc := newContainerCLI(t)
	// The leaf is missing, so the symlink is not resolved away.
	cc.home = filepath.Join(root, "Users", "a")
	for ws, want := range map[string]string{
		filepath.Join(root, "users"): "a",
		filepath.Join(root, "USERS"): "",
	} {
		if got := cc.workspaceHome(ws); got != want {
			t.Errorf("workspaceHome(%s) = %q, want %q", ws, got, want)
		}
	}
}

// Each existing name takes the spelling its directory lists; an exact name,
// a missing one and the names after it are kept.
func TestDiskSpelling(t *testing.T) {
	base := t.TempDir()
	if err := os.MkdirAll(filepath.Join(base, "Ws", "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		filepath.Join(base, "Ws", "sub"):                       filepath.Join(base, "Ws", "sub"),
		filepath.Join(base, "Ws", "nope", "Deep"):              filepath.Join(base, "Ws", "nope", "Deep"),
		filepath.Join(base, "Ws") + string(filepath.Separator): filepath.Join(base, "Ws"),
	}
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		cases[filepath.Join(base, "wS", "SUB")] = filepath.Join(base, "Ws", "sub")
		cases[filepath.Join(base, "WS", "nope", "Deep")] = filepath.Join(base, "Ws", "nope", "Deep")
	} else {
		// Names keep their case here: another spelling is another (missing) name.
		cases[filepath.Join(base, "wS", "SUB")] = filepath.Join(base, "wS", "SUB")
		// Two entries equal without case: the exact one is kept.
		if err := os.Mkdir(filepath.Join(base, "WS"), 0o700); err != nil {
			t.Fatal(err)
		}
		cases[filepath.Join(base, "WS")] = filepath.Join(base, "WS")
	}
	for in, want := range cases {
		if got := diskSpelling(in); got != want {
			t.Errorf("diskSpelling(%s) = %s, want %s", in, got, want)
		}
	}
}

// A workspace typed in another case is mounted, saved and matched against
// the home by its own spelling.
func TestContainerUpWorkspaceSpelledInAnotherCase(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("file names keep their case here")
	}
	cc := newContainerCLI(t)
	cc.home = filepath.Join(t.TempDir(), "Home")
	if err := os.Mkdir(cc.home, 0o700); err != nil {
		t.Fatal(err)
	}
	typed := filepath.Join(filepath.Dir(cc.home), "hOME")
	if code := cc.main([]string{"container", "up", "--port", strconv.Itoa(freePort(t)), "--workspace", typed}); code != 0 {
		t.Fatalf("code %d\n%s%s", code, cc.stdout.String(), cc.stderr.String())
	}
	if args := strings.Join(cc.runArgs, " "); !strings.Contains(args, "--mount type=bind,src="+cc.home+",dst=/workspace") {
		t.Errorf("mount not by the dir's own name: %s", args)
	}
	if got := cc.runEnv["TERMOTE_WORKSPACE_HOME"]; got != "." {
		t.Errorf("TERMOTE_WORKSPACE_HOME = %q, want .", got)
	}
	if cfg, _ := cc.loadConfig(); cfg.Container == nil || cfg.Container.Workspace != cc.home {
		t.Errorf("saved workspace %+v", cfg.Container)
	}
}

// A runtime that refuses to run says why on stderr; the error carries it.
func TestWithStderr(t *testing.T) {
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), helperEnv+"=exit-stderr")
	_, err := cmd.Output()
	got := withStderr(err)
	var ee *exec.ExitError
	if !errors.As(got, &ee) || !strings.Contains(got.Error(), "statfs /users/a: no such file or directory") {
		t.Fatalf("withStderr = %v", got)
	}
	plain := errors.New("fake")
	if withStderr(plain) != plain {
		t.Fatal("an error without stderr changed")
	}
}

func TestContainerUpPlaces(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test CLI saves a Unix config, which refuses a path holding ':' (C:\\...)")
	}
	cc := newContainerCLI(t)
	notes := mkdir(t, filepath.Join(cc.home, "notes"))
	docs := mkdir(t, filepath.Join(cc.home, "my docs"))
	ws := filepath.Join(t.TempDir(), "ws")
	port := freePort(t)
	up := func(args ...string) string {
		t.Helper()
		if cc.srv != nil {
			cc.srv.Close()
			cc.srv = nil
		}
		cc.runArgs = nil
		if code := cc.main(append([]string{"container", "up"}, args...)); code != 0 {
			t.Fatalf("up %v: code %d\n%s%s", args, code, cc.stdout.String(), cc.stderr.String())
		}
		return strings.Join(cc.runArgs, " ")
	}
	notesMount := "--mount type=bind,src=" + notes + ",dst=/places/" + placeID(notes) + "-notes"
	docsMount := "--mount type=bind,src=" + docs + ",dst=/places/" + placeID(docs) + "-my_docs"

	args := up("--port", strconv.Itoa(port), "--workspace", ws, "--allow-path", notes, "--allow-path", docs)
	for _, want := range []string{notesMount, docsMount, "-e TERMOTE_PLACES"} {
		if !strings.Contains(args, want) {
			t.Errorf("run args miss %q: %s", want, args)
		}
	}
	if strings.Contains(args, "TERMOTE_PLACES=") {
		t.Fatalf("places on the command line: %s", args)
	}
	got := parsePlacesEnv(cc.runEnv["TERMOTE_PLACES"])
	if len(got) != 2 || got[0] != (placeSpec{ID: placeID(docs), Name: "my docs", Path: "/places/" + placeID(docs) + "-my_docs"}) ||
		got[1] != (placeSpec{ID: placeID(notes), Name: "notes", Path: "/places/" + placeID(notes) + "-notes"}) {
		t.Fatalf("TERMOTE_PLACES = %+v", got)
	}
	if cfg, _ := cc.loadConfig(); cfg.Container == nil || strings.Join(cfg.Container.AllowPaths, "|") != docs+"|"+notes || len(cfg.AllowPaths) != 0 {
		t.Fatalf("saved %+v", cfg.Container)
	}

	// A plain up keeps the list; removing one leaves the other's mount.
	if args := up(); !strings.Contains(args, notesMount) || !strings.Contains(args, docsMount) {
		t.Fatalf("plain up lost the places: %s", args)
	}
	args = up("--remove-path", docs)
	if !strings.Contains(args, notesMount) || strings.Contains(args, "my_docs") {
		t.Fatalf("after remove: %s", args)
	}
	if cfg, _ := cc.loadConfig(); strings.Join(cfg.Container.AllowPaths, "|") != notes {
		t.Fatalf("saved after remove %+v", cfg.Container)
	}

	// A saved folder that fails now is not mounted.
	os.RemoveAll(notes)
	if args := up(); strings.Contains(args, "/places/") || strings.Contains(args, "TERMOTE_PLACES") {
		t.Fatalf("a gone place mounted: %s", args)
	}
	if !strings.Contains(cc.stdout.String(), "termote container up --remove-path "+notes) {
		t.Errorf("skipped place not reported:\n%s", cc.stdout.String())
	}
}

func TestContainerUpRefusesPlaces(t *testing.T) {
	cc := newContainerCLI(t)
	mkdir(t, cc.stateDir())
	ws := mkdir(t, filepath.Join(cc.home, "ws"))
	comma := mkdir(t, filepath.Join(cc.home, "a,b"))
	inWS := mkdir(t, filepath.Join(ws, "sub"))
	for p, want := range map[string]string{
		filepath.Join(cc.home, ".local"): "never serves",
		comma:                            "',' cannot be mounted",
		inWS:                             "overlaps the workspace",
		cc.home:                          "home directory",
	} {
		cc.stderr.Reset()
		cc.runArgs = nil
		if code := cc.main([]string{"container", "up", "--workspace", ws, "--allow-path", p}); code == 0 || !strings.Contains(cc.stderr.String(), want) || cc.runArgs != nil {
			t.Errorf("%s: code %d, stderr %q", p, code, cc.stderr.String())
		}
	}
	// A workspace inside an allowed folder overlaps it as well.
	outer := mkdir(t, filepath.Join(cc.home, "outer"))
	cc.stderr.Reset()
	if code := cc.main([]string{"container", "up", "--workspace", filepath.Join(outer, "ws"), "--allow-path", outer}); code == 0 || !strings.Contains(cc.stderr.String(), "overlaps the workspace") {
		t.Errorf("workspace in place: code %d, %q", code, cc.stderr.String())
	}
	if cfg, _ := cc.loadConfig(); cfg != nil && cfg.Container != nil {
		t.Fatalf("config saved for a refused up: %+v", cfg.Container)
	}
}

func TestPlaceMountName(t *testing.T) {
	for in, want := range map[string]string{"notes": "notes", "my docs": "my_docs", "a.b-c_d": "a.b-c_d", "ghi chú": "ghi_ch_", "x,y=z": "x_y_z"} {
		if got := placeMountName(in); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
}
