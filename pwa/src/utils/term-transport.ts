// What carries a terminal stream (use-term-socket.ts): a WebSocket in the
// browser; in the desktop app (desktop.ts), whose webview cannot open one to
// its own scheme, a Wails Stream to the app's Go side, which opens the
// WebSocket to the server and relays it.
//
// The Stream named STREAM_NAME carries frames that start with a kind byte:
//   page → Go: OPEN + the stream's path and query (the first frame, once),
//              BINARY + terminal input, TEXT + UTF-8 JSON control
//   Go → page: READY once the server's stream is open, BINARY + output,
//              TEXT + UTF-8 JSON control, CLOSE + code (2 bytes, big
//              endian) + UTF-8 reason
// Input sent within one animation frame goes as one frame: on WebView2 each
// frame is an HTTP request of its own.

import { wailsRuntime } from './desktop'

export const STREAM_NAME = 'termote-term'

export const KIND_BINARY = 0
export const KIND_TEXT = 1
export const KIND_OPEN = 2
export const KIND_READY = 3
export const KIND_CLOSE = 4

// The readyState values, the same as WebSocket's
export const OPEN = 1
const CONNECTING = 0
const CLOSING = 2
const CLOSED = 3

// The part of a WebSocket the terminal uses
export interface TermTransport {
  readonly readyState: number
  binaryType: BinaryType
  onopen: ((ev: Event) => void) | null
  onmessage: ((ev: MessageEvent) => void) | null
  onclose: ((ev: CloseEvent) => void) | null
  onerror: ((ev: Event) => void) | null
  send(data: string | Uint8Array<ArrayBuffer>): void
  close(): void
}

// The part of a Wails Stream this uses
interface WailsStream {
  binaryType: string
  onopen: ((ev: Event) => void) | null
  onmessage: ((ev: MessageEvent) => void) | null
  onclose: ((ev: CloseEvent) => void) | null
  onerror: ((ev: Event) => void) | null
  send(data: Uint8Array<ArrayBuffer>): void
  close(): void
}

const encoder = new TextEncoder()
const decoder = new TextDecoder()

function framed(kind: number, body: Uint8Array): Uint8Array<ArrayBuffer> {
  const out = new Uint8Array(body.length + 1)
  out[0] = kind
  out.set(body, 1)
  return out
}

export class StreamTransport implements TermTransport {
  readyState = CONNECTING
  binaryType: BinaryType = 'arraybuffer'
  onopen: ((ev: Event) => void) | null = null
  onmessage: ((ev: MessageEvent) => void) | null = null
  onclose: ((ev: CloseEvent) => void) | null = null
  onerror: ((ev: Event) => void) | null = null
  private stream: WailsStream | null = null
  // Input waiting for the next animation frame
  private input: Uint8Array[] = []
  // Cancels the flush scheduled for that input
  private cancelFlush: (() => void) | null = null

  // target: the stream's path and query, as the server takes them
  constructor(
    target: string,
    open: () => Promise<WailsStream> = async () =>
      (await wailsRuntime()).Stream(STREAM_NAME) as WailsStream,
  ) {
    open().then(
      (s) => {
        if (this.readyState === CLOSED) {
          s.close()
          return
        }
        this.stream = s
        s.binaryType = 'arraybuffer'
        s.onopen = () => s.send(framed(KIND_OPEN, encoder.encode(target)))
        s.onmessage = (ev) => this.receive(new Uint8Array(ev.data))
        s.onerror = () => this.onerror?.(new Event('error'))
        s.onclose = (ev) => this.finish(ev.code || 1006, ev.reason)
      },
      () => this.finish(1006, ''),
    )
  }

  private receive(frame: Uint8Array) {
    const body = frame.subarray(1)
    switch (frame[0]) {
      case KIND_READY:
        this.readyState = OPEN
        this.onopen?.(new Event('open'))
        return
      case KIND_BINARY:
        // A buffer of exactly the output
        this.onmessage?.(
          new MessageEvent('message', { data: body.slice().buffer }),
        )
        return
      case KIND_TEXT:
        this.onmessage?.(
          new MessageEvent('message', { data: decoder.decode(body) }),
        )
        return
      case KIND_CLOSE: {
        const code = body.length >= 2 ? (body[0] << 8) | body[1] : 1006
        this.finish(code, decoder.decode(body.subarray(2)))
        this.stream?.close()
        return
      }
    }
  }

  private finish(code: number, reason: string) {
    if (this.readyState === CLOSED) return
    this.dropInput()
    this.readyState = CLOSED
    this.onclose?.(
      new CloseEvent('close', { code, reason, wasClean: code === 1000 }),
    )
  }

  private dropInput() {
    this.cancelFlush?.()
    this.cancelFlush = null
    this.input = []
  }

  // At the next animation frame; a hidden page has none, so at once there
  private scheduleFlush() {
    if (document.visibilityState === 'hidden') {
      const timer = setTimeout(this.flush, 0)
      this.cancelFlush = () => clearTimeout(timer)
      return
    }
    const frame = requestAnimationFrame(this.flush)
    this.cancelFlush = () => cancelAnimationFrame(frame)
  }

  // Sends the input waiting now, before a frame that must follow it
  private flushNow() {
    this.cancelFlush?.()
    this.flush()
  }

  private flush = () => {
    this.cancelFlush = null
    const parts = this.input
    this.input = []
    if (parts.length === 0 || !this.stream) return
    let size = 0
    for (const p of parts) size += p.length
    const out = new Uint8Array(size + 1)
    out[0] = KIND_BINARY
    let at = 1
    for (const p of parts) {
      out.set(p, at)
      at += p.length
    }
    this.stream.send(out)
  }

  send(data: string | Uint8Array<ArrayBuffer>) {
    if (this.readyState !== OPEN || !this.stream) return
    if (typeof data === 'string') {
      // A control frame keeps its place after the input sent before it
      this.flushNow()
      this.stream.send(framed(KIND_TEXT, encoder.encode(data)))
      return
    }
    // A copy: the caller may reuse its buffer
    this.input.push(data.slice())
    if (!this.cancelFlush) this.scheduleFlush()
  }

  close() {
    if (this.readyState === CLOSED) return
    this.flushNow()
    this.readyState = CLOSING
    this.stream?.close()
    this.finish(1000, '')
  }
}

// Opens the terminal stream at url (streamURL in use-term-socket.ts). MODE
// stays inline, as in desktop.ts: the web build then keeps no Stream.
export function openTermTransport(url: string): TermTransport {
  if (import.meta.env.MODE !== 'desktop') return new WebSocket(url)
  const u = new URL(url)
  return new StreamTransport(u.pathname + u.search)
}
