package main

import (
	"errors"
	"log/slog"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// trayAttrKeys are the only attributes a tray line may carry: numbers,
// booleans and fixed words, never a coordinate, a label or a menu's text.
var trayAttrKeys = map[string]bool{"error": true, "event": true, "source": true, "ok": true, "ms": true, "known": true}

// splitGoArgs splits a call's argument list at its top-level commas,
// keeping string literals and nested calls whole.
func splitGoArgs(s string) []string {
	var args []string
	depth, start := 0, 0
	inString := false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case inString && c == '\\':
			i++
		case c == '"':
			inString = !inString
		case inString:
		case c == '(' || c == '[' || c == '{':
			depth++
		case c == ')' || c == ']' || c == '}':
			depth--
		case c == ',' && depth == 0:
			args = append(args, strings.TrimSpace(s[start:i]))
			start = i + 1
		}
	}
	return append(args, strings.TrimSpace(s[start:]))
}

// The fork go.mod links logs every way a Windows tray menu does not open at
// Warn and traces the right click at Debug, through its trayLog, each
// message starting with core.TrayPrefix so the app's log keeps it. This
// reads every trayLog call from the Wails source the build links, checks
// its attribute keys against trayAttrKeys, and runs each line through the
// app's Wails logger: a Warn line passes with debug off, a Debug line only
// with debug on, and a Debug line not of the tray is dropped.
func TestWailsTrayLinesReachTheLog(t *testing.T) {
	requireStillV310(t, "the tray menu's log lines")
	call := regexp.MustCompile(`trayLog\((.*)\)\s*$`)
	other := regexp.MustCompile(`globalApplication\.\w+\("tray`)
	found := map[string]string{} // message -> its level expression
	for _, file := range []string{"popupmenu_windows.go", "systemtray_windows.go"} {
		src := linkedWails(t, file)
		if m := other.FindString(src); m != "" {
			t.Errorf("%s writes a tray line around trayLog (%s): its order and attributes go unchecked", file, m)
		}
		calls := 0
		for _, line := range strings.Split(src, "\n") {
			m := call.FindStringSubmatch(strings.TrimSpace(line))
			if m == nil || strings.HasPrefix(strings.TrimSpace(line), "func ") {
				continue
			}
			calls++
			args := splitGoArgs(m[1])
			if len(args) < 2 || !strings.HasPrefix(args[1], `"`+core.TrayPrefix) {
				t.Errorf("%s: a trayLog message does not start with %q: %s", file, core.TrayPrefix, line)
				continue
			}
			if len(args)%2 != 0 {
				t.Errorf("%s: an attribute without a value: %s", file, line)
			}
			for i := 2; i < len(args); i += 2 {
				key := strings.Trim(args[i], `"`)
				if !strings.HasPrefix(args[i], `"`) || !trayAttrKeys[key] {
					t.Errorf("%s: attribute %s is not one of the tray's keys: %s", file, args[i], line)
				}
			}
			found[strings.Trim(args[1], `"`)] = args[0]
		}
		if n := strings.Count(src, "trayLog("); n != calls {
			t.Errorf("%s: %d trayLog calls, %d read whole: write each on one line", file, n, calls)
		}
	}
	if !strings.Contains(linkedWails(t, "tray_log_windows.go"), `"dropped", n`) {
		t.Error(`the linked Wails no longer says how many tray lines it dropped as "dropped": update this test`)
	}

	// Each line as the fork writes it, with its attributes. The still
	// showing line is a Debug line within a second of the other menu's
	// opening (a click's second message), a Warn line after.
	lines := []struct {
		level slog.Level
		msg   string
		args  []any
		want  string
	}{
		{slog.LevelWarn, "tray menu not shown: one is still showing", []any{"ms", int64(4000)}, "ms=4000"},
		{slog.LevelDebug, "tray menu not shown: one is still showing", []any{"ms", int64(3)}, "ms=3"},
		{slog.LevelWarn, "tray menu: TrackPopupMenuEx failed", []any{"error", uint32(1400)}, "error=1400"},
		{slog.LevelWarn, "tray menu: no position", []any{"error", errors.New("no tray bounds")}, "error="},
		{slog.LevelDebug, "tray event", []any{"event", "0x7b"}, "event=0x7b"},
		{slog.LevelDebug, "tray menu position", []any{"source", "cursor", "error", errors.New("no tray bounds")}, "source=cursor"},
		{slog.LevelDebug, "tray menu foreground", []any{"ok", false}, "ok=false"},
		{slog.LevelDebug, "tray menu closed", []any{"ms", int64(12), "dropped", uint64(2)}, "ms=12 dropped=2"},
		{slog.LevelDebug, "tray menu command", []any{"known", true}, "known=true"},
		{slog.LevelDebug, "tray menu not shown: no menu", nil, ""},
		{slog.LevelDebug, "tray menu not shown: no right click handler", nil, ""},
	}
	levelExpr := map[slog.Level]string{slog.LevelWarn: "slog.LevelWarn", slog.LevelDebug: "slog.LevelDebug"}
	var missing, extra []string
	listed := map[string]bool{}
	for _, l := range lines {
		listed[l.msg] = true
		expr, ok := found[l.msg]
		if !ok || (expr != levelExpr[l.level] && expr != "level") {
			missing = append(missing, l.msg)
		}
	}
	for msg := range found {
		if !listed[msg] {
			extra = append(extra, msg)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	if len(missing) > 0 || len(extra) > 0 {
		t.Errorf("the linked Wails' tray lines changed: missing or at another level %q, not listed here %q; "+
			"update this list and the docs that name them", missing, extra)
	}

	for _, debug := range []bool{false, true} {
		level := slog.LevelInfo
		if debug {
			level = slog.LevelDebug
		}
		var lv slog.LevelVar
		lv.Set(level)
		var out []string
		logger := core.NewWailsLogger(&lv, func(s string) { out = append(out, s) })
		for _, l := range lines {
			out = out[:0]
			logger.Log(t.Context(), l.level, l.msg, l.args...)
			passes := l.level >= slog.LevelWarn || debug
			got := strings.Join(out, "\n")
			if passes != strings.Contains(got, l.msg) || (passes && !strings.Contains(got, l.want)) {
				t.Errorf("debug %v: %v %q wrote %q", debug, l.level, l.msg, got)
			}
		}
		out = out[:0]
		logger.Debug("Runtime call:", "method", "Clipboard.SetText")
		if len(out) != 0 {
			t.Errorf("debug %v: a Debug line not of the tray passed: %q", debug, out)
		}
	}
}

// The app sets the tray's menu again from refresh's goroutine as soon as it
// starts, which can come before Wails made the tray's window. Wails v3.1.0
// then built the popup with 0 as its owner and kept it for the whole run:
// every right click failed (TrackPopupMenuEx, ERROR_INVALID_WINDOW_HANDLE)
// while left clicks still worked. The fork go.mod links sets the tray's impl
// on the main thread in the call that runs it, under the lock SetMenu stores
// an early menu under, makes no popup before the window exists, gives a
// popup rebuilt in place the current window, and clears a live tray's menu
// without building a popup from nil (wailsapp/wails#6727).
func TestWailsTrayMenuWaitsForTheTrayWindow(t *testing.T) {
	requireStillV310(t, "the tray menu's owner window fix")
	tray := linkedWails(t, "systemtray.go")
	run := regexp.MustCompile(`InvokeSync\(func\(\) \{\s*s\.attach\(makeSystemTrayImpl\)\s*s\.impl\.run\(\)\s*\}\)`)
	if !run.MatchString(tray) {
		t.Error("the linked Wails no longer sets the tray's impl on the main thread in the call that runs it")
	}
	setMenu := regexp.MustCompile(`func \(s \*SystemTray\) SetMenu\(menu \*Menu\) \*SystemTray \{\s*s\.implLock\.Lock\(\)\s*if s\.impl == nil \{\s*s\.menu = menu`)
	attach := regexp.MustCompile(`func \(s \*SystemTray\) attach\(newImpl func\(\*SystemTray\) systemTrayImpl\) \{\s*s\.implLock\.Lock\(\)\s*s\.applySmartDefaults\(\)\s*s\.impl = newImpl\(s\)`)
	if !setMenu.MatchString(tray) || !attach.MatchString(tray) {
		t.Error("the linked Wails no longer stores an early tray menu, and picks the default handlers and makes impl, under one lock: a menu set while the tray starts can be lost")
	}
	body := funcBody(t, linkedWails(t, "systemtray_windows.go"), "func (s *windowsSystemTray) updateMenu(")
	for _, want := range []string{"if s.hwnd == 0 {", "s.menu.parent = s.hwnd", "if menu == nil {"} {
		if !strings.Contains(body, want) {
			t.Errorf("the linked Wails' tray updateMenu no longer has %q: a popup can be owned by no window, or built from no menu", want)
		}
	}
}

// funcBody returns the source of the top-level function src declares with
// header, up to its closing brace, or fails the test when there is none.
func funcBody(t *testing.T, src, header string) string {
	t.Helper()
	start := strings.Index(src, header)
	if start < 0 {
		t.Fatalf("the linked Wails has no %s...: update this test", header)
	}
	body := src[start:]
	if end := strings.Index(body, "\n}\n"); end >= 0 {
		body = body[:end]
	}
	return body
}

// A Windows menu row's command ID comes from one counter that never restarts
// per build or per popup, so a WM_COMMAND still queued for a tray menu the app
// rebuilt meanwhile (it rebuilds the menu on every refresh) runs no other row
// (wailsapp/wails#6728). Wails v3.1.0 numbered every build from
// MenuItemMsgID+1 again. Each build takes its IDs in one block, so a radio
// group's IDs stay consecutive even when the counter goes round.
//
// This reads the linked source, so it runs on every system. On Windows, CI's
// desktop-test job also runs the linked Wails' own tests of this behaviour
// (TestReserveMenuCommandIDsGoesRound, TestWin32MenuRadioGroupAcrossTheLastCommandID).
func TestWailsMenuCommandIDsNeverRestart(t *testing.T) {
	requireStillV310(t, "the menu command ID fix")
	src := linkedWails(t, "popupmenu_windows.go")

	if !regexp.MustCompile(`(?m)^\s*lastMenuCommandID\s*=\s*0xFFFF\b`).MatchString(src) {
		t.Error("the linked Wails' last menu command ID is no longer 0xFFFF, the last one WM_COMMAND carries")
	}

	// The whole block in one CompareAndSwap, and a block that would pass
	// lastMenuCommandID starting again above MenuItemMsgID.
	reserve := funcBody(t, src, "func reserveMenuCommandIDs(count int) (int, error) {")
	block := `first\s*\+\s*uint32\(count\)\s*-\s*1`
	for _, want := range []struct{ pattern, why string }{
		{`menuCommandID\.CompareAndSwap\(\s*last\s*,\s*` + block + `\s*\)`, "takes a build's IDs in one atomic step"},
		{`if first <= MenuItemMsgID \|\| ` + block + `\s*>\s*lastMenuCommandID\s*\{\s*first\s*=\s*MenuItemMsgID\s*\+\s*1\s*\}`, "starts a block that would pass 0xFFFF again above MenuItemMsgID"},
	} {
		if !regexp.MustCompile(want.pattern).MatchString(reserve) {
			t.Errorf("reserveMenuCommandIDs in the linked Wails no longer %s: a radio group's IDs can go round in the middle", want.why)
		}
	}

	// One block per build, reserved before the rows are numbered from it.
	update := funcBody(t, src, "func (p *Win32Menu) Update() {")
	if !regexp.MustCompile(`firstID, err = reserveMenuCommandIDs\(rows\)[^\n]*\n(?s:.*?)p\.nextID = firstID`).MatchString(update) ||
		!strings.Contains(update, "rows := countMenuRows(p.menuData)") {
		t.Error("Win32Menu.Update in the linked Wails no longer reserves one block of IDs for the whole build")
	}
	build := funcBody(t, src, "func (p *Win32Menu) buildMenu(")
	if !regexp.MustCompile(`itemID := p\.nextID\s*p\.nextID\+\+`).MatchString(build) {
		t.Error("Win32Menu.buildMenu in the linked Wails no longer numbers the rows from the build's block")
	}

	// Nothing numbers rows another way or sets the shared counter back.
	if regexp.MustCompile(`menuCommandID\.(Store|Swap|Add)\(`).MatchString(src) {
		t.Error("the linked Wails sets the shared command ID counter outside a CompareAndSwap: a build can restart from MenuItemMsgID and a stale command can run another row")
	}
	if regexp.MustCompile(`reserveMenuCommandIDs\(|menuCommandID\.|MenuItemMsgID`).MatchString(build) {
		t.Error("Win32Menu.buildMenu in the linked Wails takes IDs per row or from MenuItemMsgID instead of the build's block")
	}
}
