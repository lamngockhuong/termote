import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Session, SessionGroup } from '../types/session'
import {
  NEXT_WAITING_EVENT,
  NEXT_WAITING_REFRESH_MS,
  useDesktopNextWaiting,
} from './use-desktop-next-waiting'

const waitingTab = (id: string, pane: string, groupId = 'g1') =>
  ({
    id,
    name: id,
    icon: '',
    description: '',
    groupId,
    panes: [{ id: pane, agentStatus: 'blocked' }],
  }) as Session

const groups = [{ id: 'g1' }, { id: 'g2' }] as SessionGroup[]

function setup(
  over: Partial<Parameters<typeof useDesktopNextWaiting>[0]> = {},
) {
  const open = vi.fn()
  const onNone = vi.fn()
  const refresh = vi.fn(() => Promise.resolve())
  const props = {
    enabled: true,
    machine: false,
    sessions: [waitingTab('t1', '%1')],
    groups,
    activePaneId: '%0',
    hiddenIds: new Set<string>(),
    refresh,
    open,
    onNone,
    ...over,
  }
  const hook = renderHook((p) => useDesktopNextWaiting(p), {
    initialProps: props,
  })
  return { ...hook, props, open, onNone, refresh }
}

const fire = async () => {
  await act(async () => {
    window.dispatchEvent(new Event(NEXT_WAITING_EVENT))
  })
}

beforeEach(() => vi.useFakeTimers())
afterEach(() => vi.useRealTimers())

describe('useDesktopNextWaiting', () => {
  it('reads the panes again, then opens the next one that waits', async () => {
    const { open, onNone, refresh } = setup()
    expect(open).not.toHaveBeenCalled()
    await fire()
    expect(refresh).toHaveBeenCalledTimes(1)
    expect(open).toHaveBeenCalledWith({ sessionId: 't1', paneId: '%1' })
    expect(onNone).not.toHaveBeenCalled()
  })

  it('picks from the list the refresh brought', async () => {
    let resolve: () => void = () => {}
    const refresh = vi.fn(
      () =>
        new Promise<void>((r) => {
          resolve = r
        }),
    )
    const { open, rerender, props } = setup({ sessions: [], refresh })
    await fire()
    expect(open).not.toHaveBeenCalled()
    rerender({ ...props, refresh, sessions: [waitingTab('t2', '%2', 'g2')] })
    await act(async () => resolve())
    expect(open).toHaveBeenCalledWith({ sessionId: 't2', paneId: '%2' })
  })

  it('does not wait long for a refresh that hangs or fails', async () => {
    const hang = vi.fn(() => new Promise<void>(() => {}))
    const { open } = setup({ refresh: hang })
    await fire()
    expect(open).not.toHaveBeenCalled()
    await act(async () => {
      vi.advanceTimersByTime(NEXT_WAITING_REFRESH_MS)
    })
    expect(open).toHaveBeenCalledTimes(1)

    const fail = vi.fn(() => Promise.reject(new Error('down')))
    const second = setup({ refresh: fail })
    await fire()
    expect(second.open).toHaveBeenCalledTimes(1)
  })

  it('says none waits: no pane, a hidden workspace, a machine', async () => {
    for (const over of [
      { sessions: [] },
      { hiddenIds: new Set(['g1']) },
      { machine: true },
    ]) {
      const { open, onNone, unmount } = setup(over)
      await fire()
      expect(open).not.toHaveBeenCalled()
      expect(onNone).toHaveBeenCalledTimes(1)
      unmount()
    }
  })

  it('listens only in the desktop app, and no longer once gone', async () => {
    const off = setup({ enabled: false })
    await fire()
    expect(off.refresh).not.toHaveBeenCalled()
    off.unmount()

    let resolve: () => void = () => {}
    const refresh = vi.fn(
      () =>
        new Promise<void>((r) => {
          resolve = r
        }),
    )
    const { open, onNone, unmount } = setup({ refresh })
    await fire()
    unmount()
    await act(async () => resolve())
    await fire()
    expect(refresh).toHaveBeenCalledTimes(1)
    expect(open).not.toHaveBeenCalled()
    expect(onNone).not.toHaveBeenCalled()
  })
})
