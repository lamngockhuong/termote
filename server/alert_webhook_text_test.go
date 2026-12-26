package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestAlertWebhookTextLines(t *testing.T) {
	worked := int64(12 * 60_000)
	secs := int64(45_000)
	cases := []struct {
		m      webhookMessage
		en, vi string
	}{
		{webhookMessage{Kind: "blocked", Machine: "box", Workspace: "api", Tab: "main", Pane: "claude"},
			"box · api › main › claude: needs you", "box · api › main › claude: cần bạn"},
		{webhookMessage{Kind: "blocked", Machine: "box", Workspace: "api", Tab: "main", Agent: "codex", BlockKind: "permission"},
			"box · api › main › codex: asks for permission", "box · api › main › codex: xin quyền"},
		{webhookMessage{Kind: "blocked", Machine: "box", Tab: "main", BlockKind: "question"},
			"box · main: has a question", "box · main: có câu hỏi"},
		{webhookMessage{Kind: "blocked", Machine: "box", Tab: "main", BlockKind: "auth"},
			"box · main: needs you", "box · main: cần bạn"},
		{webhookMessage{Kind: "done", Machine: "box", Workspace: "api", Tab: "main", Pane: "claude", Worked: &worked},
			"box · api › main › claude: finished its turn (12 min)", "box · api › main › claude: đã xong lượt (12 phút)"},
		{webhookMessage{Kind: "done", Workspace: "api", Worked: &secs},
			"api: finished its turn (45 s)", "api: đã xong lượt (45 giây)"},
		{webhookMessage{Kind: "done", Machine: "box"},
			"box: finished its turn", "box: đã xong lượt"},
		{webhookMessage{Kind: "job_review", Machine: "box", JobID: "j", JobTitle: "Fix login"},
			`box · Job "Fix login": ready for review`, `box · Việc "Fix login": chờ bạn xem lại`},
		{webhookMessage{Kind: "job_ci_failed", Machine: "box", JobID: "j"},
			"box · Job: checks failed", "box · Việc: có check không đạt"},
		{webhookMessage{Kind: "job_merged", JobID: "j", JobTitle: "X"},
			`Job "X": pull requests merged`, `Việc "X": đã merge mọi pull request`},
		{webhookMessage{Kind: "job_pr_review", JobID: "j", JobTitle: "X"},
			`Job "X": new review on a pull request`, `Việc "X": pull request có review mới`},
		{webhookMessage{Kind: "job_dispatch_failed", Machine: "box", JobID: "j", JobTitle: "X"},
			`box · Job "X": Termote stopped starting it after failed starts`,
			`box · Việc "X": Termote thôi khởi động agent sau nhiều lần không thành công`},
		{webhookMessage{Kind: "job_check", JobID: "j", JobTitle: "X"},
			`Job "X": needs you: its check did not pass, or it stopped`,
			`Việc "X": cần bạn xem: chưa qua kiểm tra hoặc đã dừng`},
		{webhookMessage{Kind: "schedule_missed", Machine: "box", ScheduleID: "s", ScheduleTitle: "Nightly"},
			`box · Schedule "Nightly": a run did not start: run it or skip it in Termote`,
			`box · Lịch "Nightly": một lượt chưa chạy: chạy bù hoặc bỏ qua trong Termote`},
		{webhookMessage{Kind: "schedule_missed", ScheduleID: "s"},
			`Schedule: a run did not start: run it or skip it in Termote`,
			`Lịch: một lượt chưa chạy: chạy bù hoặc bỏ qua trong Termote`},
	}
	for _, c := range cases {
		if got := messageText(&c.m, "en", plain); got != c.en {
			t.Errorf("en %+v = %q", c.m, got)
		}
		if got := messageText(&c.m, "vi", plain); got != c.vi {
			t.Errorf("vi %+v = %q", c.m, got)
		}
	}
	if got := messageText(nil, "vi", plain); got != "Termote: gửi cảnh báo tới đây thành công" {
		t.Errorf("vi test = %q", got)
	}
	if got := messageText(nil, "fr", plain); got != "Termote: alerts reach this destination" {
		t.Errorf("unknown lang = %q", got)
	}
}

func TestAlertWebhookNamesCleaned(t *testing.T) {
	if got := webhookName("  a\x1b[31mb‮c\n "); got != "a[31mbc" {
		t.Errorf("webhookName = %q", got)
	}
	if got := webhookName(strings.Repeat("é", 100)); len(got) > webhookMaxName {
		t.Errorf("webhookName is %d bytes", len(got))
	}
	if got := webhookTitle(strings.Repeat("x", 300)); len([]rune(got)) != webhookMaxTitle {
		t.Errorf("webhookTitle is %d runes", len([]rune(got)))
	}
}

func TestAlertWebhookOfferNamesMachineAndJob(t *testing.T) {
	a := newTestWebhook(t)
	mustSave(t, a, webhookInput{Preset: presetJSON, URL: "http://127.0.0.1:1/h"}, "", "https://h")
	a.hostname = "self"
	a.label = func(id string) string {
		if id == "m1" {
			return "pi\x07"
		}
		return ""
	}
	a.jobTitle = func(string) string { return "Fix\nlogin" }
	a.offer(pushEvent{Kind: "blocked", GroupID: "g", TabID: "t", PaneID: "p", MachineID: "m1"}, eventNames{Workspace: "api", Tab: "main", Pane: "claude"})
	m := a.take
	got, cfg, _ := m()
	if got.Machine != "pi" || got.Workspace != "api" {
		t.Fatalf("message = %+v", got)
	}
	if link := messageLink(cfg.LinkBase, got); link != "https://h/?machine=m1#/s/g/t/p" {
		t.Fatalf("link = %q", link)
	}
	a.offer(pushEvent{Kind: "job_review", JobID: "j"}, eventNames{})
	got, _, _ = a.take()
	if got.Machine != "self" || got.JobTitle != "Fixlogin" {
		t.Fatalf("job message = %+v", got)
	}
	// An unknown machine is named by its id; a kind it does not want, never.
	a.offer(pushEvent{Kind: "blocked", MachineID: "m9"}, eventNames{})
	if got, _, _ = a.take(); got.Machine != "m9" {
		t.Fatalf("unknown machine = %+v", got)
	}
	a.offer(pushEvent{Kind: "settings"}, eventNames{})
	if got, _, _ = a.take(); got != nil {
		t.Fatalf("settings reached the webhook: %+v", got)
	}
}

// webhookWatcher is a watcher with no push store and no feed: the webhook is
// its only sink.
func webhookWatcher(t *testing.T, snap func() Snapshot) (*pushWatcher, *alertWebhook) {
	t.Helper()
	a := newTestWebhook(t)
	mustSave(t, a, webhookInput{Preset: presetJSON, URL: "http://127.0.0.1:1/h"}, "", "")
	w := newPushWatcher(func(context.Context) (Snapshot, error) { return snap(), nil }, nil, nil)
	w.webhook = a
	return w, a
}

func namedSnap(status string) Snapshot {
	return Snapshot{Groups: []Group{{ID: "g", Name: "api", Tabs: []Tab{{ID: "t", Name: "main", Panes: []Pane{
		{ID: "p", Name: "", Agent: &AgentInfo{Name: "claude", Status: status, Kind: "permission"}},
	}}}}}}
}

func TestPushWatcherWebhookOnly(t *testing.T) {
	status := "working"
	w, a := webhookWatcher(t, func() Snapshot { return namedSnap(status) })
	w.tick(context.Background())
	status = "blocked"
	w.tick(context.Background())
	m, _, _ := a.take()
	if m == nil || m.Kind != "blocked" || m.Workspace != "api" || m.Tab != "main" || m.Agent != "claude" || m.BlockKind != "permission" {
		t.Fatalf("message = %+v", m)
	}
	if len(w.queue) != 0 {
		t.Fatal("an event went to the Web Push queue without a store")
	}
	// A short finished turn stays out at the default "long".
	short := int64(1000)
	w.enqueueNamed(pushEvent{Kind: "done", GroupID: "g", TabID: "t", Worked: &short}, eventNames{}, true)
	if m, _, _ := a.take(); m != nil {
		t.Fatalf("a short turn was sent: %+v", m)
	}
	w.notifySettings()
	w.notifyWorktreeSetup()
	if m, _, _ := a.take(); m != nil {
		t.Fatalf("a proposal was sent: %+v", m)
	}
	// Every job kind, with no push store (anySendable on nil once panicked).
	w.notifyJobPRReview("j1")
	if m, _, _ := a.take(); m == nil || m.Kind != "job_pr_review" {
		t.Fatalf("job message = %+v", m)
	}
	w.notifyJobDispatchFailed("j2")
	if m, _, _ := a.take(); m == nil || m.Kind != "job_dispatch_failed" || m.JobID != "j2" {
		t.Fatalf("dispatch message = %+v", m)
	}
	// A missed run names its schedule by its title; a skipped one and a
	// proposal stay on the server
	a.scheduleTitle = func(id string) string { return "Nightly " + id }
	w.notifySchedule(scheduleMissedKind, "s1")
	if m, _, _ := a.take(); m == nil || m.Kind != scheduleMissedKind || m.ScheduleID != "s1" || m.ScheduleTitle != "Nightly s1" ||
		messageLink("https://h", m) != "https://h/#/overview?plan=1" {
		t.Fatalf("schedule message = %+v", m)
	}
	w.notifySchedule(scheduleSkippedKind, "s1")
	w.notifySchedule(scheduleProposedKind, "")
	if m, _, _ := a.take(); m != nil {
		t.Fatalf("sent %+v", m)
	}
	// Every alert off: the watcher reads nothing.
	off := webhookEvents{Done: "off"}
	mustSave(t, a, webhookInput{Preset: presetJSON, Events: &off}, "", "")
	if w.active() {
		t.Fatal("active with every alert off")
	}
}

func TestPushWatcherStartsWithWebhookOnly(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := newTestWebhook(t)
	if startPushWatcher(ctx, &fakeMux{}, nil, nil, nil, nil, a) == nil {
		t.Fatal("no watcher with a webhook alone")
	}
}

func TestPushEventNamesNeverInPayload(t *testing.T) {
	_, events, names := transitionsNamed(map[string]paneStatus{"%p": {status: "working"}, "p": {status: "working"}}, namedSnap("blocked"))
	if len(events) != 1 || len(names) != 1 || names[0].Workspace != "api" {
		t.Fatalf("events %v, names %v", events, names)
	}
	b, _ := json.Marshal(events[0])
	if strings.Contains(string(b), "api") || strings.Contains(string(b), "claude") || strings.Contains(string(b), "main") {
		t.Fatalf("payload = %s", b)
	}
}

// A tab nobody named goes by its backend's name in a message: the title the
// agent gave its conversation, which the PWA shows, never leaves for the
// destination, this server's pane or a machine's.
func TestAlertWebhookNeverSendsPaneTitle(t *testing.T) {
	const title = "Fix the login bug"
	snap := func(status string) Snapshot {
		s := namedSnap(status)
		tab := &s.Groups[0].Tabs[0]
		tab.Name, tab.AutoNamed = "6", true
		for i := range tab.Panes {
			tab.Panes[i].Title = title
		}
		return s
	}
	for _, status := range []string{"blocked", "done"} {
		for _, machine := range []string{"", "m1"} {
			now := snap("working")
			w, a := webhookWatcher(t, func() Snapshot { return now })
			see := func() {
				if machine == "" {
					w.tick(context.Background())
				} else {
					w.observeMachine(machine, now)
				}
			}
			see()
			now = snap(status)
			see()
			m, _, _ := a.take()
			if m == nil || m.Kind != status || m.Tab != "6" {
				t.Fatalf("%s %q: message = %+v", status, machine, m)
			}
			for _, preset := range []string{presetNtfy, presetSlack, presetDiscord, presetTelegram, presetJSON} {
				p := buildWebhookPost(webhookConfig{Preset: preset, Secret: "https://h.example/x", LinkBase: "https://box.example", Lang: "en"}, m)
				sent := fmt.Sprintf("%s %v %s", p.url, p.header, p.body)
				if !strings.Contains(string(p.body), "6") || strings.Contains(sent, "login") {
					t.Errorf("%s %q to %s: %s", status, machine, preset, sent)
				}
			}
		}
	}
}

func TestPushWatcherMachineWithOwnWebhook(t *testing.T) {
	store := newTestPushStore(t)
	if err := store.add(fcmSub(t, 1)); err != nil {
		t.Fatal(err)
	}
	w, a := webhookWatcher(t, nil)
	w.store = store
	a.label = func(string) string { return "pi" }
	w.observeMachine("m1", namedSnap("working"))
	own := namedSnap("blocked")
	own.AlertWebhookOn = true
	w.observeMachine("m1", own)
	if m, _, _ := a.take(); m != nil {
		t.Fatalf("a machine with its own destination went to this one too: %+v", m)
	}
	if len(w.queue) != 1 {
		t.Fatalf("Web Push queue has %d events", len(w.queue))
	}
	<-w.queue
	// An older machine (no field) still goes to this server's.
	w.observeMachine("m2", namedSnap("working"))
	w.observeMachine("m2", namedSnap("blocked"))
	m, _, _ := a.take()
	if m == nil || m.Machine != "pi" || m.MachineID != "m2" {
		t.Fatalf("message = %+v", m)
	}
}
