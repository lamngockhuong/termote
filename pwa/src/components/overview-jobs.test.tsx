import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { OpenMachineContext } from '../contexts/open-machine-context'
import type { JobsState } from '../hooks/use-jobs'
import type { Job } from '../hooks/use-mux-api'
import { setCurrentMachineForTest } from '../utils/api-base'
import { OverviewJobs } from './overview-jobs'

const store = vi.hoisted(() => ({ state: {} as JobsState }))
vi.mock('../hooks/use-jobs', () => ({
  useJobs: () => store.state,
  useCurrentJob: (j: Job) => j,
  addJob: vi.fn(),
  changeJob: vi.fn(),
  removeJob: vi.fn(),
  grantJob: vi.fn(),
  revokeJobGrant: vi.fn(),
  answerQuestion: vi.fn(),
  useCleanupUnsaved: () => false,
}))

// The schedules' section: what it is given, and a button that opens a job
// as its links do
const schedules = vi.hoisted(() => ({ props: [] as unknown[] }))
const triggers = vi.hoisted(() => ({ props: [] as unknown[] }))
vi.mock('./schedule-missed-banners', () => ({
  ScheduleMissedBanners: () => <p>missed-stub</p>,
}))
vi.mock('./overview-pr-triggers', () => ({
  OverviewPRTriggers: (p: { onOpenJob?: (id: string) => void }) => {
    triggers.props.push(p)
    return (
      <button type="button" onClick={() => p.onOpenJob?.('u')}>
        triggers-stub
      </button>
    )
  },
}))
vi.mock('./overview-schedules', () => ({
  OverviewSchedules: (p: { onOpenJob?: (id: string) => void }) => {
    schedules.props.push(p)
    return (
      <button type="button" onClick={() => p.onOpenJob?.('t')}>
        schedules-stub
      </button>
    )
  },
}))

const agent = { key: 'k', paneId: '%1', kind: 'claude' }
const job = (id: string, over: Partial<Job> = {}): Job => ({
  id,
  title: `job ${id}`,
  state: 'todo',
  updated: 'u',
  live: {},
  ...over,
})

const JOBS = [
  job('w', {
    state: 'active',
    agent,
    live: { status: 'blocked', paneId: '%1', ref: 'web:claude' },
  }),
  job('u', {
    state: 'active',
    live: { status: 'idle', unread: true, paneId: '%7', ref: 'x:y' },
  }),
  job('r', {
    state: 'active',
    agent,
    live: { status: 'working', paneId: '%1' },
  }),
  job('v', { state: 'review' }),
  job('t'),
  job('d', { state: 'done', agent }),
  job('f', { state: 'failed' }),
]

const AGENTS = [{ paneId: '%1', name: 'Claude Code', place: 'web' }]

function loaded(over: Partial<JobsState> = {}): JobsState {
  return {
    jobs: JOBS,
    readOnly: false,
    canGrant: true,
    ciAvailable: true,
    jobFields: [],
    finishedKeepMs: null,
    jobsMax: null,
    clockOffset: 0,
    loaded: true,
    error: false,
    unavailable: false,
    outdated: false,
    asks: [],
    asksReadOnly: false,
    asksCanReview: true,
    asksOutdated: false,
    remoteOwned: [],
    unsavedCleanups: [],
    ...over,
  }
}

function show(
  over: Partial<JobsState> = {},
  readOnly = false,
  focus?: { job?: string },
  extra: Partial<Parameters<typeof OverviewJobs>[0]> = {},
) {
  store.state = loaded(over)
  const onOpenPane = vi.fn()
  const view = render(
    <OverviewJobs
      readOnly={readOnly}
      agents={AGENTS}
      onOpenPane={onOpenPane}
      focus={focus}
      {...extra}
    />,
  )
  return { onOpenPane, ...view }
}

const plan = () => screen.getByRole('region', { name: 'Plan' })
const column = (heading: string) =>
  screen.getByRole('heading', { name: heading }).parentElement!
const titles = (heading: string) =>
  within(column(heading))
    .getAllByRole('article')
    .map((a) => a.getAttribute('aria-label'))
const pick = (title: string) =>
  fireEvent.click(
    within(screen.getByRole('article', { name: title })).getByRole('button'),
  )
const finished = () => screen.getByRole('button', { name: /^Finished · / })

describe('OverviewJobs', () => {
  it('names panes everywhere by the title their tab shows, not its number', () => {
    const agent = { key: 'k', paneId: '%1', kind: 'claude', ref: 'web/3' }
    const shown = 'web / Fix the login'
    show(
      {
        jobs: [
          job('a', {
            state: 'active',
            agent,
            live: { status: 'idle', paneId: '%1', ref: 'web/3' },
            owners: [
              {
                role: 'started',
                status: 'running',
                paneId: '%1',
                ref: 'web/3',
              },
            ],
          }),
        ],
        asks: [
          {
            id: 'Q1',
            state: 'open',
            text: 'Go on?',
            created: new Date().toISOString(),
            updated: 'u',
            live: { status: 'running', paneId: '%1', ref: 'web/3' },
          },
        ],
      },
      false,
      undefined,
      {
        groups: [{ id: 'w1', name: 'web' }],
        sessions: [
          {
            id: 't1',
            name: '3',
            autoName: 'Fix the login',
            icon: '',
            description: '',
            groupId: 'w1',
            panes: [{ id: '%1', label: 'claude', hasAgent: true }],
          },
        ],
      },
    )
    expect(screen.getByText(`Asked from ${shown}`)).toBeInTheDocument()
    expect(screen.getByTestId('job-owner-chip')).toHaveTextContent(shown)
    pick('job a')
    expect(screen.getByText(`Claude Code · ${shown}`)).toBeInTheDocument()
    expect(screen.getAllByText(`Open pane ${shown}`)).not.toHaveLength(0)
    expect(document.body).not.toHaveTextContent('web/3')
  })

  beforeEach(() => {
    localStorage.clear()
    HTMLDialogElement.prototype.showModal = vi.fn(function (
      this: HTMLDialogElement,
    ) {
      this.setAttribute('open', '')
    })
    HTMLDialogElement.prototype.close = vi.fn(function (
      this: HTMLDialogElement,
    ) {
      this.removeAttribute('open')
    })
  })

  it('groups the jobs by what they need from the user', () => {
    show()
    expect(plan()).toBeVisible()
    expect(titles('Waiting for you · 1')).toEqual(['job w'])
    expect(titles('Done, not read · 1')).toEqual(['job u'])
    expect(titles('Running · 1')).toEqual(['job r'])
    expect(titles('To review · 1')).toEqual(['job v'])
    expect(titles('To do · 1')).toEqual(['job t'])
    expect(screen.getByText('5 open jobs')).toBeVisible()
    // Finished jobs are folded away, in a table
    expect(screen.queryByRole('table')).toBeNull()
    fireEvent.click(finished())
    expect(finished()).toHaveAttribute('aria-expanded', 'true')
    const table = screen.getByRole('table', { name: 'Finished jobs' })
    expect(
      within(table)
        .getAllByRole('rowheader')
        .map((h) => h.textContent),
    ).toEqual(['job d', 'job f'])
    fireEvent.click(finished())
    expect(screen.queryByRole('table')).toBeNull()
  })

  it('pins each column heading, and keeps the cards clear of it', () => {
    show({
      jobs: [...JOBS, job('s', { state: 'review', workspace: 'w1' })],
      jobFields: ['workspace'],
    })
    const heading = screen.getByRole('heading', { name: 'Running · 1' })
    // Opaque, above the cards, at the scroller's edge past its padding
    expect(heading).toHaveClass('sticky', '-top-3', 'z-10', 'h-7', 'bg-bg')
    expect(
      within(column('Running · 1')).getByRole('article').closest('li'),
    ).toHaveClass('scroll-mt-7', '**:scroll-mt-7')
    // The toolbar and the workspace subheadings scroll away
    expect(
      screen.getByRole('button', { name: 'New job' }).parentElement,
    ).not.toHaveClass('sticky')
    fireEvent.click(screen.getByRole('switch', { name: 'Group by workspace' }))
    const subheadings = screen.getAllByRole('heading', { level: 5 })
    expect(subheadings.length).toBeGreaterThan(0)
    for (const h of subheadings) expect(h).not.toHaveClass('sticky')
  })

  it('always shows Waiting for you, and names the empty groups in one line', () => {
    show({ jobs: [job('t'), job('v', { state: 'review' })] })
    expect(column('Waiting for you · 0')).toHaveTextContent(
      'No job waits for you',
    )
    expect(screen.queryByRole('heading', { name: /^Running/ })).toBeNull()
    // Above the columns, with the groups that have no job
    expect(screen.getByText('2 open jobs', { exact: false })).toHaveTextContent(
      '2 open jobs · Done, not read 0 · Running 0',
    )
  })

  it('leaves out the finished columns no job has a value for', () => {
    show({
      jobs: [
        job('d', { state: 'done' }),
        job('f', {
          state: 'failed',
          branch: 'feat/\u202ex',
          diff: { commits: 2, files: 1, at: 'x' },
          updated: '2026-01-01T00:00:00Z',
        }),
      ],
    })
    fireEvent.click(finished())
    const table = screen.getByRole('table')
    expect(
      within(table)
        .getAllByRole('columnheader')
        .map((h) => h.textContent),
    ).toEqual(['Job', 'State', 'Worktree', 'Changes', 'Updated'])
    expect(within(table).getByText('feat/⟨U+202E⟩x')).toBeVisible()
    expect(within(table).getByText('2 commits · 1 file changed')).toBeVisible()
  })

  describe('finished jobs past or near their keep time', () => {
    const DAY = 86_400_000
    const NOW = Date.parse('2026-11-24T12:00:00Z')
    const KEEP = 30 * DAY
    // A finished job with left ms of its keep time remaining
    const aged = (id: string, left: number) =>
      job(id, {
        state: 'done',
        updated: new Date(NOW - KEEP + left).toISOString(),
      })
    const JOBS_AGED = [
      aged('far', 10 * DAY),
      aged('soon', 2.5 * DAY),
      aged('due', -DAY),
      job('new', {
        state: 'failed',
        updated: new Date(NOW - 3_600_000).toISOString(),
      }),
    ]
    beforeEach(() => {
      vi.useFakeTimers()
      vi.setSystemTime(NOW)
    })
    afterEach(() => vi.useRealTimers())
    const cell = (title: string) =>
      within(screen.getByRole('row', { name: new RegExp(`^${title} `) }))
        .getAllByRole('cell')
        .at(-1)!

    it('counts them on the group, tells the rules and marks each row', () => {
      show({ jobs: JOBS_AGED, finishedKeepMs: KEEP, jobsMax: 200 })
      expect(finished()).toHaveTextContent('Finished · 4 · 2 expire soon')
      fireEvent.click(finished())
      expect(
        screen.getByText(
          'A finished job not changed for 30 days is removed at the next change to the plan; changing a job keeps it. When the plan holds 200 jobs, the oldest finished one is removed first to make room.',
        ),
      ).toBeVisible()
      expect(cell('job far')).toHaveTextContent(/^20 d ago$/)
      expect(cell('job soon')).toHaveTextContent(
        '27 d agomay be removed in 3 days',
      )
      expect(cell('job due')).toHaveTextContent('31 d agoawaiting removal')
      expect(cell('job new')).toHaveTextContent(/^1h ago$|^1 h ago$/)
    })

    it('names one expiring job, and leaves out the limit the server does not give', () => {
      show({ jobs: [aged('due', -1)], finishedKeepMs: DAY })
      expect(finished()).toHaveTextContent('Finished · 1 · 1 expires soon')
      fireEvent.click(finished())
      expect(
        screen.getByText(
          'A finished job not changed for 1 day is removed at the next change to the plan; changing a job keeps it.',
        ),
      ).toBeVisible()
    })

    it('tells and marks nothing when the server keeps no limit', () => {
      show({ jobs: JOBS_AGED })
      expect(finished()).toHaveTextContent(/^Finished · 4$/)
      fireEvent.click(finished())
      expect(screen.queryByText(/is removed at the next change/)).toBeNull()
      expect(screen.queryByText(/may be removed|awaiting removal/)).toBeNull()
    })

    it('tells it in the details of a finished job', () => {
      show({ jobs: JOBS_AGED, finishedKeepMs: KEEP })
      fireEvent.click(finished())
      fireEvent.click(screen.getByRole('button', { name: 'job soon' }))
      expect(
        within(screen.getByRole('dialog', { name: 'job soon' })).getByText(
          'This job may be removed in 3 days unless it changes',
        ),
      ).toBeVisible()
    })
  })

  it('opens the details of a job in a sheet, the editor and grants from there', () => {
    show()
    pick('job w')
    expect(
      within(screen.getByRole('article', { name: 'job w' })).getByRole(
        'button',
      ),
    ).toHaveAttribute('aria-pressed', 'true')
    const details = screen.getByRole('dialog', { name: 'job w' })
    fireEvent.click(
      within(details).getByRole('button', { name: 'Grants of job w' }),
    )
    // One modal at a time: the details step aside for the grants
    expect(screen.queryByRole('dialog', { name: 'job w' })).toBeNull()
    const grants = screen.getByRole('dialog', { name: 'Grants of job w' })
    fireEvent.click(within(grants).getByRole('button', { name: 'Close' }))
    expect(screen.getByRole('dialog', { name: 'job w' })).toBeVisible()
    fireEvent.click(screen.getByRole('button', { name: 'Edit job w' }))
    expect(screen.getByRole('dialog', { name: 'Edit job w' })).toBeVisible()
    expect(screen.queryByRole('dialog', { name: 'job w' })).toBeNull()
    // The same card again closes the details, as does the sheet's close
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    pick('job w')
    expect(screen.queryByRole('dialog', { name: 'job w' })).toBeNull()
    pick('job w')
    fireEvent.click(
      within(screen.getByRole('dialog', { name: 'job w' })).getByRole(
        'button',
        { name: 'Close the details' },
      ),
    )
    expect(screen.queryByRole('dialog', { name: 'job w' })).toBeNull()
    expect(
      within(screen.getByRole('article', { name: 'job w' })).getByRole(
        'button',
      ),
    ).toHaveAttribute('aria-pressed', 'false')
  })

  it('keeps a column, and the focus on its card, when its count changes', () => {
    const props = { readOnly: false, agents: AGENTS, onOpenPane: vi.fn() }
    store.state = loaded()
    const { rerender } = render(<OverviewJobs {...props} />)
    const button = within(
      screen.getByRole('article', { name: 'job r' }),
    ).getByRole('button')
    act(() => button.focus())
    store.state = loaded({
      jobs: [
        ...JOBS,
        job('r2', { state: 'active', live: { status: 'working' } }),
      ],
    })
    rerender(<OverviewJobs {...props} />)
    expect(titles('Running · 2')).toEqual(['job r', 'job r2'])
    expect(button).toHaveFocus()
  })

  it('opens a finished job from its row', () => {
    show()
    fireEvent.click(finished())
    const row = screen.getByRole('button', { name: 'job d' })
    fireEvent.click(row)
    expect(row).toHaveAttribute('aria-pressed', 'true')
    const details = screen.getByRole('dialog', { name: 'job d' })
    // Finished: nothing to grant
    expect(
      within(details).queryByRole('button', { name: 'Grants of job d' }),
    ).toBeNull()
    expect(
      within(details).getByRole('button', { name: 'Edit job d' }),
    ).toBeVisible()
  })

  it('offers grants for an unfinished job with an agent or grants', () => {
    show({
      jobs: [
        ...JOBS,
        job('g', {
          state: 'review',
          grants: [
            {
              id: 'g1',
              agent,
              kind: 'edit',
              created: 'c',
              expires: '2000-01-01T00:00:00Z',
            },
          ],
        }),
      ],
    })
    const grantsIn = (title: string) => {
      pick(title)
      const found = within(
        screen.getByRole('dialog', { name: title }),
      ).queryByRole('button', { name: `Grants of ${title}` })
      pick(title)
      return found
    }
    expect(grantsIn('job w')).not.toBeNull()
    expect(grantsIn('job g')).not.toBeNull()
    expect(grantsIn('job t')).toBeNull()
  })

  it("opens the pane of a job's agent the overview shows", () => {
    const { onOpenPane } = show()
    pick('job w')
    fireEvent.click(
      screen.getByRole('button', { name: 'Open pane web:claude' }),
    )
    expect(onOpenPane).toHaveBeenCalledWith('%1')
    pick('job w')
    // %7 is no agent the overview shows
    pick('job u')
    expect(screen.getByRole('dialog', { name: 'job u' })).toBeVisible()
    expect(screen.queryByRole('button', { name: 'Open pane x:y' })).toBeNull()
  })

  it("shows the open questions above the columns, a question's job opening its details", () => {
    show({
      asks: [
        {
          id: 'Q1',
          state: 'open',
          text: 'Which way?',
          job: 'w',
          jobTitle: 'job w',
          created: new Date().toISOString(),
          updated: 'q',
        },
        { id: 'Q2', state: 'answered', created: '', text: 'done' },
      ],
    })
    const waiting = screen.getByRole('region', { name: 'Waiting on you' })
    expect(
      within(waiting)
        .getAllByRole('article')
        .map((a) => a.ariaLabel),
    ).toEqual(['Q1'])
    fireEvent.click(within(waiting).getByRole('button', { name: 'job w' }))
    expect(screen.getByRole('dialog', { name: 'job w' })).toBeVisible()
  })

  it('shows the schedules, but not to a view-only device', () => {
    const { unmount } = show()
    expect(schedules.props.at(-1)).toMatchObject({
      onOpenJob: expect.any(Function),
    })
    // A schedule's job opens as its card would
    fireEvent.click(screen.getByRole('button', { name: 'schedules-stub' }))
    expect(screen.getByRole('dialog', { name: 'job t' })).toBeInTheDocument()
    // Missed runs come before the jobs, after what else waits on the user
    expect(screen.getByText('missed-stub')).toBeInTheDocument()
    // The pull request triggers come after the schedules, given the same
    expect(triggers.props.at(-1)).toMatchObject({
      onOpenJob: expect.any(Function),
    })
    // Another job than the schedule's: the trigger's own callback opens it
    fireEvent.click(screen.getByRole('button', { name: 'triggers-stub' }))
    expect(screen.getByRole('dialog', { name: 'job u' })).toBeInTheDocument()
    unmount()
    show({}, true)
    expect(screen.queryByText('schedules-stub')).toBeNull()
    expect(screen.queryByText('triggers-stub')).toBeNull()
    expect(screen.queryByText('missed-stub')).toBeNull()
    cleanup()
    // A ledger saved by a newer Termote: shown, nothing opens from it
    show({ readOnly: true })
    expect(schedules.props.at(-1)).toMatchObject({ onOpenJob: undefined })
    expect(triggers.props.at(-1)).toMatchObject({ onOpenJob: undefined })
  })

  it.each([
    ['new enough', { bridgeSchedules: true }, true, 1, 0],
    ['too old, told once', { bridgeRuns: true }, true, 0, 1],
    ['not read yet', {}, false, 0, 0],
  ])("shows a machine's schedules: %s", (_, caps, capsLoaded, shown, old) => {
    setCurrentMachineForTest('0123456789abcdef')
    store.state = loaded()
    const at = (readOnly: boolean) => (
      <OpenMachineContext
        value={{
          caps: { clientSideSelect: false, copyMode: true, ...caps },
          capsLoaded,
          label: 'Box',
        }}
      >
        <OverviewJobs
          readOnly={readOnly}
          agents={AGENTS}
          onOpenPane={() => {}}
        />
      </OpenMachineContext>
    )
    const tooOld = 'Termote on Box is too old for this. Update it first'
    const stubs = ['schedules-stub', 'triggers-stub', 'missed-stub']
    try {
      const { rerender } = render(at(false))
      for (const stub of stubs)
        expect(screen.queryAllByText(stub)).toHaveLength(shown)
      expect(screen.queryAllByText(tooOld)).toHaveLength(old)
      rerender(at(true))
      for (const text of [...stubs, tooOld])
        expect(screen.queryByText(text)).toBeNull()
    } finally {
      setCurrentMachineForTest('')
    }
  })

  it("opens a question's job beside the columns on a wide screen, closing the Activity", () => {
    const onCloseActivity = vi.fn()
    show(
      {
        asks: [
          {
            id: 'Q1',
            state: 'open',
            text: 'Which way?',
            job: 'w',
            jobTitle: 'job w',
            created: new Date().toISOString(),
            updated: 'q',
          },
        ],
      },
      false,
      undefined,
      { wide: true, detailSlot: document.body, onCloseActivity },
    )
    const waiting = screen.getByRole('region', { name: 'Waiting on you' })
    fireEvent.click(within(waiting).getByRole('button', { name: 'job w' }))
    expect(onCloseActivity).toHaveBeenCalledTimes(1)
    expect(screen.getByRole('complementary', { name: 'job w' })).toBeVisible()
  })

  it("leaves out the questions about a hidden workspace's jobs", () => {
    const open = (id: string, j?: string) => ({
      id,
      state: 'open' as const,
      text: `question ${id}`,
      job: j,
      created: new Date().toISOString(),
      updated: id,
    })
    show(
      {
        jobs: [job('a', { workspace: 'w2' }), job('b', { workspace: 'w1' })],
        asks: [open('Q1', 'a'), open('Q2', 'b'), open('Q3')],
      },
      false,
      undefined,
      { hiddenGroupIds: new Set(['w2']) },
    )
    const waiting = screen.getByRole('region', { name: 'Waiting on you' })
    expect(
      within(waiting)
        .getAllByRole('article')
        .map((a) => a.ariaLabel),
    ).toEqual(['Q2', 'Q3'])
    expect(screen.queryByText('question Q1')).toBeNull()
  })

  it('shows no questions section with none open', () => {
    show({ asks: [{ id: 'Q2', state: 'answered', created: '' }] })
    expect(screen.queryByRole('region', { name: 'Waiting on you' })).toBeNull()
  })

  it('offers no way to change or open anything on a view-only device', () => {
    show(
      {
        jobs: [
          job('w', {
            state: 'active',
            live: { status: 'blocked', paneId: '%1', ref: 'web:claude' },
          }),
          job('d', { state: 'done' }),
        ],
      },
      true,
    )
    expect(within(plan()).queryByRole('button', { name: 'New job' })).toBeNull()
    expect(
      within(screen.getByRole('article', { name: 'job w' })).queryByRole(
        'button',
      ),
    ).toBeNull()
    fireEvent.click(finished())
    expect(within(screen.getByRole('table')).queryByRole('button')).toBeNull()
    expect(
      within(screen.getByRole('table'))
        .getAllByRole('columnheader')
        .map((h) => h.textContent),
    ).toEqual(['Job', 'State'])
  })

  it('offers nothing to change in a ledger a newer Termote saved', () => {
    show({ readOnly: true })
    expect(within(plan()).queryByRole('button', { name: 'New job' })).toBeNull()
    expect(
      within(screen.getByRole('article', { name: 'job t' })).queryByRole(
        'button',
      ),
    ).toBeNull()
  })

  it.each([
    ['with full access', false],
    ['view only', true],
  ])('opens the orchestrator setup from its ? button, %s', (_, readOnly) => {
    show({}, readOnly)
    const help = within(plan()).getByRole('button', {
      name: 'How the Plan gets filled',
    })
    help.focus()
    fireEvent.click(help)
    expect(
      screen.getByRole('dialog', { name: 'Let an agent fill the Plan' }),
    ).toBeVisible()
    expect(screen.getByText('termote skills install')).toBeVisible()
    fireEvent.click(screen.getByRole('button', { name: 'Close' }))
    expect(screen.queryByRole('dialog')).toBeNull()
    expect(help).toHaveFocus()
  })

  it('opens the orchestrator setup from the empty plan', () => {
    show({ jobs: [] })
    const link = screen.getByRole('button', { name: 'orchestrator agent' })
    link.focus()
    fireEvent.click(link)
    expect(
      screen.getByRole('dialog', { name: 'Let an agent fill the Plan' }),
    ).toBeVisible()
    // Escape: the dialog's cancel event
    fireEvent(screen.getByRole('dialog'), new Event('cancel'))
    expect(screen.queryByRole('dialog')).toBeNull()
    expect(link).toHaveFocus()
  })

  it('adds a job in its sheet', () => {
    show()
    fireEvent.click(screen.getByRole('button', { name: 'New job' }))
    expect(screen.getByRole('dialog', { name: 'New job' })).toBeVisible()
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('closes the details of a job gone, unless its editor is open', () => {
    const props = { readOnly: false, agents: AGENTS, onOpenPane: vi.fn() }
    store.state = loaded()
    const { rerender } = render(<OverviewJobs {...props} />)
    pick('job v')
    expect(screen.getByRole('dialog', { name: 'job v' })).toBeVisible()
    store.state = loaded({ jobs: JOBS.filter((j) => j.id !== 'v') })
    rerender(<OverviewJobs {...props} />)
    expect(screen.queryByRole('dialog', { name: 'job v' })).toBeNull()
    // With its editor open, the editor stays to say the job is gone
    store.state = loaded()
    rerender(<OverviewJobs {...props} />)
    pick('job t')
    fireEvent.click(screen.getByRole('button', { name: 'Edit job t' }))
    store.state = loaded({ jobs: JOBS.filter((j) => j.id !== 't') })
    rerender(<OverviewJobs {...props} />)
    expect(screen.getByRole('dialog', { name: 'Edit job t' })).toBeVisible()
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('shows the details over the columns on a wide screen, making room with the Activity', () => {
    const onCloseActivity = vi.fn()
    const props = {
      readOnly: false,
      agents: AGENTS,
      onOpenPane: vi.fn(),
      wide: true,
      detailSlot: document.body,
      onCloseActivity,
    }
    store.state = loaded()
    const { rerender } = render(
      <OverviewJobs {...props} activityOpen={false} />,
    )
    pick('job w')
    const aside = screen.getByRole('complementary', { name: 'job w' })
    expect(onCloseActivity).toHaveBeenCalledTimes(1)
    // Out of the list, scrolling on its own
    expect(aside.parentElement).toBe(document.body)
    // Its scrollbar shows only under the pointer, as the sidebar's
    expect(aside.className).toContain('scrollbar-hover')
    // Not a modal: no dialog
    expect(screen.queryByRole('dialog')).toBeNull()
    fireEvent.click(within(aside).getByRole('button', { name: 'Edit job w' }))
    expect(screen.getByRole('dialog', { name: 'Edit job w' })).toBeVisible()
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    fireEvent.click(
      within(aside).getByRole('button', { name: 'Close the details' }),
    )
    expect(screen.queryByRole('complementary')).toBeNull()
    // The Activity opened: the details close
    pick('job w')
    expect(screen.getByRole('complementary', { name: 'job w' })).toBeVisible()
    rerender(<OverviewJobs {...props} activityOpen />)
    expect(screen.queryByRole('complementary')).toBeNull()
  })

  describe("the details over a wide screen's list", () => {
    const wide = { wide: true, detailSlot: document.body }
    const aside = (name: string) => screen.getByRole('complementary', { name })
    const closed = () => expect(screen.queryByRole('complementary')).toBeNull()
    const next = () =>
      screen.getByRole('button', { name: 'Next job in the column' })
    const previous = () =>
      screen.getByRole('button', { name: 'Previous job in the column' })
    const todos = { jobs: [job('a'), job('b'), job('v', { state: 'review' })] }

    it('go to the job before and after it in its column', () => {
      show(todos, false, undefined, wide)
      pick('job a')
      expect(aside('job a')).toHaveTextContent('To do · 1 of 2')
      expect(previous()).toHaveAttribute('aria-disabled', 'true')
      fireEvent.click(previous())
      expect(aside('job a')).toBeVisible()
      fireEvent.click(next())
      expect(aside('job b')).toHaveTextContent('To do · 2 of 2')
      expect(next()).toHaveAttribute('aria-disabled', 'true')
      fireEvent.click(next())
      fireEvent.click(previous())
      expect(aside('job a')).toBeVisible()
    })

    it('go through a column in the order its workspaces are listed', () => {
      localStorage.setItem(
        'termote-plan-view:',
        JSON.stringify({ grouped: true }),
      )
      show(
        {
          jobFields: ['workspace'],
          jobs: [
            job('a', { workspace: 'w1' }),
            job('b', { workspace: 'w2' }),
            job('c', { workspace: 'w1' }),
          ],
        },
        false,
        undefined,
        wide,
      )
      pick('job a')
      fireEvent.click(next())
      expect(aside('job c')).toBeVisible()
    })

    it('have no place for a job the search leaves out', () => {
      show(
        { jobs: [job('a'), job('z', { title: 'zebra' })] },
        false,
        undefined,
        wide,
      )
      pick('job a')
      fireEvent.change(screen.getByRole('searchbox'), {
        target: { value: 'zebra' },
      })
      expect(aside('job a')).toBeVisible()
      expect(
        screen.queryByRole('button', { name: 'Next job in the column' }),
      ).toBeNull()
    })

    it('scroll the list up or down to a job out of its sight', () => {
      const scroller = document.createElement('div')
      scroller.style.overflowY = 'auto'
      document.body.append(scroller)
      const rects = vi
        .spyOn(HTMLElement.prototype, 'getBoundingClientRect')
        .mockImplementation(function (this: HTMLElement) {
          if (this === scroller) return { top: 0, bottom: 400 } as DOMRect
          const y =
            { a: 60, d: 180, b: 900 }[this.dataset.job as 'a' | 'b' | 'd'] -
            scroller.scrollTop
          return { top: y, bottom: y + 100, height: 100 } as DOMRect
        })
      Object.defineProperty(scroller, 'clientHeight', { value: 400 })
      store.state = loaded({ jobs: [job('a'), job('d'), job('b')] })
      render(
        <OverviewJobs
          readOnly={false}
          agents={AGENTS}
          onOpenPane={vi.fn()}
          {...wide}
        />,
        { container: scroller },
      )
      pick('job a')
      expect(scroller.scrollTop).toBe(0)
      // In sight already
      fireEvent.click(next())
      expect(scroller.scrollTop).toBe(0)
      fireEvent.click(next())
      expect(scroller.scrollTop).toBe(612)
      fireEvent.click(previous())
      fireEvent.click(previous())
      expect(scroller.scrollTop).toBe(20)
      rects.mockRestore()
      scroller.remove()
    })

    it('close on Escape, the focus back on the card', () => {
      const onWindow = vi.fn((e: KeyboardEvent) => e.defaultPrevented)
      window.addEventListener('keydown', onWindow)
      show(todos, false, undefined, wide)
      pick('job a')
      fireEvent.keyDown(document.body, { key: 'a' })
      fireEvent.keyDown(document.body, { key: 'Escape', isComposing: true })
      expect(aside('job a')).toBeVisible()
      fireEvent.keyDown(document.body, { key: 'Escape' })
      closed()
      // The overview, which listens on the window, leaves it alone
      expect(onWindow).toHaveLastReturnedWith(true)
      expect(
        within(screen.getByRole('article', { name: 'job a' })).getByRole(
          'button',
        ),
      ).toHaveFocus()
      fireEvent.keyDown(document.body, { key: 'Escape' })
      expect(onWindow).toHaveLastReturnedWith(false)
      window.removeEventListener('keydown', onWindow)
    })

    it('leave Escape to a dialog, and to the overview on its other tab', () => {
      const { rerender } = show(todos, false, undefined, wide)
      pick('job a')
      fireEvent.click(screen.getByRole('button', { name: 'Edit job a' }))
      fireEvent.keyDown(document.body, { key: 'Escape' })
      expect(aside('job a')).toBeVisible()
      fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
      rerender(
        <OverviewJobs
          readOnly={false}
          agents={AGENTS}
          onOpenPane={vi.fn()}
          {...wide}
          covered
        />,
      )
      fireEvent.keyDown(document.body, { key: 'Escape' })
      expect(aside('job a')).toBeVisible()
    })

    it('go through the graph too, past a job it does not draw', () => {
      localStorage.setItem(
        'termote-plan-view:',
        JSON.stringify({ layout: 'graph' }),
      )
      const scroller = document.createElement('div')
      scroller.style.overflowY = 'auto'
      document.body.append(scroller)
      store.state = loaded({
        jobs: [job('a'), job('c'), job('b', { after: ['a'], waitsOn: ['a'] })],
      })
      render(
        <OverviewJobs
          readOnly={false}
          agents={AGENTS}
          onOpenPane={vi.fn()}
          {...wide}
        />,
        { container: scroller },
      )
      const node = () => document.querySelector('[data-node="a"]')!
      fireEvent.click(node())
      fireEvent.click(next())
      expect(aside('job c')).toBeVisible()
      fireEvent.click(previous())
      fireEvent.keyDown(document.body, { key: 'Escape' })
      closed()
      expect(node()).toHaveFocus()
      fireEvent.click(node())
      fireEvent.click(next())
      fireEvent.keyDown(document.body, { key: 'Escape' })
      closed()
      scroller.remove()
    })

    it('close on a click on the empty space, not on a control or a selection', () => {
      show(todos, false, undefined, wide)
      pick('job a')
      fireEvent.click(screen.getByRole('searchbox'))
      expect(aside('job a')).toBeVisible()
      const selection = vi
        .spyOn(window, 'getSelection')
        .mockReturnValue({ isCollapsed: false } as Selection)
      fireEvent.click(column('To do · 2'))
      expect(aside('job a')).toBeVisible()
      selection.mockRestore()
      fireEvent.click(column('To do · 2'))
      closed()
    })

    it.each([
      // Under the details: only as far as it takes
      ['past the right', 700, 152],
      ['past the left', -50, -62],
      ['in sight', 100, 0],
    ])("bring a notification's job %s sideways into view", (_, left, by) => {
      const scroller = document.createElement('div')
      scroller.style.overflowY = 'auto'
      document.body.append(scroller)
      const rects = vi
        .spyOn(HTMLElement.prototype, 'getBoundingClientRect')
        .mockImplementation(function (this: HTMLElement) {
          if (this === scroller)
            return { top: 0, left: 0, right: 1200 } as DOMRect
          const x = left - scroller.scrollLeft
          return { top: 40, left: x, right: x + 300 } as DOMRect
        })
      const width = vi
        .spyOn(HTMLElement.prototype, 'offsetWidth', 'get')
        .mockReturnValue(340)
      store.state = loaded(todos)
      render(
        <OverviewJobs
          readOnly={false}
          agents={AGENTS}
          onOpenPane={vi.fn()}
          focus={{ job: 'b' }}
          {...wide}
        />,
        { container: scroller },
      )
      expect(aside('job b')).toBeVisible()
      expect(scroller.scrollLeft).toBe(by)
      rects.mockRestore()
      width.mockRestore()
      scroller.remove()
    })
  })

  it('shows the hidden characters of a title in its card, row and details', () => {
    show({
      jobs: [
        job('x', { title: 'a\u202eb', state: 'todo' }),
        job('y', { title: 'c\u200bd', state: 'done' }),
      ],
    })
    pick('a⟨U+202E⟩b')
    expect(screen.getByRole('dialog', { name: 'a⟨U+202E⟩b' })).toBeVisible()
    pick('a⟨U+202E⟩b')
    fireEvent.click(finished())
    expect(screen.getByRole('button', { name: 'c⟨U+200B⟩d' })).toBeVisible()
  })

  it('tells an empty plan and one with every job finished', () => {
    const { unmount } = show({ jobs: [] })
    expect(screen.getByText('No job yet')).toBeVisible()
    expect(
      screen.getByRole('button', { name: 'orchestrator agent' }),
    ).toBeVisible()
    expect(screen.queryByRole('button', { name: /Finished/ })).toBeNull()
    unmount()
    show({ jobs: [job('d', { state: 'done' })] })
    expect(screen.getByText('Every job is finished')).toBeVisible()
    expect(screen.getByText(/in the list below/)).toBeVisible()
  })

  it('shows nothing before the first read, nor on a server without a ledger', () => {
    const { container, unmount } = show({ loaded: false })
    expect(container).toBeEmptyDOMElement()
    unmount()
    const again = show({ unavailable: true, error: true })
    expect(again.container).toBeEmptyDOMElement()
  })

  it('asks to update a machine without the ledger, offering nothing to change', () => {
    show({ outdated: true, error: true, loaded: false, jobs: [] })
    const plan = screen.getByRole('region', { name: 'Plan' })
    expect(plan.textContent).toContain(
      'Termote on this machine is too old to show the plan',
    )
    expect(plan.textContent).toContain('termote update')
    expect(screen.queryByRole('button')).toBeNull()
    expect(screen.queryByText(/Could not read the plan/)).toBeNull()
  })

  it('asks to update a machine without the asks above the jobs', () => {
    show({ asksOutdated: true })
    const region = screen.getByRole('region', { name: 'Waiting on you' })
    expect(region.textContent).toContain('too old to keep the orchestrator')
    expect(screen.getByRole('button', { name: /New job/ })).toBeTruthy()
  })

  it('tells a failed read, over the last jobs read or none', () => {
    const { unmount } = show({ error: true })
    expect(screen.getByRole('status')).toHaveTextContent(
      'Could not read the plan',
    )
    expect(screen.getByRole('article', { name: 'job t' })).toBeVisible()
    unmount()
    show({ error: true, loaded: false, jobs: [] })
    expect(screen.getByRole('status')).toBeVisible()
    expect(screen.queryByText(/No job yet/)).toBeNull()
  })

  it('brings its title into view when asked, once it shows, and says so', () => {
    const scrollIntoView = vi.fn()
    Element.prototype.scrollIntoView = scrollIntoView
    // The page as the overview draws it: a clipped app around the
    // overview's own scroller
    const app = document.createElement('div')
    app.style.overflow = 'hidden'
    const scroller = document.createElement('div')
    scroller.style.overflowY = 'auto'
    app.append(scroller)
    document.body.append(app)
    const focusSpy = vi.spyOn(HTMLElement.prototype, 'focus')
    const top = vi
      .spyOn(HTMLElement.prototype, 'getBoundingClientRect')
      .mockImplementation(function (this: HTMLElement) {
        const y = this === scroller ? 100 : this.tagName === 'H3' ? 340 : 0
        return { top: y } as DOMRect
      })
    store.state = loaded({ loaded: false })
    const onFocused = vi.fn()
    const props = {
      readOnly: false,
      agents: AGENTS,
      onOpenPane: vi.fn(),
      focus: {},
      onFocused,
    }
    const { rerender } = render(<OverviewJobs {...props} />, {
      container: scroller,
    })
    expect(scroller.scrollTop).toBe(0)
    store.state = loaded()
    rerender(<OverviewJobs {...props} />)
    // Only the scroller moves, by the title's distance from its top; the
    // clipped ancestors stay put
    expect(scroller.scrollTop).toBe(240)
    expect(app.scrollTop).toBe(0)
    expect(scrollIntoView).not.toHaveBeenCalled()
    expect(focusSpy).toHaveBeenCalledWith({ preventScroll: true })
    expect(onFocused).toHaveBeenCalledTimes(1)
    expect(screen.getByRole('heading', { name: 'Plan' })).toHaveFocus()
    // Asked again, scrolled away
    scroller.scrollTop = 0
    act(() => {
      rerender(<OverviewJobs {...props} focus={{}} />)
    })
    expect(scroller.scrollTop).toBe(240)
    top.mockRestore()
    focusSpy.mockRestore()
    app.remove()
  })

  it('only focuses its title where nothing around it scrolls', () => {
    const onFocused = vi.fn()
    show({}, false, {}, { onFocused })
    expect(screen.getByRole('heading', { name: 'Plan' })).toHaveFocus()
    expect(onFocused).toHaveBeenCalledTimes(1)
  })

  describe('the job a notification asks for', () => {
    const card = (name: string) => screen.getByRole('article', { name })

    it('is marked, focused and open beside the list on a wide screen', () => {
      const slot = document.createElement('div')
      document.body.append(slot)
      const onFocused = vi.fn()
      const onCloseActivity = vi.fn()
      show(
        {},
        false,
        { job: 'v' },
        { onFocused, onCloseActivity, wide: true, detailSlot: slot },
      )
      const button = within(card('job v')).getByRole('button')
      expect(button).toHaveAttribute('aria-pressed', 'true')
      expect(button).toHaveFocus()
      expect(
        within(slot).getByRole('heading', { name: 'job v' }),
      ).toBeInTheDocument()
      expect(onFocused).toHaveBeenCalledTimes(1)
      expect(onCloseActivity).toHaveBeenCalled()
      slot.remove()
    })

    it.each([
      'v',
      // In the finished table, whose own box scrolls sideways
      'd',
    ])('scrolls the list to job %s, below the sticky heading', (id) => {
      const css = document.createElement('style')
      css.textContent = '.overflow-x-auto { overflow-y: auto }'
      document.head.append(css)
      const scroller = document.createElement('div')
      scroller.style.overflowY = 'auto'
      document.body.append(scroller)
      const top = vi
        .spyOn(HTMLElement.prototype, 'getBoundingClientRect')
        .mockImplementation(function (this: HTMLElement) {
          return {
            top: this.dataset.job === id ? 500 - scroller.scrollTop : 0,
          } as DOMRect
        })
      store.state = loaded()
      render(
        <OverviewJobs
          readOnly
          agents={AGENTS}
          onOpenPane={vi.fn()}
          focus={{ job: id }}
        />,
        { container: scroller },
      )
      expect(scroller.scrollTop).toBe(460)
      top.mockRestore()
      scroller.remove()
      css.remove()
    })

    it('stays on it as a read moves it, until the user takes the list', () => {
      const scroller = document.createElement('div')
      scroller.style.overflowY = 'auto'
      document.body.append(scroller)
      let y = 500
      const top = vi
        .spyOn(HTMLElement.prototype, 'getBoundingClientRect')
        .mockImplementation(function (this: HTMLElement) {
          return {
            top: this.dataset.job === 'v' ? y - scroller.scrollTop : 0,
          } as DOMRect
        })
      const props = { readOnly: false, agents: AGENTS, onOpenPane: vi.fn() }
      const read = (state: Job['state']) => {
        store.state = loaded({ jobs: [job('t'), job('v', { state })] })
        rerender(<OverviewJobs {...props} />)
      }
      store.state = loaded()
      const { rerender } = render(
        <OverviewJobs {...props} focus={{ job: 'v' }} />,
        { container: scroller },
      )
      expect(scroller.scrollTop).toBe(460)
      // Merged meanwhile: in the finished table now, which opens
      y = 900
      read('done')
      expect(finished()).toHaveAttribute('aria-expanded', 'true')
      expect(scroller.scrollTop).toBe(860)
      // Its details' sheet is not the list
      fireEvent.pointerDown(screen.getByRole('dialog', { name: 'job v' }))
      y = 700
      read('done')
      expect(scroller.scrollTop).toBe(660)
      fireEvent.wheel(screen.getByRole('article', { name: 'job t' }))
      y = 200
      read('done')
      expect(scroller.scrollTop).toBe(660)
      top.mockRestore()
      scroller.remove()
    })

    it('stays on it as what is above it draws itself late', () => {
      let resized = () => {}
      const disconnect = vi.fn()
      vi.stubGlobal(
        'ResizeObserver',
        class {
          constructor(cb: () => void) {
            resized = cb
          }
          observe() {}
          disconnect = disconnect
        },
      )
      const scroller = document.createElement('div')
      scroller.style.overflowY = 'auto'
      document.body.append(scroller)
      let y = 500
      const top = vi
        .spyOn(HTMLElement.prototype, 'getBoundingClientRect')
        .mockImplementation(function (this: HTMLElement) {
          return {
            top: this.dataset.job === 'v' ? y - scroller.scrollTop : 0,
          } as DOMRect
        })
      store.state = loaded()
      const { unmount } = render(
        <OverviewJobs
          readOnly
          agents={AGENTS}
          onOpenPane={vi.fn()}
          focus={{ job: 'v' }}
        />,
        { container: scroller },
      )
      y = 620
      resized()
      expect(scroller.scrollTop).toBe(580)
      unmount()
      expect(disconnect).toHaveBeenCalled()
      top.mockRestore()
      vi.unstubAllGlobals()
      scroller.remove()
    })

    it('lets the list go after a while', () => {
      vi.useFakeTimers()
      const { rerender } = show({}, true, { job: 'v' })
      act(() => vi.advanceTimersByTime(15_000))
      store.state = loaded({ jobs: [job('v', { state: 'done' })] })
      rerender(<OverviewJobs readOnly agents={AGENTS} onOpenPane={vi.fn()} />)
      expect(finished()).toHaveAttribute('aria-expanded', 'false')
      vi.useRealTimers()
    })

    it('opens in a sheet on a narrow screen', () => {
      show({}, false, { job: 'v' })
      expect(screen.getByRole('dialog', { name: 'job v' })).toBeVisible()
    })

    it('is only marked on a view-only device', () => {
      show({}, true, { job: 'v' })
      expect(card('job v').className).toContain('border-accent')
      expect(card('job t').className).not.toContain('border-accent')
      expect(screen.queryByRole('dialog')).toBeNull()
    })

    it('is found in the finished table', () => {
      show({}, true, { job: 'd' })
      expect(finished()).toHaveAttribute('aria-expanded', 'true')
      expect(screen.getByRole('row', { name: /job d/ }).className).toContain(
        'bg-accent/10',
      )
    })

    it('shows over the search, the orchestrator and the workspace that hide it', () => {
      localStorage.setItem(
        'termote-plan-view:',
        JSON.stringify({ filter: 'ws:w1' }),
      )
      const onClearOwner = vi.fn()
      const over: Partial<JobsState> = {
        jobFields: ['workspace'],
        jobs: [
          job('a', { workspace: 'w1' }),
          job('b', { workspace: 'w2' }),
          job('c', { workspace: 'w2' }),
        ],
      }
      const { rerender } = show(over, true)
      expect(screen.queryByRole('article', { name: 'job b' })).toBeNull()
      const props = { readOnly: true, agents: AGENTS, onOpenPane: vi.fn() }
      fireEvent.change(screen.getByRole('searchbox'), {
        target: { value: 'job a' },
      })
      rerender(<OverviewJobs {...props} focus={{ job: 'b' }} />)
      expect(card('job b').className).toContain('border-accent')
      expect(screen.getByRole('searchbox')).toHaveValue('')
      // The choice stays saved, and choosing again filters again
      expect(localStorage.getItem('termote-plan-view:')).toContain('ws:w1')
      fireEvent.change(screen.getByRole('combobox'), {
        target: { value: 'ws:w1' },
      })
      expect(screen.queryByRole('article', { name: 'job b' })).toBeNull()
      rerender(
        <OverviewJobs
          {...props}
          focus={{ job: 'b' }}
          ownerFilter="%1"
          onClearOwner={onClearOwner}
        />,
      )
      expect(onClearOwner).toHaveBeenCalledTimes(1)
    })

    it('waits for the read that lists it, the title focused meanwhile', () => {
      const { rerender } = show({ jobs: [job('t')] }, false, { job: 'v' })
      expect(screen.getByRole('heading', { name: 'Plan' })).toHaveFocus()
      expect(screen.queryByRole('dialog')).toBeNull()
      store.state = loaded()
      rerender(
        <OverviewJobs readOnly={false} agents={AGENTS} onOpenPane={vi.fn()} />,
      )
      expect(screen.getByRole('dialog', { name: 'job v' })).toBeVisible()
    })

    it('is marked in the graph, which leaves out one with no dependency', () => {
      localStorage.setItem(
        'termote-plan-view:',
        JSON.stringify({ layout: 'graph' }),
      )
      const jobs = [
        job('a'),
        job('b', { after: ['a'], waitsOn: ['a'] }),
        job('c'),
      ]
      const { unmount } = show({ jobs }, false, { job: 'b' }, { wide: true })
      const node = document.querySelector('[data-node="b"]')
      expect(node).toHaveAttribute('aria-pressed', 'true')
      expect(node).toHaveFocus()
      unmount()
      show({ jobs }, false, { job: 'c' })
      expect(screen.getByRole('dialog', { name: 'job c' })).toBeVisible()
    })

    it('stays unnamed when its workspace is hidden', () => {
      show(
        { jobs: [job('a', { workspace: 'w1' }), job('t')] },
        false,
        { job: 'a' },
        { hiddenGroupIds: new Set(['w1']) },
      )
      expect(screen.queryByText('job a')).toBeNull()
      expect(screen.getByRole('heading', { name: 'Plan' })).toHaveFocus()
    })
  })

  describe('priority, dependencies and workspaces', () => {
    const GROUPS = [
      { id: 'w1', name: 'acme-api' },
      { id: 'w2', name: 'web' },
    ]
    const FIELDS: JobsState['jobFields'] = ['priority', 'after', 'workspace']
    const PLANNED = [
      job('a', { workspace: 'w1' }),
      job('b', { priority: 'low', workspace: 'w2' }),
      job('c', { priority: 'high', waitsOn: ['a'], after: ['a'] }),
      job('d', { priority: 'high', workspace: 'gone1' }),
      job('e', { state: 'review', workspace: 'w2' }),
      job('f', { state: 'review', priority: 'high', workspace: 'w1' }),
      job('g', { state: 'done', workspace: 'w1' }),
    ]
    const planned = (over: Partial<JobsState> = {}, readOnly = false) =>
      show({ jobs: PLANNED, jobFields: FIELDS, ...over }, readOnly, undefined, {
        groups: GROUPS,
      })
    const filter = () =>
      screen.getByRole('combobox', { name: 'Workspace shown' })
    const groupSwitch = () =>
      screen.getByRole('switch', { name: 'Group by workspace' })

    it('sorts each column by priority, the ready jobs to do first', () => {
      planned()
      expect(titles('To do · 4')).toEqual(['job d', 'job a', 'job b', 'job c'])
      expect(titles('To review · 2')).toEqual(['job f', 'job e'])
    })

    it("labels each card with its workspace's name, else its id", () => {
      planned()
      const card = (t: string) => screen.getByRole('article', { name: t })
      expect(
        within(card('job a')).getByText('In workspace acme-api'),
      ).toBeInTheDocument()
      expect(
        within(card('job d')).getByText('In workspace gone1'),
      ).toBeInTheDocument()
      expect(within(card('job c')).queryByText(/In workspace/)).toBeNull()
      expect(within(card('job c')).getByText('Waits on 1 job')).toBeVisible()
      expect(within(card('job d')).getByText('High priority')).toBeVisible()
    })

    it("leaves a hidden workspace's jobs and name out", () => {
      localStorage.clear()
      show({ jobs: PLANNED, jobFields: FIELDS }, false, undefined, {
        groups: GROUPS,
        hiddenGroupIds: new Set(['w2']),
      })
      expect(titles('To do · 3')).toEqual(['job d', 'job a', 'job c'])
      expect(titles('To review · 1')).toEqual(['job f'])
      expect(
        within(filter())
          .getAllByRole('option')
          .map((o) => o.textContent),
      ).toEqual(['All workspaces', 'acme-api', 'gone1', 'No workspace'])
      expect(screen.queryByText(/web/)).toBeNull()
      // A new job cannot be put in it
      fireEvent.click(screen.getByRole('button', { name: 'New job' }))
      const dialog = screen.getByRole('dialog', { name: 'New job' })
      expect(
        within(within(dialog).getByLabelText('Workspace'))
          .getAllByRole('option')
          .map((o) => o.textContent),
      ).toEqual(['No workspace', 'acme-api'])
    })

    it('shows no job when every one is in a hidden workspace', () => {
      show(
        { jobs: [job('b', { workspace: 'w2' })], jobFields: FIELDS },
        false,
        undefined,
        { groups: GROUPS, hiddenGroupIds: new Set(['w2']) },
      )
      expect(screen.queryByText('job b')).toBeNull()
      expect(
        screen.queryByRole('combobox', { name: 'Workspace shown' }),
      ).toBeNull()
    })

    it('filters by workspace, remembering the choice in this browser', () => {
      const { unmount } = planned()
      expect(filter()).toHaveValue('all')
      expect(
        within(filter())
          .getAllByRole('option')
          .map((o) => o.textContent),
      ).toEqual(['All workspaces', 'acme-api', 'web', 'gone1', 'No workspace'])
      fireEvent.change(filter(), { target: { value: 'ws:w2' } })
      expect(titles('To do · 1')).toEqual(['job b'])
      expect(titles('To review · 1')).toEqual(['job e'])
      expect(screen.getByText('2 open jobs')).toBeVisible()
      unmount()
      planned()
      expect(filter()).toHaveValue('ws:w2')
      fireEvent.change(filter(), { target: { value: 'none' } })
      expect(titles('To do · 1')).toEqual(['job c'])
      // The finished ones are filtered too
      fireEvent.change(filter(), { target: { value: 'ws:w1' } })
      expect(finished()).toHaveTextContent('Finished · 1')
    })

    it('falls back to every workspace when the one chosen has no job any more', () => {
      localStorage.setItem(
        'termote-plan-view:',
        JSON.stringify({ filter: 'ws:w9', grouped: false }),
      )
      planned()
      expect(filter()).toHaveValue('all')
      expect(titles('To do · 4')).toHaveLength(4)
      // Kept for when a job is listed there again
      expect(JSON.parse(localStorage.getItem('termote-plan-view:')!)).toEqual({
        filter: 'ws:w9',
        grouped: false,
      })
    })

    it('splits each column by workspace under a heading', () => {
      planned()
      fireEvent.click(groupSwitch())
      expect(groupSwitch()).toHaveAttribute('aria-checked', 'true')
      const todo = column('To do · 4')
      expect(
        within(todo)
          .getAllByRole('heading', { level: 5 })
          .map((h) => h.textContent),
      ).toEqual(['acme-api', 'web', 'gone1', 'No workspace'])
      const sub = (name: string) =>
        within(within(todo).getByRole('heading', { name }).parentElement!)
          .getAllByRole('article')
          .map((a) => a.getAttribute('aria-label'))
      expect(sub('acme-api')).toEqual(['job a'])
      expect(sub('No workspace')).toEqual(['job c'])
      expect(JSON.parse(localStorage.getItem('termote-plan-view:')!)).toEqual({
        filter: 'all',
        grouped: true,
        layout: 'columns',
      })
    })

    it('gives a view-only device the labels and the filter', () => {
      planned({}, true)
      expect(filter()).toBeVisible()
      expect(screen.getAllByText('In workspace acme-api').length).toBe(2)
    })

    it('hides the filter, and groups nothing, on a server without workspaces', () => {
      localStorage.setItem(
        'termote-plan-view:',
        JSON.stringify({ filter: 'ws:w2', grouped: true }),
      )
      planned({ jobFields: ['priority'] })
      expect(
        screen.queryByRole('combobox', { name: 'Workspace shown' }),
      ).toBeNull()
      expect(titles('To do · 4')).toHaveLength(4)
      expect(screen.queryByRole('heading', { level: 5 })).toBeNull()
    })

    const search = () => screen.getByRole('searchbox', { name: 'Find a job' })
    const type = (q: string) =>
      fireEvent.change(search(), { target: { value: q } })

    // Titles no other field holds a part of
    const SEARCHED = PLANNED.map((j) => ({
      ...j,
      title: `job ${j.id.repeat(3)}`,
    }))

    it('finds jobs by what they hold within the workspace shown', () => {
      planned({ jobs: SEARCHED })
      type('JOB bbb')
      expect(titles('To do · 1')).toEqual(['job bbb'])
      expect(screen.getByText('1 open job')).toBeVisible()
      // By the workspace's name
      type('web bbb')
      expect(titles('To do · 1')).toEqual(['job bbb'])
      // With the workspace filter on top of it
      type(' eee ')
      expect(titles('To review · 1')).toEqual(['job eee'])
      fireEvent.change(filter(), { target: { value: 'ws:w1' } })
      expect(
        screen.getByText('No open job matches “eee”', { exact: false }),
      ).toBeVisible()
      expect(
        screen.getByText(
          'The search looks at the title, id, prompt, note, workspace, branch, pane, agent, issue and pull requests of the jobs shown',
        ),
      ).toBeVisible()
      // Never saved: only the workspace is
      expect(JSON.parse(localStorage.getItem('termote-plan-view:')!)).toEqual({
        filter: 'ws:w1',
        grouped: false,
        layout: 'columns',
      })
      fireEvent.click(screen.getByRole('button', { name: 'Clear the search' }))
      expect(titles('To do · 1')).toEqual(['job aaa'])
      expect(screen.queryByRole('status')).toBeNull()
    })

    it('shows the finished jobs a search matches, and says no open one does', () => {
      planned({ jobs: SEARCHED })
      expect(screen.queryByRole('table')).toBeNull()
      type('ggg')
      expect(screen.getByRole('status')).toHaveTextContent(
        'No open job matches “ggg”',
      )
      expect(
        screen.getByText('One finished job matches, in the list below'),
      ).toBeVisible()
      // Unfolded while searching, the fold held as it was
      expect(finished()).toHaveAttribute('aria-expanded', 'true')
      expect(finished()).toBeDisabled()
      const table = screen.getByRole('table', { name: 'Finished jobs' })
      expect(
        within(table)
          .getAllByRole('rowheader')
          .map((h) => h.textContent),
      ).toEqual(['job ggg'])
      expect(screen.queryByText('Every job is finished')).toBeNull()
      fireEvent.keyDown(search(), { key: 'Escape' })
      expect(search()).toHaveValue('')
      expect(screen.queryByRole('table')).toBeNull()
      expect(finished()).toBeEnabled()
    })

    it('counts the finished matches when several are', () => {
      planned({
        jobs: [...SEARCHED, job('h', { state: 'failed', title: 'job gggh' })],
      })
      type('ggg')
      expect(
        screen.getByText('2 finished jobs match, in the list below'),
      ).toBeVisible()
    })

    it('searches on a view-only device, and on a server without workspaces', () => {
      const { unmount } = planned({ jobs: SEARCHED }, true)
      type('ccc')
      expect(titles('To do · 1')).toEqual(['job ccc'])
      // What such a device is not sent is not named as searched
      type('nothing')
      expect(
        screen.getByText(
          'The search looks at the title, id, workspace, branch, pane and pull requests of the jobs shown',
        ),
      ).toBeVisible()
      unmount()
      planned({ jobs: SEARCHED, jobFields: ['priority'] })
      type('aaa')
      expect(titles('To do · 1')).toEqual(['job aaa'])
    })

    it('offers no search without a job', () => {
      planned({ jobs: [] })
      expect(screen.queryByRole('searchbox')).toBeNull()
    })

    it('opens a job it waits on from the details, and offers the editor its fields', () => {
      planned()
      pick('job c')
      const details = screen.getByRole('dialog', { name: 'job c' })
      fireEvent.click(within(details).getByRole('button', { name: 'job a' }))
      const a = screen.getByRole('dialog', { name: 'job a' })
      expect(within(a).getByText('Needed by')).toBeVisible()
      fireEvent.click(within(a).getByRole('button', { name: 'Edit job a' }))
      const editor = screen.getByRole('dialog', { name: 'Edit job a' })
      expect(
        within(editor).getByRole('radiogroup', { name: 'Priority' }),
      ).toBeVisible()
      expect(
        within(editor).getByRole('combobox', { name: 'Workspace' }),
      ).toHaveValue('w1')
    })
  })

  describe('graph layout', () => {
    const GROUPS = [
      { id: 'w1', name: 'acme-api' },
      { id: 'w2', name: 'web' },
    ]
    const CHAINED = [
      job('a', { state: 'active', workspace: 'w1' }),
      job('b', { after: ['a'], waitsOn: ['a'], workspace: 'w1' }),
      job('c', { after: ['b'], waitsOn: ['b'], workspace: 'w2' }),
      job('s', { title: 'Secret', after: ['a'], workspace: 'h' }),
      job('lone', { workspace: 'w1' }),
      job('d', { state: 'done' }),
    ]
    const chained = (readOnly = false, over: Partial<JobsState> = {}) =>
      show(
        { jobs: CHAINED, jobFields: ['after', 'workspace'], ...over },
        readOnly,
        undefined,
        { groups: GROUPS, hiddenGroupIds: new Set(['h']) },
      )
    const layoutButton = (name: string) =>
      within(screen.getByRole('group', { name: 'Plan layout' })).getByRole(
        'button',
        { name },
      )
    const stored = () =>
      JSON.parse(localStorage.getItem('termote-plan-view:') ?? 'null')

    it('switches the open jobs to the graph and back, remembered', () => {
      chained()
      expect(layoutButton('Columns')).toHaveAttribute('aria-pressed', 'true')
      expect(screen.queryByTestId('job-graph')).toBeNull()
      fireEvent.click(layoutButton('Graph'))
      expect(layoutButton('Graph')).toHaveAttribute('aria-pressed', 'true')
      expect(stored()).toEqual({
        filter: 'all',
        grouped: false,
        layout: 'graph',
      })
      // The columns give way; the finished table stays
      expect(screen.queryByRole('heading', { name: /^To do/ })).toBeNull()
      expect(finished()).toBeVisible()
      const graph = screen.getByRole('region', {
        name: 'Jobs that wait on other jobs',
      })
      expect(
        within(graph)
          .getAllByRole('button')
          .map((b) => b.getAttribute('aria-label') ?? b.textContent),
      ).toEqual(['job a', 'job b', 'job c', 'Columns'])
      // The hidden workspace's job is drawn, never named
      expect(within(graph).getByText('Hidden')).toBeVisible()
      expect(screen.queryByText(/Secret/)).toBeNull()
      expect(within(graph).getByText(/1 other job/)).toBeVisible()
      // A node opens the job's details as its card would
      fireEvent.click(within(graph).getByRole('button', { name: 'job b' }))
      expect(screen.getByRole('dialog', { name: 'job b' })).toBeVisible()
      expect(
        within(graph).getByRole('button', { name: 'job b' }),
      ).toHaveAttribute('aria-pressed', 'true')
      fireEvent.click(within(graph).getByRole('button', { name: 'Columns' }))
      expect(layoutButton('Columns')).toHaveAttribute('aria-pressed', 'true')
      expect(stored().layout).toBe('columns')
      expect(screen.getByRole('heading', { name: 'To do · 3' })).toBeVisible()
    })

    it('opens on the graph saved, filtered by workspace', () => {
      localStorage.setItem(
        'termote-plan-view:',
        JSON.stringify({ filter: 'ws:w2', grouped: true, layout: 'graph' }),
      )
      chained()
      const graph = screen.getByTestId('job-graph')
      // c is shown, b is outside the filter, dimmed
      expect(within(graph).getByRole('button', { name: 'job b' })).toHaveClass(
        'opacity-60',
      )
      expect(within(graph).queryByRole('button', { name: 'job a' })).toBeNull()
      // Choosing another workspace keeps the graph
      fireEvent.change(
        screen.getByRole('combobox', { name: 'Workspace shown' }),
        { target: { value: 'all' } },
      )
      expect(stored()).toEqual({
        filter: 'all',
        grouped: true,
        layout: 'graph',
      })
      expect(screen.getByTestId('job-graph')).toBeVisible()
      // The search narrows the graph as it does the columns, workspace
      // names too: job c alone is in web
      fireEvent.change(screen.getByRole('searchbox', { name: 'Find a job' }), {
        target: { value: 'web' },
      })
      const found = screen.getByTestId('job-graph')
      expect(within(found).getByRole('button', { name: 'job b' })).toHaveClass(
        'opacity-60',
      )
      expect(
        within(found).getByRole('button', { name: 'job c' }),
      ).not.toHaveClass('opacity-60')
      expect(within(found).queryByRole('button', { name: 'job a' })).toBeNull()
    })

    it('offers the layouts on a server without workspaces, and to a view-only device', () => {
      chained(true, { jobFields: [] })
      expect(
        screen.queryByRole('combobox', { name: 'Workspace shown' }),
      ).toBeNull()
      fireEvent.click(layoutButton('Graph'))
      const graph = screen.getByTestId('job-graph')
      expect(
        within(graph).getByRole('article', { name: 'job a' }),
      ).toBeVisible()
      expect(within(graph).queryByRole('button', { name: /^job/ })).toBeNull()
    })

    it('offers no layout without a job, and draws no graph without an open one', () => {
      show({ jobs: [] })
      expect(screen.queryByRole('group', { name: 'Plan layout' })).toBeNull()
      localStorage.setItem(
        'termote-plan-view:',
        JSON.stringify({ filter: 'all', grouped: false, layout: 'graph' }),
      )
      show({ jobs: [job('d', { state: 'done' })] })
      expect(screen.queryByTestId('job-graph')).toBeNull()
      expect(screen.getByText('Every job is finished')).toBeVisible()
    })
  })
})

describe('OverviewJobs orchestrator filter', () => {
  const GROUPS = [
    { id: 'w1', name: 'acme-api' },
    { id: 'w2', name: 'web' },
  ]
  const FIELDS: JobsState['jobFields'] = ['priority', 'after', 'workspace']
  const owner = (paneId: string, role: 'started' | 'created' = 'started') => ({
    role,
    status: 'running' as const,
    paneId,
    ref: `web/${paneId}`,
  })
  const OWNED = [
    job('a', { workspace: 'w1', owners: [owner('%1')] }),
    job('b', {
      workspace: 'w2',
      owners: [owner('%2'), owner('%1', 'created')],
    }),
    job('c', { workspace: 'w1', owners: [owner('%2')] }),
  ]
  const question = (id: string, paneId: string) => ({
    id,
    state: 'open' as const,
    text: `question ${id}`,
    created: new Date().toISOString(),
    updated: id,
    live: { status: 'running' as const, paneId, ref: `web/${paneId}` },
  })
  const SAVED = { filter: 'ws:w1', grouped: false }
  const waitingIds = () =>
    within(screen.getByRole('region', { name: 'Waiting on you' }))
      .getAllByRole('article')
      .map((a) => a.ariaLabel)

  beforeEach(() => {
    localStorage.clear()
    localStorage.setItem('termote-plan-view:', JSON.stringify(SAVED))
  })

  it("filters to a card's orchestrator from its chip", () => {
    const onFilterOwner = vi.fn()
    show({ jobs: OWNED, jobFields: FIELDS }, false, undefined, {
      groups: GROUPS,
      onFilterOwner,
    })
    const card = screen.getByRole('article', { name: 'job c' })
    fireEvent.click(
      within(card).getByRole('button', {
        name: 'Assigned by web/%2. Show its jobs in the Plan',
      }),
    )
    expect(onFilterOwner).toHaveBeenCalledWith('%2')
    expect(within(card).getByRole('button', { name: 'job c' })).toHaveAttribute(
      'aria-pressed',
      'false',
    )
  })

  it("shows one orchestrator's jobs and questions over the saved workspace, until cleared", () => {
    const onClearOwner = vi.fn()
    const state = {
      jobs: OWNED,
      jobFields: FIELDS,
      asks: [question('Q1', '%1'), question('Q2', '%2')],
    }
    const view = show(state, false, undefined, {
      groups: GROUPS,
      ownerFilter: '%1',
      onClearOwner,
    })
    expect(screen.getByTestId('plan-owner-chip')).toHaveTextContent(
      'Orchestrator: web/%1',
    )
    // Both of its jobs, whatever workspace was chosen; no workspace filter
    expect(titles('To do · 2')).toEqual(['job a', 'job b'])
    expect(waitingIds()).toEqual(['Q1'])
    expect(
      screen.queryByRole('combobox', { name: 'Workspace shown' }),
    ).toBeNull()
    fireEvent.click(
      screen.getByRole('button', { name: 'Show every orchestrator' }),
    )
    expect(onClearOwner).toHaveBeenCalledTimes(1)
    view.rerender(
      <OverviewJobs
        readOnly={false}
        agents={AGENTS}
        onOpenPane={vi.fn()}
        groups={GROUPS}
      />,
    )
    // The saved workspace again, which the filter never changed
    expect(screen.queryByTestId('plan-owner-chip')).toBeNull()
    expect(titles('To do · 2')).toEqual(['job a', 'job c'])
    expect(waitingIds()).toEqual(['Q1', 'Q2'])
    expect(JSON.parse(localStorage.getItem('termote-plan-view:')!)).toEqual(
      SAVED,
    )
  })

  it('names a pane that only asks by its question, beside jobs no pane owns', () => {
    show(
      {
        jobs: [...OWNED, job('d', { workspace: 'w1' })],
        jobFields: FIELDS,
        asks: [question('Q3', '%5')],
      },
      false,
      undefined,
      { groups: GROUPS, ownerFilter: '%5', onClearOwner: vi.fn() },
    )
    expect(screen.getByTestId('plan-owner-chip')).toHaveTextContent(
      'Orchestrator: web/%5',
    )
    expect(waitingIds()).toEqual(['Q3'])
  })

  it('keeps the chip over an empty list once the pane orchestrates nothing', () => {
    show({ jobs: OWNED, jobFields: FIELDS }, false, undefined, {
      groups: GROUPS,
      ownerFilter: '%9',
      onClearOwner: vi.fn(),
    })
    expect(screen.getByTestId('plan-owner-chip')).toHaveTextContent(
      'Orchestrator: %9',
    )
    expect(screen.queryAllByRole('article')).toEqual([])
  })

  it("opens a schedule's job outside the orchestrator's", () => {
    show({ jobs: [...OWNED, job('t')], jobFields: FIELDS }, false, undefined, {
      groups: GROUPS,
      ownerFilter: '%1',
      onClearOwner: vi.fn(),
    })
    HTMLDialogElement.prototype.showModal = vi.fn(function (
      this: HTMLDialogElement,
    ) {
      this.setAttribute('open', '')
    })
    expect(screen.queryByRole('article', { name: /job t/ })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'schedules-stub' }))
    expect(screen.getByRole('dialog', { name: 'job t' })).toBeInTheDocument()
  })
})

describe('the approval of a chain', () => {
  const run = { kind: 'claude' }
  const jobs = [job('a', { run }), job('b', { run, after: ['a'] })]
  const approve = () =>
    screen.queryByRole('button', { name: /^Approve the chain/ })

  it("opens from a job's details and from the graph, on a server that takes it", () => {
    const { unmount } = show({ jobs, jobFields: ['after', 'afterCheck'] })
    pick('job a')
    fireEvent.click(approve() as HTMLElement)
    const sheet = screen.getByRole('dialog', { name: 'Approve the chain' })
    expect(within(sheet).getAllByTestId('job-chain-item')).toHaveLength(2)
    fireEvent.click(within(sheet).getByRole('button', { name: 'Close' }))
    expect(
      screen.queryByRole('dialog', { name: 'Approve the chain' }),
    ).toBeNull()
    unmount()
    const again = show({ jobs, jobFields: ['after', 'afterCheck'] })
    fireEvent.click(screen.getByRole('button', { name: 'Graph' }))
    fireEvent.click(
      within(screen.getByTestId('job-graph')).getByRole('button', {
        name: /^Approve the chain/,
      }),
    )
    expect(
      screen.getByRole('dialog', { name: 'Approve the chain' }),
    ).toBeInTheDocument()
    again.unmount()
    localStorage.clear()
    show({ jobs, jobFields: ['after'] })
    pick('job a')
    expect(approve()).toBeNull()
  })
})
