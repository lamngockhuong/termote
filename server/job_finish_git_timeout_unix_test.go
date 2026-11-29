//go:build !windows

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// slowGit is a git that runs the real one, except that a command whose
// arguments hold the word in $FINISH_GIT_SLOW first sleeps for delay. Its
// read limit is timeout, its write and long-read limit long.
func slowGit(t *testing.T, delay, timeout, long time.Duration) *gitRunner {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not installed")
	}
	script := filepath.Join(t.TempDir(), "git")
	body := "#!/bin/sh\nfor a in \"$@\"; do\n" +
		"  [ -n \"$FINISH_GIT_SLOW\" ] && [ \"$a\" = \"$FINISH_GIT_SLOW\" ] && sleep " +
		strconv.FormatFloat(delay.Seconds(), 'f', 3, 64) + "\n" +
		"done\nexec " + real + " \"$@\"\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	g := newGitRunner()
	g.bin, g.timeout, g.writeTimeout = script, timeout, long
	return g
}

// A heavy read under withLongTreeReads may take the long limit; without it,
// or a light read under it, the usual one.
func TestLongTreeReads(t *testing.T) {
	r := newFinishRepo(t)
	t.Setenv("FINISH_GIT_SLOW", "--ignored")
	git := slowGit(t, 500*time.Millisecond, 200*time.Millisecond, 10*time.Second)
	heavy := gitCall{root: r.wt, heavy: true, noFilters: true}
	ls := []string{"ls-files", "-z", "--others", "--ignored", "--exclude-standard"}
	if _, _, err := git.output(withLongTreeReads(context.Background()), heavy, ls...); err != nil {
		t.Errorf("long heavy read: %v", err)
	}
	if _, _, err := git.output(context.Background(), heavy, ls...); !errors.Is(err, errGitTimeout) {
		t.Errorf("heavy read: %v", err)
	}
	light := gitCall{root: r.main}
	if _, _, err := git.output(withLongTreeReads(context.Background()), light, "rev-parse", "--ignored"); !errors.Is(err, errGitTimeout) {
		t.Errorf("long light read: %v", err)
	}
	if longTreeReads(context.Background()) || !longTreeReads(withLongTreeReads(context.Background())) {
		t.Error("longTreeReads")
	}
}

// The scan for ignored .env files takes the long limit: one past the
// usual 10 s (here 200 ms) still finishes.
func TestJobFinishSlowScan(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.merged()
	t.Setenv("FINISH_GIT_SLOW", "--ignored")
	ft.agent.files.git = slowGit(t, 500*time.Millisecond, 200*time.Millisecond, 10*time.Second)
	code, out := ft.finish(map[string]any{"close": true, "removeWorktree": true})
	if code != http.StatusOK || out["worktreeRemoved"] != true {
		t.Fatalf("finish = %d %v", code, out)
	}
}

// git past even the long limit before anything closed: finish_git_timeout,
// nothing closed or removed, the job as it was; a finish again goes through.
func TestJobFinishGitTimeoutBeforeClose(t *testing.T) {
	for _, word := range []string{"--ignored", "status"} {
		t.Run(word, func(t *testing.T) {
			ft := newFinishTest(t, true)
			logs := captureLog(t)
			ft.merged()
			t.Setenv("FINISH_GIT_SLOW", word)
			fast := ft.agent.files.git
			ft.agent.files.git = slowGit(t, 2*time.Second, 100*time.Millisecond, 300*time.Millisecond)
			ft.refused("timeout", map[string]any{"close": true, "removeWorktree": true}, http.StatusServiceUnavailable, "finish_git_timeout")
			_, out := ft.finish(map[string]any{"close": true, "removeWorktree": true})
			if msg, _ := out["error"].(string); !strings.Contains(msg, "nothing was closed or removed") || out["closed"] != nil {
				t.Errorf("answer %v", out)
			}
			if !strings.Contains(logs.String(), "job finish: ") || !strings.Contains(logs.String(), "git timed out") {
				t.Errorf("not logged: %s", logs)
			}
			ft.agent.files.git = fast
			if code, out := ft.finish(map[string]any{"close": true, "removeWorktree": true}); code != http.StatusOK || out["worktreeRemoved"] != true {
				t.Errorf("again = %d %v", code, out)
			}
		})
	}
}

// git past its limit once the job's tab closed: the answer says the tab
// is closed and the worktree not removed, never that nothing closed.
func TestJobFinishGitTimeoutAfterClose(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.merged()
	// The agent's tab is outside the worktree now: it closes on its own,
	// then git alone removes the worktree no group shows.
	ft.f.mu.Lock()
	ft.f.snap.Groups = ft.f.snap.Groups[:1]
	ft.f.snap.Groups[0].Tabs = append(ft.f.snap.Groups[0].Tabs, Tab{ID: "w1:t1", Key: "k1", Panes: []Pane{{ID: "w9:pa",
		Agent: &AgentInfo{Name: "claude", Status: "idle"}, Process: &ProcessInfo{Name: "claude", Cwd: ft.repo.main}}}})
	ft.f.mu.Unlock()
	t.Setenv("FINISH_GIT_SLOW", "")
	ft.agent.files.git = slowGit(t, 2*time.Second, 100*time.Millisecond, 300*time.Millisecond)
	ft.ff.onClose = func() { os.Setenv("FINISH_GIT_SLOW", "list") }
	code, out := ft.finish(map[string]any{"close": true, "removeWorktree": true})
	if code != http.StatusServiceUnavailable || out["code"] != "finish_git_timeout" || out["closed"] != true {
		t.Fatalf("finish = %d %v", code, out)
	}
	if msg, _ := out["error"].(string); strings.Contains(msg, "nothing") || !strings.Contains(msg, "not removed") {
		t.Errorf("message %q", msg)
	}
	if !slices.Equal(ft.ff.closed, []string{"w1:t1@k1"}) {
		t.Errorf("closed %v", ft.ff.closed)
	}
	if _, err := os.Stat(ft.repo.wt); err != nil {
		t.Errorf("worktree gone: %v", err)
	}
	if !hasEvent(ft.job(), "finish_partial", "tab closed; worktree not removed") {
		t.Errorf("no partial event: %+v", ft.job().Events)
	}
}

// Another git failure is still finish_failed.
func TestJobFinishGitFailsNotTimeout(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.merged()
	t.Setenv("FINISH_GIT_FAIL", "--ignored")
	ft.agent.files.git = failingGit(t)
	ft.refused("git fails", map[string]any{"close": true, "removeWorktree": true}, http.StatusInternalServerError, "finish_failed")
}

// finishError: a git timeout before anything closed says nothing closed;
// one after a tab closed, or other tabs, says the worktree stays.
func TestFinishErrorGitTimeout(t *testing.T) {
	wrapped := fmt.Errorf("ls-files in /x: %w", errGitTimeout)
	for _, c := range []struct {
		err    error
		closed bool
		want   string
	}{
		{wrapped, false, "nothing was closed or removed"},
		{wrapped, true, "which was not removed"},
		{withTabsClosed([]finishTab{{ID: "w9:t2", Key: "k2"}}, errGitTimeout), false, "which was not removed"},
	} {
		rec := httptest.NewRecorder()
		finishError(rec, c.err, c.closed)
		body := rec.Body.String()
		if rec.Code != http.StatusServiceUnavailable || !strings.Contains(body, `"code":"finish_git_timeout"`) || !strings.Contains(body, c.want) {
			t.Errorf("%v closed=%v = %d %s", c.err, c.closed, rec.Code, body)
		}
	}
}
