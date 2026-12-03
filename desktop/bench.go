package main

// `bench` runs without a window, over the same link and proxy settings:
//   bench http  — per-connection start cost (no keep-alive) and snapshot
//                 polls per second with keep-alive (check 3)
//   bench echo <tab> — keystroke echo through the server's WebSocket alone,
//                 the baseline the Streams numbers are compared with (check 1)

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/coder/websocket"
)

func runBench(cfg config, args []string) {
	s, err := newSpike(cfg)
	if err != nil {
		log.Fatal(err)
	}
	client := &http.Client{Transport: s.tr}
	get := func(c *http.Client, p string) (int, []byte, error) {
		req, _ := http.NewRequest(http.MethodGet, "http://"+s.target.Host+p, nil)
		s.setServerHeaders(req.Header, false)
		resp, err := c.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, b, nil
	}
	// Pair once with the code given.
	form := url.Values{"code": {cfg.PairCode}, "name": {"bench"}}
	req, _ := http.NewRequest(http.MethodPost, "http://"+s.target.Host+"/pair", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	s.setServerHeaders(req.Header, true)
	noRedirect := &http.Client{Transport: s.tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := noRedirect.Do(req)
	if err != nil {
		log.Fatal(err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if cs := resp.Cookies(); len(cs) > 0 {
		s.jar.SetCookies(s.target, cs)
	}
	out := map[string]any{"label": cfg.Label, "link": cfg.Link, "pairStatus": resp.StatusCode}
	mode := "http"
	if len(args) > 0 {
		mode = args[0]
	}
	switch mode {
	case "http":
		// Fresh connection per request.
		var fresh []float64
		for i := 0; i < 15; i++ {
			tr := &http.Transport{DialContext: s.link.dial, DisableKeepAlives: true}
			t0 := time.Now()
			st, _, err := get(&http.Client{Transport: tr}, "/api/mux/health")
			if err != nil || st != 200 {
				log.Fatalf("fresh %d: %v %d", i, err, st)
			}
			fresh = append(fresh, ms(time.Since(t0)))
		}
		out["freshRequestMs"] = summary(fresh)
		out["linkStartMs"] = summary(s.link.stats.snapshot()["startsMs"].([]float64))
		// Keep-alive snapshot polling.
		var lat []float64
		t0 := time.Now()
		n := 0
		for time.Since(t0) < 10*time.Second {
			t1 := time.Now()
			st, _, err := get(client, "/api/mux/snapshot")
			if err != nil || st != 200 {
				log.Fatalf("snapshot: %v %d", err, st)
			}
			lat = append(lat, ms(time.Since(t1)))
			n++
		}
		out["snapshotPerSec"] = float64(n) / time.Since(t0).Seconds()
		out["snapshotMs"] = summary(lat)
	case "echo", "bulk":
		tab := "lat"
		if len(args) > 1 {
			tab = args[1]
		}
		_, snap, err := get(client, "/api/mux/snapshot")
		if err != nil {
			log.Fatal(err)
		}
		pane := paneOfTab(snap, tab)
		if pane == "" {
			log.Fatalf("no tab %q", tab)
		}
		_, tb, _ := get(client, "/api/mux/stream-token")
		var tok struct{ Token string }
		_ = json.Unmarshal(tb, &tok)
		h := http.Header{}
		s.setServerHeaders(h, false)
		h.Set("Origin", "http://"+s.target.Host)
		ctx := context.Background()
		q := url.Values{"token": {tok.Token}, "pane": {pane}, "cols": {"120"}, "rows": {"40"}}
		ws, _, err := websocket.Dial(ctx, "ws://"+s.target.Host+"/api/mux/stream?"+q.Encode(),
			&websocket.DialOptions{HTTPClient: client, HTTPHeader: h})
		if err != nil {
			log.Fatal(err)
		}
		ws.SetReadLimit(64 << 20)
		frames := make(chan []byte, 1024)
		go func() {
			for {
				typ, d, err := ws.Read(ctx)
				if err != nil {
					close(frames)
					return
				}
				if typ == websocket.MessageBinary {
					frames <- d
				}
			}
		}()
		drain := func(d time.Duration) {
			for {
				select {
				case <-frames:
				case <-time.After(d):
					return
				}
			}
		}
		drain(1500 * time.Millisecond)
		if mode == "bulk" {
			// bulk <tab> <command> <marker>: the same output as the
			// selftest's check 2, read by a WebSocket client alone.
			cmd, marker := args[2], args[3]
			t0 := time.Now()
			_ = ws.Write(ctx, websocket.MessageBinary, []byte(cmd+"\r"))
			var n int
			var tail []byte
			deadline := time.After(10 * time.Minute)
			for done := false; !done; {
				select {
				case d, ok := <-frames:
					if !ok {
						log.Fatal("stream closed")
					}
					n += len(d)
					tail = append(tail, d...)
					if len(tail) > 4096 {
						tail = tail[len(tail)-4096:]
					}
					done = strings.Contains(string(tail), marker)
				case <-deadline:
					out["timedOut"] = true
					done = true
				}
			}
			out["bulkMs"] = ms(time.Since(t0))
			out["bulkBytes"] = n
			ws.Close(websocket.StatusNormalClosure, "")
			break
		}
		var lat []float64
		for i := 0; i < 320; i++ {
			if i%40 == 39 {
				_ = ws.Write(ctx, websocket.MessageBinary, []byte("\r"))
				drain(150 * time.Millisecond)
				continue
			}
			t0 := time.Now()
			_ = ws.Write(ctx, websocket.MessageBinary, []byte("x"))
			select {
			case <-frames:
			case <-time.After(2 * time.Second):
				log.Fatal("echo timeout")
			}
			if i >= 10 {
				lat = append(lat, ms(time.Since(t0)))
			}
			drain(15 * time.Millisecond)
		}
		ws.Close(websocket.StatusNormalClosure, "")
		out["echoMs"] = summary(lat)
	}
	b, _ := json.MarshalIndent(out, "", " ")
	fmt.Println(string(b))
	if cfg.Report != "" {
		_ = os.WriteFile(cfg.Report, b, 0o644)
	}
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func summary(v []float64) map[string]float64 {
	if len(v) == 0 {
		return nil
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	pct := func(p float64) float64 { return s[min(len(s)-1, int(p*float64(len(s))))] }
	sum := 0.0
	for _, x := range s {
		sum += x
	}
	return map[string]float64{"n": float64(len(s)), "min": s[0], "median": pct(0.5), "p95": pct(0.95),
		"max": s[len(s)-1], "mean": sum / float64(len(s))}
}

// paneOfTab finds the first pane of the tab named name in a snapshot.
func paneOfTab(snap []byte, name string) string {
	var v struct {
		Groups []struct {
			Tabs []struct {
				Name  string
				Panes []struct{ ID string }
			}
		}
	}
	_ = json.Unmarshal(snap, &v)
	for _, g := range v.Groups {
		for _, t := range g.Tabs {
			if t.Name == name && len(t.Panes) > 0 {
				return t.Panes[0].ID
			}
		}
	}
	return ""
}
