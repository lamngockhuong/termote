import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  turnUiDebugOn,
  UI_DEBUG_DURATION_MS,
  UI_DEBUG_KEY,
  UI_DEBUG_PAGE_ID,
} from '../utils/ui-debug'
import { removeUiDebugProbe } from '../utils/ui-debug-measure'
import {
  UI_DEBUG_FLUSH_MS,
  UI_DEBUG_THROTTLE_MS,
  useUiDebug,
} from './use-ui-debug'

interface Sent {
  page: string
  entries: {
    ev: string
    t: number
    m: Record<string, number>
    s?: Record<string, string>
  }[]
}

function answer(status: number, body: object = {}) {
  return new Response(JSON.stringify(body), { status })
}

describe('useUiDebug', () => {
  let sent: Sent[]
  let fetchMock: ReturnType<typeof vi.fn>
  const vv: Record<string, () => void> = {}

  beforeEach(() => {
    vi.useFakeTimers({ now: 1_000_000 })
    sent = []
    fetchMock = vi.fn(async (_url: string, init: RequestInit) => {
      sent.push(JSON.parse(init.body as string))
      return answer(200, { ok: true })
    })
    vi.stubGlobal('fetch', fetchMock)
    Object.defineProperty(window, 'visualViewport', {
      configurable: true,
      value: {
        width: 390,
        height: 664,
        offsetTop: 0,
        pageTop: 0,
        addEventListener: (k: string, f: () => void) => {
          vv[k] = f
        },
        removeEventListener: (k: string) => {
          delete vv[k]
        },
      },
    })
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
    Reflect.deleteProperty(window, 'visualViewport')
    removeUiDebugProbe()
  })

  const setup = (onRefused = vi.fn()) =>
    renderHook(
      (p: { keyboardVisible: boolean; keyboardHeight: number }) =>
        useUiDebug({ ...p, onRefused }),
      { initialProps: { keyboardVisible: false, keyboardHeight: 0 } },
    )

  const flush = async () => {
    await act(async () => {
      await vi.advanceTimersByTimeAsync(UI_DEBUG_FLUSH_MS)
    })
  }
  const events = () => sent.flatMap((b) => b.entries.map((e) => e.ev))

  it('sends nothing while off', async () => {
    const { result } = setup()
    expect(result.current.until).toBe(0)
    window.dispatchEvent(new Event('resize'))
    await flush()
    expect(fetchMock).not.toHaveBeenCalled()
    expect(vv).toEqual({})
  })

  it('turns on, sends what the page runs in, and the events', async () => {
    const { result, rerender } = setup()
    act(() => result.current.turnOn())
    expect(result.current.until).toBe(1_000_000 + UI_DEBUG_DURATION_MS)
    await flush()
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/mux/debug/ui',
      expect.objectContaining({ method: 'POST' }),
    )
    expect(sent[0].page).toBe(UI_DEBUG_PAGE_ID)
    expect(events()).toEqual(['on', 'snapshot'])
    expect(sent[0].entries[1].s).toEqual({
      ua: navigator.userAgent,
      mode: 'browser',
    })
    expect(sent[0].entries[1].m.vvH).toBe(664)

    sent = []
    // A burst of the same event: the first now, the last 200 ms later
    act(() => {
      vv.resize()
      vv.resize()
      vv.resize()
    })
    act(() => vi.advanceTimersByTime(UI_DEBUG_THROTTLE_MS))
    act(() => {
      vv.scroll()
      window.dispatchEvent(new Event('resize'))
      window.dispatchEvent(new Event('orientationchange'))
    })
    const input = document.createElement('input')
    document.body.appendChild(input)
    act(() => {
      input.dispatchEvent(new FocusEvent('focusin', { bubbles: true }))
      input.dispatchEvent(new FocusEvent('focusout', { bubbles: true }))
      document.body.dispatchEvent(new FocusEvent('focusin', { bubbles: true }))
    })
    input.remove()
    rerender({ keyboardVisible: true, keyboardHeight: 300 })
    rerender({ keyboardVisible: true, keyboardHeight: 310 })
    rerender({ keyboardVisible: false, keyboardHeight: 0 })
    await flush()
    expect(events()).toEqual([
      'vv-resize',
      'vv-resize',
      'vv-scroll',
      'resize',
      'orientation',
      'focus-in',
      'focus-out',
      'kb-shown',
      'kb-hidden',
    ])
    const all = sent.flatMap((b) => b.entries)
    expect(all[5].s).toEqual({ field: 'input:text' })
    expect(all[7].m.kbH).toBe(300)
  })

  it('reports errors, rejections and CSP violations, without page text', async () => {
    const { result } = setup()
    act(() => result.current.turnOn())
    await flush()
    sent = []
    act(() => {
      window.dispatchEvent(
        Object.assign(new Event('error'), {
          message: 'boom',
          filename: 'https://h.example/assets/a.js?v=1',
          lineno: 3,
          colno: 9,
        }),
      )
      window.dispatchEvent(new Event('error'))
      window.dispatchEvent(
        Object.assign(new Event('unhandledrejection'), {
          reason: new Error('nope https://h.example/x?token=1'),
        }),
      )
      window.dispatchEvent(
        Object.assign(new Event('unhandledrejection'), { reason: 42 }),
      )
      document.dispatchEvent(
        Object.assign(new Event('securitypolicyviolation'), {
          violatedDirective: 'script-src',
          blockedURI: 'https://cdn.example/x.js?k=1',
          sourceFile: 'https://h.example/index.html?q',
          lineNumber: 1,
          columnNumber: 2,
        }),
      )
      document.dispatchEvent(new Event('securitypolicyviolation'))
    })
    await flush()
    const all = sent.flatMap((b) => b.entries)
    expect(all.map((e) => [e.ev, e.s])).toEqual([
      ['error', { msg: 'boom', src: 'https://h.example/assets/a.js' }],
      ['error', { msg: '', src: '' }],
      ['rejection', { msg: 'nope https://h.example/x' }],
      ['rejection', { msg: '42' }],
      [
        'csp',
        {
          dir: 'script-src',
          blocked: 'https://cdn.example',
          src: 'https://h.example/index.html',
        },
      ],
      ['csp', { dir: '', blocked: '', src: '' }],
    ])
    expect(all[0].m).toMatchObject({ line: 3, col: 9 })
    expect(all[1].m).toMatchObject({ line: 0, col: 0 })
    expect(all[4].m).toMatchObject({ line: 1, col: 2 })
    expect(all[5].m).toMatchObject({ line: 0, col: 0 })
  })

  it('extends, and turns off with a last entry', async () => {
    const { result } = setup()
    act(() => result.current.turnOn())
    act(() => vi.advanceTimersByTime(60_000))
    act(() => result.current.turnOn())
    expect(result.current.until).toBe(1_060_000 + UI_DEBUG_DURATION_MS)
    // A trailing resize still waits when it turns off: never recorded
    act(() => {
      vv.resize()
      vv.resize()
    })
    await act(async () => {
      result.current.turnOff()
      await vi.advanceTimersByTimeAsync(0)
    })
    expect(result.current.until).toBe(0)
    expect(events()).toEqual(['on', 'snapshot', 'extend', 'vv-resize', 'off'])
    await act(async () => {
      await vi.advanceTimersByTimeAsync(UI_DEBUG_FLUSH_MS)
    })
    expect(events()).toHaveLength(5)
    expect(vv).toEqual({})
  })

  it('sends the whole queue when it turns off, a batch at a time', async () => {
    const { result } = setup()
    act(() => result.current.turnOn())
    await flush()
    sent = []
    act(() => {
      for (let i = 0; i < 120; i++)
        window.dispatchEvent(new Event('orientationchange'))
    })
    await act(async () => {
      result.current.turnOff()
      await vi.advanceTimersByTimeAsync(0)
    })
    expect(sent.map((b) => b.entries.length)).toEqual([50, 50, 21])
    expect(events().at(-1)).toBe('off')
  })

  it('records no keyboard change that happened while it was off', async () => {
    const { result, rerender } = setup()
    rerender({ keyboardVisible: true, keyboardHeight: 300 })
    act(() => result.current.turnOn())
    await flush()
    expect(events()).toEqual(['on', 'snapshot'])
  })

  it('ends on time, and follows another tab', async () => {
    turnUiDebugOn()
    const { result } = setup()
    expect(result.current.until).toBeGreaterThan(0)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(UI_DEBUG_DURATION_MS)
    })
    expect(result.current.until).toBe(0)
    expect(localStorage.getItem(UI_DEBUG_KEY)).toBeNull()

    localStorage.setItem(UI_DEBUG_KEY, String(Date.now() + 1000))
    act(() => {
      window.dispatchEvent(new StorageEvent('storage', { key: UI_DEBUG_KEY }))
    })
    expect(result.current.until).toBe(Date.now() + 1000)
  })

  it('turns off when the server refuses for good', async () => {
    fetchMock.mockResolvedValueOnce(
      answer(503, { code: 'client_debug_unavailable', error: 'x' }),
    )
    const onRefused = vi.fn()
    const { result } = setup(onRefused)
    act(() => result.current.turnOn())
    await flush()
    expect(result.current.until).toBe(0)
    expect(onRefused).toHaveBeenCalledWith(
      expect.objectContaining({ code: 'client_debug_unavailable' }),
    )
  })

  it('counts what it could not send, or had no room for', async () => {
    const { result } = setup()
    fetchMock.mockResolvedValueOnce(answer(429, { code: 'rate_limited' }))
    act(() => result.current.turnOn())
    await flush()
    act(() => window.dispatchEvent(new Event('orientationchange')))
    fetchMock.mockImplementationOnce(async (_u: string, init: RequestInit) => {
      sent.push(JSON.parse(init.body as string))
      throw new TypeError('network')
    })
    await flush()
    // The two lost at first are told in the entry that went out next
    expect(sent[0].entries[0].m.dropped).toBe(2)

    sent = []
    // The lost entry told of 2 more: 3 lost so far
    act(() => {
      for (let i = 0; i < 205; i++)
        window.dispatchEvent(new Event('orientationchange'))
    })
    for (let i = 0; i < 4; i++) await flush()
    expect(sent[0].entries).toHaveLength(50)
    expect(sent.flatMap((b) => b.entries)).toHaveLength(200)
    act(() => window.dispatchEvent(new Event('orientationchange')))
    await flush()
    // The 5 oldest had no room, the first of them telling of 3 more: each
    // count rides on the next entry recorded, and none is lost
    const told = sent
      .flatMap((b) => b.entries)
      .reduce((n, e) => n + (e.m.dropped ?? 0), 0)
    expect(told).toBe(8)
    // Nothing queued: nothing sent
    sent = []
    await flush()
    expect(sent).toEqual([])
  })

  it('listens without a visual viewport', async () => {
    Reflect.deleteProperty(window, 'visualViewport')
    const { result, unmount } = setup()
    act(() => result.current.turnOn())
    await flush()
    expect(sent[0].entries[1].m.vvH).toBeUndefined()
    unmount()
  })
})
