package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// `termote claude-hook` is what Claude Code runs, once the PWA turned
// Claude Code questions on (claude_hook_install.go), for a PermissionRequest
// or PostToolUse of AskUserQuestion and for Stop. It relays its stdin, the
// hook's input, to the native server over the local socket and prints the
// server's decision, if any. Whatever goes wrong (no server, no socket, one
// held by another user, a request too large, an answer that is not a
// PermissionRequest decision), it prints nothing and exits 0: Claude Code
// then asks in its own dialog, as without the hook. It never loads the
// config (that decrypts the password) and never falls back to TCP. Killed
// (Esc in the terminal, the hook's timeout), or orphaned when Claude Code
// exits, it ends without output, and its connection closing lets the server
// release the question.

const (
	claudeHookDialWait  = 200 * time.Millisecond
	claudeHookEventWait = time.Second
	// claudeHookParentPoll is how often the hook checks Claude Code still
	// runs while a question is held.
	claudeHookParentPoll = time.Second
)

// claudeHookSignals end a held question (Claude Code's SIGTERM, a closed
// terminal, Ctrl-C).
var claudeHookSignals = []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP}

func (c *cli) cmdClaudeHook(args []string) error {
	if len(args) > 0 {
		return usageError("usage: termote claude-hook (Claude Code runs it; turn it on in the PWA's Settings)")
	}
	stdin, _ := io.ReadAll(io.LimitReader(c.in, claudeHookBody+1))
	if len(stdin) > claudeHookBody {
		return nil
	}
	var ev struct {
		HookEventName string `json:"hook_event_name"`
	}
	if json.Unmarshal(stdin, &ev) != nil {
		return nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), claudeHookSignals...)
	defer stop()
	switch ev.HookEventName {
	case "PostToolUse", "Stop":
		ctx, cancel := context.WithTimeout(ctx, claudeHookEventWait)
		defer cancel()
		c.relayClaudeHook(ctx, stdin)
		return nil
	case "PermissionRequest":
	default:
		return nil
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go watchParent(ctx, cancel, openParent())
	out := c.relayClaudeHook(ctx, stdin)
	if ctx.Err() != nil || !claudeHookDecisionOK(out) {
		return nil
	}
	c.out.Write(append(bytes.TrimSpace(out), '\n'))
	return nil
}

// parentWatch says whether the hook's parent (Claude Code) still runs;
// release frees what alive reads (a process handle on Windows). Each OS
// builds one in openParent (cli_claude_hook_windows.go, _other.go).
type parentWatch struct {
	alive   func() bool
	release func()
}

// watchParent cancels when the hook's parent is gone, checked at once and
// then every claudeHookParentPoll, and releases the watch when it returns.
func watchParent(ctx context.Context, cancel func(), w parentWatch) {
	defer w.release()
	t := time.NewTicker(claudeHookParentPoll)
	defer t.Stop()
	for {
		if !w.alive() {
			cancel()
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// relayClaudeHook posts the hook's input to the server's local socket and
// gives the answer's body (nil on any failure).
func (c *cli) relayClaudeHook(ctx context.Context, body []byte) []byte {
	port := c.lightSavedPort()
	dctx, dcancel := context.WithTimeout(ctx, claudeHookDialWait)
	conn, err := dialWithin(dctx, func() (net.Conn, error) { return dialLocalServer(c.localSocketDir(), port) })
	dcancel()
	if err != nil {
		return nil
	}
	used := false
	tr := &http.Transport{DisableKeepAlives: true, DialContext: func(context.Context, string, string) (net.Conn, error) {
		if used {
			return nil, errors.New("connection already used")
		}
		used = true
		return conn, nil
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+localSocketHost+"/api/mux/claude-hook", bytes.NewReader(body))
	if err != nil {
		conn.Close()
		return nil
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Transport: tr}).Do(req)
	if err != nil {
		if !used {
			conn.Close()
		}
		return nil
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(io.LimitReader(resp.Body, claudeHookBody+1))
	if err != nil || resp.StatusCode != http.StatusOK || len(out) > claudeHookBody {
		return nil
	}
	return out
}

// claudeHookDecisionOK: out is a PermissionRequest decision, the only
// output the hook prints.
func claudeHookDecisionOK(out []byte) bool {
	var v struct {
		HookSpecificOutput *struct {
			HookEventName string          `json:"hookEventName"`
			Decision      json.RawMessage `json:"decision"`
		} `json:"hookSpecificOutput"`
	}
	if json.Unmarshal(out, &v) != nil || v.HookSpecificOutput == nil {
		return false
	}
	var d struct {
		Behavior string `json:"behavior"`
	}
	return v.HookSpecificOutput.HookEventName == "PermissionRequest" &&
		json.Unmarshal(v.HookSpecificOutput.Decision, &d) == nil && d.Behavior == "allow"
}
