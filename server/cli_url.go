package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"rsc.io/qr"
)

// accessURLs are the addresses the native server answers on, from its saved
// config. They never carry the password. With web off there is none: Local
// is "" and LAN empty.
type accessURLs struct {
	// Primary is the URL another device most likely reaches, which `termote
	// url` prints: Tailscale, else Cloudflare, else the LAN address of a
	// network this machine is on, else this machine.
	Primary string `json:"primary"`
	Local   string `json:"local"`
	// LAN are all the addresses, a container bridge's too, those another
	// device most likely reaches first.
	LAN       []string `json:"lan"`
	Tailscale string   `json:"tailscale"`
	// Cloudflare is the tunnel's https URL ("" without --cloudflare).
	Cloudflare string `json:"cloudflare"`
}

func (c *cli) accessURLs(saved *savedConfig, port int) accessURLs {
	u := accessURLs{Local: fmt.Sprintf("http://127.0.0.1:%d", port), LAN: []string{}}
	u.Primary = u.Local
	if saved == nil {
		return u
	}
	if saved.webOffOn(port, c.defaultPort()) {
		return accessURLs{LAN: []string{}}
	}
	if saved.LAN {
		lanURL := func(ip string) string { return fmt.Sprintf("http://%s:%d", ip, port) }
		addrs := c.lanAddresses()
		for _, ip := range addrs.ips {
			u.LAN = append(u.LAN, lanURL(ip))
		}
		if addrs.primary != "" {
			u.Primary = lanURL(addrs.primary)
		}
	}
	if saved.Cloudflare != "" {
		u.Cloudflare = cloudflareURL(saved.Cloudflare)
		u.Primary = u.Cloudflare
	}
	if saved.Tailscale != "" {
		host, tsPort := splitTailscale(saved.Tailscale)
		u.Tailscale = "https://" + host
		if tsPort != "443" {
			u.Tailscale += ":" + tsPort
		}
		u.Primary = u.Tailscale
	}
	return u
}

// lanAddresses are this machine's addresses in the order they are offered in.
func (c *cli) lanAddresses() lanAddresses {
	return orderLANAddresses(c.localIPv4s(), c.lanSystem())
}

// statusReport is `termote status --json`: what the running server says and
// how it is reached. Its field names are a contract for scripts and the
// Herdr plugin.
type statusReport struct {
	Running bool `json:"running"`
	// Status is the server's own status ("ok"), else "unauthorized",
	// "untrusted listener" (another user holds the port), "unverified
	// listener" (something answers, its owner unseen), "http <code>" or
	// "not running". Running stays false for both listeners: no link to
	// them is opened or copied.
	// Version, Backend and PID are empty (0) unless the server answered.
	Status  string `json:"status"`
	Version string `json:"version"`
	Backend string `json:"backend"`
	PID     int    `json:"pid"`
	// InstanceID is the server's instance id, which the audit log of a
	// machine it reaches names it by; absent from an older server.
	InstanceID string `json:"instanceId,omitempty"`
	Port       int    `json:"port"`
	// Web is false when the port is off (start --web=false): the server
	// serves its local sockets only, and URLs holds no address.
	Web bool `json:"web"`
	// AppLink is true when termote url prints a termote:// link for the
	// desktop app instead of an address: web is off.
	AppLink bool `json:"appLink"`
	LAN     bool `json:"lan"`
	Auth    bool `json:"auth"`
	// Tailscale is the saved `host[:port]` ("" when not published).
	Tailscale string `json:"tailscale"`
	// Cloudflare is the saved tunnel hostname ("" without --cloudflare);
	// CloudflareAccess what probing it found: "on", "off", "unknown", or ""
	// without one.
	Cloudflare       string     `json:"cloudflare"`
	CloudflareAccess string     `json:"cloudflareAccess"`
	URLs             accessURLs `json:"urls"`
	Supervisor       string     `json:"supervisor"`
	// Configured: start saved its options here (the config file exists),
	// so a start with no flag keeps them.
	Configured bool `json:"configured"`
	// Via is how the CLI reached the server: "socket" (the local socket,
	// no password sent) or "tcp"; "" when nothing answered.
	Via string `json:"via,omitempty"`
	// System is the host stats the server last sampled, without their
	// history; absent when the server did not give them.
	System *systemStats `json:"system,omitempty"`
}

func (c *cli) statusReport(saved *savedConfig, port int) statusReport {
	r := statusReport{Port: port, Auth: true, Web: !saved.webOffOn(port, c.defaultPort()), URLs: c.accessURLs(saved, port)}
	r.AppLink = !r.Web
	if saved != nil {
		r.Configured = true
		r.LAN, r.Auth, r.Tailscale, r.Cloudflare = saved.LAN, !saved.NoAuth, saved.Tailscale, saved.Cloudflare
	}
	resp, code, via := c.serverRequest(saved, port, http.MethodGet, "/api/mux/health", nil)
	h := decodeHealth(resp, code)
	if code != 0 {
		r.Via = via
	}
	switch {
	case code == http.StatusOK:
		r.Running, r.Status, r.Version, r.Backend, r.PID = true, h.Status, h.Version, h.Backend, h.PID
		if instanceIDRe.MatchString(h.InstanceID) {
			r.InstanceID = h.InstanceID
		}
		r.System = c.fetchSystem(saved, port)
	case code == http.StatusUnauthorized:
		r.Running, r.Status = true, "unauthorized"
	case code == healthOldContainer:
		r.Running, r.Status = true, "old container"
	case code == healthUntrusted:
		r.Status = "untrusted listener"
	case code == healthUnverified:
		r.Status = "unverified listener"
	case code == healthNoSocket:
		r.Running, r.Status = true, "no socket"
	case code != 0:
		r.Status = "http " + strconv.Itoa(code)
	default:
		r.Status = "not running"
	}
	if sup := c.installedSupervisor(); sup != nil {
		r.Supervisor = sup.Name()
	}
	return r
}

// fetchSystem asks the server on port for its host stats, the way health
// was asked; nil when it does not give them (an older server, an error).
func (c *cli) fetchSystem(saved *savedConfig, port int) *systemStats {
	resp, code, _ := c.serverRequest(saved, port, http.MethodGet, "/api/mux/system", nil)
	if resp == nil {
		return nil
	}
	defer resp.Body.Close()
	var s systemStats
	if code != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&s) != nil || s.Scope == "" {
		return nil
	}
	return &s
}

// hostSummary is the Host line of `termote status`: what the server's
// machine has left, leaving out what it could not read.
func hostSummary(s *systemStats) string {
	if s == nil {
		return ""
	}
	var parts []string
	if s.CPU != nil {
		parts = append(parts, fmt.Sprintf("CPU %s%%", formatPercent(s.CPU.Percent)))
	}
	if len(s.Load) > 0 {
		parts = append(parts, fmt.Sprintf("load %.1f", s.Load[0]))
	}
	if m := s.Memory; m != nil {
		approx := ""
		if m.Approx {
			approx = "~"
		}
		limit := ""
		if m.Limit {
			limit = " limit"
		}
		parts = append(parts, fmt.Sprintf("RAM %s%s%% (%s/%s%s)", approx, formatPercent(m.Percent), formatGB(m.Used, false), formatGB(m.Total, true), limit))
	}
	if m := s.Swap; m != nil {
		parts = append(parts, fmt.Sprintf("swap %s%%", formatPercent(m.Percent)))
	}
	for _, d := range s.Disks {
		name := "disk"
		if d.Label == "windows" {
			name = "C:"
		}
		parts = append(parts, fmt.Sprintf("%s %s free", name, formatGB(d.Free, true)))
	}
	if b := s.Battery; b != nil {
		p := fmt.Sprintf("battery %s%%", formatPercent(b.Percent))
		switch {
		case b.Charging:
			p += " charging"
		case b.Plugged:
			p += " plugged in"
		case b.MinutesLeft != nil:
			p += fmt.Sprintf(" (%d:%02d left)", *b.MinutesLeft/60, *b.MinutesLeft%60)
		}
		parts = append(parts, p)
	}
	if len(parts) == 0 {
		return ""
	}
	line := strings.Join(parts, " · ")
	switch s.Scope {
	case scopeWSL:
		line += " (WSL VM)"
	case scopeContainer:
		line += " (container)"
	}
	return line
}

// formatPercent prints a share without a decimal.
func formatPercent(p float64) string { return strconv.Itoa(int(math.Round(p))) }

// formatGB prints bytes in GB (base 1024, as the OS tools show memory),
// one decimal below 100 GB; unit adds " GB" (or MB below 1 GB).
func formatGB(b uint64, unit bool) string {
	const gb = 1 << 30
	if b < gb && unit {
		return fmt.Sprintf("%d MB", b>>20)
	}
	v := float64(b) / gb
	s := strconv.FormatFloat(v, 'f', 1, 64)
	if v >= 100 {
		s = strconv.FormatFloat(v, 'f', 0, 64)
	}
	s = strings.TrimSuffix(s, ".0")
	if unit {
		s += " GB"
	}
	return s
}

// printStatusJSON prints the report; probe: Cloudflare Access is probed
// (up to cloudflare.go's timeout over the network), which --no-probe skips
// (the desktop app reads the status often and needs no answer from the
// Internet), leaving cloudflareAccess "".
func (c *cli) printStatusJSON(port int, probe bool) error {
	saved, _ := c.loadConfig()
	if port == 0 {
		port = c.savedPort(saved)
	}
	r := c.statusReport(saved, port)
	if r.Cloudflare != "" && probe {
		r.CloudflareAccess = string(cloudflareProbe(context.Background(), r.Cloudflare).State)
	}
	enc := json.NewEncoder(c.out)
	enc.SetIndent("", "  ")
	if err := enc.Encode(r); err != nil {
		return err
	}
	if !r.Running {
		return &exitError{code: 1}
	}
	return nil
}

// encodeURIComponent escapes s like JavaScript's encodeURIComponent, so a
// link matches the one the PWA writes back into the address bar.
func encodeURIComponent(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if 'a' <= ch && ch <= 'z' || 'A' <= ch && ch <= 'Z' || '0' <= ch && ch <= '9' || strings.IndexByte("-_.!~*'()", ch) >= 0 {
			b.WriteByte(ch)
		} else {
			fmt.Fprintf(&b, "%%%02X", ch)
		}
	}
	return b.String()
}

// deepLink selects a session in the PWA; it is the Go twin of
// pwa/src/utils/deep-link.ts: #/s/<group>/<tab>[/<pane>][?view=<view>].
type deepLink struct{ group, tab, pane, view string }

func (l deepLink) hash() string {
	parts := []string{l.group, l.tab}
	if l.pane != "" {
		parts = append(parts, l.pane)
	}
	for i, p := range parts {
		parts[i] = encodeURIComponent(p)
	}
	h := "#/s/" + strings.Join(parts, "/")
	if l.view != "" && l.view != "terminal" {
		h += "?view=" + encodeURIComponent(l.view)
	}
	return h
}

// herdrContext reads the workspace, tab and pane a Herdr plugin command was
// invoked on: HERDR_PLUGIN_CONTEXT_JSON, the only one a popup gets and the
// one that describes this invocation, else the HERDR_*_ID variables, which a
// shell inside a Herdr pane also carries for its own pane.
func (c *cli) herdrContext() (deepLink, error) {
	var l deepLink
	if raw := c.getenv("HERDR_PLUGIN_CONTEXT_JSON"); raw != "" {
		var ctx struct {
			WorkspaceID   string `json:"workspace_id"`
			TabID         string `json:"tab_id"`
			FocusedPaneID string `json:"focused_pane_id"`
		}
		if json.Unmarshal([]byte(raw), &ctx) == nil {
			l = deepLink{group: ctx.WorkspaceID, tab: ctx.TabID, pane: ctx.FocusedPaneID}
		}
	}
	if l.group == "" || l.tab == "" {
		l = deepLink{group: c.getenv("HERDR_WORKSPACE_ID"), tab: c.getenv("HERDR_TAB_ID"), pane: c.getenv("HERDR_PANE_ID")}
	}
	if l.group == "" || l.tab == "" {
		return deepLink{}, errors.New("no Herdr workspace and tab found: run it from a Herdr plugin action or pane")
	}
	return l, nil
}

// linkViews are the views of a pane a link may name: the pane's main views
// (pwa/src/view-ids.ts), the same as the desktop app's LinkViews
// (desktop/internal/core/deep_link.go), which a test of the app compares.
var linkViews = []string{"terminal", "chat", "files", "changes", "tasks"}

const (
	// appLinkScheme is the scheme the desktop app registers.
	appLinkScheme = "termote"
	// appLinkMaxValue and appLinkMaxQuery are the desktop app's bounds on
	// one value of a link and on its query: a link past them it drops.
	appLinkMaxValue = 256
	appLinkMaxQuery = 1024
)

// appLink is sel as a link the desktop app opens (web off has no address):
// termote://open?group=<id>&tab=<id>[&pane=<id>][&view=<view>][&target=<t>],
// the form the app reads (ParseDeepLink), values written as
// encodeURIComponent writes them. target is "" when unknown (the app then
// uses the one it has open). An error names what the app would drop.
func (l deepLink) appLink(target string) (string, error) {
	var parts []string
	for _, f := range []struct{ name, v string }{
		{"group", l.group}, {"tab", l.tab}, {"pane", l.pane}, {"view", l.view}, {"target", target},
	} {
		if f.v == "" || f.name == "view" && f.v == "terminal" {
			continue
		}
		if f.v == "." || f.v == ".." || len(f.v) > appLinkMaxValue || !utf8.ValidString(f.v) || strings.ContainsFunc(f.v, appLinkControl) {
			return "", fmt.Errorf("the desktop app would not open a link with this %s (at most %d bytes, no control character)", f.name, appLinkMaxValue)
		}
		parts = append(parts, f.name+"="+encodeURIComponent(f.v))
	}
	q := strings.Join(parts, "&")
	if len(q) > appLinkMaxQuery {
		return "", fmt.Errorf("the desktop app would not open a link this long (at most %d bytes of ids)", appLinkMaxQuery)
	}
	return appLinkScheme + "://open?" + q, nil
}

// appLinkControl reports a rune the desktop app refuses in a link: a
// control or format (bidi) character, as its hasControl reads them.
func appLinkControl(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Cf) }

// appLinkTarget is the target of this server as the desktop app names it:
// wsl:<distro> under WSL (the distro read from wslpath, as the files routes
// read the share, never from WSL_DISTRO_NAME, which a service lacks), local
// elsewhere; "" under WSL when the distro cannot be read.
func (c *cli) appLinkTarget() string {
	if c.goos != "linux" {
		return "local"
	}
	if _, err := c.run.LookPath("wslpath"); err != nil {
		return "local"
	}
	out, err := c.run.Output("/", nil, "wslpath", "-w", "/")
	root := strings.TrimRight(strings.TrimSpace(string(out)), `\`)
	if err != nil || !strings.HasPrefix(root, `\\`) || strings.ContainsAny(root, "\r\n") {
		return ""
	}
	// \\<server>\<distro>: the distro is the share's one name.
	server, distro, _ := strings.Cut(root[2:], `\`)
	if server == "" || distro == "" || strings.ContainsAny(distro, `\/:`) || strings.ContainsFunc(distro, appLinkControl) {
		return ""
	}
	return "wsl:" + distro
}

// linkInfo is the link to open and why it may not select the session.
type linkInfo struct {
	report statusReport
	// url is the address to open, "" when web is off: the panel, openApp
	// and sign-in links (loginLinkFile) read "" as web off.
	url string
	// appLink is the termote:// link of the session for the desktop app,
	// set only with web off and a session it can select; appErr says why a
	// session it would select has none.
	appLink string
	appErr  error
	notes   []string
}

// resolveLink builds the URL of sel (no session when sel.group is empty) on
// the primary address. A Herdr link selects nothing unless the server runs
// the Herdr backend, whose ids it carries. With web off there is no
// address: a session gets a termote:// link instead, which only selects it
// (so none for the home screen, nor for Herdr ids another backend lacks).
func (c *cli) resolveLink(sel deepLink, fromHerdr bool) linkInfo {
	saved, _ := c.loadConfig()
	r := c.statusReport(saved, c.savedPort(saved))
	info := linkInfo{report: r, url: r.URLs.Primary + "/"}
	foreignHerdr := fromHerdr && r.Backend != "" && r.Backend != "herdr"
	switch {
	case !r.Web:
		// No address to link to.
		info.url = ""
		if sel.group != "" && !foreignHerdr {
			info.appLink, info.appErr = sel.appLink(c.appLinkTarget())
		}
	case sel.group == "":
	case foreignHerdr:
		info.notes = append(info.notes, fmt.Sprintf("The server runs the %s backend, so the link opens its home screen (switch: termote start --mux herdr)", r.Backend))
	default:
		info.url += sel.hash()
	}
	return info
}

func (c *cli) cmdURL(args []string) error {
	var sel deepLink
	var fromHerdr, open, copyLink, showQR bool
	fs := c.newFlagSet("url")
	fs.BoolVar(&fromHerdr, "herdr", false, "")
	fs.StringVar(&sel.group, "group", "", "")
	fs.StringVar(&sel.tab, "tab", "", "")
	fs.StringVar(&sel.pane, "pane", "", "")
	fs.StringVar(&sel.view, "view", "", "")
	fs.BoolVar(&open, "open", false, "")
	fs.BoolVar(&copyLink, "copy", false, "")
	fs.BoolVar(&showQR, "qr", false, "")
	if pos, err := parseArgs(fs, args); err != nil {
		return flagErr(err)
	} else if len(pos) > 0 {
		return usageError("url takes no arguments (select with --herdr or --group/--tab/--pane)")
	}
	switch {
	case fromHerdr && (sel.group != "" || sel.tab != "" || sel.pane != ""):
		return usageError("--herdr reads the session from Herdr; leave out --group, --tab and --pane")
	case fromHerdr:
		view := sel.view
		l, err := c.herdrContext()
		if err != nil {
			return usageError("%v", err)
		}
		sel, sel.view = l, view
	case (sel.group == "") != (sel.tab == "") || sel.pane != "" && sel.tab == "":
		return usageError("--group and --tab go together, and --pane needs both")
	}
	if sel.view != "" && !slices.Contains(linkViews, sel.view) {
		return usageError("--view is one of %s", strings.Join(linkViews, ", "))
	}
	info := c.resolveLink(sel, fromHerdr)
	if !info.report.Running {
		return errors.New("Termote is not running; start it: termote start")
	}
	link := info.url
	if !info.report.Web {
		switch {
		case info.appErr != nil:
			return info.appErr
		case info.appLink == "":
			return errWebOff
		}
		link = info.appLink
	}
	// stdout carries the link alone, so `$(termote url)` gets just that.
	for _, n := range info.notes {
		fmt.Fprintf(c.errOut, "%s %s\n", c.paint(ansiYellow, "[WARN]"), n)
	}
	fmt.Fprintln(c.out, link)
	if showQR {
		fmt.Fprint(c.out, qrText(link))
	}
	if copyLink {
		via, err := c.copyText(link)
		if err != nil {
			return err
		}
		fmt.Fprintf(c.errOut, "%s Copied the link (%s)\n", c.paint(ansiGreen, "[INFO]"), via)
	}
	if open && !info.report.Web {
		// Straight to the desktop app, never through openApp: web off has
		// no port to post a sign-in token to.
		if err := c.openURL(link); err != nil {
			return err
		}
		fmt.Fprintf(c.errOut, "%s If the desktop app did not open, it may not be installed or set to open termote:// links\n", c.paint(ansiGreen, "[INFO]"))
		return nil
	}
	if open {
		unsigned, err := c.openApp(info)
		// stderr, as the notes: stdout carries the link alone.
		if err == nil && unsigned != "" {
			fmt.Fprintf(c.errOut, "%s Opened the link without signing in: %s\n", c.paint(ansiYellow, "[WARN]"), unsigned)
		} else if err == nil {
			// A sign-in link file opens in the app the system gives .html
			// files, which may be an editor.
			fmt.Fprintf(c.errOut, "%s If no browser opened, open the link above\n", c.paint(ansiGreen, "[INFO]"))
		}
		return err
	}
	return nil
}

// qrText draws text as a QR code with half blocks, two modules per line.
// Light modules are drawn, so it reads on a dark terminal, with a two-module
// quiet zone; "" when text does not fit a QR code.
func qrText(text string) string {
	code, err := qr.Encode(text, qr.L)
	if err != nil {
		return ""
	}
	const quiet = 2
	light := func(x, y int) bool { return !code.Black(x, y) }
	var b strings.Builder
	for y := -quiet; y < code.Size+quiet; y += 2 {
		for x := -quiet; x < code.Size+quiet; x++ {
			top, bottom := light(x, y), light(x, y+1) && y+1 < code.Size+quiet
			switch {
			case top && bottom:
				b.WriteString("█")
			case top:
				b.WriteString("▀")
			case bottom:
				b.WriteString("▄")
			default:
				b.WriteString(" ")
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}

// openURL opens url in the default browser (a termote:// link in the
// desktop app), without a shell.
func (c *cli) openURL(url string) error {
	var openers [][]string
	switch c.goos {
	case "darwin":
		openers = [][]string{{"open"}}
	case "windows":
		openers = [][]string{{"rundll32", "url.dll,FileProtocolHandler"}}
	default:
		openers = [][]string{{"xdg-open"}, {"wslview"}}
		if strings.HasPrefix(url, appLinkScheme+":") {
			// Under WSL, wslview hands the link to Windows, whose desktop
			// app opens it; xdg-open would start the Linux one in WSLg.
			openers = [][]string{{"wslview"}, {"xdg-open"}}
		}
	}
	var failed error
	for _, o := range openers {
		if _, err := c.run.LookPath(o[0]); err != nil {
			continue
		}
		// One that fails (xdg-open on WSL without a Linux browser) leaves
		// the next one to try.
		if err := c.run.RunQuiet("", o[0], append(o[1:], url)...); err != nil {
			failed = fmt.Errorf("%s could not open the browser: %v", o[0], err)
			continue
		}
		return nil
	}
	if failed != nil {
		return failed
	}
	return fmt.Errorf("no program to open a browser was found (looked for %s)", openers[0][0])
}

// copyText puts text on the clipboard: through the system's clipboard
// command, else OSC 52 when stdout is a terminal (it then reaches the
// clipboard of the terminal in front, also over SSH). via names the way.
func (c *cli) copyText(text string) (via string, err error) {
	var tools [][]string
	switch c.goos {
	case "darwin":
		tools = [][]string{{"pbcopy"}}
	case "windows":
		tools = [][]string{{"clip"}}
	default:
		tools = [][]string{{"wl-copy"}, {"xclip", "-selection", "clipboard"}, {"xsel", "--clipboard", "--input"}, {"clip.exe"}}
	}
	for _, t := range tools {
		if _, err := c.run.LookPath(t[0]); err != nil {
			continue
		}
		if c.run.RunQuiet(text, t[0], t[1:]...) == nil {
			return t[0], nil
		}
	}
	if c.outTTY {
		fmt.Fprintf(c.out, "\033]52;c;%s\a", base64.StdEncoding.EncodeToString([]byte(text)))
		return "through the terminal", nil
	}
	return "", errors.New("no clipboard command was found (wl-copy, xclip, xsel, pbcopy or clip)")
}
