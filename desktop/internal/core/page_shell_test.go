package core

import (
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// evil is what a version, a backend, a distro or a target label could
// carry to take a page somewhere else.
const evil = `<meta http-equiv="refresh" content="0;url=https://evil.example">`

const evilEscaped = `&lt;meta http-equiv=&#34;refresh&#34; content=&#34;0;url=https://evil.example&#34;&gt;`

var svgPathD = regexp.MustCompile(`<path[^>]*?\sd="([^"]*)"`)

// The page logo is the branding lockup's owl and wordmark, path for path,
// without its tagline, its fixed colours or anything but paths.
func TestPageLogoMatchesBranding(t *testing.T) {
	raw, err := os.ReadFile("../../../assets/branding/termote/logo/horizontal-lockup.svg")
	if err != nil {
		t.Fatal(err)
	}
	var brand []string
	for _, m := range svgPathD.FindAllStringSubmatch(string(raw), -1) {
		brand = append(brand, m[1])
	}
	if len(brand) != 6 {
		t.Fatalf("the lockup has %d paths, want face, two eyes, beak, wordmark and tagline", len(brand))
	}
	var logo []string
	for _, m := range svgPathD.FindAllStringSubmatch(pageLogo, -1) {
		logo = append(logo, m[1])
	}
	if !slices.Equal(logo, brand[:5]) {
		t.Fatalf("page-logo.svg's paths differ from the lockup's owl and wordmark")
	}
	for _, bad := range []string{"<script", "href", "<text", "<image", "<style", "<foreignObject", "#"} {
		if strings.Contains(pageLogo, bad) {
			t.Fatalf("page-logo.svg holds %q", bad)
		}
	}
	if regexp.MustCompile(`\son[a-z]+=`).MatchString(pageLogo) {
		t.Fatal("page-logo.svg has an event attribute")
	}
	if strings.Count(pageLogo, `class="eye"`) != 3 || strings.Count(pageLogo, `fill="currentColor"`) != 2 {
		t.Fatalf("page-logo.svg does not follow the theme: %s", pageLogo)
	}
}

// The pages' background is the PWA's in each theme.
func TestPageShellBackgroundIsThePWAs(t *testing.T) {
	raw, err := os.ReadFile("../../../pwa/index.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, scheme := range []string{"dark", "light"} {
		m := regexp.MustCompile(`<meta name="theme-color" content="(#[0-9a-fA-F]+)" media="\(prefers-color-scheme: ` + scheme + `\)"`).FindStringSubmatch(string(raw))
		if m == nil {
			t.Fatalf("pwa/index.html has no %s theme-color", scheme)
		}
		want := "--bg:" + m[1]
		if scheme == "light" {
			want = "(prefers-color-scheme:light){:root{color-scheme:light;" + want
		} else {
			want = ":root{color-scheme:dark;" + want
		}
		if !strings.Contains(pageShellStyle, want) {
			t.Errorf("the %s background is not the PWA's %s", scheme, m[1])
		}
	}
	if !strings.Contains(pageShellStyle, "prefers-reduced-motion:reduce){.running .dot{animation:none}") {
		t.Error("the spinner keeps turning under reduced motion")
	}
}

// The frame: the logo, the title and every row escaped, one row per kind,
// a detail cut, and a refresh only when asked.
func TestPageShell(t *testing.T) {
	rows := []pageRow{
		{Name: "a" + evil, Detail: "d" + evil, Status: "s" + evil, State: rowWaiting},
		{Name: "run", State: rowRunning},
		{Name: "ok", State: rowDone, Status: "Ready"},
		{Name: "bad", State: rowFailed, Detail: strings.Repeat("é", 100)},
	}
	page := pageShell("vi", "", "", "t"+evil, rows, `<p>body</p>`)
	if !strings.HasPrefix(page, `<!DOCTYPE html><html lang="vi">`) || !strings.HasSuffix(page, `<p>body</p></main></body></html>`) {
		t.Fatal(page)
	}
	if !strings.Contains(page, pageLogo) || strings.Contains(page, "<script") || strings.Contains(page, "<img") {
		t.Fatal("no logo, or a script or an image")
	}
	if strings.Contains(page, "<meta http-equiv") {
		t.Fatal("a refresh got in")
	}
	if strings.Contains(page, evil) || strings.Count(page, evilEscaped) != 3 || !strings.Contains(page, "<h1>t"+evilEscaped+"</h1>") ||
		!strings.Contains(page, `<span class="detail">d&lt;meta http-equiv=&#34;refresh&#34;`) {
		t.Fatalf("not escaped: %s", page)
	}
	for _, want := range []string{
		`<li class="waiting"><span class="dot" aria-hidden="true"></span><span class="name">a`,
		`<li class="running"><span class="dot" aria-hidden="true"></span><span class="name">run</span><span class="detail"></span></li>`,
		`<li class="done"><span class="dot" aria-hidden="true"></span><span class="name">ok</span><span class="detail"></span><span class="status">Ready</span></li>`,
		`<span class="detail">` + strings.Repeat("é", 63) + `…</span>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %s", want)
		}
	}
	if none := pageShell("en", "", "", "t", nil, ""); strings.Contains(none, `class="rows"`) {
		t.Fatal("a card without rows")
	}
	if got := pageShell("en", "/desktop/server", "", "t", nil, ""); !strings.Contains(got, `<meta http-equiv="refresh" content="1;url=/desktop/server">`) {
		t.Fatal(got)
	}
	if got := pageShell("en", `/x"><script>`, "2", "t", nil, ""); !strings.Contains(got, `content="2;url=/x&#34;&gt;&lt;script&gt;">`) {
		t.Fatal(got)
	}
}

func TestCutText(t *testing.T) {
	for _, c := range []struct {
		in   string
		want string
	}{
		{"", ""},
		{strings.Repeat("a", 64), strings.Repeat("a", 64)},
		{strings.Repeat("a", 65), strings.Repeat("a", 63) + "…"},
		{strings.Repeat("ệ", 70), strings.Repeat("ệ", 63) + "…"},
	} {
		got := cutText(c.in, pageRowDetailMax)
		if got != c.want || utf8.RuneCountInString(got) > pageRowDetailMax {
			t.Errorf("cutText(%q) = %q", c.in, got)
		}
	}
}

// The Terminals row only tells the server answered, or that its health is
// degraded; the backend's name is text.
func TestTerminalsRow(t *testing.T) {
	if r := terminalsRow("en", "tmux", "ok"); r.State != rowDone || r.Status != "Ready" || r.Detail != "tmux" || r.Name != "Terminals" {
		t.Fatalf("%+v", r)
	}
	if r := terminalsRow("vi", "herdr", "degraded"); r.State != rowFailed || r.Status != "Có lỗi" || r.Name != "Terminal" {
		t.Fatalf("%+v", r)
	}
	if r := terminalsRow("en", "hc", HealthStarting); r.State != rowRunning || r.Status != "Starting…" || r.Detail != "hc" {
		t.Fatalf("%+v", r)
	}
	page := pageShell("en", "", "", "t", []pageRow{terminalsRow("en", evil, "ok")}, "")
	if strings.Contains(page, evil) || !strings.Contains(page, evilEscaped) {
		t.Fatal(page)
	}
}

// Every full-window page of the app is in the frame, with no script, and
// whatever a target, a version or a server put in it escaped; the frame's
// own page stays short.
func TestPagesUseTheShell(t *testing.T) {
	full := map[string]string{
		"offline":         offlinePage("en", OfflineInfo{Target: evil}, false),
		"offline missing": offlinePage("en", OfflineInfo{Target: evil, Missing: true}, false),
		"offline old":     offlinePage("en", OfflineInfo{Target: evil, Old: true, Version: evil, Message: evil}, true),
		"server running":  serverPage("en", ServerOpStatus{State: OpRunning, Action: ActionStart, Target: evil}, ""),
		"server done":     serverPage("en", ServerOpStatus{State: OpDone, Action: ActionStart, Target: evil, Warning: evil}, ""),
		"server failed":   serverPage("en", ServerOpStatus{State: OpFailed, Action: ActionStart, Target: evil, Message: evil}, ""),
		"install":         installPage("en", InstallStatus{State: InstallRunning, Target: evil, Lines: []string{evil}}, ""),
		"install failed":  installPage("en", InstallStatus{State: InstallFailed, Target: evil, Installed: true, Message: evil}, ""),
		"update":          updatePage("en", UpdateStatus{State: UpdateRunning, Target: evil, Lines: []string{evil}}, false),
		"update failed":   updatePage("en", UpdateStatus{State: UpdateFailed, Target: evil, Message: evil}, true),
		"self update":     selfUpdatePage("en", SelfStatus{State: SelfApp, Target: evil, App: evil, To: evil, Doing: evil}, UpdateStatus{}, ""),
		"app old":         appOldPage("en", evil, false, false, "k"),
		"termote older":   appOldPage("en", evil, true, false, ""),
		"crash":           crashedPage("en"),
		"go to":           goToPage("en", "/"+evil),
		"log":             appLogPage("en", AppLogText{Text: evil, Dir: evil, Crash: evil}, false),
	}
	for name, page := range full {
		if !strings.Contains(page, pageLogo) || !strings.Contains(page, "<h1>") || strings.Contains(page, "<script") {
			t.Errorf("%s: not in the frame: %s", name, page)
		}
		if strings.Contains(page, evil) {
			t.Errorf("%s: not escaped: %s", name, page)
		}
		if name != "crash" && !strings.Contains(page, evilEscaped) {
			t.Errorf("%s: lost what it shows: %s", name, page)
		}
	}
	for name, page := range map[string]string{"frame": htmlFramePage("en", "htmlFrame.gone"), "frame vi": htmlFramePage("vi", "htmlFrame.failed")} {
		if strings.Contains(page, "<svg") || strings.Contains(page, `class="rows"`) || strings.Contains(page, "<script") {
			t.Errorf("%s: not the short page: %s", name, page)
		}
	}
}

// The offline page's row says why Termote cannot be reached.
func TestOfflinePageRow(t *testing.T) {
	for _, c := range []struct {
		info OfflineInfo
		want string
	}{
		{OfflineInfo{Target: "Ubuntu"}, `<li class="waiting"><span class="dot" aria-hidden="true"></span><span class="name">Termote server</span><span class="detail">Ubuntu</span><span class="status">Not running</span></li>`},
		{OfflineInfo{Target: "Ubuntu", Missing: true}, `<li class="failed"><span class="dot" aria-hidden="true"></span><span class="name">Termote server</span><span class="detail">Ubuntu</span><span class="status">Not installed</span></li>`},
		{OfflineInfo{Target: localLabel, Old: true, Version: "1.2.0"}, `<span class="detail">This computer</span><span class="status">v1.2.0, too old</span></li>`},
	} {
		page := offlinePage("en", c.info, false)
		if !strings.Contains(page, c.want) {
			t.Errorf("%+v: no %s in %s", c.info, c.want, page)
		}
		// The row comes before the buttons and the commands.
		if strings.Index(page, `class="rows"`) > strings.Index(page, "<pre>") {
			t.Errorf("%+v: the row is not on top", c.info)
		}
	}
	if vi := offlinePage("vi", OfflineInfo{Target: "Ubuntu"}, false); !strings.Contains(vi, `<span class="status">Chưa chạy</span>`) {
		t.Fatal(vi)
	}
}

// The server and install pages show their steps as rows.
func TestServerAndInstallRows(t *testing.T) {
	for _, c := range []struct {
		page string
		want []string
	}{
		{serverPage("en", ServerOpStatus{State: OpRunning, Action: ActionRestart, Target: "Ubuntu"}, ""),
			[]string{`<li class="running">`, `<span class="status">Restarting…</span>`}},
		{serverPage("en", ServerOpStatus{State: OpDone, Action: ActionStart, Target: "Ubuntu"}, ""),
			[]string{`<li class="done">`, `<span class="status">Running</span>`, `content="1;url=/desktop/retry"`}},
		{serverPage("en", ServerOpStatus{State: OpDone, Action: ActionStop, Target: "Ubuntu"}, ""),
			[]string{`<li class="waiting">`, `<span class="status">Stopped</span>`}},
		{serverPage("en", ServerOpStatus{State: OpFailed, Action: ActionStart, Target: "Ubuntu", Message: "m"}, ""),
			[]string{`<li class="failed">`, `<span class="status">Failed</span>`}},
		{installPage("en", InstallStatus{State: InstallConfirming, Target: "Ubuntu"}, ""),
			[]string{`<span class="name">Install</span><span class="detail">Termote</span><span class="status">Waiting for your answer</span>`}},
		{installPage("en", InstallStatus{State: InstallStarting, Target: "Ubuntu", Installed: true}, ""),
			[]string{`<li class="done"><span class="dot" aria-hidden="true"></span><span class="name">Install</span>`,
				`<li class="running"><span class="dot" aria-hidden="true"></span><span class="name">Termote server</span><span class="detail">Ubuntu</span><span class="status">Starting…</span>`}},
		{installPage("en", InstallStatus{State: InstallDone, Target: "Ubuntu"}, ""),
			[]string{`<span class="status">Running</span>`, `content="1;url=/desktop/retry"`}},
		{installPage("en", InstallStatus{State: InstallFailed, Target: "Ubuntu", Message: "m"}, ""),
			[]string{`<li class="failed"><span class="dot" aria-hidden="true"></span><span class="name">Install</span>`}},
	} {
		for _, w := range c.want {
			if !strings.Contains(c.page, w) {
				t.Errorf("no %s in %s", w, c.page)
			}
		}
	}
}

// The page that sends the window on: it reloads at once, says it opens
// Termote only where it does, and has its link there from the start, hidden
// until late.
func TestGoToPage(t *testing.T) {
	for _, c := range []struct{ lang, to, title, link string }{
		{"en", "/", "Opening Termote…", "Continue"},
		{"vi", "/", "Đang mở Termote…", "Tiếp tục"},
		{"en", "/?machine=0123456789abcdef#/s/a/b/c", "Opening Termote…", "Continue"},
		{"en", "/#/s/a/b/c", "Opening Termote…", "Continue"},
		{"en", "/desktop/install", "One moment…", "Continue"},
		{"vi", "/desktop/install", "Chờ một chút…", "Tiếp tục"},
		{"en", "/desktop/offline", "One moment…", "Continue"},
		{"en", "/desktop/server", "One moment…", "Continue"},
		{"vi", "/desktop/update", "Chờ một chút…", "Tiếp tục"},
	} {
		p := &Proxy{Prefs: &Prefs{}}
		p.Prefs.serveHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/desktop/prefs", strings.NewReader(`{"locale":"`+c.lang+`"}`)))
		w := httptest.NewRecorder()
		p.writeGoTo(w, c.to)
		for k, want := range map[string]string{
			"Content-Security-Policy": pagePolicy, "X-Frame-Options": "DENY", "X-Content-Type-Options": "nosniff",
			"Cache-Control": "no-store", "Content-Type": "text/html; charset=utf-8", "Location": "",
		} {
			if got := w.Header().Get(k); got != want {
				t.Errorf("%s %s: %s is %q", c.lang, c.to, k, got)
			}
		}
		body := w.Body.String()
		if w.Code != http.StatusOK {
			t.Errorf("%s %s: %d", c.lang, c.to, w.Code)
		}
		for _, want := range []string{
			`<html lang="` + c.lang + `">`,
			`<meta http-equiv="refresh" content="0;url=` + c.to + `">`,
			pageLogo + `<h1>` + c.title + `</h1><p class="late"><a href="` + c.to + `">` + c.link + `</a></p></main>`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%s %s: no %s in %s", c.lang, c.to, want, body)
			}
		}
	}
	// Hidden by visibility, which keeps the space and takes the link from
	// the keyboard and screen readers, and shown again by an animation that
	// no reduced-motion rule stops.
	if !strings.Contains(pageShellStyle, `.late{text-align:center;visibility:hidden;animation:late 0s 5s forwards}@keyframes late{to{visibility:visible}}`) ||
		strings.Count(pageShellStyle, "prefers-reduced-motion") != 1 {
		t.Error("the late link is not hidden first, or not shown later")
	}
}
