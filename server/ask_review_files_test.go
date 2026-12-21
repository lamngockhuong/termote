package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// reviewTest is the asks test with the files routes' checks and a job of
// the orchestrator's (w1:pa) whose worktree holds a few files.
type reviewTest struct {
	*jobsTest
	job     job
	tree    string
	outside string
}

func newReviewTest(t *testing.T) *reviewTest {
	t.Helper()
	jt := newAsksTest(t)
	jt.agent.files = registerFilesRoutes(http.NewServeMux(), jt.f, parseAllowedHosts("", false), nil)
	tree, outside := t.TempDir(), t.TempDir()
	for name, body := range map[string]string{
		"docs/plan.md":  "# Plan\n",
		"README.md":     "read me\n",
		".env":          "TOKEN=x\n",
		".git/config":   "[core]\n",
		"img/logo.png":  tinyPNG(t),
		"sub/inner.txt": "inner\n",
	} {
		p := filepath.Join(tree, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(outside, "secret.md"), []byte("outside\n"), 0o644)
	symlinkOrSkip(t, filepath.Join(outside, "secret.md"), filepath.Join(tree, "out.md"))
	symlinkOrSkip(t, ".env", filepath.Join(tree, "notes.txt"))
	symlinkOrSkip(t, "docs/plan.md", filepath.Join(tree, "plan-link.md"))
	j, err := jt.agent.jobs.create(job{Title: "Parser", State: "active", CreatedBy: "w1:pa", Worktree: &jobTree{Branch: "feat", Dir: tree}})
	if err != nil {
		t.Fatal(err)
	}
	return &reviewTest{jobsTest: jt, job: j, tree: tree, outside: outside}
}

// tinyPNG is a 1x1 PNG.
func tinyPNG(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func (rt *reviewTest) addReview(files ...string) (int, map[string]any) {
	rt.t.Helper()
	return rt.do("socket", http.MethodPost, "/api/mux/asks", map[string]any{"pane": "w1:pa", "job": rt.job.ID, "review": files})
}

// A review names regular files of its job's worktree only: never one that
// climbs out, an absolute path, a link leaving the worktree, a sensitive
// name (or a link to one), a file in a git dir, a folder, or a missing file.
func TestAskReviewAdd(t *testing.T) {
	rt := newReviewTest(t)
	logs := captureLog(t)
	for _, bad := range []string{"../x.md", "/etc/passwd", rt.outside + "/secret.md", "out.md", ".env", "notes.txt",
		".git/config", "sub", "", ".", "nope.md", "docs/../../x"} {
		if code, out := rt.addReview("docs/plan.md", bad); code != http.StatusBadRequest || out["code"] != "review_file_invalid" {
			t.Errorf("%q = %d %v", bad, code, out)
		}
	}
	for name, body := range map[string]map[string]any{
		"no file":    {"pane": "w1:pa", "job": rt.job.ID, "review": []string{}},
		"no job":     {"pane": "w1:pa", "review": []string{"README.md"}},
		"choices":    {"pane": "w1:pa", "job": rt.job.ID, "review": []string{"README.md"}, "choices": []string{"Yes"}},
		"machine":    {"pane": "w1:pa", "job": rt.job.ID, "machine": "m-1", "review": []string{"README.md"}},
		"many files": {"pane": "w1:pa", "job": rt.job.ID, "review": strings.Split(strings.Repeat("README.md,", maxReviewFiles+1), ",")[:maxReviewFiles+1]},
	} {
		if code, out := rt.do("socket", http.MethodPost, "/api/mux/asks", body); code != http.StatusBadRequest || out["code"] != "ask_invalid" {
			t.Errorf("%s = %d %v", name, code, out)
		}
	}
	if list, _ := rt.agent.jobs.asksList(); len(list) != 0 {
		t.Fatalf("refusals added %v", list)
	}
	code, out := rt.addReview("docs/plan.md", "./README.md", "docs/plan.md", "plan-link.md", "img/logo.png")
	if code != http.StatusCreated {
		t.Fatalf("add = %d %v", code, out)
	}
	q := out["ask"].(map[string]any)
	if q["kind"] != "review" || q["text"] != "Review these files." || strings.Join(toStrings(q["files"]), " ") != "docs/plan.md README.md plan-link.md img/logo.png" ||
		strings.Join(toStrings(q["choices"]), "|") != "Approve|Request changes" {
		t.Errorf("added %v", q)
	}
	if !strings.Contains(logs.String(), `audit: ask_added ask="Q1" pane="w1:pa" peer_pid="0" kind="review" files="4"`) {
		t.Errorf("audit:\n%s", logs)
	}
	// A file holding a review is the newer format, which a Termote before
	// reviews only reads: its write would drop the review's kind
	b, _ := os.ReadFile(filepath.Join(rt.dir, jobsFile))
	if !bytes.HasPrefix(b, []byte(`{"v":3,`)) {
		t.Errorf("file with a review: %.40s", b)
	}

	// A job without a worktree has nothing to review
	bare, _ := rt.agent.jobs.create(job{Title: "bare", State: "active", CreatedBy: "w1:pa"})
	if code, out := rt.do("socket", http.MethodPost, "/api/mux/asks", map[string]any{"pane": "w1:pa", "job": bare.ID, "review": []string{"README.md"}}); code != http.StatusConflict || out["code"] != "review_no_worktree" {
		t.Errorf("no worktree = %d %v", code, out)
	}
	// The worktree changed between the check and the write: refused
	if _, err := rt.agent.jobs.addAsk(ask{Text: "x", Job: rt.job.ID, CreatedBy: "w1:pa", Kind: askReview}, "/elsewhere"); err != errReviewNoWorktree {
		t.Errorf("another worktree: %v", err)
	}
}

func toStrings(v any) []string {
	var out []string
	for _, s := range v.([]any) {
		out = append(out, s.(string))
	}
	return out
}

// The agent the job was given to asks about it too, review or not; another
// agent at that pane does not.
func TestAskFromJobAgent(t *testing.T) {
	rt := newReviewTest(t)
	captureLog(t)
	ag, err := rt.agent.jobAgentFor("w1:pa")
	if err != nil {
		t.Fatal(err)
	}
	theirs, _ := rt.agent.jobs.create(job{Title: "given", State: "active", CreatedBy: "%O", Agent: &ag, Worktree: &jobTree{Branch: "b", Dir: rt.tree}})
	body := map[string]any{"pane": "w1:pa", "job": theirs.ID, "text": "Which?"}
	if code, out := rt.do("socket", http.MethodPost, "/api/mux/asks", body); code != http.StatusCreated {
		t.Fatalf("job agent asks = %d %v", code, out)
	}
	body["review"] = []string{"README.md"}
	if code, out := rt.do("socket", http.MethodPost, "/api/mux/asks", body); code != http.StatusCreated {
		t.Fatalf("job agent review = %d %v", code, out)
	}
	rt.f.mu.Lock()
	rt.f.session.PID = 4242
	rt.f.mu.Unlock()
	if code, out := rt.do("socket", http.MethodPost, "/api/mux/asks", body); code != http.StatusBadRequest || out["code"] != "ask_invalid" {
		t.Errorf("another agent = %d %v", code, out)
	}
}

// Only the user answers or dismisses a review, in a signed-in browser here
// or another Termote's: never the local socket, Basic auth, or a view-only
// device. The answer carries its choice and note to the agent.
func TestAskReviewAnswer(t *testing.T) {
	rt := newReviewTest(t)
	logs := captureLog(t)
	rt.addReview("README.md")
	rt.addReview("docs/plan.md")
	basic := func(path string, body map[string]any) (int, map[string]any) {
		q, _ := rt.agent.jobs.askByID(strings.Split(path, "/")[4])
		body["updated"] = q.Updated.Format(time.RFC3339Nano)
		return rt.do("socket", http.MethodPost, path, body)
	}
	for _, as := range []string{"socket"} {
		for _, path := range []string{"/api/mux/asks/Q1/answer", "/api/mux/asks/Q1/dismiss"} {
			if code, out := basic(path, map[string]any{"choice": 1}); code != http.StatusForbidden || out["code"] != "review_ask_user_only" {
				t.Errorf("%s %s = %d %v", as, path, code, out)
			}
		}
	}
	req := httptest.NewRequest(http.MethodPost, "/api/mux/asks/Q1/answer", strings.NewReader(`{"choice":1,"updated":"x"}`))
	req = req.WithContext(withAuth(req.Context(), authInfo{Kind: authBasic, Role: roleFull}))
	if rec := serve(rt.mux, req); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "review_ask_user_only") {
		t.Errorf("basic = %d %s", rec.Code, rec.Body)
	}
	if code, _ := rt.answer("Q1", map[string]any{"text": "note only"}); code != http.StatusBadRequest {
		t.Errorf("no choice = %d", code)
	}
	if code, _ := rt.answer("Q1", map[string]any{"choice": 3}); code != http.StatusBadRequest {
		t.Errorf("choice 3 = %d", code)
	}
	if q, _ := rt.agent.jobs.askByID("Q1"); q.State != askOpen || len(rt.f.pasted) != 0 {
		t.Fatalf("refusals changed it %+v %q", q, rt.f.pasted)
	}
	// Nor does the agent close it for the user
	if code, out := rt.do("socket", http.MethodPost, "/api/mux/asks/Q1/close", map[string]any{"pane": "w1:pa", "answer": "approved"}); code != http.StatusForbidden || out["code"] != "review_ask_user_only" {
		t.Errorf("close = %d %v", code, out)
	}
	// The list says who may answer one
	if _, out := rt.do("socket", http.MethodGet, "/api/mux/asks", nil); out["canReview"] != false {
		t.Errorf("socket canReview %v", out["canReview"])
	}
	if _, out := rt.do("full", http.MethodGet, "/api/mux/asks", nil); out["canReview"] != true {
		t.Errorf("full canReview %v", out["canReview"])
	}
	code, out := rt.answer("Q1", map[string]any{"choice": 2, "text": " rename the section\n"})
	if code != http.StatusOK || out["delivered"] != true {
		t.Fatalf("answer = %d %v", code, out)
	}
	if q := out["ask"].(map[string]any); q["answer"] != "Request changes" || q["note"] != "rename the section" {
		t.Errorf("answered %v", q)
	}
	// Another Termote's signed-in browser answers it too
	q, _ := rt.agent.jobs.askByID("Q2")
	if code, out := rt.do("bridge-full:none", http.MethodPost, "/api/mux/asks/Q2/answer", map[string]any{"choice": 1, "updated": q.Updated.Format(time.RFC3339Nano)}); code != http.StatusForbidden || out["code"] != "review_ask_user_only" {
		t.Errorf("bridge, no sign-in = %d %v", code, out)
	}
	if code, out := rt.do("bridge-full:device", http.MethodPost, "/api/mux/asks/Q2/answer", map[string]any{"choice": 1, "updated": q.Updated.Format(time.RFC3339Nano)}); code != http.StatusOK {
		t.Errorf("bridge, device = %d %v", code, out)
	}
	// Answered by the user, the agent closes it as for any other
	if code, out := rt.do("socket", http.MethodPost, "/api/mux/asks/Q1/close", map[string]any{"pane": "w1:pa"}); code == http.StatusForbidden {
		t.Errorf("close after the answer = %d %v", code, out)
	}
	want := "Q1 was answered in the PWA; run termote agents ask close Q1|Q2 was answered in the PWA; run termote agents ask close Q2"
	if got := strings.Join(rt.f.pasted, "|"); got != want {
		t.Errorf("pasted %q", got)
	}
	if strings.Contains(logs.String(), "rename") {
		t.Errorf("the note in the log:\n%s", logs)
	}
}

// The PWA reads a review's files, read only, by a full client of this
// server: only the paths the ask holds, checked again at each read.
func TestAskReviewFileRead(t *testing.T) {
	rt := newReviewTest(t)
	captureLog(t)
	rt.addReview("docs/plan.md", "img/logo.png", "plan-link.md")
	rt.do("socket", http.MethodPost, "/api/mux/asks", map[string]any{"pane": "w1:pa", "text": "plain"})
	get := func(as, path string) (int, map[string]any) { return rt.do(as, http.MethodGet, path, nil) }

	code, out := get("full", "/api/mux/asks/Q1/files/content?path=docs/plan.md")
	if code != http.StatusOK || out["text"] != "# Plan\n" || out["editable"] != false || out["notEditable"] != "review" {
		t.Fatalf("content = %d %v", code, out)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/mux/asks/Q1/files/raw?path=img/logo.png", nil)
	req = req.WithContext(withAuth(req.Context(), authInfo{Kind: authSession, Role: roleFull, SessionID: "s"}))
	if rec := serve(rt.mux, req); rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
		t.Errorf("raw = %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	for name, c := range map[string]struct {
		as, path string
		code     int
		want     string
	}{
		"view-only":     {"view", "/api/mux/asks/Q1/files/content?path=docs/plan.md", http.StatusForbidden, "view_only"},
		"not listed":    {"full", "/api/mux/asks/Q1/files/content?path=README.md", http.StatusBadRequest, "review_file_invalid"},
		"climbs":        {"full", "/api/mux/asks/Q1/files/content?path=../x", http.StatusBadRequest, "review_file_invalid"},
		"not a review":  {"full", "/api/mux/asks/Q2/files/content?path=docs/plan.md", http.StatusNotFound, "ask_not_found"},
		"missing ask":   {"full", "/api/mux/asks/Q9/files/content?path=docs/plan.md", http.StatusNotFound, "ask_not_found"},
		"bad id":        {"full", "/api/mux/asks/x/files/raw?path=img/logo.png", http.StatusNotFound, "ask_not_found"},
		"raw view-only": {"view", "/api/mux/asks/Q1/files/raw?path=img/logo.png", http.StatusForbidden, "view_only"},
	} {
		if code, out := get(c.as, c.path); code != c.code || out["code"] != c.want {
			t.Errorf("%s = %d %v", name, code, out)
		}
	}
	if code, _ := rt.do("full", http.MethodPost, "/api/mux/asks/Q1/files/content?path=docs/plan.md", nil); code != http.StatusMethodNotAllowed {
		t.Errorf("POST = %d", code)
	}
	cross := httptest.NewRequest(http.MethodGet, "/api/mux/asks/Q1/files/content?path=docs/plan.md", nil)
	cross.Header.Set("Sec-Fetch-Site", "cross-site")
	if rec := serve(rt.mux, cross); rec.Code != http.StatusForbidden {
		t.Errorf("cross-site = %d", rec.Code)
	}
	// Checked again at the read: the link now leads to a sensitive file
	os.Remove(filepath.Join(rt.tree, "plan-link.md"))
	symlinkOrSkip(t, ".env", filepath.Join(rt.tree, "plan-link.md"))
	if code, out := get("full", "/api/mux/asks/Q1/files/content?path=plan-link.md"); code != http.StatusBadRequest || out["code"] != "review_file_invalid" {
		t.Errorf("link to .env = %d %v", code, out)
	}
	// The worktree is gone from the job
	rt.agent.jobs.update(rt.job.ID, "", func(j *job) error { j.Worktree = nil; return nil })
	if code, out := get("full", "/api/mux/asks/Q1/files/content?path=docs/plan.md"); code != http.StatusConflict || out["code"] != "review_no_worktree" {
		t.Errorf("no worktree = %d %v", code, out)
	}
	// Another Termote never reads them through its Machines
	if machineRouteRe.MatchString("asks/Q1/files/content") || machineRouteRe.MatchString("asks/Q1/files/raw") {
		t.Error("the machine proxy forwards a review's files")
	}
}

// A job with an open ask is not ready, and no start takes it up until the
// ask is answered or dismissed.
func TestJobOpenAskBlocksStart(t *testing.T) {
	jt := newAsksTest(t)
	captureLog(t)
	todo, _ := jt.agent.jobs.create(job{Title: "next", State: "todo", CreatedBy: "w1:pa"})
	jt.addAsk(map[string]any{"text": "Which way?", "job": todo.ID})
	code, out := jt.do("full", http.MethodGet, "/api/mux/jobs?ready=1", nil)
	if code != http.StatusOK || out["jobs"] != nil && len(out["jobs"].([]any)) != 0 {
		t.Errorf("ready = %d %v", code, out)
	}
	_, out = jt.do("full", http.MethodGet, "/api/mux/jobs", nil)
	v := out["jobs"].([]any)[0].(map[string]any)
	if v["blockedBy"] != "open_ask" || strings.Join(toStrings(v["openAsks"]), " ") != "Q1" || v["ready"] != nil {
		t.Errorf("view %v", v)
	}
	_, out = jt.do("view", http.MethodGet, "/api/mux/jobs", nil)
	if b := out["jobs"].([]any)[0].(map[string]any); b["blockedBy"] != "open_ask" {
		t.Errorf("brief %v", b)
	}
	if _, err := jt.agent.startIssueLine(todo.ID); err != errJobOpenAsk {
		t.Errorf("start = %v", err)
	}
	jt.dismiss("full", "Q1", map[string]any{})
	if _, err := jt.agent.startIssueLine(todo.ID); err != nil {
		t.Errorf("start after the dismissal = %v", err)
	}
	_, out = jt.do("full", http.MethodGet, "/api/mux/jobs?ready=1", nil)
	if list, _ := out["jobs"].([]any); len(list) != 1 || list[0].(map[string]any)["blockedBy"] != nil {
		t.Errorf("ready after %v", out)
	}
}

// A rollback to a Termote before reviews, then an upgrade: the ledger that
// holds a review is a format newer than that Termote writes, so it refuses
// every write and the file stays as it is; once upgraded the review keeps
// its kind and files, so a process still cannot answer it.
func TestAskReviewSurvivesOlderTermote(t *testing.T) {
	rt := newReviewTest(t)
	captureLog(t)
	rt.addReview("README.md")
	path := filepath.Join(rt.dir, jobsFile)
	written, _ := os.ReadFile(path)
	if !bytes.HasPrefix(written, []byte(`{"v":3,`)) {
		t.Fatalf("file with a review: %.40s", written)
	}
	// The older Termote reads a format above its own (1) as this one reads
	// one above its own: every write refused, nothing rewritten
	older := bytes.Replace(written, []byte(`{"v":3,`), []byte(fmt.Sprintf(`{"v":%d,`, jobsFormat+1)), 1)
	os.WriteFile(path, older, 0o600)
	for _, try := range []func() (int, map[string]any){
		func() (int, map[string]any) { return rt.answer("Q1", map[string]any{"choice": 1}) },
		func() (int, map[string]any) {
			return rt.do("socket", http.MethodPost, "/api/mux/asks", map[string]any{"pane": "w1:pa", "text": "x"})
		},
	} {
		if code, out := try(); code != http.StatusConflict || out["code"] != "newer_format" {
			t.Errorf("write by the older Termote = %d %v", code, out)
		}
	}
	if now, _ := os.ReadFile(path); !bytes.Equal(now, older) {
		t.Fatalf("the older Termote rewrote the file:\n%s", now)
	}
	// Upgraded again: the same review, still the user's to answer
	os.WriteFile(path, written, 0o600)
	q, ok := rt.agent.jobs.askByID("Q1")
	if !ok || q.Kind != askReview || strings.Join(q.Files, " ") != "README.md" || q.State != askOpen {
		t.Fatalf("after the upgrade %+v", q)
	}
	body := map[string]any{"choice": 1, "updated": q.Updated.Format(time.RFC3339Nano)}
	if code, out := rt.do("socket", http.MethodPost, "/api/mux/asks/Q1/answer", body); code != http.StatusForbidden || out["code"] != "review_ask_user_only" {
		t.Errorf("a process answers after the upgrade = %d %v", code, out)
	}
	if code, out := rt.answer("Q1", map[string]any{"choice": 1}); code != http.StatusOK {
		t.Errorf("the browser answers after the upgrade = %d %v", code, out)
	}
}

// The answer approves the files as they were asked: one changed, gone or
// swapped for a link to a secret since is refused (review_files_changed,
// naming those files), nothing recorded and nothing typed; asked again, the
// new content is what an answer approves.
func TestAskReviewFilesChanged(t *testing.T) {
	rt := newReviewTest(t)
	logs := captureLog(t)
	if code, out := rt.addReview("docs/plan.md", "README.md", "sub/inner.txt"); code != http.StatusCreated {
		t.Fatalf("add = %d %v", code, out)
	}
	q, _ := rt.agent.jobs.askByID("Q1")
	if len(q.Hashes) != 3 || q.Hashes[0] != fmt.Sprintf("%x", sha256.Sum256([]byte("# Plan\n"))) {
		t.Fatalf("hashes %q", q.Hashes)
	}
	os.WriteFile(filepath.Join(rt.tree, "docs", "plan.md"), []byte("# Plan, changed\n"), 0o644)
	os.Remove(filepath.Join(rt.tree, "sub", "inner.txt"))
	code, out := rt.answer("Q1", map[string]any{"choice": 1})
	if code != http.StatusConflict || out["code"] != "review_files_changed" || strings.Join(toStrings(out["files"]), " ") != "docs/plan.md sub/inner.txt" {
		t.Fatalf("changed = %d %v", code, out)
	}
	if q, _ := rt.agent.jobs.askByID("Q1"); q.State != askOpen || len(rt.f.pasted) != 0 {
		t.Fatalf("a refused answer changed it %+v %q", q, rt.f.pasted)
	}
	if !strings.Contains(logs.String(), `audit: ask_review_changed ask="Q1" files="2"`) {
		t.Errorf("audit:\n%s", logs)
	}
	// Put back as asked, it answers
	os.WriteFile(filepath.Join(rt.tree, "docs", "plan.md"), []byte("# Plan\n"), 0o644)
	os.WriteFile(filepath.Join(rt.tree, "sub", "inner.txt"), []byte("inner\n"), 0o644)
	if code, out := rt.answer("Q1", map[string]any{"choice": 1}); code != http.StatusOK {
		t.Fatalf("unchanged = %d %v", code, out)
	}
	// A file turned into a link to a secret counts as changed
	rt.addReview("README.md")
	os.Remove(filepath.Join(rt.tree, "README.md"))
	symlinkOrSkip(t, ".env", filepath.Join(rt.tree, "README.md"))
	if code, out := rt.answer("Q2", map[string]any{"choice": 2}); code != http.StatusConflict || out["code"] != "review_files_changed" {
		t.Errorf("link = %d %v", code, out)
	}
	// The job lost its worktree: every file changed
	os.Remove(filepath.Join(rt.tree, "README.md"))
	os.WriteFile(filepath.Join(rt.tree, "README.md"), []byte("read me\n"), 0o644)
	rt.agent.jobs.update(rt.job.ID, "", func(j *job) error { j.Worktree = nil; return nil })
	if code, out := rt.answer("Q2", map[string]any{"choice": 1}); code != http.StatusConflict || strings.Join(toStrings(out["files"]), " ") != "README.md" {
		t.Errorf("no worktree = %d %v", code, out)
	}
	// A dismissal is never refused for it
	q2, _ := rt.agent.jobs.askByID("Q2")
	if code, out := rt.do("full", http.MethodPost, "/api/mux/asks/Q2/dismiss", map[string]any{"updated": q2.Updated.Format(time.RFC3339Nano)}); code != http.StatusOK {
		t.Errorf("dismiss = %d %v", code, out)
	}
}

// A review ask added before hashes were kept is never refused for them; a
// file too large to hash is not one a review names.
func TestAskReviewHashEdges(t *testing.T) {
	rt := newReviewTest(t)
	if got := rt.agent.changedReviewFiles(ask{Job: rt.job.ID, Files: []string{"README.md"}}); got != nil {
		t.Errorf("no hashes = %v", got)
	}
	old := maxReviewHashBytes
	maxReviewHashBytes = 4
	t.Cleanup(func() { maxReviewHashBytes = old })
	if code, out := rt.addReview("README.md"); code != http.StatusBadRequest || out["code"] != "review_file_invalid" {
		t.Errorf("too large = %d %v", code, out)
	}
	if _, err := reviewFileHash(rt.tree, "sub"); err == nil {
		t.Error("a folder hashed")
	}
	if _, err := reviewFileHash(filepath.Join(rt.tree, "nope"), "x"); err == nil {
		t.Error("no root hashed")
	}
}

// A review from before the hashes keeps the format a Termote of then
// writes; one with them is read only to it.
func TestAskReviewHashedFormat(t *testing.T) {
	rt := newReviewTest(t)
	captureLog(t)
	rt.addReview("README.md")
	path := filepath.Join(rt.dir, jobsFile)
	if b, _ := os.ReadFile(path); !bytes.HasPrefix(b, []byte(`{"v":3,`)) {
		t.Errorf("file with a hashed review: %.40s", b)
	}
	rt.agent.jobs.changeFile(func(f *jobFile) error {
		for i := range f.Asks {
			f.Asks[i].Hashes = nil
		}
		return nil
	})
	if b, _ := os.ReadFile(path); !bytes.HasPrefix(b, []byte(`{"v":2,`)) {
		t.Errorf("file with a review without hashes: %.40s", b)
	}
}

// A pull request trigger's draft, approved: posted before the answer is
// recorded, so a failure leaves the question open to approve again.
func TestAskReviewDraftPostedFirst(t *testing.T) {
	rt := newReviewTest(t)
	os.WriteFile(filepath.Join(rt.tree, prReviewFile), []byte("Looks good.\n"), 0o644)
	rt.agent.jobs.update(rt.job.ID, "", func(j *job) error {
		j.Worktree.Branch = ""
		j.Run = &jobRun{Kind: "claude", Setup: runSetupNone, PostReview: "draft", PR: &jobRunPR{Repo: "github.com/o/r", Number: 7, Head: strings.Repeat("a", 40)},
			ApprovedFrom: &jobRunSource{Source: prTriggerSource, ID: "t"}}
		return nil
	})
	if code, out := rt.addReview(prReviewFile); code != http.StatusCreated {
		t.Fatalf("add = %d %v", code, out)
	}
	fg, g := newFakeGh(t)
	rt.agent.ci = &ciPoller{a: rt.agent, gh: g, now: time.Now, state: map[string]*ciJobState{}, defaults: map[string]ciDefault{},
		targets: map[string]ciTargetAt{}}
	fg.reply("api graphql --hostname=github.com *", fakeGhReply{Out: `{"more":false,"bodies":[]}`})
	post := "api --method=POST --hostname=github.com repos/o/r/pulls/7/reviews --input=*"
	fg.reply(post, fakeGhReply{Err: "To get started with GitHub CLI, please run:  gh auth login", Code: 4})
	code, out := rt.answer("Q1", map[string]any{"choice": 1})
	if code != http.StatusBadGateway || out["code"] != "review_not_posted" || out["reason"] != errGhAuth.code {
		t.Fatalf("not posted = %d %v", code, out)
	}
	if q, _ := rt.agent.jobs.askByID("Q1"); q.State != askOpen {
		t.Fatalf("recorded although not posted: %+v", q)
	}
	fg.reply(post, fakeGhReply{Out: "1"})
	code, out = rt.answer("Q1", map[string]any{"choice": 1})
	if code != http.StatusOK || out["reviewPost"] != reviewPosted {
		t.Fatalf("posted = %d %v", code, out)
	}
	if q, _ := rt.agent.jobs.askByID("Q1"); q.State == askOpen || q.Answer != "Approve" {
		t.Errorf("not recorded: %+v", q)
	}
}
