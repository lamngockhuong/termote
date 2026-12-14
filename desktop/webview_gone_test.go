package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"unsafe"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// testRenderers is a watch whose main thread is the caller and whose
// reloads are recorded.
func testRenderers(td *testDesktop) (*rendererWatch, func() []unsafe.Pointer) {
	r := newRendererWatch()
	var mu sync.Mutex
	var reloaded []unsafe.Pointer
	r.onMain = func(f func()) { f() }
	r.reloadView = func(v unsafe.Pointer) {
		mu.Lock()
		defer mu.Unlock()
		reloaded = append(reloaded, v)
	}
	if td != nil {
		td.renderers = r
	}
	return r, func() []unsafe.Pointer {
		mu.Lock()
		defer mu.Unlock()
		return append([]unsafe.Pointer(nil), reloaded...)
	}
}

// fakeView stands for a native view: only its address is used.
func fakeView() unsafe.Pointer { return unsafe.Pointer(new(byte)) }

// The main window closed into the tray still reloads its page when the
// page's process ends: hiding it forgets nothing.
func TestRendererReloadsHiddenMain(t *testing.T) {
	td := newTestDesktop(t)
	td.background(t)
	r, reloaded := testRenderers(td)
	view := fakeView()
	r.watch(1, view)
	if !td.windowClosing(1) || !td.wins.isMainHidden() {
		t.Fatal("the main window did not hide")
	}
	if !r.watching(1) {
		t.Fatal("hiding the main window forgot its view")
	}
	r.ended(1, core.GoneCrashed)
	if got := reloaded(); len(got) != 1 || got[0] != view {
		t.Fatalf("reloads: %v", got)
	}
	// Another end within 30 s waits; the user's reload drops it.
	r.ended(1, core.GoneMemory)
	if !r.gone.Waiting(1) {
		t.Fatal("no reload waits")
	}
	td.renderers.userReload(td.mainID())
	if r.gone.Waiting(1) {
		t.Fatal("the user's reload left the waiting one")
	}
	// An end the webview asked for is none.
	r.ended(1, core.GoneByAPI)
	if len(reloaded()) != 1 || r.gone.Waiting(1) {
		t.Fatal("an end by the API reloaded")
	}
}

// A window Go opened that closes while its reload waits is never reloaded;
// its reload key drops the waiting one too.
func TestRendererSecondaryClosedWhileWaiting(t *testing.T) {
	td := newTestDesktop(t)
	r, reloaded := testRenderers(td)
	if err := td.openWindow("/", false); err != nil {
		t.Fatal(err)
	}
	r.watch(2, fakeView())
	r.ended(2, core.GoneCrashed)
	r.ended(2, core.GoneCrashed)
	if !r.gone.Waiting(2) {
		t.Fatal("no reload waits")
	}
	td.windows[2].Close()
	if r.watching(2) || r.gone.Waiting(2) {
		t.Fatal("the closed window is still watched")
	}
	// A reload that fired anyway finds no view.
	r.reload(2)
	if len(reloaded()) != 1 {
		t.Fatalf("reloads: %d", len(reloaded()))
	}
	// Reload of a window Go opened: the waiting reload is dropped.
	if err := td.openWindow("/", false); err != nil {
		t.Fatal(err)
	}
	r.watch(3, fakeView())
	r.ended(3, core.GoneCrashed)
	r.ended(3, core.GoneCrashed)
	td.renderers.userReload(3)
	if r.gone.Waiting(3) {
		t.Fatal("the user's reload left the waiting one")
	}
}

// Without a watch (a test's desktop, or before run), nothing breaks.
func TestRendererNilWatch(t *testing.T) {
	var r *rendererWatch
	r.forget(1)
	r.userReload(1)
	d := &desktop{wins: newWindowSet()}
	d.rendererDied(1)
	// A watch without a native reload (Windows, macOS) reloads nothing.
	w := newRendererWatch()
	w.onMain = func(f func()) { f() }
	w.reloadView = nil
	w.watch(1, fakeView())
	w.reload(1)
	w.userReload(0)
}

// A view not found is logged once.
func TestRendererNotFoundOnce(t *testing.T) {
	r := newRendererWatch()
	r.notFound(1)
	r.notFound(2)
	if !r.warned.Load() {
		t.Fatal("not marked")
	}
}

// macOS: the 4th end in 5 minutes sends the main window to the crashed
// page, and closes a window Go opened.
func TestRendererDiedStops(t *testing.T) {
	td := newTestDesktop(t)
	testRenderers(td)
	crashed := 0
	orig := crashMain
	t.Cleanup(func() { crashMain = orig })
	crashMain = func(*desktop) { crashed++ }
	for range core.MaxDeaths - 1 {
		td.rendererDied(1)
	}
	if crashed != 0 {
		t.Fatal("stopped too soon")
	}
	td.rendererDied(1)
	if crashed != 1 {
		t.Fatalf("crashed page shown %d times", crashed)
	}
	if err := td.openWindow("/", false); err != nil {
		t.Fatal(err)
	}
	for range core.MaxDeaths {
		td.rendererDied(2)
	}
	if td.windows[2].closes.Load() != 1 || td.wins.isSecondary(2) || crashed != 1 {
		t.Fatal("the window Go opened was not closed")
	}
	// An unknown window: nothing.
	for range core.MaxDeaths {
		td.rendererDied(9)
	}
	if crashed != 1 {
		t.Fatal("an unknown window showed the crashed page")
	}
}

// crashMain sends the main window to the crashed page; none once it closed.
func TestCrashMainWithoutWindow(t *testing.T) {
	td := newTestDesktop(t)
	td.wins.closeMain()
	crashMain(td.desktop)
}

// What the app adds rests on what the linked Wails does: on Linux it puts the
// web view in a box in the window and watches no end of the page's process
// (else both would reload); on macOS it reloads the page itself and reports
// the end; on Windows it loads the last URL Go set again. A new Wails that
// changes one of these fails here, to check webview_gone*.go against it.
func TestWailsRendererRecovery(t *testing.T) {
	out, err := exec.Command("go", "list", "-m", "-json", "github.com/wailsapp/wails/v3").Output()
	if err != nil {
		t.Skip("no go command to locate Wails:", err)
	}
	var linked struct {
		Dir     string
		Replace *struct{ Dir string }
	}
	if err := json.Unmarshal(out, &linked); err != nil {
		t.Fatal(err)
	}
	dir := linked.Dir
	if linked.Replace != nil && linked.Replace.Dir != "" {
		dir = linked.Replace.Dir
	}
	if dir == "" {
		t.Skip("Wails is not in the module cache")
	}
	read := func(name string) string {
		src, err := os.ReadFile(filepath.Join(dir, "pkg", "application", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(src)
	}
	linux := read("linux_cgo.go")
	if strings.Contains(linux, "web-process-terminated") {
		t.Error("Wails now watches web-process-terminated on Linux: check webview_gone_linux.go does not reload twice")
	}
	if !strings.Contains(linux, "C.gtk_window_set_child((*C.GtkWindow)(window), (*C.GtkWidget)(vbox))") ||
		!strings.Contains(linux, "C.gtk_box_append((*C.GtkBox)(vbox), (*C.GtkWidget)(webview))") {
		t.Error("Wails no longer puts the web view in a box in the window: check termote_find_webview")
	}
	if mac := read("webview_window_darwin.m"); !strings.Contains(mac, "processWindowEvent(self.windowId, EventWebViewWebContentProcessDidTerminate);\n    }\n    [webView reload];") {
		t.Error("Wails no longer reloads the page and reports its end on macOS: check webview_gone_darwin.go")
	}
	if win := read("webview_window_windows.go"); !strings.Contains(win, "lastNavigatedURL") || !strings.Contains(win, "maxWebviewRecoveryAttempts") {
		t.Error("Wails changed how it recovers a page on Windows: check webview_gone_other.go and the offline page's step to \"/\"")
	}
}
