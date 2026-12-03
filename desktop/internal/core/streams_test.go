package core

import (
	"net/http"
	"testing"
	"time"
)

func openFrame(target string) []byte { return append([]byte{kindOpen}, target...) }

func closeCode(f []byte) (int, string) {
	if len(f) < 3 || f[0] != kindClose {
		return -1, ""
	}
	return int(f[1])<<8 | int(f[2]), string(f[3:])
}

func TestStreamTarget(t *testing.T) {
	for in, want := range map[string]string{
		"/api/mux/stream?token=t&pane=%251":                 "/api/mux/stream?token=t&pane=%251",
		"/api/machines/0123456789abcdef/mux/stream?token=t": "/api/machines/0123456789abcdef/mux/stream?token=t",
	} {
		if got, ok := streamTarget(openFrame(in)); !ok || got != want {
			t.Errorf("%q: %q %v", in, got, ok)
		}
	}
	for _, bad := range []string{
		"", "/api/mux/snapshot", "http://h/api/mux/stream", "//h/api/mux/stream", "/api/mux/stream#x",
		"/api/machines/XYZ/mux/stream", "/api/mux/stream/", "/api/mux%2Fstream", "%zz", "mailto:x",
	} {
		if _, ok := streamTarget(openFrame(bad)); ok {
			t.Errorf("%q accepted", bad)
		}
	}
	if _, ok := streamTarget([]byte{kindBinary, '/'}); ok {
		t.Error("not an open frame")
	}
	if _, ok := streamTarget([]byte{kindOpen}); ok {
		t.Error("empty open frame")
	}
}

func TestServeStreamRelays(t *testing.T) {
	b := newFakeBackend(t, "serve")
	_ = b.Cookies.Update([]*http.Cookie{{Name: "termote_dev", Value: "dev1"}})
	p, _ := newTestProxy(t, b)
	for _, target := range []string{"/api/mux/stream?pane=%251", "/api/machines/0123456789abcdef/mux/stream?pane=%252"} {
		s := newFakeStream()
		done := make(chan struct{})
		go func() { p.ServeStream(s); close(done) }()
		s.put(openFrame(target))
		if f := s.next(t); len(f) != 1 || f[0] != kindReady {
			t.Fatalf("ready: %v", f)
		}
		if f := s.next(t); f[0] != kindText || string(f[1:5]) != `{"pa` {
			t.Fatalf("first: %q", f)
		}
		s.put([]byte{}) // ignored
		s.put([]byte{9, 'x'})
		s.put(append([]byte{kindBinary}, "ab"...))
		if f := s.next(t); f[0] != kindBinary || string(f[1:]) != "echo:ab" {
			t.Fatalf("binary: %q", f)
		}
		s.put(append([]byte{kindText}, "hi"...))
		if f := s.next(t); f[0] != kindText || string(f[1:]) != "echo:hi" {
			t.Fatalf("text: %q", f)
		}
		// The server closes: the page gets its code and reason.
		s.put(append([]byte{kindText}, "close"...))
		if c, r := closeCode(s.next(t)); c != 4001 || r != "bye" {
			t.Fatalf("close %d %q", c, r)
		}
		// A frame after the server went is not written anywhere.
		s.put(append([]byte{kindBinary}, "late"...))
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal("ServeStream did not return after the late frame")
		}
		s.Close()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal("ServeStream did not return")
		}
	}
}

func TestServeStreamPageCloses(t *testing.T) {
	b := newFakeBackend(t, "serve")
	_ = b.Cookies.Update([]*http.Cookie{{Name: "termote_dev", Value: "dev1"}})
	p, _ := newTestProxy(t, b)
	s := newFakeStream()
	done := make(chan struct{})
	go func() { p.ServeStream(s); close(done) }()
	s.put(openFrame("/api/mux/stream"))
	s.next(t)
	s.next(t)
	s.Close()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("ServeStream did not return")
	}
}

func TestServeStreamRefusals(t *testing.T) {
	run := func(p *Proxy, first []byte) []byte {
		s := newFakeStream()
		go p.ServeStream(s)
		if first != nil {
			s.put(first)
		}
		select {
		case f := <-s.sent:
			return f
		case <-s.closed:
			return nil
		case <-time.After(10 * time.Second):
			t.Fatal("no answer")
			return nil
		}
	}
	p, _ := newTestProxy(t, nil)
	if c, _ := closeCode(run(p, openFrame("/api/mux/snapshot"))); c != 4403 {
		t.Fatalf("refused path: %d", c)
	}
	if c, _ := closeCode(run(p, openFrame("/api/mux/stream"))); c != 1011 {
		t.Fatalf("no backend: %d", c)
	}
	b := newFakeBackend(t, "serve")
	p.SetBackend(b)
	// Signed out: 4000 + 403, and the cookie the answer drops goes.
	if c, _ := closeCode(run(p, openFrame("/api/mux/stream"))); c != 4403 {
		t.Fatalf("no cookie: %d", c)
	}
	_ = b.Cookies.Update([]*http.Cookie{{Name: "termote_dev", Value: "dev1"}})
	if c, _ := closeCode(run(p, openFrame("/api/mux/stream?refuse=1"))); c != 4401 || b.Cookies.Header() != "" {
		t.Fatalf("refused: %d %q", c, b.Cookies.Header())
	}
	dead := NewBackend(NativeTarget(""), NewLink([]string{"/nonexistent/termote"}, nil), b.Cookies)
	defer dead.Close()
	p.SetBackend(dead)
	if c, _ := closeCode(run(p, openFrame("/api/mux/stream"))); c != 1006 {
		t.Fatalf("unreachable: %d", c)
	}
	// The page went before its first frame.
	s := newFakeStream()
	s.Close()
	p.ServeStream(s)
}

func TestServeStreamSendFails(t *testing.T) {
	b := newFakeBackend(t, "serve")
	_ = b.Cookies.Update([]*http.Cookie{{Name: "termote_dev", Value: "dev1"}})
	p, _ := newTestProxy(t, b)
	for _, sends := range []int{0, 1} {
		s := newFakeStream()
		s.sends = sends
		done := make(chan struct{})
		go func() { p.ServeStream(s); close(done) }()
		s.put(openFrame("/api/mux/stream"))
		if sends == 1 {
			// The ready frame went; the server's first frame cannot, and
			// the page's side ends once the page goes.
			s.next(t)
			time.Sleep(100 * time.Millisecond)
			s.Close()
		}
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatalf("sends %d: ServeStream did not return", sends)
		}
	}
}
