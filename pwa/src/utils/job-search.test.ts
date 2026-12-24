import { describe, expect, it } from 'vitest'
import type { Job } from '../hooks/use-mux-api'
import { searchJobs } from './job-search'

const job = (id: string, over: Partial<Job> = {}): Job => ({
  id,
  title: `title ${id}`,
  state: 'todo',
  updated: 'u',
  live: {},
  ...over,
})

const ids = (jobs: Job[], q: string, groups?: { id: string; name: string }[]) =>
  searchJobs(jobs, q, groups).map((j) => j.id)

describe('searchJobs', () => {
  it('gives every job for an empty search, as a copy', () => {
    const jobs = [job('j1'), job('j2')]
    expect(ids(jobs, '')).toEqual(['j1', 'j2'])
    expect(ids(jobs, '   ')).toEqual(['j1', 'j2'])
    expect(searchJobs(jobs, '')).not.toBe(jobs)
  })

  it('finds by title and id, any case, with or without accents', () => {
    const jobs = [
      job('j1', { title: 'Sửa trang Đăng nhập' }),
      job('j2', { title: 'Write docs' }),
      job('j12', { title: 'Ship' }),
    ]
    expect(ids(jobs, 'dang nhap')).toEqual(['j1'])
    expect(ids(jobs, 'ĐĂNG')).toEqual(['j1'])
    expect(ids(jobs, ' DOCS ')).toEqual(['j2'])
    expect(ids(jobs, 'J1')).toEqual(['j1', 'j12'])
    expect(ids(jobs, 'nothing')).toEqual([])
  })

  it('looks at every other field', () => {
    const agent = { key: 'k', paneId: '%7', kind: 'codex', ref: 'api:2.1' }
    const cases: [string, Partial<Job>][] = [
      ['websocket', { prompt: 'Reconnect the WebSocket' }],
      ['flaky', { note: 'the test is flaky' }],
      ['feat/tree', { worktree: { branch: 'feat/tree', dir: '/w' } }],
      ['fix/brief', { branch: 'fix/brief' }],
      ['fix/live', { live: { branch: 'fix/live' } }],
      [
        'feat/run',
        { run: { kind: 'claude', worktree: { branch: 'feat/run' } } },
      ],
      ['opencode', { run: { kind: 'opencode' } }],
      ['web:1.2', { live: { ref: 'web:1.2' } }],
      ['api:2.1', { agent }],
      ['codex', { agent }],
      [
        'lead:0.1',
        { owners: [{ role: 'started', status: 'running', ref: 'lead:0.1' }] },
      ],
      [
        'acme/shop#41',
        {
          issue: {
            repo: 'github.com/acme/shop',
            number: 41,
            url: '',
            state: 'open',
          },
        },
      ],
      [
        'checkout',
        {
          issue: {
            repo: 'github.com/acme/shop',
            number: 41,
            url: '',
            state: 'open',
            title: 'Checkout is slow',
          },
        },
      ],
      ['#52', { ciSummary: { count: 1, numbers: [52] } }],
      [
        '#53',
        {
          ci: {
            prs: [{ number: 53, repo: 'github.com/acme/shop', state: 'open' }],
          },
        },
      ],
    ]
    for (const [q, over] of cases)
      expect(ids([job('x'), job('hit', over)], q), q).toEqual(['hit'])
  })

  it("finds by the workspace's name now, else its id", () => {
    const jobs = [
      job('a', { workspace: 'w1' }),
      job('b', { workspace: 'gone9' }),
      job('c'),
    ]
    expect(ids(jobs, 'acme', [{ id: 'w1', name: 'Acme API' }])).toEqual(['a'])
    expect(ids(jobs, 'shop', [{ id: 'w1', name: 'Shop' }])).toEqual(['a'])
    expect(ids(jobs, 'gone9')).toEqual(['b'])
  })

  it('wants every word, each in any field, none across two', () => {
    const jobs = [
      job('a', { title: 'Login', note: 'slow', workspace: 'w1' }),
      job('b', { title: 'Login', note: 'fast' }),
    ]
    const groups = [{ id: 'w1', name: 'shop' }]
    expect(ids(jobs, 'slow login', groups)).toEqual(['a'])
    expect(ids(jobs, 'shop login', groups)).toEqual(['a'])
    expect(ids(jobs, 'logina')).toEqual([])
  })
})
