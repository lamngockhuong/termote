package core

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestProxyTools(t *testing.T) {
	p, h := newTestProxy(t, nil)
	body := func(s string) *strings.Reader { return strings.NewReader(s) }
	if w := do(h, http.MethodGet, "/desktop/machines", nil, withToken()); w.Code != 503 || code(t, w) != "server_unsupported" {
		t.Fatalf("no backend: %d %s", w.Code, w.Body)
	}
	p.SetBackend(newFakeBackend(t, "serve"))
	var fail error
	var got []string
	note := func(s string) { got = append(got, s) }
	p.Tools = &ToolsAPI{
		Machines: func(context.Context) (MachineList, error) {
			note("list")
			return MachineList{Machines: []MachineStatus{{ID: "0123456789abcdef", Label: "Box", Status: "online"}}}, fail
		},
		ScanMachine: func(_ context.Context, a string) (MachineCheck, error) {
			note("scan " + a)
			return MachineCheck{Asked: true}, fail
		},
		CheckMachine: func(_ context.Context, c bool) (MachineCheck, error) {
			note("check " + map[bool]string{true: "cancel", false: ""}[c])
			return MachineCheck{}, fail
		},
		AddMachine: func(_ context.Context, l string) (MachineAdded, error) {
			note("add " + l)
			return MachineAdded{Added: true}, fail
		},
		RemoveMachine: func(_ context.Context, id string) (MachineRemoved, error) {
			note("remove " + id)
			return MachineRemoved{}, fail
		},
		EnableMachine: func(_ context.Context, id string, on bool) (MachineEnabled, error) {
			note(map[bool]string{true: "enable ", false: "disable "}[on] + id)
			return MachineEnabled{Enabled: on}, fail
		},
		UserKey: func(_ context.Context, c bool) (UserKey, error) {
			note("key " + map[bool]string{true: "create", false: "read"}[c])
			return UserKey{}, fail
		},
		MachineHosts: func(context.Context) (MachineHosts, error) {
			note("hosts")
			return MachineHosts{Hosts: []string{"pi"}}, fail
		},
		Logs: func(_ context.Context, w string, n int) (LogsAnswer, error) {
			note("logs " + w)
			return LogsAnswer{Text: "x"}, fail
		},
		CleanLogs: func(context.Context) (LogsCleaned, error) { note("clean"); return LogsCleaned{}, fail },
		Skills:    func(context.Context) (SkillsStatus, error) { note("skills"); return SkillsStatus{}, fail },
		ChangeSkill: func(_ context.Context, r SkillsRequest) (SkillsStatus, error) {
			note("skill " + r.Agent + " " + r.Action)
			return SkillsStatus{}, fail
		},
	}
	routes := []struct{ method, path, body, want string }{
		{http.MethodGet, "/desktop/machines", "", "list"},
		{http.MethodPost, "/desktop/machines/scan", `{"alias":"box"}`, "scan box"},
		{http.MethodPost, "/desktop/machines/check", `{}`, "check "},
		{http.MethodPost, "/desktop/machines/check", `{"cancel":true}`, "check cancel"},
		{http.MethodPost, "/desktop/machines/add", `{"label":"Box"}`, "add Box"},
		{http.MethodPost, "/desktop/machines/add", `{}`, "add "},
		{http.MethodPost, "/desktop/machines/remove", `{"id":"0123456789abcdef"}`, "remove 0123456789abcdef"},
		{http.MethodPost, "/desktop/machines/enabled", `{"id":"0123456789abcdef","enabled":false}`, "disable 0123456789abcdef"},
		{http.MethodPost, "/desktop/machines/enabled", `{"id":"0123456789abcdef","enabled":true}`, "enable 0123456789abcdef"},
		{http.MethodGet, "/desktop/machines/user-key", "", "key read"},
		{http.MethodPost, "/desktop/machines/user-key", `{}`, "key create"},
		{http.MethodGet, "/desktop/machines/hosts", "", "hosts"},
		{http.MethodGet, "/desktop/logs?which=all&lines=100", "", "logs all"},
		{http.MethodPost, "/desktop/logs/clean", `{}`, "clean"},
		{http.MethodGet, "/desktop/skills", "", "skills"},
		{http.MethodPost, "/desktop/skills", `{"agent":"claude","action":"install"}`, "skill claude install"},
	}
	for _, hdr := range []map[string]string{nil, {TokenHeader: "nope"}, withToken("Origin", "https://evil.example"), withToken("Sec-Fetch-Site", "cross-site")} {
		for _, r := range routes {
			if w := do(h, r.method, r.path, body(r.body), hdr); w.Code != 403 {
				t.Fatalf("%s %v: %d", r.path, hdr, w.Code)
			}
		}
	}
	if len(got) != 0 {
		t.Fatalf("ran without the token: %v", got)
	}
	for _, r := range routes {
		got = nil
		w := do(h, r.method, r.path, body(r.body), withToken())
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || len(got) != 1 || got[0] != r.want {
			t.Errorf("%s %s: %d %s %v", r.method, r.path, w.Code, w.Body, got)
		}
	}
	for path, method := range map[string]string{"/desktop/machines": http.MethodPost, "/desktop/machines/scan": http.MethodGet,
		"/desktop/logs": http.MethodPost, "/desktop/skills": http.MethodPut, "/desktop/machines/user-key": http.MethodDelete, "/desktop/machines/hosts": http.MethodPost} {
		if w := do(h, method, path, body(`{}`), withToken()); w.Code != 405 || w.Header().Get("Allow") == "" {
			t.Errorf("%s %s: %d", method, path, w.Code)
		}
	}
	got = nil
	for _, r := range []struct{ path, body string }{
		{"/desktop/machines/scan", ``},
		{"/desktop/machines/scan", `{}`},
		{"/desktop/machines/scan", `{"alias":"box","argv":["-o"]}`},
		{"/desktop/machines/scan", `{"alias":"` + strings.Repeat("a", machinesBodyMax) + `"}`},
		{"/desktop/machines/remove", `{}`},
		{"/desktop/machines/enabled", `{"enabled":true}`},
		{"/desktop/machines/enabled", `{"id":"0123456789abcdef"}`},
		{"/desktop/machines/add", `{"label":1}`},
	} {
		if w := do(h, http.MethodPost, r.path, body(r.body), withToken()); w.Code != 400 {
			t.Errorf("%s %.40q: %d", r.path, r.body, w.Code)
		}
	}
	for _, q := range []string{"which=clean", "lines=10", "lines=5000"} {
		if w := do(h, http.MethodGet, "/desktop/logs?"+q, nil, withToken()); w.Code != 400 {
			t.Errorf("logs %s: %d", q, w.Code)
		}
	}
	if len(got) != 0 {
		t.Fatalf("ran with a bad request: %v", got)
	}
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{&ErrBusy{Op: OpServer}, 409, "busy"},
		{errMachineNone, 409, "no_pending"},
		{errMachinesOld, 426, "old"},
		{&CLIRefusal{Message: "nope"}, 502, "cli_refused"},
	} {
		fail = tc.err
		for _, r := range routes {
			if w := do(h, r.method, r.path, body(r.body), withToken()); w.Code != tc.status || code(t, w) != tc.code {
				t.Errorf("%v %s: %d %s", tc.err, r.path, w.Code, w.Body)
			}
		}
	}
}
