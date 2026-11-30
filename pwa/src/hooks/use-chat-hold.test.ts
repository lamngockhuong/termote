import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useChatHold } from './use-chat-hold'

interface Props {
  pane: string
  offered: boolean
  agent: boolean
}

function setup(initial: Props, onRead = vi.fn()) {
  const view = renderHook(
    ({ pane, offered, agent }: Props) =>
      useChatHold(pane, offered, agent, onRead, 3000, 1000),
    { initialProps: initial },
  )
  return { ...view, onRead }
}

describe('useChatHold', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  it('holds a start for ms after the Chat stops being offered, then drops', () => {
    const { result, rerender } = setup({
      pane: 'p1',
      offered: true,
      agent: false,
    })
    expect(result.current).toBeUndefined()
    rerender({ pane: 'p1', offered: false, agent: false })
    expect(result.current).toBe('starting')
    act(() => vi.advanceTimersByTime(2999))
    expect(result.current).toBe('starting')
    act(() => vi.advanceTimersByTime(1))
    expect(result.current).toBeUndefined()
    // Nothing comes back while the pane stays as it is
    rerender({ pane: 'p1', offered: false, agent: false })
    act(() => vi.advanceTimersByTime(5000))
    expect(result.current).toBeUndefined()
  })

  it('holds an agent that left as leaving', () => {
    const { result, rerender } = setup({
      pane: 'p1',
      offered: true,
      agent: true,
    })
    rerender({ pane: 'p1', offered: false, agent: false })
    expect(result.current).toBe('leaving')
  })

  it('keeps the reason of a hold while the pane changes under it', () => {
    const { result, rerender } = setup({
      pane: 'p1',
      offered: true,
      agent: true,
    })
    rerender({ pane: 'p1', offered: false, agent: true })
    rerender({ pane: 'p1', offered: false, agent: false })
    expect(result.current).toBe('leaving')
  })

  it('ends the hold once the Chat is offered again', () => {
    const { result, rerender, onRead } = setup({
      pane: 'p1',
      offered: true,
      agent: false,
    })
    rerender({ pane: 'p1', offered: false, agent: false })
    act(() => vi.advanceTimersByTime(1500))
    rerender({ pane: 'p1', offered: true, agent: true })
    expect(result.current).toBeUndefined()
    // Its timers went with it
    onRead.mockClear()
    act(() => vi.advanceTimersByTime(5000))
    expect(onRead).not.toHaveBeenCalled()
    expect(result.current).toBeUndefined()
  })

  it('starts a new full hold on the next edge', () => {
    const { result, rerender } = setup({
      pane: 'p1',
      offered: true,
      agent: false,
    })
    rerender({ pane: 'p1', offered: false, agent: false })
    act(() => vi.advanceTimersByTime(2000))
    rerender({ pane: 'p1', offered: true, agent: true })
    rerender({ pane: 'p1', offered: false, agent: false })
    expect(result.current).toBe('leaving')
    act(() => vi.advanceTimersByTime(2000))
    expect(result.current).toBe('leaving')
    act(() => vi.advanceTimersByTime(1000))
    expect(result.current).toBeUndefined()
  })

  it('drops the hold at once on a pane change and never starts one for the new pane', () => {
    const { result, rerender, onRead } = setup({
      pane: 'p1',
      offered: true,
      agent: true,
    })
    rerender({ pane: 'p1', offered: false, agent: false })
    expect(result.current).toBe('leaving')
    // The new pane offers no Chat: nothing is held for it
    rerender({ pane: 'p2', offered: false, agent: false })
    expect(result.current).toBeUndefined()
    onRead.mockClear()
    act(() => vi.advanceTimersByTime(5000))
    expect(onRead).not.toHaveBeenCalled()
    // Back on the first pane, its hold is gone too
    rerender({ pane: 'p1', offered: false, agent: false })
    expect(result.current).toBeUndefined()
  })

  it('does not hold a Chat that drops in the same render as a pane change', () => {
    const { result, rerender } = setup({
      pane: 'p1',
      offered: true,
      agent: true,
    })
    rerender({ pane: 'p2', offered: false, agent: false })
    expect(result.current).toBeUndefined()
  })

  it('reads every readEvery ms while held, and stops when the hold ends', () => {
    const { rerender, onRead } = setup({
      pane: 'p1',
      offered: true,
      agent: false,
    })
    rerender({ pane: 'p1', offered: false, agent: false })
    expect(onRead).not.toHaveBeenCalled()
    act(() => vi.advanceTimersByTime(1000))
    expect(onRead).toHaveBeenCalledTimes(1)
    act(() => vi.advanceTimersByTime(2000))
    // At 2 s and at 3 s, as the hold ends
    expect(onRead).toHaveBeenCalledTimes(3)
    act(() => vi.advanceTimersByTime(5000))
    expect(onRead).toHaveBeenCalledTimes(3)
  })

  it('uses the latest onRead without restarting the hold', () => {
    const first = vi.fn()
    const second = vi.fn()
    const { result, rerender } = renderHook(
      ({ offered, onRead }: { offered: boolean; onRead: () => void }) =>
        useChatHold('p1', offered, false, onRead, 3000, 1000),
      { initialProps: { offered: true, onRead: first } },
    )
    rerender({ offered: false, onRead: first })
    act(() => vi.advanceTimersByTime(1500))
    rerender({ offered: false, onRead: second })
    act(() => vi.advanceTimersByTime(1000))
    expect(first).toHaveBeenCalledTimes(1)
    expect(second).toHaveBeenCalledTimes(1)
    act(() => vi.advanceTimersByTime(500))
    expect(result.current).toBeUndefined()
  })

  it('holds nothing for a pane that never offered the Chat', () => {
    const { result, rerender, onRead } = setup({
      pane: 'p1',
      offered: false,
      agent: false,
    })
    rerender({ pane: 'p1', offered: false, agent: true })
    rerender({ pane: 'p1', offered: false, agent: false })
    expect(result.current).toBeUndefined()
    act(() => vi.advanceTimersByTime(5000))
    expect(onRead).not.toHaveBeenCalled()
  })
})
