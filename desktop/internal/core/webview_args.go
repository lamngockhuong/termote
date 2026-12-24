package core

import (
	"net/url"
	"strconv"
)

// WebView2BrowserArgs are the arguments every WebView2 of the app starts with.
//
// On Windows the page's origin is a plain http host that WebView2 hands to the
// app only while the window's WebResourceRequested handler answers. Wails
// 3.2.0 drops that handler as soon as a window starts to close
// (Chromium.ShuttingDown on WM_CLOSE) while the page still runs, and lets
// through a request it cannot read; WebView2 then sends the request to the
// network, where Chromium resolves *.localhost to the loopback. With the host
// unresolvable such a request fails, and an answered one never resolves it.
// macOS and Linux serve a custom scheme, which has no network route.
//
// A development build started with TERMOTE_DESKTOP_DEVTOOLS_PORT also opens
// Chromium's remote debugging on that port (devtoolsArgs), to measure or
// debug the running window from outside: Wails' WebView2 loader never reads
// WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS. A release build never does.
func WebView2BrowserArgs() []string {
	return append(browserArgsFor(appOrigin("windows")), devtoolsArgs()...)
}

// DevtoolsPortEnv names the port a development build opens remote
// debugging on (Windows).
const DevtoolsPortEnv = "TERMOTE_DESKTOP_DEVTOOLS_PORT"

// devtoolsArgsFor is the remote debugging argument for port: a number from
// 1024 to 65535, else none. Chromium listens on 127.0.0.1 only, and with no
// --remote-allow-origins it refuses a WebSocket that a web page opens (one
// that sends an Origin), so only a local program that is not a browser page
// connects.
func devtoolsArgsFor(port string) []string {
	n, err := strconv.Atoi(port)
	if err != nil || n < 1024 || n > 65535 {
		return nil
	}
	return []string{"--remote-debugging-port=" + strconv.Itoa(n)}
}

func browserArgsFor(origin string) []string {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" {
		return nil
	}
	return []string{`--host-resolver-rules="MAP ` + u.Hostname() + ` ~NOTFOUND"`}
}
