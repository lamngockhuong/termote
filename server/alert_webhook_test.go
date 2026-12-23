package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const (
	testSlackURL   = "https://hooks.slack.com/services/T000/B000/XXXXSECRETXXXX"
	testDiscordURL = "https://discord.com/api/webhooks/123/SECRETTOKEN"
	testTGToken    = "123456789:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
)

func newTestWebhook(t *testing.T) *alertWebhook {
	t.Helper()
	a, err := newAlertWebhook(t.TempDir(), "gen1")
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func mustSave(t *testing.T, a *alertWebhook, in webhookInput, owner, origin string) webhookView {
	t.Helper()
	v, err := a.save(in, owner, origin)
	if err != nil {
		t.Fatalf("save %+v: %v", in, err)
	}
	return v
}

func TestAlertWebhookRejectsInvalidInput(t *testing.T) {
	long := "https://ntfy.sh/" + strings.Repeat("a", webhookMaxURL)
	cases := []webhookInput{
		{Preset: "email", URL: "https://example.com"},
		{Preset: presetNtfy},
		{Preset: presetNtfy, URL: "ftp://ntfy.sh/x"},
		{Preset: presetNtfy, URL: "https://user:pw@ntfy.sh/x"},
		{Preset: presetNtfy, URL: long},
		{Preset: presetNtfy, URL: "ntfy.sh/topic"},
		{Preset: presetJSON, URL: "javascript:alert(1)"},
		{Preset: presetSlack, URL: "http://hooks.slack.com/services/a"},
		{Preset: presetSlack, URL: "https://hooks.slack.com.evil.com/services/a"},
		{Preset: presetSlack, URL: "https://evil.com/services/a"},
		{Preset: presetSlack, URL: "https://hooks.slack.com/other/a"},
		{Preset: presetSlack, URL: "https://hooks.slack.com:8443/services/a"},
		{Preset: presetDiscord, URL: "http://discord.com/api/webhooks/1/x"},
		{Preset: presetDiscord, URL: "https://discord.gg/api/webhooks/1/x"},
		{Preset: presetDiscord, URL: "https://discord.com/api/other"},
		{Preset: presetTelegram, Token: "nope", ChatID: "1"},
		{Preset: presetTelegram, Token: testTGToken, ChatID: "not a chat"},
		{Preset: presetTelegram, Token: testTGToken},
		{Preset: presetNtfy, URL: "https://ntfy.sh/x", Events: &webhookEvents{Done: "sometimes"}},
	}
	for _, in := range cases {
		a := newTestWebhook(t)
		_, err := a.save(in, "", "")
		var ce *codedError
		if !errors.As(err, &ce) || ce.code != "invalid_webhook" {
			t.Errorf("save %+v = %v, want invalid_webhook", in, err)
		}
		if a.configured() {
			t.Errorf("save %+v left a destination", in)
		}
	}
}

func TestAlertWebhookAcceptsEachPreset(t *testing.T) {
	cases := []webhookInput{
		{Preset: presetNtfy, URL: "http://192.168.1.5:8080/alerts?auth=abc"},
		{Preset: presetNtfy, URL: "https://ntfy.sh/topic#frag"},
		{Preset: presetJSON, URL: "http://localhost:9000/hook"},
		{Preset: presetSlack, URL: testSlackURL},
		{Preset: presetDiscord, URL: "https://canary.discord.com/api/webhooks/1/x"},
		{Preset: presetTelegram, Token: testTGToken, ChatID: "-100123"},
		{Preset: presetTelegram, Token: testTGToken, ChatID: "@my_channel"},
	}
	for _, in := range cases {
		a := newTestWebhook(t)
		v := mustSave(t, a, in, "", "")
		if !v.Configured || v.Preset != in.Preset {
			t.Errorf("save %+v: view %+v", in, v)
		}
	}
	a := newTestWebhook(t)
	mustSave(t, a, webhookInput{Preset: presetNtfy, URL: "https://ntfy.sh/topic#frag"}, "", "")
	if a.cfg.Secret != "https://ntfy.sh/topic" {
		t.Fatalf("fragment kept: %q", a.cfg.Secret)
	}
}

func TestAlertWebhookDefaults(t *testing.T) {
	a := newTestWebhook(t)
	v := mustSave(t, a, webhookInput{Preset: presetNtfy, URL: "https://ntfy.sh/t"}, "", "")
	if v.Events != defaultWebhookEvents || !v.Link || v.Lang != "en" {
		t.Fatalf("defaults: %+v", v)
	}
	if !a.active() {
		t.Fatal("a new destination is not active")
	}
	off := webhookEvents{Done: "off"}
	mustSave(t, a, webhookInput{Preset: presetNtfy, Events: &off}, "", "")
	if a.active() || !a.configured() {
		t.Fatal("every alert off still counts as active")
	}
}

func TestAlertWebhookKeepsSecretWhenBlank(t *testing.T) {
	a := newTestWebhook(t)
	mustSave(t, a, webhookInput{Preset: presetSlack, URL: testSlackURL}, "", "")
	no := false
	mustSave(t, a, webhookInput{Preset: presetSlack, Link: &no, Lang: "vi"}, "", "")
	if a.cfg.Secret != testSlackURL || !a.cfg.NoLink || a.cfg.Lang != "vi" {
		t.Fatalf("cfg = %+v", a.cfg)
	}
	// Another kind needs its own secret.
	if _, err := a.save(webhookInput{Preset: presetDiscord}, "", ""); err == nil {
		t.Fatal("a blank URL for another kind was accepted")
	}
	mustSave(t, a, webhookInput{Preset: presetTelegram, Token: testTGToken, ChatID: "42"}, "", "")
	mustSave(t, a, webhookInput{Preset: presetTelegram}, "", "")
	if a.cfg.Secret != testTGToken || a.cfg.ChatID != "42" {
		t.Fatalf("telegram cfg = %+v", a.cfg)
	}
}

func TestAlertWebhookViewHidesSecret(t *testing.T) {
	a := newTestWebhook(t)
	v := mustSave(t, a, webhookInput{Preset: presetSlack, URL: testSlackURL}, "", "")
	b, _ := json.Marshal(v)
	if strings.Contains(string(b), "SECRET") || v.Target != "hooks.slack.com/…" {
		t.Fatalf("view = %s", b)
	}
	v = mustSave(t, a, webhookInput{Preset: presetTelegram, Token: testTGToken, ChatID: "42"}, "", "")
	b, _ = json.Marshal(v)
	if strings.Contains(string(b), "AAAAAAAA") || strings.Contains(string(b), "123456789") || v.Target != "…" || v.ChatID != "42" {
		t.Fatalf("telegram view = %s", b)
	}
	mustSave(t, a, webhookInput{Preset: presetNtfy, URL: "https://ntfy.sh/private-topic?auth=tok"}, "", "")
	b, _ = json.Marshal(a.view())
	if strings.Contains(string(b), "private-topic") || strings.Contains(string(b), "tok") {
		t.Fatalf("ntfy view = %s", b)
	}
}

func TestAlertWebhookFile(t *testing.T) {
	dir := t.TempDir()
	a, err := newAlertWebhook(dir, "gen1")
	if err != nil {
		t.Fatal(err)
	}
	mustSave(t, a, webhookInput{Preset: presetNtfy, URL: "https://ntfy.sh/t"}, "dev1", "")
	path := filepath.Join(dir, alertWebhookFile)
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v", fi.Mode().Perm())
	}
	// Read back by the same password.
	b, err := newAlertWebhook(dir, "gen1")
	if err != nil || b.cfg == nil || b.cfg.Owner != "dev1" {
		t.Fatalf("reload = %+v, %v", b.cfg, err)
	}
	// Another password removes it.
	c, err := newAlertWebhook(dir, "gen2")
	if err != nil || c.cfg != nil {
		t.Fatalf("another password kept it: %+v, %v", c.cfg, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("file still there: %v", err)
	}
	// A corrupt file is moved aside.
	os.WriteFile(path, []byte("{"), 0o600)
	d, err := newAlertWebhook(dir, "gen1")
	if err != nil || d.cfg != nil {
		t.Fatalf("corrupt: %+v, %v", d.cfg, err)
	}
	if _, err := os.Stat(path + ".bad"); err != nil {
		t.Fatal("corrupt file not kept aside")
	}
	if _, err := d.save(webhookInput{Preset: presetNtfy, URL: "https://ntfy.sh/t"}, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".bad"); !os.IsNotExist(err) {
		t.Fatal("saving a destination kept the corrupt copy")
	}
	os.WriteFile(path+".bad", []byte("{"), 0o600)
	if err := d.remove(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".bad"); !os.IsNotExist(err) {
		t.Fatal("removing the destination kept the corrupt copy")
	}
}

func TestAlertWebhookOwnerChangesWithDestinationOnly(t *testing.T) {
	a := newTestWebhook(t)
	mustSave(t, a, webhookInput{Preset: presetNtfy, URL: "https://ntfy.sh/t"}, "dev1", "")
	off := webhookEvents{Blocked: true, Done: "off"}
	mustSave(t, a, webhookInput{Preset: presetNtfy, Events: &off}, "", "")
	if a.cfg.Owner != "dev1" {
		t.Fatalf("a switch changed the owner: %q", a.cfg.Owner)
	}
	// The device ends: its destination goes, with the switch another set.
	if err := a.removeDevices(func(id string) bool { return id != "dev1" }); err != nil {
		t.Fatal(err)
	}
	if a.configured() {
		t.Fatal("the ended device's destination stayed")
	}
	mustSave(t, a, webhookInput{Preset: presetNtfy, URL: "https://ntfy.sh/t"}, "dev1", "")
	mustSave(t, a, webhookInput{Preset: presetNtfy, URL: "https://ntfy.sh/other"}, "", "")
	if a.cfg.Owner != "" {
		t.Fatalf("a new destination kept the owner: %q", a.cfg.Owner)
	}
	if err := a.removeDevices(func(string) bool { return false }); err != nil || !a.configured() {
		t.Fatal("the password's destination was removed with a device")
	}
}

func TestAlertWebhookLinkBase(t *testing.T) {
	a := newTestWebhook(t)
	v := mustSave(t, a, webhookInput{Preset: presetNtfy, URL: "https://ntfy.sh/t"}, "", "http://127.0.0.1:7680")
	if v.ReachableLink || !v.HasLink || a.cfg.LinkBase != "http://127.0.0.1:7680" {
		t.Fatalf("loopback first: %+v %q", v, a.cfg.LinkBase)
	}
	v = mustSave(t, a, webhookInput{Preset: presetNtfy}, "", "https://box.tail1234.ts.net")
	if !v.ReachableLink || a.cfg.LinkBase != "https://box.tail1234.ts.net" {
		t.Fatalf("reachable: %+v %q", v, a.cfg.LinkBase)
	}
	for _, o := range []string{"http://localhost:7680", "http://[::1]:7680", "http://127.0.0.2:7680"} {
		mustSave(t, a, webhookInput{Preset: presetNtfy}, "", o)
		if a.cfg.LinkBase != "https://box.tail1234.ts.net" {
			t.Fatalf("%s replaced a reachable link base: %q", o, a.cfg.LinkBase)
		}
	}
	mustSave(t, a, webhookInput{Preset: presetNtfy}, "", "http://192.168.1.4:7680")
	if a.cfg.LinkBase != "http://192.168.1.4:7680" {
		t.Fatalf("LAN origin: %q", a.cfg.LinkBase)
	}
	off := false
	if v := mustSave(t, a, webhookInput{Preset: presetNtfy, Link: &off}, "", "http://192.168.1.4:7680"); v.HasLink {
		t.Fatalf("link off reported a link: %+v", v)
	}
}

func TestIsLoopbackHost(t *testing.T) {
	for h, want := range map[string]bool{
		"localhost": true, "LOCALHOST": true, "a.localhost": true, "127.0.0.1": true, "127.9.9.9": true,
		"::1": true, "[::1]": true, "192.168.1.1": false, "box.local": false, "": false,
	} {
		if got := isLoopbackHost(h); got != want {
			t.Errorf("isLoopbackHost(%q) = %v", h, got)
		}
	}
}

func TestWebhookEventsWants(t *testing.T) {
	short, long := int64(5000), int64(120000)
	e := webhookEvents{Blocked: true, Done: "long", JobMerged: true}
	for _, c := range []struct {
		ev   pushEvent
		want bool
	}{
		{pushEvent{Kind: "blocked"}, true},
		{pushEvent{Kind: "done", Worked: &short}, false},
		{pushEvent{Kind: "done", Worked: &long}, true},
		{pushEvent{Kind: "done"}, true},
		{pushEvent{Kind: "job_merged", JobID: "j"}, true},
		{pushEvent{Kind: "job_review", JobID: "j"}, false},
		{pushEvent{Kind: "job_check", JobID: "j"}, false},
		{pushEvent{Kind: "settings"}, false},
		{pushEvent{Kind: "worktree-setup"}, false},
		{pushEvent{Kind: "job_dispatch_failed", JobID: "j"}, false},
		{pushEvent{Kind: scheduleMissedKind, ScheduleID: "s"}, false},
		{pushEvent{Kind: scheduleSkippedKind, ScheduleID: "s"}, false},
		{pushEvent{Kind: scheduleProposedKind}, false},
		{pushEvent{Kind: prTriggerProposedKind}, false},
	} {
		if got := e.wants(c.ev); got != c.want {
			t.Errorf("wants(%+v) = %v", c.ev, got)
		}
	}
	// Its own switch, on for a new destination.
	if !(webhookEvents{JobDispatchFailed: true}).wants(pushEvent{Kind: "job_dispatch_failed", JobID: "j"}) ||
		!(webhookEvents{JobDispatchFailed: true}).any() || !defaultWebhookEvents.JobDispatchFailed {
		t.Error("job_dispatch_failed is not sent with its switch on")
	}
	// A job whose check did not pass waits for the user as a review does.
	if !(webhookEvents{JobReview: true}).wants(pushEvent{Kind: "job_check", JobID: "j"}) {
		t.Error("job_check is not sent with the reviews")
	}
	on := webhookEvents{ScheduleMissed: true}
	if !on.wants(pushEvent{Kind: scheduleMissedKind, ScheduleID: "s"}) || !on.any() || !defaultWebhookEvents.ScheduleMissed ||
		on.wants(pushEvent{Kind: scheduleSkippedKind, ScheduleID: "s"}) || on.wants(pushEvent{Kind: scheduleProposedKind}) {
		t.Error("only a missed run goes out, with its switch on")
	}
}

// The desktop app's pages are served at termote.desktop, a name only the app
// resolves: a link there opens on no device, this one included.
func TestAlertWebhookLinkBaseDesktopOrigin(t *testing.T) {
	desktop := "http://" + desktopSocketHost
	a := newTestWebhook(t)
	v := mustSave(t, a, webhookInput{Preset: presetJSON, URL: "http://127.0.0.1:7799/alert"}, "", desktop)
	if v.ReachableLink || v.HasLink || a.cfg.LinkBase != "" {
		t.Fatalf("desktop origin first: %+v %q", v, a.cfg.LinkBase)
	}
	mustSave(t, a, webhookInput{Preset: presetJSON}, "", "https://box.tail1234.ts.net")
	v = mustSave(t, a, webhookInput{Preset: presetJSON}, "", desktop)
	if !v.ReachableLink || !v.HasLink || a.cfg.LinkBase != "https://box.tail1234.ts.net" {
		t.Fatalf("desktop origin replaced a reachable link base: %+v %q", v, a.cfg.LinkBase)
	}

	// A base saved from the desktop app before: no link, not reachable, and
	// a loopback origin replaces it.
	a.cfg.LinkBase = desktop
	if v := a.view(); v.ReachableLink || v.HasLink {
		t.Fatalf("a saved desktop base reported reachable: %+v", v)
	}
	m := &webhookMessage{Kind: "blocked", GroupID: "g", TabID: "t", PaneID: "p"}
	if p := buildWebhookPost(*a.cfg, m); strings.Contains(string(p.body), desktopSocketHost) {
		t.Fatalf("a message linked to the desktop origin: %s", p.body)
	}
	mustSave(t, a, webhookInput{Preset: presetJSON}, "", "http://127.0.0.1:7680")
	if a.cfg.LinkBase != "http://127.0.0.1:7680" {
		t.Fatalf("loopback did not replace a desktop base: %q", a.cfg.LinkBase)
	}
}
