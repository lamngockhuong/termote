import { fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const { mockLog } = vi.hoisted(() => ({ mockLog: vi.fn() }))
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  getSetupLog: (...a: unknown[]) => mockLog(...a),
}))

import type { Job, JobCheck } from '../hooks/use-mux-api'
import { jobLiveWords } from './job-card'
import { JobCheckSection } from './job-check-section'

const job = (check?: JobCheck, over: Partial<Job> = {}): Job => ({
  id: 'a',
  title: 'Fix login',
  state: 'review',
  updated: 'u1',
  live: { status: 'idle' },
  run: { kind: 'claude', check: true, worktree: { branch: 'feat/x' } },
  worktree: { branch: 'feat/x' } as Job['worktree'],
  check,
  ...over,
})

const NOW = Date.parse('2026-01-02T03:04:05Z')

const status = () => screen.getByRole('status')

describe('JobCheckSection', () => {
  beforeEach(() => {
    HTMLDialogElement.prototype.showModal = vi.fn(function (
      this: HTMLDialogElement,
    ) {
      this.setAttribute('open', '')
    })
    HTMLDialogElement.prototype.close = vi.fn()
    mockLog.mockReset()
  })

  it('says what it waits for while its agent works', () => {
    const { rerender } = render(
      <JobCheckSection
        now={NOW}
        job={job(undefined, { state: 'active', checkPending: true })}
      />,
    )
    expect(status()).toHaveTextContent('Runs once its agent says')
    rerender(
      <JobCheckSection now={NOW} job={job(undefined, { state: 'active' })} />,
    )
    expect(status()).toHaveTextContent('Automation is off')
    rerender(<JobCheckSection now={NOW} job={job()} />)
    expect(status()).toHaveTextContent('Did not run')
    expect(screen.queryByRole('button')).toBeNull()
  })

  it('says that it waits for a slot, and since when', () => {
    const waiting = '2026-01-02T02:57:05Z'
    const { rerender } = render(
      <JobCheckSection
        now={NOW}
        job={job({ state: 'running', waiting, head: '0123456789abcdef' })}
      />,
    )
    expect(status()).toHaveTextContent(
      'Waits for a free slot, asked 7 min ago: other heavy commands run now 0123456789ab',
    )
    rerender(<JobCheckSection now={NOW} job={job({ state: 'running' })} />)
    expect(status()).not.toHaveTextContent('slot')
  })

  it('names the commit that passed and opens the log', async () => {
    mockLog.mockResolvedValue('all good')
    render(
      <JobCheckSection
        now={NOW}
        job={job({
          state: 'passed',
          head: '0123456789abcdef0123',
          runId: 'r1',
          rounds: 1,
        })}
      />,
    )
    expect(status()).toHaveTextContent('Passed 0123456789ab')
    expect(
      screen.getByText('Its agent was told 1 of 3 times'),
    ).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Check log' }))
    expect(await screen.findByText('all good')).toBeInTheDocument()
    expect(mockLog).toHaveBeenCalledWith('r1')
  })

  it.each([
    ['failed', 'check_failed', 'Did not pass', 'The check commands failed'],
    ['failed', 'check_timed_out', 'Did not pass', /past their timeout/],
    ['stopped', 'agent_gone', 'Stopped', 'Its agent is gone'],
    ['stopped', 'other_reason', 'Stopped', 'Reason: other_reason'],
  ] as const)('tells why: %s, %s', async (state, error, words, why) => {
    mockLog.mockResolvedValue('the log')
    render(
      <JobCheckSection now={NOW} job={job({ state, error, runId: 'r1' })} />,
    )
    expect(status()).toHaveTextContent(words)
    expect(screen.getByText(why)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Check log' }))
    expect(await screen.findByText('the log')).toBeInTheDocument()
  })

  it('opens the log of a run going on and closes it', async () => {
    mockLog.mockResolvedValue('so far')
    render(
      <JobCheckSection
        now={NOW}
        job={job({ state: 'running', runId: 'r1' }, { worktree: undefined })}
      />,
    )
    expect(status()).toHaveTextContent('Termote checks its work')
    fireEvent.click(screen.getByRole('button', { name: 'Check log' }))
    expect(await screen.findByText('so far')).toBeInTheDocument()
    expect(screen.getByRole('dialog')).toHaveTextContent('Fix login')
    fireEvent.click(screen.getByRole('button', { name: 'Close' }))
    expect(screen.queryByRole('dialog')).toBeNull()
  })
})

describe('jobLiveWords', () => {
  it('tells a turn the server still checks from one to read', () => {
    const t = ((k: string) => k) as Parameters<typeof jobLiveWords>[1]
    const live = { status: 'idle', unread: true } as Job['live']
    expect(jobLiveWords(job(undefined, { live }), t)).toBe('jobs.live.unread')
    expect(jobLiveWords(job(undefined, { live, checkPending: true }), t)).toBe(
      'jobs.check.pending',
    )
    const pending = (status: 'gone' | 'working') =>
      jobLiveWords(job(undefined, { live: { status }, checkPending: true }), t)
    expect(pending('gone')).toBe('jobs.check.pending')
    expect(pending('working')).toBe('jobs.live.working')
    expect(jobLiveWords(job({ state: 'running' }, { live }), t)).toBe(
      'jobs.check.running',
    )
    const waiting = '2026-01-02T02:57:05Z'
    expect(jobLiveWords(job({ state: 'running', waiting }, { live }), t)).toBe(
      'jobs.check.slot',
    )
  })
})
