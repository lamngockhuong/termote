import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { parseGate } from '../utils/gate'
import { useGateSlots } from './use-gate-slots'

const fetchMock = vi.fn()
const now = (slots: number) => ({
  slots,
  default: 2,
  custom: slots !== 2,
  max: 16,
  canChange: true,
  advice: null,
})
const status = (limit = 2, more = {}) =>
  parseGate({
    verdict: 'go',
    slots: { limit, used: 0 },
    running: 0,
    waiting: 0,
    commands: [],
    ...more,
  })
const answer = (body: unknown, code = 200) =>
  new Response(JSON.stringify(body), { status: code })
const settle = () =>
  act(async () => {
    await new Promise((r) => setTimeout(r, 0))
  })
const open = (gate: ReturnType<typeof status> | null = status()) =>
  renderHook((g: typeof gate) => useGateSlots('/api/mux', g), {
    initialProps: gate,
  })

describe('useGateSlots', () => {
  beforeEach(() => {
    fetchMock.mockReset()
    vi.stubGlobal('fetch', fetchMock)
  })
  afterEach(() => vi.unstubAllGlobals())

  it('asks once while the limit stays, and never as a view-only device', async () => {
    fetchMock.mockImplementation(async () => answer(now(2)))
    const { result, rerender } = open(null)
    await settle()
    rerender(status(2, { commands: undefined }))
    await settle()
    rerender(status(2, { missing: { settings: 'failed' } }))
    await settle()
    expect(fetchMock).not.toHaveBeenCalled()
    for (const gate of [status(), status(), null, status()]) {
      rerender(gate)
      await settle()
    }
    expect(fetchMock.mock.calls.map((c) => c[0])).toEqual([
      '/api/mux/gate/slots',
    ])
    expect(result.current.slots).toEqual(now(2))
    expect(result.current.save).toEqual({ is: 'idle' })
    fetchMock.mockImplementation(async () => answer(now(4)))
    rerender(status(4))
    await settle()
    expect(result.current.slots?.slots).toBe(4)
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it('asks again after a read that failed, not one the machine does not know', async () => {
    fetchMock.mockImplementationOnce(async () => answer({ error: 'x' }, 500))
    fetchMock.mockImplementationOnce(async () => answer(now(2)))
    const first = open()
    await settle()
    expect(first.result.current.slots).toBeNull()
    first.rerender(status())
    await settle()
    expect(first.result.current.slots).toEqual(now(2))
    first.unmount()
    fetchMock.mockReset()
    fetchMock.mockImplementation(async () => answer({ error: 'x' }, 404))
    const old = open()
    await settle()
    old.rerender(status())
    old.result.current.refresh()
    await settle()
    expect(old.result.current.slots).toBeNull()
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('takes the number from the answer to a save, one save at a time', async () => {
    let done = (_: Response) => {}
    fetchMock.mockImplementationOnce(async () => answer(now(2)))
    const { result, rerender } = open()
    await settle()
    fetchMock.mockImplementationOnce(
      () =>
        new Promise((r) => {
          done = r
        }),
    )
    let first: Promise<boolean> | undefined
    let second: Promise<boolean> | undefined
    act(() => {
      first = result.current.set(3)
      second = result.current.set(4)
    })
    expect(result.current.save).toEqual({ is: 'saving' })
    // No read while it saves
    rerender(status(3))
    done(answer(now(3)))
    await settle()
    expect(await first).toBe(true)
    expect(await second).toBe(false)
    expect(result.current.save).toEqual({ is: 'saved' })
    expect(result.current.slots?.slots).toBe(3)
    expect(fetchMock).toHaveBeenCalledTimes(2)
    expect(fetchMock.mock.calls[1][1]).toMatchObject({
      method: 'PUT',
      body: '{"slots":3}',
    })
    fetchMock.mockImplementationOnce(async () => answer(now(2)))
    await act(async () => {
      await result.current.set(null)
    })
    expect(fetchMock.mock.calls[2][1].body).toBe('{"slots":null}')
  })

  it('tells how a save ended, and reads the number again', async () => {
    fetchMock.mockImplementationOnce(async () => answer(now(2)))
    const { result } = open()
    await settle()
    const ends: [() => Promise<Response>, object][] = [
      [
        async () => answer({ code: 'gate_settings_unreadable' }, 409),
        { is: 'refused', code: 'gate_settings_unreadable' },
      ],
      [async () => answer({ error: 'x' }, 500), { is: 'failed' }],
      [async () => new Response('<html>', { status: 502 }), { is: 'unsure' }],
      [async () => Promise.reject(new TypeError('x')), { is: 'unsure' }],
      [async () => new Response('<html>'), { is: 'unsure' }],
    ]
    let slots = 4
    for (const [put, end] of ends) {
      slots++
      fetchMock.mockImplementationOnce(put)
      fetchMock.mockImplementationOnce(async () => answer(now(slots)))
      let ok = true
      await act(async () => {
        ok = await result.current.set(3)
      })
      await settle()
      expect(ok).toBe(false)
      expect(result.current.save).toEqual(end)
      expect(result.current.slots?.slots).toBe(slots)
    }
  })

  it('reads anew when asked, and after that failed with the next status', async () => {
    fetchMock.mockImplementationOnce(async () => answer(now(2)))
    const { result, rerender } = open()
    await settle()
    fetchMock.mockImplementationOnce(async () => answer({}, 500))
    act(() => {
      result.current.refresh()
      // One read at a time
      result.current.refresh()
    })
    await settle()
    expect(fetchMock).toHaveBeenCalledTimes(2)
    expect(result.current.slots).toEqual(now(2))
    fetchMock.mockImplementationOnce(async () =>
      answer({ ...now(2), custom: true }),
    )
    rerender(status())
    await settle()
    expect(result.current.slots?.custom).toBe(true)
  })

  it('lets only the read after a failed save count as going on', async () => {
    fetchMock.mockImplementationOnce(async () => answer(now(2)))
    const { result, rerender } = open()
    await settle()
    const done: ((r: Response) => void)[] = []
    fetchMock.mockImplementation(() => new Promise((r) => done.push(r)))
    rerender(status(3))
    act(() => {
      void result.current.set(4)
    })
    done[1](answer({}, 502))
    await settle()
    // The read from before the save ends, in either way: the one after it goes on
    done[0](answer({}, 500))
    await settle()
    rerender(status(5))
    await settle()
    expect(fetchMock).toHaveBeenCalledTimes(4)
    done[2](answer(now(5)))
    await settle()
    expect(result.current.slots?.slots).toBe(5)
  })

  it('keeps nothing of a read that began before a save, nor after unmount', async () => {
    const done: ((r: Response) => void)[] = []
    fetchMock.mockImplementation(() => new Promise((r) => done.push(r)))
    const { result, unmount } = open()
    let saved: Promise<boolean> | undefined
    act(() => {
      saved = result.current.set(3)
    })
    done[1](answer(now(3)))
    await settle()
    done[0](answer(now(2)))
    await settle()
    expect(await saved).toBe(true)
    expect(result.current.slots?.slots).toBe(3)
    act(() => {
      saved = result.current.set(5)
    })
    unmount()
    done[2](answer({}, 500))
    await settle()
    expect(await saved).toBe(false)
    expect(fetchMock).toHaveBeenCalledTimes(3)
    const gone = open()
    gone.unmount()
    done[3](answer(now(2)))
    await settle()
    expect(gone.result.current.slots).toBeNull()
  })
})
