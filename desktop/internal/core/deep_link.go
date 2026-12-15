package core

import (
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"
)

// Deep links: termote://open?group=<id>&tab=<id>[&pane=<id>][&view=<view>]
// [&target=local|wsl:<distro>] opens the app on one tab or pane. Any web
// page or local program can open such a link, so it only ever selects a
// pane, in the app's own window: it never sends the window to another
// address, to a file, to Settings or to a dialog. Its form is fixed: host
// open, no user, port, path or fragment, only the five names, each at most
// once, each value of at most deepLinkMaxValue bytes without a control
// character. A link that is not exactly that is dropped whole, never
// guessed at; a view outside LinkViews is left out and the link kept.
//
// The link becomes the app's own address of the pane (AppLink), which
// carries local=1: the page shows the pane without asking the server to
// select it, so a tmux client of the user's own keeps its window and focus.

// DeepLinkScheme is the scheme the app registers.
const DeepLinkScheme = "termote"

const (
	// deepLinkMaxValue bounds one value of a link, decoded.
	deepLinkMaxValue = 256
	// deepLinkMaxQuery bounds the query of a link once encoded again.
	deepLinkMaxQuery = 1024
	// deepLinkMaxRaw bounds a link as given, before it is read.
	deepLinkMaxRaw = 4096
)

// LinkViews are the views of a pane a link may name: the pane's main views
// (pwa/src/view-ids.ts). termote url (linkViews in server/cli_url.go)
// offers the same, which a test checks.
var LinkViews = []string{"terminal", "chat", "files", "changes", "tasks"}

// deepLinkNames are the names a link's query may hold, in the order the
// link is written again.
var deepLinkNames = []string{"group", "tab", "pane", "view", "target"}

// DeepLink is a link checked: the tab (and pane) to open, the view, and the
// target it names ("" for the one the app has open).
type DeepLink struct {
	Group, Tab, Pane, View, Target string
}

// LinkArg is the link this launch was given: only when the command line
// holds exactly one argument and it starts with the scheme. A link is never
// read among other arguments.
func LinkArg(args []string) (string, bool) {
	if len(args) != 1 || !strings.HasPrefix(strings.ToLower(args[0]), DeepLinkScheme+":") {
		return "", false
	}
	return args[0], true
}

// ParseDeepLink reads a link given to the app: false for anything that is
// not one of its exact form.
func ParseDeepLink(raw string) (DeepLink, bool) {
	if len(raw) > deepLinkMaxRaw || strings.ContainsRune(raw, '#') || hasControl(raw) {
		return DeepLink{}, false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != DeepLinkScheme || u.Opaque != "" || u.User != nil ||
		u.Host != "open" || (u.Path != "" && u.Path != "/") || u.Fragment != "" {
		return DeepLink{}, false
	}
	return parseDeepLinkQuery(u.RawQuery)
}

// ParseDeepLinkQuery reads the query of a link (what the instance channel
// carries): the same checks as ParseDeepLink.
func ParseDeepLinkQuery(q string) (DeepLink, bool) {
	return ParseDeepLink(DeepLinkScheme + "://open?" + q)
}

func parseDeepLinkQuery(q string) (DeepLink, bool) {
	if q == "" {
		return DeepLink{}, false
	}
	seen := map[string]string{}
	for _, pair := range strings.Split(q, "&") {
		name, raw, ok := strings.Cut(pair, "=")
		if !ok || !slices.Contains(deepLinkNames, name) {
			return DeepLink{}, false
		}
		if _, dup := seen[name]; dup {
			return DeepLink{}, false
		}
		v, err := url.QueryUnescape(raw)
		if err != nil || !deepLinkValue(v) {
			return DeepLink{}, false
		}
		seen[name] = v
	}
	l := DeepLink{Group: seen["group"], Tab: seen["tab"], Pane: seen["pane"], View: seen["view"], Target: seen["target"]}
	if l.Group == "" || l.Tab == "" {
		return DeepLink{}, false
	}
	if l.Target != "" && !deepLinkTarget(l.Target) {
		return DeepLink{}, false
	}
	if l.View != "" && !slices.Contains(LinkViews, l.View) {
		// A view the app does not know: the pane opens on its own.
		l.View = ""
	}
	if len(l.Query()) > deepLinkMaxQuery {
		return DeepLink{}, false
	}
	return l, true
}

// deepLinkValue reports a value a link may hold: not empty, a dot or two,
// of at most deepLinkMaxValue bytes of UTF-8 without a control character.
func deepLinkValue(v string) bool {
	return v != "" && v != "." && v != ".." && len(v) <= deepLinkMaxValue && utf8.ValidString(v) && !hasControl(v)
}

// deepLinkTarget reports a target a link may name: local, or wsl: and a
// distro (which the app then finds among its own targets).
func deepLinkTarget(t string) bool {
	if t == LocalTarget {
		return true
	}
	d, ok := strings.CutPrefix(t, "wsl:")
	return ok && d != "" && !strings.ContainsAny(d, `/\:`)
}

// Query is the link's query, written again from its fields in a fixed
// order (encodeURIComponent): what the instance channel carries, never the
// bytes the link came with.
func (l DeepLink) Query() string {
	var parts []string
	for _, f := range []struct{ name, v string }{
		{"group", l.Group}, {"tab", l.Tab}, {"pane", l.Pane}, {"view", l.View}, {"target", l.Target},
	} {
		if f.v != "" {
			parts = append(parts, f.name+"="+encodeURIComponent(f.v))
		}
	}
	return strings.Join(parts, "&")
}

// AppLink is the app's address of the link's tab or pane:
// /#/s/<group>/<tab>[/<pane>]?[view=<view>&]local=1, which ValidLink takes.
func (l DeepLink) AppLink() string {
	link := "/#/s/" + encodeURIComponent(l.Group) + "/" + encodeURIComponent(l.Tab)
	if l.Pane != "" {
		link += "/" + encodeURIComponent(l.Pane)
	}
	link += "?"
	if l.View != "" {
		link += "view=" + l.View + "&"
	}
	return link + "local=1"
}

// LinkTarget is the target of targets a link names, current for none: false
// when the app has no such target. In WSLg the app's own distro (ownDistro,
// its WSL_DISTRO_NAME) is this computer's target.
func LinkTarget(l DeepLink, targets []Target, current Target, ownDistro string) (Target, bool) {
	id := l.Target
	switch {
	case id == "":
		return current, true
	case ownDistro != "" && id == "wsl:"+ownDistro:
		id = LocalTarget
	}
	for _, t := range targets {
		if t.ID == id {
			return t, true
		}
	}
	return Target{}, false
}

// hasLinkArg reports whether any argument starts with the link scheme, the
// way a launcher that split a link into arguments leaves it.
func hasLinkArg(args []string) bool {
	for _, a := range args {
		if _, link := LinkArg([]string{a}); link {
			return true
		}
	}
	return false
}
