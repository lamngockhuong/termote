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
  UI_DEBUG_BODY_MAX,
  UI_DEBUG_FLUSH_MS,
  UI_DEBUG_SERVER_FAILURES,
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

  it('keeps on at its end when another tab extended it unseen', async () => {
    const until = turnUiDebugOn()
    const { result } = setup()
    // Another tab's extension, its storage event not seen yet
    localStorage.setItem(UI_DEBUG_KEY, String(until + 60_000))
    await act(async () => {
      await vi.advanceTimersByTimeAsync(until - Date.now())
    })
    expect(result.current.until).toBe(until + 60_000)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(60_000)
    })
    expect(result.current.until).toBe(0)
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

  it('counts what it had no room for, or the server refused as it is', async () => {
    const { result } = setup()
    act(() => result.current.turnOn())
    await flush()
    fetchMock.mockResolvedValueOnce(answer(400, { code: 'bad_ui_debug' }))
    act(() => window.dispatchEvent(new Event('orientationchange')))
    await flush()
    sent = []
    // The refused entry is told by the next one, which is among the 5
    // oldest of 205 with no room: 6 lost so far
    act(() => {
      for (let i = 0; i < 205; i++)
        window.dispatchEvent(new Event('orientationchange'))
    })
    for (let i = 0; i < 4; i++) await flush()
    expect(sent[0].entries).toHaveLength(50)
    expect(sent.flatMap((b) => b.entries)).toHaveLength(200)
    act(() => window.dispatchEvent(new Event('orientationchange')))
    await flush()
    const told = sent
      .flatMap((b) => b.entries)
      .reduce((n, e) => n + (e.m.dropped ?? 0), 0)
    expect(told).toBe(6)
    // Nothing queued: nothing sent
    sent = []
    await flush()
    expect(sent).toEqual([])
  })

  it('sends a batch again that was rate limited, lost on the way or not written', async () => {
    const { result } = setup()
    fetchMock.mockResolvedValueOnce(answer(429, { code: 'rate_limited' }))
    fetchMock.mockRejectedValueOnce(new TypeError('network'))
    fetchMock.mockResolvedValueOnce(
      answer(500, { code: 'ui_debug_write_failed' }),
    )
    act(() => result.current.turnOn())
    for (let i = 0; i < 4; i++) await flush()
    // Three tries, then the same two entries went through
    expect(fetchMock).toHaveBeenCalledTimes(4)
    expect(sent).toHaveLength(1)
    expect(sent.at(-1)?.entries.map((e) => e.ev)).toEqual(['on', 'snapshot'])
    expect(sent.at(-1)?.entries.some((e) => e.m.dropped)).toBe(false)
    expect(result.current.until).toBeGreaterThan(0)
  })

  it('drops the oldest when a batch sent again finds the queue full', async () => {
    const { result } = setup()
    act(() => result.current.turnOn())
    await flush()
    sent = []
    act(() => {
      for (let i = 0; i < 200; i++)
        window.dispatchEvent(new Event('orientationchange'))
    })
    // 60 more come while the batch is on its way, which then fails
    fetchMock.mockImplementationOnce(async () => {
      for (let i = 0; i < 60; i++)
        window.dispatchEvent(new Event('orientationchange'))
      throw new TypeError('network')
    })
    await flush()
    // The queue holds 200 again: 60 had no room, told by the next entry
    for (let i = 0; i < 4; i++) await flush()
    expect(sent.flatMap((b) => b.entries)).toHaveLength(200)
    act(() => window.dispatchEvent(new Event('orientationchange')))
    await flush()
    const entries = sent.flatMap((b) => b.entries)
    expect(entries).toHaveLength(201)
    expect(entries.reduce((n, e) => n + (e.m.dropped ?? 0), 0)).toBe(60)
  })

  it('turns off after server errors in a row, and says why', async () => {
    const fail = async (_u: string, init: RequestInit) => {
      sent.push(JSON.parse(init.body as string))
      return answer(500, { code: 'ui_debug_write_failed', error: 'x' })
    }
    fetchMock.mockImplementation(fail)
    const onRefused = vi.fn()
    const { result } = setup(onRefused)
    act(() => result.current.turnOn())
    for (let i = 0; i < UI_DEBUG_SERVER_FAILURES - 1; i++) await flush()
    // One that goes through starts the count again
    fetchMock.mockResolvedValueOnce(answer(200, { ok: true }))
    await flush()
    const failOnce = async () => {
      act(() => window.dispatchEvent(new Event('orientationchange')))
      await flush()
    }
    for (let i = 0; i < UI_DEBUG_SERVER_FAILURES - 1; i++) await failOnce()
    expect(result.current.until).toBeGreaterThan(0)
    await failOnce()
    expect(result.current.until).toBe(0)
    expect(onRefused).toHaveBeenCalledWith(
      expect.objectContaining({ code: 'ui_debug_write_failed' }),
    )
  })

  it('stops sending the queue at turn-off when a batch fails', async () => {
    const { result } = setup()
    act(() => result.current.turnOn())
    await flush()
    sent = []
    fetchMock.mockRejectedValue(new TypeError('network'))
    await act(async () => {
      result.current.turnOff()
      await vi.advanceTimersByTimeAsync(0)
    })
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it('keeps each request within the body limit', async () => {
    const { result } = setup()
    act(() => result.current.turnOn())
    await flush()
    sent = []
    const big = '\u{1F600}'.repeat(400)
    act(() => {
      for (let i = 0; i < 50; i++)
        window.dispatchEvent(
          new ErrorEvent('error', { message: big, filename: big }),
        )
    })
    for (let i = 0; i < 4; i++) await flush()
    const bytes = sent.map(
      (b) => new TextEncoder().encode(JSON.stringify(b)).length,
    )
    expect(sent[0].entries.length).toBeLessThan(50)
    expect(Math.max(...bytes)).toBeLessThanOrEqual(UI_DEBUG_BODY_MAX)
    expect(sent.flatMap((b) => b.entries)).toHaveLength(50)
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
