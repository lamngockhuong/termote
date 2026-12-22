// What the UI debug mode measures: numbers the browser reports about the
// page's size and position, never anything the page shows.

export type UiDebugNumbers = Partial<Record<UiDebugNumberKey, number>>
export type UiDebugStrings = Partial<Record<UiDebugStringKey, string>>

export type UiDebugNumberKey =
  | 'innerW'
  | 'innerH'
  | 'outerH'
  | 'clientH'
  | 'vvW'
  | 'vvH'
  | 'vvTop'
  | 'vvPageTop'
  | 'scrollY'
  | 'scrollH'
  | 'screenW'
  | 'screenH'
  | 'dpr'
  | 'dvh'
  | 'svh'
  | 'lvh'
  | 'vh'
  | 'pct'
  | 'bodyTop'
  | 'bodyH'
  | 'rootTop'
  | 'rootH'
  | 'frameTop'
  | 'frameH'
  | 'kbH'
  | 'line'
  | 'col'
  | 'dropped'

// The most characters the server takes for each string (client_debug.go)
export const UI_DEBUG_STRING_MAX = {
  mode: 30,
  field: 40,
  msg: 300,
  src: 300,
  dir: 100,
  blocked: 200,
  ua: 300,
} as const

export type UiDebugStringKey = keyof typeof UI_DEBUG_STRING_MAX

// The heights a fixed element of each of these resolves to
const PROBE_HEIGHTS = {
  dvh: '100dvh',
  svh: '100svh',
  lvh: '100lvh',
  vh: '100vh',
  pct: '100%',
} as const

let probe: HTMLDivElement | null = null

function probeElement(): HTMLDivElement {
  if (probe?.isConnected) return probe
  probe = document.createElement('div')
  probe.setAttribute('aria-hidden', 'true')
  probe.dataset.uiDebugProbe = ''
  for (const [key, height] of Object.entries(PROBE_HEIGHTS)) {
    const el = document.createElement('div')
    el.dataset.unit = key
    Object.assign(el.style, {
      position: 'fixed',
      top: '0',
      left: '0',
      width: '0',
      height,
      visibility: 'hidden',
      pointerEvents: 'none',
    })
    probe.appendChild(el)
  }
  document.body.appendChild(probe)
  return probe
}

// Removes the probe once the mode is off.
export function removeUiDebugProbe() {
  probe?.remove()
  probe = null
}

function rect(
  m: UiDebugNumbers,
  el: Element | null,
  top: UiDebugNumberKey,
  height: UiDebugNumberKey,
) {
  if (!el) return
  const r = el.getBoundingClientRect()
  m[top] = r.top
  m[height] = r.height
}

// How the page was opened: installed (standalone, fullscreen, minimal-ui,
// window-controls-overlay) or in a browser tab.
export function displayMode(): string {
  for (const mode of [
    'window-controls-overlay',
    'fullscreen',
    'standalone',
    'minimal-ui',
  ]) {
    if (window.matchMedia(`(display-mode: ${mode})`).matches) return mode
  }
  return 'browser'
}

// The page's measurements now.
export function measureLayout(): UiDebugNumbers {
  const vv = window.visualViewport
  const doc = document.documentElement
  const m: UiDebugNumbers = {
    innerW: window.innerWidth,
    innerH: window.innerHeight,
    outerH: window.outerHeight,
    clientH: doc.clientHeight,
    scrollY: window.scrollY,
    scrollH: doc.scrollHeight,
    screenW: window.screen.width,
    screenH: window.screen.height,
    dpr: window.devicePixelRatio,
  }
  if (vv) {
    m.vvW = vv.width
    m.vvH = vv.height
    m.vvTop = vv.offsetTop
    m.vvPageTop = vv.pageTop
  }
  for (const el of probeElement().children) {
    const key = (el as HTMLElement).dataset.unit as keyof typeof PROBE_HEIGHTS
    m[key] = el.getBoundingClientRect().height
  }
  rect(m, document.body, 'bodyTop', 'bodyH')
  rect(m, document.getElementById('root'), 'rootTop', 'rootH')
  rect(m, document.querySelector('[data-app-frame]'), 'frameTop', 'frameH')
  return m
}

// A string cut to what the server takes for its key.
export function clip(key: UiDebugStringKey, s: string): string {
  return Array.from(s).slice(0, UI_DEBUG_STRING_MAX[key]).join('')
}

// A script's address without its query or fragment, which could carry a
// token; a value that is no URL is kept as it is.
export function sourceOf(url: string): string {
  try {
    const u = new URL(url)
    return u.origin + u.pathname
  } catch {
    return url
  }
}

// How much of an error's message messageOf reads: far more than the 300
// characters sent, and short enough that a message of thousands of slashes
// cannot keep the page busy (each // starts another scan).
export const UI_DEBUG_MESSAGE_SCAN = 2000

// An error's message with the query and fragment of every URL in it taken
// out, as a script's address is: a message built from a request could
// carry a token. A URL cut at the end loses what is left of its query too.
export function messageOf(s: string): string {
  return s
    .slice(0, UI_DEBUG_MESSAGE_SCAN)
    .replace(
      /((?:\b[a-z][a-z0-9+.-]*:)?\/\/[^\s?#'"<>]*)[?#][^\s'"<>]*/gi,
      '$1',
    )
}

// What a Content-Security-Policy report blocked: a URL's origin only, or
// the keyword (inline, eval).
export function blockedOf(uri: string): string {
  try {
    return new URL(uri).origin
  } catch {
    return uri
  }
}

// What kind of field has the focus: its tag (and an input's type), or
// "terminal" for the terminal's own text area; '' for anything else.
export function fieldKind(el: EventTarget | null): string {
  if (!(el instanceof HTMLElement)) return ''
  if (el.classList.contains('xterm-helper-textarea')) return 'terminal'
  if (el instanceof HTMLInputElement) return `input:${el.type}`
  if (el instanceof HTMLTextAreaElement) return 'textarea'
  if (el.isContentEditable) return 'editable'
  return ''
}
