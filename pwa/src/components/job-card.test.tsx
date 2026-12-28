import { fireEvent, render, screen, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import type { Job, JobGrant } from '../hooks/use-mux-api'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { JobCard } from './job-card'

const NOW = Date.parse('2026-11-23T10:00:00Z')
const ago = (min: number) => new Date(NOW - min * 60_000).toISOString()

const agent = { key: 'k', paneId: '%1', kind: 'claude', ref: 'w:old' }
const grant = (over: Partial<JobGrant> = {}): JobGrant => ({
  id: 'g1',
  agent,
  kind: 'bash',
  prefix: 'pnpm test',
  created: ago(30),
  expires: ago(-60),
  ...over,
})

const job = (over: Partial<Job> = {}): Job => ({
  id: 'a',
  title: 'Fix login',
  state: 'active',
  updated: 'u1',
  live: { status: 'working', paneId: '%1', ref: 'web:claude' },
  ...over,
})

const card = () => screen.getByRole('article', { name: 'Fix login' })

describe('JobCard', () => {
  it('shows the brief data a view-only device gets, nothing to press', () => {
    render(
      <JobCard
        job={{
          id: 'a',
          title: 'Fix login',
          state: 'review',
          updated: 'u',
          branch: 'feat/x',
          live: { status: 'gone', paneId: '%1', ref: 'web:claude' },
        }}
        now={NOW}
      />,
    )
    expect(within(card()).getByText('Review')).toBeInTheDocument()
    expect(within(card()).getByText('Agent no longer running')).toBeVisible()
    expect(within(card()).getByText('web:claude')).toBeVisible()
    expect(within(card()).getByText('feat/x')).toBeVisible()
    expect(screen.queryByRole('button')).toBeNull()
  })

  it('says its start failed and why, until it starts again', () => {
    const failed = (dispatch: Job['dispatch']) =>
      job({ state: 'todo', live: {}, dispatch })
    const { rerender } = render(
      <JobCard job={failed({ fails: 1, error: 'run_no_folder' })} now={NOW} />,
    )
    const said = within(card()).getByTestId('job-start-failed')
    expect(said).toHaveTextContent(
      /^Start failed: .*cannot tell where it starts/,
    )
    rerender(
      <JobCard job={failed({ fails: 1, error: 'brand_new' })} now={NOW} />,
    )
    expect(said).toHaveTextContent('Start failed: code brand_new')
    rerender(
      <JobCard
        job={failed({
          error: 'run_no_folder',
          lease: { at: ago(0), step: 'tab' },
        })}
        now={NOW}
      />,
    )
    expect(screen.queryByTestId('job-start-failed')).toBeNull()
  })

  it('says why an approved job cannot start yet, over an older failure', () => {
    const waiting = (over: Partial<Job> = {}) =>
      job({
        state: 'todo',
        live: {},
        runView: { approved: true, waits: 'run_no_workspace' },
        ...over,
      })
    const { rerender } = render(
      <JobCard
        job={waiting({ dispatch: { fails: 1, error: 'no_workspace' } })}
        now={NOW}
      />,
    )
    expect(within(card()).getByTestId('job-start-waits')).toHaveTextContent(
      /^Cannot start yet: No workspace of its repository is open/,
    )
    expect(screen.queryByTestId('job-start-failed')).toBeNull()
    // Given up, it waits for the user's Try again
    rerender(
      <JobCard
        job={waiting({ dispatch: { failed: true, fails: 3, error: 'start' } })}
        now={NOW}
      />,
    )
    expect(screen.queryByTestId('job-start-waits')).toBeNull()
    expect(screen.getByTestId('job-start-failed')).toBeInTheDocument()
    rerender(<JobCard job={waiting({ runView: undefined })} now={NOW} />)
    expect(screen.queryByTestId('job-start-waits')).toBeNull()
  })

  it('shows its pull requests as a chip, to a view-only device too', () => {
    render(
      <JobCard
        job={job({
          ciSummary: { worst: 'pending', count: 1, numbers: [7] },
        })}
        now={NOW}
      />,
    )
    expect(
      within(card()).getByRole('img', {
        name: 'Pull requests #7: checks running',
      }),
    ).toBeVisible()
  })

  it('names the pane of an agent the job had, and none without an agent', () => {
    const { rerender } = render(
      <JobCard job={job({ live: {}, agent })} now={NOW} />,
    )
    expect(within(card()).getByText('w:old')).toBeVisible()
    expect(within(card()).getByText('Active')).toBeVisible()
    rerender(<JobCard job={job({ live: {}, state: 'todo' })} now={NOW} />)
    expect(card().textContent).toBe('Fix loginTo do')
  })

  it.each([
    ['working', false, 'Working'],
    ['blocked', false, 'Waiting for an answer'],
    ['background', false, 'Waiting for background work'],
    ['idle', false, 'Idle'],
    ['idle', true, 'Turn ended, not read yet'],
    ['unknown', false, 'Could not be read'],
  ] as const)('tells a %s agent (unread %s)', (status, unread, words) => {
    render(<JobCard job={job({ live: { status, unread } })} now={NOW} />)
    expect(within(card()).getByText(words)).toBeVisible()
  })

  it("is one button opening a full client's details, with its counts", () => {
    const onSelect = vi.fn()
    const j = job({
      diff: { commits: 1, files: 3, at: ago(2) },
      grants: [grant(), grant({ id: 'g2', revoked: ago(1) })],
      worktree: { branch: 'feat/x', dir: '/w/x' },
    })
    const { rerender } = render(
      <JobCard job={j} now={NOW} onSelect={onSelect} />,
    )
    const open = within(card()).getByRole('button', { name: 'Fix login' })
    expect(within(card()).getAllByRole('button')).toHaveLength(1)
    expect(open).toHaveAttribute('aria-pressed', 'false')
    expect(open).toHaveAccessibleDescription(
      /Working.*web:claude.*feat\/x.*1 commit · 3 files · 1 grant/,
    )
    fireEvent.click(open)
    expect(onSelect).toHaveBeenCalledWith(j)
    rerender(<JobCard job={j} now={NOW} onSelect={onSelect} selected />)
    expect(open).toHaveAttribute('aria-pressed', 'true')
  })

  it('counts nothing a job has not, nor for a view-only device', () => {
    const j = job({
      diff: { commits: 2, files: 1, at: ago(2) },
      grants: [grant()],
    })
    const { rerender } = render(<JobCard job={j} now={NOW} />)
    expect(card()).not.toHaveTextContent('commit')
    expect(card()).not.toHaveTextContent('grant')
    rerender(<JobCard job={job()} now={NOW} onSelect={vi.fn()} />)
    expect(card()).not.toHaveTextContent('commit')
    expect(card()).not.toHaveTextContent('grant')
  })

  it.each([
    [false, 'job-ledger-case'],
    [true, 'main'],
  ])(
    'shows the worktree branch only while its agent works in it (outside %s)',
    (outsideWorktree, branch) => {
      render(
        <JobCard
          job={job({
            worktree: { branch: 'job-ledger-case', dir: '/wt/job-ledger-case' },
            live: {
              status: 'idle',
              paneId: '%1',
              branch: outsideWorktree ? 'main' : 'job-ledger-case',
              outsideWorktree,
            },
          })}
          now={NOW}
        />,
      )
      expect(within(card()).getByText(branch)).toBeInTheDocument()
    },
  )

  it('shows the hidden characters of the title and the branch', () => {
    render(
      <JobCard
        job={job({ title: 'Fix\u202elogin', branch: 'feat/\u200bx', live: {} })}
        now={NOW}
        onSelect={vi.fn()}
      />,
    )
    expect(screen.getByRole('button', { name: 'Fix⟨U+202E⟩login' })).toBe(
      screen.getByRole('article').querySelector('button'),
    )
    expect(screen.getByText('Fix⟨U+202E⟩login')).toBeVisible()
    expect(screen.getByText('feat/⟨U+200B⟩x')).toBeInTheDocument()
  })

  describe('priority, dependencies and workspace', () => {
    const waits = () => screen.getByTestId('job-waits')

    it('marks a high and a low priority, never a normal one', () => {
      const { rerender } = render(
        <JobCard
          job={job({ priority: 'high' })}
          now={NOW}
          onSelect={vi.fn()}
        />,
      )
      expect(within(card()).getByText('High priority')).toHaveClass(
        'text-warning',
      )
      // In the card's description, for a screen reader
      expect(
        screen.getByRole('button', { name: 'Fix login' }),
      ).toHaveAccessibleDescription(/High priority/)
      rerender(<JobCard job={job({ priority: 'low' })} now={NOW} />)
      expect(within(card()).getByText('Low priority')).toHaveClass(
        'text-fg-subtle',
      )
      rerender(<JobCard job={job()} now={NOW} />)
      expect(within(card()).queryByText(/priority/)).toBeNull()
    })

    it('tells that a job waits on the user while a question about it is open', () => {
      const { rerender } = render(
        <JobCard
          job={job({
            state: 'todo',
            openAsks: ['Q2', 'Q3'],
            blockedBy: 'open_ask',
          })}
          now={NOW}
        />,
      )
      const chip = screen.getByTestId('job-asks')
      expect(chip).toHaveTextContent('Waits on you')
      expect(chip).toHaveTextContent('Waits on your answer to Q2 Q3')
      rerender(
        <JobCard job={job({ state: 'done', openAsks: ['Q2'] })} now={NOW} />,
      )
      expect(screen.queryByTestId('job-asks')).toBeNull()
      rerender(<JobCard job={job({ state: 'todo' })} now={NOW} />)
      expect(screen.queryByTestId('job-asks')).toBeNull()
    })

    it('tells what a job to do waits on, flagged when one failed', () => {
      const { rerender } = render(
        <JobCard
          job={job({ state: 'todo', waitsOn: ['b', 'c'], after: ['b', 'c'] })}
          now={NOW}
        />,
      )
      expect(waits()).toHaveTextContent('Waits on 2 jobs')
      expect(waits()).toHaveClass('text-fg')
      rerender(
        <JobCard
          job={job({ state: 'todo', waitsOn: ['b'], waitsOnFailed: ['b'] })}
          now={NOW}
        />,
      )
      expect(waits()).toHaveTextContent(
        'Waits on 1 job · 1 failed or abandoned',
      )
      expect(waits()).toHaveClass('text-danger')
      // Waiting on nothing: no chip
      rerender(<JobCard job={job({ state: 'todo', after: ['b'] })} now={NOW} />)
      expect(screen.queryByTestId('job-waits')).toBeNull()
    })

    it.each(['active', 'review', 'done'] as const)(
      'only informs on a %s job',
      (state) => {
        render(
          <JobCard
            job={job({ state, waitsOn: ['b'], waitsOnFailed: ['b'] })}
            now={NOW}
          />,
        )
        expect(waits()).toHaveClass('text-fg-subtle')
        expect(waits()).not.toHaveClass('text-danger')
      },
    )

    it('names the jobs it waits on for a screen reader and as a tooltip', () => {
      const jobs = [
        job({ id: 'b', title: 'Build\u200b API', state: 'todo' }),
        job({ id: 'c', title: 'Secret', state: 'todo', workspace: 'w2' }),
      ]
      render(
        <JobCard
          job={job({ state: 'todo', waitsOn: ['b', 'c', 'gone'] })}
          now={NOW}
          jobs={jobs}
          hidden={new Set(['w2'])}
          onSelect={vi.fn()}
        />,
      )
      const names = `Waits on: ${visibleUnsafe('Build\u200b API')}, Hidden, gone`
      expect(waits()).toHaveAttribute('title', names)
      // Only the count shows: the card grows no longer
      expect(within(waits()).getByText(names)).toHaveClass('sr-only')
      expect(within(waits()).getByText('Waits on 3 jobs')).toHaveAttribute(
        'aria-hidden',
        'true',
      )
      expect(
        screen.getByRole('button', { name: 'Fix login' }),
      ).toHaveAccessibleDescription(/Waits on: Build.* API, Hidden, gone/)
      expect(screen.queryByText(/Secret/)).toBeNull()
    })

    it('names the waits by id without the list of jobs', () => {
      render(<JobCard job={job({ state: 'todo', waitsOn: ['b'] })} now={NOW} />)
      expect(waits()).toHaveAttribute('title', 'Waits on: b')
    })

    it('counts and names the unfinished jobs waiting on it', () => {
      const unlocks = () => screen.getByTestId('job-unlocks')
      const jobs = [
        job({ id: 'a', state: 'active' }),
        job({ id: 'b', title: 'Deploy', state: 'todo', after: ['a'] }),
        job({
          id: 'c',
          title: 'Secret',
          state: 'review',
          after: ['a'],
          workspace: 'w2',
        }),
        job({ id: 'd', title: 'Old', state: 'done', after: ['a'] }),
        job({ id: 'e', title: 'Other', state: 'todo', after: ['x'] }),
      ]
      const { rerender } = render(
        <JobCard
          job={jobs[0]}
          now={NOW}
          jobs={jobs}
          hidden={new Set(['w2'])}
          onSelect={vi.fn()}
        />,
      )
      expect(unlocks()).toHaveAttribute('title', 'Unlocks: Deploy, Hidden')
      expect(within(unlocks()).getByText('Unlocks 2 jobs')).toHaveAttribute(
        'aria-hidden',
        'true',
      )
      expect(
        screen.getByRole('button', { name: 'Fix login' }),
      ).toHaveAccessibleDescription(/Unlocks: Deploy, Hidden/)
      // Not without a hidden set: every title shows
      rerender(<JobCard job={jobs[0]} now={NOW} jobs={jobs.slice(0, 2)} />)
      expect(unlocks()).toHaveAttribute('title', 'Unlocks: Deploy')
      expect(within(unlocks()).getByText('Unlocks 1 job')).toBeVisible()
      // A done job lets them go on already
      rerender(
        <JobCard job={{ ...jobs[0], state: 'done' }} now={NOW} jobs={jobs} />,
      )
      expect(screen.queryByTestId('job-unlocks')).toBeNull()
      // Every job waiting on it finished: nothing to unlock
      rerender(
        <JobCard job={jobs[0]} now={NOW} jobs={[jobs[0], jobs[3], jobs[4]]} />,
      )
      expect(screen.queryByTestId('job-unlocks')).toBeNull()
      expect(card().textContent).toBe('Fix loginActiveWorkingweb:claude')
    })

    it('names the workspace for a screen reader and shows it', () => {
      render(<JobCard job={job()} now={NOW} workspace="acme-api" />)
      expect(within(card()).getByText('In workspace acme-api')).toHaveClass(
        'sr-only',
      )
      expect(within(card()).getByText('acme-api')).toHaveAttribute(
        'aria-hidden',
        'true',
      )
    })

    it("shows a view-only device's brief fields the same", () => {
      render(
        <JobCard
          job={{
            id: 'a',
            title: 'Fix login',
            state: 'todo',
            updated: 'u',
            live: {},
            priority: 'high',
            after: ['b'],
            waitsOn: ['b'],
            workspace: 'w1',
          }}
          now={NOW}
          workspace="w1"
        />,
      )
      expect(within(card()).getByText('High priority')).toBeVisible()
      expect(waits()).toHaveTextContent('Waits on 1 job')
      expect(within(card()).getByText('w1')).toBeVisible()
      expect(screen.queryByRole('button')).toBeNull()
    })
  })
})

describe('JobCard setup and teardown', () => {
  it("shows a view-only device's brief setup and teardown, and never a Log button", () => {
    render(
      <JobCard
        job={job({
          setup: { runId: 'r1', state: 'ok', warnings: 1 },
          teardown: { runId: 'r2', state: 'timeout' },
        })}
        now={NOW}
      />,
    )
    expect(within(card()).getByTestId('setup-chip-setup')).toHaveTextContent(
      'Setup: done with warnings (1 refused)',
    )
    expect(within(card()).getByTestId('setup-chip-teardown')).toHaveTextContent(
      'Teardown: timed out',
    )
    expect(screen.queryByText('Log')).toBeNull()
    expect(screen.queryByRole('button')).toBeNull()
  })

  it("reads a full client's setup from the job's worktree", () => {
    render(
      <JobCard
        job={job({
          worktree: {
            branch: 'feat/x',
            dir: '/wt/x',
            setup: { runId: 'r1', state: 'failed', exit: 2 },
          },
        })}
        now={NOW}
        onSelect={vi.fn()}
      />,
    )
    expect(within(card()).getByTestId('setup-chip-setup')).toHaveTextContent(
      'Setup: failed (exit 2)',
    )
    expect(within(card()).queryByTestId('setup-chip-teardown')).toBeNull()
  })

  it('shows no chip without a run', () => {
    render(<JobCard job={job()} now={NOW} />)
    expect(screen.queryByTestId('setup-chip-setup')).toBeNull()
  })
})

describe('JobCard, who assigned it', () => {
  const owned = (over: Partial<Job> = {}) =>
    job({
      workspace: 'w1',
      owners: [
        { role: 'started', status: 'running', paneId: '%2', ref: 'app/lead' },
        { role: 'created', status: 'running', paneId: '%3', ref: 'app/x' },
      ],
      ...over,
    })

  it('names the orchestrator pane that started it in a chip beside its workspace, which filters the Plan', () => {
    const onSelect = vi.fn()
    const onFilterOwner = vi.fn()
    render(
      <JobCard
        job={owned()}
        now={NOW}
        workspace="api"
        onSelect={onSelect}
        onFilterOwner={onFilterOwner}
      />,
    )
    const chip = within(card()).getByRole('button', {
      name: 'Assigned by app/lead. Show its jobs in the Plan',
    })
    expect(chip).toHaveAttribute('data-testid', 'job-owner-chip')
    expect(chip).toHaveAttribute(
      'title',
      'Assigned by app/lead. Show its jobs in the Plan',
    )
    expect(chip).toHaveTextContent('app/lead')
    expect(within(card()).queryByText(/app\/x/)).toBeNull()
    // Same row as the workspace, and never inside the card's button
    expect(chip.parentElement).toBe(
      within(card()).getByText('api').parentElement?.parentElement,
    )
    const open = within(card()).getByRole('button', { name: 'Fix login' })
    expect(open.contains(chip)).toBe(false)
    expect(chip.closest('button')).toBe(chip)
    fireEvent.click(chip)
    expect(onFilterOwner).toHaveBeenCalledWith('%2')
    expect(onSelect).not.toHaveBeenCalled()
  })

  it('lets the pointer through its content to the button, but for the chips', () => {
    const onSelect = vi.fn()
    const j = owned({ waitsOn: ['b'] })
    render(
      <JobCard job={j} now={NOW} onSelect={onSelect} onFilterOwner={vi.fn()} />,
    )
    const open = within(card()).getByRole('button', { name: 'Fix login' })
    expect(open.nextElementSibling).toHaveClass('pointer-events-none')
    expect(screen.getByTestId('job-waits')).toHaveClass('pointer-events-auto')
    expect(screen.getByTestId('job-owner-chip')).toHaveClass(
      'pointer-events-auto',
    )
    // A chip with a tooltip clicked: the card's button opens it, once
    fireEvent.click(screen.getByTestId('job-waits'))
    expect(onSelect).toHaveBeenCalledTimes(1)
    expect(onSelect).toHaveBeenCalledWith(j)
    expect(
      within(card()).getByRole('button', { name: 'Fix login' }),
    ).toHaveFocus()
    fireEvent.click(within(card()).getByRole('button', { name: 'Fix login' }))
    expect(onSelect).toHaveBeenCalledTimes(2)
  })

  it('only shows the chip without a filter, or without the pane id', () => {
    const { rerender } = render(<JobCard job={owned()} now={NOW} />)
    expect(screen.queryByRole('button')).toBeNull()
    expect(screen.getByTestId('job-owner-chip')).toHaveAttribute(
      'title',
      'Assigned by app/lead',
    )
    expect(
      within(screen.getByTestId('job-owner-chip')).getByText(
        'Assigned by app/lead',
      ),
    ).toHaveClass('sr-only')
    rerender(
      <JobCard
        job={job({
          owners: [{ role: 'started', status: 'running', ref: 'app/lead' }],
        })}
        now={NOW}
        onSelect={vi.fn()}
        onFilterOwner={vi.fn()}
      />,
    )
    expect(screen.getByTestId('job-owner-chip').tagName).toBe('SPAN')
  })

  it('shows nothing for an orchestrator gone, another Termote, no owner or no name', () => {
    const { rerender } = render(
      <JobCard
        job={job({ owners: [{ role: 'started', status: 'gone' }] })}
        now={NOW}
      />,
    )
    expect(screen.queryByTestId('job-owner-chip')).toBeNull()
    expect(within(card()).queryByText(/Assigned|orchestrator/)).toBeNull()
    rerender(
      <JobCard job={job({ createdBy: 'origin:0123456789abcdef' })} now={NOW} />,
    )
    expect(screen.queryByTestId('job-owner-chip')).toBeNull()
    expect(within(card()).queryByText(/Termote/)).toBeNull()
    rerender(<JobCard job={job({ createdBy: 'pwa', owners: [] })} now={NOW} />)
    expect(screen.queryByTestId('job-owner-chip')).toBeNull()
    rerender(
      <JobCard
        job={job({ owners: [{ role: 'started', status: 'running' }] })}
        now={NOW}
      />,
    )
    expect(screen.queryByTestId('job-owner-chip')).toBeNull()
  })
})
