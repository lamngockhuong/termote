package main

import (
	"context"
	"log"
	"runtime"
	"sync"
	"time"

	"github.com/lamngockhuong/termote/desktop/internal/core"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// termote:// links (core.DeepLink). One reaches the app from its command
// line (Windows, Linux: the OS runs the app with the link, read once in
// main), from another launch over the instance channel (core.ServeOpen),
// or from macOS's Apple event; Wails' URL event is used on macOS only, as
// on Windows and Linux it takes any argument with "://". The link waits
// here, one at a time (the newest wins), for at most linkHold, until the
// app runs with a target; it then opens in the main window, only when that
// window shows the app's own start page (not the offline or crash page).
// A link to another target than the one open asks first.

// linkHold is how long a link waits for the app to open it.
const linkHold = 60 * time.Second

// linkBox holds the one link waiting to open.
type linkBox struct {
	mu   sync.Mutex
	link core.DeepLink
	at   time.Time
	has  bool
	// seq counts the links put; asking: a dialog asks about one.
	seq    uint64
	asking bool
	now    func() time.Time
}

func (b *linkBox) clock() time.Time {
	if b.now != nil {
		return b.now()
	}
	return time.Now()
}

// put keeps l, in place of any link waiting.
func (b *linkBox) put(l core.DeepLink) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.link, b.at, b.has = l, b.clock(), true
	b.seq++
}

// take hands out the link waiting and its number: none while a dialog asks
// about another, and none older than linkHold (dropped).
func (b *linkBox) take() (core.DeepLink, uint64, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.has || b.asking {
		return core.DeepLink{}, 0, false
	}
	b.has = false
	if b.clock().Sub(b.at) > linkHold {
		log.Printf("deep link: the app was not ready for %s: the link was dropped", linkHold)
		return core.DeepLink{}, 0, false
	}
	return b.link, b.seq, true
}

// ask marks a dialog asking about link seq; done ends it, and reports
// whether a newer link came meanwhile (the answer is then dropped).
func (b *linkBox) ask() {
	b.mu.Lock()
	b.asking = true
	b.mu.Unlock()
}

func (b *linkBox) done(seq uint64) (newer bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.asking = false
	return b.seq != seq
}

// receiveLink keeps a link to open, brings the main window forward when
// show, and opens the link once the app can: false while the app quits
// (the instance channel answers busy, the launch tries again).
func (d *desktop) receiveLink(l core.DeepLink, show bool) bool {
	if d.quitting.Load() {
		return false
	}
	d.links.put(l)
	if show {
		d.showAsked()
	}
	go d.deliverLink(false)
	return true
}

// deliverLink opens the link waiting, once the app runs with a target: at
// once in the target it names when that is the one open, after the user
// agreed when it is another. reloaded: the main window was just sent to
// the start again (a target chosen), so the link is loaded rather than
// assigned to the page on its way out.
func (d *desktop) deliverLink(reloaded bool) {
	if !d.started.Load() {
		// The app's start delivers it.
		return
	}
	cur := d.current()
	if cur == nil {
		// The first choice of target is asked: delivered once made.
		return
	}
	l, seq, ok := d.links.take()
	if !ok {
		return
	}
	t, ok := core.LinkTarget(l, d.targets, cur.Target, d.ownDistro)
	if !ok {
		log.Printf("deep link: it names a target the app does not have: dropped")
		return
	}
	if t.ID == cur.Target.ID {
		if reloaded {
			navigateMain(d, t.ID, l.AppLink())
		} else {
			openLinkInPage(d, t.ID, l.AppLink())
		}
		return
	}
	d.links.ask()
	go func() {
		// One question for both: the switch also loses unsaved changes.
		body, told := d.tr("link.switchBody", t.Label), d.wins.anyUnsaved()
		if told {
			body += "\n\n" + d.tr("unsaved.message")
		}
		yes := d.ask(context.Background(), d.tr("link.switchTitle"), body, d.tr("link.switch"))
		other := func() bool { b := d.current(); return b == nil || b.Target.ID != t.ID }
		// Changes made while the dialog was open were not told.
		if yes && !told && other() {
			yes = d.allowLosing("switch")
		}
		if d.links.done(seq) {
			// A newer link came while a dialog was open: its own turn.
			d.deliverLink(false)
			return
		}
		if !yes {
			return
		}
		if other() {
			switchTarget(d, t)
		}
		navigateMain(d, t.ID, l.AppLink())
	}()
}

// switchTarget makes t the target, the main window sent to its start.
// Tests replace it.
var switchTarget = func(d *desktop, t core.Target) { d.setTarget(t, true) }

// linkScript sends the page to link only when it is the app's own start
// page: not the offline or crash page, nor a page of another origin.
func linkScript(origin, link string) string {
	return "if(location.protocol+'//'+location.host===" + jsString(origin) +
		"&&location.pathname==='/'){location.assign(" + jsString(link) + ")}"
}

// openLinkInPage sends the main window's page to link (an AppLink, checked
// again by ValidLink, resolved for target targetID); a page still loading
// takes it once loaded. Tests replace it.
var openLinkInPage = func(d *desktop, targetID, link string) {
	w := d.mainWebview()
	if w == nil || !core.ValidLink(link) {
		return
	}
	d.sendLink(link, targetID, func() { w.ExecJS(linkScript(core.AppOrigin(), link)) })
}

// navigateMain loads link in the main window, and brings it forward. Tests
// replace it.
// While the startup page shows, Go sends the window on to link once the
// target is reached (sendLink).
var navigateMain = func(d *desktop, targetID, link string) {
	w := d.mainWebview()
	if w == nil || !core.ValidLink(link) {
		return
	}
	d.sendLink(link, targetID, func() { w.SetURL(link) })
	d.showWindow()
}

// linkEvent is macOS's Apple event for a link: kept as one from another
// launch. While the app quits for its update, the link goes to the new copy
// over the instance channel.
func (d *desktop) linkEvent(raw string) {
	l, ok := core.ParseDeepLink(raw)
	if !ok {
		log.Printf("deep link: dropped a link that is not one the app opens")
		return
	}
	if d.receiveLink(l, true) {
		return
	}
	if d.handoff.Load() != nil {
		go func() {
			if err := core.SendLink(d.dir, l.Query()); err != nil {
				log.Printf("deep link: the new copy did not take the link: %v", core.ErrKind(err))
			}
		}()
	}
}

// watchLinks hears macOS's Apple events for links, which may come before
// the app started (a cold start): the link then waits for it.
func (d *desktop) watchLinks() {
	if runtime.GOOS != "darwin" {
		return
	}
	d.app.Event.OnApplicationEvent(events.Common.ApplicationLaunchedWithUrl, func(e *application.ApplicationEvent) {
		d.linkEvent(e.Context().URL())
	})
}

// ownDistro is the WSL distro this copy runs in (WSLg), whose target is
// this computer's for a link: "" elsewhere.
func ownDistro(goos string, getenv func(string) string) string {
	if goos != "linux" {
		return ""
	}
	return getenv("WSL_DISTRO_NAME")
}

// startLink is the link this launch was given on its command line: false
// for none, or for one that is not a link the app opens (dropped).
func startLink(args []string) (core.DeepLink, bool) {
	raw, ok := core.LinkArg(args)
	if !ok {
		return core.DeepLink{}, false
	}
	l, ok := core.ParseDeepLink(raw)
	if !ok {
		log.Printf("deep link: dropped a link that is not one the app opens")
	}
	return l, ok
}
