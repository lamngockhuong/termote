package core

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var verbRe = regexp.MustCompile(`%[-+# 0]*[0-9]*(\.[0-9]+)?[a-zA-Z%]`)

// Every native text exists in every language, with the same format verbs in
// the same order: a missing key would show English, a verb more or less
// would print %!.
func TestNativeTextsComplete(t *testing.T) {
	for lang, texts := range nativeTexts {
		for key, s := range nativeTexts["en"] {
			other, ok := texts[key]
			if !ok || strings.TrimSpace(other) == "" {
				t.Errorf("%s: %q has no text", lang, key)
				continue
			}
			if want, got := verbRe.FindAllString(s, -1), verbRe.FindAllString(other, -1); !slices.Equal(want, got) {
				t.Errorf("%s: %q takes %v, English %v", lang, key, got, want)
			}
		}
		for key := range texts {
			if _, ok := nativeTexts["en"][key]; !ok {
				t.Errorf("%s: %q is not an English key", lang, key)
			}
		}
	}
	if !slices.Equal(slices.Sorted(func(yield func(string) bool) {
		for l := range nativeTexts {
			if !yield(l) {
				return
			}
		}
	}), locales) {
		t.Errorf("nativeTexts has other languages than %v", locales)
	}
}

// A device lifetime the page offers has words in every language.
func TestNativeTextsPhoneExpires(t *testing.T) {
	for lang := range nativeTexts {
		for e := range phoneExpires {
			q := PhoneConfirmText(lang, "x", "http://a", PhonePairRequest{Role: "view", Name: "P", Expires: e})
			if strings.Contains(q.Message, "%!") || strings.Contains(q.Message, "  ") {
				t.Errorf("%s %s: %q", lang, e, q.Message)
			}
		}
	}
}

// An unknown language reads English.
func TestNativeTextFallback(t *testing.T) {
	if got := NativeText("fr", "menu.reload"); got != "Reload" {
		t.Fatal(got)
	}
	if got := NativeText("vi", "menu.version", "2.40.0"); got != "Phiên bản server 2.40.0" {
		t.Fatal(got)
	}
}

// The dialogs speak the language they are given; what the CLI wrote stays.
func TestNativeTextsVietnamese(t *testing.T) {
	if got := ServerConfirmText("vi", "máy này", ActionStop); !strings.HasPrefix(got, "Dừng Termote trên máy này?") {
		t.Fatal(got)
	}
	r := MachineRemoveText("vi", "máy này", "pi")
	if r.Title != "Xóa pi" || len(r.Choices) != 2 || r.Choices[0] != "Xóa, gỡ cả khóa trên máy đó" {
		t.Fatalf("%+v", r)
	}
	if en := MachineRemoveText("en", "x", "pi"); !slices.Equal(en.Choices, []string{"Remove, and its key there", "Remove, keep its key there"}) {
		t.Fatalf("%+v", en)
	}
	q := MachineQuestionText("vi", "pi", MachineQuestion{Flag: "allow-key", Text: "Install Termote's key on pi?"})
	if q.Yes != "Cài khóa" || !strings.HasPrefix(q.Message, "Install Termote's key on pi?\n\nssh của bạn") {
		t.Fatalf("%+v", q)
	}
	s := StartConfirmText("vi", "máy này", StartPreview{Current: StartOptionsInfo{Port: 7680}, Next: StartOptionsInfo{Port: 7680, LAN: true}})
	if !s.Risky || !strings.HasPrefix(s.Message, "Đổi tùy chọn của Termote trên máy này?\n\n⚠ Mọi thiết bị trong mạng") {
		t.Fatalf("%+v", s)
	}
	if got := UpdateConfirmText("vi", "máy này", "2.37.0", true, false); !strings.HasPrefix(got, "Cập nhật Termote trên máy này từ v2.37.0 lên bản phát hành mới nhất bằng Homebrew") {
		t.Fatal(got)
	}
}

// The page's change of language runs OnLocale once; the same language, or
// English first (the zero value's), does not.
func TestPrefsOnLocale(t *testing.T) {
	p := &Prefs{}
	calls := 0
	p.OnLocale = func() { calls++ }
	post := func(body string) {
		w := httptest.NewRecorder()
		p.serveHTTP(w, httptest.NewRequest(http.MethodPost, "/desktop/prefs", strings.NewReader(body)))
		if w.Code != http.StatusNoContent {
			t.Fatalf("%s: %d", body, w.Code)
		}
	}
	for _, step := range []struct {
		body  string
		calls int
	}{
		{`{"locale":"en"}`, 0},
		{`{"notifyDone":"off"}`, 0},
		{`{"locale":"vi"}`, 1},
		{`{"locale":"vi","notifyDone":"long"}`, 1},
		{`{"locale":"xx"}`, 1},
		{`{"locale":"en"}`, 2},
	} {
		post(step.body)
		if calls != step.calls {
			t.Fatalf("after %s: %d calls, want %d", step.body, calls, step.calls)
		}
	}
	if p.Locale() != "en" {
		t.Fatal(p.Locale())
	}
}

// This computer's label takes the language's words, inside a sentence and
// standing alone; a WSL distro's stays.
func TestNativeTextLocalLabel(t *testing.T) {
	if got := NativeText("vi", "server.confirm.stop", NativeTarget("").Label); !strings.HasPrefix(got, "Dừng Termote trên máy này?") {
		t.Fatal(got)
	}
	if got := NativeText("en", "server.confirm.stop", NativeTarget("").Label); !strings.HasPrefix(got, "Stop Termote on This computer?") {
		t.Fatal(got)
	}
	if TargetName("vi", NativeTarget("").Label) != "Máy này" || TargetName("vi", WSLTarget("Ubuntu").Label) != "WSL: Ubuntu" {
		t.Fatal(TargetName("vi", NativeTarget("").Label))
	}
}

// The app's own pages speak the page's language, escape what fills them,
// and say so in their lang attribute.
func TestPagesVietnamese(t *testing.T) {
	for name, page := range map[string]string{
		"offline":     offlinePage("vi", OfflineInfo{Target: "WSL: <b>", Missing: true}, false),
		"install":     installPage("vi", InstallStatus{Target: "WSL: <b>", State: InstallRunning}, ""),
		"server":      serverPage("vi", ServerOpStatus{Target: "WSL: <b>", Action: ActionRestart, State: OpRunning}, ""),
		"update":      updatePage("vi", UpdateStatus{Target: "WSL: <b>", State: UpdateFailed, Message: "x", Retry: true}, true),
		"appOld":      appOldPage("vi", "WSL: <b>", true, false, ""),
		"appOldStore": appOldPage("vi", "WSL: <b>", false, true, ""),
		"self":        selfUpdatePage("vi", SelfStatus{Target: "WSL: <b>", State: SelfServer, App: "2.39.0"}, UpdateStatus{}, ""),
	} {
		if !strings.Contains(page, `<html lang="vi">`) || !strings.Contains(page, "WSL: &lt;b&gt;") || strings.Contains(page, "<b>") {
			t.Errorf("%s: %s", name, page)
		}
		for _, en := range []string{"Termote on", "Try again", "Back", "the app asks first", "Updating", "Installing", "Restarting"} {
			if strings.Contains(page, en) {
				t.Errorf("%s: English %q left: %s", name, en, page)
			}
		}
	}
	if got := appOldPage("vi", "x", false, true, ""); !strings.Contains(got, "Microsoft Store cập nhật ứng dụng này") {
		t.Fatal(got)
	}
	if got := UpdateConfirmText("vi", "máy này", "", false, true); !strings.Contains(got, "Ứng dụng này được cập nhật qua Microsoft Store") {
		t.Fatal(got)
	}
	if got := serverPage("vi", ServerOpStatus{Target: NativeTarget("").Label, Action: ActionStop, State: OpDone}, ""); !strings.Contains(got, "Termote trên máy này đã dừng.") {
		t.Fatal(got)
	}
}

// A status message takes the language its owner reports when it is made.
func TestMessagesVietnamese(t *testing.T) {
	s := NewSelfUpdater("2.39.0")
	s.Lang = func() string { return "vi" }
	if got := s.text("self.msg.noNeed", NativeTarget("").Label, "2.39.0", "2.39.0"); got != "Termote trên máy này giờ chạy v2.39.0; ứng dụng (v2.39.0) không cần cập nhật." {
		t.Fatal(got)
	}
	in := &Installs{}
	if NativeText(langOf(in.Lang), "install.msg.stopped") != "The installer stopped; nothing was started. It said:" {
		t.Fatal("English when no language is set")
	}
}
