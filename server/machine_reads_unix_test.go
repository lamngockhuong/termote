//go:build !windows

package main

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// overTwoBridges is a request that reached the main server over a bridge
// itself, from a browser signed in on a third Termote.
func overTwoBridges(method, path, body string) *http.Request {
	req := onBridge(apiRequest(method, path, body))
	req.Header.Set(bridgeRoleHeader, "full")
	req.Header.Set(bridgeOriginAuthHeader, "password")
	return req
}

// A review of a machine's is read from the browser signed in here, through
// both servers: only the files the ask holds, checked there at each read, an
// image with a type this server would have sent.
func TestMachineReviewFilesFromSignedInBrowser(t *testing.T) {
	m := newRepoMachine(t, "")
	tree, outside := tempDirReal(t), tempDirReal(t)
	files := map[string]string{"plan.md": "# Plan\n", "logo.png": tinyPNG(t), "page.html": "<script>alert(1)</script>",
		"icon.svg": `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`, "later.md": "x\n", "moved.md": "x\n", "id_rsa": "KEY\n"}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(tree, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(outside, "secret.md"), []byte("outside\n"), 0o644)
	j, err := m.machine.jobs.create(job{Title: "Parser", State: "active", CreatedBy: "w1:pa", Worktree: &jobTree{Branch: "feat", Dir: tree}})
	if err != nil {
		t.Fatal(err)
	}
	names, hashes, dir, err := m.machine.checkReviewFiles(j.ID, []string{"plan.md", "logo.png", "page.html", "icon.svg", "later.md", "moved.md"})
	if err != nil {
		t.Fatal(err)
	}
	q, err := m.machine.jobs.addAsk(ask{Kind: askReview, Text: "Is this plan right?", Choices: []string{"Approve", "Request changes"},
		CreatedBy: "w1:pa", Job: j.ID, Files: names, Hashes: hashes}, dir)
	if err != nil {
		t.Fatal(err)
	}
	// Since the ask, one became a link to a secret, one a link out of the
	// worktree.
	for name, to := range map[string]string{"later.md": "id_rsa", "moved.md": filepath.Join(outside, "secret.md")} {
		os.Remove(filepath.Join(tree, name))
		if err := os.Symlink(to, filepath.Join(tree, name)); err != nil {
			t.Fatal(err)
		}
	}
	full, view := pairDevice(t, m.h, "full"), pairDevice(t, m.h, "view")
	read := func(as *http.Cookie, kind, path string) (int, string, http.Header) {
		rec := serve(m.h, asDevice("GET", m.base+"asks/"+q.ID+"/files/"+kind+"?path="+url.QueryEscape(path), "", as))
		return rec.Code, rec.Body.String(), rec.Header()
	}

	if code, body, _ := read(full, "content", "plan.md"); code != http.StatusOK || !strings.Contains(body, `"text":"# Plan\n"`) || !strings.Contains(body, `"editable":false`) {
		t.Errorf("content: %d %s", code, body)
	}
	for path, want := range map[string]string{"logo.png": "image/png", "icon.svg": "image/svg+xml"} {
		code, body, hdr := read(full, "raw", path)
		if code != http.StatusOK || body != files[path] || hdr.Get("Content-Type") != want || !slices.Contains(hdr.Values("Content-Security-Policy"), svgPolicy) || hdr.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("raw %s: %d %v", path, code, hdr)
		}
	}
	if code, _, hdr := read(full, "raw", "page.html"); code == http.StatusOK || strings.Contains(hdr.Get("Content-Type"), "html") {
		t.Errorf("raw page.html: %d %v", code, hdr)
	}
	for _, path := range []string{"later.md", "moved.md", "id_rsa", "../" + filepath.Base(outside) + "/secret.md", "/etc/passwd", ""} {
		for _, kind := range []string{"content", "raw"} {
			if code, body, _ := read(full, kind, path); code != http.StatusBadRequest || !strings.Contains(body, "review_file_invalid") {
				t.Errorf("%s %q: %d %s", kind, path, code, body)
			}
		}
	}
	if code, body, _ := read(view, "content", "plan.md"); code != http.StatusForbidden || !strings.Contains(body, "view_only") {
		t.Errorf("view: %d %s", code, body)
	}
	cross := asDevice("GET", m.base+"asks/"+q.ID+"/files/raw?path=logo.png", "", full)
	cross.Header.Set("Sec-Fetch-Site", "cross-site")
	if rec := serve(m.h, cross); rec.Code != http.StatusForbidden {
		t.Errorf("cross-site: %d", rec.Code)
	}
}

// An agent's proposal of a worktree setup on a machine is named, read and
// applied by the browser signed in here, there and in its name; Basic auth,
// a view-only device and a request through two bridges change nothing.
func TestMachineWorktreeSetupProposal(t *testing.T) {
	repo := worktreeRepo(t)
	tc, dir := socketCLI(t)
	machine := startAgentsServerWith(t, tc, dir, newWorktreeFake(repo), func(c *serveConfig) { c.WorktreeSetupDir = t.TempDir() })
	port, err := tc.agentsPort()
	if err != nil {
		t.Fatal(err)
	}
	h, main := mainReaching(t, port, dir)
	base := "/api/machines/" + main.machines.all()[0].rec.ID + "/mux/"
	full, view := pairDevice(t, h, "full"), pairDevice(t, h, "view")
	logs := captureLogs(t)
	put := func() string {
		return machine.setupProposals.put(worktreeSetupProposal{Repo: repo, RepoName: "repo", Entry: worktreeSetupConfig{Setup: []string{"make deps"}}}).ID
	}
	id := put()

	snap := serve(h, asDevice("GET", base+"snapshot", "", full)).Body.String()
	if !strings.Contains(snap, `"worktreeSetupProposal":{"id":"`+id) || strings.Contains(snap, "make deps") || strings.Contains(snap, `"settingsProposal"`) {
		t.Errorf("snapshot: %s", snap)
	}
	if snap := serve(h, asDevice("GET", base+"snapshot", "", view)).Body.String(); strings.Contains(snap, "worktreeSetupProposal") {
		t.Errorf("view snapshot: %s", snap)
	}
	asView := func(method, path, body string) *http.Request { return asDevice(method, path, body, view) }
	for name, c := range map[string]struct {
		as   func(method, path, body string) *http.Request
		want string
	}{"basic": {apiRequest, "worktree_setup_pwa_only"}, "two bridges": {overTwoBridges, "worktree_setup_pwa_only"}, "view": {asView, "view_only"}} {
		for _, rt := range []struct{ method, path string }{{"POST", "worktree-setup/proposal/apply"}, {"DELETE", "worktree-setup/proposal"}} {
			if rec := serve(h, c.as(rt.method, base+rt.path, `{"id":"`+id+`"}`)); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), c.want) {
				t.Errorf("%s %s as %s: %d %s", rt.method, rt.path, name, rec.Code, rec.Body)
			}
		}
	}
	if rec := serve(h, asDevice("POST", base+"worktree-setup/proposal", `{"groupId":"wR","entry":{}}`, full)); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "cli_only") {
		t.Errorf("propose: %d %s", rec.Code, rec.Body)
	}

	if rec := serve(h, asDevice("GET", base+"worktree-setup/proposal", "", full)); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "make deps") || !strings.Contains(rec.Body.String(), `"canGrant":true`) {
		t.Errorf("read: %d %s", rec.Code, rec.Body)
	}
	if rec := serve(h, asDevice("POST", base+"worktree-setup/proposal/apply", `{"id":"`+id+`"}`, full)); rec.Code != http.StatusOK {
		t.Fatalf("apply: %d %s", rec.Code, rec.Body)
	}
	if e, _ := machine.setup.store.get(repo); e == nil || e.Setup[0] != "make deps" {
		t.Errorf("setup on the machine: %+v", e)
	}
	if rec := serve(h, asDevice("DELETE", base+"worktree-setup/proposal", `{"id":"`+put()+`"}`, full)); rec.Code != http.StatusOK || machine.setupProposals.ref() != nil {
		t.Errorf("dismiss: %d %s", rec.Code, rec.Body)
	}
	by := `by="machine:` + main.instanceID + "/device:" + deviceIDOf(t, h, "Test full") + `"`
	for _, want := range []string{"worktree_setup_changed", "worktree_setup_proposal_dismissed"} {
		if !logLine(logs.String(), want, by) {
			t.Errorf("no %s line with %s: %s", want, by, logs)
		}
	}
	for _, p := range []string{"worktree-setup/proposal", "worktree-setup/proposal/apply"} {
		if !strings.Contains(logs.String(), `path="`+p+`"`) {
			t.Errorf("no machine-request for %s: %s", p, logs)
		}
	}
	if strings.Contains(logs.String(), "make deps") {
		t.Errorf("a command in the log: %s", logs)
	}
}

// logLine reports whether one line of logs holds both words.
func logLine(logs, a, b string) bool {
	for line := range strings.Lines(logs) {
		if strings.Contains(line, a) && strings.Contains(line, b) {
			return true
		}
	}
	return false
}

// How a machine's backend is updated, and its extra flags, are read through
// this server; the flags' tokens by a browser signed in here only, and
// nothing of either is changed.
func TestMachineBackendUpdateAndStartFlags(t *testing.T) {
	withMuxUpdater(t, hcButtonUpdater(t).muxUpdater)
	m := newRepoMachine(t, "")
	useStartFlags(t, m.machine, map[string][]string{"claude": {"--verbose"}})
	full, session, view := pairDevice(t, m.h, "full"), signIn(t, m.h, "Test"), pairDevice(t, m.h, "view")
	device := func(method, path, body string) *http.Request { return asDevice(method, path, body, full) }
	password := func(method, path, body string) *http.Request { return asDevice(method, path, body, session) }

	if rec := serve(m.h, device("GET", m.base+"mux-update", "")); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"latest":"0.1.23"`) {
		t.Errorf("mux-update: %d %s", rec.Code, rec.Body)
	}
	for _, p := range []string{"mux-update", "agent-start-flags"} {
		if rec := serve(m.h, asDevice("GET", m.base+p, "", view)); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "view_only") {
			t.Errorf("view %s: %d %s", p, rec.Code, rec.Body)
		}
	}
	socket := func(method, path, body string) *http.Request { return onLocalSocket(apiRequest(method, path, body)) }
	for name, c := range map[string]struct {
		as     func(method, path, body string) *http.Request
		tokens bool
	}{"device": {device, true}, "password": {password, true}, "basic": {apiRequest, false}, "CLI": {socket, false}, "two bridges": {overTwoBridges, false}} {
		rec := serve(m.h, c.as("GET", m.base+"agent-start-flags", ""))
		if body := rec.Body.String(); rec.Code != http.StatusOK || !strings.Contains(body, `"count":1`) || strings.Contains(body, "--verbose") != c.tokens || !strings.Contains(body, `"editable":false`) {
			t.Errorf("flags as %s: %d %s", name, rec.Code, body)
		}
	}
	// The mode of the machine's CLI starts: read here, one that loosens
	// saved by a browser signed in here only
	useCLIStartMode(t, m.machine)
	if rec := serve(m.h, device("GET", m.base+"cli-start-mode", "")); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"claude":"auto"`) {
		t.Errorf("cli-start-mode: %d %s", rec.Code, rec.Body)
	}
	for _, c := range []struct {
		as     func(method, path, body string) *http.Request
		mode   string
		status int
	}{{socket, "default", http.StatusOK}, {socket, "auto", http.StatusForbidden}, {apiRequest, "auto", http.StatusForbidden}, {device, "auto", http.StatusOK}} {
		if rec := serve(m.h, c.as("PUT", m.base+"cli-start-mode", `{"kind":"claude","mode":"`+c.mode+`"}`)); rec.Code != c.status {
			t.Errorf("cli-start-mode %s = %d %s, want %d", c.mode, rec.Code, rec.Body, c.status)
		}
	}
	if rec := serve(m.h, device("PUT", m.base+"agent-start-flags", `{"kind":"claude","flags":[],"version":1}`)); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "machine_route_forbidden") {
		t.Errorf("change: %d %s", rec.Code, rec.Body)
	}
}
