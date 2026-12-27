package core

import (
	"cmp"
	"slices"
	"strings"
)

// Turning web access off clears what opens Termote beyond this computer
// (WebOffChange): the CLI refuses --web=false with it. The app remembers, per
// target, what it cleared in settings.json, and offers to open it again when
// web access is turned on. No route of the page reads or sets these values:
// they come from the target's CLI (StartOptions.Read), and are checked again
// when read back, since the file is the user's to edit.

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

// Change turns web access on with r. It never trusts the network this
// computer is on now, which may not be the one it was on then: only the user
// trusts a network.
func (r RemoteAccess) Change() StartChange {
	on := true
	c := StartChange{Web: &on, LeaveTrust: true}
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

// ForgetRemoteAccess drops what is remembered for t: it is open again.
func (s *SettingsStore) ForgetRemoteAccess(t Target) error {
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
	if next.LAN && next.SupportsTrustNetwork {
		add("web.restore.trust")
	}
	if next.Cloudflare != "" || next.ProxyClientHeader != "" {
		add("web.restore.tunnel", next.Port)
	}
	for _, w := range next.Warnings {
		add("options.warning", w)
	}
	if yesNo {
		add("web.restore.yesNo")
	}
	return strings.Join(parts, "\n\n")
}

// WebRestoreRefusedText is the question, in lang, after opening Termote as
// before was refused with err: why, then the one about turning web access on
// for this computer only (WebConfirmText).
func WebRestoreRefusedText(lang string, err error, s ServerStatus, next StartOptionsInfo) string {
	return NativeText(lang, "web.restore.refused", err.Error()) + "\n\n" + WebConfirmText(lang, s, true, next)
}
