package core

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/lamngockhuong/termote/desktop/internal/core/installer"
)

// The app installs Termote on a target that has none (the offline page's
// Install, after the user's yes in a native dialog, main.go) by running the
// release installer it carries (package installer), never one fetched from
// the network:
//
//   - Linux and macOS: /bin/sh -s, the script on its stdin;
//   - WSL: wsl.exe -d <distro> --exec /bin/sh -s, likewise;
//   - Windows: powershell.exe -File on a copy of install.ps1 in the user's
//     temporary dir (the script is written for `irm | iex`, whose throw
//     ends a -File run with exit 1 too).
//
// The script goes through a temporary file (mode 0600), removed once the
// run ended: on stdin as a file, not a pipe, so the run never depends on the
// app staying open. Its environment is the app's without TERMOTE_* (a
// TERMOTE_VERSION would pin a release, TERMOTE_SKIP_SIGNATURE_CHECK skip the
// signature) and without GH_TOKEN or GITHUB_TOKEN (a token is the user's to
// give, not the app's to pass on), so it installs the newest stable release,
// checking its sha256 and its signature. Nothing it runs is ever killed: an
// installer stopped halfway may leave a half-written install.

// InstallSpawner starts argv with env and stdin (nil: none), its stdout and
// stderr written to out, and returns what waits for its end.
type InstallSpawner func(argv, env []string, stdin *os.File, out io.Writer) (wait func() error, err error)

// Installer writes t's installer to a temporary file and returns the argv
// that runs it, the file, and whether the file goes on the argv's stdin
// (sh -s) rather than on its command line (PowerShell's -File). The caller
// removes the file once the run ended.
func (t Target) Installer() (argv []string, file string, stdin bool, err error) {
	return t.installer(runtime.GOOS, "")
}

func (t Target) installer(goos, dir string) ([]string, string, bool, error) {
	script, pattern := installer.Shell(), "termote-install-*.sh"
	windows := t.Distro == "" && goos == "windows"
	if windows {
		script, pattern = installer.PowerShell(), "termote-install-*.ps1"
	}
	f, err := os.CreateTemp(dir, pattern) // mode 0600
	if err != nil {
		return nil, "", false, err
	}
	name := f.Name()
	if _, err := f.Write(script); err != nil {
		f.Close()
		os.Remove(name)
		return nil, "", false, err
	}
	if err := f.Close(); err != nil {
		os.Remove(name)
		return nil, "", false, err
	}
	switch {
	case windows:
		return []string{"powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", name}, name, false, nil
	case t.Distro != "":
		return []string{"wsl.exe", "-d", t.Distro, "--exec", "/bin/sh", "-s"}, name, true, nil
	}
	return []string{"/bin/sh", "-s"}, name, true, nil
}

// InstallerEnv is environ without TERMOTE_*, GH_TOKEN and GITHUB_TOKEN
// (names compared without case, as Windows does).
func InstallerEnv(environ []string) []string {
	out := make([]string, 0, len(environ))
	for _, kv := range environ {
		name, _, _ := strings.Cut(kv, "=")
		up := strings.ToUpper(name)
		if strings.HasPrefix(up, "TERMOTE_") || up == "GH_TOKEN" || up == "GITHUB_TOKEN" {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// SpawnInstaller starts argv as SpawnCommand does, with env and stdin.
func SpawnInstaller(argv, env []string, stdin *os.File, out io.Writer) (func() error, error) {
	return spawnWith(argv, env, stdin, out)
}

// The states of a target's install, for the progress page.
const (
	InstallIdle       = ""
	InstallConfirming = "confirming"
	InstallRunning    = "running"
	// InstallBackend: the terminal backend's installer runs.
	InstallBackend = "backend"
	// InstallStarting: installed, its first start runs.
	InstallStarting = "starting"
	InstallDone     = "done"
	InstallFailed   = "failed"
)

// InstallStatus is what the progress page shows of a target's install.
type InstallStatus struct {
	State  string
	Target string // the target's label
	Lines  []string
	// Installed: the installer ended well (a failure came from the start).
	Installed bool
	// Only: Termote was there, and only a backend is installed.
	Only bool
	// Mux is the backend it starts with (its id, "" until it is known) and
	// Backend its name; BackendReady: it is there, BackendFailed: its
	// installer failed.
	Mux, Backend                string
	BackendReady, BackendFailed bool
	Message                     string
	// Warning: it started, with a caveat (ServerControl's).
	Warning string
}

// Installs runs the app's installs, one per target at a time.
type Installs struct {
	// Lang is the language of the messages the pages show (English when
	// nil).
	Lang    func() string
	Spawn   InstallSpawner
	Environ func() []string
	now     func() time.Time

	mu   sync.Mutex
	runs map[string]*installRun
}

type installRun struct {
	st      InstallStatus
	started time.Time
	out     *lineTail
}

// NewInstalls returns the installs that spawn the installer for real.
func NewInstalls() *Installs {
	return &Installs{Spawn: SpawnInstaller, Environ: os.Environ, now: time.Now, runs: map[string]*installRun{}}
}

// active reports r asked (within updateAskWait), installing or starting;
// in.mu held.
func (in *Installs) active(r *installRun) bool {
	if r == nil {
		return false
	}
	switch r.st.State {
	case InstallRunning, InstallBackend, InstallStarting:
		return true
	case InstallConfirming:
		return in.now().Sub(r.started) < updateAskWait
	}
	return false
}

// Begin marks t's install as waiting for the user's answer; false while
// one is asked or runs for t. mux is the backend the user chose with it, "" for none named.
func (in *Installs) Begin(t Target, mux string) bool {
	st := InstallStatus{Mux: mux}
	if mux != "" {
		st.Backend = BackendName(TargetGOOS(t), mux)
	}
	return in.begin(t, st)
}

// BeginBackend is Begin of the install of backend mux on t, where Termote
// already is.
func (in *Installs) BeginBackend(t Target, mux string) bool {
	return in.begin(t, InstallStatus{Only: true, Mux: mux, Backend: BackendName(TargetGOOS(t), mux)})
}

func (in *Installs) begin(t Target, st InstallStatus) bool {
	in.mu.Lock()
	defer in.mu.Unlock()
	if in.active(in.runs[t.ID]) {
		return false
	}
	st.State, st.Target = InstallConfirming, t.Label
	in.runs[t.ID] = &installRun{st: st, started: in.now(), out: &lineTail{}}
	return true
}

// Cancel drops t's install the user said no to.
func (in *Installs) Cancel(t Target) {
	in.mu.Lock()
	defer in.mu.Unlock()
	if r := in.runs[t.ID]; r != nil && r.st.State == InstallConfirming {
		delete(in.runs, t.ID)
	}
}

// errNoInstall: Run without a Begin the user said yes to.
var errNoInstall = errors.New("no install was asked")

// Run runs t's installer the user said yes to, to its end: then t's install
// is starting (Finish ends it), or failed with what the installer wrote.
func (in *Installs) Run(t Target) error {
	in.mu.Lock()
	r := in.runs[t.ID]
	if r == nil || r.st.State != InstallConfirming {
		in.mu.Unlock()
		return errNoInstall
	}
	r.st.State, r.started = InstallRunning, in.now()
	in.mu.Unlock()
	err := in.install(t, r.out)
	in.mu.Lock()
	defer in.mu.Unlock()
	if err != nil {
		r.st.State, r.st.Message = InstallFailed, NativeText(langOf(in.Lang), "install.msg.stopped")
		return err
	}
	r.st.State, r.st.Installed = InstallStarting, true
	return nil
}

func (in *Installs) install(t Target, out io.Writer) error {
	argv, file, useStdin, err := t.Installer()
	if err != nil {
		out.Write([]byte(err.Error() + "\n"))
		return err
	}
	defer os.Remove(file)
	var stdin *os.File
	if useStdin {
		if stdin, err = os.Open(file); err != nil {
			out.Write([]byte(err.Error() + "\n"))
			return err
		}
		defer stdin.Close()
	}
	wait, err := in.Spawn(argv, InstallerEnv(in.Environ()), stdin, out)
	if err != nil {
		out.Write([]byte(err.Error() + "\n"))
		return err
	}
	return wait()
}

// UseBackend tells that t starts with backend mux, which is there.
func (in *Installs) UseBackend(t Target, mux string) {
	in.mu.Lock()
	defer in.mu.Unlock()
	if r := in.runs[t.ID]; r != nil && r.st.State == InstallStarting {
		r.st.Mux, r.st.Backend, r.st.BackendReady = mux, BackendName(TargetGOOS(t), mux), true
	}
}

// backendDownloadExit is `termote backend install`'s exit status when the
// release could not be read or downloaded (server/cli_backend_install.go).
const backendDownloadExit = 5

// RunBackend runs argv with env (nil: the installer's), the install of
// backend mux on t, to its end: after Run, or after a BeginBackend the user
// said yes to. Then t's install is starting (Finish ends it), or failed
// with what the installer wrote.
func (in *Installs) RunBackend(t Target, mux string, argv, env []string) error {
	in.mu.Lock()
	r := in.runs[t.ID]
	if r == nil || r.st.State != InstallStarting && !(r.st.Only && r.st.State == InstallConfirming) {
		in.mu.Unlock()
		return errNoInstall
	}
	name := BackendName(TargetGOOS(t), mux)
	r.st.State, r.st.Mux, r.st.Backend, r.started = InstallBackend, mux, name, in.now()
	r.out = &lineTail{}
	out := r.out
	in.mu.Unlock()
	if env == nil {
		env = in.Environ()
	}
	wait, err := in.Spawn(argv, InstallerEnv(env), nil, out)
	if err != nil {
		out.Write([]byte(err.Error() + "\n"))
	} else {
		err = wait()
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	if err == nil {
		r.st.State, r.st.BackendReady = InstallStarting, true
		return nil
	}
	key := "install.msg.backendStopped"
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == backendDownloadExit {
		key = "install.msg.backendDownload"
	}
	r.st.BackendFailed, r.st.Message = true, NativeText(langOf(in.Lang), key, name)
	return err
}

// FailBackend shows t's failed backend install, once what the offline page
// offers was read again.
func (in *Installs) FailBackend(t Target) {
	in.mu.Lock()
	defer in.mu.Unlock()
	if r := in.runs[t.ID]; r != nil && r.st.State == InstallBackend && r.st.BackendFailed {
		r.st.State = InstallFailed
	}
}

// Finish ends t's install once its first start ended: err is the start's
// failure, warning its caveat.
func (in *Installs) Finish(t Target, warning string, err error) {
	in.mu.Lock()
	defer in.mu.Unlock()
	r := in.runs[t.ID]
	if r == nil || r.st.State != InstallStarting {
		return
	}
	if err != nil {
		r.st.State, r.st.Message = InstallFailed, NativeText(langOf(in.Lang), "install.msg.notStarted", firstLine(err.Error()))
		if r.st.Only {
			r.st.Message = firstLine(err.Error())
		}
		return
	}
	r.st.State, r.st.Warning = InstallDone, warning
}

// Status is t's last install, as the page shows it.
func (in *Installs) Status(t Target) InstallStatus {
	in.mu.Lock()
	defer in.mu.Unlock()
	r := in.runs[t.ID]
	if r == nil || r.st.State == InstallConfirming && !in.active(r) {
		return InstallStatus{Target: t.Label}
	}
	st := r.st
	st.Lines = r.out.lines()
	return st
}

// InstallConfirmText is the question the app asks, in lang, before it
// installs Termote on t, and with it backend mux ("" for one only when none
// is there: DefaultBackend).
func InstallConfirmText(lang string, t Target, mux string) string {
	return installConfirmText(lang, t, runtime.GOOS, hostArch(), mux)
}

func installConfirmText(lang string, t Target, goos, arch, mux string) string {
	script, dir, on := "install.sh", "~/.local/share/termote", goos
	if t.Distro != "" {
		on = "linux"
	} else if goos == "windows" {
		script, dir = "install.ps1", `%LOCALAPPDATA%\termote`
	}
	return NativeText(lang, "install.confirm", t.Label, script, dir) + "\n\n" + withBackendText(lang, on, arch, mux)
}
