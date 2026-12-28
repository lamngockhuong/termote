import { describe, expect, it } from 'vitest'
import type { Job, JobDispatch } from '../hooks/use-mux-api'
import { tFor } from '../i18n/i18n-context'
import {
  failureText,
  leftCause,
  startFailed,
  startWaits,
  waitText,
} from './job-failure'

const job = (dispatch?: JobDispatch, over: Partial<Job> = {}): Job => ({
  id: 'a',
  title: 'Fix login',
  state: 'todo',
  updated: 'u1',
  live: {},
  dispatch,
  ...over,
})

describe('failureText', () => {
  it('says why and what to do about it, in both languages', () => {
    expect(failureText('run_no_folder', tFor('en'))).toMatch(
      /in different folders.*folder you approved.*give the run a worktree/,
    )
    expect(failureText('run_no_folder', tFor('vi'))).toMatch(
      /nhiều thư mục khác nhau.*thư mục bạn đã duyệt.*worktree/,
    )
  })

  it('still words the code of an older server', () => {
    expect(failureText('tab', tFor('en'))).toMatch(/could not open a tab/)
  })

  it('takes the sentence of a refusal for a code with none of its own', () => {
    expect(failureText('session_changed', tFor('en'))).toBe(
      tFor('en')('errors.session_changed'),
    )
  })

  it('shows a code it does not know, made visible', () => {
    expect(failureText('brand_new', tFor('en'))).toBe('code brand_new')
    expect(failureText('constructor', tFor('vi'))).toBe('mã constructor')
    expect(failureText('unknown', tFor('en'))).toBe('code unknown')
    expect(failureText('a\u202eb', tFor('en'))).not.toContain('\u202e')
  })
})

describe('waitText', () => {
  it('says what an approved job waits for, in both languages', () => {
    expect(waitText('workspace_elsewhere', tFor('en'))).toMatch(
      /no longer in its repository/,
    )
    expect(waitText('checkout_closed', tFor('vi'))).toMatch(/checkout chính/)
  })

  it('shows a code it does not know, made visible', () => {
    expect(waitText('brand_new', tFor('en'))).toBe('code brand_new')
    expect(waitText('a\u202eb', tFor('vi'))).not.toContain('\u202e')
  })
})

describe('startWaits', () => {
  const runView = { approved: true, waits: 'folder_moved' }
  const lease = { at: '', step: 'tab' }
  it.each([
    ['waits', job(undefined, { runView }), 'folder_moved'],
    ['failed before', job({ error: 'start' }, { runView }), 'folder_moved'],
    ['nothing', job(undefined, { runView: { approved: true } }), undefined],
    ['view-only', job(), undefined],
    ['starting', job({ lease }, { runView }), undefined],
    ['given up', job({ failed: true }, { runView }), undefined],
    ['ended', job(undefined, { runView, state: 'abandoned' }), undefined],
  ] as const)('%s', (_name, j, want) => {
    expect(startWaits(j)).toBe(want)
  })
})

describe('leftCause', () => {
  it('is what failed before something was left, only then', () => {
    const cause = 'pane_not_shown'
    expect(leftCause({ error: 'tab_left', cause })).toBe(cause)
    expect(leftCause({ error: 'worktree_left', cause })).toBe(cause)
    expect(leftCause({ error: 'tab_left' })).toBeUndefined()
    // One kept from an older failure
    expect(leftCause({ error: 'start', cause })).toBeUndefined()
  })
})

describe('startFailed', () => {
  it.each([
    ['never started', job(), undefined],
    ['no failure', job({ fails: 0 }), undefined],
    ['failed', job({ error: 'start' }), 'start'],
    [
      'left',
      job({ error: 'tab_left', cause: 'pane_not_shown' }),
      'pane_not_shown',
    ],
    [
      'starting again',
      job({ error: 'start', lease: { at: '', step: 'tab' } }),
      undefined,
    ],
    ['ended', job({ error: 'start' }, { state: 'abandoned' }), undefined],
    [
      'has an agent',
      job({ error: 'start' }, { agent: { key: 'k', paneId: '%1' } as never }),
      undefined,
    ],
    ['could not go on', job({ error: 'resume_unsupported' }), undefined],
  ] as const)('%s', (_name, j, want) => {
    expect(startFailed(j)).toBe(want)
  })
})
