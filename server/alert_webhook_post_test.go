package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func testMessage() *webhookMessage {
	return &webhookMessage{Kind: "blocked", GroupID: "$1", TabID: "@2", PaneID: "%3",
		Machine: "box", Workspace: "api", Tab: "main", Pane: "claude"}
}

func decodePost(t *testing.T, p webhookPost) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal(p.body, &v); err != nil {
		t.Fatalf("body %s: %v", p.body, err)
	}
	return v
}

func TestWebhookPostNtfy(t *testing.T) {
	cfg := webhookConfig{Preset: presetNtfy, Secret: "https://ntfy.sh/t", LinkBase: "https://box.ts.net", Lang: "en"}
	p := buildWebhookPost(cfg, testMessage())
	if p.method != "POST" || p.url != cfg.Secret || p.header.Get("Title") != "Termote" || p.header.Get("Priority") != "high" {
		t.Fatalf("post = %+v", p)
	}
	if got := p.header.Get("Click"); got != "https://box.ts.net/#/s/%241/%402/%253" {
		t.Fatalf("Click = %q", got)
	}
	if string(p.body) != "box · api › main › claude: needs you" {
		t.Fatalf("body = %q", p.body)
	}
	cfg.NoLink = true
	done := &webhookMessage{Kind: "done", GroupID: "a", TabID: "b"}
	p = buildWebhookPost(cfg, done)
	if p.header.Get("Click") != "" || p.header.Get("Priority") != "" {
		t.Fatalf("no link, done: %+v", p.header)
	}
}

func TestWebhookPostSlack(t *testing.T) {
	cfg := webhookConfig{Preset: presetSlack, Secret: testSlackURL, LinkBase: "https://box.ts.net", Lang: "en"}
	m := testMessage()
	m.Pane = "<!channel> *bold* _x_ ~s~ `c` & >q"
	p := buildWebhookPost(cfg, m)
	text := decodePost(t, p)["text"].(string)
	for _, bad := range []string{"<!channel>", "*bold*", "_x_", "~s~", "`c`", " & ", ">q"} {
		if strings.Contains(text, bad) {
			t.Errorf("text keeps %q: %q", bad, text)
		}
	}
	if !strings.Contains(text, "&lt;!channel&gt;") || !strings.Contains(text, "\n<https://box.ts.net/#/s/%241/%402/%253|Open in Termote>") {
		t.Fatalf("text = %q", text)
	}
	if p.header.Get("Content-Type") != "application/json" {
		t.Fatal("not JSON")
	}
	// A link stays whole: no zero-width space inside it.
	m.GroupID, m.TabID, m.PaneID = "my_group", "t", ""
	text = decodePost(t, buildWebhookPost(cfg, m))["text"].(string)
	if !strings.Contains(text, "<https://box.ts.net/#/s/my_group/t|Open in Termote>") {
		t.Fatalf("link = %q", text)
	}
}

func TestWebhookPostDiscord(t *testing.T) {
	cfg := webhookConfig{Preset: presetDiscord, Secret: testDiscordURL, Lang: "en"}
	m := testMessage()
	m.Tab = "[x](https://e) @everyone"
	m.Pane = strings.Repeat("y", 3000)
	v := decodePost(t, buildWebhookPost(cfg, m))
	content := v["content"].(string)
	if strings.Contains(content, "[x](https://e)") || !strings.Contains(content, `\[x\]\(https\:`) {
		t.Fatalf("content = %q", content)
	}
	if n := len([]rune(content)); n > discordMaxContent {
		t.Fatalf("content is %d runes", n)
	}
	am := v["allowed_mentions"].(map[string]any)
	if parse, ok := am["parse"].([]any); !ok || len(parse) != 0 {
		t.Fatalf("allowed_mentions = %v", am)
	}
}

func TestWebhookPostTelegram(t *testing.T) {
	cfg := webhookConfig{Preset: presetTelegram, Secret: testTGToken, ChatID: "-100", LinkBase: "http://192.168.1.2:7680", Lang: "vi"}
	p := buildWebhookPost(cfg, testMessage())
	if p.url != "https://api.telegram.org/bot"+testTGToken+"/sendMessage" {
		t.Fatalf("url = %q", p.url)
	}
	v := decodePost(t, p)
	if v["chat_id"] != "-100" || v["disable_web_page_preview"] != true || v["parse_mode"] != nil {
		t.Fatalf("body = %v", v)
	}
	if v["text"] != "box · api › main › claude: cần bạn\nhttp://192.168.1.2:7680/#/s/%241/%402/%253" {
		t.Fatalf("text = %q", v["text"])
	}
}

func TestWebhookPostJSON(t *testing.T) {
	cfg := webhookConfig{Preset: presetJSON, Secret: "http://127.0.0.1:1/hook", LinkBase: "https://h", Lang: "en"}
	m := testMessage()
	m.MachineID = "m1"
	m.extra = 2
	v := decodePost(t, buildWebhookPost(cfg, m))
	if v["type"] != "alert" || v["kind"] != "blocked" || v["machine"] != "box" || v["pane"] != "claude" ||
		v["url"] != "https://h/?machine=m1#/s/%241/%402/%253" || v["more"] != float64(2) {
		t.Fatalf("body = %v", v)
	}
	if !strings.HasSuffix(v["text"].(string), "(+2 more alerts)") {
		t.Fatalf("text = %q", v["text"])
	}
	if _, ok := v["jobId"]; ok {
		t.Fatal("an empty field was sent")
	}
	v = decodePost(t, buildWebhookPost(cfg, nil))
	if v["type"] != "test" || v["text"] != "Termote: alerts reach this destination" || v["url"] != nil {
		t.Fatalf("test body = %v", v)
	}
}

func TestWebhookPostJobLink(t *testing.T) {
	cfg := webhookConfig{Preset: presetJSON, Secret: "http://x/h", LinkBase: "https://h", Lang: "en"}
	m := &webhookMessage{Kind: "job_ci_failed", JobID: "j1", JobTitle: "Fix login", Machine: "box"}
	v := decodePost(t, buildWebhookPost(cfg, m))
	if v["url"] != "https://h/#/overview?plan=1&job=j1" || v["text"] != `box · Job "Fix login": checks failed` {
		t.Fatalf("body = %v", v)
	}
	m = &webhookMessage{Kind: scheduleMissedKind, ScheduleID: "s1", ScheduleTitle: "Nightly"}
	v = decodePost(t, buildWebhookPost(cfg, m))
	if v["url"] != "https://h/#/overview?plan=1" || v["scheduleTitle"] != "Nightly" || v["kind"] != scheduleMissedKind {
		t.Fatalf("schedule body = %v", v)
	}
}

func TestWebhookSendsAndRefusesRedirects(t *testing.T) {
	var hits, followed atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { followed.Add(1) }))
	defer target.Close()
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path == "/moved" {
			http.Redirect(w, r, target.URL, http.StatusFound)
			return
		}
		json.NewDecoder(r.Body).Decode(&got)
	}))
	defer srv.Close()
	a := newTestWebhook(t)
	mustSave(t, a, webhookInput{Preset: presetJSON, URL: srv.URL + "/hook"}, "", "")
	res, err := a.test(context.Background())
	if err != nil || !res.ok || got["type"] != "test" {
		t.Fatalf("test = %+v %v, got %v", res, err, got)
	}
	if v := a.view(); v.LastSuccessAt == "" || v.LastError != "" {
		t.Fatalf("view = %+v", v)
	}
	mustSave(t, a, webhookInput{Preset: presetJSON, URL: srv.URL + "/moved"}, "", "")
	res, _ = a.test(context.Background())
	if res.ok || res.retry || res.errText != "redirect not followed: use https" || followed.Load() != 0 {
		t.Fatalf("redirect: %+v, followed %d", res, followed.Load())
	}
}

func TestWebhookPublicClientRefusesLoopback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("a Telegram request reached a loopback address")
	}))
	defer srv.Close()
	old := telegramAPI
	telegramAPI = srv.URL
	t.Cleanup(func() { telegramAPI = old })
	a := newTestWebhook(t)
	mustSave(t, a, webhookInput{Preset: presetTelegram, Token: testTGToken, ChatID: "1"}, "", "")
	res, _ := a.test(context.Background())
	if res.ok || res.errText != "no response" {
		t.Fatalf("res = %+v", res)
	}
}
