package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

func (c *cli) cmdLogs(args []string) error {
	lines := defaultLogLines
	var maxBytes int64
	asJSON := false
	fs := c.newFlagSet("logs")
	fs.IntVar(&lines, "lines", defaultLogLines, "")
	fs.Int64Var(&maxBytes, "max-bytes", 0, "")
	fs.BoolVar(&asJSON, "json", false, "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	service := "all"
	if len(pos) > 0 {
		service = pos[0]
	}
	// The line count may also come as a second argument (logs server 100).
	if len(pos) > 1 {
		if n, err := strconv.Atoi(pos[1]); err == nil && n > 0 {
			lines = n
		}
	}
	if lines < 1 || maxBytes < 0 {
		return usageError("--lines is at least 1, --max-bytes at least 0 (0: no limit)")
	}
	if asJSON && service != "clean" {
		return usageError("--json goes with logs clean")
	}
	switch service {
	case "server", "api":
		return c.printLogs("termote*.log", lines, maxBytes, "No server logs")
	case "client":
		return c.printClientDebugLog(lines, maxBytes)
	case "all", "":
		return c.printLogs("*.log", lines, maxBytes, "")
	case "follow", "tail", "-f":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		return c.followLogs(ctx, lines, 300*time.Millisecond)
	case "clean":
		return c.cleanLogs(asJSON)
	}
	return usageError("unknown log service: %s (use: server, client, all, follow, clean)", service)
}

func (c *cli) logFiles(pattern string) []string {
	files, _ := filepath.Glob(filepath.Join(c.logDir(), pattern))
	sort.Strings(files)
	return files
}

// printLogs prints the last lines of each log matching pattern, at most
// maxBytes of each (0: no limit), read from its end.
func (c *cli) printLogs(pattern string, lines int, maxBytes int64, emptyWarn string) error {
	return c.printLogFiles(c.logFiles(pattern), lines, maxBytes, emptyWarn)
}

// printLogFiles is printLogs for the files given, in that order.
func (c *cli) printLogFiles(files []string, lines int, maxBytes int64, emptyWarn string) error {
	if len(files) == 0 {
		if emptyWarn != "" {
			c.warnf("%s (log dir: %s)", emptyWarn, c.logDir())
		} else {
			fmt.Fprintf(c.out, "(no logs in %s)\n", c.logDir())
		}
		return nil
	}
	for _, f := range files {
		c.printLogText(f, tailFileMax(f, lines, maxBytes))
	}
	return nil
}

// printLogText prints the text read from the log f under its name.
func (c *cli) printLogText(f, text string) {
	fmt.Fprintln(c.out, c.paint(ansiBold, "=== "+strings.TrimSuffix(filepath.Base(f), ".log")+" ==="))
	if text != "" {
		fmt.Fprintln(c.out, text)
	} else {
		fmt.Fprintln(c.out, "(empty)")
	}
	fmt.Fprintln(c.out)
}

// printClientDebugLog prints the UI debug log of the devices, its older
// file first (client_debug.go), without the lines older than 7 days: they
// are dropped here too, so a log no device writes to any more does not
// keep them, and left out of what is printed when that fails. The files
// are pruned and read under the server's lock, and printed after it is
// released: a stalled reader of the output never holds up a write.
func (c *cli) printClientDebugLog(lines int, maxBytes int64) error {
	type read struct{ path, text string }
	var (
		got      []read
		pruneErr error
	)
	err := withClientDebugLock(c.logDir(), func() error {
		now := time.Now()
		pruneErr = pruneClientDebugLogs(filepath.Join(c.logDir(), clientDebugLogName), now)
		cutoff := now.Add(-clientDebugKeep)
		for _, f := range []string{clientDebugLogName + ".1", clientDebugLogName} {
			p := filepath.Join(c.logDir(), f)
			if !fileExists(p) {
				continue
			}
			var kept []string
			for _, l := range strings.Split(tailFileMax(p, lines, maxBytes), "\n") {
				if clientDebugLineKept([]byte(l), cutoff) {
					kept = append(kept, l)
				}
			}
			got = append(got, read{p, strings.Join(kept, "\n")})
		}
		return nil
	})
	if err != nil {
		return err
	}
	if pruneErr != nil {
		c.warnf("Could not drop the lines older than 7 days from the UI debug log (left out below): %v", pruneErr)
	}
	if len(got) == 0 {
		c.warnf("No UI debug log: turn the UI debug mode on in the app (About: tap the version 7 times within 3 seconds) (log dir: %s)", c.logDir())
		return nil
	}
	for _, r := range got {
		c.printLogText(r.path, r.text)
	}
	return nil
}

// followLogs prints the last lines of every log, then new lines as they are
// appended, prefixed with the file name, until ctx ends. It reads the files
// itself, so no `tail` is needed on Windows.
func (c *cli) followLogs(ctx context.Context, lines int, every time.Duration) error {
	offsets := map[string]int64{}
	partial := map[string]string{}
	emit := func(f, text string) {
		name := strings.TrimSuffix(filepath.Base(f), ".log")
		text = partial[f] + text
		parts := strings.Split(text, "\n")
		partial[f] = parts[len(parts)-1]
		for _, l := range parts[:len(parts)-1] {
			fmt.Fprintf(c.out, "[%s] %s\n", name, strings.TrimRight(l, "\r"))
		}
	}
	files := c.logFiles("*.log")
	if len(files) == 0 {
		c.warnf("No logs to follow yet (log dir: %s); waiting...", c.logDir())
	} else {
		c.infof("Following logs (Ctrl+C to stop)...")
	}
	for _, f := range files {
		if t := tailFile(f, lines); t != "(no log)" && t != "" {
			emit(f, t+"\n")
		}
		if st, err := os.Stat(f); err == nil {
			offsets[f] = st.Size()
		}
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
		for _, f := range c.logFiles("*.log") {
			st, err := os.Stat(f)
			if err != nil {
				continue
			}
			off := offsets[f]
			if st.Size() < off { // truncated or cleaned
				off, partial[f] = 0, ""
			}
			if st.Size() == off {
				continue
			}
			fh, err := os.Open(f)
			if err != nil {
				continue
			}
			fh.Seek(off, io.SeekStart)
			b, _ := io.ReadAll(io.LimitReader(fh, st.Size()-off))
			fh.Close()
			offsets[f] = off + int64(len(b))
			emit(f, string(b))
		}
	}
}

// cleanedLog is one log of logs clean --json.
type cleanedLog struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
	Error string `json:"error,omitempty"`
}

// cleanLogs empties every log. Each is truncated, not removed: the server
// (and a herdr it started) keeps its log open for appending, and would go on
// writing to a removed file nobody can read. Any log it could not empty
// fails the command.
func (c *cli) cleanLogs(asJSON bool) error {
	type result struct {
		Files []cleanedLog `json:"files"`
		Bytes int64        `json:"bytes"`
	}
	res := result{Files: []cleanedLog{}}
	failed := false
	// Under the UI debug log's lock: the server neither moves it to .1 nor
	// writes back a pruned copy between the listing and the emptying. What
	// it did is told once the lock is released: a stalled reader of the
	// output never holds up a write.
	err := withClientDebugLock(c.logDir(), func() error {
		// *.log.1: the older file of a log kept in two (client-debug.log)
		for _, f := range append(c.logFiles("*.log"), c.logFiles("*.log.1")...) {
			l := cleanedLog{Name: filepath.Base(f)}
			if st, err := os.Stat(f); err == nil {
				l.Bytes = st.Size()
			}
			if err := os.Truncate(f, 0); err != nil && !errors.Is(err, os.ErrNotExist) {
				l.Error, failed = err.Error(), true
			} else {
				res.Bytes += l.Bytes
			}
			res.Files = append(res.Files, l)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !asJSON {
		for _, l := range res.Files {
			if l.Error != "" {
				c.warnf("Could not empty %s: %s", filepath.Join(c.logDir(), l.Name), l.Error)
			}
		}
	}
	switch {
	case asJSON:
		if err := writeJSON(c.out, res); err != nil {
			return err
		}
	case len(res.Files) == 0:
		c.infof("No logs to clean")
	default:
		c.infof("Logs cleaned (was: %.1f KB)", float64(res.Bytes)/1024)
	}
	if failed {
		return &exitError{code: 1}
	}
	return nil
}
