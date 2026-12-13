package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"
)

const debugUsage = "usage: termote debug profile <cpu|heap|goroutine|allocs> [--seconds <n>] [--out <file>]"

// cmdDebug runs `termote debug profile`: it asks the running native server for
// one of its Go profiles over the local socket and writes it to a file,
// readable by the user only, for `go tool pprof`.
func (c *cli) cmdDebug(args []string) error {
	var seconds int
	var out string
	fs := c.newFlagSet("debug")
	fs.IntVar(&seconds, "seconds", debugProfileDefaultSeconds, "")
	fs.StringVar(&out, "out", "", "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	if len(pos) != 2 || pos[0] != "profile" {
		return usageError(debugUsage)
	}
	kind := pos[1]
	switch kind {
	case "cpu", "heap", "goroutine", "allocs":
	default:
		return usageError("unknown profile %q (%s)", kind, debugUsage)
	}
	if seconds < 1 || seconds > debugProfileMaxSeconds {
		return usageError("--seconds must be from 1 to %d", debugProfileMaxSeconds)
	}
	if out == "" {
		out = fmt.Sprintf("termote-%s-%s.pprof", kind, time.Now().Format("20060102-150405"))
	}
	saved, _ := c.loadConfig()
	if saved != nil && saved.Container != nil && c.installedSupervisor() == nil {
		return errors.New("debug profile is not supported in container mode (the container has no local socket)")
	}
	port := c.savedPort(saved)
	// The file is made before the request: a name already taken, or a folder
	// that cannot be written, is refused before a CPU profile of minutes runs.
	// O_EXCL: never write through a file or link already there.
	f, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("writing the profile: %v", err)
	}
	made, statErr := f.Stat()
	n, err := c.fetchProfile(f, port, kind, seconds)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		// Only the file made here: what the name points to now may be another.
		if cur, lerr := os.Lstat(out); statErr == nil && lerr == nil && os.SameFile(made, cur) {
			os.Remove(out)
		}
		return err
	}
	c.infof("Wrote %s (%d bytes)", out, n)
	fmt.Fprintf(c.out, "Read it with: go tool pprof -top %s\n", out)
	return nil
}

// fetchProfile asks the server on port for a profile of kind and writes it to
// f, made by the caller, which removes it on an error.
func (c *cli) fetchProfile(f *os.File, port int, kind string, seconds int) (int64, error) {
	// Windows gives a new file its folder's ACL, whatever the mode: make it the
	// user's own before anything is written to it.
	if err := restrictToOwner(f.Name()); err != nil {
		return 0, fmt.Errorf("writing the profile: %v", err)
	}
	q := url.Values{"kind": {kind}}
	wait := 30 * time.Second
	if kind == "cpu" {
		q.Set("seconds", strconv.Itoa(seconds))
		wait += time.Duration(seconds) * time.Second
		c.infof("Profiling the server's CPU for %ds...", seconds)
	}
	resp, outcome := c.socketRequestWithin(port, http.MethodGet, debugProfileRoute+"?"+q.Encode(), nil, wait)
	switch outcome {
	case socketUnused:
		return 0, fmt.Errorf("Termote is not running on port %d (or not natively, with its local socket); start it: termote start", port)
	case socketMaybeSent:
		return 0, errors.New(socketNoAnswerMsg)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var ans struct {
			Error string `json:"error"`
		}
		json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&ans)
		switch {
		case resp.StatusCode == http.StatusNotFound:
			return 0, errors.New("the running server cannot give its profiles; update it: termote update")
		case ans.Error != "":
			return 0, fmt.Errorf("the server refused: %s", plainText(ans.Error))
		}
		return 0, fmt.Errorf("the server answered HTTP %d", resp.StatusCode)
	}
	n, err := io.Copy(f, resp.Body)
	if err != nil {
		return 0, fmt.Errorf("writing the profile: %v", err)
	}
	if n == 0 {
		return 0, errors.New("the server sent an empty profile")
	}
	return n, nil
}
