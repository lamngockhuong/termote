package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Real processes: the app running, then launched again. The second launch
// ends with code 0 once the running one showed its window, which it does
// once per launch.
func TestPrimaryProcesses(t *testing.T) {
	dir := t.TempDir()
	env := append(os.Environ(), "CORE_FAKE_APP_DIR="+dir)
	running := exec.Command(os.Args[0])
	running.Env = append(env, fakeLinkEnv+"=primary-hold")
	if err := running.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = running.Process.Kill(); _ = running.Wait() })
	// Up once its channel answers.
	deadline := time.Now().Add(20 * time.Second)
	for sendShow(dir) != nil {
		if time.Now().After(deadline) {
			t.Fatal("the running copy never listened")
		}
		time.Sleep(50 * time.Millisecond)
	}
	time.Sleep(instanceShowGap)
	shownCount := func() int {
		b, _ := os.ReadFile(filepath.Join(dir, "shown"))
		return len(b)
	}
	before := shownCount()
	launch := exec.Command(os.Args[0])
	launch.Env = append(env, fakeLinkEnv+"=primary-launch")
	if out, err := launch.CombinedOutput(); err != nil {
		t.Fatalf("second launch: %v %s", err, out)
	}
	deadline = time.Now().Add(5 * time.Second)
	for shownCount() != before+1 {
		if time.Now().After(deadline) {
			t.Fatalf("shown %d times after the launch, want %d", shownCount(), before+1)
		}
		time.Sleep(20 * time.Millisecond)
	}
	// Once the running copy ends (killed: the OS lets its lock go), a
	// launch runs itself.
	_ = running.Process.Kill()
	_ = running.Wait()
	launch = exec.Command(os.Args[0])
	launch.Env = append(env, fakeLinkEnv+"=primary-launch")
	err := launch.Run()
	if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 3+int(ClaimPrimary) {
		t.Fatalf("launch after the end: %v", err)
	}
}
