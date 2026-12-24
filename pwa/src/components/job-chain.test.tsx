import { act, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const { mockChange } = vi.hoisted(() => ({ mockChange: vi.fn() }))
vi.mock('../hooks/use-jobs', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-jobs')>()),
  changeJob: (...a: unknown[]) => mockChange(...a),
}))

import {
  type OpenMachine,
  OpenMachineContext,
} from '../contexts/open-machine-context'
import { type Job, RequestError } from '../hooks/use-mux-api'
import { setCurrentMachineForTest } from '../utils/api-base'
import {
  chainsOf,
  JobAutoWaits,
  JobChainSection,
  JobChainWait,
  JobCheckMark,
} from './job-chain'

const job = (id: string, over: Partial<Job> = {}): Job => ({
  id,
  title: `job ${id}`,
  state: 'todo',
  updated: 'u1',
  live: {},
  ...over,
})
const run = { kind: 'claude', worktree: { branch: 'x' }, afterCheck: true }

beforeEach(() => {
  mockChange.mockReset().mockResolvedValue(job('a'))
  HTMLDialogElement.prototype.showModal = function () {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close = function () {
    this.removeAttribute('open')
  }
})

describe('what a job waits for', () => {
  it('says why for each job, one removed or a new reason too', () => {
    const { container, rerender } = render(
      <JobAutoWaits
        job={job('z', {
          autoWaits: [
            { job: 'a', reason: 'done' },
            { job: 'a', reason: 'failed' },
            { job: 'a', reason: 'check' },
            { job: 'a', reason: 'check_failed' },
            { job: 'a', reason: 'user' },
            { job: '', reason: 'merge' },
            { job: 'gone', reason: 'toString' },
            { job: 'a', reason: 'changed' },
            { job: 'a', reason: 'unread' },
            { job: 'a', reason: 'repo' },
          ],
        })}
        jobs={[job('a')]}
      />,
    )
    const rows = [...container.querySelectorAll('li')]
    expect(rows.map((r) => r.textContent)).toEqual([
      'Waits until job a is done',
      'job a failed or was abandoned: decide what comes next',
      'Waits for the check of job a',
      'The check of job a did not pass: read its work, then let the next jobs go on',
      'Nobody checked job a: let the next jobs go on yourself',
      'Waits for you to merge a job removed since: no single commit holds all the work it goes on from. After a squash merge, turn off “Run right after the job before passes its check”',
      'Waits until gone is done',
      'The work of job a changed since its check passed: it has to be checked again, or let the next jobs go on from it as it is now',
      'Termote cannot read the agent or the worktree of job a now, so it does not know whether its check still counts',
      'The commit of job a that passed is not in this job’s repository, and Termote did not keep which one it is in: take job a off what this job waits on, or turn off “Run right after the job before passes its check”',
    ])
    expect(rows.map((r) => r.className === 'text-warning')).toEqual([
      false,
      true,
      false,
      true,
      true,
      true,
      false,
      true,
      true,
      true,
    ])
    rerender(<JobAutoWaits job={job('z')} jobs={[]} />)
    expect(container).toBeEmptyDOMElement()
  })

  it('shows on the card the wait the user has to end first', () => {
    const jobs = [job('a'), job('b', { workspace: 'h' })]
    const waits = [
      { job: 'a', reason: 'check' },
      { job: 'b', reason: 'user' },
    ]
    const show = (over: Partial<Job>) => (
      <JobChainWait
        job={job('z', { run, autoWaits: waits, ...over })}
        jobs={jobs}
        hidden={new Set(['h'])}
      />
    )
    const { container, rerender } = render(show({}))
    // A hidden workspace's job is never named
    expect(container.textContent).toBe(
      'Nobody checked Hidden: let the next jobs go on yourself',
    )
    rerender(show({ autoWaits: waits.slice(0, 1) }))
    expect(container.textContent).toBe('Waits for the check of job a')
    for (const none of [
      { state: 'active' as const },
      { autoWaits: undefined },
      // The waits chip already says it for a plain job
      { run: { kind: 'claude' } },
    ]) {
      rerender(show(none))
      expect(container).toBeEmptyDOMElement()
    }
  })
})

describe('JobCheckMark', () => {
  it('tells the results apart by icon and words, on a job to review only', () => {
    const { container, rerender } = render(
      <JobCheckMark
        job={job('a', { state: 'review', check: { state: 'passed' } })}
      />,
    )
    const mark = () => screen.getByTestId('job-check-mark')
    const icons = new Set([mark().querySelector('svg')?.innerHTML])
    expect(mark()).toHaveTextContent('Check passed')
    for (const [state, words] of [
      ['failed', 'Check did not pass'],
      ['stopped', 'Check stopped'],
    ] as const) {
      rerender(
        <JobCheckMark job={job('a', { state: 'review', check: { state } })} />,
      )
      expect(mark()).toHaveTextContent(words)
      icons.add(mark().querySelector('svg')?.innerHTML)
    }
    expect(icons.size).toBe(3)
    // A state this version does not know is no pass
    rerender(
      <JobCheckMark
        job={job('a', { state: 'review', check: { state: 'odd' as 'failed' } })}
      />,
    )
    expect(mark()).toHaveTextContent('Check stopped')
    for (const j of [
      job('a', { state: 'done', check: { state: 'passed' } }),
      job('a', { state: 'review', check: { state: 'running' } }),
      job('a', { state: 'review' }),
    ]) {
      rerender(<JobCheckMark job={j} />)
      expect(container).toBeEmptyDOMElement()
    }
  })
})

describe('JobChainSection', () => {
  const approveChain = vi.fn()
  const chain = [
    job('a', { run: { kind: 'claude' } }),
    job('b', { after: ['a'], run }),
  ]
  const show = (
    j: Job,
    jobs: Job[],
    over: Partial<Parameters<typeof JobChainSection>[0]> = {},
  ) =>
    render(
      <JobChainSection
        job={j}
        jobs={jobs}
        canApprove
        canChain
        onApproveChain={approveChain}
        {...over}
      />,
    )
  const open = () => screen.queryByRole('button', { name: /Approve the chain/ })

  it('opens the approval of the chain, where this browser may give one', () => {
    show(chain[0], chain).unmount()
    show(chain[0], chain)
    expect(open()).toHaveTextContent('Approve the chain2 jobs')
    fireEvent.click(open() as HTMLElement)
    expect(approveChain).toHaveBeenCalledWith('a')
  })

  it('shows nothing where there is nothing to do', () => {
    for (const over of [{ canApprove: false }, { jobs: [chain[0]] }] as const) {
      const { container, unmount } = show(chain[0], chain, over as object)
      expect(container).toBeEmptyDOMElement()
      unmount()
    }
    // An older server here takes no chain: no button, no word of a machine
    show(chain[0], chain, { canChain: false })
    expect(open()).toBeNull()
    expect(screen.queryByText(/too old|older/i)).toBeNull()
  })

  it('says which commit of which job it started from', () => {
    const tree = { base: '0123456789abcdef0123', from: 'a' }
    const { rerender, container } = show(
      job('b', { state: 'active', dispatch: { tree } }),
      [job('a', { state: 'done' })],
    )
    expect(
      screen.getByText('Started from 0123456789ab, the work of job a'),
    ).toBeInTheDocument()
    // From the run's own base: its card says that one
    rerender(
      <JobChainSection
        job={job('b', {
          state: 'active',
          dispatch: { tree: { base: 'main' } },
        })}
        jobs={[]}
        canApprove
        canChain
      />,
    )
    expect(container).toBeEmptyDOMElement()
  })

  const failed = job('a', { state: 'review', check: { state: 'failed' } })
  const held = [
    failed,
    job('b', {
      run,
      after: ['a'],
      autoWaits: [{ job: 'a', reason: 'check_failed' }],
      runView: { approved: true },
    }),
  ]
  const letGo = () =>
    screen.getAllByRole('button', { name: 'Let the next jobs go on' })

  it('lets the next jobs go on once confirmed, naming them', async () => {
    show(failed, held)
    expect(screen.getByText(/^1 job waits for you/)).toBeInTheDocument()
    fireEvent.click(letGo()[0])
    const dialog = screen.getByRole('dialog')
    expect(within(dialog).getByText('job b')).toBeInTheDocument()
    fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }))
    expect(mockChange).not.toHaveBeenCalled()
    fireEvent.click(letGo()[0])
    await act(async () =>
      fireEvent.click(
        within(screen.getByRole('dialog')).getByRole('button', {
          name: 'Let the next jobs go on',
        }),
      ),
    )
    expect(mockChange).toHaveBeenCalledWith(failed, { state: 'done' })
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it.each([
    [
      'its branch, for one with a worktree',
      { worktree: { dir: '/wt', branch: 'x' } },
      /no check passed\. These jobs go on from its branch as it is now, each/,
    ],
    [
      'the commit that passed too, for one that passed',
      {
        worktree: { dir: '/wt', branch: 'x' },
        check: { state: 'passed' as const },
      },
      /or, when its worktree is gone, from the commit that passed/,
    ],
    [
      'their own base, for one without a worktree',
      {},
      /has no worktree.*starts from its own base, and may lack work of this one that is not merged/,
    ],
  ])('says before they go on where they start: %s', (_, over, words) => {
    const before = job('a', { state: 'review', ...over })
    show(before, [
      before,
      job('b', {
        run,
        after: ['a'],
        autoWaits: [{ job: 'a', reason: 'changed' }],
      }),
    ])
    fireEvent.click(letGo()[0])
    expect(screen.getByRole('dialog')).toHaveTextContent(words)
  })

  it('does not say the check no longer counts when that cannot be read', () => {
    const before = job('a', {
      state: 'review',
      worktree: { dir: '/wt', branch: 'x' },
      check: { state: 'passed' },
    })
    show(before, [
      before,
      job('b', {
        run,
        after: ['a'],
        autoWaits: [{ job: 'a', reason: 'unread' }],
      }),
    ])
    expect(
      screen.getByText(
        /cannot tell whether the check of this one still counts/,
      ),
    ).toBeInTheDocument()
    fireEvent.click(letGo()[0])
    expect(screen.getByRole('dialog')).toHaveTextContent(
      /cannot tell whether its check still counts/,
    )
  })

  it.each([
    [
      new RequestError(409, 'chain_head_unknown', 'x'),
      /did not keep which repository it is in/,
    ],
    [
      new RequestError(409, 'chain_head_unread', 'x'),
      /The next jobs cannot go on from its branch/,
    ],
    [new Error('offline'), 'Could not reach the server'],
  ])('says why they cannot: %s', async (err, words) => {
    mockChange.mockRejectedValue(err)
    show(failed, held)
    fireEvent.click(letGo()[0])
    await act(async () =>
      fireEvent.click(
        within(screen.getByRole('dialog')).getByRole('button', {
          name: 'Let the next jobs go on',
        }),
      ),
    )
    expect(screen.getByRole('alert')).toHaveTextContent(words)
  })

  describe('on a machine', () => {
    beforeEach(() => setCurrentMachineForTest('0123456789abcdef'))
    afterEach(() => setCurrentMachineForTest(''))

    it('asks to update one too old for chains, once', () => {
      const machine = (bridgeRuns: boolean) =>
        ({
          label: 'Box',
          caps: { bridgeRuns },
          capsLoaded: true,
        }) as unknown as OpenMachine
      const tree = (bridgeRuns: boolean) => (
        <OpenMachineContext.Provider value={machine(bridgeRuns)}>
          <JobChainSection
            job={chain[0]}
            jobs={chain}
            canApprove
            canChain={false}
            onApproveChain={approveChain}
          />
        </OpenMachineContext.Provider>
      )
      const { container, rerender } = render(tree(true))
      expect(container).toHaveTextContent(/Box/)
      expect(open()).toBeNull()
      // The run's own card says it then
      rerender(tree(false))
      expect(container).not.toHaveTextContent(/Box/)
    })
  })
})

describe('chainsOf', () => {
  it('gives each chain with something to approve once', () => {
    const jobs = [
      job('a', { run }),
      job('b', { run, after: ['a'] }),
      job('c', { run, state: 'done' }),
      job('d', { after: ['c'] }),
      job('e', { after: ['d'] }),
    ]
    expect(
      chainsOf(['a', 'b', 'c', 'd', 'e', 'gone'], jobs).map((c) =>
        c.map((j) => j.id),
      ),
    ).toEqual([['a', 'b']])
  })
})
