package core

import (
	"fmt"
	"strings"
	"testing"
)

// A language without marks of its own is fmt's text alone, whatever values
// stand in it: nothing of English or Vietnamese moves.
func TestFormatTextLatinIsSprintf(t *testing.T) {
	values := []any{"WSL: Ubuntu", "máy này", "", `a "b"`, "窗口"}
	for _, lang := range []string{"en", "vi", "xx"} {
		for _, text := range []string{"%s on %s", "Termote%s%s.", "%[2]s, %[1]q", "%q%s", "100%% %s %s"} {
			for _, a := range values {
				for _, b := range values {
					if got, want := formatText(lang, text, a, b), fmt.Sprintf(text, a, b); got != want {
						t.Errorf("formatText(%q, %q, %q, %q) = %q, want %q", lang, text, a, b, got, want)
					}
				}
			}
		}
	}
}

func TestFormatTextChinese(t *testing.T) {
	for _, c := range []struct {
		text string
		a    []any
		want string
	}{
		{"停止%s上的 Termote？", []any{"这台电脑"}, "停止这台电脑上的 Termote？"},
		{"停止%s上的 Termote？", []any{"WSL: Ubuntu"}, "停止 WSL: Ubuntu 上的 Termote？"},
		{"还有 %d 个", []any{3}, "还有 3 个"},
		{"在%[2]s上安装 %[1]s，", []any{"tmux", "Ubuntu"}, "在 Ubuntu 上安装 tmux，"},
		// A value that is empty leaves its neighbours to meet.
		{"Termote%s%s更新", []any{"", ""}, "Termote 更新"},
		{"Termote%s%s更新", []any{"从 v1.2", "通过"}, "Termote 从 v1.2 通过更新"},
		{"设备%q生成", []any{"Pixel 9"}, "设备“Pixel 9”生成"},
		{"“%s”的主机", []any{"pi"}, "“pi”的主机"},
		{"已用 100%%，%s", []any{"好"}, "已用 100%，好"},
		// Too few values: fmt shows the mistake.
		{"%s和%s", []any{"a"}, "a和%!s(MISSING)"},
	} {
		if got := formatText("zh-CN", c.text, c.a...); got != c.want {
			t.Errorf("formatText(%q, %q) = %q, want %q", c.text, c.a, got, c.want)
		}
	}
}

// Where the code joins texts, the marks follow the language; English and
// Vietnamese keep theirs.
func TestJoinedTextsTakeTheLanguagesMarks(t *testing.T) {
	info := OfflineInfo{Target: "Ubuntu", GOOS: "linux", Old: true, Version: "1.20.0", Message: "<refused>"}
	byHand := OfflineInfo{Target: "Ubuntu", GOOS: "linux", Backends: &BackendList{Backends: []BackendState{
		{ID: "tmux", Install: &BackendWay{Action: "command", Command: "apt install tmux"}},
		{ID: "zellij", Problem: "too old"}, {ID: "herdr", Install: &BackendWay{Action: "none", Reason: "no package"}}}}}
	plan := SwitchPlan{Backend: "hc", From: "tmux", Running: []SwitchRunning{{Workspace: "w", Name: "vim"}, {Workspace: "w", Name: "npm", Tab: "2"}}}
	key := MachineScan{Alias: "pi", Keys: []MachineHostKey{{Type: "ED25519", Fingerprint: "SHA256:a", Known: true}}}
	joins := func(lang string) map[string]string {
		return map[string]string{
			"addresses": remoteAccessLines(lang, RemoteAccess{LAN: true}, ServerURLs{LAN: []string{"http://a", "http://b"}}),
			"backends":  MuxChoiceText(lang, "Ubuntu", "linux", []string{"zellij"}),
			"by hand":   strings.Join(offlineByHand(lang, byHand), "\n"),
			"switch":    SwitchConfirmText(lang, NativeTarget(""), plan),
			"host key":  MachineHostKeyText(lang, key).Message,
			"app update": SelfConfirmText(lang, "Ubuntu", "2.0.0", "1.9.0",
				SelfOptions{AppTo: "2.1.0", AppAhead: true}),
			"offline":   offlinePage(lang, info, true),
			"update":    updatePage(lang, UpdateStatus{State: UpdateFailed, Retry: true}, true),
			"app old":   appOldPage(lang, "Ubuntu", false, false, "k"),
			"app log":   appLogPage(lang, AppLogText{Dir: "/logs"}, false),
			"sentences": joinSentences(lang, "a", "b"),
			"in parens": "Termote" + InParens(lang, "x"),
		}
	}
	tr := NativeText
	want := func(lang, colon, comma, gap, left, right string) map[string][]string {
		button := "</a>" + gap + tr(lang, "page.asksFirst")
		return map[string][]string{
			"addresses":  {tr(lang, "web.open.lan") + colon + "http://a" + comma + "http://b"},
			"backends":   {"Zellij" + colon + tr(lang, "mux.zellij")},
			"by hand":    {tr(lang, "offline.byHand", "tmux") + gap + "<code>apt", "Zellij" + colon + "too old", "Herdr" + colon + "no package"},
			"switch":     {"• w" + colon + "vim", "• w / 2" + colon + "npm"},
			"host key":   {"SHA256:a" + gap + gap + tr(lang, "machine.keyKnown"), tr(lang, "machine.keyTrusted") + gap + tr(lang, "machine.keyOnly")},
			"app update": {tr(lang, "update.selfAppNew", "2.0.0", "2.1.0") + gap + tr(lang, "update.selfAhead", "Ubuntu") + gap + tr(lang, "update.selfAfter")},
			"offline":    {button, tr(lang, "page.termoteSaid") + gap + "<code>"},
			"update":     {button},
			"app old":    {button},
			"app log":    {tr(lang, "appLog.folder") + gap + "<code>/logs"},
			"sentences":  {"a" + gap + "b"},
			"in parens":  {"Termote" + left + "x" + right},
		}
	}
	for _, c := range []struct{ lang, colon, comma, gap, left, right string }{
		{"en", ": ", ", ", " ", " (", ")"},
		{"vi", ": ", ", ", " ", " (", ")"},
		{"zh-CN", "：", "、", "", "（", "）"},
	} {
		got := joins(c.lang)
		for name, parts := range want(c.lang, c.colon, c.comma, c.gap, c.left, c.right) {
			for _, p := range parts {
				if !strings.Contains(got[name], p) {
					t.Errorf("%s, %s: no %q in %q", c.lang, name, p, got[name])
				}
			}
		}
	}
}
