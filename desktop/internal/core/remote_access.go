package core

import (
	"cmp"
	"slices"
	"strings"
)

// Turning web access off, from the menu (WebOffChange) or in Settings, clears
// what opens Termote beyond this computer: the CLI refuses --web=false with
// it. The app remembers, per target, what it cleared in settings.json, and
// offers to open it again when web access is turned on in either place. No
// route of the page reads or sets these values: they come from the target's
// CLI (StartOptions.Read), and are checked again when read back, since the
// file is the user's to edit.

// RemoteAccess is what turning web access off cleared on a target. None of
// it is a secret.
type RemoteAccess struct {
	LAN               bool   `json:"lan,omitempty"`
	Tailscale         string `json:"tailscale,omitempty"`
	Cloudflare        string `json:"cloudflare,omitempty"`
	ProxyClientHeader string `json:"proxyClientHeader,omitempty"`
}

// RemoteAccessOf is what opens Termote beyond this computer with info.
func RemoteAccessOf(info StartOptionsInfo) RemoteAccess {
	return RemoteAccess{LAN: info.LAN, Tailscale: info.Tailscale, Cloudflare: info.Cloudflare, ProxyClientHeader: info.ProxyClientHeader}
}

// Change turns web access on with r.
func (r RemoteAccess) Change() StartChange {
	on := true
	return r.AddTo(StartChange{Web: &on})
}

// AddTo is c, a change that turns web access on and opens nothing else
// (StartPreview.WebOnAlone), with r opened too. It never trusts the network
// this computer is on now, which may not be the one it was on then: only the
// user trusts a network.
func (r RemoteAccess) AddTo(c StartChange) StartChange {
	on := true
	c.LeaveTrust = true
	if r.LAN {
		c.LAN = &on
	}
	if r.Tailscale != "" {
		c.Tailscale = &r.Tailscale
	}
	if r.Cloudflare != "" {
		c.Cloudflare = &r.Cloudflare
	}
	if r.ProxyClientHeader != "" {
		c.ProxyClientHeader = &r.ProxyClientHeader
	}
	return c
}

// KeepRemoteAccess remembers what turning web access off cleared on t, in
// place of what it cleared before.
func (s *SettingsStore) KeepRemoteAccess(t Target, r RemoteAccess) error {
	return s.change(func(st *Settings) {
		if st.RemoteAccess == nil {
			st.RemoteAccess = map[string]RemoteAccess{}
		}
		st.RemoteAccess[t.ID] = r
	})
}

// KeepWebChange updates what is remembered for t after p was applied, and
// succeeded. Web access that went off leaves what went off with it, if
// anything did; web access that is on with LAN, Tailscale, Cloudflare or a
// proxy header, opened again or set by the user, drops the record: those are
// the ones to remember next.
func (s *SettingsStore) KeepWebChange(t Target, p StartPreview) error {
	switch cleared := RemoteAccessOf(p.Current); {
	case p.Current.Web && !p.Next.Web && cleared != (RemoteAccess{}):
		return s.KeepRemoteAccess(t, cleared)
	case p.Next.Web && RemoteAccessOf(p.Next) != (RemoteAccess{}):
		return s.ForgetRemoteAccess(t)
	}
	return nil
}

// WebOnAlone reports a change that turns web access on and leaves LAN,
// Tailscale, Cloudflare and the proxy header off: what is remembered is on
// offer then. A change that sets one of them is the user's own choice.
func (p StartPreview) WebOnAlone() bool {
	return !p.Current.Web && p.Next.Web && RemoteAccessOf(p.Next) == RemoteAccess{}
}

// ForgetRemoteAccess drops what is remembered for t.
func (s *SettingsStore) ForgetRemoteAccess(t Target) error {
	if _, ok := s.Load().RemoteAccess[t.ID]; !ok {
		return nil
	}
	return s.change(func(st *Settings) { delete(st.RemoteAccess, t.ID) })
}

// RemoteAccess is what turning web access off cleared on t last; false when
// nothing is remembered, or a value is not one the app would send.
func (s *SettingsStore) RemoteAccess(t Target) (RemoteAccess, bool) {
	r := s.Load().RemoteAccess[t.ID]
	if r == (RemoteAccess{}) || r.Change().Validate(TargetGOOS(t)) != nil {
		return RemoteAccess{}, false
	}
	return r, true
}

// remoteAccessLines names, in lang, each way r opens Termote beyond this
// computer, with the addresses known (urls), else its value.
func remoteAccessLines(lang string, r RemoteAccess, urls ServerURLs) string {
	var open []string
	add := func(key string, addrs ...string) {
		line := "• " + NativeText(lang, key)
		if addrs = slices.DeleteFunc(slices.Clone(addrs), func(a string) bool { return a == "" }); len(addrs) > 0 {
			line += ": " + strings.Join(addrs, ", ")
		}
		open = append(open, line)
	}
	if r.LAN {
		add("web.open.lan", urls.LAN...)
	}
	if r.Tailscale != "" {
		add("web.open.tailscale", cmpOr(urls.Tailscale, r.Tailscale))
	}
	if r.Cloudflare != "" {
		add("web.open.cloudflare", cmpOr(urls.Cloudflare, r.Cloudflare))
	}
	if r.ProxyClientHeader != "" {
		add("web.open.proxy", r.ProxyClientHeader)
	}
	return strings.Join(open, "\n")
}

// WebRestoreText is the question, in lang, before web access goes on when p
// would open Termote beyond this computer as before: what opens again, the
// port, and what else the target's CLI said the change does. yesNo: the
// dialog has room for two buttons only, so it asks about opening them again
// alone, and a no leads to the question about this computer only.
func WebRestoreText(lang string, s ServerStatus, p StartPreview, yesNo bool) string {
	next := p.Next
	parts := []string{NativeText(lang, "web.confirm.restore", remoteAccessLines(lang, RemoteAccessOf(next), ServerURLs{}), next.Port)}
	add := func(key string, a ...any) { parts = append(parts, NativeText(lang, key, a...)) }
	warn := func(key string, a ...any) { parts = append(parts, "⚠ "+NativeText(lang, key, a...)) }
	if next.PortMoved {
		add("web.restore.moved", cmp.Or(next.PreviousPort, s.Port), next.Port)
	}
	if next.NoAuth {
		warn("options.webNoAuth", next.Port)
	}
	if next.DevicesWillSignOut {
		warn("options.signOut")
	}
	parts = append(parts, restoreNotes(lang, next)...)
	for _, w := range next.Warnings {
		add("options.warning", w)
	}
	if yesNo {
		add("web.restore.yesNo")
	}
	return strings.Join(parts, "\n\n")
}

// restoreNotes are, in lang, what the user has to know or do once next opens
// Termote as before: the network the app does not trust, the tunnel or proxy
// to start again.
func restoreNotes(lang string, next StartOptionsInfo) []string {
	var notes []string
	if next.LAN && next.SupportsTrustNetwork {
		notes = append(notes, NativeText(lang, "web.restore.trust"))
	}
	if next.Cloudflare != "" || next.ProxyClientHeader != "" {
		notes = append(notes, NativeText(lang, "web.restore.tunnel", next.Port))
	}
	return notes
}

// StartRestoreText is the question, in lang, before p, a change in Settings
// that turns web access on, when before (p with what is remembered) would open
// Termote as before: first what only before does, each way in with its
// warning, then all that StartConfirmText says of p, which happens either way.
// yesNo as for WebRestoreText.
func StartRestoreText(lang, target string, p, before StartPreview, yesNo bool) string {
	lines := func(p StartPreview) []string {
		risky, plain := startConfirmLines(lang, target, p)
		if p.Next.PortMoved {
			plain = append([]string{NativeText(lang, "web.restore.moved", p.Next.PreviousPort, p.Next.Port)}, plain...)
		}
		return append(risky, plain...)
	}
	either := lines(p)
	parts := []string{NativeText(lang, "options.confirm", target), NativeText(lang, "options.restore")}
	parts = append(parts, added(either, lines(before))...)
	parts = append(parts, restoreNotes(lang, before.Next)...)
	parts = append(parts, NativeText(lang, "options.either"))
	parts = append(parts, either...)
	if yesNo {
		parts = append(parts, NativeText(lang, "web.restore.yesNo"))
	}
	return strings.Join(parts, "\n\n")
}

// StartRestoreRefusedText is the question, in lang, after opening Termote as
// before with p was refused with err: why, then the one about p alone.
func StartRestoreRefusedText(lang, target string, err error, p StartPreview) string {
	return NativeText(lang, "web.restore.refused", err.Error()) + "\n\n" + StartConfirmText(lang, target, p).Message
}

// WebRestoreRefusedText is the question, in lang, after opening Termote as
// before was refused with err: why, then the one about turning web access on
// for this computer only (WebConfirmText).
func WebRestoreRefusedText(lang string, err error, s ServerStatus, next StartOptionsInfo) string {
	return NativeText(lang, "web.restore.refused", err.Error()) + "\n\n" + WebConfirmText(lang, s, true, next)
}
