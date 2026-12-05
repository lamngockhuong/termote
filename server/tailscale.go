package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Termote publishes the local server over Tailscale HTTPS with
// `tailscale serve --bg --https=<tsPort> http://127.0.0.1:<port>`. serve
// applies it at every start (boot, restart, update), so the mapping follows
// the saved config, and removes it again when it stops; both remove only
// that mapping (`--https=<tsPort> off`, never `serve reset`, which would drop
// mappings that are not Termote's).
// sudo is never used: on Linux the user runs `tailscale set --operator` once.

// tailscaleApplyTimeout bounds serve's attempt, so a hung tailscaled never
// holds anything up.
const tailscaleApplyTimeout = 15 * time.Second

// splitTailscale splits "host[:port]"; the HTTPS port defaults to 443.
func splitTailscale(v string) (host, port string) {
	if h, p, ok := strings.Cut(v, ":"); ok {
		return h, p
	}
	return v, "443"
}

func tailscaleServeArgs(tsPort string, port int) []string {
	return []string{"serve", "--bg", "--https=" + tsPort, fmt.Sprintf("http://127.0.0.1:%d", port)}
}

func tailscaleOffArgs(tsPort string) []string {
	return []string{"serve", "--https=" + tsPort, "off"}
}

// tailscaleRun runs the tailscale CLI; tests replace it.
var tailscaleRun = func(ctx context.Context, args ...string) ([]byte, error) {
	out, err := exec.CommandContext(ctx, "tailscale", args...).CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("tailscale %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return out, nil
}

// tailscaleServeStatus is the part of `tailscale serve status --json` that
// says where an HTTPS port proxies to.
type tailscaleServeStatus struct {
	Web map[string]struct {
		Handlers map[string]struct {
			Proxy string `json:"Proxy"`
		} `json:"Handlers"`
	} `json:"Web"`
}

// tailscaleTarget returns where https:<tsPort>/ proxies to, or "".
func tailscaleTarget(statusJSON []byte, tsPort string) string {
	var st tailscaleServeStatus
	if json.Unmarshal(statusJSON, &st) != nil {
		return ""
	}
	for hostport, web := range st.Web {
		if !strings.HasSuffix(hostport, ":"+tsPort) {
			continue
		}
		if h, ok := web.Handlers["/"]; ok {
			return strings.TrimSuffix(h.Proxy, "/")
		}
	}
	return ""
}

// tailscaleMapped reports whether https:<tsPort>/ already proxies to target.
func tailscaleMapped(statusJSON []byte, tsPort, target string) bool {
	return tailscaleTarget(statusJSON, tsPort) == target
}

func localTarget(port int) string { return fmt.Sprintf("http://127.0.0.1:%d", port) }

// applyTailscale is what serve runs once it listens: add the mapping when it
// is missing. An HTTPS port that serves something else (the container, a
// service of the user) is left alone. Failures are only logged; the server
// runs without it.
func applyTailscale(ctx context.Context, ts string, port int) {
	if ts == "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, tailscaleApplyTimeout)
	defer cancel()
	_, tsPort := splitTailscale(ts)
	target := fmt.Sprintf("http://127.0.0.1:%d", port)
	if out, err := tailscaleRun(ctx, "serve", "status", "--json"); err == nil {
		switch other := tailscaleTarget(out, tsPort); other {
		case target:
			return
		case "":
		default:
			log.Printf("tailscale serve not applied: https:%s already serves %s", tsPort, other)
			return
		}
	}
	if _, err := tailscaleRun(ctx, tailscaleServeArgs(tsPort, port)...); err != nil {
		log.Printf("tailscale serve not applied: %v", err)
		return
	}
	log.Printf("tailscale serve: https:%s -> %s", tsPort, target)
}

// releaseTailscale is what serve runs once it stops: remove the mapping when
// it still proxies to this server's port. Left in place, the Tailscale name
// would keep leading to a port nobody holds, where another user of the
// machine could listen and serve a sign-in page of their own under a valid
// certificate. A mapping to anything else stays, and a failure is only
// logged.
func releaseTailscale(ts string, port int) {
	if ts == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), tailscaleApplyTimeout)
	defer cancel()
	_, tsPort := splitTailscale(ts)
	out, err := tailscaleRun(ctx, "serve", "status", "--json")
	if err != nil || tailscaleTarget(out, tsPort) != localTarget(port) {
		return
	}
	if _, err := tailscaleRun(ctx, tailscaleOffArgs(tsPort)...); err != nil {
		log.Printf("tailscale serve not removed: %v", err)
		return
	}
	log.Printf("tailscale serve: removed https:%s", tsPort)
}

// tailscaleOperatorHint is the one-time fix for "access denied" on Linux.
func (c *cli) tailscaleOperatorHint() string {
	if c.goos != "linux" {
		return ""
	}
	return "; allow your user to change Tailscale serve once with: sudo tailscale set --operator=$USER"
}

// tailscaleServeStatus reads `tailscale serve status --json`, nil when it
// cannot.
func (c *cli) tailscaleStatus() []byte {
	out, err := c.run.Output("", nil, "tailscale", "serve", "status", "--json")
	if err != nil {
		return nil
	}
	return out
}

// checkTailscale is setupTailscale without publishing: what start
// --dry-run checks.
func (c *cli) checkTailscale(ts string, port, prevPort int) error {
	_, err := c.tailscaleCheck(ts, port, prevPort)
	return err
}

// tailscaleCheck refuses what setupTailscale cannot publish: no tailscale
// in PATH, or the HTTPS port already serving another target. published:
// it serves port already.
func (c *cli) tailscaleCheck(ts string, port, prevPort int) (published bool, err error) {
	if _, err := c.run.LookPath("tailscale"); err != nil {
		return false, errors.New("tailscale not found in PATH (https://tailscale.com/download), or drop --tailscale")
	}
	host, tsPort := splitTailscale(ts)
	switch other := tailscaleTarget(c.tailscaleStatus(), tsPort); {
	case other == localTarget(port):
		// Already published: tailscaled keeps the mapping even while it is
		// stopped, and `tailscale serve` would only fail then.
		if state := c.tailscaleBackendState(); state != "" && state != "Running" {
			c.warnf("Tailscale is %s: https://%s:%s answers once you run: tailscale up", strings.ToLower(state), host, tsPort)
		}
		return true, nil
	case other != "" && (prevPort == 0 || other != localTarget(prevPort)):
		return false, fmt.Errorf("https:%s on Tailscale already serves %s; publish on another HTTPS port, e.g. --tailscale %s:8443", tsPort, other, host)
	}
	return false, nil
}

// setupTailscale is start's (and container up's) check that the port can be
// published: it applies the mapping itself and reports a refusal. An HTTPS
// port already serving something other than this server (at port, or at
// prevPort before a port change) is refused rather than taken over.
func (c *cli) setupTailscale(ts string, port, prevPort int) error {
	published, err := c.tailscaleCheck(ts, port, prevPort)
	if err != nil || published {
		return err
	}
	_, tsPort := splitTailscale(ts)
	if _, err := c.run.Output("", nil, "tailscale", tailscaleServeArgs(tsPort, port)...); err != nil {
		return fmt.Errorf("tailscale serve failed (%s)%s", tailscaleErrText(err), c.tailscaleServeHint(err))
	}
	return nil
}

// tailscaleBackendState is BackendState from `tailscale status --json`
// ("Running", "Stopped", "NeedsLogin", ...), "" when it cannot be read.
func (c *cli) tailscaleBackendState() string {
	out, err := c.run.Output("", nil, "tailscale", "status", "--json")
	if err != nil {
		return ""
	}
	var st struct{ BackendState string }
	if json.Unmarshal(out, &st) != nil {
		return ""
	}
	return st.BackendState
}

// tailscaleErrText is err with what tailscale printed on stderr, which
// Output keeps in the ExitError (e.g. "Tailscale is stopped.").
func tailscaleErrText(err error) string {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if msg := strings.TrimSpace(string(ee.Stderr)); msg != "" {
			return fmt.Sprintf("%v: %s", err, msg)
		}
	}
	return err.Error()
}

// tailscaleServeHint is the fix for a refused `tailscale serve`.
func (c *cli) tailscaleServeHint(err error) string {
	if strings.Contains(tailscaleErrText(err), "Tailscale is stopped") {
		return "; start Tailscale (tailscale up), or start without it: --no-tailscale"
	}
	return c.tailscaleOperatorHint()
}

// removeTailscale removes the mapping of ts when it still proxies to this
// server's port; a mapping to anything else (the other of native and
// container, a service of the user) stays.
func (c *cli) removeTailscale(ts string, port int) {
	if ts == "" {
		return
	}
	if _, err := c.run.LookPath("tailscale"); err != nil {
		return
	}
	_, tsPort := splitTailscale(ts)
	if target := tailscaleTarget(c.tailscaleStatus(), tsPort); target != localTarget(port) {
		if target != "" {
			c.infof("Left the Tailscale mapping https:%s alone: it serves %s now", tsPort, target)
		}
		return
	}
	if _, err := c.run.Output("", nil, "tailscale", tailscaleOffArgs(tsPort)...); err != nil {
		c.warnf("Could not remove the Tailscale serve mapping for https:%s: %v", tsPort, err)
		return
	}
	c.infof("Removed the Tailscale serve mapping for https:%s", tsPort)
}

// validTailscale checks a --tailscale value: host[:port].
func validTailscale(ts string) error {
	host, port := splitTailscale(ts)
	if err := validateHostName(host); err != nil {
		return fmt.Errorf("invalid --tailscale: %v", err)
	}
	if p, err := strconv.Atoi(port); err != nil || p < 1 || p > 65535 {
		return fmt.Errorf("invalid --tailscale port %q", port)
	}
	return nil
}
