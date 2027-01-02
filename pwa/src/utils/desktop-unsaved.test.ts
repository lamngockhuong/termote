import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { TOKEN_EVENT } from './desktop-net'
import {
  DESKTOP_UNSAVED_PATH,
  reportUnsaved,
  resetUnsavedForTest,
} from './desktop-unsaved'

const mockFetch = vi.fn()
const sent = () =>
  mockFetch.mock.calls.map(([, init]) => JSON.parse(init.body).unsaved)
const settle = () => vi.advanceTimersByTimeAsync(0)

beforeEach(() => {
  vi.useFakeTimers()
  vi.stubEnv('MODE', 'desktop')
  mockFetch.mockReset().mockResolvedValue({ ok: true })
  vi.stubGlobal('fetch', mockFetch)
})
afterEach(() => {
  resetUnsavedForTest()
  vi.useRealTimers()
  vi.unstubAllEnvs()
  vi.unstubAllGlobals()
})

describe('reportUnsaved', () => {
  it('sends nothing outside the desktop app', async () => {
    vi.stubEnv('MODE', 'production')
    reportUnsaved(true)
    await settle()
    expect(mockFetch).not.toHaveBeenCalled()
  })

  it('tells each change once, and nothing at first without changes', async () => {
    reportUnsaved(false)
    await settle()
    expect(mockFetch).not.toHaveBeenCalled()
    reportUnsaved(true)
    await settle()
    reportUnsaved(true)
    await settle()
    reportUnsaved(false)
    await settle()
    expect(mockFetch.mock.calls[0][0]).toBe(DESKTOP_UNSAVED_PATH)
    expect(sent()).toEqual([true, false])
  })

  it('sends the newest state only after the request before it', async () => {
    let done = (_: unknown) => {}
    mockFetch.mockReturnValueOnce(new Promise((r) => (done = r)))
    reportUnsaved(true)
    reportUnsaved(false)
    await settle()
    expect(sent()).toEqual([true])
    done({ ok: true })
    await settle()
    expect(sent()).toEqual([true, false])
  })

  it('sends again after a failure', async () => {
    mockFetch
      .mockRejectedValueOnce(new Error('gone'))
      .mockResolvedValueOnce({ ok: false })
    reportUnsaved(true)
    await vi.advanceTimersByTimeAsync(2500)
    expect(sent()).toEqual([true, true, true])
  })

  it('sends the state again when a failed request may have changed it', async () => {
    reportUnsaved(true)
    await settle()
    let fail = (_: unknown) => {}
    mockFetch.mockReturnValueOnce(new Promise((_, r) => (fail = r)))
    reportUnsaved(false)
    reportUnsaved(true)
    fail(new Error('gone'))
    await vi.advanceTimersByTimeAsync(1500)
    expect(sent()).toEqual([true, false, true])
  })

  it('tells again once the app gave the token again', async () => {
    reportUnsaved(true)
    await settle()
    window.dispatchEvent(new Event(TOKEN_EVENT))
    await settle()
    expect(sent()).toEqual([true, true])
  })
})
