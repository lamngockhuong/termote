import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { SchedulesState } from '../hooks/use-schedules'

const store = vi.hoisted(() => ({
  state: {} as SchedulesState,
  enable: vi.fn(),
  remove: vi.fn(),
  settle: vi.fn(),
  dismiss: vi.fn(),
  sheet: [] as unknown[],
}))
vi.mock('../hooks/use-schedules', () => ({
  useSchedules: () => store.state,
  enableSchedule: (...a: unknown[]) => store.enable(...a),
  removeSchedule: (...a: unknown[]) => store.remove(...a),
  settleMissed: (...a: unknown[]) => store.settle(...a),
  dismissProposal: (...a: unknown[]) => store.dismiss(...a),
}))
vi.mock('./schedule-edit-sheet', async (orig) => ({
  ...(await orig<typeof import('./schedule-edit-sheet')>()),
  ScheduleEditSheet: (p: { onClose: () => void }) => {
    store.sheet.push(p)
    return (
      <button type="button" onClick={p.onClose}>
        sheet-stub
      </button>
    )
  },
}))

import {
  RequestError,
  type Schedule,
  type ScheduleProposal,
} from '../hooks/use-mux-api'
import { tFor } from '../i18n/i18n-context'
import { scheduleTime } from '../utils/schedules'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { OverviewSchedules } from './overview-schedules'

const t = tFor('en')

const GROUPS = [
  { id: 'w1', name: 'acme-api' },
  { id: 'w2', name: 'web' },
]

const schedule = (over: Partial<Schedule> = {}): Schedule => ({
  id: 's1',
  title: 'Nightly',
  cron: '0 2 * * *',
  timezone: 'UTC',
  repoLabel: 'acme-api',
  workspace: 'w1',
  prompt: 'Run the checks',
  run: { kind: 'claude', setup: 'full' },
  keep: 5,
  enabled: true,
  approved: true,
  next: '2026-12-20T02:00:00Z',
  jobs: [],
  updated: 'u1',
  ...over,
})

const proposal = (over: Partial<ScheduleProposal> = {}): ScheduleProposal => ({
  id: 'p1',
  title: 'Weekly',
  cron: '0 9 * * 1',
  timezone: 'UTC',
  workspace: 'w2',
  repoLabel: 'web',
  prompt: 'Sum up',
  run: { kind: 'codex' },
  created: 'c',
  expires: '2026-12-21T00:00:00Z',
  ...over,
})

function loaded(over: Partial<SchedulesState> = {}): SchedulesState {
  return {
    schedules: [schedule()],
    proposals: [],
    readOnly: false,
    canGrant: true,
    loaded: true,
    error: false,
    unavailable: false,
    outdated: false,
    ...over,
  }
}

function show(
  over: Partial<SchedulesState> = {},
  props: Partial<Parameters<typeof OverviewSchedules>[0]> = {},
) {
  store.state = loaded(over)
  const onOpenJob = vi.fn()
  const view = render(
    <OverviewSchedules
      groups={GROUPS}
      named={GROUPS}
      hiddenGroupIds={new Set()}
      onOpenJob={onOpenJob}
      {...props}
    />,
  )
  return { onOpenJob, ...view }
}

const item = (title: string) =>
  screen.getByText(title, { selector: 'span' }).closest('li')!

beforeEach(() => {
  store.sheet = []
  for (const fn of [store.enable, store.remove, store.settle, store.dismiss])
    fn.mockReset()
  HTMLDialogElement.prototype.showModal = vi.fn(function (
    this: HTMLDialogElement,
  ) {
    this.setAttribute('open', '')
  })
  HTMLDialogElement.prototype.close = vi.fn()
})

describe('OverviewSchedules', () => {
  it.each([{ unavailable: true }, { loaded: false }])(
    'shows nothing while not read or unavailable (%o)',
    (over) => {
      const { container } = show(over)
      expect(container).toBeEmptyDOMElement()
    },
  )

  it('asks to update a machine that refuses them', () => {
    show({ outdated: true, error: true, loaded: false })
    expect(
      screen.getByRole('region', { name: t('jobs.schedules.withTriggers') }),
    ).toHaveTextContent(/is too old for this/)
    expect(screen.queryByText(t('jobs.schedules.readFailed'))).toBeNull()
  })

  it('says a proposal came from another Termote, its text made safe', () => {
    show({
      proposals: [
        proposal({
          from: 'origin:0123456789abcdef',
          title: 'We\u202eek\u200bly',
        }),
        proposal({ id: 'p2', title: 'Ours' }),
      ],
    })
    const from = t('jobs.schedules.proposal.from')
    expect(item(visibleUnsafe('We\u202eek\u200bly'))).toHaveTextContent(from)
    expect(item('Ours')).not.toHaveTextContent(from)
  })

  it('lists a schedule: when, its agent, its next and last runs', () => {
    show({
      schedules: [
        schedule({
          lastFire: '2026-12-19T02:00:00Z',
          run: { kind: 'codex', mode: 'read-only' },
        }),
      ],
    })
    expect(
      screen.getByRole('region', { name: t('jobs.schedules.title') }),
    ).toBeInTheDocument()
    const row = item('Nightly')
    expect(row).toHaveTextContent('acme-api · 0 2 * * * · UTC')
    expect(row).toHaveTextContent('Codex, mode Read only')
    expect(row).toHaveTextContent(
      `Next run: ${scheduleTime('2026-12-20T02:00:00Z', 'UTC', 'en')} · Last run: ${scheduleTime('2026-12-19T02:00:00Z', 'UTC', 'en')}`,
    )
    expect(
      within(row).getByRole('switch', { name: 'Run Nightly on schedule' }),
    ).toBeChecked()
  })

  it('says no workspace is open in the checkout its jobs run in', () => {
    show({
      schedules: [
        schedule({ checkout: '/src/acme-api', checkoutClosed: true }),
      ],
    })
    expect(item('Nightly')).toHaveTextContent(
      t('jobs.schedules.checkoutClosed', { path: '/src/acme-api' }),
    )
    // No folder to name: no note
    cleanup()
    show({ schedules: [schedule({ checkoutClosed: true })] })
    expect(item('Nightly')).not.toHaveTextContent('no workspace is open there')
  })

  it('says a schedule is off, and what holds it back', () => {
    show({
      schedules: [
        schedule({
          enabled: false,
          workspace: undefined,
          busy: true,
          approved: false,
          unsupported: true,
          loosens: true,
          run: { kind: 'claude', mode: 'bypass' },
        }),
      ],
    })
    const row = item('Nightly')
    expect(row).toHaveTextContent(t('jobs.schedules.off'))
    expect(row).toHaveTextContent(
      t('jobs.schedules.repoClosed', { repo: 'acme-api' }),
    )
    expect(row).toHaveTextContent(t('jobs.schedules.busy'))
    expect(row).toHaveTextContent(t('jobs.schedules.unapproved'))
    expect(row).toHaveTextContent(t('jobs.schedules.unsupported'))
    expect(row).toHaveTextContent(t('jobs.schedules.loosens'))
    expect(row).toHaveTextContent('Claude Code, mode Bypass permissions')
    // Its repository not open: still turned on and off, the server keeps it
    expect(within(row).getByRole('switch')).toBeEnabled()
  })

  it('shows a mode it does not know as it is, hidden characters marked', () => {
    show({
      schedules: [schedule({ run: { kind: 'claude', mode: 'yo\u202elo' } })],
    })
    expect(item('Nightly')).toHaveTextContent('Claude Code, mode yo⟨U+202E⟩lo')
  })

  it('turns a schedule on and off, and says why it could not', async () => {
    store.enable.mockResolvedValueOnce(schedule({ enabled: false }))
    show()
    fireEvent.click(screen.getByRole('switch'))
    expect(store.enable).toHaveBeenCalledWith(store.state.schedules[0], false)
    await act(async () => {})
    store.enable.mockRejectedValueOnce(
      new RequestError(409, 'schedule_no_repo', 'x'),
    )
    fireEvent.click(screen.getByRole('switch'))
    await act(async () => {})
    expect(within(item('Nightly')).getByRole('alert')).toHaveTextContent(
      t('errors.schedule_no_repo'),
    )
  })

  it.each([true, false])(
    'opens the editor instead of saving when an unapproved schedule is switched (on: %s)',
    (enabled) => {
      show({ schedules: [schedule({ approved: false, enabled })] })
      const toggle = screen.getByRole('switch')
      fireEvent.click(toggle)
      expect(store.sheet.at(-1)).toMatchObject({
        source: { schedule: store.state.schedules[0], enable: !enabled },
      })
      // Closed without a save: nothing was sent, the switch is as it was
      fireEvent.click(screen.getByRole('button', { name: 'sheet-stub' }))
      expect(screen.queryByRole('button', { name: 'sheet-stub' })).toBeNull()
      expect(store.enable).not.toHaveBeenCalled()
      expect(toggle).toHaveAttribute('aria-checked', String(enabled))
      // The pencil asks for neither
      fireEvent.click(screen.getByRole('button', { name: 'Edit Nightly' }))
      expect(store.sheet.at(-1)).toHaveProperty('source', {
        schedule: store.state.schedules[0],
      })
    },
  )

  it('opens the latest job and the finished ones past its keep', () => {
    const { onOpenJob } = show({
      schedules: [
        schedule({
          jobs: [
            { id: 'j3', title: 'Nightly 3', state: 'active' },
            { id: 'j2', title: 'Nightly 2', state: 'done' },
            { id: 'j1', title: 'Nightly 1', state: 'shelved' as never },
          ],
          stale: ['j2', 'j0'],
          keep: 1,
        }),
      ],
    })
    const row = item('Nightly')
    expect(row).toHaveTextContent(
      `${t('jobs.schedules.latest')}Nightly 3· ${t('jobs.state.active')}`,
    )
    fireEvent.click(within(row).getByRole('button', { name: 'Nightly 3' }))
    expect(onOpenJob).toHaveBeenLastCalledWith('j3')
    expect(row).toHaveTextContent(
      t('jobs.schedules.stale', { count: 2, keep: 1 }),
    )
    fireEvent.click(within(row).getByRole('button', { name: 'Nightly 2' }))
    expect(onOpenJob).toHaveBeenLastCalledWith('j2')
    // A job no longer listed goes by its id
    fireEvent.click(within(row).getByRole('button', { name: 'j0' }))
    expect(onOpenJob).toHaveBeenLastCalledWith('j0')
  })

  it('names the jobs without links where they cannot be opened, and an unknown state as To do', () => {
    show(
      {
        schedules: [
          schedule({
            jobs: [{ id: 'j1', title: 'Nightly 1', state: 'shelved' as never }],
            stale: ['j1'],
          }),
        ],
      },
      { onOpenJob: undefined },
    )
    const row = item('Nightly')
    expect(within(row).queryByRole('button', { name: 'Nightly 1' })).toBeNull()
    expect(row).toHaveTextContent(`· ${t('jobs.state.todo')}`)
    expect(within(row).getAllByText('Nightly 1')).toHaveLength(2)
  })

  it('lets a browser not signed in see the schedules, never change them', () => {
    show({
      canGrant: false,
      schedules: [schedule({ missed: { at: 'a', count: 1, reason: 'late' } })],
    })
    expect(screen.getByText(t('jobs.schedules.userOnly'))).toBeInTheDocument()
    // A missed run is told near the top of the Plan, not in its row
    expect(screen.queryByRole('button', { name: 'Skip' })).toBeNull()
    expect(screen.getByRole('switch')).toBeDisabled()
  })

  it('tells a first read that failed, with nothing to change until one succeeds', () => {
    const { container, unmount } = show({ loaded: false, error: false })
    expect(container).toBeEmptyDOMElement()
    unmount()
    show({ loaded: false, error: true, schedules: [] })
    expect(
      screen.getByRole('heading', { name: t('jobs.schedules.title') }),
    ).toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent(
      t('jobs.schedules.readFailed'),
    )
    expect(screen.queryByRole('button')).toBeNull()
    expect(screen.queryByText(t('jobs.schedules.userOnly'))).toBeNull()
  })

  it('changes nothing of schedules a newer Termote saved', () => {
    show({
      readOnly: true,
      error: true,
      schedules: [schedule({ missed: { at: 'a', count: 1, reason: 'late' } })],
      proposals: [proposal()],
    })
    expect(screen.getByText(t('jobs.schedules.readOnly'))).toBeInTheDocument()
    expect(screen.getByText(t('jobs.schedules.readFailed'))).toBeInTheDocument()
    expect(screen.queryByText(t('jobs.schedules.userOnly'))).toBeNull()
    for (const name of ['Skip', 'Review', 'New schedule', 'Edit Nightly'])
      expect(screen.queryByRole('button', { name })).toBeNull()
  })

  it('deletes a schedule once confirmed', async () => {
    store.remove.mockResolvedValue(undefined)
    show()
    fireEvent.click(screen.getByRole('button', { name: 'Delete Nightly' }))
    const dialog = screen.getByRole('dialog', {
      name: 'Delete the schedule Nightly?',
    })
    fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }))
    expect(store.remove).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: 'Delete Nightly' }))
    fireEvent.click(
      within(
        screen.getByRole('dialog', { name: 'Delete the schedule Nightly?' }),
      ).getByRole('button', { name: 'Delete' }),
    )
    expect(store.remove).toHaveBeenCalledWith(store.state.schedules[0])
    await act(async () => {})
  })

  it('opens the editor for a new schedule and for one held', () => {
    show()
    fireEvent.click(screen.getByRole('button', { name: 'New schedule' }))
    expect(store.sheet.at(-1)).toMatchObject({
      source: null,
      groups: GROUPS,
      canGrant: true,
      readOnly: false,
    })
    fireEvent.click(screen.getByRole('button', { name: 'sheet-stub' }))
    expect(screen.queryByRole('button', { name: 'sheet-stub' })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Edit Nightly' }))
    expect(store.sheet.at(-1)).toMatchObject({
      source: { schedule: store.state.schedules[0] },
    })
  })

  it('lists the proposals: reviewed in the editor or dismissed', async () => {
    show({
      schedules: [],
      proposals: [
        proposal(),
        proposal({ id: 'p2', title: 'Daily', repoLabel: undefined }),
      ],
    })
    expect(screen.getByText(t('jobs.schedules.none'))).toBeInTheDocument()
    const first = item('Weekly')
    expect(first).toHaveTextContent('web · 0 9 * * 1 · UTC')
    expect(first).toHaveTextContent(
      `Expires ${scheduleTime('2026-12-21T00:00:00Z', 'UTC', 'en')}`,
    )
    // Without a folder's name, the workspace's
    expect(item('Daily')).toHaveTextContent('web · 0 9 * * 1 · UTC')
    fireEvent.click(
      screen.getByRole('button', {
        name: 'Review the proposed schedule Weekly',
      }),
    )
    expect(store.sheet.at(-1)).toMatchObject({
      source: { proposal: store.state.proposals[0] },
    })
    store.dismiss.mockRejectedValueOnce(
      new RequestError(409, 'proposal_gone', 'x'),
    )
    fireEvent.click(
      screen.getByRole('button', {
        name: 'Dismiss the proposed schedule Weekly',
      }),
    )
    expect(store.dismiss).toHaveBeenCalledWith(store.state.proposals[0])
    await act(async () => {})
    expect(within(item('Weekly')).getByRole('alert')).toHaveTextContent(
      t('errors.proposal_gone'),
    )
  })

  it('leaves out the schedules and proposals of hidden workspaces', () => {
    show(
      {
        schedules: [
          schedule(),
          schedule({ id: 's2', title: 'Closed', workspace: undefined }),
        ],
        proposals: [proposal()],
      },
      { hiddenGroupIds: new Set(['w1', 'w2']) },
    )
    expect(screen.queryByText('Nightly')).toBeNull()
    expect(screen.queryByText('Weekly')).toBeNull()
    expect(screen.getByText('Closed')).toBeInTheDocument()
  })
})
