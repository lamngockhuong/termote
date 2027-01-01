package core

import (
	_ "embed"
	"html"
	"strings"
	"unicode/utf8"
)

// pageLogo is the Termote owl and wordmark of
// assets/branding/termote/logo/horizontal-lockup.svg without its tagline:
// paths only, filled with currentColor, its eyes and beak taking the page's
// background (.eye), so it reads in both themes. pagePolicy loads no image,
// so the page carries it inline.
//
//go:embed page-logo.svg
var pageLogoFile string

// pageLogo is pageLogoFile without the file's final newline.
var pageLogo = strings.TrimSpace(pageLogoFile)

// rowState is how a page row shows its step.
type rowState int

const (
	// rowWaiting: not started yet, or stopped (a grey ring).
	rowWaiting rowState = iota
	// rowRunning: going on now (a spinner).
	rowRunning
	// rowDone: done and well (a green dot).
	rowDone
	// rowFailed: failed, or what keeps the app from going on (a red dot).
	rowFailed
)

// class is the row's CSS class for its state.
func (s rowState) class() string {
	switch s {
	case rowRunning:
		return "running"
	case rowDone:
		return "done"
	case rowFailed:
		return "failed"
	}
	return "waiting"
}

// pageRowDetailMax is the most characters a row's detail shows.
const pageRowDetailMax = 64

// pageRow is one line of a page's status card: Name, then Detail in a
// lighter colour, Status on the right. Every field is text: pageShell
// escapes it as it writes it, and cuts Detail at pageRowDetailMax
// characters.
type pageRow struct {
	Name, Detail, Status string
	State                rowState
}

// pageShellStyle is the full-window pages' CSS. The background is the
// PWA's --tm-bg (pwa/index.html) in each theme, so going between one of
// these pages and the PWA keeps its colour. .late is the way out of a page
// that goes on by itself: hidden (from the keyboard and screen readers too)
// with its space kept, then shown after 5 seconds, under reduced motion too,
// as nothing moves.
const pageShellStyle = `:root{color-scheme:dark;--bg:#1a1a1d;--fg:#e4e4e7;--muted:#a1a1aa;--card:#232326;--line:#34343a;` +
	`--code:#2a2a2e;--link:#7cc4ff;--ok:#22c55e;--bad:#ef4444;--idle:#71717a;--track:#52525b}` +
	`@media (prefers-color-scheme:light){:root{color-scheme:light;--bg:#f7f7f8;--fg:#1f1f23;--muted:#62626b;--card:#fff;` +
	`--line:#e4e4e7;--code:#ececef;--link:#0a58ca;--ok:#16a34a;--bad:#dc2626;--idle:#a1a1aa;--track:#d4d4d8}}` +
	`body{font:15px/1.5 system-ui,sans-serif;margin:0;display:grid;place-items:center;min-height:100vh;background:var(--bg);color:var(--fg)}` +
	`main{box-sizing:border-box;width:100%;max-width:40rem;padding:2rem}` +
	`.logo{display:block;height:2.75rem;width:auto;margin:0 auto 1.5rem;color:var(--fg)}.logo .eye{fill:var(--bg)}` +
	`h1{font-size:1.25rem;font-weight:600;line-height:1.35;text-align:center;margin:0 0 1.25rem}` +
	`.rows{list-style:none;margin:0 0 1.25rem;padding:0;background:var(--card);border:1px solid var(--line);border-radius:10px}` +
	`.rows li{display:flex;align-items:center;gap:.6rem;padding:.7rem 1rem}.rows li+li{border-top:1px solid var(--line)}` +
	`.dot{flex:none;box-sizing:border-box;width:.75rem;height:.75rem;border-radius:50%}` +
	`.waiting .dot{border:2px solid var(--idle)}.done .dot{background:var(--ok)}.failed .dot{background:var(--bad)}` +
	`.running .dot{border:2px solid var(--track);border-top-color:var(--link);border-right-color:var(--link);animation:spin .8s linear infinite}` +
	`.name{flex:none;font-weight:500}.detail{flex:1;min-width:0;color:var(--muted);overflow:hidden;text-overflow:ellipsis;white-space:nowrap}` +
	`.status{flex:none;margin-left:auto;color:var(--muted);white-space:nowrap}.failed .status{color:var(--bad)}` +
	`@keyframes spin{to{transform:rotate(360deg)}}@media (prefers-reduced-motion:reduce){.running .dot{animation:none}}` +
	`code{background:var(--code);padding:.15rem .4rem;border-radius:4px}` +
	`pre{background:var(--code);padding:.75rem 1rem;border-radius:6px;white-space:pre-wrap;max-height:50vh;overflow:auto}` +
	`a{color:var(--link)}a.button{display:inline-block;padding:.4rem .9rem;border-radius:6px;background:#2563eb;color:#fff;text-decoration:none}` +
	`.late{text-align:center;visibility:hidden;animation:late 0s 5s forwards}@keyframes late{to{visibility:visible}}`

// pageMinimalStyle is the CSS of the short page that is no full window: the
// HTML preview's own page, inside the PWA's frame.
const pageMinimalStyle = `body{font:15px/1.5 system-ui,sans-serif;margin:0;display:grid;place-items:center;min-height:100vh;background:#111;color:#ddd}` +
	`main{max-width:40rem;padding:2rem}a{color:#7cc4ff}` +
	`@media (prefers-color-scheme:light){body{background:#fafafa;color:#222}a{color:#0a58ca}}`

// pageStart writes a page's head in lang with style, refresh naming the
// page it reloads to after seconds ("" for none; seconds "" for 1).
func pageStart(b *strings.Builder, lang, refresh, seconds, style string) {
	b.WriteString(`<!DOCTYPE html><html lang="` + html.EscapeString(lang) + `"><head><meta charset="utf-8">` +
		`<title>Termote</title>`)
	if refresh != "" {
		if seconds == "" {
			seconds = "1"
		}
		b.WriteString(`<meta http-equiv="refresh" content="` + html.EscapeString(seconds) + `;url=` + html.EscapeString(refresh) + `">`)
	}
	b.WriteString(`<style>` + style + `</style></head><body><main>`)
}

// pageShell is one of the app's full-window pages, in lang: the Termote
// logo, title, a card with rows when there are any, then body. refresh
// names the page it reloads to after seconds ("" for none; seconds "" for
// 1). title and rows are text, escaped here; body is trusted HTML, made
// only of constants and of what its maker escaped.
func pageShell(lang, refresh, seconds, title string, rows []pageRow, body string) string {
	var b strings.Builder
	pageStart(&b, lang, refresh, seconds, pageShellStyle)
	b.WriteString(pageLogo)
	b.WriteString(`<h1>` + html.EscapeString(title) + `</h1>`)
	if len(rows) > 0 {
		b.WriteString(`<ul class="rows">`)
		for _, r := range rows {
			writePageRow(&b, r)
		}
		b.WriteString(`</ul>`)
	}
	b.WriteString(body)
	b.WriteString(`</main></body></html>`)
	return b.String()
}

// writePageRow writes r, escaped.
func writePageRow(b *strings.Builder, r pageRow) {
	b.WriteString(`<li class="` + r.State.class() + `"><span class="dot" aria-hidden="true"></span><span class="name">` +
		html.EscapeString(r.Name) + `</span><span class="detail">` + html.EscapeString(cutText(r.Detail, pageRowDetailMax)) + `</span>`)
	if r.Status != "" {
		b.WriteString(`<span class="status">` + html.EscapeString(r.Status) + `</span>`)
	}
	b.WriteString(`</li>`)
}

// cutText is s cut to at most max characters, its end an ellipsis when
// cut.
func cutText(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max-1]) + "…"
}

// pageMinimal is a short page in lang holding body (trusted HTML, as
// pageShell's): no logo, no card. refresh and seconds are pageShell's.
func pageMinimal(lang, refresh, seconds, body string) string {
	var b strings.Builder
	pageStart(&b, lang, refresh, seconds, pageMinimalStyle)
	b.WriteString(body)
	b.WriteString(`</main></body></html>`)
	return b.String()
}

// serverRow is the "Termote server" row for target, in lang.
func serverRow(lang, target string, state rowState, status string) pageRow {
	return pageRow{Name: NativeText(lang, "row.server"), Detail: TargetName(lang, target), State: state, Status: status}
}

// HealthStarting stands for the health of a degraded server whose backend is
// being started, or is once a page opens ("starting" in /api/mux/health).
const HealthStarting = "starting"

// terminalsRow is the "Terminals" row for the server's health, in lang:
// backend and status as /api/mux/health answers them (HealthStarting for a
// backend on its way). It only tells that the server answered (ready), that
// its backend is starting, or that its health is degraded; never that a
// terminal runs, which the health of every backend does not check.
func terminalsRow(lang, backend, status string) pageRow {
	r := pageRow{Name: NativeText(lang, "row.terminals"), Detail: backend, State: rowDone, Status: NativeText(lang, "row.ready")}
	switch status {
	case HealthStarting:
		r.State, r.Status = rowRunning, NativeText(lang, "row.backendStarting")
	case healthDegraded:
		r.State, r.Status = rowFailed, NativeText(lang, "row.degraded")
	}
	return r
}
