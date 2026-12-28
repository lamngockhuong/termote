import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { DesktopUpdateStatus } from '../utils/desktop-update'

const { mockRead, mockRestart, mockCancel } = vi.hoisted(() => ({
  mockRead: vi.fn(),
  mockRestart: vi.fn(),
  mockCancel: vi.fn(),
}))
vi.mock('../utils/desktop-update', async (orig) => ({
  ...(await orig<typeof import('../utils/desktop-update')>()),
  readUpdateStatus: () => mockRead(),
  restartForUpdate: () => mockRestart(),
  cancelUpdate: () => mockCancel(),
}))

import { POLL_MS, useDesktopUpdateStatus } from './use-desktop-update-status'
import { resetUpdateCheck, useUpdateCheck } from './use-update-check'

const at = (s: DesktopUpdateStatus) => mockRead.mockResolvedValue(s)

// Lets the pending reads settle
const settle = () => act(async () => {})

describe('useDesktopUpdateStatus', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.stubEnv('MODE', 'desktop')
    mockRead.mockReset()
    mockRestart.mockReset().mockResolvedValue(true)
    mockCancel.mockReset().mockResolvedValue(true)
  })
  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllEnvs()
  })

  it('reads nothing outside the desktop app', async () => {
    vi.stubEnv('MODE', 'production')
    const { result } = renderHook(() => useDesktopUpdateStatus())
    await settle()
    expect(mockRead).not.toHaveBeenCalled()
    expect(result.current.status.state).toBe('idle')
  })

  // An update started before a reload shows at once; an idle one is read
  // once and no more
  it('reads once at mount, and polls only while the update changes', async () => {
    at({ state: 'idle' })
    renderHook(() => useDesktopUpdateStatus())
    await settle()
    await act(() => vi.advanceTimersByTimeAsync(POLL_MS * 3))
    expect(mockRead).toHaveBeenCalledTimes(1)

    mockRead.mockReset()
    at({ state: 'app', done: 1, total: 10 })
    const { result } = renderHook(() => useDesktopUpdateStatus())
    await settle()
    expect(result.current.status).toMatchObject({ state: 'app', done: 1 })
    await act(() => vi.advanceTimersByTimeAsync(POLL_MS))
    expect(mockRead).toHaveBeenCalledTimes(2)
    at({ state: 'ready', to: '2.46.0' })
    await act(() => vi.advanceTimersByTimeAsync(POLL_MS))
    expect(result.current.status.state).toBe('ready')
    const reads = mockRead.mock.calls.length
    await act(() => vi.advanceTimersByTimeAsync(POLL_MS * 3))
    expect(mockRead).toHaveBeenCalledTimes(reads)
  })

  // A failed read keeps what was shown, and goes on while it changed
  it('keeps the last status through a failed read', async () => {
    at({ state: 'app', done: 1, total: 10 })
    const { result } = renderHook(() => useDesktopUpdateStatus())
    await settle()
    mockRead.mockResolvedValueOnce(null)
    await act(() => vi.advanceTimersByTimeAsync(POLL_MS))
    expect(result.current.status).toMatchObject({ state: 'app', done: 1 })
    const reads = mockRead.mock.calls.length
    await act(() => vi.advanceTimersByTimeAsync(POLL_MS))
    expect(mockRead).toHaveBeenCalledTimes(reads + 1)
  })

  it('reads again on a kick', async () => {
    at({ state: 'idle' })
    const { result } = renderHook(() => useDesktopUpdateStatus())
    await settle()
    at({ state: 'server' })
    act(() => result.current.kick())
    await settle()
    expect(result.current.status.state).toBe('server')
  })

  // The app starts to download its new version on its own during the check,
  // after the read at mount: its bar shows without a kick
  it.each([
    ['answered', () => Promise.resolve(Response.json({ latest: '2.46.0' }))],
    ['failed', () => Promise.reject(new Error('offline'))],
  ])('reads again once a check for a release %s', async (_, answer) => {
    resetUpdateCheck()
    let release = () => {}
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => {
        await new Promise<void>((r) => (release = r))
        return answer()
      }),
    )
    at({ state: 'idle' })
    const { result } = renderHook(() => ({
      update: useDesktopUpdateStatus(),
      check: useUpdateCheck().check,
    }))
    await settle()
    act(() => void result.current.check())
    await settle()
    expect(mockRead).toHaveBeenCalledTimes(1)
    at({ state: 'app', done: 1, total: 10 })
    await act(async () => release())
    await settle()
    expect(result.current.update.status.state).toBe('app')
    at({ state: 'ready', to: '2.46.0' })
    await act(() => vi.advanceTimersByTimeAsync(POLL_MS))
    expect(result.current.update.status.state).toBe('ready')
    vi.unstubAllGlobals()
    resetUpdateCheck()
  })

  it('stops while the page is hidden and reads again once shown', async () => {
    at({ state: 'server' })
    const hidden = vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
    renderHook(() => useDesktopUpdateStatus())
    await settle()
    hidden.mockReturnValue(true)
    await act(() => vi.advanceTimersByTimeAsync(POLL_MS * 3))
    const reads = mockRead.mock.calls.length
    await act(() => vi.advanceTimersByTimeAsync(POLL_MS * 3))
    expect(mockRead).toHaveBeenCalledTimes(reads)
    hidden.mockReturnValue(false)
    act(() => {
      document.dispatchEvent(new Event('visibilitychange'))
    })
    await settle()
    expect(mockRead).toHaveBeenCalledTimes(reads + 1)
    hidden.mockRestore()
  })

  // Shown again while a read is under way: still one loop, one read a second
  it('keeps one polling loop when shown again during a read', async () => {
    at({ state: 'server' })
    const hidden = vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
    let release: (s: DesktopUpdateStatus) => void = () => {}
    renderHook(() => useDesktopUpdateStatus())
    await settle()
    mockRead.mockImplementationOnce(
      () => new Promise<DesktopUpdateStatus>((r) => (release = r)),
    )
    await act(() => vi.advanceTimersByTimeAsync(POLL_MS))
    act(() => {
      document.dispatchEvent(new Event('visibilitychange'))
    })
    await act(async () => release({ state: 'server' }))
    const reads = mockRead.mock.calls.length
    await act(() => vi.advanceTimersByTimeAsync(POLL_MS * 3))
    expect(mockRead).toHaveBeenCalledTimes(reads + 3)
    hidden.mockRestore()
  })

  // A read that ends after unmount sets nothing; shown again while a read
  // waits its turn reads nothing more
  it('drops a read that ends after unmount, and a show while waiting', async () => {
    at({ state: 'server' })
    const hidden = vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
    const { unmount } = renderHook(() => useDesktopUpdateStatus())
    await settle()
    const reads = mockRead.mock.calls.length
    act(() => {
      document.dispatchEvent(new Event('visibilitychange'))
    })
    expect(mockRead).toHaveBeenCalledTimes(reads)
    let release: (s: DesktopUpdateStatus) => void = () => {}
    mockRead.mockImplementationOnce(
      () => new Promise<DesktopUpdateStatus>((r) => (release = r)),
    )
    await act(() => vi.advanceTimersByTimeAsync(POLL_MS))
    unmount()
    await act(async () => release({ state: 'app' }))
    await act(() => vi.advanceTimersByTimeAsync(POLL_MS * 3))
    expect(mockRead).toHaveBeenCalledTimes(reads + 1)
    hidden.mockRestore()
  })

  // ✕ in the server's part hides it here only; elsewhere it asks the app
  it('hides the server part, and cancels or restarts through the app', async () => {
    at({ state: 'server' })
    const { result } = renderHook(() => useDesktopUpdateStatus())
    await settle()
    await act(() => result.current.cancel())
    expect(result.current.status.state).toBe('idle')
    expect(mockCancel).not.toHaveBeenCalled()
    // Shown again once the update moves on
    at({ state: 'app', done: 0, total: -1 })
    await act(() => vi.advanceTimersByTimeAsync(POLL_MS))
    expect(result.current.status.state).toBe('app')
    await act(() => result.current.cancel())
    expect(mockCancel).toHaveBeenCalledTimes(1)
    await act(() => result.current.restart())
    expect(mockRestart).toHaveBeenCalledTimes(1)
  })
})
