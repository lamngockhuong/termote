package core

import "net/url"

// WebView2BrowserArgs are the arguments every WebView2 of the app starts with.
//
// On Windows the page's origin is a plain http host that WebView2 hands to the
// app only while the window's WebResourceRequested handler answers. Wails
// 3.1.0 drops that handler as soon as a window starts to close
// (Chromium.ShuttingDown on WM_CLOSE) while the page still runs, and lets
// through a request it cannot read; WebView2 then sends the request to the
// network, where Chromium resolves *.localhost to the loopback. With the host
// unresolvable such a request fails, and an answered one never resolves it.
// macOS and Linux serve a custom scheme, which has no network route.
func WebView2BrowserArgs() []string { return browserArgsFor(appOrigin("windows")) }

func browserArgsFor(origin string) []string {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" {
		return nil
	}
	return []string{`--host-resolver-rules="MAP ` + u.Hostname() + ` ~NOTFOUND"`}
}
