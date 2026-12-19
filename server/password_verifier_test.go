package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPasswordVerifierForms(t *testing.T) {
	h := testHash("pw-123456")
	for name, v := range map[string]passwordVerifier{"hash": hashVerifier(h), "plain": plainVerifier("pw-123456")} {
		if !v.verify("pw-123456") || v.verify("pw-12345") || v.verify("") || v.empty() {
			t.Errorf("%s: verifies wrong", name)
		}
	}
	if !(passwordVerifier{}).empty() || (passwordVerifier{}).verify("") {
		t.Fatal("an empty verifier signs in")
	}
	if !hashVerifier(h).slow() || plainVerifier("x").slow() {
		t.Fatal("slow is argon2 only")
	}
	// The value devices are bound to: the same across restarts while the
	// password is, so a server run with TERMOTE_PASS keeps its devices.
	if plainVerifier("pw").genSecret() != "pw" || hashVerifier(h).genSecret() != h {
		t.Fatal("genSecret changed form")
	}
	if a, b := (serveConfig{Pass: "pw"}).verifier().genSecret(), (serveConfig{Pass: "pw"}).verifier().genSecret(); a != b {
		t.Fatal("restarting with the same TERMOTE_PASS changes the devices' gen")
	}
	// The hash wins when both are set.
	if v := (serveConfig{Pass: "other", PassHash: h}).verifier(); !v.slow() || v.verify("other") {
		t.Fatal("PassHash does not take precedence")
	}
}

// Two slots, sixteen waiting: the next is refused at once.
func TestVerifyGateBoundsArgonWork(t *testing.T) {
	release := make(chan struct{})
	var running, peak atomic.Int32
	g := newVerifyGate(func() {
		n := running.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		<-release
		running.Add(-1)
	})
	v := plainVerifier("pw")
	var wg sync.WaitGroup
	var busy atomic.Int32
	for range verifySlots + verifyQueueMax {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, b := g.verify(v, "pw"); b {
				busy.Add(1)
			}
		}()
	}
	waitUntil(t, "the gate to fill", func() bool { return running.Load() == verifySlots && g.waiting.Load() == verifyQueueMax })
	if _, b := g.verify(v, "pw"); !b {
		t.Fatal("a request beyond the queue waited")
	}
	close(release)
	wg.Wait()
	if peak.Load() != verifySlots || busy.Load() != 0 {
		t.Fatalf("peak %d (want %d), refused %d of the queued", peak.Load(), verifySlots, busy.Load())
	}
}

func TestVerifyGateWaitIsBounded(t *testing.T) {
	release := make(chan struct{})
	g := newVerifyGate(func() { <-release })
	g.wait = 50 * time.Millisecond
	v := plainVerifier("pw")
	for range verifySlots {
		go g.verify(v, "pw")
	}
	waitUntil(t, "the gate to fill", func() bool { return len(g.slots) == verifySlots })
	start := time.Now()
	if ok, b := g.verify(v, "pw"); ok || !b {
		t.Fatalf("ok=%v busy=%v, want busy after the wait", ok, b)
	}
	if time.Since(start) > 2*time.Second || g.waiting.Load() != 0 {
		t.Fatal("the wait was not bounded or not undone")
	}
	close(release)
}

// A sign-in refused because the server is busy is a 503, not a failed
// attempt: once it is no longer busy the right password still signs in,
// though more than authMaxFailures were refused from the address.
func TestBasicAuthBusyIsNotAnAttempt(t *testing.T) {
	release := make(chan struct{})
	var blocking atomic.Bool
	var running atomic.Int32
	blocking.Store(true)
	h := newBasicAuth("admin", hashVerifier(testHash("right-password")), nil, nil, authOpts{onVerify: func() {
		if blocking.Load() {
			running.Add(1)
			<-release
		}
	}}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	send := func(addr, pass string) int {
		req := httptest.NewRequest(http.MethodGet, "/api/mux/health", nil)
		req.RemoteAddr = addr
		req.SetBasicAuth("admin", pass)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	var wg sync.WaitGroup
	// Each from its own address: an attempt counts as failed until it
	// proves right, and these wait.
	for i := range verifySlots + verifyQueueMax {
		wg.Add(1)
		go func() { defer wg.Done(); send(fmt.Sprintf("10.0.%d.1:1234", i), "right-password") }()
	}
	// The gate is per newBasicAuth: its fill shows as 503s. One sent before
	// the queue filled waits out verifyWaitMax, and is a 503 too.
	waitUntil(t, "both slots to verify", func() bool { return running.Load() == verifySlots })
	var refused int
	deadline := time.Now().Add(4 * verifyWaitMax)
	for refused < authMaxFailures+2 && time.Now().Before(deadline) {
		if send("192.0.2.7:1234", "wrong") == http.StatusServiceUnavailable {
			refused++
		}
	}
	if refused < authMaxFailures+2 {
		t.Fatalf("only %d sign-ins refused as busy", refused)
	}
	blocking.Store(false)
	close(release)
	wg.Wait()
	if code := send("192.0.2.7:1234", "right-password"); code != http.StatusOK {
		t.Fatalf("after busy refusals: %d, want 200 (they were counted as failed attempts)", code)
	}
}

// The password is checked whatever the username, so the time taken does
// not tell a wrong username; a right password with a wrong username fails.
func TestBasicAuthChecksPasswordForAnyUsername(t *testing.T) {
	var verified atomic.Int32
	h := newBasicAuth("admin", hashVerifier(testHash("right-password")), nil, nil, authOpts{onVerify: func() { verified.Add(1) }},
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	for _, user := range []string{"admin", "root"} {
		req := httptest.NewRequest(http.MethodGet, "/api/mux/health", nil)
		req.SetBasicAuth(user, "right-password")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		want := http.StatusOK
		if user != "admin" {
			want = http.StatusUnauthorized
		}
		if rec.Code != want {
			t.Fatalf("user %s: %d, want %d", user, rec.Code, want)
		}
	}
	if verified.Load() != 2 {
		t.Fatalf("password verified %d times, want 2 (the wrong username too)", verified.Load())
	}
}
