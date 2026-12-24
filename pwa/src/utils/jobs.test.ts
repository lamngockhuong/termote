import { describe, expect, it } from 'vitest'
import type { Job, JobGrant } from '../hooks/use-mux-api'
import { tFor } from '../i18n/i18n-context'
import {
  activeGrants,
  chainOf,
  chainToApprove,
  grantLabel,
  grantUsed,
  groupJobs,
  issueLink,
  issueRef,
  issueShort,
  jobAssignedBy,
  jobDependents,
  jobExpiry,
  jobFinished,
  jobNames,
  jobPaneRef,
  jobReady,
  jobsByWorkspace,
  jobsHeldBy,
  jobsNeeding,
  jobUnlocks,
  jobWaits,
  jobWaitsOnYou,
  jobWorkspace,
  prRef,
  runApprovable,
  runApproveBlock,
  runOpen,
  safeIssueUrl,
  safePRUrl,
  sortByPriority,
  sortTodo,
  visibleAsks,
  workspaceName,
} from './jobs'
import { visibleUnsafe } from './unsafe-chars'

const job = (id: string, over: Partial<Job> = {}): Job => ({
  id,
  title: id,
  state: 'todo',
  updated: '2026-11-23T00:00:00Z',
  live: {},
  ...over,
})

const grant = (over: Partial<JobGrant> = {}): JobGrant => ({
  id: 'g',
  agent: { key: 'k', paneId: '%1', kind: 'claude' },
  kind: 'bash',
  prefix: 'pnpm test',
  created: '2026-11-23T00:00:00Z',
  expires: '2026-11-23T02:00:00Z',
  ...over,
})

describe('groupJobs', () => {
  it('splits the active jobs by what they need, then by state', () => {
    const jobs = [
      job('w', { state: 'active', live: { status: 'blocked' } }),
      job('u', { state: 'active', live: { status: 'idle', unread: true } }),
      job('r', { state: 'active', live: { status: 'working' } }),
      job('v', { state: 'review' }),
      job('t'),
      job('d', { state: 'done' }),
      job('f', { state: 'failed' }),
      job('a', { state: 'abandoned' }),
    ]
    const g = groupJobs(jobs)
    const ids = (list: Job[]) => list.map((j) => j.id)
    expect(ids(g.waiting)).toEqual(['w'])
    expect(ids(g.unread)).toEqual(['u'])
    expect(ids(g.running)).toEqual(['r'])
    expect(ids(g.review)).toEqual(['v'])
    expect(ids(g.todo)).toEqual(['t'])
    expect(ids(g.finished)).toEqual(['d', 'f', 'a'])
  })

  it('puts every unfinished job whose agent waits on a dialog first', () => {
    // An orchestrator moves a job to review while its agent still runs, and
    // the agent asks again: the dialog waits on the user all the same
    const blocked = { status: 'blocked' } as const
    const jobs = [
      job('v', { state: 'review', live: blocked }),
      job('t', { state: 'todo', live: blocked }),
      job('d', { state: 'done', live: blocked }),
    ]
    const g = groupJobs(jobs)
    expect(g.waiting.map((j) => j.id)).toEqual(['v', 't'])
    expect(g.review).toEqual([])
    expect(g.todo).toEqual([])
    expect(g.finished.map((j) => j.id)).toEqual(['d'])
  })

  it('knows the finished states', () => {
    expect(jobFinished('done')).toBe(true)
    expect(jobFinished('review')).toBe(false)
  })
})

describe('activeGrants', () => {
  it('keeps the grants neither revoked nor expired', () => {
    const now = Date.parse('2026-11-23T01:00:00Z')
    const kept = grant({ id: 'kept' })
    const j = job('x', {
      grants: [
        kept,
        grant({ id: 'revoked', revoked: '2026-11-23T00:30:00Z' }),
        grant({ id: 'expired', expires: '2026-11-23T00:59:00Z' }),
      ],
    })
    expect(activeGrants(j, now)).toEqual([kept])
    expect(activeGrants(job('none'), now)).toEqual([])
  })
})

describe('grantLabel', () => {
  const t = tFor('en')
  it('names what a grant covers, its prefix made visible', () => {
    expect(grantLabel(grant({ prefix: 'go‮test' }), t)).toBe(
      t('jobs.grant.runLabel', { prefix: visibleUnsafe('go\u202etest') }),
    )
    expect(grantLabel(grant({ prefix: undefined }), t)).toBe('Run: ')
    expect(grantLabel(grant({ kind: 'edit' }), t)).toBe(
      t('jobs.grant.editLabel'),
    )
    expect(grantLabel(grant({ kind: 'ci' }), t)).toBe(
      'Send failed checks to the agent',
    )
  })

  it('counts a ci grant in rounds', () => {
    const used = [{ at: 'x' }, { at: 'y' }]
    expect(grantUsed(grant({ kind: 'ci', uses: used }), t)).toBe(
      'sent 2 of 3 times',
    )
    expect(grantUsed(grant({ uses: used }), t)).toBe('used 2 times')
  })
})

describe('jobPaneRef', () => {
  it('names the pane as live has it, else as the job recorded it', () => {
    const agent = { key: 'k', paneId: '%9', kind: 'claude', ref: 'w:old' }
    expect(jobPaneRef(job('a', { live: { ref: 'w:t', paneId: '%1' } }))).toBe(
      'w:t',
    )
    expect(jobPaneRef(job('b', { live: { paneId: '%1' } }))).toBe('%1')
    expect(jobPaneRef(job('c', { agent }))).toBe('w:old')
    expect(jobPaneRef(job('d', { agent: { ...agent, ref: undefined } }))).toBe(
      '%9',
    )
    expect(jobPaneRef(job('e'))).toBe('')
  })
})

describe('safePRUrl', () => {
  it('keeps an https link to the pull request of that number and repo only', () => {
    const ok = 'https://github.com/o/r/pull/12'
    expect(safePRUrl(ok, 12, 'github.com/o/r')).toBe(ok)
    expect(
      safePRUrl('https://GitHub.com/O/r/pull/12', 12, 'github.com/o/r'),
    ).toBe('https://GitHub.com/O/r/pull/12')
    expect(
      safePRUrl('https://ghe.example/o/r/pull/7', 7, 'ghe.example/o/r'),
    ).toBe('https://ghe.example/o/r/pull/7')
    expect(
      safePRUrl('https://evil.example/o/r/pull/12', 12, 'github.com/o/r'),
    ).toBeUndefined()
    expect(
      safePRUrl('https://github.com/x/r/pull/12', 12, 'github.com/o/r'),
    ).toBeUndefined()
    for (const url of [
      undefined,
      '',
      'not a url',
      'javascript:alert(1)',
      'http://github.com/o/r/pull/12',
      'https://github.com/o/r/pull/13',
      'https://github.com/o/r/pull/012',
      'https://github.com/o/r/issues/12',
      'https://github.com/o/r/x/pull/12',
      'https://u:p@github.com/o/r/pull/12',
      'https://github.com/o/r/pull/12?x=1',
      'https://github.com/o/r/pull/12#x',
    ])
      expect(safePRUrl(url, 12, 'github.com/o/r')).toBeUndefined()
  })
})

describe('priority and dependencies', () => {
  const ids = (jobs: Job[]) => jobs.map((j) => j.id)

  it('sorts by priority, keeping the order within one', () => {
    const jobs = [
      job('n1'),
      job('l1', { priority: 'low' }),
      job('h1', { priority: 'high' }),
      job('n2'),
      job('h2', { priority: 'high' }),
      job('l2', { priority: 'low' }),
    ]
    expect(ids(sortByPriority(jobs))).toEqual([
      'h1',
      'h2',
      'n1',
      'n2',
      'l1',
      'l2',
    ])
    // The list given stays as it was
    expect(jobs[0].id).toBe('n1')
  })

  it('puts the jobs to do that wait on nothing first, each part by priority', () => {
    const jobs = [
      job('w-high', { priority: 'high', waitsOn: ['x'] }),
      job('r-low', { priority: 'low' }),
      job('w-normal', { waitsOn: ['x'] }),
      job('r-normal', { waitsOn: [] }),
    ]
    expect(ids(sortTodo(jobs))).toEqual([
      'r-normal',
      'r-low',
      'w-high',
      'w-normal',
    ])
    expect(jobWaits(jobs[0])).toBe(1)
    expect(jobWaits(jobs[1])).toBe(0)
  })

  it('takes what blocks a job from the server, else what it waits on', () => {
    const asked = job('asked', { blockedBy: 'open_ask', openAsks: ['Q2'] })
    expect(jobReady(asked)).toBe(false)
    expect(jobWaitsOnYou(asked)).toBe(1)
    // An older server sends no blockedBy
    expect(jobReady(job('old', { waitsOn: ['x'] }))).toBe(false)
    expect(jobReady(job('free'))).toBe(true)
    expect(jobReady(job('active', { state: 'active' }))).toBe(false)
    expect(jobWaitsOnYou(job('none'))).toBe(0)
    expect(ids(sortTodo([asked, job('free')]))).toEqual(['free', 'asked'])
  })

  it('counts what a job that goes on from checked ones waits for by its own rule', () => {
    const run = { kind: 'claude', afterCheck: true }
    // In review and passed: not done, yet nothing to wait for
    const free = job('b', { run, waitsOn: ['a'] })
    expect(jobWaits(free)).toBe(0)
    expect(jobReady(free)).toBe(true)
    // Done by a command: nothing in waitsOn, yet it waits
    const held = job('c', {
      run,
      blockedBy: 'waits_on',
      autoWaits: [{ job: 'a', reason: 'no_check' }],
    })
    expect(jobWaits(held)).toBe(1)
    expect(jobReady(held)).toBe(false)
  })

  it('sorts the open columns, never the finished ones', () => {
    const g = groupJobs([
      job('d1', { state: 'done' }),
      job('d2', { state: 'done', priority: 'high' }),
      job('v1', { state: 'review' }),
      job('v2', { state: 'review', priority: 'high' }),
      job('t1', { waitsOn: ['v1'] }),
      job('t2', { priority: 'low' }),
      job('r1', { state: 'active' }),
      job('r2', { state: 'active', priority: 'high' }),
      job('u1', { state: 'active', live: { unread: true } }),
      job('u2', { state: 'active', priority: 'high', live: { unread: true } }),
      job('b1', { state: 'active', live: { status: 'blocked' } }),
      job('b2', {
        state: 'todo',
        priority: 'high',
        live: { status: 'blocked' },
      }),
    ])
    expect(ids(g.finished)).toEqual(['d1', 'd2'])
    expect(ids(g.review)).toEqual(['v2', 'v1'])
    expect(ids(g.todo)).toEqual(['t2', 't1'])
    expect(ids(g.running)).toEqual(['r2', 'r1'])
    expect(ids(g.unread)).toEqual(['u2', 'u1'])
    expect(ids(g.waiting)).toEqual(['b2', 'b1'])
  })

  it('finds the jobs that wait on one, however far round', () => {
    const jobs = [
      job('a'),
      job('b', { after: ['a'] }),
      job('c', { after: ['b'] }),
      job('d', { after: ['x'] }),
      // A cycle the file holds is walked once
      job('e', { after: ['f', 'a'] }),
      job('f', { after: ['e'] }),
    ]
    expect([...jobDependents('a', jobs)].sort()).toEqual(['b', 'c', 'e', 'f'])
    expect(jobDependents('d', jobs).size).toBe(0)
    expect(ids(jobsNeeding(jobs[0], jobs))).toEqual(['b', 'e'])
  })

  it('finds the unfinished jobs waiting on one', () => {
    const jobs = [
      job('a', { state: 'active' }),
      job('b', { after: ['a'] }),
      job('c', { after: ['a'], state: 'done' }),
      job('d', { after: ['a'], state: 'failed' }),
      job('e', { after: ['a'], state: 'review' }),
    ]
    expect(ids(jobUnlocks(jobs[0], jobs))).toEqual(['b', 'e'])
  })

  it('names jobs by title, hidden ones by a label, gone ones by id', () => {
    const jobs = [
      job('a', { title: 'Fix\u200b login' }),
      job('b', { title: 'Secret', workspace: 'w2' }),
      job('c', { title: 'Moved', workspace: 'w2', workspaceNow: 'w1' }),
    ]
    expect(
      jobNames(['a', 'b', 'c', 'x\u200b'], jobs, new Set(['w2']), 'Hidden'),
    ).toEqual([
      visibleUnsafe('Fix\u200b login'),
      'Hidden',
      'Moved',
      visibleUnsafe('x\u200b'),
    ])
  })
})

describe('workspaces', () => {
  it('is the one the job is in now, else the one it was set to, else none', () => {
    expect(jobWorkspace(job('a'))).toBe('')
    expect(jobWorkspace(job('a', { workspace: 'w1' }))).toBe('w1')
    expect(
      jobWorkspace(job('a', { workspace: 'w1', workspaceNow: 'w2' })),
    ).toBe('w2')
  })

  it("leaves out the asks about a hidden workspace's jobs", () => {
    const jobs = [
      job('a', { workspace: 'w1' }),
      job('b', { workspace: 'w1', workspaceNow: 'w2' }),
      job('c'),
    ]
    const asks = [
      { id: 'Q1', job: 'a' },
      { id: 'Q2', job: 'b' },
      { id: 'Q3', job: 'c' },
      { id: 'Q4' },
      { id: 'Q5', job: 'gone' },
    ]
    expect(visibleAsks(asks, jobs, new Set())).toBe(asks)
    expect(visibleAsks(asks, jobs, new Set(['w2'])).map((a) => a.id)).toEqual([
      'Q1',
      'Q3',
      'Q4',
      'Q5',
    ])
    expect(visibleAsks(asks, jobs, new Set(['w1'])).map((a) => a.id)).toEqual([
      'Q2',
      'Q3',
      'Q4',
      'Q5',
    ])
  })

  it('is named by its group, else by its id', () => {
    const groups = [{ id: 'w1', name: 'acme\u202eapi' }]
    expect(workspaceName('w1', groups)).toBe(visibleUnsafe('acme\u202eapi'))
    expect(workspaceName('w9', groups)).toBe('w9')
    expect(workspaceName('w9')).toBe('w9')
  })

  it("splits the jobs by workspace: the groups' order, unknown ones, then none", () => {
    const jobs = [
      job('a'),
      job('b', { workspace: 'gone' }),
      job('c', { workspace: 'w2' }),
      job('d', { workspace: 'w1' }),
      job('e', { workspace: 'w2' }),
      job('f', { workspace: 'other' }),
    ]
    expect(
      jobsByWorkspace(jobs, ['w1', 'w2', 'w3']).map((w) => [
        w.workspace,
        w.jobs.map((j) => j.id),
      ]),
    ).toEqual([
      ['w1', ['d']],
      ['w2', ['c', 'e']],
      ['gone', ['b']],
      ['other', ['f']],
      ['', ['a']],
    ])
    expect(jobsByWorkspace([job('x', { workspace: 'w1' })])).toEqual([
      { workspace: 'w1', jobs: [job('x', { workspace: 'w1' })] },
    ])
    expect(jobsByWorkspace([])).toEqual([])
  })
})

describe('jobExpiry', () => {
  const DAY = 86_400_000
  const KEEP = 30 * DAY
  const at = Date.parse('2026-11-23T00:00:00Z')
  const done = job('d', { state: 'done' })
  // now when left ms remain of the keep time
  const left = (ms: number) => at + KEEP - ms

  it('says nothing while the keep time is far off', () => {
    expect(jobExpiry(done, KEEP, left(10 * DAY))).toBeNull()
    expect(jobExpiry(done, KEEP, left(3 * DAY + 1))).toBeNull()
  })

  it('counts whole days left, rounded up, within three days', () => {
    expect(jobExpiry(done, KEEP, left(3 * DAY))).toEqual({
      kind: 'soon',
      days: 3,
    })
    expect(jobExpiry(done, KEEP, left(2.1 * DAY))).toEqual({
      kind: 'soon',
      days: 3,
    })
    expect(jobExpiry(done, KEEP, left(3_600_000))).toEqual({
      kind: 'soon',
      days: 1,
    })
  })

  it('is due once the keep time has passed', () => {
    expect(jobExpiry(done, KEEP, left(0))).toEqual({ kind: 'due' })
    expect(jobExpiry(done, KEEP, left(-DAY))).toEqual({ kind: 'due' })
  })

  it('says nothing of an unfinished job, an unreadable time or no limit', () => {
    for (const state of ['failed', 'abandoned'] as const) {
      expect(jobExpiry(job('f', { state }), KEEP, left(0))).toEqual({
        kind: 'due',
      })
    }
    expect(jobExpiry(job('t', { state: 'active' }), KEEP, left(0))).toBeNull()
    expect(
      jobExpiry(job('u', { state: 'done', updated: '' }), KEEP, left(0)),
    ).toBeNull()
    expect(jobExpiry(done, null, left(0))).toBeNull()
  })
})

describe('job issues', () => {
  const issue = {
    repo: 'github.com/o/r',
    number: 42,
    url: 'https://github.com/o/r/issues/42',
    state: 'open' as const,
  }

  it('links an issue only to that issue of its repo', () => {
    expect(safeIssueUrl(issue)).toBe(issue.url)
    for (const url of [
      'https://github.com/o/r/pull/42',
      'https://github.com/o/x/issues/42',
      'https://github.com/o/r/issues/43',
      'https://evil.example/o/r/issues/42',
      'http://github.com/o/r/issues/42',
      '',
    ])
      expect(safeIssueUrl({ ...issue, url })).toBeUndefined()
    expect(safePRUrl(issue.url, 42, issue.repo)).toBeUndefined()
  })

  it('names an issue by its owner, repo and number', () => {
    expect(issueShort(issue)).toBe('o/r#42')
    expect(issueShort({ repo: 'odd', number: 3 })).toBe('#3')
  })

  it('names a pull request by its number, its repository too off github.com', () => {
    expect(prRef({ repo: 'github.com/o/r', number: 7 })).toBe('#7')
    expect(prRef({ repo: 'GitHub.com/o/r', number: 7 })).toBe('#7')
    expect(prRef({ repo: 'ghe.example/o/r', number: 7 })).toBe(
      'ghe.example/o/r#7',
    )
    expect(prRef({ repo: 'odd', number: 7 })).toBe('#7')
  })

  it('puts a host other than github.com before the reference', () => {
    expect(issueRef(issue)).toBe('o/r#42')
    expect(issueRef({ repo: 'GitHub.com/o/r', number: 1 })).toBe('o/r#1')
    expect(issueRef({ repo: 'evil.example/o/r', number: 1 })).toBe(
      'evil.example/o/r#1',
    )
    expect(issueRef({ repo: 'odd', number: 3 })).toBe('#3')
  })

  it('tells which pull requests close the issue, or that none does', () => {
    const pr = (
      number: number,
      state: 'open' | 'merged' | 'closed',
      repo: string,
      closes?: number[],
    ) => ({ number, state, repo, closes })
    expect(
      issueLink(job('a', { ci: { prs: [pr(1, 'open', issue.repo, [42])] } })),
    ).toEqual({ closing: [], missing: false })
    expect(issueLink(job('a', { issue }))).toEqual({
      closing: [],
      missing: false,
    })
    expect(
      issueLink(
        job('a', {
          issue,
          state: 'review',
          ci: {
            prs: [
              pr(1, 'merged', 'github.com/O/R', [42]),
              pr(2, 'open', issue.repo, [42]),
              pr(3, 'closed', issue.repo, [42]),
              pr(4, 'open', 'github.com/x/r', [42]),
            ],
          },
        }),
      ),
    ).toEqual({ closing: [1, 2], missing: false })
    const other = {
      ci: { prs: [pr(5, 'open', issue.repo, [7]), pr(6, 'open', issue.repo)] },
    }
    expect(issueLink(job('a', { issue, state: 'review', ...other }))).toEqual({
      closing: [],
      missing: true,
    })
    expect(issueLink(job('a', { issue, state: 'active', ...other }))).toEqual({
      closing: [],
      missing: false,
    })
    expect(
      issueLink(
        job('a', {
          issue,
          state: 'review',
          ci: { prs: [pr(5, 'closed', issue.repo)] },
        }),
      ),
    ).toEqual({ closing: [], missing: false })
  })
})

describe('jobAssignedBy', () => {
  const base: Job = {
    id: 'a',
    title: 'a',
    state: 'todo',
    updated: 'u',
    live: {},
  }
  it('names the first owner, gone once its agent no longer runs', () => {
    expect(
      jobAssignedBy({
        ...base,
        owners: [
          {
            role: 'started',
            status: 'running',
            paneId: '%2',
            ref: 'app/\u202eb',
          },
          { role: 'created', status: 'running', paneId: '%1', ref: 'app/a' },
        ],
      }),
    ).toEqual({
      kind: 'pane',
      ref: visibleUnsafe('app/\u202eb'),
      paneId: '%2',
    })
    expect(
      jobAssignedBy({
        ...base,
        owners: [{ role: 'started', status: 'running', paneId: '%2' }],
      }),
    ).toEqual({ kind: 'pane', ref: '%2', paneId: '%2' })
    expect(
      jobAssignedBy({
        ...base,
        owners: [{ role: 'started', status: 'running' }],
      }),
    ).toEqual({ kind: 'pane', ref: '' })
    expect(
      jobAssignedBy({
        ...base,
        owners: [{ role: 'created', status: 'gone' }],
      }),
    ).toEqual({ kind: 'gone' })
  })

  it("says another Termote's orchestrator for an origin key", () => {
    expect(
      jobAssignedBy({ ...base, createdBy: 'origin:0123456789abcdef' }),
    ).toEqual({ kind: 'origin' })
    expect(
      jobAssignedBy({
        ...base,
        createdBy: 'pwa',
        startedBy: 'origin:0123456789abcdef',
      }),
    ).toEqual({ kind: 'origin' })
  })

  it('is nothing for a job of the user, a CLI or a machine, or a view-only read', () => {
    for (const createdBy of ['pwa', 'cli', 'machine', undefined])
      expect(jobAssignedBy({ ...base, createdBy, owners: [] })).toBeUndefined()
  })
})

describe('chains', () => {
  const run = { kind: 'claude' }
  const ids = (jobs: Job[]) => jobs.map((j) => j.id)

  it('gives the unfinished jobs joined both ways, in the order they run', () => {
    const jobs = [
      job('d', { after: ['b', 'c'] }),
      job('c', { after: ['a', 'old'] }),
      job('b', { after: ['a'] }),
      job('a', { state: 'active' }),
      job('old', { state: 'done' }),
      // Joined to the others only through a finished job
      job('e', { after: ['old'] }),
      job('lone'),
    ]
    for (const id of ['a', 'b', 'c', 'd'])
      expect(ids(chainOf(jobs, id))).toEqual(['a', 'c', 'b', 'd'])
    expect(ids(chainOf(jobs, 'lone'))).toEqual(['lone'])
    expect(chainOf(jobs, 'old')).toEqual([])
    expect(chainOf(jobs, 'gone')).toEqual([])
  })

  it('ends on a cycle, which only a broken ledger holds', () => {
    const jobs = [job('a', { after: ['b'] }), job('b', { after: ['a'] })]
    expect(ids(chainOf(jobs, 'a'))).toEqual(['a', 'b'])
  })

  it('tells which run may be approved now', () => {
    const agent = { key: 'k', paneId: '%1', kind: 'claude' }
    expect(runApprovable(job('a', { run }))).toBe(true)
    for (const no of [
      {},
      { run, state: 'active' as const },
      { run, agent },
      { run, dispatch: { lease: { at: '', step: 'tab' } } },
      { run, runView: { approved: true } },
      { run, runView: { approved: false, unsupported: true } },
      { run, runView: { approved: false, blocked: 'run_prompt' } },
    ])
      expect(runApprovable(job('a', no))).toBe(false)
    expect(runOpen(job('a', { agent }))).toBe(false)
    expect(runOpen(job('a'))).toBe(true)
  })

  it('offers a chain of two or more with a run to approve', () => {
    const after = ['a']
    const chain = [job('a', { run }), job('b', { after })]
    expect(ids(chainToApprove(chain, 'b'))).toEqual(['a', 'b'])
    expect(chainToApprove([job('a', { run })], 'a')).toEqual([])
    // Jobs nobody proposed a run for, or approved already
    expect(chainToApprove([job('a'), job('b', { after })], 'a')).toEqual([])
    const approved = job('a', { run, runView: { approved: true } })
    expect(chainToApprove([approved, job('b', { after })], 'a')).toEqual([])
  })

  it('finds the jobs that wait for the user to let them go on', () => {
    const wait = (id: string, of: string, reason: string) =>
      job(id, { autoWaits: [{ job: of, reason }] })
    const jobs = [
      job('a'),
      wait('b', 'a', 'check_failed'),
      wait('c', 'a', 'user'),
      wait('d', 'a', 'check'),
      wait('e', 'b', 'user'),
      wait('f', 'a', 'changed'),
      wait('g', 'a', 'unread'),
      // Letting them go on would name no commit
      wait('h', 'a', 'repo'),
    ]
    expect(ids(jobsHeldBy(jobs[0], jobs))).toEqual(['b', 'c', 'f', 'g'])
  })

  it('says why a run cannot be approved, by the server first', () => {
    const view = { approved: false }
    expect(runApproveBlock(job('a', { run }))).toBeNull()
    expect(runApproveBlock(job('a', { run, runView: view }))).toBeNull()
    expect(runApproveBlock(job('a'))).toBe('run_none')
    const unsupported = { ...view, unsupported: true }
    expect(runApproveBlock(job('a', { run, runView: unsupported }))).toBe(
      'run_unsupported',
    )
    expect(
      runApproveBlock(
        job('a', { run, runView: { ...unsupported, blocked: 'run_prompt' } }),
      ),
    ).toBe('run_prompt')
    const approvedFrom = { source: 'trigger', id: 't' }
    expect(runApproveBlock(job('a', { run: { ...run, approvedFrom } }))).toBe(
      'derived',
    )
  })
})
