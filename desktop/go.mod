module github.com/lamngockhuong/termote/desktop

go 1.26.11

toolchain go1.27.5

require (
	github.com/Microsoft/go-winio v0.6.4
	github.com/coder/websocket v1.8.17
	github.com/godbus/dbus/v5 v5.2.4
	github.com/hashicorp/yamux v0.1.2
	github.com/wailsapp/wails/v3 v3.2.0
	golang.org/x/sys v0.51.0
	rsc.io/qr v0.2.0
)

require (
	git.sr.ht/~jackmordaunt/go-toast/v2 v2.0.3 // indirect
	github.com/ebitengine/purego v0.11.3 // indirect
	github.com/go-ole/go-ole v1.3.0 // indirect
	golang.org/x/image v0.49.0 // indirect
	golang.org/x/term v0.49.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)

// Temporary: Wails v3.2.0 plus commits on a fork. One enables the CDP Network
// domain with both response buffer limits at 0 for Windows request
// cancellation, so the WebView2 renderer no longer keeps a copy of every
// response body (wailsapp/wails#6688). One, from wailsapp/wails#6547, makes a
// Windows punctuation key match the accelerator written with its character
// (CmdOrCtrl+=, CmdOrCtrl+-). Two make a Linux digit or punctuation key match
// at all and consumes a matched key instead of letting it reach the page too
// (an issue to open on wailsapp/wails). One logs why a Windows tray menu
// does not open, at Warn, and traces the right click at Debug, every message
// starting with "tray" (its PR on wailsapp/wails is still to come, once the
// lines have caught a tray menu that stopped opening). One makes no Windows
// tray popup before the tray's window exists, so a menu set early still opens
// (wailsapp/wails#6726, its PR #6727). One gives Windows menu rows command
// IDs no other build has, so a stale command runs no row, and takes each
// build's IDs in one block, so a radio group's IDs stay consecutive
// (wailsapp/wails#6728). One writes a character above U+FFFF of a Windows
// toast as a character reference, since go-ole's NewHString counts runes, not
// UTF-16 units, and a toast with an emoji was refused (wailsapp/wails#6637).
// Drop each commit once a Wails release has its fix,
// and this replace with the last; TestWailsKeepsNoResponseBodies,
// TestWailsMatchesAppKeys, TestWailsTrayLinesReachTheLog,
// TestWailsTrayMenuWaitsForTheTrayWindow,
// TestWailsMenuCommandIDsNeverRestart and TestWailsToastKeepsEmoji check the
// Wails source the build links.
replace github.com/wailsapp/wails/v3 => github.com/lamngockhuong/wails/v3 v3.2.1-0.20261230104248-01781eb89589
