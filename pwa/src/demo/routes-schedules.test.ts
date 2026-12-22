import { beforeEach, describe, expect, it } from 'vitest'
import type { Schedule } from '../hooks/use-mux-api'
import { route } from './router'
import { createState, type DemoState } from './state'

const URL_BASE = 'http://127.0.0.1/api/mux'
// Thursday 2026-12-17, 08:00 UTC
const NOW = Date.parse('2026-12-17T08:00:00Z')
// The fixtures' schedules and proposal (fixtures/schedules.ts)
const NIGHTLY = '5c4e3a2b1d0f9e8d'
const WEEKLY = '6d5f4b3c2e1a0f9e'
const PROPOSAL = '7e6a5c4d3f2b1a0c'

const INPUT = {
  title: 'Docs check',
  cron: ' 0  6 * * 1-5 ',
  timezone: 'UTC',
  workspace: 'w1',
  prompt: 'Read the docs for broken links',
  run: { kind: 'codex', mode: 'read-only', branch: 'docs', base: 'main' },
  keep: 2,
}

describe('demo schedule routes', () => {
  let state: DemoState
  const call = async (method: string, path: string, body?: unknown) => {
    const res = await route(
      state,
      method,
      new URL(URL_BASE + path),
      body === undefined ? undefined : JSON.stringify(body),
    )
    return { status: res.status, body: await res.json() }
  }
  const list = async () => (await call('GET', '/schedules')).body
  const get = async (id: string): Promise<Schedule> =>
    (await list()).schedules.find((s: Schedule) => s.id === id)

  beforeEach(() => {
    state = createState(() => NOW)
  })

  it('lists the schedules with their next run, and the proposal', async () => {
    const body = await list()
    expect(body).toMatchObject({ readOnly: false, canGrant: true })
    const nightly = body.schedules[0] as Schedule
    expect(nightly).toMatchObject({
      id: NIGHTLY,
      repoLabel: 'acme-api',
      workspace: 'w1',
      approved: true,
      next: '2026-12-18T02:00:00.000Z',
      jobs: [],
    })
    // plan asks before it acts: it loosens nothing
    expect(nightly.loosens).toBeUndefined()
    expect(nightly.busy).toBeUndefined()
    // Mondays 9:00 in Berlin: 8:00 UTC in winter
    const weekly = body.schedules[1] as Schedule
    expect(weekly).toMatchObject({
      workspace: 'w2',
      next: '2026-12-21T08:00:00.000Z',
      missed: { count: 1, reason: 'late' },
    })
    expect(body.proposals).toEqual([
      expect.objectContaining({ id: PROPOSAL, repoLabel: 'acme-api' }),
    ])
    expect(body.proposals[0]).not.toHaveProperty('repo')
    expect(body.proposals[0].workspace).toBe('w1')
    // Its repository open nowhere: no workspace
    state.groups = state.groups.filter((g) => g.name !== 'acme-api')
    expect((await list()).proposals[0].workspace).toBe('')
    state.scheduleProposals[0].repo = undefined
    expect((await list()).proposals[0].workspace).toBe('')
  })

  it('previews the next runs, and refuses what is not a schedule', async () => {
    const ok = await call(
      'GET',
      '/schedule-preview?cron=*/30+9-10+*+*+*&timezone=Asia/Ho_Chi_Minh',
    )
    expect(ok.body.next).toEqual([
      '2026-12-18T02:00:00.000Z',
      '2026-12-18T02:30:00.000Z',
      '2026-12-18T03:00:00.000Z',
      '2026-12-18T03:30:00.000Z',
      '2026-12-19T02:00:00.000Z',
    ])
    for (const [q, error] of [
      [
        'cron=1+2',
        'a cron expression has 5 fields: minute hour day month weekday',
      ],
      ['', 'a cron expression has 5 fields: minute hour day month weekday'],
      ['cron=0+0+*+*+*&timezone=Mars/Base', 'unknown time zone'],
      ['cron=0+0+*+*+*', 'unknown time zone'],
      ['cron=0+0+30+2+*&timezone=UTC', 'the cron expression is never due'],
    ]) {
      const res = await call('GET', `/schedule-preview?${q}`)
      expect(res).toEqual({
        status: 400,
        body: { code: 'schedule_invalid', error },
      })
    }
  })

  it('makes a schedule under the id the form gave it', async () => {
    const id = '0123456789abcdef'
    const made = await call('POST', '/schedules', { ...INPUT, id })
    expect(made.body.schedule).toMatchObject({ id })
  })

  it('makes a schedule, from a proposal too', async () => {
    const made = await call('POST', '/schedules', {
      ...INPUT,
      proposal: PROPOSAL,
    })
    expect(made.status).toBe(200)
    expect(made.body.schedule).toMatchObject({
      title: 'Docs check',
      cron: '0 6 * * 1-5',
      repoLabel: 'acme-api',
      run: {
        kind: 'codex',
        mode: 'read-only',
        branch: 'docs',
        base: 'main',
        setup: 'full',
      },
      keep: 2,
      enabled: true,
      next: '2026-12-18T06:00:00.000Z',
    })
    expect((await list()).proposals).toEqual([])
    // Saved again from another tab: no second schedule
    const again = await call('POST', '/schedules', {
      ...INPUT,
      proposal: PROPOSAL,
    })
    expect(again).toMatchObject({
      status: 409,
      body: { code: 'proposal_gone' },
    })
    // A day that never comes is refused before it is saved
    expect(
      (await call('POST', '/schedules', { ...INPUT, cron: '0 9 30 2 *' })).body,
    ).toEqual({
      code: 'schedule_invalid',
      error: 'the cron expression is never due',
    })
    // Off, with the defaults
    const off = await call('POST', '/schedules', {
      ...INPUT,
      run: { kind: 'claude', mode: 'bypass', setup: 'none' },
      keep: 0,
      enabled: false,
    })
    expect(off.body.schedule).toMatchObject({
      run: { kind: 'claude', mode: 'bypass', setup: 'none' },
      keep: 5,
      enabled: false,
      loosens: true,
    })
    expect(off.body.schedule.next).toBeUndefined()
    const none = await call('POST', '/schedules', {
      ...INPUT,
      run: { kind: 'opencode', branch: 'x', setup: 'none' },
      keep: undefined,
    })
    expect(none.body.schedule.run).toEqual({
      kind: 'opencode',
      branch: 'x',
      setup: 'none',
    })
  })

  it.each([
    [null, 400, 'schedule_invalid'],
    [{ ...INPUT, title: 3 }, 400, 'schedule_invalid'],
    [{ ...INPUT, title: '  ' }, 400, 'schedule_invalid'],
    [{ ...INPUT, title: 'x'.repeat(181) }, 400, 'schedule_invalid'],
    [{ ...INPUT, cron: 5 }, 400, 'schedule_invalid'],
    [{ ...INPUT, cron: '61 * * * *' }, 400, 'schedule_invalid'],
    [{ ...INPUT, timezone: 7 }, 400, 'schedule_invalid'],
    [{ ...INPUT, prompt: undefined }, 400, 'run_prompt'],
    [{ ...INPUT, prompt: ' ' }, 400, 'run_prompt'],
    [{ ...INPUT, run: undefined }, 400, 'run_invalid'],
    [{ ...INPUT, run: { kind: 'codex', mode: 'plan' } }, 400, 'run_invalid'],
    [{ ...INPUT, run: { kind: 'claude', base: 'main' } }, 400, 'run_invalid'],
    [{ ...INPUT, keep: 51 }, 400, 'schedule_invalid'],
    [{ ...INPUT, keep: 1.5 }, 400, 'schedule_invalid'],
    [{ ...INPUT, keep: -1 }, 400, 'schedule_invalid'],
    [{ ...INPUT, workspace: 'w3' }, 409, 'schedule_no_repo'],
    [{ ...INPUT, workspace: 'w9' }, 409, 'schedule_no_repo'],
  ])('refuses %o', async (body, status, code) => {
    const res = await call('POST', '/schedules', body ?? undefined)
    expect(res.status).toBe(status)
    expect(res.body.code).toBe(code)
  })

  it('keeps up to 50 schedules', async () => {
    for (let i = state.schedules.length; i < 50; i++)
      expect((await call('POST', '/schedules', INPUT)).status).toBe(200)
    const res = await call('POST', '/schedules', INPUT)
    expect(res).toMatchObject({
      status: 409,
      body: { code: 'too_many_schedules' },
    })
  })

  it('changes a schedule as read, and turns it off and on', async () => {
    const before = await get(NIGHTLY)
    const res = await call('PUT', `/schedules/${NIGHTLY}`, {
      ...INPUT,
      updated: before.updated,
      enabled: false,
    })
    expect(res.body.schedule).toMatchObject({
      title: 'Docs check',
      enabled: false,
    })
    expect(res.body.schedule.updated).not.toBe(before.updated)
    // A change keeps it as it was when enabled is not given
    const again = await call('PUT', `/schedules/${NIGHTLY}`, {
      ...INPUT,
      updated: res.body.schedule.updated,
    })
    expect(again.body.schedule.enabled).toBe(false)
    // At the same now, a change still reads as one
    expect(Date.parse(again.body.schedule.updated)).toBeGreaterThan(
      Date.parse(res.body.schedule.updated),
    )
    expect(
      (await call('PUT', `/schedules/${NIGHTLY}`, { ...INPUT, updated: 'old' }))
        .body.code,
    ).toBe('schedule_changed')
    expect((await call('PUT', `/schedules/${NIGHTLY}`, INPUT)).body.code).toBe(
      'schedule_invalid',
    )
    expect(
      (
        await call('PUT', `/schedules/${NIGHTLY}`, {
          ...INPUT,
          title: '',
          updated: 'x',
        })
      ).body.code,
    ).toBe('schedule_invalid')
    expect(
      (await call('PUT', '/schedules/nope', { ...INPUT, updated: 'x' })).status,
    ).toBe(404)
    // A stamp the demo cannot read still gives a newer one
    state.schedules[0].updated = 'odd'
    const odd = await call('PUT', `/schedules/${NIGHTLY}`, {
      ...INPUT,
      updated: 'odd',
    })
    expect(odd.body.schedule.updated).toBe(new Date(NOW).toISOString())
  })

  it('keeps the repository of a schedule changed with no workspace named', async () => {
    const before = await get(WEEKLY)
    state.groups = state.groups.filter((g) => g.name !== 'web')
    const res = await call('PUT', `/schedules/${WEEKLY}`, {
      ...INPUT,
      workspace: '',
      enabled: false,
      updated: before.updated,
    })
    expect(res.body.schedule).toMatchObject({
      repoLabel: 'web',
      enabled: false,
    })
    expect(res.body.schedule.workspace).toBeUndefined()
    // A new one names its workspace
    expect(
      (await call('POST', '/schedules', { ...INPUT, workspace: '' })).body.code,
    ).toBe('schedule_no_repo')
  })

  it('removes a schedule as read', async () => {
    const s = await get(NIGHTLY)
    expect((await call('DELETE', `/schedules/${NIGHTLY}`)).body.code).toBe(
      'schedule_invalid',
    )
    expect(
      (await call('DELETE', `/schedules/${NIGHTLY}?updated=old`)).body.code,
    ).toBe('schedule_changed')
    expect((await call('DELETE', '/schedules/nope?updated=x')).status).toBe(404)
    const ok = await call(
      'DELETE',
      `/schedules/${NIGHTLY}?updated=${encodeURIComponent(s.updated)}`,
    )
    expect(ok.body).toEqual({ ok: true })
    expect((await list()).schedules.map((x: Schedule) => x.id)).toEqual([
      WEEKLY,
    ])
  })

  it('runs a missed run as the job of that run, once at a time, or skips it', async () => {
    const seen = () => ({
      at: state.schedules[1].missed?.at ?? 'none',
      count: state.schedules[1].missed?.count ?? 1,
    })
    expect(
      (await call('POST', `/schedules/${WEEKLY}/missed`, { action: 'go' })).body
        .code,
    ).toBe('schedule_invalid')
    expect(
      (await call('POST', `/schedules/${WEEKLY}/missed`, { action: 'run' }))
        .body.code,
    ).toBe('schedule_invalid')
    expect(
      (
        await call('POST', '/schedules/nope/missed', {
          action: 'run',
          ...seen(),
        })
      ).status,
    ).toBe(404)
    expect(
      (
        await call('POST', `/schedules/${NIGHTLY}/missed`, {
          action: 'skip',
          ...seen(),
        })
      ).body.code,
    ).toBe('schedule_no_missed')
    // Another miss folded in since the user saw it
    expect(
      (
        await call('POST', `/schedules/${WEEKLY}/missed`, {
          action: 'run',
          ...seen(),
          count: seen().count + 1,
        })
      ).body.code,
    ).toBe('schedule_changed')
    const s = state.schedules[1]
    s.missed = { at: '2026-12-14T09:00:00Z', count: 1, reason: 'late' }
    s.timezone = 'Asia/Ho_Chi_Minh'
    s.run = { kind: 'claude', branch: 'changelog', base: 'main' }
    s.lastFire = undefined
    const before = s.updated
    const jobs = state.jobs.length
    const run = await call('POST', `/schedules/${WEEKLY}/missed`, {
      action: 'run',
      ...seen(),
    })
    expect(run.body.job).toBe(state.jobs[jobs].id)
    expect(state.jobs[jobs]).toMatchObject({
      title: 'Weekly changelog 2026-12-14 16:00',
      state: 'todo',
      workspace: 'w2',
      createdBy: `schedule:${WEEKLY}`,
      created: new Date(NOW).toISOString(),
      run: {
        kind: 'claude',
        worktree: { branch: 'changelog-20261214-1600', base: 'main' },
        setup: 'full',
      },
    })
    expect(run.body.schedule).toMatchObject({
      busy: true,
      lastFire: '2026-12-14T09:00:00.000Z',
      jobs: [
        {
          id: run.body.job,
          title: 'Weekly changelog 2026-12-14 16:00',
          state: 'todo',
        },
      ],
    })
    expect(run.body.schedule.missed).toBeUndefined()
    expect(run.body.schedule.updated > before).toBe(true)
    // Missed again while that one is to do; a later last run stays
    s.missed = { at: '2026-12-01T09:00:00Z', count: 1, reason: 'failed' }
    expect(
      (
        await call('POST', `/schedules/${WEEKLY}/missed`, {
          action: 'run',
          ...seen(),
        })
      ).body.code,
    ).toBe('schedule_overlap')
    const stamped = s.updated
    const skip = await call('POST', `/schedules/${WEEKLY}/missed`, {
      action: 'skip',
      ...seen(),
    })
    expect(skip.body.schedule.missed).toBeUndefined()
    expect(skip.body.schedule.updated > stamped).toBe(true)
    // Its workspace closed
    s.missed = { at: 'a', count: 1, reason: 'late' }
    state.groups = state.groups.filter((g) => g.name !== 'web')
    expect(
      (
        await call('POST', `/schedules/${WEEKLY}/missed`, {
          action: 'run',
          ...seen(),
        })
      ).body.code,
    ).toBe('schedule_repo_closed')
    expect((await get(WEEKLY)).workspace).toBeUndefined()
  })

  it('makes a job of a run with no branch or zone it can read, as the server does', async () => {
    const s = state.schedules[1]
    s.missed = { at: '2026-12-14T09:00:00Z', count: 1, reason: 'late' }
    s.timezone = 'Mars/Base'
    s.run = { kind: 'codex', mode: 'read-only' }
    s.lastFire = '2026-12-16T09:00:00Z'
    s.jobs = []
    const run = await call('POST', `/schedules/${WEEKLY}/missed`, {
      action: 'run',
      at: s.missed.at,
      count: 1,
    })
    const job = state.jobs.find((j) => j.id === run.body.job)
    expect(job).toMatchObject({
      title: 'Weekly changelog 2026-12-14 09:00',
      run: { kind: 'codex', mode: 'read-only', setup: 'full' },
    })
    expect(job?.run?.worktree).toBeUndefined()
    expect(s.lastFire).toBe('2026-12-16T09:00:00Z')
  })

  it('offers the finished jobs past the keep for cleanup, and drops a removed one', async () => {
    const s = state.schedules[0]
    s.keep = 1
    s.jobs = ['gone', ...state.jobs.slice(0, 3).map((j) => j.id)]
    for (const j of state.jobs.slice(0, 3)) j.state = 'done'
    const view = await get(NIGHTLY)
    expect(view.jobs.map((j) => j.id)).toEqual(s.jobs.slice(1))
    expect(view.stale).toEqual(s.jobs.slice(2))
    expect(view.busy).toBeUndefined()
  })

  it('shows no next run for a schedule it cannot read', async () => {
    state.schedules[0].cron = 'bad'
    state.schedules[1].timezone = 'Mars/Base'
    state.schedules[1].run = { kind: 'aider' }
    const [a, b] = (await list()).schedules as Schedule[]
    expect(a.next).toBeUndefined()
    expect(b.next).toBeUndefined()
    expect(b.loosens).toBeUndefined()
  })

  it('dismisses a proposal once', async () => {
    expect(
      (await call('DELETE', `/schedule-proposals/${PROPOSAL}`)).body,
    ).toEqual({ ok: true })
    expect(
      (await call('DELETE', `/schedule-proposals/${PROPOSAL}`)).body.code,
    ).toBe('proposal_gone')
  })
})
