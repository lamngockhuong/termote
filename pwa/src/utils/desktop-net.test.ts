import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { resetWailsRuntimeForTest } from './desktop'
import {
  installDesktop,
  resetDesktopNetForTest,
  TITLE_PATH,
  TOKEN_EVENT,
  TOKEN_HEADER,
} from './desktop-net'

const openURL = vi.fn()

vi.mock('@wailsio/runtime', () => ({
  Browser: { OpenURL: (url: string) => openURL(url) },
}))

// What an XMLHttpRequest of the fake window was asked
class FakeXHR {
  headers: Record<string, string> = {}
  sent: unknown[] = []
  url = ''
  open(_method: string, url: string | URL) {
    this.url = String(url)
  }
  setRequestHeader(name: string, value: string) {
    this.headers[name] = value
  }
  send(body?: unknown) {
    this.sent.push(body)
  }
}

type Listener = (e: unknown) => void

// The window installDesktop changes, on the app's custom scheme
function fakeWindow() {
  const listeners = new Map<string, Listener[]>()
  const fetch = vi.fn(
    async (_input: RequestInfo | URL, _init?: RequestInit) =>
      new Response('ok'),
  )
  const win = {
    location: {
      href: 'wails://localhost/?machine=x',
      protocol: 'wails:',
      host: 'localhost',
    },
    fetch,
    XMLHttpRequest: class extends FakeXHR {},
    HTMLAnchorElement: window.HTMLAnchorElement,
    open: vi.fn(),
    addEventListener(type: string, fn: Listener) {
      listeners.set(type, [...(listeners.get(type) ?? []), fn])
    },
    fire(type: string, e: unknown = {}) {
      for (const fn of listeners.get(type) ?? []) fn(e)
    },
  } as Record<string, unknown> & { __termoteDesktopToken?: unknown }
  installDesktop(win as unknown as Window & typeof globalThis)
  return {
    win: win as typeof win & {
      fetch: typeof window.fetch
      open: typeof window.open
      XMLHttpRequest: typeof FakeXHR
    },
    fetch,
    fire: win.fire as (type: string, e?: unknown) => void,
  }
}

function giveToken(w: ReturnType<typeof fakeWindow>, token: string) {
  w.win.__termoteDesktopToken = token
  w.fire(TOKEN_EVENT)
}

function sentHeaders(fetch: ReturnType<typeof fakeWindow>['fetch'], i = 0) {
  return new Headers(fetch.mock.calls[i][1]?.headers)
}

beforeEach(() => {
  vi.stubEnv('MODE', 'desktop')
})

afterEach(() => {
  vi.unstubAllEnvs()
  resetDesktopNetForTest()
  resetWailsRuntimeForTest()
  openURL.mockReset()
})

describe('the token', () => {
  it('is taken from the window and removed from it', async () => {
    const w = fakeWindow()
    giveToken(w, 'secret')
    expect(w.win.__termoteDesktopToken).toBeUndefined()
    await w.win.fetch('/api/mux/health')
    expect(sentHeaders(w.fetch).get(TOKEN_HEADER)).toBe('secret')
  })

  it('may be there before the module runs, and changes with each page', async () => {
    const listeners: Listener[] = []
    const sent = vi.fn(
      async (_u: unknown, _i?: RequestInit) => new Response(''),
    )
    const win = {
      __termoteDesktopToken: 'early',
      location: {
        href: 'wails://localhost/',
        protocol: 'wails:',
        host: 'localhost',
      },
      fetch: sent,
      XMLHttpRequest: class extends FakeXHR {},
      HTMLAnchorElement: window.HTMLAnchorElement,
      addEventListener: (_t: string, fn: Listener) => listeners.push(fn),
    } as unknown as Window &
      typeof globalThis & { __termoteDesktopToken?: unknown }
    installDesktop(win)
    await win.fetch('/a')
    win.__termoteDesktopToken = 'later'
    for (const fn of listeners) fn({})
    await win.fetch('/b')
    const tokens = sent.mock.calls.map((c) =>
      new Headers(c[1]?.headers).get(TOKEN_HEADER),
    )
    expect(tokens).toEqual(['early', 'later'])
  })

  it('ignores an event without a token', async () => {
    const w = fakeWindow()
    w.fire(TOKEN_EVENT)
    w.win.__termoteDesktopToken = 42
    w.fire(TOKEN_EVENT)
    let done = false
    void w.win.fetch('/api/mux/health').then(() => {
      done = true
    })
    await Promise.resolve()
    expect(done).toBe(false)
    giveToken(w, 't')
    await vi.waitFor(() => expect(done).toBe(true))
  })
})

describe('fetch', () => {
  it('waits for the token, then sends it to the app', async () => {
    const w = fakeWindow()
    const res = w.win.fetch('/api/mux/tabs', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
    })
    await Promise.resolve()
    expect(w.fetch).not.toHaveBeenCalled()
    giveToken(w, 'tok')
    await res
    const h = sentHeaders(w.fetch)
    expect(h.get(TOKEN_HEADER)).toBe('tok')
    expect(h.get('Content-Type')).toBe('application/json')
    expect(w.fetch.mock.calls[0][1]?.method).toBe('POST')
  })

  it("keeps a Request's own headers, and takes a URL", async () => {
    const w = fakeWindow()
    giveToken(w, 'tok')
    await w.win.fetch(
      new Request('http://x/', {
        headers: { 'X-A': '1' },
      }) as unknown as Request,
    )
    expect(w.fetch).toHaveBeenCalledTimes(1)
    // Another host: left alone
    expect(w.fetch.mock.calls[0][1]).toBeUndefined()
    await w.win.fetch(new URL('wails://localhost/api/mux/health'))
    expect(sentHeaders(w.fetch, 1).get(TOKEN_HEADER)).toBe('tok')
    const req = {
      url: 'wails://localhost/api/x',
      headers: new Headers({ 'X-A': '1' }),
    }
    Object.setPrototypeOf(req, Request.prototype)
    await w.win.fetch(req as Request)
    const h = sentHeaders(w.fetch, 2)
    expect([h.get('X-A'), h.get(TOKEN_HEADER)]).toEqual(['1', 'tok'])
  })

  it('sends nothing to another host', async () => {
    const w = fakeWindow()
    await w.win.fetch('https://api.github.com/repos', { headers: { A: 'b' } })
    expect(w.fetch.mock.calls[0][1]).toEqual({ headers: { A: 'b' } })
  })
})

describe('XMLHttpRequest', () => {
  it('sends the token to the app, waiting for it', async () => {
    const w = fakeWindow()
    const xhr = new w.win.XMLHttpRequest()
    xhr.open('POST', '/api/mux/panes/1/files/upload')
    xhr.send('body')
    expect(xhr.sent).toEqual([])
    giveToken(w, 'tok')
    await vi.waitFor(() => expect(xhr.sent).toEqual(['body']))
    expect(xhr.headers[TOKEN_HEADER]).toBe('tok')

    const again = new w.win.XMLHttpRequest()
    again.open('POST', new URL('wails://localhost/api/x'))
    again.send(null)
    expect(again.sent).toEqual([null])
    expect(again.headers[TOKEN_HEADER]).toBe('tok')
  })

  it('sends nothing to another host, even when reused', () => {
    const w = fakeWindow()
    giveToken(w, 'tok')
    const xhr = new w.win.XMLHttpRequest()
    xhr.open('GET', '/api/mux/health')
    xhr.open('GET', 'https://example.com/')
    xhr.send()
    expect(xhr.sent).toEqual([undefined])
    expect(xhr.headers).toEqual({})
  })
})

describe('links and windows', () => {
  function anchor(href: string) {
    const a = document.createElement('a')
    a.href = href
    const span = document.createElement('span')
    a.append(span)
    return { a, span }
  }

  function click(w: ReturnType<typeof fakeWindow>, target: unknown, more = {}) {
    const e = {
      button: 0,
      defaultPrevented: false,
      target,
      preventDefault: vi.fn(),
      ...more,
    }
    w.fire('click', e)
    return e
  }

  it('opens a link to another host in the system browser', async () => {
    const w = fakeWindow()
    const { span } = anchor('https://github.com/x')
    const e = click(w, span)
    expect(e.preventDefault).toHaveBeenCalled()
    await vi.waitFor(() =>
      expect(openURL).toHaveBeenCalledWith('https://github.com/x'),
    )
    // The middle button too
    const mid = {
      button: 1,
      defaultPrevented: false,
      target: span,
      preventDefault: vi.fn(),
    }
    w.fire('auxclick', mid)
    expect(mid.preventDefault).toHaveBeenCalled()
  })

  it("leaves the app's links, other buttons and clicks already handled", () => {
    const w = fakeWindow()
    const own = anchor('wails://localhost/#/s/x')
    expect(click(w, own.a).preventDefault).not.toHaveBeenCalled()
    const ext = anchor('https://github.com/x')
    expect(click(w, ext.a, { button: 2 }).preventDefault).not.toHaveBeenCalled()
    expect(
      click(w, ext.a, { defaultPrevented: true }).preventDefault,
    ).not.toHaveBeenCalled()
    expect(
      click(w, document.createElement('div')).preventDefault,
    ).not.toHaveBeenCalled()
    expect(click(w, null).preventDefault).not.toHaveBeenCalled()
    // An SVG link is no HTML anchor
    const svgA = document.createElementNS('http://www.w3.org/2000/svg', 'a')
    svgA.setAttribute('href', 'https://x')
    expect(click(w, svgA).preventDefault).not.toHaveBeenCalled()
  })

  it('never lets the webview open a window of the app or leave for another scheme', () => {
    const w = fakeWindow()
    const blank = anchor('wails://localhost/api/mux/x.png')
    blank.a.target = '_blank'
    expect(click(w, blank.span).preventDefault).toHaveBeenCalled()
    blank.a.target = 'other'
    expect(click(w, blank.a, { button: 1 }).preventDefault).toHaveBeenCalled()
    // Kept: the same window, a download, the right button
    blank.a.target = '_SELF'
    expect(click(w, blank.a).preventDefault).not.toHaveBeenCalled()
    blank.a.target = '_blank'
    expect(
      click(w, blank.a, { button: 2 }).preventDefault,
    ).not.toHaveBeenCalled()
    blank.a.setAttribute('download', '')
    expect(click(w, blank.a).preventDefault).not.toHaveBeenCalled()
    // Another scheme, even when a handler already took the click
    const file = anchor('file:///etc/passwd')
    expect(
      click(w, file.a, { defaultPrevented: true }).preventDefault,
    ).toHaveBeenCalled()
    expect(openURL).not.toHaveBeenCalled()
  })

  it('opens no window of its own, and sends another host to the browser', async () => {
    const w = fakeWindow()
    expect(w.win.open('/?solo=1#/s/x', '_blank')).toBeNull()
    expect(w.win.open()).toBeNull()
    expect(
      w.win.open(new URL('https://docs.example.com'), '_blank', 'noopener'),
    ).toBeNull()
    await vi.waitFor(() => expect(openURL).toHaveBeenCalledTimes(1))
    expect(openURL).toHaveBeenCalledWith('https://docs.example.com/')
  })
})

it('loads the runtime, so that the app sends the token', async () => {
  vi.unstubAllEnvs()
  // Outside the desktop app the runtime is refused, and nothing throws
  expect(() => fakeWindow()).not.toThrow()
  await Promise.resolve()
})

// The page's title goes to Go, which shows it on the window
describe('the title', () => {
  function titleWindow() {
    const fetch = vi.fn(
      async (_input: RequestInfo | URL, _init?: RequestInit) =>
        new Response(null, { status: 204 }),
    )
    const win = {
      location: {
        href: 'wails://localhost/',
        protocol: 'wails:',
        host: 'localhost',
      },
      document,
      MutationObserver: window.MutationObserver,
      fetch,
      XMLHttpRequest: class extends FakeXHR {},
      HTMLAnchorElement: window.HTMLAnchorElement,
      addEventListener() {},
      __termoteDesktopToken: 'secret',
    }
    installDesktop(win as unknown as Window & typeof globalThis)
    const titles = () =>
      fetch.mock.calls
        .filter(([u]) => u === TITLE_PATH)
        .map(([, init]) => {
          expect(new Headers(init?.headers).get('Content-Type')).toBe(
            'application/json',
          )
          expect(new Headers(init?.headers).get(TOKEN_HEADER)).toBe('secret')
          return (JSON.parse(String(init?.body)) as { title: string }).title
        })
    return { titles, fetch }
  }

  beforeEach(() => {
    vi.useFakeTimers()
    document.title = 'Termote'
  })
  afterEach(() => {
    vi.useRealTimers()
    document.title = ''
  })

  it('is sent once settled, again only when it changes', async () => {
    const { titles } = titleWindow()
    await vi.advanceTimersByTimeAsync(0)
    expect(titles()).toEqual(['Termote'])
    document.title = 'a · Termote'
    await vi.advanceTimersByTimeAsync(50)
    document.title = 'b · Termote'
    await vi.advanceTimersByTimeAsync(50)
    document.title = '● c · Termote'
    await vi.advanceTimersByTimeAsync(249)
    expect(titles()).toEqual(['Termote'])
    await vi.advanceTimersByTimeAsync(1)
    expect(titles()).toEqual(['Termote', '● c · Termote'])
    document.title = '● c · Termote'
    await vi.advanceTimersByTimeAsync(300)
    expect(titles()).toHaveLength(2)
  })

  it('drops a failed send; the next title is sent again', async () => {
    const { titles, fetch } = titleWindow()
    await vi.advanceTimersByTimeAsync(0)
    fetch.mockRejectedValueOnce(new TypeError('offline'))
    document.title = 'a · Termote'
    await vi.advanceTimersByTimeAsync(300)
    document.title = 'b · Termote'
    await vi.advanceTimersByTimeAsync(300)
    expect(titles()).toEqual(['Termote', 'a · Termote', 'b · Termote'])
  })

  it('is cut to what Go keeps', async () => {
    const { titles } = titleWindow()
    document.title = 'ắ'.repeat(300)
    await vi.advanceTimersByTimeAsync(300)
    expect(titles().at(-1)).toBe('ắ'.repeat(128))
  })

  it('is never sent on the web', async () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch')
    document.title = 'web · Termote'
    await vi.advanceTimersByTimeAsync(300)
    expect(
      fetchSpy.mock.calls.filter(([u]) => String(u).startsWith('/desktop/')),
    ).toEqual([])
    fetchSpy.mockRestore()
  })
})
