import { describe, expect, it } from 'vitest'
import type { Ask, Job } from '../hooks/use-mux-api'
import type { Session } from '../types/session'
import {
  asksWithShownPanes,
  jobsWithShownPanes,
  shownPaneRef,
} from './pane-ref'

const tab = (paneId: string, over: Partial<Session> = {}): Session => ({
  id: `t${paneId}`,
  name: '3',
  icon: '',
  description: '',
  groupId: 'w1',
  panes: [{ id: paneId, label: 'claude', hasAgent: true }],
  ...over,
})
const GROUPS = [{ id: 'w1', name: 'api' }]
const TITLED = [tab('p0'), tab('p1', { autoName: 'Fix the login' })]

const job = (over: Partial<Job> = {}): Job => ({
  id: 'j',
  title: 'job',
  state: 'active',
  updated: 'u',
  live: { status: 'idle', paneId: 'p1', ref: 'api/3' },
  ...over,
})

describe('shownPaneRef', () => {
  it("names a pane by its workspace and its tab's title", () => {
    expect(shownPaneRef('api/3', 'p1', TITLED, GROUPS)).toBe(
      'api / Fix the login',
    )
    expect(shownPaneRef('api/3', 'p1', TITLED)).toBe('Fix the login')
  })

  it("keeps the server's name when nothing else is shown", () => {
    expect(shownPaneRef('api/3', 'p0', TITLED, GROUPS)).toBe('api/3')
    expect(shownPaneRef('api/3', 'p9', TITLED, GROUPS)).toBe('api/3')
    expect(shownPaneRef('api/3', undefined, TITLED, GROUPS)).toBe('api/3')
    const named = tab('p1', {
      autoName: 'Fix the login',
      panes: [{ id: 'p1', label: 'lead', name: 'lead', hasAgent: true }],
    })
    expect(shownPaneRef('api/lead', 'p1', [named], GROUPS)).toBe('api/lead')
  })
})

describe('jobsWithShownPanes', () => {
  it('names the panes of the agent and the orchestrator, not what is kept', () => {
    const agent = { key: 'k', paneId: 'p1', kind: 'claude', ref: 'api/3' }
    const [shown] = jobsWithShownPanes(
      [
        job({
          agent,
          owners: [
            { role: 'started', status: 'running', paneId: 'p1', ref: 'api/3' },
          ],
        }),
      ],
      TITLED,
      GROUPS,
    )
    expect(shown.live.ref).toBe('api / Fix the login')
    expect(shown.owners?.[0].ref).toBe('api / Fix the login')
    expect(shown.agent).toBe(agent)
  })

  it('leaves an agent that is gone as recorded: another may run there', () => {
    const gone = job({
      live: { status: 'gone', paneId: 'p1', ref: 'api/3' },
      owners: [{ role: 'started', status: 'gone' }],
    })
    expect(jobsWithShownPanes([gone], TITLED, GROUPS)[0]).toBe(gone)
  })
})

describe('asksWithShownPanes', () => {
  it('names the pane of an orchestrator that still runs', () => {
    const ask = (status: 'running' | 'gone'): Ask => ({
      id: 'Q1',
      state: 'open',
      created: 'c',
      updated: 'u',
      live: { status, paneId: 'p1', ref: 'api/3' },
    })
    const gone = ask('gone')
    const plain: Ask = { ...gone, live: undefined }
    const [a, b, c] = asksWithShownPanes(
      [ask('running'), gone, plain],
      TITLED,
      GROUPS,
    )
    expect(a.live?.ref).toBe('api / Fix the login')
    expect(b).toBe(gone)
    expect(c).toBe(plain)
    const untitled = ask('running')
    expect(asksWithShownPanes([untitled], [tab('p1')], GROUPS)[0]).toBe(
      untitled,
    )
  })
})
