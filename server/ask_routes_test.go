package main

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// newAsksTest is the jobs test's agent API, whose Claude Code in w1:pa is
// the orchestrator that asks.
func newAsksTest(t *testing.T) *jobsTest {
	t.Helper()
	shortConfirm(t)
	return newJobsTest(t)
}

func (jt *jobsTest) addAsk(body map[string]any) map[string]any {
	jt.t.Helper()
	if body["pane"] == nil {
		body["pane"] = "w1:pa"
	}
	code, out := jt.do("socket", http.MethodPost, "/api/mux/asks", body)
	if code != http.StatusCreated {
		jt.t.Fatalf("add = %d %v", code, out)
	}
	return out["ask"].(map[string]any)
}

func (jt *jobsTest) asks(as string) []map[string]any {
	jt.t.Helper()
	code, out := jt.do(as, http.MethodGet, "/api/mux/asks", nil)
	if code != http.StatusOK {
		jt.t.Fatalf("asks = %d %v", code, out)
	}
	var list []map[string]any
	for _, q := range out["asks"].([]any) {
		list = append(list, q.(map[string]any))
	}
	return list
}

func (jt *jobsTest) answer(id string, body map[string]any) (int, map[string]any) {
	jt.t.Helper()
	if body["updated"] == nil {
		q, _ := jt.agent.jobs.askByID(id)
		body["updated"] = q.Updated.Format(time.RFC3339Nano)
	}
	return jt.do("full", http.MethodPost, "/api/mux/asks/"+id+"/answer", body)
}

// Only termote agents adds, closes or reports a question; a view-only
// device reads how many wait, never what.
func TestAskRoutesRoles(t *testing.T) {
	jt := newAsksTest(t)
	logs := captureLog(t)
	body := map[string]any{"pane": "w1:pa", "text": "Which way?"}
	for _, as := range []string{"full", "bridge"} {
		for _, path := range []string{"/api/mux/asks", "/api/mux/asks/Q1/close", "/api/mux/asks/Q1/reported"} {
			if code, out := jt.do(as, http.MethodPost, path, body); code != http.StatusForbidden || out["code"] != "socket_only" {
				t.Errorf("%s %s = %d %v", as, path, code, out)
			}
		}
	}
	if code, _ := jt.do("view", http.MethodPost, "/api/mux/asks", body); code != http.StatusForbidden {
		t.Errorf("view-only add = %d", code)
	}
	if code, _ := jt.do("socket", http.MethodPut, "/api/mux/asks", body); code != http.StatusMethodNotAllowed {
		t.Errorf("PUT = %d", code)
	}
	if code, _ := jt.do("socket", http.MethodGet, "/api/mux/asks/Q1/close", nil); code != http.StatusMethodNotAllowed {
		t.Errorf("GET close = %d", code)
	}

	q := jt.addAsk(map[string]any{"text": "Which way?\n\x1b[31m$(rm -rf ~)‮", "choices": []string{"Left", "Right"}})
	if q["id"] != "Q1" || q["text"] != "Which way?\n[31m$(rm -rf ~)" || q["state"] != "open" || q["createdBy"] != "w1:pa" {
		t.Fatalf("added %v", q)
	}
	if l, _ := q["live"].(map[string]any); l["status"] != "running" || l["paneId"] != "w1:pa" {
		t.Errorf("live %v", q["live"])
	}
	if !regexp.MustCompile(`audit: ask_added ask="Q1" pane="w1:pa" peer_pid="0"`).MatchString(logs.String()) ||
		strings.Contains(logs.String(), "Which way") {
		t.Errorf("audit:\n%s", logs.String())
	}
	full := jt.asks("full")
	if len(full) != 1 || full[0]["text"] == nil || len(full[0]["choices"].([]any)) != 2 {
		t.Errorf("full list %v", full)
	}
	view := jt.asks("view")
	if len(view) != 1 || view[0]["id"] != "Q1" || view[0]["state"] != "open" {
		t.Fatalf("view list %v", view)
	}
	for _, k := range []string{"text", "choices", "answer", "agent", "createdBy", "live"} {
		if _, ok := view[0][k]; ok {
			t.Errorf("view-only device reads %s", k)
		}
	}
	if code, out := jt.do("view", http.MethodPost, "/api/mux/asks/Q1/answer", map[string]any{"choice": 1}); code != http.StatusForbidden {
		t.Errorf("view-only answer = %d %v", code, out)
	}
	// An answered one is no longer the view-only device's to count
	jt.agent.jobs.closeAsk("Q1", "w1:pa", "")
	if view := jt.asks("view"); len(view) != 0 {
		t.Errorf("answered for view %v", view)
	}
	// No ledger on this server
	jt.agent.jobs = nil
	for _, c := range []struct{ as, method, path string }{
		{"full", http.MethodGet, "/api/mux/asks"},
		{"socket", http.MethodPost, "/api/mux/asks"},
		{"full", http.MethodPost, "/api/mux/asks/Q1/answer"},
	} {
		if code, out := jt.do(c.as, c.method, c.path, map[string]any{"choice": 1}); code != http.StatusServiceUnavailable || out["code"] != "jobs_unavailable" {
			t.Errorf("%s %s = %d %v", c.method, c.path, code, out)
		}
	}
}

func TestAskAddRefusals(t *testing.T) {
	jt := newAsksTest(t)
	for name, c := range map[string]struct {
		body any
		code int
		want string
	}{
		"empty":     {map[string]any{"pane": "w1:pa", "text": " "}, http.StatusBadRequest, "ask_invalid"},
		"choices":   {map[string]any{"pane": "w1:pa", "text": "q", "choices": []string{"a", "a"}}, http.StatusBadRequest, "ask_invalid"},
		"job id":    {map[string]any{"pane": "w1:pa", "text": "q", "job": "../x"}, http.StatusBadRequest, "ask_invalid"},
		"no job":    {map[string]any{"pane": "w1:pa", "text": "q", "job": "abcdef0123456789"}, http.StatusBadRequest, "ask_invalid"},
		"no agent":  {map[string]any{"pane": "w9:zz", "text": "q"}, http.StatusConflict, "job_no_agent"},
		"too large": {`{"text":"` + strings.Repeat("x", askBody) + `"}`, http.StatusRequestEntityTooLarge, "too_large"},
		"not JSON":  {`{`, http.StatusBadRequest, ""},
	} {
		if code, out := jt.do("socket", http.MethodPost, "/api/mux/asks", c.body); code != c.code || (c.want != "" && out["code"] != c.want) {
			t.Errorf("%s = %d %v", name, code, out)
		}
	}
	for range maxOpenAsksPerPane {
		jt.addAsk(map[string]any{"text": "q"})
	}
	if code, out := jt.do("socket", http.MethodPost, "/api/mux/asks", map[string]any{"pane": "w1:pa", "text": "q"}); code != http.StatusConflict || out["code"] != "too_many_asks" {
		t.Errorf("21st = %d %v", code, out)
	}
	// A question of a job shows the job's title
	j := jt.create(map[string]any{"title": "Parser", "createdBy": "w1:pa"})
	jt.agent.jobs.closeAsk("Q1", "w1:pa", "")
	q := jt.addAsk(map[string]any{"text": "q", "job": j["id"]})
	if q["job"] != j["id"] || q["jobTitle"] != "Parser" {
		t.Errorf("job ask %v", q)
	}
}

func TestAskAnswerFromPWA(t *testing.T) {
	jt := newAsksTest(t)
	logs := captureLog(t)
	jt.addAsk(map[string]any{"text": "Which way?", "choices": []string{"Left", "Right"}})
	jt.addAsk(map[string]any{"text": "Name it"})

	for name, c := range map[string]struct {
		id   string
		body map[string]any
		code int
		want string
	}{
		"both":      {"Q1", map[string]any{"choice": 1, "text": "x"}, http.StatusBadRequest, "ask_invalid"},
		"neither":   {"Q1", map[string]any{}, http.StatusBadRequest, "ask_invalid"},
		"choice 3":  {"Q1", map[string]any{"choice": 3}, http.StatusBadRequest, "ask_invalid"},
		"choice 0":  {"Q1", map[string]any{"choice": 0}, http.StatusBadRequest, "ask_invalid"},
		"empty":     {"Q2", map[string]any{"text": " \x07"}, http.StatusBadRequest, "ask_invalid"},
		"too long":  {"Q2", map[string]any{"text": strings.Repeat("x", maxAskAnswer+1)}, http.StatusBadRequest, "ask_invalid"},
		"bad id":    {"q1", map[string]any{"choice": 1}, http.StatusNotFound, "ask_not_found"},
		"missing":   {"Q9", map[string]any{"choice": 1}, http.StatusNotFound, "ask_not_found"},
		"stale":     {"Q1", map[string]any{"choice": 1, "updated": "2026-01-01T00:00:00Z"}, http.StatusConflict, "ask_conflict"},
		"too large": {"Q1", map[string]any{"text": strings.Repeat("x", askBody)}, http.StatusRequestEntityTooLarge, "too_large"},
	} {
		if code, out := jt.answer(c.id, c.body); code != c.code || out["code"] != c.want {
			t.Errorf("%s = %d %v", name, code, out)
		}
	}
	if code, _ := jt.do("full", http.MethodPost, "/api/mux/asks/Q1/answer", `{`); code != http.StatusBadRequest {
		t.Errorf("not JSON = %d", code)
	}
	if code, _ := jt.do("full", http.MethodGet, "/api/mux/asks/Q1/answer", nil); code != http.StatusMethodNotAllowed {
		t.Errorf("GET = %d", code)
	}
	if len(jt.f.pasted) != 0 {
		t.Fatalf("pasted on a refusal %q", jt.f.pasted)
	}

	code, out := jt.answer("Q1", map[string]any{"choice": 2})
	if code != http.StatusOK || out["queued"] != false || out["recorded"] != true || out["delivered"] != true {
		t.Fatalf("choice = %d %v", code, out)
	}
	if q := out["ask"].(map[string]any); q["state"] != "answered" || q["answeredBy"] != "pwa" || q["answer"] != "Right" || q["choice"] != 2.0 ||
		q["delivery"] != "delivered" || q["answeredVia"] != "pwa" || q["delivering"] != nil {
		t.Errorf("answered %v", q)
	}
	code, out = jt.answer("Q2", map[string]any{"text": " parse-v2\t(final) "})
	if code != http.StatusOK {
		t.Fatalf("text = %d %v", code, out)
	}
	want := []string{"Q1 answered in the PWA (choice 2): Right", "Q2 answered in the PWA: parse-v2\t(final)"}
	if strings.Join(jt.f.pasted, "|") != strings.Join(want, "|") {
		t.Errorf("pasted %q", jt.f.pasted)
	}
	if code, out := jt.answer("Q1", map[string]any{"choice": 1}); code != http.StatusConflict || out["code"] != "ask_closed" {
		t.Errorf("twice = %d %v", code, out)
	}
	text := logs.String()
	if !strings.Contains(text, `audit: ask_answered ask="Q1" by="session:s"`) || !strings.Contains(text, `audit: ask_delivered ask="Q1" pane="w1:pa" by="route"`) ||
		strings.Contains(text, "parse-v2") || strings.Contains(text, "Right") {
		t.Errorf("audit:\n%s", text)
	}
}

// deliverLater has the deliverer run as if its backoff were over.
func (jt *jobsTest) deliverLater(after time.Duration) {
	jt.t.Helper()
	jt.agent.jobs.now = func() time.Time { return time.Now().Add(after) }
	jt.agent.deliverDue(jt.t.Context())
}

// A draft in the orchestrator's box, a dialog: the answer is recorded all
// the same, its delivery pending; the deliverer types it once the box is
// clear and the backoff over.
func TestAskAnswerRefusedSend(t *testing.T) {
	jt := newAsksTest(t)
	logs := captureLog(t)
	jt.addAsk(map[string]any{"text": "q"})
	jt.f.mu.Lock()
	jt.f.screen = boxScreen("half typed")
	jt.f.mu.Unlock()
	code, out := jt.answer("Q1", map[string]any{"text": "yes"})
	if code != http.StatusOK || out["recorded"] != true || out["delivered"] != false {
		t.Fatalf("draft = %d %v", code, out)
	}
	q, _ := jt.agent.jobs.askByID("Q1")
	if q.State != askAnswered || q.Delivery != deliveryPending || q.DeliveryTries != 1 || q.DeliveryError != "input_has_draft" ||
		q.Delivering != nil || q.DeliveryNext.IsZero() || len(jt.f.pasted) != 0 {
		t.Fatalf("after a draft %+v %q", q, jt.f.pasted)
	}
	// Not before the backoff, nor while the draft stays
	jt.agent.deliverDue(t.Context())
	if q2, _ := jt.agent.jobs.askByID("Q1"); q2.DeliveryTries != 1 || len(jt.f.pasted) != 0 {
		t.Fatalf("before the backoff %+v", q2)
	}
	jt.deliverLater(2 * time.Minute)
	if q2, _ := jt.agent.jobs.askByID("Q1"); q2.DeliveryTries != 2 || q2.Delivery != deliveryPending || len(jt.f.pasted) != 0 {
		t.Fatalf("draft still there %+v", q2)
	}
	jt.f.mu.Lock()
	jt.f.screen = boxScreen("")
	jt.f.mu.Unlock()
	jt.deliverLater(10 * time.Minute)
	if q2, _ := jt.agent.jobs.askByID("Q1"); q2.Delivery != deliveryDone || q2.Delivering != nil || len(jt.f.pasted) != 1 || jt.f.pasted[0] != "Q1 answered in the PWA: yes" {
		t.Fatalf("delivered %+v %q", q2, jt.f.pasted)
	}
	if !strings.Contains(logs.String(), `audit: ask_delivered ask="Q1" pane="w1:pa" by="deliverer"`) {
		t.Errorf("audit:\n%s", logs)
	}
	// Delivered once: the deliverer never types it again
	jt.deliverLater(30 * time.Minute)
	if len(jt.f.pasted) != 1 {
		t.Errorf("typed twice %q", jt.f.pasted)
	}
}

// The deliverer waits while the agent works, spending no try; a backend
// that cannot be read, or an agent lookup the server lacks, spends one.
func TestAskDeliverWaitsForRest(t *testing.T) {
	jt := newAsksTest(t)
	captureLog(t)
	jt.addAsk(map[string]any{"text": "q"})
	loc := jt.agent.loc
	jt.agent.loc = nil
	if code, out := jt.answer("Q1", map[string]any{"text": "yes"}); code != http.StatusOK || out["delivered"] != false {
		t.Fatalf("no lookup = %d %v", code, out)
	}
	jt.agent.loc = loc
	if q, _ := jt.agent.jobs.askByID("Q1"); q.DeliveryTries != 1 || q.DeliveryError != "ask_no_agent" {
		t.Fatalf("no lookup %+v", q)
	}
	setPaneStatus(jt.f, "working")
	for range 3 {
		jt.deliverLater(time.Hour)
	}
	if q, _ := jt.agent.jobs.askByID("Q1"); q.DeliveryTries != 1 || q.Delivery != deliveryPending || len(jt.f.pasted) != 0 {
		t.Fatalf("while working %+v %q", q, jt.f.pasted)
	}
	setPaneStatus(jt.f, "idle")
	jt.deliverLater(time.Hour)
	if q, _ := jt.agent.jobs.askByID("Q1"); q.Delivery != deliveryDone || len(jt.f.pasted) != 1 {
		t.Fatalf("at rest %+v %q", q, jt.f.pasted)
	}
	// A turn that started since the deliverer looked: nothing pasted into
	// its queue, no try spent; the route still queues
	jt.addAsk(map[string]any{"text": "q2"})
	jt.f.mu.Lock()
	jt.f.session.Status = "working"
	jt.f.mu.Unlock()
	if code, out := jt.answer("Q2", map[string]any{"text": "no"}); code != http.StatusOK || out["queued"] != true {
		t.Fatalf("route while working = %d %v", code, out)
	}
	q3 := jt.addAsk(map[string]any{"text": "q3"})
	if _, err := jt.agent.jobs.answerAsk("Q3", q3["updated"].(string), "later", 0, "", "pwa"); err != nil {
		t.Fatal(err)
	}
	jt.deliverLater(2 * time.Hour)
	if q, _ := jt.agent.jobs.askByID("Q3"); q.Delivery != deliveryPending || q.DeliveryTries != 0 || len(jt.f.pasted) != 2 {
		t.Fatalf("deliverer while working %+v %q", q, jt.f.pasted)
	}
	// Working with a draft in its box: busy, not a draft that spends a try
	jt.f.mu.Lock()
	jt.f.screen = boxScreen("half typed")
	jt.f.mu.Unlock()
	jt.deliverLater(3 * time.Hour)
	if q, _ := jt.agent.jobs.askByID("Q3"); q.DeliveryTries != 0 || q.DeliveryError != "" || len(jt.f.pasted) != 2 {
		t.Fatalf("draft while working %+v %q", q, jt.f.pasted)
	}
	// At rest when the send starts, working at the read right before the
	// paste: nothing pasted, no try spent
	jt.f.mu.Lock()
	jt.f.screen = boxScreen("")
	idle := jt.f.session
	idle.Status = "idle"
	busy := idle
	busy.Status = "working"
	jt.f.session = idle
	jt.f.sessions = []AgentSession{idle, idle, busy}
	jt.f.mu.Unlock()
	jt.deliverLater(4 * time.Hour)
	if q, _ := jt.agent.jobs.askByID("Q3"); q.Delivery != deliveryPending || q.DeliveryTries != 0 || len(jt.f.pasted) != 2 {
		t.Fatalf("working before the paste %+v %q", q, jt.f.pasted)
	}
}

// A body whose rest after the JSON value is over the limit is too large, not
// an invalid one.
func TestAskBodyOversizeRest(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/mux/asks/Q1/dismiss", strings.NewReader(`{}`+strings.Repeat(" ", askBody+16)))
	rec := httptest.NewRecorder()
	var body struct{}
	if decodeAskBody(rec, req, &body) || rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("oversize rest = %d %s", rec.Code, rec.Body)
	}
}

// After askDeliverTries failed tries the ask is undeliverable: the PWA
// still lists it with delivery=1, the deliverer stops.
func TestAskDeliverGivesUp(t *testing.T) {
	jt := newAsksTest(t)
	logs := captureLog(t)
	jt.addAsk(map[string]any{"text": "q"})
	snap := jt.f.snap
	jt.f.snap = Snapshot{Backend: snap.Backend}
	if code, out := jt.answer("Q1", map[string]any{"text": "yes"}); code != http.StatusOK || out["delivered"] != false {
		t.Fatalf("gone = %d %v", code, out)
	}
	for i := 2; i <= askDeliverTries+2; i++ {
		jt.deliverLater(time.Duration(i) * time.Hour)
	}
	q, _ := jt.agent.jobs.askByID("Q1")
	if q.Delivery != deliveryUndeliverable || q.DeliveryTries != askDeliverTries || q.DeliveryError != "ask_no_agent" || !q.DeliveryNext.IsZero() {
		t.Fatalf("given up %+v", q)
	}
	if !strings.Contains(logs.String(), `audit: ask_undeliverable ask="Q1" pane="w1:pa" code="ask_no_agent"`) {
		t.Errorf("audit:\n%s", logs)
	}
	code, out := jt.do("full", http.MethodGet, "/api/mux/asks?state=open&delivery=1", nil)
	if list := out["asks"].([]any); code != http.StatusOK || len(list) != 1 || list[0].(map[string]any)["delivery"] != "undeliverable" {
		t.Errorf("delivery list = %d %v", code, out)
	}
	if code, out := jt.do("full", http.MethodGet, "/api/mux/asks?state=open", nil); code != http.StatusOK || len(out["asks"].([]any)) != 0 {
		t.Errorf("open list = %d %v", code, out)
	}
	// The agent comes back and names itself: tried again
	jt.f.snap = snap
	if code, _ := jt.do("socket", http.MethodGet, "/api/mux/asks?pane=w1:pa", nil); code != http.StatusOK {
		t.Fatal(code)
	}
	if q, _ := jt.agent.jobs.askByID("Q1"); q.Delivery != deliveryPending || q.DeliveryTries != 0 {
		t.Errorf("after the repin %+v", q)
	}
	jt.deliverLater(time.Hour)
	if len(jt.f.pasted) != 1 {
		t.Errorf("pasted %q", jt.f.pasted)
	}
	// Reported by wait --mine before it was delivered: no longer listed
	jt.addAsk(map[string]any{"text": "q2"})
	jt.f.snap = Snapshot{Backend: snap.Backend}
	jt.answer("Q2", map[string]any{"text": "no"})
	jt.f.snap = snap
	if code, _ := jt.do("socket", http.MethodPost, "/api/mux/asks/Q2/reported", map[string]any{"pane": "w1:pa"}); code != http.StatusOK {
		t.Fatal(code)
	}
	jt.deliverLater(3 * time.Hour)
	if len(jt.f.pasted) != 1 {
		t.Errorf("a reported answer typed %q", jt.f.pasted)
	}
}

// Another agent at the orchestrator's pane never gets its answers: they
// wait until the orchestrator there names itself again (any ask command
// repins), and only then go.
func TestAskAnswerOtherAgent(t *testing.T) {
	jt := newAsksTest(t)
	captureLog(t)
	jt.addAsk(map[string]any{"text": "q"})
	jt.addAsk(map[string]any{"text": "q2"})
	jt.f.mu.Lock()
	jt.f.session.PID = 4242
	jt.f.mu.Unlock()
	if code, out := jt.answer("Q1", map[string]any{"text": "yes"}); code != http.StatusOK || out["delivered"] != false {
		t.Errorf("another agent = %d %v", code, out)
	}
	if q, _ := jt.agent.jobs.askByID("Q1"); q.DeliveryError != "ask_no_agent" {
		t.Errorf("another agent %+v", q)
	}
	if l := jt.asks("full")[1]["live"].(map[string]any); l["status"] != "gone" {
		t.Errorf("live %v", l)
	}
	jt.deliverLater(time.Hour)
	if len(jt.f.pasted) != 0 {
		t.Fatalf("pasted %q", jt.f.pasted)
	}
	// ask list from the new agent's pane gives it the asks, open or still
	// to deliver
	if code, _ := jt.do("socket", http.MethodGet, "/api/mux/asks?pane=w1:pa", nil); code != http.StatusOK {
		t.Fatal(code)
	}
	for _, id := range []string{"Q1", "Q2"} {
		if q, _ := jt.agent.jobs.askByID(id); q.Agent.PID != 4242 {
			t.Errorf("%s not repinned %+v", id, q.Agent)
		}
	}
	jt.deliverLater(2 * time.Hour)
	if len(jt.f.pasted) != 1 || jt.f.pasted[0] != "Q1 answered in the PWA: yes" {
		t.Errorf("after repin %q", jt.f.pasted)
	}
	// A list naming a pane without an agent still lists
	if code, out := jt.do("socket", http.MethodGet, "/api/mux/asks?pane=w9:zz", nil); code != http.StatusOK {
		t.Errorf("list from no agent = %d %v", code, out)
	}
}

func TestAskCloseAndReported(t *testing.T) {
	jt := newAsksTest(t)
	logs := captureLog(t)
	jt.addAsk(map[string]any{"text": "q1"})
	jt.addAsk(map[string]any{"text": "q2"})
	jt.addAsk(map[string]any{"text": "q3"})
	closePath := "/api/mux/asks/Q1/close"
	for name, c := range map[string]struct {
		path string
		body any
		code int
		want string
	}{
		"bad id":    {"/api/mux/asks/x/close", map[string]any{"pane": "w1:pa"}, http.StatusNotFound, "ask_not_found"},
		"long":      {closePath, map[string]any{"pane": "w1:pa", "answer": strings.Repeat("x", maxAskAnswer+1)}, http.StatusBadRequest, "ask_invalid"},
		"no agent":  {closePath, map[string]any{"pane": "w9:zz"}, http.StatusConflict, "job_no_agent"},
		"not JSON":  {closePath, `{`, http.StatusBadRequest, ""},
		"r bad id":  {"/api/mux/asks/x/reported", map[string]any{"pane": "w1:pa"}, http.StatusNotFound, "ask_not_found"},
		"r agent":   {"/api/mux/asks/Q1/reported", map[string]any{"pane": "w9:zz"}, http.StatusConflict, "job_no_agent"},
		"r open":    {"/api/mux/asks/Q1/reported", map[string]any{"pane": "w1:pa"}, http.StatusBadRequest, "ask_invalid"},
		"r missing": {"/api/mux/asks/Q9/reported", map[string]any{"pane": "w1:pa"}, http.StatusNotFound, "ask_not_found"},
	} {
		if code, out := jt.do("socket", http.MethodPost, c.path, c.body); code != c.code || (c.want != "" && out["code"] != c.want) {
			t.Errorf("%s = %d %v", name, code, out)
		}
	}
	code, out := jt.do("socket", http.MethodPost, closePath, map[string]any{"pane": "w1:pa", "answer": "left, in the tab"})
	if q := out["ask"].(map[string]any); code != http.StatusOK || q["answeredBy"] != "agent" || q["answer"] != "left, in the tab" {
		t.Errorf("close = %d %v", code, out)
	}
	code, out = jt.do("socket", http.MethodPost, closePath, map[string]any{"pane": "w1:pa"})
	if code != http.StatusConflict || out["code"] != "ask_closed" || out["ask"].(map[string]any)["answer"] != "left, in the tab" {
		t.Errorf("close twice = %d %v", code, out)
	}
	if !strings.Contains(logs.String(), `audit: ask_closed ask="Q1" pane="w1:pa" peer_pid="0"`) {
		t.Errorf("audit:\n%s", logs.String())
	}
	// Not while an answer from the PWA is on its way, nor two answers
	release, _ := jt.agent.asking.take("Q2")
	if code, out := jt.do("socket", http.MethodPost, "/api/mux/asks/Q2/close", map[string]any{"pane": "w1:pa"}); code != http.StatusConflict || out["code"] != "ask_busy" {
		t.Errorf("close while sending = %d %v", code, out)
	}
	if code, out := jt.answer("Q2", map[string]any{"text": "x"}); code != http.StatusConflict || out["code"] != "ask_busy" {
		t.Errorf("answer while sending = %d %v", code, out)
	}
	release()
	if _, ok := jt.agent.asking.take("Q2"); !ok {
		t.Error("not released")
	}
	jt.agent.asking = askReservations{}
	// Reported: an answer from the PWA, by the pane that asked
	if code, _ := jt.answer("Q2", map[string]any{"text": "x"}); code != http.StatusOK {
		t.Fatal(code)
	}
	if code, out := jt.do("socket", http.MethodPost, "/api/mux/asks/Q2/reported", map[string]any{"pane": "w1:pa"}); code != http.StatusOK || out["ok"] != true {
		t.Errorf("reported = %d %v", code, out)
	}
	if q, _ := jt.agent.jobs.askByID("Q2"); !q.Reported {
		t.Error("not reported")
	}
}

// An answer that cannot be recorded (a newer Termote's file now) is never
// typed: recorded first, or nothing.
func TestAskAnswerNotRecorded(t *testing.T) {
	jt := newAsksTest(t)
	captureLog(t)
	q := jt.addAsk(map[string]any{"text": "q"})
	b, _ := os.ReadFile(filepath.Join(jt.dir, jobsFile))
	os.WriteFile(filepath.Join(jt.dir, jobsFile), bytes.Replace(b, []byte(`"v":1`), []byte(`"v":99`), 1), 0o600)
	code, out := jt.do("full", http.MethodPost, "/api/mux/asks/Q1/answer", map[string]any{"text": "yes", "updated": q["updated"]})
	if code != http.StatusConflict || out["code"] != "newer_format" {
		t.Errorf("not recorded = %d %v", code, out)
	}
	if len(jt.f.pasted) != 0 {
		t.Errorf("pasted %q", jt.f.pasted)
	}
	// A newer file is read: its asks are read-only
	code, out = jt.do("full", http.MethodGet, "/api/mux/asks", nil)
	if code != http.StatusOK || out["readOnly"] != true {
		t.Errorf("list = %d %v", code, out)
	}
	// The add fails at its repin, the close too
	if code, out := jt.do("socket", http.MethodPost, "/api/mux/asks", map[string]any{"pane": "w1:pa", "text": "q"}); code != http.StatusConflict || out["code"] != "newer_format" {
		t.Errorf("add to newer = %d %v", code, out)
	}
}

func TestAskMessageAndErrors(t *testing.T) {
	for _, c := range []struct {
		q    ask
		want string
	}{
		{ask{ID: "Q3", State: askAnswered, Answer: "a\nb"}, "Q3 answered in the PWA: a\nb"},
		{ask{ID: "Q3", State: askAnswered, Answer: "B", Choice: 2}, "Q3 answered in the PWA (choice 2): B"},
		{ask{ID: "Q3", State: askAnswered, Answer: "B", AnsweredVia: "cli"}, "Q3 answered over the CLI: B"},
		{ask{ID: "Q3", State: askDismissed}, "Q3 dismissed in the PWA: the user chose not to answer it; do not ask it again"},
		// A review's answer is never in the line: ask close prints it
		{ask{ID: "Q4", State: askAnswered, Kind: askReview, Choice: 1, Answer: "Approve"}, "Q4 was answered in the PWA; run termote agents ask close Q4"},
		{ask{ID: "Q4", State: askAnswered, Kind: askReview, Choice: 2, Answer: "Request changes", Note: "fix 2"}, "Q4 was answered in the PWA; run termote agents ask close Q4"},
		{ask{ID: "Q4", State: askAnswered, Kind: askReview, Choice: 2, AnsweredVia: "cli"}, "Q4 was answered over the CLI; run termote agents ask close Q4"},
	} {
		if got := askDeliveryMessage(c.q); got != c.want {
			t.Errorf("%+v = %q, want %q", c.q, got, c.want)
		}
	}
	for _, c := range []struct {
		q    ask
		want string
	}{
		{ask{Choice: 1}, "approved"},
		{ask{Choice: 1, Note: "ok"}, "approved: ok"},
		{ask{Choice: 2, Note: "fix 2"}, "changes requested: fix 2"},
	} {
		if got := reviewVerdict(c.q); got != c.want {
			t.Errorf("verdict %+v = %q, want %q", c.q, got, c.want)
		}
	}
	if askAgentErr(nil) != errAskNoAgent || askAgentErr(errTargetChanged) != errAskNoAgent || askAgentErr(errAgentUnsupported) != errAskNoAgent {
		t.Error("no agent")
	}
	other := errors.New("x")
	if askAgentErr(other) != other {
		t.Error("other")
	}
	if deliveryErrorCode(errAskNoAgent) != "ask_no_agent" || deliveryErrorCode(errDialogOpen) != "input_not_ready" || deliveryErrorCode(other) != "agent_unavailable" {
		t.Error("codes")
	}
}

// A cross-site read of the questions is refused.
func TestAskRoutesCrossSite(t *testing.T) {
	jt := newAsksTest(t)
	req := httptest.NewRequest(http.MethodGet, "/api/mux/asks", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	if rec := serve(jt.mux, req); rec.Code != http.StatusForbidden {
		t.Errorf("cross-site = %d", rec.Code)
	}
}

// Another Termote's Machines lists the questions and answers one from a
// browser there only: its CLI, Basic auth or an older Termote that names
// no origin is refused before the question is touched.
func TestAskAnswerOverBridge(t *testing.T) {
	jt := newAsksTest(t)
	logs := captureLog(t)
	jt.addAsk(map[string]any{"text": "Which way?", "choices": []string{"Left", "Right"}})
	code, out := jt.do("bridge-view:password", http.MethodGet, "/api/mux/asks", nil)
	if code != http.StatusOK || out["readOnly"] != true {
		t.Fatalf("view list = %d %v", code, out)
	}
	for k := range out["asks"].([]any)[0].(map[string]any) {
		if k != "id" && k != "state" && k != "job" && k != "created" {
			t.Errorf("a view role over the bridge reads %s", k)
		}
	}
	answer := func(as, id string) (int, map[string]any) {
		q, _ := jt.agent.jobs.askByID(id)
		return jt.do(as, http.MethodPost, "/api/mux/asks/"+id+"/answer", map[string]any{"choice": 1, "updated": q.Updated.Format(time.RFC3339Nano)})
	}
	for _, as := range []string{"bridge-full:socket", "bridge-full:basic", "bridge-full:", "bridge"} {
		if code, out := answer(as, "Q1"); code != http.StatusForbidden || out["code"] != "ask_browser_only" {
			t.Errorf("%s answer = %d %v", as, code, out)
		}
	}
	if code, out := answer("bridge-view:password", "Q1"); code != http.StatusForbidden || out["code"] != "view_only" {
		t.Errorf("view answer = %d %v", code, out)
	}
	if len(jt.f.pasted) != 0 {
		t.Fatalf("pasted on a refusal %q", jt.f.pasted)
	}
	if q, _ := jt.agent.jobs.askByID("Q1"); q.State != askOpen {
		t.Fatalf("refused answers changed the question: %+v", q)
	}
	for i, origin := range []string{"password", "device", "none"} {
		id := "Q1"
		if i > 0 {
			id = jt.addAsk(map[string]any{"text": "Again?", "choices": []string{"Yes", "No"}})["id"].(string)
		}
		if code, out := answer("bridge-full:"+origin, id); code != http.StatusOK || out["recorded"] != true {
			t.Fatalf("%s answer = %d %v", origin, code, out)
		}
		if want := `audit: ask_answered ask="` + id + `" by="machine" via="machine:` + origin + `"`; !strings.Contains(logs.String(), want) {
			t.Errorf("no %q in\n%s", want, logs)
		}
	}
	if len(jt.f.pasted) != 3 {
		t.Errorf("pasted %q", jt.f.pasted)
	}
}

func (jt *jobsTest) dismiss(as, id string, body map[string]any) (int, map[string]any) {
	jt.t.Helper()
	if body["updated"] == nil {
		q, _ := jt.agent.jobs.askByID(id)
		body["updated"] = q.Updated.Format(time.RFC3339Nano)
	}
	return jt.do(as, http.MethodPost, "/api/mux/asks/"+id+"/dismiss", body)
}

// The user dismisses an open question in the PWA: the orchestrator is told
// as for an answer, the audit line names who and never the text.
func TestAskDismissFromPWA(t *testing.T) {
	jt := newAsksTest(t)
	logs := captureLog(t)
	jt.addAsk(map[string]any{"text": "Which secret way?", "choices": []string{"Left", "Right"}})
	jt.addAsk(map[string]any{"text": "q2"})

	for name, c := range map[string]struct {
		as, id string
		body   any
		code   int
		want   string
	}{
		"view":      {"view", "Q1", map[string]any{"updated": "x"}, http.StatusForbidden, ""},
		"bad id":    {"full", "q1", map[string]any{"updated": "x"}, http.StatusNotFound, "ask_not_found"},
		"missing":   {"full", "Q9", map[string]any{"updated": "x"}, http.StatusNotFound, "ask_not_found"},
		"stale":     {"full", "Q1", map[string]any{"updated": "2026-01-01T00:00:00Z"}, http.StatusConflict, "ask_conflict"},
		"too large": {"full", "Q1", map[string]any{"updated": strings.Repeat("x", askBody)}, http.StatusRequestEntityTooLarge, "too_large"},
		"not JSON":  {"full", "Q1", `{`, http.StatusBadRequest, ""},
	} {
		if code, out := jt.do(c.as, http.MethodPost, "/api/mux/asks/"+c.id+"/dismiss", c.body); code != c.code || (c.want != "" && out["code"] != c.want) {
			t.Errorf("%s = %d %v", name, code, out)
		}
	}
	// A view-only device is refused before its body is read
	if code, out := jt.do("view", http.MethodPost, "/api/mux/asks/Q1/dismiss", `{`); code != http.StatusForbidden || out["code"] != "view_only" {
		t.Errorf("view-only, bad body = %d %v", code, out)
	}
	if code, _ := jt.do("full", http.MethodGet, "/api/mux/asks/Q1/dismiss", nil); code != http.StatusMethodNotAllowed {
		t.Errorf("GET = %d", code)
	}
	// Not while an answer or a close of it is in flight
	release, _ := jt.agent.asking.take("Q1")
	if code, out := jt.dismiss("full", "Q1", map[string]any{}); code != http.StatusConflict || out["code"] != "ask_busy" {
		t.Errorf("dismiss while busy = %d %v", code, out)
	}
	release()
	if q, _ := jt.agent.jobs.askByID("Q1"); q.State != askOpen {
		t.Fatalf("refusals changed it: %+v", q)
	}

	code, out := jt.dismiss("full", "Q1", map[string]any{})
	if code != http.StatusOK {
		t.Fatalf("dismiss = %d %v", code, out)
	}
	if q := out["ask"].(map[string]any); q["state"] != "dismissed" || q["answeredBy"] != "pwa" || q["answer"] != nil || q["live"] != nil {
		t.Errorf("dismissed %v", q)
	}
	if code, out := jt.dismiss("full", "Q1", map[string]any{}); code != http.StatusConflict || out["code"] != "ask_closed" || out["ask"].(map[string]any)["state"] != "dismissed" {
		t.Errorf("twice = %d %v", code, out)
	}
	if code, out := jt.answer("Q1", map[string]any{"choice": 1}); code != http.StatusConflict || out["code"] != "ask_closed" {
		t.Errorf("answer a dismissed one = %d %v", code, out)
	}
	// The local socket dismisses one too, as it answers
	if code, out := jt.dismiss("socket", "Q2", map[string]any{}); code != http.StatusOK || out["ask"].(map[string]any)["state"] != "dismissed" {
		t.Errorf("socket = %d %v", code, out)
	}
	want := []string{"Q1 dismissed in the PWA: the user chose not to answer it; do not ask it again",
		"Q2 dismissed over the CLI: the user chose not to answer it; do not ask it again"}
	if strings.Join(jt.f.pasted, "|") != strings.Join(want, "|") {
		t.Errorf("typed into the pane %q", jt.f.pasted)
	}
	text := logs.String()
	if !strings.Contains(text, `audit: ask_dismissed ask="Q1" by="session:s"`) || !strings.Contains(text, `audit: ask_dismissed ask="Q2" by="socket" via="none"`) ||
		strings.Contains(text, "secret") {
		t.Errorf("audit:\n%s", text)
	}
	// A view-only device no longer counts it
	if view := jt.asks("view"); len(view) != 0 {
		t.Errorf("dismissed for view %v", view)
	}
	// reported: wait --mine tells the orchestrator once
	if code, out := jt.do("socket", http.MethodPost, "/api/mux/asks/Q1/reported", map[string]any{"pane": "w1:pa"}); code != http.StatusOK || out["ok"] != true {
		t.Errorf("reported = %d %v", code, out)
	}
	if q, _ := jt.agent.jobs.askByID("Q1"); !q.Reported {
		t.Error("not reported")
	}
	// No ledger on this server
	jt.agent.jobs = nil
	if code, out := jt.do("full", http.MethodPost, "/api/mux/asks/Q1/dismiss", map[string]any{"updated": "x"}); code != http.StatusServiceUnavailable || out["code"] != "jobs_unavailable" {
		t.Errorf("no ledger = %d %v", code, out)
	}
}

// Over the bridge only a browser of the other Termote dismisses one.
func TestAskDismissOverBridge(t *testing.T) {
	jt := newAsksTest(t)
	logs := captureLog(t)
	jt.addAsk(map[string]any{"text": "q"})
	for _, as := range []string{"bridge-full:socket", "bridge-full:basic", "bridge-full:", "bridge"} {
		if code, out := jt.dismiss(as, "Q1", map[string]any{}); code != http.StatusForbidden || out["code"] != "ask_browser_only" {
			t.Errorf("%s dismiss = %d %v", as, code, out)
		}
	}
	if code, out := jt.dismiss("bridge-view:password", "Q1", map[string]any{}); code != http.StatusForbidden || out["code"] != "view_only" {
		t.Errorf("view dismiss = %d %v", code, out)
	}
	if q, _ := jt.agent.jobs.askByID("Q1"); q.State != askOpen {
		t.Fatalf("refusals changed it: %+v", q)
	}
	if code, out := jt.dismiss("bridge-full:password", "Q1", map[string]any{}); code != http.StatusOK {
		t.Fatalf("browser dismiss = %d %v", code, out)
	}
	if want := `audit: ask_dismissed ask="Q1" by="machine" via="machine:password"`; !strings.Contains(logs.String(), want) {
		t.Errorf("no %q in\n%s", want, logs)
	}
}

// A cross-site dismissal is refused by the write guard.
func TestAskDismissCrossSite(t *testing.T) {
	jt := newAsksTest(t)
	jt.addAsk(map[string]any{"text": "q"})
	q, _ := jt.agent.jobs.askByID("Q1")
	req := httptest.NewRequest(http.MethodPost, "/api/mux/asks/Q1/dismiss", strings.NewReader(`{"updated":"`+q.Updated.Format(time.RFC3339Nano)+`"}`))
	req.Host = "localhost:7680"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	req.Header.Set("Origin", "https://evil.example")
	if rec := serve(writeGuard(parseAllowedHosts("", false), jt.mux), req); rec.Code != http.StatusForbidden {
		t.Errorf("cross-site = %d", rec.Code)
	}
	if q, _ := jt.agent.jobs.askByID("Q1"); q.State != askOpen {
		t.Errorf("cross-site dismissed it: %+v", q)
	}
}

// ?state=open answers the open asks alone, as the PWA reads them; without
// it a full client still gets every ask (termote agents ask list --all and
// wait --mine read the closed ones), and any other state is refused.
func TestAskListOpenOnly(t *testing.T) {
	jt := newAsksTest(t)
	jt.addAsk(map[string]any{"text": "first"})
	jt.addAsk(map[string]any{"text": "second"})
	if code, out := jt.answer("Q1", map[string]any{"text": "yes"}); code != http.StatusOK {
		t.Fatalf("answer = %d %v", code, out)
	}
	if list := jt.asks("full"); len(list) != 2 {
		t.Errorf("every ask = %v", list)
	}
	code, out := jt.do("full", http.MethodGet, "/api/mux/asks?state=open", nil)
	list, _ := out["asks"].([]any)
	if code != http.StatusOK || len(list) != 1 || list[0].(map[string]any)["id"] != "Q2" {
		t.Errorf("open only = %d %v", code, out)
	}
	if code, out := jt.do("view", http.MethodGet, "/api/mux/asks?state=open", nil); code != http.StatusOK || len(out["asks"].([]any)) != 1 {
		t.Errorf("view-only open = %d %v", code, out)
	}
	if code, out := jt.do("full", http.MethodGet, "/api/mux/asks?state=answered", nil); code != http.StatusBadRequest || out["code"] != "ask_invalid" {
		t.Errorf("other state = %d %v", code, out)
	}
}

// An ask in an error carries no claim, as every other answer; a body with a
// second JSON value is refused; a ledger with no review is the base format.
func TestAskErrorsAndBodies(t *testing.T) {
	jt := newAsksTest(t)
	captureLog(t)
	q := jt.addAsk(map[string]any{"text": "q"})
	b, _ := os.ReadFile(filepath.Join(jt.dir, jobsFile))
	if !bytes.HasPrefix(b, []byte(`{"v":1,`)) {
		t.Errorf("file with no review: %.40s", b)
	}
	if _, err := jt.agent.jobs.answerAsk("Q1", q["updated"].(string), "yes", 0, "", "pwa"); err != nil {
		t.Fatal(err)
	}
	held, _ := jt.agent.jobs.askByID("Q1")
	if _, err := jt.agent.jobs.claimDelivery("Q1", held.Agent, askSelfClaim()); err != nil {
		t.Fatal(err)
	}
	code, out := jt.do("full", http.MethodPost, "/api/mux/asks/Q1/answer", map[string]any{"text": "no", "updated": q["updated"]})
	if code != http.StatusConflict || out["code"] != "ask_closed" {
		t.Fatalf("again = %d %v", code, out)
	}
	if _, ok := out["ask"].(map[string]any)["delivering"]; ok {
		t.Errorf("the claim in an error: %v", out)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/mux/asks/Q1/dismiss", strings.NewReader(`{"updated":"x"} {"updated":"y"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	var body struct {
		Updated string `json:"updated"`
	}
	if decodeAskBody(rec, req, &body) || rec.Code != http.StatusBadRequest {
		t.Errorf("two JSON values = %d", rec.Code)
	}
}
