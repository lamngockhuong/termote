package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// answerWith makes do answer every request with status, counting them.
func answerWith(a *alertWebhook, status int, n *atomic.Int32) {
	a.do = func(_ string, req *http.Request) (*http.Response, error) {
		n.Add(1)
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
	}
}

func TestWebhookSendRetriesOnSchedule(t *testing.T) {
	a := newTestWebhook(t)
	mustSave(t, a, webhookInput{Preset: presetNtfy, URL: "https://ntfy.sh/t"}, "", "")
	var n atomic.Int32
	answerWith(a, http.StatusServiceUnavailable, &n)
	var waits []time.Duration
	a.wait = func(_ context.Context, d time.Duration, _ <-chan struct{}) waitResult {
		waits = append(waits, d)
		return waitElapsed
	}
	m, cfg, gen := testMessage(), *a.cfg, a.generation
	a.deliver(context.Background(), m, cfg, gen)
	if n.Load() != 4 || len(waits) != 3 || waits[0] != 5*time.Second || waits[1] != 30*time.Second || waits[2] != 2*time.Minute {
		t.Fatalf("posts %d, waits %v", n.Load(), waits)
	}
	if v := a.view(); v.LastError != "HTTP 503" || v.LastFailureAt == "" {
		t.Fatalf("view = %+v", v)
	}
}

func TestWebhookSendNoRetryOn404(t *testing.T) {
	a := newTestWebhook(t)
	mustSave(t, a, webhookInput{Preset: presetNtfy, URL: "https://ntfy.sh/t"}, "", "")
	var n atomic.Int32
	answerWith(a, http.StatusNotFound, &n)
	a.wait = func(context.Context, time.Duration, <-chan struct{}) waitResult {
		t.Fatal("a 404 was tried again")
		return waitElapsed
	}
	a.deliver(context.Background(), testMessage(), *a.cfg, a.generation)
	if n.Load() != 1 || a.view().LastError != "HTTP 404" {
		t.Fatalf("posts %d, view %+v", n.Load(), a.view())
	}
}

func TestWebhookSendRetryAfter(t *testing.T) {
	a := newTestWebhook(t)
	mustSave(t, a, webhookInput{Preset: presetNtfy, URL: "https://ntfy.sh/t"}, "", "")
	calls := 0
	a.do = func(string, *http.Request) (*http.Response, error) {
		calls++
		h := http.Header{}
		status := http.StatusTooManyRequests
		if calls == 1 {
			h.Set("Retry-After", "3600")
		} else {
			status = http.StatusOK
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("")), Header: h}, nil
	}
	var waits []time.Duration
	a.wait = func(_ context.Context, d time.Duration, _ <-chan struct{}) waitResult {
		waits = append(waits, d)
		return waitElapsed
	}
	a.deliver(context.Background(), testMessage(), *a.cfg, a.generation)
	if len(waits) != 1 || waits[0] != webhookMaxRetryAfter || calls != 2 || a.view().LastSuccessAt == "" {
		t.Fatalf("waits %v, calls %d", waits, calls)
	}
}

func TestWebhookSendFoldsWaitingAlerts(t *testing.T) {
	a := newTestWebhook(t)
	short := int64(1)
	a.send(&webhookMessage{Kind: "done", Worked: &short})
	a.send(&webhookMessage{Kind: "blocked", Pane: "first"})
	a.send(&webhookMessage{Kind: "done"})
	a.send(&webhookMessage{Kind: "job_review", JobID: "j"})
	a.send(&webhookMessage{Kind: "done"})
	if p := a.pending; p.Kind != "blocked" || p.Pane != "first" || p.extra != 4 {
		t.Fatalf("pending = %+v", p)
	}
	if !strings.HasSuffix(messageText(a.pending, "en", plain), "(+4 more alerts)") ||
		!strings.HasSuffix(messageText(a.pending, "vi", plain), "(+4 cảnh báo khác)") {
		t.Fatal("the count is not in the text")
	}
	// The same urgency: the newer one stays.
	a.send(&webhookMessage{Kind: "blocked", Pane: "second"})
	if p := a.pending; p.Pane != "second" || p.extra != 5 {
		t.Fatalf("pending = %+v", p)
	}
}

func TestWebhookSendDropsResultOfOldDestination(t *testing.T) {
	a := newTestWebhook(t)
	mustSave(t, a, webhookInput{Preset: presetNtfy, URL: "https://ntfy.sh/old"}, "", "")
	var hosts []string
	a.do = func(_ string, req *http.Request) (*http.Response, error) {
		hosts = append(hosts, req.URL.Path)
		// The user saves another destination while this one answers.
		mustSave(t, a, webhookInput{Preset: presetNtfy, URL: "https://ntfy.sh/new"}, "", "")
		return &http.Response{StatusCode: 500, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
	}
	a.wait = func(context.Context, time.Duration, <-chan struct{}) waitResult {
		t.Fatal("the old destination was tried again")
		return waitElapsed
	}
	a.deliver(context.Background(), testMessage(), *a.cfg, a.generation)
	if v := a.view(); v.LastError != "" || v.LastFailureAt != "" || len(hosts) != 1 {
		t.Fatalf("view = %+v, posts %v", v, hosts)
	}
}

func TestWebhookSendNewerAlertEndsRetries(t *testing.T) {
	a := newTestWebhook(t)
	mustSave(t, a, webhookInput{Preset: presetNtfy, URL: "https://ntfy.sh/t"}, "", "")
	var n atomic.Int32
	answerWith(a, http.StatusBadGateway, &n)
	a.wait = func(context.Context, time.Duration, <-chan struct{}) waitResult {
		a.send(&webhookMessage{Kind: "blocked"})
		return waitWoken
	}
	a.deliver(context.Background(), testMessage(), *a.cfg, a.generation)
	if n.Load() != 1 || a.pending == nil {
		t.Fatalf("posts %d, pending %v", n.Load(), a.pending)
	}
}

func TestWebhookSendSkipsEndedOwner(t *testing.T) {
	a := newTestWebhook(t)
	mustSave(t, a, webhookInput{Preset: presetNtfy, URL: "https://ntfy.sh/t"}, "dev1", "")
	var n atomic.Int32
	answerWith(a, http.StatusOK, &n)
	a.ownerAlive = func(id string) bool { return id != "dev1" }
	a.deliver(context.Background(), testMessage(), *a.cfg, a.generation)
	if n.Load() != 0 {
		t.Fatal("an ended device's destination was sent to")
	}
}

func TestWebhookTelegramErrorHidesToken(t *testing.T) {
	var logs bytes.Buffer
	old := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(old) })
	a := newTestWebhook(t)
	mustSave(t, a, webhookInput{Preset: presetTelegram, Token: testTGToken, ChatID: "42"}, "", "")
	a.do = func(_ string, req *http.Request) (*http.Response, error) {
		return nil, &url.Error{Op: "Post", URL: req.URL.String(), Err: errors.New("dial tcp: connection refused")}
	}
	a.wait = func(context.Context, time.Duration, <-chan struct{}) waitResult { return waitElapsed }
	a.deliver(context.Background(), testMessage(), *a.cfg, a.generation)
	res, _ := a.test(context.Background())
	v := a.view()
	for _, s := range []string{v.LastError, res.errText, logs.String()} {
		if strings.Contains(s, "AAAAAAAA") || strings.Contains(s, "123456789") || strings.Contains(s, "api.telegram") {
			t.Fatalf("the token leaked: %q", s)
		}
	}
	if v.LastError != "no response" {
		t.Fatalf("lastError = %q", v.LastError)
	}
}

func TestWebhookRunEndsWithContext(t *testing.T) {
	a := newTestWebhook(t)
	mustSave(t, a, webhookInput{Preset: presetNtfy, URL: "https://ntfy.sh/t"}, "", "")
	posted := make(chan struct{}, 1)
	a.do = func(string, *http.Request) (*http.Response, error) {
		select {
		case posted <- struct{}{}:
		default:
		}
		return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { a.run(ctx); close(done) }()
	a.send(testMessage())
	<-posted
	// run now waits 5 seconds to try again.
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("run did not end with its context")
	}
}

// A wake left from an alert run's loop already took does not cut the wait
// short: only the rest of it is waited, then the post is tried again.
func TestWebhookSendStaleWakeKeepsWaiting(t *testing.T) {
	a := newTestWebhook(t)
	mustSave(t, a, webhookInput{Preset: presetNtfy, URL: "https://ntfy.sh/t"}, "", "")
	var n atomic.Int32
	answerWith(a, http.StatusServiceUnavailable, &n)
	clock := time.Unix(0, 0)
	a.now = func() time.Time { return clock }
	var waits []time.Duration
	a.wait = func(_ context.Context, d time.Duration, _ <-chan struct{}) waitResult {
		waits = append(waits, d)
		if len(waits) == 1 {
			clock = clock.Add(2 * time.Second)
			return waitWoken
		}
		clock = clock.Add(d)
		return waitElapsed
	}
	a.deliver(context.Background(), testMessage(), *a.cfg, a.generation)
	if n.Load() != 4 || len(waits) != 4 || waits[0] != 5*time.Second || waits[1] != 3*time.Second {
		t.Fatalf("posts %d, waits %v", n.Load(), waits)
	}
}

// A dialog waiting whose retries a finished turn ended is still the alert
// sent next, the turn counted in it.
func TestWebhookSendNewerAlertKeepsHigherOne(t *testing.T) {
	a := newTestWebhook(t)
	mustSave(t, a, webhookInput{Preset: presetNtfy, URL: "https://ntfy.sh/t"}, "", "")
	var n atomic.Int32
	answerWith(a, http.StatusBadGateway, &n)
	a.wait = func(context.Context, time.Duration, <-chan struct{}) waitResult {
		a.send(&webhookMessage{Kind: "done"})
		return waitWoken
	}
	blocked := &webhookMessage{Kind: "blocked"}
	a.deliver(context.Background(), blocked, *a.cfg, a.generation)
	if a.pending != blocked || blocked.extra != 1 {
		t.Fatalf("pending %+v", a.pending)
	}
}

func TestWebhookTestsShareOneSend(t *testing.T) {
	a := newTestWebhook(t)
	if _, err := a.test(context.Background()); !errors.Is(err, errWebhookNotConfigured) {
		t.Fatalf("unset: %v", err)
	}
	mustSave(t, a, webhookInput{Preset: presetNtfy, URL: "https://ntfy.sh/t"}, "", "")
	release := make(chan struct{})
	var n atomic.Int32
	a.do = func(string, *http.Request) (*http.Response, error) {
		n.Add(1)
		<-release
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
	}
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if res, err := a.test(context.Background()); err != nil || !res.ok {
				t.Errorf("test = %+v %v", res, err)
			}
		}()
	}
	for {
		a.mu.Lock()
		started := a.testing != nil
		a.mu.Unlock()
		if started {
			break
		}
		time.Sleep(time.Millisecond)
	}
	// Long enough for the second call to join the first on a loaded machine
	time.Sleep(200 * time.Millisecond)
	close(release)
	wg.Wait()
	if n.Load() != 1 {
		t.Fatalf("%d sends", n.Load())
	}
}
