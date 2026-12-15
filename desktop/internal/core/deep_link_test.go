package core

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestParseDeepLink(t *testing.T) {
	long := strings.Repeat("a", deepLinkMaxValue)
	good := []struct {
		raw  string
		want DeepLink
	}{
		{"termote://open?group=%241&tab=%401", DeepLink{Group: "$1", Tab: "@1"}},
		{"termote://open/?group=w1&tab=w1%3At1&pane=w1%3At1%3Ap2&view=chat&target=local",
			DeepLink{Group: "w1", Tab: "w1:t1", Pane: "w1:t1:p2", View: "chat", Target: "local"}},
		// The scheme in any case; the names in any order.
		{"TERMOTE://open?tab=t&group=g", DeepLink{Group: "g", Tab: "t"}},
		{"termote://open?group=g&tab=t&target=wsl%3AUbuntu-24.04", DeepLink{Group: "g", Tab: "t", Target: "wsl:Ubuntu-24.04"}},
		// A view the app does not know: the link opens on the pane's own.
		{"termote://open?group=g&tab=t&view=settings", DeepLink{Group: "g", Tab: "t"}},
		{"termote://open?group=" + long + "&tab=t", DeepLink{Group: long, Tab: "t"}},
		// + reads as a space, as the page's URLSearchParams reads it.
		{"termote://open?group=a+b&tab=t", DeepLink{Group: "a b", Tab: "t"}},
	}
	for _, c := range good {
		got, ok := ParseDeepLink(c.raw)
		if !ok || got != c.want {
			t.Errorf("%q: %+v %v", c.raw, got, ok)
		}
	}
	bad := []string{
		"",
		"termote:",
		"termote://open",
		"termote://open?",
		"termote:open?group=g&tab=t",
		"http://open?group=g&tab=t",
		"termote://evil?group=g&tab=t",
		"termote://OPEN?group=g&tab=t",
		"termote://u@open?group=g&tab=t",
		"termote://u:p@open?group=g&tab=t",
		"termote://open:80?group=g&tab=t",
		"termote://open/x?group=g&tab=t",
		"termote://open?group=g&tab=t#frag",
		"termote://open?group=g&tab=t&file=a",
		"termote://open?group=g&tab=t&solo=1",
		"termote://open?group=g&tab=t&local=1",
		"termote://open?group=g&group=h&tab=t",
		"termote://open?group=g",
		"termote://open?tab=t&pane=p",
		"termote://open?group=&tab=t",
		"termote://open?group=g&tab",
		"termote://open?group=g&tab=t&",
		"termote://open?group=..&tab=t",
		"termote://open?group=.&tab=t",
		"termote://open?group=g%00&tab=t",
		"termote://open?group=g%0a&tab=t",
		"termote://open?group=g%e2%80%ae&tab=t",
		"termote://open?group=%ff&tab=t",
		"termote://open?group=%zz&tab=t",
		"termote://open?group=g\x07&tab=t",
		"termote://open?group=" + long + "a&tab=t",
		"termote://open?group=g&tab=t&target=remote",
		"termote://open?group=g&tab=t&target=wsl%3A",
		"termote://open?group=g&tab=t&target=wsl%3A..%2Fx",
		"termote://open?group=g&tab=t&view=chat%00",
		"termote://open?" + strings.Repeat("x", deepLinkMaxRaw),
		// Four values of 256 bytes: the query written again is too long.
		"termote://open?group=" + long + "&tab=" + long + "&pane=" + long + "&target=wsl%3A" + strings.Repeat("d", 250),
	}
	for _, raw := range bad {
		if l, ok := ParseDeepLink(raw); ok {
			t.Errorf("%q accepted: %+v", raw, l)
		}
	}
}

// The query is written again from the fields, and reads back the same: what
// the instance channel carries and checks again.
func TestDeepLinkQuery(t *testing.T) {
	l := DeepLink{Group: "$1", Tab: "@1 x", Pane: "%2", View: "files", Target: "wsl:Ubuntu"}
	q := l.Query()
	if q != "group=%241&tab=%401%20x&pane=%252&view=files&target=wsl%3AUbuntu" {
		t.Fatal(q)
	}
	if back, ok := ParseDeepLinkQuery(q); !ok || back != l {
		t.Fatalf("%+v %v", back, ok)
	}
	if _, ok := ParseDeepLinkQuery("group=g&tab=t#x"); ok {
		t.Fatal("a fragment through the channel")
	}
}

// The app's address of a link: the pane optional, the view before local=1,
// and ValidLink takes it.
func TestDeepLinkAppLink(t *testing.T) {
	for _, c := range []struct {
		l    DeepLink
		want string
	}{
		{DeepLink{Group: "g", Tab: "t"}, "/#/s/g/t?local=1"},
		{DeepLink{Group: "$1", Tab: "@1", Pane: "%2", View: "chat"}, "/#/s/%241/%401/%252?view=chat&local=1"},
		{DeepLink{Group: "a/b", Tab: "t", View: "tasks", Target: "local"}, "/#/s/a%2Fb/t?view=tasks&local=1"},
	} {
		got := c.l.AppLink()
		if got != c.want || !ValidLink(got) {
			t.Errorf("%+v: %q", c.l, got)
		}
	}
	for _, v := range LinkViews {
		if l := (DeepLink{Group: "g", Tab: "t", View: v}).AppLink(); !ValidLink(l) {
			t.Errorf("%s: %q refused", v, l)
		}
	}
}

// ValidLink takes a deep link's address only in its fixed form, never with
// a machine, and still every notification's.
func TestValidLinkDeepLinks(t *testing.T) {
	for _, ok := range []string{
		"/#/s/a/b?local=1", "/#/s/a/b/c?local=1", "/#/s/a/b/c?view=terminal&local=1",
		"/#/s/a/b/c", "/#/s/a/b/c?view=chat", "/?machine=0123456789abcdef#/s/a/b/c",
	} {
		if !ValidLink(ok) {
			t.Errorf("%q refused", ok)
		}
	}
	for _, bad := range []string{
		"/#/s/a/b", "/#/s/a/b?view=chat", "/#/s/a/b?local=1&view=chat", "/#/s/a/b?view=x&local=1",
		"/#/s/a/b?local=1&file=x", "/#/s/a/b?view=files&file=x&local=1", "/#/s/a/b?local=2",
		"/?machine=0123456789abcdef#/s/a/b?local=1", "/#/s/a/b/c/d?local=1", "/#/s/a/b?solo=1&local=1",
	} {
		if ValidLink(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
}

// LinkViews are the page's pane views (pwa/src/view-ids.ts), every one.
func TestLinkViewsArePWAViews(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "pwa", "src", "view-ids.ts"))
	if err != nil {
		t.Fatal(err)
	}
	var views []string
	for _, m := range regexp.MustCompile(`export const [A-Z_]+_VIEW_ID = '([a-z-]+)'`).FindAllStringSubmatch(string(data), -1) {
		views = append(views, m[1])
	}
	a, b := slices.Clone(views), slices.Clone(LinkViews)
	slices.Sort(a)
	slices.Sort(b)
	if len(a) == 0 || !slices.Equal(a, b) {
		t.Fatalf("the page's views %v, the links' %v", views, LinkViews)
	}
}

// LinkViews are the views termote url offers (linkViews in
// server/cli_url.go), so it never prints a view the app drops.
func TestLinkViewsAreCLIViews(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "server", "cli_url.go"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^var linkViews = \[\]string\{([^}]*)\}`).FindSubmatch(data)
	if m == nil {
		t.Fatal("no linkViews in server/cli_url.go")
	}
	var views []string
	for _, v := range regexp.MustCompile(`"([a-z-]+)"`).FindAllSubmatch(m[1], -1) {
		views = append(views, string(v[1]))
	}
	if !slices.Equal(views, LinkViews) {
		t.Fatalf("termote url's views %v, the links' %v", views, LinkViews)
	}
}

func TestLinkArg(t *testing.T) {
	for _, c := range []struct {
		args []string
		ok   bool
	}{
		{[]string{"termote://open?group=g&tab=t"}, true},
		{[]string{"Termote:anything"}, true},
		{nil, false},
		{[]string{"--autostart"}, false},
		{[]string{"termote://open?group=g&tab=t", "--autostart"}, false},
		{[]string{"--x", "termote://open?group=g&tab=t"}, false},
		{[]string{"http://open"}, false},
	} {
		if _, ok := LinkArg(c.args); ok != c.ok {
			t.Errorf("%q: %v", c.args, ok)
		}
	}
}

// A launch with a link is never an update's handover, even split into
// arguments by a launcher that passed its quote unescaped.
func TestNonceArgWithLink(t *testing.T) {
	if n := nonceArg([]string{nonceFlag + "abc"}); n != "abc" {
		t.Fatal(n)
	}
	for _, args := range [][]string{
		{"termote://open?group=g&tab=t"},
		{"termote://open?group=g", nonceFlag + "abc"},
		{nonceFlag + "abc", "TERMOTE://open"},
	} {
		if n := nonceArg(args); n != "" {
			t.Errorf("%q: nonce %q", args, n)
		}
	}
}

func TestLinkTarget(t *testing.T) {
	local, ubuntu, debian := NativeTarget(""), WSLTarget("Ubuntu"), WSLTarget("Debian")
	targets := []Target{local, ubuntu, debian}
	for _, c := range []struct {
		target, own string
		want        string
		ok          bool
	}{
		{"", "", ubuntu.ID, true},
		{"local", "", local.ID, true},
		{"wsl:Debian", "", debian.ID, true},
		{"wsl:Fedora", "", "", false},
		// WSLg: the app's own distro is this computer.
		{"wsl:Ubuntu", "Ubuntu", local.ID, true},
		{"wsl:Debian", "Ubuntu", debian.ID, true},
	} {
		got, ok := LinkTarget(DeepLink{Group: "g", Tab: "t", Target: c.target}, targets, ubuntu, c.own)
		if ok != c.ok || got.ID != c.want {
			t.Errorf("%q in %q: %+v %v", c.target, c.own, got, ok)
		}
	}
}

// Nor does a link, split or not, make a launch the one at login.
func TestAutostartLaunchWithLink(t *testing.T) {
	if !AutostartLaunch([]string{AutostartFlag}, "") {
		t.Fatal("the flag alone")
	}
	for _, args := range [][]string{
		{"termote://open?group=g", AutostartFlag},
		{AutostartFlag, "TERMOTE:x"},
	} {
		if AutostartLaunch(args, "") {
			t.Errorf("%q: at login", args)
		}
	}
}
