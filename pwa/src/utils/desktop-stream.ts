// Desktop spike only (branch spike/desktop-wails, never merged): the terminal
// stream over Wails Streams, since the webview's asset server refuses a
// WebSocket. The object looks enough like a WebSocket for use-term-socket.
//
// Wire (both ways, one Wails frame each): the first byte is the kind.
//   page → Go: 0x02 + the stream's path and query (first frame only),
//              0x00 + binary input, 0x01 + UTF-8 text (JSON control)
//   Go → page: 0x03 open, 0x00 + binary output, 0x01 + UTF-8 text,
//              0x04 + close code (2 bytes, big endian) + reason

const K_BIN = 0
const K_TEXT = 1
const K_URL = 2
const K_OPEN = 3
const K_CLOSE = 4

export function isDesktopShell(): boolean {
  return (
    window.location.protocol === 'wails:' ||
    window.location.hostname === 'wails.localhost'
  )
}

type WailsSocketLike = {
  readyState: number
  binaryType: string
  send(data: ArrayBufferLike | ArrayBufferView | string): void
  close(code?: number, reason?: string): void
  onopen: ((ev: Event) => void) | null
  onmessage: ((ev: MessageEvent) => void) | null
  onclose: ((ev: CloseEvent) => void) | null
  onerror: ((ev: Event) => void) | null
}

// The runtime the asset server serves; never bundled.
const RUNTIME = '/wails/runtime.js'

const enc = new TextEncoder()
const dec = new TextDecoder()

function framed(kind: number, body: Uint8Array): Uint8Array {
  const out = new Uint8Array(body.length + 1)
  out[0] = kind
  out.set(body, 1)
  return out
}

export class DesktopStream {
  static readonly CONNECTING = 0
  static readonly OPEN = 1
  static readonly CLOSING = 2
  static readonly CLOSED = 3
  readyState = 0
  binaryType = 'arraybuffer'
  bufferedAmount = 0
  onopen: ((ev: Event) => void) | null = null
  onmessage: ((ev: MessageEvent) => void) | null = null
  onclose: ((ev: CloseEvent) => void) | null = null
  onerror: ((ev: Event) => void) | null = null
  private s: WailsSocketLike | null = null
  private closedLocally = false

  constructor(url: string) {
    const u = new URL(url)
    const target = u.pathname + u.search
    import(/* @vite-ignore */ RUNTIME)
      .then((rt: { Stream: (name: string) => WailsSocketLike }) => {
        if (this.closedLocally) return
        const s = rt.Stream('term')
        this.s = s
        s.binaryType = 'arraybuffer'
        s.onopen = () => s.send(framed(K_URL, enc.encode(target)))
        s.onmessage = (ev) => this.frame(new Uint8Array(ev.data as ArrayBuffer))
        s.onerror = () => this.onerror?.(new Event('error'))
        s.onclose = (ev) => this.finish(ev.code || 1006, ev.reason || '')
      })
      .catch(() => this.finish(1006, 'no wails runtime'))
  }

  private frame(b: Uint8Array) {
    if (b.length === 0) return
    const body = b.subarray(1)
    switch (b[0]) {
      case K_OPEN:
        this.readyState = 1
        this.onopen?.(new Event('open'))
        return
      case K_BIN:
        // A copy: the handler keeps an ArrayBuffer of exactly the output
        this.onmessage?.(
          new MessageEvent('message', { data: body.slice().buffer }),
        )
        return
      case K_TEXT:
        this.onmessage?.(
          new MessageEvent('message', { data: dec.decode(body) }),
        )
        return
      case K_CLOSE: {
        const code = body.length >= 2 ? (body[0] << 8) | body[1] : 1006
        this.finish(code, dec.decode(body.subarray(2)))
        this.s?.close()
        return
      }
    }
  }

  private finish(code: number, reason: string) {
    if (this.readyState === 3) return
    this.readyState = 3
    this.onclose?.(
      new CloseEvent('close', { code, reason, wasClean: code === 1000 }),
    )
  }

  send(data: string | ArrayBufferLike | ArrayBufferView) {
    if (this.readyState !== 1 || !this.s) return
    if (typeof data === 'string') {
      this.s.send(framed(K_TEXT, enc.encode(data)))
      return
    }
    const bytes = ArrayBuffer.isView(data)
      ? new Uint8Array(data.buffer, data.byteOffset, data.byteLength)
      : new Uint8Array(data)
    this.s.send(framed(K_BIN, bytes))
  }

  close() {
    this.closedLocally = true
    if (this.readyState === 3) return
    this.readyState = 2
    this.s?.close()
    this.finish(1000, '')
  }
}

// Desktop spike: the proxy refuses a request without the secret Go injects
// into this (main) frame once the Wails runtime has loaded; a sandboxed
// frame cannot read it. Every same-origin fetch waits for it.
let tokenReady: Promise<string> | null = null

export function installDesktopFetch() {
  if (tokenReady) return
  const w = window as unknown as { __termoteDesktopToken?: string }
  tokenReady = new Promise<string>((res) => {
    if (w.__termoteDesktopToken) return res(w.__termoteDesktopToken)
    addEventListener(
      'termote-desktop-token',
      () => res(w.__termoteDesktopToken ?? ''),
      { once: true },
    )
  })
  import(/* @vite-ignore */ RUNTIME).catch(() => {})
  const orig = window.fetch.bind(window)
  window.fetch = async (input: RequestInfo | URL, init: RequestInit = {}) => {
    const u = new URL(
      typeof input === 'string' || input instanceof URL ? input : input.url,
      location.href,
    )
    if (u.origin !== location.origin) return orig(input, init)
    const token = await tokenReady
    const headers = new Headers(
      init.headers ?? (input instanceof Request ? input.headers : undefined),
    )
    headers.set('X-Termote-Desktop', token ?? '')
    return orig(input, { ...init, headers })
  }
}
