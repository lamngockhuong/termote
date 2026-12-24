import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { ConnectionState } from '../components/connection-indicator'
import { CONNECTION_GRACE_MS, useConnectionGrace } from './use-connection-grace'

describe('useConnectionGrace', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })
  afterEach(() => {
    vi.useRealTimers()
  })

  function setup(initial: ConnectionState) {
    const seen: ConnectionState[] = []
    const { result, rerender, unmount } = renderHook(
      ({ state }: { state: ConnectionState }) => {
        const shown = useConnectionGrace(state)
        seen.push(shown)
        return shown
      },
      { initialProps: { state: initial } },
    )
    return {
      result,
      seen,
      unmount,
      to: (state: ConnectionState) => rerender({ state }),
      wait: (ms: number) => act(() => vi.advanceTimersByTime(ms)),
    }
  }

  it('never shows a restart as down', () => {
    const h = setup('connected')
    h.to('disconnected')
    expect(h.result.current).toBe('connecting')
    h.wait(1000)
    h.to('connecting')
    h.to('error')
    h.wait(1500)
    h.to('connecting')
    h.to('connected')
    expect(h.result.current).toBe('connected')
    h.wait(CONNECTION_GRACE_MS)
    expect(h.result.current).toBe('connected')
    // Not even for one render
    expect(h.seen).not.toContain('disconnected')
    expect(h.seen).not.toContain('error')
  })

  it('shows it down once the time is over, counted over the retries', () => {
    const h = setup('connected')
    h.to('disconnected')
    h.wait(CONNECTION_GRACE_MS - 1000)
    h.to('connecting')
    h.to('error')
    h.wait(999)
    expect(h.result.current).toBe('connecting')
    h.wait(1)
    expect(h.result.current).toBe('error')
    // A later retry that fails gets no new time
    h.to('connecting')
    h.to('disconnected')
    expect(h.result.current).toBe('disconnected')
  })

  it('gives each loss after a connection its own time', () => {
    const h = setup('connected')
    h.to('disconnected')
    h.wait(CONNECTION_GRACE_MS)
    expect(h.result.current).toBe('disconnected')
    h.to('connected')
    h.to('disconnected')
    expect(h.result.current).toBe('connecting')
    h.wait(CONNECTION_GRACE_MS - 1)
    expect(h.result.current).toBe('connecting')
    h.wait(1)
    expect(h.result.current).toBe('disconnected')
  })

  it('shows a connection that was never up as down at once', () => {
    const h = setup('connecting')
    h.to('error')
    expect(h.result.current).toBe('error')
  })

  it.each(['evicted', 'exited'] as const)(
    'shows %s at once: it is not retried on its own',
    (state) => {
      const h = setup('connected')
      h.to(state)
      expect(h.result.current).toBe(state)
    },
  )

  describe('with another stream', () => {
    function pick(initial: ConnectionState) {
      const seen: ConnectionState[] = []
      const { result, rerender } = renderHook(
        (p: { state: ConnectionState; stream: string }) => {
          const shown = useConnectionGrace(p.state, p.stream)
          seen.push(shown)
          return shown
        },
        { initialProps: { state: initial, stream: 'A' } },
      )
      return {
        result,
        seen,
        to: (stream: string, state: ConnectionState) =>
          rerender({ state, stream }),
      }
    }

    it('gives one never up no time from the one before it', () => {
      const h = pick('connected')
      h.to('B', 'connecting')
      h.to('B', 'error')
      expect(h.result.current).toBe('error')
    })

    it('shows one already down at once', () => {
      const h = pick('connected')
      h.to('B', 'disconnected')
      expect(h.result.current).toBe('disconnected')
    })

    it('drops the time still running, and does not take it up again', () => {
      const h = pick('connected')
      h.to('A', 'disconnected')
      expect(h.result.current).toBe('connecting')
      h.to('B', 'connecting')
      expect(vi.getTimerCount()).toBe(0)
      h.to('A', 'disconnected')
      expect(h.result.current).toBe('disconnected')
    })

    it('gives the new one its own time once it was up', () => {
      const h = pick('connected')
      h.to('B', 'connecting')
      h.to('B', 'connected')
      h.to('B', 'disconnected')
      expect(h.result.current).toBe('connecting')
      act(() => vi.advanceTimersByTime(CONNECTION_GRACE_MS))
      expect(h.result.current).toBe('disconnected')
    })
  })

  it('leaves no timer behind', () => {
    const h = setup('connected')
    h.to('disconnected')
    h.unmount()
    expect(vi.getTimerCount()).toBe(0)
  })
})
