import { describe, expect, it } from 'vitest'
import type { Ask, Job, JobOwner, RemoteOwned } from '../hooks/use-mux-api'
import { jobOwnedByPane, orchestratorsByPane } from './orchestrators'

const run = (paneId: string, role: JobOwner['role'] = 'started'): JobOwner => ({
  role,
  status: 'running',
  paneId,
  ref: `app/${paneId}`,
})

function job(id: string, over: Partial<Job> = {}): Job {
  return { id, title: id, state: 'todo', updated: 'u', live: {}, ...over }
}

function ask(id: string, over: Partial<Ask> = {}): Ask {
  return {
    id,
    state: 'open',
    created: 'c',
    live: { status: 'running', paneId: '%1' },
    ...over,
  }
}

const NONE: ReadonlySet<string> = new Set()

describe('orchestratorsByPane', () => {
  it('counts the jobs a pane started or made, and its open asks', () => {
    const jobs = [
      job('j1', { owners: [run('%1'), run('%2', 'created')] }),
      job('j2', { owners: [run('%2', 'created')] }),
    ]
    const got = orchestratorsByPane(jobs, [ask('Q1')], [], NONE)
    expect(got.get('%1')).toEqual({ jobs: ['j1'], asks: ['Q1'], remote: 0 })
    expect(got.get('%2')).toEqual({ jobs: ['j1', 'j2'], asks: [], remote: 0 })
  })

  it('leaves out a gone owner, a finished job and a closed or gone ask', () => {
    const jobs = [
      job('j1', { owners: [{ role: 'started', status: 'gone' }] }),
      job('j2', { state: 'done', owners: [run('%1')] }),
      job('j3', { state: 'abandoned', owners: [run('%1')] }),
      job('j4', { owners: [{ role: 'started', status: 'running' }] }),
      job('j5'),
    ]
    const asks = [
      ask('Q1', { live: { status: 'gone', paneId: '%1' } }),
      ask('Q2', { state: 'answered' }),
      ask('Q3', { live: undefined }),
    ]
    expect(orchestratorsByPane(jobs, asks, [], NONE).size).toBe(0)
  })

  it('leaves out the jobs and asks of hidden workspaces', () => {
    const jobs = [
      job('j1', { workspace: 'w1', owners: [run('%1')] }),
      job('j2', { workspace: 'w2', owners: [run('%1')] }),
    ]
    const asks = [ask('Q1', { job: 'j1' }), ask('Q2', { job: 'j2' })]
    const got = orchestratorsByPane(jobs, asks, [], new Set(['w1']))
    expect(got.get('%1')).toEqual({ jobs: ['j2'], asks: ['Q2'], remote: 0 })
  })

  it('counts the machine jobs apart, with a running owner only', () => {
    const row = (owner: JobOwner): RemoteOwned => ({
      machine: 'm',
      machineLabel: 'Pi',
      job: '0123456789abcdef',
      owner,
    })
    const got = orchestratorsByPane(
      [],
      [],
      [
        row(run('%3')),
        row(run('%3')),
        row({ role: 'started', status: 'gone' }),
      ],
      NONE,
    )
    expect([...got.keys()]).toEqual(['%3'])
    expect(got.get('%3')).toEqual({ jobs: [], asks: [], remote: 2 })
  })

  it('counts a job once for a pane that both made and started it', () => {
    const jobs = [job('j1', { owners: [run('%1'), run('%1', 'created')] })]
    expect(orchestratorsByPane(jobs, [], [], NONE).get('%1')?.jobs).toEqual([
      'j1',
    ])
  })
})

describe('jobOwnedByPane', () => {
  it('is any running owner', () => {
    const j = job('j1', {
      owners: [run('%1'), { role: 'created', status: 'gone' }],
    })
    expect(jobOwnedByPane(j, '%1')).toBe(true)
    expect(jobOwnedByPane(j, '%2')).toBe(false)
    expect(jobOwnedByPane(job('j2'), '%1')).toBe(false)
  })
})
