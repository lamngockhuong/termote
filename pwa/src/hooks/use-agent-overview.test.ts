import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const { mockFetchOverview } = vi.hoisted(() => ({ mockFetchOverview: vi.fn() }))
vi.mock('./use-mux-api', async (orig) => ({
  ...(await orig<typeof import('./use-mux-api')>()),
  fetchOverview: (...a: unknown[]) => mockFetchOverview(...a),
}))

import {
  followOverview,
  OVERVIEW_LOADING_POLL,
  OVERVIEW_POLL,
  resetAgentOverview,
  trailOverview,
  useAgentOverview,
} from './use-agent-overview'

const page = (text: string) => ({
  serverNow: 'now',
  panes: [{ paneId: 'p1', key: 'p1', lastText: text }],
})

function setHidden(hidden: boolean) {
  Object.defineProperty(document, 'hidden', {
    value: hidden,
    configurable: true,
  })
}

describe('useAgentOverview', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    resetAgentOverview()
    mockFetchOverview.mockReset()
    setHidden(false)
  })
  afterEach(() => {
    vi.useRealTimers()
    setHidden(false)
  })

  it('reads at once, then every poll while someone reads it', async () => {
    mockFetchOverview
      .mockResolvedValueOnce(page('one'))
      .mockResolvedValue(page('two'))
    const a = renderHook(() => useAgentOverview())
    const b = renderHook(() => useAgentOverview())
    await act(async () => {})
    expect(a.result.current.loaded).toBe(true)
    expect(a.result.current.panes.get('p1')?.lastText).toBe('one')
    expect(mockFetchOverview).toHaveBeenCalledTimes(1)
    await act(async () => {
      vi.advanceTimersByTime(OVERVIEW_POLL)
    })
    expect(b.result.current.panes.get('p1')?.lastText).toBe('two')
    expect(mockFetchOverview).toHaveBeenCalledTimes(2)
    a.unmount()
    b.unmount()
    await act(async () => {
      vi.advanceTimersByTime(OVERVIEW_POLL * 3)
    })
    expect(mockFetchOverview).toHaveBeenCalledTimes(2)
  })

  it('reads at once when its readers start showing the plan limits', async () => {
    mockFetchOverview.mockResolvedValue(page('one'))
    const r = renderHook(({ on }) => useAgentOverview(OVERVIEW_POLL, on), {
      initialProps: { on: false },
    })
    await act(async () => {})
    expect(mockFetchOverview).toHaveBeenCalledTimes(1)
    r.rerender({ on: true })
    await act(async () => {})
    expect(mockFetchOverview).toHaveBeenCalledTimes(2)
    expect(mockFetchOverview).toHaveBeenLastCalledWith(undefined, true)
    r.unmount()
  })

  it('asks for the plan limits once the read under way ends', async () => {
    let finish: (v: unknown) => void = () => {}
    mockFetchOverview
      .mockImplementationOnce(() => new Promise((res) => (finish = res)))
      .mockResolvedValue(page('two'))
    const r = renderHook(({ on }) => useAgentOverview(OVERVIEW_POLL, on), {
      initialProps: { on: false },
    })
    await act(async () => {})
    r.rerender({ on: true })
    await act(async () => {})
    expect(mockFetchOverview).toHaveBeenCalledTimes(1)
    await act(async () => finish(page('one')))
    expect(mockFetchOverview).toHaveBeenCalledTimes(2)
    expect(mockFetchOverview).toHaveBeenLastCalledWith(undefined, true)
    r.unmount()
  })

  it('reads again soon while the server is still asking for the limits', async () => {
    mockFetchOverview
      .mockResolvedValueOnce({ ...page('one'), accountsLoading: ['claude'] })
      .mockResolvedValue(page('two'))
    const r = renderHook(() => useAgentOverview(OVERVIEW_POLL, true))
    await act(async () => {})
    expect(r.result.current.accountsLoading).toEqual(['claude'])
    await act(async () => {
      vi.advanceTimersByTime(OVERVIEW_LOADING_POLL)
    })
    expect(mockFetchOverview).toHaveBeenCalledTimes(2)
    expect(r.result.current.accountsLoading).toEqual([])
    // Nothing loading: back to the poll's period
    await act(async () => {
      vi.advanceTimersByTime(OVERVIEW_LOADING_POLL)
    })
    expect(mockFetchOverview).toHaveBeenCalledTimes(2)
    r.unmount()
  })

  it('ignores the limits still loading when its readers do not show them', async () => {
    mockFetchOverview.mockResolvedValue({
      ...page('one'),
      accountsLoading: ['claude'],
    })
    const r = renderHook(() => useAgentOverview(OVERVIEW_POLL))
    await act(async () => {})
    expect(r.result.current.accountsLoading).toEqual([])
    await act(async () => {
      vi.advanceTimersByTime(OVERVIEW_LOADING_POLL)
    })
    expect(mockFetchOverview).toHaveBeenCalledTimes(1)
    r.unmount()
  })

  it('asks for the plan limits only while its readers show them', async () => {
    mockFetchOverview.mockResolvedValue(page('one'))
    const off = renderHook(() => useAgentOverview(OVERVIEW_POLL))
    await act(async () => {})
    expect(mockFetchOverview).toHaveBeenLastCalledWith(undefined, false)
    off.unmount()
    const on = renderHook(() => useAgentOverview(OVERVIEW_POLL, true))
    await act(async () => {})
    expect(mockFetchOverview).toHaveBeenLastCalledWith(undefined, true)
    on.unmount()
    resetAgentOverview()
    const again = renderHook(() => useAgentOverview(OVERVIEW_POLL))
    await act(async () => {})
    expect(mockFetchOverview).toHaveBeenLastCalledWith(undefined, false)
    again.unmount()
  })

  it('keeps the accounts, none when the server sends none', async () => {
    const account = {
      key: 'k1',
      agent: 'codex' as const,
      windows: [{ usedPercent: 2, windowMinutes: 300 }],
      updatedAt: '2026-10-14T01:00:00.000Z',
    }
    mockFetchOverview
      .mockResolvedValueOnce({ ...page('one'), accounts: [account] })
      .mockResolvedValue(page('two'))
    const { result } = renderHook(() => useAgentOverview())
    expect(result.current.accounts).toEqual([])
    await act(async () => {})
    expect(result.current.accounts).toEqual([account])
    await act(async () => {
      vi.advanceTimersByTime(OVERVIEW_POLL)
    })
    expect(result.current.accounts).toEqual([])
  })

  it('keeps the last read through a failure', async () => {
    mockFetchOverview
      .mockResolvedValueOnce(page('one'))
      .mockRejectedValue(new Error('down'))
    const { result } = renderHook(() => useAgentOverview())
    await act(async () => {})
    await act(async () => {
      vi.advanceTimersByTime(OVERVIEW_POLL)
    })
    expect(result.current.error).toBe(true)
    expect(result.current.panes.get('p1')?.lastText).toBe('one')
  })

  it('reads nothing while hidden, and at once when shown', async () => {
    setHidden(true)
    mockFetchOverview.mockResolvedValue(page('one'))
    const { result, unmount } = renderHook(() => useAgentOverview())
    await act(async () => {})
    expect(mockFetchOverview).not.toHaveBeenCalled()
    setHidden(false)
    await act(async () => {
      document.dispatchEvent(new Event('visibilitychange'))
    })
    expect(result.current.loaded).toBe(true)
    // Hidden again: a visibilitychange to hidden reads nothing
    setHidden(true)
    await act(async () => {
      document.dispatchEvent(new Event('visibilitychange'))
    })
    expect(mockFetchOverview).toHaveBeenCalledTimes(1)
    unmount()
  })

  it('never reads twice at once', async () => {
    let finish = (_v: unknown) => {}
    mockFetchOverview.mockReturnValue(
      new Promise((ok) => {
        finish = ok
      }),
    )
    const { unmount } = renderHook(() => useAgentOverview())
    await act(async () => {
      document.dispatchEvent(new Event('visibilitychange'))
    })
    expect(mockFetchOverview).toHaveBeenCalledTimes(1)
    await act(async () => finish(page('x')))
    unmount()
  })

  it('schedules nothing once its last reader left during a read', async () => {
    let finish = (_v: unknown) => {}
    mockFetchOverview.mockReturnValue(
      new Promise((ok) => {
        finish = ok
      }),
    )
    const { unmount } = renderHook(() => useAgentOverview())
    unmount()
    await act(async () => finish(page('x')))
    await act(async () => {
      vi.advanceTimersByTime(OVERVIEW_POLL * 2)
    })
    expect(mockFetchOverview).toHaveBeenCalledTimes(1)
  })

  it('polls at the period it is given', async () => {
    mockFetchOverview.mockResolvedValue(page('x'))
    const { unmount } = renderHook(() => useAgentOverview(10_000))
    await act(async () => {})
    await act(async () => {
      vi.advanceTimersByTime(OVERVIEW_POLL)
    })
    expect(mockFetchOverview).toHaveBeenCalledTimes(1)
    await act(async () => {
      vi.advanceTimersByTime(5_000)
    })
    expect(mockFetchOverview).toHaveBeenCalledTimes(2)
    unmount()
  })

  it('falls back to the default period for a bad one', async () => {
    mockFetchOverview.mockResolvedValue(page('x'))
    const { unmount } = renderHook(() => useAgentOverview(0))
    await act(async () => {})
    await act(async () => {
      vi.advanceTimersByTime(OVERVIEW_POLL)
    })
    expect(mockFetchOverview).toHaveBeenCalledTimes(2)
    unmount()
  })

  it('runs its followers after each read, before it tells the readers', async () => {
    mockFetchOverview
      .mockResolvedValueOnce(page('one'))
      .mockRejectedValue(new Error('down'))
    const order: string[] = []
    const follower = vi.fn(async () => {
      order.push(`follower ${mockFetchOverview.mock.calls.length}`)
    })
    const stop = followOverview(follower)
    // Nothing polls yet: nothing runs
    expect(follower).not.toHaveBeenCalled()
    const { result, unmount } = renderHook(() => {
      const o = useAgentOverview()
      order.push(`render ${o.loaded}`)
      return o
    })
    await act(async () => {})
    expect(result.current.loaded).toBe(true)
    expect(order).toEqual(['render false', 'follower 1', 'render true'])
    // A failed read runs them too
    await act(async () => {
      vi.advanceTimersByTime(OVERVIEW_POLL)
    })
    expect(follower).toHaveBeenCalledTimes(2)
    stop()
    await act(async () => {
      vi.advanceTimersByTime(OVERVIEW_POLL)
    })
    expect(follower).toHaveBeenCalledTimes(2)
    unmount()
  })

  it('draws a read before the trailing ones, which run one at a time', async () => {
    mockFetchOverview.mockResolvedValue(page('x'))
    const order: string[] = []
    const ends: (() => void)[] = []
    const slow = (name: string) => () => {
      order.push(name)
      return new Promise<void>((ok) => ends.push(ok))
    }
    const stopA = trailOverview(slow('a'))
    const stopB = trailOverview(slow('b'))
    await act(async () => {})
    // At once, the second waiting for the first
    expect(order).toEqual(['a'])
    const { result, unmount } = renderHook(() => useAgentOverview())
    await act(async () => {})
    // The overview is drawn while they still read
    expect(result.current.loaded).toBe(true)
    await act(async () => ends.shift()?.())
    expect(order).toEqual(['a', 'b'])
    // Slower than the poll: each is queued once, not once a poll
    for (let i = 0; i < 3; i++)
      await act(async () => {
        vi.advanceTimersByTime(OVERVIEW_POLL)
      })
    expect(order).toEqual(['a', 'b'])
    stopB()
    unmount()
    for (let i = 0; i < 4; i++) await act(async () => ends.shift()?.())
    // One stopped while it waited is not run
    expect(order).toEqual(['a', 'b', 'a'])
    stopA()
  })

  it('runs a follower at once when the overview polls between reads', async () => {
    let finish = (_v: unknown) => {}
    mockFetchOverview.mockReturnValueOnce(
      new Promise((ok) => {
        finish = ok
      }),
    )
    const { unmount } = renderHook(() => useAgentOverview())
    // A read is under way: the follower waits for its end
    const late = vi.fn(async () => {})
    followOverview(late)
    expect(late).not.toHaveBeenCalled()
    await act(async () => finish(page('x')))
    expect(late).toHaveBeenCalledTimes(1)
    // Between reads: at once
    const now = vi.fn(async () => {})
    followOverview(now)
    expect(now).toHaveBeenCalledTimes(1)
    unmount()
    resetAgentOverview()
    mockFetchOverview.mockResolvedValue(page('y'))
    const again = renderHook(() => useAgentOverview())
    await act(async () => {})
    // Forgotten by the reset
    expect(late).toHaveBeenCalledTimes(1)
    again.unmount()
  })
})
