package main

import (
	"errors"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lamngockhuong/termote/desktop/internal/core"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// startNotifications returns once the service started, and a notification
// sent after it reaches the notifier: registering the button categories at
// startup never waits for the startup it is part of. Linux only: there the
// categories need no OS call, while Windows writes them to the registry and
// macOS asks the user to allow notifications.
func TestStartNotificationsReturnsAndNotifySends(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("registering categories here touches the OS (registry, authorization prompt)")
	}
	origMain, origDBus := onMainThreadErr, newDBusNotifier
	t.Cleanup(func() { onMainThreadErr, newDBusNotifier = origMain, origDBus })
	var calls atomic.Int32
	// The service's startup and each send: counted, not run (no app).
	onMainThreadErr = func(func() error) error {
		calls.Add(1)
		return nil
	}
	newDBusNotifier = func(string) (*core.DBusNotifier, error) {
		return nil, errors.New("no session bus in the test")
	}
	d := &desktop{notifier: notifications.New(), notifyStarted: make(chan struct{})}

	started := make(chan struct{})
	go func() {
		d.startNotifications()
		close(started)
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("startNotifications did not return: it waits on its own notifyStarted")
	}
	if !d.notifyOK.Load() {
		t.Fatal("notifyOK not set after a startup without error")
	}

	sent := make(chan error, 1)
	go func() { sent <- d.notify(core.Notification{ID: "n1", Title: "Agent finished", Link: "/"}) }()
	select {
	case err := <-sent:
		if err != nil {
			t.Fatalf("notify: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("notify still waits for the notifications' startup")
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("main thread calls = %d, want 2 (startup, send)", got)
	}
}

// A notification Wails shows is given the body its daemon must be given; the
// title, which no daemon reads as markup, stays.
func TestNotifyGivesWailsTheDaemonsBody(t *testing.T) {
	origMain, origBody, origSend := onMainThreadErr, daemonBody, sendNotification
	t.Cleanup(func() { onMainThreadErr, daemonBody, sendNotification = origMain, origBody, origSend })
	onMainThreadErr = func(fn func() error) error { return fn() }
	daemonBody = func(s string) string { return "for the daemon: " + s }
	var got notifications.NotificationOptions
	sendNotification = func(_ *notifications.NotificationService, o notifications.NotificationOptions) error {
		got = o
		return nil
	}
	d := &desktop{notifyStarted: make(chan struct{})}
	d.notifyOK.Store(true)
	close(d.notifyStarted)
	if err := d.notify(core.Notification{ID: "n1", Title: "a & b", Body: "x <b>", Link: "/"}); err != nil {
		t.Fatal(err)
	}
	if got.Body != "for the daemon: x <b>" || got.Title != "a & b" || got.ID != "n1" {
		t.Fatalf("%+v", got)
	}
}

// The category registration a page language change starts on a goroutine
// of its own waits until the startup ended, and does nothing when it failed.
func TestRegisterCategoriesWaitsForStartup(t *testing.T) {
	d := &desktop{notifyStarted: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		d.registerCategories()
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("registerCategories returned before the startup ended")
	case <-time.After(50 * time.Millisecond):
	}
	close(d.notifyStarted)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("registerCategories did not return after the startup ended")
	}
	if d.categoriesOK.Load() {
		t.Fatal("categories registered although the startup failed")
	}
}

// Once the startup failed on macOS (a binary outside an app bundle), nothing
// reaches the notifier, whose calls would end the app, and the user is not
// warned again; elsewhere a send is still tried.
func TestFailedStartupKeepsCallsFromTheNotifier(t *testing.T) {
	origMain, origOS := onMainThreadErr, currentOS
	t.Cleanup(func() { onMainThreadErr, currentOS = origMain, origOS })
	for _, tc := range []struct {
		os    string
		sends int32
	}{{"darwin", 0}, {"linux", 2}, {"windows", 2}} {
		t.Run(tc.os, func(t *testing.T) {
			currentOS = tc.os
			var calls atomic.Int32
			startErr := errors.New("notifications require a valid bundle identifier")
			// The startup and each send: counted, not run.
			onMainThreadErr = func(func() error) error {
				if calls.Add(1) == 1 {
					return startErr
				}
				return nil
			}
			// No notifier and no app: a call to the one, or a warning
			// (the startup's own counts as shown), would panic.
			d := &desktop{notifyStarted: make(chan struct{})}
			d.warnedNotify.Store(true)
			d.startNotifications()
			d.warnedNotify.Store(false)

			for _, n := range []core.Notification{
				{ID: "n1", Title: "Agent finished", Link: "/"},
				{ID: "n2", Title: "Agent needs you", Link: "/", Category: "c", Token: "t"},
			} {
				if err := d.notify(n); (err != nil) != (tc.sends == 0) {
					t.Errorf("notify %s: %v", n.ID, err)
				}
			}
			if got := calls.Load() - 1; got != tc.sends {
				t.Errorf("sends = %d, want %d", got, tc.sends)
			}
			d.registerCategories()
			if d.categoriesOK.Load() {
				t.Error("categories registered although the startup failed")
			}
			if tc.os == "darwin" {
				d.removeNotification("n1")
			}
		})
	}
}
