import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const { mockRun, mockCheck, mockChain } = vi.hoisted(() => ({
  mockChain: vi.fn(),
  mockRun: vi.fn(),
  mockCheck: vi.fn(),
}))
vi.mock('../hooks/use-jobs', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-jobs')>()),
  runJob: (...a: unknown[]) => mockRun(...a),
  setJobCheck: (...a: unknown[]) => mockCheck(...a),
  setJobAfterCheck: (...a: unknown[]) => mockChain(...a),
}))

import {
  type OpenMachine,
  OpenMachineContext,
} from '../contexts/open-machine-context'
import { type Job, RequestError } from '../hooks/use-mux-api'
import { setCurrentMachineForTest } from '../utils/api-base'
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

  it('shows every line that may run as a command, past the start of the prompt too', () => {
    const early = ['!make a', 'two', 'three', 'four', 'five', 'six']
    const { container, rerender } = render(
      <JobRunSection
        job={job({
          prompt: [...early, 'seven', '  !make late\u202e', 'nine'].join('\n'),
        })}
        canApprove
      />,
    )
    expect(screen.getByText(/^2 lines start with "!"/)).toBeInTheDocument()
    const late = screen.getByTestId('job-run-late-commands')
    expect(late.textContent).toBe('  !make late⟨U+202E⟩\n')
    expect(late).toHaveClass('whitespace-pre-wrap', 'break-words')
    // The rest of the prompt stays in the job's own text
    expect(container).not.toHaveTextContent('seven')
    // All of them in the start shown: not repeated
    rerender(
      <JobRunSection job={job({ prompt: early.join('\n') })} canApprove />,
    )
    expect(screen.queryByTestId('job-run-late-commands')).toBeNull()
  })

  it('marks each character of the prompt its reader would not see, past its start too', () => {
    const { rerender } = render(
      <JobRunSection
        job={job({
          prompt: `fix\ufe00\ufe01 it\n2\n3\n4\n5\n6\n7\nlate\u200d\u200c`,
          runView: {
            approved: true,
            digest: 'd1',
            blocked: 'run_prompt_hidden',
          },
        })}
        canApprove
      />,
    )
    expect(screen.getByText(/fix⟨U\+FE00⟩⟨U\+FE01⟩ it/)).toBeInTheDocument()
    expect(screen.getByTestId('job-run-late-commands').textContent).toBe(
      'late\u200d⟨U+200C⟩\n',
    )
    expect(
      screen.getByText(/^The prompt has 3 characters you would not see/),
    ).toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent(
      'The prompt has characters you would not see. Write it without them',
    )
    expect(approve()).toBeNull()
    // Emoji and scripts that need a joiner are ordinary text
    const plain = '👩\u200d💻 می\u200cخواهم क्\u200dष ❤\ufe0f\u200d🔥'
    rerender(<JobRunSection job={job({ prompt: plain })} canApprove />)
    expect(screen.getByText(plain)).toBeInTheDocument()
    expect(screen.queryByText(/you would not see/)).toBeNull()
    expect(approve()).toBeInTheDocument()
  })

  it('marks them in what is approved with the prompt', () => {
    const view = {
      approved: false,
      digest: 'd1',
      checkCommands: ['pnpm test\ufe00'],
      checkTimeout: 15,
      checkSum: 's1',
    }
    const { rerender } = render(
      <JobRunSection
        job={job({
          run: {
            kind: 'claude',
            mode: 'plan',
            check: true,
            worktree: { branch: 'fix\ufe01', base: 'main\ufe02' },
          },
          runView: view,
        })}
        canApprove
      />,
    )
    expect(screen.getByText('fix⟨U+FE01⟩')).toBeInTheDocument()
    expect(screen.getByText('from main⟨U+FE02⟩')).toBeInTheDocument()
    expect(screen.getByTestId('job-run-check').textContent).toBe(
      'pnpm test⟨U+FE00⟩\n',
    )
    rerender(
      <JobRunSection
        job={job({ runView: { ...view, folder: '/src/a\ufe00' } })}
        canApprove
      />,
    )
    expect(screen.getByText('Runs in /src/a⟨U+FE00⟩')).toBeInTheDocument()
  })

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

  it('says an approval lets an orchestrator start the job, once when the mode loosens', () => {
    const { rerender } = render(<JobRunSection job={job()} canApprove />)
    expect(
      screen.getByText(/orchestrator start this job.*start --job a,/),
    ).not.toHaveTextContent('good for one start')
    const view = { approved: false, digest: 'd1', loosens: true }
    rerender(<JobRunSection job={job({ runView: view })} canApprove />)
    expect(screen.getByText(/orchestrator start this job/)).toHaveTextContent(
      'each approval is good for one start',
    )
    expect(screen.getByText(/A worktree is no boundary/)).toBeInTheDocument()
    rerender(
      <JobRunSection
        job={job({ runView: { ...view, approved: true } })}
        canApprove
      />,
    )
    expect(screen.getByText(/orchestrator start this job/)).toBeInTheDocument()
    // Under way, blocked or started: there is nothing to approve
    for (const over of [
      {
        runView: { ...view, approved: true },
        dispatch: { lease: { at: 'x', step: 'tab' } },
      },
      { runView: { ...view, blocked: 'run_remote' } },
      { runView: { ...view, approved: true }, state: 'active' as const },
    ]) {
      rerender(<JobRunSection job={job(over)} canApprove />)
      expect(screen.queryByText(/orchestrator start this job/)).toBeNull()
    }
  })

  it('shows no prompt for a job without one', () => {
    render(<JobRunSection job={job({ prompt: undefined })} canApprove />)
    expect(
      screen.queryByText('The prompt Termote sends begins with:'),
    ).toBeNull()
  })

  it('says that a run changed since its approval, which the server ended', () => {
    render(
      <JobRunSection
        job={job({ runView: { approved: false, changed: true, digest: 'd1' } })}
        canApprove
      />,
    )
    expect(screen.getByRole('status')).toHaveTextContent(
      'Changed since you approved it',
    )
    expect(approve()).toBeInTheDocument()
  })

  it('asks for a new approval once the one start of the last was made', () => {
    const used = { approved: false, used: true, digest: 'd1', loosens: true }
    const dispatch = { failed: true, fails: 1, error: 'bind' }
    const { rerender } = render(
      <JobRunSection job={job({ runView: used, dispatch })} canApprove />,
    )
    expect(screen.getByRole('status')).toHaveTextContent(
      'Your approval was for one start',
    )
    expect(approve()).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Try again' })).toBeNull()
    // A schedule's job is approved with its schedule: no button here
    rerender(
      <JobRunSection
        job={job({ runView: { ...used, blocked: 'run_used' }, dispatch })}
        canApprove
      />,
    )
    expect(screen.getByRole('status')).toHaveTextContent(
      'was good for one start, already made',
    )
    expect(approve()).toBeNull()
    // The start went well and the job came back to do: nothing left behind
    rerender(
      <JobRunSection job={job({ runView: used, dispatch: {} })} canApprove />,
    )
    expect(screen.getByRole('status')).toHaveTextContent(
      /Approve it again to start it once more$/,
    )
  })

  it.each([
    ['tab_left', 'look at your tabs first'],
    ['worktree_left', 'The worktree it made could not be removed'],
  ])('says what a used start left behind: %s', (error, text) => {
    render(
      <JobRunSection
        job={job({
          runView: { approved: false, used: true, digest: 'd1', loosens: true },
          dispatch: { failed: true, fails: 0, error },
        })}
        canApprove
      />,
    )
    const status = screen.getByRole('status')
    expect(status).toHaveTextContent('Approve it again to start it once more. ')
    expect(status).toHaveTextContent(text)
    expect(screen.queryByRole('button', { name: 'Try again' })).toBeNull()
  })

  it('turns going on from checked jobs on or off, where the server takes it', async () => {
    mockChain.mockReset().mockResolvedValue(job())
    const run = { kind: 'claude', worktree: { branch: 'x' }, check: true }
    const waits = job({
      run,
      after: ['b'],
      autoWaits: [{ job: 'b', reason: 'check' }],
    })
    const show = (j: Job, over = {}) => (
      <JobRunSection
        job={j}
        canApprove
        canChange
        canChain
        jobs={[job({ id: 'b', title: 'Before' })]}
        {...over}
      />
    )
    const toggle = () =>
      screen.queryByRole('switch', { name: /Run right after the job before/ })
    const { rerender } = render(show(waits))
    expect(screen.getByText('Waits for the check of Before')).toBeVisible()
    expect(toggle()).not.toBeChecked()
    await act(async () => fireEvent.click(toggle() as HTMLElement))
    expect(mockChain).toHaveBeenCalledWith(waits, run, true, true)
    // On, with the jobs it waited on gone since: it can be turned off
    const kept = { ...run, afterHeads: ['a'.repeat(40)] }
    const off = render(<JobRunSection job={job({ run: kept })} canApprove />)
    expect(screen.queryByText(/removed since/)).toBeNull()
    off.unmount()
    const shown = render(
      <JobRunSection
        job={job({ run: { ...kept, afterCheck: true } })}
        canApprove
      />,
    )
    expect(
      screen.getByText(
        'Also starts from the work of jobs removed since: aaaaaaaaaaaa',
      ),
    ).toBeVisible()
    shown.unmount()
    const on = job({ run: { ...run, check: undefined, afterCheck: true } })
    rerender(show(on))
    expect(toggle()).toBeChecked()
    mockChain.mockRejectedValue(new Error('offline'))
    await act(async () => fireEvent.click(toggle() as HTMLElement))
    expect(mockChain).toHaveBeenLastCalledWith(on, on.run, false, false)
    expect(screen.getByRole('alert')).toHaveTextContent(
      'Could not reach the server',
    )
    for (const [j, over] of [
      [waits, { canChain: false }],
      [waits, { canChange: false }],
      [job({ run }), {}],
      [job({ run: { kind: 'claude' }, after: ['b'] }), {}],
      [{ ...waits, state: 'review' as const }, {}],
      [{ ...waits, dispatch: { lease: { at: '', step: 'tab' } } }, {}],
    ] as const) {
      rerender(show(j, over))
      expect(toggle()).toBeNull()
    }
  })

  it.each([
    ['chain_base_missing', /the commit it goes on from is no longer/],
    ['chain_branch_exists', /a branch with its name exists already/],
    ['chain_base_other', /did not start at the commit of the job before/],
  ])('says why a chained start stopped: %s', (error, words) => {
    render(
      <JobRunSection
        job={job({ dispatch: { failed: true, error } })}
        canApprove
      />,
    )
    expect(screen.getByRole('status')).toHaveTextContent(words)
  })

  it('shows the check commands an approval covers, and turns the check on or off', async () => {
    mockCheck.mockReset().mockResolvedValue(job())
    const run = { kind: 'claude', worktree: { branch: 'feat/x' } }
    const runView = {
      approved: false,
      digest: 'd1',
      checkCommands: ['pnpm test\u202e', 'make lint'],
      checkTimeout: 15,
      checkSum: 's1',
    }
    const off = job({ run, runView })
    const { rerender } = render(
      <JobRunSection job={off} canApprove canChange />,
    )
    const toggle = () =>
      screen.queryByRole('switch', { name: /Run the repository's check/ })
    expect(toggle()).not.toBeChecked()
    expect(screen.queryByTestId('job-run-check')).toBeNull()
    await act(async () => fireEvent.click(toggle() as HTMLElement))
    expect(mockCheck).toHaveBeenCalledWith(off, off.run, true)

    const on = job({ run: { ...run, check: true }, runView })
    rerender(<JobRunSection job={on} canApprove canChange />)
    expect(toggle()).toBeChecked()
    expect(screen.getByTestId('job-run-check').textContent).toBe(
      'pnpm test⟨U+202E⟩\nmake lint\n',
    )
    expect(screen.getByText(/for 15 min at most/)).toBeInTheDocument()
    expect(screen.getByText(/with nobody watching/)).toBeInTheDocument()
    mockCheck.mockRejectedValueOnce(new Error('offline'))
    await act(async () => fireEvent.click(toggle() as HTMLElement))
    expect(mockCheck).toHaveBeenLastCalledWith(on, on.run, false)
    expect(screen.getByRole('alert')).toBeInTheDocument()

    // A server that does not say how long
    rerender(
      <JobRunSection
        job={job({
          run: on.run,
          runView: { approved: false, checkCommands: ['make'] },
        })}
        canApprove
        canChange
      />,
    )
    expect(screen.getByText(/for 0 min at most/)).toBeInTheDocument()

    // No commands, or a job that cannot be changed here: no switch
    rerender(
      <JobRunSection
        job={job({ run, runView: { approved: false } })}
        canApprove
        canChange
      />,
    )
    expect(toggle()).toBeNull()
    rerender(<JobRunSection job={off} canApprove />)
    expect(toggle()).toBeNull()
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
    expect(
      screen.getByText(/Claude Code, mode Bypass permissions/),
    ).toBeInTheDocument()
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

  it('shows the folder a run without a worktree starts in, and the one approved', () => {
    const { container, rerender } = render(
      <JobRunSection
        job={job({
          runView: { approved: false, digest: 'd1', folder: '/src/a\u202epp' },
        })}
        canApprove
      />,
    )
    expect(screen.getByText('Runs in /src/a⟨U+202E⟩pp')).toBeInTheDocument()
    expect(container).not.toHaveTextContent('You approved it for')
    expect(approve()).toBeInTheDocument()
    const moved = {
      approved: false,
      changed: true,
      digest: 'd1',
      folder: '/src/app-wt',
      approvedFolder: '/src/app',
    }
    rerender(<JobRunSection job={job({ runView: moved })} canApprove />)
    expect(container).toHaveTextContent('Runs in /src/app-wt')
    expect(container).toHaveTextContent('You approved it for /src/app.')
    expect(screen.getByRole('status')).toHaveTextContent(/^Changed since/)
    // A folder that cannot be told: nothing to approve
    rerender(
      <JobRunSection
        job={job({
          runView: { approved: false, digest: 'd1', blocked: 'run_no_folder' },
        })}
        canApprove
      />,
    )
    expect(container).not.toHaveTextContent('Runs in')
    expect(approve()).toBeNull()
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
    expect(screen.getByText('Codex, mode Default')).toBeInTheDocument()
    expect(screen.queryByText('line 7')).toBeNull()
    expect(screen.getByText('…')).toBeInTheDocument()
    expect(approve()).toBeNull()
  })

  it('shows a mode it does not know as it is, hidden characters marked', () => {
    render(
      <JobRunSection
        job={job({ run: { kind: 'claude', mode: 'yo\u202elo' } })}
        canApprove
      />,
    )
    expect(
      screen.getByText('Claude Code, mode yo⟨U+202E⟩lo'),
    ).toBeInTheDocument()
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
    // Said once, by the state
    expect(screen.queryByText(/Last failure/)).toBeNull()
  })

  it('says what failed before its tab was left, the approval used or not', () => {
    const dispatch = {
      failed: true,
      fails: 1,
      error: 'tab_left',
      cause: 'pane_not_shown',
    }
    const { rerender } = render(
      <JobRunSection job={job({ dispatch })} canApprove />,
    )
    expect(screen.getByRole('status')).toHaveTextContent('may still be open')
    expect(
      screen.getByText(/^Last failure:.*did not show in time/),
    ).toBeTruthy()
    rerender(
      <JobRunSection
        job={job({
          runView: { approved: false, used: true },
          dispatch: { ...dispatch, cause: undefined },
        })}
        canApprove
      />,
    )
    expect(screen.getByRole('status')).toHaveTextContent('look at your tabs')
    expect(screen.queryByText(/Last failure/)).toBeNull()
  })

  it('says why a start failed that Termote tries again', () => {
    render(
      <JobRunSection
        job={job({ dispatch: { fails: 1, error: 'run_no_folder' } })}
        canApprove
      />,
    )
    expect(
      screen.getByText(/^Last failure:.*cannot tell where it starts/),
    ).toBeInTheDocument()
  })

  it('says why an approved run cannot start, never that it is about to', () => {
    const section = (runView: Job['runView'], over: Partial<Job> = {}) => (
      <JobRunSection job={job({ runView, ...over })} canApprove />
    )
    const { rerender } = render(
      section({ approved: true, waits: 'run_no_workspace' }),
    )
    const status = screen.getByRole('status')
    expect(status).toHaveTextContent(/^Approved, but it cannot start yet: No/)
    expect(status).not.toHaveTextContent('Termote starts it')
    expect(status).toHaveClass('text-warning')
    // No folder to tell: said by what is wrong, approved or not
    const blocked = 'run_no_folder'
    rerender(section({ approved: true, waits: blocked, blocked }))
    expect(status).toHaveTextContent(/^Approved.*in different folders/)
    rerender(section({ approved: false, waits: 'checkout_closed', blocked }))
    expect(status).toHaveTextContent(/^Cannot start yet:.*main checkout/)
    expect(approve()).toBeNull()
    // In another folder than the one approved: back there, or approved again
    rerender(section({ approved: false, changed: true, waits: 'folder_moved' }))
    expect(status).toHaveTextContent(/another folder.*approve it again/)
    expect(approve()).toBeInTheDocument()
    rerender(section({ approved: true, waits: 'brand_new' }))
    expect(status).toHaveTextContent('code brand_new')
    rerender(
      section(
        { approved: true, waits: 'run_no_workspace' },
        { dispatch: { failed: true, fails: 3, error: 'start' } },
      ),
    )
    expect(status).toHaveTextContent('Termote stopped after 3 failed starts')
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
    expect(
      screen.getByText(
        /^Last failure: Termote could not type.*then try again$/,
      ),
    ).toBeInTheDocument()
    const retry = screen.getByRole('button', { name: 'Try again' })
    await act(async () => fireEvent.click(retry))
    expect(mockRun).toHaveBeenCalledWith(expect.anything(), 'retry')
    expect(screen.getByRole('alert')).toHaveTextContent('Only you do this')
    await act(async () => fireEvent.click(retry))
    expect(screen.getByRole('alert')).toHaveTextContent(
      'Could not reach the server',
    )
  })

  it('drops a lost answer once the job shows it went through', async () => {
    mockRun.mockRejectedValueOnce(new Error('timeout'))
    const { rerender } = render(<JobRunSection job={job()} canApprove />)
    await act(async () => fireEvent.click(approve() as HTMLElement))
    expect(screen.getByRole('alert')).toBeInTheDocument()
    // A note changed elsewhere: the run still waits, so the error stays
    rerender(
      <JobRunSection job={job({ updated: 'u2', note: 'x' })} canApprove />,
    )
    expect(screen.getByRole('alert')).toBeInTheDocument()
    rerender(
      <JobRunSection
        job={job({
          updated: 'u3',
          runView: { approved: true, digest: 'd1' },
        })}
        canApprove
      />,
    )
    expect(screen.queryByRole('alert')).toBeNull()
  })
})

describe('JobRunSection, a lost answer to Try again', () => {
  it('stays until the job is no longer stopped', async () => {
    mockRun.mockReset()
    mockRun.mockRejectedValueOnce(new Error('timeout'))
    const failed = { failed: true, fails: 3, error: 'start' }
    const { rerender } = render(
      <JobRunSection job={job({ dispatch: failed })} canApprove />,
    )
    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'Try again' })),
    )
    rerender(
      <JobRunSection
        job={job({ updated: 'u2', dispatch: failed })}
        canApprove
      />,
    )
    expect(screen.getByRole('alert')).toBeInTheDocument()
    rerender(<JobRunSection job={job({ updated: 'u3' })} canApprove />)
    expect(screen.queryByRole('alert')).toBeNull()
  })
})

describe('JobRunSection on a machine', () => {
  beforeEach(() => {
    mockRun.mockReset()
    setCurrentMachineForTest('0123456789abcdef')
  })
  afterEach(() => setCurrentMachineForTest(''))

  const openUpdates = vi.fn()
  const show = (
    over: Partial<Job> = {},
    machine: Partial<OpenMachine> & { bridgeRuns?: boolean } = {},
    canApprove = true,
  ) => {
    const { bridgeRuns = true, ...rest } = machine
    return render(
      <OpenMachineContext
        value={{
          caps: { clientSideSelect: false, copyMode: true, bridgeRuns },
          capsLoaded: true,
          label: 'Box',
          openUpdates,
          ...rest,
        }}
      >
        <JobRunSection job={job(over)} canApprove={canApprove} />
      </OpenMachineContext>,
    )
  }
  const tooOld = () =>
    screen.queryByText('Termote on Box is too old for this. Update it first')

  it('approves there, naming the machine', async () => {
    mockRun.mockResolvedValue(job())
    show()
    expect(screen.getByText('Its agent starts on Box')).toBeInTheDocument()
    await act(async () => fireEvent.click(approve() as HTMLElement))
    expect(mockRun).toHaveBeenCalledWith(expect.anything(), 'approve')
    expect(tooOld()).toBeNull()
  })

  it('asks to update a machine too old for it, without a button', () => {
    show({}, { bridgeRuns: false })
    expect(tooOld()).toBeInTheDocument()
    expect(approve()).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Open its updates' }))
    expect(openUpdates).toHaveBeenCalled()
  })

  it('offers neither before the caps are read', () => {
    show({}, { bridgeRuns: false, capsLoaded: false })
    expect(tooOld()).toBeNull()
    expect(approve()).toBeNull()
  })

  it.each([
    ['its refusal', new RequestError(403, 'machine_forbidden', 'x')],
    ['a route it does not have', new RequestError(404, '', 'not found')],
  ])('knows an old machine by %s', async (_, err) => {
    mockRun.mockRejectedValue(err)
    show()
    await act(async () => fireEvent.click(approve() as HTMLElement))
    expect(tooOld()).toBeInTheDocument()
    expect(approve()).toBeNull()
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('tells a route this server does not forward from an old machine', async () => {
    mockRun.mockRejectedValue(
      new RequestError(404, 'machine_route_forbidden', 'x'),
    )
    show()
    await act(async () => fireEvent.click(approve() as HTMLElement))
    expect(tooOld()).toBeNull()
    expect(screen.getByRole('alert')).toHaveTextContent(
      'Not available on another machine',
    )
  })

  it("leaves another Termote's job to its orchestrator, and says so", () => {
    show({ runView: { approved: false, digest: 'd', blocked: 'run_remote' } })
    expect(screen.getByRole('status')).toHaveTextContent(
      "Another Termote's orchestrator made or started this job: it starts it",
    )
    expect(approve()).toBeNull()
  })

  it('says to sign in where the page came from', () => {
    show({}, {}, false)
    expect(
      screen.getByText(
        'To approve a run on Box, sign in on the Termote that opened this page',
      ),
    ).toBeInTheDocument()
    expect(approve()).toBeNull()
  })
})
