package core

import (
	"fmt"
	"slices"
	"strings"
)

// StartConfirm is the native dialog's question before a change of the start
// options: what changes and who it lets in. Risky marks a change that opens
// the server to more people or programs, or signs every device out; its
// dialog's default button is Cancel.
type StartConfirm struct {
	Message string
	Risky   bool
}

// added are the entries of next that cur lacks.
func added(cur, next []string) []string {
	var out []string
	for _, v := range next {
		if !slices.Contains(cur, v) {
			out = append(out, v)
		}
	}
	return out
}

// StartConfirmText says what applying p does on target.
func StartConfirmText(target string, p StartPreview) StartConfirm {
	cur, next := p.Current, p.Next
	var risky, plain []string
	warn := func(format string, a ...any) { risky = append(risky, "⚠ "+fmt.Sprintf(format, a...)) }
	note := func(format string, a ...any) { plain = append(plain, fmt.Sprintf(format, a...)) }

	if next.NoAuth && !cur.NoAuth {
		warn("Sign-in turns off: anyone who can reach port %d controls your terminals without a password.", next.Port)
	}
	if next.NoAuth && cur.NoAuth && next.Web && !cur.Web {
		warn("The web port opens without sign-in: anyone who can reach port %d controls your terminals without a password.", next.Port)
	}
	if next.LAN && !cur.LAN {
		warn("Every device on your network can open Termote at this computer's address, port %d.", next.Port)
	}
	if next.Tailscale != "" && next.Tailscale != cur.Tailscale {
		warn("Every device of your tailnet can open Termote at https://%s.", next.Tailscale)
	}
	if next.Cloudflare != "" && next.Cloudflare != cur.Cloudflare {
		warn("The Internet can reach Termote through your Cloudflare Tunnel at https://%s: put Cloudflare Access in front of it.", next.Cloudflare)
	}
	for _, h := range added(cur.AllowHosts, next.AllowHosts) {
		warn("A browser that opens Termote as %s is let in.", h)
	}
	for _, u := range added(cur.AllowLocalUsers, next.AllowLocalUsers) {
		warn("The account %s on this computer gets a shell with your rights.", u)
	}
	if next.AllowHerdrNoAuth && !cur.AllowHerdrNoAuth || next.AllowHcNoAuth && !cur.AllowHcNoAuth {
		warn("Every program of yours can control the terminals through the backend's socket, without a password.")
	}
	if next.ProxyClientHeader != "" && next.ProxyClientHeader != cur.ProxyClientHeader {
		warn("Termote takes the client's address from %s: right only when Termote sits behind that proxy; otherwise anyone can fake their address.", next.ProxyClientHeader)
	}
	if next.DevicesWillSignOut {
		warn("Every phone, other computer and this app has to pair again; the app pairs itself again.")
	}
	for _, d := range added(cur.AllowPaths, next.AllowPaths) {
		note("%s shows in Files for every paired device.", d)
	}
	if next.Mux != cur.Mux {
		note("The open tabs belong to %s: they keep running, but show again only once you switch back to it.", cur.Mux)
	}
	if next.Web && cur.Web && next.Port != cur.Port {
		note("Links to port %d stop working; Termote answers on port %d.", cur.Port, next.Port)
	}
	if p.Fresh {
		note("A new password is set; see it with termote show-password.")
	}
	for _, w := range next.Warnings {
		note("Termote says: %s", w)
	}
	if cur.HasService {
		note("Termote on %s restarts: other devices lose their connection for a few seconds.", target)
	} else {
		note("Termote on %s starts with these options.", target)
	}
	return StartConfirm{
		Message: "Change the options of Termote on " + target + "?\n\n" + strings.Join(append(risky, plain...), "\n\n"),
		Risky:   len(risky) > 0,
	}
}
