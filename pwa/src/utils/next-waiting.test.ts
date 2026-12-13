import { describe, expect, it } from 'vitest'
import type { Session, SessionGroup } from '../types/session'
import { nextWaiting } from './next-waiting'

const tab = (
  id: string,
  groupId: string | undefined,
  panes: [string, string?][] | { paneId?: string; status?: string },
): Session =>
  Array.isArray(panes)
    ? ({
        id,
        name: id,
        icon: '',
        description: '',
        groupId,
        panes: panes.map(([p, status]) => ({ id: p, agentStatus: status })),
      } as Session)
    : ({
        id,
        name: id,
        icon: '',
        description: '',
        groupId,
        paneId: panes.paneId,
        agentStatus: panes.status,
      } as Session)

const groups = [{ id: 'g1' }, { id: 'g2' }] as SessionGroup[]
const none = new Set<string>()

describe('nextWaiting', () => {
  // Listed by the server out of the sidebar's order: g2's tab first
  const sessions = [
    tab('t3', 'g2', [['%5', 'blocked']]),
    tab('t1', 'g1', [
      ['%1', 'working'],
      ['%2', 'done'],
    ]),
    tab('t2', 'g1', [['%3', 'blocked']]),
    tab('t4', undefined, { paneId: '%9', status: 'done' }),
  ]

  it('is none when no agent waits', () => {
    expect(nextWaiting([], groups, undefined, none)).toBeUndefined()
    expect(
      nextWaiting([tab('t1', 'g1', [['%1', 'working']])], groups, '%1', none),
    ).toBeUndefined()
  })

  it('goes in the sidebar order, after the pane on screen', () => {
    expect(nextWaiting(sessions, groups, '%1', none)).toEqual({
      sessionId: 't1',
      paneId: '%2',
    })
    expect(nextWaiting(sessions, groups, '%2', none)).toEqual({
      sessionId: 't2',
      paneId: '%3',
    })
    expect(nextWaiting(sessions, groups, '%3', none)).toEqual({
      sessionId: 't3',
      paneId: '%5',
    })
    // A tab without its panes listed, then round to the start
    expect(nextWaiting(sessions, groups, '%5', none)).toEqual({
      sessionId: 't4',
      paneId: '%9',
    })
    expect(nextWaiting(sessions, groups, '%9', none)).toEqual({
      sessionId: 't1',
      paneId: '%2',
    })
  })

  it('starts at the first one when the pane on screen is not listed', () => {
    for (const current of [undefined, '%77']) {
      expect(nextWaiting(sessions, groups, current, none)).toEqual({
        sessionId: 't1',
        paneId: '%2',
      })
    }
  })

  it('opens the pane on screen again when it is the only one waiting', () => {
    const one = [tab('t1', 'g1', [['%1', 'blocked']])]
    expect(nextWaiting(one, groups, '%1', none)).toEqual({
      sessionId: 't1',
      paneId: '%1',
    })
  })

  it('never opens a hidden workspace', () => {
    expect(nextWaiting(sessions, groups, '%1', new Set(['g1']))).toEqual({
      sessionId: 't3',
      paneId: '%5',
    })
    const hiddenOnly = [tab('t1', 'g1', [['%1', 'blocked']])]
    expect(
      nextWaiting(hiddenOnly, groups, undefined, new Set(['g1'])),
    ).toBeUndefined()
  })

  it('lists the tabs in their order without workspaces', () => {
    const flat = [
      tab('a', undefined, { paneId: '%1', status: 'idle' }),
      tab('b', undefined, { status: 'blocked' }),
    ]
    expect(nextWaiting(flat, [], '%1', none)).toEqual({ sessionId: 'b' })
  })
})
