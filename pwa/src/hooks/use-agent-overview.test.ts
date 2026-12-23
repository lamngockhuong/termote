import { act, renderHook } from '@testing-library/react'
import { useEffect } from 'react'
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
  useOverviewAccounts,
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

  describe('while the overview is closed', () => {
    const FULL = [undefined, true]
    const ACCOUNTS = [undefined, true, true]
    const account = (usedPercent: number) => ({
      key: 'k1',
      agent: 'codex' as const,
      windows: [{ usedPercent, windowMinutes: 300 }],
    })
    const calls = () => mockFetchOverview.mock.calls
    const tick = (ms = OVERVIEW_POLL) =>
      act(async () => {
        vi.advanceTimersByTime(ms)
      })
    // A server that knows accounts-only reads, and one from before them,
    // which sends every pane each time
    const newer = (accountsOnly: boolean, text: string) =>
      accountsOnly ? { serverNow: 'now', panes: [] } : page(text)
    const older = (_: boolean, text: string) => page(text)

    it.each([
      ['a server that knows it', newer],
      ['an older server', older],
    ])(
      'reads the accounts alone, everything while it is open: %s',
      async (_, answer) => {
        mockFetchOverview.mockImplementation(
          async (_pane, _limits, only = false) => ({
            ...answer(only, `read ${calls().length}`),
            accounts: [account(calls().length)],
          }),
        )
        const chip = renderHook(() => useOverviewAccounts())
        await act(async () => {})
        expect(calls()).toEqual([ACCOUNTS])
        expect(chip.result.current.accounts).toEqual([account(1)])

        // Opened: the panes at once, and those reads only
        const screen = renderHook(() => useAgentOverview(OVERVIEW_POLL, true))
        expect(screen.result.current.loaded).toBe(false)
        expect(screen.result.current.panes.size).toBe(0)
        await act(async () => {})
        expect(calls()).toEqual([ACCOUNTS, FULL])
        expect(screen.result.current.loaded).toBe(true)
        expect(screen.result.current.panes.get('p1')?.lastText).toBe('read 2')
        expect(chip.result.current.accounts).toEqual([account(2)])
        await tick()
        expect(calls()).toEqual([ACCOUNTS, FULL, FULL])

        // Closed: the accounts alone again, a poll later
        screen.unmount()
        await tick()
        expect(calls()).toEqual([ACCOUNTS, FULL, FULL, ACCOUNTS])
        expect(chip.result.current.accounts).toEqual([account(4)])

        // Opened again: the panes last read are still there until the new
        // ones land
        const again = renderHook(() => useAgentOverview(OVERVIEW_POLL, true))
        expect(again.result.current.loaded).toBe(true)
        expect(again.result.current.panes.get('p1')?.lastText).toBe('read 3')
        await act(async () => {})
        expect(calls()).toHaveLength(5)
        expect(calls()[4]).toEqual(FULL)
        expect(again.result.current.panes.get('p1')?.lastText).toBe('read 5')
        again.unmount()
        chip.unmount()
      },
    )

    it('reads the panes right after an accounts read under way', async () => {
      let finish = (_v: unknown) => {}
      mockFetchOverview
        .mockImplementationOnce(() => new Promise((ok) => (finish = ok)))
        .mockResolvedValue(page('two'))
      const chip = renderHook(() => useOverviewAccounts())
      const screen = renderHook(() => useAgentOverview(OVERVIEW_POLL, true))
      await act(async () => {})
      expect(calls()).toEqual([ACCOUNTS])
      await act(async () => finish(newer(true, '')))
      expect(calls()).toEqual([ACCOUNTS, FULL])
      expect(screen.result.current.panes.size).toBe(1)
      screen.unmount()
      chip.unmount()
    })

    it('reads nothing more when it closes before its read begins', async () => {
      let finish = (_v: unknown) => {}
      mockFetchOverview.mockImplementation(
        () => new Promise((ok) => (finish = ok)),
      )
      const chip = renderHook(() => useOverviewAccounts())
      await act(async () => finish(newer(true, '')))
      // Opened and closed in one go
      const flash = renderHook(() => useAgentOverview(OVERVIEW_POLL, true))
      flash.unmount()
      await act(async () => {})
      expect(calls()).toHaveLength(1)
      // Every reader gone while the panes waited for the read under way
      await tick()
      const screen = renderHook(() => useAgentOverview(OVERVIEW_POLL, true))
      await act(async () => {})
      screen.unmount()
      chip.unmount()
      await act(async () => finish(newer(true, '')))
      await tick(OVERVIEW_POLL * 2)
      expect(calls()).toEqual([ACCOUNTS, ACCOUNTS])
    })

    it('polls soon while a provider is asked, and never while hidden', async () => {
      mockFetchOverview
        .mockResolvedValueOnce({
          ...newer(true, ''),
          accountsLoading: ['claude'],
        })
        .mockResolvedValue(newer(true, ''))
      const chip = renderHook(() => useOverviewAccounts())
      await act(async () => {})
      expect(chip.result.current.accountsLoading).toEqual(['claude'])
      await tick(OVERVIEW_LOADING_POLL)
      expect(calls()).toEqual([ACCOUNTS, ACCOUNTS])
      expect(chip.result.current.accountsLoading).toEqual([])
      setHidden(true)
      await tick(OVERVIEW_POLL * 3)
      expect(calls()).toHaveLength(2)
      setHidden(false)
      await act(async () => {
        document.dispatchEvent(new Event('visibilitychange'))
      })
      expect(calls()).toHaveLength(3)
      chip.unmount()
    })

    it('runs the reads that ride on it, those of an opening screen at once', async () => {
      mockFetchOverview.mockResolvedValueOnce(newer(true, ''))
      const chip = renderHook(() => useOverviewAccounts())
      await act(async () => {})
      let finish = (_v: unknown) => {}
      mockFetchOverview.mockImplementationOnce(
        () => new Promise((ok) => (finish = ok)),
      )
      const follower = vi.fn(async () => {})
      const trailer = vi.fn(async () => {})
      const screen = renderHook(() => {
        useAgentOverview(OVERVIEW_POLL, true)
        useEffect(() => followOverview(follower), [])
        useEffect(() => trailOverview(trailer), [])
      })
      await act(async () => {})
      // Neither waits for the panes, still being read
      expect(calls()).toEqual([ACCOUNTS, FULL])
      expect(follower).toHaveBeenCalledTimes(1)
      expect(trailer).toHaveBeenCalledTimes(1)
      await act(async () => finish(page('x')))
      expect(follower).toHaveBeenCalledTimes(2)
      expect(trailer).toHaveBeenCalledTimes(2)
      screen.unmount()
      // One kept while the overview is closed runs after an accounts read
      const stop = followOverview(follower)
      expect(follower).toHaveBeenCalledTimes(3)
      mockFetchOverview.mockResolvedValue(newer(true, ''))
      await tick()
      expect(calls()).toEqual([ACCOUNTS, FULL, ACCOUNTS])
      expect(follower).toHaveBeenCalledTimes(4)
      stop()
      chip.unmount()
    })
  })
})
