import { act, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const api = vi.hoisted(() => ({
  approve: vi.fn(),
  chain: vi.fn(),
  reload: vi.fn(),
}))
vi.mock('../hooks/use-jobs', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-jobs')>()),
  approveRuns: (...a: unknown[]) => api.approve(...a),
  setChainAfterCheck: (...a: unknown[]) => api.chain(...a),
  reloadJobs: () => api.reload(),
}))
vi.mock('./worktree-setup-sheet', () => ({
  WorktreeSetupSheet: ({
    groupId,
    onClose,
  }: {
    groupId: string
    onClose: () => void
  }) => (
    <button type="button" onClick={onClose}>
      setup of {groupId}
    </button>
  ),
}))

import {
  type OpenMachine,
  OpenMachineContext,
} from '../contexts/open-machine-context'
import { type Job, RequestError } from '../hooks/use-mux-api'
import { setCurrentMachineForTest } from '../utils/api-base'
import { JobChainApproveSheet } from './job-chain-approve-sheet'

const COMMANDS = {
  checkCommands: ['make test'],
  checkTimeout: 15,
  checkSum: 's',
}
const step = (id: string, after: string[], over: Partial<Job> = {}): Job => ({
  id,
  title: `job ${id}`,
  state: 'todo',
  updated: `${id}1`,
  live: {},
  prompt: `do ${id}`,
  after,
  workspace: 'w1',
  run: { kind: 'claude', mode: 'plan', worktree: { branch: `feat-${id}` } },
  runView: { approved: false, digest: `d${id}`, ...COMMANDS },
  ...over,
})
const three = () => [step('c', ['b']), step('a', []), step('b', ['a'])]
const chained = (j: Job): Job => ({
  ...j,
  run: {
    ...(j.run as NonNullable<Job['run']>),
    check: true,
    ...(j.after?.length ? { afterCheck: true } : {}),
  },
})

const show = (jobs: Job[], id = 'b') => {
  const onClose = vi.fn()
  const view = render(
    <JobChainApproveSheet jobId={id} jobs={jobs} onClose={onClose} />,
  )
  return {
    onClose,
    ...view,
    again: (next: Job[]) =>
      view.rerender(
        <JobChainApproveSheet jobId={id} jobs={next} onClose={onClose} />,
      ),
  }
}
const items = () => screen.getAllByTestId('job-chain-item')
const approve = () => screen.queryByRole('button', { name: /^Approve \d/ })
const toggle = () =>
  screen.queryByRole('switch', { name: 'Go on once the check passes' })

beforeEach(() => {
  api.approve.mockReset().mockResolvedValue(undefined)
  api.chain.mockReset().mockResolvedValue(undefined)
  api.reload.mockReset()
  HTMLDialogElement.prototype.showModal = function () {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close = function () {
    this.removeAttribute('open')
  }
})
afterEach(() => setCurrentMachineForTest(''))

describe('JobChainApproveSheet', () => {
  it('shows the whole prompt and the repository, and asks to read another repository again', () => {
    const lines = Array.from({ length: 9 }, (_, i) => `line ${i + 1}`)
    const jobs = three().map((j) => ({
      ...j,
      prompt: lines.join('\n'),
      repo: '/src/one',
    }))
    const { again } = show(jobs)
    expect(items()[0]).toHaveTextContent('Prompt')
    expect(items()[0]).toHaveTextContent('line 9')
    expect(items()[0]).not.toHaveTextContent('…')
    expect(items()[0]).toHaveTextContent('Repository: /src/one')
    expect(approve()).toBeEnabled()
    again(jobs.map((j) => ({ ...j, repo: '/src/two' })))
    expect(approve()).toBeDisabled()
    expect(items()[0]).toHaveTextContent('Repository: /src/two')
  })

  it('marks the characters of the prompt and the repository nobody would see', () => {
    show(
      three().map((j) => ({
        ...j,
        prompt: '1\n2\n3\n4\n5\n6\n7\ufe00',
        repo: '/src/a\ufe01',
      })),
    )
    expect(items()[0]).toHaveTextContent('7⟨U+FE00⟩')
    expect(items()[0]).toHaveTextContent('Repository: /src/a⟨U+FE01⟩')
  })

  it('asks again for a job whose one start was made, and not for the others', async () => {
    const jobs = three().map(chained)
    const [c, a, b] = jobs
    const loose = { ...a.runView, loosens: true }
    a.runView = { ...loose, approved: false, used: true }
    a.dispatch = { failed: true, fails: 1, error: 'tab_left' }
    b.runView = { ...loose, digest: 'db', approved: true }
    c.runView = { ...loose, digest: 'dc', approved: true }
    show(jobs)
    const [first, second] = items()
    expect(first).toHaveTextContent('Your approval was for one start')
    expect(first).toHaveTextContent('look at your tabs first')
    expect(second).toHaveTextContent('Approved.')
    expect(second).toHaveTextContent(
      'only once the jobs before it let it, from their work',
    )
    expect(first).not.toHaveTextContent('only once the jobs before it')
    await act(async () => fireEvent.click(approve() as HTMLElement))
    expect(api.approve).toHaveBeenCalledWith([a])
  })

  it('shows each job in the order they run, with what its card shows, and approves them in one call', async () => {
    const jobs = three()
    jobs[1].run = { ...jobs[1].run, kind: 'claude', mode: 'bypass' }
    jobs[1].runView = { ...jobs[1].runView, approved: false, loosens: true }
    jobs[1].prompt = 'one\n!rm x'
    show(jobs)
    expect(
      items().map((i) => within(i).getByRole('heading').textContent),
    ).toEqual(['1. job a', '2. job b', '3. job c'])
    const [a, b] = items()
    expect(a).toHaveTextContent('Claude Code, mode Bypass permissions')
    expect(a).toHaveTextContent('A worktree is no boundary')
    // The same words as on its own card: who may start it, and how often
    expect(a).toHaveTextContent(
      'an orchestrator start this job as shown here, with termote agents start --job a,',
    )
    expect(a).toHaveTextContent('each approval is good for one start')
    expect(b).toHaveTextContent('termote agents start --job b,')
    expect(b).not.toHaveTextContent('good for one start')
    expect(a).toHaveTextContent('1 line starts with "!"')
    expect(a).not.toHaveTextContent('Starts once')
    expect(b).toHaveTextContent('feat-b')
    expect(b).toHaveTextContent('do b')
    expect(b).toHaveTextContent('Starts once these are done: job a')
    expect(screen.queryByTestId('job-run-check')).toBeNull()
    expect(toggle()).not.toBeChecked()
    expect(approve()).toHaveTextContent(
      'Approve 3 jobs(1 with looser permissions or check commands)',
    )
    await act(async () => fireEvent.click(approve() as HTMLElement))
    expect(api.approve).toHaveBeenCalledTimes(1)
    expect(api.approve).toHaveBeenCalledWith([jobs[1], jobs[2], jobs[0]])
  })

  it('turns the whole chain to go on once checked, then shows the commands once', async () => {
    const { again } = show(three())
    let done = () => {}
    api.chain.mockReturnValue(
      new Promise<void>((r) => {
        done = r
      }),
    )
    fireEvent.click(toggle() as HTMLElement)
    expect(api.chain).toHaveBeenCalledWith(['a', 'b', 'c'], true)
    // Nothing is approved before the server's jobs are read again
    expect(approve()).toBeDisabled()
    again(three().map(chained))
    await act(async () => done())
    // Its own change needs no second reading
    expect(approve()).toBeEnabled()
    expect(toggle()).toBeChecked()
    expect(screen.getAllByTestId('job-run-check')).toHaveLength(1)
    expect(screen.getByText(/with nobody watching/)).toBeInTheDocument()
    expect(items()[1]).toHaveTextContent(
      'Starts once these pass their check: job a',
    )
    expect(items()[1]).toHaveTextContent('Its work is checked')
    api.chain.mockResolvedValue(undefined)
    await act(async () => fireEvent.click(toggle() as HTMLElement))
    expect(api.chain).toHaveBeenLastCalledWith(['a', 'b', 'c'], false)
  })

  it('approves nothing that changed while it was open before it is read', async () => {
    const jobs = three()
    const { again } = show(jobs)
    const added = [...jobs, step('d', ['c'], { prompt: 'new' })]
    again(added)
    expect(screen.getByRole('alert')).toHaveTextContent(
      'The chain changed while you were reading it',
    )
    expect(approve()).toBeDisabled()
    const read = () => screen.queryByRole('button', { name: 'I have read it' })
    fireEvent.click(read() as HTMLElement)
    expect(read()).toBeNull()
    expect(approve()).toBeEnabled()
    // Another prompt, and a check turned on elsewhere
    again(added.map((j) => ({ ...j, prompt: 'other' })))
    expect(approve()).toBeDisabled()
    again(added.map(chained))
    expect(approve()).toBeDisabled()
    again(added.map((j) => ({ ...j, updated: 'later' })))
    expect(approve()).toBeEnabled()
    // A change of the switch does not hide another one made meanwhile
    api.chain.mockImplementation(async () => again(jobs.map(chained)))
    await act(async () => fireEvent.click(toggle() as HTMLElement))
    expect(approve()).toBeDisabled()
    expect(read()).toBeInTheDocument()
  })

  it('names the workspace of each job, and what Termote adds to its prompt', () => {
    const jobs = three()
    jobs[0].workspace = 'w2'
    jobs[1].workspace = undefined
    jobs[2].runView = {
      ...jobs[2].runView,
      approved: false,
      noResume: true,
      preamble: 'No one is here.',
    }
    render(
      <JobChainApproveSheet
        jobId="a"
        jobs={jobs}
        groups={[{ id: 'w2', name: 'site' }]}
        onClose={vi.fn()}
      />,
    )
    expect(items()[0]).not.toHaveTextContent('In workspace')
    expect(items()[1]).toHaveTextContent('In workspace w1')
    expect(items()[1]).toHaveTextContent('No one is here.')
    expect(items()[1]).toHaveTextContent('cannot resume')
    expect(items()[2]).toHaveTextContent('In workspace site')
    expect(items()[2]).not.toHaveTextContent('No one is here.')
  })

  it("shows each repository's commands with its own jobs", () => {
    const jobs = three().map(chained)
    jobs[0].runView = {
      approved: false,
      checkCommands: ['go test ./...'],
      checkSum: 's2',
    }
    show(jobs)
    expect(
      items().map((i) => within(i).getByTestId('job-run-check').textContent),
    ).toEqual(['make test\n', 'make test\n', 'go test ./...\n'])
  })

  it('leaves out of the switch a job without a worktree, a started one and one of a schedule', async () => {
    const jobs = [
      step('a', [], { state: 'active' }),
      step('b', ['a']),
      step('c', ['b'], { run: { kind: 'codex' } }),
      step('d', ['b'], {
        run: {
          kind: 'claude',
          worktree: { branch: 'x' },
          approvedFrom: { source: 'schedule', id: 's' },
        },
        runView: { approved: true },
      }),
    ]
    const { again } = show(jobs)
    await act(async () => fireEvent.click(toggle() as HTMLElement))
    expect(api.chain).toHaveBeenCalledWith(['b'], true)
    expect(items()[0]).toHaveTextContent('Active')
    expect(items()[2]).not.toHaveTextContent('It has no worktree')
    again(jobs.map((j) => (j.id === 'b' ? chained(j) : j)))
    expect(items()[2]).toHaveTextContent('It has no worktree')
  })

  it('leads to the check commands when the repository has none', async () => {
    const bare = three().map((j) => ({
      ...j,
      runView: { approved: false, digest: 'd' },
    }))
    const { again } = show(bare)
    expect(toggle()).toBeNull()
    fireEvent.click(
      screen.getByRole('button', { name: 'Set up check commands' }),
    )
    fireEvent.click(screen.getByRole('button', { name: 'setup of w1' }))
    expect(api.reload).toHaveBeenCalled()
    expect(screen.queryByText('setup of w1')).toBeNull()
    // No workspace open to set them up in
    again(bare.map((j) => ({ ...j, workspace: undefined })))
    expect(
      screen.queryByRole('button', { name: 'Set up check commands' }),
    ).toBeNull()
    // Turned on before the commands went: it can still be turned off
    again(bare.map(chained))
    expect(toggle()).toBeChecked()
  })

  it('says what keeps a job from its approval, and approves none', () => {
    const jobs = three()
    jobs[0].runView = { approved: false, blocked: 'chain_no_check' }
    jobs[2].run = undefined
    show(jobs)
    expect(items()[1]).toHaveTextContent('This job has no run configuration')
    expect(items()[2]).toHaveTextContent('A job it waits on is not checked')
    const rows = () =>
      within(screen.getByTestId('job-chain-blocked'))
        .getAllByRole('listitem')
        .map((r) => r.textContent)
    expect(rows()).toEqual([
      'job b: This job has no run configuration',
      'job c: A job it waits on is not checked: turn on its check first',
    ])
    expect(approve()).toBeDisabled()
  })

  it('names a job whose reason its own state hides, one of a schedule and one the server cannot start', () => {
    const jobs = three()
    // Its last start gave up, and that is what its own line says
    jobs[0].runView = { approved: false, blocked: 'run_prompt' }
    jobs[0].dispatch = { failed: true, fails: 2 }
    jobs[1].run = {
      kind: 'claude',
      approvedFrom: { source: 'schedule', id: 's' },
    }
    jobs[2].runView = { approved: false, unsupported: true }
    const { again } = show(jobs)
    const list = screen.getByTestId('job-chain-blocked')
    expect(list).toHaveTextContent(
      'job a: A schedule or a trigger made it, so it is approved with that one, not here',
    )
    expect(list).toHaveTextContent(
      'job b: This server cannot start that agent on its own',
    )
    expect(within(list).getAllByRole('listitem')).toHaveLength(3)
    expect(list).toHaveTextContent(/job c: ./)
    // Said before the button, not after it was tapped
    expect(
      list.compareDocumentPosition(approve() as HTMLElement) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy()
    expect(approve()).toBeDisabled()
    again(three())
    expect(screen.queryByTestId('job-chain-blocked')).toBeNull()
  })

  it('leaves out the jobs approved or started already', () => {
    const jobs = three()
    jobs[1] = step('a', [], { state: 'review', run: undefined })
    jobs[2].runView = { approved: true }
    const { again, onClose } = show(jobs)
    expect(items()[0]).toHaveTextContent('Review')
    expect(items()[1]).toHaveTextContent('Approved.')
    expect(approve()).toHaveTextContent(/^Approve 1 job$/)
    jobs[0].runView = { approved: true }
    again([...jobs])
    expect(approve()).toBeNull()
    expect(screen.getByRole('status')).toHaveTextContent(
      'Every job here is approved or has started',
    )
    again(jobs.map((j) => ({ ...j, state: 'done' })))
    expect(
      screen.getByText('No job of this chain is left to do'),
    ).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Close' }))
    expect(onClose).toHaveBeenCalled()
  })

  it('takes at most as many as the server does', () => {
    const jobs = Array.from({ length: 21 }, (_, i) =>
      step(`j${i}`, i ? [`j${i - 1}`] : []),
    )
    show(jobs, 'j0')
    expect(
      screen.getByText('At most 20 jobs are approved at once'),
    ).toBeInTheDocument()
    expect(approve()).toBeDisabled()
  })

  it('names each job refused, and says when the server did not answer', async () => {
    api.approve.mockRejectedValueOnce(
      new RequestError(409, 'runs_refused', 'x', {
        refused: [{ id: 'b', code: 'run_changed' }],
      }),
    )
    show(three())
    await act(async () => fireEvent.click(approve() as HTMLElement))
    expect(screen.getByRole('alert')).toHaveTextContent('No job was approved')
    expect(items()[1]).toHaveTextContent('The job changed since you read it')
    expect(items()[0]).not.toHaveTextContent('The job changed since')
    api.approve.mockRejectedValueOnce(new RequestError(400, 'job_invalid', 'x'))
    await act(async () => fireEvent.click(approve() as HTMLElement))
    expect(items()[1]).not.toHaveTextContent('The job changed since')
    api.approve.mockRejectedValueOnce(new Error('offline'))
    await act(async () => fireEvent.click(approve() as HTMLElement))
    expect(screen.getByRole('alert')).toHaveTextContent(
      'Could not reach the server',
    )
  })

  it('names the machine the agents start on', () => {
    setCurrentMachineForTest('0123456789abcdef')
    render(
      <OpenMachineContext.Provider
        value={{ label: 'Box' } as unknown as OpenMachine}
      >
        <JobChainApproveSheet jobId="a" jobs={three()} onClose={vi.fn()} />
      </OpenMachineContext.Provider>,
    )
    expect(screen.getByText('Their agents start on Box')).toBeInTheDocument()
  })
})
