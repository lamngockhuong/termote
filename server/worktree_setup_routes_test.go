package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// setupHarness serves the worktree and worktree setup routes over a
// worktreeFake whose repository is a real git repo (repo, group wR) with a
// linked worktree at wt (branch feat/x, group w13) and one the create
// "makes" at made (branch feat/new).
type setupHarness struct {
	t     *testing.T
	mux   *http.ServeMux
	f     *worktreeFake
	setup *worktreeSetup
	api   *worktreeSetupAPI
	repo  string
	wt    string
	made  string
}

func newSetupHarness(t *testing.T) *setupHarness {
	t.Helper()
	repo := worktreeRepo(t)
	wt, _ := filepath.EvalSymlinks(t.TempDir())
	made, _ := filepath.EvalSymlinks(t.TempDir())
	f := newWorktreeFake(repo)
	f.list.Worktrees = []Worktree{
		{Path: repo, Branch: "main", GroupID: "wR"},
		{Path: wt, Branch: "feat/x", Linked: true, Openable: true, GroupID: "w13"},
		{Path: made, Branch: "feat/new", Linked: true, Openable: true, GroupID: "wNEW"},
	}
	dir := t.TempDir()
	store, err := newWorktreeSetupStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	runs, err := newWorktreeSetupRuns(filepath.Join(dir, "logs"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(runs.stopAll)
	setup := &worktreeSetup{store: store, runs: runs}
	mux := http.NewServeMux()
	slot := newWorktreeSlot()
	git := newGitRunner()
	registerWorktreeRoutes(mux, f, f, newRootResolver(git), hostAllowlist{}, slot, setup)
	api := &worktreeSetupAPI{m: f, wm: f, git: git, allowed: hostAllowlist{}, slot: slot, setup: setup, proposals: newWorktreeSetupProposals()}
	registerWorktreeSetupRoutes(mux, api)
	return &setupHarness{t: t, mux: mux, f: f, setup: setup, api: api, repo: repo, wt: wt, made: made}
}

// do sends a request as: "full" (a browser signed in with the password),
// "device" (a full paired device), "view", "socket" (the CLI), "bridge"
// (another Termote naming no origin), "bridge-<role>:<origin>" (another
// Termote's request of that role and origin), "basic", "none" (no sign-in)
// or "cross" (full, from another site).
func (h *setupHarness) do(as, method, path string, body any) (int, map[string]any, *httptest.ResponseRecorder) {
	h.t.Helper()
	var rd *bytes.Reader
	switch b := body.(type) {
	case nil:
		rd = bytes.NewReader(nil)
	case string:
		rd = bytes.NewReader([]byte(b))
	default:
		data, _ := json.Marshal(b)
		rd = bytes.NewReader(data)
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set("Content-Type", "application/json")
	switch as {
	case "full", "cross":
		req = req.WithContext(withAuth(req.Context(), authInfo{Kind: authSession, Role: roleFull, SessionID: "s"}))
		if as == "cross" {
			req.Header.Set("Sec-Fetch-Site", "cross-site")
		}
	case "device":
		req = req.WithContext(withAuth(req.Context(), authInfo{Kind: authDevice, Role: roleFull, DeviceID: "d"}))
	case "view":
		req = req.WithContext(withAuth(req.Context(), authInfo{Kind: authDevice, Role: roleView, DeviceID: "v"}))
	case "socket":
		req = onLocalSocket(req)
	case "bridge":
		req = onBridge(req)
		req = req.WithContext(withAuth(req.Context(), authInfo{Kind: authMachine, Role: roleFull}))
	case "basic":
		req = req.WithContext(withAuth(req.Context(), authInfo{Kind: authBasic, Role: roleFull}))
	default:
		if rest, ok := strings.CutPrefix(as, "bridge-"); ok {
			r, origin, _ := strings.Cut(rest, ":")
			req = onBridge(req)
			req = req.WithContext(withAuth(req.Context(), authInfo{Kind: authMachine, Role: role(r), OriginAuth: origin}))
		}
	}
	rec := httptest.NewRecorder()
	h.mux.ServeHTTP(rec, req)
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	if out == nil {
		out = map[string]any{}
	}
	return rec.Code, out, rec
}

func (h *setupHarness) put(cfg worktreeSetupConfig, updated string) map[string]any {
	h.t.Helper()
	code, out, _ := h.do("full", http.MethodPut, "/api/mux/worktree-setup", map[string]any{"groupId": "wR", "entry": cfg, "updated": updated})
	if code != http.StatusOK {
		h.t.Fatalf("put = %d %v", code, out)
	}
	return out["entry"].(map[string]any)
}

// waitRun waits for run id to end.
func (h *setupHarness) waitRun(id string) setupRunMeta {
	h.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		if m, ok := h.setup.runs.get(id); ok && m.State != setupRunning {
			return m
		}
		if time.Now().After(deadline) {
			h.t.Fatalf("run %s did not end", id)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestWorktreeSetupConfigRoutes(t *testing.T) {
	h := newSetupHarness(t)
	code, out, rec := h.do("full", http.MethodGet, "/api/mux/worktree-setup?groupId=wR", nil)
	if code != 200 || out["repoName"] != "repo" || out["entry"] != nil || out["canGrant"] != true || out["serverPath"] == nil {
		t.Fatalf("get = %d %v", code, out)
	}
	if !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") || strings.Contains(rec.Body.String(), h.repo) {
		t.Errorf("get headers %v body %s", rec.Header(), rec.Body)
	}
	// A linked worktree's group keys the same repository.
	logs := captureLogs(t)
	entry := h.put(worktreeSetupConfig{Copy: []string{".env.local"}, Setup: []string{"pnpm install --frozen-lockfile"}}, "")
	if entry["setupTimeout"] != float64(10) || entry["teardownTimeout"] != float64(5) {
		t.Errorf("saved = %v", entry)
	}
	audit := logs.String()
	if !strings.Contains(audit, "audit: worktree_setup_changed") || !strings.Contains(audit, `fields="copy,setup"`) ||
		strings.Contains(audit, "pnpm") || strings.Contains(audit, ".env.local") {
		t.Errorf("audit = %q", audit)
	}
	_, out, _ = h.do("socket", http.MethodGet, "/api/mux/worktree-setup?groupId=w13", nil)
	got, _ := out["entry"].(map[string]any)
	if got == nil || got["updated"] != entry["updated"] {
		t.Fatalf("the linked worktree's group reads %v", out)
	}
	// A stale device gets the entry as it is now.
	code, out, _ = h.do("full", http.MethodPut, "/api/mux/worktree-setup", map[string]any{"groupId": "wR", "entry": worktreeSetupConfig{Setup: []string{"make"}}, "updated": ""})
	if code != http.StatusConflict || out["code"] != "worktree_setup_conflict" || out["current"] == nil {
		t.Fatalf("stale put = %d %v", code, out)
	}
	code, out, _ = h.do("full", http.MethodPut, "/api/mux/worktree-setup", map[string]any{"groupId": "wR", "entry": worktreeSetupConfig{Copy: []string{"../x"}, Setup: []string{"a\nb"}}, "updated": entry["updated"]})
	if code != http.StatusBadRequest || out["code"] != "invalid_worktree_setup" || len(out["problems"].([]any)) != 2 {
		t.Fatalf("invalid put = %d %v", code, out)
	}
	code, out, _ = h.do("full", http.MethodPut, "/api/mux/worktree-setup", map[string]any{"groupId": "wR", "entry": worktreeSetupConfig{}, "updated": "yesterday"})
	if code != http.StatusBadRequest {
		t.Errorf("bad updated = %d %v", code, out)
	}
	code, _, _ = h.do("full", http.MethodPut, "/api/mux/worktree-setup", `{"groupId":"wR","entry":{"setup":["`+strings.Repeat("a", 65<<10)+`"]}}`)
	if code != http.StatusRequestEntityTooLarge {
		t.Errorf("65 KiB body = %d", code)
	}
	code, out, _ = h.do("full", http.MethodPut, "/api/mux/worktree-setup", map[string]any{"groupId": "bad id", "entry": worktreeSetupConfig{}})
	if code != http.StatusBadRequest || out["code"] != "invalid_group_id" {
		t.Errorf("bad group = %d %v", code, out)
	}
	code, out, _ = h.do("full", http.MethodDelete, "/api/mux/worktree-setup", map[string]any{"groupId": "wR", "updated": entry["updated"]})
	if code != 200 || out["entry"] != nil {
		t.Fatalf("delete = %d %v", code, out)
	}
	if e, _ := h.setup.store.get(setupRunKey(h.repo)); e != nil {
		t.Errorf("deleted entry = %+v", e)
	}
	code, _, rec = h.do("full", http.MethodPost, "/api/mux/worktree-setup", "{}")
	if code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET, PUT, DELETE" {
		t.Errorf("POST = %d", code)
	}
}

func TestWorktreeSetupRoutesGuards(t *testing.T) {
	h := newSetupHarness(t)
	put := map[string]any{"groupId": "wR", "entry": worktreeSetupConfig{Setup: []string{"make"}}}
	for _, c := range []struct {
		as     string
		status int
		code   string
	}{
		{"full", 200, ""},
		{"view", 403, "view_only"},
		{"socket", 403, "worktree_setup_pwa_only"},
		{"bridge", 403, "worktree_setup_pwa_only"},
		// Another Termote's browser signed in there changes it as one here
		// does; its CLI, Basic auth or no sign-in there never does.
		{"bridge-full:password", 200, ""},
		{"bridge-full:device", 200, ""},
		{"bridge-view:password", 403, "view_only"},
		{"bridge-full:none", 403, "worktree_setup_pwa_only"},
		{"bridge-full:basic", 403, "worktree_setup_pwa_only"},
		{"bridge-full:socket", 403, "worktree_setup_pwa_only"},
		{"basic", 403, "worktree_setup_pwa_only"},
		{"none", 403, "worktree_setup_pwa_only"},
	} {
		code, out, _ := h.do(c.as, http.MethodPut, "/api/mux/worktree-setup", put)
		if code != c.status || c.code != "" && out["code"] != c.code {
			t.Errorf("PUT as %s = %d %v", c.as, code, out)
		}
		if code == 200 {
			h.do("full", http.MethodDelete, "/api/mux/worktree-setup", map[string]any{"groupId": "wR", "updated": out["entry"].(map[string]any)["updated"]})
		}
	}
	if code, _, _ := h.do("device", http.MethodPut, "/api/mux/worktree-setup", put); code != 200 {
		t.Errorf("a full paired device = %d", code)
	}
	for _, path := range []string{"/api/mux/worktree-setup?groupId=wR", "/api/mux/worktree-setup/suggest?groupId=wR",
		"/api/mux/worktree-setup/runs/0123456789abcdef", "/api/mux/worktree-setup/runs/0123456789abcdef/log", worktreeSetupProposalRoute} {
		if code, out, _ := h.do("view", http.MethodGet, path, nil); code != 403 || out["code"] != "view_only" {
			t.Errorf("view GET %s = %d %v", path, code, out)
		}
		if code, _, _ := h.do("cross", http.MethodGet, path, nil); code != 403 {
			t.Errorf("cross-site GET %s = %d", path, code)
		}
	}
	for _, as := range []string{"socket", "view", "bridge", "basic", "bridge-full:none", "bridge-full:socket", "bridge-view:device"} {
		code, out, _ := h.do(as, http.MethodPost, "/api/mux/worktree-setup/rerun", map[string]any{"groupId": "wR", "path": h.wt, "branch": "feat/x"})
		if code != 403 {
			t.Errorf("rerun as %s = %d %v", as, code, out)
		}
	}
	// A backend without worktrees, or without the store.
	h.f.caps = false
	if code, out, _ := h.do("full", http.MethodGet, "/api/mux/worktree-setup?groupId=wR", nil); code != 503 || out["code"] != "worktree_setup_unavailable" {
		t.Errorf("no worktrees = %d %v", code, out)
	}
}

func TestWorktreeSetupSuggest(t *testing.T) {
	h := newSetupHarness(t)
	os.WriteFile(filepath.Join(h.repo, ".gitignore"), []byte(".env*\nnode_modules/\nlogs/\n"), 0o644)
	os.WriteFile(filepath.Join(h.repo, ".env.local"), []byte("TOKEN=x"), 0o600)
	os.WriteFile(filepath.Join(h.repo, ".env.test"), []byte("TOKEN=y"), 0o600)
	os.MkdirAll(filepath.Join(h.repo, "node_modules", "a"), 0o755)
	os.WriteFile(filepath.Join(h.repo, "node_modules", "a", "x.js"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(h.repo, "tracked-not-ignored.txt"), []byte("x"), 0o644)
	code, out, _ := h.do("full", http.MethodGet, "/api/mux/worktree-setup/suggest?groupId=wR", nil)
	files, _ := out["files"].([]any)
	if code != 200 || len(files) != 2 || files[0] != ".env.local" || files[1] != ".env.test" {
		t.Fatalf("suggest = %d %v", code, out)
	}
	if strings.Contains(strings.Join(func() []string {
		var s []string
		for _, f := range files {
			s = append(s, f.(string))
		}
		return s
	}(), ","), "TOKEN") {
		t.Error("content leaked")
	}
	_, out, _ = h.do("full", http.MethodGet, "/api/mux/worktree-setup/suggest?groupId=wR&q=TEST", nil)
	if files, _ := out["files"].([]any); len(files) != 1 || files[0] != ".env.test" {
		t.Errorf("filtered = %v", out)
	}
}

func TestWorktreeSetupCreateRerunRemove(t *testing.T) {
	h := newSetupHarness(t)
	os.WriteFile(filepath.Join(h.repo, ".env.local"), []byte("A=1\n"), 0o600)
	os.WriteFile(filepath.Join(h.repo, "keep.txt"), []byte("k"), 0o600)
	marker := filepath.Join(t.TempDir(), "teardown-ran")
	slow := filepath.Join(t.TempDir(), "slow")
	h.put(worktreeSetupConfig{Copy: []string{".env.local", "keep.txt"},
		Setup:    []string{shellLines("mkdir -p node_modules && touch node_modules/.marker", "New-Item -ItemType Directory -Force node_modules | Out-Null; New-Item node_modules/.marker | Out-Null"), shellLines("test ! -e "+slow+" || sleep 30", "if (Test-Path '"+slow+"') { Start-Sleep 30 }")},
		Teardown: []string{shellLines("echo \"$WORKTREE_BRANCH\" > "+marker, "Set-Content '"+marker+"' $env:WORKTREE_BRANCH")}}, "")

	// Create: the copy is there when the create answers; the commands run
	// after, out of the slot.
	code, out, _ := h.do("full", http.MethodPost, "/api/mux/worktrees", map[string]any{"groupId": "wR", "branch": "feat/new"})
	setup, _ := out["setup"].(map[string]any)
	if code != 200 || setup == nil || setup["hasCommands"] != true || setup["state"] != setupRunning {
		t.Fatalf("create = %d %v", code, out)
	}
	if b, err := os.ReadFile(filepath.Join(h.made, ".env.local")); err != nil || string(b) != "A=1\n" {
		t.Fatalf("copied file = %q %v", b, err)
	}
	m := h.waitRun(setup["runId"].(string))
	if m.State != setupOK {
		t.Fatalf("setup run = %+v", m)
	}
	if _, err := os.Stat(filepath.Join(h.made, "node_modules", ".marker")); err != nil {
		t.Error("the setup command did not run in the worktree")
	}
	// The list shows the run's state, never its output; a view-only client
	// gets neither it nor any worktree's path.
	_, out, rec := h.do("full", http.MethodGet, "/api/mux/worktrees?groupId=wR", nil)
	if !strings.Contains(rec.Body.String(), `"setup":{"runId":"`+m.RunID+`","state":"ok"`) || !strings.Contains(rec.Body.String(), `"path":`) {
		t.Errorf("list = %s", rec.Body)
	}
	code, _, rec = h.do("view", http.MethodGet, "/api/mux/worktrees?groupId=wR", nil)
	if body := rec.Body.String(); code != 200 || strings.Contains(body, `"setup"`) || strings.Contains(body, `"path"`) ||
		strings.Contains(body, h.made) || strings.Contains(body, h.repo) || !strings.Contains(body, `"branch":"feat/new"`) {
		t.Errorf("view-only list = %d %s", code, body)
	}
	// The run's meta and log for a full client.
	if code, out, _ := h.do("socket", http.MethodGet, "/api/mux/worktree-setup/runs/"+m.RunID, nil); code != 200 || out["state"] != "ok" {
		t.Errorf("meta = %d %v", code, out)
	}
	code, _, rec = h.do("full", http.MethodGet, "/api/mux/worktree-setup/runs/"+m.RunID+"/log", nil)
	if code != 200 || rec.Header().Get("Content-Type") != "text/plain; charset=utf-8" || rec.Header().Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(rec.Body.String(), "copy .env.local: copied") || strings.Contains(rec.Body.String(), "A=1") {
		t.Errorf("log = %d %v %s", code, rec.Header(), rec.Body)
	}
	if code, _, _ := h.do("full", http.MethodGet, "/api/mux/worktree-setup/runs/zz/log", nil); code != 404 {
		t.Errorf("bad run id = %d", code)
	}

	// Rerun: the lost file comes back, the others stay as they are.
	os.Remove(filepath.Join(h.made, ".env.local"))
	keepInfo, _ := os.Stat(filepath.Join(h.made, "keep.txt"))
	os.WriteFile(slow, nil, 0o600)
	code, out, _ = h.do("full", http.MethodPost, "/api/mux/worktree-setup/rerun", map[string]any{"groupId": "wR", "path": h.made, "branch": "feat/new"})
	setup, _ = out["setup"].(map[string]any)
	if code != 200 || setup == nil {
		t.Fatalf("rerun = %d %v", code, out)
	}
	if _, err := os.Stat(filepath.Join(h.made, ".env.local")); err != nil {
		t.Error("the lost file was not copied again")
	}
	if after, _ := os.Stat(filepath.Join(h.made, "keep.txt")); !after.ModTime().Equal(keepInfo.ModTime()) {
		t.Error("a file there was written again")
	}
	if code, out, _ := h.do("full", http.MethodPost, "/api/mux/worktree-setup/rerun", map[string]any{"groupId": "wR", "path": h.made, "branch": "feat/new"}); code != 409 || out["code"] != "setup_running" {
		t.Errorf("rerun while running = %d %v", code, out)
	}
	for _, c := range []struct {
		path, branch string
		status       int
	}{{"/elsewhere", "feat/new", 404}, {h.made, "feat/other", 409}, {h.repo, "main", 404}} {
		if code, out, _ := h.do("full", http.MethodPost, "/api/mux/worktree-setup/rerun", map[string]any{"groupId": "wR", "path": c.path, "branch": c.branch}); code != c.status {
			t.Errorf("rerun %s %s = %d %v", c.path, c.branch, code, out)
		}
	}

	// Remove: the setup still running stops, the teardown runs first.
	code, out, _ = h.do("full", http.MethodDelete, "/api/mux/worktrees/wNEW", map[string]any{"force": false, "path": h.made, "branch": "feat/new"})
	td, _ := out["teardown"].(map[string]any)
	if code != 200 || td == nil || td["state"] != "ok" {
		t.Fatalf("remove = %d %v", code, out)
	}
	if b, _ := os.ReadFile(marker); !strings.Contains(string(b), "feat/new") {
		t.Errorf("teardown marker = %q", b)
	}
	if rm := h.waitRun(setup["runId"].(string)); rm.State != setupStopped {
		t.Errorf("the running setup = %+v, want stopped", rm)
	}
	calls := h.f.recorded()
	if calls[len(calls)-1] != "remove wNEW" {
		t.Errorf("calls %q", calls)
	}

	// A failing teardown never keeps the worktree.
	h.put(worktreeSetupConfig{Teardown: []string{"exit 7"}}, h.entryUpdated())
	code, out, _ = h.do("full", http.MethodDelete, "/api/mux/worktrees/w13", map[string]any{"force": true, "path": h.wt, "branch": "feat/x"})
	td, _ = out["teardown"].(map[string]any)
	if code != 200 || td == nil || td["state"] != "failed" || td["exit"] != float64(7) {
		t.Fatalf("remove with a failing teardown = %d %v", code, out)
	}
	// A remove the client confirmed of another checkout runs nothing.
	code, out, _ = h.do("full", http.MethodDelete, "/api/mux/worktrees/w13", map[string]any{"force": false, "path": "/other", "branch": "feat/x"})
	if code != 409 || out["code"] != "changed" {
		t.Errorf("remove of a changed worktree = %d %v", code, out)
	}
}

func (h *setupHarness) entryUpdated() string {
	h.t.Helper()
	_, out, _ := h.do("full", http.MethodGet, "/api/mux/worktree-setup?groupId=wR", nil)
	e, _ := out["entry"].(map[string]any)
	if e == nil {
		return ""
	}
	return e["updated"].(string)
}

// A create without a setup answers as before; a rerun without one says so.
func TestWorktreeSetupNoneConfigured(t *testing.T) {
	h := newSetupHarness(t)
	code, out, _ := h.do("full", http.MethodPost, "/api/mux/worktrees", map[string]any{"groupId": "wR", "branch": "feat/new"})
	if code != 200 || out["setup"] != nil {
		t.Fatalf("create = %d %v", code, out)
	}
	if code, out, _ := h.do("full", http.MethodPost, "/api/mux/worktree-setup/rerun", map[string]any{"groupId": "wR", "path": h.made, "branch": "feat/new"}); code != 409 || out["code"] != "worktree_setup_none" {
		t.Errorf("rerun without a setup = %d %v", code, out)
	}
	code, out, _ = h.do("full", http.MethodDelete, "/api/mux/worktrees/wNEW", map[string]any{"force": false, "path": h.made, "branch": "feat/new"})
	if code != 200 || out["teardown"] != nil {
		t.Errorf("remove = %d %v", code, out)
	}
}

func TestWorktreeSetupProposalRoutes(t *testing.T) {
	h := newSetupHarness(t)
	notified := 0
	h.api.proposals.setNotify(func() { notified++ })
	logs := captureLogs(t)
	prop := map[string]any{"groupId": "wR", "entry": worktreeSetupConfig{Copy: []string{".env.local"}, Setup: []string{"pnpm install"}}}
	// The setup itself stays a full client's, the bridge's too; only a
	// browser signed in there may change it (canGrant).
	if code, out, _ := h.do("bridge", http.MethodGet, "/api/mux/worktree-setup?groupId=wR", nil); code != 200 || out["canGrant"] != false {
		t.Errorf("setup over the bridge = %d %v", code, out)
	}
	if code, out, _ := h.do("bridge-full:device", http.MethodGet, "/api/mux/worktree-setup?groupId=wR", nil); code != 200 || out["canGrant"] != true {
		t.Errorf("setup over the bridge from a device = %d %v", code, out)
	}
	// Only this machine's own CLI proposes, never another Termote's.
	for _, as := range []string{"full", "device", "view", "none", "bridge", "bridge-full:socket", "bridge-full:password", "bridge-view:device"} {
		if code, out, _ := h.do(as, http.MethodPost, worktreeSetupProposalRoute, prop); code != 403 || out["code"] != "cli_only" {
			t.Errorf("propose as %s = %d %v", as, code, out)
		}
	}
	code, out, _ := h.do("socket", http.MethodPost, worktreeSetupProposalRoute, map[string]any{"groupId": "wR", "entry": worktreeSetupConfig{Setup: []string{"a\nb"}}})
	if code != 400 || out["code"] != "invalid_worktree_setup" {
		t.Errorf("invalid proposal = %d %v", code, out)
	}
	// A path field is ignored: the repository is the group's.
	code, out, _ = h.do("socket", http.MethodPost, worktreeSetupProposalRoute, map[string]any{"groupId": "w13", "dir": "/etc", "entry": prop["entry"]})
	first, _ := out["id"].(string)
	if code != 200 || first == "" || out["repoName"] != "repo" {
		t.Fatalf("propose = %d %v", code, out)
	}
	code, out, _ = h.do("socket", http.MethodPost, worktreeSetupProposalRoute, prop)
	id := out["id"].(string)
	if code != 200 || id == first || notified != 1 {
		t.Fatalf("second propose = %d %v (notified %d)", code, out, notified)
	}
	if a := logs.String(); !strings.Contains(a, "audit: worktree_setup_proposed") || strings.Contains(a, "pnpm") || strings.Contains(a, ".env.local") {
		t.Errorf("audit = %q", a)
	}
	code, out, _ = h.do("full", http.MethodGet, worktreeSetupProposalRoute, nil)
	if code != 200 || out["id"] != id || out["current"] != nil || out["stale"] != false || out["canGrant"] != true {
		t.Fatalf("get = %d %v", code, out)
	}
	if e := out["entry"].(map[string]any); e["setup"].([]any)[0] != "pnpm install" || e["updated"] != "" {
		t.Errorf("proposed entry = %v", e)
	}
	// The older one is gone; only a browser that may grant applies.
	if code, out, _ := h.do("full", http.MethodPost, worktreeSetupProposalRoute+"/apply", map[string]any{"id": first}); code != 409 || out["code"] != "proposal_gone" {
		t.Errorf("apply the replaced one = %d %v", code, out)
	}
	for _, as := range []string{"socket", "view"} {
		if code, _, _ := h.do(as, http.MethodPost, worktreeSetupProposalRoute+"/apply", map[string]any{"id": id}); code != 403 {
			t.Errorf("apply as %s = %d", as, code)
		}
	}
	// The setup changed since the proposal: refused, the user reads again.
	saved := h.put(worktreeSetupConfig{Setup: []string{"make"}}, "")
	if _, out, _ := h.do("full", http.MethodGet, worktreeSetupProposalRoute, nil); out["stale"] != true || out["current"] == nil {
		t.Errorf("stale get = %v", out)
	}
	if code, out, _ := h.do("full", http.MethodPost, worktreeSetupProposalRoute+"/apply", map[string]any{"id": id}); code != 409 || out["code"] != "worktree_setup_conflict" {
		t.Errorf("apply over a changed setup = %d %v", code, out)
	}
	h.do("full", http.MethodDelete, "/api/mux/worktree-setup", map[string]any{"groupId": "wR", "updated": saved["updated"]})
	code, out, _ = h.do("device", http.MethodPost, worktreeSetupProposalRoute+"/apply", map[string]any{"id": id})
	if code != 200 || out["entry"].(map[string]any)["setup"].([]any)[0] != "pnpm install" {
		t.Fatalf("apply = %d %v", code, out)
	}
	if code, _, _ := h.do("full", http.MethodGet, worktreeSetupProposalRoute, nil); code != 404 {
		t.Errorf("after apply = %d", code)
	}
	// Dismiss, and the expiry.
	_, out, _ = h.do("socket", http.MethodPost, worktreeSetupProposalRoute, prop)
	if code, _, _ := h.do("socket", http.MethodDelete, worktreeSetupProposalRoute, map[string]any{"id": out["id"]}); code != 403 {
		t.Errorf("dismiss over the socket = %d", code)
	}
	if code, _, _ := h.do("full", http.MethodDelete, worktreeSetupProposalRoute, map[string]any{"id": out["id"]}); code != 200 {
		t.Errorf("dismiss = %d", code)
	}
	h.do("socket", http.MethodPost, worktreeSetupProposalRoute, prop)
	if h.api.proposals.ref() == nil {
		t.Fatal("no ref")
	}
	now := time.Now().Add(16 * time.Minute)
	h.api.proposals.now = func() time.Time { return now }
	if code, _, _ := h.do("full", http.MethodGet, worktreeSetupProposalRoute, nil); code != 404 || h.api.proposals.ref() != nil {
		t.Errorf("expired = %d", code)
	}
}

// Another Termote's full client reads this machine's proposal; only a
// browser signed in there applies or dismisses it.
func TestWorktreeSetupProposalOverTheBridge(t *testing.T) {
	h := newSetupHarness(t)
	captureLogs(t)
	propose := func() string {
		t.Helper()
		code, out, _ := h.do("socket", http.MethodPost, worktreeSetupProposalRoute, map[string]any{"groupId": "wR", "entry": worktreeSetupConfig{Setup: []string{"make"}}})
		if code != 200 {
			t.Fatalf("propose = %d %v", code, out)
		}
		return out["id"].(string)
	}
	id := propose()
	for _, c := range []struct {
		as       string
		read     int
		canGrant bool
		code     string // of the changes, "" when taken
	}{
		{"bridge-view:password", 403, false, "view_only"},
		{"bridge-view:device", 403, false, "view_only"},
		{"bridge", 200, false, "worktree_setup_pwa_only"}, // an older Termote, or two bridges
		{"bridge-full:socket", 200, false, "worktree_setup_pwa_only"},
		{"bridge-full:basic", 200, false, "worktree_setup_pwa_only"},
		{"bridge-full:none", 200, false, "worktree_setup_pwa_only"},
		{"bridge-full:password", 200, true, ""},
		{"bridge-full:device", 200, true, ""},
	} {
		code, out, _ := h.do(c.as, http.MethodGet, worktreeSetupProposalRoute, nil)
		if code != c.read || code == 200 && (out["id"] != id || out["canGrant"] != c.canGrant) {
			t.Errorf("read as %s = %d %v", c.as, code, out)
		}
		for _, r := range []struct{ method, path string }{{http.MethodDelete, worktreeSetupProposalRoute}, {http.MethodPost, worktreeSetupProposalRoute + "/apply"}} {
			code, out, _ := h.do(c.as, r.method, r.path, map[string]any{"id": id})
			if c.code != "" {
				if code != 403 || out["code"] != c.code || h.api.proposals.ref() == nil {
					t.Errorf("%s %s as %s = %d %v", r.method, r.path, c.as, code, out)
				}
				continue
			}
			if code != 200 || h.api.proposals.ref() != nil {
				t.Errorf("%s %s as %s = %d %v", r.method, r.path, c.as, code, out)
			}
			if e, _ := h.setup.store.get(h.repo); e != nil {
				h.do("full", http.MethodDelete, "/api/mux/worktree-setup", map[string]any{"groupId": "wR", "updated": e.Updated.Format(time.RFC3339Nano)})
			}
			id = propose()
		}
	}
}

// The snapshot names the proposal to a full client only.
func TestWorktreeSetupSnapshot(t *testing.T) {
	repo := worktreeRepo(t)
	f := newWorktreeFake(repo)
	cfg := testConfig(t)
	cfg.WorktreeSetupDir = t.TempDir()
	h, hub, _, agent, err := buildServerWith(cfg, f)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { hub.shutdown(t.Context()) })
	if agent.setup == nil {
		t.Fatal("no setup")
	}
	agent.setupProposals.put(worktreeSetupProposal{Repo: repo, RepoName: "repo", Entry: worktreeSetupConfig{Setup: []string{"x"}}})
	rec := serve(h, apiRequest(http.MethodGet, "/api/mux/snapshot", ""))
	if !strings.Contains(rec.Body.String(), `"worktreeSetup":true`) || !strings.Contains(rec.Body.String(), `"worktreeSetupProposal":{"id":"`) {
		t.Errorf("snapshot = %s", rec.Body)
	}
	if strings.Contains(rec.Body.String(), `"x"`) {
		t.Error("the snapshot holds the proposal's command")
	}
}

// The setup's git runs with the server's git runner: a repository refused
// by safe.directory gives nothing, never git's text.
func TestWorktreeSetupSuggestFailure(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	h := newSetupHarness(t)
	h.f.list.Worktrees[0].Path = filepath.Join(h.repo, "gone")
	h.f.list.RepoRoot = ""
	if code, out, _ := h.do("full", http.MethodGet, "/api/mux/worktree-setup/suggest?groupId=wR", nil); code != 409 || out["code"] != "not_git" {
		t.Errorf("suggest in a missing checkout = %d %v", code, out)
	}
}
