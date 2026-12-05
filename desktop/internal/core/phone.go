package core

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"rsc.io/qr"
)

// Open on your phone: Settings > Termote on this computer lists the
// addresses a phone can reach the target's Termote at, makes a pairing code
// for one of them (a QR code of <address>/pair?code=<code>) and shows the
// saved password, each by running the target's own CLI as the user would:
//
//   - Addresses: `status --json --no-probe`'s urls, without the loopback,
//     each labelled (LAN by the interface that holds it here, Tailscale,
//     Cloudflare). A LAN address of a virtual interface (Docker, a VM's
//     bridge, a VPN) is hidden. A WSL target in NAT mode (the default) has
//     none a phone reaches: the page says WSL needs mirrored mode.
//   - Pair: `pair --json --role=<r> --name=<n> --expires=<e>`, after the
//     user said yes in a native dialog that names the access and how long
//     it lasts; at most phoneMintMax codes per phoneMintWindow, counted
//     apart from automatic pairing's.
//   - Password: `show-password --json`, after a native dialog.
//
// The page sends an address's index in the list and typed values, never a
// URL nor an argv: the link in the QR code is built only from an address the
// target's Termote reported. Both the code and the password go only to the
// page that asked (no-store), never to a log, an argv or a file. Both are
// refused unless the app's own session is a full device (or the password):
// a view-only session cannot get a full code or the password through the
// app.

const (
	// phoneMintWindow and phoneMintMax bound the codes the page makes for
	// one target.
	phoneMintWindow = 10 * time.Minute
	phoneMintMax    = 5
	// phoneBodyMax bounds a request's body.
	phoneBodyMax = 1 << 10
	// phoneNameMax is the server's maxDeviceName, in bytes.
	phoneNameMax = 64
	// phoneDefaultName names a device the page gave no name.
	phoneDefaultName = "Phone"
	// pairCodeTTL is how long a code waits for its device (the server's).
	pairCodeTTL = 5 * time.Minute
)

// phoneExpires are the device lifetimes the page offers, as `pair
// --expires` takes them, with the words the dialog uses.
var phoneExpires = map[string]string{
	"1d":    "1 day",
	"7d":    "7 days",
	"30d":   "30 days",
	"90d":   "90 days",
	"never": "no time limit",
}

// The kinds of address.
const (
	AddrLAN        = "lan"
	AddrTailnet    = "tailnet" // a Tailscale IP of this computer, with --lan
	AddrTailscale  = "tailscale"
	AddrCloudflare = "cloudflare"
)

// PhoneAddress is one address a phone may open.
type PhoneAddress struct {
	URL  string `json:"url"`
	Kind string `json:"kind"`
	// Iface is the network interface holding a LAN address, "" unknown.
	Iface string `json:"iface,omitempty"`
	// QR is a QR code of URL alone (a PNG data URL): the phone then signs
	// in with the password.
	QR string `json:"qr,omitempty"`
}

// PhoneAddresses is what GET /desktop/phone/addresses answers.
type PhoneAddresses struct {
	// Running: the server answers.
	Running bool `json:"running"`
	Web     bool `json:"web"`
	LAN     bool `json:"lan"`
	// Auth: sign-in is on (a code pairs a device; there is a password).
	Auth bool `json:"auth"`
	// WSLNAT: the target is a WSL distro in NAT mode, which no phone
	// reaches; its LAN addresses are left out.
	WSLNAT bool `json:"wslNat"`
	// Hidden counts the LAN addresses of virtual interfaces left out.
	Hidden    int            `json:"hidden"`
	Addresses []PhoneAddress `json:"addresses"`
}

// PhonePairRequest is what the page asks for: a code for the address at
// index Address, a device of Role valid for Expires, named Name.
type PhonePairRequest struct {
	Address int    `json:"address"`
	Role    string `json:"role"`
	Name    string `json:"name"`
	Expires string `json:"expires"`
}

// PhonePairAnswer is a code made: the link and its QR code (a PNG data URL).
// Made is false when the user said no.
type PhonePairAnswer struct {
	Made      bool   `json:"made"`
	Code      string `json:"code,omitempty"`
	URL       string `json:"url,omitempty"`
	QR        string `json:"qr,omitempty"`
	Role      string `json:"role,omitempty"`
	ExpiresIn int    `json:"expiresIn,omitempty"`
	ValidFor  int64  `json:"validFor"`
}

// PhonePassword is the native server's sign-in, once the user said yes.
type PhonePassword struct {
	Shown    bool   `json:"shown"`
	User     string `json:"user,omitempty"`
	Password string `json:"password,omitempty"`
}

// PhoneConfirm is the native dialog's question before a code is made.
type PhoneConfirm struct {
	Message string
	Risky   bool
}

// PhoneError is a refusal with the code the page reads.
type PhoneError struct {
	Status int
	Code   string
	Msg    string
}

func (e *PhoneError) Error() string { return e.Msg }

func phoneErr(status int, code, format string, a ...any) error {
	return &PhoneError{Status: status, Code: code, Msg: fmt.Sprintf(format, a...)}
}

// The refusals the routes share.
var (
	errPhoneNotFull   = phoneErr(http.StatusForbidden, "not_full", "the app is signed in as a view-only device: pair it with full access first")
	errPhoneSignedOut = phoneErr(http.StatusForbidden, "signed_out", "the app is not signed in to Termote")
	errPhoneSigninOff = phoneErr(http.StatusConflict, "signin_off", "sign-in is off: there is no code to make nor password to show")
	errPhoneBusy      = phoneErr(http.StatusConflict, "busy", "the app is already asking")
	errPhoneLimit     = phoneErr(http.StatusTooManyRequests, "limit", "too many codes made just now; wait a few minutes")
	errPhoneContainer = phoneErr(http.StatusConflict, "container", "Termote runs in a container there: make the code in a terminal with termote pair")
	errPhoneNoPass    = phoneErr(http.StatusNotFound, "no_password", "no password is saved for this Termote")
	errPhoneOld       = phoneErr(http.StatusUpgradeRequired, "old", "this Termote is too old to show its password to the app; update it, then try again")
)

// Phone serves the routes above for the targets.
type Phone struct {
	Run Runner
	// Iface names the interface of this computer that holds ip ("" when
	// none does).
	Iface func(ip netip.Addr) string
	// WSLMode reads the networkingMode of WSL's .wslconfig ("" when unset).
	WSLMode func() string
	now     func() time.Time

	mu    sync.Mutex
	mints map[string][]time.Time
	// asking holds the targets whose dialog is open.
	asking map[string]bool
}

// NewPhone returns the phone access of the targets, run with their CLI.
func NewPhone() *Phone {
	return &Phone{Run: RunCommand, Iface: localIface, WSLMode: wslNetworkingMode}
}

func (p *Phone) clock() time.Time {
	if p.now != nil {
		return p.now()
	}
	return time.Now()
}

// virtualIfacePrefixes start the (lowercased) names of the interfaces a
// phone never reaches the computer through: containers, VMs' bridges and
// host-only networks, VPN tunnels, WSL's own.
var virtualIfacePrefixes = []string{
	"docker", "br-", "veth", "virbr", "vmnet", "vboxnet", "lxc", "lxd", "cni", "flannel", "podman", "kube", "cali",
	"weave", "zt", "wg", "tun", "tap", "utun", "ppp", "ipsec", "nordlynx", "bridge", "vnic", "vethernet",
	"virtualbox", "vmware", "hyper-v", "loopback", "npcap", "bluetooth",
}

func virtualIface(name string) bool {
	n := strings.ToLower(name)
	return slices.ContainsFunc(virtualIfacePrefixes, func(p string) bool { return strings.HasPrefix(n, p) })
}

// tailnetPrefix is Tailscale's address range (CGNAT, 100.64.0.0/10).
var tailnetPrefix = netip.MustParsePrefix("100.64.0.0/10")

// Addresses lists where a phone reaches t's Termote.
func (p *Phone) Addresses(ctx context.Context, t Target) (PhoneAddresses, error) {
	st, err := ReadStatus(ctx, p.Run, t)
	if err != nil {
		return PhoneAddresses{}, err
	}
	a := PhoneAddresses{Running: st.healthy(), Web: st.Web, LAN: st.LAN, Auth: st.Auth == nil || *st.Auth, Addresses: []PhoneAddress{}}
	if !a.Running || !a.Web {
		return a, nil
	}
	a.WSLNAT = t.Distro != "" && !strings.EqualFold(strings.TrimSpace(p.wslMode()), "mirrored")
	for _, raw := range st.URLs.LAN {
		u, ip, ok := phoneURL(raw, "http")
		if !ok {
			continue
		}
		if a.WSLNAT {
			a.Hidden++
			continue
		}
		iface := ""
		if p.Iface != nil {
			iface = p.Iface(ip)
		}
		switch {
		case tailnetPrefix.Contains(ip):
			a.Addresses = append(a.Addresses, PhoneAddress{URL: u, Kind: AddrTailnet, Iface: iface})
		case iface != "" && virtualIface(iface):
			a.Hidden++
		default:
			a.Addresses = append(a.Addresses, PhoneAddress{URL: u, Kind: AddrLAN, Iface: iface})
		}
	}
	if u, _, ok := phoneURL(st.URLs.Tailscale, "https"); ok {
		a.Addresses = append(a.Addresses, PhoneAddress{URL: u, Kind: AddrTailscale})
	}
	if u, _, ok := phoneURL(st.URLs.Cloudflare, "https"); ok {
		a.Addresses = append(a.Addresses, PhoneAddress{URL: u, Kind: AddrCloudflare})
	}
	for i := range a.Addresses {
		a.Addresses[i].QR = qrDataURL(a.Addresses[i].URL + "/")
	}
	return a, nil
}

// qrDataURL is a QR code of text as a PNG data URL ("" when it does not
// fit one).
func qrDataURL(text string) string {
	c, err := qr.Encode(text, qr.M)
	if err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(c.PNG())
}

func (p *Phone) wslMode() string {
	if p.WSLMode == nil {
		return ""
	}
	return p.WSLMode()
}

// phoneURL is raw as an origin a phone may open: scheme (http for a LAN
// address, https for a name), a host that is not this computer's loopback,
// nothing after the port. ip is the host's address when it is one.
func phoneURL(raw, scheme string) (string, netip.Addr, bool) {
	u, err := url.Parse(raw)
	if raw == "" || err != nil || u.Scheme != scheme || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(u.Path != "" && u.Path != "/") || hasControl(raw) {
		return "", netip.Addr{}, false
	}
	host := u.Hostname()
	ip, err := netip.ParseAddr(host)
	if scheme == "http" && (err != nil || !ip.Is4()) {
		return "", netip.Addr{}, false
	}
	if err == nil && (ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast()) {
		return "", netip.Addr{}, false
	}
	if err != nil && (strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost")) {
		return "", netip.Addr{}, false
	}
	return u.Scheme + "://" + u.Host, ip, true
}

// localIface names the up interface of this computer that holds ip.
func localIface(ip netip.Addr) string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok {
				if got, ok := netip.AddrFromSlice(ipn.IP); ok && got.Unmap() == ip {
					return ifc.Name
				}
			}
		}
	}
	return ""
}

// wslNetworkingMode reads [wsl2] networkingMode from the user's .wslconfig
// ("" when there is none: WSL then runs in NAT mode).
func wslNetworkingMode() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	f, err := os.Open(filepath.Join(home, ".wslconfig"))
	if err != nil {
		return ""
	}
	defer f.Close()
	return parseWSLConfigMode(bufio.NewScanner(f))
}

// parseWSLConfigMode reads networkingMode from the [wsl2] section of an
// INI file: keys and sections case-insensitive, # and ; start comments.
func parseWSLConfigMode(s *bufio.Scanner) string {
	section, mode := "", ""
	for s.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(s.Text(), "\ufeff"))
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || section != "wsl2" || !strings.EqualFold(strings.TrimSpace(k), "networkingMode") {
			continue
		}
		v, _, _ = strings.Cut(v, "#")
		v, _, _ = strings.Cut(v, ";")
		mode = strings.Trim(strings.TrimSpace(v), `"`)
	}
	return mode
}

// Validate checks the values of r as `pair` checks them.
func (r *PhonePairRequest) Validate() error {
	if r.Role != "full" && r.Role != "view" {
		return phoneErr(http.StatusBadRequest, "bad_request", "role: %q is not view or full", r.Role)
	}
	if _, ok := phoneExpires[r.Expires]; !ok {
		return phoneErr(http.StatusBadRequest, "bad_request", "expires: %q is not offered", r.Expires)
	}
	if r.Name == "" {
		r.Name = phoneDefaultName
	}
	if len(r.Name) > phoneNameMax || !utf8.ValidString(r.Name) || strings.TrimSpace(r.Name) != r.Name || hasControl(r.Name) {
		return phoneErr(http.StatusBadRequest, "bad_request", "name: use 1 to %d bytes, without control characters or spaces around it", phoneNameMax)
	}
	return nil
}

// phonePairArgs mints a code for the page's device: each value one
// argument, --flag=value.
func phonePairArgs(r PhonePairRequest) []string {
	return pairArgsFor(r.Role, r.Name, r.Expires)
}

// PhoneConfirmText is the dialog's question before a code for r at addr.
func PhoneConfirmText(target, addr string, r PhonePairRequest) PhoneConfirm {
	access := "view only: it sees your terminals but cannot type in them"
	if r.Role == "full" {
		access = "full access"
	}
	lasts := "for " + phoneExpires[r.Expires]
	if r.Expires == "never" {
		lasts = "with no time limit"
	}
	msg := fmt.Sprintf("Make a pairing code for a device named %q, with %s, signed in %s?\n\nThe QR code opens %s on Termote on %s. It works once, within 5 minutes.",
		r.Name, access, lasts, addr, target)
	if r.Role == "full" {
		msg += "\n\n⚠ Whoever scans it can type in every terminal and change your files, as you can. Show it only to your own phone."
	}
	return PhoneConfirm{Message: msg, Risky: r.Role == "full"}
}

// begin marks t's dialog open, after checking the codes' limit when mint;
// end closes it.
func (p *Phone) begin(t Target, mint bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.asking[t.ID] {
		return errPhoneBusy
	}
	if mint {
		now := p.clock()
		kept := p.mints[t.ID][:0]
		for _, at := range p.mints[t.ID] {
			if now.Sub(at) < phoneMintWindow {
				kept = append(kept, at)
			}
		}
		if p.mints == nil {
			p.mints = map[string][]time.Time{}
		}
		p.mints[t.ID] = kept
		if len(kept) >= phoneMintMax {
			return errPhoneLimit
		}
	}
	if p.asking == nil {
		p.asking = map[string]bool{}
	}
	p.asking[t.ID] = true
	return nil
}

func (p *Phone) end(t Target) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.asking, t.ID)
}

// counted marks a code minted for t.
func (p *Phone) counted(t Target) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.mints[t.ID] = append(p.mints[t.ID], p.clock())
}

// Pair makes a code for the address r names, once full (the app's session
// is a full device) passes and confirm (the native dialog) says yes.
func (p *Phone) Pair(ctx context.Context, t Target, full func(context.Context) error, r PhonePairRequest, confirm func(PhoneConfirm) bool) (PhonePairAnswer, error) {
	if err := r.Validate(); err != nil {
		return PhonePairAnswer{}, err
	}
	addrs, err := p.Addresses(ctx, t)
	if err != nil {
		return PhonePairAnswer{}, err
	}
	if r.Address < 0 || r.Address >= len(addrs.Addresses) {
		return PhonePairAnswer{}, phoneErr(http.StatusBadRequest, "bad_request", "address: %d is not in the list", r.Address)
	}
	if !addrs.Auth {
		return PhonePairAnswer{}, errPhoneSigninOff
	}
	if err := full(ctx); err != nil {
		return PhonePairAnswer{}, err
	}
	addr := addrs.Addresses[r.Address].URL
	if err := p.begin(t, true); err != nil {
		return PhonePairAnswer{}, err
	}
	defer p.end(t)
	if !confirm(PhoneConfirmText(t.Label, addr, r)) {
		return PhonePairAnswer{}, nil
	}
	p.counted(t)
	out, err := runPair(context.WithoutCancel(ctx), p.Run, t.Command(phonePairArgs(r)...))
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return PhonePairAnswer{}, errors.New("termote did not answer in time")
		}
		if ans := pairRefusal(err); ans.Error == "auto_too_many_codes" {
			return PhonePairAnswer{}, phoneErr(http.StatusConflict, "too_many_codes", "too many pairing codes are waiting; use one or wait 5 minutes")
		}
		return PhonePairAnswer{}, cliRefusal(err)
	}
	made, ans := parsePairJSONRole(out, r.Role)
	switch ans.Error {
	case "":
	case "auto_container":
		return PhonePairAnswer{}, errPhoneContainer
	default:
		return PhonePairAnswer{}, errors.New("termote gave no pairing code")
	}
	link := addr + "/pair?" + url.Values{"code": {made.Code}}.Encode()
	code := qrDataURL(link)
	if code == "" {
		return PhonePairAnswer{}, errors.New("cannot draw the QR code")
	}
	left := made.ExpiresAt.Sub(p.clock())
	if left <= 0 || left > pairCodeTTL {
		left = pairCodeTTL
	}
	return PhonePairAnswer{
		Made: true, Code: made.Code, URL: link, Role: r.Role, ValidFor: made.ValidFor,
		QR:        code,
		ExpiresIn: int(left.Round(time.Second) / time.Second),
	}, nil
}

// showPasswordJSON is what `show-password --json` prints.
type showPasswordJSON struct {
	User      string `json:"user"`
	Native    string `json:"native"`
	Container string `json:"container"`
}

// Password shows the native server's password, once full passes and
// confirm (the native dialog) says yes.
func (p *Phone) Password(ctx context.Context, t Target, full func(context.Context) error, confirm func() bool) (PhonePassword, error) {
	if err := full(ctx); err != nil {
		return PhonePassword{}, err
	}
	if err := p.begin(t, false); err != nil {
		return PhonePassword{}, err
	}
	defer p.end(t)
	if !confirm() {
		return PhonePassword{}, nil
	}
	out, err := runPair(context.WithoutCancel(ctx), p.Run, t.Command("show-password", "--json"))
	if err != nil {
		if optionFlagRefused(err, "json") {
			return PhonePassword{}, errPhoneOld
		}
		return PhonePassword{}, cliRefusal(err)
	}
	var sp showPasswordJSON
	if len(out) > autoPairMaxOut || json.Unmarshal(out, &sp) != nil {
		return PhonePassword{}, errors.New("termote gave no answer to read")
	}
	if sp.Native == "" {
		return PhonePassword{}, errPhoneNoPass
	}
	return PhonePassword{Shown: true, User: sp.User, Password: sp.Native}, nil
}

// SessionFull reports whether b's session is a full device or the
// password: the server lists its devices only to one (requireWriteRole).
func SessionFull(ctx context.Context, b *Backend) error {
	var v struct{}
	code, err := b.GetJSON(ctx, "/api/mux/devices", &v)
	switch {
	case err != nil && code == 0:
		return err
	case code == http.StatusOK:
		return nil
	case code == http.StatusForbidden:
		return errPhoneNotFull
	case code == http.StatusUnauthorized:
		return errPhoneSignedOut
	case code == http.StatusNotImplemented:
		return errPhoneSigninOff
	}
	return fmt.Errorf("the server answered HTTP %d", code)
}

// PasswordConfirmText is the dialog's question before the password of
// target shows.
func PasswordConfirmText(target string) string {
	return "Show the password of Termote on " + target + "?\n\n" +
		"It shows in the app's window until you leave the section. Whoever has it controls your terminals from any browser that reaches Termote. " +
		"Pairing your phone with a QR code is safer: a paired device can be signed out alone."
}
