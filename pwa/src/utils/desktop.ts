// The desktop app's build (`vite build --mode desktop`, pwa/dist-desktop):
// the page runs in a Wails webview on a custom scheme, its requests go
// through the app's proxy and its terminal through Wails Streams. Vite
// replaces MODE at build time, so the web build keeps none of what this
// gates, and never imports the Wails runtime.

type WailsRuntime = typeof import('@wailsio/runtime')

export function isDesktop(): boolean {
  return import.meta.env.MODE === 'desktop'
}

let runtime: Promise<WailsRuntime> | undefined

// The Wails runtime, imported once. The condition stays inline: it is what
// lets the web build drop the import.
export function wailsRuntime(): Promise<WailsRuntime> {
  if (import.meta.env.MODE !== 'desktop')
    return Promise.reject(new Error('not the desktop app'))
  runtime ??= import('@wailsio/runtime')
  return runtime
}

export function resetWailsRuntimeForTest() {
  runtime = undefined
}

// Whether url is this app's own page or route. Compared by scheme and host:
// a custom scheme's origin (wails://localhost) is "null" to URL.
export function isAppURL(
  url: URL,
  loc: Pick<Location, 'protocol' | 'host'> = window.location,
): boolean {
  return url.protocol === loc.protocol && url.host === loc.host
}

// What the system browser may be asked to open: a web page or a mail, never
// a file or another app's scheme
const EXTERNAL_SCHEMES = new Set(['http:', 'https:', 'mailto:'])

// Termote's page in the Microsoft Store app, the one address of another
// scheme the system may be asked to open. The desktop app's Go side allows
// this exact string too (storePageURL in runtime_filter.go).
export const STORE_PAGE_URL = 'ms-windows-store://pdp/?productid=9PC93GBDGRX7'

export function isExternalURL(url: URL): boolean {
  return EXTERNAL_SCHEMES.has(url.protocol) || url.href === STORE_PAGE_URL
}

// Opens url in the system browser (the Store's page in the Store) when it is
// a web page of another host: true when it was handed over.
export function openExternal(
  url: URL,
  loc: Pick<Location, 'protocol' | 'host'> = window.location,
): boolean {
  if (isAppURL(url, loc) || !isExternalURL(url)) return false
  wailsRuntime()
    .then((rt) => rt.Browser.OpenURL(url.href))
    .catch(() => {})
  return true
}
