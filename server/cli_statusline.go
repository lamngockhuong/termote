package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// `termote statusline` is the command the PWA puts in Claude Code's
// statusLine (statusline.go). For every refresh it:
//
//   - runs the status line the user had (from the manifest, for this
//     process's CLAUDE_CONFIG_DIR, else ~/.claude) right away, with the same
//     stdin, printing its stdout and exiting with its status;
//   - meanwhile sends the rate limits of stdin, and the session's context
//     share (agent_claude_compact.go), to the server over the local socket,
//     giving it statuslineReportWait from the start, and exits at most that
//     long after the user's command ended.
//
// The send never loads the config (that decrypts the password) and never
// falls back to TCP. The user's command runs with TERMOTE_STATUSLINE=1; a
// hook that finds it set prints an empty line, so a status line pointing
// back at Termote cannot recurse.

const (
	statuslineStdinMax   = 256 << 10
	statuslineReportWait = 150 * time.Millisecond
	statuslineEnvGuard   = "TERMOTE_STATUSLINE"
)

func (c *cli) cmdStatusline(args []string) error {
	if len(args) > 0 {
		return usageError("usage: termote statusline (Claude Code runs it; turn it on in the PWA's Settings)")
	}
	if c.getenv(statuslineEnvGuard) == "1" {
		fmt.Fprintln(c.out)
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), statuslineReportWait)
	defer cancel()
	stdin, _ := io.ReadAll(io.LimitReader(c.in, statuslineStdinMax))
	dir := c.getenv("CLAUDE_CONFIG_DIR")
	if dir == "" || !filepath.IsAbs(dir) {
		dir = filepath.Join(c.home, ".claude")
	}
	dir = canonicalDir(dir)
	sent := make(chan struct{})
	go func() {
		defer close(sent)
		c.sendStatuslineReport(ctx, dir, stdin)
	}()
	e, _ := loadStatuslineManifest(filepath.Join(c.stateDir(), "plan-limits")).entry(dir)
	code := 0
	if old := statusLineCommand(e.StatusLine); old != "" && !isStatuslineWrapper(old) {
		code = c.runUserStatusline(old, stdin)
	} else {
		fmt.Fprintln(c.out)
	}
	select {
	case <-sent:
	case <-ctx.Done():
	}
	if code != 0 {
		return &exitError{code: code}
	}
	return nil
}

// runUserStatusline runs the user's own status line command with stdin,
// through the shell Claude Code runs it with, and gives its exit status.
// The command and what it started end when it returns or when the hook
// ends, killed included (startStatuslineCmd).
func (c *cli) runUserStatusline(command string, stdin []byte) int {
	name, args := statuslineShell(c.goos, c.getenv, exec.LookPath, fileExists)
	cmd := exec.Command(name, append(args, command)...)
	rawStatuslineCmdLine(cmd, name, command)
	cmd.Stdin = bytes.NewReader(stdin)
	cmd.Stdout, cmd.Stderr = c.out, c.errOut
	cmd.Env = append(os.Environ(), statuslineEnvGuard+"=1")
	end, err := startStatuslineCmd(cmd)
	if err == nil {
		err = cmd.Wait()
		end()
	}
	var ee *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &ee):
		return ee.ExitCode()
	}
	return 1
}

// statuslineShell is the shell a status line command runs in: sh -c on
// Unix; on Windows the Git Bash Claude Code requires
// (CLAUDE_CODE_GIT_BASH_PATH, else the one beside git), cmd.exe without one.
func statuslineShell(goos string, getenv func(string) string, lookPath func(string) (string, error), exists func(string) bool) (string, []string) {
	if goos != "windows" {
		return "/bin/sh", []string{"-c"}
	}
	if p := getenv("CLAUDE_CODE_GIT_BASH_PATH"); p != "" && exists(p) {
		return p, []string{"-c"}
	}
	if git, err := lookPath("git"); err == nil {
		// <Git>\cmd\git.exe or <Git>\bin\git.exe: bash is <Git>\bin\bash.exe.
		if p := filepath.Join(filepath.Dir(filepath.Dir(git)), "bin", "bash.exe"); exists(p) {
			return p, []string{"-c"}
		}
	}
	return "cmd.exe", []string{"/d", "/s", "/c"}
}

// statuslineReportOf is the report of a status line JSON: its rate limits
// and its session's context share; false when it has neither.
func statuslineReportOf(dir string, stdin []byte, now time.Time) (planReportInput, bool) {
	var in struct {
		SessionID     string           `json:"session_id"`
		RateLimits    *claudeUsageJSON `json:"rate_limits"`
		ContextWindow *struct {
			TotalInputTokens  *float64 `json:"total_input_tokens"`
			ContextWindowSize *float64 `json:"context_window_size"`
			UsedPercentage    *float64 `json:"used_percentage"`
		} `json:"context_window"`
	}
	if json.Unmarshal(stdin, &in) != nil {
		return planReportInput{}, false
	}
	report := planReportInput{Dir: dir}
	if in.RateLimits != nil {
		report.Windows = claudeWindowsOf(*in.RateLimits, now)
	}
	// A number out of range leaves the context out, never the limits.
	if cw := in.ContextWindow; cw != nil && cw.TotalInputTokens != nil && cw.ContextWindowSize != nil && cw.UsedPercentage != nil {
		tokens, size, pct := *cw.TotalInputTokens, *cw.ContextWindowSize, *cw.UsedPercentage
		limit := float64(claudeTokensMax)
		if tokens >= 0 && tokens <= limit && size > 0 && size <= limit && pct >= 0 && pct <= 100 {
			c := &statuslineContext{Session: in.SessionID, Tokens: int64(tokens), Percent: int64(math.Round(pct)), Size: int64(size)}
			if c.valid() {
				report.Context = c
			}
		}
	}
	return report, len(report.Windows) > 0 || report.Context != nil
}

// sendStatuslineReport posts the rate limits and the context share of a
// status line JSON to the server's local socket, within ctx.
func (c *cli) sendStatuslineReport(ctx context.Context, dir string, stdin []byte) {
	report, ok := statuslineReportOf(dir, stdin, time.Now())
	if !ok {
		return
	}
	body, err := json.Marshal(report)
	if err != nil {
		return
	}
	port := c.lightSavedPort()
	conn, err := dialWithin(ctx, func() (net.Conn, error) { return dialLocalServer(c.localSocketDir(), port) })
	if err != nil {
		return
	}
	used := false
	tr := &http.Transport{DisableKeepAlives: true, DialContext: func(context.Context, string, string) (net.Conn, error) {
		if used {
			return nil, errors.New("connection already used")
		}
		used = true
		return conn, nil
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+localSocketHost+"/api/mux/plan-limits/report", bytes.NewReader(body))
	if err != nil {
		conn.Close()
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Transport: tr}).Do(req)
	if err != nil {
		if !used {
			conn.Close()
		}
		return
	}
	resp.Body.Close()
}

// dialWithin runs dial, giving up when ctx ends first (the connection it
// makes later is closed).
func dialWithin(ctx context.Context, dial func() (net.Conn, error)) (net.Conn, error) {
	type result struct {
		c   net.Conn
		err error
	}
	ch := make(chan result, 1)
	go func() {
		c, err := dial()
		ch <- result{c, err}
	}()
	select {
	case r := <-ch:
		return r.c, r.err
	case <-ctx.Done():
		go func() {
			if r := <-ch; r.c != nil {
				r.c.Close()
			}
		}()
		return nil, ctx.Err()
	}
}

// lightSavedPort is the saved port, read from the config file without
// parsing the rest of it (the password hash is never parsed); the default when
// there is none.
func (c *cli) lightSavedPort() int {
	b, err := readSmallRegular(c.configFile(), 64<<10)
	if err != nil {
		return c.defaultPort()
	}
	if c.goos == "windows" {
		var f struct {
			Port int `json:"Port"`
		}
		if json.Unmarshal(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")), &f) == nil && f.Port > 0 {
			return f.Port
		}
		return c.defaultPort()
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		if v, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), keyPort+"="); ok {
			if n, err := strconv.Atoi(strings.Trim(v, `"`)); err == nil && n > 0 {
				return n
			}
		}
	}
	return c.defaultPort()
}
