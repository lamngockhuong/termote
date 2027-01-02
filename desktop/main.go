// Command termote-desktop is the Termote desktop app: the PWA in a Wails
// webview, reaching the Termote server of this computer (or, on Windows, of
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
	"fmt"
	"io/fs"
	"log"
	"log/slog"
	"net/http"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"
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

// binEnv names a Termote binary to run instead of the one installed (a
// checkout's build, for development).
const binEnv = "TERMOTE_DESKTOP_TERMOTE"

// versionStamp is set only by a release build (scripts/package-desktop.sh,
// -X main.versionStamp=termote-desktop-version=<v>): the script finds the
// whole string in the binary, which -trimpath keeps out of go version -m.
var versionStamp = ""

// appVersion is the app's own version, from versionStamp. A build from
// source stays "dev", which never updates itself.
var appVersion = versionOf(versionStamp)

// versionOf is the version a stamp names; "dev" for none.
func versionOf(stamp string) string {
	if v, ok := strings.CutPrefix(stamp, "termote-desktop-version="); ok && v != "" {
		return v
	}
	return core.DevVersion
}

func main() {
	// --dump only asks the running copy for a goroutine dump: before
	// anything else reads the arguments, and never beside a link.
	if core.DumpArg(os.Args[1:]) {
		os.Exit(runDump())
	}
	files, err := fs.Sub(assets, "frontend/pwa")
	if err == nil {
		_, err = fs.Stat(files, "index.html")
	}
	if err != nil {
		log.Fatal("the PWA's desktop build is missing: build the app with `make build-desktop`")
	}
	dir, err := core.ConfigDir()
	if err != nil {
		log.Fatalf("no config dir: %s", core.ErrKind(err))
	}
	// Debug mode as this run and the setting turn it on, for the log's
	// first line; reading DebugEnv removes it from the environment.
	debugLaunch := core.DebugLaunch(os.Args[1:])
	settings := core.NewSettingsStore(dir)
	appLog, crashLog := startLog(dir, core.DebugSource(debugLaunch, settings.App(), time.Now()))
	// Before any window: this copy's hold on the instance lock, whether it
	// is the one copy that runs (or shows the running one's window), and
	// what an update of the app left. The nonce is read first: reading it
	// removes it from the environment. A termote:// link is the command
	// line's one argument (Windows, Linux), never read with others.
	link, hasLink := startLink(os.Args[1:])
	nonce := core.UpdateNonce()
	// The OS's launch at login opens hidden, and ends quietly when a copy
	// runs; an update's new copy never counts as one.
	atLogin := launchedAtLogin(os.Args[1:], nonce, core.StartupTaskLaunch)
	lock, err := core.OpenInstanceLock(dir)
	if err != nil {
		log.Fatal(core.ErrKind(err))
	}
	linkQuery := ""
	if hasLink {
		linkQuery = link.Query()
	}
	if !claimPrimary(lock, nonce, dir, atLogin, linkQuery) {
		lock.Close()
		return
	}
	// The primary keeps its log open and rotates it, until an update hands
	// over to the new copy.
	appLog.SetRotator(true)
	// Only the primary rotates the crash file too, and points both files
	// at their names again when the user removed them.
	if err := crashLog.Open(true); err != nil {
		log.Printf("log: no crash file: %s", core.ErrKind(err))
	}
	stopLogs := make(chan struct{})
	go recheckLogs(appLog, crashLog, stopLogs)
	installer := core.NewSelfInstaller(dir, appVersion, lock)
	installer.BeforeHandoff = func() { appLog.SetRotator(false) }
	start := installer.AtStart(nonce)
	if start.Exit {
		lock.Close()
		return
	}
	origin := core.AppOrigin()
	// Goroutine dumps, asked by another launch (--dump), the page or the
	// main thread's watchdog; the channel answers a dump line even while
	// the main thread hangs.
	dumper := core.NewDumper(core.LogsDir(dir), appVersion)
	lock.SetDump(func() (string, error) { return dumper.Write(core.DumpCLI) })
	appLogAPI := core.NewAppLogAPI(core.LogsDir(dir))
	appLogAPI.Dump = dumper.Write
	d := &desktop{
		dir:       dir,
		appLog:    appLogAPI,
		dumper:    dumper,
		settings:  settings,
		targets:   core.ListTargets(os.Getenv(binEnv)),
		proxy:     core.NewProxy(core.NewToken(), origin, core.NewPolicies(files, origin)),
		installer: installer,
		confirm:   start.Confirm,
		lock:      lock,
		autostart: core.NewAutostart(appVersion),
		atLogin:   atLogin,
		ownDistro: ownDistro(runtime.GOOS, os.Getenv),
	}
	if hasLink {
		// Opened once the app runs with a target.
		d.links.put(link)
	}
	installer.BeforeSwap = d.serverRuns
	stopDebug := make(chan struct{})
	d.startDebug(debugLaunch, stopDebug)
	d.run(files)
	close(stopDebug)
	d.trace.Close()
	close(stopLogs)
	// The log first: a copy that takes the lock next rotates it.
	appLog.Close()
	lock.Close()
}

// startLog makes the log package write the app's log file
// (<dir>/logs/desktop.log) as well as stderr, and a crash's trace go to
// crash.txt there (not rotated: the primary does that once it is). Without
// the file the app runs on with stderr only. Its first line names the
// version and how debug mode is on (debugMode).
func startLog(dir, debugMode string) (*core.AppLog, *core.CrashLog) {
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	appLog, err := core.OpenAppLog(dir)
	if err != nil {
		log.SetOutput(core.LogOutput(nil, os.Stderr))
		log.Printf("log: no log file, logging to stderr only: %s", core.ErrKind(err))
		return nil, nil
	}
	log.SetOutput(core.LogOutput(appLog, os.Stderr))
	log.Printf("start: Termote desktop %s %s/%s packaged=%t debug=%s", appVersion, runtime.GOOS, runtime.GOARCH, core.Packaged(), debugMode)
	crashLog := core.NewCrashLog(appLog.Dir(), func(f *os.File) error { return debug.SetCrashOutput(f, debug.CrashOptions{}) })
	if err := crashLog.Open(false); err != nil {
		log.Printf("log: no crash file: %s", core.ErrKind(err))
	}
	return appLog, crashLog
}

// logsRecheckEvery is how often the primary checks that its log and crash
// file are still the files their names hold.
const logsRecheckEvery = 30 * time.Second

// recheckLogs points the log and the crash output at their names again
// when the user removed them, until stop closes; a failure is logged once
// until it works again.
func recheckLogs(appLog *core.AppLog, crashLog *core.CrashLog, stop <-chan struct{}) {
	t := time.NewTicker(logsRecheckEvery)
	defer t.Stop()
	failing := false
	for {
		select {
		case <-stop:
			return
		case <-t.C:
		}
		appLog.Recheck()
		err := crashLog.Recheck()
		if err != nil && !failing {
			log.Printf("log: no crash file: %s", core.ErrKind(err))
		}
		failing = err != nil
	}
}

type desktop struct {
	app *application.App
	// appLog serves the app's own log to the page and the menu
	// (app_log_page.go); wailsLevel is the lowest level of Wails' lines it
	// keeps.
	appLog     *core.AppLogAPI
	wailsLevel slog.LevelVar
	// Debug mode (debug.go): how this run turned it on by itself, its
	// trace, whether it was applied once and is on, and the wake of its
	// expiry's timer.
	debugLaunch  string
	trace        *core.DebugTrace
	debugMu      sync.Mutex
	debugApplied bool
	debugOn      bool
	debugWake    chan struct{}
	// mainSeen: the first window created, the main one, was traced.
	mainSeen atomic.Bool

	win   *application.WebviewWindow
	proxy *core.Proxy
	feed  *core.Feed
	// awake holds the computer awake while the target's agents work
	// (awake.go).
	awake *core.AwakeWatcher
	// waiting lists the target's waiting agents in the menu (waiting.go).
	waiting  *core.WaitingWatcher
	notifier *notifications.NotificationService
	icon     *iconBadge
	badge    *core.Badge
	toasts   *osThread
	dir      string
	settings *core.SettingsStore
	targets  []core.Target
	releases *core.ReleaseChecker
	updater  *core.Updater
	watch    *core.VersionWatch
	// gate keeps each target's operations apart (web access, updates,
	// server control); servers starts, stops and reads its server.
	gate    *core.OpGate
	servers *core.ServerControl
	// startOpts reads and changes its start options.
	startOpts *core.StartOptions
	// phone opens it on a phone: addresses, pairing codes, the password.
	phone *core.Phone
	// machines, logs and skills: its machines, logs and skill (tools.go).
	machines *core.Machines
	logs     *core.Logs
	skills   *core.Skills
	// installs installs Termote on a target that has none.
	installs *core.Installs
	// self and installer update the app itself; confirm tells an update
	// that this new copy came up (nil when it was not started by one), and
	// handoff runs once the windows closed for the new copy.
	self      *core.SelfUpdater
	installer *core.SelfInstaller
	confirm   func() bool
	// lock is this copy's hold on the instance lock: the primary's
	// (primary.go), whose channel shows the main window (showAsked).
	lock *core.InstanceLock
	// started: the app runs (ApplicationStarted), its main window exists.
	started atomic.Bool
	// showPending: another launch asked for the main window before the app
	// ran; it shows once it does (a launch at login starts hidden).
	showPending atomic.Bool
	// autostart opens the app at login; atLogin: this launch is that one.
	autostart *core.Autostart
	atLogin   bool
	// links holds the termote:// link waiting to open (deep_link.go);
	// ownDistro is the WSL distro this copy runs in (WSLg), "" for none.
	links     linkBox
	ownDistro string
	handoff   atomic.Pointer[core.Handoff]
	// sessionEnding: the OS ends the session (Windows logoff or shutdown),
	// so a ready update is not installed on this quit, and the main window
	// closes instead of hiding.
	sessionEnding atomic.Bool
	// quitting: the app quits for good (quit, or Wails' own quit asked
	// ShouldQuit), so closing the main window no longer hides it.
	quitting atomic.Bool
	// discard: the user lets the quit lose unsaved changes; askingUnsaved:
	// that question, or one like it, is open (unsaved.go).
	discard       atomic.Bool
	askingUnsaved atomic.Bool
	// dumper writes goroutine dumps (dump.go); watchdog watches the main
	// thread from the app's start until it quits.
	dumper   dumpWriter
	watchdog atomic.Pointer[core.Watchdog]
	// hintSending: the notice that the app still runs is being sent.
	hintSending atomic.Bool
	// pageUpdate: the Updater's run started from the old-termote page,
	// where no PWA loads; its end sends the window back to Termote.
	pageUpdate atomic.Bool

	// connect is the state of the current connection to the target, which
	// the startup page shows.
	connect *core.ConnectState
	// navMu orders what sends the main window to the startup page and on
	// from it, and every effect of a connection's end (connectionEnded,
	// unreached), never taken on the main thread (SetURL waits for it):
	// startArm is the connection whose delay runs (0: none), and startLink
	// the deep link that came while the startup page showed, resolved for
	// the target startLinkTarget, loaded once that target is reached.
	navMu           sync.Mutex
	startArm        uint64
	startLink       string
	startLinkTarget string
	// bg counts the startup page's delays and the refreshes and probes it
	// runs, for tests to wait on.
	bg sync.WaitGroup

	mu      sync.Mutex
	backend *core.Backend
	offline core.OfflineInfo
	version string

	menuBar *application.Menu
	tray    *application.SystemTray
	// menuItems are the Termote menu's, in the menu bar or on the tray icon;
	// status are those of macOS's status icon (status_icon.go), nil without
	// one. menus holds both, for whatever changes an item.
	menuItems
	status *menuItems
	// webOpen and webCopy (under mu) are the web addresses setWebLinks last
	// published for the current backend; webShown, written on the main
	// thread only, is the address the copy item's label names, which is the
	// one it copies. webOrder, on that thread too, counts the addresses shown.
	webOpen  string
	webCopy  string
	webShown string
	webOrder uint64
	// webReading (under mu): a read of the addresses the server said changed
	// runs, and webAgain that another one follows it (web_address.go).
	webReading bool
	webAgain   bool
	// webReadMu orders what the reads of the web mode show: webReads (under
	// mu) numbers them as they start, webReadShown (under webReadMu) is the
	// latest shown and webReadErr why that one failed. Never taken on the
	// main thread, which it waits for.
	webReadMu    sync.Mutex
	webReads     uint64
	webReadShown uint64
	webReadErr   error
	// The View menu and its items (zoom.go); nil with a tray.
	viewItem *application.MenuItem
	// macItems are the items of macOS's App, Edit and Window menus
	// (mac_menus.go).
	macItems       []macItem
	zoomResetItem  *application.MenuItem
	zoomInItem     *application.MenuItem
	zoomOutItem    *application.MenuItem
	fullscreenItem *application.MenuItem
	// shortcuts are the global shortcuts (shortcuts.go).
	shortcuts *core.GlobalShortcuts

	// wins are the app's windows (windows.go); trayMode: the menu is on a
	// tray icon.
	wins      *windowSet
	trayMode  bool
	windowSeq atomic.Uint64
	// renderers reloads a window whose page's process ended
	// (webview_gone.go).
	renderers *rendererWatch

	warnedNotify  atomic.Bool
	notifyStarted chan struct{}
	// answers answers a click on a blocked notification's button; buttons
	// show once categoriesOK (macOS, Windows) or with dbusNotes (Linux,
	// the app's own client of the notification daemon).
	answers      *core.Answers
	dbusNotes    atomic.Pointer[core.DBusNotifier]
	categoriesOK atomic.Bool
	notifyOK     atomic.Bool
}

// menuItems are the items of one Termote menu that change while the app runs;
// nil for one that menu does not have.
type menuItems struct {
	webItem     *application.MenuItem
	versionItem *application.MenuItem
	// openWebItem and copyWebItem open the current target's web address in
	// the browser and copy the one other devices reach; enabled while its
	// web port is on.
	openWebItem *application.MenuItem
	copyWebItem *application.MenuItem
	targetItems map[string]*application.MenuItem
	// targetMenu, reloadItem, logsItem and quitItem take the page's language again
	// with the items above (relabelMenu).
	targetMenu *application.MenuItem
	reloadItem *application.MenuItem
	logsItem   *application.MenuItem
	quitItem   *application.MenuItem
	// showItem opens the main window again (an icon's menu only).
	showItem *application.MenuItem
	// awakeStatus (shown while holding), awakeItem and awakeBatteryItem:
	// keeping the computer awake (awake.go).
	awakeStatus      *application.MenuItem
	awakeItem        *application.MenuItem
	awakeBatteryItem *application.MenuItem
	// waitingItems: the waiting agents' items (waiting.go).
	waitingItems *waitingMenu
}

// menus are the items of every Termote menu the app shows: a change to an
// item goes to each, so the menus never differ.
func (d *desktop) menus() []*menuItems {
	if d.status == nil {
		return []*menuItems{&d.menuItems}
	}
	return []*menuItems{&d.menuItems, d.status}
}

// eachMenu runs change on the items of every Termote menu, on the main thread,
// and waits for it: never before the app runs (onMainThreadAsync then). An item
// is changed nowhere else once its menu is built. Menu.Update, on that thread,
// frees every native item of the menu and makes new ones (macOS's menu bar is
// never rebuilt, showMenuBar), and Wails' setters
// read the native item on the caller's thread before they move to the main one:
// called from another, they reach an item freed meanwhile and the app crashes.
func (d *desktop) eachMenu(change func(*menuItems)) {
	onMainThread(func() {
		for _, it := range d.menus() {
			change(it)
		}
	})
}

func (d *desktop) run(files fs.FS) {
	d.wins = newWindowSet()
	d.wins.lang = d.lang
	d.connect = core.NewConnectState()
	d.renderers = newRendererWatch()
	liveRenderers.Store(d.renderers)
	d.proxy.Save = d.askSavePath
	d.proxy.OpenWindow, d.proxy.OpenInMain, d.proxy.SetTitle = d.openWindow, d.openInMain, d.setTitle
	d.proxy.SetUnsaved = d.setUnsaved
	d.proxy.Settings = d.settings
	d.proxy.AppLog = d.appLog
	d.trayMode = useTray(runtime.GOOS, trayHost(runtime.GOOS, d.atLogin, statusNotifierHost, waitStatusNotifierHost))
	d.proxy.AppSettings = &core.AppSettingsAPI{Store: d.settings, Tray: d.trayMode,
		OnZoom: func(level float64) { go d.applyZoom(level) },
		OnAutoDownload: func(on bool) {
			if !on {
				d.self.StopAuto()
			}
		},
		OnDebug: func(bool) { d.applyDebug() }, DebugRun: d.debugLaunch,
		Autostart: d.autostart, OpenStartup: startupSettingsOpener(runtime.GOOS),
		Links: core.NewLinkHandler(appVersion)}
	d.proxy.AutoPair = core.NewAutoPairer(core.RunCommand)
	d.proxy.OnSignedIn = func() {
		d.feed.Wake()
		d.refreshAsync()
	}
	d.proxy.Offline = d.offlineInfo
	d.proxy.Connect = d.connectInfo
	// The language the page chose last time speaks until the page says.
	d.proxy.Prefs.Restore(core.SavedLocale(d.dir))
	d.proxy.Prefs.OnLocale = func() {
		d.saveLocale()
		go d.relabelMenu()
		// The buttons' words too.
		go d.registerCategories()
	}
	d.gate = core.NewOpGate()
	d.servers = core.NewServerControl()
	d.servers.Failed = d.recheck
	d.proxy.ServerInfo, d.proxy.ServerAction = d.serverInfo, d.serverAction
	d.proxy.BackendOffer, d.proxy.SwitchBackend = d.backendOffer, d.switchBackend
	d.proxy.StartServer, d.proxy.ServerOp = d.startServerFromPage, d.serverOp
	d.startOpts = core.NewStartOptions()
	d.proxy.StartOptions = &core.StartOptionsAPI{Read: d.readStartOptions, Preview: d.previewStartOptions, Apply: d.applyStartOptions}
	d.phone = core.NewPhone()
	d.proxy.Phone = &core.PhoneAPI{Addresses: d.phoneAddresses, Pair: d.phonePair}
	d.machines, d.logs, d.skills = core.NewMachines(), core.NewLogs(), core.NewSkills()
	d.proxy.Tools = d.toolsAPI()
	d.installs = core.NewInstalls()
	d.proxy.StartInstall, d.proxy.InstallStatus = d.startInstallFromPage, d.installStatus
	d.proxy.Retry = d.retry
	d.releases = core.NewReleaseChecker(core.RunCommand)
	d.updater = core.NewUpdater(core.SpawnCommand, core.RunCommand)
	d.updater.Confirm = d.confirmBrew
	d.updater.Done = d.updateDone
	d.updater.Gate = d.gate
	d.proxy.Releases, d.proxy.Updates, d.proxy.StartUpdate = d.releases, d.updater, d.startUpdate
	d.self = core.NewSelfUpdater(appVersion)
	d.speakPageLanguage()
	d.self.Stage = d.stageSelf
	d.self.AllowRestart = d.allowRestart
	d.self.OnRestart = d.restartForUpdate
	d.self.Skipped = func() string { return d.settings.App().SkippedUpdate }
	d.self.OnSkip = func(v string) {
		if err := d.settings.SetSkippedUpdate(v); err != nil {
			log.Printf("update: cannot keep the skipped version: %v", core.ErrKind(err))
		}
	}
	d.proxy.OnChecked = d.autoStage
	d.proxy.Self, d.proxy.AppInfo = d.self, d.appInfo
	d.proxy.StartAppUpdate, d.proxy.RecheckUpdate = d.startAppUpdate, d.recheckUpdate
	d.watch = core.NewVersionWatch(d.serverVersion)
	d.notifier = notifications.New()
	if runtime.GOOS == "windows" {
		d.toasts = newOSThread()
	}
	d.notifyStarted = make(chan struct{})
	d.icon = newIconBadge()
	d.badge = core.NewBadge(d.icon.show)
	d.proxy.Badge = d.badge
	d.proxy.RemoteImages = core.NewRemoteImages()
	d.proxy.OpenFile = core.NewFileOpener()
	d.feed = core.NewFeed(d.proxy, d.notify, d.quiet)
	d.answers = core.NewAnswers(d.proxy)
	d.answers.Notify, d.answers.Remove = d.notify, d.removeNotification
	d.answers.Locked, d.answers.Buttons = core.ScreenLocked, d.buttonsShown
	// The replies of done notifications that were not sent wait here for
	// the page.
	held := core.NewHeldReplies()
	d.answers.Held, d.proxy.Held, d.answers.Open = held, held, d.open
	d.feed.Answers = d.answers
	d.startAwake()
	d.startWaiting()
	d.startWebAddresses()
	d.renderers.onEnded = d.pageEnded
	d.feed.OnConnect = d.feedConnected

	d.app = application.New(application.Options{
		Name:        "Termote",
		Description: "Termote: your terminals and coding agents, without a web port",
		Icon:        appIcon,
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(files),
			Middleware: driven(d, d.proxy.Middleware),
		},
		// Off: a hidden main window must not make macOS quit the app when
		// the last window on screen closes. windowClosing quits instead when
		// the main window closes for good.
		Mac:     application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: false},
		Linux:   application.LinuxOptions{ProgramName: "termote-desktop"},
		Windows: d.windowsOptions(),
		// Wails' own lines go to the app's log, filtered: Warn and Error,
		// at Debug and Info only the fork's tray lines, never a payload
		// (core.NewWailsLogger). Its errors go there through ErrorHandler.
		Logger: core.NewWailsLogger(&d.wailsLevel, func(line string) { log.Print(line) }),
		ErrorHandler: func(err error) {
			log.Printf("wails: %s", core.ErrKind(err))
			d.shortcutError(err)
		},
		// After the windows and the tray icon are gone: the app's own update
		// starts its new copy there and waits for it (on macOS the process
		// ends right after, Run never returns).
		PostShutdown: d.afterShutdown,
		// Every quit asks this first, Wails' own too (macOS's Quit, Cmd+Q
		// and the Dock's menu): the main window, closed on the way out,
		// closes then instead of hiding.
		ShouldQuit: d.shouldQuit,
	})
	d.app.HandleStream(core.StreamName, func(c *application.StreamConn) { d.proxy.ServeStream(c) })
	d.watchLinks()
	d.newShortcuts()

	saved := d.settings.Load()
	pick := saved.Target == "" && len(d.targets) > 1
	d.menuBar = d.menu(d.trayMode)
	if d.trayMode {
		d.tray = d.app.SystemTray.New().SetIcon(appIcon).SetMenu(d.menuBar).OnClick(d.trayClicked)
		d.tray.SetTooltip("Termote")
	} else {
		d.app.Menu.Set(d.menuBar)
		if useStatusIcon(runtime.GOOS) {
			d.addStatusIcon()
		}
	}
	// Every window gets its token and closing hook before it runs, so a
	// page that loads at once still finds them.
	d.app.Window.OnCreate(d.onWindowCreated)
	opts := d.windowOptions("/", false)
	hidden, minimised := startWindow(d.atLogin, pick, core.CloseAvailable(runtime.GOOS, d.trayMode))
	opts.Hidden = pick || hidden
	if minimised {
		opts.StartState = application.WindowStateMinimised
	}
	d.win = d.app.Window.NewWithOptions(opts)
	d.wins.setMain(d.win)
	if hidden {
		// In the background from the start, as if closed: no notice.
		d.wins.hideMain()
	}
	if runtime.GOOS == "windows" {
		d.watchPower()
	}
	if runtime.GOOS == "darwin" {
		// A hiding asked in full screen ends once full screen did (hideMain).
		d.win.OnWindowEvent(events.Mac.WindowDidExitFullScreen, func(*application.WindowEvent) {
			if d.wins.takeHideWait() {
				d.win.Hide()
			}
		})
		// A click on the Dock icon shows the hidden window again.
		d.app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) { d.showWindow() })
	}

	if !pick {
		d.setTarget(core.PickTarget(d.targets, saved.Target), false)
	}
	d.app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		// The main window exists: a new copy an update started says so,
		// and ends when the old copy gave up on it meanwhile. A final start
		// brings the Windows installer's entry to this version.
		if !core.ConfirmStart(d.confirm, appVersion) {
			log.Printf("update: the old version took over again")
			go d.quit()
			return
		}
		d.started.Store(true)
		// Before the picker's branch: a hang there is caught too.
		d.startWatchdog()
		go d.startNotifications()
		go d.icon.start()
		if d.status != nil {
			go d.startStatusTooltip()
		}
		go d.feed.Run(context.Background())
		go d.awake.Run(context.Background())
		go d.waiting.Run(context.Background())
		go d.startShortcuts()
		// Off the main thread: it reads the OS's registration.
		go d.repairAutostart()
		if pick {
			d.pickTarget(true)
			return
		}
		// Another launch asked for the window before this one ran.
		if d.showPending.Swap(false) {
			go mainStep(d, stepShow)
		}
		// The startup page's delay runs before the link is delivered: a
		// link sent to the page then cancels it.
		d.refreshShowing()
		// A link given before the app ran opens once its page loads.
		go d.deliverLink(false)
	})
	// Another launch asks this copy to show its window, or to open a link
	// (primary.go).
	if err := d.lock.ServeOpen(d.showAsked, d.receiveLink); err != nil {
		log.Printf("instance: no channel for other launches: %v", core.ErrKind(err))
	}
	if err := d.app.Run(); err != nil {
		log.Fatal(core.ErrKind(err))
	}
	if b := d.current(); b != nil {
		b.Close()
	}
}

// windowsOptions: Windows tells the end of the session, so a ready update is
// then not installed as the app quits (Wails gives no such news on macOS or
// Linux, where the install on quit is only renames). A packaged copy keeps
// its WebView2 data in its own folder.
func (d *desktop) windowsOptions() application.WindowsOptions {
	return application.WindowsOptions{
		WndProcInterceptor:    d.watchSessionEnd,
		WebviewUserDataPath:   core.WebviewDataDir(d.dir),
		AdditionalBrowserArgs: core.WebView2BrowserArgs(),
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
	if err := d.settings.SetTarget(t.ID); err != nil {
		log.Printf("cannot save the target: %v", core.ErrKind(err))
	}
	// The command is computed at each start of the link: an update may
	// move the install's current version (on Windows, its own exe).
	link := core.NewLinkFunc(func() []string { return t.Command("desktop-link") }, nil)
	// Inside WSL a shell runs termote: its 127 tells none is installed.
	link.Shell = t.Distro != ""
	b := core.NewBackend(t, link, core.OpenCookieStore(core.CookiePath(d.dir, t)))
	if len(d.targets) > 1 {
		d.wins.setLabel(t.Label)
	}
	if reload {
		// The user agreed (chooseTarget, deliverLink): the old target's page
		// does not stay for its changes.
		d.letGo(d.mainID())
	}
	old := d.useBackend(b, reload)
	if old != nil {
		old.Close()
	}
	// No notification of the old target's answers any more.
	d.answers.Reset()
	// The last read was the old target's, and so was the page's word on
	// its hidden workspaces.
	if d.awake != nil {
		d.awake.Reset()
	}
	d.forgetWaiting()
	if d.targetItems != nil {
		// Not waited for, as in setWebLinks: at start this runs before the
		// app's main loop. The current target is read there, so the last of
		// two changes is the one checked.
		onMainThreadAsync(func() {
			d.checkTarget()
			d.rebuildMenu()
		})
	}
	d.feed.Wake()
	if reload {
		// Nothing the offline page knew or offered was the new target's.
		d.mu.Lock()
		d.offline = core.OfflineInfo{Target: t.Label, GOOS: core.TargetGOOS(t)}
		d.mu.Unlock()
		d.proxy.ForgetPageKeys()
		d.wins.setOffline(false)
		d.sendMain("/", false)
		d.applyTitle(d.mainID())
		d.wins.endSwitch()
		d.refreshShowing()
	}
}

// checkTarget checks the current target in every Termote menu; on the main
// thread.
func (d *desktop) checkTarget() {
	b := d.current()
	if b == nil {
		return
	}
	for _, it := range d.menus() {
		for id, item := range it.targetItems {
			item.SetChecked(id == b.Target.ID)
		}
	}
}

// useBackend makes b the backend the app and its proxy reach: the old one.
// With reload, the windows Go opened (they show the old target) close first,
// so none sends the new one anything.
func (d *desktop) useBackend(b *core.Backend, reload bool) *core.Backend {
	if reload {
		// Until setTarget has sent the main window to b, no window opens
		// (endSwitch).
		d.closeAll(d.wins.beginSwitch())
		if !d.wins.waitClosed(closeWait) {
			log.Printf("windows: some had not closed before the target changed")
		}
	}
	// The version watch is the target's: reset with it, under d.mu, where a
	// connection's end sets it only while its backend is still the target.
	d.mu.Lock()
	old := d.backend
	d.backend, d.version = b, ""
	d.watch.Set("")
	d.mu.Unlock()
	// The previous target's addresses are never offered for this one.
	d.setWebLinks(b, "", "")
	d.proxy.SetBackend(b)
	// An update of the app waits on one target's server only.
	d.self.TargetChanged(b.Target.ID)
	return old
}

// pickTarget asks which Termote to use: on the first run with WSL distros,
// and from the menu.
func (d *desktop) pickTarget(first bool) {
	dlg := d.app.Dialog.Question().
		SetTitle(d.tr("pick.title")).
		SetMessage(d.tr("pick.message"))
	for _, t := range d.targets {
		dlg.AddButton(core.TargetName(d.lang(), t.Label)).OnClick(func() {
			// Off the main thread: changing the target waits for the
			// windows Go opened to close.
			go func() {
				if b := d.current(); b == nil || b.Target.ID != t.ID {
					d.setTarget(t, true)
				}
				if w := d.mainWebview(); first && w != nil {
					w.Show()
				}
				// A link that waited for the choice loads with the start.
				d.deliverLink(true)
			}()
		})
	}
	dlg.Show()
}

// linkCheck starts b's link when it is not running and reports the
// version it greeted with, or why the server cannot be reached; probeWSL tells when a WSL
// distro answers. Tests replace them.
var (
	linkCheck = func(ctx context.Context, b *core.Backend) (string, error) {
		if err := b.Check(ctx); err != nil {
			return "", err
		}
		return b.Link.Version(), nil
	}
	probeWSL = core.ProbeWSL
)

// beginConnect starts a new connection to the current target: the backend
// and the connection's number, taken together where the refresh is asked,
// before anything navigates.
// Both under d.mu, where the target changes: a connection never takes a
// newer number than one begun for the target that replaced its own.
func (d *desktop) beginConnect() (*core.Backend, uint64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	b := d.backend
	if b == nil {
		return nil, d.connect.Begin("", false)
	}
	return b, d.connect.Begin(b.Target.ID, b.Target.Distro != "")
}

// refreshAsync refreshes the current target in the background.
func (d *desktop) refreshAsync() {
	b, seq := d.beginConnect()
	d.bg.Add(1)
	go func() {
		defer d.bg.Done()
		d.refresh(b, seq)
	}()
}

// startingDelay is how long a connection may take before the main window
// shows the startup page; a test shortens it.
var startingDelay = 400 * time.Millisecond

// refreshShowing refreshes the current target in the background, the main
// window sent to the startup page when it takes more than startingDelay:
// at the app's start and when the target changed.
func (d *desktop) refreshShowing() {
	b, seq := d.beginConnect()
	d.navMu.Lock()
	d.startArm = seq
	d.navMu.Unlock()
	d.bg.Add(2)
	time.AfterFunc(startingDelay, func() {
		defer d.bg.Done()
		d.showStarting(seq)
	})
	go func() {
		defer d.bg.Done()
		d.refresh(b, seq)
	}()
}

// showStarting sends the main window to the startup page when connection
// seq is still the current one and not over, its delay was not cancelled
// (a deep link sent to the window, another navigation), and the window is
// not on the offline page.
func (d *desktop) showStarting(seq uint64) {
	d.navMu.Lock()
	defer d.navMu.Unlock()
	if d.startArm != seq {
		return
	}
	d.startArm = 0
	// The link greeted already: only the health's read is left, quicker
	// than a page load.
	if c := d.connect.Snapshot(); !d.connect.Current(seq) || c.Over() || !c.LinkAt.IsZero() || d.wins.isOffline() {
		return
	}
	d.wins.setStarting(true)
	setMainURL(d, startingPath)
	d.applyTitle(d.mainID())
}

// startingPath is the startup page (core's connect page).
const startingPath = "/desktop/starting"

// takeHeldLocked is the deep link held by the startup page when it was
// resolved for target targetID, now taken; "" otherwise, a link held for
// another target left as it is. The caller holds navMu.
func (d *desktop) takeHeldLocked(targetID string) string {
	if d.startLink == "" || d.startLinkTarget != targetID {
		return ""
	}
	l := d.startLink
	d.startLink, d.startLinkTarget = "", ""
	return l
}

// dropStartingLocked ends the startup page's state: its delay, its flag and
// the deep link held, as the main window goes to another page. The caller
// holds navMu.
func (d *desktop) dropStartingLocked() {
	d.startArm = 0
	d.wins.setStarting(false)
	d.startLink, d.startLinkTarget = "", ""
}

// replaceMain runs nav, which sends the main window to a page of its own (a
// notification's pane, the crashed page), once the startup page's state is
// dropped: the target, once reached, does not send the window on to "/"
// over it. On a goroutine: the caller may run on the main thread, where
// navMu is never taken.
func (d *desktop) replaceMain(nav func()) {
	d.bg.Add(1)
	go func() {
		defer d.bg.Done()
		d.navMu.Lock()
		defer d.navMu.Unlock()
		d.dropStartingLocked()
		nav()
	}()
}

// sendMain sends the main window to to, the startup page's delay cancelled
// and its state cleared. held: a deep link that waited for the startup
// page to end, resolved for the current target, is loaded instead of "/";
// otherwise it is dropped (another target).
func (d *desktop) sendMain(to string, held bool) {
	d.navMu.Lock()
	defer d.navMu.Unlock()
	if b := d.current(); held && to == "/" && b != nil {
		if l := d.takeHeldLocked(b.Target.ID); l != "" {
			to = l
		}
	}
	d.dropStartingLocked()
	setMainURL(d, to)
}

// sendLink sends the main window to link (an AppLink resolved for target
// targetID) with nav, under navMu, in the same hold that checked targetID
// is still the target: a target change, which sends the window to the new
// target's start under navMu too, comes either before (the link is dropped)
// or after (its start replaces the link). While the startup page shows, the
// link is held for its end instead. It reports whether nav did not run:
// held or dropped. Otherwise the startup page's delay is cancelled. Never on
// the main thread (deliverLink runs on a goroutine of its own).
func (d *desktop) sendLink(link, targetID string, nav func()) bool {
	d.navMu.Lock()
	defer d.navMu.Unlock()
	if b := d.current(); b == nil || b.Target.ID != targetID {
		log.Printf("deep link: resolved for a target that is no longer the one open: dropped")
		return true
	}
	d.startArm = 0
	if d.wins.isStarting() {
		d.startLink, d.startLinkTarget = link, targetID
		return true
	}
	if nav != nil {
		nav()
	}
	return false
}

// refreshNow refreshes the current target and reports whether it was
// reached.
func (d *desktop) refreshNow() bool {
	b, seq := d.beginConnect()
	return d.refresh(b, seq)
}

// check starts b's link for connection seq and reports why it cannot; the
// offline page tells it, while seq is still the current connection to b, so
// an older check never overwrites a newer one's word. For a WSL target, a
// probe of the distro runs beside it, so the startup page sees WSL up
// before the server.
func (d *desktop) check(ctx context.Context, b *core.Backend, seq uint64) error {
	if b == nil {
		err := errors.New("no target")
		d.connect.Finish(seq, err)
		return err
	}
	// Only for a connection the startup page may show, and only when the
	// link has to start: a running one answers at once.
	if b.Target.Distro != "" && seq != 0 && !b.Link.Running() {
		pctx, stop := context.WithCancel(ctx)
		defer stop()
		probe := probeWSL
		d.bg.Add(1)
		go func() {
			defer d.bg.Done()
			if probe(pctx, b.Target.Distro) == nil {
				d.connect.WSLUp(seq)
			}
		}()
	}
	version, err := linkCheck(ctx, b)
	info := core.OfflineInfo{Target: b.Target.Label, GOOS: core.TargetGOOS(b.Target), Reached: err == nil,
		Distro: b.Target.Distro, Default: core.DefaultBackend(b.Target)}
	var le *core.LinkError
	if errors.As(err, &le) {
		info.Missing, info.Old, info.Version, info.Message = le.Missing, le.Old, le.Version, le.Message
		// Each is an answer from inside the distro.
		info.WSLUp = le.Missing || le.Old || le.NotRunning
	} else if err != nil {
		info.Message = err.Error()
	}
	if err == nil {
		d.connect.Linked(seq, version)
	} else {
		if le != nil && le.NotRunning && d.servers != nil {
			// While the startup page still shows: the offline page tells them.
			info.Backends = d.servers.Backends(ctx, b.Target)
		}
		if c := d.connect.Snapshot(); c.Seq == seq && !c.WSLAt.IsZero() {
			info.WSLUp = true
		}
		d.connect.Finish(seq, err)
	}
	// Under d.mu, where beginConnect begins a newer connection.
	d.mu.Lock()
	if d.backend == b && d.connect.Current(seq) {
		d.offline = info
	}
	d.mu.Unlock()
	return err
}

// connectInfo is the current connection's state and the target, for the
// startup page.
func (d *desktop) connectInfo() (core.ConnectInfo, core.Target) {
	var t core.Target
	if b := d.current(); b != nil {
		t = b.Target
	}
	return d.connect.Snapshot(), t
}

func (d *desktop) offlineInfo() core.OfflineInfo {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.offline
}

// refresh reaches b, the target when seq began: the offline page when it
// cannot, else the server's version and its web mode in the menu. It
// reports whether b was reached. Once seq is no longer the current
// connection to the target, its result changes nothing.
func (d *desktop) refresh(b *core.Backend, seq uint64) bool {
	return d.refreshLeaving(b, seq, leaveStartingPage)
}

// leaveMode is where a connection that reached its target sends the main
// window.
type leaveMode int

const (
	// leaveStartingPage: on from the startup page Go sent it to, to the
	// deep link held or "/".
	leaveStartingPage leaveMode = iota
	// leaveOfflinePage: on from the offline page as well (the event feed
	// reached the target again).
	leaveOfflinePage
	// retryPage: nowhere, the retry's own answer loads the page; the deep
	// link held is returned for it.
	retryPage
)

// refreshLeaving is refresh, the main window sent on as mode says.
func (d *desktop) refreshLeaving(b *core.Backend, seq uint64, mode leaveMode) bool {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := d.check(ctx, b, seq); err != nil {
		d.unreached(b, seq)
		return false
	}
	if _, ok := d.connectionEnded(ctx, b, seq, mode); !ok {
		return false
	}
	readWebMode(d, ctx, b, seq)
	return true
}

// currentConnection reports, under navMu, whether seq is still the current
// connection to b: only then may its end touch the window, the offline
// state or the menu.
func (d *desktop) currentConnection(b *core.Backend, seq uint64) bool {
	return d.current() == b && d.connect.Current(seq)
}

// unreached is the end of connection seq that did not reach b: the offline
// page, with nothing of b's left in the windows or the menu, but for a
// window with unsaved changes, which keeps its page (leaveUnreached).
func (d *desktop) unreached(b *core.Backend, seq uint64) {
	d.navMu.Lock()
	defer d.navMu.Unlock()
	// A newer connection, or another target, has the last word.
	if !d.currentConnection(b, seq) {
		return
	}
	// The windows Go opened show what cannot be reached now.
	offline, others := d.wins.leaveUnreached()
	d.closeAll(others)
	if offline {
		// No page counts there: the count shown would be stale.
		go d.badge.Set(0)
		// Nor does one tell its hidden workspaces. A page that stays tells
		// neither again unless it changes.
		d.forgetHidden()
	}
	// Its agents neither keep this computer awake nor wait in the menu.
	if d.awake != nil {
		d.awake.Reset()
	}
	d.resetWaiting()
	// Nor are its web addresses offered.
	d.setWebLinks(b, "", "")
	// A deep link held by the startup page waits for the target to come
	// back (backOnline).
	d.startArm = 0
	d.wins.setStarting(false)
	if offline {
		setMainURL(d, "/desktop/offline")
	}
	d.applyTitle(d.mainID())
}

// connectionEnded is the end of connection seq that reached b: the
// server's health for the startup page, then, while seq is still the
// current connection, the window sent on as mode says, the offline state
// left and the version in the menu. It returns the deep link held for the
// retry's page (retryPage), and false when a newer connection or another
// target has the last word.
func (d *desktop) connectionEnded(ctx context.Context, b *core.Backend, seq uint64, mode leaveMode) (string, bool) {
	version := b.Link.Version()
	if h, ok := readHealth(ctx, b); ok {
		d.connect.Healthy(seq, h.Version, h.Backend, h.word())
		if v := core.CleanVersion(h.Version); v != "" {
			version = v
		}
	}
	d.connect.Finish(seq, nil)
	d.navMu.Lock()
	if !d.currentConnection(b, seq) {
		d.navMu.Unlock()
		return "", false
	}
	d.startArm = 0
	held := ""
	if mode == retryPage {
		held = d.takeHeldLocked(b.Target.ID)
		d.wins.setStarting(false)
	} else if d.wins.takeStarting() || (mode == leaveOfflinePage && d.wins.isOffline()) {
		// The window leaves the startup page now: the web mode's read
		// does not hold it.
		to := "/"
		if l := d.takeHeldLocked(b.Target.ID); l != "" {
			to = l
		}
		setMainURL(d, to)
	}
	d.wins.setOffline(false)
	d.wins.takeKept()
	// The version and its watch are b's: set under d.mu only while b is
	// still the target, before the menu's wait for the main thread, so a
	// target change meanwhile (useBackend resets them under d.mu) keeps
	// its own.
	d.mu.Lock()
	if d.backend == b {
		d.version = version
		d.watch.Set(version)
	}
	d.mu.Unlock()
	d.applyTitle(d.mainID())
	// Still under navMu: a newer connection's version is never replaced by
	// this one's. The title is the page's (windows.go); the server's
	// version is in the menu only.
	if version != "" {
		setVersionLabel(d, version)
	}
	d.self.SeenOnce(b.Target.ID, version, d.serverVersion)
	d.navMu.Unlock()
	return held, true
}

// setVersionLabel shows the server's version in the menu; a test replaces
// it.
var setVersionLabel = func(d *desktop, version string) {
	d.eachMenu(func(it *menuItems) { it.versionItem.SetLabel(d.tr("menu.version", version)) })
	d.updateMenu()
}

// retry is /desktop/retry's: a new connection to the current target. Once
// it reached the target, a GET from the main window, whose answer sends it
// on, takes the deep link held for that target; nothing else does.
func (d *desktop) retry(r *http.Request) (string, error) {
	b, seq := d.beginConnect()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := d.check(ctx, b, seq); err != nil {
		return "", err
	}
	mode := leaveStartingPage
	if id, ok := core.SenderID(r); ok && r.Method == http.MethodGet && id == d.mainID() {
		mode = retryPage
	}
	held, ok := d.connectionEnded(ctx, b, seq, mode)
	if !ok {
		return "", errSuperseded
	}
	// Not waited for: the answer loads the page.
	d.bg.Add(1)
	go func() {
		defer d.bg.Done()
		wctx, stop := context.WithTimeout(context.Background(), time.Minute)
		defer stop()
		readWebMode(d, wctx, b, seq)
	}()
	return held, nil
}

// errSuperseded is a retry's when a newer connection, or another target,
// has the last word: the offline page tells what that one found.
var errSuperseded = errors.New("a newer connection to the target runs")

// readWebMode reads b's web mode into the menu for connection seq
// (refreshWebFor); a test replaces it.
var readWebMode = func(d *desktop, ctx context.Context, b *core.Backend, seq uint64) { d.refreshWebFor(ctx, b, seq) }

// serverHealth is what the startup page shows of /api/mux/health.
type serverHealth struct {
	Version string `json:"version"`
	Backend string `json:"backend"`
	Status  string `json:"status"`
	// Starting: degraded, but the backend is on its way.
	Starting bool `json:"starting"`
}

// word is h's status for the Terminals row.
func (h serverHealth) word() string {
	if h.Starting {
		return core.HealthStarting
	}
	return h.Status
}

// readHealth reads b's health, ok when it answered 200; a test replaces it.
var readHealth = func(ctx context.Context, b *core.Backend) (serverHealth, bool) {
	var h serverHealth
	code, err := b.GetJSON(ctx, "/api/mux/health", &h)
	return h, err == nil && code == http.StatusOK
}

// setMainURL sends the main window to url, when it is open; a test
// replaces it.
var setMainURL = func(d *desktop, url string) {
	if w := d.mainWebview(); w != nil {
		w.SetURL(url)
	}
}

// backOnline sends the main window from the offline page back to Termote
// once the event feed reached the target again, when the target is reached.
// Windows kept with unsaved changes stay on their page; the menu follows.
func (d *desktop) backOnline() {
	if !d.wins.isOffline() && !d.wins.isKept() {
		return
	}
	b, seq := d.beginConnect()
	d.refreshLeaving(b, seq, leaveOfflinePage)
}

// repairAutostart points the registration of opening at login at this copy
// when the file it runs is gone (core.Autostart.Repair).
func (d *desktop) repairAutostart() {
	if d.autostart != nil && d.autostart.Repair() {
		log.Printf("autostart: the registration now runs this copy")
	}
}

// startWindow is how the main window starts: hidden at login when the app
// can run in the background (a tray icon, the Dock), minimised at login
// without one; as usual otherwise, and when a target is to be chosen (its
// dialog shows).
func startWindow(atLogin, pick, closeAvailable bool) (hidden, minimised bool) {
	if !atLogin || pick {
		return false, false
	}
	return closeAvailable, !closeAvailable
}

// launchedAtLogin reports whether the OS started this launch at login: the
// flag --autostart (zip, setup, Linux, macOS), or the Store's StartupTask,
// read only when neither the flag nor an update's nonce decided.
func launchedAtLogin(args []string, nonce string, startupTask func() bool) bool {
	if core.AutostartLaunch(args, nonce) {
		return true
	}
	return nonce == "" && startupTask()
}

// startupSettingsOpener opens the OS's list of startup apps where the user
// turns opening at login on again: Windows' Settings, for the Run value and
// the Store's StartupTask alike; nil elsewhere.
func startupSettingsOpener(goos string) func() error {
	if goos != "windows" {
		return nil
	}
	return core.OpenStartupSettings
}

// serverVersion is the version the target's server reports now.
func (d *desktop) serverVersion(ctx context.Context) (string, error) {
	b := d.current()
	if b == nil {
		return "", errors.New("no target")
	}
	var health struct {
		Version string `json:"version"`
	}
	code, err := b.GetJSON(ctx, "/api/mux/health", &health)
	if err == nil && code != 200 {
		err = errors.New("health answered " + strconv.Itoa(code))
	}
	return health.Version, err
}

// feedConnected runs each time the event feed was read again: the server may
// have restarted, so its version and its agents are read again, and so are its
// addresses, as a change told meanwhile was missed.
func (d *desktop) feedConnected() {
	go d.watchVersion()
	d.awake.Poke()
	d.waiting.Poke()
	// The server came up after the app (at login): the offline page does not
	// try again by itself.
	if d.wins.isOffline() || d.wins.isKept() {
		go d.backOnline()
	}
	d.webAddressesChanged()
}

// watchVersion runs when the event feed connected again: when the server
// now runs another version for good (updated, from the PWA's task or by
// hand), the link starts again, so the new install's desktop-link runs, and
// the title and the menu show the new version.
func (d *desktop) watchVersion() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	v, ok := d.watch.Changed(ctx)
	if !ok {
		return
	}
	b := d.current()
	if b != nil {
		b.Link.Restart()
		d.releases.Forget(b.Target)
	}
	d.refreshNow()
	if b != nil {
		d.self.Seen(b.Target.ID, v)
		d.restageBeside(b.Target, v)
	}
}

// startUpdate asks the user, in a native dialog, to update the current
// target, and with it the app when the app can update itself; it answers
// once they did. The server's part always runs through the app's Updater,
// in the background. False when one is asked or running, or was just asked,
// and (with Ready) while the app's new version waits for a restart, which
// is shown again, or downloads, with nothing left to update on the server.
// While the app alone downloads or waits ready, a server behind is updated
// alone, beside it (the stage is kept). A server whose check names an
// install that does not update itself (a checkout, an unknown one) is never
// offered its update: only the app's.
func (d *desktop) startUpdate(ctx context.Context, _ core.UpdateRequest) (core.UpdateAnswer, bool) {
	b := d.current()
	if b == nil {
		return core.UpdateAnswer{}, false
	}
	t := b.Target
	d.mu.Lock()
	from, old := d.version, d.offline.Old
	if from == "" {
		from = d.offline.Version
	}
	d.mu.Unlock()
	info, kept := d.releases.Kept(t)
	homebrew := info.Install == "homebrew"
	install := core.ServerInstall(info, from)
	behind := !kept || info.TooOld || info.Failed || info.UpdateAvailable
	latest := keptLatest(info, kept)
	if _, staged := d.self.StagedOrStaging(); staged {
		if behind && core.ServerUpdates(install) {
			return d.startServerUpdate(ctx, t, from, homebrew, old)
		}
		d.self.Reveal()
		return core.UpdateAnswer{Ready: true}, false
	}
	if d.self.Reveal() {
		return core.UpdateAnswer{Ready: true}, false
	}
	opts := core.SelfUpdatePlan(appVersion, from, install, behind, latest)
	canSelf, _ := d.installer.Supported()
	if old || !canSelf || !opts.Any() {
		if !core.ServerUpdates(install) {
			return core.UpdateAnswer{}, true
		}
		return d.startServerUpdate(ctx, t, from, homebrew, old)
	}
	// The update of the app holds the target while it is asked or runs
	// (its server part, by the Updater, under the same kind of hold).
	hold, err := d.gate.Hold(t.ID, core.OpUpdate, 0)
	if err != nil {
		return core.UpdateAnswer{}, false
	}
	if !d.self.Begin(t, from, latest) {
		hold.Release()
		return core.UpdateAnswer{}, false
	}
	d.pageUpdate.Store(false)
	hold.While(d.self.Busy)
	id := d.self.Asking()
	dlg := d.app.Dialog.Question().SetTitle(d.tr("update.title")).SetMessage(core.SelfConfirmText(d.lang(), t.Label, appVersion, from, opts))
	if opts.Both {
		dlg.AddButton(d.tr("update.yesBoth")).OnClick(func() {
			// A click of a dialog nobody waits for any more does nothing.
			if !d.self.AnswerRun(id, core.ChoiceBoth, core.StepUpdater) {
				return
			}
			if d.updater.Begin(t, from) {
				d.updater.Start(t, homebrew)
			} else {
				d.self.Settled(t.ID, "", false)
			}
		})
	}
	if opts.AppOnly {
		dlg.AddButton(d.tr("update.yesAppOnly")).OnClick(func() { d.self.AnswerRun(id, core.ChoiceApp, "") })
	}
	no := dlg.AddButton(d.tr("cancel"))
	no.OnClick(func() { d.self.AnswerRun(id, "", "") })
	dlg.SetDefaultButton(no).SetCancelButton(no)
	dlg.Show()
	choice, serverStep, ok := d.self.Answered(ctx)
	return core.UpdateAnswer{Started: ok, Choice: choice, ServerStep: serverStep}, true
}

// startServerUpdate asks to update the target's server alone (the app
// cannot follow, or need not), through the app's Updater.
// The old-termote page (old) loads no PWA: the end of its run sends the
// window back to Termote.
func (d *desktop) startServerUpdate(ctx context.Context, t core.Target, from string, homebrew, old bool) (core.UpdateAnswer, bool) {
	// The app's own update that ended before shows no more: this run's
	// page does.
	if d.self.Busy() {
		return core.UpdateAnswer{}, false
	}
	d.self.Clear()
	if !d.updater.Begin(t, from) {
		return core.UpdateAnswer{}, false
	}
	d.pageUpdate.Store(old)
	dlg := d.app.Dialog.Question().SetTitle(d.tr("update.title")).SetMessage(core.UpdateConfirmText(d.lang(), t.Label, from, homebrew, core.Packaged()))
	yes := dlg.AddButton(d.tr("update.yes"))
	no := dlg.AddButton(d.tr("cancel"))
	dlg.SetDefaultButton(no).SetCancelButton(no)
	yes.OnClick(func() { d.updater.Start(t, homebrew) })
	no.OnClick(func() { d.updater.Cancel(t) })
	dlg.Show()
	if !d.updater.Answered(ctx, t) {
		return core.UpdateAnswer{}, true
	}
	return core.UpdateAnswer{Started: true, Choice: core.ChoiceServer, ServerStep: core.StepUpdater}, true
}

// keptLatest is the newest release a kept check reports, "" when unknown.
func keptLatest(info core.ReleaseInfo, kept bool) string {
	if !kept || info.Failed {
		return ""
	}
	return info.Latest
}

// startAppUpdate asks to update the app alone (the app-old page's link) to
// the newest release the target's kept check reports, or to the target's
// version when newer: only when the app reads the target's health now, finds
// a signed release newer than itself, and can update itself. True once the
// user said yes and it started.
func (d *desktop) startAppUpdate(ctx context.Context) bool {
	b := d.current()
	if b == nil {
		return false
	}
	rctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	v, err := d.serverVersion(rctx)
	cancel()
	if err != nil {
		return false
	}
	t := b.Target
	info, kept := d.releases.Kept(t)
	latest := keptLatest(info, kept)
	opts := core.SelfUpdatePlan(appVersion, v, core.ServerInstall(info, v), false, latest)
	if ok, _ := d.installer.Supported(); !ok || !opts.AppOnly {
		return false
	}
	if !d.self.Begin(t, v, latest) {
		return false
	}
	id := d.self.Asking()
	dlg := d.app.Dialog.Question().SetTitle(d.tr("update.titleApp")).SetMessage(core.SelfConfirmText(d.lang(), t.Label, appVersion, v, opts))
	dlg.AddButton(d.tr("update.yesAppOnly")).OnClick(func() { d.self.AnswerRun(id, core.ChoiceApp, "") })
	no := dlg.AddButton(d.tr("cancel"))
	no.OnClick(func() { d.self.AnswerRun(id, "", "") })
	dlg.SetDefaultButton(no).SetCancelButton(no)
	dlg.Show()
	_, _, ok := d.self.Answered(ctx)
	return ok
}

// recheckUpdate reads the current target's version again for an update
// whose wait for the server ran out (the page's "Check again").
func (d *desktop) recheckUpdate() {
	b := d.current()
	if b == nil || !d.self.Recheck(b.Target.ID) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if v, err := d.serverVersion(ctx); err == nil {
		d.self.SeenOnce(b.Target.ID, v, d.serverVersion)
	}
}

// serverRuns refuses to put the app's version in place, when the app
// follows its server ("Update server and app"), once the target's server no
// longer runs that version (its update rolled back meanwhile). The app alone
// may go past its server: no check.
func (d *desktop) serverRuns(ctx context.Context, version string) error {
	if !d.self.FollowsServer() {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	v, err := d.serverVersion(ctx)
	if err != nil {
		return fmt.Errorf("cannot read the server's version before replacing the app: %w", err)
	}
	if v != version {
		return fmt.Errorf("the server now runs v%s, not v%s", v, version)
	}
	return nil
}

// appInfo is the app's part of the update check: what "Update the app"
// takes from the current target's kept check, and whether the app is past
// that target's server.
func (d *desktop) appInfo() core.AppUpdateInfo {
	ok, why := d.installer.Supported()
	a := core.AppUpdateInfo{Version: appVersion, CanUpdate: ok, Reason: why, Store: core.Packaged()}
	b := d.current()
	if b == nil {
		return a
	}
	d.mu.Lock()
	from := d.version
	if from == "" {
		from = d.offline.Version
	}
	d.mu.Unlock()
	info, kept := d.releases.Kept(b.Target)
	behind := !kept || info.TooOld || info.Failed || info.UpdateAvailable
	opts := core.SelfUpdatePlan(appVersion, from, core.ServerInstall(info, from), behind, keptLatest(info, kept))
	a.UpdateTo, a.AheadOfServer = opts.AppTo, opts.AppAhead
	return a
}

// autoStage downloads the app's new version on its own after the current
// target's update check (info), when the setting is on, the app can update
// itself here and the check found a newer signed release: no dialog, and
// nothing is replaced before the user's Restart or the quit. Never while the
// target's server is updated, nor while an update of the app is asked or
// runs (BeginAuto); it takes no operation gate on the target.
func (d *desktop) autoStage(info core.ReleaseInfo) {
	b := d.current()
	if b == nil || d.updater.Busy(b.Target) {
		return
	}
	d.mu.Lock()
	from := d.version
	if from == "" {
		from = d.offline.Version
	}
	d.mu.Unlock()
	ok, _ := d.installer.Supported()
	if v := core.AutoStageVersion(appVersion, from, info, d.settings.App().AutoDownloads(), ok, core.Packaged()); v != "" {
		d.self.BeginAuto(b.Target, from, v)
	}
}

// restageBeside tells the app's stage that target t's server now runs
// version, after its own update beside the stage: a stage older than that
// version is dropped and the newer one downloaded on its own, from a new
// check. Only while downloading on its own is on: otherwise the stage stays.
// In the background: dropping a download waits for its end.
func (d *desktop) restageBeside(t core.Target, version string) {
	if !d.settings.App().AutoDownloads() {
		return
	}
	go func() {
		if !d.self.ServerSettledBeside(version) {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		d.autoStage(d.releases.Check(ctx, t, false))
	}()
}

// stageSelf downloads, checks and unpacks the app's version beside it, in
// the background: the app waits ready for the user's restart.
func (d *desktop) stageSelf(ctx context.Context, version string, step func(string), progress func(done, total int64)) (core.StagedApp, error) {
	st, err := d.installer.Stage(ctx, version, step, progress)
	if err != nil {
		return nil, err
	}
	return st, nil
}

// restartForUpdate runs once the user's restart swapped the new version
// in: the app quits, and the handoff starts the new copy.
func (d *desktop) restartForUpdate(h *core.Handoff) {
	d.handoff.Store(h)
	go func() {
		// The bar shows the restart for a moment first.
		time.Sleep(time.Second)
		d.quitForUpdate()
	}()
}

// Windows' messages for the end of the session.
const (
	wmQueryEndSession = 0x0011
	wmEndSession      = 0x0016
)

// watchSessionEnd notes that Windows ends the session; it handles no
// message itself.
func (d *desktop) watchSessionEnd(_ uintptr, msg uint32, wParam, _ uintptr) (uintptr, bool) {
	if msg == wmQueryEndSession || msg == wmEndSession && wParam != 0 {
		d.sessionEnding.Store(true)
		if msg == wmEndSession {
			// The session ends: a main thread closing down is no stall.
			d.stopWatchdog()
		}
	} else if msg == wmEndSession {
		// The end was cancelled.
		d.sessionEnding.Store(false)
	}
	return 0, false
}

// shouldQuit is asked by every quit, Wails' own too: the app quits for good,
// unless unsaved changes would be lost, which is asked first.
func (d *desktop) shouldQuit() bool {
	if d.holdQuit() {
		return false
	}
	d.stopRunning()
	return true
}

// quitForUpdate stops what writes the app's data (the event feed's
// backend, its cookie store), then quits: the windows and the tray icon
// go, and afterShutdown starts the new copy.
func (d *desktop) quitForUpdate() {
	// Asked before the new version was swapped in (allowRestart).
	d.discard.Store(true)
	d.proxy.SetBackend(nil)
	d.mu.Lock()
	b := d.backend
	d.backend = nil
	d.mu.Unlock()
	if b != nil {
		b.Close()
	}
	d.quit()
}

// quit ends the app for good, whatever the main window would do on close:
// the windows and the tray icon go. Unsaved changes are asked about first.
func (d *desktop) quit() {
	if d.holdQuit() {
		return
	}
	d.stopRunning()
	appQuit(d)
}

// stopRunning marks the app as quitting for good and stops what runs on its
// own: the watchdog (a main thread closing down is no stall), the hold on
// sleep (the OS lets go too when the process ends; this is at once) and the
// waiting agents' watch.
func (d *desktop) stopRunning() {
	d.quitting.Store(true)
	d.stopWatchdog()
	if d.awake != nil {
		d.awake.Stop()
	}
	if d.waiting != nil {
		d.waiting.Stop()
	}
}

// appQuit quits Wails' app; a test replaces it.
var appQuit = func(d *desktop) { d.app.Quit() }

// afterShutdown runs once the app's windows and tray icon are gone: an
// update's handoff starts the new copy and waits for it. Otherwise a ready
// update is swapped in for the next launch (no network), and a download
// going on is dropped; a restart going on is waited for, and its handoff
// then runs.
func (d *desktop) afterShutdown() {
	d.stopWatchdog()
	if h := d.handoff.Swap(nil); h != nil {
		h.Run()
		return
	}
	d.self.QuitInstall(d.sessionEnding.Load())
	if h := d.handoff.Swap(nil); h != nil {
		h.Run()
	}
}

// brewAnswerWait bounds the wait for the brew dialog's answer: none counts
// as no, so the run ends.
const brewAnswerWait = 10 * time.Minute

// confirmBrew asks to go on with brew once update said the install is
// Homebrew's, which the first dialog did not name.
func (d *desktop) confirmBrew(t core.Target) bool {
	answer := make(chan bool, 1)
	dlg := d.app.Dialog.Question().SetTitle(d.tr("update.brewTitle")).SetMessage(core.BrewConfirmText(d.lang(), t.Label))
	yes := dlg.AddButton(d.tr("update.brewYes"))
	no := dlg.AddButton(d.tr("cancel"))
	dlg.SetDefaultButton(no).SetCancelButton(no)
	yes.OnClick(func() { answer <- true })
	no.OnClick(func() { answer <- false })
	dlg.Show()
	select {
	case ok := <-answer:
		return ok
	case <-time.After(brewAnswerWait):
		return false
	}
}

// updateDone runs after the app's own update: on success the link starts
// again (the new version's desktop-link). The window opens Termote only
// after a run the old-termote page started (no PWA there); the PWA's own
// health check reloads it when the server's version needs it.
func (d *desktop) updateDone(t core.Target, ok bool) {
	if !ok {
		d.self.Settled(t.ID, "", false)
		return
	}
	d.releases.Forget(t)
	b := d.current()
	if b == nil || b.Target.ID != t.ID {
		return
	}
	b.Link.Restart()
	d.watch.Set("")
	reached := d.refreshNow()
	d.mu.Lock()
	v := d.version
	d.mu.Unlock()
	// The Updater's end is final (its run checked the new version holds):
	// the app follows the version now run, or says why not, even when it
	// did not change; its page stays shown. Not reached: the page offers to
	// read the version again.
	if reached {
		d.self.Settled(t.ID, v, true)
		d.restageBeside(t, v)
	} else {
		d.self.Unreached(t.ID)
	}
	_, beside := d.self.StagedOrStaging()
	if reached && (d.self.Status().State == core.SelfIdle || beside) && d.pageUpdate.Swap(false) {
		d.closeWindows()
		if w := d.mainWebview(); w != nil {
			w.SetURL("/")
		}
	}
}

// refreshWeb shows the target's web mode on the menu item.
func (d *desktop) refreshWeb(ctx context.Context) {
	d.refreshWebFor(ctx, d.current(), 0)
}

// readWebStatus reads b's server status (its web mode and addresses); a
// test replaces it.
var readWebStatus = func(ctx context.Context, b *core.Backend) (core.ServerStatus, error) {
	return core.NewWebToggle(b.Target).Status(ctx)
}

// refreshWebFor reads b's web mode into the menu. For a connection's end
// (seq not 0) it shows it under navMu, only while seq is still the current
// connection to b: an older read never replaces what a newer connection,
// or its failure, showed. Nor does one replace what a read begun after it
// showed. The error is why the status shown could not be read, this read's or
// the one begun after it: with one, no address is offered.
func (d *desktop) refreshWebFor(ctx context.Context, b *core.Backend, seq uint64) error {
	if b == nil {
		return nil
	}
	d.mu.Lock()
	d.webReads++
	read := d.webReads
	d.mu.Unlock()
	s, err := readWebStatus(ctx, b)
	if seq != 0 {
		d.navMu.Lock()
		defer d.navMu.Unlock()
		if !d.currentConnection(b, seq) {
			return nil
		}
	}
	if d.current() != b {
		// Read for a target replaced meanwhile: the new one's own read shows it.
		return nil
	}
	d.webReadMu.Lock()
	defer d.webReadMu.Unlock()
	if read < d.webReadShown {
		return d.webReadErr
	}
	d.webReadShown, d.webReadErr = read, err
	d.eachMenu(func(it *menuItems) {
		if d.current() != b {
			// The target changed while this waited for the main thread.
			return
		}
		it.webItem.SetEnabled(err == nil && s.Running)
		it.webItem.SetChecked(err == nil && s.Web)
	})
	var open, copyLink string
	if err == nil {
		open, copyLink = core.WebLinks(s)
	}
	if d.setWebLinks(b, open, copyLink) {
		d.updateMenu()
	}
	return err
}

// setWebLinks publishes b's web addresses to the menu, reporting whether it
// did: nothing changes when b is no longer the current backend. The items
// take the addresses on the main thread, which also orders overlapping
// calls: the label and what Copy copies are always the address published
// last, read there.
func (d *desktop) setWebLinks(b *core.Backend, open, copyLink string) bool {
	d.mu.Lock()
	if d.backend != b {
		d.mu.Unlock()
		return false
	}
	d.webOpen, d.webCopy = open, copyLink
	d.mu.Unlock()
	// Not waited for: useBackend runs before the app's main loop at start,
	// where a wait would never end. The items read the addresses when it
	// runs, so a later call's never loses to an earlier one's.
	onMainThreadAsync(func() {
		d.applyWebLinks()
		d.rebuildMenu()
	})
	return true
}

// applyWebLinks shows the published addresses on the items; on the main
// thread, where a label is GTK's on Linux.
func (d *desktop) applyWebLinks() {
	open, copyLink := d.webLinks()
	d.webShown = copyLink
	d.webOrder++
	for _, it := range d.menus() {
		if it.openWebItem != nil {
			it.openWebItem.SetEnabled(open != "")
		}
		if it.copyWebItem != nil {
			it.copyWebItem.SetLabel(d.copyWebLabel(copyLink))
			it.copyWebItem.SetEnabled(copyLink != "")
		}
	}
	for _, w := range d.wins.all() {
		windowScript(w, webAddressScript(core.AppOrigin(), copyLink, d.webOrder))
	}
}

// giveWebAddress tells w's page, once it is ready, the address the copy item
// names. Read on the main thread, as applyWebLinks publishes it: a page never
// keeps an older address than the menu's.
func (d *desktop) giveWebAddress(w appWindow) {
	onMainThreadAsync(func() { windowScript(w, webAddressScript(core.AppOrigin(), d.webShown, d.webOrder)) })
}

// webAddressEvent tells the page its __termoteDesktopWebAddress changed
// (use-desktop-web-address.ts).
const webAddressEvent = "termote-desktop-web-address"

// webAddressScript puts address ("" for none) on the page's window for its
// Copy link and says so, only on the app's own origin, as giveToken. It is
// one WebLinks passed: never the password or a sign-in token. order counts the
// addresses shown: Wails runs what it held for a loading page in a goroutine of
// its own, maybe after a newer script, and the page then keeps the newer.
func webAddressScript(origin, address string, order uint64) string {
	n := strconv.FormatUint(order, 10)
	return "if(location.protocol+'//'+location.host===" + jsString(origin) +
		"&&!(window.__termoteDesktopWebOrder>" + n + ")){window.__termoteDesktopWebOrder=" + n +
		";window.__termoteDesktopWebAddress=" +
		jsString(address) + ";window.dispatchEvent(new Event(" + jsString(webAddressEvent) + "))}"
}

// windowScript runs script in w's page; a test replaces it.
var windowScript = func(w appWindow, script string) {
	if ww, ok := w.(*application.WebviewWindow); ok {
		ww.ExecJS(script)
	}
}

// copyWebLabel names the address Copy puts on the clipboard, so the menu
// shows it; without one, the item's plain name.
func (d *desktop) copyWebLabel(link string) string {
	if link == "" {
		return d.tr("menu.copyWebNone")
	}
	return d.tr("menu.copyWeb", link)
}

// webLinks are the addresses the menu opens and copies now.
func (d *desktop) webLinks() (open, copyLink string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.webOpen, d.webCopy
}

// openWeb opens the target's web address in the system's browser, which
// signs in as any other browser.
func (d *desktop) openWeb() {
	open, _ := d.webLinks()
	if open == "" {
		return
	}
	if err := d.app.Browser.OpenURL(open); err != nil {
		log.Printf("web access: opening the browser: %s", core.ErrKind(err))
	}
}

// copyWeb puts the address the copy item names on the clipboard, on the
// main thread: GTK's clipboard belongs to its main loop, and webShown is
// written there.
func (d *desktop) copyWeb() {
	onMainThread(func() {
		if d.webShown != "" && !d.app.Clipboard.SetText(d.webShown) {
			log.Printf("web access: copying the address failed")
		}
	})
}

// updateMenu shows the menu's changes, in the menu bar or on the tray icon.
// refresh calls this from a goroutine of its own, and GTK touched from another
// thread than the main loop's corrupts its state and crashes the app, so the
// update runs on the main thread. Since Wails 3.2 Menu.Update moves there
// itself (wailsapp/wails#6651), and its InvokeSync runs inline here; the wrap
// stays for tray.SetMenu. A tray icon's menu is set again with that, not with
// Menu.Update: it refreshes a tray too, but first builds a native menu of its
// own that nothing here shows. macOS's menu bar (showMenuBar) and status icon
// need neither: their native items change in place, also while a menu is open.
//
// With debug mode on, how long the caller waited for it is traced, measured
// here once InvokeSync returned (never inside the main thread's closure).
func (d *desktop) updateMenu() {
	start := time.Now()
	onMainThread(d.rebuildMenu)
	d.debugf("menu: rebuilt, waited %s", time.Since(start).Round(time.Millisecond))
}

// rebuildMenu shows the menu's changes; on the main thread.
func (d *desktop) rebuildMenu() {
	switch {
	case d.tray != nil:
		d.tray.SetMenu(d.menuBar)
	case d.menuBar != nil:
		showMenuBar(d.menuBar)
	}
}

// onMainThread runs fn on the main thread and waits for it (at once when
// called there); a test replaces it.
var onMainThread = application.InvokeSync

// onMainThreadAsync runs fn on the main thread without waiting for it
// (before the app runs, once it does); a test replaces it.
var onMainThreadAsync = application.InvokeAsync

// onMainThreadErr runs fn on the main thread and returns its error; a test
// replaces it.
var onMainThreadErr = application.InvokeSyncWithError

// newDBusNotifier connects to the session bus's notification daemon; a test
// replaces it.
var newDBusNotifier = core.NewDBusNotifier

// daemonBody is a notification's body as Wails must be given it, and
// sendNotification hands one to Wails; a test replaces them.
var (
	daemonBody       = core.DaemonBody
	sendNotification = (*notifications.NotificationService).SendNotification
)

// toggleWeb turns the target's web port on or off, after the user agreed to
// what changes. The page shows that it is checking until the question
// appears, and that the server restarts until the change ended: each CLI
// run through wsl.exe or a login shell takes a second or more.
func (d *desktop) toggleWeb() {
	b := d.current()
	if b == nil {
		return
	}
	// Held from the question to the end of the change; a dialog left
	// unanswered lets go after askWait.
	hold, err := d.gate.Hold(b.Target.ID, core.OpWeb, askWait)
	if err != nil {
		showWebMessage(d, true, err.Error())
		return
	}
	d.pageProgress(progressWebChecking)
	// Bounds the checks before the question; the change after a yes gets
	// its own, so a late answer still runs.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	release := func() {
		cancel()
		hold.Release()
		d.pageProgress(progressNone)
	}
	// Also released before the errors of the checks, which show no change.
	defer release()
	toggle := newWebToggle(b.Target)
	// What opens Termote beyond this computer is read beside the status,
	// not after it: it is needed when web access goes off, or on again with
	// what turning it off cleared.
	exposed := make(chan webOffPlan, 1)
	go func() { exposed <- d.planWebOff(ctx, b.Target) }()
	// Likewise what turning it on would run with: the port moves when
	// another program holds it. A Termote that cannot say gives none.
	webOn := make(chan core.StartOptionsInfo, 1)
	go func() {
		info, _ := d.startOpts.WebOnPreview(ctx, b.Target)
		webOn <- info
	}()
	s, err := toggle.Status(ctx)
	if err != nil || !s.Running {
		release()
		d.webFailed(d.tr("web.notRunning"))
		return
	}
	on := !s.Web
	var next core.StartOptionsInfo
	if on {
		next = <-webOn
		if r, ok := d.settings.WebOffAccess(b.Target); ok {
			plan := d.planWebRestore(ctx, b.Target, <-exposed, r)
			d.pageProgress(progressNone)
			d.webOnRemembered(hold, toggle, plan, next, s)
			return
		}
	} else {
		// LAN, Tailscale, Cloudflare or a proxy header would make the CLI
		// refuse --web=false: they go off with it, once the user saw what
		// is open and agreed. A Termote that cannot say (before --dry-run)
		// gets plain --web=false, and its refusal is shown.
		plan := <-exposed
		if plan.err != nil {
			release()
			d.webFailed(plan.err.Error())
			return
		}
		if plan.ok {
			d.webOffWithAccess(hold, b.Target, plan, s)
			return
		}
	}
	d.pageProgress(progressNone)
	yes := d.tr(map[bool]string{true: "web.yes.on", false: "web.yes.off"}[on])
	// The question waits askWait, as the hold does, not the checks' timeout.
	if !d.ask(context.Background(), d.tr("web.title"), core.WebConfirmText(d.lang(), s, on, next), yes) {
		d.refreshWeb(context.Background())
		return
	}
	hold.Keep()
	d.setWeb(toggle, on, s)
}

// newWebToggle is the toggle of a target, showWebMessage shows what a change
// of web access left, refreshTarget connects to the target again, and
// pairTarget pairs the app with it again; tests replace them.
var (
	newWebToggle   = core.NewWebToggle
	showWebMessage = func(d *desktop, failed bool, msg string) {
		dlg := d.app.Dialog.Info()
		if failed {
			dlg = d.app.Dialog.Error()
		}
		dlg.SetTitle(d.tr("web.title")).SetMessage(msg).Show()
	}
	refreshTarget = (*desktop).refreshAsync
	pairTarget    = (*desktop).pairAgain
)

// webFailed shows msg, why web access did not change.
func (d *desktop) webFailed(msg string) {
	d.pageProgress(progressNone)
	d.refreshWeb(context.Background())
	showWebMessage(d, true, msg)
}

// setWeb turns the web port alone on or off, after the user's yes; s is the
// status before.
func (d *desktop) setWeb(toggle *core.WebToggle, on bool, s core.ServerStatus) {
	d.pageProgress(progressWebRestarting)
	ctx, stop := context.WithTimeout(context.Background(), 2*time.Minute)
	defer stop()
	if err := toggle.Set(ctx, on); err != nil {
		d.webFailed(err.Error())
		return
	}
	// Nothing else went off or on with it.
	if err := d.settings.ForgetWebOff(toggle.Target); err != nil {
		log.Printf("remote access: cannot drop what was on: %v", core.ErrKind(err))
	}
	d.refreshWeb(context.Background())
	if on {
		d.tellWebMoved(ctx, toggle, s)
	}
}

// tellWebMoved names the new address when web access came on at another port
// than before's.
func (d *desktop) tellWebMoved(ctx context.Context, toggle *core.WebToggle, before core.ServerStatus) {
	if now, err := toggle.Status(ctx); err == nil {
		if msg := core.WebMovedText(d.lang(), before.Port, now); msg != "" {
			showWebMessage(d, false, msg)
		}
	}
}

// webOffPlan is what turning web access off changes besides it: ok when
// LAN, Tailscale, Cloudflare or a proxy header is saved, with the change
// the target's CLI checked; err when it refused that change.
type webOffPlan struct {
	info core.StartOptionsInfo
	p    core.StartPreview
	ok   bool
	err  error
}

// planWebOff reads t's start options and, when something opens Termote
// beyond this computer, has the CLI check turning it off with web access.
// A Termote that cannot say (before --dry-run) gives no plan; any other
// failure to read them is the plan's err: plain --web=false would be refused
// with a message that names the options to clear, not why they were not read.
func (d *desktop) planWebOff(ctx context.Context, t core.Target) webOffPlan {
	info, err := d.startOpts.Read(ctx, t)
	if errors.Is(err, core.ErrStartOptionsOld) {
		return webOffPlan{}
	}
	if err != nil {
		return webOffPlan{err: err}
	}
	c, ok := core.WebOffChange(info)
	if !ok {
		return webOffPlan{info: info}
	}
	p, err := d.startOpts.PreviewFrom(ctx, t, info, c)
	return webOffPlan{info: info, p: p, ok: err == nil, err: err}
}

// webOffWithAccess turns web access off together with what opens Termote
// beyond this computer (plan): the user sees each way in with its
// addresses and agrees (Cancel is the default), then it runs as a change of
// the start options, which starts the server again as before when it does
// not come back. Once it is off, the app remembers what it cleared, to offer
// it again when web access is turned on.
func (d *desktop) webOffWithAccess(hold *core.OpHold, t core.Target, plan webOffPlan, s core.ServerStatus) {
	d.pageProgress(progressNone)
	// The question waits askWait, as the hold does, not the checks' timeout.
	if !d.ask(context.Background(), d.tr("web.title"), core.WebOffExposedText(d.lang(), plan.info, s), d.tr("web.yes.offAll")) {
		d.refreshWeb(context.Background())
		return
	}
	hold.Keep()
	d.pageProgress(progressWebRestarting)
	done, err := d.applyStart(context.Background(), t, plan.p, func(core.StartPreview) bool { return true })
	d.pageProgress(progressNone)
	if done.Applied {
		d.servers.ClearOp(t)
		refreshTarget(d)
	}
	d.refreshWeb(context.Background())
	if err != nil {
		showWebMessage(d, true, err.Error())
	}
}

// What the page shows while a change from the menu runs (pageProgress).
const (
	progressNone          = ""
	progressWebChecking   = "web-checking"
	progressWebRestarting = "web-restarting"
)

// pageProgress tells the main window's page what runs now, which it shows
// (progressNone: nothing any more). Only the app's own page gets it; it is
// one of the constants above, never text from elsewhere.
func (d *desktop) pageProgress(phase string) { showPageProgress(d, phase) }

// showPageProgress is pageProgress; tests replace it.
var showPageProgress = func(d *desktop, phase string) {
	w := d.mainWebview()
	if w == nil {
		return
	}
	w.ExecJS("if(location.protocol+'//'+location.host===" + jsString(core.AppOrigin()) + "){window.dispatchEvent(" +
		"new CustomEvent('termote-desktop-progress',{detail:" + jsString(phase) + "}))}")
}

// The shortcuts of Reload and Quit. Ctrl+R and Ctrl+Q belong to the
// terminal (reverse search, XON), so they take Shift as well.
const (
	reloadShortcut = "CmdOrCtrl+Shift+R"
	quitShortcut   = "CmdOrCtrl+Shift+Q"
	// macQuitShortcut is Quit's key in macOS's own app menu, which the
	// status icon's Quit names too.
	macQuitShortcut = "CmdOrCtrl+Q"
)

// useTray reports whether the menu goes on a tray icon instead of the
// window's menu bar: on Windows, and on Linux when a tray host runs (GNOME
// shows none without an extension, and the menu bar stays there). macOS
// keeps its menu in the system's menu bar, and has a status icon beside it
// (status_icon.go), which is no tray here: the Dock shows the app again.
func useTray(goos string, hostRunning func() bool) bool {
	switch goos {
	case "windows":
		return true
	case "linux":
		return hostRunning()
	}
	return false
}

// statusNotifierName is the service a Linux tray icon registers with.
const statusNotifierName = "org.kde.StatusNotifierWatcher"

// trayHostWait bounds the wait for a tray host at login, whose panel may
// come up after the app.
const trayHostWait = 30 * time.Second

// trayHost is how the app finds a tray host: at login on Linux it waits up
// to trayHostWait for one, else it asks once.
func trayHost(goos string, atLogin bool, now func() bool, wait func(time.Duration) bool) func() bool {
	if goos == "linux" && atLogin {
		return func() bool { return wait(trayHostWait) }
	}
	return now
}

// statusNotifierHost reports whether the session bus has a
// StatusNotifierWatcher.
func statusNotifierHost() bool {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return false
	}
	defer conn.Close()
	return nameHasOwner(conn)
}

func nameHasOwner(conn *dbus.Conn) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var has bool
	err := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.NameHasOwner", 0, statusNotifierName).Store(&has)
	return err == nil && has
}

// waitStatusNotifierHost waits up to wait for a StatusNotifierWatcher on
// the session bus: one there already, or one that takes the name.
func waitStatusNotifierHost(wait time.Duration) bool {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return false
	}
	defer conn.Close()
	// Listened to before asking, so a host that comes in between is seen.
	if err := conn.AddMatchSignal(
		dbus.WithMatchInterface("org.freedesktop.DBus"),
		dbus.WithMatchMember("NameOwnerChanged"),
		dbus.WithMatchArg(0, statusNotifierName),
	); err != nil {
		return nameHasOwner(conn)
	}
	signals := make(chan *dbus.Signal, 8)
	conn.Signal(signals)
	if nameHasOwner(conn) {
		return true
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	for {
		select {
		case sig := <-signals:
			if sig == nil {
				return nameHasOwner(conn)
			}
			if len(sig.Body) == 3 {
				if owner, _ := sig.Body[2].(string); owner != "" {
					return true
				}
			}
		case <-timer.C:
			return nameHasOwner(conn)
		}
	}
}

// reload sends the main window to the app's start again.
func (d *desktop) reload() {
	// A reload of its page waiting after its process ended is dropped.
	d.renderers.userReload(d.mainID())
	d.pageEnded(d.mainID())
	if w := d.mainWebview(); w != nil {
		// refresh shows the offline page again when the target is still
		// unreachable.
		d.wins.setOffline(false)
		d.sendMain("/", true)
	}
	d.refreshAsync()
}

// showWindow brings the main window forward, hidden or not: a click on the
// tray icon, its Open Termote, a click on the Dock icon.
func (d *desktop) showWindow() {
	w := d.mainWebview()
	if w == nil {
		return
	}
	d.wins.shown()
	if w.IsMinimised() {
		w.UnMinimise()
	}
	w.Show().Focus()
}

// menu builds the Termote menu: the window's menu bar, or with tray the tray
// icon's menu, whose items sit at its top level.
func (d *desktop) menu(tray bool) *application.Menu {
	m := d.app.NewMenu()
	if runtime.GOOS == "darwin" {
		m.AddRole(application.AppMenu)
	}
	t := m
	if !tray {
		t = m.AddSubmenu("Termote")
	}
	d.addTermoteItems(t, &d.menuItems, tray)
	if runtime.GOOS == "darwin" {
		m.AddRole(application.EditMenu)
	}
	if !tray {
		d.viewMenu(m)
	}
	if runtime.GOOS == "darwin" {
		m.AddRole(application.WindowMenu)
		fixMacRoles(m)
		d.nameMacMenus(m)
	}
	return m
}

// addTermoteItems adds the Termote menu's items to t and keeps them in it.
// icon: t opens from an icon (the tray's, macOS's status icon), so it also
// opens the main window and quits.
func (d *desktop) addTermoteItems(t *application.Menu, it *menuItems, icon bool) {
	if icon {
		// The window may be hidden: the icon's menu opens it again.
		it.showItem = t.Add(d.tr("menu.show")).OnClick(func(*application.Context) { d.showFromMenu(it) })
	}
	// The waiting agents: a block under Open Termote, or a submenu.
	d.addWaitingMenu(t, it, icon)
	t.AddSeparator()
	if len(d.targets) > 1 {
		it.targetItems = map[string]*application.MenuItem{}
		sub := t.AddSubmenu(d.tr("menu.target"))
		it.targetMenu = t.FindByLabel(d.tr("menu.target"))
		for _, tg := range d.targets {
			it.targetItems[tg.ID] = sub.AddRadio(core.TargetName(d.lang(), tg.Label), false).OnClick(func(*application.Context) {
				d.chooseTarget(tg)
			})
		}
	}
	it.webItem = t.AddCheckbox(d.tr("menu.web"), false).OnClick(func(*application.Context) {
		if it == d.status {
			d.statusWebClicked()
		}
		go d.toggleWeb()
	})
	it.webItem.SetEnabled(false)
	it.openWebItem = t.Add(d.tr("menu.openWeb")).OnClick(func(*application.Context) { go d.openWeb() })
	it.openWebItem.SetEnabled(false)
	it.copyWebItem = t.Add(d.tr("menu.copyWebNone")).OnClick(func(*application.Context) { go d.copyWeb() })
	it.copyWebItem.SetEnabled(false)
	it.versionItem = t.Add(d.tr("menu.versionUnknown"))
	it.versionItem.SetEnabled(false)
	t.AddSeparator()
	d.awakeMenu(t, it)
	t.AddSeparator()
	// The window in front reloads: the menu bar's accelerator works in any
	// window.
	it.reloadItem = t.Add(d.tr("menu.reload")).SetAccelerator(reloadShortcut).OnClick(func(*application.Context) { d.reloadWindow(d.app.Window.Current()) })
	// The app's own log, also when no Termote is reached.
	it.logsItem = t.Add(d.tr("menu.openLogs")).OnClick(func(*application.Context) { go d.openLogsFolder() })
	// macOS's menu bar has Quit in the app's own menu.
	if icon || currentOS != "darwin" {
		t.AddSeparator()
		key := quitShortcut
		if currentOS == "darwin" {
			// Cmd+Shift+Q logs out of macOS.
			key = macQuitShortcut
		}
		it.quitItem = t.Add(d.tr("menu.quit")).SetAccelerator(key).OnClick(func(*application.Context) { d.quit() })
	}
}

// openLogsFolder opens the app's logs folder with the system's file
// manager.
func (d *desktop) openLogsFolder() {
	if err := d.appLog.OpenFolder(); err != nil {
		log.Printf("app log: opening the folder: %s", core.ErrKind(err))
	}
}

// speakPageLanguage makes what the parts ask in a dialog and tell on a
// page speak the page's language.
func (d *desktop) speakPageLanguage() {
	d.servers.Lang, d.phone.Lang, d.machines.Lang, d.logs.Lang = d.lang, d.lang, d.lang, d.lang
	d.installs.Lang, d.updater.Lang, d.self.Lang, d.installer.Lang = d.lang, d.lang, d.lang, d.lang
}

// relabelMenu gives the menu's items the words of the page's language, once
// the page changed it.
func (d *desktop) relabelMenu() {
	d.mu.Lock()
	version := d.version
	d.mu.Unlock()
	versionLabel := d.tr("menu.versionUnknown")
	if version != "" {
		versionLabel = d.tr("menu.version", version)
	}
	type itemLabel struct {
		item  *application.MenuItem
		label string
	}
	labels := []itemLabel{
		{d.viewItem, d.tr("menu.view")},
		{d.zoomResetItem, d.tr("menu.zoomReset")},
		{d.zoomInItem, d.tr("menu.zoomIn")},
		{d.zoomOutItem, d.tr("menu.zoomOut")},
		{d.fullscreenItem, d.tr("menu.fullscreen")},
	}
	for _, r := range d.macItems {
		labels = append(labels, itemLabel{r.item, d.tr(r.key)})
	}
	for _, it := range d.menus() {
		labels = append(labels, []itemLabel{
			{it.showItem, d.tr("menu.show")},
			{it.targetMenu, d.tr("menu.target")},
			{it.webItem, d.tr("menu.web")},
			{it.openWebItem, d.tr("menu.openWeb")},
			{it.awakeItem, d.tr("menu.awake")},
			{it.awakeBatteryItem, d.tr("menu.awakeBattery")},
			{it.versionItem, versionLabel},
			{it.reloadItem, d.tr("menu.reload")},
			{it.logsItem, d.tr("menu.openLogs")},
			{it.quitItem, d.tr("menu.quit")},
		}...)
		for _, tg := range d.targets {
			labels = append(labels, itemLabel{it.targetItems[tg.ID], core.TargetName(d.lang(), tg.Label)})
		}
	}
	// A native item's label is GTK's on Linux: set on the main thread, as
	// updateMenu does.
	onMainThread(func() {
		for _, l := range labels {
			if l.item != nil {
				l.item.SetLabel(l.label)
			}
		}
		// webShown is the main thread's: read here, never before.
		for _, it := range d.menus() {
			if it.copyWebItem != nil {
				it.copyWebItem.SetLabel(d.copyWebLabel(d.webShown))
			}
		}
	})
	d.updateMenu()
	// The status line, the waiting agents and the tooltip too.
	if d.awake != nil {
		d.showAwake(d.awake.State())
	}
	if d.waiting != nil {
		d.showWaiting(d.waiting.List())
	}
	// The titles name this computer in the new language too.
	for _, w := range d.wins.all() {
		d.applyTitle(w.ID())
	}
}

// askSavePath asks where to save name with the system's save dialog, on the
// window that asked (the main one when it is not one of the app's): "" when
// cancelled.
func (d *desktop) askSavePath(sender uint, name string) (string, error) {
	dlg := d.app.Dialog.SaveFile().SetFilename(name).CanCreateDirectories(true)
	var on application.Window
	if d.wins.isSecondary(sender) {
		on, _ = d.app.Window.GetByID(sender)
	}
	if on == nil {
		if w := d.mainWebview(); w != nil {
			on = w
		}
	}
	if on != nil {
		dlg.AttachToWindow(on)
	}
	return dlg.PromptForSingleSelection()
}

// startNotifications starts the notification service by hand: registered
// as a service, it would be bound for the page to call. Its startup runs on
// the main thread, as a registered service's would: on Windows the toast
// activator is registered in the COM apartment Wails sets up there, whose
// message loop delivers a click on a toast.
func (d *desktop) startNotifications() {
	defer close(d.notifyStarted)
	err := onMainThreadErr(func() error {
		return d.notifier.ServiceStartup(context.Background(), application.ServiceOptions{})
	})
	if err != nil {
		log.Printf("notifications: %v", core.ErrKind(err))
		d.warnNotify(err)
		return
	}
	d.notifier.OnNotificationResponse(func(r notifications.NotificationResult) {
		if r.Error != nil {
			return
		}
		// A button or the reply field: its token and id (and the reply)
		// go to the answers, which read and send on a goroutine of their
		// own; this thread is the OS's.
		if action := r.Response.ActionIdentifier; action != "" && action != notifications.DefaultActionIdentifier {
			token, _ := r.Response.UserInfo["token"].(string)
			if action == core.ReplyActionText {
				d.answers.Reply(token, r.Response.UserText)
				return
			}
			d.answers.Click(token, action)
			return
		}
		link, _ := r.Response.UserInfo["link"].(string)
		d.open(link)
	})
	d.notifyOK.Store(true)
	if runtime.GOOS == "linux" {
		if n, err := newDBusNotifier("Termote"); err == nil {
			n.OnAction = func(link, token, action string) {
				switch action {
				case "default":
					d.open(link)
				case core.ReplyActionOpen:
					d.answers.ReplyOpen(token)
				default:
					d.answers.Click(token, action)
				}
			}
			// The ids and tokens of the old daemon's notifications mean
			// nothing to a new owner of the name.
			n.OnOwnerChange = d.answers.Reset
			d.dbusNotes.Store(n)
		} else {
			log.Printf("notifications: no buttons (%v)", core.ErrKind(err))
		}
	}
	// Not registerCategories: it waits for notifyStarted, closed only
	// once this returns.
	d.registerCategoriesNow()
	if runtime.GOOS == "darwin" {
		if ok, err := d.notifier.RequestNotificationAuthorization(); err != nil || !ok {
			log.Printf("notifications: not allowed (%v)", core.ErrKind(err))
		}
	}
}

// registerCategories registers the fixed categories of the buttons in the
// page's language: macOS with its own code (buttons that need the computer
// unlocked, a placeholder for the body on the lock screen), Windows
// through Wails (the registry holds only these fixed words). Linux needs
// none: DBusNotifier sends each notification's buttons. It waits until the
// notifications started, and does nothing when they did not.
func (d *desktop) registerCategories() {
	<-d.notifyStarted
	if !d.notifyOK.Load() {
		return
	}
	d.registerCategoriesNow()
}

// registerCategoriesNow registers them without waiting: startNotifications
// calls it once the service started.
func (d *desktop) registerCategoriesNow() {
	switch runtime.GOOS {
	case "darwin":
		d.categoriesOK.Store(core.RegisterNativeCategories(d.lang()))
	case "windows":
		ok := true
		for _, c := range core.AnswerCategories(d.lang()) {
			cat := notifications.NotificationCategory{ID: c.ID}
			for _, a := range c.Actions {
				cat.Actions = append(cat.Actions, notifications.NotificationAction{ID: a.ID, Title: a.Title})
			}
			if err := d.notifier.RegisterNotificationCategory(cat); err != nil {
				log.Printf("notifications: category: %v", core.ErrKind(err))
				ok = false
			}
		}
		// A done notification's reply field, with no other button.
		rc := core.ReplyCategoryIn(d.lang())
		if err := d.notifier.RegisterNotificationCategory(notifications.NotificationCategory{ID: rc.ID,
			HasReplyField: true, ReplyPlaceholder: rc.Placeholder, ReplyButtonTitle: rc.Button}); err != nil {
			log.Printf("notifications: category: %v", core.ErrKind(err))
			ok = false
		}
		d.categoriesOK.Store(ok)
	}
}

// buttonsShown reports that a notification shows buttons now.
func (d *desktop) buttonsShown() bool {
	if runtime.GOOS == "linux" {
		return d.dbusNotes.Load() != nil
	}
	return d.categoriesOK.Load()
}

// removeNotification takes notification id away once its answer went:
// macOS and Linux can, Windows cannot (Wails has no way to).
func (d *desktop) removeNotification(id string) {
	switch runtime.GOOS {
	case "linux":
		if n := d.dbusNotes.Load(); n != nil {
			n.Remove(id)
		}
	case "darwin":
		if !d.notifierOff() {
			_ = d.notifier.RemoveNotification(id)
		}
	}
}

// errNotifierOff is notify's error once the notifications did not start.
var errNotifierOff = errors.New("the notification service did not start")

// notifierOff reports that no call may reach the notifier: on macOS, when
// the notifications did not start. A binary outside an app bundle has no
// notification center, and asking for it raises an exception that ends the
// app. Elsewhere a call only returns an error.
func (d *desktop) notifierOff() bool {
	return currentOS == "darwin" && !d.notifyOK.Load()
}

// notify shows n natively: on Windows on the toast thread (see osThread),
// elsewhere on the main thread; on Linux a notification with buttons, and
// every later one of its pane, through the app's own D-Bus client, which
// escapes the body itself.
func (d *desktop) notify(n core.Notification) error {
	<-d.notifyStarted
	if d.notifierOff() {
		// startNotifications told the user already.
		return errNotifierOff
	}
	if dn := d.dbusNotes.Load(); dn != nil && (n.Category != "" || dn.Handles(n.ID)) {
		err := dn.Send(n)
		if err != nil {
			d.warnNotify(err)
		}
		return err
	}
	opts := notifications.NotificationOptions{ID: n.ID, Title: n.Title, Body: daemonBody(n.Body), Data: map[string]any{"link": n.Link}}
	send := func() error { return sendNotification(d.notifier, opts) }
	if n.Category != "" {
		// Data holds the link and the token alone: never the question's
		// promptId or an option's number.
		opts.CategoryID = n.Category
		opts.Data["token"] = n.Token
		send = func() error { return d.notifier.SendNotificationWithActions(opts) }
	}
	var err error
	if d.toasts != nil {
		err = d.toasts.run(send)
	} else {
		err = onMainThreadErr(send)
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
	msg := d.tr("notify.cannot", err.Error())
	if runtime.GOOS == "linux" {
		msg = d.tr("notify.noService")
	}
	d.app.Dialog.Warning().SetTitle(d.tr("notify.title")).SetMessage(msg).Show()
}

// quiet reports a window of the app on screen and focused: the page shows
// its own banner then.
func (d *desktop) quiet() bool { return d.anyWindowInFront() }

// open brings the main window forward on link, a notification's. A link
// to a pane's Chat also tells the page (heldReplyEvent, no data) to ask for
// the pane's kept reply and focus its composer.
func (d *desktop) open(link string) {
	if !core.ValidLink(link) {
		link = "/"
	}
	chat := strings.HasSuffix(link, core.ChatLinkSuffix)
	w := d.mainWebview()
	// The pane replaces the startup page: the target, once reached, does
	// not send the window on to "/".
	d.replaceMain(func() {
		if w == nil {
			return
		}
		d.wins.shown()
		application.InvokeAsync(func() {
			w.Show()
			w.UnMinimise()
			w.Focus()
			w.ExecJS("location.assign(" + jsString(link) + ")")
			if chat {
				w.ExecJS(heldReplyScript(core.AppOrigin()))
			}
		})
	})
}

// heldReplyEvent is the page event that asks for the kept reply of the
// pane on screen (HELD_REPLY_EVENT in
// pwa/src/hooks/use-desktop-held-reply.ts): it carries no data.
const heldReplyEvent = "termote-desktop-held-reply"

// heldReplyScript dispatches heldReplyEvent only on the app's own origin,
// as nextWaitingScript.
func heldReplyScript(origin string) string {
	return "if(location.protocol+'//'+location.host===" + jsString(origin) + "){window.dispatchEvent(new Event(" +
		jsString(heldReplyEvent) + "))}"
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
