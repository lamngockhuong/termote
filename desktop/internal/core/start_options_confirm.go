package core

import (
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

// StartConfirmText says, in lang, what applying p does on target.
func StartConfirmText(lang, target string, p StartPreview) StartConfirm {
	risky, plain := startConfirmLines(lang, target, p)
	return StartConfirm{
		Message: NativeText(lang, "options.confirm", target) + "\n\n" + strings.Join(append(risky, plain...), "\n\n"),
		Risky:   len(risky) > 0,
	}
}

// startConfirmLines are the lines of StartConfirmText: the ⚠ ones, and the
// others.
func startConfirmLines(lang, target string, p StartPreview) (risky, plain []string) {
	cur, next := p.Current, p.Next
	warn := func(key string, a ...any) { risky = append(risky, "⚠ "+NativeText(lang, "options."+key, a...)) }
	note := func(key string, a ...any) { plain = append(plain, NativeText(lang, "options."+key, a...)) }

	if next.NoAuth && !cur.NoAuth {
		warn("noAuth", next.Port)
	}
	if next.NoAuth && cur.NoAuth && next.Web && !cur.Web {
		warn("webNoAuth", next.Port)
	}
	if next.LAN && !cur.LAN {
		warn("lan", next.Port)
	}
	if slices.Contains(p.Flags, trustNetworkFlag) {
		note("trustNetwork")
	}
	if next.Tailscale != "" && next.Tailscale != cur.Tailscale {
		warn("tailscale", next.Tailscale)
	}
	if next.Cloudflare != "" && next.Cloudflare != cur.Cloudflare {
		warn("cloudflare", next.Cloudflare)
	}
	for _, h := range added(cur.AllowHosts, next.AllowHosts) {
		warn("host", h)
	}
	for _, u := range added(cur.AllowLocalUsers, next.AllowLocalUsers) {
		warn("localUser", u)
	}
	if next.AllowHerdrNoAuth && !cur.AllowHerdrNoAuth || next.AllowHcNoAuth && !cur.AllowHcNoAuth {
		warn("socketNoAuth")
	}
	if next.ProxyClientHeader != "" && next.ProxyClientHeader != cur.ProxyClientHeader {
		warn("proxyHeader", next.ProxyClientHeader)
	}
	if next.DevicesWillSignOut {
		warn("signOut")
	}
	for _, d := range added(cur.AllowPaths, next.AllowPaths) {
		note("path", d)
	}
	if next.Mux != cur.Mux {
		note("mux", cur.Mux)
	}
	if next.Web && cur.Web && next.Port != cur.Port {
		note("port", cur.Port, next.Port)
	}
	switch {
	case p.OwnPassword:
		note("ownPassword")
	case p.Fresh:
		note("fresh")
	}
	for _, w := range next.Warnings {
		note("warning", w)
	}
	if cur.HasService {
		note("restarts", target)
	} else {
		note("starts", target)
	}
	return risky, plain
}
