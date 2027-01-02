package core

import (
	"cmp"
	"slices"
	"strings"
)

// Turning web access off, from the menu (WebOffChange) or in Settings, clears
// what opens Termote beyond this computer: the CLI refuses --web=false with
// it. The app keeps two things about it per target, in settings.json: what
// was on when web access went off, which the menu offers to open again
// (web_restore.go), and the last name each option used, which Settings shows
// beside the option's switch while it is off. The page reads those names (GET
// /desktop/start-options) and nothing it sends writes either: both come from
// the target's CLI, after a change the app applied, and are checked again
// when read back, since the file is the user's to edit.

// RemoteAccess is what opens Termote beyond this computer. None of it is a
// secret.
type RemoteAccess struct {
	LAN bool `json:"lan,omitempty"`
	RemoteNames
}

// RemoteNames are its options that take a name.
type RemoteNames struct {
	Tailscale         string `json:"tailscale,omitempty"`
	Cloudflare        string `json:"cloudflare,omitempty"`
	ProxyClientHeader string `json:"proxyClientHeader,omitempty"`
}

// RemoteMemory is what the app remembers of a target's remote access.
type RemoteMemory struct {
	// WebOff is what was on when web access went off; empty once it is on.
	WebOff RemoteAccess `json:"webOff,omitzero"`
	// LastNames are the names each option ran with last.
	LastNames RemoteNames `json:"lastNames,omitzero"`
}

// RemoteAccessOf is what opens Termote beyond this computer with info.
func RemoteAccessOf(info StartOptionsInfo) RemoteAccess {
	return RemoteAccess{LAN: info.LAN, RemoteNames: RemoteNames{
		Tailscale: info.Tailscale, Cloudflare: info.Cloudflare, ProxyClientHeader: info.ProxyClientHeader,
	}}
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

// KeepRemoteAccess updates what is remembered of t after p was applied, and
// succeeded: the names in use now, else those p turned off, and, when web
// access went off, what went off with it.
func (s *SettingsStore) KeepRemoteAccess(t Target, p StartPreview) error {
	was, now := RemoteAccessOf(p.Current), RemoteAccessOf(p.Next)
	return s.changeRemote(t, func(m *RemoteMemory) {
		m.LastNames = RemoteNames{
			Tailscale:         cmpOr(now.Tailscale, was.Tailscale, m.LastNames.Tailscale),
			Cloudflare:        cmpOr(now.Cloudflare, was.Cloudflare, m.LastNames.Cloudflare),
			ProxyClientHeader: cmpOr(now.ProxyClientHeader, was.ProxyClientHeader, m.LastNames.ProxyClientHeader),
		}
		switch {
		case p.Next.Web:
			m.WebOff = RemoteAccess{}
		case p.Current.Web:
			m.WebOff = was
		}
	})
}

// ForgetWebOff drops what was on when web access went off on t: it is on
// again, or went off with nothing else on. The last names stay.
func (s *SettingsStore) ForgetWebOff(t Target) error {
	return s.changeRemote(t, func(m *RemoteMemory) { m.WebOff = RemoteAccess{} })
}

// changeRemote runs fn on what is remembered of t, and saves it when it
// differs.
func (s *SettingsStore) changeRemote(t Target, fn func(*RemoteMemory)) error {
	m := s.Load().RemoteAccess[t.ID]
	before := m
	if fn(&m); m == before {
		return nil
	}
	return s.change(func(st *Settings) {
		if st.RemoteAccess == nil {
			st.RemoteAccess = map[string]RemoteMemory{}
		}
		m := st.RemoteAccess[t.ID]
		fn(&m)
		st.RemoteAccess[t.ID] = m
	})
}

// WebOffAccess is what was on when web access went off on t; false when
// nothing was, or a value is not one the app would send.
func (s *SettingsStore) WebOffAccess(t Target) (RemoteAccess, bool) {
	r := s.Load().RemoteAccess[t.ID].WebOff
	if r == (RemoteAccess{}) || r.Change().Validate(TargetGOOS(t)) != nil {
		return RemoteAccess{}, false
	}
	return r, true
}

// LastNames are the names t's options ran with last, "" for none and for one
// the app would not send.
func (s *SettingsStore) LastNames(t Target) RemoteNames {
	n, goos := s.Load().RemoteAccess[t.ID].LastNames, TargetGOOS(t)
	if (StartChange{Tailscale: &n.Tailscale}).Validate(goos) != nil {
		n.Tailscale = ""
	}
	if (StartChange{Cloudflare: &n.Cloudflare}).Validate(goos) != nil {
		n.Cloudflare = ""
	}
	if (StartChange{ProxyClientHeader: &n.ProxyClientHeader}).Validate(goos) != nil {
		n.ProxyClientHeader = ""
	}
	return n
}

// remoteAccessLines names, in lang, each way r opens Termote beyond this
// computer, with the addresses known (urls), else its value.
func remoteAccessLines(lang string, r RemoteAccess, urls ServerURLs) string {
	var open []string
	add := func(key string, addrs ...string) {
		line := "• " + NativeText(lang, key)
		if addrs = slices.DeleteFunc(slices.Clone(addrs), func(a string) bool { return a == "" }); len(addrs) > 0 {
			line += marksOf(lang).colon + strings.Join(addrs, marksOf(lang).listComma)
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
