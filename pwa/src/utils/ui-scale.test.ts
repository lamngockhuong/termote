import { afterEach, describe, expect, it, vi } from 'vitest'
import { applyUiScale, resolveUiScale, ZOOM_PATH } from './ui-scale'

afterEach(() => {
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
  it('asks the desktop app to zoom this window', () => {
    vi.stubEnv('MODE', 'desktop')
    const fetch = vi.fn().mockResolvedValue(new Response(null, { status: 204 }))
    vi.stubGlobal('fetch', fetch)
    applyUiScale(80)
    expect(fetch).toHaveBeenCalledWith(ZOOM_PATH, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: '{"percent":80}',
    })
  })

  it('sends nothing at the default 100 until the window was zoomed', () => {
    vi.stubEnv('MODE', 'desktop')
    const fetch = vi.fn().mockResolvedValue(new Response(null, { status: 204 }))
    vi.stubGlobal('fetch', fetch)
    applyUiScale(100)
    expect(fetch).not.toHaveBeenCalled()
    // Zoomed, then back to 100: that one is sent, a reload's too
    applyUiScale(110)
    applyUiScale(100)
    applyUiScale(100)
    expect(fetch.mock.calls.map((c) => c[1].body)).toEqual([
      '{"percent":110}',
      '{"percent":100}',
      '{"percent":100}',
    ])
  })

  it('zooms without remembering it when the storage is blocked', () => {
    vi.stubEnv('MODE', 'desktop')
    const fetch = vi.fn().mockResolvedValue(new Response(null, { status: 204 }))
    vi.stubGlobal('fetch', fetch)
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('blocked')
    })
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('blocked')
    })
    applyUiScale(90)
    applyUiScale(100)
    expect(fetch).toHaveBeenCalledTimes(1)
    vi.restoreAllMocks()
  })

  it('drops a failed request: the page keeps its size', async () => {
    vi.stubEnv('MODE', 'desktop')
    const fetch = vi.fn().mockRejectedValue(new TypeError('offline'))
    vi.stubGlobal('fetch', fetch)
    applyUiScale(110)
    expect(fetch).toHaveBeenCalledTimes(1)
    // The rejection is caught (an uncaught one fails the run)
    await expect(fetch.mock.results[0].value).rejects.toThrow('offline')
    await new Promise((r) => setTimeout(r, 0))
  })

  it('does nothing in a browser', () => {
    const fetch = vi.fn()
    vi.stubGlobal('fetch', fetch)
    applyUiScale(80)
    expect(fetch).not.toHaveBeenCalled()
  })
})
