package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// layoutZellij is a fake zellij with a session "main" whose tab 0 holds
// terminal panes 0 and 1 side by side, and the state the layout actions
// change: which pane is fullscreen, their order, and how many columns pane 1
// grew. Each line of the file "refuse" is the answer to the next action
// (not a listing): "dropped" refuses it as Zellij does a command it removed
// ("There is no active session!") without acting, "acted" refuses it the
// same way after acting. The file "nosession", "<skip> <fails>", refuses
// the listings after the next skip ones the same way, fails times.
type layoutZellij struct {
	dir string
	log func() string
}

func useLayoutZellij(t *testing.T, refuse ...string) *layoutZellij {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake zellij is a shell script")
	}
	dir := t.TempDir()
	for name, v := range map[string]string{"fs": "", "order": "01", "grow": "0", "refuse": strings.Join(refuse, "\n")} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(v), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	body := `#!/bin/sh
d='` + dir + `'
printf '%s\n' "$*" >> "$d/args"
case "$*" in
--version) echo "zellij 0.45.1"; exit 0 ;;
list-sessions*) echo "main [Created 1m ago] "; exit 0 ;;
esac
act=""
prev=""
for a in "$@"; do
  if [ "$prev" = "action" ]; then act="$a"; fi
  prev="$a"
done
fs=$(cat "$d/fs"); order=$(cat "$d/order"); grow=$(cat "$d/grow")
if [ "$act" = "list-panes" ] && [ -f "$d/nosession" ]; then
  read skip fails < "$d/nosession"
  if [ "$skip" -gt 0 ]; then echo "$((skip - 1)) $fails" > "$d/nosession"
  elif [ "$fails" -gt 0 ]; then echo "0 $((fails - 1))" > "$d/nosession"; echo "There is no active session!" >&2; exit 1
  fi
fi
if [ "$act" = "list-panes" ]; then
  if [ -f "$d/listfail" ] && [ "$(cat "$d/listfail")" -le 0 ]; then echo "boom" >&2; exit 1; fi
  if [ -f "$d/listfail" ]; then echo $(( $(cat "$d/listfail") - 1 )) > "$d/listfail"; fi
  f0=false; f1=false
  [ "$fs" = "0" ] && f0=true
  [ "$fs" = "1" ] && f1=true
  w1=$((40 + grow)); w0=$((80 - w1))
  if [ "$order" = "01" ]; then x0=0; x1=$w0; else x1=0; x0=$w1; fi
  printf '[{"id":0,"is_plugin":false,"tab_id":0,"is_fullscreen":%s,"pane_x":%d,"pane_y":0,"pane_columns":%d,"pane_rows":24,"pane_content_columns":%d},' "$f0" "$x0" "$w0" "$w0"
  printf '{"id":1,"is_plugin":false,"tab_id":0,"is_fullscreen":%s,"pane_x":%d,"pane_y":0,"pane_columns":%d,"pane_rows":24,"pane_content_columns":%d}]\n' "$f1" "$x1" "$w1" "$w1"
  exit 0
fi
mode=$(head -n 1 "$d/refuse")
tail -n +2 "$d/refuse" > "$d/refuse.next"; mv "$d/refuse.next" "$d/refuse"
if [ "$mode" != "dropped" ]; then
  case "$act" in
  toggle-fullscreen)
    n=""; for a in "$@"; do case "$a" in terminal_*) n=${a#terminal_} ;; esac; done
    if [ "$fs" = "$n" ]; then : > "$d/fs"; else printf '%s' "$n" > "$d/fs"; fi ;;
  move-pane|move-pane-backwards)
    if [ "$order" = "01" ]; then printf 10 > "$d/order"; else printf 01 > "$d/order"; fi ;;
  resize) printf '%s' $((grow + 5)) > "$d/grow" ;;
  esac
fi
if [ -n "$mode" ]; then echo "There is no active session!" >&2; exit 1; fi
exit 0
`
	script := filepath.Join(dir, "zellij")
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	orig := zellijBin
	zellijBin = script
	resetZellijVersion()
	zellijRememberListed(nil)
	sock, err := os.MkdirTemp("/tmp", "zs")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ZELLIJ_SOCKET_DIR", sock)
	settle := zellijRetrySettle
	zellijRetrySettle = 300 * time.Millisecond
	t.Cleanup(func() {
		zellijBin = orig
		zellijRetrySettle = settle
		resetZellijVersion()
		zellijRememberListed(nil)
		os.RemoveAll(sock)
	})
	return &layoutZellij{dir: dir, log: func() string {
		b, _ := os.ReadFile(filepath.Join(dir, "args"))
		return string(b)
	}}
}

func (z *layoutZellij) state(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(z.dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// runs counts the runs of action in the fake's argv log.
func (z *layoutZellij) runs(action string) int {
	return strings.Count(z.log(), " action "+action+" ")
}

// A layout action Zellij refused as if the session were not running is
// run again only while the listing shows it did not act: a dropped one is
// done on the next run, one that acted all the same is not run twice (a
// zoom not toggled back, a swap not undone, a resize not doubled).
func TestZellijLayoutRefusedAction(t *testing.T) {
	ctx := context.Background()
	id := zellijPaneID("main", 1)
	for _, tc := range []struct {
		name, action, file, want string
		run                      func(*zellijMux) error
	}{
		{"zoom", "toggle-fullscreen", "fs", "1", func(m *zellijMux) error { return m.ZoomPane(ctx, id, ZoomOn) }},
		{"swap", "move-pane", "order", "10", func(m *zellijMux) error { return m.SwapPane(ctx, id, SwapNext) }},
		{"resize", "resize", "grow", "5", func(m *zellijMux) error { return m.ResizePane(ctx, id, ResizeLeft, 1) }},
	} {
		for _, refused := range []struct {
			mode string
			runs int
		}{{"dropped", 2}, {"acted", 1}} {
			z := useLayoutZellij(t, refused.mode)
			if err := tc.run(newTestZellijMux()); err != nil {
				t.Errorf("%s %s: %v", tc.name, refused.mode, err)
			}
			if got := z.state(t, tc.file); got != tc.want {
				t.Errorf("%s %s: state %q, want %q", tc.name, refused.mode, got, tc.want)
			}
			if n := z.runs(tc.action); n != refused.runs {
				t.Errorf("%s %s: %d runs, want %d", tc.name, refused.mode, n, refused.runs)
			}
		}
	}
	// Zooming past another fullscreen pane: its toggle refused and dropped
	// is run again, then the pane is zoomed.
	z := useLayoutZellij(t, "dropped")
	os.WriteFile(filepath.Join(z.dir, "fs"), []byte("0"), 0o644)
	if err := newTestZellijMux().ZoomPane(ctx, id, ZoomOn); err != nil || z.state(t, "fs") != "1" {
		t.Errorf("zoom past pane 0 = %v, fullscreen %q, argv %q", err, z.state(t, "fs"), z.log())
	}
	if n := z.runs("toggle-fullscreen"); n != 3 {
		t.Errorf("zoom past pane 0: %d toggles, want 3", n)
	}
}

// Refused on every run: the error after zellijLayoutAttempts runs.
func TestZellijLayoutRefusedEveryRun(t *testing.T) {
	z := useLayoutZellij(t, "dropped", "dropped", "dropped", "dropped")
	err := newTestZellijMux().SwapPane(context.Background(), zellijPaneID("main", 1), SwapPrev)
	if !errors.Is(err, errZellijNoSession) {
		t.Errorf("swap refused every run = %v", err)
	}
	if n := z.runs("move-pane-backwards"); n != zellijLayoutAttempts {
		t.Errorf("%d runs, want %d", n, zellijLayoutAttempts)
	}
	if z.state(t, "order") != "01" {
		t.Errorf("order %q", z.state(t, "order"))
	}
}

// The listing failing while a refused action is checked, or before a
// resize: its error, nothing run again.
func TestZellijLayoutRefusedListingFails(t *testing.T) {
	ctx := context.Background()
	id := zellijPaneID("main", 1)
	// Listings: the pane (lock, the swap's before); the check's own
	// listing fails.
	z := useLayoutZellij(t, "dropped")
	os.WriteFile(filepath.Join(z.dir, "listfail"), []byte("1"), 0o644)
	if err := newTestZellijMux().SwapPane(ctx, id, SwapNext); err == nil || z.runs("move-pane") != 1 {
		t.Errorf("swap with the check failing = %v, argv %q", err, z.log())
	}
	// The resize's listing failing: nothing resized.
	z = useLayoutZellij(t)
	os.WriteFile(filepath.Join(z.dir, "listfail"), []byte("0"), 0o644)
	if err := newTestZellijMux().ResizePane(ctx, id, ResizeLeft, 1); err == nil || strings.Contains(z.log(), "action resize") {
		t.Errorf("resize without its listing = %v, argv %q", err, z.log())
	}
}

// The check after a refusal refused the same way (one listing's every
// attempt, zellijQueryAttempts) is read again, not taken for a gone pane:
// the dropped swap runs again. A session that stays unlisted for all of
// zellijRetrySettle is gone: 404, run once.
func TestZellijLayoutRefusedCheckNoSession(t *testing.T) {
	ctx := context.Background()
	id := zellijPaneID("main", 1)
	z := useLayoutZellij(t, "dropped")
	// One refused listing takes its attempts' backoff, about 1 s: the
	// check's own time is the server's.
	settle := zellijRetrySettle
	zellijRetrySettle = 2500 * time.Millisecond
	t.Cleanup(func() { zellijRetrySettle = settle })
	os.WriteFile(filepath.Join(z.dir, "nosession"), []byte("1 "+strconv.Itoa(zellijQueryAttempts)), 0o644)
	if err := newTestZellijMux().SwapPane(ctx, id, SwapNext); err != nil || z.state(t, "order") != "10" {
		t.Errorf("swap with the check refused once = %v, order %q", err, z.state(t, "order"))
	}
	if n := z.runs("move-pane"); n != 2 {
		t.Errorf("%d runs, want 2", n)
	}
	z = useLayoutZellij(t, "dropped")
	os.WriteFile(filepath.Join(z.dir, "nosession"), []byte("1 100000"), 0o644)
	if err := newTestZellijMux().SwapPane(ctx, id, SwapNext); !errors.Is(err, errUnknownPane) {
		t.Errorf("swap with the session gone = %v", err)
	}
	if n := z.runs("move-pane"); n != 1 {
		t.Errorf("%d runs, want 1", n)
	}
}

// A refused action whose pane the check no longer lists: 404, not run
// again.
func TestZellijLayoutRefusedPaneGone(t *testing.T) {
	z := useLayoutZellij(t, "dropped")
	// The fake lists panes 0 and 1 only.
	_, err := zellijLayoutAction(context.Background(), "main", 7, func([]zellijPaneInfo) bool { return false },
		"move-pane", "--pane-id", zellijTerminal(7))
	if !errors.Is(err, errUnknownPane) || z.runs("move-pane") != 1 {
		t.Errorf("gone pane = %v, argv %q", err, z.log())
	}
}

// A resize lists the panes once, not once per round; a round refused after
// acting gives the listing the next round is checked against, so a dropped
// round after it runs again; one refused after rounds that moved an edge
// unseen is taken as done (one step short, never one too many).
func TestZellijResizeListings(t *testing.T) {
	ctx := context.Background()
	id := zellijPaneID("main", 1)
	for _, tc := range []struct {
		name       string
		refuse     []string
		amount     int
		grow, runs string
	}{
		{"five rounds", nil, 25, "25", "5"},
		{"acted, then dropped", []string{"acted", "dropped"}, 10, "10", "3"},
		{"moved, then dropped", []string{"", "dropped"}, 10, "5", "2"},
	} {
		z := useLayoutZellij(t, tc.refuse...)
		if err := newTestZellijMux().ResizePane(ctx, id, ResizeLeft, tc.amount); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got := z.state(t, "grow"); got != tc.grow {
			t.Errorf("%s: grew %s, want %s", tc.name, got, tc.grow)
		}
		if n := strconv.Itoa(z.runs("resize")); n != tc.runs {
			t.Errorf("%s: %s resizes, want %s", tc.name, n, tc.runs)
		}
		if tc.refuse == nil && z.runs("list-panes") != 1 {
			t.Errorf("%s: %d listings, want 1", tc.name, z.runs("list-panes"))
		}
	}
}

// The request ending while a refused action is checked: its error.
func TestZellijLayoutRefusedRequestEnds(t *testing.T) {
	useLayoutZellij(t, "dropped")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// The swap is refused at once; the listing never changes, so the
	// check polls until the request ends.
	time.AfterFunc(zellijRetrySettle/2, cancel)
	if err := newTestZellijMux().SwapPane(ctx, zellijPaneID("main", 1), SwapNext); !errors.Is(err, context.Canceled) {
		t.Errorf("swap past the request's end = %v", err)
	}
}

// zellijFills trusts is_fullscreen when one terminal pane of the tab has it
// (Zellij 0.45), and the panes' sizes when several do (0.46 flags every
// pane a client focuses in a zoomed tab).
func TestZellijFills(t *testing.T) {
	pane := func(id, tab, cols, rows int, fs bool) zellijPaneInfo {
		return zellijPaneInfo{ID: id, TabID: tab, ContentCols: cols, ContentRows: rows, IsFullscreen: fs}
	}
	plugin := zellijPaneInfo{ID: 1, IsPlugin: true, ContentCols: 200, IsFullscreen: true}
	for _, tc := range []struct {
		name  string
		panes []zellijPaneInfo
		want  bool
	}{
		{"the only one flagged", []zellijPaneInfo{pane(1, 0, 0, 0, true), pane(2, 0, 0, 0, false)}, true},
		{"not flagged", []zellijPaneInfo{pane(1, 0, 100, 28, false), pane(2, 0, 44, 12, true)}, false},
		{"flagged, the zoomed one", []zellijPaneInfo{pane(1, 0, 100, 27, true), pane(2, 0, 44, 12, true)}, true},
		{"flagged, a focused one beside it", []zellijPaneInfo{pane(1, 0, 44, 12, true), pane(2, 0, 100, 27, true)}, false},
		{"flagged, split down", []zellijPaneInfo{pane(1, 0, 100, 28, true), pane(2, 0, 100, 13, true)}, true},
		{"flagged, as large as another", []zellijPaneInfo{pane(1, 0, 50, 20, true), pane(2, 0, 50, 20, true)}, false},
		{"another tab's flagged pane", []zellijPaneInfo{pane(1, 0, 10, 5, true), pane(2, 1, 200, 50, true)}, true},
		{"a plugin with the same id", []zellijPaneInfo{plugin, pane(2, 0, 50, 20, false)}, false},
		{"missing", []zellijPaneInfo{pane(2, 0, 50, 20, true)}, false},
	} {
		if got := zellijFills(tc.panes, 1); got != tc.want {
			t.Errorf("%s: fills = %v", tc.name, got)
		}
	}
}

// Zellij 0.46 in a zoomed tab: the zoomed pane and the pane another client
// focuses are both flagged. Zooming the small one puts the zoomed one back
// first, and the small one is not taken as zoomed already.
func TestZellijZoomPaneBothFlagged(t *testing.T) {
	both := `0
[{"id":0,"is_plugin":false,"tab_id":0,"is_fullscreen":true,"pane_content_columns":44,"pane_content_rows":12},
 {"id":1,"is_plugin":false,"tab_id":0,"is_fullscreen":true,"pane_content_columns":100,"pane_content_rows":27}]
`
	zoomed0 := `0
[{"id":0,"is_plugin":false,"tab_id":0,"is_fullscreen":true,"pane_content_columns":100,"pane_content_rows":27},
 {"id":1,"is_plugin":false,"tab_id":0,"is_fullscreen":true,"pane_content_columns":55,"pane_content_rows":27}]
`
	log := useFakeZellij(t, map[string]string{"--version": fakeZellijVersion, "list-panes": both, "list-panes.3": zoomed0})
	if err := newTestZellijMux().ZoomPane(context.Background(), zellijPaneID("main", 0), ZoomToggle); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, line := range strings.Split(log(), "\n") {
		if i := strings.Index(line, "toggle-fullscreen --pane-id "); i >= 0 {
			got = append(got, line[i+len("toggle-fullscreen --pane-id "):])
		}
	}
	if strings.Join(got, ",") != "terminal_1,terminal_0" {
		t.Errorf("toggled %v, want terminal_1 then terminal_0", got)
	}
	// Off: the small flagged pane is not zoomed, so nothing is toggled.
	log = useFakeZellij(t, map[string]string{"--version": fakeZellijVersion, "list-panes": both})
	if err := newTestZellijMux().ZoomPane(context.Background(), zellijPaneID("main", 0), ZoomOff); err != nil || strings.Contains(log(), "toggle-fullscreen") {
		t.Errorf("zoom off of the small pane = %v, argv %q", err, log())
	}
}
