// Command termote-desktop is the Termote desktop app: the PWA in a Wails
// webview, reaching the termote server of this computer (or, on Windows, of
// a WSL distro) through `termote desktop-link`, so it needs no TCP port. It
// serves the PWA's desktop build itself, forwards the page's /api requests
// over the link with the cookie of its paired device, carries the terminal
// over Wails Streams, and shows native notifications from the server's event
// feed. The logic lives in internal/core; this file wires it to Wails.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lamngockhuong/termote/desktop/internal/core"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// The PWA's desktop build (pwa/dist-desktop), copied here by
// `make build-desktop`: go:embed cannot reach ../pwa.
//
//go:embed all:frontend/pwa
var assets embed.FS

//go:embed build/appicon.png
var appIcon []byte

// binEnv names a termote binary to run instead of the one installed (a
// checkout's build, for development).
const binEnv = "TERMOTE_DESKTOP_TERMOTE"

func main() {
	files, err := fs.Sub(assets, "frontend/pwa")
	if err == nil {
		_, err = fs.Stat(files, "index.html")
	}
	if err != nil {
		log.Fatal("the PWA's desktop build is missing: build the app with `make build-desktop`")
	}
	dir, err := core.ConfigDir()
	if err != nil {
		log.Fatalf("no config dir: %v", err)
	}
	origin := core.AppOrigin()
	d := &desktop{
		dir:     dir,
		targets: core.ListTargets(os.Getenv(binEnv)),
		proxy:   core.NewProxy(core.NewToken(), origin, core.NewPolicies(files, origin)),
	}
	d.run(files)
}

type desktop struct {
	app      *application.App
	win      *application.WebviewWindow
	proxy    *core.Proxy
	feed     *core.Feed
	notifier *notifications.NotificationService
	toasts   *osThread
	dir      string
	targets  []core.Target

	mu      sync.Mutex
	backend *core.Backend
	offline core.OfflineInfo
	version string

	webItem     *application.MenuItem
	versionItem *application.MenuItem
	targetItems map[string]*application.MenuItem

	focused       atomic.Bool
	warnedNotify  atomic.Bool
	togglingWeb   atomic.Bool
	notifyStarted chan struct{}
}

func (d *desktop) run(files fs.FS) {
	d.proxy.Save = d.askSavePath
	d.proxy.OnSignedIn = func() {
		d.feed.Wake()
		go d.refresh()
	}
	d.proxy.Offline = d.offlineInfo
	d.proxy.Retry = func(*http.Request) error { return d.check(context.Background()) }
	d.notifier = notifications.New()
	if runtime.GOOS == "windows" {
		d.toasts = newOSThread()
	}
	d.notifyStarted = make(chan struct{})
	d.feed = core.NewFeed(d.proxy, d.notify, d.quiet)

	d.app = application.New(application.Options{
		Name:        "Termote",
		Description: "Termote: your terminals and coding agents, without a web port",
		Icon:        appIcon,
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(files),
			Middleware: d.proxy.Middleware,
		},
		Mac:   application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		Linux: application.LinuxOptions{ProgramName: "termote-desktop"},
	})
	d.app.HandleStream(core.StreamName, func(c *application.StreamConn) { d.proxy.ServeStream(c) })

	saved := core.LoadSettings(d.dir)
	pick := saved.Target == "" && len(d.targets) > 1
	d.app.Menu.Set(d.menu())
	d.win = d.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:              "Termote",
		Width:              1280,
		Height:             820,
		MinWidth:           480,
		MinHeight:          360,
		URL:                "/",
		Hidden:             pick,
		UseApplicationMenu: true,
		Permissions:        windowPermissions(),
	})
	// The token goes to the main frame only, each time a page has loaded
	// the runtime: a sandboxed frame never gets it, nor a page of another
	// origin (Wails reports the runtime ready for whatever document the main
	// frame holds). Compared by scheme and host: the URL spec makes the
	// origin of a custom scheme (wails://) opaque.
	token := d.proxy.Token()
	d.win.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		d.win.ExecJS("if(location.protocol+'//'+location.host===" + jsString(core.AppOrigin()) + "){window.__termoteDesktopToken=" + jsString(token) +
			";window.dispatchEvent(new Event('termote-desktop-token'))}")
	})
	d.win.OnWindowEvent(events.Common.WindowFocus, func(*application.WindowEvent) { d.focused.Store(true) })
	d.win.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) { d.focused.Store(false) })

	if !pick {
		d.setTarget(core.PickTarget(d.targets, saved.Target), false)
	}
	d.app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go d.startNotifications()
		go d.feed.Run(context.Background())
		if pick {
			d.pickTarget(true)
			return
		}
		go d.refresh()
	})
	if err := d.app.Run(); err != nil {
		log.Fatal(err)
	}
	if b := d.current(); b != nil {
		b.Close()
	}
}

func (d *desktop) current() *core.Backend {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.backend
}

// setTarget makes t the target: its own link and cookies, saved as the
// choice. reload sends the window to the app's start again.
func (d *desktop) setTarget(t core.Target, reload bool) {
	if err := core.SaveSettings(d.dir, core.Settings{Target: t.ID}); err != nil {
		log.Printf("cannot save the target: %v", err)
	}
	b := core.NewBackend(t, core.NewLink(t.Command("desktop-link"), nil), core.OpenCookieStore(core.CookiePath(d.dir, t)))
	d.mu.Lock()
	old := d.backend
	d.backend, d.version = b, ""
	d.mu.Unlock()
	d.proxy.SetBackend(b)
	if old != nil {
		old.Close()
	}
	for id, item := range d.targetItems {
		item.SetChecked(id == t.ID)
	}
	if d.targetItems != nil && reload {
		d.updateMenu()
	}
	d.feed.Wake()
	if reload {
		d.win.SetURL("/")
		go d.refresh()
	}
}

// pickTarget asks which termote to use: on the first run with WSL distros,
// and from the menu.
func (d *desktop) pickTarget(first bool) {
	dlg := d.app.Dialog.Question().
		SetTitle("Choose a termote").
		SetMessage("Which termote should the app open? The choice is kept; change it later in the Termote menu.")
	for _, t := range d.targets {
		dlg.AddButton(t.Label).OnClick(func() {
			if b := d.current(); b == nil || b.Target.ID != t.ID {
				d.setTarget(t, true)
			}
			if first {
				d.win.Show()
			}
		})
	}
	dlg.Show()
}

// check starts the target's link and reports why it cannot; the offline page
// tells it.
func (d *desktop) check(ctx context.Context) error {
	b := d.current()
	if b == nil {
		return errors.New("no target")
	}
	err := b.Link.Check(ctx)
	info := core.OfflineInfo{Target: b.Target.Label}
	var le *core.LinkError
	if errors.As(err, &le) {
		info.Missing, info.Message = le.Missing, le.Message
	} else if err != nil {
		info.Message = err.Error()
	}
	d.mu.Lock()
	d.offline = info
	d.mu.Unlock()
	return err
}

func (d *desktop) offlineInfo() core.OfflineInfo {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.offline
}

// refresh reaches the target: the offline page when it cannot, else the
// server's version and its web mode in the menu.
func (d *desktop) refresh() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := d.check(ctx); err != nil {
		d.win.SetURL("/desktop/offline")
		return
	}
	b := d.current()
	version := b.Link.Version()
	var health struct {
		Version string `json:"version"`
	}
	if code, err := b.GetJSON(ctx, "/api/mux/health", &health); err == nil && code == 200 && health.Version != "" {
		version = health.Version
	}
	d.mu.Lock()
	d.version = version
	d.mu.Unlock()
	title := "Termote"
	if len(d.targets) > 1 {
		title += " — " + b.Target.Label
	}
	if version != "" {
		title += " (server " + version + ")"
		d.versionItem.SetLabel("Server version " + version)
		d.updateMenu()
	}
	d.win.SetTitle(title)
	d.refreshWeb(ctx)
}

// refreshWeb shows the target's web mode on the menu item.
func (d *desktop) refreshWeb(ctx context.Context) {
	b := d.current()
	if b == nil {
		return
	}
	s, err := core.NewWebToggle(b.Target).Status(ctx)
	d.webItem.SetEnabled(err == nil && s.Running)
	d.webItem.SetChecked(err == nil && s.Web)
	d.updateMenu()
}

// updateMenu shows the menu's changes. Menu.Update rebuilds the native menu
// on the goroutine that calls it (on Linux, GMenu changes that GTK applies to
// the menu bar at once), and refresh calls this from a goroutine of its own:
// GTK touched from another thread than the main loop's corrupts its state
// and crashes the app, so the update runs on the main thread.
func (d *desktop) updateMenu() {
	onMainThread(func() {
		if m := d.app.Menu.GetApplicationMenu(); m != nil {
			m.Update()
		}
	})
}

// onMainThread runs fn on the main thread and waits for it (at once when
// called there); a test replaces it.
var onMainThread = application.InvokeSync

// toggleWeb turns the target's web port on or off, after the user agreed to
// what changes.
func (d *desktop) toggleWeb() {
	b := d.current()
	if b == nil || !d.togglingWeb.CompareAndSwap(false, true) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	release := func() {
		cancel()
		d.togglingWeb.Store(false)
	}
	toggle := core.NewWebToggle(b.Target)
	s, err := toggle.Status(ctx)
	if err != nil || !s.Running {
		release()
		d.refreshWeb(context.Background())
		d.app.Dialog.Error().SetTitle("Web access").SetMessage("The termote server is not running.").Show()
		return
	}
	on := !s.Web
	dlg := d.app.Dialog.Question().SetTitle("Web access").SetMessage(core.WebConfirmText(s, on))
	yes := dlg.AddButton(map[bool]string{true: "Turn on", false: "Turn off"}[on])
	no := dlg.AddButton("Cancel")
	dlg.SetDefaultButton(no).SetCancelButton(no)
	no.OnClick(func() {
		release()
		d.refreshWeb(context.Background())
	})
	yes.OnClick(func() {
		go func() {
			defer release()
			err := toggle.Set(ctx, on)
			d.refreshWeb(context.Background())
			if err != nil {
				d.app.Dialog.Error().SetTitle("Web access").SetMessage(err.Error()).Show()
			}
		}()
	})
	dlg.Show()
}

func (d *desktop) menu() *application.Menu {
	m := d.app.NewMenu()
	if runtime.GOOS == "darwin" {
		m.AddRole(application.AppMenu)
	}
	t := m.AddSubmenu("Termote")
	if len(d.targets) > 1 {
		d.targetItems = map[string]*application.MenuItem{}
		sub := t.AddSubmenu("Target")
		for _, tg := range d.targets {
			d.targetItems[tg.ID] = sub.AddRadio(tg.Label, false).OnClick(func(*application.Context) {
				if b := d.current(); b == nil || b.Target.ID != tg.ID {
					d.setTarget(tg, true)
				}
			})
		}
	}
	d.webItem = t.AddCheckbox("Web access", false).OnClick(func(*application.Context) { go d.toggleWeb() })
	d.webItem.SetEnabled(false)
	d.versionItem = t.Add("Server version unknown")
	d.versionItem.SetEnabled(false)
	t.AddSeparator()
	t.Add("Reload").SetAccelerator("CmdOrCtrl+R").OnClick(func(*application.Context) {
		d.win.SetURL("/")
		go d.refresh()
	})
	if runtime.GOOS != "darwin" {
		t.AddSeparator()
		t.Add("Quit").SetAccelerator("CmdOrCtrl+Q").OnClick(func(*application.Context) { d.app.Quit() })
	}
	if runtime.GOOS == "darwin" {
		m.AddRole(application.EditMenu)
		m.AddRole(application.WindowMenu)
	}
	return m
}

// askSavePath asks where to save name with the system's save dialog: "" when
// cancelled.
func (d *desktop) askSavePath(name string) (string, error) {
	return d.app.Dialog.SaveFile().
		SetFilename(name).
		CanCreateDirectories(true).
		AttachToWindow(d.win).
		PromptForSingleSelection()
}

// startNotifications starts the notification service by hand: registered
// as a service, it would be bound for the page to call. Its startup runs on
// the main thread, as a registered service's would: on Windows the toast
// activator is registered in the COM apartment Wails sets up there, whose
// message loop delivers a click on a toast.
func (d *desktop) startNotifications() {
	defer close(d.notifyStarted)
	err := application.InvokeSyncWithError(func() error {
		return d.notifier.ServiceStartup(context.Background(), application.ServiceOptions{})
	})
	if err != nil {
		log.Printf("notifications: %v", err)
		d.warnNotify(err)
		return
	}
	d.notifier.OnNotificationResponse(func(r notifications.NotificationResult) {
		if r.Error != nil {
			return
		}
		link, _ := r.Response.UserInfo["link"].(string)
		d.open(link)
	})
	if runtime.GOOS == "darwin" {
		if ok, err := d.notifier.RequestNotificationAuthorization(); err != nil || !ok {
			log.Printf("notifications: not allowed (%v)", err)
		}
	}
}

// notify shows n natively: on Windows on the toast thread (see osThread),
// elsewhere on the main thread.
func (d *desktop) notify(n core.Notification) error {
	<-d.notifyStarted
	send := func() error {
		return d.notifier.SendNotification(notifications.NotificationOptions{
			ID:    n.ID,
			Title: n.Title,
			Body:  n.Body,
			Data:  map[string]any{"link": n.Link},
		})
	}
	var err error
	if d.toasts != nil {
		err = d.toasts.run(send)
	} else {
		err = application.InvokeSyncWithError(send)
	}
	if err != nil {
		d.warnNotify(err)
	}
	return err
}

// warnNotify tells once that notifications cannot be shown, naming the
// cause on Linux, where it is a missing notification daemon.
func (d *desktop) warnNotify(err error) {
	if !d.warnedNotify.CompareAndSwap(false, true) {
		return
	}
	msg := "Termote cannot show notifications: " + err.Error()
	if runtime.GOOS == "linux" {
		msg = "Termote cannot show notifications: no notification service answers on this desktop's session bus " +
			"(org.freedesktop.Notifications). Start one (your desktop's, or dunst or mako), then restart the app."
	}
	d.app.Dialog.Warning().SetTitle("Notifications").SetMessage(msg).Show()
}

// quiet reports the window on screen and focused: the page shows its own
// banner then.
func (d *desktop) quiet() bool {
	return d.focused.Load() && application.InvokeSyncWithResult(func() bool {
		return d.win.IsVisible() && !d.win.IsMinimised()
	})
}

// open brings the window forward on link, a notification's.
func (d *desktop) open(link string) {
	if !core.ValidLink(link) {
		link = "/"
	}
	application.InvokeAsync(func() {
		d.win.Show()
		d.win.UnMinimise()
		d.win.Focus()
		d.win.ExecJS("location.assign(" + jsString(link) + ")")
	})
}

// windowPermissions is what the webview answers a page asking for a device
// feature: never the camera, the microphone or the location, which the app
// never uses (Wails would otherwise grant every kind without asking on
// Windows, and the camera and microphone on Linux, to whatever document the
// window holds); the clipboard and notifications as before. Any other kind
// asks the user (WebView2's prompt).
func windowPermissions() map[application.PermissionType]application.Permission {
	return map[application.PermissionType]application.Permission{
		application.PermissionMicrophone:    application.PermissionDeny,
		application.PermissionCamera:        application.PermissionDeny,
		application.PermissionGeolocation:   application.PermissionDeny,
		application.PermissionClipboardRead: application.PermissionAllow,
		application.PermissionNotifications: application.PermissionAllow,
	}
}

// jsString is s as a JavaScript string literal.
func jsString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
