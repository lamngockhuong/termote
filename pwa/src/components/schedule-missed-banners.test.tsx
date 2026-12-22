import { act, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { SchedulesState } from '../hooks/use-schedules'

const store = vi.hoisted(() => ({
  state: {} as SchedulesState,
  settle: vi.fn(),
}))
vi.mock('../hooks/use-schedules', () => ({
  useSchedules: () => store.state,
  settleMissed: (...a: unknown[]) => store.settle(...a),
}))

import { RequestError, type Schedule } from '../hooks/use-mux-api'
import { tFor } from '../i18n/i18n-context'
import { scheduleTime } from '../utils/schedules'
import { ScheduleMissedBanners } from './schedule-missed-banners'

const t = tFor('en')
const at = '2026-12-19T02:00:00Z'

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
  jobs: [],
  updated: 'u1',
  missed: { at, count: 2, reason: 'late' },
  ...over,
})

function show(
  over: Partial<SchedulesState> = {},
  hidden: ReadonlySet<string> = new Set(),
) {
  store.state = {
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
  return render(<ScheduleMissedBanners hiddenGroupIds={hidden} />)
}

beforeEach(() => store.settle.mockReset())

describe('ScheduleMissedBanners', () => {
  it.each([
    ['late', 'jobs.schedules.missed.late'],
    ['repo_closed', 'jobs.schedules.missed.repoClosed'],
    ['failed', 'jobs.schedules.missed.failed'],
    ['other', 'jobs.schedules.missed.failed'],
  ] as const)(
    'tells a missed run (%s) and runs or skips it',
    async (reason, key) => {
      store.settle.mockResolvedValue(schedule())
      show({
        schedules: [
          schedule({ missed: { at, count: 2, reason: reason as 'late' } }),
        ],
      })
      expect(
        screen.getByRole('heading', {
          name: t('jobs.schedules.missed.title', { count: 1 }),
        }),
      ).toBeInTheDocument()
      const banner = screen.getByRole('status')
      expect(banner).toHaveTextContent('Nightly')
      expect(banner).toHaveTextContent(
        t(key, { count: 2, time: scheduleTime(at, 'UTC', 'en') }),
      )
      fireEvent.click(screen.getByRole('button', { name: 'Run now' }))
      expect(store.settle).toHaveBeenLastCalledWith(
        store.state.schedules[0],
        'run',
      )
      await act(async () => {})
      fireEvent.click(screen.getByRole('button', { name: 'Skip' }))
      expect(store.settle).toHaveBeenLastCalledWith(
        store.state.schedules[0],
        'skip',
      )
      await act(async () => {})
    },
  )

  it('says why a missed run could not be settled', async () => {
    store.settle.mockRejectedValueOnce(
      new RequestError(409, 'schedule_repo_closed', 'x'),
    )
    show()
    fireEvent.click(screen.getByRole('button', { name: 'Run now' }))
    await act(async () => {})
    expect(screen.getByRole('alert')).toHaveTextContent(
      t('errors.schedule_repo_closed'),
    )
    expect(screen.getByRole('button', { name: 'Run now' })).toBeEnabled()
  })

  it('counts the schedules with missed runs', () => {
    show({
      schedules: [schedule(), schedule({ id: 's2', title: 'Weekly' })],
    })
    expect(
      screen.getByRole('heading', {
        name: t('jobs.schedules.missed.title', { count: 2 }),
      }),
    ).toBeInTheDocument()
    expect(screen.getAllByRole('status')).toHaveLength(2)
  })

  it('lets a browser not signed in skip a missed run, never run it', () => {
    show({ canGrant: false })
    expect(screen.queryByRole('button', { name: 'Run now' })).toBeNull()
    expect(screen.getByRole('button', { name: 'Skip' })).toBeEnabled()
  })

  it('changes nothing of schedules a newer Termote saved', () => {
    show({ readOnly: true })
    expect(screen.getByRole('status')).toBeInTheDocument()
    expect(screen.queryByRole('button')).toBeNull()
  })

  it('shows nothing without a missed run to tell', () => {
    for (const over of [
      { unavailable: true },
      { loaded: false },
      { schedules: [schedule({ missed: undefined })] },
    ] as Partial<SchedulesState>[]) {
      const { container, unmount } = show(over)
      expect(container).toBeEmptyDOMElement()
      unmount()
    }
  })

  it('leaves out the schedules of hidden workspaces, never one with none open', () => {
    show(
      {
        schedules: [
          schedule(),
          schedule({ id: 's2', title: 'Closed', workspace: undefined }),
        ],
      },
      new Set(['w1']),
    )
    expect(screen.getAllByRole('status')).toHaveLength(1)
    expect(screen.getByRole('status')).toHaveTextContent('Closed')
  })
})
