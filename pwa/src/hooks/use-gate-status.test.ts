import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { GATE_POLL, useGateStatus } from './use-gate-status'

const fetchMock = vi.fn()
const answer = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status })

function setHidden(hidden: boolean) {
  Object.defineProperty(document, 'hidden', {
    value: hidden,
    configurable: true,
  })
}
const tick = (ms = 0) =>
  act(async () => {
    await vi.advanceTimersByTimeAsync(ms)
  })

describe('useGateStatus', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    fetchMock.mockReset()
    vi.stubGlobal('fetch', fetchMock)
    setHidden(false)
  })
  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
    setHidden(false)
  })

  it('asks at once and after each answer, until unmounted', async () => {
    fetchMock.mockImplementation(async () => answer({ verdict: 'go' }))
    const { result, unmount } = renderHook(() => useGateStatus('/api/mux'))
    expect(result.current.state).toEqual({ is: 'loading' })
    await tick()
    expect(result.current.state).toMatchObject({
      is: 'ok',
      gate: { verdict: 'go' },
    })
    expect(fetchMock.mock.calls[0][0]).toBe('/api/mux/gate')
    expect(fetchMock.mock.calls[0][1].signal).toBeInstanceOf(AbortSignal)
    await tick(GATE_POLL)
    expect(fetchMock).toHaveBeenCalledTimes(2)
    unmount()
    await tick(GATE_POLL * 3)
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it('tells an older Termote from a machine not reached', async () => {
    fetchMock.mockImplementationOnce(async () =>
      answer({ error: 'not found' }, 404),
    )
    const { result } = renderHook(() => useGateStatus('/api/machines/x/mux'))
    await tick()
    expect(result.current.state).toEqual({ is: 'old' })
    fetchMock.mockImplementationOnce(async () =>
      answer({ error: 'x', code: 'machine_offline' }, 502),
    )
    await tick(GATE_POLL)
    expect(result.current.state).toEqual({
      is: 'lost',
      code: 'machine_offline',
    })
    fetchMock.mockImplementationOnce(async () =>
      answer({ error: 'x', code: 'machine_unknown' }, 404),
    )
    await tick(GATE_POLL)
    expect(result.current.state).toEqual({
      is: 'lost',
      code: 'machine_unknown',
    })
    fetchMock.mockRejectedValueOnce(new DOMException('late', 'TimeoutError'))
    await tick(GATE_POLL)
    expect(result.current.state).toEqual({ is: 'lost', code: 'late' })
    fetchMock.mockImplementationOnce(async () => new Response('<html>'))
    await tick(GATE_POLL)
    expect(result.current.state).toEqual({ is: 'lost', code: 'unreadable' })
    fetchMock.mockImplementationOnce(async () => answer({}))
    await tick(GATE_POLL)
    expect(result.current.state).toEqual({ is: 'lost', code: 'unreadable' })
    fetchMock.mockRejectedValueOnce(new TypeError('Failed to fetch'))
    await tick(GATE_POLL)
    expect(result.current.state).toEqual({ is: 'lost', code: 'unreached' })
    fetchMock.mockImplementationOnce(async () => answer({}, 500))
    await tick(GATE_POLL)
    expect(result.current.state).toEqual({ is: 'lost', code: 'error' })
    // An error of any length is not read whole
    fetchMock.mockImplementationOnce(async () =>
      answer({ error: 'x'.repeat(300 * 1024) }, 500),
    )
    await tick(GATE_POLL)
    expect(result.current.state).toEqual({ is: 'lost', code: 'unreadable' })
  })

  it('asks nothing while the page is hidden, and at once when back', async () => {
    fetchMock.mockImplementation(async () => answer({}))
    renderHook(() => useGateStatus('/api/mux'))
    await tick()
    setHidden(true)
    document.dispatchEvent(new Event('visibilitychange'))
    await tick(GATE_POLL * 4)
    expect(fetchMock).toHaveBeenCalledTimes(1)
    setHidden(false)
    document.dispatchEvent(new Event('visibilitychange'))
    await tick()
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it('does not ask twice at once, and drops an answer after unmount', async () => {
    let done = (_: Response) => {}
    fetchMock.mockImplementation(
      () =>
        new Promise((r) => {
          done = r
        }),
    )
    const { result, unmount } = renderHook(() => useGateStatus('/api/mux'))
    document.dispatchEvent(new Event('visibilitychange'))
    await tick()
    expect(fetchMock).toHaveBeenCalledTimes(1)
    unmount()
    done(answer({}))
    await tick(GATE_POLL * 2)
    expect(result.current.state).toEqual({ is: 'loading' })
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('asks again after a change, and drops an answer from before it', async () => {
    const done: ((r: Response) => void)[] = []
    fetchMock.mockImplementation(() => new Promise((r) => done.push(r)))
    const { result, unmount } = renderHook(() => useGateStatus('/api/mux'))
    const { again } = result.current
    // Twice while a read goes on is one more read
    again()
    again()
    done[0](answer({ verdict: 'hold' }))
    await tick()
    expect(result.current.state).toEqual({ is: 'loading' })
    expect(fetchMock).toHaveBeenCalledTimes(2)
    done[1](answer({ verdict: 'go' }))
    await tick()
    expect(result.current.state).toMatchObject({ gate: { verdict: 'go' } })
    // Between two reads it asks at once, and the next waits its turn
    again()
    expect(fetchMock).toHaveBeenCalledTimes(3)
    done[2](answer({ verdict: 'clean' }))
    await tick(GATE_POLL - 1)
    expect(result.current.state).toMatchObject({ gate: { verdict: 'clean' } })
    expect(fetchMock).toHaveBeenCalledTimes(3)
    await tick(1)
    expect(fetchMock).toHaveBeenCalledTimes(4)
    unmount()
    again()
    expect(fetchMock).toHaveBeenCalledTimes(4)
  })
})
