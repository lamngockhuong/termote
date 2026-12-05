// The desktop app's page (see desktop.ts): what it changes in the window
// before anything else runs (src/desktop-init.ts, main.tsx's first import).
//
// The app's proxy refuses any request without the secret the app's Go side
// puts into this frame once the Wails runtime has loaded: it sets
// window.__termoteDesktopToken and dispatches TOKEN_EVENT, again for each
// page. A sandboxed frame never gets it. Every request to the app itself
// (fetch, XMLHttpRequest) carries it as TOKEN_HEADER, waiting for it when
// it is not there yet. A link or window.open to another host opens in the
// system browser. The webview opens no window of the app itself: the app's
// Go side does, when the page asks (desktop-windows.ts). The page's title
// goes to Go as well, which shows it on the window (installTitle).

import {
  EXTERNAL_SCHEMES,
  isAppURL,
  openExternal,
  wailsRuntime,
} from './desktop'

export const TOKEN_HEADER = 'X-Termote-Desktop'
export const TOKEN_EVENT = 'termote-desktop-token'

type TokenWindow = Window & { __termoteDesktopToken?: unknown }

let token = ''
let waiting: ((t: string) => void)[] = []

// Takes the token the app put on the window, and removes it from there
function takeToken(win: TokenWindow) {
  const t = win.__termoteDesktopToken
  if (typeof t !== 'string' || !t) return
  delete win.__termoteDesktopToken
  token = t
  const wake = waiting
  waiting = []
  for (const w of wake) w(t)
}

function whenToken(): Promise<string> {
  if (token) return Promise.resolve(token)
  return new Promise((resolve) => waiting.push(resolve))
}

export function resetDesktopNetForTest() {
  token = ''
  waiting = []
}

function requestURL(input: RequestInfo | URL, base: string): URL {
  if (input instanceof URL) return input
  return new URL(typeof input === 'string' ? input : input.url, base)
}

function installFetch(win: Window) {
  const orig = win.fetch.bind(win)
  win.fetch = async (input: RequestInfo | URL, init?: RequestInit) => {
    if (!isAppURL(requestURL(input, win.location.href), win.location))
      return orig(input, init)
    const t = await whenToken()
    const headers = new Headers(
      init?.headers ?? (input instanceof Request ? input.headers : undefined),
    )
    headers.set(TOKEN_HEADER, t)
    return orig(input, { ...init, headers })
  }
}

function installXHR(win: Window & typeof globalThis) {
  const proto = win.XMLHttpRequest.prototype
  const open = proto.open
  const send = proto.send as (this: XMLHttpRequest, body?: unknown) => void
  const toApp = new WeakSet<XMLHttpRequest>()
  proto.open = function (
    this: XMLHttpRequest,
    method: string,
    url: string | URL,
    ...rest: unknown[]
  ) {
    if (isAppURL(new URL(url, win.location.href), win.location)) toApp.add(this)
    else toApp.delete(this)
    return (open as (...a: unknown[]) => void).call(this, method, url, ...rest)
  } as typeof proto.open
  proto.send = function (this: XMLHttpRequest, body?: unknown) {
    if (!toApp.has(this)) return send.call(this, body)
    if (token) {
      this.setRequestHeader(TOKEN_HEADER, token)
      return send.call(this, body)
    }
    whenToken().then((t) => {
      this.setRequestHeader(TOKEN_HEADER, t)
      send.call(this, body)
    })
  }
}

// Targets that keep a link in this window
const SAME_WINDOW = new Set(['', '_self', '_top', '_parent'])

// A link the webview must not follow itself, whatever handles the click
// later: one of another scheme than a web page or a mail (the window would
// leave the app), or one of the app opening a new window (WebView2 would open
// a window of its own that the app does not serve). The app opens no window:
// window.open answers null too.
function blockedLink(a: HTMLAnchorElement, loc: Location): boolean {
  const url = new URL(a.href, loc.href)
  if (!isAppURL(url, loc)) return !EXTERNAL_SCHEMES.has(url.protocol)
  return !SAME_WINDOW.has(a.target.toLowerCase()) && !a.hasAttribute('download')
}

// A click on a link to another host: the system browser opens it
function installLinks(win: Window & typeof globalThis) {
  // In the capture phase, so that a handler stopping the click on its way
  // up cannot let the webview follow such a link
  const onCapture = (e: MouseEvent) => {
    if (e.button > 1) return
    const a = (e.target as Element | null)?.closest?.('a[href]')
    if (a instanceof win.HTMLAnchorElement && blockedLink(a, win.location))
      e.preventDefault()
  }
  win.addEventListener('click', onCapture, true)
  win.addEventListener('auxclick', onCapture, true)
  const onClick = (e: MouseEvent) => {
    // The main and the middle button: the right one opens a menu
    if (e.defaultPrevented || e.button > 1) return
    const a = (e.target as Element | null)?.closest?.('a[href]')
    if (!(a instanceof win.HTMLAnchorElement)) return
    if (openExternal(new URL(a.href, win.location.href), win.location))
      e.preventDefault()
  }
  win.addEventListener('click', onClick)
  // The middle button
  win.addEventListener('auxclick', onClick)
  win.open = (url?: string | URL) => {
    if (url !== undefined)
      openExternal(new URL(url, win.location.href), win.location)
    return null
  }
}

export const TITLE_PATH = '/desktop/title'
// How long the title stays the same before it is sent: the waiting mark and
// count change fast
const TITLE_SETTLE_MS = 250
// The title Go keeps at most, in characters
const MAX_TITLE = 128

// Tells the app's Go side the page's title, each time it settles on another
// one, wherever the app set document.title: Go shows it on this window.
// A failure is dropped; the next change sends again.
function installTitle(win: Window & typeof globalThis) {
  const doc = win.document
  if (!doc?.head || typeof win.MutationObserver !== 'function') return
  let sent: string | undefined
  let timer: ReturnType<typeof setTimeout> | undefined
  const send = () => {
    timer = undefined
    const title = Array.from(doc.title).slice(0, MAX_TITLE).join('')
    if (title === sent) return
    sent = title
    win
      .fetch(TITLE_PATH, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ title }),
      })
      .catch(() => {})
  }
  new win.MutationObserver(() => {
    if (timer !== undefined) clearTimeout(timer)
    timer = setTimeout(send, TITLE_SETTLE_MS)
  }).observe(doc.head, { childList: true, subtree: true, characterData: true })
  send()
}

export function installDesktop(win: Window & typeof globalThis) {
  const tokenWin = win as TokenWindow & typeof globalThis
  win.addEventListener(TOKEN_EVENT, () => takeToken(tokenWin))
  takeToken(tokenWin)
  installFetch(win)
  installXHR(win)
  installLinks(win)
  installTitle(win)
  // The app's Go side sends the token once the runtime is ready
  wailsRuntime().catch(() => {})
}
