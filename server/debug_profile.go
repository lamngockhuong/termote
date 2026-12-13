package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"runtime/pprof"
	"strconv"
	"sync"
	"time"
)

// The server's Go profiles (pprof), for measuring what it spends CPU and
// memory on. Only the CLI of the server's own OS user reaches them, over the
// local socket (`termote debug profile`): anywhere else the route does not
// exist. Nothing runs until that command asks, and a CPU profile stops after
// the seconds it asked for. A profile holds function names, call stacks and
// allocation sizes, never the contents of memory: no password, terminal text
// or path. The goroutine profile is pprof's aggregated one (debug=0), which
// carries no function arguments. Execution traces and the command line
// (net/http/pprof's trace and cmdline) are not offered.

// debugProfileRoute serves one profile in pprof's protobuf format.
const debugProfileRoute = "/api/mux/debug/profile"

// The bounds of a CPU profile's duration, in seconds.
const (
	debugProfileDefaultSeconds = 30
	debugProfileMaxSeconds     = 300
)

// debugCPUProfile is held while a CPU profile runs: Go runs one at a time.
var debugCPUProfile sync.Mutex

// errProfileBusy: another CPU profile is running.
var errProfileBusy = errors.New("a CPU profile is already running; wait for it to end")

func registerDebugProfileRoute(mux *http.ServeMux) {
	mux.HandleFunc(debugProfileRoute, handleDebugProfile)
}

func handleDebugProfile(w http.ResponseWriter, r *http.Request) {
	if !isLocalSocket(r.Context()) {
		jsonError(w, "not found", http.StatusNotFound)
		return
	}
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	q := r.URL.Query()
	kind := q.Get("kind")
	seconds := debugProfileDefaultSeconds
	if s := q.Get("seconds"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > debugProfileMaxSeconds {
			jsonError(w, "seconds must be a whole number from 1 to "+strconv.Itoa(debugProfileMaxSeconds), http.StatusBadRequest)
			return
		}
		seconds = n
	}
	switch kind {
	case "cpu":
		auditf("debug_profile", "kind", kind, "seconds", seconds, "peer_pid", localPeerPID(r.Context()))
		if err := writeCPUProfile(w, r, time.Duration(seconds)*time.Second); err != nil {
			jsonError(w, err.Error(), http.StatusConflict)
		}
	case "heap", "goroutine", "allocs":
		auditf("debug_profile", "kind", kind, "peer_pid", localPeerPID(r.Context()))
		w.Header().Set("Content-Type", "application/octet-stream")
		// debug=0: the binary profile, goroutines aggregated by stack.
		pprof.Lookup(kind).WriteTo(w, 0)
	default:
		jsonError(w, "kind must be cpu, heap, goroutine or allocs", http.StatusBadRequest)
	}
}

// debugProfileWriteTimeout bounds sending a profile once it is taken.
const debugProfileWriteTimeout = 30 * time.Second

// writeCPUProfile profiles the whole server for d, or until the client goes
// away, and writes the profile to w. It returns errProfileBusy, having
// written nothing, while another CPU profile runs. The profile is taken into
// memory (tens of KB), the lock released, and only then sent, within
// debugProfileWriteTimeout: StopCPUProfile waits for every pending write, so
// a client that stopped reading would otherwise hold the profile, and the
// lock, for as long as it keeps the connection open.
func writeCPUProfile(w http.ResponseWriter, r *http.Request, d time.Duration) error {
	rc := http.NewResponseController(w)
	// readDeadline gave the request requestReadTimeout; past it the
	// connection's background read fails and cancels the context, which would
	// end the profile early. The request (a GET) has been read: wait for d.
	_ = rc.SetReadDeadline(time.Now().Add(d + requestReadTimeout))
	profile, err := takeCPUProfile(r.Context(), d)
	if err != nil {
		return err
	}
	_ = rc.SetWriteDeadline(time.Now().Add(debugProfileWriteTimeout))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Write(profile)
	return nil
}

// takeCPUProfile profiles the whole server for d, or until ctx ends, holding
// debugCPUProfile meanwhile.
func takeCPUProfile(ctx context.Context, d time.Duration) ([]byte, error) {
	if !debugCPUProfile.TryLock() {
		return nil, errProfileBusy
	}
	defer debugCPUProfile.Unlock()
	var buf bytes.Buffer
	if err := pprof.StartCPUProfile(&buf); err != nil {
		// Something else in the process profiles (a test with -cpuprofile).
		return nil, errProfileBusy
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
	pprof.StopCPUProfile()
	return buf.Bytes(), nil
}
