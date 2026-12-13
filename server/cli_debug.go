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
		return fmt.Errorf("Termote is not running on port %d (or not natively, with its local socket); start it: termote start", port)
	case socketMaybeSent:
		return errors.New(socketNoAnswerMsg)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var ans struct {
			Error string `json:"error"`
		}
		json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&ans)
		switch {
		case resp.StatusCode == http.StatusNotFound:
			return errors.New("the running server cannot give its profiles; update it: termote update")
		case ans.Error != "":
			return fmt.Errorf("the server refused: %s", plainText(ans.Error))
		}
		return fmt.Errorf("the server answered HTTP %d", resp.StatusCode)
	}
	// O_EXCL: never write through a file or link already there.
	f, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("writing the profile: %v", err)
	}
	// Windows gives a new file its folder's ACL, whatever the mode: make it the
	// user's own before anything is written to it.
	if err := restrictToOwner(out); err != nil {
		f.Close()
		os.Remove(out)
		return fmt.Errorf("writing the profile: %v", err)
	}
	n, err := io.Copy(f, resp.Body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(out)
		return fmt.Errorf("writing the profile: %v", err)
	}
	if n == 0 {
		os.Remove(out)
		return errors.New("the server sent an empty profile")
	}
	c.infof("Wrote %s (%d bytes)", out, n)
	fmt.Fprintf(c.out, "Read it with: go tool pprof -top %s\n", out)
	return nil
}
