package core

import (
	"errors"
	"sync"
)

// Packaged reports, once per process, whether this copy runs from an MSIX
// package (the Microsoft Store's). Such a copy never updates itself, since
// its update is the Store's, and keeps its own data apart from a zip or
// setup install. Tests replace it.
var Packaged = sync.OnceValue(packageIdentity)

// errStore is why a packaged copy does not update itself.
var errStore = errors.New("installed from the Microsoft Store, which updates it")

// storeConfigName is a packaged copy's own config folder: a name no zip or
// setup install uses, so the package never opens their files and locks.
const storeConfigName = "termote-desktop-store"

// webviewDataName is a packaged copy's WebView2 data folder, inside its own
// config folder.
const webviewDataName = "webview2"
