import { afterEach, describe, expect, it, vi } from 'vitest'
import { resetWailsRuntimeForTest } from './desktop'
import {
  KIND_BINARY,
  KIND_CLOSE,
  KIND_OPEN,
  KIND_READY,
  KIND_TEXT,
  OPEN,
  openTermTransport,
  STREAM_NAME,
  StreamTransport,
} from './term-transport'

const streams: FakeStream[] = []

vi.mock('@wailsio/runtime', () => ({
  Stream: (name: string) => {
    const s = new FakeStream()
    s.name = name
    streams.push(s)
    return s
  },
}))

// A Wails Stream: what the page sent, and the Go side's frames to deliver
class FakeStream {
  name = ''
  binaryType = 'blob'
  onopen: ((ev: Event) => void) | null = null
  onmessage: ((ev: MessageEvent) => void) | null = null
  onclose: ((ev: CloseEvent) => void) | null = null
  onerror: ((ev: Event) => void) | null = null
  sent: Uint8Array[] = []
  closed = false
  send(data: Uint8Array) {
    this.sent.push(data)
  }
  close() {
    this.closed = true
  }
  deliver(kind: number, body: Uint8Array | string = new Uint8Array()) {
    const bytes =
      typeof body === 'string' ? new TextEncoder().encode(body) : body
    const frame = new Uint8Array(bytes.length + 1)
    frame[0] = kind
    frame.set(bytes, 1)
    this.onmessage?.(new MessageEvent('message', { data: frame.buffer }))
  }
  // The sent frames as [kind, text of the body]
  frames() {
    return this.sent.map((f) => [f[0], new TextDecoder().decode(f.subarray(1))])
  }
}

// A transport over a fake stream, opened and READY
async function openTransport(target = '/api/mux/stream?token=t&pane=%251') {
  const stream = new FakeStream()
  const t = new StreamTransport(target, async () => stream)
  await Promise.resolve()
  await Promise.resolve()
  stream.onopen?.(new Event('open'))
  return { t, stream }
}

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllEnvs()
  vi.unstubAllGlobals()
  vi.useRealTimers()
  resetWailsRuntimeForTest()
  streams.length = 0
})

describe('StreamTransport', () => {
  it('sends the target first, then opens on READY', async () => {
    const { t, stream } = await openTransport(
      '/api/machines/0123456789abcdef/mux/stream?token=x',
    )
    expect(stream.binaryType).toBe('arraybuffer')
    expect(stream.frames()).toEqual([
      [KIND_OPEN, '/api/machines/0123456789abcdef/mux/stream?token=x'],
    ])
    const onopen = vi.fn()
    t.onopen = onopen
    expect(t.readyState).toBe(0)
    stream.deliver(KIND_READY)
    expect(t.readyState).toBe(OPEN)
    expect(onopen).toHaveBeenCalledOnce()
  })

  it('opens without a listener', async () => {
    const { t, stream } = await openTransport()
    stream.deliver(KIND_READY)
    stream.deliver(KIND_BINARY, 'x')
    stream.deliver(KIND_TEXT, '{}')
    stream.onerror?.(new Event('error'))
    expect(t.readyState).toBe(OPEN)
  })

  it('delivers output as an ArrayBuffer and control as text', async () => {
    const { t, stream } = await openTransport()
    const got: unknown[] = []
    t.onmessage = (ev) => got.push(ev.data)
    stream.deliver(KIND_READY)
    stream.deliver(KIND_BINARY, new Uint8Array([1, 2, 3]))
    stream.deliver(KIND_TEXT, '{"type":"exit"}')
    // An unknown kind is ignored
    stream.deliver(9, 'x')
    expect(got).toHaveLength(2)
    expect(new Uint8Array(got[0] as ArrayBuffer)).toEqual(
      new Uint8Array([1, 2, 3]),
    )
    expect(got[1]).toBe('{"type":"exit"}')
  })

  it('closes with the code and reason Go sends', async () => {
    const { t, stream } = await openTransport()
    const onclose = vi.fn()
    t.onclose = onclose
    stream.deliver(KIND_READY)
    stream.deliver(KIND_CLOSE, new Uint8Array([0x0f, 0xa1, 0x68, 0x69]))
    expect(t.readyState).toBe(3)
    expect(stream.closed).toBe(true)
    const ev = onclose.mock.calls[0][0] as CloseEvent
    expect([ev.code, ev.reason, ev.wasClean]).toEqual([4001, 'hi', false])
    // The stream's own close afterwards says nothing more
    stream.onclose?.(new CloseEvent('close', { code: 1000 }))
    expect(onclose).toHaveBeenCalledOnce()
  })

  it('closes with 1006 when Go sends no code, or the stream drops', async () => {
    const a = await openTransport()
    const onA = vi.fn()
    a.t.onclose = onA
    a.stream.deliver(KIND_CLOSE)
    expect((onA.mock.calls[0][0] as CloseEvent).code).toBe(1006)

    const b = await openTransport()
    const onB = vi.fn()
    b.t.onclose = onB
    b.stream.onclose?.(new CloseEvent('close'))
    expect((onB.mock.calls[0][0] as CloseEvent).code).toBe(1006)

    const c = await openTransport()
    c.stream.onclose?.(new CloseEvent('close', { code: 1000 }))
    expect(c.t.readyState).toBe(3)
  })

  it('reports a stream error', async () => {
    const { t, stream } = await openTransport()
    const onerror = vi.fn()
    t.onerror = onerror
    stream.onerror?.(new Event('error'))
    expect(onerror).toHaveBeenCalledOnce()
  })

  it('closes with 1006 when no stream opens', async () => {
    const t = new StreamTransport('/x', () => Promise.reject(new Error('no')))
    const onclose = vi.fn()
    t.onclose = onclose
    await vi.waitFor(() => expect(onclose).toHaveBeenCalledOnce())
    expect((onclose.mock.calls[0][0] as CloseEvent).code).toBe(1006)
  })

  it('closes a stream that opens after the transport closed', async () => {
    const stream = new FakeStream()
    let open!: (s: FakeStream) => void
    const t = new StreamTransport('/x', () => new Promise((r) => (open = r)))
    t.close()
    open(stream)
    await vi.waitFor(() => expect(stream.closed).toBe(true))
    expect(stream.onopen).toBeNull()
  })

  it('sends input of one animation frame as one frame', async () => {
    const frames: FrameRequestCallback[] = []
    vi.stubGlobal('requestAnimationFrame', (cb: FrameRequestCallback) =>
      frames.push(cb),
    )
    const { t, stream } = await openTransport()
    stream.deliver(KIND_READY)
    stream.sent = []
    const buf = new Uint8Array([97])
    t.send(buf)
    // The caller's buffer is copied
    buf[0] = 0
    t.send(new Uint8Array([98, 99]))
    expect(stream.sent).toHaveLength(0)
    expect(frames).toHaveLength(1)
    frames[0](0)
    expect(stream.frames()).toEqual([[KIND_BINARY, 'abc']])
    // Nothing waits: a frame with no input sends nothing
    frames[0](0)
    expect(stream.sent).toHaveLength(1)
  })

  it('sends waiting input before a control frame', async () => {
    const cancel = vi.fn()
    vi.stubGlobal('requestAnimationFrame', () => 7)
    vi.stubGlobal('cancelAnimationFrame', cancel)
    const { t, stream } = await openTransport()
    stream.deliver(KIND_READY)
    stream.sent = []
    t.send(new Uint8Array([97]))
    t.send('{"type":"resize"}')
    expect(cancel).toHaveBeenCalledWith(7)
    expect(stream.frames()).toEqual([
      [KIND_BINARY, 'a'],
      [KIND_TEXT, '{"type":"resize"}'],
    ])
  })

  it('flushes at once in a hidden page', async () => {
    vi.useFakeTimers()
    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden')
    const stream = new FakeStream()
    const t = new StreamTransport('/x', async () => stream)
    await vi.advanceTimersByTimeAsync(0)
    stream.onopen?.(new Event('open'))
    stream.deliver(KIND_READY)
    stream.sent = []
    t.send(new Uint8Array([97]))
    t.send(new Uint8Array([98]))
    expect(stream.sent).toHaveLength(0)
    await vi.advanceTimersByTimeAsync(0)
    expect(stream.frames()).toEqual([[KIND_BINARY, 'ab']])
    // A control frame cancels the timer of waiting input
    t.send(new Uint8Array([99]))
    t.send('{}')
    await vi.advanceTimersByTimeAsync(10)
    expect(stream.frames().slice(1)).toEqual([
      [KIND_BINARY, 'c'],
      [KIND_TEXT, '{}'],
    ])
  })

  it('sends waiting input on close, and closes cleanly', async () => {
    vi.stubGlobal('requestAnimationFrame', () => 1)
    vi.stubGlobal('cancelAnimationFrame', () => {})
    const { t, stream } = await openTransport()
    stream.deliver(KIND_READY)
    stream.sent = []
    const onclose = vi.fn()
    t.onclose = onclose
    t.send(new Uint8Array([97]))
    t.close()
    expect(stream.frames()).toEqual([[KIND_BINARY, 'a']])
    expect(stream.closed).toBe(true)
    const ev = onclose.mock.calls[0][0] as CloseEvent
    expect([ev.code, ev.wasClean]).toEqual([1000, true])
    // Closed: no more sends, no second close
    t.send(new Uint8Array([98]))
    t.send('{}')
    t.close()
    expect(stream.sent).toHaveLength(1)
    expect(onclose).toHaveBeenCalledOnce()
  })

  it('drops input waiting when the stream drops', async () => {
    const cancel = vi.fn()
    vi.stubGlobal('requestAnimationFrame', () => 3)
    vi.stubGlobal('cancelAnimationFrame', cancel)
    const { t, stream } = await openTransport()
    stream.deliver(KIND_READY)
    t.send(new Uint8Array([97]))
    stream.onclose?.(new CloseEvent('close', { code: 1006 }))
    expect(cancel).toHaveBeenCalledWith(3)
  })

  it('sends nothing before it opens', async () => {
    const { t, stream } = await openTransport()
    t.send(new Uint8Array([97]))
    t.send('{}')
    expect(stream.sent).toHaveLength(1)
    // Closing before a stream came: nothing to close yet
    const early = new StreamTransport('/x', () => new Promise(() => {}))
    early.close()
    expect(early.readyState).toBe(3)
  })
})

describe('openTermTransport', () => {
  it('is a WebSocket in the browser', () => {
    const ws = vi.fn()
    vi.stubGlobal('WebSocket', ws)
    openTermTransport('ws://h/api/mux/stream?token=t')
    expect(ws).toHaveBeenCalledWith('ws://h/api/mux/stream?token=t')
  })

  it('is a Wails Stream in the desktop app, given the path and query', async () => {
    vi.stubEnv('MODE', 'desktop')
    const t = openTermTransport(
      'ws://wails.localhost/api/mux/stream?token=t&pane=%251',
    )
    expect(t).toBeInstanceOf(StreamTransport)
    await vi.waitFor(() => expect(streams).toHaveLength(1))
    const s = streams[0]
    expect(s.name).toBe(STREAM_NAME)
    s.onopen?.(new Event('open'))
    expect(s.frames()).toEqual([
      [KIND_OPEN, '/api/mux/stream?token=t&pane=%251'],
    ])
  })
})
