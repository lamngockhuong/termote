import { beforeEach, describe, expect, it } from 'vitest'
import type { Job } from '../hooks/use-mux-api'
import { route } from './router'
import { createState, type DemoState } from './state'

const URL_BASE = 'http://127.0.0.1/api/mux'

// The fixture's jobs (fixtures/jobs.ts)
const DARK = 'a0b1c2d3e4f50617'
const RATE = 'c2d3e4f506172839'
const DOCS = 'd3e4f5061728394a'
const NOTES = 'e4f5061728394a5b'
const BLOG = 'f5061728394a5b6c'
const SEARCH = '061728394a5b6c7d'
// Done 28 days ago, close to the server's keep time
const OLD = '728394a5b6c7d8e9'

describe('demo plan routes: priority, dependencies and workspace', () => {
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
  const jobs = async (): Promise<Job[]> =>
    (await call('GET', '/jobs?all=1')).body.jobs
  const get = async (id: string) =>
    (await jobs()).find((j) => j.id === id) as Job
  const patch = async (id: string, change: Record<string, unknown>) =>
    call('PATCH', `/jobs/${id}`, {
      ...change,
      updated: (await get(id)).updated,
    })

  beforeEach(() => {
    const now = Date.parse('2026-11-24T08:00:00Z')
    state = createState(() => now)
  })

  it('lists the jobs by priority with what each waits on', async () => {
    const res = await call('GET', '/jobs?all=1')
    expect(res.body.jobFields).toEqual([
      'priority',
      'after',
      'workspace',
      'issue',
    ])
    expect(res.body.jobs.map((j: Job) => j.id)).toEqual([
      RATE,
      NOTES,
      SEARCH,
      DARK,
      DOCS,
      OLD,
      BLOG,
    ])
    const notes = await get(NOTES)
    expect(notes.waitsOn).toEqual([DOCS])
    expect(notes.ready).toBeUndefined()
    expect((await get(SEARCH)).ready).toBe(true)
    // A dependency done no longer holds the job; a failed one flags it
    await patch(DOCS, { state: 'done' })
    expect((await get(NOTES)).ready).toBe(true)
    await patch(NOTES, { state: 'failed' })
    expect(await get(BLOG)).toMatchObject({
      waitsOn: [NOTES],
      waitsOnFailed: [NOTES],
    })
    // Only unfinished jobs without all=1
    const open = (await call('GET', '/jobs')).body.jobs as Job[]
    expect(open.some((j) => j.id === DOCS)).toBe(false)
  })

  it('adds a job with its priority, dependencies and workspace', async () => {
    const res = await call('POST', '/jobs', {
      title: 'New',
      priority: 'high',
      after: [SEARCH, SEARCH],
      workspace: 'w2',
    })
    expect(res.status).toBe(201)
    expect(res.body.job).toMatchObject({
      priority: 'high',
      after: [SEARCH],
      waitsOn: [SEARCH],
      workspace: 'w2',
    })
    const plain = await call('POST', '/jobs', {
      title: 'Plain',
      priority: 'normal',
      after: [],
      workspace: '',
    })
    expect(plain.body.job.priority).toBeUndefined()
    expect(plain.body.job.after).toBeUndefined()
    expect(plain.body.job.workspace).toBeUndefined()
  })

  it.each([
    [{ priority: 'urgent' }, 400, 'job_invalid'],
    [{ after: 'x' }, 400, 'job_invalid'],
    [{ after: ['nope'] }, 400, 'job_invalid'],
    [{ after: ['ffffffffffffffff'] }, 409, 'job_after_missing'],
    [
      {
        after: Array.from({ length: 21 }, (_, i) =>
          i.toString(16).padStart(16, '0'),
        ),
      },
      400,
      'job_invalid',
    ],
    [{ workspace: 3 }, 400, 'job_invalid'],
    [{ workspace: 'w9' }, 409, 'job_workspace_unknown'],
  ])('refuses a new job with %j', async (order, status, code) => {
    const res = await call('POST', '/jobs', { title: 'T', ...order })
    expect(res.status).toBe(status)
    expect(res.body.code).toBe(code)
  })

  it('changes them, with a history line each, refusing a cycle and itself', async () => {
    expect((await patch(BLOG, { priority: 'high' })).body.job.priority).toBe(
      'high',
    )
    let job = (await patch(BLOG, { priority: 'normal', after: [SEARCH] })).body
      .job as Job
    expect(job.priority).toBeUndefined()
    expect(job.after).toEqual([SEARCH])
    job = (await patch(BLOG, { workspace: 'w1' })).body.job
    expect(job.workspace).toBe('w1')
    job = (await patch(BLOG, { workspace: '', after: [] })).body.job
    expect(job.workspace).toBeUndefined()
    expect(job.after).toBeUndefined()
    expect(job.events?.slice(-6).map((e) => [e.kind, e.text])).toEqual([
      ['priority', 'high'],
      ['priority', 'normal'],
      ['after', `+${SEARCH} -${NOTES}`],
      ['workspace', 'w1'],
      ['after', `-${SEARCH}`],
      ['workspace', ''],
    ])
    // The same again changes nothing
    const n = (await get(BLOG)).events?.length
    await patch(BLOG, { priority: 'normal', after: [], workspace: '' })
    expect((await get(BLOG)).events?.length).toBe(n)
    // Docs waiting on the blog post would close the circle: the blog post
    // waits on the notes, which wait on the docs
    await patch(BLOG, { after: [NOTES] })
    expect((await patch(DOCS, { after: [BLOG] })).body.code).toBe('job_cycle')
    expect((await patch(NOTES, { after: [NOTES] })).body.code).toBe(
      'job_invalid',
    )
  })

  it('keeps the workspace of a started job, and gives a new agent its own', async () => {
    // An agent, or a worktree
    expect((await patch(RATE, { workspace: 'w2' })).body.code).toBe(
      'job_workspace_bound',
    )
    expect((await patch(DOCS, { workspace: 'w2' })).body.code).toBe(
      'job_workspace_bound',
    )
    // The same workspace is no change
    expect((await patch(RATE, { workspace: 'w1' })).status).toBe(200)
    // A job given its first agent takes the agent's workspace
    const job = (await patch(SEARCH, { pane: 'w1:p1' })).body.job as Job
    expect(job.workspace).toBe('w1')
    expect(job.events?.map((e) => e.kind)).toContain('workspace')
    // Another workspace with the pane is refused
    expect(
      (await patch(BLOG, { pane: 'w1:p1', workspace: 'w2' })).body.code,
    ).toBe('job_workspace_bound')
    expect((await patch(BLOG, { pane: 'nope' })).body.code).toBe('job_no_agent')
  })

  it('lists the issues of a workspace and makes a job from one', async () => {
    let res = await call('GET', '/jobs/issues?workspace=w1')
    expect(res.body.repo).toBe('github.com/acme/api')
    expect(res.body.issues.map((i: { number: number }) => i.number)).toEqual([
      214, 209, 197,
    ])
    res = await call('GET', '/jobs/issues?workspace=w1&q=%23209')
    expect(res.body.issues).toHaveLength(1)
    res = await call('GET', '/jobs/issues?workspace=w1&q=pagination%20v2')
    expect(res.body.issues.map((i: { number: number }) => i.number)).toEqual([
      197,
    ])
    expect(
      (await call('GET', '/jobs/issues?workspace=w1&q=a%20OR%20b')).body.code,
    ).toBe('issue_bad_query')
    expect(
      (await call('GET', '/jobs/issues?workspace=w1&q=%22x')).body.code,
    ).toBe('issue_bad_query')
    expect((await call('GET', '/jobs/issues?workspace=nope')).status).toBe(409)

    // A trusted author's title names the job; a stranger's never does
    res = await call('POST', '/jobs', { issue: 214, workspace: 'w1' })
    expect(res.status).toBe(201)
    expect(res.body.job).toMatchObject({
      title: 'Rate limit the login endpoint',
      issue: { number: 214, url: 'https://github.com/acme/api/issues/214' },
    })
    res = await call('POST', '/jobs', { issue: 209, workspace: 'w1' })
    expect(res.body.job.title).toBe('Issue acme/api#209')
    res = await call('POST', '/jobs', {
      title: 'Mine',
      issue: 209,
      workspace: 'w1',
    })
    expect(res.body.job.title).toBe('Mine')
    expect((await call('POST', '/jobs', { issue: 209 })).body.code).toBe(
      'job_invalid',
    )
    expect(
      (await call('POST', '/jobs', { issue: 5, workspace: 'w1' })).body.code,
    ).toBe('issue_not_found')
    expect(
      (await call('POST', '/jobs', { issue: 'x', workspace: 'w1' })).body.code,
    ).toBe('job_invalid')

    // Given, changed and cleared before it starts; kept after
    const id = res.body.job.id as string
    let job = (await patch(id, { issue: 197 })).body.job as Job
    expect(job.issue?.number).toBe(197)
    expect((await patch(id, { issue: 197 })).status).toBe(200)
    job = (await patch(id, { issue: null })).body.job as Job
    expect(job.issue).toBeUndefined()
    expect(
      job.events?.filter((e) => e.kind === 'issue').map((e) => e.text),
    ).toEqual(['acme/api#197', '-acme/api#197'])
    await patch(id, { issue: 214 })
    // Another workspace drops it
    job = (await patch(id, { workspace: 'w2' })).body.job as Job
    expect(job.issue).toBeUndefined()
    expect((await patch(RATE, { issue: 214 })).body.code).toBe(
      'job_issue_bound',
    )
    expect((await patch(id, { issue: 214, pane: 'w1:p1' })).body.code).toBe(
      'job_issue_bound',
    )
  })
})

describe('demo plan routes: a cleanup waiting on .env files', () => {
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
  // One given to the job's agent, still running
  const grant = () => ({
    id: 'g1',
    agent: { key: 'k', paneId: 'p', kind: 'claude' },
    kind: 'bash' as const,
    prefix: 'npm test',
    created: '2026-11-24T08:00:00Z',
    expires: '2026-11-24T09:00:00Z',
  })
  const waiting = () => {
    const j = state.jobs.find((x) => x.id === DARK)!
    j.envConfirm = { files: ['.env.local', 'app/.env'], at: 'x' }
    return j
  }

  beforeEach(() => {
    state = createState(() => Date.parse('2026-11-24T08:00:00Z'))
  })

  it('runs the cleanup on the names that wait, else says why', async () => {
    const path = `/jobs/${DARK}/finish/env`
    let res = await call('POST', path, { updated: 'x', files: ['.env'] })
    expect(res.body.code).toBe('finish_env_none')
    const j = waiting()
    j.grants = [grant()]
    res = await call('POST', path, {
      updated: j.updated,
      files: ['.env.local'],
    })
    expect(res.body.code).toBe('finish_env_changed')
    res = await call('POST', path, { updated: j.updated, files: 'x' })
    expect(res.body.code).toBe('finish_env_changed')
    res = await call('POST', path, {
      updated: 'old',
      files: ['app/.env', '.env.local'],
    })
    expect(res.body.code).toBe('job_conflict')
    res = await call('POST', path, {
      updated: j.updated,
      files: ['app/.env', '.env.local'],
    })
    expect(res.status).toBe(200)
    expect(res.body.worktreeRemoved).toBe(true)
    expect(res.body.job.state).toBe('done')
    expect(j.grants[0].revoked).toBeTruthy()
    expect(res.body.job.envConfirm).toBeUndefined()
    expect(res.body.job.worktree).toBeUndefined()
    res = await call('POST', '/jobs/0000000000000000/finish/env', {})
    expect(res.status).toBe(404)
  })

  it('closes the other tabs that wait, compared by key', async () => {
    const path = `/jobs/${DARK}/finish/env`
    const j = state.jobs.find((x) => x.id === DARK)!
    const tab = (n: number) => ({ id: `w9:t${n}`, key: `k${n}`, name: `${n}` })
    j.envConfirm = { files: [], tabs: [tab(2), tab(3)], at: 'x' }
    let res = await call('POST', path, { updated: j.updated, tabs: ['k2'] })
    expect(res.body.code).toBe('finish_env_changed')
    res = await call('POST', path, { updated: j.updated, tabs: ['k3', 'k2'] })
    expect(res.status).toBe(200)
    expect(res.body.tabsClosed).toEqual([tab(2), tab(3)])
    expect(res.body.job.events.at(-1).text).toBe(
      '2 other tabs closed; tab closed; worktree removed; branch kept',
    )
    const one = state.jobs.find((x) => x.id !== DARK)!
    one.envConfirm = { files: [], tabs: [tab(2)], at: 'x' }
    res = await call('POST', `/jobs/${one.id}/finish/env`, {
      updated: one.updated,
      tabs: ['k2'],
    })
    expect(res.body.job.events.at(-1).text).toMatch(/^1 other tab closed; /)
  })

  it("runs the user's own cleanup of what a job left", async () => {
    const j = state.jobs.find((x) => x.cleanup)!
    j.grants = [grant()]
    const path = `/jobs/${j.id}/finish/user`
    let res = await call('POST', path, { updated: j.updated })
    expect(res.status).toBe(400)
    res = await call('POST', path, { updated: 'old', removeWorktree: true })
    expect(res.body.code).toBe('job_conflict')
    res = await call('POST', path, {
      updated: j.updated,
      close: true,
      removeWorktree: true,
    })
    expect(res.body).toMatchObject({ closed: true, worktreeRemoved: true })
    expect(res.body.job.state).toBe('done')
    expect(j.grants[0].revoked).toBeTruthy()
    expect(res.body.job.cleanup).toBeUndefined()
    expect(res.body.job.worktree).toBeUndefined()
    // Done already, it stays so; one at work is refused
    res = await call('POST', path, { updated: j.updated, close: true })
    expect(res.body.job.events.at(-1).text).toBe('tab closed')
    const active = state.jobs.find((x) => x.state === 'active')!
    res = await call('POST', `/jobs/${active.id}/finish/user`, {
      updated: active.updated,
      close: true,
    })
    expect(res.body.code).toBe('finish_job_active')
    res = await call('POST', '/jobs/0000000000000000/finish/user', {})
    expect(res.status).toBe(404)
  })

  it('drops the ask', async () => {
    waiting()
    const res = await call('DELETE', `/jobs/${DARK}/finish/env`)
    expect(res.status).toBe(200)
    expect(res.body.job.envConfirm).toBeUndefined()
    expect(
      (await call('DELETE', '/jobs/0000000000000000/finish/env')).status,
    ).toBe(404)
  })
})

describe('demo plan routes: the orchestrator', () => {
  let state: DemoState
  const call = async (path: string) => {
    const res = await route(state, 'GET', new URL(URL_BASE + path), undefined)
    return res.json()
  }

  beforeEach(() => {
    const now = Date.parse('2026-11-24T08:00:00Z')
    state = createState(() => now)
  })

  it("names acme-api's Claude Code as the owner of two jobs and of the open question", async () => {
    const body = await call('/jobs?all=1')
    expect(body.remoteOwned).toEqual([])
    const owned = (body.jobs as Job[])
      .filter((j) => j.owners?.length)
      .map((j) => [j.id, j.owners])
    const lead = [
      {
        role: 'created',
        status: 'running',
        paneId: 'w1:p1',
        ref: 'acme-api/claude',
      },
    ]
    expect(owned).toEqual(
      expect.arrayContaining([
        [DARK, lead],
        [SEARCH, lead],
      ]),
    )
    expect(owned).toHaveLength(2)
    const asks = (await call('/asks?state=open')).asks
    expect(asks).toHaveLength(1)
    expect(asks[0]).toMatchObject({
      job: DARK,
      jobTitle: 'Dark mode for the settings page',
      live: { status: 'running', paneId: 'w1:p1', ref: 'acme-api/claude' },
    })
  })

  it('says gone once the pane runs no agent', async () => {
    const pane = state.groups[0].tabs[0].panes[0]
    pane.agent = undefined
    const dark = ((await call('/jobs?all=1')).jobs as Job[]).find(
      (j) => j.id === DARK,
    )
    expect(dark?.owners).toEqual([{ role: 'created', status: 'gone' }])
    expect((await call('/asks?state=open')).asks[0].live.status).toBe('gone')
  })
})

describe('demo automation routes', () => {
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

  beforeEach(() => {
    state = createState(() => Date.parse('2026-11-24T08:00:00Z'))
  })

  it('keeps the settings, its gate shut as nothing is measured', async () => {
    const read = await call('GET', '/dispatch')
    expect(read.body.settings.enabled).toBe(false)
    expect(read.body.gate).toEqual({
      enabled: false,
      open: false,
      reason: 'off',
      working: 0,
    })
    const next = { ...read.body.settings, enabled: true, maxWorking: 3 }
    const saved = await call('PUT', '/dispatch', next)
    expect(saved.body.settings).toEqual(next)
    expect(saved.body.gate.reason).toBe('unmeasured')
    for (const bad of [
      undefined,
      { ...next, enabled: 'yes' },
      { ...next, maxWorking: 9 },
      { ...next, maxWorking: 0 },
      { ...next, maxWorking: 1.5 },
      { ...next, cpuPercent: 5 },
      { ...next, memPercent: 101 },
      { ...next, planPercent: 'x' },
    ]) {
      const res = await call('PUT', '/dispatch', bad)
      expect(res.status).toBe(400)
      expect(res.body.code).toBe('dispatch_invalid')
    }
  })

  it('approves no chain either, naming each job', async () => {
    const none = await call('POST', '/jobs/runs/approve', {})
    expect(none.body.code).toBe('job_invalid')
    const res = await call('POST', '/jobs/runs/approve', {
      jobs: [{ id: DARK }],
    })
    expect(res.status).toBe(409)
    expect(res.body).toMatchObject({
      code: 'runs_refused',
      jobs: [{ id: DARK, code: 'run_none' }],
    })
  })

  it('approves no run: the demo jobs carry none', async () => {
    const jobs = (await call('GET', '/jobs?all=1')).body.jobs as Job[]
    const j = jobs.find((x) => x.id === DARK) as Job
    expect((await call('POST', '/jobs/nope/run/approve', {})).status).toBe(404)
    const stale = await call('POST', `/jobs/${DARK}/run/approve`, {
      updated: 'x',
    })
    expect(stale.body.code).toBe('job_conflict')
    const other = await call('POST', `/jobs/${DARK}/run/start`, {
      updated: j.updated,
    })
    expect(other.status).toBe(404)
    for (const op of ['approve', 'retry']) {
      const res = await call('POST', `/jobs/${DARK}/run/${op}`, {
        updated: j.updated,
        digest: '',
      })
      expect(res.status).toBe(409)
      expect(res.body.code).toBe('run_none')
    }
  })
})
