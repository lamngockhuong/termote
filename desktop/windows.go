package main

import (
	"encoding/json"
	"log"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/lamngockhuong/termote/desktop/internal/core"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// The app's windows: the main one, and the windows Go opens on a link of the
// app when the page asks (POST /desktop/window). The webview never opens one
// itself. Every window is built from the same options (windowOptions), gets
// the token and the closing hook before its page loads (Window.OnCreate), and
// takes its title from its page (POST /desktop/title).
//
// Lock rule: no Wails window call is made while windowSet.mu is held, and
// nothing running on the main thread takes it; what a call needs is copied
// under the lock first.

const (
	// maxWindows bounds the windows Go opens, the main one not counted.
	maxWindows = 8
	// openEvery is the least time between two windows Go opens.
	openEvery = 250 * time.Millisecond
	// closeWait bounds the wait for the windows to close before the proxy
	// reaches another target.
	closeWait = 2 * time.Second
	// maxPageTitle bounds the page's part of a title, in characters; the
	// app's own part comes after it.
	maxPageTitle = 80
	// pageTitleSuffix is what pageTitle() of the PWA ends a title with.
	pageTitleSuffix = " · Termote"
	// waitingMark is WAITING_MARK of the PWA: an agent waits.
	waitingMark = "●"
)

// appWindow is what windowSet needs of a window (an
// *application.WebviewWindow in the app).
type appWindow interface {
	ID() uint
	Close()
	IsFocused() bool
	IsVisible() bool
	IsMinimised() bool
}

// windowSet is the state of the app's windows.
type windowSet struct {
	mu sync.Mutex
	// main is the main window; mainClosed once it closed. mainHidden: it was
	// closed into the background (hidden, still the main window); hideWait:
	// the hiding waits for macOS to leave full screen first.
	main       appWindow
	mainClosed bool
	mainHidden bool
	hideWait   bool
	// secondaries are the windows Go opened, never the main one.
	secondaries map[uint]appWindow
	// gone are windows that closed before they were added.
	gone map[uint]bool
	// pending counts the windows being opened.
	pending  int
	lastOpen time.Time
	// epoch changes when the windows Go opened must close: another target,
	// the offline page, an update, the main window closing.
	epoch uint64
	// switching: the target is changing (beginSwitch to endSwitch), no
	// window may open: it would load the next target on a link of the last.
	switching bool
	// mainOffline: the main window shows the offline page (its title only).
	mainOffline bool
	// mainStarting: Go sent the main window to the startup page, and is
	// the one to send it on (its title only, as offline).
	mainStarting bool
	// pageTitles are the titles the pages told, the main window's too.
	pageTitles map[uint]string
	// unsaved are the windows whose page holds changes only it has
	// (unsaved.go).
	unsaved map[uint]bool
	// kept: the target was not reached, and windows with unsaved changes
	// keep their page (leaveUnreached).
	kept bool
	// label names the target when there are several, "" otherwise; lang,
	// when set, is the page's language, which this computer's label takes.
	label string
	lang  func() string
	now   func() time.Time
}

func newWindowSet() *windowSet {
	return &windowSet{secondaries: map[uint]appWindow{}, gone: map[uint]bool{}, pageTitles: map[uint]string{}, unsaved: map[uint]bool{}, now: time.Now}
}

// setMain makes w the main window.
func (s *windowSet) setMain(w appWindow) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.main = w
}

// mainWindow is the main window, nil once it closed.
func (s *windowSet) mainWindow() appWindow {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.mainClosed {
		return nil
	}
	return s.main
}

func (s *windowSet) isMain(id uint) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.main != nil && !s.mainClosed && s.main.ID() == id
}

func (s *windowSet) isSecondary(id uint) bool { return s.secondary(id) != nil }

// secondary is window id when Go opened it, else nil.
func (s *windowSet) secondary(id uint) appWindow {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.secondaries[id]
}

// reserve holds a place for a new window: the epoch to give add, or why no
// window may open now.
func (s *windowSet) reserve() (uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	switch {
	case s.mainClosed || s.main == nil || s.switching:
		return 0, core.ErrNotReady
	case len(s.secondaries)+s.pending >= maxWindows:
		return 0, core.ErrTooManyWindows
	case now.Sub(s.lastOpen) < openEvery:
		return 0, core.ErrTooFast
	}
	s.pending++
	s.lastOpen = now
	return s.epoch, nil
}

// add gives back the place reserve held, keeping w when it was opened in
// epoch and still may stay: false when the caller must close it.
func (s *windowSet) add(epoch uint64, w appWindow) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending--
	if w == nil {
		return false
	}
	id := w.ID()
	if s.gone[id] {
		delete(s.gone, id)
		return true
	}
	if epoch != s.epoch || s.mainClosed {
		return false
	}
	s.secondaries[id] = w
	return true
}

// closed forgets window id, which is closing.
func (s *windowSet) closed(id uint) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.pageTitles, id)
	delete(s.unsaved, id)
	if _, ok := s.secondaries[id]; ok {
		delete(s.secondaries, id)
		return
	}
	if s.pending > 0 && (s.main == nil || s.main.ID() != id) {
		s.gone[id] = true
	}
}

// bumpEpoch closes the windows Go opened (they belong to what the main
// window showed) and forgets the main window's page title: the windows to
// close.
func (s *windowSet) bumpEpoch() []appWindow {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.epoch++
	if s.main != nil {
		delete(s.pageTitles, s.main.ID())
	}
	// Go closes these itself: no question holds them.
	for id := range s.secondaries {
		delete(s.unsaved, id)
	}
	return s.secondariesLocked()
}

// beginSwitch is bumpEpoch for a change of target: no window opens until
// endSwitch.
func (s *windowSet) beginSwitch() []appWindow {
	s.mu.Lock()
	s.switching = true
	s.mu.Unlock()
	return s.bumpEpoch()
}

// endSwitch lets windows open again, once the main window was sent to the
// next target.
func (s *windowSet) endSwitch() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.switching = false
}

// closeMain marks the main window closed: the windows to close with it.
func (s *windowSet) closeMain() []appWindow {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mainClosed = true
	s.mainHidden, s.hideWait = false, false
	s.epoch++
	return s.secondariesLocked()
}

// hideMain marks the main window closed into the background: it stays the
// main window, and the windows Go opened stay open.
func (s *windowSet) hideMain() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.main != nil && !s.mainClosed {
		s.mainHidden = true
	}
}

// isMainHidden reports the main window closed into the background.
func (s *windowSet) isMainHidden() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mainHidden
}

// waitToHide marks the hiding as waiting for the end of full screen.
func (s *windowSet) waitToHide() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hideWait = s.mainHidden
}

// takeHideWait reports, once, that full screen ended for a hiding still
// asked for.
func (s *windowSet) takeHideWait() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	ok := s.hideWait && s.mainHidden
	s.hideWait = false
	return ok
}

// shown marks the main window shown again: a hiding still waiting is
// dropped.
func (s *windowSet) shown() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mainHidden, s.hideWait = false, false
}

func (s *windowSet) secondariesLocked() []appWindow {
	ws := make([]appWindow, 0, len(s.secondaries))
	for _, w := range s.secondaries {
		ws = append(ws, w)
	}
	return ws
}

// all is every open window, the main one first.
func (s *windowSet) all() []appWindow {
	s.mu.Lock()
	defer s.mu.Unlock()
	ws := s.secondariesLocked()
	if s.main != nil && !s.mainClosed {
		ws = append([]appWindow{s.main}, ws...)
	}
	return ws
}

// waitClosed waits until no window Go opened is left, nor one being opened
// (add closes it), at most d: false when some are.
func (s *windowSet) waitClosed(d time.Duration) bool {
	deadline := time.Now().Add(d)
	for {
		s.mu.Lock()
		n := len(s.secondaries) + s.pending
		s.mu.Unlock()
		if n == 0 {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// setPageTitle keeps the title the page of window id told: changed is false
// when it told it already.
func (s *windowSet) setPageTitle(id uint, title string) (changed bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	isMain := s.main != nil && !s.mainClosed && s.main.ID() == id
	if _, ok := s.secondaries[id]; !ok && !isMain {
		return false, core.ErrNotAWindow
	}
	if isMain && (s.mainOffline || s.mainStarting) {
		// The offline and startup pages send none: this is a late title of
		// the page before them. Go clears mainOffline and mainStarting when
		// it sends the main window back to the PWA, which then tells its
		// title again.
		return false, nil
	}
	if old, ok := s.pageTitles[id]; ok && old == title {
		return false, nil
	}
	s.pageTitles[id] = title
	return true, nil
}

// setOffline tells whether the main window shows the offline page.
func (s *windowSet) setOffline(offline bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mainOffline = offline
}

// isOffline reports whether the main window shows the offline page.
func (s *windowSet) isOffline() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mainOffline
}

// setStarting tells whether the main window shows the startup page.
func (s *windowSet) setStarting(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mainStarting = on
}

// isStarting reports whether the main window shows the startup page.
func (s *windowSet) isStarting() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mainStarting
}

// takeStarting reports whether the main window shows the startup page,
// and clears it: true once, for the one that sends it on.
func (s *windowSet) takeStarting() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	was := s.mainStarting
	s.mainStarting = false
	return was
}

// setLabel names the target in the titles ("" with a single target).
func (s *windowSet) setLabel(label string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.label = label
}

// title is what window id shows now.
func (s *windowSet) title(id uint) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	page := s.pageTitles[id]
	if s.main != nil && s.main.ID() == id && (s.mainOffline || s.mainStarting) {
		page = ""
	}
	label, lang := s.label, "en"
	if s.lang != nil {
		lang = s.lang()
	}
	if label != "" {
		label = core.TargetName(lang, label)
	}
	return composeTitle(lang, page, label)
}

// composeTitle is a window's title: the page's part, at most maxPageTitle
// characters, then the app's own, which the page cannot push out; the target
// when label names one, in lang's parentheses.
func composeTitle(lang, page, label string) string {
	page = strings.TrimSpace(strings.TrimSuffix(page, pageTitleSuffix))
	if utf8.RuneCountInString(page) > maxPageTitle {
		page = strings.TrimSpace(string([]rune(page)[:maxPageTitle]))
	}
	// The page's title without a name ("Termote", "● Termote") keeps only
	// its waiting mark.
	if rest, ok := strings.CutSuffix(page, "Termote"); ok && (strings.TrimSpace(rest) == "" || strings.TrimSpace(rest) == waitingMark) {
		page = ""
		if strings.TrimSpace(rest) != "" {
			page = waitingMark + " "
		}
		if label != "" {
			return page + "Termote — " + label
		}
		return page + "Termote"
	}
	if page == "" {
		if label != "" {
			return "Termote — " + label
		}
		return "Termote"
	}
	if label != "" {
		return page + " — Termote" + core.InParens(lang, label)
	}
	return page + " — Termote"
}

// windowOptions are the options of every window: the same device
// permissions and shortcuts. popup is the smaller size of a popup.
func (d *desktop) windowOptions(url string, popup bool) application.WebviewWindowOptions {
	opts := application.WebviewWindowOptions{
		Title:       "Termote",
		Width:       1280,
		Height:      820,
		MinWidth:    480,
		MinHeight:   360,
		URL:         url,
		Permissions: windowPermissions(),
		// A file dropped on an element marked data-file-drop-target (the
		// terminal, the Chat composer) reaches Go with its path
		// (filesDropped); a drop anywhere else does nothing.
		EnableFileDrop: true,
	}
	if popup {
		opts.Width, opts.Height = 1100, 800
	}
	// Every window shows the interface size kept (zoom.go); macOS ignores
	// this option, onWindowCreated gives it there.
	opts.Zoom = d.zoomLevel()
	// With a tray, the menu lives on the tray icon, so a window keeps no
	// menu bar of a single item; its shortcuts become the window's key
	// bindings (windowKeys).
	if keys := d.windowKeys(); len(keys) > 0 {
		opts.KeyBindings = keys
	}
	if !d.trayMode {
		opts.UseApplicationMenu = true
	}
	return opts
}

// onWindowCreated runs for every window before it runs: its token and its
// closing hook are there before its page loads.
func (d *desktop) onWindowCreated(w application.Window) {
	ww, ok := w.(*application.WebviewWindow)
	if !ok {
		return
	}
	ww.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		// A new page: what the one before held is gone. Before the token,
		// which the page needs to tell of its own.
		d.pageReplaced(ww.ID())
		d.giveToken(ww)
		d.giveWebAddress(ww)
		d.syncZoom(ww)
	})
	// macOS applies no Zoom option: the level is given as the page starts
	// loading, before it lays out.
	if currentOS == "darwin" {
		ww.OnWindowEvent(events.Mac.WebViewDidStartProvisionalNavigation, func(*application.WindowEvent) { d.syncZoom(ww) })
	}
	// Its page's end is watched from its first load (webview_gone.go).
	watchRenderer(d, ww)
	ww.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) { filesDropped(ww, e) })
	// The main window is the first one created (run sets OnCreate just
	// before it).
	kind := "other"
	if d.mainSeen.CompareAndSwap(false, true) {
		kind = "main"
	}
	d.traceWindow(ww, kind)
	ww.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if d.windowClosing(ww.ID()) {
			e.Cancel()
		}
	})
	// Windows' overlay goes to the window it last saw focused: a count sent
	// before, or while another window had focus, reached that one only.
	if runtime.GOOS == "windows" {
		ww.OnWindowEvent(events.Common.WindowFocus, func(*application.WindowEvent) { go d.badge.Reapply() })
	}
}

// giveToken puts the token into w's main frame, each time a page has loaded
// the runtime: a sandboxed frame never gets it, nor a page of another origin
// (Wails reports the runtime ready for whatever document the main frame
// holds). Compared by scheme and host: the URL spec makes the origin of a
// custom scheme (wails://) opaque.
func (d *desktop) giveToken(w *application.WebviewWindow) {
	w.ExecJS("if(location.protocol+'//'+location.host===" + jsString(core.AppOrigin()) + "){window.__termoteDesktopToken=" +
		jsString(d.proxy.Token()) + ";window.dispatchEvent(new Event('termote-desktop-token'))}")
}

// fileDropEvent is the page event a drop of files on the window becomes.
const fileDropEvent = "termote-file-drop"

// filesDropped hands w's page the paths of the files dropped on it, with
// the drop target's mark: the page types or attaches them (a browser never
// learns a dropped file's path).
func filesDropped(w *application.WebviewWindow, e *application.WindowEvent) {
	paths := e.Context().DroppedFiles()
	if len(paths) == 0 {
		return
	}
	target := ""
	if det := e.Context().DropTargetDetails(); det != nil {
		target = det.Attributes["data-file-drop-target"]
	}
	w.ExecJS(fileDropScript(core.AppOrigin(), paths, target))
}

// fileDropScript dispatches fileDropEvent with the paths and the target's
// mark, only on the app's own origin, as giveToken; both go in as JSON
// data, never as code.
func fileDropScript(origin string, paths []string, target string) string {
	data, _ := json.Marshal(struct {
		Origin string   `json:"origin"`
		Paths  []string `json:"paths"`
		Target string   `json:"target"`
	}{origin, paths, target})
	return "(function(d){if(location.protocol+'//'+location.host!==d.origin)return;" +
		"window.dispatchEvent(new CustomEvent(" + jsString(fileDropEvent) + ",{detail:{paths:d.paths,target:d.target}}))})(" +
		string(data) + ")"
}

// windowClosing runs when window id closes, and reports whether the close
// is cancelled. The main window hides instead while the app keeps running
// in the background (keepRunning): the windows Go opened stay. Otherwise it
// closes every other and the app quits with it. Another window is
// forgotten. Wails' quit closes every window through here too: quitting is
// set first, so nothing hides then. A close that would lose unsaved changes
// is cancelled, and asked first (unsaved.go).
func (d *desktop) windowClosing(id uint) (cancel bool) {
	if d.wins.isMain(id) {
		if d.keepRunning() {
			d.wins.hideMain()
			d.hideMain()
			return true
		}
		if d.holdQuit() {
			return true
		}
		for _, w := range d.wins.closeMain() {
			w.Close()
		}
		// macOS keeps an app without windows running (the app's option is
		// off there, so a hidden main window never makes it quit): it quits
		// here, as on the other systems.
		if currentOS == "darwin" && !d.quitting.Load() {
			go d.quit()
		}
		return false
	}
	if d.holdClose(id) {
		return true
	}
	d.wins.closed(id)
	d.renderers.forget(id)
	return false
}

// currentOS is the system the app runs on; a test replaces it.
var currentOS = runtime.GOOS

// keepRunning reports whether closing the main window now hides it: the
// setting is on, something shows the app again (the tray icon, the Dock),
// and the app is not quitting or ending with the session.
func (d *desktop) keepRunning() bool {
	if d.quitting.Load() || d.sessionEnding.Load() || !core.CloseAvailable(currentOS, d.trayMode) {
		return false
	}
	return d.settings == nil || d.settings.App().KeepsRunning()
}

// hideMain hides the main window, after the closing event ended. On macOS a
// window in full screen leaves it first and hides once it did (hidden at
// once, its Space stays black), unless it was shown again meanwhile. The
// first time, a notice tells that the app still runs.
func (d *desktop) hideMain() {
	w := d.mainWebview()
	if w == nil {
		return
	}
	application.InvokeAsync(func() {
		if !d.wins.isMainHidden() {
			return
		}
		if currentOS == "darwin" && w.IsFullscreen() {
			d.wins.waitToHide()
			w.UnFullscreen()
			return
		}
		w.Hide()
	})
	go d.closeHint()
}

// closeHintID is the notice's notification id.
const closeHintID = "termote-background"

// closeHint sends, once ever, the notice that the app still runs and how it
// quits; kept as sent only once it was.
func (d *desktop) closeHint() {
	if d.settings == nil || d.settings.App().CloseHintShown || !d.hintSending.CompareAndSwap(false, true) {
		return
	}
	defer d.hintSending.Store(false)
	body := "background.body.tray"
	if currentOS == "darwin" {
		body = "background.body.dock"
	}
	n := core.Notification{ID: closeHintID, Title: d.tr("background.title"), Body: d.tr(body), Link: "/"}
	if err := sendNotice(d, n); err != nil {
		return
	}
	if _, err := d.settings.MarkCloseHintShown(); err != nil {
		log.Printf("cannot save the settings: %v", core.ErrKind(err))
	}
}

// sendNotice shows a notification natively; a test replaces it.
var sendNotice = func(d *desktop, n core.Notification) error { return d.notify(n) }

// closeWindows closes the windows Go opened: they belong to what the main
// window showed.
func (d *desktop) closeWindows() { d.closeAll(d.wins.bumpEpoch()) }

func (d *desktop) closeAll(ws []appWindow) {
	for _, w := range ws {
		w.Close()
	}
	d.applyTitle(d.mainID())
}

// newWindow opens a window; a test replaces it.
var newWindow = func(d *desktop, opts application.WebviewWindowOptions) appWindow {
	return d.app.Window.NewWithOptions(opts)
}

// openWindow opens a window on link (POST /desktop/window).
func (d *desktop) openWindow(link string, popup bool) error {
	if !core.ValidWindowLink(link) || d.current() == nil {
		return core.ErrNotReady
	}
	epoch, err := d.wins.reserve()
	if err != nil {
		return err
	}
	opts := d.windowOptions(core.AppOrigin()+link, popup)
	opts.Name = "win-" + strconv.FormatUint(d.windowSeq.Add(1), 10)
	opts.Title = d.wins.title(0)
	w := newWindow(d, opts)
	if !d.wins.add(epoch, w) {
		if w != nil {
			w.Close()
		}
		return core.ErrNotReady
	}
	return nil
}

// openInMain sends the main window to link and closes sender, a window Go
// opened (POST /desktop/window/main).
func (d *desktop) openInMain(sender uint, link string) error {
	w := d.wins.secondary(sender)
	if d.wins.mainWindow() == nil || w == nil || !core.ValidWindowLink(link) {
		return core.ErrNotAWindow
	}
	// An HTTP handler's goroutine: navMu may be taken. The link replaces
	// the startup page; the target, once reached, does not send the window
	// on to "/".
	d.navMu.Lock()
	d.dropStartingLocked()
	if mw := d.mainWebview(); mw != nil {
		d.wins.setOffline(false)
		d.wins.shown()
		mw.ExecJS(mainLinkScript(core.AppOrigin(), link))
		bringForward(mw)
	}
	d.navMu.Unlock()
	w.Close()
	return nil
}

// mainLinkScript is what sends the main window to link, a ValidWindowLink.
// WKWebView loads the page again on any URL Go sets, even one that differs
// from the page's only by its fragment (WebView2 and WebKitGTK change the
// hash only), which drops the terminal streams. So the page decides: when
// link has a fragment and the page shows the same path and query, it changes
// its hash (hashchange, no reload); otherwise it loads origin+link. Only on
// the app's own origin, as giveToken. The link goes in as JSON data, never as
// code.
func mainLinkScript(origin, link string) string {
	base, frag, _ := strings.Cut(link, "#")
	hash := ""
	if frag != "" {
		hash = "#" + frag
	}
	data, _ := json.Marshal(struct {
		Origin string `json:"origin"`
		Base   string `json:"base"`
		Hash   string `json:"hash"`
		URL    string `json:"url"`
	}{origin, base, hash, origin + link})
	return "(function(d){if(location.protocol+'//'+location.host!==d.origin)return;" +
		"if(d.hash&&location.pathname+location.search===d.base){location.hash=d.hash}else{location.assign(d.url)}})(" +
		string(data) + ")"
}

// bringForward shows the main window w in front.
func bringForward(w *application.WebviewWindow) {
	w.UnMinimise()
	w.Show()
	w.Focus()
}

// setTitle takes title as the page title of window sender (POST
// /desktop/title).
func (d *desktop) setTitle(sender uint, title string) error {
	changed, err := d.wins.setPageTitle(sender, title)
	if err != nil || !changed {
		return err
	}
	d.applyTitle(sender)
	return nil
}

// applyTitle shows the title of window id on the main thread, after it, so
// the last one asked is the one shown; a window gone by then is skipped
// (Wails' SetTitle does not check).
func (d *desktop) applyTitle(id uint) {
	if id == 0 {
		return
	}
	title := d.wins.title(id)
	setNativeTitle(d, id, title)
}

// setNativeTitle sets a window's title; a test replaces it.
var setNativeTitle = func(d *desktop, id uint, title string) {
	application.InvokeAsync(func() {
		if w, ok := d.app.Window.GetByID(id); ok {
			w.SetTitle(title)
		}
	})
}

// mainID is the main window's ID, 0 once it closed.
func (d *desktop) mainID() uint {
	if w := d.wins.mainWindow(); w != nil {
		return w.ID()
	}
	return 0
}

// mainWebview is the main window, nil once it closed: a closed window's
// Show would build it again.
func (d *desktop) mainWebview() *application.WebviewWindow {
	if d.wins.mainWindow() == nil {
		return nil
	}
	return d.win
}

// reloadWindow reloads window w (the Reload shortcut, or the menu item on
// the window in front): a window Go opened reloads its page, the main one
// goes back to the app's start. Unsaved changes there are asked about first.
func (d *desktop) reloadWindow(w application.Window) {
	id, run := d.mainID(), func() { reloadMain(d) }
	if w != nil && d.wins.isSecondary(w.ID()) {
		id, run = w.ID(), func() {
			d.renderers.userReload(w.ID())
			reloadPage(w)
			// Kept while the target was not reached: tried again.
			if d.wins.takeKept() {
				d.tryKeptAgain()
			}
		}
	}
	if !d.holdReload(id, run) {
		run()
	}
}

// reloadMain and reloadPage reload the main window and one Go opened; a test
// replaces them.
var (
	reloadMain = func(d *desktop) { d.reload() }
	reloadPage = func(w application.Window) { w.ExecJS("location.reload()") }
)

// anyWindowInFront reports a window on screen and focused, asked of each
// window as it is now: the page shows its own banner then.
func (d *desktop) anyWindowInFront() bool {
	ws := d.wins.all()
	front := false
	onMainThread(func() {
		for _, w := range ws {
			if w.IsFocused() && w.IsVisible() && !w.IsMinimised() {
				front = true
				return
			}
		}
	})
	return front
}

// toggleStep is what the toggle shortcut does to the main window.
type toggleStep int

const (
	// stepShow: show it, out of the Dock or the taskbar, focused.
	stepShow toggleStep = iota
	// stepHide: hide it, the tray icon shows it again.
	stepHide
	// stepHideApp: hide the app (macOS), so focus goes back to the app
	// before.
	stepHideApp
	// stepMinimise: Linux without a tray icon, where nothing would show a
	// hidden window again.
	stepMinimise
)

// toggleStepFor: a main window hidden, minimised or without focus is
// shown; one in front goes away as the system allows.
func toggleStepFor(visible, focused, minimised bool, goos string, tray bool) toggleStep {
	switch {
	case !visible || minimised || !focused:
		return stepShow
	case goos == "darwin":
		return stepHideApp
	case core.CloseAvailable(goos, tray):
		return stepHide
	}
	return stepMinimise
}

// toggleMain shows the main window, or hides it when it is in front.
func (d *desktop) toggleMain() {
	w := d.wins.mainWindow()
	if w == nil {
		return
	}
	var step toggleStep
	onMainThread(func() { step = toggleStepFor(w.IsVisible(), w.IsFocused(), w.IsMinimised(), currentOS, d.trayMode) })
	if step == stepHide {
		d.wins.hideMain()
	}
	mainStep(d, step)
}

// mainStep does step to the main window; a test replaces it.
var mainStep = func(d *desktop, step toggleStep) {
	w := d.mainWebview()
	if w == nil {
		return
	}
	switch step {
	case stepShow:
		if currentOS == "darwin" {
			// Hidden with the app (stepHideApp): the app shows first.
			application.InvokeAsync(d.app.Show)
		}
		d.showWindow()
	case stepHide:
		w.Hide()
	case stepHideApp:
		application.InvokeAsync(d.app.Hide)
	case stepMinimise:
		w.Minimise()
	}
}

// traceWindow traces w's showing, hiding, focus, minimising and closing
// while debug mode is on: its id and kind (main or other), never its title
// or URL.
func (d *desktop) traceWindow(w *application.WebviewWindow, kind string) {
	// Closing as a hook, registered before the one that may cancel it (a
	// main window closed into the background): Wails calls no listener of
	// a cancelled event.
	w.RegisterHook(events.Common.WindowClosing, func(*application.WindowEvent) {
		if d.trace.On() {
			d.debugf("window %d (%s): closing", w.ID(), kind)
		}
	})
	for _, ev := range []struct {
		typ  events.WindowEventType
		what string
	}{
		{events.Common.WindowShow, "shown"},
		{events.Common.WindowHide, "hidden"},
		{events.Common.WindowFocus, "focused"},
		{events.Common.WindowMinimise, "minimised"},
	} {
		what := ev.what
		w.OnWindowEvent(ev.typ, func(*application.WindowEvent) {
			if !d.trace.On() {
				return
			}
			d.debugf("window %d (%s): %s", w.ID(), kind, what)
		})
	}
}
