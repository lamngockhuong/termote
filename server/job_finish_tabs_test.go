package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestPromptEmpty(t *testing.T) {
	cases := []struct {
		text string
		want bool
	}{
		{"user@host:~/src$ ", true},
		{"old output\nuser@host:~$ \n\n\n", true},
		{"host% ", true},
		{"root@host:/# ", true},
		{"user@host ~/x> ", true},
		{"~/code on main\n❯ ", true},
		{"~/code main ❯ ", true},
		{"$", true},
		{"❯                                        ✔  12:01:02 ", true},
		{"╭─  ~/src  main                                         ─╮\n╰─                                        ─╯", true},
		{"╰─ ", true},
		{"└─", true},
		{"╰─ echo hi                                        ─╯", false},
		{"╰─ echo a ─", false},
		{"╰─ echo a ─                                        ─╯", false},
		{"────────────", false},
		{"output ─", false},
		{"user@host:~$ make test", false},
		{"user@host:~$ echo a >", false},
		{"user@host:~$ echo #", false},
		{"> ", false},
		{"dquote> ", false},
		{"cmdsubst quote> ", false},
		{"➜  repo git:(main) ", false},
		{"λ ~/code ❯ ", false},
		{"user@host:~$ ls   foo", false},
		{"", false},
		{"\n  \n", false},
		{"user@host:~$ \x1b[31mx", false},
	}
	for _, c := range cases {
		if got := promptEmpty(c.text); got != c.want {
			t.Errorf("promptEmpty(%q) = %v, want %v", c.text, got, c.want)
		}
	}
}

func TestValidCloseTabs(t *testing.T) {
	many := make([]string, finishTabsMost+1)
	for i := range many {
		many[i] = "k" + strings.Repeat("x", i)
	}
	for name, c := range map[string]struct {
		keys []string
		want bool
	}{
		"none":      {nil, true},
		"some":      {[]string{"@3", "w9:t2"}, true},
		"most":      {many[:finishTabsMost], true},
		"too many":  {many, false},
		"empty key": {[]string{""}, false},
		"too long":  {[]string{strings.Repeat("k", finishTabKeyMost+1)}, false},
		"control":   {[]string{"k\n2"}, false},
		"hidden":    {[]string{"k‮2"}, false},
		"invalid":   {[]string{"k\xff"}, false},
		"twice":     {[]string{"k2", "k2"}, false},
	} {
		if got := validCloseTabs(c.keys); got != c.want {
			t.Errorf("%s: validCloseTabs(%q) = %v", name, c.keys, got)
		}
	}
}

// addTab adds a tab with one shell pane to the worktree's workspace.
func (ft *finishTest) addTab(id, key, name, pane string) {
	ft.f.mu.Lock()
	defer ft.f.mu.Unlock()
	ft.f.snap.Groups[1].Tabs = append(ft.f.snap.Groups[1].Tabs, Tab{ID: id, Key: key, Name: name, Panes: []Pane{{ID: pane}}})
}

func tabsOf(out map[string]any, field string) []string {
	var keys []string
	list, _ := out[field].([]any)
	for _, t := range list {
		m := t.(map[string]any)
		keys = append(keys, m["id"].(string)+"="+m["key"].(string)+"="+m["name"].(string))
	}
	return keys
}

// A second tab with an idle shell: the first finish names it, the same
// finish with it confirmed closes it, then removes the worktree.
func TestJobFinishTabsConfirm(t *testing.T) {
	for _, herdr := range []bool{false, true} {
		ft := newFinishTest(t, true)
		if herdr {
			ft.agent.m = finishHerdr{ft.ff, ft.wm}
		}
		logs := captureLog(t)
		ft.merged()
		ft.addTab("w9:t2", "k92", "2", "w9:sh")
		both := map[string]any{"close": true, "removeWorktree": true}
		ft.refused("unconfirmed", both, http.StatusConflict, "finish_tabs_open")
		_, out := ft.finish(both)
		if got := tabsOf(out, "tabs"); !slices.Equal(got, []string{"w9:t2=k92=2"}) {
			t.Errorf("herdr %v: tabs %v", herdr, got)
		}

		code, out := ft.finish(map[string]any{"close": true, "removeWorktree": true, "closeTabs": []string{"k92"}})
		if code != http.StatusOK || out["closed"] != true || out["worktreeRemoved"] != true {
			t.Fatalf("herdr %v: finish = %d %v", herdr, code, out)
		}
		if got := tabsOf(out, "tabsClosed"); !slices.Equal(got, []string{"w9:t2=k92=2"}) {
			t.Errorf("herdr %v: tabsClosed %v", herdr, got)
		}
		if !slices.Equal(ft.ff.closed, []string{"w9:t2@k92"}) || !slices.Equal(ft.wm.removed, []string{"w9 no-force"}) {
			t.Errorf("herdr %v: closed %v, removed %v", herdr, ft.ff.closed, ft.wm.removed)
		}
		if _, err := os.Stat(ft.repo.wt); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("herdr %v: worktree still there: %v", herdr, err)
		}
		if j := ft.job(); j.State != "done" || lastEvent(j).Text != "1 other tab closed; tab closed; worktree removed; branch deleted" {
			t.Errorf("herdr %v: job %+v", herdr, j)
		}
		if !strings.Contains(logs.String(), `audit: job_idle_tab_closed job="`+ft.id+`" tab="w9:t2" by="w1:self"`) {
			t.Errorf("herdr %v: no audit in %s", herdr, logs)
		}
	}
}

// A finish without other tabs answers an empty tabsClosed.
func TestJobFinishNoOtherTabs(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.merged()
	code, out := ft.finish(map[string]any{"close": true, "removeWorktree": true, "closeTabs": []string{"k92"}})
	if list, ok := out["tabsClosed"].([]any); code != http.StatusOK || !ok || len(list) != 0 {
		t.Errorf("finish = %d %v", code, out)
	}
}

// Every refusal over the other tabs closes nothing and keeps the worktree.
func TestJobFinishTabsRefused(t *testing.T) {
	confirmed := map[string]any{"close": true, "removeWorktree": true, "closeTabs": []string{"k92"}}
	cases := []struct {
		name   string
		setup  func(ft *finishTest)
		body   map[string]any
		code   string
		reason string
	}{
		{"program", func(ft *finishTest) { ft.ff.busy["w9:sh"] = true }, confirmed, "finish_tab_busy", "running"},
		{"agent", func(ft *finishTest) {
			ft.f.snap.Groups[1].Tabs[1].Panes[0].Agent = &AgentInfo{Name: "codex", Status: "idle"}
		}, confirmed, "finish_tab_busy", "running"},
		{"more processes than panes", func(ft *finishTest) {
			ft.f.snap.Groups[1].Tabs[1].Processes = []ProcessInfo{{Name: "zsh"}, {Name: "vim"}}
		}, confirmed, "finish_tab_busy", "running"},
		{"command typed", func(ft *finishTest) { ft.ff.texts["w9:sh"] = "user@host:~$ rm -rf build" }, confirmed, "finish_tab_busy", "typed"},
		{"prompt not known", func(ft *finishTest) { ft.ff.texts["w9:sh"] = "➜  repo git:(main) " }, confirmed, "finish_tab_busy", "typed"},
		{"screen not read", func(ft *finishTest) { ft.ff.readErr = errors.New("read") }, confirmed, "finish_tab_busy", "typed"},
		{"one tab missing", func(ft *finishTest) {
			ft.f.snap.Groups[1].Tabs = append(ft.f.snap.Groups[1].Tabs, Tab{ID: "w9:t3", Key: "k93", Panes: []Pane{{ID: "w9:sh3"}}})
		}, confirmed, "finish_tabs_changed", ""},
		{"one tab more", func(ft *finishTest) {}, map[string]any{"close": true, "removeWorktree": true,
			"closeTabs": []string{"k92", "k93"}}, "finish_tabs_changed", ""},
		{"tab replaced", func(ft *finishTest) { ft.f.snap.Groups[1].Tabs[1].Key = "k77" }, confirmed, "finish_tabs_changed", ""},
		{"another workspace", func(ft *finishTest) {
			ft.f.snap.Groups = append(ft.f.snap.Groups, Group{ID: "w5", Tabs: []Tab{{ID: "w5:t1", Key: "k5",
				Processes: []ProcessInfo{{Name: "zsh", Cwd: ft.repo.wt}}}}})
		}, confirmed, "finish_worktree_shared", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ft := newFinishTest(t, true)
			ft.merged()
			ft.addTab("w9:t2", "k92", "2", "w9:sh")
			ft.f.mu.Lock()
			c.setup(ft)
			ft.f.mu.Unlock()
			ft.refused(c.name, c.body, http.StatusConflict, c.code)
			_, out := ft.finish(c.body)
			if c.reason != "" {
				tab, _ := out["tab"].(map[string]any)
				if out["reason"] != c.reason || tab["id"] != "w9:t2" || !strings.Contains(out["error"].(string), `tab "2"`) {
					t.Errorf("%s: %v", c.name, out)
				}
			}
			if _, err := os.Stat(ft.repo.wt); err != nil {
				t.Errorf("worktree gone: %v", err)
			}
		})
	}
}

func TestJobFinishCloseTabsInvalid(t *testing.T) {
	ft := newFinishTest(t, true)
	for name, body := range map[string]map[string]any{
		"without remove": {"close": true, "closeTabs": []string{"k92"}},
		"control":        {"close": true, "removeWorktree": true, "closeTabs": []string{"k\x0192"}},
		"twice":          {"close": true, "removeWorktree": true, "closeTabs": []string{"k92", "k92"}},
		"not a list":     {"close": true, "removeWorktree": true, "closeTabs": "k92"},
	} {
		ft.refused(name, body, http.StatusBadRequest, "invalid_request")
	}
	ft.refused("too large", map[string]any{"close": true, "removeWorktree": true,
		"closeTabs": []string{strings.Repeat("k", jobFinishBody)}}, http.StatusRequestEntityTooLarge, "too_large")
}

// Herdr asks to confirm closing the second of two other tabs: the first
// stays closed and is named, the worktree is not removed.
func TestJobFinishTabConfirmRequired(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.merged()
	ft.addTab("w9:t2", "k92", "2", "w9:sh")
	ft.addTab("w9:t3", "k93", "3", "w9:sh3")
	ft.ff.onClose = func() {
		ft.f.mu.Lock()
		ft.ff.closeErr = errTabConfirmRequired
		ft.f.mu.Unlock()
	}
	code, out := ft.finish(map[string]any{"close": true, "removeWorktree": true, "closeTabs": []string{"k93", "k92"}})
	if code != http.StatusConflict || out["code"] != "tab_confirm_required" || out["closed"] != nil {
		t.Fatalf("finish = %d %v", code, out)
	}
	if got := tabsOf(out, "tabsClosed"); !slices.Equal(got, []string{"w9:t2=k92=2"}) {
		t.Errorf("tabsClosed %v", got)
	}
	if len(ft.wm.removed) > 0 {
		t.Errorf("removed %v", ft.wm.removed)
	}
	if j := ft.job(); j.State != "review" || !hasEvent(j, "finish_partial", "1 other tab closed; worktree not removed") {
		t.Errorf("job %+v", j)
	}
}

// Herdr asks to confirm the only other tab: nothing closed, nothing noted.
func TestJobFinishTabConfirmRequiredFirst(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.merged()
	ft.addTab("w9:t2", "k92", "2", "w9:sh")
	ft.ff.closeErr = errTabConfirmRequired
	code, out := ft.finish(map[string]any{"close": true, "removeWorktree": true, "closeTabs": []string{"k92"}})
	if code != http.StatusConflict || out["code"] != "tab_confirm_required" || out["tabsClosed"] != nil || len(ft.wm.removed) > 0 {
		t.Errorf("finish = %d %v, removed %v", code, out, ft.wm.removed)
	}
	if hasEvent(ft.job(), "finish_partial", "1 other tab closed; worktree not removed") {
		t.Error("partial event without a closed tab")
	}
}

// The remove fails after the other tab closed: the answer names it, and the
// same finish again removes the rest.
func TestJobFinishTabsThenRemoveFails(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.merged()
	ft.addTab("w9:t2", "k92", "2", "w9:sh")
	ft.wm.removeErr = errWorktreeInUse
	body := map[string]any{"close": true, "removeWorktree": true, "closeTabs": []string{"k92"}}
	code, out := ft.finish(body)
	if code != http.StatusConflict || out["code"] != "in_use" || out["closed"] != true || !slices.Equal(tabsOf(out, "tabsClosed"), []string{"w9:t2=k92=2"}) {
		t.Fatalf("finish = %d %v", code, out)
	}
	if j := ft.job(); !hasEvent(j, "finish_partial", "1 other tab closed; tab closed; worktree not removed") {
		t.Errorf("job %+v", j)
	}
	ft.wm.removeErr = nil
	if code, out := ft.finish(body); code != http.StatusOK || out["worktreeRemoved"] != true || out["alreadyClosed"] != true {
		t.Errorf("again = %d %v", code, out)
	}
}

// A program started in the other tab after the check under the locks (the
// agent's capture runs after it): the tab is read again right before it
// closes, and nothing closes.
func TestJobFinishTabBusyBeforeClose(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.merged()
	ft.addTab("w9:t2", "k92", "2", "w9:sh")
	ft.ff.onCapture = func() {
		ft.f.mu.Lock()
		ft.ff.busy["w9:sh"] = true
		ft.f.mu.Unlock()
	}
	code, out := ft.finish(map[string]any{"close": true, "removeWorktree": true, "closeTabs": []string{"k92"}})
	if code != http.StatusConflict || out["code"] != "finish_tab_busy" || out["reason"] != "running" || out["tabsClosed"] != nil {
		t.Fatalf("finish = %d %v", code, out)
	}
	if len(ft.ff.closed) > 0 || len(ft.wm.removed) > 0 {
		t.Errorf("closed %v, removed %v", ft.ff.closed, ft.wm.removed)
	}
}

// The second other tab gets a typed command while the first closes: the
// first stays closed and is named, the second and the worktree stay.
func TestJobFinishSecondTabTypedBeforeClose(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.merged()
	ft.addTab("w9:t2", "k92", "2", "w9:sh")
	ft.addTab("w9:t3", "k93", "3", "w9:sh3")
	ft.ff.onClose = func() {
		ft.f.mu.Lock()
		ft.ff.texts["w9:sh3"] = "user@host:~$ git push"
		ft.f.mu.Unlock()
	}
	code, out := ft.finish(map[string]any{"close": true, "removeWorktree": true, "closeTabs": []string{"k92", "k93"}})
	if code != http.StatusConflict || out["code"] != "finish_tab_busy" || out["reason"] != "typed" ||
		!slices.Equal(tabsOf(out, "tabsClosed"), []string{"w9:t2=k92=2"}) {
		t.Fatalf("finish = %d %v", code, out)
	}
	if !slices.Equal(ft.ff.closed, []string{"w9:t2@k92"}) || len(ft.wm.removed) > 0 {
		t.Errorf("closed %v, removed %v", ft.ff.closed, ft.wm.removed)
	}
	if !hasEvent(ft.job(), "finish_partial", "1 other tab closed; worktree not removed") {
		t.Errorf("job %+v", ft.job())
	}
}

// A backend that runs no tasks reads a tab as busy at the close too.
func TestTabWaitsNowUnsupported(t *testing.T) {
	a := &agentAPI{m: &fakeMux{}}
	var tb *tabBusy
	if err := a.tabWaitsNow(context.Background(), finishTab{ID: "t2"}); !errors.As(err, &tb) || tb.reason != "running" {
		t.Errorf("no task backend: %v", err)
	}
}

// A tab opened during the CI read, after the user confirmed the list: the
// check under the locks refuses it.
func TestJobFinishTabOpenedAfterConfirm(t *testing.T) {
	orig := jobFinishRefresh
	t.Cleanup(func() { jobFinishRefresh = orig })
	ft := newFinishTest(t, true)
	ft.push()
	ft.addTab("w9:t2", "k92", "2", "w9:sh")
	ft.agent.ci = &ciPoller{}
	jobFinishRefresh = func(*ciPoller, context.Context, string) (job, error) {
		ft.addTab("w9:t3", "k93", "3", "w9:sh3")
		j, _ := ft.agent.jobs.job(ft.id)
		return j, nil
	}
	code, out := ft.finish(map[string]any{"close": true, "removeWorktree": true, "closeTabs": []string{"k92"}})
	if code != http.StatusConflict || out["code"] != "finish_tabs_changed" || len(ft.ff.closed) > 0 || len(ft.wm.removed) > 0 {
		t.Errorf("finish = %d %v; closed %v, removed %v", code, out, ft.ff.closed, ft.wm.removed)
	}
	if got := tabsOf(out, "tabs"); !slices.Equal(got, []string{"w9:t2=k92=2", "w9:t3=k93=3"}) {
		t.Errorf("tabs %v", got)
	}
}

// The user's confirm of ignored env files in the PWA runs the finish with
// the tabs the CLI confirmed; without them it would be refused.
func TestJobFinishEnvConfirmKeepsTabs(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.push()
	ft.addTab("w9:t2", "k92", "2", "w9:sh")
	writeEnv(t, ft.repo.wt, ".env.local", secretValue)
	ft.refused("tabs first", map[string]any{"close": true, "removeWorktree": true}, http.StatusConflict, "finish_tabs_open")
	ft.refused("then the files", map[string]any{"close": true, "removeWorktree": true, "closeTabs": []string{"k92"}},
		http.StatusConflict, "finish_worktree_env")
	code, out := ft.confirmEnv("full", ".env.local")
	if code != http.StatusOK || out["worktreeRemoved"] != true || !slices.Equal(ft.ff.closed, []string{"w9:t2@k92"}) {
		t.Errorf("confirm = %d %v, closed %v", code, out, ft.ff.closed)
	}
}

func TestFinishErrorTabs(t *testing.T) {
	tab := finishTab{ID: "w9:t2", Key: "k92"}
	if got := (&tabBusy{tab: tab}).Error(); got != `tab "w9:t2" of the worktree's workspace runs a program` {
		t.Error(got)
	}
	if got := (&tabsRefusal{code: errFinishTabsChanged}).Error(); got != errFinishTabsChanged.msg {
		t.Error(got)
	}
	if err := withTabsClosed(nil, errWorktreeDirty); err != errWorktreeDirty {
		t.Errorf("no tabs: %v", err)
	}
	if err := withTabsClosed([]finishTab{tab}, errWorktreeDirty); !errors.Is(err, errWorktreeDirty) || err.Error() != errWorktreeDirty.Error() {
		t.Errorf("wrapped: %v", err)
	}
}

// A backend without tasks reads every other tab as busy.
func TestFinishExtraTabsUnsupported(t *testing.T) {
	a := &agentAPI{m: &fakeMux{}}
	p := snapPane{group: Group{Tabs: []Tab{{ID: "t1"}, {ID: "t2"}}}, tab: Tab{ID: "t1"}}
	var tb *tabBusy
	if _, err := a.finishExtraTabs(context.Background(), p); !errors.As(err, &tb) || tb.reason != "running" {
		t.Errorf("no task backend: %v", err)
	}
}

// More other tabs than one finish closes: the worktree counts as shared.
func TestFinishExtraTabsTooMany(t *testing.T) {
	ft := newFinishTest(t, true)
	g := ft.f.snap.Groups[1]
	for i := range finishTabsMost + 1 {
		id := "w9:x" + strings.Repeat("y", i)
		g.Tabs = append(g.Tabs, Tab{ID: id, Key: id, Panes: []Pane{{ID: id + "p"}}})
	}
	p := snapPane{group: g, tab: g.Tabs[0]}
	if _, err := ft.agent.finishExtraTabs(context.Background(), p); err != errFinishWorktreeShared {
		t.Errorf("too many: %v", err)
	}
	g.Tabs = g.Tabs[:2]
	for i := range finishTabPanesMost + 1 {
		g.Tabs[1].Panes = append(g.Tabs[1].Panes, Pane{ID: "w9:many" + strings.Repeat("y", i)})
	}
	if _, err := ft.agent.finishExtraTabs(context.Background(), snapPane{group: g, tab: g.Tabs[0]}); err != errFinishWorktreeShared {
		t.Errorf("too many panes: %v", err)
	}
	g.Tabs[1].Panes = []Pane{{ID: "gone"}}
	if tabs, err := ft.agent.finishExtraTabs(context.Background(), snapPane{group: g, tab: g.Tabs[0]}); err != nil || len(tabs) != 1 {
		t.Errorf("gone pane: %v %v", tabs, err)
	}
}

// confirmFinish is the user's yes in the PWA to the tabs and files shown.
func (ft *finishTest) confirmFinish(as string, tabs, files []string) (int, map[string]any) {
	ft.t.Helper()
	return ft.do(as, http.MethodPost, "/api/mux/jobs/"+ft.id+"/finish/env",
		map[string]any{"updated": ft.job().Updated.Format("2006-01-02T15:04:05.999999999Z07:00"), "tabs": tabs, "files": files})
}

// The CLI's finish refused over an idle shell tab waits for the user's
// confirm in the PWA, which closes the tab and removes the worktree; the
// agent's own ways cannot confirm it.
func TestJobFinishTabsConfirmInPWA(t *testing.T) {
	ft := newFinishTest(t, true)
	logs := captureLog(t)
	ft.merged()
	ft.addTab("w9:t2", "k92", "2", "w9:sh")
	ft.refused("unconfirmed", map[string]any{"close": true, "removeWorktree": true}, http.StatusConflict, "finish_tabs_open")
	c := ft.envConfirmOf()
	if c == nil || !slices.Equal(tabsOf(c, "tabs"), []string{"w9:t2=k92=2"}) || len(c["files"].([]any)) != 0 || c["at"] == "" {
		t.Fatalf("envConfirm %v", c)
	}
	for _, as := range []string{"socket", "", "view", "bridge"} {
		if code, out := ft.confirmFinish(as, []string{"k92"}, nil); code != http.StatusForbidden {
			t.Errorf("confirm as %q = %d %v", as, code, out)
		}
	}
	for name, tabs := range map[string][]string{"other key": {"k93"}, "one more": {"k92", "k93"}} {
		if code, out := ft.confirmFinish("full", tabs, nil); code != http.StatusConflict || out["code"] != "finish_env_changed" {
			t.Errorf("%s = %d %v", name, code, out)
		}
	}
	if code, out := ft.confirmFinish("full", nil, nil); code != http.StatusBadRequest || out["code"] != "invalid_request" {
		t.Errorf("nothing confirmed = %d %v", code, out)
	}
	if len(ft.ff.closed) > 0 {
		t.Fatalf("closed before the confirm: %v", ft.ff.closed)
	}

	code, out := ft.confirmFinish("full", []string{"k92"}, nil)
	if code != http.StatusOK || out["worktreeRemoved"] != true || !slices.Equal(tabsOf(out, "tabsClosed"), []string{"w9:t2=k92=2"}) {
		t.Fatalf("confirm = %d %v", code, out)
	}
	if !slices.Equal(ft.ff.closed, []string{"w9:t2@k92"}) || ft.job().State != "done" || ft.envConfirmOf() != nil {
		t.Errorf("closed %v, job %+v, ask %v", ft.ff.closed, ft.job(), ft.envConfirmOf())
	}
	if !strings.Contains(logs.String(), `audit: job_tabs_confirmed job="`+ft.id+`" tabs="1" via="session"`) ||
		strings.Contains(logs.String(), "job_env_confirmed") {
		t.Errorf("audit lines in\n%s", logs)
	}
}

// Tabs and ignored env files the remove would lose wait for one confirm
// of both.
func TestJobFinishTabsAndEnvConfirm(t *testing.T) {
	ft := newFinishTest(t, true)
	logs := captureLog(t)
	ft.push()
	ft.addTab("w9:t2", "k92", "2", "w9:sh")
	envName := "." + "env.local"
	writeEnv(t, ft.repo.wt, envName, secretValue)
	ft.refused("unconfirmed", map[string]any{"close": true, "removeWorktree": true}, http.StatusConflict, "finish_tabs_open")
	c := ft.envConfirmOf()
	if c == nil || !slices.Equal(tabsOf(c, "tabs"), []string{"w9:t2=k92=2"}) || len(c["files"].([]any)) != 1 {
		t.Fatalf("envConfirm %v", c)
	}
	if code, out := ft.confirmFinish("full", []string{"k92"}, nil); code != http.StatusConflict || out["code"] != "finish_env_changed" {
		t.Errorf("tabs alone = %d %v", code, out)
	}
	if code, out := ft.confirmFinish("full", nil, []string{envName}); code != http.StatusConflict || out["code"] != "finish_env_changed" {
		t.Errorf("files alone = %d %v", code, out)
	}
	code, out := ft.confirmFinish("full", []string{"k92"}, []string{envName})
	if code != http.StatusOK || out["worktreeRemoved"] != true || !slices.Equal(ft.ff.closed, []string{"w9:t2@k92"}) {
		t.Fatalf("confirm = %d %v, closed %v", code, out, ft.ff.closed)
	}
	for _, line := range []string{`audit: job_env_confirmed job="` + ft.id + `" files="1"`, `audit: job_tabs_confirmed job="` + ft.id + `" tabs="1"`} {
		if !strings.Contains(logs.String(), line) {
			t.Errorf("no %s in\n%s", line, logs)
		}
	}
	if strings.Contains(logs.String(), "s3cr3t") {
		t.Errorf("a file's contents in the log:\n%s", logs)
	}
}

// A tab opened after the ask is not closed with the confirm: the finish
// is refused, and the ask names the tabs found now.
func TestJobFinishTabsConfirmTabOpenedAfterAsk(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.merged()
	ft.addTab("w9:t2", "k92", "2", "w9:sh")
	ft.finish(map[string]any{"close": true, "removeWorktree": true})
	ft.addTab("w9:t3", "k93", "3", "w9:sh3")
	code, out := ft.confirmFinish("full", []string{"k92"}, nil)
	if code != http.StatusConflict || out["code"] != "finish_tabs_changed" || len(ft.ff.closed) > 0 || len(ft.wm.removed) > 0 {
		t.Fatalf("confirm = %d %v; closed %v", code, out, ft.ff.closed)
	}
	if c := ft.envConfirmOf(); c == nil || !slices.Equal(tabsOf(c, "tabs"), []string{"w9:t2=k92=2", "w9:t3=k93=3"}) {
		t.Fatalf("envConfirm %v", c)
	}
	if code, out := ft.confirmFinish("full", []string{"k93", "k92"}, nil); code != http.StatusOK || len(ft.ff.closed) != 2 {
		t.Errorf("confirm both = %d %v; closed %v", code, out, ft.ff.closed)
	}
}

// Tabs with more env files than can be named: nothing to confirm in the
// PWA, and an earlier ask goes.
func TestJobFinishTabsEnvTooMany(t *testing.T) {
	ft := newFinishTest(t, true)
	ft.push()
	ft.addTab("w9:t2", "k92", "2", "w9:sh")
	ft.finish(map[string]any{"close": true, "removeWorktree": true})
	if ft.envConfirmOf() == nil {
		t.Fatal("no ask")
	}
	for i := range maxEnvNames + 1 {
		writeEnv(t, ft.repo.wt, "many/"+strings.Repeat("d", i%7+1)+"/"+string(rune('a'+i%26))+"/."+"env."+string(rune('a'+i/26)), "x")
	}
	ft.refused("too many", map[string]any{"close": true, "removeWorktree": true}, http.StatusConflict, "finish_tabs_open")
	if c := ft.envConfirmOf(); c != nil {
		t.Errorf("an ask over too many files: %v", c)
	}
}
