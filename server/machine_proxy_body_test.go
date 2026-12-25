package main

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// stallDialer is a machine that answers health, and every other request with
// a header promising a 100-byte body, then a part of it and nothing more, or
// with trickle, one byte every trickle until its end. closed gets one value
// each time a connection ends.
type stallDialer struct {
	fakeDialer
	closed  chan struct{}
	trickle time.Duration
}

func (d *stallDialer) dial(context.Context, machineRecord) (net.Conn, string, error) {
	mine, theirs := net.Pipe()
	go func() {
		defer theirs.Close()
		rd := bufio.NewReader(theirs)
		first, err := rd.ReadString('\n')
		if err != nil {
			return
		}
		for {
			line, err := rd.ReadString('\n')
			if err != nil {
				return
			}
			if line == "\r\n" {
				break
			}
		}
		if strings.Contains(first, "/api/mux/health ") {
			body := `{"status":"ok","apiVersion":` + itoa(apiVersion) + `}`
			theirs.Write([]byte("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nConnection: close\r\nContent-Length: " + itoa(len(body)) + "\r\n\r\n" + body))
			return
		}
		defer func() { d.closed <- struct{}{} }()
		theirs.Write([]byte("HTTP/1.1 200 OK\r\nContent-Type: application/octet-stream\r\nConnection: close\r\nContent-Length: 100\r\n\r\n"))
		if d.trickle > 0 {
			for range 100 {
				time.Sleep(d.trickle)
				if _, err := theirs.Write([]byte("x")); err != nil {
					return
				}
			}
			return
		}
		theirs.Write([]byte("partial"))
		// Hold the body until this server closes the connection.
		io.Copy(io.Discard, rd)
	}()
	return mine, "", nil
}

// machineBodyServer is a main server whose one machine is d.
func machineBodyServer(t *testing.T, d *stallDialer) (*httptest.Server, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "machines.json")
	id := "0123456789abcdef"
	saveMachines(path, []machineRecord{testMachine(id, "Box", "box")})
	mm := newMachineManager(path, d)
	t.Cleanup(mm.stop)
	mux := http.NewServeMux()
	hub := newStreamHub(4)
	t.Cleanup(func() { hub.shutdown(context.Background()) })
	registerMachineProxy(mux, &agentAPI{machines: mm}, hub, hostAllowlist{}, "")
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, srv.URL + "/api/machines/" + id + "/mux/snapshot"
}

func setMachineBodyWaits(t *testing.T, idle, most time.Duration) {
	oldIdle, oldMost := machineResponseIdleWait, machineResponseBodyMost
	machineResponseIdleWait, machineResponseBodyMost = idle, most
	t.Cleanup(func() { machineResponseIdleWait, machineResponseBodyMost = oldIdle, oldMost })
}

// A machine that sends a header and then stalls its body loses the
// connection once the body stays idle for machineResponseIdleWait: the
// client's request ends and the slot is free again, though the client never
// gave up.
func TestMachineProxyBoundsBodyRead(t *testing.T) {
	setMachineBodyWaits(t, 100*time.Millisecond, time.Minute)
	d := &stallDialer{fakeDialer: fakeDialer{t: t}, closed: make(chan struct{}, machineMaxConns+2)}
	_, url := machineBodyServer(t, d)

	client := &http.Client{Timeout: 10 * time.Second}
	var wg sync.WaitGroup
	start := time.Now()
	// More requests than a machine has slots: each one's slot comes back.
	for range machineMaxConns + 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := client.Get(url)
			if err != nil {
				t.Errorf("request: %v", err)
				return
			}
			defer resp.Body.Close()
			if _, err := io.ReadAll(resp.Body); err == nil {
				t.Error("a stalled body read to its end")
			}
		}()
	}
	wg.Wait()
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("stalled bodies took %v", d)
	}
	for i := range machineMaxConns + 2 {
		select {
		case <-d.closed:
		case <-time.After(5 * time.Second):
			t.Fatalf("connection %d to the machine still open", i+1)
		}
	}
}

// A body that keeps coming, however slowly, is read to its end past the idle
// wait; one longer than machineResponseBodyMost is cut there.
func TestMachineProxySlowBody(t *testing.T) {
	d := &stallDialer{fakeDialer: fakeDialer{t: t}, closed: make(chan struct{}, 4), trickle: 5 * time.Millisecond}
	_, url := machineBodyServer(t, d)
	client := &http.Client{Timeout: 10 * time.Second}
	get := func() (int, error) {
		resp, err := client.Get(url)
		if err != nil {
			return 0, err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		return len(b), err
	}

	// 100 bytes over about 500 ms, never 50 ms apart.
	setMachineBodyWaits(t, 50*time.Millisecond, time.Minute)
	if n, err := get(); err != nil || n != 100 {
		t.Errorf("slow body = %d bytes, %v; want all 100", n, err)
	}
	setMachineBodyWaits(t, 50*time.Millisecond, 150*time.Millisecond)
	if n, err := get(); err == nil || n >= 100 {
		t.Errorf("body past the most = %d bytes, %v; want it cut", n, err)
	}
}

// muteDialer is a machine that answers health, and reads every other
// request whole without ever answering it.
type muteDialer struct{ fakeDialer }

func (d *muteDialer) dial(context.Context, machineRecord) (net.Conn, string, error) {
	mine, theirs := net.Pipe()
	go func() {
		defer theirs.Close()
		rd := bufio.NewReader(theirs)
		first, err := rd.ReadString('\n')
		if err != nil {
			return
		}
		if strings.Contains(first, "/api/mux/health ") {
			for {
				if line, err := rd.ReadString('\n'); err != nil || line == "\r\n" {
					break
				}
			}
			body := `{"status":"ok","apiVersion":` + itoa(apiVersion) + `}`
			theirs.Write([]byte("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nConnection: close\r\nContent-Length: " + itoa(len(body)) + "\r\n\r\n" + body))
			return
		}
		io.Copy(io.Discard, rd)
	}()
	return mine, "", nil
}

// A machine that took a request and never answers frees the connection
// after machineResponseHeaderWait, a finish after machineFinishWait (its
// teardown runs first); a write it took whole may have gone through, which
// the client is told apart from a machine that is offline.
func TestMachineProxyHeaderWaitAndMaybeSent(t *testing.T) {
	oldWait, oldFinish := machineResponseHeaderWait, machineFinishWait
	machineResponseHeaderWait, machineFinishWait = 50*time.Millisecond, 600*time.Millisecond
	t.Cleanup(func() { machineResponseHeaderWait, machineFinishWait = oldWait, oldFinish })
	path := filepath.Join(t.TempDir(), "machines.json")
	id := "0123456789abcdef"
	saveMachines(path, []machineRecord{testMachine(id, "Box", "box")})
	mm := newMachineManager(path, &muteDialer{fakeDialer{t: t}})
	t.Cleanup(mm.stop)
	mux := http.NewServeMux()
	hub := newStreamHub(4)
	t.Cleanup(func() { hub.shutdown(context.Background()) })
	registerMachineProxy(mux, &agentAPI{machines: mm}, hub, hostAllowlist{}, "")
	base := "/api/machines/" + id + "/mux/"
	for _, c := range []struct {
		method, path, code string
		least              time.Duration
	}{
		{"GET", "snapshot", "machine_offline", 0},
		{"POST", "jobs/4723c86c728c9838/event", "machine_maybe_sent", 0},
		{"POST", "jobs/4723c86c728c9838/finish", "machine_maybe_sent", 500 * time.Millisecond},
		{"POST", "jobs/4723c86c728c9838/finish/user", "machine_maybe_sent", 500 * time.Millisecond},
	} {
		start := time.Now()
		req := onLocalSocket(apiRequest(c.method, base+c.path, `{"kind":"sent"}`))
		req.Header.Del("Origin")
		rec := serve(mux, req)
		took := time.Since(start)
		if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), c.code) {
			t.Errorf("%s %s = %d %s", c.method, c.path, rec.Code, rec.Body)
		}
		if took < c.least || took > c.least+3*time.Second {
			t.Errorf("%s %s answered after %v", c.method, c.path, took)
		}
	}
}

// How loaded a machine is may be asked of one that is stuck: the question gives
// its connection back soon, whether no header comes or the body stalls.
func TestMachineProxyGateWait(t *testing.T) {
	old := machineGateWait
	machineGateWait = 100 * time.Millisecond
	t.Cleanup(func() { machineGateWait = old })
	stalled := &stallDialer{fakeDialer: fakeDialer{t: t}, closed: make(chan struct{}, 1)}
	srv, url := machineBodyServer(t, stalled)
	client := &http.Client{Timeout: 10 * time.Second}
	start := time.Now()
	resp, err := client.Get(strings.TrimSuffix(url, "snapshot") + "gate")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if _, err := io.ReadAll(resp.Body); err == nil {
		t.Error("a stalled body read to its end")
	}
	if took := time.Since(start); took > 5*time.Second { // the client's own limit is later
		t.Errorf("the body stalled for %v", took)
	}
	select {
	case <-stalled.closed:
	case <-time.After(5 * time.Second):
		t.Error("the connection to the machine is still open")
	}
	srv.Close()

	path := filepath.Join(t.TempDir(), "machines.json")
	id := "0123456789abcdef"
	saveMachines(path, []machineRecord{testMachine(id, "Box", "box")})
	mm := newMachineManager(path, &muteDialer{fakeDialer{t: t}})
	t.Cleanup(mm.stop)
	mux := http.NewServeMux()
	hub := newStreamHub(4)
	t.Cleanup(func() { hub.shutdown(context.Background()) })
	registerMachineProxy(mux, &agentAPI{machines: mm}, hub, hostAllowlist{}, "")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	req := onLocalSocket(apiRequest("GET", "/api/machines/"+id+"/mux/gate", "")).WithContext(ctx)
	if rec := serve(mux, onLocalSocket(req)); ctx.Err() != nil || rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "machine_offline") {
		t.Errorf("a machine that never answers = %d %s, %v", rec.Code, rec.Body, ctx.Err())
	}
}

// The clients give up first, with words of their own.
func TestMachineGateWaitBound(t *testing.T) {
	if machineGateWait <= gateMachineWait || machineGateWait > time.Minute {
		t.Errorf("machineGateWait %v, a client waits %v", machineGateWait, gateMachineWait)
	}
}

// An open question to the user about a machine's job holds its finish here,
// before anything reaches the machine; another job's finish goes through.
func TestMachineProxyFinishOpenAsk(t *testing.T) {
	oldWait, oldFinish := machineResponseHeaderWait, machineFinishWait
	machineResponseHeaderWait, machineFinishWait = 50*time.Millisecond, 100*time.Millisecond
	t.Cleanup(func() { machineResponseHeaderWait, machineFinishWait = oldWait, oldFinish })
	path := filepath.Join(t.TempDir(), "machines.json")
	id := "0123456789abcdef"
	saveMachines(path, []machineRecord{testMachine(id, "Box", "box")})
	mm := newMachineManager(path, &muteDialer{fakeDialer{t: t}})
	t.Cleanup(mm.stop)
	jobs, _ := newTestJobStore(t)
	jobs.addRemoteJob(remoteJob{Machine: id, Job: "4723c86c728c9838", Owner: askKey})
	q := testAsk("merge it?")
	q.Job, q.Machine = "4723c86c728c9838", id
	mustAddAsk(t, jobs, q)
	mux := http.NewServeMux()
	hub := newStreamHub(4)
	t.Cleanup(func() { hub.shutdown(context.Background()) })
	registerMachineProxy(mux, &agentAPI{machines: mm, jobs: jobs}, hub, hostAllowlist{}, "")
	base := "/api/machines/" + id + "/mux/jobs/"
	for _, c := range []struct {
		job    string
		status int
		code   string
	}{{"4723c86c728c9838", http.StatusConflict, "finish_open_ask"}, {"5723c86c728c9838", http.StatusBadGateway, "machine_maybe_sent"}} {
		req := onLocalSocket(apiRequest("POST", base+c.job+"/finish", `{"close":true}`))
		req.Header.Del("Origin")
		if rec := serve(mux, req); rec.Code != c.status || !strings.Contains(rec.Body.String(), c.code) {
			t.Errorf("finish %s = %d %s", c.job, rec.Code, rec.Body)
		}
	}
}

// headerDialer is a machine that answers every request with the value of
// one header it was sent.
type headerDialer struct {
	fakeDialer
	name string
}

func (d *headerDialer) dial(context.Context, machineRecord) (net.Conn, string, error) {
	mine, theirs := net.Pipe()
	go func() {
		defer theirs.Close()
		req, err := http.ReadRequest(bufio.NewReader(theirs))
		if err != nil {
			return
		}
		io.Copy(io.Discard, req.Body)
		body := `{"status":"ok","apiVersion":` + itoa(apiVersion) + `,"header":"` + req.Header.Get(d.name) + `"}`
		theirs.Write([]byte("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nConnection: close\r\nContent-Length: " + itoa(len(body)) + "\r\n\r\n" + body))
	}()
	return mine, "", nil
}

// A yes to a waiting finish is forwarded with whether a question about the
// job is open here, for the machine to judge: a client cannot say so.
func TestMachineProxyConfirmSaysOpenAsk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "machines.json")
	id := "0123456789abcdef"
	saveMachines(path, []machineRecord{testMachine(id, "Box", "box")})
	mm := newMachineManager(path, &headerDialer{fakeDialer{t: t}, "X-Termote-Open-Ask"})
	t.Cleanup(mm.stop)
	jobs, _ := newTestJobStore(t)
	jobs.addRemoteJob(remoteJob{Machine: id, Job: "4723c86c728c9838", Owner: askKey})
	q := testAsk("merge it?")
	q.Job, q.Machine = "4723c86c728c9838", id
	mustAddAsk(t, jobs, q)
	mux := http.NewServeMux()
	hub := newStreamHub(4)
	t.Cleanup(func() { hub.shutdown(context.Background()) })
	registerMachineProxy(mux, &agentAPI{machines: mm, jobs: jobs}, hub, hostAllowlist{}, "")
	base := "/api/machines/" + id + "/mux/jobs/"
	for _, c := range []struct{ method, path, want string }{
		{"POST", "4723c86c728c9838/finish/env", `"header":"1"`},
		{"DELETE", "4723c86c728c9838/finish/env", `"header":""`},
		{"POST", "5723c86c728c9838/finish/env", `"header":""`},
	} {
		req := onLocalSocket(apiRequest(c.method, base+c.path, `{"id":"x"}`))
		req.Header.Del("Origin")
		req.Header.Set("X-Termote-Open-Ask", "2")
		if rec := serve(mux, req); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s %s = %d %s, want %s", c.method, c.path, rec.Code, rec.Body, c.want)
		}
	}
}
