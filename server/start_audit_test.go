package main

import (
	"os"
	"strings"
	"testing"
)

// The audit line names every option a change touched, in start's order, and
// never one of their values.
func TestStartOptionsAudit(t *testing.T) {
	tc := newTestCLI(t, "linux")
	prev := &savedConfig{Port: 7680, Mux: "tmux", User: "alice", AllowHosts: []string{"Box.local", "old.lan"},
		AllowPaths: []string{"/srv/a"}, AllowLocalUsers: []string{"caddy"}}
	o := startOptions{port: 7700, noWeb: true, lan: true, noAuth: true, mux: "herdr", tailscale: "box.ts.net",
		herdrNoAuth: true, hcNoAuth: true, user: "bob", allowHosts: []string{"box.local", "new.lan"},
		allowPaths: []string{"/srv/b"}, fresh: true}
	o.proxy.cloudflare, o.proxy.proxyHeader = "t.example.com", "X-Real-IP"
	got := tc.startOptionsAudit("restart", prev, o, nil, true, 0)
	want := `audit: start_options command="restart" changed="port,web,lan,no-auth,mux,tailscale,cloudflare,proxy-client-header,` +
		`allow-herdr-no-auth,allow-hc-no-auth,user,allow-host,remove-host,allow-path,remove-path,remove-local-user,fresh" ` +
		`devicesSignedOut="true" by="cli"`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	for _, v := range []string{"7700", "alice", "bob", "box", ".lan", "/srv", "caddy", "example", "Real"} {
		if strings.Contains(got, v) {
			t.Errorf("audit line holds the value %q", v)
		}
	}

	// Nothing changed (an old config without a backend saved): no line.
	same := startOptions{port: 7680, mux: "tmux", user: "admin"}
	if got := tc.startOptionsAudit("start", &savedConfig{}, same, map[string]bool{"port": true}, false, 0); got != "" {
		t.Errorf("unchanged: %s", got)
	}
	// A first start names the options it was given, never the dry run's.
	first := tc.startOptionsAudit("start", nil, same, map[string]bool{"port": true, "lan": true, "json": true, "dry-run": true}, false, 0)
	if first != `audit: start_options command="start" first="true" options="lan,port" by="cli"` {
		t.Errorf("first: %s", first)
	}
}

// The line goes to the server log with the server's own time prefix; a log
// that cannot be opened is a warning, never an error.
func TestAuditToServerLog(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.auditToServerLog("")
	if _, err := os.Stat(tc.serverLog()); !os.IsNotExist(err) {
		t.Fatalf("an empty line wrote the log: %v", err)
	}
	tc.auditToServerLog(`audit: start_options command="start"`)
	logged, err := os.ReadFile(tc.serverLog())
	if err != nil || !strings.HasSuffix(string(logged), " audit: start_options command=\"start\"\n") || logged[4] != '/' {
		t.Fatalf("log %q, %v", logged, err)
	}
	if err := os.Remove(tc.serverLog()); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(tc.serverLog(), 0o700); err != nil {
		t.Fatal(err)
	}
	tc.auditToServerLog(`audit: start_options command="start"`)
	if !strings.Contains(tc.stderr.String()+tc.stdout.String(), "Could not write the audit line") {
		t.Errorf("no warning: %s%s", tc.stdout.String(), tc.stderr.String())
	}
}
