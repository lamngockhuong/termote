package main

import (
	"context"
	"errors"
	"log"
	"runtime"

	"github.com/lamngockhuong/termote/desktop/internal/core"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/dock"
)

// The count on the app's icon (core.Badge, posted by the page to
// /desktop/badge): Wails' dock service on macOS (the dock's badge) and
// Windows (an overlay on the taskbar button), a Unity LauncherEntry on Linux,
// where Wails' service shows nothing.

// iconBadge shows a count through the OS's own way.
type iconBadge struct {
	dock     *dock.DockService
	launcher *core.LauncherEntry
	started  chan struct{}
	err      error
}

func newIconBadge() *iconBadge {
	b := &iconBadge{started: make(chan struct{})}
	if runtime.GOOS == "linux" {
		b.launcher = core.NewLauncherEntry(core.LinuxDesktopID)
		close(b.started)
	} else {
		b.dock = dock.New()
	}
	return b
}

// start starts the dock service by hand, as startNotifications does the
// notifications': registered as a service, it would be bound for the page to
// call. Its startup runs on the main thread, where Windows' taskbar object is
// made and then used.
func (b *iconBadge) start() {
	if b.dock == nil {
		return
	}
	defer close(b.started)
	b.err = application.InvokeSyncWithError(func() error {
		return b.dock.ServiceStartup(context.Background(), application.ServiceOptions{})
	})
	if b.err != nil {
		log.Printf("badge: %v", core.ErrKind(b.err))
	}
}

// show shows n on the icon, or clears it at 0. Never on the main thread:
// macOS's badge waits for the main queue.
func (b *iconBadge) show(n int) error {
	<-b.started
	switch {
	case b.launcher != nil:
		return b.launcher.Set(n)
	case b.err != nil:
		return errors.New("the dock service did not start")
	case n <= 0:
		return b.dock.RemoveBadge()
	}
	return b.dock.SetBadge(core.BadgeLabel(n))
}
