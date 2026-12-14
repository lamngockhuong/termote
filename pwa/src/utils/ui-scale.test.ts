import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  applyUiScale,
  resetUiScaleForTest,
  resolveUiScale,
  ZOOM_PATH,
} from './ui-scale'

afterEach(() => {
  resetUiScaleForTest()
  sessionStorage.clear()
  vi.unstubAllEnvs()
  vi.unstubAllGlobals()
})

describe('resolveUiScale', () => {
  it('keeps a size the app offers, else 100', () => {
    expect(resolveUiScale(90)).toBe(90)
    expect(resolveUiScale(125)).toBe(125)
    expect(resolveUiScale(95)).toBe(100)
    expect(resolveUiScale('90')).toBe(100)
    expect(resolveUiScale(undefined)).toBe(100)
  })
})

describe('applyUiScale', () => {
  it('asks the desktop app to zoom this window', async () => {
    vi.stubEnv('MODE', 'desktop')
    const fetch = vi.fn().mockResolvedValue(new Response(null, { status: 204 }))
    vi.stubGlobal('fetch', fetch)
    applyUiScale(80)
    await vi.waitFor(() => expect(fetch).toHaveBeenCalledTimes(1))
    expect(fetch).toHaveBeenCalledWith(ZOOM_PATH, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: '{"percent":80}',
    })
  })

  it('sends nothing at the default 100 until the window was zoomed', async () => {
    vi.stubEnv('MODE', 'desktop')
    const fetch = vi.fn().mockResolvedValue(new Response(null, { status: 204 }))
    vi.stubGlobal('fetch', fetch)
    applyUiScale(100)
    await new Promise((r) => setTimeout(r, 0))
    expect(fetch).not.toHaveBeenCalled()
    // Zoomed, then back to 100: that one is sent, a reload's too (the
    // storage remembers it, not only this page)
    applyUiScale(110)
    applyUiScale(100)
    resetUiScaleForTest()
    applyUiScale(100)
    await vi.waitFor(() => expect(fetch).toHaveBeenCalledTimes(3))
    expect(fetch.mock.calls.map((c) => c[1].body)).toEqual([
      '{"percent":110}',
      '{"percent":100}',
      '{"percent":100}',
    ])
  })

  it('sets a zoomed window back to 100 when the storage is blocked', async () => {
    vi.stubEnv('MODE', 'desktop')
    const fetch = vi.fn().mockResolvedValue(new Response(null, { status: 204 }))
    vi.stubGlobal('fetch', fetch)
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('blocked')
    })
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('blocked')
    })
    try {
      applyUiScale(90)
      applyUiScale(100)
      await vi.waitFor(() => expect(fetch).toHaveBeenCalledTimes(2))
      expect(fetch.mock.calls.map((c) => c[1].body)).toEqual([
        '{"percent":90}',
        '{"percent":100}',
      ])
      // A new page whose storage is blocked: nothing at 100
      resetUiScaleForTest()
      applyUiScale(100)
      await new Promise((r) => setTimeout(r, 0))
      expect(fetch).toHaveBeenCalledTimes(2)
    } finally {
      vi.restoreAllMocks()
    }
  })

  it('sends one size at a time, so the last one picked wins', async () => {
    vi.stubEnv('MODE', 'desktop')
    const done: (() => void)[] = []
    const fetch = vi.fn(
      () =>
        new Promise<Response>((r) =>
          done.push(() => r(new Response(null, { status: 204 }))),
        ),
    )
    vi.stubGlobal('fetch', fetch)
    applyUiScale(80)
    applyUiScale(100)
    await vi.waitFor(() => expect(fetch).toHaveBeenCalledTimes(1))
    // 100 waits until 80 was answered
    await new Promise((r) => setTimeout(r, 0))
    expect(fetch).toHaveBeenCalledTimes(1)
    done[0]()
    await vi.waitFor(() => expect(fetch).toHaveBeenCalledTimes(2))
    expect(fetch.mock.calls.map((c) => (c as unknown[])[1])).toMatchObject([
      { body: '{"percent":80}' },
      { body: '{"percent":100}' },
    ])
    done[1]()
  })

  it('drops a failed request: the page keeps its size', async () => {
    vi.stubEnv('MODE', 'desktop')
    const fetch = vi.fn().mockRejectedValue(new TypeError('offline'))
    vi.stubGlobal('fetch', fetch)
    applyUiScale(110)
    await vi.waitFor(() => expect(fetch).toHaveBeenCalledTimes(1))
    // The rejection is caught (an uncaught one fails the run), and the next
    // size is still sent
    await expect(fetch.mock.results[0].value).rejects.toThrow('offline')
    applyUiScale(90)
    await vi.waitFor(() => expect(fetch).toHaveBeenCalledTimes(2))
  })

  it('does nothing in a browser', () => {
    const fetch = vi.fn()
    vi.stubGlobal('fetch', fetch)
    applyUiScale(80)
    expect(fetch).not.toHaveBeenCalled()
  })
})
