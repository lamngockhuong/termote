import { act, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const { mockRun } = vi.hoisted(() => ({ mockRun: vi.fn() }))
vi.mock('../hooks/use-jobs', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-jobs')>()),
  runJob: (...a: unknown[]) => mockRun(...a),
}))

import { type Job, RequestError } from '../hooks/use-mux-api'
import { JobRunSection, runPromptOf } from './job-run-section'

const job = (over: Partial<Job> = {}): Job => ({
  id: 'a',
  title: 'Fix login',
  state: 'todo',
  updated: 'u1',
  live: {},
  prompt: 'fix the login form',
  run: { kind: 'claude', mode: 'plan' },
  runView: { approved: false, digest: 'd1' },
  ...over,
})

const approve = () => screen.queryByRole('button', { name: 'Approve' })

describe('runPromptOf', () => {
  it('puts the issue sentence first, once', () => {
    expect(runPromptOf(job({ prompt: undefined }))).toBe('')
    expect(runPromptOf(job({ issueLine: 'Issue #1.', prompt: '' }))).toBe(
      'Issue #1.',
    )
    expect(runPromptOf(job({ issueLine: 'Issue #1.', prompt: 'go' }))).toBe(
      'Issue #1.\n\ngo',
    )
    expect(
      runPromptOf(job({ issueLine: 'Issue #1.', prompt: 'Issue #1. go' })),
    ).toBe('Issue #1. go')
  })

  it('puts it after a prompt that is a "/" command, once', () => {
    expect(
      runPromptOf(job({ issueLine: 'Issue #1.', prompt: '/review it' })),
    ).toBe('/review it\n\nIssue #1.')
    expect(
      runPromptOf(
        job({ issueLine: 'Issue #1.', prompt: '/review it\n\nIssue #1.' }),
      ),
    ).toBe('/review it\n\nIssue #1.')
  })
})

describe('JobRunSection', () => {
  beforeEach(() => mockRun.mockReset())

  it("shows Termote's note to the agent, folded, when the server gives one", () => {
    const { rerender } = render(<JobRunSection job={job()} canApprove />)
    expect(screen.queryByText(/note to the agent/)).not.toBeInTheDocument()
    rerender(
      <JobRunSection
        job={job({
          runView: {
            approved: false,
            digest: 'd1',
            preamble: 'No one is at the screen.',
            preambleV: 1,
            preambleVia: 'system',
          },
        })}
        canApprove
      />,
    )
    expect(
      screen.getByText("Termote's note to the agent (version 1)"),
    ).toBeInTheDocument()
    expect(screen.getByText('No one is at the screen.')).toBeInTheDocument()
    expect(screen.getByText(/instructions of its own/)).toBeInTheDocument()
    rerender(
      <JobRunSection
        job={job({
          runView: { approved: false, digest: 'd1', preamble: 'x' },
        })}
        canApprove
      />,
    )
    expect(
      screen.getByText("Termote's note to the agent (version 0)"),
    ).toBeInTheDocument()
  })

  it('shows nothing without a run', () => {
    const { container } = render(
      <JobRunSection job={job({ run: undefined })} canApprove />,
    )
    expect(container).toBeEmptyDOMElement()
  })

  it('shows what an approval covers and approves it', async () => {
    mockRun.mockResolvedValue(job())
    render(
      <JobRunSection
        job={job({
          run: {
            kind: 'claude',
            mode: 'bypass',
            worktree: { branch: 'fix/login', base: 'main' },
            setup: 'none',
          },
          runView: { approved: false, digest: 'd1', loosens: true },
          prompt: 'fix it\n!rm -rf ~\nthen test',
        })}
        canApprove
      />,
    )
    expect(screen.getByText(/Claude Code, mode bypass/)).toBeInTheDocument()
    expect(screen.getByText('fix/login')).toBeInTheDocument()
    expect(screen.getByText(/from main/)).toBeInTheDocument()
    expect(screen.getByText(/without the worktree setup/)).toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent(
      'Waits for your approval',
    )
    expect(screen.getByText(/A worktree is no boundary/)).toBeInTheDocument()
    expect(screen.getByText('!rm -rf ~')).toHaveClass('text-danger')
    expect(screen.getByText(/1 line starts with "!"/)).toBeInTheDocument()
    await act(async () => fireEvent.click(approve() as HTMLElement))
    expect(mockRun).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'a' }),
      'approve',
    )
  })

  it('cuts a long prompt and shows the default mode', () => {
    render(
      <JobRunSection
        job={job({
          run: { kind: 'codex' },
          prompt: Array.from({ length: 9 }, (_, i) => `line ${i}`).join('\n'),
        })}
        canApprove={false}
      />,
    )
    expect(screen.getByText('Codex, mode default')).toBeInTheDocument()
    expect(screen.queryByText('line 7')).toBeNull()
    expect(screen.getByText('…')).toBeInTheDocument()
    expect(approve()).toBeNull()
  })

  it('names an agent it does not know by its kind', () => {
    render(<JobRunSection job={job({ run: { kind: 'aider' } })} canApprove />)
    expect(screen.getByText('aider, mode default')).toBeInTheDocument()
  })

  it.each([
    [
      'approved',
      { runView: { approved: true } },
      /Approved. Termote starts it/,
      false,
    ],
    [
      'changed',
      {
        run: {
          kind: 'claude',
          approval: { by: 'password', at: 'x', digest: 'old' },
        },
      },
      /Changed since you approved it/,
      true,
    ],
    [
      'unsupported',
      { runView: { approved: false, unsupported: true, noResume: true } },
      /cannot start this agent on its own/,
      false,
    ],
    [
      'blocked',
      { runView: { approved: false, blocked: 'run_no_repo' } },
      /only in a workspace of a git repository/,
      false,
    ],
    [
      'starting',
      { dispatch: { lease: { at: 'x', step: 'tab' } } },
      /Termote is starting its agent/,
      false,
    ],
    [
      'prompt pending',
      { state: 'active', dispatch: { prompt: true } },
      /sends the prompt once the agent is at rest/,
      false,
    ],
    ['started', { state: 'active' }, /has an agent already/, false],
  ] as const)('%s', (_name, over, text, can) => {
    render(<JobRunSection job={job(over as Partial<Job>)} canApprove />)
    expect(screen.getByRole('status')).toHaveTextContent(text)
    expect(!!approve()).toBe(can)
  })

  it('counts no failed start it was not told of', () => {
    render(
      <JobRunSection job={job({ dispatch: { failed: true } })} canApprove />,
    )
    expect(screen.getByRole('status')).toHaveTextContent(
      'Termote stopped after 0 failed starts',
    )
    expect(screen.queryByText(/Last failure/)).toBeNull()
  })

  it('says the run stopped because its dialog was closed', () => {
    render(
      <JobRunSection
        job={job({
          dispatch: { failed: true, fails: 1, error: 'dialog_closed' },
        })}
        canApprove
      />,
    )
    expect(screen.getByRole('status')).toHaveTextContent(
      'trust dialog was closed',
    )
    expect(screen.queryByText(/failed start/)).toBeNull()
    expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy()
  })

  it('says the run stopped with its tab left', () => {
    render(
      <JobRunSection
        job={job({ dispatch: { failed: true, fails: 1, error: 'tab_left' } })}
        canApprove
      />,
    )
    expect(screen.getByRole('status')).toHaveTextContent('may still be open')
  })

  it('says the run stopped with its worktree left', () => {
    render(
      <JobRunSection
        job={job({
          dispatch: { failed: true, fails: 0, error: 'worktree_left' },
        })}
        canApprove
      />,
    )
    expect(screen.getByRole('status')).toHaveTextContent('could not be removed')
  })

  it("says the review was dropped when its pull request's head moved", () => {
    render(
      <JobRunSection
        job={job({
          dispatch: { failed: true, fails: 0, error: 'pr_moved' },
        })}
        canApprove
      />,
    )
    expect(screen.getByRole('status')).toHaveTextContent(
      'new commits came before the review started',
    )
  })

  it('names the pull request a review runs on, and who posts it', () => {
    const pr = {
      repo: 'github.com/o/r',
      number: 7,
      head: '0123456789abcdef0123456789abcdef01234567',
    }
    const { unmount } = render(
      <JobRunSection
        job={job({ run: { kind: 'claude', pr, postReview: 'draft' } })}
        canApprove
      />,
    )
    expect(
      screen.getByText(/Reviews pull request #7 of github\.com\/o\/r at/),
    ).toHaveTextContent(
      '0123456789ab · a draft Termote posts once you approve it',
    )
    expect(screen.queryByText(/0123456789abc/)).toBeNull()
    unmount()
    render(
      <JobRunSection
        job={job({ run: { kind: 'claude', pr, postReview: 'post' } })}
        canApprove
      />,
    )
    expect(screen.getByText(/Reviews pull request #7/)).toHaveTextContent(
      'the agent posts it',
    )
  })

  it('says why it cannot resume here', () => {
    render(
      <JobRunSection
        job={job({ runView: { approved: true, noResume: true } })}
        canApprove
      />,
    )
    expect(screen.getByText(/cannot resume it/)).toBeInTheDocument()
  })

  it('retries after Termote gave up, and shows a refusal', async () => {
    mockRun.mockRejectedValueOnce(new RequestError(403, 'run_user_only', 'x'))
    mockRun.mockRejectedValueOnce(new Error('offline'))
    render(
      <JobRunSection
        job={job({ dispatch: { failed: true, fails: 3, error: 'start' } })}
        canApprove
      />,
    )
    expect(screen.getByRole('status')).toHaveTextContent(
      'Termote stopped after 3 failed starts',
    )
    expect(screen.getByText('Last failure: start')).toBeInTheDocument()
    const retry = screen.getByRole('button', { name: 'Try again' })
    await act(async () => fireEvent.click(retry))
    expect(mockRun).toHaveBeenCalledWith(expect.anything(), 'retry')
    expect(screen.getByRole('alert')).toHaveTextContent(
      'Only you approve a run',
    )
    await act(async () => fireEvent.click(retry))
    expect(screen.getByRole('alert')).toHaveTextContent(
      'Could not reach the server',
    )
  })
})
