import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const api = vi.hoisted(() => ({
  save: vi.fn(),
  preview: vi.fn(),
  byId: vi.fn(),
}))
vi.mock('../hooks/use-schedules', () => ({
  saveSchedule: (...a: unknown[]) => api.save(...a),
  scheduleById: (...a: unknown[]) => api.byId(...a),
}))
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  previewSchedule: (...a: unknown[]) => api.preview(...a),
}))

import { OpenMachineContext } from '../contexts/open-machine-context'
import {
  REQUEST_TIMEOUT_MS,
  RequestError,
  type Schedule,
  type ScheduleProposal,
} from '../hooks/use-mux-api'
import { tFor } from '../i18n/i18n-context'
import { scheduleTime } from '../utils/schedules'
import { UnansweredSave } from '../utils/settled-save'
import { localTimezone } from '../utils/time-zones'
import { visibleUnsafe } from '../utils/unsafe-chars'
import {
  PREVIEW_DELAY_MS,
  ScheduleEditSheet,
  scheduleErrorText,
} from './schedule-edit-sheet'

const t = tFor('en')

const GROUPS = [
  { id: 'w1', name: 'acme-api' },
  { id: 'w2', name: 'web' },
]
// w3 is hidden here: named under the common label, not offered
const NAMED = [...GROUPS, { id: 'w3', name: 'Hidden' }]

const SCHEDULE: Schedule = {
  id: 's1',
  title: 'Nightly',
  cron: '0 2 * * *',
  timezone: 'Asia/Ho_Chi_Minh',
  repoLabel: 'api',
  workspace: 'w3',
  prompt: 'Run the checks',
  run: { kind: 'claude', mode: 'plan', branch: 'nightly', setup: 'none' },
  keep: 7,
  enabled: false,
  approved: true,
  jobs: [],
  updated: 'u1',
}

const PROPOSAL: ScheduleProposal = {
  id: 'p1',
  title: 'Weekly',
  cron: '0 9 * * 1',
  timezone: 'UTC',
  workspace: 'w9',
  prompt: 'Sum up',
  run: { kind: 'aider' },
  created: 'c',
  expires: 'e',
}

const TIMES = ['2026-12-20T09:00:00+07:00', '2026-12-21T09:00:00+07:00']

function show(props: Partial<Parameters<typeof ScheduleEditSheet>[0]> = {}) {
  const onClose = vi.fn()
  render(
    <ScheduleEditSheet
      source={null}
      groups={GROUPS}
      named={NAMED}
      canGrant
      readOnly={false}
      onClose={onClose}
      {...props}
    />,
  )
  return onClose
}

const field = (name: string) => screen.getByLabelText(name)

describe("the form's note to the agent", () => {
  it('shows none without one from the server', () => {
    show()
    expect(screen.queryByText(/note to the agent/)).not.toBeInTheDocument()
  })

  it('says how a run hands it to the agent chosen', () => {
    show({
      preamble: {
        text: 'Job <job>: no one is here.',
        v: 1,
        system: ['claude'],
      },
    })
    expect(
      screen.getByText("Termote's note to the agent (version 1)"),
    ).toBeInTheDocument()
    expect(screen.getByText('Job <job>: no one is here.')).toBeInTheDocument()
    expect(screen.getByText(/instructions of its own/)).toBeInTheDocument()
    fireEvent.change(field(t('jobs.schedules.form.kindLabel')), {
      target: { value: 'opencode' },
    })
    expect(screen.getByText('It goes before the prompt')).toBeInTheDocument()
    fireEvent.change(field(t('jobs.schedules.form.promptLabel')), {
      target: { value: '/review' },
    })
    expect(screen.getByText(/Not sent: the prompt starts/)).toBeInTheDocument()
  })
})
const type = (name: string, value: string) =>
  fireEvent.change(field(name), { target: { value } })
const wait = () =>
  act(async () => {
    vi.advanceTimersByTime(PREVIEW_DELAY_MS)
  })
const save = () =>
  screen.queryByRole('button', { name: t('jobs.schedules.form.save') })

beforeEach(() => {
  vi.useFakeTimers()
  HTMLDialogElement.prototype.showModal = vi.fn(function (
    this: HTMLDialogElement,
  ) {
    this.setAttribute('open', '')
  })
  HTMLDialogElement.prototype.close = vi.fn()
  api.save.mockReset()
  api.byId.mockReset()
  api.preview.mockReset()
  api.preview.mockResolvedValue(TIMES)
})

afterEach(() => {
  vi.useRealTimers()
  vi.restoreAllMocks()
})

describe('ScheduleEditSheet', () => {
  it('adds a schedule with its next runs read as it is typed', async () => {
    api.save.mockResolvedValue(SCHEDULE)
    const onClose = show()
    expect(
      screen.getByRole('dialog', { name: t('jobs.schedules.form.newTitle') }),
    ).toBeInTheDocument()
    expect(field('Time zone')).toHaveValue(localTimezone())
    // Nothing is read until there is an expression
    await wait()
    expect(api.preview).not.toHaveBeenCalled()
    type('Title', '  Nightly checks ')
    fireEvent.change(field('Workspace'), { target: { value: 'w2' } })
    type('When (cron)', ' 0 9 * * 1-5 ')
    type('Time zone', 'Asia/Tokyo')
    expect(
      screen.queryByText(t('jobs.schedules.form.previewLoading')),
    ).toBeNull()
    await wait()
    expect(api.preview).toHaveBeenCalledTimes(1)
    expect(api.preview.mock.calls[0].slice(0, 2)).toEqual([
      '0 9 * * 1-5',
      'Asia/Tokyo',
    ])
    expect(
      screen.getByText(scheduleTime(TIMES[0], 'Asia/Tokyo', 'en')),
    ).toBeInTheDocument()
    type('Prompt', 'Look at the logs')
    fireEvent.change(field('Agent'), { target: { value: 'codex' } })
    expect(screen.queryByText(t('jobs.run.loosens'))).toBeNull()
    fireEvent.change(field('Permission mode'), { target: { value: 'bypass' } })
    expect(screen.getByText(t('jobs.run.loosens'))).toBeInTheDocument()
    // The setup and the base only count with a branch
    expect(field('From (optional)')).toBeDisabled()
    expect(screen.queryByLabelText('Run the worktree setup')).toBeNull()
    type('Worktree branch (optional)', ' nightly ')
    type('From (optional)', ' main ')
    fireEvent.click(field('Run the worktree setup'))
    type('Jobs to keep', '3')
    fireEvent.click(save()!)
    expect(api.save).toHaveBeenCalledWith(
      {
        title: 'Nightly checks',
        cron: '0 9 * * 1-5',
        timezone: 'Asia/Tokyo',
        workspace: 'w2',
        prompt: 'Look at the logs',
        run: {
          kind: 'codex',
          mode: 'bypass',
          branch: 'nightly',
          base: 'main',
          setup: 'none',
        },
        keep: 3,
      },
      { id: expect.stringMatching(/^[0-9a-f]{16}$/), again: false },
    )
    await act(async () => {})
    expect(onClose).toHaveBeenCalled()
  })

  it("keeps a schedule's zone, with the device's offered first", async () => {
    api.save.mockResolvedValue(SCHEDULE)
    show({ source: { schedule: SCHEDULE } })
    const zone = field('Time zone') as HTMLSelectElement
    expect(zone).toHaveValue('Asia/Ho_Chi_Minh')
    expect(zone.options[0]).toHaveValue(localTimezone())
    expect(zone.options[0].parentElement).toHaveAttribute(
      'label',
      t('jobs.schedules.form.timezoneDevice'),
    )
    // Still there to go back to once another is picked
    type('Time zone', 'Asia/Tokyo')
    expect(zone).toHaveValue('Asia/Tokyo')
    type('Time zone', 'Asia/Ho_Chi_Minh')
    expect(zone).toHaveValue('Asia/Ho_Chi_Minh')
    fireEvent.click(save()!)
    expect(api.save.mock.calls[0][0]).toMatchObject({
      timezone: 'Asia/Ho_Chi_Minh',
    })
    await act(async () => {})
  })

  it('sends the default mode as none, and no worktree without a branch', async () => {
    api.save.mockResolvedValue(SCHEDULE)
    show()
    fireEvent.change(field('Workspace'), { target: { value: 'w1' } })
    type('Worktree branch (optional)', 'x')
    type('From (optional)', 'main')
    type('Worktree branch (optional)', ' ')
    fireEvent.click(save()!)
    expect(api.save.mock.calls[0][0].run).toEqual({
      kind: 'claude',
      setup: 'full',
    })
    expect(api.save.mock.calls[0][0].keep).toBe(5)
    await act(async () => {})
  })

  it("shows the server's reason for an expression it refuses", async () => {
    api.preview.mockRejectedValue(
      new RequestError(400, 'schedule_invalid', 'minute is 0 to 59'),
    )
    show()
    type('When (cron)', '99 * * * *')
    await wait()
    expect(screen.getByText('Not valid: minute is 0 to 59')).toBeInTheDocument()
    api.preview.mockRejectedValue(new Error('offline'))
    type('When (cron)', '98 * * * *')
    await wait()
    expect(screen.getByText(t('jobs.schedules.failed'))).toBeInTheDocument()
    // Emptied: nothing to show
    type('When (cron)', '')
    expect(screen.queryByText(t('jobs.schedules.failed'))).toBeNull()
  })

  it('drops a read begun before the expression changed', async () => {
    let first: (v: string[]) => void = () => {}
    let second: (e: unknown) => void = () => {}
    api.preview
      .mockReturnValueOnce(
        new Promise((r) => {
          first = r
        }),
      )
      .mockReturnValueOnce(
        new Promise((_, r) => {
          second = r
        }),
      )
    show()
    type('When (cron)', '0 1 * * *')
    await wait()
    expect(
      screen.getByText(t('jobs.schedules.form.previewLoading')),
    ).toBeInTheDocument()
    type('When (cron)', '0 2 * * *')
    await wait()
    type('When (cron)', '0 3 * * *')
    await act(async () => {
      first(TIMES)
      second(new Error('late'))
    })
    expect(screen.queryByText(scheduleTime(TIMES[0], 'UTC', 'en'))).toBeNull()
    expect(screen.queryByText(t('jobs.schedules.failed'))).toBeNull()
  })

  it('changes a schedule as read, its hidden workspace kept, and says why a save failed', async () => {
    api.save.mockRejectedValueOnce(
      new RequestError(400, 'schedule_invalid', 'the title is empty'),
    )
    const onClose = show({ source: { schedule: SCHEDULE } })
    expect(
      screen.getByRole('dialog', { name: 'Edit Nightly' }),
    ).toBeInTheDocument()
    expect(field('Workspace')).toHaveValue('w3')
    expect(field('Permission mode')).toHaveValue('plan')
    expect(field('Run the worktree setup')).not.toBeChecked()
    expect(field('Jobs to keep')).toHaveValue(7)
    fireEvent.click(save()!)
    expect(api.save).toHaveBeenCalledWith(
      expect.objectContaining({
        workspace: 'w3',
        enabled: false,
        run: { kind: 'claude', mode: 'plan', branch: 'nightly', setup: 'none' },
      }),
      SCHEDULE,
    )
    await act(async () => {})
    expect(screen.getByRole('alert')).toHaveTextContent(
      'Not valid: the title is empty',
    )
    expect(onClose).not.toHaveBeenCalled()
    // Saving again works once the refusal is fixed
    api.save.mockRejectedValueOnce(
      new RequestError(409, 'schedule_changed', 'x'),
    )
    fireEvent.click(save()!)
    await act(async () => {})
    expect(screen.getByRole('alert')).toHaveTextContent(
      t('errors.schedule_changed'),
    )
  })

  it('applies a proposal: an unknown agent starts as Claude Code, a closed workspace is picked again', async () => {
    api.save.mockResolvedValue(SCHEDULE)
    show({ source: { proposal: PROPOSAL } })
    expect(
      screen.getByRole('dialog', {
        name: t('jobs.schedules.form.proposalTitle'),
      }),
    ).toBeInTheDocument()
    expect(
      screen.getByText(t('jobs.schedules.form.proposalHint')),
    ).toBeInTheDocument()
    expect(field('Workspace')).toHaveValue('')
    expect(field('Agent')).toHaveValue('claude')
    expect(field('Jobs to keep')).toHaveValue(5)
    fireEvent.change(field('Workspace'), { target: { value: 'w1' } })
    fireEvent.click(save()!)
    expect(api.save).toHaveBeenCalledWith(
      expect.objectContaining({ workspace: 'w1', title: 'Weekly' }),
      { id: expect.any(String), again: false, proposal: 'p1' },
    )
    await act(async () => {})
  })

  it('says a proposal came from another Termote', () => {
    show({ source: { proposal: { ...PROPOSAL, from: 'origin' } } })
    expect(screen.getByRole('status')).toHaveTextContent(
      `${t('jobs.schedules.form.proposalHint')} ${t('jobs.schedules.proposal.from')}`,
    )
  })

  it('asks for a workspace before saving a new schedule or a proposal', () => {
    show({ source: { proposal: { ...PROPOSAL, workspace: '' } } })
    expect(field('Workspace')).toHaveValue('')
    fireEvent.click(save()!)
    expect(screen.getByRole('alert')).toHaveTextContent(
      t('errors.schedule_no_repo'),
    )
    expect(api.save).not.toHaveBeenCalled()
  })

  it("preselects the workspace open on a proposal's repository", () => {
    show({ source: { proposal: { ...PROPOSAL, workspace: 'w2' } } })
    expect(field('Workspace')).toHaveValue('w2')
  })

  it('keeps the repository of a schedule open nowhere, with no workspace picked', async () => {
    api.save.mockResolvedValue(SCHEDULE)
    show({ source: { schedule: { ...SCHEDULE, workspace: undefined } } })
    expect(field('Workspace')).toHaveValue('')
    expect(
      screen.getByRole('option', { name: 'Keep api (not open now)' }),
    ).toBeInTheDocument()
    fireEvent.click(save()!)
    expect(api.save).toHaveBeenCalledWith(
      expect.objectContaining({ workspace: '' }),
      expect.objectContaining({ id: 's1' }),
    )
    await act(async () => {})
  })

  it('offers to keep the repository when its workspace closes while editing', async () => {
    api.save.mockResolvedValue(SCHEDULE)
    const props = {
      source: { schedule: { ...SCHEDULE, workspace: 'w1' } },
      canGrant: true,
      readOnly: false,
      onClose: vi.fn(),
    }
    const view = render(
      <ScheduleEditSheet {...props} groups={GROUPS} named={NAMED} />,
    )
    expect(field('Workspace')).toHaveValue('w1')
    expect(
      screen.queryByRole('option', { name: 'Keep api (not open now)' }),
    ).toBeNull()
    const open = GROUPS.filter((g) => g.id !== 'w1')
    view.rerender(<ScheduleEditSheet {...props} groups={open} named={open} />)
    expect(field('Workspace')).toHaveValue('')
    expect(
      screen.getByRole('option', { name: 'Keep api (not open now)' }),
    ).toBeInTheDocument()
    fireEvent.click(save()!)
    expect(api.save).toHaveBeenCalledWith(
      expect.objectContaining({ workspace: '' }),
      expect.objectContaining({ id: 's1' }),
    )
    await act(async () => {})
  })

  it('keeps the draft when the schedule changed meanwhile, shows it as it is now, and saves over it once asked', async () => {
    const now = {
      ...SCHEDULE,
      title: 'Nightly checks',
      cron: '0 4 * * *',
      enabled: true,
      updated: 'u2',
    }
    api.byId.mockReturnValue(now)
    api.save
      .mockRejectedValueOnce(new RequestError(409, 'schedule_changed', 'x'))
      .mockResolvedValueOnce(now)
    const onClose = show({ source: { schedule: SCHEDULE } })
    type('Title', 'Mine')
    fireEvent.click(save()!)
    await act(async () => {})
    expect(api.byId).toHaveBeenCalledWith('s1')
    const alert = screen.getByRole('alert')
    expect(alert).toHaveTextContent(t('jobs.schedules.form.changed'))
    expect(alert).toHaveTextContent('Nightly checks')
    expect(alert).toHaveTextContent('0 4 * * *')
    expect(alert).toHaveTextContent(t('jobs.schedules.form.changedOn'))
    expect(field('Title')).toHaveValue('Mine')
    expect(onClose).not.toHaveBeenCalled()
    fireEvent.click(
      screen.getByRole('button', {
        name: t('jobs.schedules.form.changedReplace'),
      }),
    )
    expect(screen.queryByRole('alert')).toBeNull()
    fireEvent.click(save()!)
    expect(api.save).toHaveBeenLastCalledWith(
      expect.objectContaining({ title: 'Mine', enabled: true }),
      now,
    )
    await act(async () => {})
    expect(onClose).toHaveBeenCalled()
  })

  it.each([
    [true, 'turnOn'],
    [false, 'turnOff'],
  ] as const)(
    'opened by the switch of an unapproved one, shows all it approves and saves it as switched (%s)',
    async (enable, hint) => {
      const unapproved = {
        ...SCHEDULE,
        enabled: !enable,
        approved: false,
        checkout: '/src/api',
      }
      api.save.mockResolvedValueOnce(unapproved)
      const onClose = show({ source: { schedule: unapproved, enable } })
      expect(
        screen.getByText(t(`jobs.schedules.form.${hint}`)),
      ).toBeInTheDocument()
      expect(field('Prompt')).toHaveValue(SCHEDULE.prompt)
      expect(field('Permission mode')).toHaveValue(SCHEDULE.run.mode)
      expect(field(t('jobs.schedules.form.branchLabel'))).toHaveValue(
        SCHEDULE.run.branch,
      )
      expect(field(t('jobs.schedules.form.setupLabel'))).not.toBeChecked()
      expect(api.save).not.toHaveBeenCalled()
      fireEvent.click(save()!)
      expect(api.save).toHaveBeenCalledWith(
        expect.objectContaining({ prompt: SCHEDULE.prompt, enabled: enable }),
        unapproved,
      )
      await act(async () => {})
      expect(onClose).toHaveBeenCalled()
    },
  )

  it('saves as switched over one that changed meanwhile', async () => {
    const now = { ...SCHEDULE, enabled: true, approved: false, updated: 'u2' }
    api.byId.mockReturnValue(now)
    api.save
      .mockRejectedValueOnce(new RequestError(409, 'schedule_changed', 'x'))
      .mockResolvedValueOnce(now)
    const unapproved = { ...SCHEDULE, enabled: true, approved: false }
    show({ source: { schedule: unapproved, enable: false } })
    fireEvent.click(save()!)
    await act(async () => {})
    fireEvent.click(
      screen.getByRole('button', {
        name: t('jobs.schedules.form.changedReplace'),
      }),
    )
    fireEvent.click(save()!)
    expect(api.save).toHaveBeenLastCalledWith(
      expect.objectContaining({ enabled: false }),
      now,
    )
    await act(async () => {})
  })

  it('names the folder one without a branch works in, its workspace closed', () => {
    const unapproved = {
      ...SCHEDULE,
      workspace: undefined,
      approved: false,
      checkout: '/src/api',
      run: { kind: 'claude', setup: 'none' as const },
    }
    show({ source: { schedule: unapproved, enable: true } })
    expect(
      screen.getByText(t('jobs.run.folder', { path: '/src/api' })),
    ).toBeInTheDocument()
  })

  it('tells a stale refusal plainly when the schedule read again is the same, or off', async () => {
    api.byId.mockReturnValue({ ...SCHEDULE, enabled: false })
    api.save.mockRejectedValue(new RequestError(409, 'schedule_changed', 'x'))
    show({ source: { schedule: SCHEDULE } })
    fireEvent.click(save()!)
    await act(async () => {})
    expect(screen.getByRole('alert')).toHaveTextContent(
      t('errors.schedule_changed'),
    )
    api.byId.mockReturnValue({ ...SCHEDULE, updated: 'u3' })
    fireEvent.click(save()!)
    await act(async () => {})
    expect(screen.getByRole('alert')).toHaveTextContent(
      t('jobs.schedules.form.changedOff'),
    )
  })

  it('keeps one id for every try, and changes what an earlier one saved', async () => {
    api.save
      .mockRejectedValueOnce(new UnansweredSave(false))
      .mockRejectedValueOnce(new UnansweredSave(true))
      .mockRejectedValueOnce(new RequestError(409, 'schedule_changed', 'x'))
      .mockResolvedValueOnce(SCHEDULE)
    const onClose = show()
    fireEvent.change(field('Workspace'), { target: { value: 'w1' } })
    const submit = async () => {
      fireEvent.click(save()!)
      await act(async () => {})
    }
    await submit()
    expect(screen.getByRole('alert')).toHaveTextContent(t('jobs.save.unknown'))
    await submit()
    expect(screen.getByRole('alert')).toHaveTextContent(t('jobs.save.missing'))
    const now = { ...SCHEDULE, title: 'First draft' }
    api.byId.mockReturnValue(now)
    type('Title', 'Second draft')
    await submit()
    const tries = api.save.mock.calls.map((c) => c[1])
    expect(tries.map((e) => e.again)).toEqual([false, true, true])
    expect(new Set(tries.map((e) => e.id)).size).toBe(1)
    expect(api.byId).toHaveBeenCalledWith(tries[0].id)
    // The draft stays, now an edit of what is there
    expect(screen.getByRole('alert')).toHaveTextContent(
      t('jobs.save.savedBefore'),
    )
    expect(
      screen.getByRole('dialog', { name: 'Edit First draft' }),
    ).toBeInTheDocument()
    await submit()
    expect(api.save).toHaveBeenLastCalledWith(
      expect.objectContaining({ title: 'Second draft' }),
      now,
    )
    expect(onClose).toHaveBeenCalled()
  })

  it('names the machine it is kept on, its label made safe', () => {
    render(
      <OpenMachineContext
        value={{
          caps: { clientSideSelect: false, copyMode: true },
          capsLoaded: true,
          label: 'Bo\u202ex',
        }}
      >
        <ScheduleEditSheet
          source={null}
          groups={GROUPS}
          named={NAMED}
          canGrant
          readOnly={false}
          onClose={() => {}}
        />
      </OpenMachineContext>,
    )
    expect(
      screen.getByText(
        t('jobs.schedules.form.onMachine', {
          machine: visibleUnsafe('Bo\u202ex'),
        }),
      ),
    ).toBeInTheDocument()
  })

  it('closes nothing when a save ends after the sheet closed', async () => {
    let done: (v: unknown) => void = () => {}
    let fail: (e: unknown) => void = () => {}
    api.save
      .mockReturnValueOnce(
        new Promise((r) => {
          done = r
        }),
      )
      .mockReturnValueOnce(
        new Promise((_, r) => {
          fail = r
        }),
      )
    const onClose = vi.fn()
    for (const end of [() => done(SCHEDULE), () => fail(new Error('x'))]) {
      const view = render(
        <ScheduleEditSheet
          source={{ schedule: SCHEDULE }}
          groups={GROUPS}
          named={NAMED}
          canGrant
          readOnly={false}
          onClose={onClose}
        />,
      )
      fireEvent.click(save()!)
      view.unmount()
      await act(async () => end())
    }
    expect(onClose).not.toHaveBeenCalled()
  })

  it('shows next runs only for the expression and zone they were read for', async () => {
    show()
    type('When (cron)', '0 9 * * *')
    await wait()
    expect(
      screen.getByText(scheduleTime(TIMES[0], 'UTC', 'en')),
    ).toBeInTheDocument()
    type('Time zone', 'Asia/Tokyo')
    expect(
      screen.queryByText(scheduleTime(TIMES[0], 'Asia/Tokyo', 'en')),
    ).toBeNull()
    expect(
      screen.getByText(t('jobs.schedules.form.previewLoading')),
    ).toBeInTheDocument()
    await wait()
    expect(api.preview).toHaveBeenLastCalledWith(
      '0 9 * * *',
      'Asia/Tokyo',
      expect.any(AbortSignal),
    )
  })

  it('says the next runs could not be read when the server takes too long', async () => {
    api.preview.mockImplementation(
      (_c: string, _tz: string, signal: AbortSignal) =>
        new Promise((_, reject) =>
          signal.addEventListener('abort', () =>
            reject(new DOMException('aborted', 'AbortError')),
          ),
        ),
    )
    show()
    type('When (cron)', '0 9 * * *')
    await wait()
    await act(async () => {
      vi.advanceTimersByTime(REQUEST_TIMEOUT_MS)
    })
    expect(screen.getByText(t('jobs.schedules.failed'))).toBeInTheDocument()
  })

  it('keeps a mode the new agent has, and resets one it lacks', () => {
    show()
    fireEvent.change(field('Permission mode'), { target: { value: 'auto' } })
    fireEvent.change(field('Agent'), { target: { value: 'opencode' } })
    expect(field('Permission mode')).toHaveValue('auto')
    fireEvent.change(field('Agent'), { target: { value: 'codex' } })
    expect(field('Permission mode')).toHaveValue('default')
  })

  it('marks the lines an agent may run as a shell command', () => {
    show()
    type('Prompt', 'Do it\n  !rm -rf build\n!ls')
    expect(
      screen.getByText(t('jobs.run.bangLines', { count: 2 })),
    ).toBeInTheDocument()
    expect(
      screen.getByText(/!rm -rf build/, { selector: 'pre' }),
    ).toHaveTextContent('!rm -rf build !ls')
  })

  it('marks the characters of the prompt nobody would see, on their lines', () => {
    show({
      source: {
        proposal: {
          ...PROPOSAL,
          prompt: 'Sum up\nupdate\u200b deps\u{e0041}\u202e now\n❤\ufe0f ok',
        },
      },
    })
    expect(
      screen.getByText(t('jobs.schedules.form.hiddenChars', { count: 3 })),
    ).toBeInTheDocument()
    expect(screen.getByText(/U\+200B/, { selector: 'pre' }).textContent).toBe(
      'update⟨U+200B⟩ deps⟨U+E0041⟩⟨U+202E⟩ now\n',
    )
    type('Prompt', 'update deps now')
    expect(screen.queryByText(/U\+200B/)).not.toBeInTheDocument()
  })

  it('refuses a keep out of bounds before sending, and sends once', async () => {
    let done: (s: Schedule) => void = () => {}
    api.save.mockReturnValue(
      new Promise((r) => {
        done = r
      }),
    )
    show()
    fireEvent.change(field('Workspace'), { target: { value: 'w1' } })
    for (const bad of ['0', '51', '2.5', '']) {
      type('Jobs to keep', bad)
      fireEvent.click(save()!)
      expect(screen.getByRole('alert')).toHaveTextContent(
        t('jobs.schedules.form.keepInvalid'),
      )
    }
    expect(api.save).not.toHaveBeenCalled()
    type('Jobs to keep', '50')
    fireEvent.click(save()!)
    expect(save()).toBeDisabled()
    fireEvent.submit(save()!.closest('form')!)
    expect(api.save).toHaveBeenCalledTimes(1)
    await act(async () => done(SCHEDULE))
  })

  it.each([
    [false, false, 'jobs.schedules.userOnly'],
    [true, true, 'jobs.schedules.readOnly'],
  ] as const)(
    'reads only (canGrant %s, readOnly %s)',
    (canGrant, readOnly, key) => {
      show({ source: { schedule: SCHEDULE }, canGrant, readOnly })
      expect(save()).toBeNull()
      expect(screen.getByText(t(key))).toBeInTheDocument()
      fireEvent.submit(field('Title').closest('form')!)
      expect(api.save).not.toHaveBeenCalled()
    },
  )

  it('names the folder a schedule without a branch works in', () => {
    const checkouts = { w1: '/src/acme-api', w2: '/src/web' }
    show({
      source: { schedule: { ...SCHEDULE, workspace: 'w1' } },
      checkouts,
    })
    const text = (path: string) => t('jobs.run.folder', { path })
    expect(screen.queryByText(text('/src/acme-api'))).toBeNull()
    fireEvent.change(field('Worktree branch (optional)'), {
      target: { value: '' },
    })
    expect(screen.getByText(text('/src/acme-api'))).toBeInTheDocument()
    fireEvent.change(field('Workspace'), { target: { value: 'w2' } })
    expect(screen.getByText(text('/src/web'))).toBeInTheDocument()
  })

  it('closes on Cancel', () => {
    const onClose = show()
    fireEvent.click(screen.getByRole('button', { name: t('common.cancel') }))
    expect(onClose).toHaveBeenCalled()
  })
})

describe('scheduleErrorText', () => {
  it("uses the code's sentence when the server gave no reason", () => {
    expect(
      scheduleErrorText(new RequestError(400, 'schedule_invalid', ''), t),
    ).toBe(t('errors.schedule_invalid'))
    expect(scheduleErrorText('x', t)).toBe(t('jobs.schedules.failed'))
  })
})
